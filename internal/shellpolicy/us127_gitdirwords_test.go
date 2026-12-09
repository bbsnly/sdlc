package shellpolicy

// US-127 AC-1, verifier F-11 (arbiter ruling D-30): a git directory the line
// gives a writing git is judged against every other word of the line read
// from where that word's own command runs, not from where git runs. Read
// against git's directory, `cd w && printf … > ../fB2/commondir && cd .. &&
// git --git-dir=fB2 update-ref refs/heads/main <sha>` moved trunk from the
// main conversation. Each row is judged and never run.

import (
	"strings"
	"testing"
)

// us127AwayState is the main conversation working in /work/away, outside the
// project, where fB2 is a git directory no rule places. The disk, as Real
// gives it, has a link L2 to fB2 and a link up to /work.
func us127AwayState(powerShell bool) State {
	onDisk := func(word string) string {
		switch {
		case word == "/work/away/L2" || strings.HasPrefix(word, "/work/away/L2/"):
			return "/work/away/fB2" + strings.TrimPrefix(word, "/work/away/L2")
		case word == "/work/away/up" || strings.HasPrefix(word, "/work/away/up/"):
			return "/work" + strings.TrimPrefix(word, "/work/away/up")
		}
		return word
	}
	s := State{Dir: "/work/away", PowerShell: powerShell, Shared: func(string) []Landing { return nil }}
	return s.WithDisk(Disk{Real: onDisk})
}

func TestUS127AC1AWordsAreJudgedAgainstAGitDirFromWhereTheirOwnCommandRuns(t *testing.T) {
	const tag = " && git --git-dir=fB2 tag t"
	refused := []struct {
		command, names string
		powerShell     bool
	}{
		{"cd w && printf x > ../fB2/z && cd .." + tag, "../fB2/z", false},
		{`cd "$D" && printf x > note; cd /; git --git-dir=/work/away/fB2 tag t`, "`note`", false},
		{`echo "$HOME"` + tag, "$HOME", false},
		{"printf x > ~/z" + tag, "~/z", false},
		{"printf x > fB[0-9]/z" + tag, "fB[0-9]/z", false},
		{"printf x > ./**/z" + tag, "./**/z", false},
		{"printf x > f{A,B}2/z" + tag, "f{A,B}2/z", false},
		{"printf x > FB2/z" + tag, "FB2/z", false},
		{"printf x > L2/z" + tag, "L2/z", false},
		{"env -C fB2 tee z <<< x" + tag, "`fB2`", false},
		{"cd w && cp ../m .. && cd .." + tag, "`cp`", false},
		{"cd w && cp -t .. ../m && cd .." + tag, "`cp`", false},
		{"cd w && tar -xf ../x.tar -C .. && cd .." + tag, "`tar`", false},
		{`cp m "$D"` + tag, "`$D`", false},
		{"cp m 'f*'" + tag, "`f*`", false},
		{"cp -R t/. up" + tag, "`cp`", false},
		{"cp -R t/. ." + tag, "`cp`", false},
		{"ln -s . L" + tag, "`ln`", false},
		{"ln --symbolic . L" + tag, "`ln`", false},
		{"cp -s m n" + tag, "`cp`", false},
		{"mklink /D L ." + tag, "`mklink`", false},
		{"New-Item -ItemType SymbolicLink -Path L -Target . ; git --git-dir=fB2 tag t", "new-item", true},
		{`cd "$D" && git --git-dir=rel tag t`, "cannot place", false},
	}
	for _, r := range refused {
		f, ok := Inspect(r.command, us127AwayState(r.powerShell))
		if !ok || f.Rule != "git-command-cannot-be-read" || !strings.Contains(strings.ToLower(f.Reason), strings.ToLower(r.names)) {
			t.Errorf("AC-1 %q gave %+v (refused %v), want git-command-cannot-be-read naming %s", r.command, f, ok, r.names)
		}
	}
	for _, command := range []string{
		"git --git-dir=fB2 tag t",
		"cd w && touch x && cd .." + tag,
		"printf x > f?/../note" + tag,
		"cd w && printf x > ../fB3 && cd .." + tag,
		`git --git-dir=fB2 tag -m "$(date)" t`,
		"cd w && git --git-dir=../fB2 log -1",
	} {
		if f, ok := Inspect(command, us127AwayState(false)); ok {
			t.Errorf("AC-1 %q gave %+v, want it let through: no word of it can change fB2 before git runs", command, f)
		}
	}
}
