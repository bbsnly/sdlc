package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// US-159 AC-6: through the real binary, with every call put to the hook first
// as the agent making it, in a story's worktree: each of the three new forms
// runs. The project manager reads a reviewer's findings and the story, and is
// still refused the closing of one.
func TestUS159AC6EachNewFormRunsInTheSandbox(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	sb.works(t, sb.repo, "", "", "start")
	for gate := sb.nextGate(t); gate != string(model.GateDesignReview); gate = sb.nextGate(t) {
		if gate == "" {
			t.Fatal("the story passed its last gate without stopping at the design review")
		}
		sb.worksGate(t, model.Gate(gate))
	}
	tree := sb.tree()
	sb.works(t, tree, "architect", "# architect\n\nOne nit.\n",
		"review", "add", "design_review", "architect", "approve", "--nits", "1",
		"--finding", "nit the plan: step 2 is vague")

	t.Run("AC-6 finding list", func(t *testing.T) {
		for _, agent := range []string{"architect", "project-manager"} {
			out := sb.works(t, tree, agent, "", "finding", "list", "--gate", "design_review", "--role", "architect")
			if !strings.Contains(out, "design_review architect F-1 open") || !strings.Contains(out, "step 2 is vague") {
				t.Errorf("AC-6 finding list run by %s printed:\n%s", agent, out)
			}
		}
		var got struct {
			OK       bool `json:"ok"`
			Findings []struct {
				ID string `json:"id"`
			} `json:"findings"`
		}
		out := sb.works(t, tree, "architect", "", "finding", "list", "--gate", "design_review", "--role", "architect", "--json")
		if err := json.Unmarshal([]byte(out), &got); err != nil || !got.OK || len(got.Findings) != 1 || got.Findings[0].ID != "F-1" {
			t.Errorf("AC-6 finding list --json printed (%v):\n%s", err, out)
		}
		sb.refusesAs(t, "project-manager", "sdlc finding close design_review architect F-1 --fixed", "project-manager-only-staffs")
	})

	t.Run("AC-6 staffing show --brief", func(t *testing.T) {
		out := sb.works(t, tree, "", "", "staffing", "show", "--gate", "design_review", "--json", "--brief")
		var got map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("AC-6 staffing show --brief printed (%v):\n%s", err, out)
		}
		keys := make([]string, 0, len(got))
		for k := range got {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"at_gate", "gate", "ok", "story"}; !slices.Equal(keys, want) {
			t.Errorf("AC-6 the brief has the keys %q, want %q", keys, want)
		}
		if !strings.Contains(string(got["at_gate"]), `"architect"`) {
			t.Errorf("AC-6 at_gate of the design review does not name the architect: %s", got["at_gate"])
		}
	})

	t.Run("AC-6 story show", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(sb.repo, "user_stories.json"))
		if err != nil {
			t.Fatal(err)
		}
		var backlog struct {
			Stories []map[string]any `json:"stories"`
		}
		if err := json.Unmarshal(raw, &backlog); err != nil || len(backlog.Stories) == 0 {
			t.Fatalf("the sandbox's backlog: %v", err)
		}
		title, _ := backlog.Stories[0]["title"].(string)
		for _, agent := range []string{"sdet", "project-manager"} {
			out := sb.works(t, tree, agent, "", "story", "show", "US-001")
			var story map[string]any
			if err := json.Unmarshal([]byte(out), &story); err != nil || story["id"] != "US-001" || story["title"] != title {
				t.Errorf("AC-6 story show run by %s printed (%v):\n%s", agent, err, out)
			}
			out = sb.works(t, tree, agent, "", "story", "show", "US-001", "--json")
			var wrapped struct {
				OK    bool           `json:"ok"`
				Story map[string]any `json:"story"`
			}
			if err := json.Unmarshal([]byte(out), &wrapped); err != nil || !wrapped.OK || wrapped.Story["title"] != title {
				t.Errorf("AC-6 story show --json run by %s printed (%v):\n%s", agent, err, out)
			}
		}
	})
}
