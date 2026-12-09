package main

// US-127 AC-5 where it is wired: the binary's own entry point, run, with the
// host profile cmd/sdlc builds. Claude Code names a subagent's tool call by
// agent_id; agent_type alone is also what a main session started with --agent
// carries, so it does not make a call a subagent's (D-9, THREATS E-3). A
// subagent's `git init` or `git clone` is refused with SDLC-E0101 and sent to
// `sdlc sandbox --agent <its name>`; the main conversation's is not.

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// us127Call is one Bash call of the session working A-1 in root, with the
// extra payload fields given, through run; its decision and reason.
func us127Call(t *testing.T, root, command string, extra map[string]any) (decision, reason string) {
	t.Helper()
	fields := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": goldenSession, "cwd": root,
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	maps.Copy(fields, extra)
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		if k == "CLAUDE_PROJECT_DIR" {
			return root
		}
		return ""
	}
	if code := run([]string{"hook", "PreToolUse"}, strings.NewReader(goldenPayload(t, fields)), &out, &errOut, getenv); code != 0 {
		t.Fatalf("the hook exited %d for %s: %s", code, command, errOut.String())
	}
	var r struct {
		HookSpecificOutput struct {
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
	}
	return r.HookSpecificOutput.PermissionDecision, r.HookSpecificOutput.PermissionDecisionReason
}

func TestUS127AC5TheBinaryRefusesASubagentsGitInitAndCloneAndNotTheMainConversations(t *testing.T) {
	t.Parallel()
	root := goldenProject(t)
	subagent := map[string]any{"agent_type": "sdlc:researcher", "agent_id": "a5f2c1e9b0d34c7a"}
	for _, command := range []string{"git init proto", "git clone " + root + " proto"} {
		decision, reason := us127Call(t, root, command, subagent)
		if decision != "deny" || !strings.Contains(reason, "SDLC-E0101") || !strings.Contains(reason, "sdlc sandbox --agent researcher") {
			t.Errorf("AC-5 a subagent's %q gave %q %q, want a refusal with SDLC-E0101 naming `sdlc sandbox --agent researcher`",
				command, decision, reason)
		}
	}
	for name, extra := range map[string]map[string]any{
		"AC-5 the main conversation":                     nil,
		"AC-5 a main session started with --agent (E-3)": {"agent_type": "sdlc:researcher"},
	} {
		for _, command := range []string{"git init proto", "git clone " + root + " proto"} {
			if decision, reason := us127Call(t, root, command, extra); decision == "deny" {
				t.Errorf("%s was refused %q: %s", name, command, reason)
			}
		}
	}
	// A subagent's git that makes no repository, and its test run, go through.
	for _, command := range []string{"git status", "go test ./..."} {
		if decision, reason := us127Call(t, root, command, subagent); strings.Contains(reason, "SDLC-E0101") {
			t.Errorf("AC-5 a subagent's %q was refused with SDLC-E0101 (%s): %s", command, decision, reason)
		}
	}
}
