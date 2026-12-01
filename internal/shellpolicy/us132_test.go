package shellpolicy

// US-132 AC-4, the shell's share. The implementer is refused `sdlc refreeze`
// under a rule of its own, implementer-does-not-refreeze (D-13), in every
// spelling the shell rules read a person's command through (u8Forms), with a
// long flag before the subcommand, and with a program word made on the line;
// every other agent may run it. refreeze runs the configured commands at the
// cut, so a line that changes their environment is refused under
// commands-run-as-configured, as `sdlc freeze` is (THREATS T-3). The SDET,
// and no other agent, writes a frozen or a new test file through the shell
// while the freeze stands (D-2, THREATS T-12): the lock still holds the bytes,
// so nothing sticks without a refreeze or a person's unfreeze.
//
// Not yet run under bash and zsh with a stand-in sdlc: that is the test
// plan's pass C. The spellings are u8Forms, which US-128 ran.

import (
	"strings"
	"testing"
)

const (
	u132Rule = "implementer-does-not-refreeze"
	u132Args = `US-001 --reason "the test asserted the old message"`
	// u132New is a test file the freeze does not hold.
	u132New = "internal/new_test.go"
)

// u132Agents are every agent but the implementer, the main conversation
// first.
var u132Agents = []string{"", "sdet", "test-reviewer", "verifier", "code-reviewer"}

// u132State is a session with aFrozenTest frozen, as agent.
func u132State(agent string, ps bool) State {
	return State{
		CommitReady: true, Agent: agent, PowerShell: ps,
		Frozen:  []string{aFrozenTest},
		IsTest:  func(p string) bool { return strings.HasSuffix(p, "_test.go") },
		NewTest: func(p string) bool { return p == u132New },
	}
}

// AC-4: the implementer is refused refreeze by its own rule in every spelling
// a person's command is read through. Where the same spelling of a harmless
// sdlc call is already refused for the implementer by another rule, that rule
// will do too: the spelling is refused, which is what the criterion asks.
func TestAC4TheImplementerIsRefusedRefreezeInEverySpelling(t *testing.T) {
	t.Parallel()
	for _, f := range u8Forms {
		command := strings.ReplaceAll(strings.ReplaceAll(f.form, "approve", "refreeze"), "ARGS", u132Args)
		harmless := strings.ReplaceAll(strings.ReplaceAll(f.form, "approve", "status"), "ARGS", "")
		t.Run("AC-4 "+f.name, func(t *testing.T) {
			t.Parallel()
			s := u132State("implementer", f.ps)
			got, ok := Inspect(command, s)
			if !ok {
				t.Fatalf("AC-4 the implementer may run %q", command)
			}
			if other, alsoRefused := Inspect(harmless, s); got.Rule != u132Rule && (!alsoRefused || other.Rule != got.Rule) {
				t.Errorf("AC-4 %q is refused by %s, want %s", command, got.Rule, u132Rule)
			}
		})
	}
}

// AC-4 with THREATS T-4: a long flag the root does not know before the
// subcommand, a program word made on the line, and one quoted apart are
// refused to the implementer too.
func TestAC4TheImplementerIsRefusedRefreezeBehindAFlagOrAMadeProgramWord(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		own     bool // refused under the rule of its own, not only as unread
	}{
		{"sdlc --json refreeze " + u132Args, true},
		{"sdlc --bogus x refreeze " + u132Args, true},
		{"sdlc --reason x refreeze " + u132Args, true},
		{"sd''lc refreeze " + u132Args, true},
		{`"sdlc" refreeze ` + u132Args, true},
		{`"$(command -v sdlc)" refreeze ` + u132Args, false},
		{`$(printf 'sd%s' lc) refreeze ` + u132Args, false},
		{`s=sdlc; $s refreeze ` + u132Args, false},
	} {
		t.Run("AC-4 "+tc.command, func(t *testing.T) {
			t.Parallel()
			got, ok := Inspect(tc.command, u132State("implementer", false))
			if !ok {
				t.Fatalf("AC-4 the implementer may run %q", tc.command)
			}
			if tc.own && got.Rule != u132Rule {
				t.Errorf("AC-4 %q is refused by %s, want %s", tc.command, got.Rule, u132Rule)
			}
		})
	}
}

// AC-4: the rule is the implementer's alone. The main conversation, the SDET
// and the reviewers may run refreeze; the AC-2 conditions are the binary's.
func TestAC4EveryAgentButTheImplementerMayRunRefreeze(t *testing.T) {
	t.Parallel()
	for _, agent := range u132Agents {
		for _, ps := range []bool{false, true} {
			command := "sdlc refreeze " + u132Args
			// refreeze runs the configured commands, so where the shell
			// refuses `sdlc freeze` to this agent, PowerShell's reading of a
			// run's environment included, refreeze may be refused by the same
			// rule; never by the implementer's.
			freeze, freezeRefused := Inspect("sdlc freeze "+u132Args, u132State(agent, ps))
			if got, ok := Inspect(command, u132State(agent, ps)); ok && (!freezeRefused || got.Rule != freeze.Rule) {
				t.Errorf("AC-4 agent %q (PowerShell %v): %q is refused by %s: %s", agent, ps, command, got.Rule, got.Reason)
			}
		}
	}
	// The rule names refreeze alone: the implementer's other sdlc calls are as before.
	if got, ok := Inspect("sdlc status", u132State("implementer", false)); ok {
		t.Errorf("AC-4 the implementer is refused sdlc status by %s", got.Rule)
	}
}

// AC-4 with D-13: refreeze joins the sdlc command list, so the project
// manager's allow-list reads it as sdlc's and refuses it.
func TestAC4TheProjectManagerIsRefusedRefreezeByItsAllowList(t *testing.T) {
	t.Parallel()
	command := "sdlc refreeze " + u132Args
	if got, ok := Inspect(command, u132State("project-manager", false)); !ok || got.Rule != "project-manager-only-staffs" {
		t.Errorf("AC-4 %q gives %+v (refused %v), want project-manager-only-staffs", command, got, ok)
	}
}

// AC-2(b) with D-13 and THREATS T-3: refreeze runs the configured commands at
// the cut, so a line that changes the environment they start with is refused,
// as it is for `sdlc freeze`; refreeze alone, and after a cd, is not.
func TestAC4RefreezeRunsAsConfiguredSoALineThatChangesItsEnvironmentIsRefused(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"GOFLAGS=-run=nothing sdlc refreeze " + u132Args,
		"env GOFLAGS=-mod=vendor sdlc refreeze " + u132Args,
		"export PATH=/tmp/fake:$PATH; sdlc refreeze " + u132Args,
		"unset GOFLAGS; sdlc refreeze " + u132Args,
		"PATH=/tmp/fake:$PATH sdlc --json refreeze " + u132Args,
	} {
		t.Run("AC-4 "+command, func(t *testing.T) {
			t.Parallel()
			if got, ok := Inspect(command, u132State("sdet", false)); !ok || got.Rule != us134EnvRule {
				t.Errorf("AC-4 %q gives %+v (refused %v), want %s", command, got, ok, us134EnvRule)
			}
		})
	}
	for _, command := range []string{"sdlc refreeze " + u132Args, "cd /tmp && sdlc refreeze " + u132Args} {
		if got, ok := Inspect(command, u132State("sdet", false)); ok && got.Rule == us134EnvRule {
			t.Errorf("AC-4 %q is refused by %s, which is for a changed environment", command, got.Rule)
		}
	}
}

// AC-1 and AC-2 with D-2 and THREATS T-12: under the freeze the SDET writes a
// frozen test file and a new one through the shell; the implementer, the main
// conversation and a reviewer are refused both, as today.
func TestAC4OnlyTheSDETWritesAFrozenOrANewTestFileThroughTheShell(t *testing.T) {
	t.Parallel()
	for _, path := range []string{aFrozenTest, u132New} {
		for _, command := range []string{
			"printf 'package internal\\n' > " + path,
			"cat <<'EOF' > " + path + "\npackage internal\nEOF",
			"sed -i.bak 's/old/new/' " + path,
		} {
			t.Run("AC-4 "+command, func(t *testing.T) {
				t.Parallel()
				if got, ok := Inspect(command, u132State("sdet", false)); ok {
					t.Errorf("AC-4 the SDET is refused %q by %s: %s", command, got.Rule, got.Reason)
				}
				for _, agent := range []string{"implementer", "", "test-reviewer", "verifier"} {
					if _, ok := Inspect(command, u132State(agent, false)); !ok {
						t.Errorf("AC-4 agent %q may run %q under the freeze", agent, command)
					}
				}
			})
		}
	}
}
