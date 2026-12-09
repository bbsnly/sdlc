package cli

// US-127 AC-8: `sdlc trace` folds each line as it reads it, straight into the
// line it measures where nothing could read otherwise, and through the map
// Read decodes into where something could: a key spelt with an escape or a
// capital, white space before a colon, a number with a point or more digits
// than a float64 holds, a value of the wrong type, a run or a turn recorded
// without its counts. What it prints for such a trace is byte for byte what
// the base printed: the odd-* goldens in testdata/us127 were captured from
// b3814eb through us127OddTracedStory.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/model"
)

// us127OddTracedStory is tracedStory with lines the fast reading cannot take
// added to T-1's trace.
func us127OddTracedStory(t *testing.T) {
	t.Helper()
	tracedStory(t)
	backslash := string(rune(0x5c))
	shell := func(d time.Duration, fields map[string]any) string { return record(t, "shell", d, fields) }
	lines := []string{
		strings.Replace(shell(45*time.Minute, map[string]any{"class": "test", "program": "go", "duration_ms": 2000, "outcome": "fail"}),
			`"class":`, `"cl`+backslash+`u0061ss":`, 1),
		strings.Replace(shell(46*time.Minute, map[string]any{"class": "build", "program": "go", "duration_ms": 700}),
			`"class":`, `"class" :`, 1),
		shell(47*time.Minute, map[string]any{"class": "test", "program": "go", "duration_ms": 12345678901234567, "outcome": "pass"}),
		shell(48*time.Minute, map[string]any{"class": "lint", "program": "go", "duration_ms": 1.5}),
		shell(49*time.Minute, map[string]any{"class": 5, "program": "go"}),
		shell(50*time.Minute, map[string]any{"Class": "fmt", "program": "go", "duration_ms": 40}),
		record(t, "turn", 3*time.Hour+12*time.Minute, map[string]any{"prompt_id": "p3", "models": map[string]any{"m-main": tok(70, 0, 0, 7)}}),
		record(t, "agent_run", 3*time.Hour+38*time.Minute, map[string]any{
			"agent_type": "Explore", "agent_id": "a9", "start": ms(3*time.Hour + 36*time.Minute), "end": ms(3*time.Hour + 38*time.Minute),
			"models": map[string]any{"m-haiku": tok(9, 0, 0, 3)},
		}),
	}
	path := filepath.Join(workdir(t), ".sdlc", "stories", "T-1", "trace.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

func TestUS127AC8TracePrintsWhatTheBasePrintedForLinesTheFastReadingCannotTake(t *testing.T) {
	t.Parallel()
	for command, args := range us127Commands {
		t.Run("AC8 odd "+command, func(t *testing.T) {
			t.Parallel()
			us127OddTracedStory(t)
			r := mustRun(t, args...)
			if got, want := us127Printed(t, r), us127Golden(t, "odd", command); got != want {
				t.Errorf("AC-8 sdlc %s printed otherwise than at the base:\n%s\nwant\n%s", strings.Join(args, " "), got, want)
			}
		})
	}
}

func TestUS127AC8TheFoldOfATraceThatIsNotOneRegularFileIsRefused(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), ".sdlc", "stories", "T-1")
	if err := os.MkdirAll(filepath.Join(dir, "trace.jsonl"), 0o750); err != nil {
		t.Fatal(err)
	}
	if fold, err := foldTrace(dir, replayOf(&model.Record{}, true)); err == nil || fold != nil {
		t.Errorf("AC-8 a trace that is a directory was folded: %v", err)
	}
}
