package hook

// US-127 AC-7: a SubagentStop reads the story's trace from its end and stops
// at the hand-back it needs, so the call against a 4 MiB trace allocates no
// more than twice what the same call allocates against a trace of ten
// records, measured in this process with runtime.MemStats; what it decides
// and prints are unchanged.
//
// Two 4 MiB traces are measured (D-6): a realistic one, one line in fifty a
// hand-back, and one made of hand-backs only. Measured on the call alone, the
// forward reader at the base allocates 3.1x and 133x what it does against ten
// records: every hand-back is decoded and kept. A backward reader that keeps
// one block and decodes only the agent's hand-backs was seen at 1.0x on both.
// Each is 8 KiB short of 4 MiB, so that the agent's run is still recorded and
// the status it took from the hand-back can be read back: within one line of
// the limit the writer puts the truncated record in its place. The rest of the rows hold the reader to the forward reader's answer
// on the traces whose order matters (D-5, THREATS D-5); they pass at the base
// and are there so that the reader that replaces it gives the same status.
//
// Measured as us129_memory_test.go measures: each call cold, the least of
// three, the collector off during the call, and in a build without the race
// detector, under which sync.Pool drops what it is handed at random. Not
// parallel: MemStats counts every goroutine of the process.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

// us127Agent is the agent whose SubagentStop every row sends.
const us127Agent = "agent-us127"

// us127TraceSize is the size of the 4 MiB traces measured.
const us127TraceSize = 4<<20 - 8<<10

// us127Line is one trace line of the kind and fields given.
func us127Line(i int, kind string, fields map[string]any) string {
	rec := map[string]any{"v": 1, "at": fmt.Sprintf("2026-11-05T09:%02d:%02d.000Z", i/60%60, i%60), "kind": kind}
	maps.Copy(rec, fields)
	raw, err := json.Marshal(rec)
	if err != nil {
		panic(err)
	}
	return string(raw) + "\n"
}

func us127HandBack(i int, id, status string) string {
	return us127Line(i, "handback", map[string]any{"agent_type": "sdlc:sdet", "agent_id": id, "status": status})
}

// us127Filler is line i of a realistic trace: turns, shells and refusals,
// and one line in fifty a hand-back of another agent.
func us127Filler(i int) string {
	switch {
	case i%50 == 0:
		return us127HandBack(i, fmt.Sprintf("agent-%06d", i), "done")
	case i%7 == 0:
		return us127Line(i, "turn", map[string]any{"prompt_id": fmt.Sprintf("p%d", i),
			"models": map[string]any{"m-main": map[string]any{"input": 1200, "cache_read": 30000, "cache_written": 900, "output": 400}}, "responses": 3})
	case i%11 == 0:
		return us127Line(i, "refusal", map[string]any{"rule": "loop-state-through-the-tool", "tool": "Bash", "agent_type": "sdlc:implementer"})
	default:
		return us127Line(i, "shell", map[string]any{"agent_type": "sdlc:implementer", "class": "test", "program": "go",
			"duration_ms": 1000 + i%977, "outcome": "pass"})
	}
}

// us127Trace is a trace of about size bytes made of filler, ending in the
// agent's hand-back with status blocked.
func us127Trace(size int, filler func(int) string) string {
	var b strings.Builder
	last := us127HandBack(1, us127Agent, "blocked")
	for i := 1; b.Len()+len(last) < size; i++ {
		line := filler(i)
		if b.Len()+len(line)+len(last) > size {
			break
		}
		b.WriteString(line)
	}
	b.WriteString(last)
	return b.String()
}

// us127Stop is the SubagentStop of us127Agent, whose last message says done,
// against a fresh project whose story's trace is body; it returns what the
// hook printed and the status the agent's run was recorded with.
func us127Stop(t *testing.T, l swLayout, body string) (stdout, status string) {
	t.Helper()
	stdout = us127Call(t, l)
	return stdout, us127Recorded(t, l, len(body))
}

// us127Call is the SubagentStop alone, without reading back what it
// recorded: what AC-7 measures is the hook's, and reading the 4 MiB trace
// back is the test's.
func us127Call(t *testing.T, l swLayout) string {
	t.Helper()
	payload := map[string]any{"hook_event_name": "SubagentStop", "session_id": swHeld, "cwd": l.wt,
		"agent_type": "sdlc:sdet", "agent_id": us127Agent, "stop_hook_active": false,
		"last_assistant_message": `{"status":"done"}`}
	var out bytes.Buffer
	if code := RunHosted([]string{"SubagentStop"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": l.wt}), Host{Transcripts: us129NoTranscripts}); code != 0 {
		t.Fatalf("SubagentStop exited %d", code)
	}
	return out.String()
}

// us127TraceFile is where the hook keeps A-1's trace in layout l.
func us127TraceFile(l swLayout) string {
	return filepath.Join(l.main, ".sdlc", "stories", "A-1", "trace.jsonl")
}

// us127Recorded is the status of the agent run the stop appended after the
// first from bytes of the trace.
func us127Recorded(t *testing.T, l swLayout, from int) string {
	t.Helper()
	raw, err := os.ReadFile(us127TraceFile(l))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= from {
		t.Fatalf("the SubagentStop recorded no run in %s", us127TraceFile(l))
	}
	var run struct {
		Kind    string `json:"kind"`
		AgentID string `json:"agent_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw[from:]), &run); err != nil || run.Kind != "agent_run" || run.AgentID != us127Agent {
		t.Fatalf("the SubagentStop appended %q, want one agent run of %s (%v)", raw[from:], us127Agent, err)
	}
	return run.Status
}

// us127Project is swCheckouts with A-1's trace written as body.
func us127Project(t *testing.T, body string) swLayout {
	t.Helper()
	l := swCheckouts(t)
	write(t, l.main, ".sdlc/stories/A-1/trace.jsonl", body)
	return l
}

// us127Allocated is the fewest bytes any of three cold SubagentStop calls
// allocated against a trace of body, each on a project of its own, and the
// status the last one recorded.
func us127Allocated(t *testing.T, body string) (uint64, string) {
	t.Helper()
	us127Stop(t, us127Project(t, body), body)
	least, status := ^uint64(0), ""
	for range 3 {
		l := us127Project(t, body)
		runtime.GC()
		runtime.GC()
		gc := debug.SetGCPercent(-1)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		us127Call(t, l)
		runtime.ReadMemStats(&after)
		debug.SetGCPercent(gc)
		least, status = min(least, after.TotalAlloc-before.TotalAlloc), us127Recorded(t, l, len(body))
	}
	return least, status
}

func TestUS127AC7ASubagentStopAgainstA4MiBTraceAllocatesAtMostTwiceWhatItDoesAgainstTenRecords(t *testing.T) {
	if us129Race {
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v",
			"-run", "^TestUS127AC7ASubagentStopAgainstA4MiBTraceAllocatesAtMostTwiceWhatItDoesAgainstTenRecords$", ".")
		cmd.Env = append(os.Environ(), "GOFLAGS=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("AC-7 without the race detector:\n%s", out)
		}
		t.Logf("AC-7 without the race detector:\n%s", out)
		return
	}
	var ten strings.Builder
	for i := 1; i < 10; i++ {
		ten.WriteString(us127Filler(i))
	}
	ten.WriteString(us127HandBack(10, us127Agent, "blocked"))
	small, status := us127Allocated(t, ten.String())
	if status != "blocked" {
		t.Fatalf("AC-7 against ten records the run was recorded %q, want blocked from the hand-back", status)
	}
	for _, c := range []struct {
		name string
		body string
	}{
		{"AC-7 a realistic 4 MiB trace, one line in fifty a hand-back", us127Trace(us127TraceSize, us127Filler)},
		{"AC-7 a 4 MiB trace of hand-backs only", us127Trace(us127TraceSize, func(i int) string {
			return us127HandBack(i, fmt.Sprintf("agent-%06d", i), "done")
		})},
	} {
		if len(c.body) < us127TraceSize-4096 || len(c.body) > us127TraceSize {
			t.Fatalf("%s: the trace is %d bytes, want about %d", c.name, len(c.body), us127TraceSize)
		}
		got, status := us127Allocated(t, c.body)
		t.Logf("%s: %d bytes against %d for ten records (%.2fx)", c.name, got, small, float64(got)/float64(small))
		if status != "blocked" {
			t.Errorf("%s: the run was recorded %q, want blocked from the agent's hand-back", c.name, status)
		}
		if got > 2*small {
			t.Errorf("%s: the SubagentStop allocated %d bytes, more than twice the %d it allocates against ten records",
				c.name, got, small)
		}
	}
}

// The status the reader finds is the forward reader's on every trace whose
// order or shape decides it. Each row passes at the base.
func TestUS127AC7TheHandBackFoundIsTheOneTheForwardReaderFinds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, body, want string
	}{
		{"AC-7 the newest of the agent's hand-backs wins",
			us127HandBack(1, us127Agent, "blocked") + us127HandBack(2, "other", "done") + us127HandBack(3, us127Agent, "blocked") +
				us127Filler(4), "blocked"},
		{"AC-7 an older hand-back does not win over a newer one",
			us127HandBack(1, us127Agent, "done") + us127HandBack(2, us127Agent, "blocked"), "blocked"},
		{"AC-7 another agent's newer hand-back is not the agent's",
			us127HandBack(1, us127Agent, "blocked") + us127HandBack(2, "agent-other", "done") + us127Filler(3), "blocked"},
		{"AC-7 nothing after the first truncated record is read",
			us127HandBack(1, us127Agent, "blocked") + us127Line(2, "truncated", map[string]any{"size": 4194000}) +
				us127HandBack(3, us127Agent, "done"), "blocked"},
		{"AC-7 a hand-back only after the truncated record is no hand-back: the last message decides",
			us127Filler(1) + us127Line(2, "truncated", map[string]any{"size": 4194000}) + us127HandBack(3, us127Agent, "blocked"), "done"},
		{"AC-7 a malformed line is passed over",
			us127HandBack(1, us127Agent, "blocked") + "{\"v\":1,\"kind\":\"handback\",\"agent_id\":\"" + us127Agent + "\",\"status\":\"do\n" +
				"not json at all\n", "blocked"},
		{"AC-7 the newest hand-back of the agent with no known status leaves it to the last message",
			us127HandBack(1, us127Agent, "blocked") + us127HandBack(2, us127Agent, "unknown"), "done"},
		{"AC-7 a trace with no hand-back of the agent leaves it to the last message",
			us127Filler(1) + us127HandBack(2, "agent-other", "blocked"), "done"},
		{"AC-7 an empty trace leaves it to the last message", "", "done"},
	} {
		body := c.body
		l := us127Project(t, body)
		stdout, status := us127Stop(t, l, body)
		if strings.TrimSpace(stdout) != `{"continue":true}` && strings.TrimSpace(stdout) != "" {
			t.Errorf("%s: SubagentStop printed %q", c.name, stdout)
		}
		if status != c.want {
			t.Errorf("%s: the run was recorded %q, want %q", c.name, status, c.want)
		}
	}
}
