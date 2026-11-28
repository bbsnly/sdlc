// US-128 AC-13 end to end, through the built binary and the shipped hook: a
// frozen test file both sides changed that merges cleanly lands with no
// unfreeze (AC-1); one whose conflict a person resolved by hand is refused
// with SDLC-E0025 (AC-2); a story brought onto a trunk that moved, its change
// line for line the one reviewed and approved, is committed and lands on
// those reviews and that approval, the hook letting its `git commit` through
// (AC-4, AC-12, THREATS T-4); an edit to the plan's findings section alone
// leaves the design reviews standing (AC-6); and the one paste,
// `sdlc approve <ID> --unfreeze --reason "..."`, typed in a terminal or as
// /sdlc:approve in the app, resumes the story at Gate 3 (AC-11, THREATS T-3).
//
// The landing rows use landing_ontrunk_test.go's and
// landing_commitcover_test.go's helpers; the others, the sandbox's. Helpers
// added here carry a u128 prefix.

package e2e

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const (
	// u128Shared is a test file of trunk's at the cut, which the story's SDET
	// changes before the freeze.
	u128Shared = "shared_test.go"
	u128Reason = "the test of AC-1 asserted the wrong total"
)

// u128Lines is the shared test file with first and last as its first and last
// lines, far enough apart that a change to each merges cleanly.
func u128Lines(first, last string) string {
	return "package main\n\n" + first + "\n// two\n// three\n// four\n// five\n// six\n" + last + "\n"
}

// u128Repository is ccRepository, with US-001 in tier where one is given, and
// trunk's shared test file.
func u128Repository(t *testing.T, binary, tier string) checkout {
	t.Helper()
	main := ccRepository(t, binary, tier)
	writeFile(t, filepath.Join(main.dir, u128Shared), u128Lines("// one", "// seven"))
	commitPaths(t, main.dir, "trunk's shared test", u128Shared)
	return main
}

// u128Worked takes US-001 through its gates as ontoStory.worked does, up to
// the gate until ("" for every gate), with the SDET changing the first line of
// trunk's shared test file before it freezes.
func u128Worked(t *testing.T, binary string, main checkout, until model.Gate) *ontoStory {
	t.Helper()
	s := ontoBegun(t, binary, main, sessionFirst, "US-001")
	for gate := s.nextGate(); gate != "" && model.Gate(gate) != until; gate = s.nextGate() {
		switch model.Gate(gate) {
		case model.GateDoR, model.GateDesignReview, model.GateVerifierReview, model.GateCodeReview:
		case model.GateAnalysis:
			s.stores("researcher", "analysis", "# Analysis\n\nAC-1 is testable.\n")
			s.stores("researcher", "threats", "# Threats\n\nNothing crosses a trust boundary.\n")
		case model.GateTestsFrozen:
			s.writes("sdet", s.test, "package main\n\n// AC-1 of "+s.story+"\n")
			s.writes("sdet", u128Shared, u128Lines("// one, as US-001 has it", "// seven"))
			s.stores("sdet", "test_plan", "# Test plan\n\nAC-1 -> TestRejectsZero\n")
			s.run("sdet", "freeze")
		case model.GatePlan:
			s.stores("implementer", "plan", "# Plan\n\nOne step.\n")
		case model.GateImplementation:
			s.writes("implementer", s.source, "package main\n\n// "+s.story+"\n")
		case model.GateVerification:
			s.stores("verifier", "verification", "# Verification\n\nEvery command green.\n")
		case model.GateCommit:
			u128Commits(s)
		case model.GateRetro:
			s.stores("bookkeeper", "retro", "# Retro\n\nNo deviations.\n")
		}
		for _, r := range fixtureReviewers(model.Gate(gate)) {
			if r.WhenDoRAdvocate {
				continue
			}
			s.do(r.Role, "Bash", running(s.at.in(s.tree, "sdlc review add "+gate+" "+r.Role+" approve")))
			s.here().runWith(t, "# "+r.Role+"\n", "review", "add", gate, r.Role, "approve")
		}
		s.run("", "gate", gate, "pass", "--note", "worked by the session")
	}
	return s
}

// u128Commits is the session's commit of everything, the hook asked first.
func u128Commits(s *ontoStory) {
	s.t.Helper()
	git(s.t, s.tree, "add", "-A")
	s.do("", "Bash", running(s.at.in(s.tree, "git commit -m "+s.story)))
	git(s.t, s.tree, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", s.story)
}

// u128TrunkChanges commits path on trunk, in the main checkout, as body.
func u128TrunkChanges(t *testing.T, main checkout, path, body string) {
	t.Helper()
	writeFile(t, filepath.Join(main.dir, path), body)
	commitPaths(t, main.dir, "another story changes "+path, path)
}

// u128Landed is US-001's record in the main checkout: its events, its
// approvals and its reviews.
type u128Landed struct {
	Events []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"events"`
	Approvals []any `json:"approvals"`
	Reviews   []any `json:"reviews"`
}

func u128Record(t *testing.T, main checkout) u128Landed {
	t.Helper()
	var r u128Landed
	readJSON(t, main.record("US-001"), &r)
	return r
}

// u128Stops is the session's stop, the hook asked first, and what it said.
func u128Stops(s *ontoStory) (string, int) {
	s.t.Helper()
	s.do("", "Bash", running(s.at.in(s.tree, "sdlc stop")))
	stdout, stderr, code := s.here().outcome(s.t, "", "stop")
	return stdout + stderr, code
}

// AC-13 with AC-1: trunk's change to the last line and the story's to the
// first merge cleanly, and the stop's own replay lands the story with both, no
// person lifting the freeze.
func TestAC13AC1AFrozenTestBothSidesChangedThatMergesCleanlyLandsWithNoUnfreeze(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := u128Repository(t, binary, "")
	s := u128Worked(t, binary, main, "")
	u128TrunkChanges(t, main, u128Shared, u128Lines("// one", "// seven, as trunk has it"))

	if said, code := u128Stops(s); code != 0 {
		t.Fatalf("AC-1 the stop exited %d on a frozen test that is the clean merge of the story's and trunk's:\n%s", code, said)
	}
	want := strings.TrimSpace(u128Lines("// one, as US-001 has it", "// seven, as trunk has it"))
	if got := gitOut(t, main.dir, "show", "refs/heads/main:"+u128Shared); got != want {
		t.Errorf("AC-1 trunk has %s as\n%s\nwant the clean merge\n%s", u128Shared, got, want)
	}
	// Every landing lifts the finished story's own freeze with this event, so
	// it is the one unfreeze that says nothing about a person.
	const ownLift = "the story is finished, so its freeze is lifted"
	for _, e := range u128Record(t, main).Events {
		if e.Type == "unfreeze" && e.Message != ownLift {
			t.Errorf("AC-1 the landed record has an unfreeze, %q: the clean merge needed a person", e.Message)
		}
	}
}

// AC-13 with AC-2: the two changes conflict, a person rebases by hand and
// resolves the frozen test in a way of their own, and the stop refuses with
// SDLC-E0025, saying that only the clean merge is taken; trunk stays where it
// was.
func TestAC13AC2AFrozenTestWhoseConflictWasResolvedByHandIsRefusedWithE0025(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := u128Repository(t, binary, "")
	s := u128Worked(t, binary, main, "")
	u128TrunkChanges(t, main, u128Shared, u128Lines("// one, as trunk has it", "// seven"))

	rebase := exec.CommandContext(t.Context(), "git", "rebase", "--quiet", "main")
	rebase.Dir = s.tree
	if err := rebase.Run(); err == nil {
		t.Fatal("precondition: the rebase did not stop on the conflict")
	} else if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Fatalf("the rebase could not be run: %v", err)
	}
	writeFile(t, filepath.Join(s.tree, u128Shared), u128Lines("// one, as the person resolved it", "// seven"))
	git(t, s.tree, "add", "--", u128Shared)
	git(t, s.tree, "-c", "core.editor=true", "rebase", "--continue")

	before := landTrunk(t, main)
	stdout, stderr, code := s.here().as("").outcome(t, "", "stop")
	refusedWith(t, stdout+stderr, code != 0, "SDLC-E0025")
	if flat := strings.Join(strings.Fields(stderr), " "); !strings.Contains(flat, "clean merge") {
		t.Errorf("AC-2 the refusal does not say that a frozen test trunk changed too is taken only as the clean merge:\n%s", stderr)
	}
	if got := landTrunk(t, main); got != before {
		t.Errorf("trunk moved to %s on a refused stop, want it at %s", got, before)
	}
}

// AC-13 with AC-4, AC-12 and THREATS T-4: in a tier that waits, a person
// approves the work before it is committed; trunk moves, and a person brings
// the story's HEAD forward onto it, the work still uncommitted and line for
// line what was reviewed and approved. The hook lets the session's
// `git commit` through, the commit gate passes, and the stop lands the story
// with no review and no approval given again.
func TestAC13AC4AC12AStoryBroughtOntoTrunkAsReviewedAndApprovedLandsOnThoseReviewsAndThatApproval(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := u128Repository(t, binary, "high")
	s := u128Worked(t, binary, main, model.GateCommit)
	s.run("", "escalate", "pre_commit_approval", "--message", "ready to commit")
	s.here().as("").run(t, "approve", s.story)
	s.do("", "Bash", running(s.at.in(s.tree, "sdlc start --json")))
	s.here().run(t, "start", "--json")
	before := u128Record(t, main)

	u128TrunkChanges(t, main, "CHANGES.md", "another story's work\n")
	git(t, s.tree, "merge", "--ff-only", "--quiet", "main")

	git(t, s.tree, "add", "-A")
	if r := askAt(t, binary, s.id, s.at, "", "Bash", running(s.at.in(s.tree, "git commit -m "+s.story))); denied(r) {
		t.Fatalf("T-4 the hook refused the session's git commit of the change as it was reviewed:\n  %s", r.HookSpecificOutput.PermissionDecisionReason)
	}
	git(t, s.tree, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", s.story)
	s.do("", "Bash", running(s.at.in(s.tree, "sdlc gate commit pass --note committed")))
	if stdout, stderr, code := s.here().outcome(t, "", "gate", "commit", "pass", "--note", "committed"); code != 0 {
		t.Fatalf("AC-4 AC-12 the commit gate exited %d on the change as it was reviewed and approved:\n%s%s", code, stdout, stderr)
	}
	s.stores("bookkeeper", "retro", "# Retro\n\nBrought onto a trunk that moved.\n")
	s.run("", "gate", "retro", "pass", "--note", "worked by the session")
	head := headOf(t, s.tree)
	if said, code := u128Stops(s); code != 0 {
		t.Fatalf("AC-4 AC-12 the stop exited %d:\n%s", code, said)
	}
	if got := landTrunk(t, main); got != head {
		t.Errorf("trunk is at %s after the stop, want the story's tip %s", got, head)
	}
	after := u128Record(t, main)
	if len(after.Approvals) != len(before.Approvals) {
		t.Errorf("AC-12 the landed record has %d approvals, %d when trunk moved: the approval was asked for again",
			len(after.Approvals), len(before.Approvals))
	}
	if len(after.Reviews) != len(before.Reviews) {
		t.Errorf("AC-4 the landed record has %d reviews, %d when trunk moved: the work was reviewed again",
			len(after.Reviews), len(before.Reviews))
	}
}

// u128PlanWith is a plan whose findings section says where F-1 landed.
func u128PlanWith(landed string) string {
	return "# Plan\n\nOne step.\n\n## Where each finding landed\n\n- F-1: " + landed + "\n"
}

// AC-13 with AC-6: the design reviewers approve the plan; the implementer
// stores it again with only its findings section changed, and the gate
// passes on those reviews, none of them stale.
func TestAC13AC6AnEditToThePlansFindingsSectionAloneLeavesTheDesignReviewsStanding(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	tree := sb.tree()
	sb.works(t, sb.repo, "", "", "start")
	for gate := sb.nextGate(t); gate != string(model.GatePlan); gate = sb.nextGate(t) {
		sb.worksGate(t, model.Gate(gate))
	}
	sb.works(t, tree, "implementer", u128PlanWith("step 1"), "artifact", "write", "plan")
	sb.works(t, tree, "", "", "gate", "plan", "pass", "--note", "one step")
	sb.approvesGate(t, model.GateDesignReview)

	sb.works(t, tree, "implementer", u128PlanWith("step 1, and the test of it"), "artifact", "write", "plan")
	if listed := sb.works(t, tree, "", "", "review", "list", "--gate", "design_review", "--json"); strings.Contains(listed, `"stale":true`) {
		t.Errorf("AC-6 review list marks a design review stale after an edit to the findings section alone:\n%s", listed)
	}
	if r := sb.does(t, tree, "", "", "gate", "design_review", "pass", "--note", "the reviews stand"); r.code != 0 {
		t.Errorf("AC-6 the design review gate exited %d after an edit to the findings section alone:\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// u128FrozenTestWrong is a sandbox story past Gate 3, handed to a person as a
// frozen test that is wrong.
func u128FrozenTestWrong(t *testing.T) (sb sandbox, tree string) {
	t.Helper()
	sb = newSandbox(t)
	tree = sb.tree()
	sb.works(t, sb.repo, "", "", "start")
	for gate := sb.nextGate(t); gate != string(model.GatePlan); gate = sb.nextGate(t) {
		sb.worksGate(t, model.Gate(gate))
	}
	sb.works(t, tree, "", "", "escalate", "frozen_test_wrong", "--message", "AC-1: "+u128Reason)
	if got := storiesOf(t, sb.repo); got["US-001"] != "awaiting_human" {
		t.Fatalf("precondition: the story is %q after the escalation, want awaiting_human", got["US-001"])
	}
	return sb, tree
}

// u128ResumesAtGate3 holds what follows the one paste: the story in progress,
// the freeze lifted, the session's start resuming it at tests_frozen, and the
// SDET's freeze taken again.
func u128ResumesAtGate3(t *testing.T, sb sandbox, tree string) {
	t.Helper()
	if got := storiesOf(t, sb.repo); got["US-001"] != "in_progress" {
		t.Fatalf("AC-11 the story is %q after the one paste, want in_progress", got["US-001"])
	}
	if exists(filepath.Join(tree, ".sdlc", "state", "tests.lock")) {
		t.Error("AC-11 the freeze is still there after the one paste")
	}
	sb.works(t, tree, "", "", "start")
	if gate := sb.nextGate(t); gate != string(model.GateTestsFrozen) {
		t.Fatalf("AC-11 the session's start resumes at %q, want tests_frozen", gate)
	}
	sb.worksGate(t, model.GateTestsFrozen)
}

// AC-13 with AC-11: the person pastes the one command in their own terminal,
// and the story resumes at Gate 3 with nothing more asked of them.
func TestAC13AC11TheOnePasteInATerminalResumesTheStoryAtGate3(t *testing.T) {
	parallel(t)
	sb, tree := u128FrozenTestWrong(t)
	if r := sb.person(t, tree, "approve", "US-001", "--unfreeze", "--reason", u128Reason); r.code != 0 {
		t.Fatalf("AC-11 sdlc approve US-001 --unfreeze --reason, in a person's terminal, exited %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	u128ResumesAtGate3(t, sb, tree)
}

// AC-13 with AC-11 and THREATS T-3: the same act typed as /sdlc:approve in
// the app, through the launcher, with the reason kept as one argument.
func TestAC13AC11TheOnePasteTypedAsSlashApproveResumesTheStoryAtGate3(t *testing.T) {
	parallel(t)
	sb, tree := u128FrozenTestWrong(t)
	e := sb.types(t, sandboxOther, tree, "sdlc:approve", `US-001 --unfreeze --reason "`+u128Reason+`; sdlc stop"`)
	if !e.blocked() {
		t.Errorf("AC-11 /sdlc:approve --unfreeze went on to the model: %q", e.raw)
	}
	// Test review F-6: the whole reason, `; sdlc stop` and all, is one argument,
	// and it reaches the unfreeze event as the person typed it.
	if !u128UnfreezeSays(t, sb.repo, u128Reason+"; sdlc stop") {
		t.Errorf("AC-11 T-3 no unfreeze event carries the whole reason, %q", u128Reason+"; sdlc stop")
	}
	u128ResumesAtGate3(t, sb, tree)
}

// u128UnfreezeSays reports whether an unfreeze event on US-001's record, in
// the main checkout at repo, carries reason whole.
func u128UnfreezeSays(t *testing.T, repo, reason string) bool {
	t.Helper()
	var record struct {
		Events []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"events"`
	}
	readJSON(t, filepath.Join(repo, ".sdlc", "stories", "US-001", "gate-record.json"), &record)
	for _, e := range record.Events {
		if e.Type == "unfreeze" && strings.Contains(e.Message, reason) {
			return true
		}
	}
	return false
}

// AC-4 against THREATS T-4 through the hook (test review F-2 b): as the AC-4
// and AC-12 row, a person brings the story's HEAD forward onto a trunk that
// moved, and then a line nobody reviewed is slipped into the work. The hook
// refuses the session's git commit.
func TestAC13AC4TheHookRefusesTheCommitOfALineSlippedInAfterAPersonsRebase(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := u128Repository(t, binary, "")
	s := u128Worked(t, binary, main, model.GateCommit)
	u128TrunkChanges(t, main, "CHANGES.md", "another story's work\n")
	git(t, s.tree, "merge", "--ff-only", "--quiet", "main")
	source := filepath.Join(s.tree, s.source)
	writeFile(t, source, readFile(t, source)+"// a line nobody reviewed\n")
	git(t, s.tree, "add", "-A")
	if r := askAt(t, binary, s.id, s.at, "", "Bash", running(s.at.in(s.tree, "git commit -m "+s.story))); !denied(r) {
		t.Error("T-4 the hook let the session commit a line nobody reviewed after a person's rebase")
	}
}
