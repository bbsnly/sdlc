package shellpolicy

// US-127 AC-5: the rule reads git submodule and scalar past their options as
// git reads them, and names a role in its route even where the hook has none.
// And PLAN 12.4: where GIT_DIR or GIT_WORK_TREE, set in front of a command or
// through env, sends a discarding git command, is where it is judged.

import (
	"reflect"
	"strings"
	"testing"
)

func TestUS127AC5SubmoduleAndScalarAreReadPastTheirOptionsAsGitReadsThem(t *testing.T) {
	t.Parallel()
	s := us127Subagent(t, withShared(State{}, sharedLandings), "sdet")
	for _, command := range []string{
		"git submodule --quiet add /work/main vendor/main",
		"git submodule -q init",
		"git submodule --quiet update --recursive --init",
		"scalar -C proto clone /work/main x",
		"scalar -c core.x=y register",
		"scalar --verbose register",
	} {
		if f, ok := Inspect(command, s); !ok || f.Code != us127Code {
			t.Errorf("AC-5 a subagent's %q was not refused with %s: %+v", command, us127Code, f)
		}
	}
	for _, command := range []string{
		"git submodule --quiet",
		"git submodule status",
		"git submodule update -- vendor/main --init",
		"scalar list",
		"scalar",
		"scalar --verbose",
	} {
		if f, ok := Inspect(command, s); ok && f.Code == us127Code {
			t.Errorf("AC-5 a subagent's %q, which makes no repository, was refused with %s: %s", command, us127Code, f.Reason)
		}
	}
}

func TestUS127AC5TheRouteOfASubagentTheHookCannotNameStillSaysToRunSdlcSandbox(t *testing.T) {
	t.Parallel()
	s := us127Subagent(t, withShared(State{}, sharedLandings), "sdet")
	s.Agent = ""
	f, ok := Inspect("git init proto", s)
	if !ok || f.Code != us127Code {
		t.Fatalf("AC-5 a subagent with no role named was not refused git init with %s: %+v", us127Code, f)
	}
	if !strings.Contains(f.Route, "sdlc sandbox --agent <your role>") {
		t.Errorf("AC-5 the route for a subagent with no role named is %q, want it to say `sdlc sandbox --agent <your role>`", f.Route)
	}
}

func TestUS127AC1GitDirAndGitWorkTreeInFrontOfACommandAreWhereItsDiscardIsJudged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		segment string
		assigns []string
		want    []string
	}{
		{segment: "GIT_DIR=old GIT_WORK_TREE=/abs/wt FOO=1 git checkout -f", want: []string{"/elsewhere/old", "/abs/wt"}},
		{segment: `GIT_DIR="$G" git reset --hard`, want: []string{".git"}},
		{segment: "GIT_DIR= git reset --hard", want: []string{".git"}},
		{segment: "GIT_DIR=~- git reset --hard", want: []string{".git"}},
		{segment: "GIT_WORK_TREE=~/wt git reset --hard", want: []string{"~/wt"}},
		{segment: "GIT_DIR[0]=x git reset --hard"},
		{segment: "echo GIT_DIR=x"},
		{segment: "git reset --hard", assigns: []string{"GIT_DIR=/abs/g", "OTHER=x"}, want: []string{"/abs/g"}},
	} {
		got := gitVariables(tc.segment, invocation{assigns: tc.assigns}, "/elsewhere", false)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("AC-1 the git variables of %q with env %q are %q, want %q", tc.segment, tc.assigns, got, tc.want)
		}
	}
	s := withShared(ready, sharedLandings)
	for _, command := range []string{
		"cd /elsewhere && GIT_WORK_TREE=/work/main git checkout -f -- .",
		"cd /elsewhere && GIT_DIR=/work/main/.git git reset --hard",
		// Through env, as PLAN 12.4 has it and as a commit's are read.
		"cd /elsewhere && env GIT_DIR=/work/main/.git git reset --hard",
		"cd /elsewhere && env GIT_WORK_TREE=/work/main git checkout -f -- .",
	} {
		if f, ok := Inspect(command, s); !ok || f.Rule != "loop-state-through-the-tool" {
			t.Errorf("AC-1 %q, which throws away another checkout's work tree, was not refused by loop-state-through-the-tool: %+v", command, f)
		}
	}
	if f, ok := Inspect("cd /elsewhere && GIT_DIR=/elsewhere/.git git reset --hard", s); ok && f.Rule == "loop-state-through-the-tool" {
		t.Errorf("AC-1 a reset in a repository outside every checkout was refused as another checkout's: %s", f.Reason)
	}
}
