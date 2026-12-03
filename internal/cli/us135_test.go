package cli

// US-135, the command's share: `sdlc review add` takes a finding marked
// `pre-existing` (AC-2), keeps the mark on the record and shows it in `sdlc
// review list` (D-3), `sdlc finding list`, `sdlc status` and the docs; the mark
// lifts nothing, so a marked finding in a file the story changes still cannot be
// referred (THREATS T-2). `sdlc trace <ID>` and `sdlc trace --all` give, for each
// reviewer and gate, the rounds it took to approve and, round by round, its
// important findings that were new, repeated or marked pre-existing (AC-7,
// D-4 to D-6), worked out from the record as it is read.
//
// The rows name no symbol the story has still to write: the mark and the
// figures are read through the JSON the commands print, as `pre_existing` on a
// finding, `pre_existing` (the marked findings' ids) on a row of review list,
// and `reviewers` on a trace, each with gate, role, rounds, approved and
// by_round (round, new, repeated, pre_existing, not_listed).
//
// Helpers carry a cv prefix.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/model"
)

// cvBadArgument is the code a finding that cannot be read is refused with (D-2).
const cvBadArgument = "SDLC-E0034"

// cvRecordFindings is each finding on the story's record, as JSON, by gate,
// role and id.
func cvRecordFindings(t *testing.T, root, story string) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", story, model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Reviews []struct {
			Gate     string           `json:"gate"`
			Role     string           `json:"role"`
			Findings []map[string]any `json:"findings"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, r := range doc.Reviews {
		for _, f := range r.Findings {
			id, _ := f["id"].(string)
			out[r.Gate+" "+r.Role+" "+id] = f
		}
	}
	return out
}

// cvRow is the line of `sdlc review list` for a gate and a role.
func cvRow(t *testing.T, out, gate, role string) string {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == gate && f[1] == role {
			return line
		}
	}
	t.Fatalf("sdlc review list has no row for %s %s:\n%s", gate, role, out)
	return ""
}

// cvListed is review list --json's pre_existing for each gate and role.
func cvListed(t *testing.T, r result) map[string][]string {
	t.Helper()
	var doc struct {
		Reviews []struct {
			Gate        string   `json:"gate"`
			Role        string   `json:"role"`
			PreExisting []string `json:"pre_existing"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("review list --json is not JSON: %v\n%s", err, r.stdout)
	}
	out := map[string][]string{}
	for _, row := range doc.Reviews {
		out[row.Gate+" "+row.Role] = row.PreExisting
	}
	return out
}

// AC-2 and D-3: the mark is kept on the finding, out of its text, and the row
// of review list ends with the ids of the reviewer's marked findings at the
// gate, every round's; a row with none reads as it did.
func TestAC2ReviewAddKeepsThePreExistingMarkAndReviewListShowsIt(t *testing.T) {
	t.Parallel()
	root := planned(t)
	fdMustReview(t, model.GateDesignReview, "architect", "block", "--important", "2", "--nits", "1",
		"--finding", "important internal/a.go: the zero case is not handled",
		"--finding", "important pre-existing internal/b.go: the error is swallowed",
		"--finding", "nit internal/c.go: a long line")
	fdMustReview(t, model.GateDesignReview, "security", "approve")

	findings := cvRecordFindings(t, root, "US-001")
	marked := findings["design_review architect F-2"]
	if marked == nil {
		t.Fatalf("AC-2 the record has no F-2 for the architect: %v", findings)
	}
	if marked["pre_existing"] != true || marked["path"] != "internal/b.go" || marked["text"] != "the error is swallowed" {
		t.Errorf("AC-2 the marked finding is kept as %v, want pre_existing true, its path and its text without the mark", marked)
	}
	for _, id := range []string{"F-1", "F-3"} {
		if f := findings["design_review architect "+id]; f == nil || f["pre_existing"] != nil {
			t.Errorf("AC-2 the unmarked %s is kept as %v", id, f)
		}
	}

	out := mustRun(t, "review", "list", "--gate", "design_review").stdout
	if row := cvRow(t, out, "design_review", "architect"); !strings.Contains(row, "pre-existing") || !strings.Contains(row, "F-2") ||
		strings.Contains(row, "F-1") || strings.Contains(row, "F-3") {
		t.Errorf("AC-2 the architect's row does not name F-2, and only F-2, as pre-existing: %q", row)
	}
	if row := cvRow(t, out, "design_review", "security"); strings.Contains(row, "pre-existing") {
		t.Errorf("AC-2 the row of a reviewer with no marked finding names one: %q", row)
	}
	listed := cvListed(t, mustRun(t, "review", "list", "--gate", "design_review", "--json"))
	if got := listed["design_review architect"]; !slices.Equal(got, []string{"F-2"}) {
		t.Errorf("AC-2 review list --json gives the architect pre_existing %v, want [F-2]", got)
	}
	if got := listed["design_review security"]; len(got) != 0 {
		t.Errorf("AC-2 review list --json gives security pre_existing %v, want none", got)
	}

	// A later round's marked finding joins the first's.
	fdMustReview(t, model.GateDesignReview, "architect", "block", "--important", "1",
		"--finding", "important pre-existing internal/d.go: the lock is never released")
	out = mustRun(t, "review", "list", "--gate", "design_review").stdout
	if row := cvRow(t, out, "design_review", "architect"); !strings.Contains(row, "F-2") || !strings.Contains(row, "F-4") {
		t.Errorf("AC-2 the architect's row does not name F-2 and F-4 after its second round: %q", row)
	}
	listed = cvListed(t, mustRun(t, "review", "list", "--gate", "design_review", "--json"))
	if got := listed["design_review architect"]; !slices.Equal(got, []string{"F-2", "F-4"}) {
		t.Errorf("AC-2 review list --json gives the architect pre_existing %v, want [F-2 F-4]", got)
	}
}

// AC-2 and D-3: finding list, status and their --json carry the mark on the
// marked finding, and on no other.
func TestAC2FindingListAndStatusCarryThePreExistingMark(t *testing.T) {
	t.Parallel()
	planned(t)
	fdMustReview(t, model.GateDesignReview, "architect", "block", "--important", "2",
		"--finding", "important internal/a.go: the zero case is not handled",
		"--finding", "important pre-existing internal/b.go: the error is swallowed")

	text := mustRun(t, "finding", "list", "--gate", "design_review", "--role", "architect").stdout
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.Contains(line, "F-2") && !strings.Contains(line, "pre-existing"):
			t.Errorf("AC-2 finding list does not mark F-2 pre-existing: %q", line)
		case strings.Contains(line, "F-1") && strings.Contains(line, "pre-existing"):
			t.Errorf("AC-2 finding list marks F-1 pre-existing: %q", line)
		}
	}
	if !strings.Contains(text, "F-2") {
		t.Fatalf("AC-2 finding list does not list F-2:\n%s", text)
	}

	type info struct {
		Gate        string `json:"gate"`
		Role        string `json:"role"`
		ID          string `json:"id"`
		Text        string `json:"text"`
		PreExisting *bool  `json:"pre_existing"`
	}
	check := func(what string, findings []info) {
		t.Helper()
		seen := 0
		for _, f := range findings {
			if f.Gate != "design_review" || f.Role != "architect" {
				continue
			}
			seen++
			switch f.ID {
			case "F-2":
				if f.PreExisting == nil || !*f.PreExisting || strings.Contains(f.Text, "pre-existing") {
					t.Errorf("AC-2 %s gives F-2 pre_existing %v and text %q", what, f.PreExisting, f.Text)
				}
			default:
				if f.PreExisting != nil {
					t.Errorf("AC-2 %s gives the unmarked %s pre_existing %v", what, f.ID, *f.PreExisting)
				}
			}
		}
		if seen != 2 {
			t.Errorf("AC-2 %s lists %d of the architect's findings, want 2", what, seen)
		}
	}
	check("finding list --json", decode[struct {
		Findings []info `json:"findings"`
	}](t, mustRun(t, "finding", "list", "--gate", "design_review", "--role", "architect", "--json")).Findings)
	check("status --json", decode[struct {
		Findings []info `json:"findings"`
	}](t, mustRun(t, "status", "--json")).Findings)
	if out := mustRun(t, "status").stdout; strings.Contains(out, "the error is swallowed") && !strings.Contains(out, "pre-existing") {
		t.Errorf("AC-2 status shows the marked finding without its mark:\n%s", out)
	}
}

// AC-2: --needs-test-change takes the finding in the form --finding does, the
// mark included, and keeps both marks.
func TestAC2NeedsTestChangeTakesThePreExistingMarkToo(t *testing.T) {
	t.Parallel()
	root := planned(t)
	fdMustReview(t, model.GateDesignReview, "architect", "block", "--important", "1",
		"--needs-test-change", "important pre-existing internal/a_test.go: the zero row expects the old total")
	f := cvRecordFindings(t, root, "US-001")["design_review architect F-1"]
	if f == nil || f["pre_existing"] != true || f["needs_test_change"] != true || f["path"] != "internal/a_test.go" {
		t.Errorf("AC-2 the finding given with --needs-test-change and the mark is kept as %v", f)
	}
}

// D-2: a mark misspelt is refused with the code for an argument that cannot be
// read, whose words show the mark as it is written, and nothing is recorded.
func TestAC2AMisspeltMarkIsRefusedWithTheArgumentCodeAndRecordsNothing(t *testing.T) {
	t.Parallel()
	root := planned(t)
	beforeRecord, beforeReviews := rpRecordFile(t, root)
	for _, value := range []string{
		"important Pre-existing internal/b.go: the error is swallowed",
		"important preexisting internal/b.go: the error is swallowed",
		"important pre_existing: the reason is not checked",
	} {
		t.Run("AC-2 "+value, func(t *testing.T) {
			r := fdReview(t, model.GateDesignReview, "architect", "block", "--important", "1", "--finding", value)
			if r.code == 0 {
				t.Fatalf("recorded:\n%s", r.stdout)
			}
			if !strings.Contains(r.stderr, cvBadArgument) || !strings.Contains(r.stderr, "pre-existing") {
				t.Errorf("the refusal is not %s showing the mark as written:\n%s", cvBadArgument, r.stderr)
			}
			fdUnchanged(t, root, beforeRecord, beforeReviews)
		})
	}
}

// THREATS T-2 and AC-2's scout rule: the mark keeps the finding's path, so a
// marked finding about a file the story changes is refused a referral, and is
// fixed or declined in the story as any other is.
func TestAC2APreExistingFindingInAFileTheStoryChangesCannotBeReferred(t *testing.T) {
	t.Parallel()
	root := startedAt(t, model.GateCodeReview)
	writeFile(t, root, "internal/billing.go", "package internal\n\nfunc Bill() {}\n")
	fdMustReview(t, model.GateCodeReview, "code-reviewer", "approve", "--nits", "2",
		"--finding", "nit pre-existing internal/billing.go: the name says nothing",
		"--finding", "nit pre-existing docs/elsewhere.md: a stale sentence on another page")
	beforeRecord, beforeReviews := rpRecordFile(t, root)
	r := fdClose(t, model.GateCodeReview, "code-reviewer", "F-1", "--referred", "--reason", "it was there before the story")
	if r.code == 0 {
		t.Fatalf("AC-2 a pre-existing finding in a file the story changes was referred:\n%s", r.stdout)
	}
	if !strings.Contains(r.stderr, fdReferredCode) {
		t.Errorf("AC-2 the refusal is not %s:\n%s", fdReferredCode, r.stderr)
	}
	fdUnchanged(t, root, beforeRecord, beforeReviews)
	fdMustClose(t, model.GateCodeReview, "code-reviewer", "F-1", "--declined", "--reason", "the name is the domain's word")
	// Outside the story's files the mark changes nothing either: it can be referred.
	fdMustClose(t, model.GateCodeReview, "code-reviewer", "F-2", "--referred", "--reason", "another page, and it cannot wait")
}

// AC-2: what review add says of --finding shows the mark, and so does the page
// that documents it; AC-7: the trace's page names the figures.
func TestAC2AC7TheHelpAndTheCommandsPageShowTheMarkAndTheFigures(t *testing.T) {
	t.Parallel()
	gitProjectInitialised(t)
	if help := mustRun(t, "review", "add", "--help").stdout; !strings.Contains(help, "pre-existing") {
		t.Errorf("AC-2 sdlc review add --help does not show the pre-existing mark:\n%s", help)
	}
	for _, c := range []struct {
		section string
		words   []string
	}{
		{"`sdlc review add", []string{"pre-existing"}},
		{"`sdlc review list`", []string{"pre-existing", "pre_existing"}},
		{"`sdlc trace`", []string{"pre-existing", "repeated", "new", "not approved", "reviewers"}},
	} {
		section := us131Section(t, c.section)
		for _, word := range c.words {
			if !strings.Contains(section, word) {
				t.Errorf("AC-2 AC-7 the %s section of docs/commands.md does not say %q", c.section, word)
			}
		}
	}
}

// ------------------------------------------------------------------ AC-7

// cvFinding is a finding as a review lists it.
func cvFinding(importance, path, text string) model.Finding {
	return model.Finding{Importance: importance, Path: path, Text: text}
}

// cvReview records a review on a hand-built record, numbered and with its
// rounds as review add gives them.
func cvReview(g *gateRecord, gate model.Gate, role string, v model.Verdict, important int, d time.Duration, findings ...model.Finding) {
	rev := model.Review{Gate: gate, Role: role, Verdict: v, Findings: findings}
	if important > 0 {
		rev.Important = &important
	}
	g.r.AddReview(rev, at(d))
	g.r.Append(model.EventReview, model.ReviewEvent(gate, role, v), at(d))
}

// cvMark marks findings pre-existing on a saved record, by "gate role id", as
// review add keeps the mark: the record is written as JSON, and the mark is read
// back through it.
func cvMark(t *testing.T, root, story string, marks ...string) {
	t.Helper()
	path := filepath.Join(root, ".sdlc", "stories", story, model.RecordFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	reviews, _ := doc["reviews"].([]any)
	done := 0
	for _, r := range reviews {
		rev, _ := r.(map[string]any)
		findings, _ := rev["findings"].([]any)
		gate, _ := rev["gate"].(string)
		role, _ := rev["role"].(string)
		for _, f := range findings {
			finding, _ := f.(map[string]any)
			id, _ := finding["id"].(string)
			if slices.Contains(marks, gate+" "+role+" "+id) {
				finding["pre_existing"] = true
				done++
			}
		}
	}
	if done != len(marks) {
		t.Fatalf("marked %d of %v", done, marks)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, ".sdlc/stories/"+story+"/"+model.RecordFile, string(out))
}

// cvStory is T-5 with the reviews AC-7's figures are worked out from, each by
// hand, and its record as it was saved. By reviewer and gate:
//
//	architect at design_review, approved in 3 rounds
//	  round 1 (block): F-1 a.go new, F-2 c.go new, F-3 b.go marked, F-4 a nit
//	    -> 2 new, 0 repeated, 1 pre-existing
//	  round 2 (block): F-5 a.go F-1 in other case and spacing, F-6 b.go F-3
//	    without its mark, F-7 c.go marked and naming F-2, F-8 e.go new, F-9 d.go
//	    marked, F-10 f.go marked, F-11 a nit repeating F-4, F-12 a marked nit
//	    -> 1 new, 3 repeated, 2 pre-existing (a repeat is a repeat, marked or
//	    not; a nit is not counted, repeated or marked)
//	  round 3 (approve), nothing listed -> all 0
//	security at design_review, not approved after 1 round
//	  round 1 (block): F-1 a.go, the architect's F-1 word for word -> 1 new
//	    (another reviewer's finding is not this one's to repeat)
//	security at code_review, approved in 2 rounds
//	  round 1 (block): F-1 a.go, its own design_review F-1 word for word -> 1 new
//	    (another gate's finding is not this gate's to repeat)
//	  round 2 (approve) -> all 0
//	verifier at verifier_review, approved in 2 rounds
//	  round 1 (block): 2 important counted, none listed -> 2 not listed
//	  round 2 (approve) -> all 0
//	code-reviewer at code_review, not approved after 2 rounds
//	  round 1 (block): F-1 h.go new -> 1 new
//	  round 2 (block): F-2 with no path naming F-1 -> 1 repeated
//	code-reviewer-arbiter at code_review, approved in 1 round
func cvStory(t *testing.T) (root string, record []byte) {
	t.Helper()
	root = gitProjectInitialised(t)
	traceStories(t, root, "T-5")
	const imp, nit = model.FindingImportant, model.FindingNit
	g := newGateRecord("T-5").pass(model.GateDoR, time.Minute).pass(model.GateAnalysis, 2*time.Minute).
		pass(model.GateTestsFrozen, 3*time.Minute).pass(model.GatePlan, 4*time.Minute)
	cvReview(g, model.GateDesignReview, "architect", model.VerdictBlock, 3, 5*time.Minute,
		cvFinding(imp, "internal/a.go", "the zero case is not handled"),
		cvFinding(imp, "internal/c.go", "the total overflows"),
		cvFinding(imp, "internal/b.go", "the error is swallowed"),
		cvFinding(nit, "internal/c.go", "a long line"))
	cvReview(g, model.GateDesignReview, "security", model.VerdictBlock, 1, 6*time.Minute,
		cvFinding(imp, "internal/a.go", "the zero case is not handled"))
	cvReview(g, model.GateDesignReview, "architect", model.VerdictBlock, 6, 7*time.Minute,
		cvFinding(imp, "internal/a.go", "The zero case   is NOT handled"),
		cvFinding(imp, "internal/b.go", "the error is swallowed"),
		cvFinding(imp, "internal/c.go", "F-2 is still there"),
		cvFinding(imp, "internal/e.go", "a defect the plan's second version brought"),
		cvFinding(imp, "internal/d.go", "the lock is never released"),
		cvFinding(imp, "internal/f.go", "the file is never closed"),
		cvFinding(nit, "internal/c.go", "a long line"),
		cvFinding(nit, "internal/h.go", "a name says nothing"))
	cvReview(g, model.GateDesignReview, "architect", model.VerdictApprove, 0, 8*time.Minute)
	g.pass(model.GateDesignReview, 9*time.Minute).pass(model.GateImplementation, 10*time.Minute)
	verifierBlock := model.Review{Gate: model.GateVerifierReview, Role: "verifier", Verdict: model.VerdictBlock, Important: new(2)}
	g.r.AddReview(verifierBlock, at(11*time.Minute))
	g.r.Append(model.EventReview, model.ReviewEvent(model.GateVerifierReview, "verifier", model.VerdictBlock), at(11*time.Minute))
	cvReview(g, model.GateVerifierReview, "verifier", model.VerdictApprove, 0, 12*time.Minute)
	g.pass(model.GateVerification, 12*time.Minute).pass(model.GateVerifierReview, 13*time.Minute)
	cvReview(g, model.GateCodeReview, "security", model.VerdictBlock, 1, 14*time.Minute,
		cvFinding(imp, "internal/a.go", "the zero case is not handled"))
	cvReview(g, model.GateCodeReview, "code-reviewer", model.VerdictBlock, 1, 15*time.Minute,
		cvFinding(imp, "internal/h.go", "the lock is held across the call"))
	cvReview(g, model.GateCodeReview, "security", model.VerdictApprove, 0, 16*time.Minute)
	cvReview(g, model.GateCodeReview, "code-reviewer", model.VerdictBlock, 1, 17*time.Minute,
		cvFinding(imp, "", "F-1 is still open"))
	cvReview(g, model.GateCodeReview, "code-reviewer-arbiter", model.VerdictApprove, 0, 18*time.Minute)
	g.save(t, root)
	cvMark(t, root, "T-5", "design_review architect F-3", "design_review architect F-7",
		"design_review architect F-9", "design_review architect F-10", "design_review architect F-12")
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "T-5", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	return root, raw
}

// cvCounts is one round's important findings, as AC-7 sorts them.
type cvCounts struct {
	Round       int `json:"round"`
	New         int `json:"new"`
	Repeated    int `json:"repeated"`
	PreExisting int `json:"pre_existing"`
	NotListed   int `json:"not_listed"`
}

// cvReviewer is one reviewer at one gate in a trace's reviewers.
type cvReviewer struct {
	Gate     string     `json:"gate"`
	Role     string     `json:"role"`
	Rounds   int        `json:"rounds"`
	Approved bool       `json:"approved"`
	ByRound  []cvCounts `json:"by_round"`
}

// cvWant is cvStory's figures.
var cvWant = []cvReviewer{
	{"design_review", "architect", 3, true, []cvCounts{{1, 2, 0, 1, 0}, {2, 1, 3, 2, 0}, {3, 0, 0, 0, 0}}},
	{"design_review", "security", 1, false, []cvCounts{{1, 1, 0, 0, 0}}},
	{"verifier_review", "verifier", 2, true, []cvCounts{{1, 0, 0, 0, 2}, {2, 0, 0, 0, 0}}},
	{"code_review", "security", 2, true, []cvCounts{{1, 1, 0, 0, 0}, {2, 0, 0, 0, 0}}},
	{"code_review", "code-reviewer", 2, false, []cvCounts{{1, 1, 0, 0, 0}, {2, 0, 1, 0, 0}}},
	{"code_review", "code-reviewer-arbiter", 1, true, []cvCounts{{1, 0, 0, 0, 0}}},
}

// cvHolds fails for each reviewer of cvWant that reviewers does not give as it is.
func cvHolds(t *testing.T, what string, reviewers []cvReviewer) {
	t.Helper()
	for _, want := range cvWant {
		i := slices.IndexFunc(reviewers, func(r cvReviewer) bool { return r.Gate == want.Gate && r.Role == want.Role })
		if i < 0 {
			t.Errorf("AC-7 %s gives no reviewers entry for %s at %s: %+v", what, want.Role, want.Gate, reviewers)
			continue
		}
		got := reviewers[i]
		if got.Rounds != want.Rounds || got.Approved != want.Approved || !slices.Equal(got.ByRound, want.ByRound) {
			t.Errorf("AC-7 %s gives %s at %s as %+v, want %+v", what, want.Role, want.Gate, got, want)
		}
	}
	if len(reviewers) != len(cvWant) {
		t.Errorf("AC-7 %s gives %d reviewers entries, want %d: %+v", what, len(reviewers), len(cvWant), reviewers)
	}
}

// cvLine is the one line of lines that names role, as a word, and gate.
func cvLine(t *testing.T, what string, lines []string, gate, role string) string {
	t.Helper()
	word := regexp.MustCompile(`(^|[^-\w])` + regexp.QuoteMeta(role) + `($|[^-\w])`)
	var found []string
	for _, line := range lines {
		if strings.Contains(line, gate) && word.MatchString(line) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Errorf("AC-7 %s has %d lines for %s at %s, want 1:\n%s", what, len(found), role, gate, strings.Join(lines, "\n"))
		return ""
	}
	return found[0]
}

// cvSays fails unless line holds each phrase, a count as a whole number, and
// every phrase of the first round before every one of the second.
func cvSays(t *testing.T, what, line string, outcome string, rounds ...[]string) {
	t.Helper()
	if !strings.Contains(line, outcome) || (!strings.HasPrefix(outcome, "not ") && strings.Contains(line, "not approved")) {
		t.Errorf("AC-7 %s does not say %q: %q", what, outcome, line)
	}
	last := -1
	for i, phrases := range rounds {
		first, end := len(line), -1
		for _, p := range phrases {
			loc := regexp.MustCompile(`(^|\D)` + regexp.QuoteMeta(p) + `\b`).FindStringIndex(line)
			if loc == nil {
				t.Errorf("AC-7 %s does not give round %d's %q: %q", what, i+1, p, line)
				continue
			}
			first, end = min(first, loc[0]), max(end, loc[1])
		}
		if first < last {
			t.Errorf("AC-7 %s does not give round %d's counts after the round before's: %q", what, i+1, line)
		}
		last = end
	}
}

// cvCount is how many times phrase is in text, a count in it as a whole number.
func cvCount(text, phrase string) int {
	return len(regexp.MustCompile(`(^|\D)`+regexp.QuoteMeta(phrase)+`\b`).FindAllStringIndex(text, -1))
}

// cvSaysUnderTheRow fails unless text, what --all prints under a story's row,
// names every reviewer and gate of cvStory and gives each one's outcome and the
// counts that tell them apart. D-6 leaves --all one line for every reviewer of
// the story, or more, so which entry a phrase belongs to is held by --json.
func cvSaysUnderTheRow(t *testing.T, text string) {
	t.Helper()
	for _, name := range []string{"architect", "security", "verifier", "code-reviewer", "code-reviewer-arbiter",
		"design_review", "verifier_review", "code_review"} {
		if !strings.Contains(text, name) {
			t.Errorf("AC-7 sdlc trace --all does not name %s under T-5's row:\n%s", name, text)
		}
	}
	for phrase, want := range map[string]int{
		"approved in 3 rounds": 1, "approved in 2 rounds": 2, "approved in 1 round": 1,
		"not approved after 1 round": 1, "not approved after 2 rounds": 1,
		"3 repeated": 1, "2 pre-existing": 1, "2 not listed": 1,
	} {
		if got := cvCount(text, phrase); got != want {
			t.Errorf("AC-7 sdlc trace --all says %q %d times under T-5's row, want %d:\n%s", phrase, got, want, text)
		}
	}
}

// cvSaysAll is cvSays for every reviewer of cvStory, on lines.
func cvSaysAll(t *testing.T, what string, lines []string) {
	t.Helper()
	cvSays(t, what+", the architect at design_review", cvLine(t, what, lines, "design_review", "architect"),
		"approved in 3 rounds", []string{"2 new", "1 pre-existing"}, []string{"1 new", "3 repeated", "2 pre-existing"})
	cvSays(t, what+", security at design_review", cvLine(t, what, lines, "design_review", "security"),
		"not approved after 1 round", []string{"1 new"})
	cvSays(t, what+", the verifier", cvLine(t, what, lines, "verifier_review", "verifier"),
		"approved in 2 rounds", []string{"2 not listed"})
	security := cvLine(t, what, lines, "code_review", "security")
	cvSays(t, what+", security at code_review", security, "approved in 2 rounds", []string{"1 new"})
	if strings.Contains(security, "repeated") && !strings.Contains(security, "0 repeated") {
		t.Errorf("AC-7 %s counts security's code_review finding as a repeat of its design_review one: %q", what, security)
	}
	cvSays(t, what+", the code reviewer", cvLine(t, what, lines, "code_review", "code-reviewer"),
		"not approved after 2 rounds", []string{"1 new"}, []string{"1 repeated"})
	cvSays(t, what+", the code reviewer's arbiter", cvLine(t, what, lines, "code_review", "code-reviewer-arbiter"),
		"approved in 1 round", nil...)
}

// AC-7 and D-4 to D-6: sdlc trace <ID> gives each reviewer at each gate on a
// line of its own, after the reviews by gate, which stay as they were, and the
// same in --json's reviewers. The figures are worked out as the command reads:
// the record is not written.
func TestAC7TraceGivesEachReviewersRoundsAndItsNewRepeatedAndPreExistingFindings(t *testing.T) {
	t.Parallel()
	root, before := cvStory(t)

	text := mustRun(t, "trace", "T-5").stdout
	byGate := strings.Index(text, "reviews, by gate:")
	if byGate < 0 {
		t.Fatalf("AC-7 the reviews by gate are gone:\n%s", text)
	}
	for _, row := range []string{"design_review: 3 rounds, 3 blocks", "verifier_review: 2 rounds, 1 block", "code_review: 2 rounds, 3 blocks"} {
		if !strings.Contains(text, row) {
			t.Errorf("AC-7 the reviews by gate no longer say %q:\n%s", row, text)
		}
	}
	cvSaysAll(t, "sdlc trace T-5", strings.Split(text[byGate:], "\n"))

	doc := decode[struct {
		Reviews   []json.RawMessage `json:"reviews"`
		Reviewers []cvReviewer      `json:"reviewers"`
	}](t, mustRun(t, "trace", "T-5", "--json"))
	if len(doc.Reviews) != 3 {
		t.Errorf("AC-7 trace --json's reviews by gate are %d rows, want the 3 they were", len(doc.Reviews))
	}
	cvHolds(t, "sdlc trace T-5 --json", doc.Reviewers)

	after, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "T-5", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("AC-7 sdlc trace wrote the story's record")
	}
}

// AC-7 and D-6: sdlc trace --all gives the same, under each story's row, and
// in each row of --json; still without writing the record.
func TestAC7TraceAllGivesEachStorysReviewersUnderItsRow(t *testing.T) {
	t.Parallel()
	root, before := cvStory(t)

	text := mustRun(t, "trace", "--all").stdout
	var under []string
	in := false
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.HasPrefix(line, "T-5 "):
			in = true
		case in && (strings.HasPrefix(line, "median") || regexp.MustCompile(`^\S+-\d+ `).MatchString(line)):
			in = false
		case in:
			under = append(under, line)
		}
	}
	if len(under) == 0 {
		t.Fatalf("AC-7 sdlc trace --all has no row for T-5:\n%s", text)
	}
	if !strings.Contains(strings.Join(under, "\n"), "review rounds:") {
		t.Errorf("AC-7 T-5's second line, with its review rounds, is gone:\n%s", text)
	}
	cvSaysUnderTheRow(t, strings.Join(under, "\n"))

	doc := decode[struct {
		Stories []struct {
			Story        string         `json:"story"`
			ReviewRounds map[string]int `json:"review_rounds"`
			Reviewers    []cvReviewer   `json:"reviewers"`
		} `json:"stories"`
	}](t, mustRun(t, "trace", "--all", "--json"))
	i := slices.IndexFunc(doc.Stories, func(s struct {
		Story        string         `json:"story"`
		ReviewRounds map[string]int `json:"review_rounds"`
		Reviewers    []cvReviewer   `json:"reviewers"`
	}) bool {
		return s.Story == "T-5"
	})
	if i < 0 {
		t.Fatal("AC-7 trace --all --json has no row for T-5")
	}
	if got := doc.Stories[i].ReviewRounds; got["design_review"] != 3 || got["code_review"] != 2 {
		t.Errorf("AC-7 T-5's review_rounds are %v, want them as they were", got)
	}
	cvHolds(t, "sdlc trace --all --json", doc.Stories[i].Reviewers)

	after, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "T-5", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("AC-7 sdlc trace --all wrote the story's record")
	}
}

// AC-7 with AC-2, through the commands: findings recorded with review add are
// counted as trace reads them.
func TestAC7AReviewRecordedWithAMarkIsCountedByTrace(t *testing.T) {
	t.Parallel()
	planned(t)
	fdMustReview(t, model.GateDesignReview, "architect", "block", "--important", "2",
		"--finding", "important internal/a.go: the zero case is not handled",
		"--finding", "important pre-existing internal/b.go: the error is swallowed")
	fdMustReview(t, model.GateDesignReview, "architect", "approve")
	doc := decode[struct {
		Reviewers []cvReviewer `json:"reviewers"`
	}](t, mustRun(t, "trace", "US-001", "--json"))
	i := slices.IndexFunc(doc.Reviewers, func(r cvReviewer) bool { return r.Gate == "design_review" && r.Role == "architect" })
	if i < 0 {
		t.Fatalf("AC-7 trace --json gives no entry for the architect: %+v", doc.Reviewers)
	}
	want := cvReviewer{"design_review", "architect", 2, true, []cvCounts{{1, 1, 0, 1, 0}, {2, 0, 0, 0, 0}}}
	if got := doc.Reviewers[i]; got.Rounds != want.Rounds || got.Approved != want.Approved || !slices.Equal(got.ByRound, want.ByRound) {
		t.Errorf("AC-7 the architect is given as %+v, want %+v", got, want)
	}
}
