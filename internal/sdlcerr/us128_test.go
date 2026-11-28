package sdlcerr

// US-128 AC-14: the fixes of SDLC-E0025, SDLC-E0029, SDLC-E0037, SDLC-E0043
// and SDLC-E0046, and their sections of docs/troubleshooting.md, say what the
// story changed. The four fixes that name a person's command are pinned in
// personscommands_test.go; E0029's, which names none, is pinned here. The
// sections are held to the story's points sentence by sentence rather than to
// the fix word for word, as the page is written for a person and quotes only
// E0037's fix whole (approvalrequired_us096_test.go). The story adds no code
// and retires none, so no `released` row changes.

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

// u8Point is one thing a section says: in one sentence, a word of every group.
type u8Point struct {
	name string
	all  [][]string
}

func (p u8Point) in(sentence string) bool {
	for _, group := range p.all {
		if !slices.ContainsFunc(group, func(w string) bool { return strings.Contains(sentence, w) }) {
			return false
		}
	}
	return true
}

var (
	u8Not          = []string{"not", "never", "no ", "cannot"}
	u8LineForLine  = []string{"line for line", "line-for-line"}
	u8OneAct       = []string{"--unfreeze"}
	u8ApproveWords = []string{"approve"}
)

// AC-14: each section of docs/troubleshooting.md says, in a sentence of its
// own, what the story changed for its code.
func TestAC14EachTroubleshootingSectionSaysWhatTheStoryChanged(t *testing.T) {
	sections := documentedCodes(t)
	for _, c := range []struct {
		code   string
		points []u8Point
	}{
		{"SDLC-E0025", []u8Point{
			{"AC-1 a frozen test both sides changed is accepted where it is the clean merge", [][]string{{"merge"}, {"clean"}, {"trunk"}}},
			{"AC-2 a conflict resolved by hand is still refused", [][]string{{"conflict"}, {"hand"}}},
			{"AC-1 no merge driver or attribute shapes the merge", [][]string{{"merge"}, {"driver", "attribute"}}},
			{"AC-11 a person answers and lifts the freeze in one act", [][]string{u8ApproveWords, u8OneAct}},
		}},
		{"SDLC-E0029", []u8Point{
			{"AC-7 review list names the files or plan sections that changed since a stale review", [][]string{{"review list", "stale"}, {"changed"}, {"file"}, {"section"}}},
			{"AC-4 a line-for-line rebase keeps the reviews", [][]string{{"rebase"}, u8LineForLine, {"review"}}},
			{"AC-6 an edit to the findings section alone stales no design review", [][]string{{"where each finding landed"}}},
		}},
		{"SDLC-E0037", []u8Point{
			{"AC-12 a line-for-line rebase keeps the approval", [][]string{{"rebase"}, u8LineForLine, {"approv"}}},
		}},
		{"SDLC-E0043", []u8Point{
			{"AC-11 a person answers and lifts the freeze in one act", [][]string{u8ApproveWords, u8OneAct}},
			{"that an unfreeze does not clear a test file the story renamed", [][]string{{"renam"}, {"unfreeze", "freeze"}, u8Not}},
		}},
		{"SDLC-E0046", []u8Point{
			{"AC-5 a HEAD brought onto trunk with no commit of the story's own becomes its base", [][]string{{"trunk"}, {"base"}, {"no commit", "no commits", "none of its own", "nothing of its own"}}},
		}},
	} {
		t.Run(c.code, func(t *testing.T) {
			body, ok := sections[c.code]
			if !ok {
				t.Fatalf("%s has no `### %s` section", troubleshootingPath, c.code)
			}
			said := u8Sentences(body)
			for _, p := range c.points {
				if !slices.ContainsFunc(said, p.in) {
					t.Errorf("AC-14 the %s section of %s does not say %s (in one sentence, a word of each of %v)", c.code, troubleshootingPath, p.name, p.all)
				}
			}
		})
	}
}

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
