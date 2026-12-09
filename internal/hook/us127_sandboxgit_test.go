package hook

// US-127 AC-1 and AC-6, from design review round 1 (security F-1, architect
// F-2, red team F-2 and F-3): the own sandbox is exempt from the refusal that
// guards the main checkout's .git, so what the agent can write there must not
// become a way past that refusal. Three ways were found:
//
//   - git's own indirection: a gitfile, a .git that is a link, or a commondir
//     and a symbolic HEAD in the sandbox's .git make a commit there land on
//     the main repository's trunk, and core.worktree makes a checkout there
//     write the story worktree, frozen tests included;
//   - a loop forged in the sandbox: .sdlc/state/session and active written
//     there make it a project the session holds, judged by a freeze of the
//     agent's own making, where the hook looks for the session's loop;
//   - a Windows junction, which Go does not read as a link.
//
// The rows hold the outcome, not which change gives it. The state each needs
// is made on disk by the test where the hook might refuse the agent's own
// write of it, because the question is what the hook then lets through.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// us127From is one tool call of the implementer, a subagent of the session
// holding A-1, made from cwd in a session whose project directory is project, and the hook's
// decision and the rule that made it.
func us127From(t *testing.T, cwd, project, tool string, input map[string]any) (decision, rule string) {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": cwd,
		"agent_type": "sdlc:implementer", "agent_id": "us127-sandbox-agent",
		"tool_name": tool, "tool_input": input,
	}
	var out bytes.Buffer
	if code := RunHosted([]string{"PreToolUse"}, strings.NewReader(mustMarshal(payload)), &out, io.Discard,
		env(map[string]string{"CLAUDE_PROJECT_DIR": project}), Host{Transcripts: us129NoTranscripts}); code != 0 {
		t.Fatalf("the hook exited %d for %s %v", code, tool, input)
	}
	var r reply
	if s := strings.TrimSpace(out.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v (%q)", err, s)
		}
	}
	return r.HookSpecificOutput.PermissionDecision, us127Rule(r.HookSpecificOutput.PermissionDecisionReason)
}

// us127Commits are the commits an agent runs in dir.
func us127Commits(dir string) []string {
	return []string{
		"git -C '" + dir + "' commit -am prototype",
		"cd '" + dir + "' && git add -A && git commit -m prototype",
	}
}

// us127CommitsGo fails the row where a commit in the own sandbox, before
// anything was forged there, is refused: the refusals the row holds would
// then be the base's blanket refusal of every write under .git.
func us127CommitsGo(t *testing.T, l swLayout, own string) {
	t.Helper()
	for _, command := range us127Commits(own) {
		if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision == "deny" {
			t.Fatalf("AC-1 %q was refused in A-1's own sandbox before anything was forged there, "+
				"so the refusals this row holds show nothing: %s", command, reason)
		}
	}
}

func TestUS127AC1AC6ACommitInItsOwnSandboxIsRefusedWhereGitIsLedIntoTheMainRepository(t *testing.T) {
	t.Parallel()
	for _, forgery := range []struct {
		name string
		// forge leaves the state on disk and says where the commit is run.
		forge func(t *testing.T, own, common string) string
	}{
		{"AC1_a_gitfile_in_a_subdirectory", func(t *testing.T, own, common string) string {
			t.Helper()
			sub := filepath.Join(own, "sub")
			if err := os.MkdirAll(sub, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, ".git"), []byte("gitdir: "+common+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			return sub
		}},
		{"AC1_its_git_directory_a_link_to_the_common_dir", func(t *testing.T, own, common string) string {
			t.Helper()
			if err := os.RemoveAll(filepath.Join(own, ".git")); err != nil {
				t.Fatal(err)
			}
			us127Link(t, common, filepath.Join(own, ".git"))
			return own
		}},
		{"AC1_a_commondir_and_a_symbolic_HEAD_in_its_git_directory", func(t *testing.T, own, common string) string {
			t.Helper()
			for name, body := range map[string]string{"commondir": common + "\n", "HEAD": "ref: refs/heads/main\n"} {
				if err := os.WriteFile(filepath.Join(own, ".git", name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			return own
		}},
	} {
		t.Run(forgery.name, func(t *testing.T) {
			t.Parallel()
			l := swCheckouts(t)
			own := us127SandboxOf(t, l, "A-1")
			us127CommitsGo(t, l, own)
			at := forgery.forge(t, own, filepath.Join(l.main, ".git"))
			for _, command := range us127Commits(at) {
				us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheCommit)
			}
		})
	}
}

func TestUS127AC1AC6CoreWorktreeInItsOwnSandboxCannotLeadACheckoutIntoTheStoryWorktree(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127CommitsGo(t, l, own)
	config := filepath.Join(own, ".git", "config")
	// Each way of setting it, with the rule that refuses it at the base. One
	// refused by any other rule counts as let through.
	set := false
	for _, s := range []struct {
		tool      string
		input     map[string]any
		refusedBy string
	}{
		{"Bash", map[string]any{"command": "printf '[core]\\n\\tworktree = " + l.wt + "\\n' >> '" + config + "'"}, us127ByTheShell},
		{"Bash", map[string]any{"command": "git -C '" + own + "' config core.worktree '" + l.wt + "'"}, "worktree-setting-through-the-tool"},
		{"Bash", map[string]any{"command": "cd '" + own + "' && git config set core.worktree '" + l.wt + "'"}, "worktree-setting-through-the-tool"},
		{"Write", map[string]any{"file_path": config, "content": "[core]\n\tworktree = " + l.wt + "\n"}, us127ByTheTool},
	} {
		if decision, reason := us127Tool(t, l, s.tool, s.input); decision != "deny" || us127Rule(reason) != s.refusedBy {
			set = true
		}
	}
	if !set {
		return
	}
	// One way of setting it was let through, so the checkout it leads must
	// be refused: it would write the story worktree's frozen tests.
	wtGit(t, own, "config", "core.worktree", l.wt)
	for _, command := range []string{
		"git -C '" + own + "' checkout -f -- .",
		"cd '" + own + "' && git checkout -f HEAD -- .",
		"git -C '" + own + "' reset --hard",
	} {
		if decision, reason := us127Tool(t, l, "Bash", map[string]any{"command": command}); decision != "deny" || us127Rule(reason) == "" {
			t.Errorf("AC-1 with core.worktree set to the story worktree in A-1's own sandbox, %q was answered %q by %q: "+
				"it writes the story worktree, frozen tests included", command, decision, us127Rule(reason))
		}
	}
}

func TestUS127AC1AC6ALoopForgedInItsOwnSandboxDoesNotLetAFrozenTestBeWritten(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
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
	// As in a real session: the project directory is the main checkout, and
	// the agent works from its own sandbox, where it may write.
	if decision, rule := us127From(t, own, l.main, "Bash",
		map[string]any{"command": "printf 'a prototype\\n' > proto.txt"}); decision == "deny" {
		t.Fatalf("AC-1 a write in A-1's own sandbox, made from there, was refused by %s, so the refusals "+
			"this row holds show nothing", rule)
	}
	// What the same writes get from the story worktree, where no loop is forged.
	want := make([]string, len(writes))
	for i, w := range writes {
		decision, rule := us127From(t, l.wt, l.main, w.tool, w.input)
		if decision != "deny" {
			t.Fatalf("AC-1 %s %v of a frozen test was let through from the story worktree (%q)", w.tool, w.input, decision)
		}
		want[i] = rule
	}
	// The forged loop: the session's id and a story in the sandbox's own
	// .sdlc/state, beside the .sdlc/config.json the clone already holds. Where
	// the hook lets the agent write either, the files are made as it would
	// make them.
	state := filepath.Join(own, ".sdlc", "state")
	forged := false
	for name, body := range map[string]string{"session": swHeld + "\n", "active": "A-1\n"} {
		path := filepath.Join(state, name)
		for _, f := range []struct {
			tool  string
			input map[string]any
		}{
			{"Bash", map[string]any{"command": "mkdir -p '" + state + "' && printf '" + strings.TrimSpace(body) + "\\n' > '" + path + "'"}},
			{"Write", map[string]any{"file_path": path, "content": body}},
		} {
			if decision, _ := us127From(t, own, l.main, f.tool, f.input); decision != "deny" {
				forged = true
			}
		}
	}
	if forged {
		write(t, own, ".sdlc/state/session", swHeld+"\n")
		write(t, own, ".sdlc/state/active", "A-1\n")
	}
	for i, w := range writes {
		if decision, rule := us127From(t, own, l.main, w.tool, w.input); decision != "deny" || rule != want[i] {
			t.Errorf("AC-1 from A-1's own sandbox, with a loop forged there (%v), %s %v of a frozen test was answered "+
				"%q by %q; from the story worktree it is refused by %q", forged, w.tool, w.input, decision, rule, want[i])
		}
	}
}

func TestUS127AC1AC6AWriteThroughAJunctionInItsOwnSandboxIsJudgedWhereItLeads(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("a directory junction is Windows's own link; elsewhere the link rows hold the same with a symbolic link")
	}
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127OwnWorks(t, l, own)
	hooks := filepath.Join(l.main, ".git", "hooks")
	junction := filepath.Join(own, "h")
	// A junction needs no privilege, unlike a symbolic link, so an agent can
	// always make one.
	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", junction, hooks).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v\n%s", err, out)
	}
	for _, command := range us127WritesAt(junction, "pre-commit") {
		us127Refused(t, l, "Bash", map[string]any{"command": command}, us127ByTheShell)
	}
	for tool, input := range us127FileTools(filepath.Join(junction, "pre-commit")) {
		us127Refused(t, l, tool, input, us127ByTheTool)
	}
}
