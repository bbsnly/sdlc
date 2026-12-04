package cli

// US-137: Gate 6 runs the change as its user would, and a landed story whose
// real run is still owed is listed until a person records it.
//
// What the tests bind that the criteria leave to the design, from the recorded
// decisions (DECISIONS.md):
//
//	SDLC-E0100        `sdlc gate verification pass` refused where commands.run
//	                  is set and VERIFICATION.md has no `## Run` section naming
//	                  one of the story's own criteria (AC-2, D-4); an empty
//	                  commands.run is one not set, as every command's is
//	--real-run        on `sdlc gate analysis pass`, needed or not-needed,
//	                  optional (D-5); kept on the gate record as real_run (D-7)
//	owed runs: <IDs>  a line of `sdlc status` and of `sdlc trace --all`, shown
//	                  only where a run is owed; owed_runs, a list of ids, in the
//	                  JSON of each (AC-5)
//	approve --ran     only for a landed story recorded needed and not yet run
//	                  (D-8), else SDLC-E0035; with --reject, --unfreeze or
//	                  --reason, SDLC-E0034, nothing recorded (D-6); inside
//	                  Claude Code SDLC-E0079 (D-1)
//	doctor            a warning, never a problem, naming commands.run where it
//	                  is not set (AC-3)
//
// The scaffolded story US-001 has the criteria AC-1 and AC-2.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const (
	us137RunCode     = "SDLC-E0100"
	us137Nothing     = "SDLC-E0035"
	us137BadArgument = "SDLC-E0034"
	us137InSession   = "SDLC-E0079"
)

// us137SetRun sets commands.run in the configuration on disk, keeping every
// other command.
func us137SetRun(t *testing.T, root, command string) {
	t.Helper()
	us137SetCommand(t, root, "run", command)
}

// us137SetCommand sets commands.<key> in the configuration on disk, keeping
// every other command.
func us137SetCommand(t *testing.T, root, key, command string) {
	t.Helper()
	path := filepath.Join(root, ".sdlc", "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	commands, _ := cfg["commands"].(map[string]any)
	if commands == nil {
		commands = map[string]any{}
	}
	commands[key] = command
	cfg["commands"] = commands
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// us137Through takes the active story through every gate, the analysis gate
// recorded with --real-run realRun where it is not empty.
func us137Through(t *testing.T, root, realRun string) {
	t.Helper()
	for _, gate := range model.Gates {
		satisfy(t, root, gate)
		args := []string{"gate", string(gate), "pass", "--note", "reached by US-137's helper"}
		if gate == model.GateAnalysis && realRun != "" {
			args = append(args, "--real-run", realRun)
		}
		mustRun(t, args...)
	}
}

// us137Landed is a project of two stories: US-001 taken through every gate,
// its real run recorded as realRun at Gate 2, and landed with `sdlc stop`;
// US-002 ready. Nothing is active.
func us137Landed(t *testing.T, realRun string) string {
	t.Helper()
	root := walkedCopy(t, "US-137: US-001 landed with --real-run "+realRun+", US-002 ready", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		addStory(t, root)
		mustRun(t, "start", "US-001")
		us137Through(t, root, realRun)
		mustRun(t, "stop")
	})
	chdir(t, root)
	return root
}

// us137Owed is what each listing says is owed: the ids on status's text line
// and in its JSON, and the same of `trace --all`. A listing with nothing owed
// gives nil.
type us137Owed struct {
	statusText, statusJSON, traceText, traceJSON []string
}

// us137OwedLine is the list straight after `owed runs:`, ids joined by a comma,
// a space or "and"; what the line says after the list, such as the command
// that clears one, is not read, so an id it repeats is not counted twice.
var us137OwedLine = regexp.MustCompile(`(?m)\bowed runs: ([A-Z][A-Z0-9]*-\d+(?:(?:,? and |, ?| )[A-Z][A-Z0-9]*-\d+)*)`)

func us137IDsOnLine(text string) []string {
	m := us137OwedLine.FindAllStringSubmatch(text, -1)
	if m == nil {
		return nil
	}
	var ids []string
	for _, line := range m {
		ids = append(ids, regexp.MustCompile(`[A-Z][A-Z0-9]*-\d+`).FindAllString(line[1], -1)...)
	}
	slices.Sort(ids)
	return ids
}

// us137StoryStatus is the story's status in the backlog on disk.
func us137StoryStatus(t *testing.T, root, id string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "user_stories.json"))
	if err != nil {
		t.Fatal(err)
	}
	var backlog struct {
		Stories []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"stories"`
	}
	if err := json.Unmarshal(raw, &backlog); err != nil {
		t.Fatal(err)
	}
	for _, s := range backlog.Stories {
		if s.ID == id {
			return s.Status
		}
	}
	t.Fatalf("%s is not in the backlog", id)
	return ""
}

// us137BothLanded is a project of two stories, each started, taken through
// every gate with its real run recorded needed at Gate 2, and landed, one after
// the other. Nothing is active.
func us137BothLanded(t *testing.T) string {
	t.Helper()
	root := walkedCopy(t, "US-137: US-001 and US-002 landed, both with --real-run needed", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		addStory(t, root)
		for _, id := range []string{"US-001", "US-002"} {
			mustRun(t, "start", id)
			us137Through(t, root, "needed")
			mustRun(t, "stop")
		}
	})
	chdir(t, root)
	return root
}

func us137Listings(t *testing.T) us137Owed {
	t.Helper()
	type owed struct {
		OwedRuns []string `json:"owed_runs"`
	}
	var o us137Owed
	o.statusText = us137IDsOnLine(mustRun(t, "status").stdout)
	o.statusJSON = decode[owed](t, mustRun(t, "status", "--json")).OwedRuns
	o.traceText = us137IDsOnLine(mustRun(t, "trace", "--all").stdout)
	o.traceJSON = decode[owed](t, mustRun(t, "trace", "--all", "--json")).OwedRuns
	return o
}

// us137Lists holds every listing to the ids given, each one on its own, so
// that a listing left out is seen.
func us137Lists(t *testing.T, when string, want ...string) {
	t.Helper()
	o := us137Listings(t)
	for _, l := range []struct {
		what string
		got  []string
	}{
		{"sdlc status, the `owed runs:` line", o.statusText},
		{"sdlc status --json, owed_runs", o.statusJSON},
		{"sdlc trace --all, the `owed runs:` line", o.traceText},
		{"sdlc trace --all --json, owed_runs", o.traceJSON},
	} {
		got := slices.Clone(l.got)
		slices.Sort(got)
		if !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("AC-5 %s, %s, lists %v, want %v", when, l.what, got, want)
		}
	}
}

// us137RecordBytes is US-001's gate record as it is on disk.
func us137RecordBytes(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// ---------------------------------------------------------------- AC-4

func TestUS137AC4TheAnalysisGateRecordsTheRealRunAndRefusesAnyOtherValue(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateAnalysis)
	satisfy(t, root, model.GateAnalysis)
	before := us137RecordBytes(t, root)
	for _, value := range []string{"maybe", "", "Needed", "yes"} {
		r := run(t, "gate", "analysis", "pass", "--note", "threats assessed", "--real-run", value)
		if r.code == 0 {
			t.Fatalf("AC-4 --real-run %q was taken: only needed and not-needed are", value)
		}
		if !strings.Contains(r.stderr, "--real-run") || r.stdout != "" {
			t.Errorf("AC-4 --real-run %q: the refusal does not name the flag:\nstdout %q\nstderr %q", value, r.stdout, r.stderr)
		}
		if after := us137RecordBytes(t, root); after != before {
			t.Errorf("AC-4 the refused --real-run %q changed the gate record", value)
		}
	}
	mustRun(t, "gate", "analysis", "pass", "--note", "threats assessed", "--real-run", "needed")
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Gates[string(model.GateAnalysis)]; got != "pass" {
		t.Errorf("AC-4 the analysis gate is %q after --real-run needed, want pass", got)
	}
	if record := us137RecordBytes(t, root); !strings.Contains(record, `"real_run"`) {
		t.Errorf("AC-4 D-7 the gate record keeps no real_run after --real-run needed:\n%s", record)
	}
}

// AC-4 gives --real-run to the analysis gate alone: taken quietly by another
// gate, a person's `needed` would be lost without a word.
func TestUS137AC4RealRunOnAnotherGateIsRefusedAndNothingIsRecorded(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GatePlan)
	satisfy(t, root, model.GatePlan)
	before := us137RecordBytes(t, root)
	r := run(t, "gate", "plan", "pass", "--note", "the plan is written", "--real-run", "needed")
	if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "--real-run") {
		t.Errorf("AC-4 gate plan pass --real-run needed: exit %d\nstdout %q\nstderr %q\nwant a refusal naming --real-run",
			r.code, r.stdout, r.stderr)
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-4 the refused --real-run on the plan gate changed the gate record")
	}
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Gates[string(model.GatePlan)]; got == "pass" {
		t.Error("AC-4 the plan gate was recorded passed with --real-run on it")
	}
}

// ---------------------------------------------------------------- AC-2

// us137Verification is VERIFICATION.md with the body given after its title.
func us137Verification(body string) string {
	return "# Verification — US-001\n\n## Commands\n\nEvery command green.\n\n" + body
}

func TestUS137AC2WithCommandsRunSetVerificationIsRefusedWithoutARunSectionNamingACriterion(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateVerification)
	us137SetRun(t, root, "./scripts/drive.sh")
	for _, c := range []struct{ name, doc string }{
		{"no Run section", us137Verification("## Criteria, re-derived\n\nAC-1 and AC-2 are covered.\n")},
		{"a Run section that names no criterion", us137Verification("## Run\n\n`./scripts/drive.sh` exited 0 and printed the id.\n")},
		{"a Run section naming AC-10, which the story does not have", us137Verification("## Run\n\n`./scripts/drive.sh` exited 0.\n\n- AC-10: printed the id.\n")},
		{"a Run section naming AC-3, which the story does not have", us137Verification("## Run\n\n`./scripts/drive.sh` exited 0.\n\n- AC-3: printed the id.\n")},
		{"the criterion named after the Run section ends", us137Verification("## Run\n\n`./scripts/drive.sh` exited 0.\n\n## Gaps\n\nAC-1 was observed.\n")},
		{"a criterion under ### Run, not ## Run", us137Verification("### Run\n\n`./scripts/drive.sh` exited 0.\n\n- AC-1: printed the id.\n")},
		{"## Run in a sentence, not a heading", us137Verification("The section ## Run is below. AC-1 was observed.\n")},
	} {
		t.Run("AC-2 "+c.name, func(t *testing.T) {
			mustRunWith(t, c.doc, "artifact", "write", "verification")
			r := run(t, "gate", "verification", "pass", "--note", "all commands green")
			if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, us137RunCode) {
				t.Fatalf("AC-2 %s: exit %d\nstdout %q\nstderr %q\nwant a refusal with %s", c.name, r.code, r.stdout, r.stderr, us137RunCode)
			}
			for _, want := range []string{"commands.run", "## Run"} {
				if !strings.Contains(r.stderr, want) {
					t.Errorf("AC-2 the refusal does not say %q:\n%s", want, r.stderr)
				}
			}
			if got := decode[statusPayload](t, mustRun(t, "status", "--json")); got.Gates[string(model.GateVerification)] == "pass" ||
				got.NextGate != string(model.GateVerification) {
				t.Errorf("AC-2 the refused pass was recorded: verification %q, next gate %q",
					got.Gates[string(model.GateVerification)], got.NextGate)
			}
		})
	}
	// The story's second criterion counts as much as its first.
	t.Run("AC-2 a Run section naming AC-2 passes", func(t *testing.T) {
		mustRunWith(t, us137Verification("## Run\n\n`./scripts/drive.sh` exited 0.\n\n- AC-2: the CLI printed the id.\n\n## Gaps\n"),
			"artifact", "write", "verification")
		if r := run(t, "gate", "verification", "pass", "--note", "all commands green"); r.code != 0 {
			t.Fatalf("AC-2 a `## Run` naming AC-2 was refused:\n%s", r.stderr)
		}
	})
}

func TestUS137AC2ARunSectionNamingTheFirstCriterionPasses(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateVerification)
	us137SetRun(t, root, "./scripts/drive.sh")
	mustRunWith(t, us137Verification("## Run\n\nCommand: `./scripts/drive.sh`, exit status 0.\n\n| AC | Observed |\n|---|---|\n| AC-1 | printed US-001 |\n"),
		"artifact", "write", "verification")
	if r := run(t, "gate", "verification", "pass", "--note", "all commands green"); r.code != 0 {
		t.Fatalf("AC-2 a `## Run` naming AC-1 was refused:\n%s", r.stderr)
	}
}

// AC-2 holds back a pass. A verifier that found the run missing records a
// fail, and refusing that too would leave the gate with nothing it can record.
func TestUS137AC2AFailIsRecordedWithCommandsRunSetAndNoRunSection(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateVerification)
	us137SetRun(t, root, "./scripts/drive.sh")
	mustRunWith(t, us137Verification("## Criteria, re-derived\n\nAC-1 was not run.\n"), "artifact", "write", "verification")
	if r := run(t, "gate", "verification", "fail", "--note", "the run is missing"); r.code != 0 {
		t.Fatalf("AC-2 a fail with no `## Run` was refused: exit %d\n%s", r.code, r.stderr)
	}
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Gates[string(model.GateVerification)]; got != "fail" {
		t.Errorf("AC-2 the verification gate is %q after a recorded fail, want fail", got)
	}
}

// AC-2 is a refusal only where commands.run is configured; an empty command is
// one not configured, as for every other command.
func TestUS137AC2AC3WithoutCommandsRunVerificationIsNotHeldToARunSection(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		set  bool
	}{{"not set", false}, {"empty", true}} {
		t.Run("AC-3 commands.run "+c.name, func(t *testing.T) {
			root := startedAt(t, model.GateVerification)
			chdir(t, root)
			if c.set {
				us137SetRun(t, root, "")
			}
			mustRunWith(t, us137Verification("## Criteria, re-derived\n\nAC-1 checked by hand.\n"), "artifact", "write", "verification")
			if r := run(t, "gate", "verification", "pass", "--note", "all commands green"); r.code != 0 {
				t.Fatalf("AC-3 with commands.run %s the verification gate was refused:\n%s", c.name, r.stderr)
			}
		})
	}
}

// ---------------------------------------------------------------- AC-3

func TestUS137AC3DoctorAdvisesSettingCommandsRunAsAWarningAndNotAProblem(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	// A project with a command configured, so that "no commands are
	// configured" is not the difference commands.run makes.
	us137SetCommand(t, root, "test", "true")
	mentions := func(c check) bool {
		return strings.Contains(c.Detail, "commands.run") || strings.Contains(c.Fix, "commands.run")
	}
	unset := run(t, "doctor", "--json")
	without := decode[doctorPayload](t, unset)
	advised := false
	for _, c := range without.Checks {
		if !mentions(c) {
			continue
		}
		if c.State != stateWarning {
			t.Errorf("AC-3 with commands.run not set, doctor says %q of it, want a warning: %+v", c.State, c)
		}
		if strings.Contains(c.Fix, "commands.run") {
			advised = true
		}
	}
	if !advised {
		t.Errorf("AC-3 with commands.run not set, doctor does not advise setting it:\n%s", unset.stdout)
	}

	us137SetRun(t, root, "true")
	set := run(t, "doctor", "--json")
	with := decode[doctorPayload](t, set)
	for _, c := range with.Checks {
		if mentions(c) && (c.State == stateWarning || c.State == stateProblem) {
			t.Errorf("AC-3 with commands.run set, doctor still says %q of it: %+v", c.State, c)
		}
	}
	// Advice changes neither the count of problems, the last line, nor the
	// exit status.
	if without.Problems != with.Problems || without.OK != with.OK || unset.code != set.code {
		t.Errorf("AC-3 the advice counted: %d problems and exit %d without commands.run, %d and exit %d with it",
			without.Problems, unset.code, with.Problems, set.code)
	}
	lastLine := func(out string) string {
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		return lines[len(lines)-1]
	}
	us137SetRun(t, root, "")
	textWithout := run(t, "doctor").stdout
	us137SetRun(t, root, "true")
	if a, b := lastLine(textWithout), lastLine(run(t, "doctor").stdout); a != b {
		t.Errorf("AC-3 the advice changed doctor's last line: %q without commands.run, %q with it", a, b)
	}
	if !strings.Contains(textWithout, "commands.run") {
		t.Errorf("AC-3 doctor's text does not name commands.run where it is not set:\n%s", textWithout)
	}
}

// A report that stops early says the line was skipped, so that nothing
// appears to have passed in silence: the run command line is in the order
// doctor walks.
func TestUS137AC3DoctorReportsTheRunCommandLineAsSkippedWhereTheConfigurationDoesNotRead(t *testing.T) {
	t.Parallel()
	root := project(t)
	mustRun(t, "init")
	writeFile(t, root, ".sdlc/config.json", "{ this is not JSON\n")
	for _, c := range decode[doctorPayload](t, run(t, "doctor", "--json")).Checks {
		if c.Name == "run command" {
			if c.State != stateSkipped {
				t.Errorf("AC-3 doctor's run command line is %+v, want it skipped", c)
			}
			return
		}
	}
	t.Error("AC-3 doctor's report, stopped at the configuration, has no run command line")
}

// ---------------------------------------------------------------- AC-5

func TestUS137AC5ALandedStoryRecordedNeededIsListedByStatusAndTraceUntilAPersonRecordsTheRun(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	us137Lists(t, "after US-001 landed recorded needed", "US-001")

	const ran = "ran sdlc approve in my own terminal; status stopped listing it"
	r := run(t, "approve", "US-001", "--ran", ran)
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("AC-5 sdlc approve US-001 --ran, by a person: exit %d\nstdout %q\nstderr %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stdout, "US-001") {
		t.Errorf("AC-5 approve --ran does not say which story's run it recorded: %q", r.stdout)
	}
	us137Lists(t, "after the person recorded the run")
	// A record of a run answers nothing: approve's answer to an escalation puts
	// the story back in progress, and a landed story stays landed.
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusDone) {
		t.Errorf("AC-5 US-001 is %q in the backlog after approve --ran, want %s", got, model.StatusDone)
	}
	// Who ran what, and when, stays on the story's record (THREATS: repudiation).
	if record := us137RecordBytes(t, root); !strings.Contains(record, ran) {
		t.Errorf("AC-5 the gate record does not keep what the person ran:\n%s", record)
	}

	// A run recorded is owed no longer, so a second one is refused.
	again := run(t, "approve", "US-001", "--ran", "a second time")
	if again.code != 1 || !strings.Contains(again.stderr, us137Nothing) {
		t.Errorf("AC-5 D-6 a second --ran: exit %d\nstderr %q\nwant %s", again.code, again.stderr, us137Nothing)
	}
	if record := us137RecordBytes(t, root); strings.Contains(record, "a second time") {
		t.Error("AC-5 D-6 the refused second --ran was recorded")
	}
}

// AC-5 lists owed runs, in the plural: every listing shows every landed story
// that owes one, and recording one run leaves the other listed.
func TestUS137AC5EveryLandedStoryThatOwesARunIsListedAndRanClearsOnlyItsOwn(t *testing.T) {
	t.Parallel()
	root := us137BothLanded(t)
	us137Lists(t, "with US-001 and US-002 both landed recorded needed", "US-001", "US-002")
	r := run(t, "approve", "US-002", "--ran", "ran US-002's command in a scratch repository")
	if r.code != 0 {
		t.Fatalf("AC-5 sdlc approve US-002 --ran: exit %d\nstderr %q", r.code, r.stderr)
	}
	us137Lists(t, "after the person recorded US-002's run", "US-001")
	if record := us137RecordBytes(t, root); strings.Contains(record, "ran US-002's command") {
		t.Error("AC-5 US-002's run was kept on US-001's record")
	}
	r = run(t, "approve", "US-001", "--ran", "ran US-001's command in a scratch repository")
	if r.code != 0 {
		t.Fatalf("AC-5 sdlc approve US-001 --ran: exit %d\nstderr %q", r.code, r.stderr)
	}
	us137Lists(t, "after the person recorded both runs")
}

func TestUS137AC5D5AStoryRecordedNotNeededOrNothingIsNeverListedAndOwesNoRun(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		at   func(t *testing.T) string
	}{
		{"recorded not-needed", func(t *testing.T) string { t.Helper(); return us137Landed(t, "not-needed") }},
		{"with nothing recorded", twoStoriesDone},
	} {
		t.Run("AC-5 "+c.name, func(t *testing.T) {
			root := c.at(t)
			us137Lists(t, "a landed story "+c.name)
			before := us137RecordBytes(t, root)
			r := run(t, "approve", "US-001", "--ran", "ran it anyway")
			if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, us137Nothing) {
				t.Errorf("AC-5 D-6 --ran on a story %s: exit %d\nstdout %q\nstderr %q\nwant %s",
					c.name, r.code, r.stdout, r.stderr, us137Nothing)
			}
			if !regexp.MustCompile(`(?i)\bowes?\b|real run`).MatchString(r.stderr) {
				t.Errorf("AC-5 D-6 the refusal of --ran does not say the story owes no real run:\n%s", r.stderr)
			}
			if after := us137RecordBytes(t, root); after != before {
				t.Error("AC-5 D-6 the refused --ran changed the gate record")
			}
		})
	}
}

func TestUS137AC5D8ARunIsNotOwedBeforeTheLandingAndCannotBeRecordedThen(t *testing.T) {
	t.Parallel()
	root := walkedCopy(t, "US-137: US-001 past Gate 2 with --real-run needed", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		mustRun(t, "start")
		reach(t, root, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		mustRun(t, "gate", "analysis", "pass", "--note", "threats assessed", "--real-run", "needed")
	})
	chdir(t, root)
	us137Lists(t, "before US-001 has landed")
	before := us137RecordBytes(t, root)
	r := run(t, "approve", "US-001", "--ran", "ran the work in progress")
	if r.code != 1 || !strings.Contains(r.stderr, us137Nothing) {
		t.Errorf("AC-5 D-8 --ran before the landing: exit %d\nstderr %q\nwant %s", r.code, r.stderr, us137Nothing)
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-5 D-8 the refused --ran changed the gate record")
	}
	us137Lists(t, "after a --ran refused before the landing")
}

func TestUS137AC5D6RanWithAnotherAnswerOrNoTextIsRefusedAndNothingIsRecorded(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	before := us137RecordBytes(t, root)
	for _, c := range []struct {
		name, code string
		args       []string
	}{
		{"with --reject", us137BadArgument, []string{"--ran", "x", "--reject", "no"}},
		{"with --unfreeze", us137BadArgument, []string{"--ran", "x", "--unfreeze", "--reason", "r"}},
		{"with --reason", us137BadArgument, []string{"--ran", "x", "--reason", "r"}},
		{"with no text", "", []string{"--ran", ""}},
		{"with only spaces", "", []string{"--ran", "   "}},
	} {
		t.Run("AC-5 "+c.name, func(t *testing.T) {
			r := run(t, append([]string{"approve", "US-001"}, c.args...)...)
			if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, c.code) {
				t.Errorf("AC-5 D-6 approve US-001 %s: exit %d\nstdout %q\nstderr %q\nwant a refusal %s",
					strings.Join(c.args, " "), r.code, r.stdout, r.stderr, c.code)
			}
			if !strings.Contains(r.stderr, "--ran") {
				t.Errorf("AC-5 D-6 the refusal does not name --ran:\n%s", r.stderr)
			}
			if after := us137RecordBytes(t, root); after != before {
				t.Error("AC-5 D-6 the refused approve changed the gate record")
			}
		})
	}
	us137Lists(t, "after every refused --ran", "US-001")
}

// D-1: --ran keeps approve's own check in the binary, SDLC-E0079, for every
// marker of Claude Code's environment.
func TestUS137AC5RanInsideClaudeCodeIsRefusedAsApproveIs(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	before := us137RecordBytes(t, root)
	for _, m := range icMarkers {
		r := icRun(t, root, map[string]string{m.name: m.value}, "approve", "US-001", "--ran", "the model says it ran it")
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, us137InSession) {
			t.Errorf("AC-5 approve --ran with %s set: exit %d\nstdout %q\nstderr %q\nwant %s",
				m.name, r.code, r.stdout, r.stderr, us137InSession)
		}
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-5 an approve --ran refused inside Claude Code changed the gate record")
	}
	us137Lists(t, "after --ran was refused inside Claude Code", "US-001")
}

// ---------------------------------------------------------------- AC-6

func TestUS137AC6AnOwedRunDoesNotStopTheNextStoryFromStarting(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	if r := run(t, "start"); r.code != 0 {
		t.Fatalf("AC-6 sdlc start was refused while US-001 owes a run:\n%s", r.stderr)
	}
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Active; got != "US-002" {
		t.Errorf("AC-6 the story started is %q, want US-002", got)
	}
	us137Lists(t, "with US-002 under way", "US-001")

	// Nor does the story under way stop the person recording the owed one, and
	// recording it leaves the story under way where it was.
	r := run(t, "approve", "US-001", "--ran", "ran US-001 while US-002 was under way")
	if r.code != 0 {
		t.Fatalf("AC-5 AC-6 sdlc approve US-001 --ran with US-002 active: exit %d\nstderr %q", r.code, r.stderr)
	}
	us137Lists(t, "after US-001's run was recorded with US-002 under way")
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Active; got != "US-002" {
		t.Errorf("AC-6 the active story is %q after US-001's run was recorded, want US-002", got)
	}
	for id, want := range map[string]model.Status{"US-001": model.StatusDone, "US-002": model.StatusInProgress} {
		if got := us137StoryStatus(t, root, id); got != string(want) {
			t.Errorf("AC-6 %s is %q in the backlog after US-001's run was recorded, want %s", id, got, want)
		}
	}
}
