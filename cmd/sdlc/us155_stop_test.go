package main

// US-155, the reader of the Stop event's task list where it is wired. Since
// decision D-1 the hook does not read `background_tasks` itself: Claude Code's
// profile at the host's edge does, and cmd/sdlc hands it to the hook. So the
// rules US-085 held in internal/hook -- an entry is a subagent by its exact
// label and nothing else, its status and its text are never read, a list that
// will not read is "cannot tell" and counts the stop (AC-4) -- are held here,
// through run, the binary's own entry point, against the reader the binary
// really uses. And the two things the wiring changes: a list the hook cannot
// read starts the thirty minutes (D-5), and a time 0.7.x kept as waiting_since
// is not one it measures from (AC-2).
//
// Run reads the machine's clock, so a time the count file holds is written
// relative to now, with minutes of room either side.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// stopCannotTell is what the debug log says, once, for a stop whose task list
// the hook cannot read.
const stopCannotTell = "cannot tell whether a subagent is running"

// Text an entry carries that the hook has no business keeping anywhere.
const (
	us155Description = "DESCRIPTION-THAT-MUST-NOT-BE-KEPT"
	us155Command     = "COMMAND-THAT-MUST-NOT-BE-KEPT"
	us155Prompt      = "PROMPT-THAT-MUST-NOT-BE-KEPT"
)

func us155Subagent() string {
	return `{"id":"agent-1","type":"subagent","status":"running","description":"` + us155Description +
		`","agent_type":"sdlc:researcher","prompt":"` + us155Prompt + `"}`
}

const us155Shell = `{"id":"sh-1","type":"shell","status":"running","description":"` + us155Description +
	`","command":"` + us155Command + `"}`

// us155Stopped is the hook's whole answer to one Stop, and its debug log.
type us155Stopped struct {
	stdout, stderr, log string
	code                int
}

// us155Stop hands run one Stop of the session working A-1, with list as the
// raw value of `background_tasks` ("" for none) and a debug file of its own.
func us155Stop(t *testing.T, root, list string) us155Stopped {
	t.Helper()
	fields := map[string]any{"hook_event_name": "Stop", "session_id": goldenSession, "cwd": root, "stop_hook_active": false}
	if list != "" {
		if !json.Valid([]byte(list)) {
			t.Fatalf("the test's own task list is not JSON: %s", list)
		}
		fields["background_tasks"] = json.RawMessage(list)
	}
	debug := filepath.Join(t.TempDir(), "debug.log")
	getenv := func(k string) string {
		if k == "SDLC_DEBUG_FILE" {
			return debug
		}
		return ""
	}
	var out, errOut bytes.Buffer
	code := run([]string{"hook", "Stop"}, strings.NewReader(goldenPayload(t, fields)), &out, &errOut, getenv)
	s := us155Stopped{stdout: out.String(), stderr: errOut.String(), code: code}
	if raw, err := os.ReadFile(debug); err == nil {
		s.log = string(raw)
	}
	return s
}

func (s us155Stopped) cannotTell() int { return strings.Count(s.log, stopCannotTell) }

// letThrough holds a stop to the ordinary allow and nothing else.
func (s us155Stopped) letThrough(t *testing.T, what string) {
	t.Helper()
	if s.stdout != "{\"continue\":true}\n" || s.stderr != "" || s.code != 0 {
		t.Errorf("%s: exit %d, stdout %q, stderr %q; want exactly {\"continue\":true}, a newline and nothing else", what, s.code, s.stdout, s.stderr)
	}
}

var us155ThisWas = regexp.MustCompile(`\(this was (\d+)\)\.$`)

// counted holds a stop to being sent back as the nth in a row, in the one line
// of JSON the protocol has and no other field.
func (s us155Stopped) counted(t *testing.T, n int, what string) {
	t.Helper()
	if s.stderr != "" || s.code != 0 || !strings.HasSuffix(s.stdout, "\n") || strings.Count(s.stdout, "\n") != 1 {
		t.Fatalf("%s: exit %d, stderr %q, stdout %q; want one line on stdout and nothing else", what, s.code, s.stderr, s.stdout)
	}
	dec := json.NewDecoder(strings.NewReader(s.stdout))
	dec.DisallowUnknownFields()
	var r struct {
		Continue      bool   `json:"continue"`
		Decision      string `json:"decision"`
		Reason        string `json:"reason"`
		SystemMessage string `json:"systemMessage"`
	}
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: stdout is not the JSON the protocol has: %v\n%q", what, err, s.stdout)
	}
	m := us155ThisWas.FindStringSubmatch(r.Reason)
	if !r.Continue || r.Decision != "block" || m == nil || m[1] != strconv.Itoa(n) {
		t.Fatalf("%s: the stop was not sent back as stop %d: %q", what, n, s.stdout)
	}
}

// keptNothing holds a stop to having put none of an entry's text in what it
// printed, its debug log or any file under .sdlc.
func (s us155Stopped) keptNothing(t *testing.T, root, what string) {
	t.Helper()
	for _, text := range []string{us155Description, us155Command, us155Prompt} {
		if strings.Contains(s.stdout+s.stderr+s.log, text) {
			t.Errorf("%s: the hook kept %s:\nstdout %q\nstderr %q\nlog %s", what, text, s.stdout, s.stderr, s.log)
		}
	}
	err := filepath.WalkDir(filepath.Join(root, ".sdlc"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, text := range []string{us155Description, us155Command, us155Prompt} {
			if bytes.Contains(raw, []byte(text)) {
				t.Errorf("%s: %s holds %s", what, path, text)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// us155CountFile is where the project keeps its count of stops.
func us155CountFile(root string) string {
	return filepath.Join(root, ".sdlc", "state", "stop-blocks.json")
}

// us155Count is the count file's keys and raw values; nil where there is none.
func us155Count(t *testing.T, root string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(us155CountFile(root))
	if err != nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("stop-blocks.json is not a JSON object: %v\n%s", err, raw)
	}
	return fields
}

// us155KeepTime writes into the count file, as an earlier stop left it, a
// count of blocks at the record's present progress and the time at, under key.
func us155KeepTime(t *testing.T, root string, blocks int, key string, at time.Time) {
	t.Helper()
	us155Stop(t, root, `[]`) // writes the count at the record's present progress
	fields := us155Count(t, root)
	if fields == nil {
		t.Fatal("the first stop kept no count")
	}
	fields["blocks"] = json.RawMessage(strconv.Itoa(blocks))
	delete(fields, "unlisted_since")
	delete(fields, "waiting_since")
	fields[key] = json.RawMessage(`"` + at.UTC().Format(time.RFC3339) + `"`)
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(us155CountFile(root), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The list holds shell commands, monitors, workflows and teammates, and each
// entry's label is the one thing in it the reader goes by: the documented
// string, exactly (US-085's rows, held where the reader now is).
func TestAC4TheBinarysReaderTakesOnlyTheExactLabelSubagentForASubagent(t *testing.T) {
	var fifty []string
	for i := range 50 {
		fifty = append(fifty, fmt.Sprintf(`{"id":"sh-%d","type":"shell","status":"running"}`, i))
	}
	for name, list := range map[string]string{
		"an entry with the label and nothing else":           `[{"type":"subagent"}]`,
		"an entry as the reference describes it":             "[" + us155Subagent() + "]",
		"a subagent after a shell command":                   "[" + us155Shell + "," + us155Subagent() + "]",
		"a subagent after fifty other entries":               "[" + strings.Join(append(fifty, us155Subagent()), ",") + "]",
		"a subagent beside an entry whose label is a number": `[{"type":5},{"type":"subagent"}]`,
		"a subagent beside an entry with no label":           `[{"id":"x"},{"type":"subagent"}]`,
		"a subagent with fields nobody documented":           `[{"type":"subagent","new_field":{"deep":[1,2,{"a":null}]}}]`,
		"a status of completed":                              `[{"type":"subagent","status":"completed"}]`,
		"a status of failed":                                 `[{"type":"subagent","status":"failed"}]`,
		"an empty status":                                    `[{"type":"subagent","status":""}]`,
		"no status":                                          `[{"type":"subagent","id":"a"}]`,
		"a status that is a number":                          `[{"type":"subagent","status":5}]`,
		"a description that is a number":                     `[{"type":"subagent","description":7}]`,
		"a status that is an object":                         `[{"type":"subagent","status":{"state":"done"}}]`,
		"a status that is null":                              `[{"type":"subagent","status":null}]`,
		"a description that is a list":                       `[{"type":"subagent","description":["a","b"]}]`,
		"an agent type that is a number":                     `[{"type":"subagent","agent_type":7}]`,
		"a command that is an object":                        `[{"type":"subagent","command":{"argv":["sleep","1"]}}]`,
	} {
		t.Run("AC-4 holds the count: "+name, func(t *testing.T) {
			root := goldenProject(t)
			s := us155Stop(t, root, list)
			s.letThrough(t, name)
			if n := s.cannotTell(); n != 0 {
				t.Errorf("AC-4 %s: the debug log says %d times that the hook %s, and it could", name, n, stopCannotTell)
			}
			s.keptNothing(t, root, name)
		})
	}

	for name, list := range map[string]string{
		"an empty list":                 `[]`,
		"a shell command":               "[" + us155Shell + "]",
		"a monitor":                     `[{"id":"m","type":"monitor","status":"running"}]`,
		"a workflow":                    `[{"id":"w","type":"workflow","status":"running"}]`,
		"a teammate":                    `[{"id":"t","type":"teammate","status":"running"}]`,
		"the raw discriminant":          `[{"id":"a","type":"local_agent","status":"running"}]`,
		"a capital letter":              `[{"type":"Subagent"}]`,
		"capitals":                      `[{"type":"SUBAGENT"}]`,
		"a space after":                 `[{"type":"subagent "}]`,
		"a space before":                `[{"type":" subagent"}]`,
		"a hyphen":                      `[{"type":"sub-agent"}]`,
		"the plural":                    `[{"type":"subagents"}]`,
		"a longer label":                `[{"type":"subagent_task"}]`,
		"the label agent":               `[{"type":"agent"}]`,
		"an empty label":                `[{"type":""}]`,
		"a label that is true":          `[{"type":true}]`,
		"a label that is a number":      `[{"type":5}]`,
		"a label that is null":          `[{"type":null}]`,
		"every other kind at once":      `[{"type":"shell"},{"type":"monitor"},{"type":"workflow"},{"type":"teammate"}]`,
		"a label that is a list":        `[{"type":["subagent"]}]`,
		"a label that is an object":     `[{"type":{"subagent":true}}]`,
		"no label at all":               `[{"id":"a","status":"running","agent_type":"subagent"}]`,
		"the label under another key":   `[{"kind":"subagent","task_type":"subagent","type ":"subagent"}]`,
		"an entry that is null":         `[null]`,
		"an entry that is empty":        `[{}]`,
		"subagent said everywhere else": `[{"id":"subagent","type":"shell","status":"subagent","description":"subagent","agent_type":"subagent","command":"subagent"}]`,
	} {
		t.Run("AC-4 does not hold the count: "+name, func(t *testing.T) {
			root := goldenProject(t)
			s := us155Stop(t, root, list)
			s.counted(t, 1, name)
			if n := s.cannotTell(); n != 0 {
				t.Errorf("AC-4 %s: the debug log says %d times that the hook %s, and it could", name, n, stopCannotTell)
			}
			s.keptNothing(t, root, name)
		})
	}
}

// Every way the reader is left unable to tell. A field of the wrong type in
// the payload would make the whole payload unreadable, and an unreadable
// payload is let through uncounted: a list that will not read would have been
// a way never to be counted. So it counts the stop, with one line in the debug
// log, and, under the person's reading A-1 with D-5, starts the thirty minutes.
func TestAC4AStopWhoseListTheBinaryCannotReadIsCountedAndStartsTheClock(t *testing.T) {
	for name, list := range map[string]string{
		"no list":                               "",
		"null":                                  `null`,
		"a string":                              `"subagent"`,
		"a number":                              `5`,
		"true":                                  `true`,
		"one entry that is not in a list":       `{"type":"subagent"}`,
		"an empty object":                       `{}`,
		"a list of a string":                    `["subagent"]`,
		"a list of a number":                    `[5]`,
		"a list of a list":                      `[[{"type":"subagent"}]]`,
		"a subagent beside an unreadable entry": `[{"type":"subagent"},"x"]`,
		"an unreadable entry before a subagent": `[7,{"type":"subagent"}]`,
		"text an entry should not be":           `[` + us155Subagent() + `,"` + us155Description + `"]`,
	} {
		t.Run("AC-4 "+name, func(t *testing.T) {
			root := goldenProject(t)
			before := time.Now().UTC().Add(-time.Second)
			s := us155Stop(t, root, list)
			s.counted(t, 1, name)
			if n := s.cannotTell(); n != 1 {
				t.Errorf("AC-4 %s: %d lines of the debug log say the hook %s, want exactly one:\n%s", name, n, stopCannotTell, s.log)
			}
			s.keptNothing(t, root, name)
			var since string
			if raw, ok := us155Count(t, root)["unlisted_since"]; !ok || json.Unmarshal(raw, &since) != nil {
				t.Fatalf("AC-4 %s: the count file keeps no unlisted_since: %v", name, us155Count(t, root))
			}
			if at, err := time.Parse(time.RFC3339, since); err != nil || at.Before(before.Truncate(time.Second)) || at.After(time.Now()) {
				t.Errorf("AC-4 %s: unlisted_since is %q, want the time of this stop", name, since)
			}
		})
	}
}

// "Waits" is the ordinary allow and nothing new in the protocol: the host
// wakes the session when the subagent reports. And a count file 0.7.x left
// mid-wait, its waiting_since long past, does not end a wait that is open for
// as long as a subagent is listed (AC-2), where the new time does.
func TestAC2TheBinaryLetsAListedStopThroughUntilThirtyMinutesAfterAStopWithNoneListed(t *testing.T) {
	t.Run("AC-2 a subagent listed and no count kept", func(t *testing.T) {
		root := goldenProject(t)
		us155Stop(t, root, "["+us155Shell+","+us155Subagent()+"]").letThrough(t, "a subagent listed")
		if fields := us155Count(t, root); fields != nil {
			t.Errorf("AC-2 a stop that only waited wrote the count file: %v", fields)
		}
	})
	t.Run("AC-2 a waiting_since of 0.7.x, long past", func(t *testing.T) {
		root := goldenProject(t)
		us155KeepTime(t, root, 2, "waiting_since", time.Now().Add(-2*time.Hour))
		us155Stop(t, root, "["+us155Subagent()+"]").letThrough(t, "a subagent listed")
	})
	t.Run("AC-2 an unlisted_since twenty minutes past", func(t *testing.T) {
		root := goldenProject(t)
		us155KeepTime(t, root, 2, "unlisted_since", time.Now().Add(-20*time.Minute))
		us155Stop(t, root, "["+us155Subagent()+"]").letThrough(t, "a subagent listed")
	})
	t.Run("AC-2 an unlisted_since forty minutes past", func(t *testing.T) {
		root := goldenProject(t)
		us155KeepTime(t, root, 2, "unlisted_since", time.Now().Add(-40*time.Minute))
		us155Stop(t, root, "["+us155Subagent()+"]").counted(t, 3, "a subagent listed forty minutes after a stop with none")
	})
}
