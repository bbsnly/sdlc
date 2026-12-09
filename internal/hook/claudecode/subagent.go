package claudecode

import (
	"bytes"
	"encoding/json"
)

// agentIDKey is the payload's key for the subagent a tool call comes from.
var agentIDKey = []byte(`"agent_id"`)

// FromSubagent reports whether a tool call's raw payload is a subagent's.
// Claude Code names a subagent's call by agent_id. agent_type alone is not
// enough: a main session started with --agent carries it too, and that is the
// person's own session (US-127, D-9, THREATS E-3).
//
// Most calls are the main conversation's and carry no agent_id at all, so the
// key is looked for before anything is decoded, and then agent_id is the one
// field decoded.
func FromSubagent(raw []byte) bool {
	if !bytes.Contains(raw, agentIDKey) {
		return false
	}
	var call struct {
		AgentID string `json:"agent_id"`
	}
	return json.Unmarshal(raw, &call) == nil && call.AgentID != ""
}
