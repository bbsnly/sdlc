package store

// US-128 AC-4, AC-7 and AC-12, held where the one rule is: a review of the
// work or a person's approval stands across a rebase only where both sides
// hold, the story's own change the same and what came under it trunk's change
// alone (THREATS T-4). The rows through the commit gate, the stop and the hook
// hold the same end to end; these name the side that fails.

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// chLedger is ledger.go as trunk has it when the story is cut.
const chLedger = "package billing\n\n// one\n// two\n// three\n// four\n// five\n// six\n// seven\n// eight\n// nine\n// ten\n"

// chGuard is the story's own line in ledger.go: a line added, none changed.
const chGuard = "// the story's guard\n"

// chStory is a repository whose trunk holds ledger.go, and the story's own
// worktree with its change committed: the guard after "// seven", and
// refund.go. It gives the change as a review of it measured it.
func chStory(t *testing.T) (main, wt string, was Change) {
	t.Helper()
	main, _ = cpOneCheckout(t, `{"pre_commit_pause_tiers":["high"],"pre_commit_pause_paths":[]}`, "low")
	clWrite(t, filepath.Join(main, "ledger.go"), chLedger)
	cpCommit(t, main, "the ledger")
	wt = filepath.Join(main, ".sdlc", "worktrees", cpStory)
	cpGit(t, main, "worktree", "add", "--quiet", "-b", StoryBranch(cpStory), wt)
	clWrite(t, filepath.Join(wt, "ledger.go"), strings.Replace(chLedger, "// seven\n", "// seven\n"+chGuard, 1))
	clWrite(t, filepath.Join(wt, "refund.go"), "package billing\n\n// Refund is the story's.\n")
	cpCommit(t, wt, "the story")
	return main, wt, chMeasure(t, wt)
}

// chMeasure is the change as a command run in wt measures it now.
func chMeasure(t *testing.T, wt string) Change {
	t.Helper()
	c, err := cpOpen(t, wt).MeasureChange(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if c.Tree == "" {
		t.Fatal("precondition: the change has no tree")
	}
	return c
}

// chTrunkMoves is another story's commit on trunk: "// two" in ledger.go and
// README.md changed.
func chTrunkMoves(t *testing.T, main string) string {
	t.Helper()
	clWrite(t, filepath.Join(main, "ledger.go"), strings.Replace(chLedger, "// two\n", "// two, as trunk has it\n", 1))
	clWrite(t, filepath.Join(main, "README.md"), "readme, as trunk has it\n")
	return cpCommit(t, main, "another story")
}

// chRebased is a person's rebase of the story onto trunk, and, where edit is
// given, the story's commit amended so that rel is what edit makes of it.
func chRebased(t *testing.T, wt, rel string, edit func(string) string) {
	t.Helper()
	cpGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "rebase", "--quiet", "main")
	if edit == nil {
		return
	}
	body := cpGit(t, wt, "show", "HEAD:"+rel) + "\n"
	clWrite(t, filepath.Join(wt, rel), edit(body))
	cpGit(t, wt, "add", "-A")
	cpGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "--amend", "--no-edit")
}

// chJudged is what CarriesWork and ChangedSinceWork say of was and now.
func chJudged(t *testing.T, wt string, was, now Change, also ...string) (bool, []string) {
	t.Helper()
	s := cpOpen(t, wt)
	carries, err := s.CarriesWork(t.Context(), was, now, also...)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := s.ChangedSinceWork(t.Context(), was, now, also...)
	if err != nil {
		t.Fatal(err)
	}
	return carries, changed
}

// AC-4: a rebase that leaves the story's change line for line carries it, and
// names nothing as changed: what trunk changed in ledger.go and README.md is
// trunk's.
func TestAC4ALineForLineRebaseCarriesTheChange(t *testing.T) {
	t.Parallel()
	main, wt, was := chStory(t)
	tip := chTrunkMoves(t, main)
	chRebased(t, wt, "", nil)
	now := chMeasure(t, wt)
	if now.Base != tip || now.Base == was.Base {
		t.Fatalf("precondition: the base moved from %s to %s, want trunk's tip %s", was.Base, now.Base, tip)
	}
	if carries, changed := chJudged(t, wt, was, now); !carries || len(changed) != 0 {
		t.Errorf("a line-for-line rebase carries %v and names %q as changed; want carried and nothing", carries, changed)
	}
}

// AC-4 against T-4: each side alone fails one case. A line the story added,
// moved within its file, reads as the same -U0 lines, and only the second
// side sees that trunk's change no longer came alone; a line slipped into the
// story's own file is the first side's. Each names its file, and never
// README.md, which only trunk changed.
func TestAC4ARebaseThatChangesTheStorysChangeCarriesNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, rel string
		edit      func(string) string
	}{
		{"AC-4 the story's added line moved within its file", "ledger.go", func(body string) string {
			body = strings.Replace(body, chGuard, "", 1)
			return strings.Replace(body, "// nine\n", "// nine\n"+chGuard, 1)
		}},
		{"AC-4 a line slipped in after the rebase", "refund.go", func(body string) string {
			return body + "// a line nobody reviewed\n"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, was := chStory(t)
			chTrunkMoves(t, main)
			chRebased(t, wt, tc.rel, tc.edit)
			now := chMeasure(t, wt)
			if carries, changed := chJudged(t, wt, was, now); carries || !slices.Equal(changed, []string{tc.rel}) {
				t.Errorf("it carries %v and names %q as changed; want not carried, and %s alone", carries, changed, tc.rel)
			}
		})
	}
}

// AC-4 with red-team F-2: CODEMAP.md is kept in, so an edit to it alone after
// the reviews, with no rebase, is a change nobody reviewed. Left out by the
// caller, as the landing leaves it out for the bookkeeper's commit, it is not.
func TestAC4AnEditToTheCodeMapAloneCarriesNothingUnlessItIsLeftOut(t *testing.T) {
	t.Parallel()
	_, wt, was := chStory(t)
	clWrite(t, filepath.Join(wt, "CODEMAP.md"), "# Map\n\n- refund.go: what nobody reviewed\n")
	cpCommit(t, wt, "the map")
	now := chMeasure(t, wt)
	if carries, changed := chJudged(t, wt, was, now); carries || !slices.Equal(changed, []string{"CODEMAP.md"}) {
		t.Errorf("an edit to CODEMAP.md alone carries %v and names %q; want not carried, and CODEMAP.md", carries, changed)
	}
	if carries, changed := chJudged(t, wt, was, now, "CODEMAP.md"); !carries || len(changed) != 0 {
		t.Errorf("with CODEMAP.md left out it carries %v and names %q; want carried and nothing", carries, changed)
	}
}

// The loop's own directory is not the story's work: a change to it alone,
// committed on the story's branch, carries the change and names nothing.
func TestAChangeToTheLoopsDirectoryAloneIsNotTheStorysWork(t *testing.T) {
	t.Parallel()
	_, wt, was := chStory(t)
	clWrite(t, filepath.Join(wt, ".sdlc", "config.json"), cpConfig(`{"pre_commit_pause_tiers":["low"],"pre_commit_pause_paths":[]}`))
	cpCommit(t, wt, "the loop's configuration")
	now := chMeasure(t, wt)
	if carries, changed := chJudged(t, wt, was, now); !carries || len(changed) != 0 {
		t.Errorf("a change to .sdlc/ alone carries %v and names %q; want carried and nothing", carries, changed)
	}
}

// A backlog the story changed beyond its bookkeeping gives the change no base,
// so it is judged by its tree alone; its bookkeeping alone keeps the base.
func TestABacklogChangedBeyondItsBookkeepingGivesNoBase(t *testing.T) {
	t.Parallel()
	_, wt, was := chStory(t)
	clWrite(t, filepath.Join(wt, "user_stories.json"),
		`{"stories":[{"id":"`+cpStory+`","title":"A story","status":"done","risk_tier":"low","updated":"2026-01-01T00:00:00Z"}]}`+"\n")
	if got := chMeasure(t, wt); got.Base != was.Base {
		t.Errorf("a backlog changed in its bookkeeping alone gave base %q, want %q", got.Base, was.Base)
	}
	clWrite(t, filepath.Join(wt, "user_stories.json"), cpBacklog("high"))
	if got := chMeasure(t, wt); got.Base != "" {
		t.Errorf("a backlog changed beyond its bookkeeping gave base %q, want none", got.Base)
	}
}

// With no trunk to meet there is no base, and no error: the tree judges.
func TestAChangeWithNoTrunkToMeetHasNoBase(t *testing.T) {
	t.Parallel()
	_, wt, _ := chStory(t)
	c, err := cpOpen(t, wt).MeasureChange(t.Context(), "no-such-branch")
	if err != nil || c.Base != "" || c.Tree == "" {
		t.Errorf("MeasureChange against a trunk that is not there gave %+v, %v; want a tree, no base, no error", c, err)
	}
}

// The same tree carries whatever the bases; with a base or a tree missing
// nothing carries and nothing is named; an id that is not a full object id is
// an error, not an answer.
func TestCarriesWithoutBothSides(t *testing.T) {
	t.Parallel()
	_, wt, was := chStory(t)
	s := cpOpen(t, wt)
	if ok, err := s.Carries(t.Context(), Change{Tree: was.Tree}, Change{Tree: was.Tree}); !ok || err != nil {
		t.Errorf("the same tree gave %v, %v; want carried", ok, err)
	}
	for _, now := range []Change{{Tree: "other"}, {Base: was.Base}} {
		if ok, err := s.Carries(t.Context(), was, now); ok || err != nil {
			t.Errorf("Carries(%+v, %+v) gave %v, %v; want false and no error", was, now, ok, err)
		}
		if changed, err := s.ChangedSinceWork(t.Context(), was, now); changed != nil || err != nil {
			t.Errorf("ChangedSinceWork(%+v, %+v) gave %q, %v; want nothing", was, now, changed, err)
		}
	}
	if _, err := s.Carries(t.Context(), was, Change{Base: "HEAD", Tree: "HEAD~1"}); err == nil {
		t.Error("Carries of revision expressions gave no error")
	}
	if _, err := s.ChangedSinceWork(t.Context(), was, Change{Base: "--output=x", Tree: was.Tree}); err == nil {
		t.Error("ChangedSinceWork of an option gave no error")
	}
}
