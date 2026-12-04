package sdlcerr

// US-137 R-12 (human-advocate F-7): the refusal for a missing or empty
// `## Run` reaches the session that records Gate 6, which is not the one that
// makes the run. Its fix says the verifier runs commands.run and stores
// VERIFICATION.md with `sdlc artifact write verification`, so the session
// sends the gate back to the verifier rather than writing the section itself.

import (
	"regexp"
	"testing"
)

func TestUS137AC2TheRunCodesFixSaysTheVerifierMakesTheRun(t *testing.T) {
	t.Parallel()
	c := registered(us137RunCode)
	if c.String() != us137RunCode {
		t.Fatalf("AC-2 the catalogue has no %s", us137RunCode)
	}
	fix := fixFor(c)
	// The verifier as the one who runs it, not a verifier named in passing
	// beside a run someone else makes.
	if !regexp.MustCompile(`(?i)\bverifier\b[^.;]*\bruns?\b[^.;]*\bcommands\.run\b`).MatchString(fix) {
		t.Errorf("AC-2 the fix of %s does not say the verifier runs commands.run: %s", us137RunCode, fix)
	}
	if !regexp.MustCompile(`(?i)\bverifier\b[^;]*sdlc artifact write verification\b`).MatchString(fix) {
		t.Errorf("AC-2 the fix of %s does not say the verifier stores the document with "+
			"`sdlc artifact write verification`: %s", us137RunCode, fix)
	}
}
