package hook

// US-159 AC-1 and AC-3 at the hook: the project manager runs the two new
// commands that only read, and nothing else under `finding` or `story`
// (THREATS T-1).

import (
	"strings"
	"testing"
)

func TestUS159AC1AC3TheHookLetsTheProjectManagerReadFindingsAndAStory(t *testing.T) {
	t.Parallel()
	root := staffedProject(t)
	for _, agent := range []string{"sdlc:project-manager", "sdlc-project-manager", "project-manager"} {
		for _, cmd := range []string{
			"sdlc finding list --gate code_review --role security",
			"sdlc finding list --gate code_review --role security --json",
			"sdlc story show A-1",
			"sdlc story show A-1 --json",
		} {
			if r := call(t, command(root, agent, cmd), noEnv); denied(r) {
				t.Errorf("AC-1 %s was refused %q: %s", agent, cmd, r.HookSpecificOutput.PermissionDecisionReason)
			}
		}
	}
}

// Each passes before the story, and has to go on being refused.
func TestUS159AC1AC3TheHookRefusesTheProjectManagerTheRestOfFindingAndStory(t *testing.T) {
	t.Parallel()
	root := staffedProject(t)
	for _, cmd := range []string{
		"sdlc finding close code_review security F-1 --fixed",
		"sdlc finding {list,close} code_review security F-1",
		"sdlc finding $v code_review security F-1",
		"sdlc finding cl* code_review security F-1",
		"sdlc story $(echo show) A-1",
		"sdlc finding list --gate dor --role x; sdlc finding close code_review security F-1 --fixed",
		"sdlc --json finding close code_review security F-1 --fixed",
		"sdlc finding --story x close code_review security F-1 --fixed",
		"sdlc finding --reason list close code_review security F-1 --declined",
		"env sdlc finding close code_review security F-1 --fixed",
		"bash -c 'sdlc finding close code_review security F-1 --fixed'",
		"sdlc story add US-009",
		"sdlc finding",
		"sdlc story",
	} {
		r := call(t, command(root, "sdlc:project-manager", cmd), noEnv)
		if !denied(r) {
			t.Errorf("AC-1 the project manager ran %q", cmd)
			continue
		}
		reason := r.HookSpecificOutput.PermissionDecisionReason
		// A word the shell makes at run time is refused to every session.
		if !strings.Contains(reason, "[project-manager-only-staffs]") &&
			!strings.Contains(reason, "[assignment-is-a-human-decision]") {
			t.Errorf("AC-1 %q was refused under another rule: %s", cmd, reason)
		}
	}
}
