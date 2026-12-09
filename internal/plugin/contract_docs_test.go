package plugin

// US-110: the runbook reads the contract's hand-back (AC-10).

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// ------------------------------------------------------------------- the runbook

const runbookPath = "plugin/skills/next/SKILL.md"

// The fields the runbook reads from what an agent hands back, which belong in
// `details` (AC-9 names these four). The runbook read them from the top level.
var runbookFields = []string{"security_sensitive", "open_questions", "untestable", "cannot_staff"}

var (
	detailsRef  = regexp.MustCompile(`details\.([a-z_]+)`)
	delegateRef = regexp.MustCompile(`sdlc:([a-z-]+)`)
)

// checkRunbook holds the runbook to the hand-back fields of the agents it reads
// (AC-10): a `details.<field>` in a section is a field of an agent the section
// delegates to, and a field the runbook read from the top level before is not
// read there now. Only a bare field in backticks counts: `sdlc escalate
// untestable` names an escalation type, not a field.
func checkRunbook(runbook string, agents []Component) []breach {
	details := map[string][]string{}
	for _, a := range agents {
		details[fileBase(a)] = detailKeys(a)
	}
	f := &found{file: runbookPath}
	head, secs := splitBody(runbook)
	all := append([]section{{Heading: "the start", Text: head}}, secs...)
	for _, s := range all {
		var named []string
		for _, m := range delegateRef.FindAllStringSubmatch(s.Text, -1) {
			if _, ok := details[m[1]]; ok && !slices.Contains(named, m[1]) {
				named = append(named, m[1])
			}
		}
		if len(named) == 0 {
			named = sortedKeys(details)
		}
		for _, m := range detailsRef.FindAllStringSubmatch(s.Text, -1) {
			if !slices.ContainsFunc(named, func(a string) bool { return slices.Contains(details[a], m[1]) }) {
				f.addf(ruleRunbook, "`## %s` reads `details.%s`, and %s hand%s back no such field in `details`: read a field the agent hands back, "+
					"or add the field to its Hand-back example", s.Heading, m[1], strings.Join(named, ", "), plural(len(named)))
			}
		}
		for _, field := range runbookFields {
			if regexp.MustCompile("`" + field + `\b`).MatchString(s.Text) {
				f.addf(ruleRunbook, "`## %s` reads `%s` from the top of what an agent hands back: it is in `details`, so write `details.%s`",
					s.Heading, field, field)
			}
		}
	}
	return f.list
}

func plural(n int) string {
	if n == 1 {
		return "s"
	}
	return ""
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func theNextRunbook(t *testing.T) Component {
	t.Helper()
	skills, err := Skills(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name == "next" {
			return s
		}
	}
	t.Fatal("the plugin ships no next skill")
	return Component{}
}

func TestAC10TheRunbookReadsOnlyFieldsTheAgentItIsReadingHandsBack(t *testing.T) {
	for _, b := range checkRunbook(theNextRunbook(t).Body, shippedAgents(t)) {
		t.Error(b.String())
	}
}

// AC-10: the decisions the runbook makes today, from the contract's fields. Each
// is looked for in the section of the gate where the runbook makes it, since a
// field named at the other end of the runbook is not the gate's decision.
func TestAC10TheRunbookMakesItsDecisionsFromTheContractsFields(t *testing.T) {
	_, secs := splitBody(theNextRunbook(t).Body)
	for _, tc := range []struct{ gate, field string }{
		{"Gate 1 — Select the story", "details.cannot_staff"},
		{"Gate 2 — Analysis and threats", "details.security_sensitive"},
		{"Gate 2 — Analysis and threats", "details.open_questions"},
		{"Gate 3 — Acceptance tests, then frozen", "details.untestable"},
	} {
		s, ok := sectionNamed(secs, tc.gate)
		switch {
		case !ok:
			t.Errorf("the runbook has no section %q", tc.gate)
		case !strings.Contains(s.Text, tc.field):
			t.Errorf("`## %s` of the runbook does not read `%s`: decide from the field the contract puts it in", tc.gate, tc.field)
		}
	}
	runbook := fold(theNextRunbook(t).Body)
	for _, field := range []string{"`status`", "`blocked_on`"} {
		if !strings.Contains(runbook, field) {
			t.Errorf("the runbook never reads %s from what an agent hands back", field)
		}
	}
}

// AC-10: a final message that is not the contract's JSON is a run that returned
// nothing usable, which is what `sdlc team failure` counts for team.retries.
func TestAC10TheRunbookCountsAMessageThatIsNotTheContractsJSONAsARunThatReturnedNothingUsable(t *testing.T) {
	duty := rpDuty{"to count a final message that is not one JSON object with the contract's keys as a run that returned nothing usable",
		[][]string{{"json"}, {"nothing usable"}}}
	if !slices.ContainsFunc(rpSentences(theNextRunbook(t).Body), duty.holds) {
		t.Errorf("the runbook does not say %s", duty.name)
	}
}

// The check itself: a field the agent does not hand back is named, with the
// section and the agent, and a field it does hand back is not.
func TestAC10ARunbookFieldTheAgentItReadsDoesNotHandBackIsRefused(t *testing.T) {
	view := theBinary(t)
	texts := fixtureSet(view)
	texts["researcher"] = mutate(t, texts["researcher"], `"details": {"checked": 0}`, `"details": {"open_questions": 0, "security_sensitive": false}`)
	agents := loadFixtures(t, texts)

	runbook := "# Work\n\n## Gate 2 — Analysis\n\nDelegate to `sdlc:researcher`. If it reports `details.open_questions` above zero, stop.\n"
	if got := checkRunbook(runbook, agents); len(got) != 0 {
		t.Errorf("a field the researcher hands back was refused: %v", got)
	}

	runbook = "# Work\n\n## Gate 2 — Analysis\n\nDelegate to `sdlc:researcher`. If it reports `details.untestable`, stop.\n"
	got := checkRunbook(runbook, agents)
	if len(got) != 1 || got[0].Rule != ruleRunbook || got[0].File != runbookPath {
		t.Fatalf("breaches = %v, want one against the runbook", got)
	}
	for _, part := range []string{"Gate 2", "details.untestable", "researcher"} {
		if !strings.Contains(got[0].Change, part) {
			t.Errorf("the breach %q does not say %q", got[0], part)
		}
	}
}

// AC-10: a field only another gate's agent hands back is not the field of this
// gate's, even though some agent does hand it back.
func TestAC10AFieldOnlyAnotherGatesAgentHandsBackIsRefusedAtThisGate(t *testing.T) {
	view := theBinary(t)
	texts := fixtureSet(view)
	texts["sdet"] = mutate(t, texts["sdet"], `"details": {"checked": 0}`, `"details": {"untestable": []}`)
	agents := loadFixtures(t, texts)
	runbook := "# Work\n\n## Gate 2 — Analysis\n\nDelegate to `sdlc:researcher`. If it reports `details.untestable`, stop.\n\n" +
		"## Gate 3 — Tests\n\nDelegate to `sdlc:sdet`. If it reports `details.untestable`, stop.\n"
	got := checkRunbook(runbook, agents)
	if len(got) != 1 || !strings.Contains(got[0].Change, "Gate 2") {
		t.Errorf("breaches = %v, want only Gate 2's", got)
	}
}

// AC-10: the top-level spelling of a field the contract moves into details.
func TestAC10AFieldReadFromTheTopOfTheHandBackIsRefused(t *testing.T) {
	view := theBinary(t)
	agents := loadFixtures(t, fixtureSet(view))
	for _, field := range runbookFields {
		runbook := "# Work\n\n## Gate 2 — Analysis\n\nIf the agent reports `" + field + "` above zero, stop.\n"
		got := checkRunbook(runbook, agents)
		if len(got) != 1 || !strings.Contains(got[0].Change, "details."+field) {
			t.Errorf("a runbook that reads %s from the top: breaches = %v", field, got)
		}
	}
}
