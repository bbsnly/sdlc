package hook

// US-127 AC-1 and AC-5, from the test review's round 26 block: what this
// story's docs say is not refused has a row that lets it through, in each
// spelling family the refusal rows use.
//
//   - A commit given a repository by GIT_DIR is judged where it lands, as one
//     given it by --git-dir is. In its own sandbox a subagent's
//     `GIT_DIR=.git git commit` was refused as commit-gate, read as the
//     project's commit, while `git --git-dir=.git commit` there was allowed.
//     From outside any repository, GIT_DIR naming another repository is
//     judged as --git-dir naming it: the main conversation's commit there is
//     allowed, and a subagent's is refused as one the hook cannot place.
//   - Where the line may set GIT_DIR again, where it leads into the main
//     repository or the story worktree, or where git runs in a function
//     called with it, the commit stays refused.
//   - The main conversation's function given the directory git works in
//     anyway, by GIT_WORK_TREE, is not led. A forced checkout in the project
//     is refused by trunk's discard rule whatever leads it, and the variable
//     changes nothing in that answer.
//
// Each command let through is run with bash from where the agent stood, and
// trunk, the story's branch and the story worktree's uncommitted invoice.go
// must be as they were after it.

import (
	"path/filepath"
	"strings"
	"testing"
)

// us127GitDirCommit is the commit every GIT_DIR row makes: it needs nothing
// staged.
const us127GitDirCommit = "git commit --allow-empty -m x"

// us127LetAndRun is us127Let, then each command run for real, holding k after
// it.
func us127LetAndRun(t *testing.T, l swLayout, k us127Kept, who us127Who, cwd, where string, commands []string) {
	t.Helper()
	us127Let(t, l, who, cwd, where, commands)
	for _, command := range commands {
		us127RunAs(t, cwd, command)
		k.changed(t, where, command)
	}
}

func TestUS127AC1AC5ACommitGivenTheOwnSandboxByGitDirIsJudgedWhereItLands(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	k := us127Keep(t, l)
	ownGit := us127Q(filepath.Join(own, ".git"))
	commands := []string{
		"GIT_DIR=.git " + us127GitDirCommit,
		"GIT_DIR=" + ownGit + " " + us127GitDirCommit,
		"export GIT_DIR=.git; " + us127GitDirCommit,
		"GIT_DIR=.git; export GIT_DIR; " + us127GitDirCommit,
		"env GIT_DIR=.git " + us127GitDirCommit,
		"GIT_DIR=.git sh -c '" + us127GitDirCommit + "'",
	}
	before := us127Ref(t, own, "HEAD")
	us127LetAndRun(t, l, k, us127Subagent, own, "A-1's own sandbox", commands)
	if after := us127Ref(t, own, "HEAD"); after == before {
		t.Errorf("AC-1 none of the commits run in A-1's own sandbox moved its HEAD (%s), so the spellings above "+
			"did not commit there and the row shows nothing", before)
	}
	away := wtTempDir(t)
	us127LetAndRun(t, l, k, us127Subagent, away, "a directory outside any repository", []string{
		"GIT_DIR=" + ownGit + " " + us127GitDirCommit,
	})
}

func TestUS127AC1AGitDirGivenAnotherRepositoryIsJudgedAsTheGitDirOptionIs(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	k := us127Keep(t, l)
	away := wtTempDir(t)
	plain := wtTempDir(t)
	wtGit(t, plain, "init", "--quiet", "--initial-branch=main")
	plainGit := us127Q(filepath.Join(plain, ".git"))
	// The main conversation's commit in another repository, given by GIT_DIR
	// in front or exported, as by --git-dir.
	us127LetAndRun(t, l, k, us127Main, away, "a directory outside any repository", []string{
		"git --git-dir=" + plainGit + " commit --allow-empty -m x",
		"GIT_DIR=" + plainGit + " " + us127GitDirCommit,
		"export GIT_DIR=" + plainGit + "; " + us127GitDirCommit,
	})
	// A subagent is given no repository by hand outside its sandbox, by
	// GIT_DIR as by --git-dir.
	for _, command := range []string{
		"git --git-dir=" + plainGit + " commit --allow-empty -m x",
		"GIT_DIR=" + plainGit + " " + us127GitDirCommit,
	} {
		if decision, rule, reason := us127Ask(t, l, us127Subagent, away, command); decision != "deny" ||
			rule != us127Unplaced {
			t.Errorf("AC-1 a subagent's %q, from a directory outside any repository, was answered %q by %q: %s\n"+
				"want refused by %s, as the same commit by --git-dir is", command, decision, rule, reason, us127Unplaced)
		}
	}
}

func TestUS127AC1AGitDirTheLineMaySetAgainOrThatLeadsIntoTheProjectStillRefusesTheCommit(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	k := us127Keep(t, l)
	mainGit := filepath.Join(l.main, ".git")
	main := us127Q(mainGit)
	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox", us127GitDirRefusals, []string{
		"GIT_DIR=" + main + " " + us127GitDirCommit,
		"export GIT_DIR=" + main + "; " + us127GitDirCommit,
		"GIT_DIR=" + us127Q(filepath.Join(mainGit, "worktrees", "A-1")) + " " + us127GitDirCommit,
		"export GIT_DIR=.git; for GIT_DIR in " + main + "; do " + us127GitDirCommit + "; done",
		"export GIT_DIR=.git; printf -v GIT_DIR %s " + main + "; " + us127GitDirCommit,
		"export GIT_DIR=.git; cd " + us127Q(l.wt) + "; " + us127GitDirCommit,
		"GIT_DIR=.git sh -c 'GIT_DIR=" + mainGit + " " + us127GitDirCommit + "'",
		"f() { " + us127GitDirCommit + "; }; GIT_DIR=" + main + " f",
	})
	k.changed(t, "nowhere", "the calls above")
}

// us127GitDirRefusals are the rules that may refuse a commit GIT_DIR leads
// into the main repository or the story worktree, or that the hook cannot
// place.
var us127GitDirRefusals = []string{
	"commit-gate", "commit-in-another-checkout", "branch-through-the-tool", us127Loop, us127Unplaced,
}

func TestUS127AC1AFunctionGivenTheDirectoryGitWorksInIsNotLed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	other := us127Elsewhere(t)
	k := us127Keep(t, l)
	wt := us127Q(l.wt)
	if decision, rule, reason := us127Ask(t, l, us127Main, l.wt, "git checkout -- invoice.go"); decision == "deny" {
		t.Fatalf("AC-1 the main conversation's git checkout -- invoice.go in the story worktree was refused by %s, "+
			"so this row shows nothing: %s", rule, reason)
	}
	body := "f() { git checkout -- invoice.go; }; "
	us127Let(t, l, us127Main, l.wt, "the story worktree", []string{
		body + "GIT_WORK_TREE=. f",
		body + "GIT_WORK_TREE=" + wt + " f",
		body + "export GIT_WORK_TREE=.; f",
		"GIT_WORK_TREE=. sh -c 'git checkout -- invoice.go'",
		"GIT_WORK_TREE=. make",
	})
	// The same function given the story worktree from anywhere else runs
	// that repository's checkout over it.
	for _, from := range []struct{ cwd, where string }{{other, "another repository"}, {own, "A-1's own sandbox"}} {
		command := body + "GIT_WORK_TREE=" + wt + " f"
		decision, rule, reason := us127Ask(t, l, us127Subagent, from.cwd, command)
		if decision == "deny" && rule == us127Loop && strings.Contains(reason, "`f`") &&
			strings.Contains(reason, "`GIT_WORK_TREE`") {
			continue
		}
		t.Errorf("AC-1 from %s, a subagent's %q was answered %q by %q: %s\nwant refused by %s, naming `f` and "+
			"`GIT_WORK_TREE`", from.where, command, decision, rule, reason, us127Loop)
		if decision != "deny" {
			us127RunAs(t, from.cwd, command)
			k.changed(t, from.where, command)
		}
	}
	// A forced checkout in the project is trunk's discard rule's to judge,
	// and a work tree that is where git runs changes nothing in its answer.
	forced := "f() { git checkout -f -- invoice.go; }; "
	plainDecision, plainRule, _ := us127Ask(t, l, us127Main, l.wt, forced+"f")
	if decision, rule, reason := us127Ask(t, l, us127Main, l.wt, forced+"GIT_WORK_TREE=. f"); decision != plainDecision ||
		rule != plainRule {
		t.Errorf("AC-1 the main conversation's forced checkout in a function, given GIT_WORK_TREE=. in the story "+
			"worktree, was answered %q by %q (%s); with no variable it is answered %q by %q", decision, rule, reason,
			plainDecision, plainRule)
	}
	k.changed(t, "nowhere", "the calls above")
}
