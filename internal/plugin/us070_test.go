package plugin

// US-070 AC-3 to AC-9 and AC-15. AC-8: the prompts of the researcher, SDET,
// implementer, verifier, project manager and every reviewer say what each
// maturity asks of that agent, as AC-3 to AC-7 set out, and read the maturity
// from the record through an sdlc command, never from the backlog or a brief
// (THREATS P-2). Each agent's own rows pin the words its criterion turns on.
// AC-15: the plugin ships /sdlc:promote beside /sdlc:approve; personsSkills
// and humanOnlySkills hold its flag and body, and TestAC1TheHookRunsOnTheExpansionOfEveryOneOfThePluginsCommands
// its matcher, and the row below names the criterion.

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// us070Prompts is every agent definition, folded, by file name.
func us070Prompts(t *testing.T) map[string]string {
	t.Helper()
	agents, err := Agents(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, a := range agents {
		out[strings.TrimSuffix(filepath.Base(a.Path), ".md")] = strings.Join(strings.Fields(a.Body), " ")
	}
	return out
}

// us070Reviewers are the reviewers whose prompts AC-8 names as "every reviewer".
var us070Reviewers = []string{"architect", "code-reviewer", "human-advocate", "perf", "red-team", "security", "test-reviewer"}

// us070Mark is the experimental mark AC-9 and decision D-10 fix.
var us070Mark = regexp.MustCompile(`Experimental \(maturity: (poc|mvp|<level>)\)`)

// us070Says holds one agent's prompt to every phrase given.
func us070Says(t *testing.T, prompts map[string]string, agent, ac string, phrases ...string) {
	t.Helper()
	body, ok := prompts[agent]
	if !ok {
		t.Errorf("%s there is no agent %s", ac, agent)
		return
	}
	for _, p := range phrases {
		if !strings.Contains(body, p) {
			t.Errorf("%s plugin/agents/%s.md does not say %q", ac, agent, p)
		}
	}
}

// us070Maturity are the words that make a sentence one about maturity.
var us070Maturity = []string{"maturity", "`poc`", "`mvp`", "`production`"}

// us070Near holds one agent's prompt to a sentence, or a list item, that holds
// phrase and at least one of with (a maturity word where with is empty): a
// phrase the prompt already says elsewhere does not count, only one it says of
// a maturity.
func us070Near(t *testing.T, prompts map[string]string, agent, ac, phrase string, with ...string) {
	t.Helper()
	if len(with) == 0 {
		with = us070Maturity
	}
	for _, part := range regexp.MustCompile(`[.!?;] | - `).Split(prompts[agent], -1) {
		if !strings.Contains(part, phrase) {
			continue
		}
		for _, w := range with {
			if strings.Contains(part, w) {
				return
			}
		}
	}
	t.Errorf("%s plugin/agents/%s.md has no sentence that says %q with one of %q", ac, agent, phrase, with)
}

func TestAC8EachAgentsPromptSaysWhatEachMaturityAsksAndReadsItFromTheRecord(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	agents := append([]string{"researcher", "sdet", "implementer", "verifier", "project-manager"}, us070Reviewers...)
	for _, agent := range agents {
		us070Says(t, prompts, agent, "AC-8", "maturity", "`poc`", "`mvp`", "`production`")
		read := "sdlc status"
		if agent == "project-manager" {
			read = "sdlc staffing show"
		}
		// The sentence that says where the maturity comes from names the
		// command, so that a brief's or the backlog's claim is not it.
		said := false
		for _, sentence := range regexp.MustCompile(`[.!?] `).Split(prompts[agent], -1) {
			said = said || (strings.Contains(sentence, "maturity") && strings.Contains(sentence, read))
		}
		if !said {
			t.Errorf("AC-8 and THREATS P-2 plugin/agents/%s.md has no sentence that reads the maturity from %s", agent, read)
		}
	}
	// AC-6: every reviewer and the verifier still block on, and fail, the floor
	// at every maturity.
	for _, agent := range append(slices.Clone(us070Reviewers), "verifier") {
		us070Says(t, prompts, agent, "AC-6", "every maturity")
	}
}

// AC-3 and AC-4: the SDET's tests at poc and mvp, and what TEST-PLAN.md says
// of each row, each said of its maturity.
func TestAC3AC4TheSDETWritesTheHappyPathAtPocAndOneRowForEachLikelyFailureAtMvp(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	us070Near(t, prompts, "sdet", "AC-3", "happy path", "`poc`")
	us070Near(t, prompts, "sdet", "AC-3", "named case", "`poc`")
	us070Near(t, prompts, "sdet", "AC-3", "TEST-PLAN.md", "happy path", "named case")
	us070Near(t, prompts, "sdet", "AC-4", "## Likely failures", "`mvp`")
	us070Near(t, prompts, "sdet", "AC-4", "what to do next", "`mvp`", "## Likely failures")
	us070Near(t, prompts, "researcher", "AC-4", "## Likely failures", "`mvp`")
}

// AC-5: at production every agent works as today; the prompts say so of the
// red team's angles and of the SDET's edge, property and differential tests.
func TestAC5AtProductionTheRedTeamKeepsItsAnglesAndEveryFindingIsWorked(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	us070Near(t, prompts, "red-team", "AC-5", "hostile", "`production`")
	us070Near(t, prompts, "red-team", "AC-5", "careless", "`production`")
	us070Near(t, prompts, "sdet", "AC-5", "property", "`production`")
	us070Near(t, prompts, "sdet", "AC-5", "differential", "`production`")
}

// AC-6, AC-7 and THREATS T-1: the verifier checks every finding declined for
// maturity against the floor, and fails one that hides it; the floor it names
// is named of maturity, not elsewhere in the prompt.
func TestAC6AC7TheVerifierChecksEveryDeclineForMaturityAgainstTheFloor(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	us070Near(t, prompts, "verifier", "AC-7", "maturity: <level>", "declin")
	us070Near(t, prompts, "verifier", "AC-6", "thresholds.coverage_min")
	us070Near(t, prompts, "verifier", "AC-6", "freeze")
	us070Near(t, prompts, "verifier", "AC-7", "HARDENING.md")
	us070Near(t, prompts, "code-reviewer", "AC-7", "maturity: <level>", "HARDENING.md", "declin")
}

// AC-8 and decision D-12: the project manager reads the maturity from
// `sdlc staffing show`, and may leave an agent out at poc or mvp only where
// what is left of its work is the floor AC-6 keeps at every maturity.
func TestAC8TheProjectManagerLeavesAnAgentOutAtPocOrMvpOnlyWhereTheFloorCoversIt(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	us070Near(t, prompts, "project-manager", "AC-8", "sdlc staffing show")
	us070Near(t, prompts, "project-manager", "AC-8", "not needed", "`poc`", "`mvp`")
	us070Near(t, prompts, "project-manager", "AC-8", "every maturity", "not needed", "leave", "left out")
}

// AC-9: the implementer marks the feature in the docs a user reads, and the
// code reviewer blocks a change that leaves the mark out, in the sentence that
// gives the mark.
func TestAC9TheImplementerMarksThePocOrMvpFeatureExperimentalAndTheCodeReviewerBlocksWithoutIt(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	for _, agent := range []string{"implementer", "code-reviewer"} {
		if !us070Mark.MatchString(prompts[agent]) {
			t.Errorf("AC-9 plugin/agents/%s.md does not give the experimental mark, Experimental (maturity: <level>)", agent)
		}
	}
	us070Near(t, prompts, "implementer", "AC-9", "Experimental (maturity: ", "doc")
	us070Near(t, prompts, "code-reviewer", "AC-9", "Experimental (maturity: ", "block")
}

// AC-10 and THREATS P-1: at the next Gate 2 the researcher turns HARDENING.md's
// entries into proposed criteria, quoted as data, that reach the person as one
// product decision, said in the sentences about HARDENING.md.
func TestAC10TheResearcherTurnsHardeningIntoProposedCriteriaAsOneProductDecision(t *testing.T) {
	t.Parallel()
	prompts := us070Prompts(t)
	us070Near(t, prompts, "researcher", "AC-10", "HARDENING.md", "acceptance criteria", "criteria")
	us070Near(t, prompts, "researcher", "AC-10", "HARDENING.md", "product decision")
	us070Near(t, prompts, "researcher", "AC-10", "HARDENING.md", "data", "quote")
}

// AC-15: /sdlc:promote is a skill only a person starts, beside /sdlc:approve,
// and the hook is run on its expansion by both of its names.
func TestAC15ThePluginShipsPromoteBesideApprove(t *testing.T) {
	t.Parallel()
	skills, err := Skills(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range skills {
		if s.Name == "promote" {
			found = true
			if s.Front["disable-model-invocation"] != "true" {
				t.Errorf("AC-15 %s: the model can start /sdlc:promote", s.Path)
			}
		}
	}
	if !found {
		t.Fatal("AC-15 the plugin has no promote skill")
	}
	if !slices.ContainsFunc(personsSkills, func(s personsSkill) bool { return s.name == "promote" }) || !humanOnlySkills["promote"] {
		t.Error("AC-15 promote is not held with the person's other slash commands")
	}
	for _, matcher := range eventEntry(t, "UserPromptExpansion") {
		if missed := matchesAll(t, matcher, []string{"promote", "sdlc:promote"}); len(missed) > 0 {
			t.Errorf("AC-15 the UserPromptExpansion matcher %q misses %v", matcher, missed)
		}
	}
}
