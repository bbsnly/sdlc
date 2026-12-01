// US-132 AC-8 end to end, through the built binary and the shipped hook: a
// story frozen with two test functions, at the implementation with its work
// written, has a frozen test corrected by the SDET, which the hook lets
// through (D-2). `sdlc refreeze` is refused, each refusal naming its
// condition by letter under SDLC-E0097, when the criteria changed (a), a
// frozen test function was removed (c), the corrected test passes at the cut
// (b), and the test reviewer has not approved the new hashes (d); the hook
// refuses it to the implementer under implementer-does-not-refreeze; it is
// accepted for a correction that meets AC-2; the next correction past
// freeze.max_corrections is refused (e); and once the story lands on the
// accepted correction, sdlc log lists the refreeze's decision. A refused
// refreeze changes nothing, so the rows run one after another on one story.
//
// Helpers added here carry a u132 prefix.

package e2e

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const (
	u132Code   = "SDLC-E0097"
	u132Reason = "TestAC1RefusesAZeroTotal asserted the wrong message"
	// u132Vacuous marks a corrected test that passes without the behaviour.
	u132Vacuous = "PASSES-AT-THE-CUT"
)

// u132Frozen is the story's test file as the SDET freezes it.
const u132Frozen = "package main\n\nimport \"testing\"\n\n" +
	"func TestAC1RefusesANonPositiveTotal(t *testing.T) { t.Fatal(\"no invoice yet\") }\n\n" +
	"func TestAC1RefusesAZeroTotal(t *testing.T) { t.Fatal(\"SDLC-E0001\") }\n"

var u132Corrected = strings.Replace(u132Frozen, `"SDLC-E0001"`, `"a zero total is not refused yet"`, 1)

// u132Repository is ccRepository with the test reviewer staffed, Go's test
// names to read, and a narrow command that passes where the story's source
// file is, and for a test file holding u132Vacuous, and fails otherwise.
func u132Repository(t *testing.T, binary string) checkout {
	t.Helper()
	main := ccRepository(t, binary, "")
	path := filepath.Join(main.dir, ".sdlc", "config.json")
	var cfg map[string]any
	readJSON(t, path, &cfg)
	team, _ := cfg["team"].(map[string]any)
	agents, _ := team["agents"].(map[string]any)
	if agents == nil {
		t.Fatalf("the fixture's configuration has no team.agents: %v", cfg["team"])
	}
	agents["test-reviewer"] = map[string]any{"enabled": true, "can_block": true, "instances": 1}
	paths, _ := cfg["paths"].(map[string]any)
	tests, _ := paths["tests"].(map[string]any)
	if tests == nil {
		t.Fatalf("the fixture's configuration has no paths.tests: %v", cfg["paths"])
	}
	tests["name_pattern"] = `(?m)^func (Test\w*)\(`
	commands, _ := cfg["commands"].(map[string]any)
	commands["test_files"] = `if grep -q US-001 us001.go 2>/dev/null; then exit 0; fi; ` +
		`if grep -q ` + u132Vacuous + ` $(cat "$SDLC_TEST_FILES") 2>/dev/null; then exit 0; fi; exit 1`
	writeJSON(t, path, cfg)
	commitEverything(t, main.dir, "the test reviewer, test names and the narrow run")
	return main
}

// u132Worked is US-001 at the implementation, its source written, with its
// test file frozen as u132Frozen after the test reviewer's approve.
func u132Worked(t *testing.T, binary string, main checkout) *ontoStory {
	t.Helper()
	s := ontoBegun(t, binary, main, sessionFirst, "US-001")
	for gate := s.nextGate(); gate != "" && model.Gate(gate) != model.GateVerification; gate = s.nextGate() {
		switch model.Gate(gate) {
		case model.GateDoR, model.GateDesignReview:
		case model.GateAnalysis:
			s.stores("researcher", "analysis", "# Analysis\n\nAC-1 is testable.\n")
			s.stores("researcher", "threats", "# Threats\n\nNothing crosses a trust boundary.\n")
		case model.GateTestsFrozen:
			s.writes("sdet", s.test, u132Frozen)
			s.stores("sdet", "test_plan", "# Test plan\n\nAC-1 -> TestAC1RefusesAZeroTotal\n")
			u132Approves(s)
			s.run("sdet", "freeze")
		case model.GatePlan:
			s.stores("implementer", "plan", "# Plan\n\nOne step.\n")
		case model.GateImplementation:
			s.writes("implementer", s.source, "package main\n\n// US-001\n")
			return s
		case model.GateVerification, model.GateVerifierReview, model.GateCodeReview, model.GateCommit, model.GateRetro:
			t.Fatalf("the walk passed the implementation, at %s", gate)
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
	t.Fatal("the walk did not reach the implementation")
	return nil
}

// u132Approves is the test reviewer's approve of tests_frozen as the tests are.
func u132Approves(s *ontoStory) {
	s.t.Helper()
	s.do("test-reviewer", "Bash", running(s.at.in(s.tree, "sdlc review add tests_frozen test-reviewer approve")))
	s.here().runWith(s.t, "# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "approve")
}

// u132Refreeze is the main conversation's refreeze, the hook asked first.
func u132Refreeze(s *ontoStory) (out string, code int) {
	s.t.Helper()
	s.do("", "Bash", running(s.at.in(s.tree, `sdlc refreeze US-001 --reason "`+u132Reason+`"`)))
	stdout, stderr, code := s.here().outcome(s.t, "", "refreeze", "US-001", "--reason", u132Reason)
	return stdout + stderr, code
}

// u132Refused holds a refreeze to a refusal under SDLC-E0097 that names the
// condition given, and to having changed neither the lock nor the record.
func u132Refused(s *ontoStory, main checkout, what, letter string) {
	s.t.Helper()
	lock := filepath.Join(s.tree, ".sdlc", "state", "tests.lock")
	before, _ := os.ReadFile(lock)
	record, _ := os.ReadFile(main.record("US-001"))
	out, code := u132Refreeze(s)
	if code == 0 || !strings.Contains(out, u132Code) || !strings.Contains(out, "("+letter+")") {
		s.t.Errorf("AC-8 %s: sdlc refreeze gave exit %d, want %s naming (%s):\n%s", what, code, u132Code, letter, out)
	}
	if !strings.Contains(out, "sdlc escalate frozen_test_wrong --message") {
		s.t.Errorf("AC-8 %s: the refusal does not send the story to a person as frozen_test_wrong:\n%s", what, out)
	}
	after, _ := os.ReadFile(lock)
	recordAfter, _ := os.ReadFile(main.record("US-001"))
	if string(after) != string(before) || string(recordAfter) != string(record) {
		s.t.Errorf("AC-8 %s: the refused refreeze changed the freeze or the record", what)
	}
}

func TestAC8RefreezeIsAcceptedForACorrectionThatMeetsAC2AndRefusedWithEachConditionNamed(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	if runtime.GOOS == "windows" {
		t.Skip("the story's narrow command here is a POSIX shell line")
	}
	binary := build(t)
	main := u132Repository(t, binary)
	s := u132Worked(t, binary, main)

	// Run as the implementer: refused by the hook under its own rule.
	r := askAt(t, binary, s.id, s.at, "implementer", "Bash",
		running(s.at.in(s.tree, `sdlc refreeze US-001 --reason "`+u132Reason+`"`)))
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "[implementer-does-not-refreeze]") {
		t.Errorf("AC-8 the hook let the implementer refreeze, or refused it otherwise: %q", r.HookSpecificOutput.PermissionDecisionReason)
	}

	// The criteria changed since the freeze: (a).
	backlog, err := os.ReadFile(main.backlog())
	if err != nil {
		t.Fatal(err)
	}
	treeBacklog := filepath.Join(s.tree, "user_stories.json")
	treeBytes, err := os.ReadFile(treeBacklog)
	if err != nil {
		t.Fatal(err)
	}
	s.writes("sdet", s.test, u132Corrected)
	u132Approves(s)
	for _, path := range []string{main.backlog(), treeBacklog} {
		var doc map[string]any
		readJSON(t, path, &doc)
		stories, _ := doc["stories"].([]any)
		for _, st := range stories {
			if story, ok := st.(map[string]any); ok && story["id"] == "US-001" {
				criteria, _ := story["acceptance_criteria"].([]any)
				if first, ok := criteria[0].(map[string]any); ok {
					text, _ := first["text"].(string)
					first["text"] = text + " (and one more word)"
				}
			}
		}
		writeJSON(t, path, doc)
	}
	u132Refused(s, main, "the criteria changed", "a")
	writeFile(t, main.backlog(), string(backlog))
	writeFile(t, treeBacklog, string(treeBytes))

	// A frozen test function removed: (c).
	removed, _, _ := strings.Cut(u132Corrected, "func TestAC1RefusesAZeroTotal")
	s.writes("sdet", s.test, removed)
	u132Approves(s)
	u132Refused(s, main, "a frozen test function removed", "c")

	// The corrected test passes at the cut: (b).
	s.writes("sdet", s.test, u132Corrected+"\n// "+u132Vacuous+"\n")
	u132Approves(s)
	u132Refused(s, main, "the corrected test passes at the cut", "b")

	// The test reviewer has not approved the new hashes: (d).
	s.writes("sdet", s.test, u132Corrected)
	u132Refused(s, main, "the test reviewer has not approved the new hashes", "d")

	// A correction that meets AC-2 is accepted.
	u132Approves(s)
	if out, code := u132Refreeze(s); code != 0 {
		t.Fatalf("AC-8 sdlc refreeze refused a correction that meets AC-2, exit %d:\n%s", code, out)
	}

	// Past freeze.max_corrections: (e).
	treeConfig := filepath.Join(s.tree, ".sdlc", "config.json")
	configBytes, err := os.ReadFile(treeConfig)
	if err != nil {
		t.Fatal(err)
	}
	setConfig(t, s.tree, "freeze", "max_corrections", 1)
	s.writes("sdet", s.test, strings.Replace(u132Corrected, "not refused yet", "not refused yet, again", 1))
	u132Approves(s)
	u132Refused(s, main, "past freeze.max_corrections", "e")
	// The story does not carry the cap it was tried against to trunk.
	writeFile(t, treeConfig, string(configBytes))

	// The accepted correction is what stands; the story lands on it, and
	// sdlc log, which lists the stories committed to trunk, lists the
	// refreeze's decision.
	s.writes("sdet", s.test, u132Corrected)
	u132Landed(s, main)
	s.do("", "Bash", running("sdlc log"))
	if log := main.run(t, "log"); !strings.Contains(log, u132Reason) {
		t.Errorf("AC-8 sdlc log does not list the accepted correction once the story landed:\n%s", log)
	}
}

// u132Landed takes the story from the gates the refreeze reopened through its
// commit and the stop, on the tests the refreeze froze.
func u132Landed(s *ontoStory, main checkout) {
	s.t.Helper()
	for gate := s.nextGate(); gate != ""; gate = s.nextGate() {
		switch model.Gate(gate) {
		case model.GateTestsFrozen:
			u132Approves(s)
		case model.GateVerification:
			s.stores("verifier", "verification", "# Verification\n\nEvery command green.\n")
		case model.GateCommit:
			git(s.t, s.tree, "add", "-A")
			s.do("", "Bash", running(s.at.in(s.tree, "git commit -m "+s.story)))
			git(s.t, s.tree, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", s.story)
		case model.GateRetro:
			s.stores("bookkeeper", "retro", "# Retro\n\nNo deviations.\n")
		case model.GateDoR, model.GateAnalysis, model.GateDesignReview, model.GatePlan,
			model.GateImplementation, model.GateVerifierReview, model.GateCodeReview:
			// Their documents and work stand from before the refreeze.
		}
		for _, r := range fixtureReviewers(model.Gate(gate)) {
			if r.WhenDoRAdvocate {
				continue
			}
			s.do(r.Role, "Bash", running(s.at.in(s.tree, "sdlc review add "+gate+" "+r.Role+" approve")))
			s.here().runWith(s.t, "# "+r.Role+"\n", "review", "add", gate, r.Role, "approve")
		}
		s.run("", "gate", gate, "pass", "--note", "worked by the session")
	}
	landBookkeeping(s.t, s.treeSession, true)
	s.run("", "stop")
	if got := statuses(s.t, main.backlog())["US-001"]; got != "done" {
		s.t.Fatalf("AC-8 US-001 is %s after the stop, want done", got)
	}
}
