package sdlcerr

// US-157 AC-3 with D-3: a landing whose command ended because sdlc itself was
// interrupted takes a code of its own, the next after SDLC-E0097, since
// SDLC-E0055 keeps a command that failed and a code never takes a second
// meaning. Its fix says the stop was interrupted and to run "sdlc stop"
// again, and never sends the story back through its gates (THREATS T8), nor
// round a person's step (T11). The code is found by number so that this
// package keeps compiling until it is registered; the row fails by rendering
// as nothing until then.

import (
	"strings"
	"testing"
)

const us157InterruptedCode = "SDLC-E0098"

func TestAC3TheInterruptedCodeIsDocumentedAndItsFixSaysToStopAgain(t *testing.T) {
	t.Parallel()
	c := registered(us157InterruptedCode)
	if c.String() != us157InterruptedCode {
		t.Fatalf("AC-3 the catalogue has no %s", us157InterruptedCode)
	}
	fix := fixFor(c)
	for _, want := range []string{"interrupted", `"sdlc stop"`, "again"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-3 the fix of %s does not say %q: %s", us157InterruptedCode, want, fix)
		}
	}
	for _, not := range []string{"gate implementation fail", "sdlc approve", "sdlc unfreeze", "sdlc ack", "sdlc remap"} {
		if strings.Contains(fix, not) {
			t.Errorf("AC-3 the fix of %s says %q, which an interrupted landing does not call for: %s", us157InterruptedCode, not, fix)
		}
	}
	if fix == fixFor(LandingCheckFailed) {
		t.Errorf("AC-3 %s gives SDLC-E0055's fix", us157InterruptedCode)
	}
	body, ok := documentedCodes(t)[us157InterruptedCode]
	if !ok || isRetired(body) {
		t.Fatalf("AC-3 %s has no live `### %s` section in %s", us157InterruptedCode, us157InterruptedCode, troubleshootingPath)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{"interrupted", "sdlc stop", "again"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-3 the %s section in %s does not say %q:\n%s", us157InterruptedCode, troubleshootingPath, want, body)
		}
	}
	if strings.Contains(flat, "gate implementation fail") {
		t.Errorf("AC-3 the %s section in %s sends an interrupted landing back for rework:\n%s", us157InterruptedCode, troubleshootingPath, body)
	}
}
