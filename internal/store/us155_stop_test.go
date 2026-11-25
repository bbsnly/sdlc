package store

// US-155 AC-2 (the person's answer A-1): the thirty minutes a listed subagent
// holds the count are measured from the first stop at the story's recorded
// progress that saw no subagent listed, not from the first stop let through.
// That is another time than US-085 kept, so it is kept under another key: a
// count file a previous release left mid-wait would otherwise end a wait the
// new rule leaves open.
//
// What these bind, on disk and nowhere else: the time under the JSON key
// "unlisted_since", as the text it was given, left out of the file while
// there is none; and US-085's "waiting_since" read as nothing and gone from
// the file at the next save. No field of StopCount is named here, so the
// store's Go spelling of the time is the implementer's to choose.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// unlistedSince is the key the time is kept under; waitingSince is the key
// US-085 kept its own time under.
const (
	unlistedSince = "unlisted_since"
	waitingSince  = "waiting_since"
)

const aStopWithNoneListed = "2026-11-25T12:00:00Z"

func stopFileBody(t *testing.T, s *Store) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(stopFile)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func writeStopFile(t *testing.T, s *Store, fields map[string]any) {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.root, filepath.FromSlash(stopFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// stopFileFields is the count file as its keys and their raw values.
func stopFileFields(t *testing.T, s *Store) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stopFileBody(t, s)), &fields); err != nil {
		t.Fatalf("%s is not a JSON object: %v", stopFile, err)
	}
	return fields
}

func stopFileKeys(t *testing.T, s *Store) []string {
	t.Helper()
	var names []string
	for k := range stopFileFields(t, s) {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

// savedAgain is the count read and written back, as every stop the hook
// counts does with it.
func savedAgain(t *testing.T, s *Store) {
	t.Helper()
	if err := s.SaveStopCount(s.StopCount()); err != nil {
		t.Fatal(err)
	}
}

// keptTime is the text the count file holds under unlisted_since, and whether
// it holds the key.
func keptTime(t *testing.T, s *Store) (string, bool) {
	t.Helper()
	raw, ok := stopFileFields(t, s)[unlistedSince]
	if !ok {
		return "", false
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		t.Fatalf("%s in %s is not a string: %s", unlistedSince, stopFile, raw)
	}
	return text, true
}

func TestAC2TheStopCountKeepsTheTimeOfTheFirstStopWithNoSubagentListedUnderUnlistedSince(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": 2, "progress": "abc123", unlistedSince: aStopWithNoneListed})
	read := s.StopCount()
	if read == (StopCount{Story: "A-1", Blocks: 2, Progress: "abc123"}) {
		t.Fatalf("AC-2 the count read from a file holding %s is the count with no time: the time was not read", unlistedSince)
	}
	savedAgain(t, s)
	if got := s.StopCount(); got != read {
		t.Errorf("AC-2 the count read back after a save is %+v, want %+v", got, read)
	}
	if keys := stopFileKeys(t, s); !slices.Equal(keys, []string{"blocks", "progress", "story", unlistedSince}) {
		t.Errorf("AC-2 %s holds the keys %v, want blocks, progress, story and %s", stopFile, keys, unlistedSince)
	}
	if text, _ := keptTime(t, s); text != aStopWithNoneListed {
		t.Errorf("AC-2 %s on disk is %q, want %q", unlistedSince, text, aStopWithNoneListed)
	}
}

// A project that never sees a stop counted keeps the file every release so far
// has written: three keys, and no fourth that says nothing.
func TestAC2AStopCountWithNoTimeKeptIsWrittenWithItsThreeKeys(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	if err := s.SaveStopCount(StopCount{Story: "A-1", Blocks: 2, Progress: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if keys := stopFileKeys(t, s); !slices.Equal(keys, []string{"blocks", "progress", "story"}) {
		t.Errorf("AC-2 %s holds the keys %v, want blocks, progress and story and no other", stopFile, keys)
	}
	writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": 2, "progress": "abc123", unlistedSince: ""})
	if got, want := s.StopCount(), (StopCount{Story: "A-1", Blocks: 2, Progress: "abc123"}); got != want {
		t.Errorf("AC-2 a count whose time is the empty string reads as %+v, want %+v, with no time", got, want)
	}
}

// What 0.7.x wrote at the first stop it let through is not the time the new
// rule measures from. Read as that time, a count file left mid-wait by the
// previous release would end, within thirty minutes, a wait the new rule leaves
// open for as long as a subagent is listed.
func TestAC2ATimeAPreviousReleaseKeptUnderWaitingSinceIsNotReadAndIsGoneAtTheNextSave(t *testing.T) {
	t.Parallel()
	for _, since := range []string{"2026-10-08T12:00:00Z", "yesterday", "9999-12-31T23:59:59Z", ""} {
		t.Run("AC-2 "+waitingSince+" of "+since, func(t *testing.T) {
			t.Parallel()
			s := newStore(t)
			writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": 2, "progress": "abc123", waitingSince: since})
			if got, want := s.StopCount(), (StopCount{Story: "A-1", Blocks: 2, Progress: "abc123"}); got != want {
				t.Errorf("AC-2 the count read is %+v, want %+v: the old key is read as no time kept", got, want)
			}
			savedAgain(t, s)
			if keys := stopFileKeys(t, s); !slices.Equal(keys, []string{"blocks", "progress", "story"}) {
				t.Errorf("AC-2 after a save %s holds the keys %v, want blocks, progress and story", stopFile, keys)
			}
		})
	}

	t.Run("AC-2 beside a time kept under "+unlistedSince, func(t *testing.T) {
		t.Parallel()
		s := newStore(t)
		writeStopFile(t, s, map[string]any{
			"story": "A-1", "blocks": 1, "progress": "abc123",
			waitingSince: "2026-10-08T12:00:00Z", unlistedSince: aStopWithNoneListed,
		})
		savedAgain(t, s)
		if keys := stopFileKeys(t, s); !slices.Equal(keys, []string{"blocks", "progress", "story", unlistedSince}) {
			t.Errorf("AC-2 after a save %s holds the keys %v, want blocks, progress, story and %s", stopFile, keys, unlistedSince)
		}
		if text, _ := keptTime(t, s); text != aStopWithNoneListed {
			t.Errorf("AC-2 %s after a save is %q, want %q", unlistedSince, text, aStopWithNoneListed)
		}
	})
}

// A time the store cannot make sense of is not the store's to drop or to mend.
// Read as no time kept, a stored value nobody can read would let a listed stop
// through where the hook counts it; read as it is, the hook counts the stop.
func TestAC2AStoredTimeIsHandedBackAsItWasWrittenWhateverItSays(t *testing.T) {
	t.Parallel()
	for _, since := range []string{"yesterday", " ", "2026-10-08", "9999-12-31T23:59:59Z", "0001-01-01T00:00:00Z", "1791460200"} {
		t.Run("AC-2 "+since, func(t *testing.T) {
			t.Parallel()
			s := newStore(t)
			writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": 2, "progress": "abc123", unlistedSince: since})
			if got := s.StopCount(); got == (StopCount{Story: "A-1", Blocks: 2, Progress: "abc123"}) {
				t.Errorf("AC-2 %q under %s reads as no time kept", since, unlistedSince)
			}
			savedAgain(t, s)
			if text, ok := keptTime(t, s); !ok || text != since {
				t.Errorf("AC-2 %s after a save is %q (kept: %t), want %q as it was written", unlistedSince, text, ok, since)
			}
		})
	}
}

// A count below zero is no stop's, and the time written beside it goes with it:
// the whole count starts again.
func TestAC2ANegativeStopCountTakesItsTimeWithIt(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": -1, "progress": "abc123", unlistedSince: aStopWithNoneListed})
	if got := s.StopCount(); got != (StopCount{}) {
		t.Errorf("AC-2 StopCount with a negative count = %+v, want the zero value", got)
	}
}

func TestAC2ClearingTheStopCountClearsTheTimeWithIt(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	writeStopFile(t, s, map[string]any{"story": "A-1", "blocks": 3, "progress": "abc123", unlistedSince: aStopWithNoneListed})
	if err := s.ClearStopCount(); err != nil {
		t.Fatal(err)
	}
	if got := s.StopCount(); got != (StopCount{}) {
		t.Errorf("AC-2 StopCount after ClearStopCount = %+v, want the zero value", got)
	}
}
