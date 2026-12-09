package cli

// US-127 AC-8: `sdlc trace <ID>` and `sdlc trace --all` (D-7: a bare
// `sdlc trace` prints its usage) read the trace as a stream, and against a
// 4 MiB trace allocate no more than twice the bytes of the traces they read
// (at 37e3ac8, 77 MB for a 4 MiB trace). What they print, with and without
// --json, is byte for byte what the story's base, b3814eb, printed for the
// same trace: the goldens in testdata/us127 were captured from it, through
// these same fixtures.
//
// Two traces: tracedStory's T-1, small and made by hand to reach every part of
// the report, a malformed line and a kind from a newer sdlc among them; and
// T-1 again with a 4 MiB trace made line by line from a fixed pattern, with
// the same kinds and the lines a reader has to pass over. The allocation is
// measured as us129_memory_test.go measures it: the least of three cold calls,
// the collector off during each, in a build without the race detector.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// us127BigTrace is the size of the 4 MiB trace: 8 KiB short of the limit, as
// a trace the writer was still taking records into is.
const us127BigTrace = 4<<20 - 8<<10

// us127TraceLine is line i of the 4 MiB trace.
func us127TraceLine(t *testing.T, i int) string {
	t.Helper()
	d := 4*time.Hour + time.Duration(i)*time.Second
	switch {
	case i%997 == 0:
		return `{"v":1,"at":"2026-10-01T10:31:00.000Z","kind":"agent_ru`
	case i%991 == 0:
		return record(t, "a_kind_from_a_newer_sdlc", d, map[string]any{"x": i})
	case i%61 == 0:
		return record(t, "agent_run", d, map[string]any{
			"agent_type": []string{"sdlc:sdet", "sdlc:verifier", "sdlc:implementer", "Explore"}[i%4], "agent_id": fmt.Sprintf("b%d", i),
			"start": ms(d - 10*time.Minute), "end": ms(d), "effort": "high", "asked_model": "opus", "asked_effort": "high",
			"models": map[string]any{"m-opus": tok(100+i%13, 300, 100, 50)}, "responses": 4, "peak_context": 400 + i%101,
			"tools": map[string]any{"Read": 3, "Bash": i % 7}, "status": []string{"done", "blocked"}[i%2],
		})
	case i%53 == 0:
		return record(t, "handback", d, map[string]any{"agent_type": "sdlc:sdet", "agent_id": fmt.Sprintf("b%d", i), "status": "done"})
	case i%23 == 0:
		return record(t, "refusal", d, map[string]any{"rule": "loop-state-through-the-tool", "agent_type": "sdlc:implementer", "tool": "Bash"})
	case i%17 == 0:
		return record(t, "diff", d, map[string]any{"files": i % 9, "added": i % 200, "removed": i % 50, "test_files": 1, "test_added": 10, "test_removed": 0})
	case i%5 == 0:
		return record(t, "turn", d, map[string]any{"prompt_id": fmt.Sprintf("p%d", i), "models": map[string]any{"m-main": tok(1000+i%17, 0, 0, 10)}, "responses": 2})
	default:
		outcome := map[string]any{"agent_type": "sdlc:implementer", "class": "test", "program": "go", "duration_ms": 1000 + i%977, "outcome": "pass"}
		if i%3 == 0 {
			outcome = map[string]any{"class": "git", "program": "git", "duration_ms": 10 + i%31}
		}
		return record(t, "shell", d, outcome)
	}
}

// us127BigTracedStory is tracedStory with T-1's trace replaced by the 4 MiB
// one, and the trace's size.
func us127BigTracedStory(t *testing.T) int {
	t.Helper()
	tracedStory(t)
	var b strings.Builder
	for i := 1; ; i++ {
		line := us127TraceLine(t, i) + "\n"
		if b.Len()+len(line) > us127BigTrace {
			break
		}
		b.WriteString(line)
	}
	writeFile(t, workdir(t), ".sdlc/stories/T-1/trace.jsonl", b.String())
	return b.Len()
}

// us127Commands are the four ways AC-8 names, by the golden each is held to.
var us127Commands = map[string][]string{
	"one":      {"trace", "T-1"},
	"one-json": {"trace", "T-1", "--json"},
	"all":      {"trace", "--all"},
	"all-json": {"trace", "--all", "--json"},
}

// us127Golden is what the base printed for the fixture and command named.
func us127Golden(t *testing.T, fixture, command string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "us127", fixture+"-"+command+".golden"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// us127Printed is what a command printed, with the project's path, which a
// copy of the fixture moves, put back to the one the goldens hold.
func us127Printed(t *testing.T, r result) string {
	t.Helper()
	return strings.ReplaceAll(r.stdout, workdir(t), "<project>")
}

func TestUS127AC8TracePrintsByteForByteWhatItPrintedAtTheBase(t *testing.T) {
	t.Parallel()
	for fixture, build := range map[string]func(t *testing.T){
		"small": tracedStory,
		"big":   func(t *testing.T) { t.Helper(); us127BigTracedStory(t) },
	} {
		for command, args := range us127Commands {
			t.Run("AC8 "+fixture+" "+command, func(t *testing.T) {
				t.Parallel()
				build(t)
				r := mustRun(t, args...)
				if got, want := us127Printed(t, r), us127Golden(t, fixture, command); got != want {
					t.Errorf("AC-8 sdlc %s printed otherwise than at the base:\n%s\nwant\n%s", strings.Join(args, " "), got, want)
				}
			})
		}
	}
}

func TestUS127AC8TraceAgainstA4MiBTraceAllocatesAtMostTwiceTheTracesSize(t *testing.T) {
	if us127Race {
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v",
			"-run", "^TestUS127AC8TraceAgainstA4MiBTraceAllocatesAtMostTwiceTheTracesSize$", ".")
		cmd.Env = append(os.Environ(), "GOFLAGS=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("AC-8 without the race detector:\n%s", out)
		}
		t.Logf("AC-8 without the race detector:\n%s", out)
		return
	}
	for _, args := range us127Commands {
		least := ^uint64(0)
		size := 0
		for range 3 {
			size = us127BigTracedStory(t)
			mustRun(t, "status")
			runtime.GC()
			runtime.GC()
			gc := debug.SetGCPercent(-1)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			r := run(t, args...)
			runtime.ReadMemStats(&after)
			debug.SetGCPercent(gc)
			if r.code != 0 {
				t.Fatalf("sdlc %s exited %d:\n%s", strings.Join(args, " "), r.code, r.stderr)
			}
			least = min(least, after.TotalAlloc-before.TotalAlloc)
		}
		t.Logf("AC-8 sdlc %s: %d bytes against a trace of %d (%.2fx)", strings.Join(args, " "), least, size, float64(least)/float64(size))
		if least > 2*uint64(size) {
			t.Errorf("AC-8 sdlc %s allocated %d bytes against a %d-byte trace, more than twice its size", strings.Join(args, " "), least, size)
		}
	}
}
