package sdlcerr

// US-178: SDLC-E0085 keeps its number, and is still the refusal of a passing
// narrow run where no implementation gate preceded a person's unfreeze (AC-3).
// Its catalogue fix, which a reader gets from the code alone, names the narrow
// run, which it did not, and the one case where a passing one is frozen: a
// person's unfreeze once the implementation gate is recorded (AC-2, D-5).

import (
	"regexp"
	"strings"
	"testing"
)

func TestAC2AC3TheFreezeCheckCodesFixNamesTheNarrowRunAndThePersonsLateUnfreeze(t *testing.T) {
	t.Parallel()
	c := registered("SDLC-E0085")
	if c.String() != "SDLC-E0085" {
		t.Fatal("AC-3 the catalogue has no SDLC-E0085")
	}
	fix := fixFor(c)
	for _, want := range []string{"commands.freeze_check", "sdlc freeze", "commands.test_files", "unfreeze", "implementation"} {
		if !strings.Contains(fix, want) {
			t.Errorf("AC-2 the fix of SDLC-E0085 does not say %q: %s", want, fix)
		}
	}
	body, ok := documentedCodes(t)["SDLC-E0085"]
	if !ok || isRetired(body) {
		t.Fatalf("AC-3 SDLC-E0085 has no live section in %s", troubleshootingPath)
	}
	flat := strings.ToLower(strings.Join(strings.Fields(body), " "))
	if !strings.Contains(flat, "commands.test_files") {
		t.Errorf("AC-2 the SDLC-E0085 section in %s does not name commands.test_files", troubleshootingPath)
	}
	// One sentence says the case: a passing run is frozen, or the freeze
	// taken, after a person's unfreeze once the implementation gate is
	// recorded. The words scattered over the section do not say it.
	taken := regexp.MustCompile(`\b(frozen|taken)\b`)
	said := false
	for _, s := range regexp.MustCompile(`[.!?](\s|$)`).Split(flat, -1) {
		said = said || strings.Contains(s, "person") && strings.Contains(s, "unfreeze") &&
			strings.Contains(s, "implementation") && strings.Contains(s, "pass") && taken.MatchString(s)
	}
	if !said {
		t.Errorf("AC-2 no sentence of the SDLC-E0085 section in %s says a passing run is frozen after a person's "+
			"unfreeze once the implementation gate is recorded:\n%s", troubleshootingPath, body)
	}
}
