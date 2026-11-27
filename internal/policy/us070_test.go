package policy

import (
	"strings"
	"testing"
)

// US-070 AC-7, decision D-13 and THREATS T-2 and T-3: HARDENING.md is written by
// sdlc alone, from `sdlc finding close --declined --reason "maturity: <level>"`,
// and the record promote keeps under .sdlc/stories/<ID>/<maturity>/ is loop
// state. The file tools are refused both, for every agent and the main
// conversation, in the spellings the disk finds the same file by.
func TestAC7HardeningMdAndTheKeptRecordAreWrittenOnlyByTheTool(t *testing.T) {
	t.Parallel()
	for _, agent := range []string{"", "sdlc:researcher", "sdlc:implementer", "sdlc:sdet", "sdlc:code-reviewer", "sdlc:verifier", "sdlc:bookkeeper"} {
		for _, path := range []string{
			".sdlc/stories/A-1/HARDENING.md",
			".sdlc/stories/A-1/hardening.md",
			".SDLC/stories/A-1/HARDENING.md",
			".sdlc/stories/OLD-9/HARDENING.md",
		} {
			for _, tool := range []string{"Write", "Edit", "MultiEdit", "NotebookEdit"} {
				v := Evaluate(Request{Tool: tool, Agent: agent, Path: path, Story: "A-1"})
				if v.Allowed {
					t.Errorf("AC-7 %s by %q to %s was allowed", tool, agent, path)
					continue
				}
				if !strings.Contains(v.Route, "sdlc finding close") {
					t.Errorf("AC-7 the refusal of %s does not send the agent to `sdlc finding close`: %s", path, v.Route)
				}
			}
		}
		for _, path := range []string{
			".sdlc/stories/A-1/poc/gate-record.json",
			".sdlc/stories/A-1/mvp/trace.jsonl",
			".sdlc/stories/A-1/poc/ANALYSIS.md",
			".sdlc/stories/A-1/poc/reviews/code_review-code-reviewer-1.md",
		} {
			if v := Evaluate(Request{Tool: "Write", Agent: agent, Path: path, Story: "A-1"}); v.Allowed {
				t.Errorf("AC-10 a Write by %q to the kept record %s was allowed", agent, path)
			}
		}
	}
	// The controls: files beside them that are neither, as US-131's are for
	// DECISIONS.md. A rule that refused all of .sdlc/stories would refuse these.
	for _, path := range []string{
		".sdlc/stories/A-1/hardening-notes.md",
		".sdlc/stories/A-1/scratch/HARDENING.md",
		".sdlc/stories/A-1/pocket/notes.md",
		".sdlc/stories/A-1/scratch/gate-notes.md",
	} {
		if v := Evaluate(Request{Tool: "Write", Agent: "sdlc:researcher", Path: path, Story: "A-1"}); !v.Allowed {
			t.Errorf("AC-7 and AC-10 %s, which is neither HARDENING.md nor a kept record, was refused by %s", path, v.Rule)
		}
	}
}
