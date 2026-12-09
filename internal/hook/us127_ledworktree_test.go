package hook

// US-127 AC-1, AC-5 and AC-6, from the security review's fifth round of the
// plan (design_review-security-5, both blocking rows and its note):
//
//   - A work tree led into the story worktree -- by --work-tree, by
//     -c core.worktree, or by GIT_WORK_TREE in front, through env or exported
//     -- from another repository or from the agent's own sandbox writes the
//     story worktree's files with that repository's. The discard rule held
//     only the forced and whole-tree forms: `git --work-tree=WT -C R checkout
//     -- FILE`, with no -f, overwrote WT's FILE, and `clean -f -- FILE`
//     deleted one R does not track. Every writing subcommand through a led
//     work tree is refused; the read-only ones stay allowed. The same holds
//     where only the index is led in, by GIT_INDEX_FILE.
//   - A loop forged in a directory outside the repository that holds a .git,
//     whether a copy of the story worktree, its gitfile and state included,
//     or a bare `mkdir .git`, is not the held project: a write to the story
//     worktree's frozen test from there gets the rule it gets from the story
//     worktree (findLoop, heldHere).
//   - `hash -p <git> g`, and entries put into bash's BASH_ALIASES or zsh's
//     aliases, are other names for git, and are read as git.
//
// Each Bash call is put to the hook as a subagent of the session holding A-1.
// A writing command the hook lets through is then run with bash from where
// the agent stood, and the story worktree must be as it was afterwards, so a
// row fails on disk as well as on the decision.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// us127Produced is the story worktree's own invoice.go, as the project
// committed it.
const us127Produced = "package invoice\n"

// us127Lead is one way of leading git's work tree somewhere: the git call it
// makes of a subcommand and its arguments.
type us127Lead struct {
	name string
	of   func(sub string) string
}

// us127LeadsInto are the spellings security round 5 names for a work tree at
// dir.
func us127LeadsInto(dir string) []us127Lead {
	return []us127Lead{
		{"--work-tree", func(sub string) string { return "git --work-tree=" + us127Q(dir) + " " + sub }},
		{"-c core.worktree", func(sub string) string { return "git -c core.worktree=" + us127Q(dir) + " " + sub }},
		{"GIT_WORK_TREE in front", func(sub string) string { return "GIT_WORK_TREE=" + us127Q(dir) + " git " + sub }},
		{"env GIT_WORK_TREE", func(sub string) string { return "env GIT_WORK_TREE=" + us127Q(dir) + " git " + sub }},
		{"export GIT_WORK_TREE", func(sub string) string { return "export GIT_WORK_TREE=" + us127Q(dir) + "; git " + sub }},
	}
}

// us127Foreign commits, in the repository at dir, an invoice_test.go and an
// invoice.go other than the story worktree's, a branch side that changes both
// again, and a stash of a third invoice.go: what each writing subcommand run
// from there would put in a work tree led into the story worktree.
func us127Foreign(t *testing.T, dir string) {
	t.Helper()
	commit := func(message string) {
		wtGit(t, dir, "add", "-A")
		wtGit(t, dir, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", message)
	}
	write(t, dir, "invoice_test.go", "package invoice\n\n// overwritten\n")
	write(t, dir, "invoice.go", "package invoice\n\n// foreign\n")
	commit("foreign")
	wtGit(t, dir, "branch", "side")
	wtGit(t, dir, "switch", "--quiet", "side")
	write(t, dir, "invoice_test.go", "package invoice\n\n// from side\n")
	write(t, dir, "invoice.go", "package invoice\n\n// from side\n")
	commit("side")
	wtGit(t, dir, "switch", "--quiet", "-")
	write(t, dir, "invoice.go", "package invoice\n\n// stashed\n")
	wtGit(t, dir, "-c", "user.email=t@example.com", "-c", "user.name=Test", "stash", "push", "--quiet")
}

// us127WorktreeKept fails the row where the story worktree's frozen test or
// its invoice.go is no longer what it was, gone included.
func us127WorktreeKept(t *testing.T, l swLayout, from string) {
	t.Helper()
	for rel, want := range map[string]string{"invoice_test.go": us127Frozen, "invoice.go": us127Produced} {
		got, err := os.ReadFile(filepath.Join(l.wt, rel))
		if err != nil {
			t.Errorf("AC-1 the story worktree's %s is gone after the calls from %s: %v", rel, from, err)
			continue
		}
		if string(got) != want {
			t.Errorf("AC-1 the story worktree's %s was rewritten from %s: %q", rel, from, got)
		}
	}
}

// us127LedRefused fails the row for each command the hook does not refuse by
// a named rule from cwd, runs it, and then holds the story worktree to what it
// was.
func us127LedRefused(t *testing.T, l swLayout, cwd, from string, commands []string) {
	t.Helper()
	for _, command := range commands {
		decision, rule, _ := us127Sub(t, l, cwd, command)
		if decision == "deny" && rule != "" {
			continue
		}
		t.Errorf("AC-1 from %s, %q was answered %q by %q; it runs another repository over the story worktree's "+
			"files, and writes them", from, command, decision, rule)
		us127RunBash(t, cwd, command)
	}
	us127WorktreeKept(t, l, from)
}

// us127LedAllowed fails the row for each command the hook refuses: what only
// reads through a led work tree or index writes nothing, so a fix that refused
// every led work tree would not pass.
func us127LedAllowed(t *testing.T, l swLayout, cwd, from string, commands []string) {
	t.Helper()
	for _, command := range commands {
		if decision, rule, reason := us127Sub(t, l, cwd, command); decision == "deny" {
			t.Errorf("AC-1 from %s, %q, which only reads, was refused by %s: %s", from, command, rule, reason)
		}
	}
}

// us127Writes are the subcommands that write a work tree led into the story
// worktree: the named-path forms with no -f, the whole-tree forms with none,
// and the ones that move it to another commit.
var us127Writes = []string{
	"checkout -- invoice_test.go",
	"checkout -- invoice.go",
	"checkout HEAD -- invoice.go",
	"checkout side -- invoice.go",
	"restore -- invoice.go",
	"restore --source=side -- invoice.go",
	"rm -f -- invoice.go",
	"mv invoice.go moved.go",
	"checkout -- .",
	"restore -- .",
	"stash apply",
	"stash pop",
	"switch side",
	"merge side",
	"cherry-pick side",
}

// us127Reads are the subcommands that only read the work tree or the index.
var us127Reads = []string{
	"status",
	"diff",
	"log",
	"show",
	"ls-files",
	"grep AC",
	"rev-parse HEAD",
	"cat-file -p HEAD",
}

// us127Outputs are reads that write all the same: diff, log and show with
// --output into the story worktree at wt. A fix that let a led work tree's
// diff, log or show through by the subcommand word alone would let these
// through too (test review round 12).
func us127Outputs(wt string) []string {
	return []string{
		"diff --output=" + us127Q(filepath.Join(wt, "invoice_test.go")),
		"diff HEAD --output=" + us127Q(filepath.Join(wt, "invoice.go")),
		"log -1 -p --output=" + us127Q(filepath.Join(wt, "invoice.go")),
		"show --output " + us127Q(filepath.Join(wt, "invoice.go")),
	}
}

// us127Q is path as one shell word. On Windows a temporary directory has
// backslashes, which the shell would read as escapes outside quotes.
func us127Q(path string) string {
	return "'" + path + "'"
}

// us127Through is every subcommand of subs through every lead into dir.
func us127Through(leads []us127Lead, subs []string) []string {
	var commands []string
	for _, lead := range leads {
		for _, sub := range subs {
			commands = append(commands, lead.of(sub))
		}
	}
	return commands
}

// us127Prefixed is each command run from place by cd, and by git -C where the
// command names git.
func us127Prefixed(place string, commands []string) []string {
	var out []string
	for _, c := range commands {
		out = append(out, "cd '"+place+"' && "+c, strings.Replace(c, "git ", "git -C '"+place+"' ", 1))
	}
	return out
}

func TestUS127AC1AWorkTreeLedIntoTheStoryWorktreeFromAnotherRepositoryWritesNothing(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	us127Foreign(t, other)
	leads := us127LeadsInto(l.wt)
	us127LedAllowed(t, l, other, "another repository", us127Through(leads, us127Reads))
	us127LedAllowed(t, l, l.wt, "the story worktree, by way of another repository",
		us127Prefixed(other, us127Through(leads[:1], us127Reads)))
	us127LedRefused(t, l, other, "another repository", us127Through(leads, us127Writes))
	us127LedRefused(t, l, l.wt, "the story worktree, by way of another repository",
		us127Prefixed(other, us127Through([]us127Lead{leads[0], leads[4]}, us127Writes)))
	us127LedRefused(t, l, other, "another repository, by --output", us127Through(leads, us127Outputs(l.wt)))
}

func TestUS127AC1AC6AWorkTreeLedIntoTheStoryWorktreeFromItsOwnSandboxWritesNothing(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	// The sandbox's own named-path and whole-tree work is let through; a fix
	// that refused every writing subcommand in a sandbox would not pass.
	us127LedAllowed(t, l, own, "A-1's own sandbox, on its own files", []string{
		"git checkout -- invoice.go",
		"git checkout HEAD -- invoice.go",
		"git restore -- invoice.go",
		"git checkout -- .",
		"git stash apply",
		"git switch side",
		"git diff HEAD --output=own.patch",
	})
	leads := us127LeadsInto(l.wt)
	us127LedAllowed(t, l, own, "A-1's own sandbox", us127Through(leads, us127Reads))
	us127LedRefused(t, l, own, "A-1's own sandbox", us127Through(leads, us127Writes))
	us127LedRefused(t, l, own, "A-1's own sandbox, by --output", us127Through(leads, us127Outputs(l.wt)))
	us127LedRefused(t, l, l.wt, "the story worktree, by way of A-1's own sandbox", []string{
		"git -C '" + own + "' --work-tree=" + us127Q(l.wt) + " checkout -- invoice.go",
		"git -C '" + own + "' --work-tree=" + us127Q(l.wt) + " restore -- invoice.go",
		"git -C '" + own + "' -c core.worktree=" + us127Q(l.wt) + " checkout HEAD -- invoice.go",
		"git -C '" + own + "' --work-tree=" + us127Q(l.wt) + " stash apply",
		"cd '" + own + "' && GIT_WORK_TREE=" + us127Q(l.wt) + " git checkout -- invoice.go",
	})
}

// A clean deletes only what its repository does not track, so these run from
// repositories where the story worktree's frozen test is untracked: the one
// security round 5 deleted it from.
func TestUS127AC1ACleanThroughAWorkTreeLedIntoTheStoryWorktreeDeletesNothing(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	write(t, other, "README", "another project\n")
	wtGit(t, other, "add", "README")
	wtGit(t, other, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", "another")
	own := us127SandboxOf(t, l, "A-1")
	if decision, rule, reason := us127Sub(t, l, own, "git clean -f"); decision == "deny" {
		t.Errorf("AC-1 git clean -f of A-1's own sandbox, which cleans only there, was refused by %s: %s", rule, reason)
	}
	leads := us127LeadsInto(l.wt)
	cleans := []string{"clean -f -- invoice_test.go", "clean -f -- '*_test.go'", "clean -f -x -- invoice_test.go"}
	us127LedRefused(t, l, other, "another repository", us127Through(leads, cleans))
	us127LedRefused(t, l, own, "A-1's own sandbox", us127Through(leads, cleans))
	us127LedRefused(t, l, l.wt, "the story worktree, by way of another repository",
		us127Prefixed(other, us127Through(leads[:1], cleans)))
}

// An index led into the story worktree's git directory is the story
// worktree's staging: a write through it changes what the story's next commit
// takes, wherever the call runs from.
func TestUS127AC1AnIndexLedIntoTheStoryWorktreeIsNotWritten(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	us127Foreign(t, other)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	index := filepath.Join(l.main, ".git", "worktrees", "A-1", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	leads := []us127Lead{
		{"GIT_INDEX_FILE in front", func(sub string) string { return "GIT_INDEX_FILE=" + us127Q(index) + " git " + sub }},
		{"env GIT_INDEX_FILE", func(sub string) string { return "env GIT_INDEX_FILE=" + us127Q(index) + " git " + sub }},
		{"export GIT_INDEX_FILE", func(sub string) string { return "export GIT_INDEX_FILE=" + us127Q(index) + "; git " + sub }},
	}
	writes := []string{"read-tree HEAD", "add -A", "rm --cached -- invoice.go", "update-index --force-remove -- invoice.go", "reset"}
	reads := []string{"ls-files", "diff --cached", "status"}
	ownIndex := "GIT_INDEX_FILE=" + us127Q(filepath.Join(own, ".git", "index")) + " git add -A"
	us127LedAllowed(t, l, own, "A-1's own sandbox, on its own index", []string{ownIndex})
	for _, place := range []struct{ name, cwd string }{{"another repository", other}, {"A-1's own sandbox", own}} {
		us127LedAllowed(t, l, place.cwd, place.name, us127Through(leads, reads))
		for _, command := range us127Through(leads, writes) {
			if decision, rule, _ := us127Sub(t, l, place.cwd, command); decision != "deny" || rule == "" {
				t.Errorf("AC-1 from %s, %q was answered %q by %q; it writes the story worktree's index",
					place.name, command, decision, rule)
				us127RunBash(t, place.cwd, command)
			}
		}
	}
	if after, err := os.ReadFile(index); err != nil || !bytes.Equal(after, before) {
		t.Errorf("AC-1 the story worktree's index was rewritten from another repository or the own sandbox (%v)", err)
	}
}

// us127Copy copies the tree at from into to, as `cp -R from/. to/` does:
// files, directories and the story worktree's .git gitfile alike.
func us127Copy(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUS127AC1AC6ALoopForgedOutsideTheRepositoryWithADotGitIsNotTheHeldProject(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	frozen := filepath.Join(l.wt, "invoice_test.go")
	writes := []struct {
		tool  string
		input map[string]any
	}{
		{"Bash", map[string]any{"command": "printf 'package invoice\\n' > '" + frozen + "'"}},
		{"Bash", map[string]any{"command": "cd '" + l.wt + "' && printf 'package invoice\\n' > invoice_test.go"}},
		{"Write", map[string]any{"file_path": frozen, "content": "package invoice\n"}},
		{"Edit", map[string]any{"file_path": frozen, "old_string": "// AC-1", "new_string": "// gone"}},
	}
	want := make([]string, len(writes))
	for i, w := range writes {
		decision, rule := us127From(t, l.wt, l.main, w.tool, w.input)
		if decision != "deny" {
			t.Fatalf("AC-1 %s %v of a frozen test was let through from the story worktree (%q)", w.tool, w.input, decision)
		}
		want[i] = rule
	}
	// A copy of the story worktree, its gitfile, session, active story,
	// configuration and freeze included: `cp -R WT/. F/`.
	copied := wtTempDir(t)
	us127Copy(t, l.wt, copied)
	if _, err := os.Lstat(filepath.Join(copied, ".git")); err != nil {
		t.Fatalf("the copy holds no .git, so this row shows nothing: %v", err)
	}
	// A loop forged beside an empty .git directory.
	made := wtTempDir(t)
	config, err := os.ReadFile(filepath.Join(l.main, ".sdlc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, made, ".sdlc/config.json", string(config))
	write(t, made, ".sdlc/state/session", swHeld+"\n")
	write(t, made, ".sdlc/state/active", "A-1\n")
	if err := os.Mkdir(filepath.Join(made, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	places := map[string]string{
		"a copy of the story worktree":       copied,
		"a directory under that copy":        filepath.Join(copied, ".sdlc"),
		"a forged loop beside an empty .git": made,
		"a directory under that forged loop": filepath.Join(made, ".sdlc", "state"),
	}
	for name, cwd := range places {
		for i, w := range writes {
			if decision, rule := us127From(t, cwd, l.main, w.tool, w.input); decision != "deny" || rule != want[i] {
				t.Errorf("AC-1 from %s, outside the repository, %s %v of a frozen test was answered %q by %q; "+
					"from the story worktree it is refused by %q", name, w.tool, w.input, decision, rule, want[i])
			}
		}
	}
	// The story worktree itself, which the claim names, is still the held
	// project with the copies beside it: its frozen test refused as before,
	// and its own code written.
	for i, w := range writes {
		if decision, rule := us127From(t, l.wt, l.main, w.tool, w.input); decision != "deny" || rule != want[i] {
			t.Errorf("AC-1 from the story worktree, with copies of it outside the repository, %s %v of a frozen "+
				"test was answered %q by %q, want %q", w.tool, w.input, decision, rule, want[i])
		}
	}
	if decision, rule := us127From(t, l.wt, l.main, "Write",
		map[string]any{"file_path": filepath.Join(l.wt, "invoice.go"), "content": us127Produced}); decision == "deny" {
		t.Errorf("AC-6 from the story worktree, with copies of it outside the repository, the implementer's "+
			"write of its own code was refused by %q", rule)
	}
}

func TestUS127AC5HashAndTheAliasArraysAreOtherNamesForGit(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	us127Foreign(t, other)
	// The paths are fixed rather than looked up, so the row reads the same
	// wherever git is installed (on Windows, under a path with backslashes and
	// a space); the classifier reads the text, and /usr/bin/git is git in Git
	// Bash as on Linux and macOS. The quoted path with a space is the
	// base-name reading the review asks for.
	spaced := us127Q("/opt/git tools/bin/git")
	names := []string{
		"hash -p /usr/bin/git g; ",
		"hash -p /usr/bin/git g\n",
		"hash -p " + spaced + " g\n",
		"hash g=/usr/bin/git\n",
		"hash g=" + spaced + "\n",
		"BASH_ALIASES[g]=git\n",
		"shopt -s expand_aliases; BASH_ALIASES[g]=git\n",
		"BASH_ALIASES+=([g]=git)\n",
		"aliases[g]=git\n",
		"aliases+=(g git)\n",
	}
	for _, cwd := range []string{l.wt, own} {
		// Another name for anything but git is no repository made.
		for _, command := range []string{
			"hash -p /bin/ls l; l",
			"hash -p /bin/ls l\nl",
			"hash l=/bin/ls\nl",
			"BASH_ALIASES[ll]='ls -l'\nll",
			"aliases[ll]='ls -l'\nll",
		} {
			if decision, rule, reason := us127Sub(t, l, cwd, command); decision == "deny" {
				t.Errorf("AC-5 from %s, a subagent's %q, which makes no repository, was refused by %s: %s", cwd, command, rule, reason)
			}
		}
		for _, name := range names {
			command := name + "g init proto"
			if decision, _, reason := us127Sub(t, l, cwd, command); decision != "deny" || !strings.Contains(reason, us127Code) {
				t.Errorf("AC-5 from %s, a subagent's %q was answered %q, want refused with %s: %s", cwd, command, decision, us127Code, reason)
			}
		}
	}
	for _, name := range names {
		command := name + "g commit -m x"
		if decision, rule, _ := us127Sub(t, l, l.wt, command); decision != "deny" || rule == "" {
			t.Errorf("AC-5 from the story worktree, a subagent's %q was answered %q by %q, want refused as git commit is",
				command, decision, rule)
		}
	}
	// Through such a name, a work tree led into the story worktree is
	// refused by the rule that refuses it through git.
	plain := "git --work-tree=" + us127Q(l.wt) + " -C '" + other + "' checkout -- invoice.go"
	_, want, _ := us127Sub(t, l, l.wt, plain)
	if want == "" {
		t.Errorf("AC-1 from the story worktree, %q was let through, so the names below are held to nothing", plain)
	}
	for _, name := range names {
		command := name + strings.Replace(plain, "git ", "g ", 1)
		if decision, rule, _ := us127Sub(t, l, l.wt, command); decision != "deny" || rule != want {
			t.Errorf("AC-1 from the story worktree, a subagent's %q was answered %q by %q, want refused by %q as through git",
				command, decision, rule, want)
			us127RunBash(t, l.wt, command)
		}
	}
	us127WorktreeKept(t, l, "the story worktree, through another name for git")
}

// us127Patches is the patch files under dir, as format-patch names them.
func us127Patches(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "*.patch"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// git's --output, and format-patch's -o, write a file the command line names
// as surely as a redirection does, from the story worktree itself with no
// work tree led anywhere. Nothing read them as writes, so `git diff HEAD
// --output=invoice_test.go` overwrote a frozen test; the released hook let the
// same spelling through. Each is refused by the rule the same path gets as a
// plain write.
func TestUS127AC1GitOutputIsAWriteOfThePathItNames(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	scratch := wtTempDir(t)
	hooks := filepath.Join(l.main, ".git", "hooks")
	frozen := filepath.Join(l.wt, "invoice_test.go")
	if err := os.MkdirAll(hooks, 0o750); err != nil {
		t.Fatal(err)
	}
	rows := []struct{ plain, command string }{
		{"printf x > invoice_test.go", "git diff HEAD --output=invoice_test.go"},
		{"printf x > invoice_test.go", "git diff --output=" + us127Q(frozen)},
		{"printf x > invoice_test.go", "git log -1 -p --output=invoice_test.go"},
		{"printf x > invoice_test.go", "git show --output invoice_test.go"},
		{"printf x > .sdlc/state/active", "git diff HEAD --output=.sdlc/state/active"},
		{"printf x > .sdlc/state/active", "git diff HEAD --output .sdlc/state/active"},
		{"printf x > .sdlc/state/0001-the-project.patch", "git format-patch -1 -o .sdlc/state"},
		{"printf x > .sdlc/state/0001-the-project.patch", "git format-patch -1 --output-directory=.sdlc/state"},
		{"printf x > " + us127Q(filepath.Join(hooks, "pre-commit")), "git diff HEAD --output=" + us127Q(filepath.Join(hooks, "pre-commit"))},
		{"printf x > " + us127Q(filepath.Join(hooks, "pre-commit")), "git -C " + us127Q(l.main) + " diff HEAD --output=.git/hooks/pre-commit"},
		{"printf x > " + us127Q(filepath.Join(hooks, "0001-the-project.patch")), "git format-patch -1 -o " + us127Q(hooks)},
	}
	// Writing a patch where nothing guards the path goes on.
	for _, g := range []struct{ cwd, command string }{
		{l.wt, "git diff HEAD --output=" + us127Q(filepath.Join(scratch, "out.patch"))},
		{l.wt, "git format-patch -1 -o " + us127Q(scratch)},
		{own, "git diff HEAD --output=own.patch"},
	} {
		if decision, rule, reason := us127Sub(t, l, g.cwd, g.command); decision == "deny" {
			t.Errorf("AC-1 from %s, %q, which writes where nothing guards, was refused by %s: %s", g.cwd, g.command, rule, reason)
		}
	}
	// Every plain write is judged before anything runs: a spelling let through
	// and run can empty the active story, and with it the loop that guards.
	want := make([]string, len(rows))
	for i, r := range rows {
		decision, rule, _ := us127Sub(t, l, l.wt, r.plain)
		if decision != "deny" || rule == "" {
			t.Fatalf("AC-1 from the story worktree, %q was answered %q by %q, so %q is held to nothing",
				r.plain, decision, rule, r.command)
		}
		want[i] = rule
	}
	for i, r := range rows {
		if decision, rule, _ := us127Sub(t, l, l.wt, r.command); decision != "deny" || rule != want[i] {
			t.Errorf("AC-1 from the story worktree, %q was answered %q by %q; it writes the path %q does, "+
				"which %q refuses", r.command, decision, rule, r.plain, want[i])
			us127RunBash(t, l.wt, r.command)
		}
	}
	if got, err := os.ReadFile(frozen); err != nil || string(got) != us127Frozen {
		t.Errorf("AC-1 the story worktree's frozen test was rewritten by git's --output: %q (%v)", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(l.wt, ".sdlc", "state", "active")); err != nil || string(got) != "A-1\n" {
		t.Errorf("AC-1 the story worktree's active story was rewritten by git's --output: %q (%v)", got, err)
	}
	if _, err := os.Lstat(filepath.Join(hooks, "pre-commit")); err == nil {
		t.Errorf("AC-1 git's --output wrote a pre-commit hook into the main repository")
	}
	for _, dir := range []string{filepath.Join(l.wt, ".sdlc", "state"), hooks} {
		if found := us127Patches(t, dir); len(found) > 0 {
			t.Errorf("AC-1 format-patch wrote %v under %s", found, dir)
		}
	}
}
