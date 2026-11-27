package cli

// US-070: a story carries a maturity, poc, mvp or production; the loop reads it
// from the story's record from the start on; a finding declined as
// `maturity: <level>` goes to HARDENING.md and does not block; and only a
// person raises a done story's maturity, with `sdlc promote`.
//
// The record, status, staffing and trace are read as JSON by key, and the keys
// these rows name are the API the plan builds (TEST-PLAN.md, "Names"): the
// record's and status's `maturity`, and trace's `maturity`, `frozen_test_rows`
// and `maturity_declines`. The list of done stories below production in
// `sdlc status --json` is found by what an entry holds, not by its key.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const mtPromoteCode = "SDLC-E0096"

// mtSetStory sets one key of US-001 in root's backlog, or takes it out where
// value is nil, as a person edits the file.
func mtSetStory(t *testing.T, root, key string, value any) {
	t.Helper()
	path := filepath.Join(root, "user_stories.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var backlog map[string]any
	if err := json.Unmarshal(raw, &backlog); err != nil {
		t.Fatal(err)
	}
	stories, _ := backlog["stories"].([]any)
	found := false
	for _, s := range stories {
		story, _ := s.(map[string]any)
		if story["id"] != "US-001" {
			continue
		}
		found = true
		if value == nil {
			delete(story, key)
		} else {
			story[key] = value
		}
	}
	if !found {
		t.Fatal("the backlog has no US-001")
	}
	out, err := json.MarshalIndent(backlog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// mtStory is US-001 in root's backlog, by key.
func mtStory(t *testing.T, root string) map[string]any {
	t.Helper()
	var backlog struct {
		Stories []map[string]any `json:"stories"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "user_stories.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &backlog); err != nil {
		t.Fatal(err)
	}
	for _, s := range backlog.Stories {
		if s["id"] == "US-001" {
			return s
		}
	}
	t.Fatal("the backlog has no US-001")
	return nil
}

// mtSetDefault sets backlog.default_maturity in root's configuration.
func mtSetDefault(t *testing.T, root, level string) {
	t.Helper()
	setConfigOnDisk(t, root, "backlog", map[string]any{"path": "user_stories.json", "default_maturity": level})
}

// mtStarted is a project whose US-001 was given maturity (none where it is "")
// in the backlog, started, and taken through every gate before upTo, as a copy
// of a template the real commands made.
func mtStarted(t *testing.T, maturity string, upTo model.Gate) string {
	t.Helper()
	root := walkedCopy(t, "us070 started at "+maturity+", reached "+string(upTo), func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		if maturity != "" {
			mtSetStory(t, root, "maturity", maturity)
		}
		mustRun(t, "start")
		reach(t, root, upTo)
	})
	chdir(t, root)
	return root
}

// mtDone is a project whose US-001, given maturity in the backlog, was taken
// through every gate and stopped: done.
func mtDone(t *testing.T, maturity string) string {
	t.Helper()
	root := walkedCopy(t, "us070 done at "+maturity, func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		if maturity != "" {
			mtSetStory(t, root, "maturity", maturity)
		}
		mustRun(t, "start")
		reach(t, root, "")
		mustRun(t, "stop")
	})
	chdir(t, root)
	return root
}

// The two findings mtDoneWithDeclines declines for maturity.
const (
	mtNit1 = "nit internal/invoice.go: no test for an empty invoice"
	mtNit2 = "nit internal/refund.go: no test for a refund larger than the total"
)

// mtDoneWithDeclines is mtDone at poc where the architect's design review
// listed two findings and both were closed as declined for maturity: two
// entries of HARDENING.md, and two findings declined for maturity.
func mtDoneWithDeclines(t *testing.T) string {
	t.Helper()
	root := walkedCopy(t, "us070 done at poc with two declined for maturity", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		mtSetStory(t, root, "maturity", "poc")
		mustRun(t, "start")
		reach(t, root, model.GateDesignReview)
		approveWaited(t, model.GateDesignReview, "architect")
		fdMustReview(t, model.GateDesignReview, "architect", "approve", "--nits", "2",
			"--finding", mtNit1, "--finding", mtNit2)
		fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: poc")
		fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "maturity: poc")
		mustRun(t, "gate", "design_review", "pass", "--note", "reached by the test helper")
		fdPassFrom(t, root, model.GateImplementation, "")
		mustRun(t, "stop")
	})
	chdir(t, root)
	return root
}

// mtRecord is US-001's record on disk, by key.
func mtRecord(t *testing.T, root string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	return record
}

// mtStatus is `sdlc status --json`, by key.
func mtStatus(t *testing.T) map[string]any {
	t.Helper()
	return decode[map[string]any](t, mustRun(t, "status", "--json"))
}

// mtHardening is US-001's HARDENING.md, and whether it is there.
func mtHardening(t *testing.T, root string) (string, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", "HARDENING.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), true
}

// mtObjects is every JSON object inside v, v among them.
func mtObjects(v any) []map[string]any {
	var out []map[string]any
	switch v := v.(type) {
	case map[string]any:
		out = append(out, v)
		for _, x := range v {
			out = append(out, mtObjects(x)...)
		}
	case []any:
		for _, x := range v {
			out = append(out, mtObjects(x)...)
		}
	}
	return out
}

// mtHolds reports whether an object has each value among its own values.
func mtHolds(o map[string]any, values ...any) bool {
	for _, want := range values {
		found := false
		for _, v := range o {
			found = found || v == want
		}
		if !found {
			return false
		}
	}
	return true
}

// mtLine is the first line of text that matches pattern, or "".
func mtLine(text, pattern string) string {
	re := regexp.MustCompile(pattern)
	for line := range strings.SplitSeq(text, "\n") {
		if re.MatchString(line) {
			return line
		}
	}
	return ""
}

// ------------------------------------------------------------------ AC-1

func TestAC1AStoryWithoutMaturityIsWorkedAtBacklogDefaultMaturity(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, setDefault, story, want string
	}{
		{"AC-1 nothing set is worked at production, as today", "", "", "production"},
		{"AC-1 no maturity on the story is worked at the default", "mvp", "", "mvp"},
		{"AC-1 the default poc", "poc", "", "poc"},
		{"AC-1 the story's own maturity over the default", "mvp", "poc", "poc"},
		{"AC-1 a story at production under a poc default", "poc", "production", "production"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := gitProjectInitialised(t)
			if c.setDefault != "" {
				mtSetDefault(t, root, c.setDefault)
			}
			if c.story != "" {
				mtSetStory(t, root, "maturity", c.story)
			}
			mustRun(t, "start")
			if got := mtRecord(t, root)["maturity"]; got != c.want {
				t.Errorf("AC-1 the record keeps maturity %v, want %s", got, c.want)
			}
			if got := mtStatus(t)["maturity"]; got != c.want {
				t.Errorf("AC-1 sdlc status --json gives maturity %v, want %s", got, c.want)
			}
		})
	}
}

// AC-1 and decision D-4: a maturity outside the three is refused where an
// unknown status is, so `sdlc doctor` reports it and `sdlc start` never works
// it; a backlog.default_maturity outside them is refused as any setting the
// loop cannot use is.
func TestAC1AMaturityOutsideTheThreeIsRefusedByDoctorAndByStart(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"spike", "POC", "prod"} {
		t.Run("AC-1 the story's maturity "+value, func(t *testing.T) {
			t.Parallel()
			root := gitProjectInitialised(t)
			mtSetStory(t, root, "maturity", value)
			doctor := run(t, "doctor")
			said := doctor.stdout + doctor.stderr
			for _, want := range []string{"US-001", value, "maturity", "poc", "mvp", "production"} {
				if !strings.Contains(said, want) {
					t.Errorf("AC-1 sdlc doctor does not say %q of the maturity %q:\n%s", want, value, said)
				}
			}
			if doctor.code == 0 {
				t.Errorf("AC-1 sdlc doctor passed a backlog with maturity %q", value)
			}
			start := run(t, "start")
			if start.code == 0 || !strings.Contains(start.stderr, "SDLC-E0008") {
				t.Errorf("AC-1 sdlc start with maturity %q: exit %d, want SDLC-E0008:\n%s", value, start.code, start.stderr)
			}
			if _, err := os.Stat(filepath.Join(root, ".sdlc", "stories", "US-001", model.RecordFile)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("AC-1 a story with maturity %q was started: %v", value, err)
			}
		})
	}
	t.Run("AC-1 backlog.default_maturity spike", func(t *testing.T) {
		t.Parallel()
		root := gitProjectInitialised(t)
		mtSetDefault(t, root, "spike")
		doctor := run(t, "doctor")
		said := doctor.stdout + doctor.stderr
		for _, want := range []string{"default_maturity", "spike", "poc", "mvp", "production"} {
			if !strings.Contains(said, want) {
				t.Errorf("AC-1 sdlc doctor does not say %q of backlog.default_maturity spike:\n%s", want, said)
			}
		}
		if start := run(t, "start"); start.code == 0 || !strings.Contains(start.stderr, "SDLC-E0004") {
			t.Errorf("AC-1 sdlc start with backlog.default_maturity spike: exit %d, want SDLC-E0004:\n%s", start.code, start.stderr)
		}
	})
}

// ------------------------------------------------------------------ AC-2

func TestAC2AStartedStorysMaturityIsReadFromItsRecordNeverFromTheBacklog(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 a poc story edited to production after the start", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDoR)
		if got := mtRecord(t, root)["maturity"]; got != "poc" {
			t.Fatalf("AC-2 sdlc start recorded maturity %v, want poc", got)
		}
		for _, edit := range []any{"production", "mvp", nil} {
			mtSetStory(t, root, "maturity", edit)
			for range 2 { // as it stands, and after the iteration is resumed
				if got := mtStatus(t)["maturity"]; got != "poc" {
					t.Errorf("AC-2 with the backlog's maturity %v, status gives %v, want the record's poc", edit, got)
				}
				if got := mtRecord(t, root)["maturity"]; got != "poc" {
					t.Errorf("AC-2 with the backlog's maturity %v, the record holds %v, want poc", edit, got)
				}
				mustRun(t, "start")
			}
		}
	})
	t.Run("AC-2 a production story edited to poc after the start", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "", model.GateDoR)
		mtSetStory(t, root, "maturity", "poc")
		mustRun(t, "start")
		if got := mtStatus(t)["maturity"]; got != "production" {
			t.Errorf("AC-2 a backlog edited to poc after the start lowered the story to %v", got)
		}
	})
	// THREATS E-3 and decision D-1: a record an older sdlc saved without the
	// field reads as production, the strictest, never as the backlog's.
	t.Run("AC-2 a record that lost its maturity reads as production", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDoR)
		if got := mtRecord(t, root)["maturity"]; got != "poc" {
			t.Fatalf("AC-2 sdlc start recorded maturity %v, want poc", got)
		}
		editRecord(t, root, func(r map[string]any) { delete(r, "maturity") })
		if got := mtStatus(t)["maturity"]; got != "production" {
			t.Errorf("AC-2 a record with no maturity reads as %v, want production", got)
		}
	})
}

// ------------------------------------------------------------------ AC-6, AC-7

// mtBlock is the architect's design-review block with the important findings
// given.
func mtBlock(t *testing.T, findings ...string) {
	t.Helper()
	args := []string{"--important", string(rune('0' + len(findings)))}
	for _, f := range findings {
		args = append(args, "--finding", f)
	}
	fdMustReview(t, model.GateDesignReview, "architect", "block", args...)
}

const (
	mtImportant1 = "important internal/invoice.go: a negative total is not refused"
	mtImportant2 = "important internal/refund.go: a refund is never checked against the invoice"
)

// AC-6: at poc a block still stops the gate wherever one of its important
// findings is open or declined for anything but the record's own maturity.
func TestAC6AtPocABlockStopsTheGateUnlessEveryImportantFindingIsDeclinedForThatMaturity(t *testing.T) {
	t.Parallel()
	root := mtStarted(t, "poc", model.GateDesignReview)
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Fatalf("AC-6 the story is worked at %v, not poc", got)
	}
	approveWaited(t, model.GateDesignReview, "architect")
	mtBlock(t, mtImportant1, mtImportant2)
	passes := func(why string, want bool) {
		t.Helper()
		r := run(t, "gate", "design_review", "pass", "--note", why)
		if got := r.code == 0; got != want {
			t.Errorf("AC-6 %s: the design review passed = %v, want %v:\n%s", why, got, want, r.stderr)
		}
	}
	passes("both findings open", false)
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: poc")
	passes("one finding open", false)
	fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "the plan's step 3 covers it")
	passes("one finding declined for another reason", false)
	if r := fdClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "maturity: mvp"); r.code == 0 {
		passes("one finding declined for a maturity the story is not worked at", false)
	}
	fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "maturity: poc")
	passes("AC-7 every important finding declined for the story's maturity", true)
	_ = root
}

// AC-6 and AC-5: at production a decline for maturity stops nothing and is
// written nowhere.
func TestAC6AtProductionADeclineForMaturityLeavesTheBlockStoppingAndWritesNoHardening(t *testing.T) {
	t.Parallel()
	root := planned(t)
	if got := mtStatus(t)["maturity"]; got != "production" {
		t.Fatalf("AC-6 the story is worked at %v, not production", got)
	}
	approveWaited(t, model.GateDesignReview, "architect")
	mtBlock(t, mtImportant1)
	for _, reason := range []string{"maturity: production", "maturity: poc"} {
		fdClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", reason)
		if r := run(t, "gate", "design_review", "pass", "--note", reason); r.code == 0 {
			t.Errorf("AC-6 at production a block declined as %q no longer stops the gate", reason)
		}
	}
	if text, ok := mtHardening(t, root); ok {
		t.Errorf("AC-6 at production a decline was written to HARDENING.md:\n%s", text)
	}
}

// AC-6: maturity lowers no bar the project has; thresholds.coverage_min holds
// the implementation gate of a poc story as it holds every other.
func TestAC6AtPocTheCoverageMinimumStillHoldsTheImplementationGate(t *testing.T) {
	t.Parallel()
	root := mtStarted(t, "poc", model.GateImplementation)
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Fatalf("AC-6 the story is worked at %v, not poc", got)
	}
	setConfigOnDisk(t, root, "commands", map[string]any{"coverage": "echo 50"})
	setConfigOnDisk(t, root, "thresholds", map[string]any{"coverage_min": 95, "mutation_min": 0})
	r := run(t, "gate", "implementation", "pass", "--note", "coverage 50")
	if r.code == 0 || !strings.Contains(r.stderr, "SDLC-E0095") {
		t.Errorf("AC-6 a poc story passed the implementation gate at 50%% coverage against 95: exit %d\n%s", r.code, r.stderr)
	}
}

// AC-7 and decision D-13: a finding declined as `maturity: <level>` at the
// record's level goes to HARDENING.md with the reviewer, the finding and its
// file, and the block it was raised in no longer stops the gate. A decline for
// another reason, or for another level, is not written there.
func TestAC7AFindingDeclinedForMaturityGoesToHardeningAndDoesNotBlock(t *testing.T) {
	t.Parallel()
	root := mtStarted(t, "poc", model.GateDesignReview)
	approveWaited(t, model.GateDesignReview, "architect", "security")
	fdMustReview(t, model.GateDesignReview, "security", "approve", "--nits", "2",
		"--finding", "nit internal/audit.go: the log line has no time", "--finding", "nit internal/audit.go: a stale comment")
	fdMustClose(t, model.GateDesignReview, "security", "F-1", "--declined", "--reason", "the plan's step 2 adds the time")
	fdClose(t, model.GateDesignReview, "security", "F-2", "--declined", "--reason", "maturity: mvp")
	mtBlock(t, mtImportant1)
	if r := run(t, "gate", "design_review", "pass"); r.code == 0 {
		t.Fatal("AC-7 the design review passed over an open block: nothing below means anything")
	}
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: poc")
	text, ok := mtHardening(t, root)
	if !ok {
		t.Fatal("AC-7 a finding declined as `maturity: poc` left no .sdlc/stories/US-001/HARDENING.md")
	}
	for _, want := range []string{"architect", "F-1", "a negative total is not refused", "internal/invoice.go"} {
		if !strings.Contains(text, want) {
			t.Errorf("AC-7 HARDENING.md does not hold %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"the log line has no time", "a stale comment"} {
		if strings.Contains(text, not) {
			t.Errorf("AC-7 HARDENING.md holds %q, which was not declined for the story's maturity:\n%s", not, text)
		}
	}
	if r := run(t, "gate", "design_review", "pass", "--note", "declined for maturity"); r.code != 0 {
		t.Errorf("AC-7 the block whose finding was declined for maturity still stops the gate:\n%s", r.stderr)
	}
}

// AC-7: a block whose findings were all declined for maturity is not a round
// that did not converge: the reviewer's third block at poc still sends the gate
// nowhere, where at production the second sends it to the arbiter (the
// control).
func TestAC7BlocksDeclinedForMaturityAreNotRoundsThatDidNotConverge(t *testing.T) {
	t.Parallel()
	add := func(t *testing.T, finding string) arReview {
		t.Helper()
		return decode[arReview](t, mustRunWith(t, "# architect\n", "review", "add", "design_review", "architect", "block",
			"--important", "1", "--finding", finding, "--json"))
	}
	t.Run("AC-7 control: at production the second block goes to the arbiter", func(t *testing.T) {
		t.Parallel()
		planned(t)
		add(t, "important internal/a.go: round 1")
		fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "another story's")
		if got := add(t, "important internal/a.go: round 2"); got.Arbiter != "architect-arbiter" {
			t.Fatalf("the control does not hold: the second block went to %q", got.Arbiter)
		}
	})
	t.Run("AC-7 at poc", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDesignReview)
		for i, id := range []string{"F-1", "F-2", "F-3"} {
			got := add(t, "important internal/a.go: round "+string(rune('1'+i)))
			if got.Arbiter != "" || got.HandedOver != "" {
				t.Errorf("AC-7 block %d at poc, after each before it was declined for maturity, went to %q and handed over %q",
					i+1, got.Arbiter, got.HandedOver)
			}
			fdMustClose(t, model.GateDesignReview, "architect", id, "--declined", "--reason", "maturity: poc")
		}
		if record := readRecord(t, root, "US-001"); len(record.Escalations) != 0 {
			t.Errorf("AC-7 the story was handed over: %+v", record.Escalations)
		}
		approveWaited(t, model.GateDesignReview, "architect")
		if r := run(t, "gate", "design_review", "pass"); r.code != 0 {
			t.Errorf("AC-7 the design review did not pass on blocks declined for maturity:\n%s", r.stderr)
		}
	})
}

// mtDeclineFollows blocks the design review with mtImportant1, declines it as
// `maturity: <reason>`, and holds whether that lets the gate pass and goes to
// HARDENING.md, which it does exactly where reason is the record's level.
func mtDeclineFollows(t *testing.T, root, reason string, lifts bool) {
	t.Helper()
	approveWaited(t, model.GateDesignReview, "architect")
	mtBlock(t, mtImportant1)
	fdClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: "+reason)
	r := run(t, "gate", "design_review", "pass", "--note", "declined as maturity: "+reason)
	if passed := r.code == 0; passed != lifts {
		t.Errorf("a block declined as `maturity: %s`: the design review passed = %v, want %v:\n%s", reason, passed, lifts, r.stderr)
	}
	text, _ := mtHardening(t, root)
	if written := strings.Contains(text, "a negative total is not refused"); written != lifts {
		t.Errorf("a finding declined as `maturity: %s`: written to HARDENING.md = %v, want %v:\n%s", reason, written, lifts, text)
	}
}

// AC-7 at mvp: a finding asking for more than mvp calls for is declined as
// `maturity: mvp` into HARDENING.md and does not block; one declined as
// `maturity: poc`, a level the story is not worked at, does neither.
func TestAC7AtMvpADeclineForMvpGoesToHardeningAndADeclineForPocDoesNot(t *testing.T) {
	t.Parallel()
	t.Run("AC-7 maturity: mvp at mvp", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "mvp", model.GateDesignReview)
		if got := mtStatus(t)["maturity"]; got != "mvp" {
			t.Fatalf("AC-7 the story is worked at %v, not mvp", got)
		}
		mtDeclineFollows(t, root, "mvp", true)
	})
	t.Run("AC-7 maturity: poc at mvp", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "mvp", model.GateDesignReview)
		if got := mtStatus(t)["maturity"]; got != "mvp" {
			t.Fatalf("AC-7 the story is worked at %v, not mvp", got)
		}
		mtDeclineFollows(t, root, "poc", false)
	})
}

// AC-2 for the decline rule: the gate reads the maturity from the record, so a
// backlog edited after the start, either way, changes nothing. A gate that read
// the backlog would let the production story's block through and hold the poc
// story's.
func TestAC2TheDeclineRuleFollowsTheRecordNotTheBacklogEditedAfterTheStart(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 a poc story whose backlog now says production", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDesignReview)
		mtSetStory(t, root, "maturity", "production")
		mtDeclineFollows(t, root, "poc", true)
	})
	t.Run("AC-2 a production story whose backlog now says poc", func(t *testing.T) {
		t.Parallel()
		root := planned(t)
		mtSetStory(t, root, "maturity", "poc")
		if got := mtStatus(t)["maturity"]; got != "production" {
			t.Fatalf("AC-2 the story is read as %v after the backlog edit, want the record's production", got)
		}
		mtDeclineFollows(t, root, "poc", false)
	})
}

// ------------------------------------------------------------------ AC-8

// AC-8 and decision D-7: the project manager learns the maturity from
// `sdlc staffing show`, which reads the record. The project manager is on here,
// as it is in a project `sdlc init` wrote, and the staffing it records is the
// one the helpers' walk records at Gate 2.
func TestAC8StaffingShowGivesTheStorysMaturityFromItsRecord(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	setTeamAgentOnDisk(t, root, "project-manager", map[string]any{"enabled": true})
	setTeamAgentOnDisk(t, root, "test-reviewer", map[string]any{"enabled": true})
	mtSetStory(t, root, "maturity", "poc")
	mustRun(t, "start")
	reach(t, root, model.GateAnalysis)
	satisfy(t, root, model.GateAnalysis)
	if got := decode[statusPayload](t, mustRun(t, "status", "--json")).Staffing; got != "recorded" {
		t.Fatalf("the project manager's staffing is %q, want recorded: nothing below reads what the project manager reads", got)
	}
	mtSetStory(t, root, "maturity", "production")
	if line := mtLine(mustRun(t, "staffing", "show").stdout, `(?i)\bmaturity\b.*\bpoc\b`); line == "" {
		t.Errorf("AC-8 sdlc staffing show does not give the maturity poc:\n%s", mustRun(t, "staffing", "show").stdout)
	}
	if got := decode[map[string]any](t, mustRun(t, "staffing", "show", "--json"))["maturity"]; got != "poc" {
		t.Errorf("AC-8 sdlc staffing show --json gives maturity %v, want the record's poc", got)
	}
}

// ------------------------------------------------------------------ AC-9

// AC-9: promote raises the maturity and leaves the experimental mark in the
// documentation for the story to remove.
func TestAC9PromoteLeavesTheExperimentalMarkInTheDocumentation(t *testing.T) {
	t.Parallel()
	root := mtDone(t, "poc")
	const doc = "# Invoices\n\n> **Experimental (maturity: poc).** This may change.\n\nInvoices are numbered.\n"
	writeFile(t, root, "docs/invoices.md", doc)
	commitEverything(t, root)
	mustRun(t, "promote", "US-001", "production")
	raw, err := os.ReadFile(filepath.Join(root, "docs", "invoices.md"))
	if err != nil || string(raw) != doc {
		t.Errorf("AC-9 promote changed the documentation's experimental mark (%v):\n%s", err, raw)
	}
}

// ------------------------------------------------------------------ AC-10

func TestAC10PromoteRaisesADoneStoryToReadyAndKeepsItsEarlierRecordReadable(t *testing.T) {
	t.Parallel()
	root := mtDoneWithDeclines(t)
	dir := filepath.Join(root, ".sdlc", "stories", "US-001")
	recordBefore, err := os.ReadFile(filepath.Join(dir, model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	hardening, ok := mtHardening(t, root)
	if !ok {
		t.Fatal("AC-10 the done poc story has no HARDENING.md to carry")
	}
	logged := func() bool {
		var doc struct {
			Entries []struct {
				Story string `json:"story"`
			} `json:"entries"`
		}
		if err := json.Unmarshal([]byte(mustRun(t, "log", "--all", "--json").stdout), &doc); err != nil {
			t.Fatal(err)
		}
		for _, e := range doc.Entries {
			if e.Story == "US-001" {
				return true
			}
		}
		return false
	}
	if !logged() {
		t.Fatal("sdlc log --all does not list the done story before promote: nothing below means anything")
	}

	out := mustRun(t, "promote", "US-001", "mvp").stdout
	for _, want := range []string{"US-001", "poc", "mvp"} {
		if !strings.Contains(out, want) {
			t.Errorf("AC-10 promote does not say %q:\n%s", want, out)
		}
	}
	story := mtStory(t, root)
	if story["maturity"] != "mvp" || story["status"] != "ready" {
		t.Errorf("AC-10 after promote the backlog holds maturity %v and status %v, want mvp and ready", story["maturity"], story["status"])
	}
	archived, err := os.ReadFile(filepath.Join(dir, "poc", model.RecordFile))
	if err != nil || string(archived) != string(recordBefore) {
		t.Errorf("AC-10 the poc record is not kept as it was under .sdlc/stories/US-001/poc/ (%v)", err)
	}
	if after, ok := mtHardening(t, root); !ok || after != hardening {
		t.Errorf("AC-10 HARDENING.md was not carried as it was:\n%s", after)
	}
	if !logged() {
		t.Error("AC-10 sdlc log --all no longer lists the story whose earlier record promote kept")
	}
	trace := run(t, "trace", "US-001")
	if trace.code != 0 || !strings.Contains(trace.stdout, "poc") {
		t.Errorf("AC-10 sdlc trace US-001 does not read the poc record after promote: exit %d\n%s%s", trace.code, trace.stdout, trace.stderr)
	}
	if r := run(t, "trace", "US-001", "--json"); r.code != 0 {
		t.Errorf("AC-10 sdlc trace US-001 --json after promote: exit %d\n%s", r.code, r.stderr)
	}

	// The next start begins the story again at mvp, with HARDENING.md there
	// for its Gate 2.
	mustRun(t, "start", "US-001")
	status := mtStatus(t)
	if status["maturity"] != "mvp" || status["next_gate"] != "dor" {
		t.Errorf("AC-10 the promoted story starts at maturity %v and gate %v, want mvp and dor", status["maturity"], status["next_gate"])
	}
	if _, ok := mtHardening(t, root); !ok {
		t.Error("AC-10 HARDENING.md is gone when the promoted story starts again")
	}
}

// ------------------------------------------------------------------ AC-11

// mtRefusedAndUnchanged runs promote with args and holds it to a refusal under
// code that changed nothing.
func mtRefusedAndUnchanged(t *testing.T, root, code string, args ...string) {
	t.Helper()
	before := icRecord(t, root)
	r := run(t, append([]string{"promote"}, args...)...)
	if r.code == 0 {
		t.Errorf("AC-11 sdlc promote %s went ahead:\n%s", strings.Join(args, " "), r.stdout)
	}
	if code != "" && !strings.Contains(r.stderr, code) {
		t.Errorf("AC-11 sdlc promote %s was refused without %s:\n%s", strings.Join(args, " "), code, r.stderr)
	}
	if !strings.Contains(r.stderr, "fix  ") {
		t.Errorf("AC-11 the refusal of sdlc promote %s does not say what to do:\n%s", strings.Join(args, " "), r.stderr)
	}
	if after := icRecord(t, root); !maps.Equal(before, after) {
		t.Errorf("AC-11 the refused sdlc promote %s changed the project", strings.Join(args, " "))
	}
}

func TestAC11PromoteRefusesAStoryNotDoneALevelNotAboveAndAValueOutsideTheThree(t *testing.T) {
	t.Parallel()
	t.Run("AC-11 a story under way", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDoR)
		mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", "mvp")
	})
	t.Run("AC-11 a story never started", func(t *testing.T) {
		t.Parallel()
		root := gitProjectInitialised(t)
		mtSetStory(t, root, "maturity", "poc")
		mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", "mvp")
	})
	t.Run("AC-11 a story whose record passed every gate and is not done in the backlog", func(t *testing.T) {
		t.Parallel()
		root := mtDone(t, "poc")
		mtSetStory(t, root, "status", "ready")
		mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", "mvp")
	})
	t.Run("AC-11 the same level and a lower one", func(t *testing.T) {
		t.Parallel()
		root := mtDone(t, "mvp")
		mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", "mvp")
		mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", "poc")
		r := run(t, "promote", "US-001", "poc")
		if !strings.Contains(r.stderr, "mvp") {
			t.Errorf("AC-11 the refusal of a lower maturity does not name the story's own, mvp:\n%s", r.stderr)
		}
	})
	t.Run("AC-11 a story done at production has nowhere to go", func(t *testing.T) {
		t.Parallel()
		root := mtDone(t, "")
		for _, level := range []string{"production", "mvp", "poc"} {
			mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", level)
		}
	})
	t.Run("AC-11 a value outside the three", func(t *testing.T) {
		t.Parallel()
		root := mtDone(t, "poc")
		dirs := func() []string {
			entries, err := os.ReadDir(filepath.Join(root, ".sdlc", "stories", "US-001"))
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, e := range entries {
				if e.IsDir() {
					out = append(out, e.Name())
				}
			}
			return out
		}
		before := dirs()
		for _, value := range []string{"spike", "POC", "Production", "../x", "production/..", " mvp", ""} {
			mtRefusedAndUnchanged(t, root, mtPromoteCode, "US-001", value)
		}
		if after := dirs(); strings.Join(after, ",") != strings.Join(before, ",") {
			t.Errorf("AC-11 a refused promote left a directory in the story's: %v, was %v", after, before)
		}
	})
	t.Run("AC-11 a story the backlog does not have", func(t *testing.T) {
		t.Parallel()
		root := mtDone(t, "poc")
		mtRefusedAndUnchanged(t, root, "SDLC-E0009", "Z-9", "mvp")
		if r := run(t, "promote", "Z-9", "mvp"); !strings.Contains(r.stderr, "Z-9") {
			t.Errorf("AC-11 the refusal of a story the backlog does not have does not name Z-9:\n%s", r.stderr)
		}
	})
}

// AC-11 and AC-15: promote is a person's command as approve is: run with any
// of Claude Code's markers it is refused with SDLC-E0079 first and changes
// nothing, and from a terminal outside Claude Code it runs.
func TestAC11PromoteIsAPersonsCommandRefusedInsideClaudeCode(t *testing.T) {
	t.Parallel()
	root := mtDone(t, "poc")
	c := icCommand{"sdlc promote", "/sdlc:promote", []string{"promote", "US-001", "mvp"}}
	before := icRecord(t, root)
	all := map[string]string{}
	for _, m := range icMarkers {
		all[m.name] = m.value
		icRefused(t, icRun(t, root, map[string]string{m.name: m.value}, c.args...), icInClaudeCode, c)
	}
	icRefused(t, icRun(t, root, all, c.args...), icInClaudeCode, c)
	if after := icRecord(t, root); !maps.Equal(before, after) {
		t.Fatal("AC-11 promote refused inside Claude Code changed the project")
	}
	if r := icRun(t, root, map[string]string{}, c.args...); r.code != 0 {
		t.Errorf("AC-11 promote from a terminal outside Claude Code was refused:\n%s", r.stderr)
	}
}

// ------------------------------------------------------------------ AC-12

func TestAC12StatusShowsTheMaturityOfTheStoryInProgress(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ maturity, want string }{{"poc", "poc"}, {"mvp", "mvp"}, {"", "production"}} {
		t.Run("AC-12 "+c.want, func(t *testing.T) {
			t.Parallel()
			mtStarted(t, c.maturity, model.GateDoR)
			if got := mtStatus(t)["maturity"]; got != c.want {
				t.Errorf("AC-12 sdlc status --json gives maturity %v, want %s", got, c.want)
			}
			if out := mustRun(t, "status").stdout; mtLine(out, `(?i)\bmaturity\b.*\b`+c.want+`\b`) == "" {
				t.Errorf("AC-12 sdlc status does not show the maturity %s:\n%s", c.want, out)
			}
		})
	}
}

func TestAC12StatusListsTheDoneStoriesBelowProductionWithTheirHardeningEntries(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		project func(t *testing.T) string
		entries float64
	}{
		{"AC-12 a poc story with two entries", mtDoneWithDeclines, 2},
		{"AC-12 a poc story with none", func(t *testing.T) string { t.Helper(); return mtDone(t, "poc") }, 0},
		{"AC-12 an mvp story with none", func(t *testing.T) string { t.Helper(); return mtDone(t, "mvp") }, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := c.project(t)
			level := mtStory(t, root)["maturity"]
			listed := false
			for _, o := range mtObjects(mtStatus(t)) {
				listed = listed || mtHolds(o, "US-001", level, c.entries)
			}
			if !listed {
				t.Errorf("AC-12 sdlc status --json lists no entry holding US-001, %v and %v entries:\n%s",
					level, c.entries, mustRun(t, "status", "--json").stdout)
			}
			out := mustRun(t, "status").stdout
			pattern := `US-001\b.*\b` + fmt.Sprint(level) + `\b.*\b` + string(rune('0'+int(c.entries))) + `\b`
			if mtLine(out, pattern) == "" {
				t.Errorf("AC-12 sdlc status has no line giving US-001, %v and its %v entries:\n%s", level, c.entries, out)
			}
		})
	}
	t.Run("AC-12 a story done at production is not listed", func(t *testing.T) {
		t.Parallel()
		mtDone(t, "")
		for _, o := range mtObjects(mtStatus(t)) {
			if mtHolds(o, "US-001", "production") {
				t.Errorf("AC-12 sdlc status --json lists the production story US-001 as below production: %v", o)
			}
		}
	})
}

// AC-12 and decision D-6: trace gives each story's maturity, its frozen test
// rows (the test files new or changed since the story's base at its first
// freeze: the walk writes one) and its findings declined for maturity.
func TestAC12TraceReportsMaturityFrozenTestRowsAndFindingsDeclinedForMaturity(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		project  func(t *testing.T) string
		maturity string
		declined float64
	}{
		{"AC-12 a poc story with two declines", mtDoneWithDeclines, "poc", 2},
		{"AC-12 a production story with none", func(t *testing.T) string { t.Helper(); return mtDone(t, "") }, "production", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.project(t)
			one := decode[map[string]any](t, mustRun(t, "trace", "US-001", "--json"))
			var row map[string]any
			var all struct {
				Stories []map[string]any `json:"stories"`
			}
			if err := json.Unmarshal([]byte(mustRun(t, "trace", "--all", "--json").stdout), &all); err != nil {
				t.Fatal(err)
			}
			for _, s := range all.Stories {
				if s["story"] == "US-001" {
					row = s
				}
			}
			for what, got := range map[string]map[string]any{"sdlc trace US-001 --json": one, "sdlc trace --all --json": row} {
				if got["maturity"] != c.maturity || got["frozen_test_rows"] != float64(1) || got["maturity_declines"] != c.declined {
					t.Errorf("AC-12 %s gives maturity %v, frozen_test_rows %v and maturity_declines %v, want %s, 1 and %v",
						what, got["maturity"], got["frozen_test_rows"], got["maturity_declines"], c.maturity, c.declined)
				}
			}
			text := mustRun(t, "trace", "US-001").stdout
			for what, pattern := range map[string]string{
				"the maturity":                       `(?i)\bmaturity\b.*\b` + c.maturity + `\b`,
				"the frozen test rows":               `(?i)\bfrozen test rows\b\D*\b1\b`,
				"the findings declined for maturity": `(?i)declined.*maturity.*\b` + string(rune('0'+int(c.declined))) + `\b|(?i)maturity.*declined.*\b` + string(rune('0'+int(c.declined))) + `\b`,
			} {
				if mtLine(text, pattern) == "" {
					t.Errorf("AC-12 sdlc trace US-001 does not give %s:\n%s", what, text)
				}
			}
		})
	}
}
