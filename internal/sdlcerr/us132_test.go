package sdlcerr

// US-132 AC-3 and AC-4 with D-7 and D-9: every refusal of `sdlc refreeze`,
// while the freeze is lifted too, takes one new code, the next after
// SDLC-E0096. Its fix says the story goes to a person with the escalate
// command as it is typed, `sdlc escalate frozen_test_wrong --message`, which
// takes no story id. The code is found by number so that this package keeps
// compiling until it is registered; the row fails by rendering as nothing
// until then.

import (
	"strings"
	"testing"
)

const us132RefreezeCode = "SDLC-E0097"

func TestAC3TheRefreezeCodeIsDocumentedAndItsFixSendsTheStoryToAPerson(t *testing.T) {
	t.Parallel()
	c := registered(us132RefreezeCode)
	if c.String() != us132RefreezeCode {
		t.Fatalf("AC-3 the catalogue has no %s", us132RefreezeCode)
	}
	fix := fixFor(c)
	for _, want := range []string{"sdlc escalate frozen_test_wrong --message", "sdlc refreeze", "(a)", "(e)"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-3 the fix of %s does not say %q: %s", us132RefreezeCode, want, fix)
		}
	}
	if strings.Contains(fix, "sdlc escalate <ID>") || strings.Contains(fix, "sdlc escalate US-") {
		t.Errorf("AC-3 with D-9 the fix of %s gives an escalate form that fails when pasted: %s", us132RefreezeCode, fix)
	}
	if fix == fixFor(FreezeCheckRefused) || fix == fixFor(NotFrozen) {
		t.Errorf("AC-3 %s gives another code's fix", us132RefreezeCode)
	}
	body, ok := documentedCodes(t)[us132RefreezeCode]
	if !ok || isRetired(body) {
		t.Fatalf("AC-3 %s has no live `### %s` section in %s", us132RefreezeCode, us132RefreezeCode, troubleshootingPath)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{"sdlc refreeze", "frozen_test_wrong", "max_corrections", "lifted", "sdlc unfreeze"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-3 and AC-4 the %s section in %s does not say %q:\n%s", us132RefreezeCode, troubleshootingPath, want, body)
		}
	}
}
