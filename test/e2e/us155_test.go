// US-155 end to end, with the built binary through the launcher. A listed
// subagent holds the count however long the wait has lasted, and only a stop
// with none listed is counted; the thirty minutes run from that stop (AC-5,
// with AC-2 and the person's reading A-1). And a stop made while the story's
// own `sdlc stop` runs, as the runbook now starts it in the background, is let
// through, where another story's is not (AC-3, A-2, D-2).
//
// Nothing waits on a clock (D-4): time passes by moving back every time the
// sandbox's stop-blocks.json holds, as a stop of 0.7.x or of this story wrote
// it. Where the file holds none, there is nothing for time to move.

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// us155CountPath is the sandbox's stop-blocks.json, "" where the hook has kept
// none.
func (sb sandbox) us155CountPath() string {
	for _, dir := range []string{sb.tree(), sb.repo} {
		if path := filepath.Join(dir, ".sdlc", "state", "stop-blocks.json"); exists(path) {
			return path
		}
	}
	return ""
}

// us155TimePasses moves every time the count file holds back by d, which is
// d passing for the binary that reads it.
func (sb sandbox) us155TimePasses(t *testing.T, d time.Duration) {
	t.Helper()
	path := sb.us155CountPath()
	if path == "" {
		return
	}
	var kept map[string]json.RawMessage
	readJSON(t, path, &kept)
	for _, key := range []string{"waiting_since", "unlisted_since"} {
		raw, ok := kept[key]
		if !ok {
			continue
		}
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			t.Fatalf("%s in stop-blocks.json is not a string: %s", key, raw)
		}
		at, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t.Fatalf("%s in stop-blocks.json is not RFC 3339: %q", key, text)
		}
		moved, err := json.Marshal(at.Add(-d).UTC().Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		kept[key] = moved
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw)+"\n")
}

// us155Blocks is how many stops the count file says were counted, and none
// where there is no file.
func (sb sandbox) us155Blocks(t *testing.T) int {
	t.Helper()
	if sb.us155CountPath() == "" {
		return 0
	}
	return sb.stopCountKept(t).Blocks
}

// AC-5: a stop with one subagent listed, a second 31 minutes later with
// another still listed, and a stop with none listed; only the last is counted.
// Then the thirty minutes run from that stop, and recording progress starts
// them, and the count, again.
func TestUS155AC5OnlyTheStopWithNoSubagentListedIsCountedHoweverLongTheWaitLasted(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	sb.works(t, sb.repo, "", "", "start")
	next := func(t *testing.T, after string) {
		t.Helper()
		if t.Failed() {
			t.Fatalf("%s did not hold, and every step after it starts from where it leaves the count", after)
		}
	}

	t.Run("AC-5 a stop with one subagent listed, then 31 minutes later another still listed, then none", func(t *testing.T) {
		sb.stops(t, "["+runningSubagent("agent-1")+","+runningSubagent("agent-2")+"]").letThrough(t, "AC-5 the first stop, two subagents listed")
		// The 31 minutes move only what a stop has kept. The code as it was keeps
		// waiting_since at the first stop let through, and measured from there the
		// next listed stop is counted; under the story a listed stop keeps nothing,
		// so here they move nothing, and the clock is shown by the next subtest.
		sb.us155TimePasses(t, 31*time.Minute)
		sb.stops(t, "["+runningShell+","+runningSubagent("agent-2")+"]").letThrough(t, "AC-5 31 minutes later, agent-1 reported and agent-2 still listed")
		if n := sb.us155Blocks(t); n != 0 {
			t.Fatalf("AC-5 the stops made while a subagent was listed were counted: %d", n)
		}
		s := sb.stops(t, "["+runningShell+"]")
		s.counted(t, 1, "AC-5 the stop with none listed")
		if c := sb.stopCountKept(t); c.Story != "US-001" || c.Blocks != 1 {
			t.Errorf("AC-5 the count after the three stops is %+v, want the last alone counted for US-001", c)
		}
	})
	next(t, "AC-5")

	t.Run("AC-5 the thirty minutes run from the stop with none listed", func(t *testing.T) {
		sb.us155TimePasses(t, 29*time.Minute)
		sb.stops(t, "["+runningSubagent("agent-3")+"]").letThrough(t, "AC-5 listed 29 minutes after it")
		sb.us155TimePasses(t, 2*time.Minute)
		sb.stops(t, "["+runningSubagent("agent-3")+"]").counted(t, 2, "AC-5 listed 31 minutes after it")
	})
	next(t, "AC-5")

	t.Run("AC-5 recording progress starts the count and the clock again", func(t *testing.T) {
		sb.works(t, sb.tree(), "", "", "gate", "dor", "pass", "--note", "the criteria are testable")
		sb.stops(t, "["+runningSubagent("agent-4")+"]").letThrough(t, "AC-5 listed after the gate was recorded")
		sb.us155TimePasses(t, 2*time.Hour)
		sb.stops(t, "["+runningSubagent("agent-4")+"]").letThrough(t, "AC-5 listed two hours after the gate was recorded")
		sb.stops(t, `[]`).counted(t, 1, "AC-5 the first stop with none listed after the gate")
	})
}

// AC-3, with D-2: the runbook starts the story's `sdlc stop` in the background
// and the session stops while it lands. That stop is let through, known from
// the landing lock the running stop holds; a stop of another story's session,
// whose own stop is not running, is counted as ever.
func TestUS155AC3AStopWhileTheStorysOwnSdlcStopLandsIsLetThroughAndAnotherStorysIsCounted(t *testing.T) {
	parallel(t)
	h := lkProject(t, "US-001", "US-002")
	locks := lkLocks(t, h.main)
	lkPutBack(t, locks)
	_, firstDone, firstOut := h.lkFirstInCommands(t)

	stop := func(s *ontoStory) string {
		t.Helper()
		return launch(t, h.main.binary, s.tree, "Stop", map[string]any{
			"hook_event_name": "Stop", "session_id": s.id, "cwd": s.tree, "stop_hook_active": false,
		})
	}
	if out := stop(h.stories[0]); out != carryOn {
		t.Errorf("AC-3 a stop of US-001's session while its own sdlc stop lands was answered %q, want %q", out, carryOn)
	}
	var second turn
	oneLine(t, stop(h.stories[1]), &second)
	if second.Decision != "block" {
		t.Errorf("AC-3 a stop of US-002's session while US-001's stop lands was not counted: %+v", second)
	}
	if _, err := os.Stat(filepath.Join(h.stories[0].tree, ".sdlc", "state", "stop-blocks.json")); err == nil {
		t.Error("AC-3 the stop let through while US-001 lands wrote a count")
	}

	h.letGo()
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("US-001's stop failed (%v) once let go:\n%s", err, firstOut.String())
		}
	case <-time.After(ontoPatience):
		t.Fatalf("US-001's stop never finished:\n%s", firstOut.String())
	}
}
