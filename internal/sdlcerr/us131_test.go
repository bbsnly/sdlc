package sdlcerr

import (
	"strings"
	"testing"
)

// US-131 AC-4 and AC-10: a malformed `sdlc decide` is refused under a code of its
// own, found by number so that this package keeps compiling until it is
// registered. The catalogue's fix is the general one, and names every part a
// decision needs, since the one missing is said by the refusal itself
// (internal/cli/us131_test.go holds that).
func TestAC4TheDecisionCodeIsDocumentedAndItsFixNamesEachPart(t *testing.T) {
	t.Parallel()
	const id = "SDLC-E0094"
	code := registered(id)
	if code.String() != id {
		t.Fatalf("AC-4 the catalogue has no %s", id)
	}
	fix := strings.ToLower(fixFor(code))
	for _, word := range []string{"--question", "--option", "--chosen", "--reason"} {
		if !strings.Contains(fix, word) {
			t.Errorf("AC-4 the fix for %s does not name %s: %s", id, word, fix)
		}
	}
}
