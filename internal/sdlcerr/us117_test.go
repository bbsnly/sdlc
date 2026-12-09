package sdlcerr

import (
	"strings"
	"testing"
)

// US-117 AC-2 to AC-5, and a ledger an older sdlc dropped (its design review): a
// refusal of its own for each, found by number so that
// this package keeps compiling until each is registered. Every fix says what to
// do next in words a person can act on.
func TestAC2AC3AC4AC5TheFindingCodesAreDocumentedAndSayWhatToDo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		id, refuses string
		// fix is every word the fix has to hold, lower case.
		fix []string
	}{
		{"SDLC-E0089", "AC-2 findings that do not agree with --important and --nits",
			[]string{"--finding", "--important", "--nits"}},
		{"SDLC-E0090", "AC-3 --declined or --referred with no reason",
			[]string{"--reason", "--fixed"}},
		{"SDLC-E0091", "AC-4 --referred of a finding in a file the story changes",
			[]string{"fixed", "declined", "reason"}},
		{"SDLC-E0092", "AC-5 gate verification or gate commit pass with a finding open",
			[]string{"sdlc finding close"}},
		// The design review's I-1 (security) and I-3 (red team): the reviewer it
		// names lists its findings again, and every sdlc that saves the record is
		// one that keeps them.
		{"SDLC-E0093", "AC-5 gate verification or gate commit pass on a record whose findings an older sdlc dropped",
			[]string{"sdlc review add", "--finding"}},
	} {
		t.Run(c.refuses, func(t *testing.T) {
			t.Parallel()
			code := registered(c.id)
			if code.String() != c.id {
				t.Fatalf("the catalogue has no %s", c.id)
			}
			fix := strings.ToLower(fixFor(code))
			for _, word := range c.fix {
				if !strings.Contains(fix, word) {
					t.Errorf("the fix for %s does not say %q: %s", c.id, word, fix)
				}
			}
		})
	}
}
