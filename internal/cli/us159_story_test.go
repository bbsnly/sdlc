package cli

// US-159 AC-3, the command: `sdlc story show <ID> [--json]` prints that story
// as the backlog holds it. "As the backlog holds it" is the whole point: the
// backlog keeps keys sdlc has no name for, so a story encoded again from
// model.Story would drop them.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// u159First and u159Second are two stories as a person writes them: keys sdlc
// does not know, in an order of their own, escapes, a number no float holds,
// and braces inside strings.
const u159First = `    {
      "x_ticket": 12345678901234567890,
      "id": "US-001",
      "title": "Reject <negative> totals & café",
      "status": "ready",
      "priority": 1,
      "x_nested": {"b": 1, "a": ["}", "{", "]"]},
      "acceptance_criteria": [
        {"id": "AC-1", "type": "WHEN", "text": "WHEN a total is negative, it is refused"}
      ]
    }`

const u159Second = `    {
      "id": "US-002",
      "title": "Another story entirely",
      "status": "todo",
      "x_last": true
    }`

const u159Backlog = "{\n  \"_doc\": \"the stories\",\n  \"stories\": [\n" + u159First + ",\n" + u159Second + "\n  ]\n}\n"

func u159Project(t *testing.T, backlog string) string {
	t.Helper()
	root := gitProjectInitialised(t)
	writeFile(t, root, "user_stories.json", backlog)
	return root
}

// u159Trimmed is text's lines with what indents them and ends them taken off:
// the common indentation of a story may stay or go.
func u159Trimmed(text string) []string {
	var out []string
	for line := range strings.SplitSeq(strings.TrimRight(text, "\r\n"), "\n") {
		out = append(out, strings.Trim(line, " \t\r"))
	}
	return out
}

// u159Value is JSON decoded with every number kept as it was written.
func u159Value(t *testing.T, raw string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	return v
}

func u159Shows(t *testing.T, id, want string) {
	t.Helper()
	r := mustRun(t, "story", "show", id)
	if got := u159Trimmed(r.stdout); !reflect.DeepEqual(got, u159Trimmed(want)) {
		t.Errorf("AC-3 story show %s printed\n%s\nwant the story as the backlog holds it and nothing else\n%s", id, r.stdout, want)
	}
	if r.stderr != "" {
		t.Errorf("AC-3 story show %s wrote to standard error:\n%s", id, r.stderr)
	}
	j := mustRun(t, "story", "show", id, "--json")
	u159Keys(t, j.stdout, "ok", "story")
	got, _ := u159Value(t, j.stdout).(map[string]any)
	if got["ok"] != true || !reflect.DeepEqual(got["story"], u159Value(t, want)) {
		t.Errorf("AC-3 story show %s --json printed\n%s\nwant ok and the story with every key it has", id, j.stdout)
	}
}

func TestUS159AC3StoryShowPrintsThatStoryAsTheBacklogHoldsIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, backlog string }{
		{"as written", u159Backlog},
		{"with a byte order mark", "\uFEFF" + u159Backlog},
		{"with the line endings of Windows", strings.ReplaceAll(u159Backlog, "\n", "\r\n")},
		// encoding/json reads a key whatever its case.
		{"with the stories under a key in another case", strings.Replace(u159Backlog, `"stories"`, `"Stories"`, 1)},
	} {
		t.Run("AC-3 "+c.name, func(t *testing.T) {
			u159Project(t, c.backlog)
			u159Shows(t, "US-001", u159First)
			u159Shows(t, "US-002", u159Second)
		})
	}
}

func TestUS159AC3StoryShowRefusesAStoryTheBacklogDoesNotHaveAndWritesNothing(t *testing.T) {
	t.Parallel()
	root := u159Project(t, u159Backlog)
	for _, id := range []string{"US-999", "us-001", "../US-001", "../../etc/passwd", "US-00", ""} {
		r := run(t, "story", "show", id)
		stfRefused(t, r, "SDLC-E0009", "US-002")
		u159RefusedJSON(t, run(t, "story", "show", id, "--json"), "SDLC-E0009")
	}
	stfRefused(t, run(t, "story", "show"), "SDLC-E0034")
	stfRefused(t, run(t, "story", "show", "US-001", "US-002"), "SDLC-E0034")
	mustRun(t, "story", "show", "US-001")
	if got := backlogBytes(t, root); got != u159Backlog {
		t.Errorf("AC-3 story show changed the backlog:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "stories", "US-001")); !os.IsNotExist(err) {
		t.Errorf("AC-3 story show made a directory for the story: %v", err)
	}
}

func TestUS159AC3StoryShowRefusesABacklogItCannotReadAsEveryReaderDoes(t *testing.T) {
	t.Parallel()
	root := u159Project(t, `{"stories":[`)
	stfRefused(t, run(t, "story", "show", "US-001"), "SDLC-E0008")
	if err := os.Remove(filepath.Join(root, "user_stories.json")); err != nil {
		t.Fatal(err)
	}
	stfRefused(t, run(t, "story", "show", "US-001"), "SDLC-E0007")
}

// THREATS T-3: a story is repository content, and a terminal or a model reads
// what is printed. A JSON string may hold these raw.
func TestUS159AC3StoryShowSpellsOutTheControlCharactersAStoryHolds(t *testing.T) {
	t.Parallel()
	u159Project(t, "{\"stories\":[{\"id\":\"US-001\",\"title\":\"a\u007fb\u009bc\",\"status\":\"ready\"}]}\n")
	r := mustRun(t, "story", "show", "US-001")
	if strings.ContainsAny(r.stdout, "\u007f\u009b") || !strings.Contains(r.stdout, `a\u007fb\u009bc`) {
		t.Errorf("AC-3 the control characters were not spelled out: %q", r.stdout)
	}
}

// A story's worktree holds the backlog trunk had committed; the live one is the
// main checkout's, which every other command reads.
func TestUS159AC3StoryShowInAStoryWorktreeReadsTheMainCheckoutsBacklog(t *testing.T) {
	t.Parallel()
	main, wt := ldWalked(t, ldWalk{})
	path := filepath.Join(main, "user_stories.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	live := bytes.Replace(raw, []byte(`"id"`), []byte(`"x_live": "only in the main checkout", "id"`), 1)
	writeFile(t, main, "user_stories.json", string(live))
	r := wtMust(t, wt, ldSession, "", "story", "show", "US-001")
	if !strings.Contains(r.stdout, "only in the main checkout") {
		t.Errorf("AC-3 story show in the worktree did not read the main checkout's backlog:\n%s", r.stdout)
	}
}
