package cli

// US-141: when an agent's work falls short, its staffing rises one step at a
// time: a check it was not given, then effort up to team.effort_ceiling, then
// the next model. `sdlc staffing amend`, the project manager's command, refuses
// a re-staffing that skips a step (AC-3); `sdlc staffing assign`, a person's, is
// not limited. Each amendment keeps the step it took (D-1), which `staffing
// show` lists (AC-4) and `trace --all` counts (AC-5).
//
// The person's answers (ANALYSIS.md, PQ-1 and PQ-2, both A): a model step that
// keeps the effort is taken, and a second raise of an agent that has not run
// since the first is not refused. Each amend is judged alone, against the row.
//
// What the tests bind that the criteria leave to the design, from the recorded
// decisions:
//
//	SDLC-E0099                  the refusal of a skipped step (AC-3)
//	"step" on each amendment    "check", "effort", "model", or "lower" for an
//	                            amend that only lowers; none for an agent left
//	                            out or brought in, or a person's assign (D-1, D-3)
//	amend AGENT --reason "check ..."
//	                            with no other flag records a check (D-2)
//	re-staffings on the second line of trace --all, and "restaffings" on each
//	                            row of its JSON, by step (D-9); an amendment
//	                            with no step is not counted (D-10)
//
// Positions in the project's lists are the ranking, so every project here names
// its models m1, m2 and m3, which no provider has. With efforts low, medium,
// high, xhigh and max, and no ceiling written, the ceiling is high.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const lbCode = "SDLC-E0099" // a re-staffing that skips a step of the order

// lbEfforts is the effort list of the projects here, lowest first.
var lbEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// lbSection is the team section: three models, five efforts, and perf with a
// lowest effort of high, so that the floor can be asked against the order.
func lbSection() map[string]any {
	return map[string]any{
		"models":  []string{"m1", "m2", "m3"},
		"efforts": lbEfforts,
		"agents": map[string]any{
			"perf": map[string]any{"lowest": map[string]any{"effort": "high"}},
		},
	}
}

// lbStart is what each agent is first asked for. Each test moves an agent of
// its own, so the rows it reads are the ones it changed. The red team is left
// out by the staffing, so that it is never asked for anything.
var lbStart = map[string][2]string{
	"implementer":     {"m1", "medium"},
	"sdet":            {"m1", "low"},
	"architect":       {"m1", "high"},
	"researcher":      {"m2", "high"},
	"verifier":        {"m1", "xhigh"}, // above the ceiling, as a first staffing may ask
	"code-reviewer":   {"m3", "high"},  // the top model at the ceiling: no step is left
	"security":        {"m2", "medium"},
	"test-reviewer":   {"m1", "medium"},
	"bookkeeper":      {"m1", "low"},
	"perf":            {"m1", "high"},
	"human-advocate":  {"m1", "medium"},
	"project-manager": {"m1", "medium"},
}

// lbDoc is a staffing of every agent the plugin ships: each in rows needed at
// what it gives, every other at fallback, and the ones named left out.
func lbDoc(rows map[string][2]string, fallback [2]string, leftOut ...string) stfDoc {
	var doc stfDoc
	for _, name := range stfAgents {
		at, ok := rows[name]
		if !ok {
			at = fallback
		}
		a := stfAgent{Agent: name, Needed: true, Reason: name + " has work on this story",
			AskedModel: at[0], AskedEffort: at[1], AskedReason: "where the order starts for it"}
		if slices.Contains(leftOut, name) {
			a = stfAgent{Agent: name, Needed: false, Reason: "the story gives " + name + " nothing to read"}
		}
		doc.Agents = append(doc.Agents, a)
	}
	return doc
}

// lbBegun is a project with lbSection, its story started, found ready and
// staffed as lbStart says. A walked template: the real commands make it once
// per package run.
func lbBegun(t *testing.T) string {
	t.Helper()
	root, _ := walkedCopyNoted(t, "US-141: staffed on m1, m2 and m3", func(t *testing.T, root string) map[string]string {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		setConfigOnDisk(t, root, "team", lbSection())
		commitEverything(t, root)
		mustRun(t, "start")
		mustRun(t, "gate", "dor", "pass", "--note", "the criteria are testable")
		stfSet(t, lbDoc(lbStart, [2]string{"m1", "medium"}, "red-team"))
		return nil
	})
	chdir(t, root)
	return root
}

// lbAt is what the staffing asks of the agent now.
func lbAt(t *testing.T, agent string) [2]string {
	t.Helper()
	a := stfShow(t).agent(t, agent)
	return [2]string{a.AskedModel, a.AskedEffort}
}

// lbTakes holds `sdlc staffing amend` to taking the change, and the agent's row
// to what it asks for after.
func lbTakes(t *testing.T, want [2]string, agent string, flags ...string) {
	t.Helper()
	args := append([]string{"staffing", "amend", agent}, flags...)
	if r := run(t, args...); r.code != 0 {
		t.Fatalf("sdlc %s was refused:\n%s", strings.Join(args, " "), r.stderr)
	}
	if got := lbAt(t, agent); got != want {
		t.Errorf("after sdlc %s, %s is asked for %s at %s, want %s at %s", strings.Join(args, " "), agent, got[0], got[1], want[0], want[1])
	}
}

// lbWord matches word whole, so that high is not found in xhigh.
func lbWord(word string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(word) + `($|[^\w-])`)
}

// lbRefused holds `sdlc staffing amend` to a refusal with the new code that
// changes nothing, whose fix names next, the step it would take, and none of
// notNamed: a fix that listed every model or every effort would name next too.
func lbRefused(t *testing.T, root, next string, notNamed []string, agent string, flags ...string) result {
	t.Helper()
	args := append([]string{"staffing", "amend", agent}, flags...)
	r := stfUnchanged(t, root, "", args...)
	stfRefused(t, r, lbCode)
	fix := stfFixLine(r.stderr)
	if !lbWord(next).MatchString(fix) {
		t.Errorf("AC-3 the fix of sdlc %s does not name %q, the next step it would take:\n%s", strings.Join(args, " "), next, r.stderr)
	}
	for _, not := range notNamed {
		if lbWord(not).MatchString(fix) {
			t.Errorf("AC-3 the fix of sdlc %s names %q, which is the step it refused:\n%s", strings.Join(args, " "), not, r.stderr)
		}
	}
	return r
}

// lbAmendment is an amendment as `staffing show --json` gives it, with its step.
type lbAmendment struct {
	At     string `json:"at"`
	Agent  string `json:"agent"`
	Change string `json:"change"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	Step   string `json:"step"`
}

func lbAmendments(t *testing.T) []lbAmendment {
	t.Helper()
	return decode[struct {
		Amendments []lbAmendment `json:"amendments"`
	}](t, mustRun(t, "staffing", "show", "--json")).Amendments
}

const lbReason = "--reason"

// ---------------------------------------------------------------------- AC-3

func TestUS141AC3AnAmendThatSkipsAStepIsRefusedAndItsFixNamesTheNextOne(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	for _, tc := range []struct {
		name, agent, next string
		notNamed          []string
		flags             []string
	}{
		{"AC-3 two effort steps, within the ceiling", "sdet", "medium", []string{"high"},
			[]string{"--effort", "high"}},
		{"AC-3 two effort steps, past the ceiling", "implementer", "high", []string{"xhigh"},
			[]string{"--effort", "xhigh"}},
		{"AC-3 two model steps, below the ceiling: the next is effort", "implementer", "high", []string{"m3"},
			[]string{"--model", "m3"}},
		{"AC-3 two model steps, at the ceiling: the next is the model", "architect", "m2", []string{"m3"},
			[]string{"--model", "m3"}},
		{"AC-3 two model steps with the effort lowered", "implementer", "high", []string{"m3"},
			[]string{"--model", "m3", "--effort", "low"}},
		{"AC-3 model and effort both up", "implementer", "high", nil,
			[]string{"--model", "m2", "--effort", "high"}},
		{"AC-3 model and effort both up, from the middle", "security", "high", nil,
			[]string{"--model", "m3", "--effort", "high"}},
		{"AC-3 effort past the ceiling without moving model", "architect", "m2", nil,
			[]string{"--effort", "xhigh"}},
		{"AC-3 D-4 effort past the ceiling with the model lowered", "researcher", "m3", nil,
			[]string{"--model", "m1", "--effort", "xhigh"}},
		{"AC-3 D-4 effort already above the ceiling cannot rise", "verifier", "m2", nil,
			[]string{"--effort", "max"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lbRefused(t, root, tc.next, tc.notNamed, tc.agent, append(tc.flags, lbReason, "its work fell short")...)
		})
	}

	// THREATS, denial of service: at the top model and the ceiling no step is
	// left, and the fix sends the story to a person, not round the order again.
	t.Run("AC-3 no step left", func(t *testing.T) {
		r := lbRefused(t, root, "person", nil, "code-reviewer", "--effort", "xhigh", lbReason, "its work fell short")
		if strings.Contains(stfFixLine(r.stderr), "--model m") {
			t.Errorf("AC-3 the fix of a refusal with no step left offers a model step:\n%s", r.stderr)
		}
	})
}

func TestUS141AC3AOneStepRaiseIsTaken(t *testing.T) {
	t.Parallel()
	lbBegun(t)
	why := []string{lbReason, "its work fell short"}
	t.Run("AC-3 effort one step, up to the ceiling", func(t *testing.T) {
		lbTakes(t, [2]string{"m1", "high"}, "implementer", append([]string{"--effort", "high"}, why...)...)
	})
	t.Run("AC-3 model one step, effort one lower", func(t *testing.T) {
		lbTakes(t, [2]string{"m2", "medium"}, "architect", append([]string{"--model", "m2", "--effort", "medium"}, why...)...)
	})
	t.Run("AC-3 PQ-1 model one step, effort kept", func(t *testing.T) {
		lbTakes(t, [2]string{"m3", "high"}, "researcher", append([]string{"--model", "m3"}, why...)...)
	})
	t.Run("AC-3 D-4 model one step from above the ceiling, effort two lower", func(t *testing.T) {
		lbTakes(t, [2]string{"m2", "medium"}, "verifier", append([]string{"--model", "m2", "--effort", "medium"}, why...)...)
	})
	t.Run("AC-3 model one step at the lowest effort", func(t *testing.T) {
		lbTakes(t, [2]string{"m2", "low"}, "sdet", append([]string{"--model", "m2"}, why...)...)
	})
	t.Run("AC-3 D-4 effort one step with the model lowered", func(t *testing.T) {
		lbTakes(t, [2]string{"m1", "high"}, "security", append([]string{"--model", "m1", "--effort", "high"}, why...)...)
	})
	// PQ-2: each amend is judged against the row alone.
	t.Run("AC-3 PQ-2 a second raise with no run between", func(t *testing.T) {
		lbTakes(t, [2]string{"m1", "medium"}, "bookkeeper", append([]string{"--effort", "medium"}, why...)...)
		lbTakes(t, [2]string{"m1", "high"}, "bookkeeper", append([]string{"--effort", "high"}, why...)...)
		lbTakes(t, [2]string{"m2", "medium"}, "bookkeeper", append([]string{"--model", "m2", "--effort", "medium"}, why...)...)
	})
	// D-1 and D-4: each is recorded with the step it took, worked out from
	// what changed; a model lowered with the effort raised is an effort step.
	lbSteps(t, []string{"effort", "model", "model", "model", "model", "effort", "effort", "effort", "model"})
}

// lbSteps holds the amendments of the story to the steps given, in order.
func lbSteps(t *testing.T, want []string) {
	t.Helper()
	got := lbAmendments(t)
	steps := make([]string, len(got))
	for i, a := range got {
		steps[i] = a.Step
	}
	if !slices.Equal(steps, want) {
		t.Errorf("AC-4 D-1 the amendments are recorded with the steps %q, want %q: %+v", steps, want, got)
	}
}

func TestUS141AC3LoweringIsNotLimited(t *testing.T) {
	t.Parallel()
	why := []string{lbReason, "the work is smaller than it looked"}
	t.Run("AC-3 to the ceiling or below", func(t *testing.T) {
		t.Parallel()
		lbBegun(t)
		lbTakes(t, [2]string{"m1", "low"}, "code-reviewer", append([]string{"--model", "m1", "--effort", "low"}, why...)...)
		lbTakes(t, [2]string{"m1", "low"}, "verifier", append([]string{"--effort", "low"}, why...)...)
		lbTakes(t, [2]string{"m1", "high"}, "researcher", append([]string{"--model", "m1"}, why...)...)
		// D-3: an amend that only lowers is recorded as one.
		lbSteps(t, []string{"lower", "lower", "lower"})
	})
	// An effort above the ceiling stays where a lowering leaves it: the
	// ceiling holds back a raise, and a lowering, a lowered model and a check
	// raise nothing (D-2, D-4). With a ceiling of low, every effort above low is
	// above it.
	t.Run("AC-3 an effort that stays above the ceiling", func(t *testing.T) {
		t.Parallel()
		section := lbSection()
		section["effort_ceiling"] = "low"
		teamAtAnalysis(t, section)
		stfSet(t, lbDoc(lbStart, [2]string{"m1", "medium"}, "red-team"))
		lbTakes(t, [2]string{"m1", "medium"}, "architect", append([]string{"--effort", "medium"}, why...)...)
		lbTakes(t, [2]string{"m1", "medium"}, "architect", lbReason, "check the plan against every caller before handing back")
		lbTakes(t, [2]string{"m1", "high"}, "researcher", append([]string{"--model", "m1"}, why...)...)
		lbTakes(t, [2]string{"m1", "xhigh"}, "verifier", lbReason, "check the configured coverage command before handing back")
		lbSteps(t, []string{"lower", "check", "lower", "check"})
	})
}

// The same skip from m1 at medium to m3 at max: refused to the project
// manager's amend, and taken from a person's assign.
func TestUS141AC3ASkipRefusedToAmendIsTakenFromAPersonsAssign(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	lbRefused(t, root, "high", nil, "test-reviewer", "--model", "m3", "--effort", "max", lbReason, "its work fell short")
	mustRun(t, "staffing", "assign", "implementer", "--model", "m3", "--effort", "max", lbReason, "I want it read by the most we have")
	if a := stfShow(t).agent(t, "implementer"); a.AskedModel != "m3" || a.AskedEffort != "max" || a.SetBy != "person" {
		t.Errorf("AC-3 a person's assign from m1 at medium to m3 at max is recorded as %+v", a)
	}
}

// D-4: the pin and the project's limits keep their codes and come first.
func TestUS141AC3APinAndALimitAreRefusedWithTheirOwnCodes(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	mustRun(t, "staffing", "assign", "architect", "--model", "m1", lbReason, "I want it kept on m1")
	for _, tc := range []struct {
		code  string
		flags []string
	}{
		{stfCodePersons, []string{"architect", "--model", "m3"}},
		{stfCodeLimits, []string{"implementer", "--model", "zeta"}},
		{stfCodeLimits, []string{"implementer", "--effort", "extreme"}},
		// perf's lowest effort is high: the model step's effort one lower is
		// below it, and the floor answers, not the order.
		{stfCodeLimits, []string{"perf", "--model", "m2", "--effort", "medium"}},
	} {
		r := stfUnchanged(t, root, "", append(append([]string{"staffing", "amend"}, tc.flags...), lbReason, "its work fell short")...)
		stfRefused(t, r, tc.code)
		if strings.Contains(r.stderr, lbCode) {
			t.Errorf("AC-3 sdlc staffing amend %s was refused with %s as well as %s:\n%s", strings.Join(tc.flags, " "), lbCode, tc.code, r.stderr)
		}
	}
	// AC-1: never below its lowest. perf is at the ceiling, so its next step is
	// the model, and the effort one lower would be under its floor: the fix
	// offers the model step without it, which E0071 would refuse.
	lbRefused(t, root, "m2", []string{"m3", "medium"}, "perf", "--model", "m3", lbReason, "its work fell short")
	lbTakes(t, [2]string{"m2", "high"}, "perf", "--model", "m2", lbReason, "its work fell short")
	// The same with the effort a person pinned at high and the model free: the
	// fix does not offer the lower effort, which E0072 would refuse.
	mustRun(t, "staffing", "assign", "test-reviewer", "--effort", "high", lbReason, "I want the tests read at high")
	lbRefused(t, root, "m2", []string{"m3", "medium"}, "test-reviewer", "--model", "m3", lbReason, "its work fell short")
	// An effort pinned below the ceiling: the order's next step would be that
	// effort, which E0072 refuses, so the fix does not offer it. Whether it then
	// offers the model or a person, nothing recorded settles, so neither is held.
	mustRun(t, "staffing", "assign", "sdet", "--effort", "low", lbReason, "I want the tests written at low")
	r := stfUnchanged(t, root, "", "staffing", "amend", "sdet", "--model", "m3", lbReason, "its work fell short")
	stfRefused(t, r, lbCode)
	for _, not := range []string{"medium", "m3"} {
		if lbWord(not).MatchString(stfFixLine(r.stderr)) {
			t.Errorf("AC-3 D-4 the fix for sdet, its effort pinned at low, names %q, which amend refuses:\n%s", not, r.stderr)
		}
	}
	// D-4: the fix offers no pinned axis. The architect is at the ceiling and a
	// person pinned its model, so no step is left the project manager can take.
	r = lbRefused(t, root, "person", nil, "architect", "--effort", "xhigh", lbReason, "its work fell short")
	if lbWord("m2").MatchString(stfFixLine(r.stderr)) {
		t.Errorf("AC-3 D-4 the fix offers the model step on a model a person pinned:\n%s", r.stderr)
	}
	// D-4: a lowest effort above the ceiling leaves no effort step. The
	// verifier, at m1 and its lowest xhigh, steps to the next model, and the
	// effort one lower, high, is below its floor, so the fix does not offer it.
	section := lbSection()
	section["agents"] = map[string]any{
		"perf":     map[string]any{"lowest": map[string]any{"effort": "high"}},
		"verifier": map[string]any{"lowest": map[string]any{"effort": "xhigh"}},
	}
	setConfigOnDisk(t, root, "team", section)
	lbRefused(t, root, "m2", []string{"high", "max"}, "verifier", "--effort", "max", lbReason, "its work fell short")
	lbTakes(t, [2]string{"m2", "xhigh"}, "verifier", "--model", "m2", lbReason, "its work fell short")
}

// D-4: an effort the list no longer holds, after team.efforts was edited
// mid-story, is not judged, and with no high listed there is no ceiling (D-6);
// the model is still judged.
func TestUS141AC3D4AnEffortTheListNoLongerHoldsIsNotJudged(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	setConfigOnDisk(t, root, "team", map[string]any{"models": []string{"m1", "m2", "m3"}, "efforts": []string{"e1", "e2", "e3"}})
	r := stfUnchanged(t, root, "", "staffing", "amend", "implementer", "--model", "m3", "--effort", "e1", lbReason, "the efforts were renamed")
	stfRefused(t, r, lbCode)
	lbTakes(t, [2]string{"m1", "e3"}, "implementer", "--effort", "e3", lbReason, "the efforts were renamed")
}

// D-2: a check changes neither the model nor the effort, so it is an amend
// with only a reason, whose first word is the step.
func TestUS141AC3D2ACheckIsAnAmendWithOnlyAReasonThatStartsWithCheck(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	before := len(lbAmendments(t))
	lbTakes(t, lbStart["implementer"], "implementer", lbReason, "check the configured test command before handing back")
	got := lbAmendments(t)
	if len(got) != before+1 || got[len(got)-1].Agent != "implementer" || got[len(got)-1].Step != "check" {
		t.Errorf("AC-3 D-2 the check is not recorded as an amendment of the implementer with the step check: %+v", got)
	}
	// Another first word is not a check, and an agent left out has nothing to check.
	for _, args := range [][]string{
		{"staffing", "amend", "implementer", lbReason, "try harder this time"},
		// AC-1 names the first word, so a word that only starts with check is not one.
		{"staffing", "amend", "implementer", lbReason, "checking harder this time"},
		{"staffing", "amend", "red-team", lbReason, "check the hook's path"},
	} {
		stfUnchanged(t, root, "", args...)
	}
	// THREATS, tampering: the step is read from what changed, not from the
	// reason's first word.
	lbTakes(t, [2]string{"m1", "high"}, "implementer", "--effort", "high", lbReason, "check it again, harder")
	if got := lbAmendments(t); got[len(got)-1].Step != "effort" {
		t.Errorf("AC-3 D-1 an effort raise whose reason starts with check is recorded with the step %q", got[len(got)-1].Step)
	}
}

// D-5: an agent left out by an amendment comes back judged against what it
// last had, or two commands would step past the order. One left out by the
// staffing and never asked for anything is a first staffing, which the
// project manager chooses as today.
func TestUS141AC3D5AnAgentBroughtBackIsJudgedAgainstWhatItLastHad(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	mustRun(t, "staffing", "amend", "human-advocate", "--left-out", lbReason, "no message a person reads changes")
	lbRefused(t, root, "high", nil, "human-advocate", "--needed", "--model", "m3", "--effort", "max", lbReason, "a message changed after all")
	lbTakes(t, [2]string{"m1", "high"}, "human-advocate", "--needed", "--model", "m1", "--effort", "high", lbReason, "a message changed after all")
	lbTakes(t, [2]string{"m3", "max"}, "red-team", "--needed", "--model", "m3", "--effort", "max", lbReason, "a test could be met by a constant")
	// D-3: leaving out and bringing in take no step, so trace --all counts none.
	lbSteps(t, []string{"", "", ""})
}

// D-4: a model the list no longer holds, after team.models was edited
// mid-story, is not judged; the project's limits, and the effort, still are.
func TestUS141AC3D4AModelTheListNoLongerHoldsIsNotJudged(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	section := lbSection()
	section["models"] = []string{"n1", "n2", "n3"}
	setConfigOnDisk(t, root, "team", section)
	// m1 is outside the limits now, so the model is named in both.
	lbRefused(t, root, "high", []string{"xhigh"}, "implementer", "--model", "n3", "--effort", "xhigh", lbReason, "the models were renamed")
	lbTakes(t, [2]string{"n3", "medium"}, "implementer", "--model", "n3", lbReason, "the models were renamed")
}

// AC-2 with D-6: the ceiling is the project's to set, high where it sets none
// and lists high, and the top of the list where it lists no high.
func TestUS141AC2TheEffortCeilingIsWhereTheConfigurationPutsIt(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 set to xhigh", func(t *testing.T) {
		t.Parallel()
		section := lbSection()
		section["effort_ceiling"] = "xhigh"
		root := teamAtAnalysis(t, section)
		stfSet(t, lbDoc(lbStart, [2]string{"m1", "medium"}, "red-team"))
		lbTakes(t, [2]string{"m1", "xhigh"}, "architect", "--effort", "xhigh", lbReason, "its work fell short")
		lbRefused(t, root, "m2", nil, "architect", "--effort", "max", lbReason, "its work fell short again")
	})
	t.Run("AC-2 set to the lowest effort", func(t *testing.T) {
		t.Parallel()
		section := lbSection()
		section["effort_ceiling"] = "low"
		root := teamAtAnalysis(t, section)
		stfSet(t, lbDoc(lbStart, [2]string{"m1", "medium"}, "red-team"))
		lbRefused(t, root, "m2", nil, "sdet", "--effort", "medium", lbReason, "its work fell short")
		// At the bottom of the list there is no effort one lower: the model
		// step keeps it.
		lbRefused(t, root, "m2", []string{"m3"}, "sdet", "--model", "m3", lbReason, "its work fell short")
		lbTakes(t, [2]string{"m2", "low"}, "sdet", "--model", "m2", lbReason, "its work fell short")
	})
	t.Run("AC-2 D-6 left out where the efforts list no high", func(t *testing.T) {
		t.Parallel()
		root := teamAtAnalysis(t, map[string]any{"models": []string{"m1", "m2"}, "efforts": []string{"e1", "e2", "e3"}})
		stfSet(t, lbDoc(nil, [2]string{"m1", "e1"}, "red-team"))
		lbRefused(t, root, "e2", []string{"e3"}, "implementer", "--effort", "e3", lbReason, "its work fell short")
		lbTakes(t, [2]string{"m1", "e2"}, "implementer", "--effort", "e2", lbReason, "its work fell short")
		lbTakes(t, [2]string{"m1", "e3"}, "implementer", "--effort", "e3", lbReason, "its work fell short again")
	})
}

func TestUS141AC2DoctorRefusesACeilingTheEffortsDoNotList(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 not listed", func(t *testing.T) {
		t.Parallel()
		teamProject(t, map[string]any{"efforts": []string{"low", "medium", "high"}, "effort_ceiling": "xhigh"})
		c := doctorConfiguration(t)
		if c.State != stateProblem || !strings.Contains(c.Detail, "team.effort_ceiling") || !strings.Contains(c.Detail, "xhigh") {
			t.Errorf("AC-2 doctor does not refuse a ceiling team.efforts does not list, naming it: %+v", c)
		}
	})
	t.Run("AC-2 listed", func(t *testing.T) {
		t.Parallel()
		teamProject(t, map[string]any{"efforts": []string{"low", "medium", "high"}, "effort_ceiling": "medium"})
		if c := doctorConfiguration(t); c.State == stateProblem {
			t.Errorf("AC-2 doctor makes a problem of a ceiling team.efforts lists: %+v", c)
		}
	})
}

// ---------------------------------------------------------------------- AC-4

// lbQuoted is a quoted string as the tool prints one, a reason: what it says is
// a model's or a person's, and not the tool's word for the step.
var lbQuoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// lbStepShown is each step as a word of the text, a lowering said either way.
var lbStepShown = map[string]*regexp.Regexp{
	"check":  lbWord("check"),
	"effort": lbWord("effort"),
	"model":  lbWord("model"),
	"lower":  regexp.MustCompile(`(^|[^\w-])lower(ed)?($|[^\w-])`),
}

// lbAmendedLines is the lines `staffing show` prints under its "amended"
// heading, up to the blank line that ends them.
func lbAmendedLines(t *testing.T) []string {
	t.Helper()
	text := mustRun(t, "staffing", "show").stdout
	all := strings.Split(text, "\n")
	at := slices.IndexFunc(all, func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "amended") })
	if at < 0 {
		t.Fatalf("staffing show lists no amendment:\n%s", text)
	}
	var lines []string
	for _, line := range all[at+1:] {
		if strings.TrimSpace(line) == "" {
			break
		}
		lines = append(lines, line)
	}
	return lines
}

func TestUS141AC4StaffingShowListsEachAmendmentInOrderWithItsStep(t *testing.T) {
	t.Parallel()
	lbBegun(t)
	before := len(lbAmendments(t))
	for _, args := range [][]string{
		{"staffing", "amend", "implementer", lbReason, "check the configured test command before handing back"},
		{"staffing", "amend", "implementer", "--effort", "high", lbReason, "its second run still missed the boundary"},
		{"staffing", "amend", "implementer", "--model", "m2", "--effort", "medium", lbReason, "at the ceiling its third run missed it too"},
		{"staffing", "amend", "architect", "--effort", "medium", lbReason, "the design is plain"},
		{"staffing", "amend", "human-advocate", "--left-out", lbReason, "no message a person reads changes"},
		{"staffing", "assign", "test-reviewer", "--model", "m3", "--effort", "max", lbReason, "I want the tests read closely"},
	} {
		mustRun(t, args...)
	}
	want := []struct{ agent, step string }{
		{"implementer", "check"}, {"implementer", "effort"}, {"implementer", "model"},
		{"architect", "lower"}, {"human-advocate", ""}, {"test-reviewer", ""},
	}

	got := lbAmendments(t)
	if len(got) != before+len(want) {
		t.Fatalf("AC-4 staffing show --json lists %d amendments, want %d: %+v", len(got), before+len(want), got)
	}
	for i, w := range want {
		if a := got[before+i]; a.Agent != w.agent || a.Step != w.step {
			t.Errorf("AC-4 amendment %d is %s with the step %q, want %s with %q", before+i+1, a.Agent, a.Step, w.agent, w.step)
		}
	}

	lines := lbAmendedLines(t)
	if len(lines) != before+len(want) {
		t.Fatalf("AC-4 staffing show prints %d amendments, want %d:\n%s", len(lines), before+len(want), strings.Join(lines, "\n"))
	}
	for i, w := range want {
		line := lines[before+i]
		said := lbQuoted.ReplaceAllString(line, "")
		if !strings.Contains(said, w.agent+":") && !strings.Contains(said, w.agent+" ") {
			t.Errorf("AC-4 line %d of the amendments is not %s's, in the order they were made:\n%s", before+i+1, w.agent, line)
			continue
		}
		for word, shownAs := range lbStepShown {
			if shown := shownAs.MatchString(said); shown != (word == w.step) {
				t.Errorf("AC-4 the line of %s's amendment with the step %q, outside its quoted reason, shows %q: %v\n%s",
					w.agent, w.step, word, shown, line)
			}
		}
	}
}

// ---------------------------------------------------------------------- AC-5

// lbSecondLine is the line under the story's row of `trace --all` that holds
// what its gate record counts.
func lbSecondLine(t *testing.T, story string) string {
	t.Helper()
	text := mustRun(t, "trace", "--all").stdout
	lines := strings.Split(text, "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, story+" ") })
	if at < 0 || at+1 >= len(lines) || !strings.Contains(lines[at+1], "escalations:") {
		t.Fatalf("sdlc trace --all has no second line under %s:\n%s", story, text)
	}
	return lines[at+1]
}

func lbRestaffings(t *testing.T, story string) map[string]int {
	t.Helper()
	doc := decode[struct {
		Stories []struct {
			Story       string         `json:"story"`
			Restaffings map[string]int `json:"restaffings"`
		} `json:"stories"`
	}](t, mustRun(t, "trace", "--all", "--json"))
	for _, s := range doc.Stories {
		if s.Story == story {
			return s.Restaffings
		}
	}
	t.Fatalf("sdlc trace --all --json has no row for %s", story)
	return nil
}

// lbCounted is a step counted once or more: a zero printed is not a count.
var lbCounted = regexp.MustCompile(`\b(check|effort|model) 0*[1-9]\d*\b`)

func TestUS141AC5TraceAllCountsEachStorysReStaffingsByStep(t *testing.T) {
	t.Parallel()
	root := lbBegun(t)
	for _, args := range [][]string{
		{"staffing", "amend", "implementer", lbReason, "check the configured test command before handing back"},
		{"staffing", "amend", "implementer", "--effort", "high", lbReason, "its second run still missed the boundary"},
		{"staffing", "amend", "bookkeeper", "--effort", "medium", lbReason, "the retro missed a review"},
		{"staffing", "amend", "architect", "--model", "m2", "--effort", "medium", lbReason, "the plan missed a caller"},
		{"staffing", "amend", "human-advocate", "--left-out", lbReason, "no message a person reads changes"},
		{"staffing", "assign", "sdet", "--model", "m3", "--effort", "max", lbReason, "I want the tests written closely"},
		{"staffing", "amend", "verifier", "--effort", "low", lbReason, "the change is small"},
	} {
		mustRun(t, args...)
	}

	line := lbSecondLine(t, "US-001")
	_, counts, ok := strings.Cut(strings.ToLower(line), "re-staffings")
	if !ok {
		t.Fatalf("AC-5 the second line of US-001 does not give its re-staffings:\n%s", line)
	}
	for _, want := range []string{"check 1", "effort 2", "model 1"} {
		if !lbWord(want).MatchString(counts) {
			t.Errorf("AC-5 the re-staffings on the second line of US-001 do not say %q:\n%s", want, line)
		}
	}
	got := lbRestaffings(t, "US-001")
	for step, n := range map[string]int{"check": 1, "effort": 2, "model": 1} {
		if got[step] != n {
			t.Errorf("AC-5 restaffings of US-001 in trace --all --json has %s %d, want %d: %v", step, got[step], n, got)
		}
	}

	// D-10: an amendment an sdlc from before this story wrote has no step. It
	// is not counted, and no step is read into it from its change: here every
	// amendment of the record is put back to the fields such an sdlc wrote.
	lbAsBefore(t, root)
	line = lbSecondLine(t, "US-001")
	_, counts, ok = strings.Cut(strings.ToLower(line), "re-staffings")
	if !ok || lbCounted.MatchString(counts) {
		t.Errorf("AC-5 D-10 the second line of US-001 counts re-staffings from amendments with no step:\n%s", line)
	}
	for step, n := range lbRestaffings(t, "US-001") {
		if n != 0 && slices.Contains([]string{"check", "effort", "model"}, step) {
			t.Errorf("AC-5 D-10 restaffings of US-001 counts %s %d from amendments with no step", step, n)
		}
	}
	// And `staffing show` still reads them, with no step to show.
	for _, l := range lbAmendedLines(t) {
		said := lbQuoted.ReplaceAllString(l, "")
		for word, shownAs := range lbStepShown {
			if shownAs.MatchString(said) {
				t.Errorf("AC-4 D-10 an amendment with no step is shown with %q:\n%s", word, l)
			}
		}
	}
}

// lbAsBefore keeps, of each amendment in the story's record, only the fields
// the record had before this story.
func lbAsBefore(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	var staffing map[string]json.RawMessage
	if err := json.Unmarshal(record["staffing"], &staffing); err != nil {
		t.Fatalf("the record has no staffing: %v", err)
	}
	var amendments []map[string]json.RawMessage
	if err := json.Unmarshal(staffing["amendments"], &amendments); err != nil || len(amendments) == 0 {
		t.Fatalf("the record has no amendments: %v", err)
	}
	for _, a := range amendments {
		for key := range a {
			if !slices.Contains([]string{"at", "agent", "change", "reason", "by"}, key) {
				delete(a, key)
			}
		}
	}
	if staffing["amendments"], err = json.Marshal(amendments); err != nil {
		t.Fatal(err)
	}
	if record["staffing"], err = json.Marshal(staffing); err != nil {
		t.Fatal(err)
	}
	if raw, err = json.MarshalIndent(record, "", "  "); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
