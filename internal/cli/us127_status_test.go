package cli

// US-127 AC-2 and THREATS E-1, from verifier F-5 at Gate 6: a sandbox holds a
// copy of the project, its .sdlc included, and `sdlc status` run there read
// that copy: it said no iteration was running, and named the held story as
// next up. An agent working in its sandbox may act on that, or hand back
// blocked. The behaviour this row holds: status in a sandbox, in prose and in
// JSON, does not say that no iteration is running; it says the directory is
// a sandbox of the story, names the story, and names the checkout that holds
// it, where status is to be run from. Whether it says so as a refusal or as a
// report is the implementer's to choose.

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUS127AC2StatusInASandboxSaysItIsASandboxOfTheHeldStoryAndNamesTheCheckoutToRunItFrom(t *testing.T) {
	t.Parallel()
	_, wt, _ := us127Held(t)
	sandbox := us127Sandbox(t, wt, us127Session, "--agent", "sdet")
	names := []string{wt}
	if resolved, err := filepath.EvalSymlinks(wt); err == nil {
		names = append(names, resolved)
	}
	for _, args := range [][]string{{"status"}, {"status", "--json"}} {
		r := wtRun(t, sandbox, us127Session, "", args...)
		said := r.stdout + r.stderr
		for _, wrong := range []string{"No iteration running", "no iteration is running", "next up", `"active":null`, `"active": null`} {
			if strings.Contains(said, wrong) {
				t.Errorf("AC-2 sdlc %s in the sdet's sandbox of the held US-001 says %q:\n%s", strings.Join(args, " "), wrong, said)
			}
		}
		// The words have to be the command's own, not the paths it prints:
		// the sandbox's path holds "sandboxes" and "US-001", and the
		// worktree's holds "US-001".
		words := said
		for _, p := range append(slices.Clone(names), sandbox, filepath.ToSlash(sandbox)) {
			words = strings.ReplaceAll(words, p, "<path>")
		}
		if resolved, err := filepath.EvalSymlinks(sandbox); err == nil {
			words = strings.ReplaceAll(words, resolved, "<path>")
		}
		if !strings.Contains(words, "sandbox") || !strings.Contains(words, "US-001") ||
			!slices.ContainsFunc(names, func(n string) bool { return strings.Contains(said, n) }) {
			t.Errorf("AC-2 sdlc %s in the sdet's sandbox does not say it is a sandbox of US-001 and name %s, "+
				"the checkout to run it from:\n%s", strings.Join(args, " "), wt, said)
		}
		if len(args) == 2 && r.code == 0 && !json.Valid([]byte(r.stdout)) {
			t.Errorf("AC-2 sdlc status --json in a sandbox exited 0 with stdout that is not JSON:\n%s", r.stdout)
		}
	}
}
