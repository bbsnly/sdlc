package hook

// US-127 AC-1 and AC-6: the sandbox is where an agent works, so the git work
// any clone takes is allowed there: branches, checkouts, resets, stashes and
// commits. A person asked for this row while the freeze was lifted: the fixes
// for the escapes (the round 6 rows) refused a checkout, a reset and a stash
// in a clean own sandbox as well, for the .sdlc the tree holds or for the
// .git the sandbox keeps, though none of them writes anywhere but the
// sandbox. The escape rows run whatever is let through and check the frozen
// test, so a fix has to tell the two apart by where git's work tree is, not
// by refusing git in the sandbox.

import (
	"testing"
)

func TestUS127AC1AC6ASubagentsOrdinaryGitWorkInItsOwnSandboxIsAllowed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, work := range []string{
		"checkout -b spike",
		"checkout -- invoice.go",
		"switch -c other",
		"switch main",
		"branch spike2",
		"branch -D spike2",
		"restore invoice.go",
		"restore --staged invoice.go",
		"reset --hard",
		"reset --hard HEAD~0",
		"stash",
		"stash pop",
		"add -A",
		"add invoice.go",
		"commit -m prototype",
		"commit -am prototype",
		"diff",
		"diff HEAD",
		"log --oneline -5",
		"status",
	} {
		for _, command := range []string{
			"git -C '" + own + "' " + work,
			"cd '" + own + "' && git " + work,
		} {
			if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision == "deny" {
				t.Errorf("AC-1 a subagent of the session holding A-1 was refused %q in A-1's own sandbox: %s", command, reason)
			}
		}
	}
}
