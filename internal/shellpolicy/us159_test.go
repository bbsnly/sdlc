package shellpolicy

// US-159 AC-1 and AC-3: `sdlc finding list` and `sdlc story show` only read,
// so the project manager may run them, as it may every command that only
// reads. THREATS T-1: widening `finding` and `story` for those two words must
// let nothing else under either through, however it is spelled.

import (
	"strings"
	"testing"
)

func u159Manager(powerShell bool) State {
	return State{CommitWhy: "analysis has not passed", Agent: "project-manager", PowerShell: powerShell}
}

func TestUS159AC1AC3TheProjectManagerReadsAReviewersFindingsAndAStory(t *testing.T) {
	for _, command := range []string{
		"sdlc finding list --gate code_review --role security",
		"sdlc finding list --gate design_review --role architect-arbiter --json",
		"sdlc finding list --role security --gate code_review --story US-001",
		"sdlc finding --json list --gate code_review --role security",
		"sdlc --json finding list --gate code_review --role security",
		"sdlc story show US-001",
		"sdlc story show US-001 --json",
		"sdlc story --json show US-001",
		"sdlc story list",
		"/usr/local/bin/sdlc story show US-001",
		"env sdlc finding list --gate code_review --role security",
		"bash -c 'sdlc story show US-001'",
		"cd .. && sdlc story show US-001 --json",
	} {
		allowed(t, command, u159Manager(false))
	}
	for _, command := range []string{
		"sdlc finding list --gate code_review --role security",
		"sdlc.exe story show US-001 --json",
		"& 'sdlc' story show US-001",
	} {
		if f, ok := Inspect(command, u159Manager(true)); ok {
			t.Errorf("AC-1 in PowerShell the project manager was refused %q: %s", command, f.Reason)
		}
	}
}

// u159Refused is everything under `finding` and `story` that is not one of the
// three words that only read, in the spellings THREATS T-1 lists and the ones
// beside them. Each passes before the story, and has to go on being refused.
var u159Refused = []string{
	"sdlc finding",
	"sdlc finding close code_review security F-1 --fixed",
	"sdlc finding close code_review security F-1 --declined --reason list",
	"sdlc finding show",
	"sdlc finding lists",
	"sdlc finding list-all",
	"sdlc findings list",
	"sdlc finding {list,close} code_review security F-1",
	"sdlc finding {close,list} code_review security F-1",
	"sdlc finding lis{t,} --gate dor",
	"sdlc finding $v code_review security F-1",
	"sdlc finding ${verb:-close} code_review security F-1",
	"sdlc finding cl* code_review security F-1",
	"sdlc finding lis? --gate dor",
	"sdlc finding [l]ist --gate dor",
	"sdlc finding $(echo close) code_review security F-1",
	"sdlc finding `echo close` code_review security F-1",
	"sdlc finding $(echo close) list",
	"sdlc finding \"close\" code_review security F-1 --fixed",
	"sdlc finding cl''ose code_review security F-1 --fixed",
	"sdlc finding cl\\ose code_review security F-1 --fixed",
	"sdlc finding list --gate dor --role x; sdlc finding close code_review security F-1 --fixed",
	"sdlc finding list --gate dor --role x && sdlc finding close code_review security F-1 --fixed",
	"sdlc finding list --gate dor --role x | sdlc finding close code_review security F-1 --fixed",
	"sdlc finding list --gate dor --role $(sdlc finding close code_review security F-1 --fixed)",
	"sdlc --json finding close code_review security F-1 --fixed",
	"sdlc --story US-001 finding close code_review security F-1 --fixed",
	"sdlc finding --story x close code_review security F-1 --fixed",
	"sdlc finding --json close code_review security F-1 --fixed",
	// cobra takes the word after a flag it does not know at `finding` for the
	// flag's value, so each of these runs close.
	"sdlc finding --reason list close code_review security F-1 --declined",
	"sdlc finding --gate list close code_review security F-1 --fixed",
	"sdlc finding --role list close code_review security F-1 --fixed",
	"sdlc finding --story list close code_review security F-1 --fixed",
	"sdlc --reason finding finding close code_review security F-1 --declined",
	"env sdlc finding close code_review security F-1 --fixed",
	"bash -c 'sdlc finding close code_review security F-1 --fixed'",
	"eval 'sdlc finding close code_review security F-1 --fixed'",
	"(sdlc finding close code_review security F-1 --fixed)",
	"npx @bbsnly/sdlc finding close code_review security F-1 --fixed",
	"go run ./cmd/sdlc finding close code_review security F-1 --fixed",
	"echo F-1 | xargs sdlc finding close code_review security --fixed",
	"$'sdlc' finding close code_review security F-1 --fixed",
	"sdlc story",
	"sdlc story add US-009",
	"sdlc story edit US-001",
	"sdlc story shows US-001",
	"sdlc story show-all",
	"sdlc stories show US-001",
	"sdlc story $(echo show) US-001",
	"sdlc story `echo show` US-001",
	"sdlc story $verb US-001",
	"sdlc story sh* US-001",
	"sdlc story {show,add} US-001",
	"sdlc story --story show add US-001",
	"sdlc story --reason show add US-001",
	"sdlc story show US-001; sdlc story add US-009",
	"env sdlc story add US-009",
	"bash -c 'sdlc story add US-009'",
}

func TestUS159AC1AC3NothingElseUnderFindingOrStoryIsTheProjectManagers(t *testing.T) {
	for _, command := range u159Refused {
		f, ok := Inspect(command, u159Manager(false))
		if !ok {
			t.Errorf("AC-1 the project manager ran %q", command)
			continue
		}
		if f.Rule != managerRule && f.Rule != assignmentRule {
			t.Errorf("AC-1 %q was refused under %s, want %s or %s", command, f.Rule, managerRule, assignmentRule)
		}
		if f.Reason == "" || f.Route == "" {
			t.Errorf("AC-1 the refusal of %q says nothing to do next: %+v", command, f)
		}
	}
	for _, command := range []string{
		"sdlc finding close code_review security F-1 --fixed",
		"& sdlc finding close code_review security F-1 --fixed",
		"sdlc.exe finding close code_review security F-1 --fixed",
		"sdlc finding cl`ose code_review security F-1 --fixed",
		"sdlc finding $verb code_review security F-1",
		"sdlc finding @words",
		"sdlc finding list --gate dor --role x; sdlc finding close code_review security F-1 --fixed",
		"sdlc finding --reason list close code_review security F-1 --declined",
		"sdlc story add US-009",
		"sdlc story $verb US-001",
		"sdlc story @words",
	} {
		if _, ok := Inspect(command, u159Manager(true)); !ok {
			t.Errorf("AC-1 in PowerShell the project manager ran %q", command)
		}
	}
}

// The refusal tells the project manager what it may run, the two new reads
// among it.
func TestUS159AC1AC3TheRefusalNamesTheTwoNewReads(t *testing.T) {
	f := refused(t, "sdlc finding close code_review security F-1 --fixed", u159Manager(false), managerRule)
	for _, want := range []string{"`sdlc story show`", "`sdlc finding list`"} {
		if !strings.Contains(f.Route, want) {
			t.Errorf("AC-1 the route does not name %s: %s", want, f.Route)
		}
	}
}
