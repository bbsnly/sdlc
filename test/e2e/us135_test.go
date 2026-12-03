package e2e

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// US-135 AC-8. Through the real binary and the plugin's launcher, in a story's
// worktree of a real git repository: the architect records a block at the
// design review with one finding marked pre-existing (AC-2), `sdlc review list`
// and `sdlc finding list` show the mark, a mark misspelt is refused and records
// nothing, and once the architect approves, `sdlc trace US-001` and `sdlc trace
// --all` give its rounds and, for each, the important findings that were new,
// repeated or marked pre-existing (AC-7). Every command is put to the hook
// first. The figures are read through --json's reviewers, as internal/cli's
// us135_test.go reads them, and the words through the line that names the
// architect.

// cv8Reviewer is one reviewer at one gate in a trace's reviewers.
type cv8Reviewer struct {
	Gate     string `json:"gate"`
	Role     string `json:"role"`
	Rounds   int    `json:"rounds"`
	Approved bool   `json:"approved"`
	ByRound  []struct {
		Round       int `json:"round"`
		New         int `json:"new"`
		Repeated    int `json:"repeated"`
		PreExisting int `json:"pre_existing"`
		NotListed   int `json:"not_listed"`
	} `json:"by_round"`
}

// cv8Architect is the architect's entry at the design review, and whether there is one.
func cv8Architect(reviewers []cv8Reviewer) (cv8Reviewer, bool) {
	i := slices.IndexFunc(reviewers, func(r cv8Reviewer) bool { return r.Gate == "design_review" && r.Role == "architect" })
	if i < 0 {
		return cv8Reviewer{}, false
	}
	return reviewers[i], true
}

// cv8Figures fails unless the architect is given as approved in 2 rounds, the
// first with 1 new, 1 repeated of none, and 1 pre-existing, the second with none.
func cv8Figures(t *testing.T, what string, reviewers []cv8Reviewer) {
	t.Helper()
	a, ok := cv8Architect(reviewers)
	if !ok {
		t.Errorf("AC-8 %s gives no reviewers entry for the architect at the design review: %+v", what, reviewers)
		return
	}
	if a.Rounds != 2 || !a.Approved || len(a.ByRound) != 2 {
		t.Fatalf("AC-8 %s gives the architect %+v, want approved in 2 rounds", what, a)
	}
	if r := a.ByRound[0]; r.Round != 1 || r.New != 1 || r.Repeated != 0 || r.PreExisting != 1 || r.NotListed != 0 {
		t.Errorf("AC-8 %s gives the architect's first round as %+v, want 1 new and 1 pre-existing", what, r)
	}
	if r := a.ByRound[1]; r.Round != 2 || r.New != 0 || r.Repeated != 0 || r.PreExisting != 0 || r.NotListed != 0 {
		t.Errorf("AC-8 %s gives the architect's second round as %+v, want none", what, r)
	}
}

// cv8Line fails unless the one line of text that names the architect at the
// design review says it approved in 2 rounds, with 1 new and 1 pre-existing.
func cv8Line(t *testing.T, what, text string) {
	t.Helper()
	var found []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, "design_review") && regexp.MustCompile(`(^|[^-\w])architect($|[^-\w])`).MatchString(line) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("AC-8 %s has %d lines for the architect at the design review, want 1:\n%s", what, len(found), text)
	}
	for _, want := range []string{"approved in 2 rounds", "1 new", "1 pre-existing"} {
		if !strings.Contains(found[0], want) {
			t.Errorf("AC-8 %s does not say %q of the architect: %q", what, want, found[0])
		}
	}
	if strings.Contains(found[0], "not approved") {
		t.Errorf("AC-8 %s says the architect has not approved: %q", what, found[0])
	}
}

func TestAC8APreExistingFindingIsRecordedListedAndCountedByTraceInTheSandbox(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	main, tree := sb.repo, sb.tree()
	sb.works(t, main, "", "", "start")
	for gate := sb.nextGate(t); gate != string(model.GateDesignReview); gate = sb.nextGate(t) {
		if gate == "" {
			t.Fatal("the story passed its last gate without stopping at the design review")
		}
		sb.worksGate(t, model.Gate(gate))
	}

	t.Run("AC-8 a misspelt mark is refused and records nothing", func(t *testing.T) {
		before, reviews := rpStored(t, sb)
		r := sb.does(t, tree, "architect", "# architect\n", "review", "add", "design_review", "architect", "block",
			"--important", "1", "--finding", "important Pre-existing invoice.go: the total is not rounded")
		if r.code == 0 || !strings.Contains(r.stderr, "SDLC-E0034") {
			t.Errorf("AC-8 a misspelt mark: exit %d, want a refusal with SDLC-E0034\n%s%s", r.code, r.stdout, r.stderr)
		}
		if after, afterReviews := rpStored(t, sb); after != before || !slices.Equal(afterReviews, reviews) {
			t.Error("AC-8 the refused review changed the record or left a review")
		}
	})

	sb.works(t, tree, "architect", "# architect\n\nOne defect, and one that was there before.\n",
		"review", "add", "design_review", "architect", "block", "--important", "2",
		"--finding", "important invoice.go: the zero case is not handled",
		"--finding", "important pre-existing invoice.go: the total is not rounded")

	t.Run("AC-8 review list and finding list show the mark", func(t *testing.T) {
		list := sb.works(t, tree, "", "", "review", "list", "--gate", "design_review")
		row := ""
		for line := range strings.SplitSeq(list, "\n") {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "design_review" && f[1] == "architect" {
				row = line
			}
		}
		if !strings.Contains(row, "pre-existing") || !strings.Contains(row, "F-2") || strings.Contains(row, "F-1") {
			t.Errorf("AC-8 review list's row for the architect does not name F-2, and only F-2, as pre-existing: %q\n%s", row, list)
		}
		var listed struct {
			Reviews []struct {
				Gate        string   `json:"gate"`
				Role        string   `json:"role"`
				PreExisting []string `json:"pre_existing"`
			} `json:"reviews"`
		}
		raw := sb.works(t, tree, "", "", "review", "list", "--gate", "design_review", "--json")
		if err := json.Unmarshal([]byte(raw), &listed); err != nil {
			t.Fatalf("review list --json printed something that is not JSON: %v\n%s", err, raw)
		}
		i := slices.IndexFunc(listed.Reviews, func(r struct {
			Gate        string   `json:"gate"`
			Role        string   `json:"role"`
			PreExisting []string `json:"pre_existing"`
		}) bool {
			return r.Role == "architect"
		})
		if i < 0 || !slices.Equal(listed.Reviews[i].PreExisting, []string{"F-2"}) {
			t.Errorf("AC-8 review list --json does not give the architect pre_existing [F-2]:\n%s", raw)
		}
		var found struct {
			Findings []struct {
				ID          string `json:"id"`
				Path        string `json:"path"`
				Text        string `json:"text"`
				PreExisting bool   `json:"pre_existing"`
			} `json:"findings"`
		}
		raw = sb.works(t, tree, "", "", "finding", "list", "--gate", "design_review", "--role", "architect", "--json")
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			t.Fatalf("finding list --json printed something that is not JSON: %v\n%s", err, raw)
		}
		if len(found.Findings) != 2 || found.Findings[0].PreExisting || !found.Findings[1].PreExisting ||
			found.Findings[1].Path != "invoice.go" || found.Findings[1].Text != "the total is not rounded" {
			t.Errorf("AC-8 finding list --json gives %+v, want F-2 alone marked, with its path and its text", found.Findings)
		}
	})

	sb.works(t, tree, "architect", "# architect\n\nBoth are fixed.\n", "review", "add", "design_review", "architect", "approve")

	t.Run("AC-8 trace gives the architect's rounds and the counts of each", func(t *testing.T) {
		cv8Line(t, "sdlc trace US-001", sb.works(t, tree, "", "", "trace", "US-001"))
		var doc struct {
			Reviewers []cv8Reviewer `json:"reviewers"`
		}
		raw := sb.works(t, tree, "", "", "trace", "US-001", "--json")
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatalf("trace --json printed something that is not JSON: %v\n%s", err, raw)
		}
		cv8Figures(t, "sdlc trace US-001 --json", doc.Reviewers)

		cv8Line(t, "sdlc trace --all", sb.works(t, tree, "", "", "trace", "--all"))
		var all struct {
			Stories []struct {
				Story     string        `json:"story"`
				Reviewers []cv8Reviewer `json:"reviewers"`
			} `json:"stories"`
		}
		raw = sb.works(t, tree, "", "", "trace", "--all", "--json")
		if err := json.Unmarshal([]byte(raw), &all); err != nil {
			t.Fatalf("trace --all --json printed something that is not JSON: %v\n%s", err, raw)
		}
		if len(all.Stories) != 1 || all.Stories[0].Story != "US-001" {
			t.Fatalf("AC-8 trace --all --json gives %d stories, want US-001 alone:\n%s", len(all.Stories), raw)
		}
		cv8Figures(t, "sdlc trace --all --json", all.Stories[0].Reviewers)
	})
}
