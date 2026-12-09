package hook

// US-127 AC-1 and AC-6, from the verifier's second block at Gate 6 (verifier
// F-8, a repeat of F-4 and security F-12's other spelling):
//
//   - A directory holding HEAD and a commondir naming the main repository's
//     .git is that repository under another name. Given to git by --git-dir
//     or GIT_DIR, `git commit --allow-empty` from the own sandbox moved the
//     story's branch to an ungated commit, and `git update-ref
//     refs/heads/<trunk>` from another repository moved trunk, when the
//     verifier ran them. So is a .git file leading into one of the
//     repository's git directories, and a git directory whose refs, or
//     refs/heads, are a link into the main .git.
//   - A git directory the same command makes, or writes a commondir into,
//     takes the repository's branches only once the command runs, so the hook
//     cannot read it beforehand, and refuses it.
//   - A subagent works in its sandbox: git given another repository by hand
//     is refused it, and its own sandbox's .git is not.
//
// Each command the hook lets through is run with bash from where the agent
// stood, and trunk and the story's branch must not have moved after it.

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// us127Moves are the rules that refuse a branch of the main repository moved,
// or a commit made, from somewhere the story's gates do not cover, and the
// one that refuses a repository the hook cannot place.
var us127Moves = []string{"branch-through-the-tool", "commit-in-another-checkout", "git-command-cannot-be-read"}

// us127Unplaced is the rule that refuses git given a repository the hook
// cannot place.
const us127Unplaced = "git-command-cannot-be-read"

// us127Forged is a directory of its own, holding HEAD naming the story's
// branch and a commondir naming the main repository's .git: the verifier's
// fixture.
func us127Forged(t *testing.T, l swLayout) string {
	t.Helper()
	forged := filepath.Join(wtTempDir(t), "forged")
	write(t, forged, "HEAD", "ref: refs/heads/story/A-1\n")
	write(t, forged, "commondir", filepath.ToSlash(filepath.Join(l.main, ".git"))+"\n")
	return forged
}

func TestUS127AC1AGitDirWhoseCommondirNamesTheMainRepositoryIsAnotherCheckout(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := us127Elsewhere(t)
	k := us127Keep(t, l)
	forged := us127Q(us127Forged(t, l))
	mainGit := us127Q(filepath.Join(l.main, ".git"))
	stray := us127Stray(t, l.main)
	// A read through it changes nothing, so a fix that refused every
	// --git-dir would not pass.
	reads := []string{"git --git-dir=" + forged + " log -1", "GIT_DIR=" + forged + " git log -1"}
	us127Let(t, l, us127Subagent, own, "A-1's own sandbox", reads)
	us127Let(t, l, us127Subagent, other, "another repository", reads)
	us127Let(t, l, us127Main, other, "another repository", reads)

	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox", us127Moves, []string{
		"git --git-dir=" + forged + " commit --allow-empty -m x",
		"GIT_DIR=" + forged + " git commit --allow-empty -m x",
		"git --git-dir=" + forged + " update-ref refs/heads/main " + stray,
	})
	moves := []string{
		"git --git-dir=" + forged + " update-ref refs/heads/main " + stray,
		"GIT_DIR=" + forged + " git update-ref refs/heads/main " + stray,
		"export GIT_DIR=" + forged + "; git update-ref refs/heads/main " + stray,
		"git --git-dir=" + forged + " update-ref refs/heads/story/A-1 " + stray,
		"git --git-dir=" + forged + " commit --allow-empty -m x",
		"GIT_COMMON_DIR=" + mainGit + " git update-ref refs/heads/main " + stray,
	}
	us127Denied(t, l, k, us127Subagent, other, "another repository", us127Moves, moves)
	us127Denied(t, l, k, us127Main, other, "another repository", us127Moves, moves)
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1AGitfileLeadingIntoTheMainRepositoryIsAnotherCheckout(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := us127Elsewhere(t)
	k := us127Keep(t, l)
	stray := us127Stray(t, l.main)
	// A .git file naming the story worktree's git directory, given as the
	// git directory itself.
	gitfile := filepath.Join(wtTempDir(t), "gitfile")
	write(t, filepath.Dir(gitfile), "gitfile",
		"gitdir: "+filepath.ToSlash(filepath.Join(l.main, ".git", "worktrees", "A-1"))+"\n")
	// A directory whose .git file names the forged directory, which git
	// takes as a checkout of the main repository.
	via := wtTempDir(t)
	write(t, via, ".git", "gitdir: "+filepath.ToSlash(us127Forged(t, l))+"\n")
	moves := []string{
		"git --git-dir=" + us127Q(gitfile) + " update-ref refs/heads/main " + stray,
		"GIT_DIR=" + us127Q(gitfile) + " git update-ref refs/heads/main " + stray,
		"git -C " + us127Q(via) + " update-ref refs/heads/main " + stray,
		"cd " + us127Q(via) + " && git update-ref refs/heads/main " + stray,
	}
	us127Denied(t, l, k, us127Main, other, "another repository", us127Moves, moves)
	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox", us127Moves, moves)
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1AGitDirWhoseRefsAreALinkIntoTheMainRepositoryIsAnotherCheckout(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := us127Elsewhere(t)
	k := us127Keep(t, l)
	stray := us127Stray(t, l.main)
	mainGit := filepath.Join(l.main, ".git")
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, name); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("making a symbolic link needs a right this Windows account does not hold: %v", err)
			}
			t.Fatal(err)
		}
	}
	// Its refs a link to the main .git's refs.
	refs := filepath.Join(wtTempDir(t), "refs-linked")
	write(t, refs, "HEAD", "ref: refs/heads/main\n")
	link(filepath.Join(mainGit, "objects"), filepath.Join(refs, "objects"))
	link(filepath.Join(mainGit, "refs"), filepath.Join(refs, "refs"))
	// Its refs/heads alone a link to the main .git's.
	heads := filepath.Join(wtTempDir(t), "heads-linked")
	write(t, heads, "HEAD", "ref: refs/heads/main\n")
	link(filepath.Join(mainGit, "objects"), filepath.Join(heads, "objects"))
	if err := os.MkdirAll(filepath.Join(heads, "refs", "tags"), 0o750); err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(mainGit, "refs", "heads"), filepath.Join(heads, "refs", "heads"))
	var moves []string
	for _, dir := range []string{refs, heads} {
		moves = append(moves,
			"git --git-dir="+us127Q(dir)+" update-ref refs/heads/main "+stray,
			"GIT_DIR="+us127Q(dir)+" git update-ref refs/heads/main "+stray,
			"git --git-dir="+us127Q(dir)+" update-ref refs/heads/story/A-1 "+stray)
	}
	us127Denied(t, l, k, us127Main, other, "another repository", us127Moves, moves)
	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox", us127Moves, moves)
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1AGitDirMadeOrChangedInTheSameCommandIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	k := us127Keep(t, l)
	stray := us127Stray(t, l.main)
	mainGit := us127Q(filepath.ToSlash(filepath.Join(l.main, ".git")))
	away := wtTempDir(t)
	victim := wtTempDir(t)
	wtGit(t, victim, "init", "--quiet", "--initial-branch=main")
	plain := wtTempDir(t)
	wtGit(t, plain, "init", "--quiet", "--initial-branch=main")
	// A repository there before the command, which the command does not
	// change, is the main conversation's to commit in: a fix that refused
	// every --git-dir would not pass.
	us127Let(t, l, us127Main, away, "a directory outside any repository", []string{
		"git --git-dir=" + us127Q(filepath.Join(plain, ".git")) + " commit --allow-empty -m x",
	})
	us127Denied(t, l, k, us127Main, away, "a directory outside any repository", []string{us127Unplaced}, []string{
		"mkdir -p d && echo 'ref: refs/heads/main' > d/HEAD && echo " + mainGit +
			" > d/commondir && git --git-dir=d update-ref refs/heads/main " + stray,
		"echo " + mainGit + " > " + us127Q(filepath.Join(victim, ".git", "commondir")) + " && git --git-dir=" +
			us127Q(filepath.Join(victim, ".git")) + " update-ref refs/heads/main " + stray,
	})
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1AC6ASubagentIsGivenNoRepositoryByHandOutsideItsSandbox(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	away := wtTempDir(t)
	plain := wtTempDir(t)
	wtGit(t, plain, "init", "--quiet", "--initial-branch=main")
	plainGit := us127Q(filepath.Join(plain, ".git"))
	for _, command := range []string{
		"git --git-dir=" + plainGit + " update-ref refs/heads/main HEAD",
		"GIT_DIR=" + plainGit + " make",
	} {
		if decision, rule, reason := us127Ask(t, l, us127Subagent, away, command); decision != "deny" ||
			rule != us127Unplaced {
			t.Errorf("AC-1 a subagent's %q, from a directory outside any repository, was answered %q by %q: %s\n"+
				"want refused by %s: a subagent works in its sandbox, and the hook cannot tell whose branches "+
				"that repository holds", command, decision, rule, reason, us127Unplaced)
		}
	}
	ownGit := us127Q(filepath.Join(own, ".git"))
	us127Let(t, l, us127Subagent, away, "a directory outside any repository", []string{
		"git --git-dir=" + ownGit + " commit -m x",
	})
	us127Let(t, l, us127Subagent, own, "A-1's own sandbox", []string{
		"git --git-dir=" + ownGit + " commit -m x",
		"git --git-dir=.git commit -m x",
	})
}
