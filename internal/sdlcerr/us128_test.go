package sdlcerr

// US-128 AC-14: the fixes of SDLC-E0025, SDLC-E0029, SDLC-E0037, SDLC-E0043
// and SDLC-E0046 say what the story changed. The four fixes that name a
// person's command are pinned in personscommands_test.go; E0029's, which names
// none, is pinned here. The story adds no code and retires none, so no
// `released` row changes.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// AC-14: E0029's fix says that `sdlc review list` names what changed since
// each stale review (AC-7), and what keeps a review: a rebase that leaves the
// change line for line as reviewed (AC-4), and an edit to the plan's findings
// section alone (AC-6). Re-pinned at the design review's unfreeze for its
// wording (human-advocate F-5).
func TestAC14TheFixOfE0029NamesWhatChangedSinceAStaleReviewAndWhatKeepsOne(t *testing.T) {
	want := `delegate to the reviewers this gate expects -- "sdlc review list" shows who is outstanding and, for each stale review, the files or the PLAN.md sections that changed since it, which is all a resumed reviewer needs to read again. A rebase that leaves the story's own change line for line the one reviewed keeps the reviews, and so does an edit to PLAN.md's "## Where each finding landed" section alone`
	if got := fixFor(ReviewsMissing); got != want {
		t.Errorf("SDLC-E0029's fix is\n%s\nwant\n%s", got, want)
	}
}

// u8Sentences is text cut into sentences, and into the clauses a semicolon
// or a colon sets apart, each folded to one line and to lower case.
func u8Sentences(text string) []string {
	var out []string
	for _, block := range regexp.MustCompile(`\n\s*\n|\n\s*[-*]\s`).Split(text, -1) {
		flat := strings.ToLower(strings.Join(strings.Fields(block), " "))
		for _, s := range regexp.MustCompile(`[.!?:;](\s+|$)`).Split(flat, -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

var (
	u8Not = []string{"not", "never", "no ", "cannot"}
)

// AC-14: E0043's fix stops sending a person to an unfreeze for a trunk test
// file the story renamed or took away, which the unfreeze does not clear.
// The fix may name the unfreeze for the files the freeze does not hold, but
// any clause of it that names a renamed file says the unfreeze does not clear
// it.
func TestAC14TheFixOfE0043NoLongerSaysAnUnfreezeClearsARenamedTestFile(t *testing.T) {
	clauses := u8Sentences(fixFor(UnfrozenTests))
	named := false
	for _, clause := range clauses {
		if !strings.Contains(clause, "renam") {
			continue
		}
		named = true
		if !slices.ContainsFunc(u8Not, func(w string) bool { return strings.Contains(clause, w) }) {
			t.Errorf("SDLC-E0043's fix offers something for a renamed test file without saying the unfreeze does not clear it: %q", clause)
		}
	}
	if !named {
		t.Errorf("SDLC-E0043's fix does not say what an unfreeze does for a test file the story renamed:\n%s", fixFor(UnfrozenTests))
	}
	// The design review (human-advocate F-7): it says what to do instead.
	if !slices.ContainsFunc(clauses, func(c string) bool {
		return strings.Contains(c, "renam") && strings.Contains(c, "restore it from trunk")
	}) {
		t.Errorf("SDLC-E0043's fix does not say to restore a test file the story renamed from trunk:\n%s", fixFor(UnfrozenTests))
	}
}
