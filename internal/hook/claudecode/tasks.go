package claudecode

import "encoding/json"

// SubagentListed reads `background_tasks` from a Stop event: whether an entry
// is a subagent, and whether the list could be read at all. The hook's stop
// guard is handed it (D-1 of US-155): the key and the label are Claude Code's.
//
// It is read apart from the payload. As a field of that type, a list of the
// wrong shape made the whole payload unreadable, and an unreadable payload is
// let through uncounted: a list that will not read would have been a way never
// to be counted. Here it is "cannot tell", which the guard counts. So is no
// list, a null one, and one with an entry that is neither an object nor null.
//
// Of an entry only `type` is decoded, and it is the label when it is the string
// "subagent" and nothing near it: the key by its exact spelling, because an
// entry is a map and not a struct. The reference lists no values for `status`,
// and the rest of an entry is text the model asked for, so none of it is read,
// kept, logged or said back. An entry whose label is missing or not a string is
// some other work, and does not spoil the list.
//
// The list's own key is not matched that closely. It is found as encoding/json
// finds a struct field: in any letter case, and the last one if the event
// repeats it. Claude Code writes neither, so only an event made by hand carries
// one, and that gains what a real event gains anyway.
func SubagentListed(raw []byte) (listed, known bool) {
	var event struct {
		Tasks []map[string]json.RawMessage `json:"background_tasks"`
	}
	if json.Unmarshal(raw, &event) != nil || event.Tasks == nil {
		return false, false
	}
	for _, entry := range event.Tasks {
		var label string
		if json.Unmarshal(entry["type"], &label) == nil && label == "subagent" {
			return true, true
		}
	}
	return false, true
}
