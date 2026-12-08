package sdlcerr

// US-129 AC-2: every SDLC-E code, its fix and the page it links to are what
// they were at the story's base, in the order they were registered. The
// catalogue is built by package variables, which is init work, and the story
// cuts init: the golden holds that whatever builds it builds the same one.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// us129Golden was written from 37e3ac8 with US129_WRITE_GOLDEN=1, before the
// freeze. US-128 AC-14 rewrote the fixes of SDLC-E0025, SDLC-E0029,
// SDLC-E0037, SDLC-E0043 and SDLC-E0046 in it, to the texts
// personscommands_test.go and us128_test.go pin, and changed no other line.
// US-178 (D-5) rewrote the fix of SDLC-E0085 in it, to name the narrow run and
// the person's late unfreeze, as us178_test.go holds, and changed no other line.
var us129Golden = filepath.Join("testdata", "us129_catalogue.golden")

func us129Catalogue() string {
	var b strings.Builder
	for _, e := range catalogue {
		fmt.Fprintf(&b, "%s\n  url %s\n  fix %s\n", e.code, e.code.URL(), e.fix)
	}
	return b.String()
}

// us129PromoteItem is what US-070 adds to a code the base had: SDLC-E0079's fix
// names /sdlc:promote among the person's slash commands (AC-11, AC-15), and
// TestAC12TheFixOfSDLCE0079SaysWhatAPersonDoesForEveryCommandTheCodeIsRaisedFor
// holds that it does.
var us129PromoteItem = regexp.MustCompile(`"/sdlc:promote"(?: for "sdlc promote")?, `)

// us129WithoutPromote is the catalogue with that one item taken out of
// SDLC-E0079's fix line, and nothing else: every other byte of the line, and of
// every other code, is still held.
func us129WithoutPromote(catalogue string) string {
	lines := strings.SplitAfter(catalogue, "\n")
	for i := 0; i+2 < len(lines); i++ {
		if lines[i] != "SDLC-E0079\n" || !strings.HasPrefix(lines[i+2], "  fix ") {
			continue
		}
		if loc := us129PromoteItem.FindStringIndex(lines[i+2]); loc != nil {
			lines[i+2] = lines[i+2][:loc[0]] + lines[i+2][loc[1]:]
		}
	}
	return strings.Join(lines, "")
}

func TestAC2EveryCodeItsFixAndItsPageAreWhatTheyWereAtTheBase(t *testing.T) {
	got := us129Catalogue()
	if os.Getenv("US129_WRITE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(us129Golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(us129Golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(us129Golden)
	if err != nil {
		t.Fatal(err)
	}
	got = us129WithoutPromote(got)
	want := strings.SplitAfter(string(raw), "\n")
	have := strings.SplitAfter(got, "\n")
	// A code registered after the base, at the catalogue's end, is not one the
	// base had (US-134 adds SDLC-E0095): the golden holds every code up to its
	// last line, and TestEveryCodeKeepsTheNumberItWasReleasedWith holds the rest.
	if len(got) > len(raw) && strings.HasPrefix(got, string(raw)) {
		have = want
	}
	for i := range max(len(want), len(have)) {
		var w, h string
		if i < len(want) {
			w = want[i]
		}
		if i < len(have) {
			h = have[i]
		}
		if w != h {
			t.Fatalf("AC-2 the catalogue differs from the base's at line %d of %s:\n got %q\nwant %q", i+1, us129Golden, h, w)
		}
	}
}
