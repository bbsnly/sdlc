package hook

// US-132 AC-4 and decision D-2, through the hook: the agent comes from the
// host's agent_type, so the implementer is refused `sdlc refreeze` under its
// own rule and the SDET is not, and only the SDET edits a frozen test file
// and writes a new one under the freeze.

import (
	"strings"
	"testing"
)

const u132Refreeze = `sdlc refreeze A-1 --reason "the test asserted the old message"`

func TestAC4TheHookRefusesRefreezeToTheImplementerAlone(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	freeze(t, root, "A-1", "internal/invoice_test.go", "package internal\n")
	r := call(t, command(root, "sdlc-implementer", u132Refreeze), noEnv)
	if !denied(r) || !strings.Contains(reasonOf(r), "[implementer-does-not-refreeze]") {
		t.Errorf("AC-4 the implementer's refreeze: %q; want implementer-does-not-refreeze", reasonOf(r))
	}
	for _, agent := range []string{"sdlc-sdet", "sdlc:sdet", "", "sdlc-test-reviewer"} {
		if r := call(t, command(root, agent, u132Refreeze), noEnv); denied(r) {
			t.Errorf("AC-4 agent %q is refused refreeze: %q", agent, reasonOf(r))
		}
	}
}

func TestAC4TheHookLetsOnlyTheSDETWriteAFrozenOrANewTestFile(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	freeze(t, root, "A-1", "internal/invoice_test.go", "package internal\n")
	for _, tc := range []struct{ tool, path string }{
		{"Edit", "internal/invoice_test.go"},
		{"Write", "internal/refund_test.go"},
	} {
		if r := call(t, event(root, tc.tool, "sdlc-sdet", tc.path), noEnv); denied(r) {
			t.Errorf("AC-4 the SDET's %s of %s is refused: %q", tc.tool, tc.path, reasonOf(r))
		}
		for _, agent := range []string{"sdlc-implementer", "", "sdlc-test-reviewer"} {
			if r := call(t, event(root, tc.tool, agent, tc.path), noEnv); !denied(r) {
				t.Errorf("AC-4 agent %q may %s %s under the freeze", agent, tc.tool, tc.path)
			}
		}
	}
	if r := call(t, command(root, "sdlc-sdet", "printf 'package internal\\n' > internal/invoice_test.go"), noEnv); denied(r) {
		t.Errorf("AC-4 the SDET's shell write of a frozen test is refused: %q", reasonOf(r))
	}
	if r := call(t, command(root, "sdlc-implementer", "printf 'package internal\\n' > internal/invoice_test.go"), noEnv); !denied(r) {
		t.Error("AC-4 the implementer may write a frozen test through the shell")
	}
}
