package sdlcerr

// US-116 AC-12 and AC-7: SDLC-E0079 is raised for six of a person's commands,
// and its fix, which `sdlc help` reads, tells a person what to do for exactly
// those six: the slash command in Claude Code, a "!" line in Claude Desktop,
// or a terminal outside Claude Code. The tests hold what is named to the six
// commands the code is raised for (personsCommands), whatever a command is
// called, so they say nothing of any one word.

import (
	"regexp"
	"strings"
	"testing"
)

// quotedCommand is a terminal command the fix names in quotes: "sdlc approve",
// "sdlc staffing assign".
var quotedCommand = regexp.MustCompile(`"(sdlc [a-z]+(?: assign)?)"`)

func TestAC12TheFixOfSDLCE0079SaysWhatAPersonDoesForEveryCommandTheCodeIsRaisedFor(t *testing.T) {
	fix := fixFor(registered(inClaudeCodeID))
	if fix == "" {
		t.Fatalf("the catalogue has no %s", inClaudeCodeID)
	}
	raisedFor := map[string]bool{}
	for _, c := range personsCommands {
		raisedFor[c.terminal] = true
		if !strings.Contains(fix, `"`+c.slash+`"`) {
			t.Errorf("%s's fix does not name %s, the command a person types in Claude Code:\n%s", inClaudeCodeID, c.slash, fix)
		}
	}
	for _, want := range []string{
		`"sdlc approve"`,
		`"sdlc staffing assign"`,
		"with the same arguments",
		"Claude Desktop",
		`"!sdlc approve US-001"`,
		"a terminal outside Claude Code",
		"an assistant stops here and says what it would have run",
	} {
		if !strings.Contains(fix, want) {
			t.Errorf("%s's fix does not say %q:\n%s", inClaudeCodeID, want, fix)
		}
	}
	named := quotedCommand.FindAllStringSubmatch(fix, -1)
	if len(named) == 0 {
		t.Fatalf("%s's fix names no terminal command in quotes, so the pattern here reads nothing:\n%s", inClaudeCodeID, fix)
	}
	for _, m := range named {
		if !raisedFor[m[1]] {
			t.Errorf("%s's fix names %q, which the code is not raised for; it is raised for %d commands, each with a slash command:\n%s",
				inClaudeCodeID, m[1], len(personsCommands), fix)
		}
	}
}
