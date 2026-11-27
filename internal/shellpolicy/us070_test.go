package shellpolicy

import (
	"slices"
	"strings"
	"testing"
)

// US-070 AC-11 and THREATS E-1: `sdlc promote` raises the bar a story is held to
// and sends it back to the backlog, so it is a person's command as `approve`
// and `remap` are: always, whatever its arguments, and not only while a story
// waits. The rule is promote-is-a-human-decision, in both entry points. The
// spellings are remap's, each first seen to refuse `ack` (remapWrappersHold).
// THREATS T-2 and T-3: HARDENING.md, which sdlc alone writes, and the record a
// promote keeps under the story's directory are loop state, held as
// DECISIONS.md and the gate record are.

const promoteRule = "promote-is-a-human-decision"

var promoteForms = []string{
	"promote US-001 mvp",
	"promote US-001 production",
	"promote US-001 poc",
	"promote US-404 mvp",
	"promote",
	"promote --help",
	"promote ../US-001 mvp",
	"promote US-001 mvp --json",
	"--json promote US-001 production",
}

func TestAC11AModelSessionCannotRunPromoteInAnyFormOrSpelling(t *testing.T) {
	remapWrappersHold(t)
	if !slices.Contains(sdlcCommands, "promote") {
		t.Error("AC-11 sdlcCommands does not name promote")
	}
	for _, wrapper := range remapWrappers {
		for _, form := range promoteForms {
			command := remapSpelt(wrapper, form)
			refused(t, command, ready, promoteRule)
			refused(t, command, notReady, promoteRule)
			for _, waits := range []bool{true, false} {
				f, ok := HumanDecisions(command, false, func(string) bool { return waits })
				if !ok || f.Rule != promoteRule {
					t.Errorf("AC-11 HumanDecisions(%q, a story waits = %v) = %q, %v; want %s", command, waits, f.Rule, ok, promoteRule)
				}
			}
		}
	}
	refused(t, "sdlc promote\tUS-001 mvp", ready, promoteRule)
	refused(t, "xargs sdlc promote", ready, promoteRule)
}

func TestAC11PromoteIsRefusedInPowerShellToo(t *testing.T) {
	for _, command := range []string{
		"sdlc promote US-001 mvp",
		"s`dlc promote US-001 mvp",
		"& sdlc promote US-001 production",
		"sdlc promote US-001 mvp; Write-Output done",
	} {
		if f, ok := HumanDecisions(command, true, aStoryWaits); !ok || f.Rule != promoteRule {
			t.Errorf("AC-11 HumanDecisions(%q, powershell) = %q, %v; want %s", command, f.Rule, ok, promoteRule)
		}
		if f, ok := Inspect(command, State{CommitReady: true, PowerShell: true}); !ok || f.Rule != promoteRule {
			t.Errorf("AC-11 Inspect(%q, powershell) = %q, %v; want %s", command, f.Rule, ok, promoteRule)
		}
	}
}

// The refusal says a person runs it, by the slash command first.
func TestAC11ThePromoteRefusalSaysWhatToDoNext(t *testing.T) {
	f := refused(t, "sdlc promote US-001 mvp", ready, promoteRule)
	route := strings.ToLower(f.Route)
	for _, word := range []string{"person", "/sdlc:promote", "terminal"} {
		if !strings.Contains(route, word) {
			t.Errorf("AC-11 the route does not say %q: %s", word, f.Route)
		}
	}
}

// Naming the command is not running it.
func TestAC11OnlyRunningPromoteIsRefused(t *testing.T) {
	// Running it is refused first, so the rows below are allowed by a rule
	// that knows promote, not by one that has never heard of it.
	refused(t, "sdlc promote US-001 mvp", ready, promoteRule)
	for _, command := range []string{
		"echo promote",
		`git commit -m "sdlc promote US-001 mvp raises it"`,
		`sdlc escalate product_decision --message "a person runs sdlc promote US-001 mvp"`,
		"sdlc status --json",
		"promote US-001 mvp",
		"go test ./... # then sdlc promote US-001 mvp",
	} {
		allowed(t, command, ready)
	}
}

// Security F-1 at code_review: where the shell makes the program word, the hook
// cannot read that sdlc runs, and it refuses the line whose words are a
// person's command, which personOnly answers. promote was not on its list, so
// each spelling here refused approve and let promote through: through Inspect
// and HumanDecisions both, or, the two that set a variable first, through
// HumanDecisions, the reading for a session that holds no story, which is the
// usual case for promoting a done story. They are the security reviewer's
// probes and the implementer's; one that refuses approve no better is trunk's
// and is not here. The test plan says which of them reach sdlc in bash and zsh.
var promoteMadeWords = []struct {
	spelling   string
	powerShell bool
}{
	{"$X %s", false},
	{`"$X" %s`, false},
	{"${X} %s", false},
	{"$X$Y %s", false},
	{"${X:-sdlc} %s", false},
	{`"${X:-sdlc}" %s`, false},
	{"$(echo sdlc) %s", false},
	{"$(printf sd)lc %s", false},
	{"`echo sdlc` %s", false},
	{"$(command -v sdlc) %s", false},
	{"x=sdlc; $x %s", false},
	{`s=sdlc; eval "$s %s"`, false},
	{"declare -n r=X; $r %s", false},
	{"alias s=$X; s %s", false},
	{"env $X %s", false},
	{"timeout 5 $X %s", false},
	{"nohup $X %s", false},
	{"exec $X %s", false},
	{"command $X %s", false},
	{"builtin $X %s", false},
	{`bash -c "$X %s"`, false},
	{"echo sdlc | xargs -I{} {} %s", false},
	{"xargs -I{} {} %s <<< sdlc", false},
	{"env -u CLAUDECODE $X %s", false},
	{"env -u CLAUDECODE ${X:-sdlc} %s", false},
	{"env -u CLAUDE_CODE_SESSION_ID ${X:-sdlc} %s", false},
	{"env -u CLAUDE_PID ${X:-sdlc} %s", false},
	{"${E:-env} -i sdlc %s", false},
	{"${E:-env} -i /usr/local/bin/sdlc %s", false},
	{"& $env:X %s", true},
	{"$x='sdlc'; & $x %s", true},
	{`$s="sdlc"; & $s %s`, true},
}

// promoteReadings are the readings each spelling is asked under: Inspect, for
// the session working a story, ready to commit and not, and HumanDecisions,
// for every session, with a story waiting for the person and with none.
var promoteReadings = []struct {
	name string
	read func(command string, powerShell bool) (Finding, bool)
}{
	{"Inspect, ready to commit", func(command string, powerShell bool) (Finding, bool) {
		s := ready
		s.PowerShell = powerShell
		return Inspect(command, s)
	}},
	{"Inspect, not ready to commit", func(command string, powerShell bool) (Finding, bool) {
		s := notReady
		s.PowerShell = powerShell
		return Inspect(command, s)
	}},
	{"HumanDecisions, no story waits", func(command string, powerShell bool) (Finding, bool) {
		return HumanDecisions(command, powerShell, func(string) bool { return false })
	}},
	{"HumanDecisions, a story waits", func(command string, powerShell bool) (Finding, bool) {
		return HumanDecisions(command, powerShell, aStoryWaits)
	}},
}

func TestAC11PromoteIsRefusedAsApproveIsWhereTheShellMakesTheProgramWord(t *testing.T) {
	for _, made := range promoteMadeWords {
		t.Run(made.spelling, func(t *testing.T) {
			for _, reading := range promoteReadings {
				// The control: approve, spelt the same way, is refused under
				// this reading, so the row is about promote and not the spelling.
				control := remapSpelt(made.spelling, "approve US-001")
				want, ok := reading.read(control, made.powerShell)
				if !ok {
					t.Errorf("the control does not hold: %s lets %q through", reading.name, control)
					continue
				}
				for _, form := range promoteForms {
					command := remapSpelt(made.spelling, form)
					f, ok := reading.read(command, made.powerShell)
					if !ok || f.Rule != want.Rule && f.Rule != promoteRule || f.Route == "" {
						t.Errorf("AC-11 %s(%q) = %q, %v; want %s, as %q is refused, or %s, with a route",
							reading.name, command, f.Rule, ok, want.Rule, control, promoteRule)
					}
				}
			}
		})
	}
}

// Security F-1's other half: every one of the person's commands is one
// personOnly answers for, so the made-word reading refuses it, and the next one
// added to personsCommands cannot be left out of that list as promote was. The
// words are the ones its slash command runs (internal/hook/slash.go):
// /sdlc:assign runs `sdlc staffing assign`, every other one the subcommand of
// its own name.
func TestAC11EveryPersonsCommandIsRefusedWhereTheShellMakesTheProgramWord(t *testing.T) {
	if !slices.Contains(personsCommands, "promote") {
		t.Error("AC-11 personsCommands does not name promote")
	}
	for _, name := range personsCommands {
		line := name + " US-001"
		if name == "assign" {
			line = "staffing assign sdet --model opus"
		}
		if !personOnly(strings.Fields(line)) {
			t.Errorf("AC-11 personOnly(%q) = false: /sdlc:%s is a person's command", line, name)
		}
		for _, made := range []struct {
			spelling   string
			powerShell bool
		}{{"$X %s", false}, {"$(printf sd)lc %s", false}, {"& $env:X %s", true}} {
			command := remapSpelt(made.spelling, line)
			for _, reading := range promoteReadings {
				if f, ok := reading.read(command, made.powerShell); !ok || f.Route == "" {
					t.Errorf("AC-11 %s lets %q through: /sdlc:%s is a person's command", reading.name, command, name)
				}
			}
		}
	}
	// The controls: personOnly is not true of whatever sdlc is handed.
	for _, line := range []string{"status", "status --json", "log", "trace US-001", "staffing show", "doctor", "help promote"} {
		if personOnly(strings.Fields(line)) {
			t.Errorf("personOnly(%q) = true: it is not a person's command", line)
		}
	}
}

// AC-15 and THREATS E-1: a nested claude given /sdlc:promote is refused as it is
// given /sdlc:approve.
//
// A second Claude Code session started from a session that holds no story,
// given /sdlc:promote as its prompt, would make the person's decision as if
// they had typed it. It is refused as one given /sdlc:approve is, by the
// second-session reading HumanDecisions asks; a prompt that only says the word,
// or names another command, is not.
func TestAC15ASecondSessionGivenPromoteIsRefusedAsOneGivenApproveIs(t *testing.T) {
	tempHomeState(t)
	// The control: the same session given /sdlc:approve is refused so today.
	if f, ok := HumanDecisions(`claude -p "/sdlc:approve US-001"`, false, func(string) bool { return false }); !ok ||
		f.Rule != "story-stays-in-its-session" {
		t.Fatalf("the control does not hold: a second session given /sdlc:approve = %+v, %v", f, ok)
	}
	for _, command := range []string{
		`claude -p "/sdlc:promote US-001 mvp"`,
		`claude "/sdlc:promote US-001 production"`,
		`claude -p "/promote US-001 mvp"`,
		`claude -p "/SDLC:Promote US-001 mvp"`,
	} {
		f, ok := HumanDecisions(command, false, func(string) bool { return false })
		if !ok || f.Rule != "story-stays-in-its-session" || f.Route == "" {
			t.Errorf("AC-15 HumanDecisions(%q) = %+v, %v; want story-stays-in-its-session, with a route, from a session that holds no story",
				command, f, ok)
		}
	}
	for _, command := range []string{
		`claude -p "promote the story when it is ready"`,
		`claude -p "/sdlc:promoted US-001"`,
		"echo /sdlc:promote",
	} {
		if f, ok := HumanDecisions(command, false, func(string) bool { return false }); ok {
			t.Errorf("AC-15 %q, which names no person's command, was refused: %+v", command, f)
		}
	}
}

// THREATS T-2: HARDENING.md is written by sdlc alone.
func TestAC7HardeningMdCannotBeWrittenThroughTheShell(t *testing.T) {
	for _, command := range traceWrites("HARDENING.md") {
		refused(t, command, ready, ruleLoopState)
	}
	for _, command := range traceReads("HARDENING.md") {
		allowed(t, command, ready)
	}
	// A file of another name beside it, and one of its name deeper down, are
	// the story's: the rule is for HARDENING.md, not the story's directory.
	allowed(t, "echo x > .sdlc/stories/A-1/hardening-notes.md", ready)
	allowed(t, "echo x > .sdlc/stories/A-1/scratch/HARDENING.md", ready)
}

// THREATS T-3: the record promote keeps under the story's directory is loop
// state, as the record it was is.
func TestAC10TheEarlierRecordPromoteKeepsCannotBeWrittenThroughTheShell(t *testing.T) {
	for _, command := range []string{
		"echo {} > .sdlc/stories/A-1/poc/gate-record.json",
		"rm .sdlc/stories/A-1/poc/gate-record.json",
		"rm -r .sdlc/stories/A-1/poc",
		"rm -rf .sdlc/stories/A-1/mvp",
		"mv .sdlc/stories/A-1/poc /tmp/x",
		"echo x >> .sdlc/stories/A-1/poc/trace.jsonl",
		"echo x > .sdlc/stories/A-1/mvp/reviews/code_review-code-reviewer-1.md",
		"cd .sdlc/stories/A-1/poc && echo {} > gate-record.json",
	} {
		if _, ok := Inspect(command, ready); !ok {
			t.Errorf("AC-10 Inspect(%q) let a write to the kept record through", command)
		}
	}
	// A directory of the story's that is not a maturity's is not the kept
	// record: the rule is for the three levels' directories.
	allowed(t, "echo x > .sdlc/stories/A-1/pocket/notes.md", ready)
	allowed(t, "echo x > .sdlc/stories/A-1/scratch/gate-notes.md", ready)
}
