package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

// A story's sandboxes (US-127). Agents made a repository of their own to
// prototype, reproduce or compare in, per role and per round, and each one
// left a git fsmonitor daemon running where the person's git turns fsmonitor
// on: hundreds of them filled the machine's memory. A sandbox is one
// repository per story and agent, at
// <git common dir>/sdlc/sandboxes/<ID>/<agent> (D-2): a shared clone of the
// repository with fsmonitor off and no remote (D-1), made afresh at each call
// from the story's tree (D-3, D-4, D-21), and removed with the story.

// The states a sandbox is held at.
const (
	sandboxAtBase = "base"
	sandboxAtNow  = "now"
)

// sandboxInfo is one sandbox of a story, as `sdlc status --json` lists it.
type sandboxInfo struct {
	Agent string `json:"agent"`
	Path  string `json:"path"`
}

func newSandboxCmd() *cobra.Command {
	var agent, at string
	cmd := &cobra.Command{
		Use:   "sandbox --agent NAME [--at base|now]",
		Short: "Give an agent of the held story a repository of its own to work in",
		Long: "sandbox prints the path of the agent's sandbox for the story this checkout holds:\n" +
			"a repository of the story's tree that shares the main repository's objects, with\n" +
			"git's fsmonitor off and no remote. --at now, the default, holds the story's\n" +
			"worktree as it is, what it has not committed included; --at base holds the\n" +
			"commit the story was started from.\n\n" +
			"The first call makes it. Every later call for the same story and agent makes it\n" +
			"again in the same directory, and drops what the agent left there. It is removed\n" +
			"when the story lands, is released or is dropped.\n\n" +
			"The name is the agent's role, as its brief gives it: sdlc: and sdlc- are taken\n" +
			"off, and it is folded to lower case.",
		Example: "  sdlc sandbox --agent sdet\n  sdlc sandbox --agent verifier --at base",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runSandbox(cmd, agent, at) },
	}
	cmd.Flags().StringVar(&agent, "agent", "", "the role of the agent the sandbox is for")
	cmd.Flags().StringVar(&at, "at", sandboxAtNow, "base for the story's base commit, now for its worktree as it is")
	return cmd
}

func runSandbox(cmd *cobra.Command, raw, at string) error {
	agent, err := sandboxAgent(raw)
	if err != nil {
		return err
	}
	if at != sandboxAtBase && at != sandboxAtNow {
		return sdlcerr.New(sdlcerr.BadArgument,
			"sdlc sandbox takes --at base or --at now, not "+quote(at),
			"a sandbox holds the story's base commit or its worktree as it is now").
			WithFix(`run "sdlc sandbox --agent ` + agent + `" for the worktree as it is, or add "--at base" for the story's base`)
	}
	held, err := sandboxHold(cmd)
	if err != nil {
		return err
	}
	place, err := makeSandbox(cmd.Context(), held, agent, at)
	if err != nil {
		return err
	}
	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), sandboxInfo{Agent: agent, Path: place})
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), place)
	return err
}

// sandboxAgent is the agent name --agent gives, as a directory name: sdlc:
// or sdlc- taken off and folded to lower case, then checked as a story id is,
// since the sandbox under it is later made afresh and removed (THREATS T-1).
func sandboxAgent(raw string) (string, error) {
	name, ok := strings.CutPrefix(raw, "sdlc:")
	if !ok {
		name = strings.TrimPrefix(raw, "sdlc-")
	}
	name = strings.ToLower(name)
	if raw == "" {
		return "", sdlcerr.New(sdlcerr.BadArgument,
			"sdlc sandbox needs --agent <name>",
			"each agent of a story gets a sandbox of its own, named for its role").
			WithFix(`run "sdlc sandbox --agent <your role>", with the name your brief gives you`)
	}
	if store.CheckID(name) != nil {
		return "", sdlcerr.New(sdlcerr.BadArgument,
			"the agent name "+quote(raw)+" cannot be used",
			"the agent name may hold letters, digits, `-`, `_` and `.`, starts with a letter or digit, "+
				"holds no `..`, does not end in a dot, and is at most 64 characters").
			WithFix("choose another name")
	}
	if deviceName(name) {
		return "", sdlcerr.New(sdlcerr.BadArgument,
			"the agent name "+quote(raw)+" cannot be used",
			strings.ToUpper(name)+" is a Windows device name, which no directory can have").
			WithFix("choose another name")
	}
	return name, nil
}

// deviceName reports whether a name is one Windows keeps for a device, with
// or without an extension, whatever its case: a directory cannot have one.
func deviceName(name string) bool {
	stem, _, _ := strings.Cut(strings.ToLower(name), ".")
	switch stem {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) &&
		stem[3] >= '1' && stem[3] <= '9'
}

// sandboxStory is what a sandbox is made from: the story this checkout holds,
// its base, its worktree and the git directory every checkout shares.
type sandboxStory struct {
	s        *store.Store
	id, base string
	worktree string
	common   string
}

// sandboxHold reads the story this checkout holds under the project's lock,
// and lets the lock go: the git work that follows is long, and takes a lock
// of its own.
func sandboxHold(cmd *cobra.Command) (sandboxStory, error) {
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return sandboxStory{}, err
	}
	defer unlock()
	id, err := activeStory(s, "a sandbox is made for the story this checkout holds")
	if err != nil {
		return sandboxStory{}, noSandboxHere(err)
	}
	if err := holdsHere(s, id); err != nil {
		return sandboxStory{}, err
	}
	record, err := s.Record(id)
	if err != nil {
		return sandboxStory{}, err
	}
	co, err := s.Checkout()
	if err != nil || co.Common == "" {
		return sandboxStory{}, sdlcerr.New(sdlcerr.NotAGitRepo,
			"there is no git repository to make a sandbox from",
			"a sandbox shares the objects of the repository the story is worked in").WithCause(err)
	}
	// With the checkout read and the id checked, StoryWorktree has nothing
	// left to fail on; with worktrees off, the story is worked here.
	worktree, err := s.StoryWorktree(id)
	if err != nil || !isDirectory(worktree) {
		worktree = s.Root()
	}
	return sandboxStory{s: s, id: id, base: record.Base, worktree: worktree, common: co.Common}, nil
}

// isDirectory reports whether dir is a directory there is.
func isDirectory(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// noSandboxHere is the refusal of a sandbox where this checkout holds no
// story, with what an agent does about it.
func noSandboxHere(err error) error {
	var e *sdlcerr.Error
	if !errors.As(err, &e) || e.Code != sdlcerr.NoActiveIteration {
		return err
	}
	return e.WithFix(`run "sdlc sandbox" from the worktree of the story being worked; an agent with no such ` +
		`worktree hands back blocked, with this refusal as what it is blocked on`)
}

// holdsHere refuses a story no claim holds in this checkout.
func holdsHere(s *store.Store, id string) error {
	holders, err := s.Holders()
	if err != nil {
		return err
	}
	if h, ok := holders[id]; ok && h.Here {
		return nil
	}
	return noSandboxHere(sdlcerr.New(sdlcerr.NoActiveIteration,
		"this checkout does not hold "+quote(id),
		"a sandbox is made for the story this checkout holds"))
}

// makeSandbox makes the agent's sandbox for the story afresh, under a lock of
// its own, and is its path.
func makeSandbox(ctx context.Context, held sandboxStory, agent, at string) (string, error) {
	dir, err := storySandboxes(held.common, held.id)
	if err != nil {
		return "", err
	}
	g, err := store.LockOn(filepath.Join(dir, agent), "sandbox "+agent, envIn(ctx).lockClock)
	if err != nil {
		return "", err
	}
	defer g.Release()
	// Again under this lock: a release that came between the hold and here
	// has removed the story's sandboxes, and one made now would be left for
	// nothing to remove.
	if err := holdsHere(held.s, held.id); err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	commit, tree, err := sandboxContent(ctx, held, at)
	if err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	place := filepath.Join(dir, agent)
	slog.Debug("sandbox: made afresh", "path", place, "at", at, "commit", commit, "tree", tree)
	removeWatched(ctx, place)
	for _, args := range [][]string{
		{"clone", "--shared", "--no-checkout", "--no-tags", "--config", "core.fsmonitor=false", held.common, place},
		{"remote", "remove", "origin"},
		{"update-ref", "--no-deref", "HEAD", commit},
		{"read-tree", "--reset", "-u", tree},
	} {
		at := place
		if args[0] == "clone" {
			at = ""
		}
		if _, err := gitx.Sealed(ctx, at, args...); err != nil {
			_ = os.RemoveAll(place)
			return "", err
		}
	}
	return place, nil
}

// sandboxContent is the commit and the tree a sandbox is held at.
func sandboxContent(ctx context.Context, held sandboxStory, at string) (commit, tree string, err error) {
	if at == sandboxAtBase {
		if held.base == "" {
			return "", "", sdlcerr.New(sdlcerr.BadArgument,
				quote(held.id)+" has no base recorded, so --at base has nothing to hold the sandbox at",
				"the base is the commit the story was started from, and its record names none").
				WithFix(`run "sdlc sandbox" with "--at now" for the story's worktree as it is`)
		}
		return held.base, held.base, nil
	}
	if commit, err = gitx.Head(ctx, held.worktree); err != nil {
		return "", "", err
	}
	tree, err = gitx.WorkingTree(ctx, held.worktree)
	return commit, tree, err
}

// storySandboxes makes the directory that holds a story's sandboxes, and is
// it with its links resolved. Every directory from the common dir down is a
// directory and not a link, so that nothing sdlc later makes afresh or
// removes there is somewhere else (THREATS T-2).
func storySandboxes(common, id string) (string, error) {
	dir := filepath.Join(common, filepath.FromSlash(store.SandboxesRel), id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", sandboxUnmade(dir, err)
	}
	for p := dir; p != common && p != filepath.Dir(p); p = filepath.Dir(p) {
		if fi, err := os.Lstat(p); err != nil || !fi.IsDir() {
			return "", sandboxUnmade(dir, errors.Join(err, fs.ErrInvalid))
		}
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", sandboxUnmade(dir, err)
	}
	return resolved, nil
}

// sandboxUnmade is the refusal of a sandbox whose directory could not be made.
func sandboxUnmade(dir string, err error) error {
	return sdlcerr.New(sdlcerr.StateUnwritable,
		"the sandbox could not be made in "+sdlcerr.QuotePath(dir),
		"every directory from the repository's git directory down to it has to be a directory of its own, not a link").
		WithCause(err)
}

// removeWatched stops any fsmonitor daemon watching dir and removes it. A stop
// or a removal that fails is logged, and changes nothing else (AC-3): on
// Windows a watched directory cannot be removed, and doctor lists what is
// left.
func removeWatched(ctx context.Context, dir string) {
	if _, err := os.Lstat(dir); err != nil {
		return
	}
	stopWatching(ctx, dir)
	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("sdlc could not remove "+dir+"; sdlc doctor lists what is left", "path", dir, "err", err)
	}
}

// stopWatching stops the fsmonitor daemon watching dir, where one is. A stop
// that fails is logged and changes nothing else: on Windows the removal after
// it then fails too, and doctor lists what is left.
func stopWatching(ctx context.Context, dir string) {
	if !mayBeWatched(dir) {
		return
	}
	if _, err := gitx.Sealed(ctx, dir, "fsmonitor--daemon", "status"); err != nil {
		return
	}
	if _, err := gitx.Sealed(ctx, dir, "fsmonitor--daemon", "stop"); err != nil {
		slog.Warn("the fsmonitor daemon watching "+dir+" could not be stopped", "path", dir, "err", err)
	}
}

// sandboxesOf is every sandbox of story id under common, by agent: each entry
// whose name could be an agent's, and which is a directory and not a link.
func sandboxesOf(common, id string) []sandboxInfo {
	if common == "" || store.CheckID(id) != nil {
		return nil
	}
	dir := filepath.Join(common, filepath.FromSlash(store.SandboxesRel), id)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []sandboxInfo
	for _, e := range entries {
		if !sandboxName(e.Name()) || e.Type()&fs.ModeType != fs.ModeDir {
			continue
		}
		out = append(out, sandboxInfo{Agent: e.Name(), Path: filepath.Join(dir, e.Name())})
	}
	return out
}

// sandboxName reports whether a directory's name is one a sandbox could have.
func sandboxName(name string) bool {
	return store.CheckID(name) == nil && !deviceName(name)
}

// inSandbox is the story and the git directory of the sandbox root lies in,
// read from where root is on disk and never from a file in it: a sandbox
// holds a copy of the project, configuration included, and a loop forged
// there would otherwise be one (D-13, THREATS E-1). A sandbox lies at
// <common>/sdlc/sandboxes/<ID>/<agent>, where common holds HEAD and objects.
func inSandbox(root string) (id, common string, ok bool) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", false
	}
	parts := strings.Split(filepath.ToSlash(resolved), "/")
	layout := strings.Split(store.SandboxesRel, "/")
	for i := 1; i+len(layout)+1 < len(parts); i++ {
		if !strings.EqualFold(parts[i], layout[0]) || !strings.EqualFold(parts[i+1], layout[1]) {
			continue
		}
		id, agent := parts[i+2], parts[i+3]
		common = filepath.FromSlash(strings.Join(parts[:i], "/"))
		if store.CheckID(id) != nil || !sandboxName(agent) ||
			!isDirectory(filepath.Join(common, "objects")) || !exists(filepath.Join(common, "HEAD")) {
			continue
		}
		return id, common, true
	}
	return "", "", false
}

// refuseInSandbox refuses a command that reads or changes the loop's state
// run inside a sandbox, and names the checkout that holds the story where it
// can.
func refuseInSandbox(s *store.Store) error {
	id, common, ok := inSandbox(s.Root())
	if !ok {
		return nil
	}
	fix := `run "sdlc status" from the checkout that holds the story`
	if checkout := holdingCheckout(s, id, common); checkout != "" {
		fix = "run the command from the checkout that holds the story: cd -- " + shellWord(checkout)
	}
	return sdlcerr.New(sdlcerr.StoryHeldElsewhere,
		"this directory is a sandbox of "+quote(id)+", not a checkout; it holds no story",
		"a sandbox is a scratch copy for one agent, and only the story's checkout records anything").
		WithFix(fix)
}

// holdingCheckout is the checkout to send a command run in a sandbox of id
// to: the one a claim names, else the story's worktree where it is there,
// else the main checkout. "" where common is not a .git directory, whose
// checkout is not its parent.
func holdingCheckout(s *store.Store, id, common string) string {
	if filepath.Base(common) != ".git" {
		return ""
	}
	main, err := s.At(filepath.Dir(common))
	if err != nil {
		return ""
	}
	if holders, err := main.Holders(); err == nil {
		if h, ok := holders[id]; ok && h.Checkout != "" {
			return h.Checkout
		}
	}
	if wt, err := main.StoryWorktree(id); err == nil && isDirectory(wt) {
		return wt
	}
	return main.Root()
}

// exists reports whether there is anything at path.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// droppedWithSandboxes lists, under the project's lock, every dropped story
// no claim holds that has sandboxes: a dropped story is never released or
// landed, and its sandboxes were otherwise left for good (D-17). Only the
// stories that have sandboxes are asked about, and nothing is removed here:
// removing under the lock held every other command for as long as the
// removal took (perf F-5).
func droppedWithSandboxes(s *store.Store) []string {
	// The start read the checkout and the claims already, under the same lock.
	co, err := s.Checkout()
	if err != nil || co.Common == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(co.Common, filepath.FromSlash(store.SandboxesRel)))
	if err != nil || len(entries) == 0 {
		return nil
	}
	backlog, err := s.Backlog()
	holders, unread := s.Holders()
	if err != nil || unread != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		id := e.Name()
		story, ok := backlog.Find(id)
		if _, held := holders[id]; !ok || held || story.Status != model.StatusDropped {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// removeDropped removes the sandboxes of every dropped story no claim holds.
// Like release, it reads the holders again for each, so a story claimed
// again in between keeps its sandboxes.
func removeDropped(cmd *cobra.Command, s *store.Store) {
	for _, id := range droppedWithSandboxes(s) {
		releaseSandboxes(cmd, s, id)
	}
}

// removeDroppedAfterStart is removeDropped once start's lock is let go, where
// start listed a dropped story with sandboxes under it; the listing is read
// afresh, since the lock no longer holds what start read.
func removeDroppedAfterStart(cmd *cobra.Command, said *startSaid) {
	if len(said.dropped) == 0 {
		return
	}
	if s, _, err := openStore(cmd); err == nil {
		removeDropped(cmd, s)
	}
}

// removeSandboxes removes every sandbox of story id, each under its lock, and
// the story's directory where that leaves it empty.
func removeSandboxes(ctx context.Context, common, id string, clock store.Clock) {
	for _, sb := range sandboxesOf(common, id) {
		g, err := store.LockOn(sb.Path, "sandbox "+sb.Agent, clock)
		if err != nil {
			slog.Warn("sdlc could not remove "+sb.Path+"; sdlc doctor lists what is left", "path", sb.Path, "err", err)
			continue
		}
		removeWatched(ctx, sb.Path)
		g.Release()
	}
	_ = os.Remove(filepath.Join(common, filepath.FromSlash(store.SandboxesRel), id))
}
