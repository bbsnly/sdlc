package cli

// US-159 AC-2: `sdlc staffing show --gate <g> --json --brief` prints the story,
// the gate, `at_gate` and `by_hand` only. It is computed as the full form is
// (THREATS T-7): a brief that worked out at_gate its own way could drop a
// reviewer a changed path brought back.

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// u159Brief holds `staffing show --json --brief` to the full form given the
// same arguments: the keys it is to have and no other, each with the value the
// full form has. It returns the brief's object.
func u159Brief(t *testing.T, byHand bool, args ...string) map[string]any {
	t.Helper()
	full := mustRun(t, append([]string{"staffing", "show", "--json"}, args...)...)
	brief := mustRun(t, append([]string{"staffing", "show", "--json", "--brief"}, args...)...)
	keys := []string{"ok", "story", "gate", "at_gate"}
	if byHand {
		keys = append(keys, "by_hand")
	}
	u159Keys(t, brief.stdout, keys...)
	var f, b map[string]any
	for raw, into := range map[string]*map[string]any{full.stdout: &f, brief.stdout: &b} {
		if err := json.Unmarshal([]byte(raw), into); err != nil {
			t.Fatalf("AC-2 not one JSON object: %v\n%s", err, raw)
		}
	}
	for _, k := range keys {
		if !reflect.DeepEqual(b[k], f[k]) {
			t.Errorf("AC-2 %v: --brief has %s = %v, and the full form %v", args, k, b[k], f[k])
		}
	}
	return b
}

func u159AtGate(brief map[string]any) []string {
	var out []string
	rows, _ := brief["at_gate"].([]any)
	for _, row := range rows {
		m, _ := row.(map[string]any)
		name, _ := m["agent"].(string)
		out = append(out, name)
	}
	return out
}

func TestUS159AC2BriefPrintsOnlyTheStoryTheGateAndWhoIsAtItAsTheFullFormHasThem(t *testing.T) {
	t.Parallel()
	root := stfStaffed(t, "red-team")
	before := stfRecord(t, root)
	next := u159Brief(t, false)
	if next["gate"] != string(model.GateTestsFrozen) || next["story"] != "US-001" {
		t.Errorf("AC-2 without --gate the brief is of %v %v, want US-001 at the gate the story is at", next["story"], next["gate"])
	}
	for _, gate := range []model.Gate{model.GateDesignReview, model.GateCodeReview, model.GateCommit, model.GateRetro} {
		got := u159Brief(t, false, "--gate", string(gate))
		if got["gate"] != string(gate) {
			t.Errorf("AC-2 --gate %s gives the gate %v", gate, got["gate"])
		}
	}
	u159Brief(t, false, "--story", "US-001", "--gate", "design_review")
	if after := stfRecord(t, root); after != before {
		t.Error("AC-2 staffing show --brief changed the record")
	}
}

func TestUS159AC2BriefKeepsAReviewerAChangedPathBroughtBack(t *testing.T) {
	t.Parallel()
	root := stfStaffed(t, "security", "perf", "human-advocate", "red-team")
	stfThrough(t, root, model.GateImplementation, "security", "perf", "human-advocate", "red-team")
	writeFile(t, root, "internal/hook/extra.go", "// the story's change\n")
	stfThrough(t, root, model.GateCodeReview, "security", "perf", "human-advocate", "red-team")
	got := u159Brief(t, false, "--gate", "code_review")
	names := u159AtGate(got)
	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	if !found["security"] || found["red-team"] {
		t.Errorf("AC-2 at code_review the brief has %q, want security brought back and red-team still left out", names)
	}
}

func TestUS159AC2BriefKeepsByHand(t *testing.T) {
	t.Parallel()
	root := stfBegun(t)
	u159Team(t, root, "sdet", map[string]any{"enabled": false})
	stfSet(t, stfFull().without("sdet"))
	got := u159Brief(t, true, "--gate", "tests_frozen")
	if got["by_hand"] != "sdet" {
		t.Errorf("AC-2 by_hand is %v, want sdet", got["by_hand"])
	}
}

func TestUS159AC2BriefAnswersWithTheProjectManagerDisabledAndOnceEveryGateHasPassed(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 the project manager disabled", func(t *testing.T) {
		startedAt(t, model.GateCodeReview)
		if got := u159Brief(t, false); len(u159AtGate(got)) == 0 {
			t.Errorf("AC-2 nobody is at code_review: %v", got)
		}
	})
	t.Run("AC-2 every gate passed", func(t *testing.T) {
		finishedStory(t)
		if got := u159Brief(t, false); got["gate"] != "" {
			t.Errorf("AC-2 with every gate passed the gate is %v, want none", got["gate"])
		}
	})
}

func TestUS159AC2BriefWithoutJSONIsRefusedAndTheOtherRefusalsStand(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 without --json", func(t *testing.T) {
		stfStaffed(t)
		stfRefused(t, run(t, "staffing", "show", "--brief"), "SDLC-E0034", "--json")
		stfRefused(t, run(t, "staffing", "show", "--gate", "plan", "--brief"), "SDLC-E0034", "--json")
		u159RefusedJSON(t, run(t, "staffing", "show", "--json", "--brief", "--gate", "plans"), "SDLC-E0013")
	})
	t.Run("AC-2 no staffing recorded", func(t *testing.T) {
		stfBegun(t)
		u159RefusedJSON(t, run(t, "staffing", "show", "--json", "--brief"), "SDLC-E0068")
	})
}

// The story changes no existing form's output: the form without --brief keeps
// every key it had. Passes before the story.
func TestUS159AC2TheFormWithoutBriefKeepsItsKeys(t *testing.T) {
	t.Parallel()
	stfStaffed(t)
	r := mustRun(t, "staffing", "show", "--gate", "design_review", "--json")
	u159Keys(t, r.stdout, "ok", "story", "gate", "maturity", "agents", "at_gate", "amendments")
}
