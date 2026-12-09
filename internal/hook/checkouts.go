package hook

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strings"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/pathrules"
	"github.com/bbsnly/sdlc/internal/shellpolicy"
	"github.com/bbsnly/sdlc/internal/store"
)

// place is where a loop project sits among its repository's checkouts, found
// once per call from git's own files and never from git's variables, which
// name a directory anybody can make.
type place struct {
	project string
	co      config.Checkout
	// err is why the main checkout, where the backlog and the story records
	// are kept, could not be found.
	err error
	// read is each story record read in this call. The rules for one command
	// ask for the record five times, and it does not change while the command
	// is judged.
	read map[string]recordRead
	// reads is what the call has read of the loop's files, shared with every
	// store the call opens; configs is each configuration file the call has
	// loaded, by the directory it is the configuration of. One hook call
	// loaded the configuration at six sites and read the record at two, and
	// each site read the file again (US-129, AC-5).
	reads   *store.Reads
	configs map[string]configRead
}

type recordRead struct {
	record *model.Record
	found  bool
	err    error
}

type configRead struct {
	cfg config.Config
	err error
}

// placeOf is callReads.placeOf for a call of its own: the tests' way in, and
// the paths that place another project than the call's.
func placeOf(project string) place { return newCallReads().placeOf(project) }

// callReads is what one hook call has read, shared between the decision and
// the recording of the event once the answer is out, which RunHosted runs one
// after the other: without it the Stop guard and the trace each placed the
// project and loaded the configuration (US-129, AC-5). It is made by
// RunHosted and carried on the clock, so neither run nor decideStop, which
// the tests call, takes it as a parameter.
type callReads struct {
	reads   *store.Reads
	configs map[string]configRead
	placed  map[string]place
}

func newCallReads() *callReads {
	return &callReads{reads: store.NewReads(), configs: map[string]configRead{}, placed: map[string]place{}}
}

// placeOf is where project sits among its repository's checkouts, found once
// in the call.
func (c *callReads) placeOf(project string) place {
	if c == nil {
		return newCallReads().placeOf(project)
	}
	if pl, ok := c.placed[project]; ok {
		return pl
	}
	co, err := config.FindCheckout(project)
	pl := place{project: project, co: co, err: err, read: map[string]recordRead{}, reads: c.reads, configs: c.configs}
	c.placed[project] = pl
	return pl
}

// config is loadConfig for root, read once in this call.
func (pl place) config(root string) (config.Config, error) {
	if c, ok := pl.configs[root]; ok {
		return c.cfg, c.err
	}
	cfg, err := loadConfig(root)
	if pl.configs != nil {
		pl.configs[root] = configRead{cfg, err}
	}
	return cfg, err
}

// store opens the store for the project with cfg, sharing what the call has
// read.
func (pl place) store(cfg config.Config) *store.Store {
	return store.NewIn(&config.Project{Root: pl.project, Config: cfg}, pl.co, pl.err).Reading(pl.reads).ReadingConfigs(pl.config)
}

// records is the directory the backlog and the story records are kept under:
// the main checkout, and false where it could not be found. A linked
// worktree's own copy of them, checked out by git, is not the story's record,
// and reading it there was failing open onto whatever the copy said.
func (pl place) records() (string, bool) {
	switch {
	case pl.err != nil:
		return "", false
	case pl.co.Linked():
		return pl.co.Main, true
	}
	return pl.project, true
}

// record reads the story's record from where it is kept. found is false where
// the main checkout could not be found; err is the record's own failure.
func (pl place) record(story string) (record *model.Record, found bool, err error) {
	if r, ok := pl.read[story]; ok {
		return r.record, r.found, r.err
	}
	record, found, err = pl.readRecord(story)
	if pl.read != nil {
		pl.read[story] = recordRead{record, found, err}
	}
	return record, found, err
}

func (pl place) readRecord(story string) (record *model.Record, found bool, err error) {
	dir, found := pl.records()
	if !found {
		return nil, false, nil
	}
	raw, err := pl.reads.File(filepath.Join(dir, ".sdlc", "stories", story, model.RecordFile))
	if err != nil {
		return nil, true, err
	}
	record = new(model.Record)
	if err := model.DecodeRecord(raw, record); err != nil {
		return nil, true, err
	}
	return record, true, nil
}

// noMainCheckout is what the rules that read the story's record say where the
// main checkout could not be found.
const noMainCheckout = "the repository's main checkout, where the story's record is kept, could not be " +
	"found, so no gate can be shown to have passed (`sdlc doctor` says why)"

// landings says where a word of a shell command lands among the project's
// repository's other checkouts, for shellpolicy.State.Shared. It is nil where
// the project is its repository's only checkout, which is then held exactly as
// it always was.
//
// A checkout is found by walking up from where the word lands to a directory
// whose .git belongs to this repository, not by listing the worktrees: a list
// has an end a session could add worktrees to get past, and costs a read per
// entry on every call. Every such directory the walk passes counts, and a .git
// that does not belong -- a repository nested in a checkout, vendored or made
// with `git init` over the main checkout's .sdlc as a decoy -- is walked past.
type landings struct {
	resolver pathrules.Resolver
	project  string
	// own is the project's own git directory, where it is outside the project.
	own        string
	candidates []string
	// unplaced is a project whose .git leads to nothing that could be read,
	// where every word outside it might be the main checkout's.
	unplaced bool
	belong   map[string]bool
	// there is whether each directory a walk started from is on disk.
	there map[string]bool
	// story is the held story, whose own sandboxes are the agents'
	// workspace, and common the repository's common git directory: see
	// sandbox.go. warn tells the session why a sandbox is not one.
	story, common string
	warn          func(string)
	ownSandboxes  *string
	reconfig      map[string]bool
	// forgedAt is forged's answer for each path asked.
	forgedAt map[string]bool
}

// holding is l for a call working story, whose own sandboxes it lands as
// the agents' workspace.
func (l *landings) holding(story string, warn func(string)) *landings {
	if l != nil {
		l.story, l.warn = story, warn
	}
	return l
}

func newLandings(pl place, resolver pathrules.Resolver) *landings {
	candidates, readable := pl.co.Candidates()
	if !pl.co.Pointer() && !pl.co.HasWorktrees() {
		return nil
	}
	l := &landings{resolver: resolver, project: resolver.Root(), candidates: candidates,
		unplaced: !readable, belong: map[string]bool{}, there: map[string]bool{},
		common: pl.co.Common, reconfig: map[string]bool{}, forgedAt: map[string]bool{}}
	if pl.co.GitDir != "" {
		if _, inside := pathrules.Within(l.project, pl.co.GitDir); !inside {
			l.own = pl.co.GitDir
		}
	}
	return l
}

// land is where word lands, relative to the project, where it does not land in
// the project itself. It is asked two ways, and either answer being another
// checkout's is enough to refuse: links followed before `..` is taken apart,
// as a POSIX filesystem does, and `..` taken apart by name before links are
// followed, as most of Windows does. The second is asked everywhere, because
// Place takes apart by name whatever follows a directory that is not there
// yet: with `mkdir -p d` earlier in the command, `d/../lnk/x` reached another
// checkout through lnk, and the first reading never followed it.
func (l *landings) land(word string) []shellpolicy.Landing {
	word, ok := expandHome(word)
	if !ok || word == "" {
		return nil
	}
	var out []shellpolicy.Landing
	for _, abs := range l.readings(word) {
		out = append(out, l.at(abs)...)
	}
	return out
}

// readings is where a path lands, read both of the ways land reads a word.
func (l *landings) readings(word string) []string {
	word = filepath.FromSlash(word)
	abs, ok := l.resolver.Place(word)
	if !ok {
		return nil
	}
	out := []string{abs}
	if lexical, ok := pathrules.Abs(l.resolver.Root(), word); ok {
		if cleaned, ok := l.resolver.Place(filepath.Clean(lexical)); ok && cleaned != abs {
			out = append(out, cleaned)
		}
	}
	return out
}

// nestedCheckout reports whether a file tool's path is in another checkout of
// the project's repository nested inside the project: a story's worktree under
// .sdlc/worktrees, or one a person made there. Judged as the project's own, a
// file there was under .sdlc, where the main conversation may write and no
// freeze of the project's reaches, and another story's code, frozen tests and
// loop state were all writable (THREATS T7).
//
// The path is read as a shell word is, through links and by name, so that a
// link in the project leading into a worktree is caught too. A relative path
// is read against the project and against where the call runs, which a file
// tool may mean either of.
func nestedCheckout(pl place, path, cwd string) bool {
	if path == "" {
		return false
	}
	l := newLandings(pl, pathrules.NewResolver(pl.project))
	if l == nil {
		return false
	}
	words := []string{path}
	if !filepath.IsAbs(path) && cwd != "" {
		words = append(words, filepath.Join(cwd, path))
	}
	for _, word := range words {
		for _, abs := range l.readings(word) {
			if _, inside := pathrules.Within(l.project, abs); inside && len(l.walk(abs, l.project, nil)) > 0 {
				return true
			}
		}
	}
	return false
}

func (l *landings) at(abs string) []shellpolicy.Landing {
	var out []shellpolicy.Landing
	if _, inside := pathrules.Within(l.project, abs); inside {
		// The project's own words are Resolve's; only a checkout nested
		// inside it, as a worktree under .sdlc can be, is looked for.
		return l.walk(abs, l.project, out)
	}
	if l.unplaced {
		return append(out, shellpolicy.Landing{Rel: filepath.ToSlash(abs)})
	}
	if lands, ok := l.sandboxed(abs); ok {
		return lands
	}
	if l.own != "" {
		if rel, inside := pathrules.Within(l.own, abs); inside {
			return append(out, shellpolicy.Landing{Rel: path.Join(".git", rel), Own: true})
		}
	}
	for _, c := range l.candidates {
		if rel, inside := pathrules.Within(c, abs); inside {
			out = append(out, shellpolicy.Landing{Rel: path.Join(".git", rel)})
		}
	}
	// A git directory of this repository under another name, which --git-dir,
	// GIT_DIR or GIT_COMMON_DIR can give git from anywhere: a directory with
	// HEAD and a commondir naming the main .git took a commit onto the story's
	// branch from a sandbox, and `update-ref` moved trunk from another
	// repository (US-127, verifier F-8).
	if d := l.deepest(abs); len(out) == 0 && l.forged(d) {
		rel, _ := pathrules.Within(d, abs)
		out = append(out, shellpolicy.Landing{Rel: path.Join(".git", rel)})
	}
	return l.walk(abs, "", out)
}

// walk adds a landing for every directory from abs up to stop, not including
// it, that is a checkout of this repository. Only a directory that is there
// can be one, so the walk starts at the deepest part of abs on disk.
func (l *landings) walk(abs, stop string, out []shellpolicy.Landing) []shellpolicy.Landing {
	for dir := l.deepest(abs); ; {
		if stop != "" {
			if rel, inside := pathrules.Within(stop, dir); inside && rel == "." {
				break
			}
		}
		if l.belongs(dir) {
			rel, _ := pathrules.Within(dir, abs)
			out = append(out, shellpolicy.Landing{Rel: rel})
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return out
}

// deepest is the deepest part of abs that is on disk, found down from the root
// with each directory asked once. Walked up from where it landed, every word
// asked each directory it named for its git directory, and 2,500 words naming
// nothing on disk were 2,500 more questions. A directory that could not be
// asked for a reason other than not being there is taken to be there, and is
// asked as before.
func (l *landings) deepest(abs string) string {
	volume := filepath.VolumeName(abs)
	parts := strings.FieldsFunc(abs[len(volume):], func(r rune) bool { return r == '/' || r == filepath.Separator })
	sep := string(filepath.Separator)
	existing := volume + sep
	for _, part := range parts {
		next := existing + part
		there, asked := l.there[next]
		if !asked {
			_, err := os.Lstat(next)
			there = !errors.Is(err, fs.ErrNotExist)
			l.there[next] = there
		}
		if !there {
			break
		}
		existing = next + sep
	}
	if len(existing) > len(volume)+1 {
		existing = strings.TrimSuffix(existing, sep)
	}
	return existing
}

// belongs reports whether dir is a checkout of this repository: its .git is a
// candidate common git directory, leads to one, or leads to a worktree's
// directory inside one that leads back to it. The way back is asked for
// because a .git file anybody can write says where it leads, and only git
// writes the worktree's own entry.
func (l *landings) belongs(dir string) bool {
	if b, seen := l.belong[dir]; seen {
		return b
	}
	b := l.decide(dir)
	l.belong[dir] = b
	return b
}

func (l *landings) decide(dir string) bool {
	dotgit := filepath.Join(dir, ".git")
	info, err := os.Stat(dotgit)
	switch {
	case err != nil:
		return false
	case info.IsDir():
		return l.candidate(dotgit) || l.commonOf(dotgit)
	}
	gitdir, ok := config.GitdirOf(dotgit)
	if !ok {
		return false
	}
	if l.candidate(gitdir) {
		return true
	}
	_, inside := pathrules.Within(l.project, dir)
	if parent := filepath.Dir(gitdir); filepath.Base(parent) != "worktrees" || !l.candidate(filepath.Dir(parent)) {
		// Outside the project, a .git file leading to a git directory of this
		// repository under another name is a checkout of it: `git -C <dir>
		// update-ref` moves this repository's branches. Inside, the way back
		// is asked for, as below.
		return !inside && !l.inCandidate(gitdir) && l.forged(gitdir)
	}
	raw, err := os.ReadFile(filepath.Join(gitdir, "gitdir"))
	if err != nil {
		return false
	}
	back := filepath.FromSlash(strings.TrimSpace(string(raw)))
	if !filepath.IsAbs(back) {
		back = filepath.Join(gitdir, back)
	}
	if config.SamePath(back, dotgit) {
		return true
	}
	// A worktree a person moved by hand still commits into this repository:
	// its .git leads here, and git's way back names where it was, where there
	// is nothing now. Outside the project that is enough, because a checkout
	// found there only adds refusals. A pointer copied out of a worktree that
	// is still where git says is not that worktree; and inside the project the
	// way back is always asked for, because a .git anybody wrote there would
	// otherwise make the session's own frozen tests another checkout's.
	return !inside && !exists(back)
}

// commonOf reports whether a .git directory is a git directory by git's own
// test, HEAD with objects or a commondir, whose commondir leads to this
// repository's: git then commits into it, though the directory is not one
// git made for a worktree (US-127 12.5). A relative commondir is read against
// the .git directory, as git reads it. Not asked of a gitfile's gitdir.
func (l *landings) commonOf(dotgit string) bool {
	common, ok := commonDirOf(dotgit)
	return ok && l.candidate(common)
}

// commonDirOf is the common git directory of a directory holding HEAD: where
// its commondir leads, or the directory itself where it has none; false
// where it holds no HEAD.
func commonDirOf(gitdir string) (string, bool) {
	if !exists(filepath.Join(gitdir, "HEAD")) {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if err != nil {
		return gitdir, true
	}
	common := filepath.FromSlash(strings.TrimSpace(string(raw)))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitdir, common)
	}
	return filepath.Clean(common), true
}

// forgedDir reports whether a directory given to git as its git directory
// keeps this repository's branches: its commondir leads to this repository's
// common git directory, or its common directory's refs, or a part of them,
// are a link into one of this repository's git directories. Asked only of a
// directory a command gives git by hand, which need not be called .git, so
// the protected-path rule, which keeps the shell from writing a .git, does
// not keep it from being made.
func (l *landings) forgedDir(gitdir string) bool {
	common, ok := commonDirOf(gitdir)
	return ok && (l.candidate(common) || l.refsLead(common))
}

// maxRefEntries bounds how many entries of a git directory's refs refsLead
// reads. Past it the refs count as leading: a git directory given to git by
// hand with more loose refs than that is not one an agent makes.
const maxRefEntries = 4096

// refsLead reports whether a git directory's refs, or a directory or file in
// them, is a link into one of this repository's git directories: git writes
// a branch through the link, so `git --git-dir=<dir> update-ref` moved the
// branch where the link leads.
func (l *landings) refsLead(gitdir string) bool {
	refs := filepath.Join(gitdir, "refs")
	seen := 0
	lead := false
	_ = filepath.WalkDir(refs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// No refs, or a part that cannot be listed, is passed over.
			return filepath.SkipDir
		}
		if seen++; seen > maxRefEntries {
			lead = true
			return filepath.SkipAll
		}
		if d.Type()&fs.ModeSymlink != 0 && l.inCandidate(p) {
			lead = true
			return filepath.SkipAll
		}
		return nil
	})
	return lead
}

// inCandidate reports whether p, its links followed, lies in one of this
// repository's git directories.
func (l *landings) inCandidate(p string) bool {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	for _, c := range l.candidates {
		if _, inside := pathrules.Within(c, p); inside {
			return true
		}
	}
	return false
}

// maxGitfile bounds what forged reads of a file to find whether it is a .git
// file: the line git reads is a path.
const maxGitfile = 4096

// forged reports whether p, given to git as its git directory by --git-dir,
// GIT_DIR or GIT_COMMON_DIR, is one of this repository's under another name:
// a directory forgedDir counts, or a .git file leading into one of the
// repository's git directories or to such a directory. Asked once for each p.
func (l *landings) forged(p string) bool {
	if f, seen := l.forgedAt[p]; seen {
		return f
	}
	if l.forgedAt == nil {
		l.forgedAt = map[string]bool{}
	}
	f := false
	if info, err := os.Stat(p); err == nil {
		switch {
		case info.IsDir():
			f = l.forgedDir(p)
		case info.Mode().IsRegular():
			if gitdir, ok := gitfileOf(p); ok {
				f = l.inCandidate(gitdir) || l.forgedDir(gitdir)
			}
		}
	}
	l.forgedAt[p] = f
	return f
}

// gitfileOf is the git directory a .git file at p names, read from its first
// line alone, and whether it names one.
func gitfileOf(p string) (string, bool) {
	f, err := os.Open(p)
	if err != nil {
		return "", false
	}
	head, err := io.ReadAll(io.LimitReader(f, maxGitfile))
	_ = f.Close()
	if err != nil {
		return "", false
	}
	line, _, _ := strings.Cut(string(head), "\n")
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
	gitdir = filepath.FromSlash(strings.TrimSpace(gitdir))
	if !ok || gitdir == "" {
		return "", false
	}
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(filepath.Dir(p), gitdir)
	}
	return filepath.Clean(gitdir), true
}

func (l *landings) candidate(p string) bool {
	for _, c := range l.candidates {
		if config.SamePath(c, p) {
			return true
		}
	}
	return false
}

// expandHome is word with a leading ~ read as the shell reads it, and false
// where the home it names cannot be found.
func expandHome(word string) (string, bool) {
	// The shell expands ~ before the command sees it. Read as a directory
	// called ~ in the repository, the user's own ~/.claude was the project's.
	rest, ok := strings.CutPrefix(word, "~")
	if !ok {
		return word, true
	}
	if rest == "" || rest[0] == '/' {
		home, err := os.UserHomeDir()
		if err != nil {
			// Somebody's home, even when HOME is not set to say where.
			return "", false
		}
		return filepath.ToSlash(home) + rest, true
	}
	name, after, named := strings.Cut(rest, "/")
	if !named {
		return word, true
	}
	// `~someone/.claude` is someone's home, not the project's; but the
	// someone can be the user running the session, with the project in it.
	u, err := user.Lookup(name)
	if err != nil || u.HomeDir == "" {
		return "", false
	}
	return filepath.ToSlash(u.HomeDir) + "/" + after, true
}
