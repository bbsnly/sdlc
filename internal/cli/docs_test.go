package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// Every reviewer the loop waits for has to be an agent that exists, or the gate
// waits forever.
func TestEveryReviewerHasAnAgent(t *testing.T) {
	t.Parallel()
	for _, r := range model.Reviewers {
		if _, err := os.Stat(filepath.Join("..", "..", "plugin", "agents", r.Role+".md")); err != nil {
			t.Errorf("%s reviews %s, but there is no sdlc:%s agent", r.Role, r.Gate, r.Role)
		}
	}
}

// Every agent named as a role in the registry or in the artifact table has to
// exist too, for the same reason.
func TestEveryRoleThatOwnsWorkHasAnAgent(t *testing.T) {
	t.Parallel()
	for _, a := range model.Artifacts {
		if _, err := os.Stat(filepath.Join("..", "..", "plugin", "agents", a.Role+".md")); err != nil {
			t.Errorf("%s is produced by %s, but there is no sdlc:%s agent", a.File, a.Role, a.Role)
		}
	}
}

// Every agent was told to read .sdlc/stories/<ID>/story.json, and nothing ever
// wrote one: the story is in the backlog. An agent sent to a file that is not
// there guesses at the acceptance criteria instead.
func TestThePluginNamesOnlyStoryFilesTheLoopKeeps(t *testing.T) {
	t.Parallel()
	kept := map[string]bool{model.RecordFile: true, "reviews": true}
	for _, a := range model.Artifacts {
		kept[a.File] = true
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "plugin", "agents", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	skills, err := filepath.Glob(filepath.Join("..", "..", "plugin", "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	inStory := regexp.MustCompile("stories/<ID>/([A-Za-z0-9_.-]+)")
	for _, f := range append(files, skills...) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "story.json") {
			t.Errorf("%s sends an agent to story.json, which the loop never writes", filepath.Base(f))
		}
		for _, m := range inStory.FindAllStringSubmatch(string(raw), -1) {
			if !kept[m[1]] {
				t.Errorf("%s names stories/<ID>/%s, which the loop does not keep", filepath.Base(f), m[1])
			}
		}
	}
}

// ------------------------------------------------------------------ US-036

// TestAC1AndAC4TroubleshootingNamesExactlyTheGatesThatRecheckTheFreeze drives
// a real story through every gate, breaking the frozen test immediately
// before each one is recorded and restoring it before the loop moves on, so
// the set of gate record keys that actually refuse a changed frozen test with
// SDLC-E0025 is measured from the running loop (requireEvidence's switch in
// loop.go) rather than copied from the acceptance criterion.
func TestAC1AndAC4TroubleshootingNamesExactlyTheGatesThatRecheckTheFreeze(t *testing.T) {
	t.Parallel()
	root := gitProjectInitialised(t)
	mustRun(t, "start")

	const testFile = "internal/invoice_test.go"
	lock := filepath.Join(root, ".sdlc", "state", "tests.lock")
	var measured []string
	for _, gate := range model.Gates {
		satisfy(t, root, gate)

		// Nothing is frozen yet for dor and analysis: there is nothing to
		// break, so there is nothing to measure at this gate.
		if _, err := os.Stat(lock); err == nil {
			good, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(testFile)))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, root, testFile, "package internal\n\n// corrupted to measure "+string(gate)+"\n")
			r := run(t, "gate", string(gate), "pass", "--note", "measuring AC-1")
			if r.code != 0 && strings.Contains(r.stderr, "SDLC-E0025") {
				measured = append(measured, string(gate))
			}
			writeFile(t, root, testFile, string(good))
		}
		mustRun(t, "gate", string(gate), "pass", "--note", "reached by the test")
	}

	want := []string{
		string(model.GateTestsFrozen), string(model.GatePlan),
		string(model.GateImplementation), string(model.GateVerification), string(model.GateCommit),
	}
	if !slices.Equal(measured, want) {
		t.Fatalf("gates that refuse a changed frozen test with SDLC-E0025 = %v, want %v", measured, want)
	}
}
