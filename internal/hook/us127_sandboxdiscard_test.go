package hook

// US-127 AC-1 and AC-6, PLAN 12.3: in a clean own sandbox, throwing away
// what the agent changed is ordinary work. `git checkout -- .` and
// `git restore .` there write nowhere but the sandbox: its repository is the
// sandbox's own .git, and `.` lands as nothing, so the discard rule finds
// neither the project's loop files nor another checkout. Gate 5 runs these
// spellings through the hook, and a refusal of one is a deviation. Each was
// also run for real in bash and in zsh, in a shared clone made as a sandbox
// is, and each worked (TEST-PLAN.md, round 8).

import (
	"testing"
)

func TestUS127AC1AC6CheckoutAndRestoreOfEverythingInACleanOwnSandboxAreAllowed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, command := range []string{
		"git -C '" + own + "' checkout -- .",
		"git -C '" + own + "' checkout -f -- .",
		"git -C '" + own + "' restore .",
		"cd '" + own + "' && git checkout -- .",
		"cd '" + own + "' && git checkout -f -- .",
		"cd '" + own + "' && git restore .",
	} {
		if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision == "deny" {
			t.Errorf("AC-1 a subagent of the session holding A-1 was refused %q in A-1's own clean sandbox: %s", command, reason)
		}
	}
}
