package hook

// US-070 AC-15: /sdlc:promote <ID> <maturity> typed by a person at the prompt
// runs `sdlc promote` with the words typed, and is refused on every route a
// model can start, by the check US-130 builds for the person's other slash
// commands, with the same refusal where that check cannot be read. AC-11 and
// THREATS E-1: a model's shell is refused `sdlc promote` in every session, as
// it is `sdlc approve`.

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/model"
)

// donePoc is a project whose story A-1 was worked at poc and passed every gate:
// done in the backlog, and no iteration running.
func donePoc(t *testing.T, root string) {
	t.Helper()
	at := time.Now()
	record := model.NewRecord("A-1", at)
	for _, g := range model.Gates {
		record.SetGate(g, model.GatePass, "passed", at)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["maturity"] = "poc"
	if raw, err = json.Marshal(fields); err != nil {
		t.Fatal(err)
	}
	write(t, root, ".sdlc/stories/A-1/gate-record.json", string(raw))
	write(t, root, "user_stories.json", `{"stories":[{"id":"A-1","title":"Invoices","status":"done","maturity":"poc"}]}`+"\n")
	for _, name := range []string{"active", "session"} {
		if err := os.Remove(filepath.Join(root, ".sdlc", "state", name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
}

func TestAC15APromoteTypedInClaudeDesktopRunsPromoteWithTheWordsTyped(t *testing.T) {
	t.Parallel()
	t.Run("AC-15 the words reach sdlc promote", func(t *testing.T) {
		t.Parallel()
		root := inGit(donePoc)(t)
		var got []string
		runner := func(_ string, _ func(string) string, args []string, _ io.Reader, _ io.Writer, _ io.Writer) int {
			got = args
			return 0
		}
		r := expand(t, typed(root, "session-b", "sdlc:promote", "A-1 mvp"), realHookEnv(root, "session-b", nil), runner)
		if !slices.Equal(got, []string{"promote", "A-1", "mvp"}) {
			t.Fatalf("AC-15 /sdlc:promote A-1 mvp ran %q, want promote A-1 mvp:\n%s", got, r.shown())
		}
	})
	for _, c := range []personsCase{
		{"AC-15 promote of a done poc story", inGit(donePoc), "sdlc:promote", "A-1 mvp", []string{"promote", "A-1", "mvp"}, true},
		{"AC-15 promote of a story under way", inGit(func(*testing.T, string) {}), "sdlc:promote", "A-1 mvp", []string{"promote", "A-1", "mvp"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			showsWhatTheTerminalShows(t, c, func(root string) func(string) string {
				return realHookEnv(root, "session-b", nil)
			})
		})
	}
}

func TestAC15NoRouteAModelCanStartRunsPromote(t *testing.T) {
	t.Parallel()
	// The control: the same line typed in the person's own session in Claude
	// Desktop runs. Without it every row below passes on a hook that runs
	// nothing.
	root := inGit(donePoc)(t)
	calls := 0
	expand(t, typed(root, "session-b", "sdlc:promote", "A-1 mvp"), realHookEnv(root, "session-b", nil), counted(&calls))
	if calls != 1 {
		t.Fatalf("AC-15 control: the person's own /sdlc:promote in Claude Desktop ran %d commands, want 1", calls)
	}
	for _, route := range modelRoutes() {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			root := inGit(donePoc)(t)
			before := files(t, root)
			payload := typed(root, "session-nested", "sdlc:promote", "A-1 mvp")
			if route.edit != nil {
				route.edit(payload)
			}
			calls := 0
			r := expand(t, payload, changedHook(root, "session-nested", route.change, route.drop...), counted(&calls))
			if calls != 0 {
				t.Errorf("AC-15 /sdlc:promote was run %d times", calls)
			}
			if diff := sameFiles(before, files(t, root)); len(diff) > 0 {
				t.Errorf("AC-15 /sdlc:promote changed the project:\n%s", strings.Join(diff, "\n"))
			}
			if r.blocked() {
				if shown := r.shown(); !strings.Contains(shown, "/sdlc:promote did not run") || !strings.Contains(shown, "sdlc promote") {
					t.Errorf("AC-15 the answer does not say that /sdlc:promote did not run and that a person types sdlc promote:\n%s", shown)
				}
			}
			if ctx := r.HookSpecificOutput.AdditionalContext; ctx != "" {
				t.Errorf("AC-15 the hook put text into the model's context: %q", ctx)
			}
		})
	}
}

// Where the check cannot be read, promote is refused as approve is: it does
// not run, and the person is told what was not read and where to type it.
func TestAC15WhereTheCheckCannotBeReadPromoteIsRefusedAsApproveIs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change map[string]string
		drop   []string
		names  string
	}{
		{"AC-15 no agent variable", nil, []string{"AI_AGENT"}, "AI_AGENT"},
		{"AC-15 a model's tool's label", map[string]string{"AI_AGENT": us130ToolLabel}, nil, "AI_AGENT"},
		{"AC-15 CLAUDE_CODE_SESSION_ATTENDED=0", map[string]string{"CLAUDE_CODE_SESSION_ATTENDED": "0"}, nil, "CLAUDE_CODE_SESSION_ATTENDED"},
		{"AC-15 GIT_EDITOR=true", map[string]string{"GIT_EDITOR": "true"}, nil, "GIT_EDITOR"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			shownFor := func(name, args string) (string, int) {
				root := inGit(donePoc)(t)
				calls := 0
				r := expand(t, typed(root, "session-b", "sdlc:"+name, args), changedHook(root, "session-b", c.change, c.drop...), counted(&calls))
				return r.shown(), calls
			}
			approve, _ := shownFor("approve", "A-1")
			if !strings.Contains(approve, "/sdlc:approve did not run") {
				t.Fatalf("the control does not hold: /sdlc:approve was not refused:\n%s", approve)
			}
			promote, calls := shownFor("promote", "A-1 mvp")
			if calls != 0 {
				t.Errorf("AC-15 /sdlc:promote ran %d times", calls)
			}
			for _, want := range []string{"/sdlc:promote did not run", c.names, "`!sdlc promote", "Claude Desktop", "outside Claude Code"} {
				if !strings.Contains(promote, want) {
					t.Errorf("AC-15 the refusal of /sdlc:promote does not say %q, as approve's does:\n%s", want, promote)
				}
			}
		})
	}
}

// AC-11 and THREATS E-1: a model's shell is refused `sdlc promote` in every
// session, with a story under way, waiting, or done and none running.
func TestAC11AModelsShellIsRefusedPromoteInEverySession(t *testing.T) {
	t.Parallel()
	underWay := loopProject(t)
	waiting := loopProject(t)
	escalated(t, waiting, false)
	done := loopProject(t)
	donePoc(t, done)
	for name, root := range map[string]string{"under way": underWay, "waiting": waiting, "done": done} {
		for _, session := range []string{working, "session-b", ""} {
			for _, cmd := range []string{
				"sdlc promote A-1 mvp",
				"go run ./cmd/sdlc promote A-1 production",
				"sdlc status && sdlc promote A-1 mvp",
				"bash -c 'sdlc promote A-1 mvp'",
			} {
				if !denied(call(t, inSession(command(root, "", cmd), session), noEnv)) {
					t.Errorf("AC-11 a story %s, session %q: %q went through", name, session, cmd)
				}
			}
		}
	}
}
