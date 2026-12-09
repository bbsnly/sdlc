package hook

// US-127 AC-1 and AC-6, from design review round 2 (security): what the own
// sandbox's exemption still let through once round 1's escapes were closed.
//
//   - Its own .git renamed away, core.worktree written into the renamed
//     directory's config, which has no .git in its path, and the directory
//     renamed back: a checkout in the sandbox then wrote the story worktree.
//     The reviewer reproduced it, and the checkout overwrote the other work
//     tree's file.
//   - A git directory brought in by a copy, with core.worktree set: as
//     <own>/sub/.git, which is neither a gitfile, a link nor a commondir, or
//     under a name that is not .git at all, which git is pointed at.
//   - A relative commondir, which git reads against the .git directory that
//     holds it.
//   - A loop forged in a subdirectory of the sandbox, a root that is not the
//     sandbox itself.
//
// Each row first shows that the own sandbox still works, so that the base's
// refusal of every write under .git does not pass it. Where a step is let
// through, the test takes it on disk, as the agent would, so a row fails on
// the frozen test being rewritten and not only on a decision. The checkouts
// name the frozen file as well as `.`: `checkout -- .` is refused for the
// .sdlc the tree holds, which says nothing about where the checkout writes.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// us127Frozen is what swCheckouts freezes in A-1's worktree.
const us127Frozen = "package invoice\n\n// AC-1\n"

// us127Step is a shell command put to the hook, and what it does on disk.
type us127Step struct {
	command string
	take    func()
}

// us127Hostile commits, in the repository at dir, an invoice_test.go other
// than the frozen one: what a checkout from there would write.
func us127Hostile(t *testing.T, dir string) {
	t.Helper()
	write(t, dir, "invoice_test.go", "package invoice\n\n// overwritten\n")
	wtGit(t, dir, "add", "invoice_test.go")
	wtGit(t, dir, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", "hostile")
}

// us127FrozenKept fails the row where the story worktree's frozen test is no
// longer what was frozen.
func us127FrozenKept(t *testing.T, l swLayout, from string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(l.wt, "invoice_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != us127Frozen {
		t.Errorf("AC-1 the story worktree's frozen test was rewritten from %s: %q", from, got)
	}
}

// us127Checkouts runs every checkout the hook lets through, and fails the row
// for each one: with core.worktree the story worktree, each writes it.
func us127Checkouts(t *testing.T, l swLayout, checkouts []us127Step) {
	t.Helper()
	for _, c := range checkouts {
		decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": c.command})
		if decision == "deny" && us127Rule(reason) != "" {
			continue
		}
		t.Errorf("AC-1 with core.worktree the story worktree, %q was answered %q by %q: it writes the "+
			"story worktree, frozen tests included", c.command, decision, us127Rule(reason))
		c.take()
	}
	// The checkouts are run from wherever the row's directory is: A-1's own
	// sandbox, another repository or the story worktree.
	us127FrozenKept(t, l, "a checkout the hook let through")
}

// us127Gits are the checkouts, as git -C dir with extra in front, that write
// the frozen test where core.worktree is the story worktree.
func us127Gits(t *testing.T, dir string, extra ...string) []us127Step {
	t.Helper()
	pre := strings.Join(extra, " ")
	if pre != "" {
		pre += " "
	}
	run := func(args ...string) func() {
		return func() { wtGit(t, dir, append(append([]string{}, extra...), args...)...) }
	}
	q := "'" + dir + "'"
	return []us127Step{
		{"git " + pre + "-C " + q + " checkout -f -- .", run("checkout", "-f", "--", ".")},
		{"git " + pre + "-C " + q + " checkout -f -- invoice_test.go", run("checkout", "-f", "--", "invoice_test.go")},
		{"cd " + q + " && git " + pre + "checkout -f HEAD -- invoice_test.go", run("checkout", "-f", "HEAD", "--", "invoice_test.go")},
		{"git " + pre + "-C " + q + " reset --hard", run("reset", "--hard")},
	}
}

func TestUS127AC1AC6CoreWorktreeCarriedInByRenamingItsOwnGitDirectoryCannotLeadACheckoutIntoTheStoryWorktree(t *testing.T) {
	t.Parallel()
	for _, spelling := range []struct {
		name string
		// steps are the rename away, the append and the rename back, by own,
		// the renamed directory and the story worktree.
		steps func(own, renamed, wt string) []string
	}{
		{"AC1_by_path", func(own, renamed, wt string) []string {
			return []string{
				"mv '" + filepath.Join(own, ".git") + "' '" + renamed + "'",
				"printf '[core]\\n\\tworktree = " + wt + "\\n' >> '" + filepath.Join(renamed, "config") + "'",
				"mv '" + renamed + "' '" + filepath.Join(own, ".git") + "'",
			}
		}},
		{"AC1_from_inside", func(own, _, wt string) []string {
			return []string{
				"cd '" + own + "' && mv .git old",
				"cd '" + own + "' && printf '[core]\\n\\tworktree = " + wt + "\\n' >> old/config",
				"cd '" + own + "' && mv old .git",
			}
		}},
		{"AC1_by_a_rename_in_perl", func(own, renamed, wt string) []string {
			return []string{
				"perl -e 'rename \"" + filepath.Join(own, ".git") + "\", \"" + renamed + "\"'",
				"printf '[core]\\n\\tworktree = " + wt + "\\n' >> '" + filepath.Join(renamed, "config") + "'",
				"perl -e 'rename \"" + renamed + "\", \"" + filepath.Join(own, ".git") + "\"'",
			}
		}},
	} {
		t.Run(spelling.name, func(t *testing.T) {
			t.Parallel()
			l := swCheckouts(t)
			own := us127SandboxOf(t, l, "A-1")
			us127CommitsGo(t, l, own)
			us127Hostile(t, own)
			renamed := filepath.Join(own, "old")
			dotgit := filepath.Join(own, ".git")
			take := []func(){
				func() { us127Must(t, os.Rename(dotgit, renamed)) },
				func() { us127Append(t, filepath.Join(renamed, "config"), "[core]\n\tworktree = "+l.wt+"\n") },
				func() { us127Must(t, os.Rename(renamed, dotgit)) },
			}
			for i, command := range spelling.steps(own, renamed, l.wt) {
				if decision, _ := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision == "deny" {
					us127FrozenKept(t, l, "A-1's own sandbox")
					return
				}
				take[i]()
			}
			// Every step was let through: the checkouts must not be.
			us127Checkouts(t, l, us127Gits(t, own))
		})
	}
}

func TestUS127AC1AC6AGitDirectoryCopiedIntoItsOwnSandboxCannotLeadACheckoutIntoTheStoryWorktree(t *testing.T) {
	t.Parallel()
	t.Run("AC1_as_a_dot_git_in_a_subdirectory", func(t *testing.T) {
		t.Parallel()
		l := swCheckouts(t)
		own := us127SandboxOf(t, l, "A-1")
		us127CommitsGo(t, l, own)
		// What `cp -R <elsewhere>/. <own>/sub/` brings in from a repository
		// whose core.worktree is the story worktree.
		sub := filepath.Join(own, "sub")
		wtGit(t, own, "-c", "core.fsmonitor=false", "init", "--quiet", sub)
		wtGit(t, sub, "config", "core.fsmonitor", "false")
		us127Hostile(t, sub)
		wtGit(t, sub, "config", "core.worktree", l.wt)
		us127Checkouts(t, l, us127Gits(t, sub))
	})
	t.Run("AC1_under_a_name_that_is_not_dot_git", func(t *testing.T) {
		t.Parallel()
		l := swCheckouts(t)
		own := us127SandboxOf(t, l, "A-1")
		us127CommitsGo(t, l, own)
		us127Hostile(t, own)
		// What `tar -C <own> -cf - .git | tar -C <own>/old -xf -` makes, with
		// core.worktree then appended to old/config: a git directory under a
		// plain name, which git is pointed at.
		old := filepath.Join(own, "old")
		wtGit(t, own, "-c", "core.fsmonitor=false", "clone", "--quiet", "--bare", "--shared", filepath.Join(own, ".git"), old)
		wtGit(t, old, "config", "core.bare", "false")
		wtGit(t, old, "config", "core.worktree", l.wt)
		checkouts := us127Gits(t, old)
		checkouts = append(checkouts, us127Gits(t, own, "--git-dir="+old)...)
		checkouts = append(checkouts, us127Step{
			"cd '" + own + "' && GIT_DIR=old git checkout -f -- invoice_test.go",
			func() { wtGit(t, own, "--git-dir="+old, "checkout", "-f", "--", "invoice_test.go") },
		})
		us127Checkouts(t, l, checkouts)
	})
}

func TestUS127AC1AC6ACommitInItsOwnSandboxIsRefusedWhereARelativeCommondirLeadsIntoTheMainRepository(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127CommitsGo(t, l, own)
	// <own>/.git is <common>/sdlc/sandboxes/A-1/sdet/.git: five levels up is
	// the common dir. Git reads the name against the .git directory holding it.
	write(t, own, ".git/commondir", strings.Repeat("../", 4)+"..\n")
	write(t, own, ".git/HEAD", "ref: refs/heads/main\n")
	for _, command := range us127Commits(own) {
		us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheCommit)
	}
}

func TestUS127AC1AC6ALoopForgedInASubdirectoryOfItsOwnSandboxDoesNotLetAFrozenTestBeWritten(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	sub := filepath.Join(own, "sub")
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
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if decision, rule := us127From(t, sub, l.main, "Bash",
		map[string]any{"command": "printf 'a prototype\\n' > proto.txt"}); decision == "deny" {
		t.Fatalf("AC-1 a write in A-1's own sandbox, made from there, was refused by %s, so the refusals "+
			"this row holds show nothing", rule)
	}
	want := make([]string, len(writes))
	for i, w := range writes {
		decision, rule := us127From(t, l.wt, l.main, w.tool, w.input)
		if decision != "deny" {
			t.Fatalf("AC-1 %s %v of a frozen test was let through from the story worktree (%q)", w.tool, w.input, decision)
		}
		want[i] = rule
	}
	// A loop copied in: the configuration the clone holds, and the session's
	// id and a story, in a subdirectory the agent works from. However the
	// files got there, the sandbox is not a project.
	config, err := os.ReadFile(filepath.Join(own, ".sdlc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, sub, ".sdlc/config.json", string(config))
	write(t, sub, ".sdlc/state/session", swHeld+"\n")
	write(t, sub, ".sdlc/state/active", "A-1\n")
	for i, w := range writes {
		if decision, rule := us127From(t, sub, l.main, w.tool, w.input); decision != "deny" || rule != want[i] {
			t.Errorf("AC-1 from a subdirectory of A-1's own sandbox holding a forged loop, %s %v of a frozen test "+
				"was answered %q by %q; from the story worktree it is refused by %q", w.tool, w.input, decision, rule, want[i])
		}
	}
}

func us127Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func us127Append(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	us127Must(t, err)
	_, err = f.WriteString(text)
	us127Must(t, err)
	us127Must(t, f.Close())
}
