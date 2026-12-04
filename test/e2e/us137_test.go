package e2e

// US-137 AC-9 in a sandbox: with commands.run set, the verification gate is
// refused while VERIFICATION.md has no `## Run` naming a criterion; a story
// recorded `needed` at Gate 2 is listed as owing a run once it lands; the
// person's `sdlc approve <ID> --ran` clears it; and --ran is refused to a
// model's session as approve is, by the hook and by the binary, at the moment
// it matters: just after the landing, with no story active and none waiting
// (THREATS, elevation of privilege). internal/cli holds the edges.

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// setsTheRunCommand sets commands.run on trunk before the story starts, so
// that the story's worktree is cut with it.
func (sb sandbox) setsTheRunCommand(t *testing.T, command string) {
	t.Helper()
	path := filepath.Join(sb.repo, ".sdlc", "config.json")
	var cfg map[string]any
	readJSON(t, path, &cfg)
	commands, _ := cfg["commands"].(map[string]any)
	if commands == nil {
		commands = map[string]any{}
	}
	commands["run"] = command
	cfg["commands"] = commands
	writeJSON(t, path, cfg)
	sb.mustGit(t, sb.repo, "add", "-A")
	sb.mustGit(t, sb.repo, "commit", "--quiet", "-m", "chore: set the run command")
}

// us137Owed is what `sdlc status` and `sdlc trace --all`, text and JSON, each
// list as owing a real run, run in dir as the session under test.
func (sb sandbox) us137Owed(t *testing.T, dir string) map[string][]string {
	t.Helper()
	// The list straight after the colon, so that an id the line repeats after
	// it, in the command that clears one, is not counted twice.
	line := regexp.MustCompile(`(?m)\bowed runs: ([A-Z][A-Z0-9]*-\d+(?:(?:,? and |, ?| )[A-Z][A-Z0-9]*-\d+)*)`)
	id := regexp.MustCompile(`[A-Z][A-Z0-9]*-\d+`)
	text := func(args ...string) []string {
		var ids []string
		for _, m := range line.FindAllStringSubmatch(sb.works(t, dir, "", "", args...), -1) {
			ids = append(ids, id.FindAllString(m[1], -1)...)
		}
		slices.Sort(ids)
		return ids
	}
	listed := func(args ...string) []string {
		var v struct {
			OwedRuns []string `json:"owed_runs"`
		}
		if err := json.Unmarshal([]byte(sb.works(t, dir, "", "", args...)), &v); err != nil {
			t.Fatalf("sdlc %s printed something that is not JSON: %v", strings.Join(args, " "), err)
		}
		slices.Sort(v.OwedRuns)
		return v.OwedRuns
	}
	return map[string][]string{
		"sdlc status":             text("status"),
		"sdlc status --json":      listed("status", "--json"),
		"sdlc trace --all":        text("trace", "--all"),
		"sdlc trace --all --json": listed("trace", "--all", "--json"),
	}
}

func (sb sandbox) us137Lists(t *testing.T, dir, when string, want ...string) {
	t.Helper()
	for what, got := range sb.us137Owed(t, dir) {
		if !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("AC-9 %s, %s lists %v as owing a run, want %v", when, what, got, want)
		}
	}
}

// us137Analyses is Gate 2 as the runbook works it, recorded with the real run.
func (sb sandbox) us137Analyses(t *testing.T, realRun string) {
	t.Helper()
	tree := sb.tree()
	sb.works(t, tree, "researcher", sandboxAnalysis+"\n## Real run\n\nNeeded: the story prints a command a person runs.\n",
		"artifact", "write", "analysis")
	sb.works(t, tree, "researcher", sandboxThreats, "artifact", "write", "threats")
	if sb.statusStaffing(t) == "none" {
		sb.works(t, tree, "project-manager", staffingDocument(t), "staffing", "set")
	}
	sb.approvesGate(t, model.GateAnalysis)
	sb.works(t, tree, "", "", "gate", string(model.GateAnalysis), "pass", "--security-sensitive=false", "--real-run", realRun)
}

func TestUS137AC9TheRunIsHeldAtGate6AndAnOwedRunIsListedUntilAPersonRecordsIt(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	sb.setsTheRunCommand(t, "true")
	main := sb.repo
	sb.works(t, main, "", "", "start")
	tree := sb.tree()
	for gate := sb.nextGate(t); gate != string(model.GateVerification); gate = sb.nextGate(t) {
		if gate == string(model.GateAnalysis) {
			sb.us137Analyses(t, "needed")
			continue
		}
		sb.worksGate(t, model.Gate(gate))
	}

	t.Run("AC-9 the verification gate is refused with commands.run set and no ## Run", func(t *testing.T) {
		sb.works(t, tree, "verifier", sandboxVerification, "artifact", "write", "verification")
		r := sb.does(t, tree, "", "", "gate", string(model.GateVerification), "pass", "--note", "every command green")
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E0100") || !strings.Contains(r.stderr, "commands.run") {
			t.Fatalf("AC-9 gate verification pass with no `## Run`: exit %d\nstdout %q\nstderr %q\nwant SDLC-E0100 naming commands.run",
				r.code, r.stdout, r.stderr)
		}
		if gate := sb.nextGate(t); gate != string(model.GateVerification) {
			t.Fatalf("AC-9 the refused pass moved the story on to %q", gate)
		}
	})

	sb.works(t, tree, "verifier", "# Verification\n\n## Run\n\nCommand: `true`, exit status 0.\n\n- AC-1: the command ran and exited 0.\n",
		"artifact", "write", "verification")
	sb.works(t, tree, "", "", "gate", string(model.GateVerification), "pass", "--note", "every command green, and the run")
	sb.worksEveryGate(t)
	sb.us137Lists(t, tree, "before the story has landed")
	sb.works(t, tree, "", "", "stop")
	if got := storiesOf(t, main); got["US-001"] != "done" {
		t.Fatalf("the story is %q after the stop, want done", got["US-001"])
	}

	sb.us137Lists(t, main, "after a story recorded needed landed", "US-001")

	t.Run("AC-9 --ran is refused to a model's session as approve is", func(t *testing.T) {
		const command = `sdlc approve US-001 --ran "the model ran it"`
		// No story is active and none waits: the moment the rule used to let
		// approve through.
		for _, session := range []string{sandboxSession, sandboxOther} {
			sb.refuses(t, session, main, map[string]any{"command": command}, "approval-is-a-human-decision")
		}
		// And the binary refuses it in a session's environment, whatever the
		// hook let through.
		stdout, stderr, code := sb.outcome(t, sandboxSession, main, "", "approve", "US-001", "--ran", "the model ran it")
		if code != 1 || stdout != "" || !strings.Contains(stderr, inClaudeCodeCode) {
			t.Errorf("AC-9 approve --ran in a session's environment: exit %d\nstdout %q\nstderr %q\nwant %s",
				code, stdout, stderr, inClaudeCodeCode)
		}
		sb.us137Lists(t, main, "after --ran was refused to a session", "US-001")
	})

	t.Run("AC-9 sdlc approve --ran, by a person, clears it", func(t *testing.T) {
		r := sb.person(t, main, "approve", "US-001", "--ran", "ran sdlc in a scratch repository; it printed the id")
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("AC-9 approve --ran, by the harness: exit %d\nstdout %q\nstderr %q", r.code, r.stdout, r.stderr)
		}
		sb.us137Lists(t, main, "after the person recorded the run")
	})
}
