package store

// Rows for store code outside US-070's criteria, written under the scout rule
// at its Gate 3 so that the module's coverage has headroom above
// thresholds.coverage_min: each holds a behaviour the store's own tests left
// to the cli's, which per-package coverage does not count here.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// The record is written by an indenter of its own and not json.MarshalIndent;
// a quote or a backslash inside a string is where such an indenter goes wrong.
func TestARecordWhoseTextHoldsQuotesAndBackslashesIsWrittenAsMarshalIndentWritesIt(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	r := model.NewRecord("A-1", fixedTime)
	text := `say "no" to C:\work\ and to a \" pair, and to {"a": [1, 2]}`
	r.AddReview(model.Review{Gate: model.GateDesignReview, Role: "architect", Verdict: model.VerdictBlock,
		Findings: []model.Finding{{Importance: model.FindingImportant, Text: text}}}, fixedTime)
	if err := s.SaveRecord(r); err != nil {
		t.Fatal(err)
	}
	dir, err := s.StoryDir("A-1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, recordFile))
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(want)+"\n" {
		t.Errorf("the record is written as\n%s\nwant\n%s", raw, want)
	}
	back, err := s.Record("A-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Reviews[0].Findings[0].Text; got != text {
		t.Errorf("the finding reads back as %q, want %q", got, text)
	}
}

// A copy of the store reads through the reads and the configurations it is
// given, and through its own where it is given none.
func TestACopyOfTheStoreReadsThroughWhatItIsGiven(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	if s.Reading(nil).Reads() != s.Reads() {
		t.Error("a copy given no reads does not keep the store's own")
	}
	shared := NewReads()
	if s.Reading(shared).Reads() != shared {
		t.Error("a copy given reads does not read through them")
	}
	var asked string
	c := s.ReadingConfigs(func(root string) (config.Config, error) {
		asked = root
		cfg := config.Default()
		cfg.Git.TrunkBranch = "trunk-of-" + filepath.Base(root)
		return cfg, nil
	})
	cfg, err := c.configAt(filepath.Join(s.root, "main"))
	if err != nil || asked != filepath.Join(s.root, "main") || cfg.Git.TrunkBranch != "trunk-of-main" {
		t.Errorf("the copy read %q as %q, %v; want the configuration it was given", asked, cfg.Git.TrunkBranch, err)
	}
}

// TryLockOn takes a free lock and refuses a held one at once, with
// ErrLockBusy; the lock is free again once it is released.
func TestTryLockOnTakesAFreeLockAndRefusesAHeldOneAtOnce(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	held, err := TryLockOn(root, "gate", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLockOn(root, "gate", nil); !errors.Is(err, ErrLockBusy) || err.Error() != "another sdlc command holds the loop's state" {
		t.Errorf("a held lock gives %v, want ErrLockBusy", err)
	}
	held.Release()
	again, err := TryLockOn(root, "gate", nil)
	if err != nil {
		t.Fatalf("a released lock is refused: %v", err)
	}
	again.Release()
}

// A story's run lock refuses a second gate or freeze of the same story at
// once, naming the first by its label only where it is one sdlc writes; another
// story's is its own; and an id that is not a story's is refused.
func TestAStorysRunLockRefusesASecondRunAtOnceNamingTheFirst(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	first, err := s.LockRun("US-001", RunGate)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	_, err = s.LockRun("US-001", RunFreeze)
	var e *sdlcerr.Error
	if !errors.As(err, &e) {
		t.Fatalf("a second run is not refused: %v", err)
	}
	pid := "(pid " + strconv.Itoa(os.Getpid())
	if e.Code != sdlcerr.StateUnwritable || e.What != "the configured commands of US-001 are already running" ||
		!strings.HasPrefix(e.Why, "`sdlc "+RunGate+" US-001` "+pid) || !strings.Contains(e.Fix, "wait for it to finish") {
		t.Errorf("the second run is refused as %s %q (%q, fix %q)", e.Code, e.What, e.Why, e.Fix)
	}
	other, err := s.LockRun("US-002", RunGate)
	if err != nil {
		t.Errorf("another story's run is refused: %v", err)
	}
	other.Release()

	untrusted, err := s.LockRun("US-003", "rm -rf")
	if err != nil {
		t.Fatal(err)
	}
	defer untrusted.Release()
	if _, err := s.LockRun("US-003", RunGate); !errors.As(err, &e) || !strings.HasPrefix(e.Why, "another command "+pid) {
		t.Errorf("a holder whose label sdlc does not write is named as %v", err)
	}
	unsafe := codeOf(t, CheckID("../US-001"))
	if _, err := s.LockRun("../US-001", RunGate); codeOf(t, err) != unsafe {
		t.Errorf("LockRun gives %v for an unsafe id, want %s", err, unsafe)
	}
	if _, err := s.LockLanding("../US-001"); codeOf(t, err) != unsafe {
		t.Errorf("LockLanding gives %v for an unsafe id, want %s", err, unsafe)
	}
	if _, err := s.LockLandingsAs(LandingStop, "../US-001", 0); codeOf(t, err) != unsafe {
		t.Errorf("LockLandingsAs gives %v for an unsafe id, want %s", err, unsafe)
	}
}

// A hand-over writes the reviewer's document with the question; one already
// at that path that cannot be read refuses the hand-over with nothing written.
func TestAHandOverWritesTheReviewersDocumentAndRefusesOneThatCannotBePutBack(t *testing.T) {
	t.Parallel()
	doc := &ReviewDocument{Gate: model.GateDesignReview, Role: "architect", Round: 1, Content: []byte("the review\n")}
	reviewAt := func(s *Store) string {
		return filepath.Join(s.root, filepath.FromSlash(ReviewPath("A-1", doc.Gate, doc.Role, doc.Round)))
	}
	started := func() *Store {
		s := newStore(t)
		initGit(t, s.root)
		writeBacklog(t, s, `{"stories":[{"id":"A-1","title":"One","status":"in_progress"}]}`)
		commitAll(t, s.root, "base")
		if err := s.SetActive("A-1"); err != nil {
			t.Fatal(err)
		}
		return s
	}

	s := started()
	if _, err := s.HandOver(t.Context(), HandOver{Story: "A-1", Kind: "risk", Message: "a person's call", Review: doc}); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(reviewAt(s)); err != nil || string(raw) != "the review\n" {
		t.Errorf("the reviewer's document is %q, %v", raw, err)
	}

	s = started()
	if err := os.MkdirAll(reviewAt(s), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := s.HandOver(t.Context(), HandOver{Story: "A-1", Kind: "risk", Message: "a person's call", Review: doc})
	var e *sdlcerr.Error
	if !errors.As(err, &e) || e.Code != sdlcerr.StateUnreadable ||
		e.What != "the review that is already at "+ReviewPath("A-1", doc.Gate, doc.Role, doc.Round)+" could not be read" {
		t.Fatalf("a review that cannot be read gives %v", err)
	}
	story, _, err := s.Story("A-1")
	if err != nil || story.Status != model.StatusInProgress {
		t.Errorf("the refused hand-over moved the story: %+v, %v", story, err)
	}
	if r, err := s.Record("A-1"); err != nil || len(r.Escalations) != 0 {
		t.Errorf("the refused hand-over asked its question: %v", err)
	}
}

// What an interrupted write of a claim left is cleared with the rest, and the
// claims themselves are left.
func TestAnInterruptedWriteOfAClaimIsClearedAndTheClaimsAreLeft(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	initGit(t, s.root)
	claims := filepath.Join(s.root, ".git", filepath.FromSlash(claimsRel))
	leftover, claim := filepath.Join(claims, ".US-001.json.tmp42"), filepath.Join(claims, "US-001.json")
	for _, path := range []string{leftover, claim} {
		if err := os.MkdirAll(claims, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.ClearInterruptedWrites()
	if _, err := os.Lstat(leftover); err == nil {
		t.Error("what an interrupted write of a claim left is still there")
	}
	if _, err := os.Lstat(claim); err != nil {
		t.Errorf("the claim was cleared with the leftover: %v", err)
	}
}

func TestStoriesOnDiskRefusesAStoriesDirectoryThatCannotBeListed(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := filepath.Join(s.root, filepath.FromSlash(storiesDir))
	if err := os.MkdirAll(filepath.Join(dir, "A-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	us070Chmod(t, dir, 0o000)
	_, err := s.StoriesOnDisk()
	var e *sdlcerr.Error
	if !errors.As(err, &e) || e.Code != sdlcerr.StateUnreadable || e.What != storiesDir+" could not be listed" {
		t.Errorf("a stories directory that cannot be listed gives %v", err)
	}
}
