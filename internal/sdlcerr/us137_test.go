package sdlcerr

// US-137 AC-2: where commands.run is configured, `sdlc gate verification pass`
// refuses a VERIFICATION.md with no `## Run` section, or one that names none of
// the story's criteria, with a code of its own, the next after SDLC-E0099. Its
// fix says to run commands.run and record what it showed. The code is found by
// number so that this package keeps compiling until it is registered; the row
// fails by rendering as nothing until then.

import (
	"regexp"
	"strings"
	"testing"
)

const us137RunCode = "SDLC-E0100"

func TestUS137AC2TheRunCodeIsDocumentedAndItsFixSaysToRunCommandsRunAndRecordWhatItShowed(t *testing.T) {
	t.Parallel()
	c := registered(us137RunCode)
	if c.String() != us137RunCode {
		t.Fatalf("AC-2 the catalogue has no %s", us137RunCode)
	}
	fix := fixFor(c)
	for _, want := range []string{"commands.run", "## Run"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-2 the fix of %s does not say %q: %s", us137RunCode, want, fix)
		}
	}
	if !regexp.MustCompile(`(?i)\brun\b[^.;]*commands\.run`).MatchString(fix) {
		t.Errorf("AC-2 the fix of %s does not say to run commands.run: %s", us137RunCode, fix)
	}
	if !regexp.MustCompile(`(?i)\brecord`).MatchString(fix) {
		t.Errorf("AC-2 the fix of %s does not say to record what the run showed: %s", us137RunCode, fix)
	}
	if !regexp.MustCompile(`(?i)\bcriteri(on|a)\b`).MatchString(fix) {
		t.Errorf("AC-2 the fix of %s does not say `## Run` names a criterion: %s", us137RunCode, fix)
	}
	for _, other := range []Code{NothingToApprove, BadArgument} {
		if fix == fixFor(other) {
			t.Errorf("AC-2 %s gives %s's fix", us137RunCode, other)
		}
	}
	body, ok := documentedCodes(t)[us137RunCode]
	if !ok || isRetired(body) {
		t.Fatalf("AC-2 %s has no live `### %s` section in %s", us137RunCode, us137RunCode, troubleshootingPath)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{"sdlc gate verification pass", "commands.run", "## Run"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-2 the %s section in %s does not say %q:\n%s", us137RunCode, troubleshootingPath, want, body)
		}
	}
}
