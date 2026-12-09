package cli

// US-019, AC-4: every refusal that turns on a path being outside the
// repository says what to do instead.

import (
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/policy"
	"github.com/bbsnly/sdlc/internal/shellpolicy"
)

// AC-4: the refusal that turns on it says what to do instead in the refusal
// itself, not only on the page: the file tools' for an outside path, and the
// freeze's for a word it cannot place.
func TestAC4EveryRefusalThatTurnsOnItSaysWhatToDoInstead(t *testing.T) {
	t.Parallel()
	for _, r := range policy.Rules {
		if r.ID == "write-outside-repository" && (r.Route == "" || !strings.Contains(r.Route, "inside the repository")) {
			t.Errorf("write-outside-repository's route does not say to work inside the repository: %q", r.Route)
		}
	}
	s := shellpolicy.State{Frozen: []string{"internal/x_test.go"}}
	for _, command := range []string{
		`find "$S" -name '*_test*' -delete`,
		`rm -f "$S/internal/x_test.go"`,
		`rm -f "$S"/internal/*_test.go`,
		`find . -name '*_test*' -delete`,
	} {
		f, ok := shellpolicy.Inspect(command, s)
		if !ok || f.Rule != "frozen-test-through-the-tool" {
			t.Errorf("%s was not refused under the freeze: %+v", command, f)
			continue
		}
		if !strings.Contains(f.Route, "sdlc unfreeze") {
			t.Errorf("%s: the refusal does not say what to do instead: %q", command, f.Route)
		}
	}
}
