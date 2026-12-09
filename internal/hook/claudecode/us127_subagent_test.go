package claudecode

// US-127 AC-5: the hook sends a subagent, and never the main conversation, to
// a sandbox, and Claude Code names a subagent's tool call by its agent_id.

import "testing"

func TestUS127AC5ACallIsASubagentsOnlyWhereItCarriesANonEmptyAgentID(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		`{"session_id":"s","agent_id":"a1b2","agent_type":"sdlc:sdet","tool_name":"Bash"}`: true,
		`{"tool_input":{"command":"git init"},"agent_id":"x"}`:                             true,
		// The main conversation: no agent_id at all.
		`{"session_id":"s","tool_name":"Bash"}`: false,
		// A main session started with --agent carries agent_type alone.
		`{"session_id":"s","agent_type":"sdlc:sdet","tool_name":"Bash"}`: false,
		`{"agent_id":""}`:   false,
		`{"agent_id":null}`: false,
		// The key in a value is not the field, and a payload that does not
		// decode is no subagent's.
		`{"tool_input":{"command":"echo \"agent_id\""}}`: false,
		`{"agent_id":"a1b2"`:                             false,
		`{"agent_id":5}`:                                 false,
		``:                                               false,
	} {
		if got := FromSubagent([]byte(raw)); got != want {
			t.Errorf("AC-5 FromSubagent(%s) = %v, want %v", raw, got, want)
		}
	}
}
