package hook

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
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/pathrules"
	"github.com/bbsnly/sdlc/internal/store"
)

// noEnv is a project with nothing set, so a test opts in to what it needs.
func noEnv(string) string { return "" }

func env(pairs map[string]string) func(string) string {
	return func(k string) string { return pairs[k] }
}

// working is the Claude Code session that started the story in loopProject. The
// calls the tests make come from it unless they say otherwise.
const working = "session-a"

// loopProject makes a project that takes part in the loop with an iteration
// running on story A-1, started in the session working, which is the only state
// in which anything is enforced.
func loopProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	write(t, root, ".sdlc/config.json", `{"version":1}`)
	write(t, root, ".sdlc/state/active", "A-1\n")
	write(t, root, ".sdlc/state/session", working+"\n")
	// `sdlc start` takes a story from the backlog, so the story being worked on
	// is always in it; the commit gate reads its risk tier there.
	write(t, root, "user_stories.json", `{"stories":[{"id":"A-1","title":"Invoices","status":"in_progress"}]}`+"\n")
	return root
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mustMarshal encodes an event the way Claude Code would send it. The events in
// these tests hold only strings and maps of strings, so an error is a mistake
// in the test and not a case to handle.
func mustMarshal(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("the test's event does not encode: " + err.Error())
	}
	return string(raw)
}

func event(root, tool, agent, path string) string {
	e := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working,
		"tool_name":  tool,
		"cwd":        root,
		"tool_input": map[string]string{"file_path": path},
	}
	if agent != "" {
		e["agent_type"] = agent
	}
	return mustMarshal(e)
}

type reply struct {
	Continue           bool   `json:"continue"`
	SystemMessage      string `json:"systemMessage"`
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

func call(t *testing.T, stdin string, getenv func(string) string) reply {
	t.Helper()
	var out bytes.Buffer
	if code := Run([]string{"PreToolUse"}, strings.NewReader(stdin), &out, io.Discard, getenv); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var r reply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
	}
	return r
}

func denied(r reply) bool { return r.HookSpecificOutput.PermissionDecision == "deny" }

// ------------------------------------------------------------------ shape

func TestRunAlwaysEmitsExactlyOneJSONObject(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, stdin string
		args        []string
		// wantExact pins the whole reply down, for the events whose payload is
		// too broken to name a session or a file: nothing else has grounds to
		// say anything at all.
		wantExact string
	}{
		{"no args", "", nil, ""},
		{"event, empty stdin", "", []string{"PreToolUse"}, ""},
		{"event with payload", `{"tool_name":"Bash"}`, []string{"PreToolUse"}, ""},
		{"garbage stdin", "not json at all", []string{"PreToolUse"}, `{"continue":true}`},
		{"null payload", "null", []string{"PreToolUse"}, ""},
		{"garbage stdin, Stop", "not json at all", []string{"Stop"}, `{"continue":true}`},
		{"garbage stdin, PostToolUse", "not json at all", []string{"PostToolUse"}, `{"continue":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if code := Run(tc.args, strings.NewReader(tc.stdin), &out, io.Discard, noEnv); code != 0 {
				t.Fatalf("exit %d", code)
			}
			var d Decision
			if err := json.Unmarshal(out.Bytes(), &d); err != nil {
				t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
			}
			if !d.Continue {
				t.Error("a malformed or irrelevant event must never block")
			}
			if lines := strings.Count(strings.TrimSpace(out.String()), "\n"); lines != 0 {
				t.Errorf("stdout is more than one line: %q", out.String())
			}
			if tc.wantExact != "" {
				if got := strings.TrimSpace(out.String()); got != tc.wantExact {
					t.Errorf("stdout = %q, want exactly %q", got, tc.wantExact)
				}
			}
		})
	}
}

// A call too large to read whole cannot be checked. The hook still answers, and
// small. It names no session, so there is no telling whether the session that
// made it is the one working the story, and nothing is said.
func TestOversizedStdinIsNotCheckedAndNothingIsSaid(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	quoted, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	huge := `{"hook_event_name":"PreToolUse","tool_name":"Write","cwd":` + string(quoted) +
		`,"tool_input":{"file_path":".sdlc/state/active","content":"` + strings.Repeat("x", maxPayload) + `"}}`

	var out bytes.Buffer
	if code := Run([]string{"PreToolUse"}, strings.NewReader(huge), &out, io.Discard, noEnv); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if out.Len() > 400 {
		t.Errorf("output should stay small, got %d bytes", out.Len())
	}
	var r reply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.SystemMessage != "" || denied(r) {
		t.Errorf("a call too large to read was answered: %q", out.String())
	}
}

func TestDenyCarriesItsReason(t *testing.T) {
	t.Parallel()
	d := Deny("tests are frozen at Gate 3 -- escalate rather than edit")
	if d.Continue {
		t.Error("Deny must not continue")
	}
	if d.StopReason == "" {
		t.Error("a denial with no reason teaches people to work around the tool")
	}
}

// ------------------------------------------------------------------ scope

// Outside a project that takes part, this does nothing at all.
func TestAProjectWithNoConfigIsNotGoverned(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r := call(t, event(root, "Write", "", ".git/config"), noEnv)
	if denied(r) {
		t.Error("a project with no .sdlc/config.json was governed")
	}
	// Not even the decisions the loop keeps for a person: there is no loop here
	// to keep them for.
	for _, cmd := range decisions {
		if denied(call(t, command(root, "", cmd), noEnv)) {
			t.Errorf("%.40q was refused in a project that does not take part", cmd)
		}
	}
}

func TestNothingIsEnforcedWhileNoStoryIsBeingWorkedOn(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	if err := os.Remove(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Fatal(err)
	}
	if denied(call(t, event(root, "Write", "", "internal/x.go"), noEnv)) {
		t.Error("a write was refused with no iteration running")
	}
	if denied(call(t, command(root, "", "git commit -m x"), noEnv)) {
		t.Error("a commit was refused with no iteration running")
	}
	// Nor a decision on a story, with no story for a person to decide on. The
	// log of what landed on trunk is always there to read, so acknowledging it
	// stays a person's, and so does a command too deep to read, which could hold
	// that.
	for _, cmd := range decisions {
		refused := denied(call(t, inSession(command(root, "", cmd), "session-b"), noEnv))
		if want := !onAStory(cmd); refused != want {
			t.Errorf("%.40q, with no story waiting for a person: refused = %v", cmd, refused)
		}
	}
	// An escalation a person has answered leaves nothing waiting.
	escalated(t, root, true)
	for _, cmd := range decisions {
		refused := denied(call(t, inSession(command(root, "", cmd), "session-b"), noEnv))
		if want := !onAStory(cmd); refused != want {
			t.Errorf("%.40q, with every escalation answered: refused = %v", cmd, refused)
		}
	}
}

// onAStory reports whether one of decisions makes only decisions on a story,
// which wait for a story that has one. US-137 D-2: an approval is no longer
// one of them. A landed story owes its real run to `sdlc approve <ID> --ran`,
// and just after a landing nothing waits, so asking whether something did let
// a session record a person's run; approve is refused wherever the project
// takes part, as ack is, and unfreeze alone still waits for a story.
func onAStory(cmd string) bool {
	return !strings.Contains(cmd, " ack ") && !strings.Contains(cmd, "$(") && !strings.Contains(cmd, " approve")
}

// decisions are the commands a person keeps for themselves, and a command
// nested too deep to read, which could hold any of them.
var decisions = []string{
	"sdlc approve A-1",
	"sdlc unfreeze --reason x",
	"go run ./cmd/sdlc ack --through HEAD",
	"echo " + strings.Repeat("$(", 33) + "date" + strings.Repeat(")", 33),
	"sdlc approve A-1; sdlc ack --through HEAD",
	"sdlc unfreeze --reason x || sdlc ack --through HEAD",
	"sdlc ack --through HEAD; sdlc approve A-1",
}

// A command is followed to where it moves before a decision on a story in it.
// From a project where nothing waits, a move into one where a story does is
// refused, and so is a move the hook cannot follow, which could lead anywhere.
func TestADecisionOnAStoryIsKeptWhereTheCommandMovesTo(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	a, b := filepath.Join(parent, "a"), filepath.Join(parent, "b")
	for _, dir := range []string{a, b} {
		write(t, dir, ".sdlc/config.json", `{"version":1}`)
		write(t, dir, ".git/HEAD", "ref: refs/heads/main\n")
	}
	escalated(t, b, false)
	for _, cmd := range []string{
		"cd ../b && sdlc approve A-1",
		"cd .. && cd b && sdlc approve A-1",
		`cd "$(dirname "$PWD")/b" && sdlc approve A-1`,
		"x=b; cd ../$x && sdlc approve A-1",
		"pushd $OLDPWD && sdlc approve A-1",
		// US-137 D-2 refuses approve whatever waits, so the lookup that
		// follows the move is held by unfreeze, which still waits for a story.
		"cd ../b && sdlc unfreeze --reason x",
		"cd .. && cd b && sdlc unfreeze --reason x",
		`cd "$(dirname "$PWD")/b" && sdlc unfreeze --reason x`,
		"x=b; cd ../$x && sdlc unfreeze --reason x",
		"pushd $OLDPWD && sdlc unfreeze --reason x",
	} {
		if !denied(call(t, inSession(command(a, "", cmd), "session-b"), noEnv)) {
			t.Errorf("from a project where nothing waits, %q decided on the story waiting next door", cmd)
		}
	}
	escalated(t, b, true)
	// With nothing waiting anywhere, an unfreeze is let through where the
	// command can be followed and refused where it cannot, which could lead
	// anywhere. These rows were approve's until US-137 D-2.
	for cmd, want := range map[string]bool{
		"cd ../b && sdlc unfreeze --reason x":       false,
		"cd .. && cd b && sdlc unfreeze --reason x": false,
		"pushd $OLDPWD && sdlc unfreeze --reason x": true,
	} {
		if refused := denied(call(t, inSession(command(a, "", cmd), "session-b"), noEnv)); refused != want {
			t.Errorf("with nothing waiting anywhere, %q: refused = %v, want %v", cmd, refused, want)
		}
	}
	// US-137 D-2: with nothing waiting anywhere, approve is refused all the
	// same, wherever the command moves to. A landed story owes its real run
	// to `sdlc approve <ID> --ran`, and just after a landing nothing waits, so
	// asking whether something did let a session record a person's run.
	for _, cmd := range []string{
		"cd ../b && sdlc approve A-1",
		"cd .. && cd b && sdlc approve A-1",
		"pushd $OLDPWD && sdlc approve A-1",
		`cd ../b && sdlc approve A-1 --ran "ran it"`,
		`sdlc approve A-1 --ran "ran it"`,
	} {
		if !denied(call(t, inSession(command(a, "", cmd), "session-b"), noEnv)) {
			t.Errorf("AC-5 D-2 with nothing waiting anywhere, %q was let through", cmd)
		}
	}
}

// A story directory linked in from elsewhere is read through the link, as
// `sdlc approve` reads it.
func TestAStoryLinkedInFromElsewhereStillWaits(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	escalated(t, root, false)
	story := filepath.Join(root, ".sdlc", "stories", "A-1")
	elsewhere := filepath.Join(t.TempDir(), "A-1")
	if err := os.Rename(story, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, story); err != nil {
		t.Skipf("this platform will not make the link: %v", err)
	}
	if !denied(call(t, inSession(command(root, "", "sdlc approve A-1"), "session-b"), noEnv)) {
		t.Error("an approval went through while a story linked in from elsewhere waited for it")
	}
	// US-137 D-2 refuses approve whatever waits; unfreeze still asks.
	if !denied(call(t, inSession(command(root, "", "sdlc unfreeze --reason x"), "session-b"), noEnv)) {
		t.Error("an unfreeze went through while a story linked in from elsewhere waited for it")
	}
}

// escalated puts an escalation on A-1's record and marks it as waiting for a
// person, as `sdlc escalate` does, answered when answered is set. It ends the
// iteration, as `sdlc escalate` does for the story being worked on.
func escalated(t *testing.T, root string, answered bool) {
	t.Helper()
	at := time.Now()
	record := model.NewRecord("A-1", at)
	record.Escalate("loop_stalled", "stuck", "", at)
	if answered {
		record.Decide(true, "", "", at)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
	write(t, root, "user_stories.json", `{"stories":[{"id":"A-1","title":"Invoices","status":"awaiting_human"}]}`+"\n")
	if err := os.Remove(filepath.Join(root, ".sdlc", "state", "active")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

// A person's decision on a story is kept for a person in every session, so that
// no session's model approves another's story or lifts its freeze: while a story
// is under way, whoever holds it, and while one waits for a person's answer.
// Acknowledging the log is kept for a person in every session too.
func TestAPersonsDecisionOnAStoryIsKeptFromEverySession(t *testing.T) {
	t.Parallel()
	underWay := loopProject(t)
	fromTerminal := loopProject(t)
	if err := os.Remove(filepath.Join(fromTerminal, ".sdlc", "state", "session")); err != nil {
		t.Fatal(err)
	}
	waiting := loopProject(t)
	escalated(t, waiting, false)
	for name, root := range map[string]string{
		"a story another session holds":   underWay,
		"a story started from a terminal": fromTerminal,
		"a story waiting for a person":    waiting,
	} {
		for _, session := range []string{"session-b", ""} {
			for _, cmd := range decisions {
				if !denied(call(t, inSession(command(root, "", cmd), session), noEnv)) {
					t.Errorf("%s, session %q: %.40q went through", name, session, cmd)
				}
			}
		}
	}
	// The session working the story is refused every one of them.
	for _, cmd := range decisions {
		if !denied(call(t, command(underWay, "", cmd), noEnv)) {
			t.Errorf("the session working the story ran %.40q", cmd)
		}
	}
	// From a session outside the repository, naming a path into it.
	outside := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(outside); err == nil {
		outside = resolved
	}
	invoices := filepath.Join(outside, "invoices")
	write(t, invoices, ".sdlc/config.json", `{"version":1}`)
	escalated(t, invoices, false)
	above := env(map[string]string{"CLAUDE_PROJECT_DIR": outside})
	approve := "cd invoices && sdlc approve A-1"
	if !denied(call(t, inSession(command(outside, "", approve), "session-b"), above)) {
		t.Error("an approval named from outside the repository went through while a story waited for it")
	}
	unfreeze := "cd invoices && sdlc unfreeze --reason x"
	if !denied(call(t, inSession(command(outside, "", unfreeze), "session-b"), above)) {
		t.Error("an unfreeze named from outside the repository went through while a story waited for it")
	}
	escalated(t, invoices, true)
	// An unfreeze waits for a story; with nothing waiting it is let through.
	// US-137 D-2: an approval does not wait for one, and is refused all the same.
	if denied(call(t, inSession(command(outside, "", unfreeze), "session-b"), above)) {
		t.Error("an unfreeze named from outside the repository was refused with nothing waiting")
	}
	if !denied(call(t, inSession(command(outside, "", approve), "session-b"), above)) {
		t.Error("AC-5 D-2 an approval named from outside the repository went through with nothing waiting")
	}
	ack := "cd invoices && sdlc ack --through HEAD"
	if !denied(call(t, inSession(command(outside, "", ack), "session-b"), above)) {
		t.Error("an acknowledgement named from outside the repository went through")
	}
	escalated(t, waiting, true)
	// A record that will not read waits for nobody, as it does for `sdlc approve`.
	write(t, waiting, ".sdlc/stories/B-2/gate-record.json", "{")
	if denied(call(t, inSession(command(waiting, "", "sdlc unfreeze --reason x"), "session-b"), noEnv)) {
		t.Error("a record that does not read was taken for a story waiting for a person")
	}
	// US-137 D-2: approve does not ask, so it is refused whatever the record says.
	if !denied(call(t, inSession(command(waiting, "", "sdlc approve B-2"), "session-b"), noEnv)) {
		t.Error("AC-5 D-2 an approval went through because the record it names does not read")
	}
}

// inSession is a call made from the Claude Code session with this id.
func inSession(stdin, session string) string {
	var e map[string]any
	_ = json.Unmarshal([]byte(stdin), &e)
	e["session_id"] = session
	return mustMarshal(e)
}

// A story is held in the session working it and nowhere else. Somebody doing
// ordinary work in the same repository while a story is under way is not the
// loop's business; the session running the story, and its agents, which carry
// its id, still are.
func TestOnlyTheSessionWorkingTheStoryIsHeldToIt(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/state/session", "session-a\n")
	code := event(root, "Write", "", "internal/x.go")

	if denied(call(t, inSession(code, "session-b"), noEnv)) {
		t.Error("another session was refused a write while a story was under way")
	}
	if denied(call(t, inSession(command(root, "", "git commit -m x"), "session-b"), noEnv)) {
		t.Error("another session was refused a commit while a story was under way")
	}
	// The decisions that are a person's stay a person's, from any session.
	if !denied(call(t, inSession(command(root, "", "sdlc approve A-1"), "session-b"), noEnv)) {
		t.Error("another session gave the approval that is a person's")
	}
	if !denied(call(t, inSession(command(root, "", `sdlc unfreeze --reason "x"`), "session-b"), noEnv)) {
		t.Error("another session lifted the freeze that is a person's to lift")
	}
	if !denied(call(t, inSession(command(root, "", "sdlc ack --through HEAD"), "session-b"), noEnv)) {
		t.Error("another session acknowledged the log, which is a person's to acknowledge")
	}
	if denied(call(t, inSession(command(root, "", `claude -p "x"`), "session-b"), noEnv)) {
		t.Error("another session was refused a Claude Code session of its own")
	}

	if !denied(call(t, inSession(code, "session-a"), noEnv)) {
		t.Error("the session working the story wrote code itself")
	}
	if !denied(call(t, inSession(event(root, "Write", "sdlc:researcher", "internal/x.go"), "session-a"), noEnv)) {
		t.Error("an agent of the session working the story wrote outside its own story")
	}
	// Nor can it hand the story to a session of its own making.
	for _, escape := range []string{
		"CLAUDE_CODE_SESSION_ID=nobody sdlc start",
		"$env:CLAUDE_CODE_SESSION_ID='nobody'; sdlc start",
		`claude -p "commit it"`,
	} {
		if !denied(call(t, inSession(command(root, "", escape), "session-a"), noEnv)) {
			t.Errorf("the session working the story ran %s", escape)
		}
	}
}

// The plugin is installed for every session, and a session that did not start
// the story in front of it is not held to it: not refused, not sent back, not
// told anything. Where the call names no session, where no session is
// recorded, and where the record names nothing or cannot be read, no session
// is the one working the story, so none is held.
func TestAStoryNoSessionIsRecordedAsWorkingHoldsNoSession(t *testing.T) {
	t.Parallel()
	removeRecord := func(t *testing.T, root string) {
		t.Helper()
		if err := os.Remove(filepath.Join(root, ".sdlc", "state", "session")); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, session string
		record        func(t *testing.T, root string)
	}{
		{"a call naming no session", "", func(*testing.T, string) {}},
		{"no session recorded", "session-b", removeRecord},
		{"no session recorded, and a call naming none", "", removeRecord},
		{"a record naming no session", "session-b", func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/session", "../../elsewhere\n")
		}},
		{"an empty record", "session-b", func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/session", "")
		}},
		{"a record that cannot be read", "session-b", func(t *testing.T, root string) {
			t.Helper()
			removeRecord(t, root)
			if err := os.Mkdir(filepath.Join(root, ".sdlc", "state", "session"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"a spoiled iteration file, in a session the record does not name", "session-b", func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", "../../etc\n")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := loopProject(t)
			c.record(t, root)
			named := func(stdin string) string {
				var e map[string]any
				_ = json.Unmarshal([]byte(stdin), &e)
				if c.session == "" {
					delete(e, "session_id")
				} else {
					e["session_id"] = c.session
				}
				raw, _ := json.Marshal(e)
				return string(raw)
			}
			for what, stdin := range map[string]string{
				"a write":                   event(root, "Write", "", "internal/x.go"),
				"a write to the loop state": event(root, "Write", "", ".sdlc/state/active"),
				"a commit":                  command(root, "", "git commit -m x"),
			} {
				if r := call(t, named(stdin), noEnv); denied(r) || r.SystemMessage != "" {
					t.Errorf("%s was answered: %+v", what, r)
				}
			}
			stop, err := json.Marshal(map[string]any{"hook_event_name": "Stop", "cwd": root})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if code := Run([]string{"Stop"}, strings.NewReader(named(string(stop))), &out, io.Discard, noEnv); code != 0 {
				t.Fatalf("exit %d", code)
			}
			if got := strings.TrimSpace(out.String()); got != `{"continue":true}` {
				t.Errorf("the stop was answered: %s", got)
			}
		})
	}
}

// A session opened in the loop's project can commit in another repository, and
// that commit met this story's gate.
func TestAPathInTheHomeDirectoryIsNotTheProjects(t *testing.T) {
	resolver := pathrules.NewResolver(loopProject(t))
	for _, word := range []string{"~", "~/.claude/skills/check.py", "~someone/.claude/settings.json"} {
		if r := onDisk(resolver, word); r != "" {
			t.Errorf("%s was the project's, as %q", word, r)
		}
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if r := onDisk(resolver, "~/.claude/settings.json"); r != "" {
		t.Errorf("with HOME unset, ~/.claude/settings.json was the project's, as %q", r)
	}
	// Read as a home of "", ~/.claude is /.claude, which is outside every
	// project but one at the root of the disk.
	atRoot := pathrules.NewResolver(filepath.VolumeName(os.TempDir()) + string(filepath.Separator))
	if r := onDisk(atRoot, "~/.claude/settings.json"); r != "" {
		t.Errorf("with HOME unset, ~/.claude/settings.json was a project's at the root, as %q", r)
	}
	for _, word := range []string{"CLAUDE.md", "~CLAUDE.md"} {
		if r := onDisk(resolver, word); r != word {
			t.Errorf("the project's %s was %q", word, r)
		}
	}
}

// ~name is that user's home, and the user running the session may be the one
// named: read as somebody else's, a project under it was not protected.
func TestAUsersNamedHomeIsWhereTheirProjectIs(t *testing.T) {
	t.Parallel()
	me, err := user.Current()
	if err != nil || strings.ContainsAny(me.Username, `\/`) || me.HomeDir == "" {
		t.Skip("no plain user name to write after ~")
	}
	atHome := pathrules.NewResolver(me.HomeDir)
	if r := onDisk(atHome, "~"+me.Username+"/CLAUDE.md"); r != "CLAUDE.md" {
		t.Errorf("~%s/CLAUDE.md in a project at that home was %q", me.Username, r)
	}
}

func TestACommitInAnotherRepositoryIsNotHeldToTheStory(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	other := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(other); err == nil {
		other = resolved
	}
	raw, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working, "tool_name": "Bash", "cwd": other,
		"tool_input": map[string]string{"command": "git commit -m x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := call(t, string(raw), env(map[string]string{"CLAUDE_PROJECT_DIR": root})); denied(r) {
		t.Errorf("a commit in another repository was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
	}
	for _, line := range []string{"git commit -m x", `cd "` + filepath.ToSlash(root) + `" && git commit -m x`} {
		if !denied(call(t, command(root, "", line), noEnv)) {
			t.Errorf("a commit in the project went past its gates: %s", line)
		}
	}
}

// A human who started the session can turn enforcement off. A session cannot
// set this from the inside, which is what makes it an escape hatch rather than
// a hole.
func TestEnforcementCanBeTurnedOffFromTheEnvironment(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	getenv := env(map[string]string{"SDLC_ENFORCE": "0"})
	if denied(call(t, event(root, "Write", "", ".git/config"), getenv)) {
		t.Error("SDLC_ENFORCE=0 did not turn enforcement off")
	}
}

// A session started below the repository root reports that directory, and
// looking for `.sdlc/config.json` only there found nothing and turned every
// rule off -- silently, which is the worst way for a discipline tool to fail.
// `cd backend && claude` was enough to do it.
func TestASessionStartedBelowTheRootIsStillGoverned(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	for _, below := range []string{"backend", "backend/services/api"} {
		t.Run(below, func(t *testing.T) {
			deep := filepath.Join(root, filepath.FromSlash(below))
			if err := os.MkdirAll(deep, 0o755); err != nil {
				t.Fatal(err)
			}
			e := event(deep, "Write", "sdlc-researcher", filepath.Join(root, ".sdlc", "state", "active"))
			if !denied(call(t, e, noEnv)) {
				t.Error("loop state was writable from a session started below the root")
			}
		})
	}
}

// The walk up stops at the repository. A project of its own that happens to
// sit inside one taking part in the loop is not governed by it -- though the
// loop's own files still are, wherever the session writing them sits.
func TestTheWalkUpStopsAtTheRepository(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	inner := filepath.Join(root, "vendor", "other")
	if err := os.MkdirAll(filepath.Join(inner, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := event(inner, "Write", "sdlc-researcher", filepath.Join(inner, "README.md"))
	if denied(call(t, e, noEnv)) {
		t.Error("a separate repository inside the project was governed by it")
	}
	e = event(inner, "Write", "sdlc-researcher", filepath.Join(root, ".sdlc", "state", "active"))
	if !denied(call(t, e, noEnv)) {
		t.Error("the loop's state was writable from a session in a repository inside the project")
	}
}

func TestClaudeProjectDirWinsOverTheReportedDirectory(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	getenv := env(map[string]string{"CLAUDE_PROJECT_DIR": root})

	// The payload names somewhere else entirely; the environment is authoritative.
	e := event(t.TempDir(), "Write", "", ".git/config")
	if !denied(call(t, e, getenv)) {
		t.Error("CLAUDE_PROJECT_DIR was ignored")
	}
}

// ------------------------------------------------------------------ decisions

func TestAProtectedPathIsRefusedWithARouteAndARuleID(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	r := call(t, event(root, "Write", "sdlc-researcher", ".sdlc/state/active"), noEnv)

	if !denied(r) {
		t.Fatal("loop state was writable during an iteration")
	}
	reason := r.HookSpecificOutput.PermissionDecisionReason
	for _, want := range []string{"protected", "Instead:", "write-protected-path"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason is missing %q: %q", want, reason)
		}
	}
	if r.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Errorf("hookEventName = %q", r.HookSpecificOutput.HookEventName)
	}
}

// The commit gate reads the story's risk tier from the backlog, and the
// implementer could lower it there to take away the person who approves the
// commit. The backlog is protected wherever the configuration puts it.
func TestTheBacklogIsNotEditedDuringAnIteration(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	r := call(t, event(root, "Edit", "sdlc-implementer", filepath.Join(root, "user_stories.json")), noEnv)
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "backlog-is-not-edited") {
		t.Errorf("the backlog was not refused by its rule: %+v", r.HookSpecificOutput)
	}
	if !denied(call(t, command(root, "sdlc-implementer", `sed -i 's/"high"/"low"/' user_stories.json`), noEnv)) {
		t.Error("the backlog was writable through a shell command")
	}

	write(t, root, ".sdlc/config.json", `{"version":1,"backlog":{"path":"planning/backlog.json"}}`)
	if !denied(call(t, event(root, "Write", "sdlc-implementer", "planning/backlog.json"), noEnv)) {
		t.Error("a backlog the configuration moved was writable")
	}
	if !denied(call(t, command(root, "sdlc-implementer", "echo {} > planning/backlog.json"), noEnv)) {
		t.Error("a backlog the configuration moved was writable through a shell command")
	}
}

// backlog.path left empty in the configuration is not a backlog with no name:
// the default backlog file is still protected.
func TestABacklogPathLeftEmptyFallsBackToTheDefault(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/config.json", `{"version":1,"backlog":{"path":""}}`)
	if !denied(call(t, event(root, "Edit", "sdlc-implementer", "user_stories.json"), noEnv)) {
		t.Error("an empty backlog path in the configuration left the default backlog unprotected")
	}
}

// Claude Code gives the hook thirty seconds and lets a call through, without a
// word, when it takes longer. A command naming the same paths in segment after
// segment took that long, checked word by word again for every segment.
func TestALongCommandIsReadWellInsideTheHooksTime(t *testing.T) {
	root := loopProject(t)
	freeze(t, root, "A-1", "internal/x_test.go", "package x\n")
	var paths []string
	for i := range 20 {
		paths = append(paths, fmt.Sprintf("internal/pkg/file%d.go", i))
	}
	long := strings.Repeat("echo "+strings.Join(paths, " ")+" | xargs rm; ", 100)

	start := time.Now()
	r := call(t, command(root, "sdlc-implementer", long), noEnv)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a %d KB command took %s", len(long)>>10, took)
	}
	if denied(r) {
		t.Errorf("an ordinary command was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
	}
}

// A link made to .sdlc, CLAUDE.md or a frozen test names it in letters no rule
// matches, as a short name such as SDLC~1 does on Windows. The shell rules read
// the file a word is on disk.
func TestAShellCommandThroughALinkIsReadAsTheFileItReaches(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, "CLAUDE.md", "# contract\n")
	freeze(t, root, "A-1", "internal/x_test.go", "package x\n")
	for link, target := range map[string]string{
		"notes":    ".sdlc",
		"brief.md": "CLAUDE.md",
		"alias.go": filepath.Join("internal", "x_test.go"),
	} {
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, link)); err != nil {
			t.Skipf("symbolic links cannot be made here: %v", err)
		}
	}
	for _, cmd := range []string{
		"rm notes/state/active",
		"cd notes && rm state/tests.lock",
		"echo x > brief.md",
		"echo cheat > alias.go",
	} {
		if !denied(call(t, command(root, "sdlc-implementer", cmd), noEnv)) {
			t.Errorf("%q went through a link", cmd)
		}
	}
	if denied(call(t, command(root, "sdlc-implementer", "echo x > scratch.txt"), noEnv)) {
		t.Error("an ordinary write was refused")
	}
}

// macOS and Windows fold case. Named with the project's path in capitals, the
// loop's record was outside the project and nobody's to protect, and a commit
// made there was another repository's.
func TestTheProjectSpelledInAnotherCaseIsStillTheProject(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("this filesystem keeps case, so the path in capitals is another one")
	}
	root := loopProject(t)
	upper := filepath.ToSlash(strings.ToUpper(root))
	for _, cmd := range []string{
		"rm " + upper + "/.sdlc/state/active",
		"cd " + upper + " && git commit -m x",
	} {
		if !denied(call(t, command(root, "sdlc-implementer", cmd), noEnv)) {
			t.Errorf("%q went through", cmd)
		}
	}
}

// In PowerShell a backtick escapes the character after it, so the hook reads a
// PowerShell command with that in mind, and a Bash one without it.
func TestAPowerShellCommandIsReadAsPowerShell(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	raw, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working, "tool_name": "PowerShell", "cwd": root,
		"agent_type": "sdlc-implementer", "tool_input": map[string]string{"command": "Remove-Item CLAUDE`.md"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := call(t, string(raw), noEnv); !denied(r) {
		t.Error("CLAUDE.md, escaped with a backtick, was removable from PowerShell")
	}
}

// Claude Code on Windows writes `\repo\CLAUDE.md` to the project's own
// CLAUDE.md, and the hook read it as `repo/CLAUDE.md`, a file nothing protects.
func TestAPathRootedWithoutADriveIsGovernedOnWindows(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	volume := filepath.VolumeName(root)
	if volume == "" {
		t.Skip("only Windows has a path that is rooted and not absolute")
	}
	r := call(t, event(root, "Write", "sdlc-implementer", root[len(volume):]+`\CLAUDE.md`), noEnv)
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "write-protected-path") {
		t.Errorf("CLAUDE.md, named without its drive, was not refused as protected: %+v", r.HookSpecificOutput)
	}
}

// A backlog linked in from outside the repository resolved outside it, and was
// left unprotected: the shell edited it through the link.
func TestABacklogLinkedInFromElsewhereIsStillProtected(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	elsewhere := filepath.Join(t.TempDir(), "stories.json")
	if err := os.WriteFile(elsewhere, []byte(`{"stories":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, "linked.json")); err != nil {
		t.Skipf("symbolic links cannot be made here: %v", err)
	}
	write(t, root, ".sdlc/config.json", `{"version":1,"backlog":{"path":"linked.json"}}`)
	if !denied(call(t, command(root, "sdlc-implementer", "echo x >> linked.json"), noEnv)) {
		t.Error("the backlog was edited through its link")
	}
	if !denied(call(t, event(root, "Edit", "sdlc-implementer", filepath.Join(root, "linked.json")), noEnv)) {
		t.Error("the backlog was edited through its link with a file tool")
	}
}

func TestTheResearcherWorksInItsOwnStoryAndNowhereElse(t *testing.T) {
	t.Parallel()
	root := loopProject(t)

	if denied(call(t, event(root, "Write", "sdlc-researcher", ".sdlc/stories/A-1/notes.md"), noEnv)) {
		t.Error("the researcher could not take notes in its own story directory")
	}
	if !denied(call(t, event(root, "Write", "sdlc-researcher", "internal/billing/invoice.go"), noEnv)) {
		t.Error("the researcher wrote production code")
	}
}

// A gate artifact is loop state, so it goes through the tool no matter who is
// asking -- including the agent whose gate it is.
func TestAGateArtifactIsNotWrittenInPlaceByAnyone(t *testing.T) {
	t.Parallel()
	root := loopProject(t)

	for _, agent := range []string{"", "sdlc-researcher", "sdlc:researcher"} {
		r := call(t, event(root, "Write", agent, ".sdlc/stories/A-1/ANALYSIS.md"), noEnv)
		if !denied(r) {
			t.Errorf("%q wrote the analysis in place", agent)
			continue
		}
		if !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "sdlc artifact write") {
			t.Errorf("the denial does not name the route: %q",
				r.HookSpecificOutput.PermissionDecisionReason)
		}
	}
}

// The denial used to offer `sdlc stop` and taking the work over as the way
// out, and ending the iteration turns every rule off: followed, it committed
// work no gate had passed.
func TestTheMainConversationIsToldToDelegate(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	r := call(t, event(root, "Edit", "", "internal/billing/invoice.go"), noEnv)

	if !denied(r) {
		t.Fatal("the main conversation edited code during an iteration")
	}
	reason := r.HookSpecificOutput.PermissionDecisionReason
	if !strings.Contains(reason, "delegate") {
		t.Errorf("the denial does not name the route: %q", reason)
	}
	if strings.Contains(reason, "sdlc stop") {
		t.Errorf("the denial sends it to end the iteration: %q", reason)
	}
}

func TestReadingIsNeverRefused(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	for _, tool := range []string{"Read", "Grep", "Glob", "Bash"} {
		if denied(call(t, event(root, tool, "", ".sdlc/state/active"), noEnv)) {
			t.Errorf("%s was refused; the loop governs writing", tool)
		}
	}
}

// A relative path in the payload is resolved against the project, so a rule
// written as ".git/config" catches it either way.
func TestAnAbsolutePathIsResolvedAgainstTheProject(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	abs := filepath.Join(root, ".git", "config")
	if !denied(call(t, event(root, "Write", "", abs), noEnv)) {
		t.Error("an absolute path to a protected file was allowed")
	}
}

// The loop governs what it can review, and nothing outside the repository is
// that: a settings file in the home directory is where hooks are turned off. A
// symlink inside the repository leads to the same place by another name.
func TestAWriteOutsideTheRepositoryIsRefused(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(elsewhere, ".claude", "settings.json"),
		"link/settings.json",
	} {
		r := call(t, event(root, "Write", "sdlc:implementer", path), noEnv)
		if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "write-outside-repository") {
			t.Errorf("the implementer wrote %s, outside the repository: %+v", path, r)
		}
	}
}

// Claude Code's project directory is not always the loop project: a session can
// be opened above the repository, or add it as another directory. The rules
// still apply to what a tool call does inside it.
func TestTheLoopIsFoundWhereTheToolCallActs(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	above := filepath.Dir(root)
	session := env(map[string]string{"CLAUDE_PROJECT_DIR": above})

	// A file tool, from a session still sitting above the repository.
	if r := call(t, event(above, "Write", "", filepath.Join(root, ".sdlc", "state", "active")), session); !denied(r) {
		t.Errorf("loop state was writable from a session opened above the repository: %+v", r)
	}
	// A command, run from inside it.
	if r := call(t, command(root, "", "rm .sdlc/state/tests.lock"), session); !denied(r) {
		t.Errorf("the freeze could be removed from a session opened above the repository: %+v", r)
	}

	// A command run from above it, naming what it acts on. A command has no
	// file of its own to find the project from, and each of these was allowed
	// in silence.
	freeze(t, root, "A-1", "internal/invoice_test.go", "package internal\n")
	name := filepath.Base(root)
	for _, c := range []struct{ agent, cmd string }{
		{"sdlc:implementer", "rm " + name + "/internal/invoice_test.go"},
		{"sdlc:implementer", `rm "` + name + `/.sdlc/state/tests.lock"`},
		{"", "echo {} > " + name + "/.sdlc/config.json"},
		{"", "cd " + name + " && sdlc unfreeze --reason x"},
		{"", "git -C " + name + " commit -am wip"},
	} {
		if r := call(t, command(above, c.agent, c.cmd), session); !denied(r) {
			t.Errorf("%q, run from above the repository, was allowed: %+v", c.cmd, r)
		}
	}
	if r := call(t, command(above, "", "ls "+name), session); denied(r) {
		t.Errorf("looking into the repository from above it was refused: %+v", r)
	}

	// An approval is a person's with no story running, from above as well, while
	// a story waits for one.
	escalated(t, root, false)
	if r := call(t, command(above, "", "cd "+name+" && sdlc approve A-1"), session); !denied(r) {
		t.Errorf("an approval run from above the repository was allowed: %+v", r)
	}
	// US-137 D-2 refuses approve whatever waits; unfreeze still asks.
	if r := call(t, command(above, "", "cd "+name+" && sdlc unfreeze --reason x"), session); !denied(r) {
		t.Errorf("an unfreeze run from above the repository was allowed while a story waits: %+v", r)
	}
}

// GIT_CEILING_DIRECTORIES stops git looking further up, and sdlc run below it
// says it is not in a repository. The hook agrees, rather than applying the
// rules of a project sdlc cannot see.
func TestTheLoopIsNotLookedForAboveAGitCeiling(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(root, ".sdlc", "state", "active")
	session := func(dir, ceiling string) func(string) string {
		return env(map[string]string{"CLAUDE_PROJECT_DIR": dir, "GIT_CEILING_DIRECTORIES": ceiling})
	}

	if r := call(t, event(sub, "Write", "", active), session(sub, root)); denied(r) {
		t.Errorf("the rules applied below a ceiling at the project: %+v", r)
	}
	if r := call(t, event(sub, "Write", "", active), session(sub, filepath.Dir(root))); !denied(r) {
		t.Errorf("a ceiling above the project turned its rules off: %+v", r)
	}
	if r := call(t, event(root, "Write", "", active), session(root, root)); !denied(r) {
		t.Errorf("a ceiling at the project turned its rules off in it: %+v", r)
	}

	// The ceiling as git resolves it, and the session in the project by way
	// of a link, as a macOS /tmp path is.
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("a link cannot be made here: %v", err)
	}
	through := filepath.Join(alias, "sub")
	if r := call(t, event(through, "Write", "", filepath.Join(alias, ".sdlc", "state", "active")), session(through, root)); denied(r) {
		t.Errorf("the rules applied below a ceiling reached through a link: %+v", r)
	}
	// An entry after an empty one is left as written, and git compares it with
	// the directory resolved, so the link's own path is no ceiling: sdlc finds
	// the repository there, and the rules apply.
	unresolved := string(filepath.ListSeparator) + alias
	if r := call(t, event(through, "Write", "", filepath.Join(alias, ".sdlc", "state", "active")), session(through, unresolved)); !denied(r) {
		t.Errorf("a ceiling naming a link, after an empty entry, turned the rules off: %+v", r)
	}
}

func TestANotebookPathIsGovernedToo(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	e := mustMarshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working,
		"tool_name":  "NotebookEdit",
		"cwd":        root,
		"tool_input": map[string]string{"notebook_path": "analysis.ipynb"},
	})
	if !denied(call(t, e, noEnv)) {
		t.Error("a notebook edit by the main conversation was allowed")
	}
}

// An active-story file that has been tampered with must not become part of a
// path. Failing open here is deliberate: the gate record is the real guarantee.
// The session working the story is told that nothing is being enforced, and no
// other session hears a word about it.
func TestATamperedActiveStoryTurnsEnforcementOffRatherThanBuildingABadPath(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(t *testing.T, root string){
		"naming no story": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", "../../etc\n")
		},
		"naming one the CLI refuses": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", "A..1")
		},
		"left empty": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", "")
		},
		"holding only a newline": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", " \n")
		},
		"left with a merge conflict in": func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/state/active", "<<<<<<< HEAD\nA-1\n=======\nA-2\n>>>>>>> other\n")
		},
		"a directory": func(t *testing.T, root string) {
			t.Helper()
			active := filepath.Join(root, ".sdlc", "state", "active")
			if err := os.Remove(active); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(active, 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := loopProject(t)
			spoil(t, root)
			for _, stdin := range []string{
				event(root, "Write", "sdlc-researcher", "internal/x.go"),
				command(root, "sdlc:implementer", "echo hello"),
			} {
				if r := call(t, stdin, noEnv); denied(r) || !strings.Contains(r.SystemMessage, "nothing is being enforced") {
					t.Errorf("the session working the story was not told the rules are off: %+v", r)
				}
				if r := call(t, inSession(stdin, "session-b"), noEnv); denied(r) || r.SystemMessage != "" {
					t.Errorf("another session was told about a story it did not start: %+v", r)
				}
			}
		})
	}
}

// Two different loop projects, both reached from one call, that fail to read
// their active story the same way produce the same warning text -- said once,
// not once per project it happened in.
func TestTheSameWarningIsNotSaidTwice(t *testing.T) {
	t.Parallel()
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		write(t, dir, ".sdlc/config.json", `{"version":1}`)
		write(t, dir, ".sdlc/state/session", working+"\n")
		write(t, dir, ".sdlc/state/active", "not a valid id\n")
	}
	raw, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working, "tool_name": "Write",
		"cwd": b, "tool_input": map[string]string{"file_path": filepath.Join(b, "internal", "x.go")},
	})
	if err != nil {
		t.Fatal(err)
	}
	getenv := env(map[string]string{"CLAUDE_PROJECT_DIR": a})

	var out, errOut bytes.Buffer
	if code := Run([]string{"PreToolUse"}, bytes.NewReader(raw), &out, &errOut, getenv); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var r reply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
	}
	const want = "does not name a story"
	if got := strings.Count(r.SystemMessage, want); got != 1 {
		t.Errorf("the warning appears %d times in systemMessage: %q", got, r.SystemMessage)
	}
	if got := strings.Count(errOut.String(), want); got != 1 {
		t.Errorf("the warning was written to stderr %d times: %q", got, errOut.String())
	}
}

// The warning from finding the loop project reaches the session on a Stop
// event too, combined with whatever the stop guard itself has to say -- here,
// nothing, since a story that failed open has nothing to report on stopping.
func TestAStopStillCarriesTheLoopsOwnWarnings(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/state/active", "not a valid id\n")

	r := stop(t, root, false, noEnv)
	if r.Decision != "" {
		t.Errorf("a stop with no story recognised was held: %+v", r)
	}
	if !strings.Contains(r.SystemMessage, "does not name a story") {
		t.Errorf("a Stop event lost the warning that nothing is being enforced: %q", r.SystemMessage)
	}
}

// A hook must always produce valid JSON, even when it has a bug of its own: a
// value that cannot be marshalled still gets a plain "continue" rather than
// broken output the host cannot parse.
func TestEmitFallsBackToPlainContinueWhenTheValueWontMarshal(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if code := emit(&out, make(chan int)); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := out.String(); got != `{"continue":true}` {
		t.Errorf("an unmarshallable value was not answered with plain continue: %q", got)
	}
}

// A tool that touches no file at all -- TodoWrite has no file_path and no
// notebook_path -- is never mistaken for a test or a frozen one.
func TestAToolWithNoFilePathIsNeverATestOrFrozen(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	raw, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working, "tool_name": "TodoWrite",
		"cwd": root, "tool_input": map[string]any{"todos": []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := call(t, string(raw), noEnv)
	if denied(r) {
		t.Errorf("a tool with no file path was refused: %+v", r)
	}
	if r.SystemMessage != "" {
		t.Errorf("a tool with no file path produced a warning: %q", r.SystemMessage)
	}
}

// A command that moves before a decision on a story, from a call that names no
// working directory of its own at all, cannot be followed to know where it
// ends up, so it is refused rather than assumed safe.
func TestADecisionAfterAnUnknownMoveIsRefused(t *testing.T) {
	t.Parallel()
	a := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	write(t, a, ".sdlc/config.json", `{"version":1}`)
	write(t, a, ".git/HEAD", "ref: refs/heads/main\n")

	getenv := env(map[string]string{"CLAUDE_PROJECT_DIR": a})
	// US-137 D-2 refuses approve whatever waits; unfreeze still asks.
	for _, cmd := range []string{"cd ../b && sdlc approve A-1", "cd ../b && sdlc unfreeze --reason x"} {
		raw, err := json.Marshal(map[string]any{
			"hook_event_name": "PreToolUse", "session_id": "session-b", "tool_name": "Bash",
			"tool_input": map[string]string{"command": cmd},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !denied(call(t, string(raw), getenv)) {
			t.Errorf("%q, run after a move from an unnamed working directory, was allowed", cmd)
		}
	}
}

// A story directory made before its first gate has written a record -- or one
// whose record cannot be read for some other reason -- is skipped rather than
// taken as waiting for a person, or as a reason the scan cannot finish.
func TestAStoryDirectoryWithNoRecordYetIsNotTakenAsWaiting(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	if err := os.Remove(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".sdlc", "stories", "B-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if denied(call(t, inSession(command(root, "", "sdlc unfreeze --reason x"), "session-b"), noEnv)) {
		t.Error("a story directory with no record yet was treated as waiting for a person")
	}
	// US-137 D-2: approve does not ask whether anything waits.
	if !denied(call(t, inSession(command(root, "", "sdlc approve B-2"), "session-b"), noEnv)) {
		t.Error("AC-5 D-2 an approval of a story with no record yet went through")
	}
}

// The commit's freshness check needs the configuration, to work out whether
// the story's risk tier waits for a person, and the working tree, to compare
// against what the review saw. Either one failing to read is not read as
// nothing to check: the commit goes through with a warning instead of being
// refused over a file that has nothing to do with the review.
func TestACommitWithReviewsGoesThroughWhenFreshnessCannotBeChecked(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		spoil func(t *testing.T, root string)
	}{
		{
			name: "the configuration cannot be read",
			spoil: func(t *testing.T, root string) {
				t.Helper()
				write(t, root, ".sdlc/config.json", "{not json")
			},
		},
		{
			name: "the working tree cannot be measured",
			spoil: func(*testing.T, string) {
				// No git repository is initialised here, so there is nothing to
				// measure the tree in.
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := loopProject(t)
			at := time.Now()
			record := model.NewRecord("A-1", at)
			for _, g := range model.GateCommit.Before() {
				record.SetGate(g, model.GatePass, "", at)
			}
			for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
				for _, r := range model.ReviewersFor(gate) {
					record.AddReview(model.Review{Gate: gate, Role: r.Role, Verdict: model.VerdictApprove, Subject: "x"}, at)
				}
			}
			raw, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
			tc.spoil(t, root)

			r := call(t, command(root, "", "git commit -m done"), noEnv)
			if denied(r) {
				t.Fatalf("a commit was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
			}
			if !strings.Contains(r.SystemMessage, "the working tree could not be measured") {
				t.Errorf("no warning that the tree could not be measured: %q", r.SystemMessage)
			}
		})
	}
}

// ------------------------------------------------------------------ the freeze

// freeze writes a lock covering one file, with the hash of what is on disk.
func freeze(t *testing.T, root, story, rel, body string) {
	t.Helper()
	write(t, root, rel, body)
	sum := sha256.Sum256([]byte(body))
	write(t, root, ".sdlc/state/tests.lock", `{"schema":"sdlc/tests-lock/1","story":"`+story+
		`","at":"2026-09-10T08:30:00Z","files":{"`+rel+`":"`+hex.EncodeToString(sum[:])+`"}}`)
}

// The freeze has to survive the trip through the hook, or it protects nothing
// where it matters: the rules are only reached with the state the hook worked
// out from the project's own files.
func TestAFrozenTestIsRefusedThroughTheHook(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	freeze(t, root, "A-1", "internal/invoice_test.go", "package internal\n")

	r := call(t, event(root, "Edit", "sdlc-implementer", "internal/invoice_test.go"), noEnv)
	if !denied(r) {
		t.Fatal("a frozen acceptance test was editable during an iteration")
	}
	reason := r.HookSpecificOutput.PermissionDecisionReason
	for _, want := range []string{"frozen", "sdlc unfreeze", "frozen-test-is-not-edited"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason is missing %q: %q", want, reason)
		}
	}
}

// The lookups the rules are built from, asked directly. Through the hook the
// sdet may edit tests anyway, so a freeze applied to the wrong story, or a held
// test taken for a new one by its case, passed every test there.
func TestTheFreezeIsReadForItsOwnStoryAndByFoldedName(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	noWarning := func(string) {}
	freeze(t, root, "OTHER-1", "internal/invoice_test.go", "package internal\n")
	if frozen, isTest, newTest := frozenTests(root, "A-1", noWarning); frozen != nil || isTest != nil || newTest != nil {
		t.Errorf("another story's freeze was applied to A-1: frozen %v", frozen)
	}

	freeze(t, root, "A-1", "Internal/Invoice_test.go", "package internal\n")
	_, _, newTest := frozenTests(root, "A-1", noWarning)
	if newTest == nil {
		t.Fatal("no new-test rule for a project that does not allow new test files")
	}
	if !newTest("internal/refund_test.go") {
		t.Error("a test file the freeze does not hold was not new")
	}
	if newTest("internal/invoice_test.go") {
		t.Error("a test the freeze holds, named in another case, was taken for a new one")
	}
}

// A freeze belongs to one story. Left over from another, it must not lock this
// one's tests -- and must not be quietly ignored either, which is why the CLI
// refuses to pass the gate on it.
func TestAFreezeFromAnotherStoryDoesNotBiteHere(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	freeze(t, root, "OTHER-9", "internal/invoice_test.go", "package internal\n")

	if denied(call(t, event(root, "Edit", "sdlc-sdet", "internal/invoice_test.go"), noEnv)) {
		t.Error("another story's freeze locked this story's tests")
	}
}

// Before the freeze, the test author writes tests. After it, a new test file is
// the freeze with extra steps.
func TestNewTestFilesAreOnlyRefusedAfterTheFreeze(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, "internal/invoice_test.go", "package internal\n")

	if denied(call(t, event(root, "Write", "sdlc-sdet", "internal/extra_test.go"), noEnv)) {
		t.Error("the test author could not write a test before the freeze")
	}

	freeze(t, root, "A-1", "internal/invoice_test.go", "package internal\n")
	// US-132 D-2 lets the SDET write a new test under the freeze, which only
	// a refreeze or a freeze can make stick; the main conversation stands for
	// every other agent.
	if !denied(call(t, event(root, "Write", "", "internal/extra_test.go"), noEnv)) {
		t.Error("a new test file was added after the freeze")
	}
}

// The project decides what a test file is. A project that names nothing has
// nothing frozen, and the hook must not invent a convention for it.
func TestWhatCountsAsATestComesFromTheProject(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/config.json", `{"version":1,"paths":{"tests":{"dirs":[],"file_globs":["*.check.js"]}}}`)
	write(t, root, "internal/invoice_test.go", "package internal\n")

	if denied(call(t, event(root, "Write", "sdlc-implementer", "internal/invoice_test.go"), noEnv)) {
		t.Error("a Go test was protected in a project that only calls *.check.js a test")
	}
	if !denied(call(t, event(root, "Write", "sdlc-implementer", "billing/total.check.js"), noEnv)) {
		t.Error("the project's own convention was not applied")
	}
}

// A configuration that will not parse must not switch off the rules that have
// nothing to do with it. Failing open on everything is how a control quietly
// stops being one.
func TestABrokenConfigurationStillProtectsWhatItCan(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/config.json", "{not json")
	write(t, root, "invoice_test.go", "package x\n")
	write(t, root, ".sdlc/state/tests.lock", `{"story":"A-1","files":{"invoice_test.go":"abc"}}`)

	if !denied(call(t, event(root, "Write", "", ".sdlc/state/active"), noEnv)) {
		t.Error("loop state became writable because the configuration was broken")
	}
	// The freeze names its files, so it holds without the configuration. The
	// session itself has no write scope to be refused by, so only the freeze
	// can refuse this.
	if r := call(t, event(root, "Edit", "", "invoice_test.go"), noEnv); !denied(r) ||
		!strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "frozen-test-is-not-edited") {
		t.Error("a frozen test became editable because the configuration was broken")
	}
	if !denied(call(t, command(root, "sdlc:implementer", "echo x > invoice_test.go"), noEnv)) {
		t.Error("a frozen test became writable through the shell because the configuration was broken")
	}
	// What is a test falls back to the default patterns, so the rules that ask
	// still have an answer.
	if !denied(call(t, event(root, "Write", "sdlc:implementer", "billing_test.go"), noEnv)) {
		t.Error("the implementer wrote a test because the configuration was broken")
	}
	if !denied(call(t, command(root, "sdlc:implementer", "echo x > billing_test.go"), noEnv)) {
		t.Error("a new test went in through the shell because the configuration was broken")
	}
}

// Failing open is deliberate. Failing open in silence is not: a hook that has
// decided to enforce nothing is indistinguishable from a hook with nothing to
// enforce. The warning has to be in systemMessage, because stderr from a hook
// that exits 0 goes to Claude Code's debug log and is read by nobody.
func TestTheHookSaysWhenItHasStoppedEnforcing(t *testing.T) {
	t.Parallel()
	corrupt := func(rel string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			write(t, root, rel, "{not json")
		}
	}
	for _, tc := range []struct {
		name  string
		spoil func(*testing.T, string)
		// A file write consults the configuration and the freeze; a shell
		// command consults the freeze alone. Each failure is reached on the
		// path that reads it.
		shell bool
		says  string
	}{
		{
			name:  "a configuration that will not parse",
			spoil: corrupt(".sdlc/config.json"),
			says:  "tests are being recognised by the default patterns",
		},
		{
			name:  "a freeze that will not parse, on a file write",
			spoil: corrupt(".sdlc/state/tests.lock"),
			says:  "every test file is being treated as frozen",
		},
		{
			name:  "a freeze that will not parse, on a shell command",
			spoil: corrupt(".sdlc/state/tests.lock"),
			shell: true,
			says:  "every test file is being treated as frozen",
		},
		{
			name: "a freeze and a configuration that will not parse, on a shell command",
			spoil: func(t *testing.T, root string) {
				t.Helper()
				corrupt(".sdlc/state/tests.lock")(t, root)
				corrupt(".sdlc/config.json")(t, root)
			},
			shell: true,
			says:  "every file the default patterns call a test is being treated as frozen",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := loopProject(t)
			tc.spoil(t, root)
			stdin := event(root, "Write", "sdlc:implementer", "invoice.go")
			if tc.shell {
				stdin = command(root, "sdlc:implementer", "echo hello")
			}
			if got := call(t, stdin, noEnv).SystemMessage; !strings.Contains(got, tc.says) {
				t.Errorf("systemMessage does not say enforcement is off: %q", got)
			}
		})
	}
}

// A test file added after the freeze was refused from Write and allowed from a
// redirect, and a test written after the implementation can be written to pass.
func TestANewTestFileIsRefusedThroughTheShellUnlessTheProjectAllowsIt(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, "invoice_test.go", "package x\n")
	write(t, root, ".sdlc/state/tests.lock", `{"story":"A-1","files":{"invoice_test.go":"abc"}}`)

	r := call(t, command(root, "sdlc:implementer", "echo 'package x' > other_test.go"), noEnv)
	if !denied(r) {
		t.Fatal("a new test file was added through the shell after the freeze")
	}
	if !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "no-new-test-after-the-freeze") {
		t.Errorf("refused for the wrong reason: %q", r.HookSpecificOutput.PermissionDecisionReason)
	}

	// A project that allows new test files allows them to the test author. The
	// implementer does not write tests, whatever the project allows.
	write(t, root, ".sdlc/config.json", `{"version":1,"freeze":{"allow_new_test_files":true}}`)
	if r := call(t, command(root, "sdlc:sdet", "echo 'package x' > other_test.go"), noEnv); denied(r) {
		t.Errorf("a project that allows new test files refused the test author one: %q",
			r.HookSpecificOutput.PermissionDecisionReason)
	}
	r = call(t, command(root, "sdlc:implementer", "echo 'package x' > other_test.go"), noEnv)
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "implementer-does-not-write-tests") {
		t.Errorf("the implementer wrote a test through the shell because new test files are allowed: %+v", r)
	}

	// Nor before the freeze, when there is nothing frozen for it to break.
	if err := os.Remove(filepath.Join(root, ".sdlc", "state", "tests.lock")); err != nil {
		t.Fatal(err)
	}
	r = call(t, command(root, "sdlc:implementer", "echo 'package x' >> helper_test.go"), noEnv)
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "implementer-does-not-write-tests") {
		t.Errorf("the implementer wrote a test through the shell before the freeze: %+v", r)
	}
}

// A freeze that cannot be read is not an absent freeze. Reading it as absent
// made corrupting tests.lock the way to edit a frozen test, silently.
func TestAnUnreadableFreezeStillProtectsTheTests(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, "invoice_test.go", "package x\n")
	write(t, root, ".sdlc/state/tests.lock", "{not json")

	// US-132 D-2 lets the SDET through; the main conversation stands for
	// every other agent.
	if !denied(call(t, event(root, "Write", "", "invoice_test.go"), noEnv)) {
		t.Error("a test file became editable because the freeze could not be read")
	}
	// And through the shell, which was the half 0ef7050 left open.
	if !denied(call(t, command(root, "sdlc:implementer", "echo cheat > invoice_test.go"), noEnv)) {
		t.Error("a test file became writable through the shell because the freeze could not be read")
	}
	if denied(call(t, command(root, "sdlc:implementer", "echo fine > invoice.go"), noEnv)) {
		t.Error("an unreadable freeze froze a file that is not a test")
	}
	// The implementer is refused any test through the shell, so the freeze is
	// only seen doing it for somebody who may otherwise write one -- with the
	// configuration readable, and without. US-132 D-2 lets the SDET through,
	// so the main conversation is that somebody.
	for _, spoiled := range []bool{false, true} {
		if spoiled {
			write(t, root, ".sdlc/config.json", "{not json")
		}
		r := call(t, command(root, "", "echo cheat > invoice_test.go"), noEnv)
		if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "frozen-test-through-the-tool") {
			t.Errorf("a test file became writable through the shell because the freeze could not be read "+
				"(configuration unreadable too: %v): %+v", spoiled, r)
		}
	}
}

// The ordinary states are not warnings. Before Gate 3 there is no freeze, and
// a hook that cried wolf on every tool call would be turned off by lunchtime.
func TestTheHookIsQuietWhenNothingIsWrong(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	for name, stdin := range map[string]string{
		"a file write":    event(root, "Write", "sdlc:implementer", "invoice.go"),
		"a shell command": command(root, "sdlc:implementer", "echo hello"),
	} {
		if got := call(t, stdin, noEnv).SystemMessage; got != "" {
			t.Errorf("%s in a project with no freeze yet produced a warning: %q", name, got)
		}
	}
}

// ------------------------------------------------------------------ the shell

func command(root, agent, cmd string) string {
	e := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working,
		"tool_name":  "Bash",
		"cwd":        root,
		"tool_input": map[string]string{"command": cmd},
	}
	if agent != "" {
		e["agent_type"] = agent
	}
	return mustMarshal(e)
}

// Every other rule in this tool governs the file-writing tools. If the shell is
// not covered, the whole set of them is one `cat >` away from irrelevant.
func TestTheShellCannotWriteWhatTheToolsMayNot(t *testing.T) {
	t.Parallel()
	root := loopProject(t)

	r := call(t, command(root, "sdlc-researcher", "cat x > .sdlc/stories/A-1/ANALYSIS.md"), noEnv)
	if !denied(r) {
		t.Fatal("the loop's record was writable through a shell command")
	}
	for _, want := range []string{"sdlc artifact write", "loop-state-through-the-tool"} {
		if !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, want) {
			t.Errorf("reason is missing %q: %q", want, r.HookSpecificOutput.PermissionDecisionReason)
		}
	}

	if denied(call(t, command(root, "sdlc-researcher", "go test ./... -count=1"), noEnv)) {
		t.Error("an ordinary command was refused")
	}
}

// The reviewer a review names is the one who records it, as the agent prompts
// have it. The implementer recording the code reviewer's approval is refused.
func TestAReviewIsRecordedByTheReviewerItNames(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	add := "sdlc review add code_review code-reviewer approve --note fine <<'SDLC_DOCUMENT'\n" +
		"looks good\nSDLC_DOCUMENT"
	for _, agent := range []string{"sdlc:implementer", "", "general-purpose", "sdlc:architect"} {
		if !denied(call(t, command(root, agent, add), noEnv)) {
			t.Errorf("%q recorded the code reviewer's review", agent)
		}
	}
	if r := call(t, command(root, "sdlc:code-reviewer", add), noEnv); denied(r) {
		t.Errorf("the code reviewer could not record its own review: %s",
			r.HookSpecificOutput.PermissionDecisionReason)
	}
}

// The Bash tool keeps a cd from one call to the next, and the payload's cwd is
// where it left the session. A relative path is read from there.
func TestAShellCommandIsReadFromTheSessionsDirectory(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	e := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": working,
		"tool_name":  "Bash",
		"cwd":        filepath.Join(root, ".sdlc", "state"),
		"agent_type": "sdlc:implementer",
		"tool_input": map[string]string{"command": "rm tests.lock"},
	}
	if !denied(call(t, mustMarshal(e), noEnv)) {
		t.Error("the freeze was removed by a relative path from inside .sdlc/state")
	}
}

// Bash is not the only tool that runs a command. Monitor ran one the hook never
// looked at, and so would PowerShell on Windows.
func TestEveryToolThatRunsACommandMeetsTheShellRules(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	for _, tool := range []string{"Bash", "Monitor", "PowerShell"} {
		e := map[string]any{
			"hook_event_name": "PreToolUse", "session_id": working,
			"tool_name":  tool,
			"cwd":        root,
			"agent_type": "sdlc:implementer",
			"tool_input": map[string]string{"command": "rm .sdlc/state/tests.lock"},
		}
		if !denied(call(t, mustMarshal(e), noEnv)) {
			t.Errorf("%s removed the test freeze", tool)
		}
	}
}

// The commit gate is the one the README promises. It stands in front of the
// commit itself, because by the time a commit has happened the gate has nothing
// left to protect.
func TestTheCommitGateStandsInFrontOfGitCommit(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	write(t, root, ".sdlc/stories/A-1/gate-record.json",
		`{"story":"A-1","gates":{"dor":{"status":"pass","at":"2026-09-10T08:30:00Z"}}}`)

	r := call(t, command(root, "", `git commit -m "done"`), noEnv)
	if !denied(r) {
		t.Fatal("a commit went through with the gates unpassed")
	}
	if !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "analysis has not passed") {
		t.Errorf("the refusal does not say what is missing: %q",
			r.HookSpecificOutput.PermissionDecisionReason)
	}

	// Every gate but the last one before the commit is not every gate.
	gates := map[string]any{}
	for _, g := range model.GateCommit.Before() {
		if g != model.GateCodeReview {
			gates[string(g)] = map[string]string{"status": "pass", "at": "2026-09-10T08:30:00Z"}
		}
	}
	raw, err := json.Marshal(map[string]any{"story": "A-1", "gates": gates})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
	r = call(t, command(root, "", `git commit -m "done"`), noEnv)
	if !denied(r) || !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "code_review has not passed") {
		t.Errorf("a commit went through with the code review unpassed: %+v", r)
	}
}

// Claude Code kills a hook that outlasts the timeout hooks.json gives it, and a
// killed hook decides nothing: a commit it was checking goes through unchecked,
// with no message. Each of the hook's own limits has to run out first.
func TestClaudeCodeWaitsLongerThanTheHookDoes(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "plugin", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Timeout float64 `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	// The longest each event can take: measuring the tree for a commit, a
	// formatter, and for Stop the ten seconds store.Lock waits for the lock
	// before the tree it measures to hand the story over.
	longest := map[string]time.Duration{
		"PreToolUse":  treeTimeout,
		"PostToolUse": formatTimeout,
		"Stop":        10*time.Second + treeTimeout,
	}
	for event, bound := range longest {
		if len(cfg.Hooks[event]) == 0 {
			t.Errorf("hooks.json has no %s hook", event)
		}
		for _, entry := range cfg.Hooks[event] {
			for _, h := range entry.Hooks {
				if given := time.Duration(h.Timeout * float64(time.Second)); given <= bound {
					t.Errorf("hooks.json gives %s %s, and the hook can take %s", event, given, bound)
				}
			}
		}
	}
}

func TestOnceEveryGateHasPassedTheCommitGoesThrough(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	gates := map[string]any{}
	for _, g := range model.GateCommit.Before() {
		gates[string(g)] = map[string]string{"status": "pass", "at": "2026-09-10T08:30:00Z"}
	}
	raw, err := json.Marshal(map[string]any{"story": "A-1", "gates": gates})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))

	if denied(call(t, command(root, "", `git commit -m "done"`), noEnv)) {
		t.Error("the commit gate never opens")
	}
}

// Code edited after it was reviewed went through `git commit` untouched: the
// hook asked only whether the gates had passed. It now asks whether the tree is
// the one the reviews were stamped against, which takes a real repository.
func TestACommitOfWorkChangedSinceItWasReviewedIsRefused(t *testing.T) {
	root := loopProject(t)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	initRepo := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	initRepo.Dir = root
	if out, err := initRepo.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	write(t, root, "invoice.go", "package invoice\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := store.New(&config.Project{Root: root, Config: cfg}).ReviewSubject(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range model.GateCommit.Before() {
		record.SetGate(g, model.GatePass, "", at)
	}
	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		for _, r := range model.ReviewersFor(gate) {
			record.AddReview(model.Review{Gate: gate, Role: r.Role, Verdict: model.VerdictApprove, Subject: tree}, at)
		}
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))

	if r := call(t, command(root, "", "git commit -m done"), noEnv); denied(r) {
		t.Fatalf("a commit of exactly what was reviewed was refused: %s",
			r.HookSpecificOutput.PermissionDecisionReason)
	}

	write(t, root, "invoice.go", "package invoice\n\nfunc Unreviewed() {}\n")
	r := call(t, command(root, "", "git commit -m done"), noEnv)
	if !denied(r) {
		t.Fatal("code changed after it was reviewed went through to the commit")
	}
	if !strings.Contains(r.HookSpecificOutput.PermissionDecisionReason, "code-reviewer") {
		t.Errorf("the refusal does not say whose review is stale: %q",
			r.HookSpecificOutput.PermissionDecisionReason)
	}
}

// Waiting for a person puts a story in awaiting_human, and resuming puts it
// back: two writes to the tracked backlog that change nothing a reviewer
// approved. The commit was refused as if the work had changed. A change to the
// story itself still is.
func TestACommitIsNotRefusedBecauseTheStoryWaitedForAPerson(t *testing.T) {
	root := loopProject(t)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	initRepo := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	initRepo.Dir = root
	if out, err := initRepo.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	write(t, root, "invoice.go", "package invoice\n")
	write(t, root, "user_stories.json", `{"stories":[{"id":"A-1","title":"Invoices","status":"in_progress"}]}`+"\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	s := store.New(&config.Project{Root: root, Config: cfg})
	tree, err := s.ReviewSubject(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range model.GateCommit.Before() {
		record.SetGate(g, model.GatePass, "", at)
	}
	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		for _, r := range model.ReviewersFor(gate) {
			record.AddReview(model.Review{Gate: gate, Role: r.Role, Verdict: model.VerdictApprove, Subject: tree}, at)
		}
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))

	later := s.WithClock(func() time.Time { return at.Add(time.Hour) })
	for _, status := range []model.Status{model.StatusAwaitingHuman, model.StatusInProgress} {
		if err := later.SetStoryStatus("A-1", status); err != nil {
			t.Fatal(err)
		}
	}
	if r := call(t, command(root, "", "git commit -m done"), noEnv); denied(r) {
		t.Fatalf("a story that waited for a person had its reviews called stale: %s",
			r.HookSpecificOutput.PermissionDecisionReason)
	}

	write(t, root, "user_stories.json",
		`{"stories":[{"id":"A-1","title":"Invoices, and refunds","status":"in_progress"}]}`+"\n")
	if !denied(call(t, command(root, "", "git commit -m done"), noEnv)) {
		t.Error("a story changed after it was reviewed went through to the commit")
	}
}

// Ending the iteration turns every rule off, so an agent that could run
// `sdlc stop` part-way through a story could commit it ungated straight after.
// The runbook's own `sdlc stop`, after the last gate, still goes through.
func TestAStoryIsEndedPartWayOnlyByAPerson(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	if !denied(call(t, command(root, "", "sdlc stop"), noEnv)) {
		t.Error("sdlc stop went through with the story's gates still to work")
	}

	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range model.Gates {
		record.SetGate(g, model.GatePass, "", at)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
	if r := call(t, command(root, "", "sdlc stop"), noEnv); denied(r) {
		t.Errorf("the runbook's last step was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
	}
}

// A story in a tier the project pauses waits for a person before the commit,
// and the hook asks before it, not only `sdlc gate commit pass` afterwards.
func TestACommitOfAPausedStoryWaitsForAPersonsApproval(t *testing.T) {
	root := loopProject(t)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	initRepo := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	initRepo.Dir = root
	if out, err := initRepo.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	write(t, root, "invoice.go", "package invoice\n")
	write(t, root, "user_stories.json",
		`{"stories":[{"id":"A-1","title":"Refunds","status":"in_progress","risk_tier":"high"}]}`+"\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := store.New(&config.Project{Root: root, Config: cfg}).ReviewSubject(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range model.GateCommit.Before() {
		record.SetGate(g, model.GatePass, "", at)
	}
	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		for _, r := range model.ReviewersFor(gate) {
			record.AddReview(model.Review{Gate: gate, Role: r.Role, Verdict: model.VerdictApprove, Subject: tree}, at)
		}
	}
	save := func() {
		t.Helper()
		raw, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
	}
	save()

	r := call(t, command(root, "", "git commit -m done"), noEnv)
	if !denied(r) {
		t.Fatal("a high-risk story was committed with nobody asked")
	}
	if reason := r.HookSpecificOutput.PermissionDecisionReason; !strings.Contains(reason, "sdlc escalate") {
		t.Errorf("the refusal does not say how to ask: %q", reason)
	}

	record.Escalate("pre_commit_approval", "ready?", tree, at)
	record.Decide(true, "", tree, at)
	save()
	if r := call(t, command(root, "", "git commit -m done"), noEnv); denied(r) {
		t.Fatalf("the work a person approved was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
	}

	write(t, root, "user_stories.json",
		`{"stories":[{"id":"B-2","title":"Someone else's","status":"in_progress"}]}`+"\n")
	if !denied(call(t, command(root, "", "git commit -m done"), noEnv)) {
		t.Error("a story whose risk tier cannot be read went through to the commit")
	}
}

// A record that is missing or will not parse is not a story with nothing to
// stand in front of. `sdlc start` always writes one, so either is damage, and
// reading it as "ready" made `rm` on the record the way to a commit no gate had
// passed.
func TestACommitWaitsForARecordThatReads(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		spoil func(t *testing.T, root string)
		want  string
	}{
		"missing": {func(*testing.T, string) {}, "is missing"},
		"corrupt": {func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/stories/A-1/gate-record.json", "{not json")
		}, "is not valid JSON"},
		// A directory where the record should be is neither missing nor
		// invalid JSON: opening it fails a different way, and the refusal
		// says so rather than picking either of the other two reasons.
		"unreadable": {func(t *testing.T, root string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Join(root, ".sdlc", "stories", "A-1", "gate-record.json"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			root := loopProject(t)
			tc.spoil(t, root)
			r := call(t, command(root, "", "git commit -m x"), noEnv)
			if !denied(r) {
				t.Fatal("a commit went through with no readable record of the gates")
			}
			// Blocking work the loop cannot explain is how a tool teaches
			// people to switch it off, so the refusal has to name the file
			// and the specific reason it could not be read.
			reason := r.HookSpecificOutput.PermissionDecisionReason
			if !strings.Contains(reason, "gate-record.json") {
				t.Errorf("the refusal does not say which file is wrong: %q", reason)
			}
			if !strings.Contains(reason, tc.want) {
				t.Errorf("the refusal does not say %q: %q", tc.want, reason)
			}
		})
	}
}
