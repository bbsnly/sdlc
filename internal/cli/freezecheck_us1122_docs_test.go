package cli

// US-112.2 AC-6, the words: the runbook and the test author's own instructions
// say the freeze check runs before the work is handed back.

import (
	"regexp"
	"strings"
	"testing"
)

// fdSaysRunsTheCheck is whether some paragraph of text has the freeze check run
// before the work is handed back.
func fdSaysRunsTheCheck(text string) bool {
	for _, paragraph := range us1121Paragraphs(text) {
		flat := fcFlat(paragraph)
		if !strings.Contains(flat, "freeze check") && !strings.Contains(flat, "freeze_check") {
			continue
		}
		if regexp.MustCompile(`\bhand(s|ing|ed)?\b[^.]{0,20}\bback\b|\bbefore\b`).MatchString(flat) {
			return true
		}
	}
	return false
}

func TestAC6TheRunbookAndTheTestAuthorSayTheCheckRunsBeforeHandingBack(t *testing.T) {
	t.Parallel()
	gate3 := us1121Section(t, us1121Source(t, "plugin/skills/next/SKILL.md"), "## Gate 3")
	if !fdSaysRunsTheCheck(gate3) {
		t.Errorf("Gate 3 of the runbook does not say the test author runs the freeze check before handing back:\n%s", gate3)
	}
	if !strings.Contains(fcFlat(gate3), "test author") {
		t.Errorf("Gate 3 of the runbook does not say who runs it:\n%s", gate3)
	}
	sdet := us1121Source(t, "plugin/agents/sdet.md")
	if !fdSaysRunsTheCheck(sdet) {
		t.Errorf("the test author's instructions do not say to run the freeze check before handing back:\n%s", sdet)
	}
}
