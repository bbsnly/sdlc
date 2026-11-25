package hook

// US-155, the stop guard's side. A subagent of the session listed in the Stop
// event holds the count for as long as it is listed (AC-2); the thirty
// minutes of US-085 run only from the first stop at the story's recorded
// progress that saw no subagent listed, or could not tell (the person's answer
// A-1, and D-5), kept as unlisted_since; a list the host cannot read, or a
// host with no reader of it, counts the stop (AC-4, D-1); and a stop while the
// story's own `sdlc stop` is running, which the runbook now starts in the
// background, is let through, known from the landing lock and never from a
// task's text (AC-3, A-2, D-2). The helpers are stop_test.go's; the reader of
// the list stands in for the host's (listedAsClaudeCodeDoes).
//
// What these bind beyond stop_test.go's list: a debug line holding
// clockBegins for the stop that starts the thirty minutes, and one holding
// ownLanding for a stop let through while the story's own `sdlc stop` runs.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// The two debug lines the story adds, by a phrase each holds.
const (
	clockBegins = "the thirty minutes begin"
	ownLanding  = "its own sdlc stop is running"
)

// countNow is the count file as countOf reads it, and the zero count where
// there is none: a stop let through writes nothing.
func countNow(t *testing.T, root string) keptCount {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(countFile))); errors.Is(err, fs.ErrNotExist) {
		return keptCount{}
	}
	return countOf(t, root)
}

// countFileOrNone is the count file's bytes, nil where there is none.
func countFileOrNone(t *testing.T, root string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(countFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// unchanged holds the count file to the bytes it had.
func unchanged(t *testing.T, root string, was []byte, what string) {
	t.Helper()
	if now := countFileOrNone(t, root); !bytes.Equal(now, was) {
		t.Errorf("%s: a stop let through rewrote the count file:\n%s\nwas\n%s", what, now, was)
	}
}

// clockAt holds the count file to saying the thirty minutes run from at.
func clockAt(t *testing.T, root string, at time.Time, what string) {
	t.Helper()
	if got := sinceOf(t, root); !got.Equal(at) {
		t.Errorf("%s: the count file says the thirty minutes run from %s, want %s", what, got, at)
	}
}

// ---------------------------------------------------------------- AC-2

// US-091 was handed over after three stops each made as one agent of a wave
// reported and the others ran on: the thirty minutes from the first stop let
// through had run out. A listed subagent now holds the count however long the
// wait has lasted, and a stop that only waits writes nothing.
func TestAC2AStopWithASubagentListedIsLetThroughHoweverLongTheWaitHasLasted(t *testing.T) {
	root := storyUnderWay(t)
	for _, after := range []time.Duration{0, 29 * time.Minute, 31 * time.Minute, 2 * time.Hour, 25 * time.Hour} {
		waited(t, stopAt(t, root, tasks(subagent("agent-1")), after), fmt.Sprintf("AC-2 a subagent listed %s in", after))
	}
	if c := countNow(t, root); c.Blocks != 0 || c.UnlistedSince != nil {
		t.Errorf("AC-2 stops that only waited left the count %+v, want nothing counted and no time kept", c)
	}
	stillUnderWay(t, root, "AC-2 after a day of stops with a subagent listed")
	sentBack(t, stopAt(t, root, tasks(), 26*time.Hour), 1, "AC-2 the first stop with none listed")
}

// A wave is several agents delegated together at one gate. Each one that
// reports wakes the session, which stops again while the others run.
func TestAC2AStopIsNotCountedWhileAnotherAgentOfTheSameWaveIsStillListed(t *testing.T) {
	root := storyUnderWay(t)
	waited(t, stopAt(t, root, tasks(subagent("agent-1"), subagent("agent-2"), subagent("agent-3")), 0), "AC-2 the wave delegated")
	waited(t, stopAt(t, root, tasks(subagent("agent-2"), subagent("agent-3")), 31*time.Minute), "AC-2 the first agent reported")
	waited(t, stopAt(t, root, tasks(shellTask, subagent("agent-3")), 75*time.Minute), "AC-2 the second agent reported")
	if c := countNow(t, root); c.Blocks != 0 {
		t.Errorf("AC-2 stops made while agents of the wave were still listed were counted: %+v", c)
	}
	sentBack(t, stopAt(t, root, tasks(shellTask), 76*time.Minute), 1, "AC-2 the last agent reported")
}

// THREATS check 4, the person's reading A-1: listed, listed 31 minutes on,
// none listed (counted, the clock starts), listed under 30 minutes after it
// (let through), listed at 30 minutes (counted), and on to the hand-over.
func TestAC2TheThirtyMinutesRunFromTheFirstStopAtThisProgressWithNoSubagentListed(t *testing.T) {
	root := storyUnderWay(t)
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 0), "AC-2 listed")
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 31*time.Minute), "AC-2 listed thirty-one minutes on")

	sentBack(t, stopAt(t, root, tasks(), 32*time.Minute), 1, "AC-2 none listed")
	clockAt(t, root, stopClock.Add(32*time.Minute), "AC-2 the first stop with none listed")

	was := countBytes(t, root)
	waited(t, stopAt(t, root, tasks(subagent("agent-2")), 62*time.Minute-time.Second), "AC-2 listed a second short of thirty minutes after it")
	unchanged(t, root, was, "AC-2 listed a second short of thirty minutes after it")

	sentBack(t, stopAt(t, root, tasks(subagent("agent-2")), 62*time.Minute), 2, "AC-2 listed thirty minutes after it")
	clockAt(t, root, stopClock.Add(32*time.Minute), "AC-2 a listed stop counted")
	sentBack(t, stopAt(t, root, tasks(subagent("agent-3")), 63*time.Minute), 3, "AC-2 a subagent never seen before")
	handedOver(t, root, stopAt(t, root, tasks(subagent("agent-4")), 64*time.Minute), "AC-2 the fourth stop counted")
}

// A count file's time decides a listed stop: none, or one under thirty minutes
// behind the clock, lets it through and writes nothing; any other value counts
// it, and is never moved. Only recorded progress starts the clock again.
func TestAC2AListedStopIsAnsweredByTheTimeTheCountFileKeeps(t *testing.T) {
	for _, c := range []struct {
		name, since string
		counted     bool
	}{
		{"no time", "", false},
		{"the empty string", `""`, false},
		{"a second behind the clock", stamp(stopClock.Add(-time.Second)), false},
		{"fifteen minutes behind the clock", stamp(stopClock.Add(-15 * time.Minute)), false},
		{"a second short of thirty minutes behind the clock", stamp(stopClock.Add(-30*time.Minute + time.Second)), false},
		{"thirty minutes behind the clock", stamp(stopClock.Add(-30 * time.Minute)), true},
		{"thirty-one minutes behind the clock", stamp(stopClock.Add(-31 * time.Minute)), true},
		{"a year behind the clock", stamp(stopClock.Add(-365 * 24 * time.Hour)), true},
		{"1970", `"1970-01-01T00:00:00Z"`, true},
		{"a second ahead of the clock", stamp(stopClock.Add(time.Second)), true},
		{"an hour ahead of the clock", stamp(stopClock.Add(time.Hour)), true},
		{"the year 9999", `"9999-12-31T23:59:59Z"`, true},
		{"words", `"yesterday"`, true},
		{"a time of day", `"12:00"`, true},
		{"a date", `"2026-10-08"`, true},
		{"a date and a time with a space", `"2026-10-08 11:50:00"`, true},
		{"seconds since 1970 as text", `"1791460200"`, true},
		{"a space", `" "`, true},
		{"the year 1", `"0001-01-01T00:00:00Z"`, true},
	} {
		t.Run("AC-2 "+c.name, func(t *testing.T) {
			root := storyUnderWay(t)
			keepCount(t, root, "A-1", 2, progressOf(t, root), c.since)
			was := countBytes(t, root)
			r := stopAt(t, root, tasks(subagent("agent-1")), 0)
			if !c.counted {
				waited(t, r, c.name)
				unchanged(t, root, was, c.name)
				return
			}
			sentBack(t, r, 3, c.name)
			if got := countOf(t, root); got.UnlistedSince == nil || `"`+*got.UnlistedSince+`"` != c.since {
				t.Errorf("AC-2 a counted stop moved the time kept, %s, to %+v", c.since, got.UnlistedSince)
			}
			// Every stop at the same moment, so that a time ahead of the clock
			// stays ahead of it, and none of them starts a wait.
			handedOver(t, root, stopAt(t, root, tasks(subagent("agent-2")), 0), "the next stop")
		})
	}
}

// The time belongs to the count it was written with. Where the count is
// replaced -- another story's, or this story's before something was recorded
// on it -- the time goes with it, whatever it says.
func TestAC2ATimeKeptForAnotherStoryOrAnEarlierProgressFallsAwayWithItsCount(t *testing.T) {
	for _, c := range []struct {
		name, story, progress, since string
	}{
		{"another story's, long run out", "B-9", "", stamp(stopClock.Add(-31 * time.Minute))},
		{"another story's, still running", "B-9", "", stamp(stopClock.Add(-29 * time.Minute))},
		{"this story's before progress was recorded, long run out", "A-1", "an-earlier-record", stamp(stopClock.Add(-31 * time.Minute))},
		{"this story's before progress was recorded, in the future", "A-1", "an-earlier-record", stamp(stopClock.Add(time.Hour))},
		{"this story's before progress was recorded, unreadable", "A-1", "an-earlier-record", `"yesterday"`},
	} {
		t.Run("AC-2 "+c.name, func(t *testing.T) {
			root := storyUnderWay(t)
			progress := c.progress
			if progress == "" {
				progress = progressOf(t, root)
			}
			keepCount(t, root, c.story, 2, progress, c.since)

			waited(t, stopAt(t, root, tasks(subagent("agent-1")), 0), "a subagent listed")
			sentBack(t, stopAt(t, root, tasks(), time.Minute), 1, "the first stop at this progress with none listed")
			if got := countOf(t, root); got.Story != "A-1" || got.Progress != progressOf(t, root) {
				t.Errorf("AC-2 the count is %+v, want a new one for A-1 at the record's progress", got)
			}
			clockAt(t, root, stopClock.Add(time.Minute), "AC-2 the time carried over")
			waited(t, stopAt(t, root, tasks(subagent("agent-1")), 31*time.Minute-time.Second), "twenty-nine minutes and more later")
			sentBack(t, stopAt(t, root, tasks(subagent("agent-1")), 31*time.Minute), 2, "thirty minutes later")
		})
	}
}

// 0.7.x kept, as waiting_since, the first stop it let through. That is not the
// time the thirty minutes now run from: read as it, a count file the previous
// release left mid-wait would end a wait that is open for as long as a
// subagent is listed. It is read as no time kept, the count beside it is kept,
// and the next save leaves it out.
func TestAC2ATimeAPreviousReleaseKeptAsWaitingSinceIsReadAsNoTimeAndGoneAtTheNextSave(t *testing.T) {
	for _, c := range []struct{ name, since string }{
		{"thirty-one minutes old", stamp(stopClock.Add(-31 * time.Minute))},
		{"a day old", stamp(stopClock.Add(-24 * time.Hour))},
		{"twenty-nine minutes old", stamp(stopClock.Add(-29 * time.Minute))},
		{"ahead of the clock", stamp(stopClock.Add(time.Hour))},
		{"unreadable", `"yesterday"`},
	} {
		t.Run("AC-2 "+c.name, func(t *testing.T) {
			root := storyUnderWay(t)
			keepCountUnder(t, root, "A-1", 3, progressOf(t, root), "waiting_since", c.since)
			waited(t, stopAt(t, root, tasks(subagent("agent-1")), 0), "a subagent listed, at the limit")
			stillUnderWay(t, root, "a subagent listed, at the limit")

			keepCountUnder(t, root, "A-1", 1, progressOf(t, root), "waiting_since", c.since)
			sentBack(t, stopAt(t, root, tasks(), time.Minute), 2, "the first stop with none listed")
			got := countOf(t, root) // strict: a waiting_since left in the file fails here
			if got.Blocks != 2 {
				t.Errorf("AC-2 the count is %+v, want the stop the file held and this one", got)
			}
			clockAt(t, root, stopClock.Add(time.Minute), "AC-2 the first stop with none listed")
		})
	}
}

// The stop that starts the clock writes it, as the count file keeps every
// time: RFC 3339 in UTC, to the second, never after the moment it was taken.
// No later stop moves it: not one with none listed, nor one with a list it
// cannot read, nor one that waited.
func TestAC2TheFirstStopWithNoSubagentListedStartsTheClockAndNoLaterStopMovesIt(t *testing.T) {
	root := storyUnderWay(t)
	first := stopClock.Add(1500 * time.Millisecond).In(time.FixedZone("UTC+1", 3600))
	sentBack(t, guard(t, stopEvent(t, root, working, tasks(shellTask), false), noEnv, first), 1, "AC-2 none listed")
	if c := countOf(t, root); c.UnlistedSince == nil || *c.UnlistedSince != "2026-10-08T12:00:01Z" {
		t.Errorf("AC-2 the time kept is %v, want 2026-10-08T12:00:01Z", c.UnlistedSince)
	}

	sentBack(t, stopAt(t, root, tasks(), 5*time.Minute), 2, "AC-2 none listed again")
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 10*time.Minute), "AC-2 a subagent listed")
	sentBack(t, stopAt(t, root, `"a string"`, 20*time.Minute), 3, "AC-2 a list that will not read")
	clockAt(t, root, stopClock.Add(time.Second), "AC-2 after three later stops")
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 30*time.Minute), "AC-2 listed a second short of thirty minutes")
	handedOver(t, root, stopAt(t, root, tasks(subagent("agent-1")), 30*time.Minute+time.Second), "AC-2 listed thirty minutes on")
}

// Recording anything on the story starts the count and the clock again, as it
// always started the count: a session getting somewhere waits for its next
// wave with nothing held against it.
func TestAC2RecordingProgressStartsTheCountAndTheClockAgain(t *testing.T) {
	root := storyUnderWay(t)
	sentBack(t, stopAt(t, root, tasks(), 0), 1, "AC-2 none listed")
	sentBack(t, stopAt(t, root, tasks(subagent("agent-1")), 31*time.Minute), 2, "AC-2 listed after the thirty minutes")

	recordGates(t, root, model.GateDoR, model.GateAnalysis)
	waited(t, stopAt(t, root, tasks(subagent("agent-2")), 32*time.Minute), "AC-2 listed after progress was recorded")
	waited(t, stopAt(t, root, tasks(subagent("agent-2")), 3*time.Hour), "AC-2 listed hours after progress was recorded")
	sentBack(t, stopAt(t, root, tasks(), 3*time.Hour+time.Minute), 1, "AC-2 none listed at the new progress")
	if c := countOf(t, root); c.Progress != progressOf(t, root) {
		t.Errorf("AC-2 the count is %+v, want one at the record's new progress", c)
	}
	clockAt(t, root, stopClock.Add(3*time.Hour+time.Minute), "AC-2 the first stop with none listed at the new progress")
}

// Why a stop was counted, or let through, is answerable from the debug log,
// and never with an entry's own text.
func TestAC2TheDebugLogSaysWhenTheThirtyMinutesBeginAndWhenAListedStopIsCounted(t *testing.T) {
	root := storyUnderWay(t)

	log := debugLog(t)
	sentBack(t, stopAt(t, root, tasks(shellTask), 0), 1, "AC-2 none listed")
	if lines := linesHolding(log.String(), clockBegins); len(lines) != 1 || !strings.Contains(lines[0], "level=DEBUG") {
		t.Errorf("AC-2 the stop that starts the clock left %d debug lines holding %q, want one:\n%s", len(lines), clockBegins, log)
	}

	log = debugLog(t)
	sentBack(t, stopAt(t, root, tasks(shellTask), time.Minute), 2, "AC-2 none listed again")
	if lines := linesHolding(log.String(), clockBegins); len(lines) != 0 {
		t.Errorf("AC-2 a stop that did not start the clock says it did:\n%s", log)
	}

	log = debugLog(t)
	waited(t, stopAt(t, root, tasks(subagent(leakID)), 2*time.Minute), "AC-2 listed")
	if lines := linesHolding(log.String(), "subagent"); len(lines) == 0 {
		t.Errorf("AC-2 nothing in the debug log says a subagent held the count:\n%s", log)
	}

	log = debugLog(t)
	sentBack(t, stopAt(t, root, tasks(subagent(leakID)), 31*time.Minute), 3, "AC-2 listed after the thirty minutes")
	if lines := linesHolding(log.String(), "subagent"); len(lines) == 0 {
		t.Errorf("AC-2 nothing in the debug log says the stop was counted with a subagent listed:\n%s", log)
	}
	keepsNothingOfTheEntries(t, root, log.String(), "AC-2 the stops of this test")
}

// The bound is a fixed thirty minutes, and docs/enforcement.md is where a
// person finds it: the page says what holds the count, from when the thirty
// minutes run, what still counts, and what a subagent kept listed costs.
func TestAC2TheEnforcementPageStatesTheWaitTheCodeUses(t *testing.T) {
	t.Parallel()
	if subagentWait != 30*time.Minute {
		t.Errorf("AC-2 the wait is %s, and the story fixes it at thirty minutes", subagentWait)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "enforcement.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(raw), "\n## Stopping mid-story\n")
	if !found {
		t.Fatal("docs/enforcement.md has no \"Stopping mid-story\" section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	// The page is wrapped, so a phrase can be broken across two lines.
	sentences := regexp.MustCompile(`[.!?](\s|$)`).Split(strings.Join(strings.Fields(section), " "), -1)
	holding := func(patterns ...string) []string {
		var found []string
	next:
		for _, s := range sentences {
			for _, p := range patterns {
				if !regexp.MustCompile(`(?i)` + p).MatchString(s) {
					continue next
				}
			}
			found = append(found, s)
		}
		return found
	}
	minutes := fmt.Sprintf(`\b%d minutes\b`, int(subagentWait/time.Minute))

	for _, c := range []struct {
		name     string
		patterns []string
	}{
		{"AC-2 a listed subagent holds the count for as long as it is listed",
			[]string{`subagent`, `\b(for as long as|as long as|however long|while)\b`, `\b(not counted|holds? the count|let through)\b`}},
		{"AC-2 the 30 minutes run from a stop with no subagent listed",
			[]string{minutes, `\b(no subagent|none (is )?(listed|running|reported)|without a subagent)\b`}},
		{"AC-3 the story's own sdlc stop holds the count",
			[]string{"`sdlc stop`", `\b(holds? the count|not counted|is let through|does not count)\b`}},
		{"AC-3 other background work, a backgrounded freeze or gate among it, is still counted",
			[]string{`background`, `\b(freeze|gate)\b`, `\b(counted|counts|does not hold)\b`}},
		{"AC-2 a subagent kept listed without a break holds the count for good",
			[]string{`subagent`, `\b(never (ends|stops|finishes)|for good|indefinitely|without a break|without end)\b`}},
	} {
		if len(holding(c.patterns...)) == 0 {
			t.Errorf("%s: no sentence of the \"Stopping mid-story\" section of docs/enforcement.md says it", c.name)
		}
	}
	for _, s := range holding(minutes) {
		if regexp.MustCompile(`(?i)\bfirst stop let through\b|\bstill handed to you\b`).MatchString(s) {
			t.Errorf("AC-2 docs/enforcement.md still gives the bound the story removes: %q", s)
		}
	}
	for _, s := range holding(`\bnever (ends|stops|finishes)\b`, `\bstill handed to you\b`) {
		t.Errorf("AC-2 docs/enforcement.md still says a subagent that never ends is handed to you: %q", s)
	}
}

// ---------------------------------------------------------------- AC-4

// A stop the guard cannot tell about is counted as it always was, and under
// the person's reading A-1 with D-5 it starts the thirty minutes: it is a stop
// with no subagent known to be listed.
func TestAC4AStopWhoseListCannotBeReadIsCountedAndStartsTheClock(t *testing.T) {
	for name, list := range map[string]string{
		"no list":                               noTaskList,
		"null":                                  `null`,
		"a string":                              `"subagent"`,
		"an object":                             `{"type":"subagent"}`,
		"an unreadable entry before a subagent": `[7,{"type":"subagent"}]`,
	} {
		t.Run("AC-4 "+name, func(t *testing.T) {
			root := storyUnderWay(t)
			log := debugLog(t)
			sentBack(t, stopAt(t, root, list, 0), 1, name)
			oneLineSaysItCannotTell(t, log.String(), name)
			clockAt(t, root, stopClock, "AC-4 "+name)
			waited(t, stopAt(t, root, tasks(subagent("agent-1")), 30*time.Minute-time.Second), "listed a second short of thirty minutes")
			sentBack(t, stopAt(t, root, tasks(subagent("agent-1")), 30*time.Minute), 2, "listed thirty minutes on")
		})
	}
}

// Nor does a list that cannot be read move a clock already started: it can
// only shorten a later wait, never lengthen one.
func TestAC4AStopWhoseListCannotBeReadNeverMovesTheClock(t *testing.T) {
	root := storyUnderWay(t)
	sentBack(t, stopAt(t, root, tasks(), 0), 1, "AC-4 none listed")
	sentBack(t, stopAt(t, root, `null`, 10*time.Minute), 2, "AC-4 a list that will not read")
	clockAt(t, root, stopClock, "AC-4 a list that will not read")
}

// D-1: the list is the host's to read. The hook given no reader, as Run is and
// as a host profile without one is, cannot tell, and counts the stop whatever
// the event lists.
func TestAC4AHostWithNoReaderOfTheListCountsAStopWithASubagentListed(t *testing.T) {
	for name, run := range map[string]func(stdin io.Reader, stdout io.Writer) int{
		"Run": func(stdin io.Reader, stdout io.Writer) int {
			return Run([]string{"Stop"}, stdin, stdout, io.Discard, noEnv)
		},
		"RunHosted with an empty host": func(stdin io.Reader, stdout io.Writer) int {
			return RunHosted([]string{"Stop"}, stdin, stdout, io.Discard, noEnv, Host{})
		},
	} {
		t.Run("AC-4 "+name, func(t *testing.T) {
			root := storyUnderWay(t)
			var out bytes.Buffer
			if code := run(bytes.NewReader(stopEvent(t, root, working, tasks(subagent("agent-1")), false)), &out); code != 0 {
				t.Fatalf("exit %d", code)
			}
			var r stopOutcome
			if err := json.Unmarshal(out.Bytes(), &r); err != nil {
				t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
			}
			sentBack(t, r, 1, "AC-4 a subagent listed, and no reader of the list")
		})
	}
}

// ---------------------------------------------------------------- AC-3

// The landing locks, as `sdlc stop` and the other commands that run a
// story's configured commands take them, held by this test's process.

func storeAt(t *testing.T, root string) *store.Store {
	t.Helper()
	return store.New(&config.Project{Root: root, Config: config.Default()})
}

// keep keeps a lock the test takes until the test ends.
func keep(t *testing.T) func(*store.Guard, error) {
	t.Helper()
	return func(g *store.Guard, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("the test could not take its lock: %v", err)
		}
		t.Cleanup(g.Release)
	}
}

// landingLock is where the project's landing lock sits, as the store keeps it.
func landingLock(t *testing.T, root string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(resolved))
	return filepath.Join(cache, "sdlc", "locks", hex.EncodeToString(sum[:16])) + "-landing"
}

// exitedPID is the pid of a process that has exited: this test binary, run to
// do nothing.
func exitedPID(t *testing.T) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the test binary, run to do nothing: %v\n%s", err, out)
	}
	return cmd.ProcessState.Pid()
}

// leftByAKilledStop is the landing lock as a `sdlc stop` of id killed while it
// landed leaves it: labelled as its stop, naming a process that is gone.
func leftByAKilledStop(t *testing.T, root, id string) {
	t.Helper()
	g, err := storeAt(t, root).LockLandings(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := landingLock(t, root)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the landing lock is not where the test looks for it: %v", err)
	}
	g.Release()
	owner, err := json.Marshal(map[string]any{
		"pid": exitedPID(t), "at": time.Now().UTC().Format(time.RFC3339), "what": "stop " + id, "token": "a-killed-stop",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(path) })
	write(t, path, "owner.json", string(owner))
}

// The runbook starts the story's `sdlc stop` in the background and waits for
// its exit notice, and the session stops while it lands. That stop is not the
// session giving up, so it holds the count, whatever the event lists, and even
// at the limit, and writes nothing.
func TestAC3AStopWhileTheStorysOwnSdlcStopIsRunningIsLetThroughAndNotCounted(t *testing.T) {
	for _, c := range []struct {
		name string
		take func(t *testing.T, s *store.Store)
	}{
		{"its stop holds the landing lock", func(t *testing.T, s *store.Store) {
			t.Helper()
			keep(t)(s.LockLandings("A-1", 0))
		}},
		{"its stop waits for another story's landing", func(t *testing.T, s *store.Store) {
			t.Helper()
			keep(t)(s.LockLandings("B-2", 0))
			keep(t)(s.WaitToLand("A-1"))
		}},
	} {
		for name, list := range map[string]string{
			"no list": noTaskList, "an empty list": tasks(), "the stop's own shell task": tasks(shellTask), "a list that will not read": `"a string"`,
		} {
			t.Run("AC-3 "+c.name+", "+name, func(t *testing.T) {
				root := storyUnderWay(t)
				c.take(t, storeAt(t, root))
				log := debugLog(t)
				waited(t, stopAt(t, root, list, 0), name)
				if raw := countFileOrNone(t, root); raw != nil {
					t.Errorf("AC-3 a stop let through for the story's own landing wrote the count file:\n%s", raw)
				}
				if lines := linesHolding(log.String(), ownLanding); len(lines) != 1 || !strings.Contains(lines[0], "level=DEBUG") {
					t.Errorf("AC-3 %d debug lines say %q, want one:\n%s", len(lines), ownLanding, log)
				}
				keepsNothingOfTheEntries(t, root, log.String(), name)
			})
		}
		t.Run("AC-3 "+c.name+", at the limit", func(t *testing.T) {
			root := storyUnderWay(t)
			keepCount(t, root, "A-1", 3, progressOf(t, root), stamp(stopClock.Add(-time.Hour)))
			was := countBytes(t, root)
			c.take(t, storeAt(t, root))
			waited(t, stopAt(t, root, tasks(), 0), "at the limit")
			stillUnderWay(t, root, "AC-3 at the limit, while the story's own stop runs")
			unchanged(t, root, was, "AC-3 at the limit")
		})
	}
}

// Only the story's own `sdlc stop` holds the count, known from the lock it
// takes and never from what a task's text says (D-2, THREATS T2 and T5). A
// backgrounded freeze or implementation gate takes no landing lock, and a stop
// made while one runs is counted once, as the non-goal says (the person's
// reading A-2).
func TestAC3OnlyTheStorysOwnRunningSdlcStopHoldsTheCount(t *testing.T) {
	for _, c := range []struct {
		name string
		list string
		take func(t *testing.T, root string, s *store.Store)
	}{
		{"another story's stop lands", tasks(), func(t *testing.T, _ string, s *store.Store) {
			t.Helper()
			keep(t)(s.LockLandings("B-2", 0))
		}},
		{"another story's stop waits to land", tasks(), func(t *testing.T, _ string, s *store.Store) {
			t.Helper()
			keep(t)(s.LockLandings("C-3", 0))
			keep(t)(s.WaitToLand("B-2"))
		}},
		{"a remap of the story holds the landing lock", tasks(), func(t *testing.T, _ string, s *store.Store) {
			t.Helper()
			keep(t)(s.LockLandingsAs(store.LandingRemap, "A-1", 0))
		}},
		{"the story's stop was killed and left its lock", tasks(), func(t *testing.T, root string, _ *store.Store) {
			t.Helper()
			leftByAKilledStop(t, root, "A-1")
		}},
		{"a backgrounded sdlc freeze runs the story's commands", tasks(shellTask), func(t *testing.T, _ string, s *store.Store) {
			t.Helper()
			keep(t)(s.LockRun("A-1", store.RunFreeze))
		}},
		{"a backgrounded sdlc gate implementation pass runs the story's commands", tasks(shellTask), func(t *testing.T, _ string, s *store.Store) {
			t.Helper()
			keep(t)(s.LockRun("A-1", store.RunGate))
		}},
		{"a shell task whose text says sdlc stop", tasks(`{"id":"sdlc stop","type":"shell","status":"running","description":"sdlc stop A-1","command":"sdlc stop"}`), nil},
		{"a shell task whose text says sdlc stop, with a subagent's label nowhere", tasks(`{"type":"sdlc stop","command":"cd . && sdlc stop"}`), nil},
	} {
		t.Run("AC-3 "+c.name, func(t *testing.T) {
			root := storyUnderWay(t)
			if c.take != nil {
				c.take(t, root, storeAt(t, root))
			}
			log := debugLog(t)
			sentBack(t, stopAt(t, root, c.list, 0), 1, c.name)
			if lines := linesHolding(log.String(), ownLanding); len(lines) != 0 {
				t.Errorf("AC-3 the debug log says the story's own stop runs, and it does not:\n%s", log)
			}
		})
	}
}
