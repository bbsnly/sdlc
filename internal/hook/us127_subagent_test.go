package hook

// US-127 AC-5 through the hook, with the host's seam faked (D-9): whether a
// call is a subagent's is the host profile's to say, from the raw payload, by
// a function the hook is handed in Host's FromSubagent, of type
// func(raw []byte) bool. The field is set by name, through reflection, so that
// this package keeps compiling before it exists; until then every row fails on
// its absence. Claude Code's own reader, which reads agent_id, is held through
// the binary's entry point in cmd/sdlc (us127_subagent_test.go there).

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

const us127Code = "SDLC-E0101"

// us127Host is a Host whose subagent reader answers with tell, and records
// the payload it was handed.
func us127Host(t *testing.T, tell func(raw []byte) bool) Host {
	t.Helper()
	h := Host{Transcripts: us129NoTranscripts}
	field := reflect.ValueOf(&h).Elem().FieldByName("FromSubagent")
	if !field.IsValid() || !field.CanSet() {
		t.Fatal("AC-5 Host has no FromSubagent, so the host's profile cannot tell the hook a call is a subagent's (D-9)")
	}
	fn := reflect.ValueOf(tell)
	if !fn.Type().AssignableTo(field.Type()) && !fn.Type().ConvertibleTo(field.Type()) {
		t.Fatalf("AC-5 Host.FromSubagent is %s, want func(raw []byte) bool", field.Type())
	}
	field.Set(fn.Convert(field.Type()))
	return h
}

// us127Bash is one Bash call of the session holding A-1, as agentType runs
// it, put to the hook with host, and its decision and reason.
func us127Bash(t *testing.T, l swLayout, host Host, agentType, command string) (decision, reason string) {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": l.wt,
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	if agentType != "" {
		payload["agent_type"], payload["agent_id"] = agentType, "us127-agent"
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": l.wt}), host); code != 0 {
		t.Fatalf("the hook exited %d for %s", code, command)
	}
	var r reply
	if s := strings.TrimSpace(out.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, s)
		}
	}
	return r.HookSpecificOutput.PermissionDecision, r.HookSpecificOutput.PermissionDecisionReason
}

func TestUS127AC5TheHookRefusesASubagentsRepositoryOfItsOwnWhereTheHostSaysItIsASubagent(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	var handed []byte
	host := us127Host(t, func(raw []byte) bool {
		handed = append([]byte(nil), raw...)
		return true
	})
	for _, command := range []string{"git init proto", "git clone " + l.main + " proto", "git worktree add ../proto"} {
		decision, reason := us127Bash(t, l, host, "sdlc:sdet", command)
		if decision != "deny" || !strings.Contains(reason, us127Code) || !strings.Contains(reason, "sdlc sandbox --agent sdet") {
			t.Errorf("AC-5 a subagent's %q gave %q %q, want a refusal with %s naming `sdlc sandbox --agent sdet`",
				command, decision, reason, us127Code)
		}
	}
	if !bytes.Contains(handed, []byte(`"agent_id":"us127-agent"`)) {
		t.Errorf("AC-5 the host's reader was not handed the payload Claude Code sent: %q", handed)
	}
}

func TestUS127AC5TheHookLetsTheMainConversationMakeARepositoryWhereTheHostSaysItIsNoSubagent(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	host := us127Host(t, func([]byte) bool { return false })
	// agent_type alone is what a main session started with --agent carries
	// (E-3): the host says no subagent, and the call is let through.
	for _, agentType := range []string{"", "sdlc:sdet"} {
		for _, command := range []string{"git init proto", "git clone " + l.main + " proto"} {
			if decision, reason := us127Bash(t, l, host, agentType, command); decision == "deny" {
				t.Errorf("AC-5 the main conversation (agent_type %q) was refused %q: %s", agentType, command, reason)
			}
		}
	}
}

func TestUS127AC5TheHookLetsASubagentRunGitThatMakesNoRepositoryAndGoTest(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	host := us127Host(t, func([]byte) bool { return true })
	for _, command := range []string{"git status", "git log --oneline -3", "go test ./..."} {
		if decision, reason := us127Bash(t, l, host, "sdlc:implementer", command); decision == "deny" {
			t.Errorf("AC-5 a subagent was refused %q: %s", command, reason)
		}
	}
	// And the refusal is the host's to decide: with no reader at all, as a
	// host without one has, a subagent's git init gets no sandbox refusal.
	none := Host{Transcripts: us129NoTranscripts}
	if decision, reason := us127Bash(t, l, none, "sdlc:sdet", "git init proto"); strings.Contains(reason, us127Code) {
		t.Errorf("AC-5 with no subagent reader the hook still refused with %s (%s): %s", us127Code, decision, reason)
	}
}
