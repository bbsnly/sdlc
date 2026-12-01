package cli

// US-132, rows for refreeze's own branches that the criteria rows do not
// reach: what --json prints, a refreeze for a story that is not the one
// being worked on, and the reason cut to fit on a rune's edge. They were
// added under a person's unfreeze after the implementation, so they pass
// against it; each still states a behaviour the story owns.

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// AC-5 with plan step 10.9: --json gives ok, the story, the files taken and
// their count, and the gates the correction reopened.
func TestAC5RefreezeJSONGivesTheStoryTheFilesTakenAndTheGatesReopened(t *testing.T) {
	t.Parallel()
	_, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	got := decode[struct {
		OK       bool     `json:"ok"`
		Story    string   `json:"story"`
		Files    []string `json:"files"`
		Count    *int     `json:"count"`
		Reopened []string `json:"reopened"`
	}](t, wtMust(t, wt, ldSession, "", "refreeze", "US-001", "--reason", rfReason, "--json"))
	if !got.OK || got.Story != "US-001" || !slices.Equal(got.Files, []string{rfTest}) || got.Count == nil || *got.Count != 1 {
		t.Errorf("AC-5 sdlc refreeze --json gave %+v, want ok, US-001, [%s] and a count of 1", got, rfTest)
	}
	if !slices.Contains(got.Reopened, "tests_frozen") {
		t.Errorf("AC-5 sdlc refreeze --json does not list tests_frozen among the gates reopened: %v", got.Reopened)
	}
}

// AC-3 with plan step 10.1: a refreeze named for a story other than the one
// being worked on is refused under the new code, naming the one that is, and
// changes nothing.
func TestAC3ARefreezeForAStoryNotBeingWorkedOnIsRefused(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rec := rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	said, fix := rnRefusal(t, wtRun(t, wt, ldSession, "", "refreeze", "US-002", "--reason", rfReason))
	if !strings.Contains(said, "US-002") || !strings.Contains(said+fix, "US-001") {
		t.Errorf("AC-3 the refusal does not name US-002 as not being worked on and US-001 as the story that is:\n%s\n%s", said, fix)
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("AC-3 the refused refreeze changed the story's state")
	}
	if wtExists(filepath.Join(rec, "pwd")) {
		t.Error("AC-3 the run at the cut was made for a story not being worked on")
	}
}

// AC-2 with plan step 10.7: the freeze is read again after the run at the
// cut, which lets the project's lock go. A freeze taken again meanwhile, here
// by the run's own command, is refused as moved, and the correction is not
// written over it.
func TestAC2AFreezeThatMovesDuringTheRunIsRefused(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	moved := mgLockJSON(t, wt)
	moved["at"] = json.RawMessage(`"2001-01-01T00:00:00Z"`)
	copyOf := filepath.Join(t.TempDir(), "tests.lock")
	wtWriteJSON(t, copyOf, moved)
	rfSet(t, wt, "cp '"+copyOf+"' '"+auLock(wt)+"'; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	record := wtRead(t, wtRecordPath(main, "US-001"))
	said, _ := rnRefusal(t, rfRefreeze(t, wt))
	if !strings.Contains(said, "moved") {
		t.Errorf("AC-2 the refusal does not say the freeze moved during the run:\n%s", said)
	}
	if got := wtRead(t, auLock(wt)); got != wtRead(t, copyOf) {
		t.Error("AC-2 the correction was written over a freeze that moved during the run")
	}
	if wtRead(t, wtRecordPath(main, "US-001")) != record {
		t.Error("AC-3 the refused refreeze changed the record")
	}
}

// AC-5 with security-arbiter F-3: a reason too long to sit beside sdlc's own
// parts is cut, on a rune's edge, keeping its start; sdlc's parts stay whole. Two
// reasons of two-byte runes, one byte apart, put the cut on each side of a
// rune, so that one of them lands inside one.
func TestAC5AReasonCutToFitTheDecisionIsCutOnARunesEdge(t *testing.T) {
	t.Parallel()
	for name, reason := range map[string]string{
		"AC-5 even": strings.Repeat("é", 500),
		"AC-5 odd":  "x" + strings.Repeat("é", 499) + "y",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rfRecorder(t, wt, "test_files")
			rfCorrect(t, wt)
			wtMust(t, wt, ldSession, "", "refreeze", "US-001", "--reason", reason)
			decision := rnDecision(t, main)
			if !utf8.ValidString(decision) {
				t.Errorf("AC-5 the decision was cut inside a rune:\n%q", decision)
			}
			// The person's reason is cut, not dropped: its opening runes stay.
			if prefix := string([]rune(reason)[:10]); !strings.Contains(decision, prefix) {
				t.Errorf("AC-5 the decision lost the person's reason, whose start is %q:\n%s", prefix, decision)
			}
			for _, want := range []string{"(a)", "(b)", "(c)", "(d)", "(e)", rfTest} {
				if !strings.Contains(decision, want) {
					t.Errorf("AC-5 the cut took sdlc's own part %q:\n%s", want, decision)
				}
			}
		})
	}
}
