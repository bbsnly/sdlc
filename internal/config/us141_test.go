package config

// US-141 AC-2 with D-6: `team.effort_ceiling` names one entry of team.efforts,
// the highest effort the project manager raises an agent to before it moves
// the agent to the next model. Left out it is `high`, or, where team.efforts
// lists no `high`, no ceiling at all, so that no file valid before the story
// is refused after it. Only a name set and not listed is refused, as a lowest
// not listed is, with SDLC-E0088 and every command, which is how doctor comes
// to refuse it too (internal/cli holds doctor).
//
// The tests read the key through Parse and UnknownKeys, which exist. What the
// ceiling does to a raise is internal/cli's, through `sdlc staffing amend`.

import (
	"strings"
	"testing"
)

func TestUS141AC2AnEffortCeilingTheEffortsListLoads(t *testing.T) {
	t.Parallel()
	for name, section := range map[string]string{
		"AC_2 left out":                           `{}`,
		"AC_2 null":                               `{"effort_ceiling": null}`,
		"AC_2 the default high":                   `{"effort_ceiling": "high"}`,
		"AC_2 the top of the default list":        `{"effort_ceiling": "max"}`,
		"AC_2 the bottom of the default list":     `{"effort_ceiling": "low"}`,
		"AC_2 a name of the project's own list":   `{"efforts": ["e1", "e2", "e3"], "effort_ceiling": "e2"}`,
		"AC_2 a list of one":                      `{"efforts": ["only"], "effort_ceiling": "only"}`,
		"AC_2 D_6 left out with no high listed":   `{"efforts": ["e1", "e2", "e3"]}`,
		"AC_2 D_6 null with no high listed":       `{"efforts": ["e1", "e2"], "effort_ceiling": null}`,
		"AC_2 beside every other key of the team": `{"retries": 1, "models": ["m1", "m2"], "efforts": ["low", "high"], "effort_ceiling": "low", "agents": {"security": {"lowest": {"effort": "high"}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw := []byte(teamConfig(section))
			if _, err := Parse(raw); err != nil {
				t.Errorf("AC-2 %s does not load: %v", section, err)
			}
			// Loaded is not enough: a key sdlc does not know loads too, read as
			// nothing.
			for _, key := range UnknownKeysIn(raw) {
				if strings.Contains(key, "effort_ceiling") {
					t.Errorf("AC-2 %s loads only as a setting sdlc does not know, %q", section, key)
				}
			}
		})
	}
}

func TestUS141AC2AnEffortCeilingTheEffortsDoNotListIsRefusedWithTheKeyNamed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, section string
		says          []string
	}{
		{"AC_2 a name outside the default list", `{"effort_ceiling": "ultra"}`,
			[]string{"team.effort_ceiling", "ultra", "team.efforts", "low, medium, high, xhigh, max"}},
		{"AC_2 a name outside the project's list", `{"efforts": ["low", "medium", "high"], "effort_ceiling": "xhigh"}`,
			[]string{"team.effort_ceiling", "xhigh", "team.efforts", "low, medium, high"}},
		// D-6: high is the default only where it is listed; written out, it is a
		// name like any other.
		{"AC_2 D_6 high written out where the list has none", `{"efforts": ["e1", "e2"], "effort_ceiling": "high"}`,
			[]string{"team.effort_ceiling", "high", "e1, e2"}},
		{"AC_2 a name in another case", `{"effort_ceiling": "High"}`, []string{"team.effort_ceiling", "High"}},
		{"AC_2 a model's name", `{"models": ["m1"], "effort_ceiling": "m1"}`, []string{"team.effort_ceiling", "m1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			refusal := refusalOf(t, teamConfig(tc.section))
			if refusal.Code.String() != codeTeam {
				t.Errorf("AC-2 refused with %s, want %s: %s", refusal.Code, codeTeam, refusal.Why)
			}
			for _, want := range tc.says {
				if !strings.Contains(refusal.Why, want) {
					t.Errorf("AC-2 the refusal does not say %q: %s", want, refusal.Why)
				}
			}
		})
	}
}

// THREATS, denial of service: the name is file text, and the refusal reaches a
// terminal and a session, so it goes through quoted as a lowest does: cut where
// it is long, and no control character printed raw.
func TestUS141AC2AnEffortCeilingIsQuotedAndCutInItsRefusal(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("e", 600)
	refusal := refusalOf(t, teamConfig(`{"effort_ceiling": "`+long+`"}`))
	if !strings.Contains(refusal.Why, "team.effort_ceiling") || strings.Contains(refusal.Why, long) || len(refusal.Why) > 500 {
		t.Errorf("AC-2 a ceiling of 600 bytes is not cut in the refusal (%d bytes): %.300s", len(refusal.Why), refusal.Why)
	}
	refusal = refusalOf(t, teamConfig(`{"effort_ceiling": "hi\ngh\u001b[2J"}`))
	if !strings.Contains(refusal.Why, "team.effort_ceiling") || strings.ContainsAny(refusal.Why, "\n\x1b") {
		t.Errorf("AC-2 a ceiling with a line feed and an escape is printed raw: %q", refusal.Why)
	}
}

func TestUS141AC2UnknownKeysKnowsTheEffortCeiling(t *testing.T) {
	t.Parallel()
	for _, key := range UnknownKeysIn([]byte(teamConfig(`{"efforts": ["low", "medium", "high"], "effort_ceiling": "medium"}`))) {
		if strings.Contains(key, "effort_ceiling") {
			t.Errorf("AC-2 UnknownKeys names %q, which the story adds", key)
		}
	}
}
