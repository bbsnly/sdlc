package sdlcerr

// US-178: SDLC-E0085 keeps its number, and is still the refusal of a passing
// narrow run where no implementation gate preceded a person's unfreeze (AC-3).
// Its catalogue fix, which a reader gets from the code alone, names the narrow
// run, which it did not, and the one case where a passing one is frozen: a
// person's unfreeze once the implementation gate is recorded (AC-2, D-5).

import (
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
}
