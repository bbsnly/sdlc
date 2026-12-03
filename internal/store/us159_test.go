package store

// US-159 AC-5 at the store: the stores of one invocation share its Reads, and
// decode the backlog once between them. What is kept must follow the file
// (THREATS T-2): the commit pause takes a story's risk tier from it, and an
// edit is made to the bytes that were checked.
//
// The decodes are counted by the debug line the store writes for each. The
// default logger is the process's, so the tests that count are not parallel.

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

type u159Counter struct{ n *atomic.Int64 }

func (c u159Counter) Enabled(context.Context, slog.Level) bool { return true }
func (c u159Counter) Handle(_ context.Context, r slog.Record) error {
	if r.Message == "the backlog was decoded" {
		c.n.Add(1)
	}
	return nil
}
func (c u159Counter) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c u159Counter) WithGroup(string) slog.Handler      { return c }

func u159Counting(t *testing.T) *atomic.Int64 {
	t.Helper()
	logger, out, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	n := new(atomic.Int64)
	slog.SetDefault(slog.New(u159Counter{n}))
	return n
}

const u159Stories = `{"stories":[{"id":"US-001","title":"One","status":"ready","priority":1,"risk_tier":"high",` +
	`"depends_on":["US-000"],"acceptance_criteria":[{"id":"AC-1","type":"WHEN","text":"WHEN it is run"}]}]}`

// u159Store is a store of one invocation: a backlog and Reads of its own.
func u159Store(t *testing.T) *Store {
	t.Helper()
	s := newStore(t).Reading(NewReads())
	initGit(t, s.root)
	writeBacklog(t, s, u159Stories)
	return s
}

func u159Backlog(t *testing.T, s *Store) *model.Backlog {
	t.Helper()
	b, err := s.Backlog()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUS159AC5TheStoresOfOneInvocationDecodeTheBacklogOnce(t *testing.T) {
	s := u159Store(t)
	other := New(&config.Project{Root: s.root, Config: s.cfg}).Reading(s.Reads())
	n := u159Counting(t)
	u159Backlog(t, s)
	u159Backlog(t, s)
	if _, _, err := s.Story("US-001"); err != nil {
		t.Fatal(err)
	}
	u159Backlog(t, other)
	if got := n.Load(); got != 1 {
		t.Errorf("AC-5 four asks of one invocation decoded the backlog %d times, want once", got)
	}
}

// Passes before the story, where each ask decodes: a decode that is kept must
// not hand one caller's edits to the next.
func TestUS159AC5WhatACallerDoesToABacklogNeverReachesTheNextAsk(t *testing.T) {
	t.Parallel()
	s := u159Store(t)
	for range 2 {
		b := u159Backlog(t, s)
		story := &b.Stories[0]
		story.Status, story.RiskTier, story.Title = model.StatusDone, "low", "changed"
		if story.Priority != nil {
			*story.Priority = 99
		}
		story.DependsOn[0] = "changed"
		story.AcceptanceCriteria[0].Text = "changed"
		b.Stories = append(b.Stories[:0], model.Story{ID: "US-009"})
		got := u159Backlog(t, s).Stories[0]
		if got.ID != "US-001" || got.Status != model.StatusReady || got.RiskTier != "high" || got.Title != "One" ||
			got.Priority == nil || *got.Priority != 1 || got.DependsOn[0] != "US-000" ||
			got.AcceptanceCriteria[0].Text != "WHEN it is run" {
			t.Fatalf("AC-5 the next ask saw a caller's edits: %+v", got)
		}
	}
}

func TestUS159AC5ABacklogThatChangedIsDecodedAgain(t *testing.T) {
	s := u159Store(t)
	n := u159Counting(t)
	tier := func(want string, decodes int64) {
		t.Helper()
		if got := u159Backlog(t, s).Stories[0].RiskTier; got != want {
			t.Errorf("AC-5 the risk tier is %q, want %q", got, want)
		}
		u159Backlog(t, s)
		if got := n.Load(); got != decodes {
			t.Errorf("AC-5 the backlog has been decoded %d times, want %d", got, decodes)
		}
	}
	tier("high", 1)
	// Another process's write, seen by the file's size.
	writeBacklog(t, s, strings.Replace(u159Stories, `"high"`, `"medium"`, 1))
	tier("medium", 2)
	// A write in place of the same length within one tick of the clock, which
	// only forgetting after a lock sees.
	path := s.cfg.BacklogPath(s.root)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	writeBacklog(t, s, strings.Replace(u159Stories, `"high"`, `"urgent"`, 1))
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	s.Reads().Forget()
	tier("urgent", 3)
}

func TestUS159AC5AWriteOfTheBacklogIsSeenByTheNextAsk(t *testing.T) {
	t.Parallel()
	s := u159Store(t)
	u159Backlog(t, s)
	if err := s.SetStoryStatus("US-001", model.StatusInProgress); err != nil {
		t.Fatal(err)
	}
	if got := u159Backlog(t, s).Stories[0].Status; got != model.StatusInProgress {
		t.Errorf("AC-5 after the write the status is %q", got)
	}
}

func TestUS159AC5ABacklogThatDoesNotDecodeIsDecodedOnceAndRefusedInTheSameWords(t *testing.T) {
	s := u159Store(t)
	writeBacklog(t, s, `{"stories":[`)
	n := u159Counting(t)
	_, first := s.Backlog()
	_, second := s.Backlog()
	if first == nil || second == nil {
		t.Fatalf("AC-5 a backlog that does not decode was accepted: %v, %v", first, second)
	}
	if codeOf(t, first) != sdlcerr.BacklogUnreadable || codeOf(t, second) != sdlcerr.BacklogUnreadable ||
		first.Error() != second.Error() {
		t.Errorf("AC-5 the second refusal differs from the first:\n%v\n%v", first, second)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("AC-5 two asks decoded a broken backlog %d times, want once", got)
	}
}

// Passes before the story: each store names the file as it sees it from its
// own root, whichever of them asked first.
func TestUS159AC5EachStoreNamesTheBacklogItRefusesFromItsOwnRoot(t *testing.T) {
	t.Parallel()
	s := u159Store(t)
	writeBacklog(t, s, `{"stories":[{"id":"US-001"}]}`)
	sub := filepath.Join(s.root, "nested")
	cfg := s.cfg
	cfg.Backlog.Path = "../" + cfg.Backlog.Path
	if err := os.MkdirAll(filepath.Join(sub, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := New(&config.Project{Root: sub, Config: cfg}).Reading(s.Reads())
	if other.cfg.BacklogPath(sub) != s.cfg.BacklogPath(s.root) {
		t.Skipf("the two stores do not read one file: %s", other.cfg.BacklogPath(sub))
	}
	_, mine := s.Backlog()
	_, theirs := other.Backlog()
	_, alone := New(&config.Project{Root: sub, Config: cfg}).Backlog()
	if mine == nil || theirs == nil || alone == nil || theirs.Error() != alone.Error() {
		t.Errorf("AC-5 a shared invocation refuses in other words:\n%v\n%v\nwant\n%v", mine, theirs, alone)
	}
}
