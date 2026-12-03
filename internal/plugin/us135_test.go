package plugin

// US-135. What a reviewer is told (AC-1, AC-3, AC-5, AC-6) and what the next
// runbook does with a round's findings (AC-4, AC-5), each duty a group of words
// in one sentence, with US-115's rpSentences and rpDuty, so the words are the
// criteria's and the prose is the implementer's. AC-8's test selects every
// definition whose sdlc-kind is reviewer (D-1), so a reviewer added later is
// held to it too, and names the file of each definition that lacks an
// instruction. The runbook is near its byte cap (D-9): each duty asks for one
// short sentence's words.
//
// Helpers carry a cv prefix.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// cvInstruction is one of the four instructions AC-8 names, and its duties.
type cvInstruction struct {
	id, name string // the criterion it is, and AC-8's word for it
	duties   []rpDuty
}

// cvInstructions are the four, each tried against cvSample, a text a correct
// definition would hold: a word group that sentence would miss is widened here,
// not left for the implementer to write around.
var cvInstructions = []cvInstruction{
	{"AC-1", "class", []rpDuty{
		{"AC-1 to raise a defect as a class, in one finding",
			[][]string{{"class"}, {"one finding", "a single finding", "one --finding", "one `--finding`"}}},
		{"AC-1 to name every place in the change where it occurs, as path:line",
			[][]string{{"every place", "each place", "every instance", "each instance", "every occurrence", "each occurrence"},
				{"path:line", "file:line"}}},
		{"AC-1 so that one rework fixes all of them",
			[][]string{{"one rework", "a single rework", "the same rework"}, {"all", "every", "each"}}},
		{"AC-1 not to raise in a later round another instance of a class already raised",
			[][]string{{"later round", "next round", "round after", "later review"}, {"class"},
				{"already", "before", "earlier"}, {"not ", "never", "no "}}},
	}},
	{"AC-3", "pre-existing", []rpDuty{
		{"AC-3 to name, in its first review of a gate, every pre-existing defect in a file the story changes",
			[][]string{{"pre-existing"}, {"first review", "first round"}, {"every", "each", "all"},
				{"file the story changes", "files the story changes", "file the diff changes", "files the diff changes",
					"file the story touches", "files the story touches"}}},
	}},
	{"AC-5", "approach", []rpDuty{
		{"AC-5 to add a section ## Approach to its second block of a gate",
			[][]string{{"## approach"}, {"second"}, {"block"}}},
		{"AC-5 to say whether the plan's approach is the cause",
			[][]string{{"approach"}, {"cause"}}},
		{"AC-5 to say the approach it would take instead",
			[][]string{{"approach"}, {"instead"}}},
	}},
	{"AC-6", "nit-cap", []rpDuty{
		{"AC-6 to report at most five nits",
			[][]string{{"five", " 5 "}, {"nit"}, {"at most", "no more than", "cap"}}},
		{"AC-6 most useful first",
			[][]string{{"most useful", "most valuable", "most important"}, {"first"}}},
		{"AC-6 that a block still names at least one important finding",
			[][]string{{"block"}, {"at least one important", "one important finding", "an important finding"}}},
	}},
}

// cvSample is a text that gives every instruction, one sentence to a duty.
var cvSample = map[string]string{
	"class": "Raise a defect as a class, in one finding that names the pattern and every place in the story's change " +
		"where it occurs, as `path:line`, so that one rework fixes all of them. In a later round, do not raise " +
		"another instance of a class you have already raised as a new finding.",
	"pre-existing": "In your first review of a gate, name every pre-existing defect you see in a file the story " +
		"changes, with `pre-existing` after the importance, so that none arrives in a later round.",
	"approach": "When you block a gate for the second time in a story, add a section `## Approach` after the two " +
		"tables. Say in it whether the plan's approach is the cause of what you keep finding and, if so, the " +
		"approach you would take instead.",
	"nit-cap": "Report at most five nits, or the policy's cap where it is lower, most useful first, and give the " +
		"rest as a count. A block names at least one important finding.",
}

// cvLacks is a line naming a definition's file, the instruction and every duty
// of it no sentence holds, or "" where it gives the instruction.
func cvLacks(c Component, in cvInstruction) string {
	sentences := rpSentences(c.Body)
	var lacks []string
	for _, d := range in.duties {
		if !slices.ContainsFunc(sentences, d.holds) {
			lacks = append(lacks, d.name)
		}
	}
	if len(lacks) == 0 {
		return ""
	}
	return fmt.Sprintf("%s lacks the %s instruction: %s", c.Path, in.name, strings.Join(lacks, "; "))
}

// cvMissing is cvLacks for each instruction a definition lacks.
func cvMissing(c Component) []string {
	var out []string
	for _, in := range cvInstructions {
		if m := cvLacks(c, in); m != "" {
			out = append(out, m)
		}
	}
	return out
}

// cvReviewers is every agent definition whose sdlc-kind is reviewer.
func cvReviewers(t *testing.T) []Component {
	t.Helper()
	agents, err := Agents(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	var out []Component
	for _, a := range agents {
		if a.Front["sdlc-kind"] == "reviewer" {
			out = append(out, a)
		}
	}
	return out
}

// AC-8 with AC-1, AC-3, AC-5 and AC-6: every reviewer definition gives the
// class, pre-existing, approach and nit-cap instructions, and a definition that
// lacks one fails here with its file named.
func TestAC8EveryReviewerDefinitionGivesTheClassPreExistingApproachAndNitCapInstructions(t *testing.T) {
	t.Parallel()
	reviewers := cvReviewers(t)
	var names []string
	for _, c := range reviewers {
		names = append(names, c.Name)
	}
	// D-1: AC-1's seven and the test reviewer, which came the day after the story.
	for _, name := range append(slices.Clone(rpReviewers), "test-reviewer") {
		if !slices.Contains(names, name) {
			t.Errorf("AC-8 %s is not among the definitions whose sdlc-kind is reviewer: %v", name, names)
		}
	}
	// One subtest a criterion under each definition, so that the criterion's id
	// names the row that covers it.
	for _, c := range reviewers {
		t.Run("AC-8 "+c.Name, func(t *testing.T) {
			t.Parallel()
			for _, in := range cvInstructions {
				t.Run(in.id+" "+in.name, func(t *testing.T) {
					t.Parallel()
					if m := cvLacks(c, in); m != "" {
						t.Error(m)
					}
				})
			}
		})
	}

	// The check itself: it passes on a text that gives all four, and on one that
	// lacks any one of them fails naming the file and that instruction. This row
	// tests the test, so it passes before the story as after it.
	var all []string
	for _, in := range cvInstructions {
		all = append(all, cvSample[in.name])
	}
	t.Run("AC-8 the check passes a definition that gives all four", func(t *testing.T) {
		t.Parallel()
		full := Component{Name: "sample", Path: "plugin/agents/sample.md", Body: "## The review policy\n\n" + strings.Join(all, "\n\n") + "\n"}
		if m := cvMissing(full); len(m) != 0 {
			t.Errorf("a definition that gives every instruction fails: %v", m)
		}
	})
	for i, in := range cvInstructions {
		t.Run("AC-8 the check names the file of a definition without the "+in.name+" instruction", func(t *testing.T) {
			t.Parallel()
			rest := slices.Delete(slices.Clone(all), i, i+1)
			c := Component{Name: "sample", Path: "plugin/agents/sample.md", Body: strings.Join(rest, "\n\n") + "\n"}
			m := cvMissing(c)
			if len(m) != 1 || !strings.Contains(m[0], c.Path) || !strings.Contains(m[0], "the "+in.name+" instruction") {
				t.Errorf("the check of a definition without the %s instruction says %v", in.name, m)
			}
		})
	}
}

// AC-4 and D-9, D-10: once every reviewer of a round has recorded, one brief to
// whoever reworks holds all their findings and nits, no reviewer is resumed
// until that rework is done, and a resumed reviewer reads only what changed
// since its last review and the closings of its findings (US-128 AC-7).
func TestAC4TheRunbookSendsOneRoundsFindingsInOneBriefAndResumesNoReviewerUntilTheReworkIsDone(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(dkRunbook(t),
		rpDuty{"AC-4 to wait until every reviewer of the round has recorded",
			[][]string{{"every reviewer", "all reviewers", "all the reviewers", "each reviewer"},
				{"recorded", "reported", "reviewed", "handed back"}, {"round"}}},
		rpDuty{"AC-4 to send all their findings and nits in one brief",
			[][]string{{"one brief", "a single brief", "the same brief", "one rework brief"}, {"finding"}, {"nit"}}},
		rpDuty{"AC-4 to resume no reviewer until that rework is done",
			[][]string{{"resum"}, {"no reviewer", "none", "not ", "no one"}, {"until", "before"}, {"rework"}}},
		rpDuty{"AC-4 that a resumed reviewer reads only what changed since and its findings' closings",
			[][]string{{"resum"}, {"only"}, {"chang"}, {"closing"}}},
	) {
		t.Errorf("the next runbook does not say %s", m)
	}
}

// AC-5: the runbook gives a reviewer's ## Approach to the implementer at
// Gate 4, and to the arbiter at the round cap.
func TestAC5TheRunbookGivesTheApproachSectionToTheImplementerAtGate4AndToTheArbiter(t *testing.T) {
	t.Parallel()
	rpSaysIn(t, "Gate 4", rpRunbookSection(t, "Gate 4"),
		rpDuty{"AC-5 to give the reviewers' ## Approach to the implementer", [][]string{{"approach"}, {"implementer"}}})
	for _, m := range dkSays(dkRunbook(t),
		rpDuty{"AC-5 to give the reviewer's ## Approach to the arbiter", [][]string{{"approach"}, {"arbiter"}}},
	) {
		t.Errorf("the next runbook does not say %s", m)
	}
}
