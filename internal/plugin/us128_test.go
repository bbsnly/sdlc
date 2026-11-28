package plugin

// US-128. The text a model and a person read: the next runbook acts on what
// the binary now says (AC-7 to AC-11), the agents keep PLAN.md's findings
// section to cross-references (THREATS T-7), and docs/the-loop.md and
// docs/enforcement.md say what the story changed (AC-14). Each duty is a group
// of words in one sentence, with US-115's rpSentences and rpDuty, so the words
// are the criteria's and the prose is the implementer's. The runbook is near
// its byte cap (TestTheRunbookFitsWhatCompactionKeeps) and D-1 tightens it
// rather than raising the cap, so each duty asks for one short sentence's
// words, not a passage.
//
// Helpers carry a ux prefix.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const uxSection = "where each finding landed"

var (
	uxWithoutDelegating = []string{"without delegat", "not delegat", "no delegat", "no agent", "without an agent"}
	uxNoEscalation      = []string{"without escalat", "not escalat", "no escalat", "never escalat", "carry on", "carries on"}
	uxNeedsTestChange   = []string{"needs-test-change", "needs_test_change"}
	uxLineForLine       = []string{"line for line", "line-for-line"}
)

// uxDoc is a page under docs/.
func uxDoc(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// uxBlocks is text cut at its blank lines.
func uxBlocks(text string) []string {
	return regexp.MustCompile(`\n\s*\n`).Split(strings.ReplaceAll(text, "\r\n", "\n"), -1)
}

// AC-7: a stale reviewer is resumed with only what `sdlc review list` names
// as changed since its review.
func TestAC7TheRunbookResumesAStaleReviewerWithOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(dkRunbook(t),
		rpDuty{"to resume a stale reviewer with only what changed since its review",
			[][]string{{"resum"}, {"only"}, {"chang"}}},
	) {
		t.Errorf("AC-7 the runbook does not say %s", m)
	}
}

// AC-8: a gate a rebase or an unfreeze reopened, with no review outstanding
// and none stale, is recorded again without delegating to any agent.
func TestAC8TheRunbookRecordsAReopenedGateWithNothingOutstandingWithoutDelegating(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(dkRunbook(t),
		rpDuty{"to record a reopened gate again without delegating", [][]string{{"reopen"}, {"record"}, uxWithoutDelegating}},
		rpDuty{"that this is where no review is outstanding and none stale", [][]string{{"reopen"}, {"outstanding"}, {"stale"}}},
		rpDuty{"that a rebase or an unfreeze reopens the gate", [][]string{{"reopen"}, {"rebase"}, {"unfreeze"}}},
	) {
		t.Errorf("AC-8 the runbook does not say %s", m)
	}
}

// AC-9: a block that does not count towards the limit goes to the implementer
// as rework, and the loop carries on without escalating.
func TestAC9TheRunbookSendsABlockThatDoesNotCountToTheImplementerAndCarriesOn(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(dkRunbook(t),
		rpDuty{"to send a block that does not count to the implementer and carry on without escalating",
			[][]string{{"implementer"}, {"count", "fewer", "converg", "narrow"}, uxNoEscalation}},
	) {
		t.Errorf("AC-9 the runbook does not say %s", m)
	}
}

// AC-10: a finding only a frozen test change fixes waits for every other
// rework, and then one frozen_test_wrong escalation lists every such finding;
// a finding fixable in code or docs never escalates below the limits.
func TestAC10TheRunbookFinishesOtherReworkThenEscalatesOnceWithEveryTestChangeFinding(t *testing.T) {
	t.Parallel()
	body := dkRunbook(t)
	if !slices.ContainsFunc(uxNeedsTestChange, func(w string) bool { return strings.Contains(body, w) }) {
		t.Errorf("AC-10 the runbook names neither %v", uxNeedsTestChange)
	}
	for _, m := range dkSays(body,
		rpDuty{"to finish every other rework first", [][]string{
			append([]string{"frozen test", "test change"}, uxNeedsTestChange...),
			{"other rework", "all other", "every other", "rest of the rework", "other findings"},
			{"first", "before", "then", "once", "after"}}},
		rpDuty{"to escalate once, frozen_test_wrong, listing every such finding",
			[][]string{{"frozen_test_wrong"}, {"once", "one escalation", "single"}, {"every", "all", "each"}, {"finding"}}},
		rpDuty{"that a finding fixable in code or docs never escalates below the limits",
			[][]string{{"code", "docs"}, {"escalat"}, {"limit"}, {"never", "not", "no "}}},
	) {
		t.Errorf("AC-10 the runbook does not say %s", m)
	}
}

// AC-11: the person answers a frozen_test_wrong hand-over with the one paste,
// `sdlc approve <ID> --unfreeze --reason "..."`, and with nothing more: the
// paragraph that hands the story over no longer asks for `sdlc start` and
// `sdlc unfreeze` as steps of their own. At Gate 3 the SDET is briefed with
// the findings that asked for a test change.
func TestAC11TheRunbookAsksAPersonForTheOnePasteAndBriefsTheSDETWithTheFindings(t *testing.T) {
	t.Parallel()
	body := dkRunbook(t)
	named, oneAct := false, false
	for _, block := range uxBlocks(body) {
		if !strings.Contains(block, "frozen_test_wrong") {
			continue
		}
		named = true
		oneAct = oneAct || strings.Contains(block, "approve <ID> --unfreeze --reason")
		for _, step := range []string{"sdlc start <ID>", "sdlc unfreeze --reason"} {
			if strings.Contains(block, step) {
				t.Errorf("AC-11 the runbook's frozen_test_wrong hand-over still asks the person for %q as a step of its own:\n%s", step, block)
			}
		}
	}
	if !named {
		t.Fatal("AC-11 the runbook no longer names frozen_test_wrong")
	}
	if !oneAct {
		t.Error("AC-11 the runbook's frozen_test_wrong hand-over does not give `sdlc approve <ID> --unfreeze --reason`")
	}
	for _, m := range dkSays(rpRunbookSection(t, "Gate 3"),
		rpDuty{"to brief the SDET with the findings that asked for a test change",
			[][]string{{"finding"}, append([]string{"test change"}, uxNeedsTestChange...)}},
	) {
		t.Errorf("AC-11 Gate 3 of the runbook does not say %s", m)
	}
}

// THREATS T-7 and AC-6: the findings section is left out of what a design
// review is of, so the implementer keeps it to cross-references, and every
// design reviewer still reads it and blocks on anything else in it.
func TestAC6TheAgentsKeepTheFindingsSectionToCrossReferences(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(rpAgentBody(t, "implementer"),
		rpDuty{"to keep the findings section to cross-references", [][]string{{uxSection}, {"f-", "cross-reference"}}},
	) {
		t.Errorf("AC-6 T-7 the implementer's definition does not say %s", m)
	}
	agents, err := Agents(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	reviewers := 0
	for _, a := range agents {
		if !slices.Contains(a.List("sdlc-gates"), "design_review") {
			continue
		}
		reviewers++
		for _, m := range dkSays(a.Body,
			rpDuty{"to block on anything in the findings section but cross-references", [][]string{{uxSection}, {"block"}}},
		) {
			t.Errorf("AC-6 T-7 %s does not say %s", a.Path, m)
		}
	}
	if reviewers == 0 {
		t.Fatal("no agent reviews at design_review, so the row reads nothing")
	}
}

// AC-14: docs/the-loop.md says what the story changed, each point in a
// sentence of its own.
func TestAC14TheLoopSaysWhatTheStoryChanged(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(uxDoc(t, "the-loop.md"),
		rpDuty{"AC-1 a frozen test both sides changed is accepted where it is the clean merge", [][]string{{"frozen"}, {"clean"}, {"merge"}}},
		rpDuty{"AC-4 a line-for-line rebase keeps the reviews", [][]string{{"rebase"}, uxLineForLine, {"review"}}},
		rpDuty{"AC-12 a line-for-line rebase keeps the approval", [][]string{{"rebase"}, uxLineForLine, {"approv"}}},
		rpDuty{"AC-5 a HEAD brought onto trunk with no commit of the story's own becomes its base",
			[][]string{{"trunk"}, {"base"}, {"no commit", "no commits", "none of its own", "nothing of its own"}}},
		rpDuty{"AC-6 an edit to the findings section alone stales no design review", [][]string{{uxSection}}},
		rpDuty{"AC-7 review list names the files or plan sections that changed since a stale review",
			[][]string{{"review list"}, {"stale"}, {"chang"}, {"file", "section"}}},
		rpDuty{"AC-8 a reopened gate with nothing outstanding is recorded without delegating", [][]string{{"reopen"}, uxWithoutDelegating}},
		rpDuty{"AC-9 a block that repeats nothing and names fewer important findings does not count",
			[][]string{{"fewer"}, {"repeat"}, {"count"}}},
		rpDuty{"AC-10 a finding only a test change fixes is flagged", [][]string{uxNeedsTestChange}},
		rpDuty{"AC-10 those findings go to a person once", [][]string{{"frozen_test_wrong"}, {"once"}}},
		rpDuty{"AC-11 the one act", [][]string{{"approve"}, {"--unfreeze"}}},
	) {
		t.Errorf("AC-14 docs/the-loop.md does not say %s", m)
	}
}

// AC-14: docs/enforcement.md says what the story changed in what sdlc
// enforces: the clean merge and what may not shape it, the blob the freeze
// keeps, the rebase that keeps reviews and an approval, the findings section,
// the flag only a reviewer sets, and that the one act is refused to a model.
func TestAC14EnforcementSaysWhatTheStoryChanged(t *testing.T) {
	t.Parallel()
	for _, m := range dkSays(uxDoc(t, "enforcement.md"),
		rpDuty{"AC-1 a frozen test both sides changed is accepted where it is the clean merge", [][]string{{"frozen"}, {"clean"}, {"merge"}}},
		rpDuty{"AC-1 no merge driver or attribute shapes that merge", [][]string{{"clean merge", "merge-file", "three-way"}, {"driver", "attribute"}}},
		rpDuty{"AC-3 the freeze keeps each frozen file's blob", [][]string{{"blob"}, {"freeze", "frozen", "tests.lock"}}},
		rpDuty{"AC-4 and AC-12 a line-for-line rebase keeps the reviews and the approval", [][]string{{"rebase"}, uxLineForLine}},
		rpDuty{"AC-6 an edit to the findings section alone stales no design review", [][]string{{uxSection}}},
		rpDuty{"AC-10 only a reviewer marks a finding as needing a test change", [][]string{uxNeedsTestChange}},
		rpDuty{"AC-11 approve --unfreeze is refused to a model", [][]string{{"approve"}, {"--unfreeze"}}},
	) {
		t.Errorf("AC-14 docs/enforcement.md does not say %s", m)
	}
}

// AC-10, from the design review (human-advocate F-4): the mark is set by the
// reviewer who raises the finding, so the verifier, the code reviewer and the
// five design reviewers each say, in one sentence, to give a finding that
// only a change to a frozen test fixes with --needs-test-change in place of
// --finding.
func TestAC10EveryReviewerIsToldToMarkAFindingOnlyAFrozenTestChangeFixes(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"verifier", "code-reviewer", "architect", "red-team", "security", "perf", "human-advocate"} {
		for _, m := range dkSays(rpAgentBody(t, name),
			rpDuty{"to give a finding only a frozen test change fixes with --needs-test-change in place of --finding",
				[][]string{{"--needs-test-change"}, {"--finding"}, {"frozen"}}},
		) {
			t.Errorf("AC-10 %s's definition does not say %s", name, m)
		}
	}
}
