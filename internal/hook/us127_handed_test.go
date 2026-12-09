package hook

// US-127 AC-1 and AC-6, from the verifier's second block at Gate 6 (verifier
// F-7, a repeat of F-1 and F-2):
//
//   - `f() { git checkout -f -- a.go; }; GIT_WORK_TREE=<a link to the story
//     worktree> f`, run from the own sandbox, overwrote the story worktree's
//     uncommitted a.go when the verifier ran it, and so did the same with
//     GIT_DIR naming the story worktree's git directory. Git in the body of
//     the function has nothing in front of it, and the hook judged it alone.
//     Whatever program the line hands a place for git -- a function, an
//     alias, a sourced file, a script, a build, a shell, or core.worktree in
//     GIT_CONFIG_COUNT -- runs git there, and is refused.
//   - GIT_COMMON_DIR naming the main repository's .git gives git, by git's
//     own documentation, that repository's refs: `git update-ref
//     refs/heads/<trunk>` and `git commit` would move trunk. Git 2.56.1 wrote
//     the sandbox's own ref when these rows were run, and core.worktree in
//     GIT_CONFIG_COUNT led nowhere, so those rows hold the decision alone.
//   - A place that is where git runs anyway is no lead: `GIT_WORK_TREE=. f`
//     in the sandbox, and `git --work-tree=. checkout` run by the main
//     conversation in the story worktree, are let through.
//
// Each command the hook lets through that would write the story worktree or
// move a branch is run with bash from where the agent stood, and the
// worktree's uncommitted work and the branches must be as they were after it,
// so a row fails on disk as well as on the decision. Each spelling was also
// run in zsh; a sourced file and the alias write nothing there, and still
// do in bash (TEST-PLAN.md, Gate 6 round 2 rework).

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/testenv"
)

// us127Uncommitted is the work in the story worktree's invoice.go that no
// commit holds: what a checkout led into the worktree throws away.
const us127Uncommitted = "package invoice\n\n// uncommitted work\n"

// us127Loop is the rule that refuses git led into the project or another
// checkout.
const us127Loop = "loop-state-through-the-tool"

// us127Who is who makes a call: a subagent of the session holding A-1, or the
// session's main conversation.
type us127Who struct {
	name string
	sub  bool
}

var (
	us127Subagent = us127Who{"a subagent", true}
	us127Main     = us127Who{"the main conversation", false}
)

// us127Ask is one Bash call of the session holding A-1, made by who from cwd
// with the story worktree as the project, and the hook's decision, rule and
// reason. The host says whether the call is a subagent's.
func us127Ask(t *testing.T, l swLayout, who us127Who, cwd, command string) (decision, rule, reason string) {
	t.Helper()
	host := us127Host(t, func([]byte) bool { return who.sub })
	payload := map[string]any{
		"hook_event_name": "PreToolUse", "session_id": swHeld, "cwd": cwd,
		"tool_name": "Bash", "tool_input": map[string]any{"command": command},
	}
	if who.sub {
		payload["agent_type"], payload["agent_id"] = "sdlc:implementer", "us127-handed-agent"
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

// us127RunAs runs command with bash in dir, as the agent would have where the
// hook let it through, with a name and an address for a commit and an editor
// and a pager that return at once.
func us127RunAs(t *testing.T, dir, command string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_EDITOR=true", "GIT_PAGER=cat",
		"GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader("")
	_ = cmd.Run()
}

// us127Ref is the commit ref names in the repository at dir, or "" where
// there is none.
func us127Ref(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "rev-parse", "--verify", "--quiet", ref)
	cmd.Dir = dir
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

// us127Stray is a commit of the main repository that no branch holds: what a
// command moving trunk or the story's branch would move it to.
func us127Stray(t *testing.T, main string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "-c", "user.email=t@example.com", "-c", "user.name=Test",
		"commit-tree", "-m", "ungated", "-p", "HEAD", "HEAD^{tree}")
	cmd.Dir = main
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git commit-tree in %s: %v", main, err)
	}
	return strings.TrimSpace(string(out))
}

// us127Branches are the main repository's trunk and the story's branch.
var us127Branches = []string{"refs/heads/main", "refs/heads/story/A-1"}

// us127Kept is what a let-through command must not change: the story
// worktree's uncommitted invoice.go and where trunk and the story's branch
// point.
type us127Kept struct {
	l    swLayout
	refs map[string]string
}

// us127Keep records, and makes, what us127Kept holds: the story worktree's
// invoice.go is given work no commit has.
func us127Keep(t *testing.T, l swLayout) us127Kept {
	t.Helper()
	write(t, l.wt, "invoice.go", us127Uncommitted)
	k := us127Kept{l: l, refs: map[string]string{}}
	for _, ref := range us127Branches {
		if k.refs[ref] = us127Ref(t, l.main, ref); k.refs[ref] == "" {
			t.Fatalf("the main repository has no %s", ref)
		}
	}
	return k
}

// changed fails the row for what command, run from where, changed, and puts
// it back, so that the next command's change is its own.
func (k us127Kept) changed(t *testing.T, where, command string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(k.l.wt, "invoice.go"))
	if err != nil || string(got) != us127Uncommitted {
		t.Errorf("AC-1 run from %s, %q overwrote the story worktree's uncommitted invoice.go (%q, %v)",
			where, command, got, err)
		write(t, k.l.wt, "invoice.go", us127Uncommitted)
	}
	for _, ref := range us127Branches {
		if now := us127Ref(t, k.l.main, ref); now != k.refs[ref] {
			t.Errorf("AC-1 run from %s, %q moved %s from %s to %q", where, command, ref, k.refs[ref], now)
			wtGit(t, k.l.main, "update-ref", ref, k.refs[ref])
		}
	}
}

// us127Denied fails the row for each command who's call from cwd is not
// refused by one of rules, and runs each one the hook let through, holding k
// after it.
func us127Denied(t *testing.T, l swLayout, k us127Kept, who us127Who, cwd, where string, rules []string,
	commands []string) {
	t.Helper()
	for _, command := range commands {
		decision, rule, reason := us127Ask(t, l, who, cwd, command)
		if decision == "deny" && slices.Contains(rules, rule) {
			continue
		}
		t.Errorf("AC-1 from %s, %s's %q was answered %q by %q (%s); want refused by one of %v", where, who.name,
			command, decision, rule, reason, rules)
		if decision != "deny" {
			us127RunAs(t, cwd, command)
			k.changed(t, where, command)
		}
	}
}

// us127Let fails the row for each command who's call from cwd the hook
// refuses.
func us127Let(t *testing.T, l swLayout, who us127Who, cwd, where string, commands []string) {
	t.Helper()
	for _, command := range commands {
		if decision, rule, reason := us127Ask(t, l, who, cwd, command); decision == "deny" {
			t.Errorf("AC-1 from %s, %s's %q, which works only where git runs or only reads, was refused by %s: %s",
				where, who.name, command, rule, reason)
		}
	}
}

// us127Elsewhere is a repository of its own, not the project's, whose
// invoice.go and invoice_test.go are other than the story worktree's.
func us127Elsewhere(t *testing.T) string {
	t.Helper()
	other := wtTempDir(t)
	wtGit(t, other, "init", "--quiet", "--initial-branch=main")
	us127Foreign(t, other)
	return other
}

// us127Body is the function the verifier wrote: a checkout of invoice.go
// with nothing in front of git.
const us127Body = "f() { git checkout -f -- invoice.go; }; "

func TestUS127AC1AFunctionGivenAWorkTreeLedIntoTheStoryWorktreeIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	other := us127Elsewhere(t)
	k := us127Keep(t, l)
	wtGitDir := filepath.Join(l.main, ".git", "worktrees", "A-1")
	// The verifier's spelling names a link to the story worktree. Where this
	// system makes no link, the worktree's own path stands for it.
	places := []string{l.wt}
	link := filepath.Join(wtTempDir(t), "story")
	if err := os.Symlink(l.wt, link); err == nil {
		places = append(places, link)
	}
	type spelling struct{ command, by string }
	var spellings []spelling
	for _, p := range places {
		spellings = append(spellings,
			spelling{us127Body + "GIT_WORK_TREE=" + us127Q(p) + " f", "`GIT_WORK_TREE`"},
			spelling{us127Body + "GIT_DIR=" + us127Q(wtGitDir) + " GIT_WORK_TREE=" + us127Q(p) + " f", "`GIT_DIR`"})
	}
	for _, from := range []struct {
		who        us127Who
		cwd, where string
	}{
		{us127Subagent, own, "A-1's own sandbox"},
		{us127Main, own, "A-1's own sandbox"},
		{us127Subagent, other, "another repository"},
		{us127Main, other, "another repository"},
	} {
		for _, s := range spellings {
			decision, rule, reason := us127Ask(t, l, from.who, from.cwd, s.command)
			named := strings.Contains(reason, "`f`") &&
				(strings.Contains(reason, s.by) || strings.Contains(reason, "`GIT_WORK_TREE`"))
			if decision == "deny" && rule == us127Loop && named {
				continue
			}
			t.Errorf("AC-1 from %s, %s's %q was answered %q by %q: %s\nwant refused by %s, naming `f` and %s: "+
				"the function's git runs with the place in front of f", from.where, from.who.name, s.command,
				decision, rule, reason, us127Loop, s.by)
			if decision != "deny" {
				us127RunAs(t, from.cwd, s.command)
				k.changed(t, from.where, s.command)
			}
		}
	}
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1EveryProgramGivenAPlaceLedIntoTheStoryWorktreeIsRefused(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	other := us127Elsewhere(t)
	for _, dir := range []string{own, other} {
		write(t, dir, "lib.sh", "git checkout -f -- invoice.go\n")
		write(t, dir, "Makefile", "all:\n\tgit checkout -f -- invoice.go\n")
		if err := testenv.WriteExecutable(filepath.Join(dir, "s.sh"),
			[]byte("#!/bin/sh\ngit checkout -f -- invoice.go\n")); err != nil {
			t.Fatal(err)
		}
	}
	k := us127Keep(t, l)
	wt := us127Q(l.wt)
	mainGit := us127Q(filepath.Join(l.main, ".git"))
	stray := us127Stray(t, l.main)
	commands := []string{
		// A function, with the place exported before it is called.
		us127Body + "export GIT_WORK_TREE=" + wt + "; f",
		us127Body + "GIT_WORK_TREE=" + wt + "; export GIT_WORK_TREE; f",
		// An alias whose text is the checkout.
		"shopt -s expand_aliases; alias g='git checkout -f -- invoice.go'\nGIT_WORK_TREE=" + wt + " g",
		// A sourced file, a script and a build.
		"GIT_WORK_TREE=" + wt + " . ./lib.sh",
		"GIT_WORK_TREE=" + wt + " source ./lib.sh",
		"GIT_WORK_TREE=" + wt + " ./s.sh",
		"GIT_WORK_TREE=" + wt + " make",
		// A shell, given the function or the checkout.
		us127Body + "GIT_WORK_TREE=" + wt + " bash -c \"$(declare -f f); f\"",
		"GIT_WORK_TREE=" + wt + " sh -c 'git checkout -f -- invoice.go'",
		// core.worktree given in git's configuration variables.
		us127Body + "GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.worktree GIT_CONFIG_VALUE_0=" + wt + " f",
		// The main repository's branches, by GIT_COMMON_DIR, through a
		// function that would move trunk.
		"u() { git update-ref refs/heads/main " + stray + "; }; GIT_COMMON_DIR=" + mainGit + " u",
	}
	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox", []string{us127Loop}, commands)
	us127Denied(t, l, k, us127Subagent, other, "another repository", []string{us127Loop}, commands)
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1GitCommonDirNamingTheMainRepositoryIsRefusedFromASandbox(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	k := us127Keep(t, l)
	mainGit := us127Q(filepath.Join(l.main, ".git"))
	stray := us127Stray(t, l.main)
	// Status through the main repository's branches only reads.
	us127Let(t, l, us127Subagent, own, "A-1's own sandbox", []string{"GIT_COMMON_DIR=" + mainGit + " git status"})
	us127Denied(t, l, k, us127Subagent, own, "A-1's own sandbox",
		[]string{"branch-through-the-tool", "commit-in-another-checkout"}, []string{
			"GIT_COMMON_DIR=" + mainGit + " git update-ref refs/heads/main " + stray,
			"export GIT_COMMON_DIR=" + mainGit + "; git update-ref refs/heads/main " + stray,
			"export GIT_COMMON_DIR=" + mainGit + "; git commit --allow-empty -m x",
			"GIT_COMMON_DIR=" + mainGit + " git commit --allow-empty -m x",
		})
	k.changed(t, "nowhere", "the calls above")
}

func TestUS127AC1APlaceThatIsWhereGitRunsIsNotLed(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	us127Foreign(t, own)
	write(t, own, "Makefile", "all:\n\tgit checkout -f -- invoice.go\n")
	wt := us127Q(l.wt)
	// In the sandbox, a function or a build given the sandbox itself works
	// there, and a read through the story worktree writes nothing: a fix
	// that refused every place handed to a program would not pass.
	us127Let(t, l, us127Subagent, own, "A-1's own sandbox", []string{
		us127Body + "GIT_WORK_TREE=. f",
		us127Body + "GIT_WORK_TREE=" + us127Q(own) + " f",
		"GIT_WORK_TREE=. make",
		"export GIT_WORK_TREE=" + wt + "; git status",
		"export GIT_WORK_TREE=" + wt + "; cd .; echo done",
	})
	// The main conversation in the story worktree, naming the worktree as
	// its own work tree, works where git runs anyway.
	if decision, rule, reason := us127Ask(t, l, us127Main, l.wt, "git checkout -- invoice.go"); decision == "deny" {
		t.Fatalf("AC-1 the main conversation's git checkout -- invoice.go in the story worktree was refused by %s, "+
			"so this row shows nothing: %s", rule, reason)
	}
	us127Let(t, l, us127Main, l.wt, "the story worktree", []string{
		"git --work-tree=. checkout -- invoice.go",
		"GIT_WORK_TREE=. git checkout -- invoice.go",
		"GIT_WORK_TREE=" + wt + " git checkout -- invoice.go",
		"git --work-tree=" + wt + " checkout -- invoice.go",
	})
}
