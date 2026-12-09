package shellpolicy

// US-127 AC-5 with D-15 and D-16: a subagent's command that makes a
// repository by one of git's own spellings -- git or hub init, init-db, clone,
// worktree add, submodule add, submodule update --init, scalar clone or
// register -- is refused with SDLC-E0101, whose route names
// `sdlc sandbox --agent <its name>`, inside a sandbox as anywhere else. The main
// conversation is not refused it by this rule, nor is any other git command a
// subagent runs, nor `go test`, whose repositories the hook never sees.
//
// Whether the call is a subagent's is the host's to say (D-9): the hook reads
// it from the payload through the host's profile and hands it on in the
// State's FromSubagent, a bool. The field is set here by name, through
// reflection, so that this package keeps compiling before it exists: until
// then every row fails on the field's absence. The agent's name in the route
// is the State's Agent, as the hook already fills it.

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const us127Code = "SDLC-E0101"

// us127Subagent is s as a subagent of the given role runs it, or the main
// conversation where role is "".
func us127Subagent(t *testing.T, s State, role string) State {
	t.Helper()
	field := reflect.ValueOf(&s).Elem().FieldByName("FromSubagent")
	if !field.IsValid() || field.Kind() != reflect.Bool || !field.CanSet() {
		t.Fatalf("AC-5 State has no settable bool FromSubagent, so the hook cannot say a call is a subagent's (D-9)")
	}
	field.SetBool(role != "")
	s.Agent = role
	return s
}

// us127Spellings are git's own ways of making a repository (D-16), with the
// wrappers and options the classifier already reads before a subcommand.
var us127Spellings = []string{
	"git init",
	"git init .",
	"git init proto",
	"git init-db",
	"git clone /work/main proto",
	"git clone --bare /work/main proto.git",
	"git clone --mirror /work/main proto.git",
	"git clone --shared /work/main proto",
	"git worktree add ../proto",
	"git worktree add -b spike ../proto",
	"hub init",
	"hub clone /work/main proto",
	"git submodule add /work/main vendor/main",
	"git submodule update --init",
	"git submodule update --init --recursive",
	"scalar clone /work/main proto",
	"scalar register",
	"git -C proto init",
	"git -c init.defaultBranch=main init",
	"git -c core.bare=true init proto",
	"git --no-pager clone /work/main proto",
	"env git init",
	"command git init",
	"mkdir proto && cd proto && git init",
	"git init && git add -A",
	"git status; git clone /work/main proto",
}

// us127Evasions are the spellings THREATS.md lists for Gate 3. Each reaches
// git's init or clone through another program, a shell, an alias, a variable
// or a quoted name. The classifier already reads through each of them, and
// the rule has to read through them too.
var us127Evasions = []string{
	`sh -c 'git init proto'`,
	`bash -c 'git init proto'`,
	`eval 'git init proto'`,
	`G=git; $G init proto`,
	`$(echo git) init proto`,
	`git -c alias.x=init x proto`,
	`GIT_CONFIG_PARAMETERS="'alias.x=init'" git x proto`,
	`V=init git --config-env=alias.x=V x proto`,
	`g''it init proto`,
	`\git init proto`,
	`/usr/bin/git init proto`,
	`echo proto | xargs git init`,
	`find . -maxdepth 0 -exec git init {} \;`,
	`nice git init proto`,
	`nohup git init proto`,
	`timeout 5 git init proto`,
	`exec git init proto`,
	`GIT_DIR=x git init`,
}

// us127Ambiguous are spellings the classifier cannot read one way: a program
// word and a subcommand that the shell has yet to expand. AC-5 counts an
// ambiguous reading as a repository made.
var us127Ambiguous = []string{
	`$G init proto`,
	`git $SUB proto`,
}

func TestUS127AC5ASubagentsRepositoryOfItsOwnIsRefusedWithTheSandboxCode(t *testing.T) {
	t.Parallel()
	s := us127Subagent(t, withShared(State{}, sharedLandings), "sdet")
	for _, command := range slices.Concat(us127Spellings, us127Evasions, us127Ambiguous) {
		f, ok := Inspect(command, s)
		switch {
		case !ok:
			t.Errorf("AC-5 a subagent was let through: %s", command)
		case f.Code != us127Code:
			t.Errorf("AC-5 %s was refused with code %q by %s, want %s (%s)", command, f.Code, f.Rule, us127Code, f.Reason)
		case !strings.Contains(f.Route, "sdlc sandbox --agent sdet"):
			t.Errorf("AC-5 the refusal of %s does not say to run `sdlc sandbox --agent sdet`: %s", command, f.Route)
		case f.Rule == "" || f.Reason == "":
			t.Errorf("AC-5 %s: finding = %+v, want a rule and a reason", command, f)
		}
	}
}

// PowerShell's call operator runs git as plainly as a bare word does.
func TestUS127AC5ASubagentsRepositoryThroughPowerShellIsRefusedWithTheSandboxCode(t *testing.T) {
	t.Parallel()
	s := us127Subagent(t, withShared(State{PowerShell: true}, sharedLandings), "sdet")
	for _, command := range []string{"& git clone /work/main proto", "& 'git' init proto", "git init proto"} {
		if f, ok := Inspect(command, s); !ok || f.Code != us127Code || !strings.Contains(f.Route, "sdlc sandbox --agent sdet") {
			t.Errorf("AC-5 PowerShell %s gave %+v (refused %v), want %s naming `sdlc sandbox --agent sdet`", command, f, ok, us127Code)
		}
	}
}

// The agent's name in the route is its own, so each parallel agent is sent to
// its own sandbox.
func TestUS127AC5TheRouteNamesTheSandboxOfTheAgentRefused(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"verifier", "red-team", "researcher"} {
		f, ok := Inspect("git init proto", us127Subagent(t, withShared(State{}, sharedLandings), role))
		if !ok || f.Code != us127Code || !strings.Contains(f.Route, "sdlc sandbox --agent "+role) {
			t.Errorf("AC-5 the %s's git init gave %+v (refused %v), want %s with `sdlc sandbox --agent %s`", role, f, ok, us127Code, role)
		}
	}
}

// D-15: a repository made inside the agent's sandbox lacks the sandbox's
// fsmonitor setting, so it is refused there too, while every other git
// command run there is not.
func TestUS127AC5InsideASandboxARepositoryOfItsOwnIsRefusedAndOtherGitCommandsAreNot(t *testing.T) {
	t.Parallel()
	const sandbox = "/work/own/gitdir/sdlc/sandboxes/A-1/sdet"
	s := us127Subagent(t, withShared(State{}, sharedLandings), "sdet")
	for _, command := range []string{"cd " + sandbox + " && git init nested", "git -C " + sandbox + " clone /work/main nested"} {
		if f, ok := Inspect(command, s); !ok || f.Code != us127Code {
			t.Errorf("D-15 %s was not refused with %s: %+v", command, us127Code, f)
		}
	}
	for _, command := range []string{
		"cd " + sandbox + " && git status",
		"cd " + sandbox + " && git add -A && git commit -m prototype",
		"cd " + sandbox + " && git diff HEAD",
		"cd " + sandbox + " && git log --oneline -5",
		"cd " + sandbox + " && git stash list",
	} {
		if f, ok := Inspect(command, s); ok && f.Code == us127Code {
			t.Errorf("AC-5 a git command that makes no repository was refused with %s: %s", us127Code, command)
		}
	}
}

// Not refused by this rule: the main conversation, a subagent's git command
// that makes no repository, and `go test`. The main conversation's
// `git worktree add` stays refused by worktree-through-the-tool (D-10).
func TestUS127AC5TheMainConversationOtherGitCommandsAndGoTestAreNotRefusedWithTheSandboxCode(t *testing.T) {
	t.Parallel()
	main := us127Subagent(t, withShared(State{}, sharedLandings), "")
	for _, command := range slices.Concat(us127Spellings, us127Evasions, us127Ambiguous) {
		if f, ok := Inspect(command, main); ok && f.Code == us127Code {
			t.Errorf("AC-5 the main conversation was refused %s with %s", command, us127Code)
		}
	}
	for _, command := range []string{"git init proto", "git clone /work/main proto"} {
		if f, ok := Inspect(command, main); ok {
			t.Errorf("AC-5 the main conversation was refused %s: %+v", command, f)
		}
	}
	wtRefusedAs(t, "git worktree add ../proto", main, "worktree-through-the-tool")

	sub := us127Subagent(t, withShared(State{}, sharedLandings), "implementer")
	for _, command := range []string{
		"git status",
		"git log --oneline -3",
		"git diff",
		"git show HEAD:go.mod",
		"git worktree list",
		"git submodule status",
		"git submodule update",
		"go test ./...",
		"go test -count=1 -run TestInit ./internal/gitx",
		"grep -rn 'git init' internal",
		"echo git init",
	} {
		if f, ok := Inspect(command, sub); ok && f.Code == us127Code {
			t.Errorf("AC-5 a subagent was refused %s with %s, which makes no repository", command, us127Code)
		}
	}
}
