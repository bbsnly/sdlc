package plugin

// US-159 AC-1, AC-2 and AC-3: the definitions and the runbook name the short
// commands where they sent their reader to the long ones.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// u159Looking are the definitions that read their own findings when they are
// asked to look again: the reviewers, the test reviewer among them.
var u159Looking = append([]string{"test-reviewer"}, rpReviewers...)

func u159Paragraphs(body string) []string {
	var out []string
	for _, p := range regexp.MustCompile(`\n[ \t]*\n`).Split(body, -1) {
		out = append(out, strings.Join(strings.Fields(p), " "))
	}
	return out
}

func TestUS159AC1EveryReviewerReadsItsOwnFindingsWithFindingList(t *testing.T) {
	t.Parallel()
	command := regexp.MustCompile("`sdlc finding list --gate [^`]*--role [^`]*`")
	for _, name := range u159Looking {
		t.Run("AC-1 "+name, func(t *testing.T) {
			t.Parallel()
			paragraphs := u159Paragraphs(rpAgentBody(t, name))
			at := slices.IndexFunc(paragraphs, func(p string) bool { return strings.Contains(p, "asked to look again") })
			if at < 0 {
				t.Fatalf("AC-1 %s does not say what to do when asked to look again", name)
			}
			if !command.MatchString(paragraphs[at]) {
				t.Errorf("AC-1 %s does not read its findings with `sdlc finding list --gate ... --role ...`:\n%s", name, paragraphs[at])
			}
			if strings.Contains(paragraphs[at], "sdlc status --json") {
				t.Errorf("AC-1 %s still reads them from `sdlc status --json`:\n%s", name, paragraphs[at])
			}
		})
	}
	// The verifier's ledger is every reviewer's findings, which one gate and
	// role cannot give: it goes on reading them all.
	t.Run("AC-1 the verifier's ledger", func(t *testing.T) {
		t.Parallel()
		body := strings.Join(strings.Fields(rpAgentBody(t, "verifier")), " ")
		if !strings.Contains(body, "Check the findings ledger, in `sdlc status --json` under `findings`") {
			t.Error("AC-1 the verifier's ledger check no longer reads every finding")
		}
	})
}

func TestUS159AC2TheRunbookAsksForTheBriefStaffing(t *testing.T) {
	t.Parallel()
	skills, err := Skills(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name != "next" {
			continue
		}
		body := strings.Join(strings.Fields(s.Body), " ")
		if !strings.Contains(body, "`sdlc staffing show --gate <gate> --json --brief`") {
			t.Error("AC-2 the runbook does not run `sdlc staffing show --gate <gate> --json --brief`")
		}
		if strings.Contains(body, "`sdlc staffing show --gate <gate> --json`") {
			t.Error("AC-2 the runbook still runs the full form before a delegation")
		}
		return
	}
	t.Fatal("there is no next skill")
}

func TestUS159AC3EveryDefinitionThatSentItsAgentIntoTheBacklogNamesStoryShow(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"architect", "code-reviewer", "human-advocate", "implementer", "project-manager", "red-team",
		"researcher", "sdet", "security", "test-reviewer", "verifier",
	} {
		t.Run("AC-3 "+name, func(t *testing.T) {
			t.Parallel()
			_, inputs, found := strings.Cut(rpAgentBody(t, name), "\n## Inputs\n")
			if !found {
				t.Fatalf("AC-3 %s has no Inputs section", name)
			}
			inputs, _, _ = strings.Cut(inputs, "\n## ")
			inputs = strings.Join(strings.Fields(inputs), " ")
			if !strings.Contains(inputs, "`sdlc story show <ID>") {
				t.Errorf("AC-3 the Inputs of %s do not name `sdlc story show <ID>`:\n%s", name, inputs)
			}
			if strings.Contains(inputs, "in the backlog file that") {
				t.Errorf("AC-3 %s is still sent into the backlog file for the story:\n%s", name, inputs)
			}
		})
	}
}

func TestUS159AC3TheRunbookNamesStoryShowWhereItReadOrHandedOnTheBacklog(t *testing.T) {
	t.Parallel()
	for _, gate := range []string{"Gate 1", "Gate 2", "Gate 3", "Gate 4"} {
		t.Run("AC-3 "+gate, func(t *testing.T) {
			t.Parallel()
			section := strings.Join(strings.Fields(rpRunbookSection(t, gate)), " ")
			if !strings.Contains(section, "sdlc story show") {
				t.Errorf("AC-3 %s of the runbook does not name `sdlc story show`:\n%s", gate, section)
			}
			for _, old := range []string{"Read the story in the backlog", "the backlog file the story is in", "with the backlog file"} {
				if strings.Contains(section, old) {
					t.Errorf("AC-3 %s of the runbook still says %q", gate, old)
				}
			}
		})
	}
}
