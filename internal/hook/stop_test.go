package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

type stopOutcome struct {
	Continue      bool   `json:"continue"`
	Decision      string `json:"decision"`
	Reason        string `json:"reason"`
	SystemMessage string `json:"systemMessage"`
}

func stop(t *testing.T, root string, alreadySentBack bool, getenv func(string) string) stopOutcome {
	t.Helper()
	event, err := json.Marshal(map[string]any{
		"hook_event_name": "Stop", "cwd": root, "stop_hook_active": alreadySentBack, "session_id": working,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Run([]string{"Stop"}, bytes.NewReader(event), &out, io.Discard, getenv); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var r stopOutcome
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
	}
	if !r.Continue {
		t.Fatal("the stop guard ended the session outright")
	}
	return r
}

// storyUnderWay is a repository with an iteration running on A-1, which has
// passed Gate 1.
func storyUnderWay(t *testing.T) string {
	t.Helper()
	root := loopProject(t)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	initRepo := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	initRepo.Dir = root
	if out, err := initRepo.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	recordGates(t, root, model.GateDoR)
	return root
}

func recordGates(t *testing.T, root string, gates ...model.Gate) {
	t.Helper()
	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range gates {
		record.SetGate(g, model.GatePass, "", at)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
}

// loop.max_stop_blocks was read by nothing, and nothing stopped a session
// ending its turn with a story half done and nobody told.
func TestAStopMidStoryIsSentBackWithWhatToDoInstead(t *testing.T) {
	root := storyUnderWay(t)

	r := stop(t, root, false, noEnv)
	if r.Decision != "block" {
		t.Fatal("a session stopped mid-story without a word")
	}
	for _, want := range []string{"analysis", "sdlc escalate"} {
		if !strings.Contains(r.Reason, want) {
			t.Errorf("the reason does not say %q: %s", want, r.Reason)
		}
	}
	// Not `sdlc stop`: ending the iteration part-way turns every rule off, and
	// the hook refuses it from the session this reason is read by.
	if strings.Contains(r.Reason, "sdlc stop") {
		t.Errorf("the reason sends the session to end the iteration: %s", r.Reason)
	}
	if again := stop(t, root, true, noEnv); again.Decision != "" {
		t.Error("a stop that was already sent back was held again, which holds the session in a loop")
	}
}

// The stop guard holds the session working the story. Any other session in the
// repository ends its turn when it likes.
func TestOnlyTheSessionWorkingTheStoryIsSentBack(t *testing.T) {
	root := storyUnderWay(t)
	write(t, root, ".sdlc/state/session", "session-a\n")
	stopIn := func(session string) stopOutcome {
		t.Helper()
		event, err := json.Marshal(map[string]any{
			"hook_event_name": "Stop", "cwd": root, "session_id": session,
		})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := Run([]string{"Stop"}, bytes.NewReader(event), &out, io.Discard, noEnv); code != 0 {
			t.Fatalf("exit %d", code)
		}
		var r stopOutcome
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, out.String())
		}
		return r
	}
	if r := stopIn("session-b"); r.Decision != "" {
		t.Errorf("another session was sent back while a story was under way: %s", r.Reason)
	}
	if r := stopIn("session-a"); r.Decision != "block" {
		t.Error("the session working the story stopped mid-story without a word")
	}
}

// The session's project directory can be above the repository the story is in.
// The stop is still one made mid-story.
func TestAStopFromASessionOpenedAboveTheRepositoryIsStillSentBack(t *testing.T) {
	root := storyUnderWay(t)
	above := env(map[string]string{"CLAUDE_PROJECT_DIR": filepath.Dir(root)})
	if r := stop(t, root, false, above); r.Decision != "block" {
		t.Error("a session opened above the repository stopped mid-story without a word")
	}
}

func TestAStoryThatKeepsStoppingIsHandedToAPerson(t *testing.T) {
	root := storyUnderWay(t)
	for i := 1; i <= 3; i++ {
		if r := stop(t, root, false, noEnv); r.Decision != "block" {
			t.Fatalf("stop %d went through before the limit", i)
		}
	}

	r := stop(t, root, false, noEnv)
	if r.Decision != "" {
		t.Fatalf("the stop past the limit was held: %s", r.Reason)
	}
	if !strings.Contains(r.SystemMessage, "sdlc approve A-1") {
		t.Errorf("nobody is told who answers: %q", r.SystemMessage)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the iteration is still running on a story handed to a person")
	}
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "A-1", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var record model.Record
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	if e, ok := record.PendingEscalation(); !ok || e.Type != "loop_stalled" {
		t.Errorf("no loop_stalled escalation on the record: %+v", record.Escalations)
	}
	if backlog, _ := os.ReadFile(filepath.Join(root, "user_stories.json")); !strings.Contains(string(backlog), "awaiting_human") {
		t.Errorf("the story is not waiting for a person:\n%s", backlog)
	}

	if r := stop(t, root, false, noEnv); r.Decision != "" {
		t.Error("a stop was held with no iteration running")
	}
}

// A count below zero is not one any stop wrote. Read as it was, the count grew
// from there and never reached the limit, and a story that kept stopping was
// never handed to anybody.
func TestACountBelowZeroStartsAgain(t *testing.T) {
	root := storyUnderWay(t)
	stop(t, root, false, noEnv)
	path := filepath.Join(root, ".sdlc", "state", "stop-blocks.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var count map[string]any
	if err := json.Unmarshal(raw, &count); err != nil {
		t.Fatal(err)
	}
	count["blocks"] = -1
	if raw, err = json.Marshal(count); err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/state/stop-blocks.json", string(raw))

	for i := 1; i <= 3; i++ {
		if r := stop(t, root, false, noEnv); r.Decision != "block" {
			t.Fatalf("stop %d after the count was spoiled went through before the limit", i)
		}
	}
	if r := stop(t, root, false, noEnv); !strings.Contains(r.SystemMessage, "sdlc approve A-1") {
		t.Errorf("a story whose count was below zero was not handed to a person: %+v", r)
	}
}

// The count is of stops with nothing done in between, so a session making
// progress is never handed over for it.
func TestRecordingAnythingStartsTheCountAgain(t *testing.T) {
	root := storyUnderWay(t)
	stop(t, root, false, noEnv)
	stop(t, root, false, noEnv)

	recordGates(t, root, model.GateDoR, model.GateAnalysis)
	for i := 1; i <= 3; i++ {
		if r := stop(t, root, false, noEnv); r.Decision != "block" {
			t.Fatalf("stop %d after progress was not sent back: %+v", i, r)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Error("a story that was making progress was handed to a person")
	}
}

// stopWhileLocked stops a story that has already been sent back to the limit,
// while another command holds the lock and does what during does, and returns
// the stop guard's answer once that command lets go.
func stopWhileLocked(t *testing.T, during func(root string)) (string, stopOutcome) {
	t.Helper()
	root := storyUnderWay(t)
	for range 3 {
		stop(t, root, false, noEnv)
	}

	g, err := store.Lock(root, "review add")
	if err != nil {
		t.Fatal(err)
	}
	event, err := json.Marshal(map[string]any{"hook_event_name": "Stop", "cwd": root, "session_id": working})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan []byte, 1)
	go func() {
		var out bytes.Buffer
		Run([]string{"Stop"}, bytes.NewReader(event), &out, io.Discard, noEnv)
		done <- out.Bytes()
	}()
	time.Sleep(300 * time.Millisecond)
	during(root)
	g.Release()

	var r stopOutcome
	if err := json.Unmarshal(<-done, &r); err != nil {
		t.Fatal(err)
	}
	return root, r
}

// The count is read once the lock is held. Read before it, a stop that arrived
// while a reviewer was recording its verdict handed the story to a person the
// moment after the story moved.
func TestAStopThatWaitedOnProgressBeingRecordedIsNotHandedOver(t *testing.T) {
	root, r := stopWhileLocked(t, func(root string) {
		recordGates(t, root, model.GateDoR, model.GateAnalysis)
	})
	if r.Decision != "block" {
		t.Errorf("a stop that waited on progress being recorded was not sent back: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Error("a story was handed to a person just after progress was recorded on it")
	}
}

// Nor is one that waited on the iteration being ended: by the time it can act,
// no story is being worked on.
func TestAStopThatWaitedOnTheIterationEndingHandsNothingOver(t *testing.T) {
	root, r := stopWhileLocked(t, func(root string) {
		if err := os.Remove(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
			t.Error(err)
		}
	})
	if r.Decision != "" || r.SystemMessage != "" {
		t.Errorf("a stop after the iteration ended was acted on: %+v", r)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "A-1", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var record model.Record
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	if _, ok := record.PendingEscalation(); ok {
		t.Error("a story whose iteration had ended was handed to a person")
	}
}

// The stop guard's own limit comes from loop.max_stop_blocks, but a
// configuration that will not read is not a reason to stop enforcing it: the
// default limit still applies.
func TestAStopWithABrokenConfigurationStillUsesTheDefaultLimit(t *testing.T) {
	root := storyUnderWay(t)
	write(t, root, ".sdlc/config.json", "{not json")
	if r := stop(t, root, false, noEnv); r.Decision != "block" {
		t.Errorf("a broken configuration turned the stop guard off instead of falling back "+
			"to the default limit: %+v", r)
	}
}

// A story that has been started but has not been through Gate 1 yet has no
// gate record for the stop guard to measure progress from. That is a file
// that has simply not been written yet, not a reason to hold the session.
func TestAStopBeforeAnyGateRecordExistsFailsOpen(t *testing.T) {
	t.Parallel()
	root := loopProject(t)
	if r := stop(t, root, false, noEnv); r.Decision != "" {
		t.Errorf("a stop before any gate record existed was held: %+v", r)
	}
}

// Saving the count is not the point of the stop guard. A count that cannot be
// written must not turn a session stopped mid-story into one held by an error
// nobody sent back.
func TestAStopThatCannotSaveItsCountFailsOpen(t *testing.T) {
	root := storyUnderWay(t)
	if err := os.MkdirAll(filepath.Join(root, ".sdlc", "state", "stop-blocks.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := stop(t, root, false, noEnv); r.Decision != "" {
		t.Errorf("a stop guard that could not save its count was held: %+v", r)
	}
}

// The stop guard takes the project's lock before reading anything. A lock it
// cannot take at all -- its cache directory blocked by something that is not
// a directory -- is not a reason to hold the session either.
func TestAStopWaitingOnALockItCannotTakeFailsOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the cache directory is found differently on Windows")
	}
	root := storyUnderWay(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	cacheBase := filepath.Join(home, "cache")
	if runtime.GOOS == "darwin" {
		cacheBase = filepath.Join(home, "Library", "Caches")
	} else {
		t.Setenv("XDG_CACHE_HOME", cacheBase)
	}
	if err := os.MkdirAll(cacheBase, 0o755); err != nil {
		t.Fatal(err)
	}
	// A plain file named "sdlc" blocks the lock directory the guard needs to
	// create beneath it.
	if err := os.WriteFile(filepath.Join(cacheBase, "sdlc"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if r := stop(t, root, false, noEnv); r.Decision != "" {
		t.Errorf("a stop guard that could not take its lock was held: %+v", r)
	}
}

// A story that has passed every gate but has not had its iteration ended --
// nobody has run `sdlc stop` yet -- is told to end it, not sent to work a
// gate that no longer exists.
func TestAStopAfterEveryGateHasPassedSaysToEndTheIteration(t *testing.T) {
	root := storyUnderWay(t)
	recordGates(t, root, model.Gates...)

	r := stop(t, root, false, noEnv)
	if r.Decision != "block" {
		t.Fatal("a stop after every gate passed, with the iteration still open, went through without a word")
	}
	if !strings.Contains(r.Reason, "sdlc stop") {
		t.Errorf("the reason does not say to end the iteration: %s", r.Reason)
	}
	if strings.Contains(r.Reason, "sdlc escalate") {
		t.Errorf("a story with every gate passed was sent to escalate instead of ending: %s", r.Reason)
	}
}

// Escalating is not guaranteed: the story might no longer be in the backlog by
// the time the loop tries to hand it to a person. That failure must not be
// mistaken for the session being held.
func TestAStoryThatCannotBeEscalatedFailsOpenWithAWarning(t *testing.T) {
	root := storyUnderWay(t)
	for range 3 {
		stop(t, root, false, noEnv)
	}
	write(t, root, "user_stories.json", `{"stories":[]}`+"\n")

	r := stop(t, root, false, noEnv)
	if r.Decision != "" {
		t.Errorf("a stop that could not be escalated was held instead of failing open: %+v", r)
	}
	if !strings.Contains(r.SystemMessage, "could not be handed") {
		t.Errorf("no warning that the hand-over failed: %q", r.SystemMessage)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Error("the iteration ended even though the hand-over failed")
	}
}

func TestTheStopGuardCanBeTurnedOff(t *testing.T) {
	root := storyUnderWay(t)
	if r := stop(t, root, false, env(map[string]string{"SDLC_ENFORCE": "0"})); r.Decision != "" {
		t.Error("SDLC_ENFORCE=0 did not turn the stop guard off")
	}
	write(t, root, ".sdlc/config.json", `{"version":1,"loop":{"max_stop_blocks":0}}`)
	if r := stop(t, root, false, noEnv); r.Decision != "" || r.SystemMessage != "" {
		t.Errorf("max_stop_blocks 0 did not turn the stop guard off: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Error("with the guard off, a stop still handed the story to a person")
	}
}

// ---------------------------------------------------------------- US-085
//
// A background subagent that is still running is not the session stopping.
// Claude Code lists what is in flight in `background_tasks` on the Stop event;
// only an entry whose `type` is exactly "subagent" holds the count. Since
// US-155 the hook does not read that list itself: the host's edge does
// (internal/hook/claudecode, decision D-1), and hands the guard whether a
// subagent is listed and whether it could tell. How long the count is held is
// US-155's (us155_stop_test.go). What the tests below bind, and the
// implementation has to provide:
//
//	decideStop(raw, getenv, warn, now func() time.Time, subagents S) turnReply
//	    the clock as a fourth parameter, as gitBudget takes its own, and the
//	    host's reader of the task list as a fifth, of a type S whose
//	    underlying type is func(raw []byte) (listed, known bool)
//	subagentWait
//	    the bound, a time.Duration constant of this package
//	"unlisted_since" in .sdlc/state/stop-blocks.json
//	    when the first stop at this progress with no subagent listed was
//	    made, as RFC 3339 text; no key until such a stop
//	a debug line whose message holds cannotTell
//	    for a stop whose task list is absent or will not read
//
// Everything else is read from the reply and from the count file. The rules
// by which an entry is or is not a subagent are the reader's, and are held
// where the reader is wired, in cmd/sdlc (us155_stop_test.go there).

// cannotTell is what the one debug line says when the hook has no task list it
// can read.
const cannotTell = "cannot tell whether a subagent is running"

// stopClock is the moment the first stop of a test arrives. The guard is given
// its time, so the bound is tested by moving this and not by waiting.
var stopClock = time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)

// Text an entry of the task list carries that the hook has no business
// reading: the model wrote it. None of it may reach a log, a file or a reply.
const (
	leakID          = "TASK-ID-THAT-MUST-NOT-BE-KEPT"
	leakDescription = "DESCRIPTION-THAT-MUST-NOT-BE-KEPT"
	leakCommand     = "COMMAND-THAT-MUST-NOT-BE-KEPT"
	leakPrompt      = "PROMPT-THAT-MUST-NOT-BE-KEPT"
	leakAgentType   = "AGENT-TYPE-THAT-MUST-NOT-BE-KEPT"
)

var leaks = []string{leakID, leakDescription, leakCommand, leakPrompt, leakAgentType}

// subagent is one entry of the task list for a subagent, as the hooks reference
// describes it.
func subagent(id string) string {
	return `{"id":"` + id + `","type":"subagent","status":"running","description":"` + leakDescription +
		`","agent_type":"` + leakAgentType + `","prompt":"` + leakPrompt + `"}`
}

// shellTask is an entry for a shell command left running, which is not a
// subagent however much of it says so.
const shellTask = `{"id":"` + leakID + `","type":"shell","status":"running","description":"` + leakDescription +
	`","command":"` + leakCommand + `"}`

func tasks(entries ...string) string { return "[" + strings.Join(entries, ",") + "]" }

// noTaskList is a Stop event with no `background_tasks` at all, which is what
// every release before the field sends.
const noTaskList = ""

// stopEvent is the JSON of a Stop. list is the raw value of `background_tasks`,
// written as it is given so that a value of the wrong type can be sent.
func stopEvent(t *testing.T, root, session, list string, alreadySentBack bool) []byte {
	t.Helper()
	event := map[string]any{
		"hook_event_name": "Stop", "cwd": root, "stop_hook_active": alreadySentBack, "session_id": session,
	}
	if list != noTaskList {
		if !json.Valid([]byte(list)) {
			t.Fatalf("the test's own task list is not JSON: %s", list)
		}
		event["background_tasks"] = json.RawMessage(list)
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// listedAsClaudeCodeDoes stands in for the host's reader of the task list: an
// entry whose `type` is the string "subagent" is one; no list, a list that is
// not one, or an entry that is not an object, and the reader cannot tell. It
// is a fake of the seam D-1 makes, for the guard's own rows. The reader's
// rules are held against the real one in cmd/sdlc.
func listedAsClaudeCodeDoes(raw []byte) (listed, known bool) {
	var event struct {
		Tasks []map[string]json.RawMessage `json:"background_tasks"`
	}
	if json.Unmarshal(raw, &event) != nil || event.Tasks == nil {
		return false, false
	}
	for _, entry := range event.Tasks {
		var label string
		if json.Unmarshal(entry["type"], &label) == nil && label == "subagent" {
			return true, true
		}
	}
	return false, true
}

// decideWith puts one Stop to the stop guard at the time given, with read as
// the host's reader of the task list. decideStop is called through reflect,
// so that this package compiles before the reader is its fifth parameter
// (D-1) and after: before, the guard reads the list itself and read is not
// asked; after, read is converted to the parameter's own type.
func decideWith(t *testing.T, raw []byte, getenv func(string) string, now time.Time, read func([]byte) (bool, bool)) stopOutcome {
	t.Helper()
	f := reflect.ValueOf(decideStop)
	args := []reflect.Value{
		reflect.ValueOf(raw), reflect.ValueOf(getenv),
		reflect.ValueOf(func(string) {}), reflect.ValueOf(func() time.Time { return now }),
	}
	switch ft := f.Type(); ft.NumIn() {
	case len(args):
	case len(args) + 1:
		reader := reflect.ValueOf(read)
		if !reader.Type().ConvertibleTo(ft.In(len(args))) {
			t.Fatalf("D-1 decideStop's fifth parameter is a %s, and the host's reader is a func([]byte) (listed, known bool)", ft.In(len(args)))
		}
		args = append(args, reader.Convert(ft.In(len(args))))
	default:
		t.Fatalf("D-1 decideStop is a %s, want decideStop(raw, getenv, warn, now, subagents) with the host's reader of the task list last", ft)
	}
	reply, ok := reflect.TypeAssert[turnReply](f.Call(args)[0])
	if !ok {
		t.Fatalf("decideStop returned a %s, want a turnReply", f.Type().Out(0))
	}
	if !reply.Continue {
		t.Fatal("the stop guard ended the session outright")
	}
	return stopOutcome(reply)
}

// guard puts one Stop to the stop guard at the time given, with the task list
// read as Claude Code's reader reads it.
func guard(t *testing.T, raw []byte, getenv func(string) string, now time.Time) stopOutcome {
	t.Helper()
	return decideWith(t, raw, getenv, now, listedAsClaudeCodeDoes)
}

// stopAt is a stop of the session working the story, with the task list given,
// after has passed since stopClock.
func stopAt(t *testing.T, root, list string, after time.Duration) stopOutcome {
	t.Helper()
	return guard(t, stopEvent(t, root, working, list, false), noEnv, stopClock.Add(after))
}

// waited holds a reply to the ordinary allow: nothing sent back, nothing said.
func waited(t *testing.T, r stopOutcome, what string) {
	t.Helper()
	if r.Decision != "" || r.Reason != "" || r.SystemMessage != "" {
		t.Fatalf("%s: the stop was not let through with the ordinary allow: %+v", what, r)
	}
}

// sentBack holds a reply to a stop counted as the nth in a row, with the limit
// the guard has always named.
func sentBack(t *testing.T, r stopOutcome, n int, what string) {
	t.Helper()
	if r.Decision != "block" {
		t.Fatalf("%s: the stop was not counted and sent back: %+v", what, r)
	}
	want := fmt.Sprintf("after 3 stops in a row with nothing recorded the loop hands it to a person itself (this was %d).", n)
	if !strings.HasSuffix(r.Reason, want) {
		t.Fatalf("%s: the reason does not end with %q:\n%s", what, want, r.Reason)
	}
	if r.SystemMessage != "" {
		t.Errorf("%s: a stop sent back also said %q", what, r.SystemMessage)
	}
}

// handedOver holds a reply, and the story, to the hand-over as it has always
// been: the fourth stop, the same words, a loop_stalled question on the record.
func handedOver(t *testing.T, root string, r stopOutcome, what string) {
	t.Helper()
	if r.Decision != "" || r.Reason != "" {
		t.Fatalf("%s: the stop past the limit was held: %+v", what, r)
	}
	want := "sdlc: A-1 stopped 4 times in a row with nothing recorded, so it has been handed to a person " +
		"and the iteration has ended. `sdlc status` shows the question; answer it with `/sdlc:approve A-1`, or `sdlc approve A-1`."
	if r.SystemMessage != want {
		t.Errorf("%s: the hand-over says\n%q\nwant\n%q", what, r.SystemMessage, want)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: the iteration is still running on a story handed to a person", what)
	}
	e, ok := pendingQuestion(t, root)
	question := "the session stopped 4 times in a row without recording anything on the story. Read " +
		".sdlc/stories/A-1/gate-record.json for where it got to, and answer with `/sdlc:approve A-1`, or `sdlc approve A-1` to let the loop carry on."
	if !ok || e.Type != "loop_stalled" || e.Message != question {
		t.Errorf("%s: the record holds %+v, want a loop_stalled question saying\n%q", what, e, question)
	}
	if backlog, _ := os.ReadFile(filepath.Join(root, "user_stories.json")); !strings.Contains(string(backlog), "awaiting_human") {
		t.Errorf("%s: the story is not waiting for a person:\n%s", what, backlog)
	}
}

func pendingQuestion(t *testing.T, root string) (model.Escalation, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "A-1", model.RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var record model.Record
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	return record.PendingEscalation()
}

// stillUnderWay holds the story to being worked on, with nobody asked anything.
func stillUnderWay(t *testing.T, root, what string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
		t.Errorf("%s: the iteration has ended", what)
	}
	if e, ok := pendingQuestion(t, root); ok {
		t.Errorf("%s: the story was handed to a person: %+v", what, e)
	}
}

// keptCount is the count file read strictly: a key this does not name fails the
// test, because the format holds one time and no other.
type keptCount struct {
	Story         string  `json:"story"`
	Blocks        int     `json:"blocks"`
	Progress      string  `json:"progress"`
	UnlistedSince *string `json:"unlisted_since"`
}

const countFile = ".sdlc/state/stop-blocks.json"

func countBytes(t *testing.T, root string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(countFile)))
	if err != nil {
		t.Fatalf("the count file: %v", err)
	}
	return raw
}

func countOf(t *testing.T, root string) keptCount {
	t.Helper()
	raw := countBytes(t, root)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c keptCount
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("the count file is not in the format it is documented to have: %v\n%s", err, raw)
	}
	return c
}

// sinceOf is when the count file says the first stop with no subagent listed
// was made.
func sinceOf(t *testing.T, root string) time.Time {
	t.Helper()
	c := countOf(t, root)
	if c.UnlistedSince == nil {
		t.Fatalf("the count file does not say when the first stop with no subagent listed was made:\n%s", countBytes(t, root))
	}
	at, err := time.Parse(time.RFC3339, *c.UnlistedSince)
	if err != nil {
		t.Fatalf("the count file's unlisted_since is not RFC 3339: %v", err)
	}
	return at
}

// progressOf is the story's record by content, as the guard measures it.
func progressOf(t *testing.T, root string) string {
	t.Helper()
	progress, err := store.New(&config.Project{Root: root, Config: config.Default()}).RecordProgress("A-1")
	if err != nil {
		t.Fatal(err)
	}
	return progress
}

// keepCount writes a count file as an earlier stop left it. since is the raw
// JSON of unlisted_since, and "" leaves the key out.
func keepCount(t *testing.T, root, story string, blocks int, progress, since string) {
	t.Helper()
	keepCountUnder(t, root, story, blocks, progress, "unlisted_since", since)
}

// keepCountUnder writes a count file with since, raw JSON, under key; "" leaves
// it out. Under waiting_since it is what 0.7.x left.
func keepCountUnder(t *testing.T, root, story string, blocks int, progress, key, since string) {
	t.Helper()
	body := fmt.Sprintf(`{"story":%q,"blocks":%d,"progress":%q`, story, blocks, progress)
	if since != "" {
		body += `,"` + key + `":` + since
	}
	body += "}\n"
	if !json.Valid([]byte(body)) {
		t.Fatalf("the test's own count file is not JSON: %s", body)
	}
	write(t, root, countFile, body)
}

// stamp is a time as the count file holds one.
func stamp(at time.Time) string { return `"` + at.UTC().Format(time.RFC3339) + `"` }

// debugLog collects what the guard logs from here on, at debug level, until the
// test ends or asks again.
func debugLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &buf
}

func linesHolding(log, what string) []string {
	var lines []string
	for line := range strings.SplitSeq(log, "\n") {
		if strings.Contains(line, what) {
			lines = append(lines, line)
		}
	}
	return lines
}

// oneLineSaysItCannotTell holds a log to US-085's AC-3: one line, at debug
// level, for the stop and not for each entry.
func oneLineSaysItCannotTell(t *testing.T, log, what string) {
	t.Helper()
	lines := linesHolding(log, cannotTell)
	if len(lines) != 1 {
		t.Fatalf("%s: %d debug lines say the hook %s, want exactly one:\n%s", what, len(lines), cannotTell, log)
	}
	if !strings.Contains(lines[0], "level=DEBUG") {
		t.Errorf("%s: the line is not at debug level: %s", what, lines[0])
	}
}

// keepsNothingOfTheEntries looks for the entries' own text in the log and in
// every file under .sdlc.
func keepsNothingOfTheEntries(t *testing.T, root, log, what string) {
	t.Helper()
	for _, leak := range leaks {
		if strings.Contains(log, leak) {
			t.Errorf("%s: the debug log holds %s:\n%s", what, leak, log)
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
		for _, leak := range leaks {
			if bytes.Contains(raw, []byte(leak)) {
				t.Errorf("%s: %s holds %s", what, path, leak)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func saysNothingOfTheEntries(t *testing.T, r stopOutcome, what string) {
	t.Helper()
	for _, leak := range leaks {
		if strings.Contains(r.Reason, leak) || strings.Contains(r.SystemMessage, leak) {
			t.Errorf("%s: the reply holds %s: %+v", what, leak, r)
		}
	}
}

// ---------------------------------------------------------------- AC-1

// US-006 was handed to a person after three stops while its researcher was
// still running in the background: the session had nothing to record yet, and
// every one of its stops was counted.
func TestAC1AStopWhileASubagentIsListedIsLetThroughAndNotCounted(t *testing.T) {
	root := storyUnderWay(t)

	// More stops than the limit, each with another subagent beside other work.
	for i := range 5 {
		list := tasks(shellTask, subagent(fmt.Sprintf("agent-%d", i)))
		r := stopAt(t, root, list, time.Duration(i)*time.Minute)
		waited(t, r, fmt.Sprintf("stop %d with a subagent listed", i+1))
	}
	if c := countNow(t, root); c.Blocks != 0 {
		t.Errorf("stops let through while a subagent ran were counted: %+v", c)
	}
	stillUnderWay(t, root, "after five stops with a subagent listed")

	// The first stop that is counted is the first: the others added nothing.
	sentBack(t, stopAt(t, root, tasks(), 6*time.Minute), 1, "the first stop after the subagent finished")
}

// Each entry carries up to a thousand characters of description and, for a
// shell task, its command line. The contract stores a session id and a
// checkout's path and nothing else, so none of it is logged, written under
// .sdlc, or said back.
func TestAC1NothingFromTheEntriesIsLoggedStoredOrSaid(t *testing.T) {
	root := storyUnderWay(t)
	log := debugLog(t)
	busy := tasks(shellTask, subagent(leakID))
	other := tasks(shellTask)
	unreadable := tasks(subagent(leakID), `"`+leakDescription+`"`)

	replies := []stopOutcome{
		stopAt(t, root, busy, 0),
		stopAt(t, root, other, time.Minute),
		stopAt(t, root, unreadable, 2*time.Minute),
		stopAt(t, root, busy, 31*time.Minute),
		stopAt(t, root, other, 32*time.Minute),
	}
	waited(t, replies[0], "a subagent listed")
	sentBack(t, replies[1], 1, "no subagent listed")
	sentBack(t, replies[2], 2, "a list that will not read")
	sentBack(t, replies[3], 3, "a subagent listed after the wait ran out")
	handedOver(t, root, replies[4], "the fourth stop counted")
	for i, r := range replies {
		saysNothingOfTheEntries(t, r, fmt.Sprintf("reply %d", i+1))
	}
	keepsNothingOfTheEntries(t, root, log.String(), "after five stops")
}

// A running subagent is not the session stopping, so a story whose count has
// already reached the limit is not handed over on the strength of one more
// stop made while the subagent is still at work.
func TestAC1AStoryAtTheLimitIsNotHandedOverWhileASubagentIsListed(t *testing.T) {
	root := storyUnderWay(t)
	for i := 1; i <= 3; i++ {
		sentBack(t, stopAt(t, root, tasks(), time.Duration(i)*time.Second), i, fmt.Sprintf("stop %d", i))
	}

	for i := range 3 {
		waited(t, stopAt(t, root, tasks(subagent("agent-1")), time.Minute+time.Duration(i)*time.Second),
			"a stop at the limit with a subagent listed")
	}
	stillUnderWay(t, root, "at the limit with a subagent listed")
	if c := countOf(t, root); c.Blocks != 3 {
		t.Errorf("the count at the limit is %+v after stops let through, want 3", c)
	}

	handedOver(t, root, stopAt(t, root, tasks(), 2*time.Minute), "the next stop with no subagent")
}

// ---------------------------------------------------------------- AC-2

// Once the subagent has reported, a stop with nothing recorded is what it
// always was, and the limit and the hand-over's words are the ones a person
// already knows.
func TestAC2OnceTheSubagentHasFinishedStopsAreCountedAndTheStoryIsHandedOverAsBefore(t *testing.T) {
	root := storyUnderWay(t)
	log := debugLog(t)
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 0), "the subagent running")
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), time.Minute), "the subagent still running")

	// Finished: the list is there, and no subagent is in it.
	for i, list := range []string{tasks(), tasks(shellTask), `[{"id":"m","type":"monitor","status":"running"}]`} {
		sentBack(t, stopAt(t, root, list, time.Duration(i+2)*time.Minute), i+1, "with the list "+list)
		if c := countOf(t, root); c.Blocks != i+1 {
			t.Errorf("the count is %+v after %d stops", c, i+1)
		}
	}
	stillUnderWay(t, root, "after three stops")
	handedOver(t, root, stopAt(t, root, tasks(), 5*time.Minute), "the fourth stop")

	// The hook could tell every time, so it never says it could not.
	if lines := linesHolding(log.String(), cannotTell); len(lines) != 0 {
		t.Errorf("a list that reads was logged as one that does not:\n%s", strings.Join(lines, "\n"))
	}

	if r := stopAt(t, root, tasks(), 6*time.Minute); r.Decision != "" {
		t.Error("a stop was held with no iteration running")
	}
}

// One line for each stop, so the log of a story that was handed over shows a
// line for every stop that led there, and the hand-over is the one it always
// was. The wait having begun changes none of it.
func TestAC3StopsTheHookCannotTellAboutReachTheLimitAndHandTheStoryOverAsBefore(t *testing.T) {
	root := storyUnderWay(t)
	waited(t, stopAt(t, root, tasks(subagent("agent-1")), 0), "a subagent listed")

	for i, list := range []string{noTaskList, `null`, `"a string"`} {
		log := debugLog(t)
		sentBack(t, stopAt(t, root, list, time.Duration(i+1)*time.Minute), i+1, "with the list "+list)
		oneLineSaysItCannotTell(t, log.String(), "with the list "+list)
	}
	log := debugLog(t)
	handedOver(t, root, stopAt(t, root, `[{"type":"subagent"},"x"]`, 4*time.Minute), "the fourth stop the hook cannot tell about")
	oneLineSaysItCannotTell(t, log.String(), "the stop that handed the story over")
}

// The line names no entry: a list that will not read is the one most likely to
// hold what nobody expected.
func TestAC3TheLineThatSaysTheHookCannotTellCarriesNothingFromTheList(t *testing.T) {
	root := storyUnderWay(t)
	log := debugLog(t)
	list := tasks(shellTask, subagent(leakID), `"`+leakPrompt+`"`)
	sentBack(t, stopAt(t, root, list, 0), 1, "a list with an entry that is not one")
	oneLineSaysItCannotTell(t, log.String(), "a list with an entry that is not one")
	keepsNothingOfTheEntries(t, root, log.String(), "a list with an entry that is not one")
}

// The list is read after every check the guard already made, so a session that
// is not working the story, a stop already sent back and a guard turned off are
// answered as they were: nothing counted, nothing written, nothing logged
// about a list nobody had a reason to read.
func TestAC3TheTaskListIsReadOnlyForAStopTheGuardWouldCount(t *testing.T) {
	for _, c := range []struct {
		name    string
		session string
		active  bool
		getenv  func(string) string
		prepare func(*testing.T, string)
	}{
		{name: "another session", session: "session-b", getenv: noEnv},
		{name: "a stop already sent back", session: working, active: true, getenv: noEnv},
		{name: "enforcement off", session: working, getenv: env(map[string]string{"SDLC_ENFORCE": "0"})},
		{name: "the guard turned off", session: working, getenv: noEnv, prepare: func(t *testing.T, root string) {
			t.Helper()
			write(t, root, ".sdlc/config.json", `{"version":1,"loop":{"max_stop_blocks":0}}`)
		}},
		{name: "no iteration running", session: working, getenv: noEnv, prepare: func(t *testing.T, root string) {
			t.Helper()
			if err := os.Remove(filepath.Join(root, ".sdlc", "state", "active")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		for _, list := range []string{`"a string"`, tasks(subagent("agent-1")), tasks()} {
			t.Run("AC-3 "+c.name+" with the list "+list, func(t *testing.T) {
				root := storyUnderWay(t)
				if c.prepare != nil {
					c.prepare(t, root)
				}
				log := debugLog(t)
				r := guard(t, stopEvent(t, root, c.session, list, c.active), c.getenv, stopClock)
				waited(t, r, c.name)
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(countFile))); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("a stop the guard does not count wrote the count file: %v", err)
				}
				if lines := linesHolding(log.String(), cannotTell); len(lines) != 0 {
					t.Errorf("the list was read for a stop the guard does not count:\n%s", strings.Join(lines, "\n"))
				}
			})
		}
	}

	// What tells them apart from a stop the guard does count: the same event
	// from the session working the story, with nothing turned off.
	t.Run("AC-3 and the session working the story with a list that will not read", func(t *testing.T) {
		root := storyUnderWay(t)
		log := debugLog(t)
		r := guard(t, stopEvent(t, root, working, `"a string"`, false), noEnv, stopClock)
		sentBack(t, r, 1, "the session working the story")
		oneLineSaysItCannotTell(t, log.String(), "the session working the story")
	})
}
