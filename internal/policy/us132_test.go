package policy

// US-132 decision D-2 and THREATS T-12, the file tools' share: under the
// freeze the SDET, by any of the names it arrives under, writes a frozen test
// file and a new one, so that a fresh SDET can write the correction `sdlc
// refreeze` takes (AC-1, AC-2). No other agent is let through, and the
// implementer is refused as today.

import "testing"

func TestAC4OnlyTheSDETWritesAFrozenOrANewTestFileWithTheFileTools(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		req  Request
	}{
		{"AC-4 a frozen test edited", Request{Tool: "Edit", Path: "internal/x_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true, Locked: true}}},
		{"AC-4 a frozen test written over", Request{Tool: "Write", Path: "internal/x_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true, Locked: true}}},
		{"AC-4 a new test written", Request{Tool: "Write", Path: "internal/new_test.go", Story: "A-1",
			Tests: Tests{IsTest: true, Frozen: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, agent := range []string{"sdet", "sdlc:sdet", "sdlc-sdet"} {
				r := tc.req
				r.Agent = agent
				if got := Evaluate(r); !got.Allowed {
					t.Errorf("AC-4 %s is refused to %q by %s", tc.name, agent, got.Rule)
				}
			}
			for _, agent := range []string{"sdlc-implementer", "", "sdlc-test-reviewer", "sdlc-verifier", "sdlc-code-reviewer"} {
				r := tc.req
				r.Agent = agent
				if got := Evaluate(r); got.Allowed {
					t.Errorf("AC-4 %s is allowed to %q", tc.name, agent)
				}
			}
		})
	}
}
