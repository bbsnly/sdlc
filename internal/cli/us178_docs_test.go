package cli

// US-178 AC-8, the words: the runbook and the two definitions that say a new
// test has to fail at the freeze also say that rows added after the code
// cannot be seen to fail, and that the test reviewer then judges them on what
// they hold. These hold the meaning, in the passage that is about it, and not
// one sentence.

import (
	"regexp"
	"strings"
	"testing"
)

var (
	// u178CannotFail is a sentence saying that a test cannot be seen to fail.
	u178CannotFail = regexp.MustCompile(`\b(cannot|can't|can not|could not|never|not)\b( \S+){0,2} seen to fail\b`)
	// u178OnWhatTheyHold is the test reviewer's judging rows on what they hold.
	u178OnWhatTheyHold = regexp.MustCompile(`\bwhat (they|it|each|the (new |added |late )?(rows?|tests?)) holds?\b`)
)

// u178Sentences is text flattened and lower-cased, a sentence at a time.
func u178Sentences(text string) []string {
	return regexp.MustCompile(`[.!?](\s|$)`).Split(fcFlat(text), -1)
}

// u178SaysAfterTheCode holds that passage says, in one sentence, that rows
// added after the code cannot be seen to fail, and, in one sentence, that the
// test reviewer judges them on what they hold.
func u178SaysAfterTheCode(t *testing.T, where, passage string) {
	t.Helper()
	cannotFail, judged := false, false
	for _, s := range u178Sentences(passage) {
		cannotFail = cannotFail || u178CannotFail.MatchString(s) && strings.Contains(s, "code")
		judged = judged || strings.Contains(s, "test reviewer") && u178OnWhatTheyHold.MatchString(s)
	}
	if !cannotFail {
		t.Errorf("AC-8 %s does not say that rows added after the code cannot be seen to fail", where)
	}
	if !judged {
		t.Errorf("AC-8 %s does not say that the test reviewer then judges them on what they hold", where)
	}
}

func TestAC8EveryPassageAboutTheFreezeSaysRowsAddedAfterTheCodeCannotBeSeenToFail(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ where, passage string }{
		{"plugin/skills/next/SKILL.md", us1121Source(t, "plugin/skills/next/SKILL.md")},
		{"plugin/agents/sdet.md", us1121Source(t, "plugin/agents/sdet.md")},
		{"plugin/agents/test-reviewer.md", us1121Source(t, "plugin/agents/test-reviewer.md")},
	} {
		t.Run("AC-8 "+tc.where, func(t *testing.T) {
			t.Parallel()
			u178SaysAfterTheCode(t, tc.where, tc.passage)
		})
	}
}
