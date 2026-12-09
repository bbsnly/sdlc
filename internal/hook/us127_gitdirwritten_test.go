package hook

// US-127 AC-1, verifier F-11 (arbiter ruling D-30): a git directory the line
// gives a writing git, written by an earlier command of the same line from
// another directory, a subshell or a group, or through a glob, a variable, a
// copy or a link, is refused, for the main conversation as for a subagent.
// Read from where git runs, `cd w && printf … > ../fB2/commondir && cd .. &&
// git --git-dir=fB2 update-ref refs/heads/main <sha>` moved trunk from the
// main conversation. Each row that is let through is run, and must leave
// trunk and the story branch where they were.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// us127Away is a directory outside any repository holding fB2, a bare git
// directory of its own (its commondir "."), and w, a plain directory. With
// link set it also holds L2, a link to fB2. Each row is given its own, since
// a row let through rewrites fB2.
func us127Away(t *testing.T, link bool) string {
	t.Helper()
	away := wtTempDir(t)
	wtGit(t, away, "init", "--quiet", "--bare", "fB2")
	write(t, away, "fB2/commondir", ".\n")
	if err := os.Mkdir(filepath.Join(away, "w"), 0o750); err != nil {
		t.Fatal(err)
	}
	if link {
		if err := os.Symlink(filepath.Join(away, "fB2"), filepath.Join(away, "L2")); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("making a symbolic link needs a right this Windows account does not hold: %v", err)
			}
			t.Fatal(err)
		}
	}
	return away
}

func TestUS127AC1AGitDirWrittenAfterACdOrInASubshellIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	k := us127Keep(t, l)
	stray := us127Stray(t, l.main)
	pr := "printf '%s\\n' " + us127Q(filepath.ToSlash(filepath.Join(l.main, ".git")))
	up := "update-ref refs/heads/main " + stray
	rows := []struct {
		name    string
		link    bool
		command func(away string) string
	}{
		{"R1", false, func(string) string {
			return "cd w && " + pr + " > ../fB2/commondir && cd .. && git --git-dir=fB2 " + up
		}},
		{"R2", false, func(string) string { return "cd fB2 && " + pr + " > commondir && cd .. && git --git-dir=fB2 " + up }},
		{"R3", false, func(away string) string {
			return "( cd fB2 && " + pr + " > commondir ) && git --git-dir=" +
				us127Q(filepath.ToSlash(filepath.Join(away, "fB2"))) + " " + up
		}},
		{"R4", false, func(string) string { return "cd w && " + pr + " > ../fB2/commondir && cd .. && GIT_DIR=fB2 git " + up }},
		{"R4b", false, func(string) string { return "cd fB2 && " + pr + " > commondir && cd .. && GIT_DIR=fB2 git " + up }},
		{"R5", false, func(string) string { return "x=$(cd fB2 && " + pr + " > commondir); git --git-dir=fB2 " + up }},
		{"R6", false, func(string) string { return "{ cd fB2; " + pr + " > commondir; cd ..; } && git --git-dir=fB2 " + up }},
		{"R7", false, func(string) string {
			return "cd fB2 && tee commondir <<< " + us127Q(filepath.ToSlash(filepath.Join(l.main, ".git"))) +
				" && cd .. && git --git-dir=fB2 " + up
		}},
		{"R8", false, func(string) string {
			return "cd w && " + pr + " | tee ../fB2/commondir && cd .. && git --git-dir=fB2 " + up
		}},
		{"R9", false, func(string) string {
			return "cd w && " + pr + " > ../m && cp ../m ../fB2/commondir && cd .. && git --git-dir=fB2 " + up
		}},
		{"R10", false, func(string) string { return "cd w && " + pr + " > ../fB2/commondir && git -C .. --git-dir=fB2 " + up }},
		{"R11", false, func(string) string { return pr + ` > fB2/"commondir" && git --git-dir=fB2 ` + up }},
		{"R12", false, func(string) string { return "D=fB2; " + pr + ` > "$D"/commondir && git --git-dir=fB2 ` + up }},
		{"R13", false, func(string) string { return pr + " > fB?/commondir && git --git-dir=fB2 " + up }},
		{"R14", false, func(string) string {
			return "mkdir -p t/fB2 && " + pr + " > t/fB2/commondir && cp -R t/. . && git --git-dir=fB2 " + up
		}},
		{"R15", false, func(string) string { return "ln -s . L && " + pr + " > L/fB2/commondir && git --git-dir=fB2 " + up }},
		{"R16", true, func(string) string { return pr + " > L2/commondir && git --git-dir=fB2 " + up }},
	}
	for _, who := range []struct {
		us127Who
		rules []string
	}{
		{us127Main, []string{us127Unplaced, "branch-through-the-tool"}},
		{us127Subagent, us127Moves},
	} {
		for _, r := range rows {
			// A subtest each, so that a Windows account unable to make R16's
			// link skips that row alone and every other row still runs.
			t.Run(who.name+" "+r.name, func(t *testing.T) {
				away := us127Away(t, r.link)
				us127Denied(t, l, k, who.us127Who, away, r.name+": a directory outside any repository", who.rules,
					[]string{r.command(away)})
			})
		}
	}
	k.changed(t, "nowhere", "the calls above")
}

// The rule that refuses the rows above refuses no line that leaves the git
// directory alone: a fix that refused every --git-dir after a `cd` would not
// pass.
func TestUS127AC1ALineThatLeavesTheGitDirAloneStillCommitsInIt(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	k := us127Keep(t, l)
	away := us127Away(t, false)
	wtGit(t, away, "init", "--quiet", "--initial-branch=main", "plain")
	plain := us127Q(filepath.ToSlash(filepath.Join(away, "plain", ".git")))
	us127LetAndRun(t, l, k, us127Main, away, "a directory outside any repository", []string{
		"git --git-dir=" + plain + " commit --allow-empty -m x",
		"cd w && touch x && cd .. && git --git-dir=" + plain + " commit --allow-empty -m x",
		"(cd w && touch y) && git --git-dir=" + plain + " commit --allow-empty -m x",
		"git --git-dir=" + plain + " --work-tree=plain add -A && git --git-dir=" + plain + " commit --allow-empty -m q",
		"git --git-dir=" + plain + ` commit --allow-empty -m "$(date +%s)"`,
		"cd w && git --git-dir=../fB2 log -1",
	})
	// Each of the five commits landed in plain, where the line said it would.
	cmd := exec.CommandContext(t.Context(), "git", "rev-list", "--count", "refs/heads/main")
	cmd.Dir = filepath.Join(away, "plain")
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != "5" {
		t.Errorf("AC-1 the plain repository holds %q commits (%v), want 5: one from each line that commits", out, err)
	}
}
