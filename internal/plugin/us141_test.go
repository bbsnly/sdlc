package plugin

// US-141 AC-1 and AC-6: the project manager answers an agent's shortfall with
// the first step of a fixed order that applies, and names the step as the first
// word of the amendment's reason; the order is told in positions of the
// project's own lists, so it names no model, tier or provider. D-8: the runbook
// hands the check a `check` amendment names to the agent's next run, since
// otherwise nobody gives it to the agent.

import (
	"regexp"
	"strings"
	"testing"
)

// us141Section is the text under `## heading` of the body, folded.
func us141Section(t *testing.T, body, heading string) string {
	t.Helper()
	at := strings.Index(body, "\n## "+heading+"\n")
	if at < 0 {
		t.Fatalf("there is no `## %s`", heading)
	}
	rest := body[at+len("\n## "+heading+"\n"):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return fold(rest)
}

// us141Steps is the three steps, each in backticks, in their order.
var us141Steps = regexp.MustCompile("`check`.*`effort`.*`model`")

func TestUS141AC1HowMuchToAskForGivesTheOrderOfStepsForAShortfall(t *testing.T) {
	t.Parallel()
	section := us141Section(t, rpAgentBody(t, theProjectManagerName), "How much to ask for")
	if !us141Steps.MatchString(section) {
		t.Fatalf("AC-1 `## How much to ask for` does not give the steps `check`, `effort` and `model`, in that order:\n%s", section)
	}
	for _, want := range []string{
		"fell short",          // when the order applies
		"first word",          // where the step is named
		"team.efforts",        // the effort step moves along this list
		"team.effort_ceiling", // and no higher than this
		"team.models",         // the model step moves along this list
		"lowest",              // and its effort never below the agent's lowest
		"runbook",             // the check is one the runbook gives the agent
		"one step",            // effort and model each move one step
		"amendment",           // and the step is named in an amendment
	} {
		if !strings.Contains(section, want) {
			t.Errorf("AC-1 `## How much to ask for` does not say %q:\n%s", want, section)
		}
	}
	// AC-1's two rules of the order: the first step that applies is taken, and a
	// check leaves the model and the effort as they are.
	if !regexp.MustCompile(`(?i)\bfirst\b[^.]{0,60}\bappl(y|ies)\b`).MatchString(section) {
		t.Errorf("AC-1 `## How much to ask for` does not say the first step that applies is taken:\n%s", section)
	}
	// The `check` step is what is said between it and the `effort` step.
	_, afterCheck, _ := strings.Cut(section, "`check`")
	checkStep, _, _ := strings.Cut(afterCheck, "`effort`")
	if !regexp.MustCompile(`(?i)\b(leav(e|es|ing)|keep(s|ing)?|unchanged|as (it|they) (is|are))\b`).MatchString(checkStep) {
		t.Errorf("AC-1 the `check` step does not say it leaves the model and the effort as they are:\n%s", section)
	}
	// The order matched above, so `model` is in the section.
	_, modelStep, _ := strings.Cut(section, "`model`")
	if !regexp.MustCompile(`(?i)\blower\b`).MatchString(modelStep) {
		t.Errorf("AC-1 the `model` step does not say its effort is one step lower:\n%s", section)
	}
}

func TestUS141AC6TheOrderNamesNoModelTierOrProvider(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, theProjectManagerName)
	section := us141Section(t, body, "How much to ask for")
	if !us141Steps.MatchString(section) {
		t.Fatalf("AC-6 there is no order in `## How much to ask for` to hold: give `check`, `effort` and `model` there")
	}
	if m := modelWords.FindString(body); m != "" {
		t.Errorf("AC-6 project-manager.md names %q: the order is read from team.models, whatever it lists", m)
	}
	if m := regexp.MustCompile(`(?i)\b(tiers?|frontier|flagship|(bigger|biggest|smaller|smallest|larger|largest|stronger|strongest|weaker|weakest) models?)\b`).FindString(section); m != "" {
		t.Errorf("AC-6 `## How much to ask for` ranks models by %q, where a position in team.models is the ranking:\n%s", m, section)
	}
}

func TestUS141D8TheRunbookGivesTheAgentTheCheckItsAmendmentNames(t *testing.T) {
	t.Parallel()
	skills, err := Skills(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name != "next" {
			continue
		}
		for _, sentence := range regexp.MustCompile(`[.!?]\s`).Split(fold(s.Body), -1) {
			if strings.Contains(sentence, "`check`") && strings.Contains(sentence, "brief") {
				return
			}
		}
		t.Fatal("AC-1 D-8 no sentence of the runbook says that an amendment whose step is `check` puts that check in the agent's next brief")
	}
	t.Fatal("there is no next skill")
}
