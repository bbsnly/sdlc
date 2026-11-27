package e2e

// US-070 AC-14 and AC-15, in the sandbox, with the built binary and the
// plugin's launcher: a story without maturity worked at
// backlog.default_maturity; a poc story whose backlog entry is edited to
// production after the start still recorded and read as poc; a finding
// declined with `maturity: poc` landing in HARDENING.md and not blocking;
// /sdlc:promote typed in Claude Desktop raising the done poc story to mvp and
// returning it to ready with its earlier record readable, and run by no route a
// model can start; and promote refused for a story not done, for a lower
// maturity, and from a model-driven session.

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const us070PromoteCode = "SDLC-E0096"

// editJSON rewrites a JSON file of the sandbox by key, as a person edits it.
func editJSON(t *testing.T, path string, change func(doc map[string]any)) {
	t.Helper()
	var doc map[string]any
	readJSON(t, path, &doc)
	change(doc)
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw)+"\n")
}

// storyKey sets one key of US-001 in the backlog, or reads it with value nil.
func storyKey(t *testing.T, repo, key string, value any) any {
	t.Helper()
	var got any
	editJSON(t, filepath.Join(repo, "user_stories.json"), func(doc map[string]any) {
		stories, _ := doc["stories"].([]any)
		for _, s := range stories {
			if story, _ := s.(map[string]any); story["id"] == "US-001" {
				if value != nil {
					story[key] = value
				}
				got = story[key]
			}
		}
	})
	return got
}

// maturityNow is the maturity `sdlc status --json` gives in dir.
func (sb sandbox) maturityNow(t *testing.T, dir string) any {
	t.Helper()
	stdout, stderr, code := sb.outcome(t, sandboxSession, dir, "", "status", "--json")
	if code != 0 {
		t.Fatalf("sdlc status --json exited %d:\n%s%s", code, stdout, stderr)
	}
	var status map[string]any
	if err := json.Unmarshal([]byte(stdout), &status); err != nil {
		t.Fatal(err)
	}
	return status["maturity"]
}

// promoteRefused is a person's promote refused with SDLC-E0096, changing nothing.
func (sb sandbox) promoteRefused(t *testing.T, dir string, args ...string) {
	t.Helper()
	before := loopRecord(t, sb.repo)
	r := sb.person(t, dir, append([]string{"promote"}, args...)...)
	if r.code == 0 || !strings.Contains(r.stderr, us070PromoteCode) {
		t.Errorf("AC-14 sdlc promote %s: exit %d, want %s\n%s%s", strings.Join(args, " "), r.code, us070PromoteCode, r.stdout, r.stderr)
	}
	if !maps.Equal(before, loopRecord(t, sb.repo)) {
		t.Errorf("AC-14 the refused sdlc promote %s changed the record", strings.Join(args, " "))
	}
}

func TestAC14InTheSandboxAStoryWithoutMaturityIsWorkedAtTheDefaultAndPromoteRefusesALowerOne(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	main := sb.repo
	editJSON(t, filepath.Join(main, ".sdlc", "config.json"), func(cfg map[string]any) {
		backlog, _ := cfg["backlog"].(map[string]any)
		if backlog == nil {
			backlog = map[string]any{"path": "user_stories.json"}
		}
		backlog["default_maturity"] = "mvp"
		cfg["backlog"] = backlog
	})
	sb.mustGit(t, main, "commit", "--quiet", "-am", "chore: work stories at mvp by default")
	sb.works(t, main, "", "", "start")
	if got := sb.maturityNow(t, sb.tree()); got != "mvp" {
		t.Fatalf("AC-14 a story without maturity is worked at %v, want backlog.default_maturity mvp", got)
	}

	t.Run("AC-14 promote refused for a story not done", func(t *testing.T) {
		sb.promoteRefused(t, main, "US-001", "production")
	})

	sb.worksEveryGate(t)
	sb.works(t, sb.tree(), "", "", "stop")
	if got := storiesOf(t, main); got["US-001"] != "done" {
		t.Fatalf("the story is %q at the end of the run, want done", got["US-001"])
	}

	t.Run("AC-14 promote refused for a lower maturity and the same one", func(t *testing.T) {
		sb.promoteRefused(t, main, "US-001", "poc")
		sb.promoteRefused(t, main, "US-001", "mvp")
	})

	t.Run("AC-14 promote refused from a model-driven session", func(t *testing.T) {
		before := loopRecord(t, main)
		r := sb.insideClaudeCode(t, sandboxSession, main, bashMarkers, "promote", "US-001", "production")
		if r.code == 0 || !strings.Contains(r.stderr, inClaudeCodeCode) {
			t.Errorf("AC-14 sdlc promote in a model's Bash: exit %d, want %s\n%s%s", r.code, inClaudeCodeCode, r.stdout, r.stderr)
		}
		if !maps.Equal(before, loopRecord(t, main)) {
			t.Error("AC-14 sdlc promote refused in a model's Bash changed the record")
		}
	})

	r := sb.person(t, main, "promote", "US-001", "production")
	if r.code != 0 {
		t.Fatalf("AC-14 a person's promote of the done mvp story to production: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := storiesOf(t, main); got["US-001"] != "ready" {
		t.Errorf("AC-14 the promoted story is %q, want ready", got["US-001"])
	}
}

func TestAC14AC15InTheSandboxAPocStoryHoldsItsMaturityAndATypedPromoteRaisesIt(t *testing.T) {
	parallel(t)
	sb := newSandbox(t)
	main, tree := sb.repo, sb.tree()
	storyKey(t, main, "maturity", "poc")
	sb.mustGit(t, main, "commit", "--quiet", "-am", "chore: US-001 is a proof of concept")
	sb.works(t, main, "", "", "start")

	t.Run("AC-14 a poc story edited to production after the start is still poc", func(t *testing.T) {
		storyKey(t, main, "maturity", "production")
		if got := sb.maturityNow(t, tree); got != "poc" {
			t.Errorf("AC-14 after the backlog was edited to production the story is read as %v, want poc", got)
		}
	})

	t.Run("AC-14 promote refused for a story not done, and its shell route to a model", func(t *testing.T) {
		sb.promoteRefused(t, main, "US-001", "mvp")
		for _, session := range []string{sandboxSession, sandboxOther} {
			sb.refuses(t, session, tree, map[string]any{"command": "sdlc promote US-001 mvp"}, "promote-is-a-human-decision")
		}
	})

	for gate := sb.nextGate(t); gate != string(model.GateCodeReview); gate = sb.nextGate(t) {
		sb.worksGate(t, model.Gate(gate))
	}

	t.Run("AC-14 a finding declined as maturity: poc goes to HARDENING.md and does not block", func(t *testing.T) {
		sb.works(t, tree, "code-reviewer", "# code-reviewer\n", "review", "add", "code_review", "code-reviewer", "block",
			"--important", "1", "--finding", "important invoice.go: a negative total is not refused")
		sb.works(t, tree, "", "", "finding", "close", "code_review", "code-reviewer", "F-1", "--declined", "--reason", "maturity: poc")
		sb.approvesGate(t, model.GateCodeReview, "code-reviewer")
		sb.works(t, tree, "", "", "gate", "code_review", "pass", "--note", "declined for maturity")
		raw, err := os.ReadFile(filepath.Join(main, ".sdlc", "stories", "US-001", "HARDENING.md"))
		if err != nil {
			t.Fatalf("AC-14 no HARDENING.md: %v", err)
		}
		for _, want := range []string{"code-reviewer", "F-1", "a negative total is not refused", "invoice.go"} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("AC-14 HARDENING.md does not hold %q:\n%s", want, raw)
			}
		}
	})

	sb.worksEveryGate(t)
	sb.works(t, tree, "", "", "stop")
	if got := storiesOf(t, main); got["US-001"] != "done" {
		t.Fatalf("the story is %q at the end of the run, want done", got["US-001"])
	}

	t.Run("AC-15 no model route runs /sdlc:promote", func(t *testing.T) {
		sb.noModelRouteRuns(t, main, "sdlc:promote", "US-001 mvp", "sdlc promote")
		if got := storiesOf(t, main); got["US-001"] != "done" {
			t.Fatalf("AC-15 a model's route promoted the story: it is %q", got["US-001"])
		}
	})

	t.Run("AC-14 AC-15 /sdlc:promote typed in Claude Desktop raises it to mvp and keeps its poc record", func(t *testing.T) {
		e := sb.expandsInClaudeCode(t, sandboxSession, main, desktopHook(t, sb), desktopTyped(sandboxSession, main, "sdlc:promote", "US-001 mvp"))
		if strings.Contains(e.shown(), "did not run") || !e.blocked() {
			t.Fatalf("AC-15 /sdlc:promote typed in Claude Desktop did not run: %q", e.raw)
		}
		if shown := e.shown(); !strings.Contains(shown, "US-001") || !strings.Contains(shown, "mvp") {
			t.Errorf("AC-15 the person was not shown what promote printed: %q", shown)
		}
		if got := storiesOf(t, main); got["US-001"] != "ready" {
			t.Errorf("AC-14 the promoted story is %q, want ready", got["US-001"])
		}
		if got := storyKey(t, main, "maturity", nil); got != "mvp" {
			t.Errorf("AC-14 the promoted story's maturity is %v, want mvp", got)
		}
		story := filepath.Join(main, ".sdlc", "stories", "US-001")
		for _, kept := range []string{filepath.Join("poc", model.RecordFile), "HARDENING.md"} {
			if _, err := os.Stat(filepath.Join(story, kept)); err != nil {
				t.Errorf("AC-14 promote did not keep %s: %v", kept, err)
			}
		}
		if r := sb.person(t, main, "log", "--all"); r.code != 0 || !strings.Contains(r.stdout, "US-001") {
			t.Errorf("AC-14 sdlc log --all does not read the earlier record: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		if r := sb.person(t, main, "trace", "US-001"); r.code != 0 || !strings.Contains(r.stdout, "poc") {
			t.Errorf("AC-14 sdlc trace US-001 does not read the earlier record: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	})

	sb.works(t, main, "", "", "start", "US-001")
	if got := sb.maturityNow(t, tree); got != "mvp" {
		t.Errorf("AC-14 the promoted story starts again at %v, want mvp", got)
	}
}
