package plugin

// US-132 AC-1: a frozen test reported wrong is corrected by a fresh SDET, never
// the implementer, once the story's other rework is done (US-128 AC-10), with
// the findings, the acceptance criteria and the frozen files; then the runbook
// runs `sdlc refreeze`, and a refusal goes to a person as frozen_test_wrong, as
// today (AC-3, AC-6). Each duty is a group of words in one sentence, any word
// of a group, as US-115's and US-128's pins are, so that the runbook, which is
// at its size limit, can be cut to make room without breaking a row. The
// duties are looked for in Gate 3's section and in the rework section, where
// the runbook says what a finding does; the agent definitions say their
// share.

import (
	"strings"
	"testing"
)

// u132Runbook is the Gate 3 and the rework sections of the next runbook.
func u132Runbook(t *testing.T) string {
	t.Helper()
	return rpRunbookSection(t, "Gate 3") + "\n\n" + rpRunbookSection(t, "Rework")
}

func TestAC1TheRunbookHandsAWrongFrozenTestToAFreshSDETAndRefreezesIt(t *testing.T) {
	t.Parallel()
	text := u132Runbook(t)
	duties := []rpDuty{
		{"AC-1 the correction goes to a fresh sdlc:sdet", [][]string{{"sdlc:sdet"}, {"fresh", "new "}}},
		{"AC-1 and only once the other rework is done", [][]string{{"rework"}, {"sdet"}, {"first", "after", "once", "then"}}},
		{"AC-1 never to the implementer", [][]string{{"implementer"}, {"never", "not "}, {"sdet", "correct"}}},
		{"AC-1 with the findings, the criteria and the frozen files",
			[][]string{{"finding"}, {"acceptance criteria", "the criteria"}, {"frozen files", "frozen tests", "frozen test files"}}},
		{"AC-2 then sdlc refreeze, with a reason", [][]string{{"sdlc refreeze"}, {"--reason"}}},
		{"AC-3 a refused refreeze goes to a person as frozen_test_wrong", [][]string{{"refus"}, {"refreeze"}, {"frozen_test_wrong"}}},
	}
	if missing := rpAssign(duties, rpSentences(text)); len(missing) > 0 {
		t.Errorf("the next runbook's Gate 3 and rework sections do not say, each in a sentence of its own: %s\n%s",
			strings.Join(missing, "; "), text)
	}
}

// AC-1: the SDET's definition says what a correction is held to: a frozen
// test function is never removed or renamed, and the corrected test still
// fails at the commit the story was cut from (AC-2(b), AC-2(c)).
func TestAC1TheSDETDefinitionSaysWhatACorrectionIsHeldTo(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "sdet")
	duties := []rpDuty{
		{"AC-1 a correction of a frozen test when the runbook delegates one", [][]string{{"correct"}, {"frozen"}, {"runbook", "brief", "delegat"}}},
		{"AC-2(c) no frozen test function removed or renamed", [][]string{{"renam"}, {"remov", "delet"}, {"frozen"}}},
		{"AC-2(b) the corrected test still fails at the cut", [][]string{{"cut", "before the story"}, {"fail"}, {"correct"}}},
	}
	if missing := rpAssign(duties, rpSentences(body)); len(missing) > 0 {
		t.Errorf("the sdet definition does not say: %s", strings.Join(missing, "; "))
	}
}

// AC-1 with THREATS T-1, T-2 and T-5: the test reviewer reads a correction
// for the loosenings the binary cannot see: an emptied or skipped body, an
// assertion weakened, a frozen file compiled out.
func TestAC1TheTestReviewerDefinitionSaysWhatToLookForInACorrection(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "test-reviewer")
	duties := []rpDuty{
		{"AC-1 a correction is read for a loosened or weakened test", [][]string{{"correction"}, {"loosen", "weaken", "weaker"}}},
		{"AC-1 an emptied or skipped body", [][]string{{"correction"}, {"skip"}, {"empty"}}},
		{"AC-1 a test compiled out by a build tag", [][]string{{"build tag", "build constraint"}}},
	}
	if missing := rpAssign(duties, rpSentences(body)); len(missing) > 0 {
		t.Errorf("the test-reviewer definition does not say: %s", strings.Join(missing, "; "))
	}
}
