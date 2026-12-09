// US-127 AC-10 end to end, the built binary through the shipped launcher in
// real repositories: two `sdlc sandbox` calls for one agent give the same
// directory reset to the state asked, at the base and now (AC-1, AC-2); a
// subagent's `git init` and `git clone` are refused and the main
// conversation's are not (AC-5); a landing and a release take away every
// sandbox of the story, and the landing its worktree (AC-3); and, with a
// global git configuration of the test's own that turns core.fsmonitor on, no
// fsmonitor daemon is left after a start, a sandbox used with git, the gates
// with a freeze among them, and a stop that lands (AC-3, AC-4).
//
// "Sandbox" here is the agent's sandbox `sdlc sandbox` makes, not the
// throwaway project of sandbox_test.go. Helpers carry an ab prefix, for an
// agent's box.

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// abSandbox runs `sdlc sandbox` in dir from c's session, which has to work
// and print one absolute path and a newline.
func abSandbox(t *testing.T, c checkout, args ...string) string {
	t.Helper()
	out := c.run(t, append([]string{"sandbox"}, args...)...)
	path := strings.TrimSuffix(out, "\n")
	if path == "" || strings.Contains(path, "\n") || !filepath.IsAbs(path) {
		t.Fatalf("sdlc sandbox %s printed %q, want one absolute path and a newline", strings.Join(args, " "), out)
	}
	return path
}

// abBoxes is the directory every sandbox of story id is under (D-2).
func abBoxes(t *testing.T, main checkout, id string) string {
	t.Helper()
	common := gitOut(t, main.dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if resolved, err := filepath.EvalSymlinks(common); err == nil {
		common = resolved
	}
	return filepath.Join(common, "sdlc", "sandboxes", id)
}

// abNone holds story id to having no sandbox left.
func abNone(t *testing.T, what string, main checkout, id string) {
	t.Helper()
	entries, err := os.ReadDir(abBoxes(t, main, id))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		t.Errorf("%s: %s still holds %d sandboxes", what, abBoxes(t, main, id), len(entries))
	}
}

func TestUS127AC10TwoSandboxCallsForOneAgentReturnTheSameDirectoryResetToTheAskedState(t *testing.T) {
	parallel(t)
	binary := build(t)
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1})
	w := startIn(t, main, main.as(sessionFirst))
	writeFile(t, filepath.Join(w.dir, "draft.txt"), "not committed\n")

	first := abSandbox(t, w.checkout, "--agent", "sdet")
	if got := readFile(t, filepath.Join(first, "draft.txt")); got != "not committed\n" {
		t.Errorf("AC-1 --at now holds draft.txt as %q, want the worktree's", got)
	}
	writeFile(t, filepath.Join(first, "left.txt"), "the agent's\n")
	second := abSandbox(t, w.checkout, "--agent", "sdet", "--at", "base")
	if !samePath(first, second) {
		t.Fatalf("AC-1 the second call gave %s, want %s", second, first)
	}
	for _, rel := range []string{"draft.txt", "left.txt"} {
		if exists(filepath.Join(second, rel)) {
			t.Errorf("AC-1 --at base still holds %s", rel)
		}
	}
	third := abSandbox(t, w.checkout, "--agent", "sdlc:sdet", "--at", "now")
	if !samePath(first, third) || readFile(t, filepath.Join(third, "draft.txt")) != "not committed\n" {
		t.Errorf("AC-1 --at now again gave %s holding draft.txt as %q", third, readFile(t, filepath.Join(third, "draft.txt")))
	}
	var status struct {
		Sandboxes []struct {
			Agent string `json:"agent"`
			Path  string `json:"path"`
		} `json:"sandboxes"`
	}
	if err := json.Unmarshal([]byte(w.run(t, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Sandboxes) != 1 || status.Sandboxes[0].Agent != "sdet" || !samePath(status.Sandboxes[0].Path, first) {
		t.Errorf("AC-2 status --json lists %+v, want the sdet sandbox at %s alone", status.Sandboxes, first)
	}
}

// abAsk puts a Bash call of the session holding the story to the hook through
// the launcher, as a subagent where id is given, and returns its reply.
func abAsk(t *testing.T, binary, dir, agentType, id, command string) reply {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": sessionFirst, "cwd": dir,
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	if agentType != "" {
		payload["agent_type"] = agentType
	}
	if id != "" {
		payload["agent_id"] = id
	}
	return parse(t, launch(t, binary, dir, "PreToolUse", payload))
}

func TestUS127AC10ASubagentsGitInitAndCloneAreRefusedAndTheMainConversationsAreNot(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1})
	w := startIn(t, main, main.as(sessionFirst))
	sandbox := abSandbox(t, w.checkout, "--agent", "verifier")
	for _, command := range []string{"git init proto", "git clone " + main.dir + " proto", "cd " + sandbox + " && git init nested"} {
		r := abAsk(t, binary, w.dir, "sdlc:verifier", "a1b2c3d4e5f6", command)
		reason := r.HookSpecificOutput.PermissionDecisionReason
		if !denied(r) || !strings.Contains(reason, "SDLC-E0101") || !strings.Contains(reason, "sdlc sandbox --agent verifier") {
			t.Errorf("AC-5 a subagent's %q was answered %q %q, want SDLC-E0101 and `sdlc sandbox --agent verifier`",
				command, r.HookSpecificOutput.PermissionDecision, reason)
		}
	}
	for _, command := range []string{"git init proto", "git clone " + main.dir + " proto"} {
		if r := abAsk(t, binary, w.dir, "", "", command); denied(r) {
			t.Errorf("AC-5 the main conversation was refused %q: %s", command, r.HookSpecificOutput.PermissionDecisionReason)
		}
	}
	if r := abAsk(t, binary, w.dir, "sdlc:verifier", "a1b2c3d4e5f6", "cd "+sandbox+" && git status"); denied(r) {
		t.Errorf("AC-5 a subagent's git status in its sandbox was refused: %s", r.HookSpecificOutput.PermissionDecisionReason)
	}
}

func TestUS127AC10ALandingRemovesEverySandboxAndTheWorktreeOfTheStory(t *testing.T) {
	parallel(t)
	skipWithoutTheLauncher(t)
	binary := build(t)
	main := landRepository(t, binary)
	s := landFinished(t, binary, main)
	landBookkeeping(t, s, true)
	abSandbox(t, s.here(), "--agent", "sdet")
	abSandbox(t, s.here(), "--agent", "verifier", "--at", "base")
	s.run("", "stop")
	abNone(t, "AC-3 after the landing", main, "US-001")
	if exists(s.tree) {
		t.Errorf("AC-3 the landed story's worktree %s is still there", s.tree)
	}
}

func TestUS127AC10AReleaseRemovesEverySandboxOfTheStory(t *testing.T) {
	parallel(t)
	binary := build(t)
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1}, spec{id: "US-002", priority: 2})
	w := startIn(t, main, main.as(sessionFirst))
	abSandbox(t, w.checkout, "--agent", "sdet")
	abSandbox(t, w.checkout, "--agent", "red-team", "--at", "base")
	w.as("").run(t, "stop")
	main.as("").run(t, "release", "US-001", "--reason", "taken up elsewhere")
	abNone(t, "AC-3 after sdlc release", main, "US-001")
}

// ---------------------------------------------------------------- AC-4

// abWatched reports whether a fsmonitor daemon watches dir.
func abWatched(t *testing.T, dir string) bool {
	t.Helper()
	if !exists(dir) {
		return false
	}
	cmd := exec.CommandContext(t.Context(), "git", "-c", "core.fsmonitor=", "fsmonitor--daemon", "status")
	cmd.Dir = dir
	return cmd.Run() == nil
}

// abStopOnCleanup stops any daemon watching each directory before the test's
// directories go, whether the test passed or not.
func abStopOnCleanup(t *testing.T, dirs ...*string) {
	t.Helper()
	t.Cleanup(func() {
		for _, dir := range dirs {
			if *dir == "" || !exists(*dir) {
				continue
			}
			stop := exec.CommandContext(context.Background(), "git", "-c", "core.fsmonitor=", "fsmonitor--daemon", "stop")
			stop.Dir = *dir
			_ = stop.Run()
		}
	})
}

// abQuiet is git the test runs itself, with fsmonitor off for the call.
func abQuiet(t *testing.T, dir string, args ...string) {
	t.Helper()
	git(t, dir, append([]string{"-c", "core.fsmonitor=", "-c", "user.email=t@example.com", "-c", "user.name=Test"}, args...)...)
}

// abNoDaemon holds each directory to having no fsmonitor daemon.
func abNoDaemon(t *testing.T, after string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if abWatched(t, dir) {
			t.Errorf("AC-4 after %s a git fsmonitor--daemon watches %s", after, dir)
		}
	}
}

// abNext is the gate the story held in c works towards, or "" once no
// iteration runs there.
func abNext(t *testing.T, c checkout) string {
	t.Helper()
	var status struct {
		Active   string `json:"active"`
		NextGate string `json:"next_gate"`
	}
	if err := json.Unmarshal([]byte(c.run(t, "status", "--json")), &status); err != nil {
		t.Fatal(err)
	}
	if status.Active == "" {
		return ""
	}
	return status.NextGate
}

// abWork does at one gate what treeSession.workGate does, without asking the
// hook first: the launcher is a POSIX script, and this row runs on Windows
// too. Every sdlc command is the built binary's, and the test's own git runs
// with fsmonitor off, so a daemon found afterwards is one sdlc started.
func abWork(t *testing.T, c checkout, gate model.Gate) {
	t.Helper()
	switch gate {
	case model.GateDoR, model.GateDesignReview, model.GateVerifierReview, model.GateCodeReview:
		// Reviews only, added below.
	case model.GateAnalysis:
		c.runWith(t, "# Analysis\n\nAC-1 is testable.\n", "artifact", "write", "analysis")
		c.runWith(t, "# Threats\n\nNothing crosses a trust boundary.\n", "artifact", "write", "threats")
	case model.GateTestsFrozen:
		writeFile(t, filepath.Join(c.dir, "invoice_test.go"), "package main\n\n// AC-1\n")
		c.runWith(t, "# Test plan\n\nAC-1 -> TestRejectsZero\n", "artifact", "write", "test_plan")
		c.run(t, "freeze")
	case model.GatePlan:
		c.runWith(t, "# Plan\n\nOne step.\n", "artifact", "write", "plan")
	case model.GateImplementation:
		writeFile(t, filepath.Join(c.dir, "invoice.go"), "package main\n\nfunc Invoice() {}\n")
	case model.GateVerification:
		c.runWith(t, "# Verification\n\nEvery command green.\n", "artifact", "write", "verification")
	case model.GateCommit:
		abQuiet(t, c.dir, "add", "-A")
		abQuiet(t, c.dir, "commit", "--quiet", "-m", "US-001")
	case model.GateRetro:
		c.runWith(t, "# Retro\n\nNo deviations.\n", "artifact", "write", "retro")
	}
	for _, r := range fixtureReviewers(gate) {
		if !r.WhenDoRAdvocate {
			c.runWith(t, "# "+r.Role+"\n", "review", "add", string(gate), r.Role, "approve")
		}
	}
	c.run(t, "gate", string(gate), "pass", "--note", "worked by the session")
}

// abDaemonsStart shows that this git, with the global configuration the row
// set, starts a daemon for a plain git status, and skips the row where it
// does not: no daemon after sdlc's git would show nothing on such a git.
func abDaemonsStart(t *testing.T) {
	t.Helper()
	probe := tempDir(t)
	abQuiet(t, probe, "init", "--quiet")
	abStopOnCleanup(t, &probe)
	cmd := exec.CommandContext(t.Context(), "git", "status", "--porcelain")
	cmd.Dir = probe
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if !abWatched(t, probe) {
		t.Skip("this git starts no fsmonitor daemon even with core.fsmonitor=true, so AC-4 cannot be shown here")
	}
}

// Not parallel: the global configuration is the process's environment. It
// runs on Windows as on macOS: nothing here goes through the POSIX launcher.
func TestUS127AC10NoFsmonitorDaemonIsLeftWhereTheGlobalConfigurationTurnsItOn(t *testing.T) {
	switch runtime.GOOS {
	case "darwin", "windows":
	default:
		t.Skipf("git has a built-in fsmonitor daemon on macOS and Windows only, not on %s", runtime.GOOS)
	}
	binary := build(t)
	main := landRepository(t, binary)
	var tree, sandbox string
	abStopOnCleanup(t, &main.dir, &tree, &sandbox)

	global := filepath.Join(tempDir(t), "gitconfig")
	writeFile(t, global, "[core]\n\tfsmonitor = true\n[maintenance]\n\tauto = false\n[gc]\n\tauto = 0\n"+
		"[user]\n\tname = Test\n\temail = t@example.com\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	abDaemonsStart(t)
	before := readFile(t, global)
	mainConfig := readFile(t, filepath.Join(main.dir, ".git", "config"))

	w := startIn(t, main, main.as(sessionFirst))
	tree = w.dir
	abNoDaemon(t, "sdlc start", main.dir, tree)

	sandbox = abSandbox(t, w.checkout, "--agent", "sdet")
	// What an agent runs in its sandbox, as it would run it: plain git.
	writeFile(t, filepath.Join(sandbox, "proto.txt"), "a prototype\n")
	for _, args := range [][]string{{"status", "--porcelain"}, {"add", "-A"}, {"commit", "--quiet", "-m", "prototype"}, {"diff", "HEAD~1"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = sandbox
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in the sandbox: %v\n%s", args, err, out)
		}
	}
	abNoDaemon(t, "git used in the sandbox", main.dir, tree, sandbox)

	for gate := abNext(t, w.checkout); gate != ""; gate = abNext(t, w.checkout) {
		abWork(t, w.checkout, model.Gate(gate))
		if model.Gate(gate) == model.GateTestsFrozen {
			abNoDaemon(t, "the freeze", main.dir, tree, sandbox)
		}
	}
	abNoDaemon(t, "the gates", main.dir, tree, sandbox)

	writeFile(t, filepath.Join(tree, "CODEMAP.md"), "# CODEMAP\n\ninvoice.go keeps invoices.\n")
	abQuiet(t, tree, "add", "--", "CODEMAP.md")
	abQuiet(t, tree, "commit", "--quiet", "-m", "docs: map US-001")
	w.run(t, "stop")
	abNoDaemon(t, "the stop that landed", main.dir)
	for _, dir := range []string{tree, sandbox} {
		if exists(dir) {
			t.Errorf("AC-3 %s is still there after the landing", dir)
		}
	}
	if readFile(t, global) != before {
		t.Error("AC-4 the global git configuration was changed")
	}
	if got := readFile(t, filepath.Join(main.dir, ".git", "config")); strings.Contains(got, "fsmonitor") && !strings.Contains(mainConfig, "fsmonitor") {
		t.Errorf("AC-4 the main repository's configuration was given an fsmonitor setting:\n%s", got)
	}
}
