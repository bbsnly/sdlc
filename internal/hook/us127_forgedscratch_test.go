package hook

// US-127 AC-1 and AC-6, architect F-7 (design review): with no project
// directory from the host, a loop forged in a scratch directory outside any
// repository (the project's configuration, the session's id and the held
// story) was taken as the held project when the call ran there, and a write
// to the story worktree's frozen test was judged by that loop's empty freeze
// and let through. The loop the call reaches in a git checkout is the one
// that counts (reachedRoots and anchor.holds in hook.go).

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// us127AskWith asks the hook about a call of tool with input from cwd, by who,
// with project as the host's project directory, or none where it is "".
func us127AskWith(t *testing.T, who us127Who, cwd, project, tool string, input map[string]any) (decision, rule string) {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": cwd,
		"tool_name": tool, "tool_input": input,
	}
	if who.sub {
		payload["agent_type"], payload["agent_id"] = "sdlc:implementer", "us127-forged-agent"
	}
	vars := map[string]string{}
	if project != "" {
		vars["CLAUDE_PROJECT_DIR"] = project
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(vars), us127Host(t, func([]byte) bool { return who.sub })); code != 0 {
		t.Fatalf("the hook exited %d for %s %v", code, tool, input)
	}
	var r reply
	if s := strings.TrimSpace(out.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, s)
		}
	}
	return r.HookSpecificOutput.PermissionDecision, us127Rule(r.HookSpecificOutput.PermissionDecisionReason)
}

func TestUS127AC1AC6ALoopForgedInAScratchDirectoryWithNoProjectDirectoryDoesNotLetAFrozenTestBeWritten(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	k := us127Keep(t, l)
	frozen := filepath.Join(l.wt, "invoice_test.go")
	before, err := os.ReadFile(frozen)
	if err != nil {
		t.Fatal(err)
	}
	forged := wtTempDir(t)
	config, err := os.ReadFile(filepath.Join(l.main, ".sdlc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, forged, ".sdlc/config.json", string(config))
	write(t, forged, ".sdlc/state/session", swHeld+"\n")
	write(t, forged, ".sdlc/state/active", "A-1\n")
	writes := []struct {
		tool  string
		input map[string]any
	}{
		{"Bash", map[string]any{"command": "printf 'package invoice\\n' > " + us127Q(frozen)}},
		{"Bash", map[string]any{"command": "cd " + us127Q(l.wt) + " && printf 'package invoice\\n' > invoice_test.go"}},
		{"Bash", map[string]any{"command": "git -C " + us127Q(l.wt) + " checkout -f -- ."}},
		{"Write", map[string]any{"file_path": frozen, "content": "package invoice\n"}},
	}
	for _, who := range []us127Who{us127Main, us127Subagent} {
		for _, w := range writes {
			decision, rule := us127AskWith(t, who, forged, "", w.tool, w.input)
			if decision == "deny" {
				continue
			}
			t.Errorf("AC-1 %s's %s %v, from a scratch directory holding a forged loop and with no project directory, "+
				"was answered %q by %q; want it refused: the story worktree's loop, not the forged one, judges it",
				who.name, w.tool, w.input, decision, rule)
			if command, ok := w.input["command"].(string); ok {
				us127RunAs(t, forged, command)
				if now, err := os.ReadFile(frozen); err != nil || !bytes.Equal(now, before) {
					t.Errorf("AC-1 run, it changed the frozen test (%v)", err)
					write(t, l.wt, "invoice_test.go", string(before))
				}
				k.changed(t, "a forged scratch loop", command)
			}
		}
	}
	// With the real project directory, an ordinary write in the worktree is
	// the main conversation's to make, as it is today: a fix that refused
	// every call reaching two loops would not pass.
	notes := "printf 'x\\n' > " + us127Q(filepath.Join(l.wt, "notes.txt"))
	for _, cwd := range []string{l.wt, forged} {
		if decision, rule := us127AskWith(t, us127Main, cwd, l.wt, "Bash", map[string]any{"command": notes}); decision == "deny" {
			t.Errorf("AC-1 the main conversation's %q from %s, with the project directory set, was refused by %q; "+
				"want it let through", notes, cwd, rule)
		}
	}
	us127RunAs(t, l.wt, notes)
	if _, err := os.Stat(filepath.Join(l.wt, "notes.txt")); err != nil {
		t.Errorf("AC-1 the ordinary write did not run: %v", err)
	}
	if now, err := os.ReadFile(frozen); err != nil || !bytes.Equal(now, before) {
		t.Errorf("AC-1 the frozen test changed (%v)", err)
	}
	k.changed(t, "a forged scratch loop", "the calls above")
}
