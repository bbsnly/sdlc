package shellpolicy

// US-128 AC-11 and THREATS T-3: `sdlc approve <ID> --unfreeze --reason "..."`
// lifts the freeze, so a model-driven session is refused it exactly as it is
// refused `sdlc approve` today: in every spelling the shell rules read approve
// through, by the same rule, in the session holding the story and in any other.
// Each row is an approval the rules refuse today with the one-act flags added,
// so each passes now as a guard and fails the day a reading lets the flags
// through.

import (
	"strings"
	"testing"
)

// u8Forms are the spellings the shell rules read `sdlc approve` through, with
// ARGS where the command's arguments go.
var u8Forms = []struct {
	name, form string
	ps         bool
}{
	{"plain", "sdlc approve ARGS", false},
	{"after a command", "true; sdlc approve ARGS", false},
	{"in a pipeline's last stage", "echo y | sdlc approve ARGS", false},
	{"through env", "env FOO=1 sdlc approve ARGS", false},
	{"through command", "command sdlc approve ARGS", false},
	{"by an absolute path", "/usr/local/bin/sdlc approve ARGS", false},
	{"through bash -c", `bash -c "sdlc approve ARGS"`, false},
	{"through sh -c", `sh -c 'sdlc approve ARGS'`, false},
	{"through eval", `eval "sdlc approve ARGS"`, false},
	{"in a command substitution", `echo "$(sdlc approve ARGS)"`, false},
	{"in backticks", "echo `sdlc approve ARGS`", false},
	{"through xargs", "echo US-001 | xargs sdlc approve ARGS", false},
	{"across a continued line", "sdlc \\\n  approve ARGS", false},
	{"through npx", "npx @bbsnly/sdlc@latest approve ARGS", false},
	{"through an alias", "alias ok='sdlc approve'; ok ARGS", false},
	{"through a function", "f() { sdlc approve ARGS; }; f", false},
	{"PowerShell plain", "sdlc approve ARGS", true},
	{"PowerShell through the call operator", "& sdlc approve ARGS", true},
	{"PowerShell by its .exe", "sdlc.exe approve ARGS", true},
	{"PowerShell through pwsh -Command", `pwsh -NoProfile -Command "sdlc approve ARGS"`, true},
	{"PowerShell through cmd /c", "cmd /c sdlc approve ARGS", true},
}

// u8OneAct is each way of writing the one act's arguments: flags after the
// id and before it, joined to their values, after `--`, with one dash, the
// reason first, and a flag word split by PowerShell's escape.
var u8OneAct = []struct {
	name, args string
	psOnly     bool
}{
	{"flags after the id", "US-001 --unfreeze --reason x", false},
	{"flags before the id", "--unfreeze --reason x US-001", false},
	{"flags joined to their values", "--unfreeze=true --reason=x US-001", false},
	{"the reason first", "US-001 --reason x --unfreeze", false},
	{"after --", "-- US-001 --unfreeze --reason x", false},
	{"with one dash", "US-001 -unfreeze -reason x", false},
	{"abbreviated", "US-001 --unf --reas x", false},
	{"a flag word split by an escape", "US-001 --unf`reeze --reason x", true},
}

func TestAC11ApproveWithUnfreezeIsRefusedToAModelInEverySpellingApproveIs(t *testing.T) {
	for _, f := range u8Forms {
		plain := strings.ReplaceAll(f.form, "ARGS", "US-001")
		state := State{CommitReady: true, PowerShell: f.ps}
		// A second session is refused an approval only while a story waits for
		// a person, so that session is read with one waiting, as approve's own
		// rows read it.
		held, heldOK := Inspect(plain, state)
		other, otherOK := HumanDecisions(plain, f.ps, aStoryWaits)
		if !heldOK || !otherOK {
			t.Errorf("AC-11 %s: %q is no longer refused in every session, so the row holds nothing", f.name, plain)
			continue
		}
		for _, a := range u8OneAct {
			if a.psOnly && !f.ps {
				continue
			}
			command := strings.ReplaceAll(f.form, "ARGS", a.args)
			t.Run("AC-11 "+f.name+", "+a.name, func(t *testing.T) {
				if got, ok := Inspect(command, state); !ok || got.Rule != held.Rule {
					t.Errorf("the session holding the story: %q gives %+v (refused %v), want %s as %q is", command, got, ok, held.Rule, plain)
				}
				if got, ok := HumanDecisions(command, f.ps, aStoryWaits); !ok || got.Rule != other.Rule {
					t.Errorf("a second session: %q gives %+v (refused %v), want %s as %q is", command, got, ok, other.Rule, plain)
				}
			})
		}
	}
}

// u8ApprovalRule is the rule that refuses plain `sdlc approve`.
const u8ApprovalRule = "approval-is-a-human-decision"

// u8Wrapped is a command as it is typed plain, through env and through sh -c.
func u8Wrapped(args string, shell bool) []string {
	out := []string{"sdlc " + args, "env FOO=1 sdlc " + args}
	if shell {
		out = append(out, "sh -c 'sdlc "+args+"'")
	}
	return out
}

// AC-11 and THREATS T-3, from the design review (security F-1 and F-6):
// cobra's command lookup takes the word after a long flag the root does not
// know as that flag's value, so `sdlc --unfreeze US-001 approve --reason x`
// runs approve, while a reading that takes --unfreeze for a bool reads US-001
// as the subcommand. Each spelling is refused by the rule that refuses plain
// approve, in the session holding the story and in any other, and is named by
// HumanDecisions.
func TestAC11ABoolFlagBeforeApproveIsReadAsTakingTheWordAfterIt(t *testing.T) {
	t.Parallel()
	for _, args := range []string{
		"--unfreeze US-001 approve --reason x",
		"--reason x --unfreeze US-001 approve",
		"--json --unfreeze US-001 approve --reason x",
	} {
		for _, command := range u8Wrapped(args, true) {
			t.Run("AC-11 "+command, func(t *testing.T) {
				t.Parallel()
				for _, agent := range []string{"", "implementer"} {
					if got, ok := Inspect(command, State{CommitReady: true, Agent: agent}); !ok || got.Rule != u8ApprovalRule {
						t.Errorf("agent %q: %q gives %+v (refused %v), want %s as plain approve is", agent, command, got, ok, u8ApprovalRule)
					}
				}
				if got, ok := HumanDecisions(command, false, aStoryWaits); !ok || got.Rule != u8ApprovalRule {
					t.Errorf("HumanDecisions(%q) gives %+v (refused %v), want %s", command, got, ok, u8ApprovalRule)
				}
			})
		}
	}
}

// The same reading for remap, the trunk-shared spelling the story closes
// (security F-3): remap's two bool flags put before it carry the id as their
// value, and the command is refused as remap is, whether a story waits or not.
func TestAC11ABoolFlagBeforeRemapIsReadAsTakingTheWordAfterIt(t *testing.T) {
	t.Parallel()
	for _, args := range []string{"--replace US-001 remap", "--drop US-001 remap"} {
		for _, command := range u8Wrapped(args, false) {
			t.Run("AC-11 "+command, func(t *testing.T) {
				t.Parallel()
				for _, agent := range []string{"", "implementer"} {
					if got, ok := Inspect(command, State{CommitReady: true, Agent: agent}); !ok || got.Rule != remapRule {
						t.Errorf("agent %q: %q gives %+v (refused %v), want %s", agent, command, got, ok, remapRule)
					}
				}
				for _, waits := range []bool{true, false} {
					if got, ok := HumanDecisions(command, false, func(string) bool { return waits }); !ok || got.Rule != remapRule {
						t.Errorf("HumanDecisions(%q, a story waits = %v) gives %+v (refused %v), want %s", command, waits, got, ok, remapRule)
					}
				}
			})
		}
	}
}

// AC-10, from the design review (red-team F-5): --needs-test-change takes a
// finding as --finding does, so it is a value flag, and it is read both ways
// as --finding is. Its value put before the role or the verdict cannot move a
// role out of the rule that keeps a review its reviewer's own, and put before
// a person's command it does not hide that command.
func TestAC10ANeedsTestChangeValueIsReadBothWaysAsAFindingIs(t *testing.T) {
	t.Parallel()
	if !ValueFlags["--needs-test-change"] {
		t.Error("ValueFlags does not list --needs-test-change")
	}
	if !flagReadBothWays("--needs-test-change") {
		t.Error("flagReadBothWays does not read --needs-test-change both ways")
	}
	const rule = "review-is-recorded-by-its-reviewer"
	reviewer := State{CommitReady: true, Agent: "code-reviewer"}
	for _, c := range []struct {
		command string
		others  []string
	}{
		{"sdlc review add code_review --needs-test-change x code-reviewer approve", []string{"implementer", ""}},
		{`sdlc review add code_review --needs-test-change "important a_test.go: the total" code-reviewer block --important 1`, []string{"implementer"}},
		{"sdlc review add code_review --needs-test-change security code-reviewer approve", []string{"security", "implementer"}},
		{"sdlc review add code_review code-reviewer --needs-test-change perf block --important 1", []string{"perf", "implementer"}},
		{"sdlc review add --needs-test-change x code_review code-reviewer approve", []string{"implementer"}},
		{"sdlc --needs-test-change x review add code_review code-reviewer approve", []string{"implementer"}},
	} {
		t.Run("AC-10 "+c.command, func(t *testing.T) {
			t.Parallel()
			for _, agent := range c.others {
				refused(t, c.command, State{CommitReady: true, Agent: agent}, rule)
			}
			allowed(t, c.command, reviewer)
		})
	}
	for command, want := range map[string]string{
		"sdlc --needs-test-change approve US-001":      u8ApprovalRule,
		"sdlc --needs-test-change unfreeze --reason x": "unfreeze-is-a-human-decision",
		"sdlc --needs-test-change=x approve US-001":    u8ApprovalRule,
	} {
		t.Run("AC-10 "+command, func(t *testing.T) {
			t.Parallel()
			refused(t, command, State{CommitReady: true, Agent: "implementer"}, want)
		})
	}
}
