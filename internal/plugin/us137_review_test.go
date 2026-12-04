package plugin

// US-137, rows the design review asked for after the freeze (PLAN.md R-10 to
// R-12). A finding that `## Real run` is wrong goes back to the researcher and
// Gate 2 is recorded again with --real-run, and the human advocate reads
// `## Real run` among its inputs and blocks a wrong `not-needed` (human-advocate
// F-4, F-14). The verifier and the advocate compare `real_run` as recorded with
// `## Real run` and block where they differ, the advocate at Gates 4 and 7, when
// a `real_run` can exist (red-team F-1). And where the run exercised no
// criterion, `## Run` says so and names the one checked by hand (human-advocate
// F-7).
//
// Each requirement is held to one sentence, as us137Said cuts them, and each
// pattern to the clause it is about: `## Real run` after the word that compares
// it, a block as the verb and not the "blocking" of another sentence, and "no
// criterion" beside the run that exercised it, so that the sentences the frozen
// rows already ask for cannot stand in for these.

import (
	"regexp"
	"testing"
)

// us137Section is the text of the agent's `## <name>` section, or the row
// stops: a requirement on a section is not met by the rest of the body.
func us137Section(t *testing.T, body, name string) string {
	t.Helper()
	_, secs := splitBody(body)
	s, ok := sectionNamed(secs, name)
	if !ok {
		t.Fatalf("the definition has no `## %s` section", name)
	}
	return s.Text
}

// The words that say the recorded value and the analysis disagree, with
// `## Real run` as what it is compared with; a block as the verb; and a wrong
// value, held near what it says is wrong so that a "wrong" elsewhere in the
// sentence does not count.
const (
	us137ComparedWithRealRun = `(?i)\b(differs?|different|disagrees?|does not match|doesn't match|compare[sd]?|mismatch\w*)\b[^.;:!?]*## Real run`
	us137BlockVerb           = `(?i)\bblocks?\b`
	us137WrongWord           = `(wrong|mistaken|incorrect)`
	us137RealRunIsWrong      = `(?i)## Real run[^.;:!?]{0,40}\b` + us137WrongWord + `\b`
	us137WrongNotNeeded      = `(?i)\b` + us137WrongWord + "\\b[^.;:!?,]{0,40}`not-needed`|`not-needed`[^.;:!?,]{0,60}\\b" + us137WrongWord + `\b`
	us137AnalysisRealRun     = `ANALYSIS\.md[^.;:!?]{0,20}## Real run|## Real run[^.;:!?]{0,20}ANALYSIS\.md`
)

func TestUS137AC4AFindingThatRealRunIsWrongGoesToTheResearcherAndTheAdvocateReadsIt(t *testing.T) {
	t.Parallel()
	t.Run("AC-4 the runbook sends the finding to the researcher and records Gate 2 again", func(t *testing.T) {
		t.Parallel()
		body := us137Skill(t, "next").Body
		// Gate 2's own sentences name `## Real run` and --real-run, and its
		// delegation names the researcher: the wrong value is what only the
		// finding's sentence has.
		if !us137Said(body, us137RealRunIsWrong, `\bsdlc:researcher\b`, "--real-run", `(?i)\bgate 2\b`) {
			t.Error("AC-4 no sentence of the runbook says that a finding that `## Real run` is wrong goes to " +
				"`sdlc:researcher`, and Gate 2 is recorded again with the right --real-run")
		}
	})
	t.Run("AC-4 the advocate's inputs name the analysis's `## Real run`", func(t *testing.T) {
		t.Parallel()
		inputs := us137Section(t, rpAgentBody(t, "human-advocate"), "Inputs")
		if !us137Said(inputs, us137AnalysisRealRun) {
			t.Errorf("AC-4 human-advocate.md's Inputs do not name `## Real run` in ANALYSIS.md:\n%s", inputs)
		}
	})
	t.Run("AC-4 the advocate's role blocks a wrong not-needed", func(t *testing.T) {
		t.Parallel()
		role := us137Section(t, rpAgentBody(t, "human-advocate"), "Role")
		if !us137Said(role, us137BlockVerb, us137WrongNotNeeded) {
			t.Errorf("AC-4 no sentence of human-advocate.md's Role says it blocks a wrong `not-needed`:\n%s", role)
		}
	})
}

func TestUS137AC4TheVerifierComparesTheRecordedRealRunWithTheAnalysis(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		agent string
		more  []string
	}{
		{"verifier", nil},
		// Gate 1 comes before any `real_run` exists, so the advocate's
		// sentence says when it applies.
		{"human-advocate", []string{`\bGates 4 and 7\b`}},
	} {
		t.Run("AC-4 "+c.agent, func(t *testing.T) {
			t.Parallel()
			patterns := append([]string{`\breal_run\b`, us137ComparedWithRealRun, us137BlockVerb}, c.more...)
			if !us137Said(rpAgentBody(t, c.agent), patterns...) {
				t.Errorf("AC-4 no sentence of %s.md says to block where `real_run` differs from `## Real run`%s",
					c.agent, map[bool]string{true: ", at Gates 4 and 7", false: ""}[len(c.more) > 0])
			}
		})
	}
}

func TestUS137AC2WhereTheRunExercisedNoCriterionTheVerifierSaysSo(t *testing.T) {
	t.Parallel()
	// The sentence for an unset commands.run names `## Run` and a criterion
	// checked by hand too; only this one says the run exercised none.
	noCriterion := regexp.MustCompile(`(?i)\bexercised no criteri(on|a)\b|\bno criteri(on|a)\b[^.;:!?]*\bexercised\b`)
	if !us137Said(rpAgentBody(t, "verifier"), "## Run", noCriterion.String(), `(?i)\bby hand\b`) {
		t.Error("AC-2 no sentence of verifier.md says that, where the run exercised no criterion, `## Run` says so " +
			"and names the criterion checked by hand")
	}
}
