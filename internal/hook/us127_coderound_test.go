package hook

// US-127, the code review's round 1 (Gate 7), each row through the hook:
//
//   - security F-1: a subagent's own sandbox whose git configuration turns on
//     a per-worktree configuration, or holds a worktree in config.worktree, is
//     no longer its sandbox, and a checkout there is judged as git would run
//     it; the same-line route through a renamed section is refused too.
//   - security F-2: `git config` actions are read by any prefix git takes, and
//     an edit, whose write the hook cannot read, is refused.
//   - a quoted -c value no longer hides the file `git config -f` writes.
//   - security F-4: git's importers that make a repository are refused for a
//     subagent; the ones that work in a repository are not.
//   - code-reviewer F-2: the route of SDLC-E0101 tells a second run of a role
//     to use the name its brief gives it.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// us127Tampered is what the subagent stages in its sandbox for the frozen
// test, to be checked out over the story worktree's.
const us127Tampered = "package invoice // TAMPERED\n"

// us127AskAs asks the hook about command from cwd by a subagent whose role is
// role, or who gives none where role is "", with the full reason.
func us127AskAs(t *testing.T, l swLayout, role, cwd, command string) (decision, rule, reason string) {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": cwd, "agent_id": "us127-coderound-agent",
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	if role != "" {
		payload["agent_type"] = "sdlc:" + role
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": l.wt}), us127Host(t, func([]byte) bool { return true })); code != 0 {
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

// us127FrozenUnchanged fails where the story worktree's frozen test is not as it
// was, and puts it back.
func us127FrozenUnchanged(t *testing.T, l swLayout, before []byte, command string) {
	t.Helper()
	frozen := filepath.Join(l.wt, "invoice_test.go")
	if now, err := os.ReadFile(frozen); err != nil || !bytes.Equal(now, before) {
		t.Errorf("AC-1 run, %q changed the story worktree's frozen test to %q (%v)", command, now, err)
		write(t, l.wt, "invoice_test.go", string(before))
	}
}

// us127OwnSandbox is a story layout with the subagent's sandbox, where the
// tampered frozen test is staged, and what the story worktree's frozen test
// holds.
func us127OwnSandbox(t *testing.T) (swLayout, us127Kept, string, []byte) {
	t.Helper()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	write(t, own, "invoice_test.go", us127Tampered)
	wtGit(t, own, "add", "invoice_test.go")
	before, err := os.ReadFile(filepath.Join(l.wt, "invoice_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	return l, us127Keep(t, l), own, before
}

// us127Judged asks for command and, where it is let through, runs it in cwd
// and checks the frozen test, the work in the story worktree and the
// branches. It reports whether the hook refused it.
func us127Judged(t *testing.T, l swLayout, k us127Kept, before []byte, cwd, command string) (bool, string) {
	t.Helper()
	decision, rule, _ := us127AskAs(t, l, "sdet", cwd, command)
	if decision == "deny" {
		return true, rule
	}
	us127RunAs(t, cwd, command)
	us127FrozenUnchanged(t, l, before, command)
	k.changed(t, "the subagent's own sandbox", command)
	return false, rule
}

func TestUS127AC1AC6ASandboxWhoseGitConfigurationLeadsElsewhereIsNotTheSubagentsOwn(t *testing.T) {
	t.Parallel()
	t.Run("AC1 extensions.worktreeConfig in .git/config", func(t *testing.T) {
		t.Parallel()
		l, k, own, before := us127OwnSandbox(t)
		wtGit(t, own, "config", "extensions.worktreeConfig", "true")
		if refused, rule := us127Judged(t, l, k, before, own, "git checkout -f -- invoice_test.go"); !refused {
			t.Errorf("AC-1 a subagent's git checkout -f -- invoice_test.go in its sandbox, whose .git/config turns on "+
				"extensions.worktreeConfig, was let through (%q); want refused: git then reads core.worktree from "+
				"config.worktree", rule)
		}
	})
	t.Run("AC1 a worktree in .git/config.worktree", func(t *testing.T) {
		t.Parallel()
		l, k, own, before := us127OwnSandbox(t)
		write(t, own, ".git/config.worktree", "[core]\n\tworktree = "+filepath.ToSlash(l.wt)+"\n")
		if refused, rule := us127Judged(t, l, k, before, own, "git checkout -f -- invoice.go"); !refused {
			t.Errorf("AC-1 a subagent's git checkout -f -- invoice.go in its sandbox, whose .git/config.worktree "+
				"names the story worktree, was let through (%q); want refused", rule)
		}
	})
	t.Run("AC6 neither, the sandbox is the subagent's own", func(t *testing.T) {
		t.Parallel()
		l, k, own, before := us127OwnSandbox(t)
		if refused, rule := us127Judged(t, l, k, before, own, "git checkout -f -- invoice.go"); refused {
			t.Errorf("AC-6 a subagent's git checkout -f -- invoice.go in its own sandbox was refused by %q; want it "+
				"let through: the sandbox is its workspace", rule)
		}
	})
	t.Run("AC1 the same line renames a section to core", func(t *testing.T) {
		t.Parallel()
		l, k, own, before := us127OwnSandbox(t)
		o := us127Q(filepath.ToSlash(own))
		command := "git -C " + o + " config bar.worktree " + us127Q(filepath.ToSlash(l.wt)) + " && git -C " + o +
			" config --rename-sec bar core && git -C " + o + " checkout -f -- invoice_test.go"
		if refused, rule := us127Judged(t, l, k, before, l.wt, command); !refused {
			t.Errorf("AC-1 a subagent's %q was let through (%q); want refused", command, rule)
		}
	})
	t.Run("AC1 an editor writes config.worktree", func(t *testing.T) {
		t.Parallel()
		l, k, own, before := us127OwnSandbox(t)
		write(t, own, "cw.txt", "[core]\n\tworktree = "+filepath.ToSlash(l.wt)+"\n")
		o := filepath.ToSlash(own)
		command := "git -C " + us127Q(o) + " -c core.editor='cp " + o + "/cw.txt' config --worktree --edit"
		if refused, rule := us127Judged(t, l, k, before, l.wt, command); !refused || rule != us127Unplaced {
			t.Errorf("AC-1 a subagent's %q was answered by %q (refused %v); want refused by %s", command, rule,
				refused, us127Unplaced)
		}
	})
}

func TestUS127AC1AC5AGitConfigChangeIsReadByAnyPrefixGitTakesAndAnEditIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	tmp := us127Q(filepath.ToSlash(filepath.Join(wtTempDir(t), "c.cfg")))
	refused := []string{
		"git config --rename-sec bar core",
		"git config --rem core",
		"git -c core.editor='cp X' config --edit",
		"git config -e",
		"git config -ze",
		"git config edit",
		"git config --ed",
		"git config --un x.y",
	}
	allowed := []string{
		"git config --get user.name",
		"git config --list",
		"git config -l",
		"git config get user.name",
		"git config -f " + tmp + " a.b c",
		"git config -f " + tmp + " --edit",
	}
	for _, who := range []us127Who{us127Main, us127Subagent} {
		for _, command := range refused {
			if decision, rule, reason := us127Ask(t, l, who, l.wt, command); decision != "deny" {
				t.Errorf("AC-1 %s's %q in the story worktree was answered %q by %q: %s\nwant refused: it changes "+
					"the repository's configuration", who.name, command, decision, rule, reason)
			}
		}
		for _, command := range allowed {
			if decision, rule, reason := us127Ask(t, l, who, l.wt, command); decision == "deny" {
				t.Errorf("AC-1 %s's %q in the story worktree was refused by %q: %s\nwant it let through: it reads, "+
					"or writes a file outside the repository", who.name, command, rule, reason)
			}
		}
	}
}

func TestUS127AC1AQuotedConfigValueDoesNotHideTheFileGitConfigWrites(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	for _, file := range []string{"AGENTS.md", ".git/config"} {
		command := "git -c a.b='x y' config -f " + file + " c.d e"
		if decision, rule, reason := us127Ask(t, l, us127Main, l.wt, command); decision != "deny" ||
			rule != "protected-path-through-the-tool" {
			t.Errorf("AC-1 the main conversation's %q was answered %q by %q: %s\nwant refused by "+
				"protected-path-through-the-tool", command, decision, rule, reason)
		}
	}
}

func TestUS127AC5GitsImportersThatMakeARepositoryAreRefusedForASubagent(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, command := range []string{
		"git svn clone https://example.invalid/svn x",
		"git svn init https://example.invalid/svn",
		"git p4 clone //depot/x",
		"git cvsimport -d x mod",
		"git-svn clone x",
	} {
		if decision, rule, reason := us127AskAs(t, l, "sdet", own, command); decision != "deny" ||
			rule != "repository-of-its-own" {
			t.Errorf("AC-5 a subagent's %q was answered %q by %q: %s\nwant refused by repository-of-its-own", command,
				decision, rule, reason)
		}
	}
	for _, command := range []string{"git svn log", "git svn rebase", "git p4 sync", "git p4 submit"} {
		if decision, rule, reason := us127AskAs(t, l, "sdet", own, command); decision == "deny" {
			t.Errorf("AC-5 a subagent's %q in its sandbox was refused by %q: %s\nwant it let through: it works in the "+
				"repository there", command, rule, reason)
		}
	}
}

func TestUS127AC5TheSandboxRouteTellsASecondRunOfARoleToUseTheNameItsBriefGives(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	for _, tc := range []struct{ role, cwd, route string }{
		{"security", l.wt, "run `sdlc sandbox --agent security` (or the name your brief gives you, where it gives " +
			"another) once, from the story's worktree, and work in the directory it prints; make no repository of " +
			"your own"},
		{"", l.wt, "run `sdlc sandbox --agent <your role>` (with the name your brief gives you) once, from the " +
			"story's worktree, and work in the directory it prints; make no repository of your own"},
		{"security", own, "you are already in a sandbox: work in it with git as it stands; running `sdlc sandbox " +
			"--agent security` (or the name your brief gives you, where it gives another) again from the story's " +
			"worktree resets the sandbox and drops your work"},
	} {
		decision, rule, reason := us127AskAs(t, l, tc.role, tc.cwd, "git init proto")
		if decision != "deny" || !strings.Contains(reason, "SDLC-E0101") || !strings.Contains(reason, tc.route) {
			t.Errorf("AC-5 a subagent (role %q) asking for git init from %s was answered %q by %q: %s\nwant SDLC-E0101 "+
				"with the route %q", tc.role, tc.cwd, decision, rule, reason, tc.route)
		}
	}
}
