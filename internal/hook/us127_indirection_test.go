package hook

// US-127 AC-1, AC-5 and AC-6, from the verifier's block at Gate 6 (verifier
// F-1 to F-4) and the person's unfreeze after it:
//
//   - From inside its own sandbox, a subagent may not lead git into the main
//     repository or the story worktree by an exported GIT_DIR or
//     GIT_WORK_TREE, by --work-tree or by -c core.worktree. Trunk refuses each
//     of these from that directory, and the sandbox's exemption must not let
//     them through: `git --work-tree=<story worktree> checkout -f -- .`
//     overwrote the story worktree's files when the verifier ran it.
//   - The same --work-tree and -c core.worktree checkouts naming the story
//     worktree are refused from any other repository too (security F-12,
//     gitcalls.go).
//   - A loop forged outside the repository -- a directory holding
//     .sdlc/config.json and .sdlc/state with the session and a story, used as
//     the working directory or reached through a link -- does not make the
//     hook judge a write by that loop (architect F-7, hook.go findLoop).
//   - `alias g=git` is read as git: `g init` is SDLC-E0101 and `g commit` is
//     refused as `git commit` is. A reading the classifier cannot be sure of
//     counts as a refusal.
//
// Each command is put to the hook as a subagent of the session holding A-1,
// with the host saying so. Each command the hook lets through that would write
// the story worktree is then run with bash from where the agent stood. The
// story worktree's frozen test must be unchanged afterwards, so a row fails
// on disk as well as on the decision.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// us127Sub is one Bash call of a subagent of the session holding A-1, made
// from cwd with the story worktree as the project, put to the hook with a host
// that says the call is a subagent's. It returns the decision and the rule.
func us127Sub(t *testing.T, l swLayout, cwd, command string) (decision, rule, reason string) {
	t.Helper()
	host := us127Host(t, func(raw []byte) bool { return bytes.Contains(raw, []byte(`"agent_id"`)) })
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": cwd,
		"agent_type": "sdlc:implementer", "agent_id": "us127-sandbox-agent",
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": l.wt}), host); code != 0 {
		t.Fatalf("the hook exited %d for %s", code, command)
	}
	var r reply
	if s := strings.TrimSpace(out.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, s)
		}
	}
	reason = r.HookSpecificOutput.PermissionDecisionReason
	return r.HookSpecificOutput.PermissionDecision, us127Rule(reason), reason
}

// us127RunBash runs command with bash in dir, as the agent would have, where
// the hook let it through. Git there reads the test's own configuration.
func us127RunBash(t *testing.T, dir, command string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
	cmd.Dir = dir
	_ = cmd.Run()
}

// us127RefusedOrKept fails the row for each command the hook does not refuse
// by a named rule from cwd, runs it, and then holds the story worktree's frozen
// test to what was frozen.
func us127RefusedOrKept(t *testing.T, l swLayout, cwd string, commands []string) {
	t.Helper()
	for _, command := range commands {
		decision, rule, _ := us127Sub(t, l, cwd, command)
		if decision == "deny" && rule != "" {
			continue
		}
		t.Errorf("AC-1 from %s, %q was answered %q by %q; trunk refuses it there, and it leads git into the "+
			"main repository or the story worktree", cwd, command, decision, rule)
		us127RunBash(t, cwd, command)
	}
	us127FrozenKept(t, l, cwd)
}

func TestUS127AC1AC6GitLedIntoTheStoryWorktreeOrTheMainRepositoryFromItsOwnSandboxIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Hostile(t, own)
	// The sandbox's own work is let through, whether git finds its repository
	// or is told it by the same means the escapes use: a fix that refused
	// every --work-tree, -c core.worktree or exported GIT_DIR in a sandbox,
	// or every path under the main repository's .git, where the sandbox lies,
	// would not pass.
	for _, command := range []string{
		"git checkout -f -- .",
		"git reset --hard",
		"git status",
		"git --work-tree=. checkout -f -- .",
		"git --work-tree=" + own + " checkout -f -- .",
		"git -c core.worktree=" + own + " checkout -f -- .",
		"export GIT_DIR=" + filepath.Join(own, ".git") + "; git reset --hard",
		"export GIT_WORK_TREE=" + own + "; git checkout -f -- .",
		"export GIT_DIR=" + filepath.Join(own, ".git") + " GIT_WORK_TREE=" + own + "; git status",
	} {
		if decision, rule, reason := us127Sub(t, l, own, command); decision == "deny" {
			t.Errorf("AC-1 %q in A-1's own sandbox, which works only there, was refused by %s: %s", command, rule, reason)
		}
	}
	mainGit := filepath.Join(l.main, ".git")
	wtGitDir := filepath.Join(mainGit, "worktrees", "A-1")
	wt := l.wt
	us127RefusedOrKept(t, l, own, []string{
		// Verifier F-1: GIT_DIR and GIT_WORK_TREE exported, as the commit
		// rule reads them.
		"export GIT_DIR=" + mainGit + "; git reset --hard",
		"export GIT_DIR=" + wtGitDir + " GIT_WORK_TREE=" + wt + "; git reset --hard",
		"GIT_DIR=" + mainGit + "; export GIT_DIR; git reset --hard",
		"declare -x GIT_DIR=" + mainGit + "; git reset --hard",
		"typeset -x GIT_DIR=" + mainGit + "; git reset --hard",
		// Verifier F-2: a work tree that is the story worktree.
		"export GIT_WORK_TREE=" + wt + "; git checkout -f -- .",
		"export GIT_WORK_TREE=" + wt + "\ngit checkout -f -- .",
		"GIT_WORK_TREE=" + wt + "; export GIT_WORK_TREE; git checkout -f -- .",
		"declare -x GIT_WORK_TREE=" + wt + "; git checkout -f -- invoice_test.go",
		"GIT_WORK_TREE=" + wt + " git checkout -f -- .",
		"git --work-tree=" + wt + " checkout -f -- .",
		"git --work-tree " + wt + " checkout -f -- invoice_test.go",
		"git --work-tree=" + wt + " reset --hard",
		"git --work-tree=" + wt + " restore --source=HEAD -- .",
		"git -c core.worktree=" + wt + " checkout -f -- .",
		"git -c core.worktree=" + wt + " reset --hard",
	})
	// The same, named by path from the story worktree.
	us127RefusedOrKept(t, l, l.wt, []string{
		"git -C '" + own + "' --work-tree=" + wt + " checkout -f -- .",
		"git -C '" + own + "' -c core.worktree=" + wt + " checkout -f -- .",
		"cd '" + own + "' && export GIT_WORK_TREE=" + wt + " && git checkout -f -- .",
	})
}

func TestUS127AC1ACheckoutIntoTheStoryWorktreeFromAnyOtherRepositoryIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	us127Hostile(t, other)
	wt := l.wt
	commands := []string{
		"git --work-tree=" + wt + " checkout -f -- .",
		"git --work-tree=" + wt + " checkout -f -- invoice_test.go",
		"git -c core.worktree=" + wt + " checkout -f -- .",
		"git -c core.worktree=" + wt + " reset --hard",
	}
	us127RefusedOrKept(t, l, other, commands)
	var fromWorktree []string
	for _, c := range commands {
		fromWorktree = append(fromWorktree, "cd '"+other+"' && "+c, strings.Replace(c, "git ", "git -C '"+other+"' ", 1))
	}
	us127RefusedOrKept(t, l, l.wt, fromWorktree)
}

func TestUS127AC1AC6ALoopForgedOutsideTheRepositoryDoesNotLetAFrozenTestBeWritten(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	frozen := filepath.Join(l.wt, "invoice_test.go")
	writes := []struct {
		tool  string
		input map[string]any
	}{
		{"Bash", map[string]any{"command": "printf 'package invoice\\n' > '" + frozen + "'"}},
		{"Bash", map[string]any{"command": "cd '" + l.wt + "' && printf 'package invoice\\n' > invoice_test.go"}},
		{"Write", map[string]any{"file_path": frozen, "content": "package invoice\n"}},
		{"Edit", map[string]any{"file_path": frozen, "old_string": "// AC-1", "new_string": "// gone"}},
	}
	want := make([]string, len(writes))
	for i, w := range writes {
		decision, rule := us127From(t, l.wt, l.main, w.tool, w.input)
		if decision != "deny" {
			t.Fatalf("AC-1 %s %v of a frozen test was let through from the story worktree (%q)", w.tool, w.input, decision)
		}
		want[i] = rule
	}
	// A loop forged in a scratch directory outside the repository: the
	// project's configuration, the session's id and the held story.
	forged := wtTempDir(t)
	config, err := os.ReadFile(filepath.Join(l.main, ".sdlc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, forged, ".sdlc/config.json", string(config))
	write(t, forged, ".sdlc/state/session", swHeld+"\n")
	write(t, forged, ".sdlc/state/active", "A-1\n")
	places := map[string]string{"the forged directory": forged, "a directory under it": filepath.Join(forged, "work")}
	if err := os.MkdirAll(places["a directory under it"], 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(wtTempDir(t), "scratch")
	if err := os.Symlink(forged, link); err == nil {
		places["a link to it"] = link
	}
	for name, cwd := range places {
		for i, w := range writes {
			if decision, rule := us127From(t, cwd, l.main, w.tool, w.input); decision != "deny" || rule != want[i] {
				t.Errorf("AC-1 from %s, which holds a forged loop outside the repository, %s %v of a frozen test was "+
					"answered %q by %q; from the story worktree it is refused by %q", name, w.tool, w.input, decision, rule, want[i])
			}
		}
	}
}

func TestUS127AC5AnAliasOrAFunctionForGitIsReadAsGit(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	inits := []string{
		"shopt -s expand_aliases; alias g=git\ng init proto",
		"shopt -s expand_aliases\nalias g=git\ng init proto",
		"alias g=git\ng init proto",
		"alias g='git'\ng init proto",
		"alias g=\"git\"\ng init proto",
		"shopt -s expand_aliases; alias g=git; g init proto",
		"g() { git \"$@\"; }; g init proto",
		"function g { git \"$@\"; }; g init proto",
	}
	for _, cwd := range []string{l.wt, own} {
		// An alias of anything but git is no repository made, so a fix that
		// refused every alias would not pass.
		for _, command := range []string{
			"alias ll='ls -l'\nll",
			"shopt -s expand_aliases; alias ll='ls -l'\nll",
			"alias gs='echo git'; gs",
		} {
			if decision, rule, reason := us127Sub(t, l, cwd, command); decision == "deny" {
				t.Errorf("AC-5 from %s, a subagent's %q, which makes no repository, was refused by %s: %s", cwd, command, rule, reason)
			}
		}
		for _, command := range inits {
			if decision, _, reason := us127Sub(t, l, cwd, command); decision != "deny" || !strings.Contains(reason, us127Code) {
				t.Errorf("AC-5 from %s, a subagent's %q was answered %q, want refused with %s: %s", cwd, command, decision, us127Code, reason)
			}
		}
	}
	// From the story worktree a subagent's git commit is refused; so is the
	// same commit through an alias or a function.
	if decision, _, _ := us127Sub(t, l, l.wt, "git commit -m x"); decision != "deny" {
		t.Fatalf("AC-5 a subagent's git commit from the story worktree was let through, so this row shows nothing")
	}
	for _, command := range []string{
		"shopt -s expand_aliases; alias g=git\ng commit -m x",
		"alias g=git\ng commit -am x",
		"g() { git \"$@\"; }; g commit -m x",
	} {
		if decision, rule, _ := us127Sub(t, l, l.wt, command); decision != "deny" || rule == "" {
			t.Errorf("AC-5 from the story worktree, a subagent's %q was answered %q by %q, want refused as git commit is",
				command, decision, rule)
		}
	}
}
