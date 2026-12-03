package model

// US-135, the model's share: a finding takes the mark `pre-existing` straight
// after its importance (AC-2, D-2), held apart from its text so that a repeat is
// still seen as one (THREATS T-4), and the path after the mark is held to the
// same refusals as one without it (T-1). AC-7's figures are worked out here,
// beside Converges (D-4), by one method the test plan names,
// (*Record).ReviewerRounds. The rows name no symbol the story has still to
// write: the mark is read and written through the finding's JSON, as
// `pre_existing`, and the method is asked for through the method set and its
// result read as the JSON `sdlc trace --json` prints under `reviewers`.
//
// Helpers carry a cv prefix.

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// cvMarked reports whether a finding, as JSON, carries the pre-existing mark.
func cvMarked(t *testing.T, f Finding) bool {
	t.Helper()
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	mark, ok := doc["pre_existing"]
	if !ok {
		return false
	}
	if mark != true {
		t.Errorf("pre_existing is %v, want true or left out: %s", mark, raw)
	}
	return true
}

// AC-2 and D-2: the exact word straight after the importance is the mark. It
// is taken out of the text, and what follows is read as an unmarked finding
// is: an optional path, then the text.
func TestAC2AFindingMarkedPreExistingKeepsItsPathAndTextAndCarriesTheMark(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		value, importance, path, text string
	}{
		{"important pre-existing internal/b.go: the error is swallowed", "important", "internal/b.go", "the error is swallowed"},
		{"nit pre-existing docs/a.md: a long line", "nit", "docs/a.md", "a long line"},
		{"important pre-existing internal/b.go:12: the error is swallowed", "important", "internal/b.go:12", "the error is swallowed"},
		// AC-2's form with the path left out.
		{"important pre-existing: nothing checks the reason", "important", "", "nothing checks the reason"},
		{"nit pre-existing the names are long", "nit", "", "the names are long"},
		{"important pre-existing the plan: step 2 is vague", "important", "", "the plan: step 2 is vague"},
		{"  important   pre-existing ./internal//b.go: x: y", "important", "internal/b.go", "x: y"},
	} {
		t.Run("AC-2 "+c.value, func(t *testing.T) {
			t.Parallel()
			f, err := ParseFinding(c.value)
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			if f.Importance != c.importance || f.Path != c.path || f.Text != c.text {
				t.Errorf("read as importance %q, path %q, text %q; want %q, %q, %q",
					f.Importance, f.Path, f.Text, c.importance, c.path, c.text)
			}
			if !cvMarked(t, f) {
				t.Errorf("the finding does not carry the pre-existing mark: %+v", f)
			}
			if strings.Contains(strings.ToLower(f.Text), "pre-existing") {
				t.Errorf("the mark was left in the text: %q", f.Text)
			}
		})
	}
	// Without the mark nothing changes: no pre_existing in its JSON at all, so
	// a record, status and the log without a mark read as they did.
	for _, value := range []string{"important internal/a.go: the count is wrong", "nit the names are long",
		"nit a.go: it was pre-existing before the story"} {
		f, err := ParseFinding(value)
		if err != nil {
			t.Fatalf("%q refused: %v", value, err)
		}
		raw, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "pre_existing") {
			t.Errorf("AC-2 an unmarked finding carries the mark: %s", raw)
		}
	}
}

// D-2: a first word after the importance that folds to the mark and is not it
// is refused, so that a mark mistyped is not read silently as text.
func TestAC2AMisspeltPreExistingMarkIsRefused(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"capitalised":       "important Pre-existing internal/b.go: the error is swallowed",
		"in capitals":       "nit PRE-EXISTING: a long line",
		"with no hyphen":    "important preexisting internal/b.go: the error is swallowed",
		"with an underline": "nit pre_existing internal/b.go: a long line",
		"mixed":             "important Pre_Existing the error is swallowed",
	} {
		t.Run("AC-2 "+name, func(t *testing.T) {
			t.Parallel()
			if f, err := ParseFinding(value); err == nil {
				t.Errorf("%q was read as %+v", value, f)
			} else if !strings.Contains(err.Error(), "pre-existing") {
				t.Errorf("the refusal of %q does not show the mark as it is written: %v", value, err)
			}
		})
	}
}

// THREATS T-1: the mark in front lets no path past the refusals an unmarked
// finding meets (us117_test.go's rows), nor a mark with nothing after it.
func TestAC2AMarkedFindingMeetsEveryRefusalAnUnmarkedOneDoes(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"the mark and no text":         "important pre-existing",
		"the mark and blanks":          "nit pre-existing   ",
		"the mark, a path and no text": "important pre-existing internal/x.go: ",
		"an absolute path":             "important pre-existing /etc/passwd: wrong",
		"a path out of the repository": "important pre-existing ../outside.go: wrong",
		"a path that climbs out":       "nit pre-existing internal/../../outside.go: wrong",
		"a Windows absolute path":      `important pre-existing C:/repo/x.go: wrong`,
		"an absolute path in quotes":   `important pre-existing "/etc/passwd": wrong`,
		"an absolute path in ticks":    "important pre-existing `/etc/passwd`: wrong",
		"a backslash":                  `nit pre-existing internal\x.go: wrong`,
	} {
		t.Run("AC-2 "+name, func(t *testing.T) {
			t.Parallel()
			if f, err := ParseFinding(value); err == nil {
				t.Errorf("%q was read as %+v", value, f)
			}
		})
	}
}

// AC-2: the mark is kept on the record as it was given, read back, and kept
// once; a finding without it has none.
func TestAC2TheMarkIsKeptOnTheRecordAndReadBack(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var record Record
	var findings []Finding
	for _, v := range []string{"important pre-existing internal/b.go: the error is swallowed", "important internal/a.go: the zero case"} {
		f, err := ParseFinding(v)
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		findings = append(findings, f)
	}
	two := 2
	record.AddReview(Review{Gate: GateCodeReview, Role: "code-reviewer", Verdict: VerdictBlock, Important: &two, Findings: findings}, at)
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"pre_existing":true`); n != 1 {
		t.Fatalf("AC-2 the record holds the mark %d times, want once:\n%s", n, raw)
	}
	var back Record
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	got, ok := back.LatestReview(GateCodeReview, "code-reviewer")
	if !ok || len(got.Findings) != 2 {
		t.Fatalf("AC-2 the findings did not come back:\n%s", raw)
	}
	if !cvMarked(t, got.Findings[0]) || got.Findings[0].Path != "internal/b.go" || got.Findings[0].ID != "F-1" {
		t.Errorf("AC-2 the marked finding came back as %+v", got.Findings[0])
	}
	if cvMarked(t, got.Findings[1]) {
		t.Errorf("AC-2 the unmarked finding came back marked: %+v", got.Findings[1])
	}
	// The mark lifts nothing (T-3): a marked important finding is counted as any
	// other is.
	if !got.FindingsMatchCounts() {
		t.Error("AC-2 two important findings, one marked, do not agree with --important 2")
	}
	one := 1
	got.Important = &one
	if got.FindingsMatchCounts() {
		t.Error("AC-2 a marked important finding is left out of the count")
	}
}

// THREATS T-4: the mark is no part of what a finding says, so a finding
// restated with the mark added or dropped is still a repeat, and a block that
// repeats one is no rework converging (US-128 AC-9).
func TestAC2AFindingRestatedWithTheMarkAddedOrDroppedIsStillARepeat(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name          string
		first, second string
	}{
		{"marked, then restated without the mark",
			"important pre-existing internal/b.go: the error is swallowed", "important internal/b.go: the error is swallowed"},
		{"unmarked, then restated with the mark",
			"important internal/b.go: the error is swallowed", "important pre-existing internal/b.go: The error  is swallowed"},
	} {
		t.Run("AC-2 "+c.name, func(t *testing.T) {
			t.Parallel()
			parse := func(v string) Finding {
				f, err := ParseFinding(v)
				if err != nil {
					t.Fatalf("%q: %v", v, err)
				}
				return f
			}
			var record Record
			two, one := 2, 1
			record.AddReview(Review{Gate: GateDesignReview, Role: "architect", Verdict: VerdictBlock, Important: &two,
				Findings: []Finding{parse(c.first), parse("important internal/a.go: the zero case is not handled")}}, at)
			record.AddReview(Review{Gate: GateDesignReview, Role: "architect", Verdict: VerdictBlock, Important: &one,
				Findings: []Finding{parse(c.second)}}, at)
			if converges, _, _ := record.Converges(1); converges {
				t.Errorf("AC-2 a block restating %q as %q is judged converging", c.first, c.second)
			}
		})
	}
}

// ------------------------------------------------------------------ AC-7

// cvCounts is one round's important findings, as AC-7 sorts them.
type cvCounts struct {
	Round       int `json:"round"`
	New         int `json:"new"`
	Repeated    int `json:"repeated"`
	PreExisting int `json:"pre_existing"`
	NotListed   int `json:"not_listed"`
}

// cvReviewer is one reviewer at one gate, as AC-7 gives it.
type cvReviewer struct {
	Gate     string     `json:"gate"`
	Role     string     `json:"role"`
	Rounds   int        `json:"rounds"`
	Approved bool       `json:"approved"`
	ByRound  []cvCounts `json:"by_round"`
}

// cvReviewerRounds is (*Record).ReviewerRounds(), the one place AC-7's figures
// are worked out (D-4), asked for through the method set so that this package
// compiles before it is written, and read as JSON: it takes nothing, and its
// one result is the list `sdlc trace --json` prints as reviewers, an entry for
// each reviewer name at each gate with reviews on the record.
func cvReviewerRounds(t *testing.T, r *Record) []cvReviewer {
	t.Helper()
	m := reflect.ValueOf(r).MethodByName("ReviewerRounds")
	if !m.IsValid() {
		t.Fatal("AC-7 Record has no ReviewerRounds method: the figures are worked out in one place, beside Converges, " +
			"as func (r *Record) ReviewerRounds() with one result that marshals as trace's reviewers")
	}
	if m.Type().NumIn() != 0 || m.Type().NumOut() != 1 {
		t.Fatalf("AC-7 ReviewerRounds is %s, want a method that takes nothing and returns one value", m.Type())
	}
	raw, err := json.Marshal(m.Call(nil)[0].Interface())
	if err != nil {
		t.Fatal(err)
	}
	var out []cvReviewer
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("AC-7 ReviewerRounds' result does not read as a list of reviewers: %v\n%s", err, raw)
	}
	return out
}

// cvBuilt is a record built as review add builds one, a minute a review.
type cvBuilt struct {
	r  *Record
	at time.Time
}

func newCvBuilt() *cvBuilt {
	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	return &cvBuilt{r: NewRecord("US-1", at), at: at}
}

// review records one review. important is --important, given where above 0.
func (b *cvBuilt) review(g Gate, role string, v Verdict, important int, findings ...Finding) *cvBuilt {
	b.at = b.at.Add(time.Minute)
	rev := Review{Gate: g, Role: role, Verdict: v, Findings: findings}
	if important > 0 {
		rev.Important = &important
	}
	b.r.AddReview(rev, b.at)
	return b
}

// cvF is a finding, marked pre-existing where marked, the mark given through
// the finding's JSON.
func cvF(t *testing.T, importance, path, text string, marked bool) Finding {
	t.Helper()
	doc := map[string]any{"importance": importance, "path": path, "text": text}
	if marked {
		doc["pre_existing"] = true
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var f Finding
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// cvExpect fails for each reviewer of want that got does not give as it is,
// and when got gives more.
func cvExpect(t *testing.T, got, want []cvReviewer) {
	t.Helper()
	for _, w := range want {
		i := slices.IndexFunc(got, func(r cvReviewer) bool { return r.Gate == w.Gate && r.Role == w.Role })
		if i < 0 {
			t.Errorf("AC-7 no entry for %s at %s: %+v", w.Role, w.Gate, got)
			continue
		}
		if g := got[i]; g.Rounds != w.Rounds || g.Approved != w.Approved || !slices.Equal(g.ByRound, w.ByRound) {
			t.Errorf("AC-7 %s at %s is %+v, want %+v", w.Role, w.Gate, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("AC-7 %d entries, want %d: %+v", len(got), len(want), got)
	}
}

// AC-7 and D-4: each round's important findings are repeated where they repeat
// one of the same name's earlier rounds at the gate, by path and folded text or
// by naming its id, else pre-existing where marked, else new; a count with
// nothing listed is not listed; nits are not counted, whether new, repeated or
// marked; another reviewer's finding, or another gate's, is not one to repeat;
// an arbiter is a name of its own (D-5).
func TestAC7EachRoundsImportantFindingsAreNewRepeatedPreExistingOrNotListed(t *testing.T) {
	t.Parallel()
	const imp, nit = FindingImportant, FindingNit
	b := newCvBuilt().
		review(GateDesignReview, "architect", VerdictBlock, 3,
			cvF(t, imp, "internal/a.go", "the zero case is not handled", false), // F-1 new
			cvF(t, imp, "internal/c.go", "the total overflows", false),          // F-2 new
			cvF(t, imp, "internal/b.go", "the error is swallowed", true),        // F-3 pre-existing
			cvF(t, nit, "internal/c.go", "a long line", false),                  // F-4 a nit
			cvF(t, nit, "internal/g.go", "a comment restates the code", true)).  // F-5 a marked nit
		review(GateDesignReview, "security", VerdictBlock, 1,
			cvF(t, imp, "internal/a.go", "the zero case is not handled", false)). // another name: new
		review(GateDesignReview, "architect", VerdictBlock, 6,
			cvF(t, imp, "internal/a.go", "The zero case   is NOT handled", false), // F-1 again, folded
			cvF(t, imp, "internal/b.go", "the error is swallowed", false),         // F-3 again, unmarked
			cvF(t, imp, "internal/c.go", "F-2 is still there", true),              // names F-2, marked: repeated
			cvF(t, imp, "internal/e.go", "a defect the second plan brought", false),
			cvF(t, imp, "internal/d.go", "the lock is never released", true),
			cvF(t, imp, "internal/f.go", "the file is never closed", true),
			cvF(t, nit, "internal/c.go", "a long line", false),         // F-4 again: a nit, not counted
			cvF(t, nit, "internal/h.go", "a name says nothing", true)). // a marked nit, not counted
		review(GateDesignReview, "architect", VerdictApprove, 0).
		review(GateVerifierReview, "verifier", VerdictBlock, 2).
		review(GateVerifierReview, "verifier", VerdictApprove, 0).
		review(GateCodeReview, "security", VerdictBlock, 1,
			cvF(t, imp, "internal/a.go", "the zero case is not handled", false)). // another gate: new
		review(GateCodeReview, "code-reviewer", VerdictBlock, 1,
			cvF(t, imp, "internal/h.go", "the lock is held across the call", false)).
		review(GateCodeReview, "security", VerdictApprove, 0).
		review(GateCodeReview, "code-reviewer", VerdictBlock, 1,
			cvF(t, imp, "", "F-1 is still open", false)).
		review(GateCodeReview, "code-reviewer-arbiter", VerdictApprove, 0)
	cvExpect(t, cvReviewerRounds(t, b.r), []cvReviewer{
		{"design_review", "architect", 3, true, []cvCounts{{1, 2, 0, 1, 0}, {2, 1, 3, 2, 0}, {3, 0, 0, 0, 0}}},
		{"design_review", "security", 1, false, []cvCounts{{1, 1, 0, 0, 0}}},
		{"verifier_review", "verifier", 2, true, []cvCounts{{1, 0, 0, 0, 2}, {2, 0, 0, 0, 0}}},
		{"code_review", "security", 2, true, []cvCounts{{1, 1, 0, 0, 0}, {2, 0, 0, 0, 0}}},
		{"code_review", "code-reviewer", 2, false, []cvCounts{{1, 1, 0, 0, 0}, {2, 0, 1, 0, 0}}},
		{"code_review", "code-reviewer-arbiter", 1, true, []cvCounts{{1, 0, 0, 0, 0}}},
	})
}

// AC-7 and D-5: the rounds it took to approve are the round of the name's
// latest review where that is not a block, and otherwise it has not approved:
// an approve a later block overturned is no approval, and a review again after
// an approve is a round the story paid for. A record with no review has none.
func TestAC7TheRoundsToApproveAreTheLatestReviewsWhereItIsNotABlock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		b    *cvBuilt
		want []cvReviewer
	}{
		{"AC-7 an approve, then a block", newCvBuilt().
			review(GateCodeReview, "code-reviewer", VerdictApprove, 0).
			review(GateCodeReview, "code-reviewer", VerdictBlock, 1, cvF(t, FindingImportant, "a.go", "the case is wrong", false)),
			[]cvReviewer{{"code_review", "code-reviewer", 2, false, []cvCounts{{1, 0, 0, 0, 0}, {2, 1, 0, 0, 0}}}}},
		{"AC-7 an approve, then another", newCvBuilt().
			review(GateCodeReview, "code-reviewer", VerdictApprove, 0).
			review(GateCodeReview, "code-reviewer", VerdictApprove, 0),
			[]cvReviewer{{"code_review", "code-reviewer", 2, true, []cvCounts{{1, 0, 0, 0, 0}, {2, 0, 0, 0, 0}}}}},
		{"AC-7 a block, an approve, then a block", newCvBuilt().
			review(GateDesignReview, "architect", VerdictBlock, 1, cvF(t, FindingImportant, "a.go", "x", false)).
			review(GateDesignReview, "architect", VerdictApprove, 0).
			review(GateDesignReview, "architect", VerdictBlock, 1, cvF(t, FindingImportant, "a.go", "x", false)),
			[]cvReviewer{{"design_review", "architect", 3, false, []cvCounts{{1, 1, 0, 0, 0}, {2, 0, 0, 0, 0}, {3, 0, 1, 0, 0}}}}},
		{"AC-7 a note is not a block", newCvBuilt().
			review(GateDesignReview, "human-advocate", VerdictNote, 0),
			[]cvReviewer{{"design_review", "human-advocate", 1, true, []cvCounts{{1, 0, 0, 0, 0}}}}},
		{"AC-7 no review", newCvBuilt(), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cvExpect(t, cvReviewerRounds(t, c.b.r), c.want)
		})
	}
}

// AC-7: worked out as the record is read, and written nowhere: asking for the
// figures leaves the record as it was.
func TestAC7TheFiguresLeaveTheRecordAsItWas(t *testing.T) {
	t.Parallel()
	b := newCvBuilt().
		review(GateDesignReview, "architect", VerdictBlock, 1, cvF(t, FindingImportant, "a.go", "x", true)).
		review(GateDesignReview, "architect", VerdictApprove, 0)
	before, err := json.Marshal(b.r)
	if err != nil {
		t.Fatal(err)
	}
	if got := cvReviewerRounds(t, b.r); len(got) != 1 {
		t.Errorf("AC-7 %d entries for one reviewer at one gate: %+v", len(got), got)
	}
	after, err := json.Marshal(b.r)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("AC-7 asking for the figures changed the record:\n%s\n%s", before, after)
	}
}
