package shellpolicy

// US-137 AC-5 with D-1 and D-2: `sdlc approve <ID> --ran "..."` records a
// person's real run of a landed story. It keeps every check that makes approve
// a person's: approval-is-a-human-decision here, SDLC-E0079 in the binary.
// The moment it is used is just after a landing, when no story is active and
// none waits, which is exactly where the rule let approve through before
// (onAStoryChecks asked storyWaits). D-2 moves approve to the checks refused
// whatever the project holds, as ack and remap are: refused on the subcommand
// alone, so that no spelling of the flag (joined, before the id, after `--`,
// with one dash, abbreviated) has to be read, and storyWaits is never asked.

import (
	"strings"
	"testing"
)

const us137Rule = "approval-is-a-human-decision"

// us137Forms is each form of approve a session might type after a landing:
// the new flag in every spelling, and approve's older forms, which are the
// same command and are refused the same way.
var us137Forms = []string{
	`approve US-001 --ran "ran it in a scratch repo, it printed the id"`,
	`approve US-001 --ran=ran-it`,
	`approve --ran "ran it" US-001`,
	`approve -- US-001 --ran x`,
	`approve US-001 -ran x`,
	`approve US-001 --ra x`,
	`--json approve US-001 --ran x`,
	`approve US-001`,
	`approve`,
	`approve US-001 --reject "no"`,
	`approve US-001 --unfreeze --reason x`,
}

// us137Wrappers are spellings the reading already sees through for ack, each
// with one %s where the sdlc arguments go.
var us137Wrappers = []string{
	"sdlc %s",
	"/usr/local/bin/sdlc %s",
	"npx @bbsnly/sdlc %s",
	"go run ./cmd/sdlc %s",
	"env FOO=1 sdlc %s",
	"command sdlc %s",
	"bash -c 'sdlc %s'",
	"true && sdlc %s",
	"(sdlc %s)",
	"echo x | sdlc %s",
	"nohup sdlc %s &",
	"bash <<EOF\nsdlc %s\nEOF",
}

func TestUS137AC5D2ApproveIsRefusedToASessionWhereNoStoryIsActiveAndNoneWaits(t *testing.T) {
	for _, wrapper := range us137Wrappers {
		if _, ok := HumanDecisions(strings.Replace(wrapper, "%s", "ack --through HEAD", 1), false, func(string) bool { return false }); !ok {
			t.Errorf("HumanDecisions lets %q through: the wrapper is not one the reading sees through", wrapper)
			continue
		}
		for _, form := range us137Forms {
			command := strings.Replace(wrapper, "%s", form, 1)
			for _, waits := range []bool{false, true} {
				asked := false
				f, ok := HumanDecisions(command, false, func(string) bool { asked = true; return waits })
				if !ok || f.Rule != us137Rule {
					t.Errorf("AC-5 HumanDecisions(%q, a story waits = %v) = %q, %v; want %s", command, waits, f.Rule, ok, us137Rule)
				}
				if asked {
					t.Errorf("AC-5 D-2 HumanDecisions(%q) asked whether a story waits: approve is refused either way", command)
				}
			}
		}
	}
}

func TestUS137AC5D2ApproveWithRanIsRefusedToTheSessionWorkingAStoryAndInPowerShell(t *testing.T) {
	for _, form := range us137Forms {
		command := "sdlc " + form
		refused(t, command, ready, us137Rule)
		refused(t, command, notReady, us137Rule)
	}
	for _, command := range []string{
		`sdlc approve US-001 --ran "ran it"`,
		"s`dlc approve US-001 --ran x",
		`& sdlc approve US-001 --ran x`,
		"sdlc approve US-001 --ra`n x",
	} {
		if f, ok := HumanDecisions(command, true, func(string) bool { return false }); !ok || f.Rule != us137Rule {
			t.Errorf("AC-5 HumanDecisions(%q, powershell, nothing waits) = %q, %v; want %s", command, f.Rule, ok, us137Rule)
		}
		if f, ok := Inspect(command, State{CommitReady: true, PowerShell: true}); !ok || f.Rule != us137Rule {
			t.Errorf("AC-5 Inspect(%q, powershell) = %q, %v; want %s", command, f.Rule, ok, us137Rule)
		}
	}
}

// Naming approve is not running it: a review's verdict, an escalation that
// quotes the command, and the docs are still a session's.
func TestUS137AC5D2OnlyRunningApproveIsRefusedWhereNothingWaits(t *testing.T) {
	for _, command := range []string{
		`sdlc review add code_review code-reviewer approve --note "reads well"`,
		`sdlc escalate pre_commit_approval --message "a person runs sdlc approve US-001 --ran"`,
		`git commit -m "sdlc approve US-001 --ran records the run"`,
		"sdlc status --json",
		"echo approve --ran",
		"go test ./... # then sdlc approve US-001 --ran x",
	} {
		if f, ok := HumanDecisions(command, false, func(string) bool { return false }); ok {
			t.Errorf("HumanDecisions(%q, nothing waits) refused it under %s", command, f.Rule)
		}
	}
}

// The help reader and named.go tell a flag's value from a flag by ValueFlags,
// and the command's own tests hold it to the flags sdlc has: --ran on approve
// and --real-run on gate each take the next word.
func TestUS137AC4AC5TheNewFlagsTakeTheNextWordAsTheirValue(t *testing.T) {
	for _, flag := range []string{"--ran", "--real-run"} {
		if !ValueFlags[flag] {
			t.Errorf("ValueFlags does not hold %s, which takes a value", flag)
		}
	}
}
