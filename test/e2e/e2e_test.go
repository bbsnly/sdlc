// Package e2e drives the shipped plugin the way Claude Code does: the launcher
// script from plugin/bin, the real binary, a real repository on disk.
//
// Everything else in the test suite checks one piece. This checks that the
// pieces are connected -- which is the failure that unit tests structurally
// cannot see, and the one a user meets first.
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bbsnly/sdlc/internal/testenv"
)

// claudeSession is the Claude Code session the tests start and work their
// stories in. The hook holds that session to a story and no other, so every
// command the tests run and every call they hand the hook comes from it.
const claudeSession = "e2e-session"

// build is the binary, in a directory of the test's own.
func build(t *testing.T) string {
	t.Helper()
	return builtOnce(t, "sdlc", "../../cmd/sdlc", "building sdlc")
}

// built is each program the tests build, by its package: built the first time
// a test asks, and copied for every later one. Each test used to run go
// build itself, about a hundred times a run, which linked the same binary
// each time.
var built sync.Map // package -> *program

type program struct {
	once  sync.Once
	bytes []byte
	err   string
}

// builtOnce is the program in pkg, named name, in a directory of t's own:
// what a test does to the directory, or to the binary, no other test sees.
// failure starts the message when pkg does not build, and every test that
// asks for it fails with that message.
func builtOnce(t *testing.T, name, pkg, failure string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	p, _ := built.LoadOrStore(pkg, &program{})
	prog, _ := p.(*program)
	prog.once.Do(func() {
		cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, pkg)
		if combined, err := cmd.CombinedOutput(); err != nil {
			prog.err = fmt.Sprintf("%s: %v\n%s", failure, err, combined)
			return
		}
		var err error
		if prog.bytes, err = os.ReadFile(out); err != nil {
			prog.err = fmt.Sprintf("%s: %v", failure, err)
		}
	})
	if prog.err != "" {
		t.Fatal(prog.err)
	}
	if _, err := os.Stat(out); err != nil {
		if err := testenv.WriteExecutable(out, prog.bytes); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// project makes a real Git repository with the tool set up in it, story
// worktrees turned off, and commands that stand for a project whose new tests
// fail and whose code passes (projectStandIns).
func project(t *testing.T, binary string) string {
	t.Helper()
	return newProject(t, binary, true)
}

// projectAsInitWrote is project with every command as sdlc init wrote it, for
// a test about those commands themselves.
func projectAsInitWrote(t *testing.T, binary string) string {
	t.Helper()
	return newProject(t, binary, false)
}

// projectStandIns is what a command init wrote for this project is replaced
// with. Since US-134 the freeze runs the new tests with commands.test_files, and
// the implementation gate runs every command the landing does, on every story:
// init's Go commands judge the files a test writes, which are no Go anyone could
// build, test, lint or measure (a test file with no test in it, a main package
// with no main), so they would refuse every walk at the freeze or at Gate 5 for
// a reason no test here is about. Each stand-in keeps what the loop sees: the
// new tests fail, as Gate 3 has them, and the code passes every check at its
// threshold. A test about failing commands sets its own.
var projectStandIns = map[string]string{
	"build": "exit 0", "test": "exit 0", "lint": "exit 0", "fmt_check": "exit 0",
	"coverage": "echo 100", "mutation": "echo 100",
}

// standIn gives root's configuration projectStandIns in place of the commands
// init wrote, and only those, so that the landing and the gate run the set a Go
// project has and no other; and a commands.test_files that fails.
func standIn(t *testing.T, root string) {
	t.Helper()
	for key, command := range projectStandIns {
		if commandOf(t, root, key) != "" {
			setConfig(t, root, "commands", key, command)
		}
	}
	setConfig(t, root, "commands", "test_files", "exit 1")
}

func newProject(t *testing.T, binary string, standIns bool) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	git(t, root, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTool(t, binary, root, "init")
	// Off, because the tests built on this hold `sdlc start` to what the released
	// tool does in one checkout: the story is held where start runs (US-029.2
	// AC-9). storyworktree_test.go has what it does with them on.
	worktreesOff(t, root)
	// Off too (US-109 AC-3): with it on, the analysis gate waits for a staffing, and
	// the tests built on this are about what comes after it. Every enabled agent then
	// takes part, which is what they have always walked through. The sandbox is the
	// project as `sdlc init` wrote it, with the project manager on, and has its staffing.
	projectManagerOff(t, root)
	if standIns {
		standIn(t, root)
	}
	// Committed, as a project is before its first story: `sdlc start` begins new
	// work only from a trunk with nothing uncommitted on it.
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "-m", "sdlc init")
	return root
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func runTool(t *testing.T, binary, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CLAUDE_CODE_SESSION_ID="+claudeSession)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("sdlc %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	noteRun(args...)
	return stdout.String()
}

// tool is runTool for a command that is expected to fail: it returns what the
// command said on both streams, and whether it succeeded.
func tool(t *testing.T, binary, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CLAUDE_CODE_SESSION_ID="+claudeSession)
	var both bytes.Buffer
	cmd.Stdout, cmd.Stderr = &both, &both
	err := cmd.Run()
	if err == nil {
		noteRun(args...)
	}
	return both.String(), err
}

// runToolWithInput pipes a document in, the way an agent's heredoc reaches the
// command it runs.
func runToolWithInput(t *testing.T, binary, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CLAUDE_CODE_SESSION_ID="+claudeSession)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("sdlc %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	noteRun(args...)
	return stdout.String()
}

// launcher runs plugin/bin/sdlc-hook exactly as the hooks.json entry does, for
// a call from the Claude Code session the tests work the story in.
func launcher(t *testing.T, binary, root, payload string) string {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "plugin", "bin", "sdlc-hook"))
	if err != nil {
		t.Fatal(err)
	}
	var call map[string]any
	if err := json.Unmarshal([]byte(payload), &call); err != nil {
		t.Fatal(err)
	}
	call["session_id"] = claudeSession
	raw, err := json.Marshal(call)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), script, "PreToolUse")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "SDLC_BIN="+binary, "CLAUDE_PROJECT_DIR="+root)
	cmd.Stdin = bytes.NewReader(raw)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the launcher failed: %v\n%s", err, stderr.String())
	}
	noteHook()
	return stdout.String()
}

func event(root, tool, agent, path string) string {
	e := map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       tool,
		"cwd":             root,
		"tool_input":      map[string]string{"file_path": path},
	}
	if agent != "" {
		e["agent_type"] = agent
	}
	return mustMarshal(e)
}

// mustMarshal encodes an event the way Claude Code would send it. The events
// here hold only strings and maps of strings, so an error is a mistake in the
// test and not a case to handle.
func mustMarshal(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("the test's event does not encode: " + err.Error())
	}
	return string(raw)
}

type reply struct {
	Continue           bool `json:"continue"`
	HookSpecificOutput struct {
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

func parse(t *testing.T, out string) reply {
	t.Helper()
	var r reply
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("the launcher wrote something that is not JSON: %v\n%q", err, out)
	}
	return r
}

// TestAStoryReachesTheAnalysisGate walks the path a user walks: set the project
// up, start a story, record the gates the shipped skill records.
func TestAStoryReachesTheAnalysisGate(t *testing.T) {
	parallel(t)
	binary := build(t)
	root := project(t, binary)

	var status struct {
		Next *struct {
			Story string `json:"Story"`
		} `json:"next"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	if status.Next == nil || status.Next.Story != "US-001" {
		t.Fatalf("a fresh project did not offer the example story: %+v", status.Next)
	}

	runTool(t, binary, root, "start")
	analysed(t, binary, root)

	var after struct {
		Active string            `json:"active"`
		Gates  map[string]string `json:"gates"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "status", "--json")), &after); err != nil {
		t.Fatal(err)
	}
	if after.Active != "US-001" || after.Gates["dor"] != "pass" || after.Gates["analysis"] != "pass" {
		t.Fatalf("status = %+v", after)
	}

	// The record is a file in the repository, which is what makes it reviewable.
	record := filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json")
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("no gate record on disk: %v", err)
	}
	if !json.Valid(raw) {
		t.Fatalf("the gate record is not valid JSON:\n%s", raw)
	}
	if !strings.Contains(string(raw), "criteria are testable") {
		t.Error("the note did not reach the record")
	}
}

// TestTheShippedHookEnforcesThroughItsOwnLauncher is the connection the unit
// tests cannot see: hooks.json names a script, the script finds the binary, the
// binary applies the policy, and Claude Code gets an answer it understands.
func TestTheShippedHookEnforcesThroughItsOwnLauncher(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here; plugin/bin/sdlc-hook.cmd is its counterpart")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")

	t.Run("the analysis agent may work in its own story", func(t *testing.T) {
		got := parse(t, launcher(t, binary, root,
			event(root, "Write", "sdlc:researcher", ".sdlc/stories/US-001/notes.md")))
		if got.HookSpecificOutput.PermissionDecision == "deny" {
			t.Errorf("refused: %s", got.HookSpecificOutput.PermissionDecisionReason)
		}
	})

	t.Run("the analysis agent may not write code", func(t *testing.T) {
		got := parse(t, launcher(t, binary, root,
			event(root, "Write", "sdlc:researcher", "internal/billing/invoice.go")))
		if got.HookSpecificOutput.PermissionDecision != "deny" {
			t.Fatal("the analysis agent wrote production code")
		}
		reason := got.HookSpecificOutput.PermissionDecisionReason
		if !strings.Contains(reason, "Instead:") {
			t.Errorf("the denial offers no route: %q", reason)
		}
	})

	t.Run("nobody may rewrite the loop's own record", func(t *testing.T) {
		got := parse(t, launcher(t, binary, root,
			event(root, "Edit", "sdlc:researcher", ".sdlc/state/active")))
		if got.HookSpecificOutput.PermissionDecision != "deny" {
			t.Fatal("loop state was writable during an iteration")
		}
	})

	t.Run("a project with no iteration running is untouched", func(t *testing.T) {
		runTool(t, binary, root, "stop")
		got := parse(t, launcher(t, binary, root,
			event(root, "Write", "", "internal/billing/invoice.go")))
		if got.HookSpecificOutput.PermissionDecision == "deny" {
			t.Error("a write was refused with no story being worked on")
		}
	})
}

// A missing binary must not block the session, and must say why.
func TestTheLauncherWithoutABinaryAllowsAndExplains(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "plugin", "bin", "sdlc-hook"))
	if err != nil {
		t.Fatal(err)
	}
	// A story this session started: in any other session a missing binary has
	// nothing to explain, and the launcher says nothing.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".sdlc", "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"config.json": "{}", "state/active": "US-001\n", "state/session": claudeSession + "\n",
	} {
		if err := os.WriteFile(filepath.Join(root, ".sdlc", filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	call, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": claudeSession, "tool_name": "Write",
		"cwd": root, "tool_input": map[string]string{"file_path": "x.go"},
	})
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), script, "PreToolUse")
	cmd.Dir = root
	// An empty PATH and no SDLC_BIN: there is no binary to find.
	cmd.Env = []string{"PATH=" + filepath.Join(root, "nothing-here")}
	cmd.Stdin = bytes.NewReader(call)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("the launcher exited non-zero with no binary: %v\n%s", err, stderr.String())
	}
	if got := parse(t, stdout.String()); !got.Continue {
		t.Error("a missing binary blocked the tool call")
	}
	for _, want := range []string{"not found", "why", "fix"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr is missing %q:\n%s", want, stderr.String())
		}
	}
}

// TestAGateDocumentIsOnlyEverWrittenByTheTool covers the hole a live run found
// and the constraint a second live run found on top of it.
//
// The hole: the main conversation wrote Gate 2's analysis itself and every rule
// allowed it, because the orchestrator may write under .sdlc/ and the analysis
// lives under .sdlc/. Every gate after that would have been reviewing work
// shaped by the reasoning it was supposed to be independent of.
//
// The constraint: Claude Code refuses a subagent's Write when the filename
// reads like a report, so "only the researcher may write ANALYSIS.md" is a rule
// nobody can satisfy. Both are answered by the same thing -- the document goes
// through the tool, from whoever is holding it.
func TestAGateDocumentIsOnlyEverWrittenByTheTool(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")

	analysis := ".sdlc/stories/US-001/ANALYSIS.md"

	for _, agent := range []string{"", "sdlc:researcher"} {
		got := parse(t, launcher(t, binary, root, event(root, "Write", agent, analysis)))
		if got.HookSpecificOutput.PermissionDecision != "deny" {
			t.Errorf("%q wrote the analysis in place", agent)
			continue
		}
		if !strings.Contains(got.HookSpecificOutput.PermissionDecisionReason, "sdlc artifact write") {
			t.Errorf("the denial does not name the sanctioned route: %q",
				got.HookSpecificOutput.PermissionDecisionReason)
		}
	}

	// Taking notes in the story's own directory is still the researcher's to do.
	notes := parse(t, launcher(t, binary, root,
		event(root, "Write", "sdlc:researcher", ".sdlc/stories/US-001/notes.md")))
	if notes.HookSpecificOutput.PermissionDecision == "deny" {
		t.Errorf("the rule reaches past the gate's own documents: %s",
			notes.HookSpecificOutput.PermissionDecisionReason)
	}
}

// The route a denial names has to work, or the denial is a dead end. This runs
// it: the document arrives on standard input, the way an agent's heredoc sends
// it, and lands where the next gate will look for it.
func TestTheRouteTheDenialNamesActuallyStoresTheDocument(t *testing.T) {
	parallel(t)
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")

	const document = "# Analysis\n\nThe greeting is read from the environment."
	out := runToolWithInput(t, binary, root, document, "artifact", "write", "analysis")
	if !strings.Contains(out, "ANALYSIS.md") {
		t.Errorf("the command did not say where it put the document: %q", out)
	}

	stored, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", "ANALYSIS.md"))
	if err != nil {
		t.Fatalf("the document the command reported is not on disk: %v", err)
	}
	if string(stored) != document+"\n" {
		t.Errorf("the document was changed on the way in:\n%q", stored)
	}

	// The gate record is how a later gate knows this happened.
	record, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(record), "analysis stored at") {
		t.Errorf("the record does not mention the document:\n%s", record)
	}
}

func TestStoringADocumentTheLoopDoesNotKnowExplainsWhatItDoesKnow(t *testing.T) {
	parallel(t)
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")

	cmd := exec.CommandContext(t.Context(), binary, "artifact", "write", "postmortem")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader("anything")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatal("an unknown document was stored")
	}
	for _, want := range []string{"postmortem", "analysis", "threats", "SDLC-E0016"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("the refusal is missing %q:\n%s", want, stderr.String())
		}
	}
}

// TestTheFreezeHoldsThroughTheShippedLauncher is the claim on the front page,
// checked the way a user meets it: a real repository, the real binary, and the
// hook script that hooks.json actually names.
func TestTheFreezeHoldsThroughTheShippedLauncher(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")
	analysed(t, binary, root)

	test := filepath.Join(root, "invoice_test.go")
	if err := os.WriteFile(test, []byte("package main\n\n// AC-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Before the freeze the test author writes tests.
	if got := parse(t, launcher(t, binary, root,
		event(root, "Write", "sdlc:sdet", "invoice_test.go"))); got.HookSpecificOutput.PermissionDecision == "deny" {
		t.Fatalf("the test author was refused before the freeze: %s",
			got.HookSpecificOutput.PermissionDecisionReason)
	}

	runToolWithInput(t, binary, root, "# Test plan\n\nAC-1 -> TestRejectsZero\n",
		"artifact", "write", "test_plan")
	runTool(t, binary, root, "freeze")
	runTool(t, binary, root, "gate", "tests_frozen", "pass", "--note", "1 criterion, 1 failing test")

	// After it, neither the implementer nor the conversation edits that file.
	// The SDET may: since US-132 (D-2) a fresh SDET writes the correction of a
	// frozen test, and nothing sticks until sdlc refreeze takes it into the
	// freeze, because the lock still holds the old bytes.
	if got := parse(t, launcher(t, binary, root, event(root, "Edit", "sdlc:sdet", "invoice_test.go"))); got.HookSpecificOutput.PermissionDecision == "deny" {
		t.Errorf("US-132 D-2: the SDET was refused an edit of a frozen test, which it corrects: %s",
			got.HookSpecificOutput.PermissionDecisionReason)
	}
	for _, agent := range []string{"", "sdlc:implementer"} {
		got := parse(t, launcher(t, binary, root, event(root, "Edit", agent, "invoice_test.go")))
		if got.HookSpecificOutput.PermissionDecision != "deny" {
			t.Errorf("%q edited a frozen acceptance test", agent)
			continue
		}
		if !strings.Contains(got.HookSpecificOutput.PermissionDecisionReason, "sdlc unfreeze") {
			t.Errorf("the denial does not name the way out: %q",
				got.HookSpecificOutput.PermissionDecisionReason)
		}
	}
}

// The gate verifies rather than believes. Editing a frozen test behind its back
// is the one move that makes every gate after it meaningless, so the gate has
// to notice on its own.
func TestTheTestGateRefusesAPassOnTestsThatChanged(t *testing.T) {
	parallel(t)
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")
	analysed(t, binary, root)

	test := filepath.Join(root, "invoice_test.go")
	if err := os.WriteFile(test, []byte("package main\n\n// AC-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runToolWithInput(t, binary, root, "# Test plan\n", "artifact", "write", "test_plan")
	runTool(t, binary, root, "freeze")

	if err := os.WriteFile(test, []byte("package main\n\n// quietly different\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), binary, "gate", "tests_frozen", "pass")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatal("the gate passed on tests that are not the ones that were frozen")
	}
	for _, want := range []string{"SDLC-E0025", "invoice_test.go"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("the refusal is missing %q:\n%s", want, stderr.String())
		}
	}
}

// TestAStoryReachesTrunk is the whole claim, driven the way a user meets it:
// the real binary, a real repository, and the shipped launcher standing in
// front of the commit.
func TestAStoryReachesTrunk(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")

	// The commit gate is in front of the commit from the first moment, and it
	// says which gate is missing rather than just refusing.
	early := parse(t, launcher(t, binary, root, shell(root, "", `git commit -m "done"`)))
	if early.HookSpecificOutput.PermissionDecision != "deny" {
		t.Fatal("a commit went through before any gate had passed")
	}
	if !strings.Contains(early.HookSpecificOutput.PermissionDecisionReason, "dor has not passed") {
		t.Errorf("the refusal does not name the missing gate: %q",
			early.HookSpecificOutput.PermissionDecisionReason)
	}

	// And the loop's own record cannot be rewritten through the shell, which is
	// the one way around every other rule in the tool.
	shortcut := parse(t, launcher(t, binary, root,
		shell(root, "sdlc:researcher", "echo pass > .sdlc/stories/US-001/ANALYSIS.md")))
	if shortcut.HookSpecificOutput.PermissionDecision != "deny" {
		t.Fatal("the loop's record was writable through a shell command")
	}

	walk(t, binary, root)

	// Now it goes through.
	late := parse(t, launcher(t, binary, root, shell(root, "", `git commit -m "done"`)))
	if late.HookSpecificOutput.PermissionDecision == "deny" {
		t.Fatalf("the commit gate never opens: %s", late.HookSpecificOutput.PermissionDecisionReason)
	}

	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@example.com", "-c", "user.name=Test",
		"commit", "--quiet", "-m", "US-001")
	runTool(t, binary, root, "gate", "commit", "pass", "--note", "on trunk")

	// The record names the commits the story landed in, so nobody has to type
	// them: here the one commit after where code review left trunk.
	revParse := func(rev string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", "rev-parse", rev)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	data, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		CommitBase string `json:"commit_base"`
		Commit     string `json:"commit"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if start, end := revParse("HEAD^"), revParse("HEAD"); record.CommitBase != start || record.Commit != end {
		t.Errorf("the record names %q..%q, want the story's one commit, %s..%s", record.CommitBase, record.Commit, start, end)
	}
	var logged struct {
		Entries []struct {
			Story  string `json:"story"`
			Commit string `json:"commit"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "log", "--json")), &logged); err != nil {
		t.Fatal(err)
	}
	if len(logged.Entries) != 1 || logged.Entries[0].Story != "US-001" || logged.Entries[0].Commit != revParse("HEAD") {
		t.Errorf("sdlc log lists %+v, want US-001 ending at HEAD", logged.Entries)
	}

	runToolWithInput(t, binary, root, "# Retro\n", "artifact", "write", "retro")
	runTool(t, binary, root, "gate", "retro", "pass", "--note", "no deviations")

	var status struct {
		Gates   map[string]string `json:"gates"`
		Backlog map[string]int    `json:"backlog"`
		Next    *struct {
			Story string `json:"story"`
		} `json:"next"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	for _, gate := range []string{"dor", "analysis", "tests_frozen", "plan", "design_review",
		"implementation", "verification", "verifier_review", "code_review", "commit", "retro"} {
		if status.Gates[gate] != "pass" {
			t.Errorf("%s = %q at the end of the loop", gate, status.Gates[gate])
		}
	}

	// The gates are not the whole of it, and this is the assertion that was
	// missing: a story that passed every gate and stayed in the backlog is one
	// the next `sdlc start` picks up again, so the loop works it twice.
	if status.Backlog["done"] != 1 || status.Backlog["in_progress"] != 0 {
		t.Errorf("backlog = %v after every gate passed", status.Backlog)
	}
	if status.Next != nil {
		t.Errorf("`sdlc start` would pick %s up again", status.Next.Story)
	}
}

// analysed takes a fresh story through the two gates that come before the
// freeze, so that a test about Gate 3 starts from a story that got there.
func analysed(t *testing.T, binary, root string) {
	t.Helper()
	runTool(t, binary, root, "gate", "dor", "pass", "--note", "criteria are testable")
	runToolWithInput(t, binary, root, "# Analysis\n", "artifact", "write", "analysis")
	runToolWithInput(t, binary, root, "# Threats\n", "artifact", "write", "threats")
	runTool(t, binary, root, "gate", "analysis", "pass", "--security-sensitive=false")
}

// walk takes the story from the start up to, but not including, the commit.
func walk(t *testing.T, binary, root string) {
	t.Helper()
	analysed(t, binary, root)

	if err := os.WriteFile(filepath.Join(root, "invoice_test.go"),
		[]byte("package main\n\n// AC-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runToolWithInput(t, binary, root, "# Test plan\n", "artifact", "write", "test_plan")
	runTool(t, binary, root, "freeze")
	runTool(t, binary, root, "gate", "tests_frozen", "pass", "--note", "1 criterion, 1 failing test")

	runToolWithInput(t, binary, root, "# Plan\n", "artifact", "write", "plan")
	runTool(t, binary, root, "gate", "plan", "pass", "--note", "one step")

	review(t, binary, root, "design_review", "architect", "red-team", "security", "perf", "human-advocate")
	runTool(t, binary, root, "gate", "design_review", "pass", "--note", "architect approved")

	runTool(t, binary, root, "gate", "implementation", "pass", "--note", "frozen tests green")

	runToolWithInput(t, binary, root, "# Verification\n", "artifact", "write", "verification")
	runTool(t, binary, root, "gate", "verification", "pass", "--note", "all commands green")
	review(t, binary, root, "verifier_review", "verifier")
	runTool(t, binary, root, "gate", "verifier_review", "pass", "--note", "no gaming found")

	review(t, binary, root, "code_review", "code-reviewer", "security", "perf", "human-advocate")
	runTool(t, binary, root, "gate", "code_review", "pass", "--note", "reviewer approved")
}

func review(t *testing.T, binary, root, gate string, roles ...string) {
	t.Helper()
	for _, role := range roles {
		runToolWithInput(t, binary, root, "# "+role+"\n", "review", "add", gate, role, "approve")
	}
}

func shell(root, agent, cmd string) string {
	e := map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"cwd":             root,
		"tool_input":      map[string]string{"command": cmd},
	}
	if agent != "" {
		e["agent_type"] = agent
	}
	return mustMarshal(e)
}

// An unattended run is the loop's second promise, after the gates themselves:
// start a session, work a story, stop, and let the next session take the next
// one, with nobody in between. Every other test here works one story, and one
// story is exactly how far the loop got -- the freeze from the first story was
// never lifted, so the second stopped at Gate 3 and asked for an override.
//
// This runs two stories back to back through the real binary and the real
// launcher, touching nothing by hand between them, and then asks the loop what
// is left. Anything that needs a person to intervene fails it.
func TestTwoStoriesRunBackToBackWithNobodyInBetween(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	addSecondStory(t, root)

	for _, want := range []string{"US-001", "US-002"} {
		started := runTool(t, binary, root, "start")
		if !strings.Contains(started, want) {
			t.Fatalf("expected %s to be picked up next, got: %s", want, started)
		}
		story(t, binary, root, want)
		runTool(t, binary, root, "stop")
	}

	var status struct {
		Active  *string        `json:"active"`
		Backlog map[string]int `json:"backlog"`
		Next    *struct {
			Story string `json:"story"`
		} `json:"next"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	if status.Backlog["done"] != 2 {
		t.Errorf("backlog = %v after two stories went through", status.Backlog)
	}
	if status.Next != nil {
		t.Errorf("`sdlc start` would pick %s up again", status.Next.Story)
	}

	// With the backlog empty the loop has to stop, and say why rather than
	// starting something. An unattended runner reads this to know it is done.
	out, err := tool(t, binary, root, "start")
	if err == nil {
		t.Fatalf("`sdlc start` invented work from an empty backlog: %s", out)
	}
	if !strings.Contains(out, "SDLC-E0010") {
		t.Errorf("the refusal is not the documented one: %s", out)
	}
}

// story is one whole iteration, from the gate after `start` to the retro.
func story(t *testing.T, binary, root, id string) {
	t.Helper()
	analysed(t, binary, root)

	// A test file per story, so the second story's freeze covers a tree that
	// has genuinely changed since the first one's.
	name := strings.ToLower(strings.ReplaceAll(id, "-", "_")) + "_test.go"
	if err := os.WriteFile(filepath.Join(root, name),
		[]byte("package main\n\n// AC-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runToolWithInput(t, binary, root, "# Test plan\n", "artifact", "write", "test_plan")
	runTool(t, binary, root, "freeze")
	runTool(t, binary, root, "gate", "tests_frozen", "pass", "--note", "1 criterion, 1 failing test")

	runToolWithInput(t, binary, root, "# Plan\n", "artifact", "write", "plan")
	runTool(t, binary, root, "gate", "plan", "pass", "--note", "one step")
	review(t, binary, root, "design_review", "architect", "red-team", "security", "perf", "human-advocate")
	runTool(t, binary, root, "gate", "design_review", "pass", "--note", "architect approved")

	runTool(t, binary, root, "gate", "implementation", "pass", "--note", "frozen tests green")

	runToolWithInput(t, binary, root, "# Verification\n", "artifact", "write", "verification")
	runTool(t, binary, root, "gate", "verification", "pass", "--note", "all commands green")
	review(t, binary, root, "verifier_review", "verifier")
	runTool(t, binary, root, "gate", "verifier_review", "pass", "--note", "no gaming found")

	review(t, binary, root, "code_review", "code-reviewer", "security", "perf", "human-advocate")
	runTool(t, binary, root, "gate", "code_review", "pass", "--note", "reviewer approved")

	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@example.com", "-c", "user.name=Test",
		"commit", "--quiet", "-m", id)
	runTool(t, binary, root, "gate", "commit", "pass", "--note", "on trunk")

	runToolWithInput(t, binary, root, "# Retro\n", "artifact", "write", "retro")
	runTool(t, binary, root, "gate", "retro", "pass", "--note", "no deviations")
}

func addSecondStory(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "user_stories.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var backlog struct {
		Schema  string           `json:"_schema"`
		Stories []map[string]any `json:"stories"`
	}
	if err := json.Unmarshal(raw, &backlog); err != nil {
		t.Fatal(err)
	}
	next := maps.Clone(backlog.Stories[0])
	next["id"] = "US-002"
	next["title"] = "The story after the first one"
	next["priority"] = 2
	backlog.Stories = append(backlog.Stories, next)

	out, err := json.MarshalIndent(backlog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The runbook tells the session to delegate the reviewers "in parallel", and
// every one of them records its verdict with `sdlc review add`. Each of those
// is a separate process that reads the gate record, adds to it and writes it
// back, and nothing used to stop them doing that at the same time.
//
// The result was not a crash or a corrupt file. Five reviewers approving at
// once left one review in the record; the other four printed
// "approve (round 1)", wrote their review file, exited 0, and were gone.
// `sdlc review list` then said "not reviewed" for four agents that had each
// reported, the gate refused, and the session ran the whole panel again.
func TestReviewersRecordingAtTheSameTimeAllLand(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")
	analysed(t, binary, root)

	roles := []string{"architect", "red-team", "security", "perf", "human-advocate"}
	var wg sync.WaitGroup
	errs := make(chan error, len(roles))
	for _, role := range roles {
		wg.Go(func() {
			cmd := exec.CommandContext(t.Context(), binary,
				"review", "add", "design_review", role, "approve")
			cmd.Dir = root
			cmd.Stdin = strings.NewReader("# " + role + "\n")
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- fmt.Errorf("%s: %w\n%s", role, err, out)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("a reviewer could not record its verdict: %v", err)
	}

	// What the record kept is the only thing that counts. A command that said
	// it recorded a review and did not is worse than one that failed.
	listed := runTool(t, binary, root, "review", "list", "--gate", "design_review")
	for _, role := range roles {
		line := lineFor(t, listed, role)
		if strings.Contains(line, "not reviewed") {
			t.Errorf("%s reported an approval that was discarded:\n%s", role, listed)
		}
	}
}

// ------------------------------------------------- which commits are a story's

// gitOut runs git in the project and returns what it printed.
func gitOut(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func headOf(t *testing.T, root string) string {
	t.Helper()
	return gitOut(t, root, "rev-parse", "HEAD")
}

// revList is what a recorded range holds, newest first. It is the meaning of
// the pair rather than the pair itself: git leaves the base out and takes the
// end in, so a range naming one commit lists one.
func revList(t *testing.T, root, base, end string) []string {
	t.Helper()
	if base == "" || end == "" {
		return nil
	}
	return strings.Fields(gitOut(t, root, "rev-list", base+".."+end))
}

// recordedRange is the range on the story's gate record.
func recordedRange(t *testing.T, root, id string) (string, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".sdlc", "stories", id, "gate-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		CommitBase string `json:"commit_base"`
		Commit     string `json:"commit"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	return record.CommitBase, record.Commit
}

// loggedRange is where `sdlc log` puts a story, and where it says it got it.
func loggedRange(t *testing.T, binary, root, id string) (base, commit, source string) {
	t.Helper()
	var logged struct {
		Entries []struct {
			Story       string `json:"story"`
			CommitBase  string `json:"commit_base"`
			Commit      string `json:"commit"`
			RangeSource string `json:"range_source"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(runTool(t, binary, root, "log", "--all", "--json")), &logged); err != nil {
		t.Fatal(err)
	}
	for _, e := range logged.Entries {
		if e.Story == id {
			return e.CommitBase, e.Commit, e.RangeSource
		}
	}
	t.Fatalf("sdlc log does not list %s at all: %+v", id, logged.Entries)
	return "", "", ""
}

// allowed asks the hook about a command the session is about to run, the way
// Claude Code asks it. A commit the hook allowed is a commit it watched the
// session make; one it was never asked about is nobody's business but the
// person who made it.
func allowed(t *testing.T, binary, root, command string) {
	t.Helper()
	r := parse(t, launcher(t, binary, root, shell(root, "", command)))
	if r.HookSpecificOutput.PermissionDecision == "deny" {
		t.Fatalf("the hook refused %q: %s", command, r.HookSpecificOutput.PermissionDecisionReason)
	}
}

func commitAs(t *testing.T, root string, args ...string) string {
	t.Helper()
	git(t, root, append([]string{"-c", "user.email=t@example.com", "-c", "user.name=Test"}, args...)...)
	return headOf(t, root)
}

// ourCommit is one of the session's own: the hook is asked first, and the
// commit follows.
func ourCommit(t *testing.T, binary, root, message string) string {
	t.Helper()
	allowed(t, binary, root, `git commit -m "`+message+`"`)
	git(t, root, "add", "-A")
	return commitAs(t, root, "commit", "--quiet", "-m", message)
}

// theirCommit is a commit the hook never saw, made the way a person makes one:
// in their own terminal, with nothing asked. It touches only .sdlc/, which the
// review subject leaves out, so it moves HEAD without making anybody's approval
// stale -- the shape of the `chore(sdlc)` commit US-004's record took for the
// story's own.
func theirCommit(t *testing.T, root, name, message string) string {
	t.Helper()
	rel := ".sdlc/" + name
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(message+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "--", rel)
	return commitAs(t, root, "commit", "--quiet", "-m", message)
}

// US-004 finished with a range of three commits for a story whose work was one:
// the gate wrote down HEAD, and HEAD had moved on to a person's `.gitignore`
// commit and a later `chore(sdlc)`. A commit is the story's when the hook
// watched the session make it, so this drives both halves the way Claude Code
// does -- the shipped launcher in front of the session's commits, and nothing
// at all in front of a person's.
func TestAC1TheRangeHoldsOnlyTheCommitsTheSessionMade(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")
	walk(t, binary, root)

	// A person commits before the session does, and again after it: the two
	// commits US-004's record swept up.
	theirs := theirCommit(t, root, "from-the-terminal.md", "chore(sdlc): a person's own commit")
	ours := ourCommit(t, binary, root, "US-001")
	theirCommit(t, root, "and-again.md", "chore(sdlc): raise the coverage floor")
	runTool(t, binary, root, "gate", "commit", "pass", "--note", "on trunk")

	t.Run("AC-1 a person's commits in the window are not the story's", func(t *testing.T) {
		start, end := recordedRange(t, root, "US-001")
		if start != theirs || end != ours {
			t.Fatalf("the record names %q..%q, want %s..%s", start, end, theirs, ours)
		}
		if held := revList(t, root, start, end); len(held) != 1 || held[0] != ours {
			t.Errorf("the range holds %v, want the session's one commit %s", held, ours)
		}
	})

	t.Run("AC-2 sdlc log prints a range naming that one commit and no other", func(t *testing.T) {
		base, commit, source := loggedRange(t, binary, root, "US-001")
		// From the record: reading the story's id back out of the commit
		// messages would land on the same commit here and be a guess.
		if held := revList(t, root, base, commit); len(held) != 1 || held[0] != ours || source != "record" {
			t.Errorf("sdlc log places US-001 at %q..%q (from %s), which holds %v, want just %s from the record",
				base, commit, source, held, ours)
		}
		if out := runTool(t, binary, root, "log", "--all"); !strings.Contains(out, theirs[:12]+".."+ours[:12]) {
			t.Errorf("sdlc log does not print the story's own range:\n%s", out)
		}
	})

	// Now somebody else's commit lands between two of the session's, and no
	// commit_base..commit can hold the session's without holding theirs too.
	// An honest gap beats a plausible lie, so the record names none -- and says
	// it decided that, rather than leaving `sdlc log` to read the story's id out
	// of the commit messages, which is the guess this record has ruled out.
	//
	// The gate still passes: recording nothing is an outcome, not a refusal,
	// and the note names a commit the record now does not, which is AC-4 with
	// only one of its two sides present and so nothing to disagree with.
	t.Run("AC-3 commits interleaved with somebody else's are recorded as no range", func(t *testing.T) {
		theirCommit(t, root, "once-more.md", "chore(sdlc): and one more of a person's")
		ourCommit(t, binary, root, "US-001: the last of it")
		passed := runTool(t, binary, root, "gate", "commit", "pass", "--note", "the work is in "+ours)

		if strings.Contains(passed, "landed in") {
			t.Errorf("the gate claimed a range it cannot have:\n%s", passed)
		}
		if _, end := recordedRange(t, root, "US-001"); end != "" {
			t.Errorf("the record names %s as the story's last commit, want no range at all", end)
		}
		if base, commit, source := loggedRange(t, binary, root, "US-001"); source != "unknown" || commit != "" {
			t.Errorf("sdlc log places US-001 at %q..%q from %q, want it reported as unknown",
				base, commit, source)
		}
		if out := runTool(t, binary, root, "log", "--all"); !strings.Contains(out, "range      unknown") {
			t.Errorf("sdlc log does not say the range is unknown:\n%s", out)
		}
	})
}

// `git commit` is not the only way onto the branch, and the recorder has to
// call a commit what the classifier calls one. makesCommits
// (internal/shellpolicy/commands.go:513-566) covers commit, commit-tree, merge,
// cherry-pick, revert, am and rebase, and the hook refuses every one of them
// before the gates have passed. A recorder that reads only `git commit` would
// write down none of the others, so the story's own work would fall out of its
// range after the gates opened -- with nobody told, because the commit went
// through as it should have.
//
// Its own project, because the session's commits have to run next to each
// other: commit_base..commit names a contiguous stretch of history, so a story
// whose commits somebody else's sit between cannot be named by one at all, and
// the answer there is no range -- which the AC-3 subtest above covers. Here the
// person's commit is at the front of the window, where a range can start after
// it.
func TestAC1TheRangeHoldsACommitLandedBySomeSpellingOtherThanGitCommit(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX launcher does not run here")
	}
	binary := build(t)
	root := project(t, binary)
	runTool(t, binary, root, "start")
	walk(t, binary, root)

	theirs := theirCommit(t, root, "from-the-terminal.md", "chore(sdlc): a person's own commit")
	first := ourCommit(t, binary, root, "US-001")
	// The second lands by reverting the person's, which is a commit the hook
	// would have refused before the gates and has to write down after them.
	allowed(t, binary, root, "git revert --no-edit "+theirs)
	second := commitAs(t, root, "revert", "--no-edit", theirs)
	runTool(t, binary, root, "gate", "commit", "pass", "--note", "on trunk")

	start, end := recordedRange(t, root, "US-001")
	held, want := revList(t, root, start, end), []string{second, first}
	if !slices.Equal(held, want) {
		t.Errorf("the range %q..%q holds %v, want the session's two commits %v and not %s, a person's",
			start, end, held, want, theirs)
	}
}

// lineFor picks one reviewer's row out of `sdlc review list`.
func lineFor(t *testing.T, listing, role string) string {
	t.Helper()
	for line := range strings.SplitSeq(listing, "\n") {
		if strings.Contains(line, " "+role+" ") {
			return line
		}
	}
	t.Fatalf("%s is not in the listing at all:\n%s", role, listing)
	return ""
}
