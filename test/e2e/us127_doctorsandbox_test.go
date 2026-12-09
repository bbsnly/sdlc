package e2e

// US-127 AC-1, code review (human-advocate F-1): `sdlc doctor` found its
// project for itself, so run in a sandbox it judged the sandbox's copy of the
// loop and told the agent to run sdlc init. Inside a sandbox it is refused, as
// every command that reads the loop's state is, and names the checkout that
// holds the story.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestUS127AC1DoctorInsideASandboxIsRefusedAndNamesTheCheckoutHoldingTheStory(t *testing.T) {
	parallel(t)
	binary := build(t)
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1})
	w := startIn(t, main, main.as(sessionFirst))
	in := w.checkout
	in.dir = abSandbox(t, w.checkout, "--agent", "sdet")
	holder := []string{w.dir}
	if resolved, err := filepath.EvalSymlinks(w.dir); err == nil {
		holder = append(holder, resolved, filepath.ToSlash(resolved))
	}
	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}} {
		stdout, stderr, code := in.outcome(t, "", args...)
		said := stdout + stderr
		names := false
		for _, h := range holder {
			names = names || strings.Contains(said, h)
		}
		if code != 1 || !strings.Contains(said, "SDLC-E0050") || !names {
			t.Errorf("AC-1 sdlc %s inside a sandbox exited %d and said:\n%s\nwant exit 1, SDLC-E0050 and the checkout "+
				"holding the story, %s", strings.Join(args, " "), code, said, w.dir)
		}
	}
}
