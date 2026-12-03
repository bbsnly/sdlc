package sdlcerr

// US-141 AC-3: `sdlc staffing amend` refuses a re-staffing that skips a step
// of the order with a code of its own, the next after SDLC-E0098. Each refusal
// sets a fix naming the one next step it would take; the catalogue's is the
// general one, for a reader who arrives from the code alone. It says the
// order, and where no step is left, that the way on is a person's (THREATS,
// denial of service: a ladder with no rung left must not loop the project
// manager). The code is found by number so that this package keeps compiling
// until it is registered; the row fails by rendering as nothing until then.

import (
	"regexp"
	"strings"
	"testing"
)

const us141LadderCode = "SDLC-E0099"

func TestUS141AC3TheLadderCodeIsDocumentedAndItsFixSaysTheOrder(t *testing.T) {
	t.Parallel()
	c := registered(us141LadderCode)
	if c.String() != us141LadderCode {
		t.Fatalf("AC-3 the catalogue has no %s", us141LadderCode)
	}
	fix := fixFor(c)
	for _, want := range []string{"team.effort_ceiling", "team.efforts", "team.models", "person"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-3 the fix of %s does not say %q: %s", us141LadderCode, want, fix)
		}
	}
	if !regexp.MustCompile(`\bone (step|position)\b`).MatchString(fix) {
		t.Errorf("AC-3 the fix of %s does not say a re-staffing moves one step: %s", us141LadderCode, fix)
	}
	for _, other := range []Code{StaffingOutsideLimits, StaffingAssigned, StaffingInvalid} {
		if fix == fixFor(other) {
			t.Errorf("AC-3 %s gives %s's fix", us141LadderCode, other)
		}
	}
	body, ok := documentedCodes(t)[us141LadderCode]
	if !ok || isRetired(body) {
		t.Fatalf("AC-3 %s has no live `### %s` section in %s", us141LadderCode, us141LadderCode, troubleshootingPath)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{"sdlc staffing amend", "effort_ceiling", "`check`", "`effort`", "`model`"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-3 the %s section in %s does not say %q:\n%s", us141LadderCode, troubleshootingPath, want, body)
		}
	}
}
