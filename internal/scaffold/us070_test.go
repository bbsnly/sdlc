package scaffold

// US-070 AC-1 and decision D-8: the story schema `sdlc init` writes to
// .sdlc/templates/story.schema.json holds `maturity` as an enum of poc, mvp and
// production. AC-8 and decision D-9: the review policy init writes (REVIEW.md)
// says what each maturity asks of a reviewer, that a finding asking for more is
// declined as `maturity: <level>` into HARDENING.md, and the floor AC-6 keeps at
// every maturity.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestAC1TheStorySchemaInitWritesHoldsTheMaturityEnum(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root, false); err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Stories struct {
				Items struct {
					Required   []string `json:"required"`
					Properties map[string]struct {
						Type string   `json:"type"`
						Enum []string `json:"enum"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"stories"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(read(t, root, schemaPath)), &schema); err != nil {
		t.Fatalf("%s is not JSON: %v", schemaPath, err)
	}
	items := schema.Properties.Stories.Items
	maturity, ok := items.Properties["maturity"]
	if !ok {
		t.Fatalf("AC-1 %s has no maturity property for a story", schemaPath)
	}
	if maturity.Type != "string" || !slices.Equal(maturity.Enum, []string{"poc", "mvp", "production"}) {
		t.Errorf("AC-1 the maturity property is %+v, want a string of poc, mvp or production in that order", maturity)
	}
	// Optional: a story without it is worked at backlog.default_maturity.
	if slices.Contains(items.Required, "maturity") {
		t.Error("AC-1 the schema makes maturity required, so every story written before it is invalid")
	}
}

func TestAC8TheReviewPolicyInitWritesSaysWhatEachMaturityAsks(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root, false); err != nil {
		t.Fatal(err)
	}
	policy := strings.Join(strings.Fields(read(t, root, "REVIEW.md")), " ")
	for _, want := range []string{
		"maturity", "`poc`", "`mvp`", "`production`", "happy path", "## Likely failures",
		"maturity: <level>", "HARDENING.md", "every maturity", "thresholds.coverage_min", "freeze",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("AC-8 the review policy init writes does not say %q", want)
		}
	}
}
