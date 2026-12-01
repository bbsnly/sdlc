package shellpolicy

// US-132 R-19, a row the design review asked for (red-team vector 15): the
// implementer's rule reads the parsed words, not the raw line. A subcommand
// quoted apart is still refreeze, and a line that only mentions the word runs
// no sdlc at all.

import "testing"

func TestR19AC4TheImplementersRefreezeRuleReadsParsedWordsNotTheRawLine(t *testing.T) {
	t.Parallel()
	refused := "sdlc re''freeze US-001 --reason x"
	if got, ok := Inspect(refused, u132State("implementer", false)); !ok || got.Rule != u132Rule {
		t.Errorf("R-19 AC-4 %q gives %+v (refused %v), want %s", refused, got, ok, u132Rule)
	}
	allowed := "grep -n refreeze docs/commands.md"
	if got, ok := Inspect(allowed, u132State("implementer", false)); ok {
		t.Errorf("R-19 AC-4 %q, which runs no sdlc, is refused by %s: %s", allowed, got.Rule, got.Reason)
	}
}
