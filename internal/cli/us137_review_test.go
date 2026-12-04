package cli

// US-137, the rows the design review asked for (PLAN.md, Rows to add: R-1 to
// R-8 and R-13 to R-15), with the security arbiter's two cases (F-3 in R-14,
// F-4 in R-15).
//
// What these bind that the criteria leave to the design, from the plan's Step 3
// and Step 6:
//
//	--real-run         refused with SDLC-E0034, nothing recorded, on any outcome
//	                   but pass, whose fix names `sdlc gate analysis pass`;
//	                   `not-needed` refused once the commit gate has passed or
//	                   the record says needed, whose fixes name `sdlc approve`;
//	                   `needed` after a commit-gate pass taken only while a gate
//	                   before the commit gate has reopened it and the story is
//	                   not done
//	real_run           a member of `sdlc status --json` for the active story,
//	                   absent until Gate 2 records it
//	approve --ran      with no story id, SDLC-E0034 naming
//	                   `sdlc approve <ID> --ran`; its text printed on one line
//	promote            SDLC-E0096 while a landed story owes a run
//	owed runs:         says where the run is written and what to record, and
//	                   which stories' records could not be read

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// us137Refused holds r to a refusal: exit 1, nothing on stdout, and stderr
// saying each of wants.
func us137Refused(t *testing.T, r result, what string, wants ...string) {
	t.Helper()
	if r.code != 1 || r.stdout != "" {
		t.Errorf("%s: exit %d, stdout %q, want exit 1 and nothing on stdout\nstderr %q", what, r.code, r.stdout, r.stderr)
	}
	for _, want := range wants {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("%s: the refusal does not say %q:\n%s", what, want, r.stderr)
		}
	}
}

// us137Recorded is what US-001's gate record holds of its real run.
type us137Recorded struct {
	RealRun *struct {
		Needed bool   `json:"needed"`
		Ran    string `json:"ran"`
	} `json:"real_run"`
	Events []model.Event `json:"events"`
}

func us137Record(t *testing.T, root string) us137Recorded {
	t.Helper()
	var rec us137Recorded
	if err := json.Unmarshal([]byte(us137RecordBytes(t, root)), &rec); err != nil {
		t.Fatalf("US-001's gate record does not decode: %v", err)
	}
	return rec
}

// us137RealRunEvents is the record's events of type real_run, in order.
func (rec us137Recorded) us137RealRunEvents() []model.Event {
	var out []model.Event
	for _, e := range rec.Events {
		if e.Type == "real_run" {
			out = append(out, e)
		}
	}
	return out
}

// us137DropRealRun writes US-001's gate record back without its real_run
// member, every other member kept, as a release older than US-137 saves it.
func us137DropRealRun(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json")
	var members map[string]json.RawMessage
	if err := json.Unmarshal([]byte(us137RecordBytes(t, root)), &members); err != nil {
		t.Fatal(err)
	}
	if _, ok := members["real_run"]; !ok {
		t.Fatalf("US-001's gate record holds no real_run to drop: nothing below would mean anything")
	}
	delete(members, "real_run")
	out, err := json.MarshalIndent(members, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// us137StatusRealRun is the real_run member of `sdlc status --json`, and
// whether there is one.
func us137StatusRealRun(t *testing.T) (string, bool) {
	t.Helper()
	members := decode[map[string]json.RawMessage](t, mustRun(t, "status", "--json"))
	raw, ok := members["real_run"]
	if !ok {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("real_run in sdlc status --json is not a string: %s", raw)
	}
	return value, true
}

// us137OwedRunsLine is the line of out that says `owed runs:`.
func us137OwedRunsLine(t *testing.T, what, out string) string {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "owed runs:") {
			return line
		}
	}
	t.Errorf("%s has no `owed runs:` line:\n%s", what, out)
	return ""
}

// ---------------------------------------------------------------- AC-4

// R-1 (security F-1, F-8, F-9): a landed story's answer is not rewritten from
// a session, not even after `gate retro pending` has put the story back in
// progress, which a key on the backlog's `done` would have let through.
func TestUS137AC4ARealRunIsNotRewrittenOnceTheCommitGateHasPassed(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	before := us137RecordBytes(t, root)

	// (a) Refused on the command line alone, before the store opens.
	for _, outcome := range []string{"pending", "fail"} {
		r := run(t, "gate", "analysis", outcome, "--story", "US-001", "--real-run", "not-needed", "--note", "x")
		us137Refused(t, r, "AC-4 gate analysis "+outcome+" --real-run not-needed on a landed story",
			us137BadArgument, "--real-run", "sdlc gate analysis pass")
	}
	// (b) A pass reaches the record, and is sent to the person's command.
	lower := []string{"gate", "analysis", "pass", "--story", "US-001", "--real-run", "not-needed", "--note", "x"}
	us137Refused(t, run(t, lower...), "AC-4 gate analysis pass --real-run not-needed on a landed story",
		us137BadArgument, "--real-run", "sdlc approve")
	if after := us137RecordBytes(t, root); after != before {
		t.Errorf("AC-4 a refused --real-run on a landed story changed its gate record")
	}
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusDone) {
		t.Errorf("AC-4 US-001 is %q after the refused --real-run, want %s", got, model.StatusDone)
	}
	us137Lists(t, "after --real-run not-needed was refused on the landed story", "US-001")

	// (c) The backlog no longer says done, and the history still holds the
	// commit-gate pass.
	mustRun(t, "gate", "retro", "pending", "--story", "US-001", "--note", "x")
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusInProgress) {
		t.Fatalf("AC-4 US-001 is %q after gate retro pending, want %s: the case below is not reached",
			got, model.StatusInProgress)
	}
	reopened := us137RecordBytes(t, root)
	us137Refused(t, run(t, lower...), "AC-4 gate analysis pass --real-run not-needed after gate retro pending",
		us137BadArgument, "--real-run", "sdlc approve")
	if after := us137RecordBytes(t, root); after != reopened {
		t.Errorf("AC-4 a refused --real-run after gate retro pending changed the gate record")
	}
	if rec := us137Record(t, root); rec.RealRun == nil || !rec.RealRun.Needed {
		t.Errorf("AC-4 after gate retro pending and a refused not-needed, real_run is %+v, want needed", rec.RealRun)
	}

	// (d) Passed again, the story is done and listed as before.
	mustRun(t, "gate", "retro", "pass", "--story", "US-001", "--note", "x")
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusDone) {
		t.Errorf("AC-4 US-001 is %q after gate retro pass, want %s", got, model.StatusDone)
	}
	us137Lists(t, "after gate retro passed again", "US-001")

	// (e) Recorded not-needed, check 5 has nothing to refuse, so only a check
	// that reads the history refuses the same answer once the backlog no
	// longer says done (test-reviewer-arbiter F-6).
	root = us137Landed(t, "not-needed")
	mustRun(t, "gate", "retro", "pending", "--story", "US-001", "--note", "x")
	reopened = us137RecordBytes(t, root)
	us137Refused(t, run(t, lower...), "AC-4 gate analysis pass --real-run not-needed on a not-needed story after gate retro pending",
		us137BadArgument, "--real-run", "sdlc approve")
	if after := us137RecordBytes(t, root); after != reopened {
		t.Errorf("AC-4 a refused --real-run on a not-needed story after gate retro pending changed the gate record")
	}
}

// R-2 (security F-1): the flag says what Gate 2 found, and only a pass records
// it. The pass at the end shows the refusals were of the outcome, not of a
// flag the command does not know.
func TestUS137AC4RealRunIsTakenOnlyWithAPass(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateAnalysis)
	satisfy(t, root, model.GateAnalysis)
	before := us137RecordBytes(t, root)
	for _, outcome := range []string{"fail", "pending"} {
		r := run(t, "gate", "analysis", outcome, "--real-run", "needed", "--note", "x")
		us137Refused(t, r, "AC-4 gate analysis "+outcome+" --real-run needed",
			us137BadArgument, "--real-run", "sdlc gate analysis pass")
		if after := us137RecordBytes(t, root); after != before {
			t.Errorf("AC-4 the refused gate analysis %s --real-run changed the gate record", outcome)
		}
	}
	if r := run(t, "gate", "analysis", "pass", "--real-run", "needed", "--note", "x"); r.code != 0 {
		t.Errorf("AC-4 gate analysis pass --real-run needed, after the refusals: exit %d\n%s", r.code, r.stderr)
	}
}

// R-3 (red-team F-1): the verifier and the advocate compare the value recorded
// with ANALYSIS.md, so status has to show it.
func TestUS137AC4StatusShowsTheRealRunRecordedForTheActiveStory(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"not-needed", "needed"} {
		root := startedAt(t, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		if got, ok := us137StatusRealRun(t); ok {
			t.Errorf("AC-4 before Gate 2 sdlc status --json has real_run %q, want no member", got)
		}
		mustRun(t, "gate", "analysis", "pass", "--note", "x", "--real-run", value)
		if got, ok := us137StatusRealRun(t); !ok || got != value {
			t.Errorf("AC-4 after --real-run %s sdlc status --json has real_run %q (present %v), want %q", value, got, ok, value)
		}
	}
}

// R-14 (security-arbiter F-1, F-3): a session raises the answer and never
// lowers it, and a record an older release saved without the field still
// says needed through its events.
func TestUS137AC4ARecordedNeededIsNotLoweredAndNotNeededCanBeRaised(t *testing.T) {
	t.Parallel()
	t.Run("AC-4 needed then not-needed", func(t *testing.T) {
		root := startedAt(t, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		mustRun(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "needed")
		before := us137RecordBytes(t, root)
		us137Refused(t, run(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "not-needed"),
			"AC-4 --real-run not-needed over a recorded needed", us137BadArgument, "--real-run")
		if after := us137RecordBytes(t, root); after != before {
			t.Error("AC-4 the refused lowering changed the gate record")
		}
		if got, _ := us137StatusRealRun(t); got != "needed" {
			t.Errorf("AC-4 after the refused lowering sdlc status --json has real_run %q, want needed", got)
		}
	})
	t.Run("AC-4 not-needed then needed", func(t *testing.T) {
		root := startedAt(t, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		mustRun(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "not-needed")
		mustRun(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "needed")
		if got, _ := us137StatusRealRun(t); got != "needed" {
			t.Errorf("AC-4 after a raise sdlc status --json has real_run %q, want needed", got)
		}
	})
	t.Run("AC-4 needed, the field dropped by an older release, then not-needed", func(t *testing.T) {
		root := startedAt(t, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		mustRun(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "needed")
		us137DropRealRun(t, root)
		before := us137RecordBytes(t, root)
		us137Refused(t, run(t, "gate", "analysis", "pass", "--note", "x", "--real-run", "not-needed"),
			"AC-4 --real-run not-needed over a needed kept only in the events", us137BadArgument, "--real-run")
		if after := us137RecordBytes(t, root); after != before {
			t.Error("AC-4 the refused lowering changed the gate record an older release saved")
		}
		if got, _ := us137StatusRealRun(t); got != "needed" {
			t.Errorf("AC-4 on a record saved without the field, sdlc status --json has real_run %q, want needed", got)
		}
	})
}

// us137ToTheCommitGate is a project whose US-001 is active and passed every
// gate up to and including the commit gate, Gate 2 recorded not-needed, and
// not the retro.
func us137ToTheCommitGate(t *testing.T) string {
	t.Helper()
	root := walkedCopy(t, "US-137: US-001 through the commit gate with --real-run not-needed", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		addStory(t, root)
		mustRun(t, "start", "US-001")
		for _, gate := range model.Gates {
			if gate == model.GateRetro {
				break
			}
			satisfy(t, root, gate)
			args := []string{"gate", string(gate), "pass", "--note", "reached by US-137's helper"}
			if gate == model.GateAnalysis {
				args = append(args, "--real-run", "not-needed")
			}
			mustRun(t, args...)
		}
	})
	chdir(t, root)
	return root
}

// R-15 (security-arbiter F-2, F-4): after a commit-gate pass, `needed` is taken
// only while a gate before the commit gate has reopened it and the story is
// not done, and a raise keeps the run a person recorded.
func TestUS137AC4NeededIsTakenAfterTheCommitGateOnlyWhileItIsReopenedAndTheStoryIsNotDone(t *testing.T) {
	t.Parallel()
	t.Run("AC-4 a landed story recorded not-needed", func(t *testing.T) {
		root := us137Landed(t, "not-needed")
		before := us137RecordBytes(t, root)
		us137Refused(t, run(t, "gate", "analysis", "pass", "--story", "US-001", "--real-run", "needed", "--note", "x"),
			"AC-4 --real-run needed on a done story", us137BadArgument, "--real-run")
		if after := us137RecordBytes(t, root); after != before {
			t.Error("AC-4 the refused raise on a done story changed its gate record")
		}
		if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusDone) {
			t.Errorf("AC-4 US-001 is %q after the refused raise, want %s", got, model.StatusDone)
		}
		us137Lists(t, "after the refused raise on a done story")
	})
	t.Run("AC-4 the commit gate standing, then reopened", func(t *testing.T) {
		root := us137ToTheCommitGate(t)
		before := us137RecordBytes(t, root)
		us137Refused(t, run(t, "gate", "analysis", "pass", "--real-run", "needed", "--note", "x"),
			"AC-4 --real-run needed with the commit gate standing", us137BadArgument, "--real-run")
		if after := us137RecordBytes(t, root); after != before {
			t.Fatal("AC-4 the refused raise with the commit gate standing changed the gate record")
		}
		mustRun(t, "gate", "verification", "pending", "--note", "x")
		if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Gates[string(model.GateCommit)]; got == "pass" {
			t.Fatalf("AC-4 the commit gate still passes after gate verification pending: the case below is not reached")
		}
		reopened := us137RecordBytes(t, root)
		us137Refused(t, run(t, "gate", "analysis", "pass", "--real-run", "not-needed", "--note", "x"),
			"AC-4 --real-run not-needed after a commit-gate pass, the commit gate reopened", us137BadArgument, "--real-run")
		if after := us137RecordBytes(t, root); after != reopened {
			t.Error("AC-4 the refused not-needed after the reopen changed the gate record")
		}
		if r := run(t, "gate", "analysis", "pass", "--real-run", "needed", "--note", "x"); r.code != 0 {
			t.Fatalf("AC-4 --real-run needed with the commit gate reopened and the story not done: exit %d\n%s", r.code, r.stderr)
		}
		if got, _ := us137StatusRealRun(t); got != "needed" {
			t.Errorf("AC-4 after the raise sdlc status --json has real_run %q, want needed", got)
		}
	})
	t.Run("AC-4 a raise keeps the run a person recorded", func(t *testing.T) {
		root := us137Landed(t, "needed")
		mustRun(t, "approve", "US-001", "--ran", "x")
		events := len(us137Record(t, root).us137RealRunEvents())
		mustRun(t, "gate", "verification", "pending", "--story", "US-001", "--note", "x")
		if r := run(t, "gate", "analysis", "pass", "--story", "US-001", "--real-run", "needed", "--note", "x"); r.code != 0 {
			t.Fatalf("AC-4 --real-run needed on a reopened story whose run is recorded: exit %d\n%s", r.code, r.stderr)
		}
		rec := us137Record(t, root)
		if rec.RealRun == nil || !rec.RealRun.Needed || rec.RealRun.Ran != "x" {
			t.Errorf("AC-4 after a raise, real_run is %+v, want needed with the person's run x kept", rec.RealRun)
		}
		if got := len(rec.us137RealRunEvents()); got != events {
			t.Errorf("AC-4 a raise over a recorded run wrote %d real_run events, want none", got-events)
		}
	})
}

// ---------------------------------------------------------------- AC-5

// R-4 (human-advocate F-2): a run is recorded on a story the person names, and
// the active story is not taken for it.
func TestUS137AC5RanWithoutAStoryIdIsRefused(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	before := us137RecordBytes(t, root)
	check := func(when string) {
		t.Helper()
		r := run(t, "approve", "--ran", "x")
		us137Refused(t, r, "AC-5 approve --ran with no story id, "+when, us137BadArgument, "--ran", "sdlc approve <ID> --ran")
		for _, code := range []string{"SDLC-E0011", us137Nothing} {
			if strings.Contains(r.stderr, code) {
				t.Errorf("AC-5 approve --ran with no story id, %s, was refused with %s:\n%s", when, code, r.stderr)
			}
		}
		if after := us137RecordBytes(t, root); after != before {
			t.Errorf("AC-5 the refused approve --ran with no id, %s, changed US-001's record", when)
		}
		us137Lists(t, "after approve --ran with no id, "+when, "US-001")
	}
	check("with nothing active")
	mustRun(t, "start")
	check("with US-002 active")
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Active; got != "US-002" {
		t.Errorf("AC-5 the active story is %q after approve --ran with no id, want US-002", got)
	}
	if got := us137StoryStatus(t, root, "US-002"); got != string(model.StatusInProgress) {
		t.Errorf("AC-5 US-002 is %q after approve --ran with no id, want %s", got, model.StatusInProgress)
	}
}

// R-5 (human-advocate F-3, F-12; red-team F-11): promote would take a story off
// every list unrecorded, so it waits for the person's run.
func TestUS137AC5PromoteIsRefusedWhileALandedStoryOwesARun(t *testing.T) {
	t.Parallel()
	root := walkedCopy(t, "US-137: US-001 landed at poc with --real-run needed", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		mtSetStory(t, root, "maturity", "poc")
		addStory(t, root)
		mustRun(t, "start", "US-001")
		us137Through(t, root, "needed")
		mustRun(t, "stop")
	})
	chdir(t, root)
	before := us137RecordBytes(t, root)
	r := run(t, "promote", "US-001", "mvp")
	us137Refused(t, r, "AC-5 promote US-001 mvp while it owes a run", mtPromoteCode)
	fixed := false
	for line := range strings.SplitSeq(r.stderr, "\n") {
		if strings.HasPrefix(line, "  fix  ") && strings.Contains(line, "sdlc approve") && strings.Contains(line, "--ran") {
			fixed = true
		}
	}
	if !fixed {
		t.Errorf("AC-5 the promote refusal's fix line does not name sdlc approve and --ran:\n%s", r.stderr)
	}
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusDone) {
		t.Errorf("AC-5 US-001 is %q after the refused promote, want %s", got, model.StatusDone)
	}
	if got := us137BacklogMaturity(t, root); got != "poc" {
		t.Errorf("AC-5 US-001's maturity is %q after the refused promote, want poc", got)
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-5 the refused promote changed US-001's gate record")
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "stories", "US-001", "poc")); !os.IsNotExist(err) {
		t.Errorf("AC-5 the refused promote kept the record at poc (%v)", err)
	}
	us137Lists(t, "after the refused promote", "US-001")

	mustRun(t, "approve", "US-001", "--ran", "x")
	if r := run(t, "promote", "US-001", "mvp"); r.code != 0 {
		t.Errorf("AC-5 promote US-001 mvp after the run was recorded: exit %d\n%s", r.code, r.stderr)
	}
}

// us137BacklogMaturity is US-001's maturity in the backlog on disk.
func us137BacklogMaturity(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "user_stories.json"))
	if err != nil {
		t.Fatal(err)
	}
	var backlog struct {
		Stories []struct {
			ID       string `json:"id"`
			Maturity string `json:"maturity"`
		} `json:"stories"`
	}
	if err := json.Unmarshal(raw, &backlog); err != nil {
		t.Fatal(err)
	}
	for _, s := range backlog.Stories {
		if s.ID == "US-001" {
			return s.Maturity
		}
	}
	t.Fatal("US-001 is not in the backlog")
	return ""
}

// R-6 (perf F-2, red-team F-3, security F-7, architect F-4): a record status
// cannot read is said to hide an owed run, not passed over in silence.
func TestUS137AC5AnUnreadableLandedRecordIsSaidNotToListItsOwedRun(t *testing.T) {
	t.Parallel()
	root := us137BothLanded(t)
	writeFile(t, root, ".sdlc/stories/US-002/gate-record.json", "{")
	r := run(t, "status")
	if r.code != 0 {
		t.Fatalf("AC-5 sdlc status with US-002's record unreadable: exit %d\n%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "US-002") || !strings.Contains(r.stderr, "real run") {
		t.Errorf("AC-5 sdlc status does not warn that US-002's real run is not listed:\n%s", r.stderr)
	}
	if got := us137IDsOnLine(r.stdout); len(got) != 1 || got[0] != "US-001" {
		t.Errorf("AC-5 the owed runs line lists %v, want [US-001]:\n%s", got, r.stdout)
	}
	if line := us137OwedRunsLine(t, "sdlc status", r.stdout); !strings.Contains(line, "not known for US-002") {
		t.Errorf("AC-5 the owed runs line does not say US-002's run is not known:\n%s", line)
	}
	got := decode[struct {
		OwedRuns        []string `json:"owed_runs"`
		OwedRunsUnknown []string `json:"owed_runs_unknown"`
	}](t, mustRun(t, "status", "--json"))
	if len(got.OwedRuns) != 1 || got.OwedRuns[0] != "US-001" {
		t.Errorf("AC-5 owed_runs is %v, want [US-001]", got.OwedRuns)
	}
	if len(got.OwedRunsUnknown) != 1 || got.OwedRunsUnknown[0] != "US-002" {
		t.Errorf("AC-5 owed_runs_unknown is %v, want [US-002]", got.OwedRunsUnknown)
	}
}

// R-7 (human-advocate F-9; architect F-6; red-team F-6, F-14; security F-5): a
// person's text is kept as typed and printed on one line, so it cannot forge a
// line of the output.
func TestUS137AC5ARanTextOfSeveralLinesIsPrintedOnOneLine(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	const typed = "line one\nline two"
	r := mustRun(t, "approve", "US-001", "--ran", typed)
	if body := strings.TrimSuffix(r.stdout, "\n"); body == "" || strings.Contains(body, "\n") {
		t.Errorf("AC-5 approve --ran printed %q, want exactly one line", r.stdout)
	}
	for _, want := range []string{"US-001", `line one\nline two`} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("AC-5 approve --ran's line does not say %q: %q", want, r.stdout)
		}
	}
	rec := us137Record(t, root)
	if rec.RealRun == nil || rec.RealRun.Ran != typed {
		t.Errorf("AC-5 real_run on the record is %+v, want ran to be the text as typed, %q", rec.RealRun, typed)
	}
	events := rec.us137RealRunEvents()
	if len(events) == 0 || events[len(events)-1].Message != `ran: line one\nline two` {
		t.Errorf("AC-5 the last real_run event is %+v, want the message %q", events, `ran: line one\nline two`)
	}

	// The refusal of a second run quotes the stored text, on one line too
	// (security F-12, test-reviewer-arbiter F-3).
	before := us137RecordBytes(t, root)
	again := run(t, "approve", "US-001", "--ran", "a second time")
	us137Refused(t, again, "AC-5 a second approve --ran after a text of several lines", us137Nothing, `line one\nline two`)
	if strings.Contains(again.stderr, typed) {
		t.Errorf("AC-5 the refusal of a second --ran prints the stored text across two lines:\n%s", again.stderr)
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-5 the refused second --ran changed the gate record")
	}
}

// What approve --ran prints with --json is API: the members Step 6 of the plan
// names (test-reviewer-arbiter F-4).
func TestUS137AC5RanWithJSONSaysTheStoryAndTheRun(t *testing.T) {
	t.Parallel()
	us137Landed(t, "needed")
	got := decode[struct {
		OK    bool   `json:"ok"`
		Story string `json:"story"`
		Ran   string `json:"ran"`
	}](t, mustRun(t, "approve", "US-001", "--ran", "x", "--json"))
	if !got.OK || got.Story != "US-001" || got.Ran != "x" {
		t.Errorf("AC-5 approve US-001 --ran x --json printed %+v, want ok, story US-001 and ran x", got)
	}
	us137Lists(t, "after approve --ran --json")
}

// With nothing owed, the clause about a record that could not be read is the
// whole of what status says of owed runs (test-reviewer-arbiter F-5).
func TestUS137AC5AnUnreadableLandedRecordIsSaidNotToListItsOwedRunWhenNothingElseIsOwed(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	writeFile(t, root, ".sdlc/stories/US-001/gate-record.json", "{")
	r := run(t, "status")
	if r.code != 0 {
		t.Fatalf("AC-5 sdlc status with US-001's record unreadable: exit %d\n%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "US-001") || !strings.Contains(r.stderr, "real run") {
		t.Errorf("AC-5 sdlc status does not warn that US-001's real run is not listed:\n%s", r.stderr)
	}
	if !strings.Contains(r.stdout, "not known for US-001") {
		t.Errorf("AC-5 sdlc status does not say US-001's run is not known when nothing else is owed:\n%s", r.stdout)
	}
	if got := us137IDsOnLine(r.stdout); len(got) != 0 {
		t.Errorf("AC-5 the owed runs line lists %v, want nothing owed:\n%s", got, r.stdout)
	}
	got := decode[struct {
		OwedRuns        []string `json:"owed_runs"`
		OwedRunsUnknown []string `json:"owed_runs_unknown"`
	}](t, mustRun(t, "status", "--json"))
	if len(got.OwedRuns) != 0 {
		t.Errorf("AC-5 owed_runs is %v, want empty", got.OwedRuns)
	}
	if len(got.OwedRunsUnknown) != 1 || got.OwedRunsUnknown[0] != "US-001" {
		t.Errorf("AC-5 owed_runs_unknown is %v, want [US-001]", got.OwedRunsUnknown)
	}
}

// R-8 (human-advocate F-6): the line says where the run is written and what to
// record, so a person can act on it without reading the source.
func TestUS137AC5TheOwedRunsLineSaysWhereTheRunIsWrittenAndWhatToRecord(t *testing.T) {
	t.Parallel()
	us137Landed(t, "needed")
	for _, args := range [][]string{{"status"}, {"trace", "--all"}} {
		what := "sdlc " + strings.Join(args, " ")
		line := us137OwedRunsLine(t, what, mustRun(t, args...).stdout)
		for _, want := range []string{"ANALYSIS.md", "## Real run", `--ran "<what you ran and what it showed>"`} {
			if !strings.Contains(line, want) {
				t.Errorf("AC-5 the owed runs line of %s does not say %q:\n%s", what, want, line)
			}
		}
	}
}

// R-13 (security F-11): every release before US-137 drops real_run when it
// saves a record and keeps the events, and the run is still owed.
func TestUS137AC5AnOwedRunSurvivesARecordSavedWithoutTheField(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	us137DropRealRun(t, root)
	us137Lists(t, "with real_run dropped from US-001's record", "US-001")
	mustRun(t, "approve", "US-001", "--ran", "x")
	us137Lists(t, "after the run was recorded on a record saved without the field")
	if rec := us137Record(t, root); rec.RealRun == nil || rec.RealRun.Ran != "x" {
		t.Errorf("AC-5 real_run is %+v after approve --ran x, want ran x", rec.RealRun)
	}

	// Saved again by an older release, the recorded run is read from the last
	// real_run event, so it is neither owed again nor erased by a raise
	// (test-reviewer-arbiter F-2).
	us137DropRealRun(t, root)
	us137Lists(t, "with real_run dropped again after the run was recorded")
	events := len(us137Record(t, root).us137RealRunEvents())
	mustRun(t, "gate", "verification", "pending", "--story", "US-001", "--note", "x")
	mustRun(t, "gate", "analysis", "pass", "--story", "US-001", "--real-run", "needed", "--note", "x")
	if got := len(us137Record(t, root).us137RealRunEvents()); got != events {
		t.Errorf("AC-5 a raise over a recorded run kept only in the events wrote %d real_run events, want none", got-events)
	}

	// A story whose last real_run event is not-needed owes nothing once the
	// field is dropped (test-reviewer-arbiter F-7).
	root = us137Landed(t, "not-needed")
	us137DropRealRun(t, root)
	us137Lists(t, "with real_run dropped from a story recorded not-needed")
}
