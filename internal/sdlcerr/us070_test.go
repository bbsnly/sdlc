package sdlcerr

// US-070 AC-11 and decision D-5: `sdlc promote` refused for a story that is not
// done, a maturity that is not above the story's, or a value outside poc, mvp
// and production takes one new code, the next after SDLC-E0095. A model's
// session is refused first with SDLC-E0079, as approve is, so this code is not
// that one. The code is found by number so that this package keeps compiling
// until it is registered; the row fails by rendering as nothing until then.

import (
	"strings"
	"testing"
)

const us070PromoteCode = "SDLC-E0096"

func TestAC11ThePromoteCodeIsDocumentedAndItsFixSaysWhatToDo(t *testing.T) {
	t.Parallel()
	c := registered(us070PromoteCode)
	if c.String() != us070PromoteCode {
		t.Fatalf("AC-11 the catalogue has no %s", us070PromoteCode)
	}
	fix := fixFor(c)
	for _, want := range []string{"sdlc promote", "poc", "mvp", "production", "done"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-11 the fix of %s does not say %q: %s", us070PromoteCode, want, fix)
		}
	}
	if fix == fixFor(PersonsCommandInClaudeCode) {
		t.Errorf("AC-11 %s gives SDLC-E0079's fix, which is for a model's session, not for a refused promote", us070PromoteCode)
	}
	body, ok := documentedCodes(t)[us070PromoteCode]
	if !ok || isRetired(body) {
		t.Fatalf("AC-11 %s has no live `### %s` section in %s", us070PromoteCode, us070PromoteCode, troubleshootingPath)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{"sdlc promote", "poc", "mvp", "production", "done", "lower"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-11 and AC-13 the %s section in %s does not say %q:\n%s", us070PromoteCode, troubleshootingPath, want, body)
		}
	}
}
