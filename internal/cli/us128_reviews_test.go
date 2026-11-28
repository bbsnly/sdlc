package cli

// US-128 AC-6, AC-7, AC-9 and AC-10: a review costs only what changed.
//
//   - AC-6: the subject of a design review leaves out PLAN.md's "## Where each
//     finding landed" section, from its heading to the next level-2 heading
//     outside a fence or the end of the file; any other edit stales every
//     design review, and a plan whose section cannot be told for certain (two
//     such headings, or one inside a fence) is hashed whole (THREATS T-7).
//   - AC-7: review list, in prose and --json, names for a stale review the
//     files, or the PLAN.md sections, that changed since its subject.
//   - AC-9: a stopping block that repeats none of the reviewer's earlier
//     findings at the gate, and names fewer important findings than its
//     previous block, does not count towards the limit: the gate does not go
//     to the arbiter, and an arbiter's such block hands nothing over (D-4 to
//     D-6).
//   - AC-10: review add takes --needs-test-change, in the form --finding takes,
//     for a finding only a change to a frozen test fixes; the record and
//     status --json mark that finding, and the freeze stays (D-10).
//
// Helpers carry a pv prefix, for partial reviews.

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// pvSection is the heading AC-6 leaves out of the subject.
const pvSection = "## Where each finding landed"

// pvPlan is a plan with three sections of its own and the findings section
// after them.
const pvPlan = "# Plan\n\n## Goal\n\nParse invoices.\n\n## Steps\n\n1. Change the parser.\n2. Test it.\n\n" +
	"## Risks\n\nNone known.\n\n" + pvSection + "\n\n- F-1: step 1\n"

// pvRow is one row of review list --json with the field AC-7 adds.
type pvRow struct {
	Gate    string   `json:"gate"`
	Role    string   `json:"role"`
	Stale   bool     `json:"stale"`
	Changed []string `json:"changed"`
	GoneTo  string   `json:"gone_to"`
}

type pvList struct {
	Reviews []pvRow `json:"reviews"`
}

// pvListed is every row review list --json gives at gate, in the directory
// the test's commands run in.
func pvListed(t *testing.T, gate model.Gate) []pvRow {
	t.Helper()
	return decode[pvList](t, mustRun(t, "review", "list", "--gate", string(gate), "--json")).Reviews
}

// pvRowOf is role's row at gate.
func pvRowOf(t *testing.T, gate model.Gate, role string) pvRow {
	t.Helper()
	for _, r := range pvListed(t, gate) {
		if r.Role == role {
			return r
		}
	}
	t.Fatalf("review list names no %s at %s", role, gate)
	return pvRow{}
}

// pvDesignReviewed is a story whose plan is plan, approved by every design
// reviewer.
func pvDesignReviewed(t *testing.T, plan string) {
	t.Helper()
	planned(t)
	rvWrite(t, plan)
	approveAll(t, model.GateDesignReview)
	for _, r := range model.ReviewersFor(model.GateDesignReview) {
		if rvListed(t, r.Role).Stale {
			t.Fatalf("precondition: %s's review of the plan as it stands is stale", r.Role)
		}
	}
}

// pvAllStale holds every design review to being stale, and the gate to
// SDLC-E0029.
func pvAllStale(t *testing.T, why string) {
	t.Helper()
	for _, r := range model.ReviewersFor(model.GateDesignReview) {
		if !rvListed(t, r.Role).Stale {
			t.Errorf("%s: %s's approval stands", why, r.Role)
		}
	}
	if r := run(t, "gate", "design_review", "pass", "--note", why); r.code == 0 || !strings.Contains(r.stderr, ldStale) {
		t.Errorf("%s: gate design_review pass exited %d, want SDLC-E0029:\n%s", why, r.code, r.stderr)
	}
}

// ---------------------------------------------------------------- AC-6

// AC-6: an edit to the findings section alone, a line added under it or the
// cross-reference changed, stales no design review, and the gate passes on
// the reviews it has.
func TestAC6AnEditToTheFindingsSectionAloneStalesNoDesignReview(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, plan string }{
		{"AC-6 a cross-reference added", pvPlan + "- F-2: step 2\n"},
		{"AC-6 a cross-reference changed", strings.Replace(pvPlan, "- F-1: step 1\n", "- F-1: step 2, where it moved\n", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pvDesignReviewed(t, pvPlan)
			rvWrite(t, tc.plan)
			for _, r := range model.ReviewersFor(model.GateDesignReview) {
				if rvListed(t, r.Role).Stale {
					t.Errorf("%s's review is stale after an edit to %q alone", r.Role, pvSection)
				}
			}
			if r := run(t, "gate", "design_review", "pass", "--note", "the findings section moved on"); r.code != 0 {
				t.Errorf("gate design_review pass exited %d after an edit to the findings section alone:\n%s", r.code, r.stderr)
			}
		})
	}
}

// AC-6 and THREATS T-7: everything else is the subject. An edit outside the
// section, after its end, where the plan holds the heading twice, where the
// heading is inside a fence, or under a heading that only looks like it,
// stales every design review, as today.
func TestAC6AnyOtherEditToThePlanStalesEveryDesignReview(t *testing.T) {
	t.Parallel()
	const after = pvSection + "\n\n- F-1: step 1\n\n## Rollout\n\nBehind no flag.\n"
	twice := pvPlan + "\n" + pvSection + "\n\n- F-2: step 2\n"
	fenced := "# Plan\n\n## Steps\n\n1. Change the parser.\n\n```markdown\n" + pvSection + "\n```\n\nText after the fence.\n"
	level3 := "# Plan\n\n## Steps\n\n1. Change the parser.\n\n#" + pvSection + "\n\n- F-1: step 1\n"
	// Test review F-4: a level-2 heading that only starts with the findings
	// heading is a section of the plan, which a prefix match would leave out.
	longer := "# Plan\n\n## Steps\n\n1. Change the parser.\n\n" + pvSection + ", and the rollout\n\nBehind no flag.\n"
	for _, tc := range []struct{ name, before, edited string }{
		{"AC-6 a step changed", pvPlan, strings.Replace(pvPlan, "2. Test it.\n", "2. Test it, and the empty input.\n", 1)},
		{"AC-6 a section after the findings section", strings.Replace(pvPlan, pvSection+"\n\n- F-1: step 1\n", after, 1),
			strings.Replace(pvPlan, pvSection+"\n\n- F-1: step 1\n", strings.Replace(after, "Behind no flag.", "Behind a flag.", 1), 1)},
		{"AC-6 the heading twice, an edit under the first", twice, strings.Replace(twice, "- F-1: step 1\n", "- F-1: step 1, and more\n", 1)},
		{"AC-6 the heading twice, an edit under the second", twice, twice + "- F-3: step 1\n"},
		{"AC-6 the heading inside a fence", fenced, strings.Replace(fenced, "Text after the fence.", "Other text after the fence.", 1)},
		{"AC-6 a level-3 heading of the same words", level3, level3 + "- F-2: step 2\n"},
		{"AC-6 a level-2 heading that only starts with the same words", longer, strings.Replace(longer, "Behind no flag.", "Behind a flag.", 1)},
		// The design review (red-team F-1 and F-8, security F-5, D-13): the
		// section is left out only where it holds cross-references and nothing
		// else. Plan content after it under a level-1 or a setext heading, and a
		// fence, prose or a line a lone carriage return breaks inside it, are
		// the plan's, and the whole plan is the subject.
		{"AC-6 a level-1 heading after the findings section", pvPlan + "\n# Appendix\n\n3. Ship it.\n",
			pvPlan + "\n# Appendix\n\n3. Ship it behind no flag.\n"},
		{"AC-6 a setext heading after the findings section", pvPlan + "\nRollout\n-------\n\nBehind no flag.\n",
			pvPlan + "\nRollout\n-------\n\nBehind a flag.\n"},
		{"AC-6 a fence inside the findings section", pvPlan + "\n```\n- F-2: step 2\n```\n",
			pvPlan + "\n```\n- F-2: step 2\n```\n- F-3: step 3\n"},
		{"AC-6 prose inside the findings section", pvPlan + "\nShip it behind a flag.\n",
			pvPlan + "\nShip it behind no flag.\n"},
		{"AC-6 a line a lone carriage return breaks into a section", pvPlan + "- F-1: step 3\r## Rollout\rDo X.\n",
			pvPlan + "- F-1: step 3\r## Rollout\rDo Y.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pvDesignReviewed(t, tc.before)
			rvWrite(t, tc.edited)
			pvAllStale(t, tc.name)
		})
	}
}

// AC-6 with D-11: the kept revisions still serve `sdlc artifact diff plan
// --since`. After an edit to the findings section alone and then one to a
// step, the reviewer's diff is given, and it shows the step.
func TestAC6TheReviewersDiffStillWorksAfterAnEditToTheFindingsSection(t *testing.T) {
	t.Parallel()
	pvDesignReviewed(t, pvPlan)
	rvWrite(t, pvPlan+"- F-2: step 2\n")
	rvWrite(t, strings.Replace(pvPlan+"- F-2: step 2\n", "2. Test it.\n", "2. Test it, and the empty input.\n", 1))
	pvAllStale(t, "a step changed after the findings section did")
	for _, r := range model.ReviewersFor(model.GateDesignReview) {
		if diff := rvMustDiff(t, r.Role); !strings.Contains(diff, "+2. Test it, and the empty input.") {
			t.Errorf("the diff since %s's review does not show the changed step:\n%s", r.Role, rvShort(diff))
		}
	}
}

// ---------------------------------------------------------------- AC-7

// AC-7 at the design review: a stale review's row names the PLAN.md sections
// that changed since its subject, and no other, in --json and in prose.
func TestAC7AStaleDesignReviewNamesThePlanSectionsThatChanged(t *testing.T) {
	t.Parallel()
	pvDesignReviewed(t, pvPlan)
	rvWrite(t, strings.Replace(pvPlan, "2. Test it.\n", "2. Test it, and the empty input.\n", 1))

	for _, r := range model.ReviewersFor(model.GateDesignReview) {
		row := pvRowOf(t, model.GateDesignReview, r.Role)
		if !row.Stale {
			t.Errorf("precondition: %s's review is not stale", r.Role)
			continue
		}
		if !pvNames(row.Changed, "Steps") || pvNames(row.Changed, "Goal") || pvNames(row.Changed, "Risks") {
			t.Errorf("review list --json names %q as changed for %s, want the Steps section alone", row.Changed, r.Role)
		}
	}
	prose := mustRun(t, "review", "list", "--gate", "design_review").stdout
	if !strings.Contains(prose, "Steps") || strings.Contains(prose, "Risks") {
		t.Errorf("review list does not name the Steps section alone as changed:\n%s", prose)
	}
}

// pvNames reports whether changed names the PLAN.md section heading, written
// with its hashes or without them.
func pvNames(changed []string, heading string) bool {
	for _, c := range changed {
		if strings.TrimSpace(strings.TrimLeft(c, "#")) == heading {
			return true
		}
	}
	return false
}

// AC-7 and THREATS T-6: a heading is text from a model. One carrying a
// terminal escape and a line break is named, and the prose carries neither as
// it stands.
func TestAC7APlanHeadingIsNamedAsTextAndNeverAsTerminalControl(t *testing.T) {
	t.Parallel()
	const crafted = "## Steps \x1b[2J\r"
	plan := strings.Replace(pvPlan, "## Steps\n", crafted+"\n", 1)
	pvDesignReviewed(t, plan)
	rvWrite(t, strings.Replace(plan, "2. Test it.\n", "2. Test it again.\n", 1))

	row := pvRowOf(t, model.GateDesignReview, "architect")
	if !row.Stale || len(row.Changed) == 0 {
		t.Fatalf("the architect's row names nothing changed: %+v", row)
	}
	prose := mustRun(t, "review", "list", "--gate", "design_review").stdout
	if strings.ContainsAny(prose, "\x1b\r") {
		t.Errorf("review list prints a heading's control characters as they stand:\n%q", prose)
	}
	if !strings.Contains(prose, "Steps") {
		t.Errorf("review list does not name the changed section:\n%q", prose)
	}
}

// AC-7 at the reviews of the work: a stale verifier's or code review names the
// files the story changed since it, and not trunk's. The story's work is
// committed and rebased onto a trunk that gained CHANGES.md, and then
// refund.go is changed.
func TestAC7AStaleReviewOfTheWorkNamesTheFilesThatChangedSinceIt(t *testing.T) {
	t.Parallel()
	main, wt, _ := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	ldMoveTrunk(t, main)
	ldRebase(t, wt)
	writeFile(t, wt, "refund.go", "package billing\n\n// Refund is what US-001 adds.\ntype Refund struct{ Amount int }\n")

	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		for _, row := range pvListed(t, gate) {
			if row.Role == "" || !row.Stale {
				continue
			}
			if len(row.Changed) != 1 || row.Changed[0] != "refund.go" {
				t.Errorf("review list --json names %q as changed since %s's review at %s, want [refund.go]", row.Changed, row.Role, gate)
			}
		}
		if row := pvRowOf(t, gate, map[model.Gate]string{model.GateVerifierReview: "verifier", model.GateCodeReview: "code-reviewer"}[gate]); !row.Stale {
			t.Errorf("precondition: the review at %s is not stale after refund.go changed", gate)
		}
	}
	prose := wtMust(t, wt, ldSession, "", "review", "list", "--gate", "code_review").stdout
	if !wtNames(prose, "refund.go") || strings.Contains(prose, "CHANGES.md") {
		t.Errorf("review list does not name refund.go alone as changed:\n%s", prose)
	}
}

// ---------------------------------------------------------------- AC-9

// pvBlock records a stopping block by role at the design review naming the
// important findings given, and reads what review add says.
func pvBlock(t *testing.T, role string, findings ...string) arReview {
	t.Helper()
	return mrReview(t, model.GateDesignReview, role, "block", findings...)
}

// pvStillTheReviewers holds the gate to the reviewer: no arbiter named, nothing
// handed over, and the reviewer's next review taken.
func pvStillTheReviewers(t *testing.T, root string, got arReview, role string) {
	t.Helper()
	if got.Arbiter != "" || got.HandedOver != "" {
		t.Errorf("a converging block by %s counted towards the limit: arbiter %q, handed over %q", role, got.Arbiter, got.HandedOver)
	}
	if row := pvRowOf(t, model.GateDesignReview, role); row.GoneTo != "" {
		t.Errorf("review list says the gate went to %s", row.GoneTo)
	}
	if pending, ok := swRecord(t, root, "US-001").PendingEscalation(); ok {
		t.Errorf("the story was handed over: %+v", pending)
	}
}

// AC-9: a block that repeats none of the reviewer's earlier findings and names
// fewer important ones than its last is the rework converging. At the limit
// it does not send the gate to the arbiter, and the reviewer goes on: a chain
// of three, then two, then one is never counted, and the reviewer's approve
// after them is taken.
func TestAC9AConvergingBlockDoesNotCountTowardsTheReviewLimit(t *testing.T) {
	t.Parallel()
	root := planned(t)
	pvBlock(t, "architect",
		"important internal/parse.go: the parser drops the last line",
		"important internal/parse.go: an empty input panics",
		"important internal/lex.go: a tab reads as a space")
	second := pvBlock(t, "architect",
		"important internal/parse.go: a line of only spaces is lost",
		"important internal/money.go: the rounding is half-down")
	pvStillTheReviewers(t, root, second, "architect")
	third := pvBlock(t, "architect", "important internal/money.go: a negative total is shown unsigned")
	pvStillTheReviewers(t, root, third, "architect")
	mustRunWith(t, "# architect\n", "review", "add", "design_review", "architect", "approve")
}

// AC-9 with D-4 and D-6: the round counts where the block repeats an earlier
// finding -- the same path and text, however it is spaced, or the earlier
// finding named by its id -- or names as many important findings as its last.
// Each such block at the limit sends the gate to the arbiter, as today.
func TestAC9ABlockThatRepeatsOrDoesNotNarrowCountsAsToday(t *testing.T) {
	t.Parallel()
	first := []string{
		"important internal/parse.go: the parser drops the last line",
		"important internal/parse.go: an empty input panics",
	}
	for _, tc := range []struct {
		name   string
		second []string
	}{
		{"AC-9 the same finding again, spaced otherwise", []string{"important internal/parse.go:   the parser  drops the last line"}},
		{"AC-9 an earlier finding named by its id", []string{"important internal/lex.go: F-1 is still open, and the lexer has it too"}},
		{"AC-9 as many important findings as before", []string{
			"important internal/lex.go: a tab reads as a space",
			"important internal/money.go: the rounding is half-down",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			planned(t)
			pvBlock(t, "architect", first...)
			if got := pvBlock(t, "architect", tc.second...); got.Arbiter != "architect-arbiter" {
				t.Errorf("the limit-th block did not send the gate to architect-arbiter: %+v", got)
			}
		})
	}
}

// AC-9 with D-5: the arbiter's blocks are counted the same way. Its block that
// converges on its last does not hand the story over.
func TestAC9AnArbitersConvergingBlockHandsNothingOver(t *testing.T) {
	t.Parallel()
	root := planned(t)
	pvBlock(t, "architect", "important internal/parse.go: the parser drops the last line")
	if got := pvBlock(t, "architect", "important internal/parse.go: the parser drops the last line"); got.Arbiter != "architect-arbiter" {
		t.Fatalf("precondition: the gate did not go to architect-arbiter: %+v", got)
	}
	pvBlock(t, "architect-arbiter",
		"important internal/parse.go: the parser drops the last line",
		"important internal/money.go: the rounding is half-down")
	got := pvBlock(t, "architect-arbiter", "important internal/money.go: a negative total is shown unsigned")
	if got.HandedOver != "" {
		t.Errorf("the arbiter's converging block handed the story over as %q", got.HandedOver)
	}
	if pending, ok := swRecord(t, root, "US-001").PendingEscalation(); ok {
		t.Errorf("the story was handed over: %+v", pending)
	}
}

// ---------------------------------------------------------------- AC-10

// pvTestFinding is a finding only a change to a frozen test fixes.
const pvTestFinding = "important internal/invoice_test.go: the test asserts SDLC-E0001 where AC-1 names SDLC-E0002"

// pvStatus is the findings status --json lists, with the mark AC-10 adds.
type pvStatus struct {
	Findings []struct {
		Gate            string `json:"gate"`
		Role            string `json:"role"`
		Text            string `json:"text"`
		NeedsTestChange bool   `json:"needs_test_change"`
	} `json:"findings"`
}

// pvMarked is the text of every finding status --json lists, with whether
// it is marked as needing a change to a frozen test.
func pvMarked(t *testing.T, listed result) map[string]bool {
	t.Helper()
	status := decode[pvStatus](t, listed)
	out := map[string]bool{}
	for _, f := range status.Findings {
		out[f.Gate+" "+f.Role+": "+f.Text] = f.NeedsTestChange
	}
	return out
}

// AC-10 with D-10: the verifier's block takes --needs-test-change for its
// finding. The finding is recorded with the mark, status --json lists it
// marked, and the freeze is where it was: the mark lifts nothing.
func TestAC10TheVerifierMarksAFindingOnlyAFrozenTestChangeFixes(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateVerifierReview)
	r := runWith(t, "# verifier\n", "review", "add", "verifier_review", "verifier", "block",
		"--important", "1", "--needs-test-change", pvTestFinding)
	if r.code != 0 {
		t.Fatalf("review add with --needs-test-change exited %d:\n%s", r.code, r.stderr)
	}
	text := strings.TrimPrefix(pvTestFinding, "important internal/invoice_test.go: ")
	if marked, ok := pvMarked(t, mustRun(t, "status", "--json"))["verifier_review verifier: "+text]; !ok || !marked {
		t.Errorf("status --json does not list the verifier's finding as needing a test change: %v", pvMarked(t, mustRun(t, "status", "--json")))
	}
	if !wtExists(pvLockPath(root)) {
		t.Error("the freeze was lifted by a finding's mark")
	}
}

// pvLockPath is the freeze's file in root.
func pvLockPath(root string) string {
	return filepath.Join(root, ".sdlc", "state", "tests.lock")
}

// AC-10: the mark is the finding's, not the review's. A code review that
// names one finding fixable in the code and one only a test change fixes
// marks the second alone.
func TestAC10OnlyTheFindingGivenWithTheFlagIsMarked(t *testing.T) {
	t.Parallel()
	startedAt(t, model.GateCodeReview)
	const code = "important internal/invoice.go: the total is not rounded"
	r := runWith(t, "# code-reviewer\n", "review", "add", "code_review", "code-reviewer", "block",
		"--important", "2", "--finding", code, "--needs-test-change", pvTestFinding)
	if r.code != 0 {
		t.Fatalf("review add with --finding and --needs-test-change exited %d:\n%s", r.code, r.stderr)
	}
	marked := pvMarked(t, mustRun(t, "status", "--json"))
	text := strings.TrimPrefix(pvTestFinding, "important internal/invoice_test.go: ")
	if !marked["code_review code-reviewer: "+text] {
		t.Errorf("the finding given with --needs-test-change is not marked: %v", marked)
	}
	if was, ok := marked["code_review code-reviewer: the total is not rounded"]; !ok || was {
		t.Errorf("the finding given with --finding is missing or marked: %v", marked)
	}
}

// AC-9 with D-4 at the limit (test review F-3): a block repeating a finding of
// any earlier block counts. Three new findings, then two new (converging, so
// the gate stays with the reviewer), then one that repeats the first block's,
// by its text or its F-n: that one is the limit-th stopping block, and the
// gate goes to the arbiter.
func TestAC9ABlockRepeatingAFindingOfAnyEarlierBlockCountsAndGoesToTheArbiter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, third string }{
		{"AC-9 the third repeats the first's finding by its text", "important internal/parse.go: The parser drops the last line"},
		{"AC-9 the third names the first's finding by its F-n", "important internal/lex.go: F-1 is back"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := planned(t)
			pvBlock(t, "architect",
				"important internal/parse.go: the parser drops the last line",
				"important internal/parse.go: an empty input panics",
				"important internal/lex.go: a tab reads as a space")
			second := pvBlock(t, "architect",
				"important internal/parse.go: a line of only spaces is lost",
				"important internal/money.go: the rounding is half-down")
			pvStillTheReviewers(t, root, second, "architect")
			if got := pvBlock(t, "architect", tc.third); got.Arbiter != "architect-arbiter" {
				t.Errorf("%s: the block repeating the first's finding did not send the gate to architect-arbiter: %+v", tc.name, got)
			}
		})
	}
}

// AC-7, from the design review (human-advocate F-9): where the findings
// section is kept in the subject because it holds more than cross-references,
// a stale design review names it as changed, with that reason, in review
// list's JSON and in its prose, so nobody re-reads the plan to find out why.
func TestAC7AFindingsSectionKeptInTheSubjectIsNamedAsChangedWithTheReason(t *testing.T) {
	t.Parallel()
	pvDesignReviewed(t, pvPlan)
	rvWrite(t, pvPlan+"\nShip it behind a flag.\n")
	named := func(text string) bool {
		return strings.Contains(text, "Where each finding landed") && strings.Contains(text, "more than cross-references")
	}
	for _, r := range model.ReviewersFor(model.GateDesignReview) {
		row := pvRowOf(t, model.GateDesignReview, r.Role)
		if !row.Stale {
			t.Errorf("precondition: %s's review is not stale after prose went into the findings section", r.Role)
			continue
		}
		if !slices.ContainsFunc(row.Changed, named) {
			t.Errorf("review list --json names %q as changed for %s, want the findings section and why it was kept", row.Changed, r.Role)
		}
	}
	if prose := mustRun(t, "review", "list", "--gate", "design_review").stdout; !named(prose) {
		t.Errorf("review list does not name the findings section and why it was kept:\n%s", prose)
	}
}

// AC-9, from the design review (human-advocate F-3): a block that converges
// leaves a trace. Review add's JSON says converging, with the two counts it
// compared, and its prose says the block does not count towards the limit.
func TestAC9AConvergingBlockSaysSoWithTheTwoCounts(t *testing.T) {
	t.Parallel()
	for _, asJSON := range []bool{true, false} {
		name := map[bool]string{true: "AC-9 with --json", false: "AC-9 in prose"}[asJSON]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			planned(t)
			pvBlock(t, "architect",
				"important internal/parse.go: the parser drops the last line",
				"important internal/parse.go: an empty input panics",
				"important internal/lex.go: a tab reads as a space")
			args := []string{"review", "add", "design_review", "architect", "block", "--important", "2",
				"--finding", "important internal/parse.go: a line of only spaces is lost",
				"--finding", "important internal/money.go: the rounding is half-down"}
			if !asJSON {
				said := mustRunWith(t, "# architect\n", args...).stdout
				if !strings.Contains(said, "does not count towards") {
					t.Errorf("review add does not say the converging block does not count towards the limit:\n%s", said)
				}
				return
			}
			var got map[string]any
			out := mustRunWith(t, "# architect\n", append(args, "--json")...).stdout
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("review add --json gave no object: %v\n%s", err, out)
			}
			if got["converging"] != true {
				t.Errorf("review add --json does not say converging: true for a block of 2 new findings after 3:\n%s", out)
			}
			counts := map[float64]bool{}
			var walk func(v any)
			walk = func(v any) {
				switch v := v.(type) {
				case float64:
					counts[v] = true
				case map[string]any:
					for _, inner := range v {
						walk(inner)
					}
				case []any:
					for _, inner := range v {
						walk(inner)
					}
				}
			}
			walk(got)
			if !counts[2] || !counts[3] {
				t.Errorf("review add --json does not give the two counts it compared, 2 against 3:\n%s", out)
			}
		})
	}
}
