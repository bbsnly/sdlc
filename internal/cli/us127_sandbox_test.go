package cli

// US-127 in process: `sdlc sandbox --agent <name> [--at base|now]` gives an
// agent working a held story one repository of its own for the story, made at
// the first call and reset by every later one (AC-1), listed by `sdlc status`
// (AC-2), and removed when the story lands, is released or is dropped, with
// `sdlc doctor` reporting one left behind (AC-3). Its own configuration turns
// git's fsmonitor off, and nothing sdlc runs starts a daemon where the person's
// global configuration turns it on (AC-4).
//
// The settled design these rows hold (DECISIONS.md): a sandbox lives at
// <git common dir>/sdlc/sandboxes/<ID>/<agent> (D-2), `--at now` takes the
// worktree as it is with what git ignores left out (D-3), a later call drops
// whatever the agent left (D-4), and the name is checked as a story id is,
// with sdlc: and sdlc- taken off (D-11). A state-changing command run inside a
// sandbox is refused (D-13, THREATS E-1).
//
// Everything here reads what a caller sees: what the commands print and how
// they exit, git's answers, and the files on disk. `sdlc status --json`
// names the sandboxes under "sandboxes", each with "agent" and "path"; that
// field is new API, chosen here. Helpers carry a us127 prefix.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
)

const (
	us127Session = "us127-session"
	us127Other   = "us127-session-other"
)

// us127Held is a repository whose US-001 is started in its worktree from
// us127Session, with a file the story committed after its base, a file the
// story deleted and committed, and a directory whose contents git ignores. It
// returns the main checkout, the worktree and the base the story was cut from.
func us127Held(t *testing.T) (main, wt, base string) {
	t.Helper()
	main = swRepository(t, wtStory{id: "US-001"}, wtStory{id: "US-002"})
	writeFile(t, main, "kept.txt", "kept at the base\n")
	writeFile(t, main, "gone.txt", "deleted by the story\n")
	writeFile(t, main, "ignored/.gitignore", "*\n!.gitignore\n")
	wtCommit(t, main, "files the sandbox is held to")
	base = swRev(t, main, "refs/heads/main")
	wt = swCheckStarted(t, main, "US-001", us127Session, swStarted(t, main, us127Session))
	swCommitFile(t, wt, "story.txt", "committed on the story\n", "the story's own commit")
	swGit(t, wt, "rm", "--quiet", "--", "gone.txt")
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", "the story deletes a file")
	return main, wt, base
}

// us127Common is the repository's git common directory, which every checkout
// of it shares.
func us127Common(t *testing.T, dir string) string {
	t.Helper()
	common := swGit(t, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if resolved, err := filepath.EvalSymlinks(common); err == nil {
		common = resolved
	}
	return common
}

// us127Place is where D-2 puts the sandbox of story id and agent.
func us127Place(t *testing.T, dir, id, agent string) string {
	t.Helper()
	return filepath.Join(us127Common(t, dir), "sdlc", "sandboxes", id, agent)
}

// us127Sandbox runs `sdlc sandbox` in dir from session, which has to work and
// print one absolute path, a newline and nothing else.
func us127Sandbox(t *testing.T, dir, session string, args ...string) string {
	t.Helper()
	r := wtMust(t, dir, session, "", append([]string{"sandbox"}, args...)...)
	path := strings.TrimSuffix(r.stdout, "\n")
	if path == "" || strings.Contains(path, "\n") || !strings.HasSuffix(r.stdout, "\n") || !filepath.IsAbs(path) {
		t.Fatalf("sdlc sandbox %s printed %q, want one absolute path and a newline", strings.Join(args, " "), r.stdout)
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		t.Fatalf("sdlc sandbox %s printed %s, which is not a directory: %v", strings.Join(args, " "), path, err)
	}
	return path
}

// us127Content is a file's content in dir, or "<absent>".
func us127Content(t *testing.T, dir, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "<absent>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// us127Holds holds a sandbox to the files given, each with its content or
// "<absent>".
func us127Holds(t *testing.T, what, sandbox string, want map[string]string) {
	t.Helper()
	for rel, body := range want {
		if got := us127Content(t, sandbox, rel); got != body {
			t.Errorf("%s: the sandbox has %s as %q, want %q", what, rel, got, body)
		}
	}
}

// us127Bytes is a file's bytes, or nil where it is not there.
func us127Bytes(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return raw
}

// us127Listed is `sdlc status --json`'s sandboxes in dir, by agent.
func us127Listed(t *testing.T, dir, session string) map[string][]string {
	t.Helper()
	var status struct {
		Sandboxes []struct {
			Agent string `json:"agent"`
			Path  string `json:"path"`
		} `json:"sandboxes"`
	}
	r := wtMust(t, dir, session, "", "status", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &status); err != nil {
		t.Fatalf("status --json is not JSON: %v\n%s", err, r.stdout)
	}
	listed := map[string][]string{}
	for _, s := range status.Sandboxes {
		listed[s.Agent] = append(listed[s.Agent], s.Path)
	}
	return listed
}

// us127Gone holds a story's sandboxes to having been removed, every one.
func us127Gone(t *testing.T, what, main, id string) {
	t.Helper()
	dir := filepath.Join(us127Common(t, main), "sdlc", "sandboxes", id)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("%s: %s still holds the sandboxes of %s: %v", what, dir, id, names)
	}
}

func TestUS127AC1ASandboxHoldsTheWorktreeAsItIsNowSharesItsObjectsAndLiesOutsideEveryCheckout(t *testing.T) {
	t.Parallel()
	main, wt, base := us127Held(t)
	writeFile(t, wt, "kept.txt", "changed and not committed\n")
	writeFile(t, wt, "new.txt", "added and not committed\n")
	writeFile(t, wt, "ignored/build.out", "what git ignores\n")
	staged := swGitRaw(t, wt, "diff", "--cached", "--name-only")
	mainConfig := us127Bytes(t, filepath.Join(us127Common(t, main), "config"))
	global := os.Getenv("GIT_CONFIG_GLOBAL")
	globalConfig := us127Bytes(t, global)

	path := us127Sandbox(t, wt, us127Session, "--agent", "sdet")

	if want := us127Place(t, main, "US-001", "sdet"); !config.SamePath(path, want) {
		t.Errorf("AC-1 the sandbox is at %s, want %s (D-2)", path, want)
	}
	us127Holds(t, "AC-1 --at now, the default", path, map[string]string{
		"kept.txt":          "changed and not committed\n",
		"new.txt":           "added and not committed\n",
		"story.txt":         "committed on the story\n",
		"gone.txt":          "<absent>",
		"ignored/build.out": "<absent>",
	})

	// It shares the main repository's objects: git reads them through its
	// alternates, and none of the base's is copied into its own store.
	alternates := strings.TrimSpace(us127Content(t, path, ".git/objects/info/alternates"))
	if alternates == "<absent>" || !config.SamePath(strings.Split(alternates, "\n")[0], filepath.Join(us127Common(t, main), "objects")) {
		t.Errorf("AC-1 the sandbox does not borrow the main repository's objects: alternates %q", alternates)
	}
	if _, err := os.Stat(filepath.Join(path, ".git", "objects", base[:2], base[2:])); err == nil {
		t.Errorf("AC-1 the base commit %s was copied into the sandbox's own objects", base)
	}
	packs, _ := filepath.Glob(filepath.Join(path, ".git", "objects", "pack", "*.pack"))
	if len(packs) > 0 {
		t.Errorf("AC-1 the sandbox holds packs of its own, copied from the main repository: %v", packs)
	}

	// Its own configuration turns fsmonitor off (AC-4) and gives it no
	// remote that a push could reach trunk through (THREATS T-3); the main
	// repository's and the global configuration are not touched.
	if got := swGit(t, path, "config", "--local", "--get", "core.fsmonitor"); got != "false" {
		t.Errorf("AC-4 the sandbox's own configuration has core.fsmonitor %q, want false", got)
	}
	if got := swGit(t, path, "remote"); got != "" {
		t.Errorf("T-3 the sandbox has remotes %q, want none", got)
	}
	if !bytes.Equal(mainConfig, us127Bytes(t, filepath.Join(us127Common(t, main), "config"))) {
		t.Error("AC-4 making the sandbox changed the main repository's configuration")
	}
	if !bytes.Equal(globalConfig, us127Bytes(t, global)) {
		t.Error("AC-4 making the sandbox changed the global git configuration")
	}

	// Outside trunk's working tree and the story's worktree, and nowhere git
	// lists as a checkout or reports as a change (THREATS E-2). The worktree's
	// own index is as it was.
	for _, checkout := range []string{main, wt} {
		if rel, err := filepath.Rel(checkout, path); err == nil && !strings.HasPrefix(rel, "..") && !strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			t.Errorf("AC-1 the sandbox %s is inside the working tree of %s", path, checkout)
		}
		if listed := swGitRaw(t, checkout, "status", "--porcelain", "--ignored", "--untracked-files=all"); strings.Contains(listed, "sandboxes") {
			t.Errorf("AC-1 git status in %s reports the sandbox:\n%s", checkout, listed)
		}
	}
	if slices.ContainsFunc(swWorktrees(t, main), func(p string) bool { return config.SamePath(p, path) }) {
		t.Errorf("E-2 git lists the sandbox %s as a working tree of the repository", path)
	}
	if got := swGitRaw(t, wt, "diff", "--cached", "--name-only"); got != staged {
		t.Errorf("AC-1 making the sandbox changed what the worktree has staged: %q, was %q", got, staged)
	}

	// The name is the agent's, however the runbook spells it (D-11).
	for _, spelt := range []string{"sdlc:sdet", "sdlc-sdet"} {
		if again := us127Sandbox(t, wt, us127Session, "--agent", spelt); !config.SamePath(again, path) {
			t.Errorf("AC-2 --agent %s gave %s, want the sdet sandbox %s", spelt, again, path)
		}
	}
}

func TestUS127AC1AC2ALaterCallReusesTheSandboxAndResetsItToTheStateAsked(t *testing.T) {
	t.Parallel()
	_, wt, _ := us127Held(t)
	writeFile(t, wt, "kept.txt", "changed and not committed\n")
	first := us127Sandbox(t, wt, us127Session, "--agent", "verifier", "--at", "now")

	// What an agent leaves: an edit, a file, ignored output, a commit and a
	// repository of its own inside the sandbox.
	writeFile(t, first, "kept.txt", "the agent's edit\n")
	writeFile(t, first, "left.txt", "the agent's file\n")
	writeFile(t, first, "ignored/build.out", "the agent's output\n")
	writeFile(t, first, "nested/inner.txt", "inside a repository the agent made\n")
	swGit(t, filepath.Join(first, "nested"), "init", "--quiet")
	// The nested repository has no commit, so git will not stage it: the
	// agent commits its own files and leaves the repository beside them.
	swGit(t, first, "add", "--", "kept.txt", "left.txt")
	swGit(t, first, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", "the agent's commit")

	writeFile(t, wt, "kept.txt", "changed again in the worktree\n")
	second := us127Sandbox(t, wt, us127Session, "--agent", "verifier")
	if !config.SamePath(second, first) {
		t.Fatalf("AC-1 the second call gave %s, want the same directory %s", second, first)
	}
	us127Holds(t, "AC-1 a second call, --at now by default", second, map[string]string{
		"kept.txt":          "changed again in the worktree\n",
		"story.txt":         "committed on the story\n",
		"left.txt":          "<absent>",
		"ignored/build.out": "<absent>",
		"nested/inner.txt":  "<absent>",
		"gone.txt":          "<absent>",
	})
	if _, err := os.Stat(filepath.Join(second, "nested")); err == nil {
		t.Error("AC-1 the repository the agent made in the sandbox is still there after the reset")
	}

	// At the base: the story's commits and what it has not committed are not
	// there, and what the base holds is.
	writeFile(t, second, "left.txt", "left again\n")
	atBase := us127Sandbox(t, wt, us127Session, "--agent", "verifier", "--at", "base")
	if !config.SamePath(atBase, first) {
		t.Fatalf("AC-1 --at base gave %s, want the same directory %s", atBase, first)
	}
	us127Holds(t, "AC-1 --at base", atBase, map[string]string{
		"kept.txt":  "kept at the base\n",
		"gone.txt":  "deleted by the story\n",
		"story.txt": "<absent>",
		"left.txt":  "<absent>",
	})

	// And back to now, the same directory again.
	if again := us127Sandbox(t, wt, us127Session, "--agent", "verifier"); !config.SamePath(again, first) {
		t.Fatalf("AC-1 the fourth call gave %s, want %s", again, first)
	}
	us127Holds(t, "AC-1 --at now after --at base", first, map[string]string{
		"kept.txt":  "changed again in the worktree\n",
		"story.txt": "committed on the story\n",
		"gone.txt":  "<absent>",
	})

	// One sandbox for the agent however often it is asked for (AC-2).
	if got := us127Listed(t, wt, us127Session)["verifier"]; len(got) != 1 || !config.SamePath(got[0], first) {
		t.Errorf("AC-2 status --json lists the verifier's sandboxes as %v, want the one at %s", got, first)
	}
}

func TestUS127AC2StatusListsTheStorysSandboxesByAgentWithTheirPaths(t *testing.T) {
	t.Parallel()
	_, wt, _ := us127Held(t)
	if got := us127Listed(t, wt, us127Session); len(got) != 0 {
		t.Errorf("AC-2 status --json lists sandboxes %v before any was asked for", got)
	}
	sdet := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	verifier := us127Sandbox(t, wt, us127Session, "--agent", "verifier", "--at", "base")
	us127Sandbox(t, wt, us127Session, "--agent", "sdlc:sdet")

	listed := us127Listed(t, wt, us127Session)
	if len(listed) != 2 {
		t.Errorf("AC-2 status --json lists sandboxes for %d agents, want 2: %v", len(listed), listed)
	}
	for agent, path := range map[string]string{"sdet": sdet, "verifier": verifier} {
		if got := listed[agent]; len(got) != 1 || !config.SamePath(got[0], path) {
			t.Errorf("AC-2 status --json lists %s's sandboxes as %v, want the one at %s", agent, got, path)
		}
	}
	prose := wtMust(t, wt, us127Session, "", "status").stdout
	for agent, path := range map[string]string{"sdet": sdet, "verifier": verifier} {
		said := false
		for line := range strings.Lines(prose) {
			if strings.Contains(line, agent) && (strings.Contains(line, path) || strings.Contains(line, filepath.ToSlash(path))) {
				said = true
			}
		}
		if !said {
			t.Errorf("AC-2 sdlc status has no line naming %s with its sandbox %s:\n%s", agent, path, prose)
		}
	}
}

// THREATS T-1: the name becomes a directory sdlc later resets and removes, so
// a name that is not one a story id could be is refused before anything is
// made, and so is a state the sandbox cannot be held at.
func TestUS127AC1ANameThatCannotBeAStoryIDOrAnUnknownStateIsRefusedAndMakesNothing(t *testing.T) {
	t.Parallel()
	main, wt, _ := us127Held(t)
	root := filepath.Join(us127Common(t, main), "sdlc", "sandboxes")
	// The command is there and takes a good name, so what follows is refused
	// for the name or the state and not for want of the command.
	good := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	for _, args := range [][]string{
		{"--agent", ""},
		{"--agent", "../escape"},
		{"--agent", "../../claims"},
		{"--agent", "a/b"},
		{"--agent", `a\b`},
		{"--agent", ".."},
		{"--agent", "."},
		{"--agent", filepath.Join(t.TempDir(), "elsewhere")},
		{"--agent", "C:x"},
		{"--agent", "with space"},
		{"--agent", strings.Repeat("a", 300)},
		{"--agent", "sdet", "--at", "head"},
		{"--agent", "sdet", "--at", ""},
		{},
	} {
		r := wtRun(t, wt, us127Session, "", append([]string{"sandbox"}, args...)...)
		if r.code == 0 {
			t.Errorf("T-1 sdlc sandbox %q went ahead:\n%s", args, r.stdout)
		}
		if r.stdout != "" {
			t.Errorf("T-1 sdlc sandbox %q printed on stdout: %q", args, r.stdout)
		}
		if !strings.Contains(r.stderr, "SDLC-E") {
			t.Errorf("T-1 sdlc sandbox %q was refused without a code:\n%s", args, r.stderr)
		}
	}
	var made []string
	_ = filepath.WalkDir(filepath.Dir(root), func(p string, _ fs.DirEntry, err error) error {
		if err == nil && p != filepath.Dir(root) && !strings.HasPrefix(p, filepath.Join(filepath.Dir(root), "claims")) &&
			!strings.HasPrefix(p, filepath.Join(filepath.Dir(root), "commits")) && !strings.HasPrefix(p, filepath.Join(filepath.Dir(root), "codemap")) {
			made = append(made, p)
		}
		return nil
	})
	for _, p := range made {
		if strings.HasPrefix(p, root) && p != root && p != filepath.Join(root, "US-001") && !strings.HasPrefix(p, good) {
			t.Errorf("T-1 a refused name left %s behind", p)
		}
	}
	for _, p := range []string{filepath.Join(filepath.Dir(root), "escape"), filepath.Join(filepath.Dir(root), "a")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("T-1 a refused name made %s", p)
		}
	}
}

func TestUS127AC1ASandboxIsOnlyForAStoryThisCheckoutHolds(t *testing.T) {
	t.Parallel()
	main := swRepository(t, wtStory{id: "US-001"})
	r := wtRun(t, main, us127Session, "", "sandbox", "--agent", "sdet")
	if r.code == 0 || !strings.Contains(r.stderr, "SDLC-E") {
		t.Errorf("AC-1 sdlc sandbox with no story held exited %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(us127Common(t, main), "sdlc", "sandboxes")); err == nil {
		t.Error("AC-1 a sandbox refused for want of a held story left the sandboxes directory behind")
	}
	// Once the story is held, the same call works: it was refused for the hold.
	wt := swCheckStarted(t, main, "US-001", us127Session, swStarted(t, main, us127Session))
	us127Sandbox(t, wt, us127Session, "--agent", "sdet")
}

// THREATS E-1 and D-13: a sandbox holds a copy of the project, its
// configuration included, and is never a loop of its own.
func TestUS127E1AStoryCannotBeStartedInsideASandbox(t *testing.T) {
	t.Parallel()
	main, wt, _ := us127Held(t)
	path := us127Sandbox(t, wt, us127Session, "--agent", "implementer")
	backlog := wtRead(t, filepath.Join(main, "user_stories.json"))
	r := wtRun(t, path, us127Session, "", "start", "US-002")
	if r.code == 0 {
		t.Errorf("E-1 sdlc start inside the sandbox went ahead:\n%s", r.stdout)
	}
	for _, rel := range []string{".sdlc/worktrees/US-002", ".sdlc/state/active"} {
		if _, err := os.Stat(filepath.Join(path, filepath.FromSlash(rel))); err == nil {
			t.Errorf("E-1 sdlc start inside the sandbox made %s there", rel)
		}
	}
	if got := wtRead(t, filepath.Join(main, "user_stories.json")); got != backlog {
		t.Error("E-1 sdlc start inside the sandbox changed the backlog")
	}
}

// us127Released is a repository whose US-001 was started in its worktree
// from us127Session, given a sandbox for the sdet and one for the verifier,
// and stopped by a person, and whose US-002 is held in its own worktree from
// us127Other with a sandbox for the sdet. US-003 is left for the next start
// to pick, so that a start after US-001 is dropped has a story to begin.
func us127Released(t *testing.T) (main string) {
	t.Helper()
	main = swRepository(t, wtStory{id: "US-001"}, wtStory{id: "US-002"}, wtStory{id: "US-003"})
	wt := swCheckStarted(t, main, "US-001", us127Session, swStarted(t, main, us127Session))
	us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	us127Sandbox(t, wt, us127Session, "--agent", "verifier", "--at", "base")
	other := swCheckStarted(t, main, "US-002", us127Other, swStarted(t, main, us127Other))
	us127Sandbox(t, other, us127Other, "--agent", "sdet")
	wtMust(t, wt, "", "", "stop")
	return main
}

func TestUS127AC3ReleaseRemovesEverySandboxOfTheStoryAndNoOther(t *testing.T) {
	t.Parallel()
	main := us127Released(t)
	kept := us127Place(t, main, "US-002", "sdet")
	r := wtMust(t, main, "", "", "release", "US-001", "--reason", "taken up elsewhere")
	if strings.Contains(strings.ToLower(r.stdout), "could not") {
		t.Errorf("AC-3 release said something failed:\n%s", r.stdout)
	}
	us127Gone(t, "AC-3 after sdlc release", main, "US-001")
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("AC-3 releasing US-001 removed US-002's sandbox %s: %v", kept, err)
	}
}

func TestUS127AC3ADroppedStoryLosesItsSandboxesAtTheNextStart(t *testing.T) {
	t.Parallel()
	main := us127Released(t)
	wtSetStatus(t, main, "US-001", model.StatusDropped)
	wtCommit(t, main, "drop US-001")
	kept := us127Place(t, main, "US-002", "sdet")
	wtMust(t, main, "", "", "start", "--json")
	us127Gone(t, "AC-3 after the dropped story's next start", main, "US-001")
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("AC-3 dropping US-001 removed US-002's sandbox %s: %v", kept, err)
	}
}

func TestUS127AC3TheLandingRemovesEverySandboxOfTheStoryWithItsWorktree(t *testing.T) {
	t.Parallel()
	main, wt, _ := ldWalkedFrom(t, ldWalk{finished: true, bookkept: true})
	us127Sandbox(t, wt, ldSession, "--agent", "sdet")
	us127Sandbox(t, wt, ldSession, "--agent", "verifier", "--at", "base")
	tip := swRev(t, wt, "HEAD")
	ldLanded(t, main, wt, tip)
	us127Gone(t, "AC-3 after the landing", main, "US-001")
	if _, err := os.Stat(wt); err == nil {
		t.Errorf("AC-3 the landed story's worktree %s is still there", wt)
	}
	if swListed(t, main, wt) {
		t.Errorf("AC-3 git still lists the landed story's worktree %s", wt)
	}
}

// A sandbox that cannot be removed is reported through internal/logging, which
// a process sends to stderr, and the release is otherwise what it is where the
// removal works. Not parallel: the log is the process's default logger,
// caught here for the length of the command.
func TestUS127AC3ASandboxThatCannotBeRemovedIsLoggedAndChangesNothingElse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory's mode does not stop what is in it being removed on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root removes a directory whatever its mode")
	}
	release := func(locked bool) (main string, r result, log string) {
		main = us127Released(t)
		sandbox := us127Place(t, main, "US-001", "sdet")
		if locked {
			writeFile(t, sandbox, "locked/held.txt", "cannot be removed\n")
			if err := os.Chmod(filepath.Join(sandbox, "locked"), 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Join(sandbox, "locked"), 0o755) })
		}
		var caught bytes.Buffer
		was := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&caught, &slog.HandlerOptions{Level: slog.LevelInfo})))
		r = wtRun(t, main, "", "", "release", "US-001", "--reason", "taken up elsewhere")
		slog.SetDefault(was)
		return main, r, caught.String()
	}
	cleanMain, clean, _ := release(false)
	lockedMain, locked, log := release(true)

	if clean.code != 0 || locked.code != 0 {
		t.Fatalf("AC-3 release exited %d where the sandbox was removed and %d where it could not be:\n%s%s",
			clean.code, locked.code, locked.stdout, locked.stderr)
	}
	if got, want := strings.ReplaceAll(locked.stdout, lockedMain, "<main>"), strings.ReplaceAll(clean.stdout, cleanMain, "<main>"); got != want {
		t.Errorf("AC-3 a sandbox that could not be removed changed what release printed:\n%s\nwant\n%s", got, want)
	}
	sandbox := us127Place(t, lockedMain, "US-001", "sdet")
	if !strings.Contains(log, sandbox) && !strings.Contains(log, filepath.ToSlash(sandbox)) {
		t.Errorf("AC-3 the sandbox that could not be removed, %s, is not in what release logged:\n%s", sandbox, log)
	}
	if _, err := os.Stat(us127Place(t, lockedMain, "US-001", "verifier")); err == nil {
		t.Error("AC-3 one sandbox that could not be removed kept the story's other sandbox from being removed")
	}
	if _, err := os.Stat(us127Place(t, lockedMain, "US-002", "sdet")); err != nil {
		t.Errorf("AC-3 a release that could not remove a sandbox removed another story's: %v", err)
	}
}

func TestUS127AC3DoctorReportsASandboxLeftByAStoryNoLongerHeldAndSaysHowToRemoveIt(t *testing.T) {
	t.Parallel()
	main, wt, _ := us127Held(t)
	held := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	left := us127Place(t, main, "US-002", "verifier")
	writeFile(t, left, "README.md", "left behind\n")

	var doc struct {
		Checks []check `json:"checks"`
	}
	r := wtRun(t, main, "", "", "doctor", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("doctor --json is not JSON: %v\n%s", err, r.stdout)
	}
	names := func(text, path string) bool {
		return strings.Contains(text, path) || strings.Contains(text, filepath.ToSlash(path))
	}
	reported := false
	for _, c := range doc.Checks {
		said := c.Detail + "\n" + c.Fix
		if names(said, left) {
			reported = true
			if c.State == stateOK {
				t.Errorf("AC-3 doctor names the sandbox left by US-002 and calls it ok: %+v", c)
			}
			if strings.TrimSpace(c.Fix) == "" || !strings.Contains(strings.ToLower(c.Fix), "remov") && !strings.Contains(c.Fix, "rm ") {
				t.Errorf("AC-3 doctor does not say how to remove the sandbox left by US-002: %+v", c)
			}
		}
		if names(said, held) && c.State != stateOK {
			t.Errorf("AC-3 doctor reports the sandbox of US-001, which is held: %+v", c)
		}
	}
	if !reported {
		t.Errorf("AC-3 doctor does not report the sandbox left by US-002 at %s:\n%s", left, r.stdout)
	}
	if prose := wtRun(t, main, "", "", "doctor").stdout; !names(prose, left) {
		t.Errorf("AC-3 sdlc doctor does not name the sandbox left by US-002:\n%s", prose)
	}
}
