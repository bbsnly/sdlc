package trace

// US-127 AC-7 and AC-8: `sdlc trace` reads the trace as a stream through Each,
// and SubagentStop opens it with Open and reads it from its end. Each gives
// the lines Read would keep and says what Read says of the rest, the lines
// KindOf cannot be sure of included, and Open refuses what Read refuses.

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// us127Esc is line with every ~ made a backslash, so that a JSON escape reads
// as one in the source.
func us127Esc(line string) string { return strings.ReplaceAll(line, "~", string(rune(0x5c))) }

// us127Lines writes lines as the trace of a new story, and is its directory.
func us127Lines(t *testing.T, lines ...string) string {
	t.Helper()
	dir := storyDir(t)
	if err := os.WriteFile(filepath.Join(dir, traceName), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestUS127AC8EachGivesTheLinesReadKeepsInOrderAndSaysWhatReadSaysOfTheRest(t *testing.T) {
	t.Parallel()
	dir := us127Lines(t,
		`{"kind":"shell","class":"plain"}`,
		// White space around every token.
		`{ "kind" : "shell" , "class" : "spaced" }`,
		// A key with an escape, which KindOf is not sure of.
		us127Esc(`{"kind":"shell","cl~u0061ss":"escaped key"}`),
		// Numbers with an exponent, at the top and nested, which the map
		// decode takes.
		`{"kind":"shell","class":"exponent","duration_ms":1e3}`,
		`{"kind":"shell","class":"nested exponent","detail":[1,{"n":2e3}]}`,
		// A number the map decode refuses as out of range: skipped.
		`{"kind":"shell","class":"out of range","duration_ms":1e999}`,
		// A kind spelt with an escape, and a value with escaped quotes.
		us127Esc(`{"kind":"sh~u0065ll","class":"escaped kind"}`),
		`{"kind":"shell","class":"a \"quoted\" word"}`,
		// A truncated record whose time is spelt with an escape ends it.
		us127Esc(`{"kind":"truncated","at":"2026~u002d11-06T09:00:00.000Z"}`),
		`{"kind":"shell","class":"after the end"}`,
	)
	var classes []string
	reading, err := Each(dir, func(line []byte) {
		var r struct {
			Class string `json:"class"`
		}
		if json.Unmarshal(line, &r) != nil {
			t.Errorf("AC-8 Each gave a line that is not a record: %s", line)
		}
		classes = append(classes, r.Class)
	})
	if err != nil {
		t.Fatalf("AC-8 Each refused a trace Read reads: %v", err)
	}
	want := []string{"plain", "spaced", "escaped key", "exponent", "nested exponent", "escaped kind", `a "quoted" word`}
	if !reflect.DeepEqual(classes, want) {
		t.Errorf("AC-8 Each gave the records %q, want %q", classes, want)
	}
	if reading.Records != nil || reading.Skipped != 1 || !reading.Truncated || reading.TruncatedAt != "2026-11-06T09:00:00.000Z" {
		t.Errorf("AC-8 Each said %d records, %d skipped, truncated %v at %q; want none kept, 1 skipped, truncated at 2026-11-06T09:00:00.000Z",
			len(reading.Records), reading.Skipped, reading.Truncated, reading.TruncatedAt)
	}
	all, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Records) != len(want) || all.Skipped != reading.Skipped || all.Truncated != reading.Truncated || all.TruncatedAt != reading.TruncatedAt {
		t.Errorf("AC-8 Read kept %d records, skipped %d, truncated %v at %q, which Each does not say",
			len(all.Records), all.Skipped, all.Truncated, all.TruncatedAt)
	}
}

func TestUS127AC8KindOfIsNotSureOfALineWithAnEscapedKeyOrANumberWithAnExponent(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]struct {
		kind       string
		object     bool
		sure       bool
		truncateAt string
	}{
		`{"kind":"shell"}`:                                      {kind: "shell", object: true, sure: true},
		`{ "kind" : "shell" }`:                                  {kind: "shell", object: true, sure: true},
		us127Esc(`{"kind":"sh~u0065ll"}`):                       {kind: "shell", object: true, sure: true},
		us127Esc(`{"kind":"shell","n~u0061me":"x"}`):            {object: true},
		`{"kind":"shell","n":1e3}`:                              {object: true},
		`{"kind":"shell","n":[1,2E3]}`:                          {object: true},
		us127Esc(`{"kind":"truncated","at":"2026~u002d11-06"}`): {kind: "truncated", object: true, sure: true, truncateAt: "2026-11-06"},
		`["kind","shell"]`:                                      {sure: true},
		`{"kind":"shell"`:                                       {sure: true},
	} {
		kind, at, object, sure := KindOf([]byte(line))
		if kind != want.kind || at != want.truncateAt || object != want.object || sure != want.sure {
			t.Errorf("AC-8 KindOf(%s) = %q, %q, object %v, sure %v; want %q, %q, object %v, sure %v",
				line, kind, at, object, sure, want.kind, want.truncateAt, want.object, want.sure)
		}
	}
}

func TestUS127AC7OpenGivesTheTraceWithItsSizeAndRefusesWhatReadRefuses(t *testing.T) {
	t.Parallel()
	body := `{"kind":"shell","class":"test"}`
	dir := us127Lines(t, body)
	f, size, err := Open(dir)
	if err != nil {
		t.Fatalf("AC-7 Open refused a trace there is: %v", err)
	}
	raw, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil || string(raw) != body+"\n" || size != int64(len(body)+1) {
		t.Errorf("AC-7 Open gave %q of size %d (%v), want %q of size %d", raw, size, err, body+"\n", len(body)+1)
	}

	// No trace yet: every reader says it is not there, in words that name
	// no path (THREATS I4).
	missing := storyDir(t)
	if _, _, err := Open(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("AC-7 Open of a story with no trace said %v, want one errors.Is reads as not there", err)
	} else if msg := err.Error(); !strings.HasPrefix(msg, "the trace could not be read: ") || strings.Contains(msg, missing) {
		t.Errorf("AC-7 Open of a story with no trace said %q, want it under its fixed phrase and with no path", msg)
	}
	if _, err := Each(missing, func([]byte) { t.Error("AC-8 Each gave a line of a trace that is not there") }); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("AC-8 Each of a story with no trace said %v", err)
	}
	if _, err := Read(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read of a story with no trace said %v", err)
	}

	// A trace that is a directory is not one regular file.
	notOurs := storyDir(t)
	if err := os.Mkdir(filepath.Join(notOurs, traceName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(notOurs); !errors.Is(err, ErrNotOurs) {
		t.Errorf("AC-7 Open of a trace that is a directory said %v, want ErrNotOurs", err)
	}

	// A story directory that resolves outside its checkout.
	outside := t.TempDir()
	stories := filepath.Join(t.TempDir(), ".sdlc", "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(stories, "A-1")); err != nil {
		t.Skipf("no symbolic link could be made here: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, traceName), []byte(body+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(filepath.Join(stories, "A-1")); !errors.Is(err, ErrOutside) {
		t.Errorf("AC-7 Open of a story directory that leads outside the checkout said %v, want ErrOutside", err)
	}
	if _, err := Each(filepath.Join(stories, "A-1"), func([]byte) {}); !errors.Is(err, ErrOutside) {
		t.Errorf("AC-8 Each of a story directory that leads outside the checkout said %v, want ErrOutside", err)
	}
}
