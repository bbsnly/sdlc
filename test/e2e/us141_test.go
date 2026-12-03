package e2e

// US-141 AC-7 in a sandbox: with team.models [m1, m2, m3] and team.efforts
// [low, medium, high, xhigh], and no ceiling written, so high, the project
// manager's `sdlc staffing amend`, put to the hook first as the project manager,
// takes one step of the order and refuses a step skipped. internal/cli holds
// the rest of the order's edges; these are the five cases the criterion names.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// us141Start is what each agent is first asked for: one agent for each case,
// so each case reads only the row it changed.
var us141Start = map[string][2]string{
	"implementer": {"m1", "medium"},
	"architect":   {"m1", "high"},
	"sdet":        {"m1", "medium"},
	"researcher":  {"m1", "medium"},
	"verifier":    {"m1", "high"},
}

// us141Document is the project manager's staffing: the agents of us141Start as
// it says, every other agent at m1 and medium.
func us141Document(t *testing.T) string {
	t.Helper()
	type agent struct {
		Agent       string `json:"agent"`
		Needed      bool   `json:"needed"`
		Reason      string `json:"reason"`
		AskedModel  string `json:"asked_model"`
		AskedEffort string `json:"asked_effort"`
		AskedReason string `json:"asked_reason"`
	}
	agents := make([]agent, 0, len(staffedAgents))
	for _, name := range staffedAgents {
		at, ok := us141Start[name]
		if !ok {
			at = [2]string{"m1", "medium"}
		}
		agents = append(agents, agent{Agent: name, Needed: true, Reason: name + " has work on this story",
			AskedModel: at[0], AskedEffort: at[1], AskedReason: "where the order starts for it"})
	}
	raw, err := json.Marshal(map[string]any{"agents": agents})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestUS141AC7TheProjectManagersReStaffingTakesOneStepAtATimeInTheSandbox(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	sb.setsTheTeam(t, map[string]any{
		"models":  []string{"m1", "m2", "m3"},
		"efforts": []string{"low", "medium", "high", "xhigh"},
	})
	sb.works(t, sb.repo, "", "", "start")
	tree := sb.tree()
	sb.works(t, tree, "", "", "gate", string(model.GateDoR), "pass", "--note", "the criteria are testable")
	sb.works(t, tree, "project-manager", us141Document(t), "staffing", "set")

	asked := func(t *testing.T, name string) [2]string {
		t.Helper()
		for _, a := range sb.shows(t).Agents {
			if a.Agent == name {
				return [2]string{a.AskedModel, a.AskedEffort}
			}
		}
		t.Fatalf("staffing show has no row for %s", name)
		return [2]string{}
	}
	takes := func(t *testing.T, agent string, want [2]string, flags ...string) {
		t.Helper()
		args := append(append([]string{"staffing", "amend", agent}, flags...), "--reason", "its work fell short")
		if r := sb.does(t, tree, "project-manager", "", args...); r.code != 0 {
			t.Fatalf("AC-7 sdlc %s was refused:\n%s", strings.Join(args, " "), r.stderr)
		}
		if got := asked(t, agent); got != want {
			t.Errorf("AC-7 %s is asked for %v after the amendment, want %v", agent, got, want)
		}
	}
	refused := func(t *testing.T, agent string, flags ...string) {
		t.Helper()
		args := append(append([]string{"staffing", "amend", agent}, flags...), "--reason", "its work fell short")
		r := sb.does(t, tree, "project-manager", "", args...)
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E0099") {
			t.Errorf("AC-7 sdlc %s: exit %d\nstdout %q\nstderr %q\nwant SDLC-E0099", strings.Join(args, " "), r.code, r.stdout, r.stderr)
		}
		if got := asked(t, agent); got != us141Start[agent] {
			t.Errorf("AC-7 the refused amendment changed %s to %v", agent, got)
		}
	}

	t.Run("AC-7 m1/medium to m1/high is accepted", func(t *testing.T) {
		takes(t, "implementer", [2]string{"m1", "high"}, "--effort", "high")
	})
	t.Run("AC-7 m1/high to m2/medium is accepted", func(t *testing.T) {
		takes(t, "architect", [2]string{"m2", "medium"}, "--model", "m2", "--effort", "medium")
	})
	t.Run("AC-7 m1/medium to m2/high is refused", func(t *testing.T) {
		refused(t, "sdet", "--model", "m2", "--effort", "high")
	})
	t.Run("AC-7 m1 to m3 is refused", func(t *testing.T) {
		refused(t, "researcher", "--model", "m3")
	})
	t.Run("AC-7 m1/high to m1/xhigh is refused", func(t *testing.T) {
		refused(t, "verifier", "--effort", "xhigh")
	})
}
