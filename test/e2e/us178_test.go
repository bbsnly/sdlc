// US-178 AC-9 end to end, through the built binary and the shipped hook: a
// story past Gate 5, its freeze lifted by a person, freezes again over a new
// test file that passes against the code written before it, and says so; a
// story before Gate 5 whose new test file passes is refused with SDLC-E0085,
// on its first freeze and after a person's unfreeze alike. The freeze still
// waits for the test reviewer's review of the tests as they are (AC-4).
//
// The narrow run here judges each file it is handed by what it holds: a test
// that says it needs a file fails until that file is written, as a test
// written before its code does. Helpers carry a u178 prefix.

package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const (
	u178Code    = "SDLC-E0085"
	u178Waits   = "SDLC-E0029"
	u178Passes  = "pass against code written before them"
	u178Reason  = "coverage needs a row the code already passes"
	u178Needing = "package main\n\n// AC-1\n// needs invoice.go\n"
	u178Passing = "package main\n\n// AC-1, a row that holds nothing it needs\n"
	// u178Narrow is commands.test_files: each listed file that names a file it
	// needs fails while that file is not written.
	u178Narrow = `while IFS= read -r f || [ -n "$f" ]; do [ -n "$f" ] || continue; ` +
		`n=$(sed -n 's#^// needs ##p' "$f"); ` +
		`if [ -n "$n" ] && [ ! -f "$n" ]; then echo "$f fails: $n is not written"; exit 1; fi; ` +
		`done < "$SDLC_TEST_FILES"`
)

// u178AtTheTests is a sandbox with u178Narrow as its narrow run, committed on
// trunk as a person's edit is, and its story at Gate 3 in its own worktree.
func u178AtTheTests(t *testing.T) sandbox {
	t.Helper()
	sb := newSandbox(t)
	setConfig(t, sb.repo, "commands", "test_files", u178Narrow)
	sb.mustGit(t, sb.repo, "add", "--all")
	sb.mustGit(t, sb.repo, "commit", "--quiet", "--message", "chore: choose a narrow run")
	sb.works(t, sb.repo, "", "", "start")
	sb.worksGate(t, model.GateDoR)
	sb.worksGate(t, model.GateAnalysis)
	sb.works(t, sb.tree(), "sdet", sandboxTestPlan, "artifact", "write", "test_plan")
	return sb
}

// u178Freezes is the SDET's freeze of the test file at rel holding body, once
// the test reviewer has approved the tests as they are.
func (sb sandbox) u178Freezes(t *testing.T, rel, body string) result {
	t.Helper()
	sb.writesFile(t, "sdet", rel, body)
	sb.approvesGate(t, model.GateTestsFrozen)
	return sb.does(t, sb.tree(), "sdet", "", "freeze")
}

// u178Refused holds that r is a refusal under code that froze nothing.
func (sb sandbox) u178Refused(t *testing.T, r result, code string) {
	t.Helper()
	if r.code == 0 || !strings.Contains(r.stderr, code) || r.stdout != "" {
		t.Errorf("want a refusal under %s with nothing on stdout: exit %d\nstdout %q\nstderr %s", code, r.code, r.stdout, r.stderr)
	}
	if exists(filepath.Join(sb.tree(), ".sdlc", "state", "tests.lock")) {
		t.Error("the refused freeze left a freeze on disk")
	}
}

// u178FirstFreeze is Gate 3 as the runbook works it, over a test that fails
// until invoice.go is written.
func (sb sandbox) u178FirstFreeze(t *testing.T) {
	t.Helper()
	if r := sb.u178Freezes(t, "invoice_test.go", u178Needing); r.code != 0 {
		t.Fatalf("the first freeze over a test that fails was refused: exit %d\n%s", r.code, r.stderr)
	}
	sb.works(t, sb.tree(), "", "", "gate", string(model.GateTestsFrozen), "pass", "--note", "1 criterion, 1 failing test")
}

func TestAC9AStoryPastGate5UnfrozenByAPersonFreezesANewTestThatPasses(t *testing.T) {
	parallel(t)
	sb := u178AtTheTests(t)
	tree := sb.tree()
	sb.u178FirstFreeze(t)
	for gate := sb.nextGate(t); gate != string(model.GateVerification); gate = sb.nextGate(t) {
		if gate == "" {
			t.Fatal("the story ran out of gates before verification")
		}
		sb.worksGate(t, model.Gate(gate))
	}
	if !exists(filepath.Join(tree, "invoice.go")) {
		t.Fatal("the implementation wrote no invoice.go, so the new test would not pass")
	}

	if r := sb.person(t, tree, "unfreeze", "--reason", u178Reason); r.code != 0 {
		t.Fatalf("the person's unfreeze: exit %d\n%s", r.code, r.stderr)
	}
	sb.writesFile(t, "sdet", "refund_test.go", u178Needing)
	t.Run("AC-4 the freeze waits for the test reviewer's review of the tests as they are", func(t *testing.T) {
		sb.u178Refused(t, sb.does(t, tree, "sdet", "", "freeze"), u178Waits)
	})

	r := sb.u178Freezes(t, "refund_test.go", u178Needing)
	if r.code != 0 {
		t.Fatalf("AC-9 the freeze after a person's unfreeze past Gate 5 was refused: exit %d\n%s", r.code, r.stderr)
	}
	var said []string
	for line := range strings.Lines(sb.normalise(r.stdout)) {
		if strings.Contains(line, u178Passes) {
			said = append(said, line)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "refund_test.go") || strings.Contains(said[0], "invoice_test.go") {
		t.Errorf("AC-9 the freeze does not say in one line that refund_test.go alone passes against code written before it:\n%s", r.stdout)
	}
	var lock struct {
		Files map[string]string `json:"files"`
	}
	readJSON(t, filepath.Join(tree, ".sdlc", "state", "tests.lock"), &lock)
	if lock.Files["refund_test.go"] == "" || lock.Files["invoice_test.go"] == "" {
		t.Errorf("AC-9 the freeze does not hold both test files: %v", lock.Files)
	}
	sb.works(t, tree, "", "", "gate", string(model.GateTestsFrozen), "pass", "--note", "a row added after the code")
}

func TestAC9AStoryBeforeGate5WhoseNewTestPassesIsRefused(t *testing.T) {
	parallel(t)
	sb := u178AtTheTests(t)
	tree := sb.tree()
	t.Run("AC-9 on its first freeze", func(t *testing.T) {
		sb.u178Refused(t, sb.u178Freezes(t, "invoice_test.go", u178Passing), u178Code)
	})
	sb.u178FirstFreeze(t)
	sb.worksGate(t, model.GatePlan)
	if gate := sb.nextGate(t); gate != string(model.GateDesignReview) {
		t.Fatalf("the story is at %q, want design_review, before Gate 5", gate)
	}
	if r := sb.person(t, tree, "unfreeze", "--reason", u178Reason); r.code != 0 {
		t.Fatalf("the person's unfreeze: exit %d\n%s", r.code, r.stderr)
	}
	t.Run("AC-9 after a person's unfreeze", func(t *testing.T) {
		sb.u178Refused(t, sb.u178Freezes(t, "refund_test.go", u178Passing), u178Code)
	})
}
