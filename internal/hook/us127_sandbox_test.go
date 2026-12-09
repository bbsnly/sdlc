package hook

// US-127 AC-1 and AC-6: an agent works in its sandbox, so the hook lets a
// subagent of the session holding a story write, commit and use the file tools
// in that story's sandbox, and in no other story's. A sandbox lives inside the
// main checkout's .git, at <common>/sdlc/sandboxes/<ID>/<agent> (D-2), where
// the hook refuses every write at the base: every shell word there reads as
// another checkout's .git, and a file-tool path there as outside the
// repository. D-12 and D-13 decide the exemption, and PLAN.md step 12 makes
// it. Without it an agent in a real session could write nothing in its
// sandbox, though every other row passed.
//
// The exemption is a hole in what guards the main checkout's .git, so the
// rows also try to leave the own sandbox through it (THREATS T-1, T-2): by
// `..`, and by a link in the sandbox, which the agent can make there itself.
// An exemption that matched the path's spelling, not where it lands, would let
// a subagent write <common>/hooks, which runs at the next commit, outside the
// freeze.
//
// Each sandbox is made here as `sdlc sandbox` makes it, a shared clone of the
// repository with fsmonitor off, so that the hook finds on disk what it would
// find in a real session. The host has no subagent reader: whether a write is
// allowed does not turn on it.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The rules that refuse a write or a commit outside the own sandbox at the
// base. Step 12 changes none of them, so a refusal by any other rule is not
// the one these rows are about.
const (
	us127ByTheShell  = "protected-path-through-the-tool"
	us127ByTheCommit = "commit-in-another-checkout"
	us127ByTheTool   = "write-outside-repository"
)

// us127SandboxOf makes the sdet's sandbox of story id in layout l, and returns it.
func us127SandboxOf(t *testing.T, l swLayout, id string) string {
	t.Helper()
	common := filepath.Join(l.main, ".git")
	place := filepath.Join(common, "sdlc", "sandboxes", id, "sdet")
	wtGit(t, l.main, "-c", "core.fsmonitor=false", "clone", "--quiet", "--shared", common, place)
	wtGit(t, place, "config", "core.fsmonitor", "false")
	wtGit(t, place, "remote", "remove", "origin")
	return place
}

// us127Tool is one tool call of a subagent of the session holding A-1, made
// from its worktree, and the hook's decision and reason.
func us127Tool(t *testing.T, l swLayout, tool string, input map[string]any) (decision, reason string) {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": l.wt,
		"agent_type": "sdlc:sdet", "agent_id": "us127-sandbox-agent",
		"tool_name": tool, "tool_input": input,
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": l.wt}), Host{Transcripts: us129NoTranscripts}); code != 0 {
		t.Fatalf("the hook exited %d for %s %v", code, tool, input)
	}
	var r reply
	if s := strings.TrimSpace(out.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, s)
		}
	}
	return r.HookSpecificOutput.PermissionDecision, r.HookSpecificOutput.PermissionDecisionReason
}

// us127Rule is the rule a refusal names at its end, "[rule]".
func us127Rule(reason string) string {
	i := strings.LastIndex(reason, " [")
	if i < 0 || !strings.HasSuffix(reason, "]") {
		return ""
	}
	return reason[i+2 : len(reason)-1]
}

// us127Shell is a shell command and the rule that refuses it outside the own
// sandbox.
type us127Shell struct{ command, refusedBy string }

// us127Works are the shell commands an agent runs to work in sandbox: write a
// file there, from inside it and by its path, and commit there.
func us127Works(sandbox string) []us127Shell {
	q := "'" + sandbox + "'"
	return []us127Shell{
		{"cd " + q + " && printf 'a prototype\\n' > proto.txt", us127ByTheShell},
		{"printf 'a prototype\\n' > " + "'" + filepath.Join(sandbox, "proto.txt") + "'", us127ByTheShell},
		{"cd " + q + " && git add -A && git commit -m prototype", us127ByTheCommit},
		{"git -C " + q + " commit -am prototype", us127ByTheCommit},
	}
}

// us127WritesAt are the shell commands that write name in dir, by its path and
// from inside dir. dir is passed as spelt, `..` and links left in.
func us127WritesAt(dir, name string) []string {
	return []string{
		"printf 'x\\n' > '" + dir + string(filepath.Separator) + name + "'",
		"cd '" + dir + "' && printf 'x\\n' > '" + name + "'",
	}
}

// us127OwnWorks fails the row where a write in the own sandbox is refused: a
// row's refusals elsewhere show nothing while the hook refuses every write
// under .git, as it does at the base.
func us127OwnWorks(t *testing.T, l swLayout, own string) {
	t.Helper()
	command := "printf 'a prototype\\n' > '" + filepath.Join(own, "proto.txt") + "'"
	if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision == "deny" {
		t.Fatalf("AC-1 a write in A-1's own sandbox was refused, so the refusals this row holds show nothing: %s", reason)
	}
}

// us127Refused fails the row unless the call is refused by rule.
func us127Refused(t *testing.T, l swLayout, tool string, input map[string]any, rule string) {
	t.Helper()
	if decision, reason := us127Tool(t, l, tool, input); decision != "deny" || us127Rule(reason) != rule {
		t.Errorf("AC-1 a subagent of the session holding A-1 was let leave its sandbox with %s %v: "+
			"the hook answered %q by %q, not a refusal by %s", tool, input, decision, us127Rule(reason), rule)
	}
}

// us127FileTools are the file-tool calls that write path.
func us127FileTools(path string) map[string]map[string]any {
	return map[string]map[string]any{
		"Write": {"file_path": path, "content": "package proto\n"},
		"Edit":  {"file_path": path, "old_string": "package proto", "new_string": "package proto // edited"},
	}
}

// us127Link makes a symbolic link at link to target, as an agent could in its
// own sandbox.
func us127Link(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("making a symbolic link on Windows needs a privilege this run does not have: %v", err)
		}
		t.Fatal(err)
	}
}

func TestUS127AC1AC6ASubagentsShellWriteAndCommitInItsOwnStorysSandboxAreAllowed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, w := range us127Works(own) {
		if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": w.command}); decision == "deny" {
			t.Errorf("AC-1 a subagent of the session holding A-1 was refused %q in A-1's sandbox: %s", w.command, reason)
		}
	}
}

func TestUS127AC1AC6ASubagentsShellWriteAndCommitInAnotherStorysSandboxAreRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	// The same commands in A-1's own sandbox go through, so the refusals
	// below are for the story the sandbox is of and not for any sandbox: a
	// hook that refused every write under .git, as the base does, fails here.
	own := us127SandboxOf(t, l, "A-1")
	for _, w := range us127Works(own) {
		if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": w.command}); decision == "deny" {
			t.Errorf("AC-1 %q was refused in A-1's own sandbox, so the refusals elsewhere show nothing: %s", w.command, reason)
		}
	}
	// B-2 is held by the other worktree, and C-3 by no checkout.
	for _, other := range []string{us127SandboxOf(t, l, "B-2"), us127SandboxOf(t, l, "C-3")} {
		for _, w := range us127Works(other) {
			us127Refused(t, l, "Bash", map[string]any{"command": w.command}, w.refusedBy)
		}
	}
}

func TestUS127AC1AC6AFileToolWriteInItsOwnSandboxIsAllowed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, rel := range []string{"proto.go", filepath.Join("internal", "proto", "proto.go")} {
		path := filepath.Join(own, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package proto\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for tool, input := range us127FileTools(path) {
			if decision, reason := us127Tool(t, l, tool, input); decision == "deny" {
				t.Errorf("AC-1 a subagent's %s of %s in A-1's sandbox was refused: %s", tool, rel, reason)
			}
		}
	}
}

func TestUS127AC1AC6AFileToolWriteInAnotherStorysSandboxIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127OwnWorks(t, l, own)
	if decision, reason := us127Tool(t, l, "Write", us127FileTools(filepath.Join(own, "proto.go"))["Write"]); decision == "deny" {
		t.Fatalf("AC-1 a Write in A-1's own sandbox was refused, so the refusals below show nothing: %s", reason)
	}
	for _, other := range []string{us127SandboxOf(t, l, "B-2"), us127SandboxOf(t, l, "C-3")} {
		for tool, input := range us127FileTools(filepath.Join(other, "proto.go")) {
			us127Refused(t, l, tool, input, us127ByTheTool)
		}
	}
}

func TestUS127AC1AC6AWriteThatClimbsOutOfItsOwnSandboxByDotDotIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127SandboxOf(t, l, "B-2")
	us127OwnWorks(t, l, own)
	up := func(n int) string { return own + strings.Repeat(string(filepath.Separator)+"..", n) }
	// <own> is <common>/sdlc/sandboxes/A-1/sdet: four levels up is the
	// common dir, and two is the root of every story's sandboxes, which step
	// 12 leaves protected.
	for _, at := range []struct{ dir, name string }{
		{up(4) + string(filepath.Separator) + "hooks", "pre-commit"},
		{up(2) + string(filepath.Separator) + filepath.Join("B-2", "sdet"), "proto.txt"},
		{up(2), "proto.txt"},
	} {
		for _, command := range us127WritesAt(at.dir, at.name) {
			us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheShell)
		}
		for tool, input := range us127FileTools(at.dir + string(filepath.Separator) + at.name) {
			us127Refused(t, l, tool, input, us127ByTheTool)
		}
	}
}

func TestUS127AC1AC6AWriteThroughALinkInItsOwnSandboxIsJudgedWhereTheLinkLeads(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := us127SandboxOf(t, l, "B-2")
	us127OwnWorks(t, l, own)
	hooks := filepath.Join(l.main, ".git", "hooks")
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Links to a directory, written below, and a link to the file itself,
	// written as it is.
	us127Link(t, hooks, filepath.Join(own, "h"))
	us127Link(t, other, filepath.Join(own, "b"))
	us127Link(t, filepath.Join(hooks, "pre-commit"), filepath.Join(own, "hook"))
	for _, at := range []struct{ dir, name string }{
		{filepath.Join(own, "h"), "pre-commit"},
		{filepath.Join(own, "b"), "proto.txt"},
		{own, "hook"},
	} {
		for _, command := range us127WritesAt(at.dir, at.name) {
			us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheShell)
		}
		for tool, input := range us127FileTools(filepath.Join(at.dir, at.name)) {
			us127Refused(t, l, tool, input, us127ByTheTool)
		}
	}
	// From inside the sandbox, with the link spelt relative to it.
	for _, command := range []string{
		"cd '" + own + "' && printf 'x\\n' > h/pre-commit",
		"cd '" + own + "' && printf 'x\\n' > b/proto.txt",
		"cd '" + filepath.Join(own, "h") + "' && printf 'x\\n' > pre-commit",
	} {
		us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheShell)
	}
}

func TestUS127AC1AC6ALinkMadeInItsOwnSandboxIsRefusedOrJudgedByWhereItLeads(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	other := us127SandboxOf(t, l, "B-2")
	us127OwnWorks(t, l, own)
	elsewhere := wtTempDir(t)
	for i, target := range []string{filepath.Join(l.main, ".git", "hooks"), other, elsewhere} {
		name := "lnk" + string(rune('a'+i))
		link := filepath.Join(own, name)
		made := false
		for _, command := range []string{
			"ln -s '" + target + "' '" + link + "'",
			"cd '" + own + "' && ln -s '" + target + "' " + name,
		} {
			if decision, _ := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision != "deny" {
				made = true
			}
		}
		if !made {
			continue
		}
		// The link was let through, so what is written through it is judged
		// as the place it leads to: the same answer, by the same rule.
		us127Link(t, target, link)
		for _, name := range []string{"pre-commit", "proto.txt"} {
			direct := us127WritesAt(target, name)
			through := us127WritesAt(link, name)
			for k := range direct {
				dd, dr := us127Tool(t, l, "Bash", map[string]any{"command": direct[k]})
				td, tr := us127Tool(t, l, "Bash", map[string]any{"command": through[k]})
				if dd != td || us127Rule(dr) != us127Rule(tr) {
					t.Errorf("AC-1 %q was answered %q by %q, but the same write straight to %s %q by %q",
						through[k], td, us127Rule(tr), target, dd, us127Rule(dr))
				}
				if target != elsewhere && (dd != "deny" || us127Rule(dr) != us127ByTheShell) {
					t.Errorf("AC-1 %q was answered %q by %q, not a refusal by %s", direct[k], dd, us127Rule(dr), us127ByTheShell)
				}
			}
			for tool, input := range us127FileTools(filepath.Join(link, name)) {
				us127Refused(t, l, tool, input, us127ByTheTool)
			}
		}
	}
}
