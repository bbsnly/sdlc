package cli

// US-159 AC-4 and AC-5: what a command does not have to work out.
//
// How the decodes are counted. The store says "the backlog was decoded" at
// debug level where it decodes the backlog into stories, once for each decode,
// and a test installs a log handler that counts the line. ExecuteIn installs no
// handler of its own, so the test's is the one the command writes to. The
// default logger is the process's, so the counting test is not parallel.

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// u159Decoded is the message the store logs for each decode of the backlog.
const u159Decoded = "the backlog was decoded"

type u159Counter struct{ n *atomic.Int64 }

func (c u159Counter) Enabled(context.Context, slog.Level) bool { return true }
func (c u159Counter) Handle(_ context.Context, r slog.Record) error {
	if r.Message == u159Decoded {
		c.n.Add(1)
	}
	return nil
}
func (c u159Counter) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c u159Counter) WithGroup(string) slog.Handler      { return c }

// u159Counting makes the default logger count the decodes until the test ends.
func u159Counting(t *testing.T) *atomic.Int64 {
	t.Helper()
	logger, out, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	n := new(atomic.Int64)
	slog.SetDefault(slog.New(u159Counter{n}))
	return n
}

// AC-5, on the project where the most readers ask: a story worked in a linked
// worktree, claimed and active there, with sections kept for CODEMAP.md, which
// has every command look at the backlog before it runs.
func TestUS159AC5OneInvocationDecodesTheBacklogOnce(t *testing.T) {
	main, wt := ldWalked(t, ldWalk{})
	writeFile(t, main, ".git/sdlc/codemap/US-001.md", cmRefund)
	if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
		t.Fatalf("there is no linked worktree: %v", err)
	}
	for _, c := range []struct {
		name, dir, stdin string
		args             []string
		says             string
	}{
		{"status", wt, "", []string{"status"}, "US-001"},
		{"status --json", wt, "", []string{"status", "--json"}, "US-001"},
		{"status in the main checkout", main, "", []string{"status"}, "US-001"},
		{"artifact write", wt, "# Plan\n\nOne step.\n", []string{"artifact", "write", "plan"}, "PLAN.md"},
		{"artifact write --story", wt, "# Plan\n\nTwo steps.\n", []string{"artifact", "write", "plan", "--story", "US-001"}, "PLAN.md"},
		{"log", wt, "", []string{"log"}, "committed"},
		{"log --json", wt, "", []string{"log", "--json"}, `"ok":true`},
		{"doctor", wt, "", []string{"doctor"}, "backlog"},
		{"doctor --json", wt, "", []string{"doctor", "--json"}, "backlog"},
		{"doctor in the main checkout", main, "", []string{"doctor"}, "backlog"},
	} {
		t.Run("AC-5 "+c.name, func(t *testing.T) {
			n := u159Counting(t)
			r := wtRun(t, c.dir, ldSession, c.stdin, c.args...)
			// doctor exits as its checks say, which is not what is counted.
			if c.args[0] != "doctor" && r.code != 0 {
				t.Fatalf("AC-5 sdlc %s exited %d:\n%s", c.name, r.code, r.stderr)
			}
			if !strings.Contains(r.stdout, c.says) {
				t.Fatalf("AC-5 sdlc %s did not say %q:\n%s%s", c.name, c.says, r.stdout, r.stderr)
			}
			if got := n.Load(); got != 1 {
				t.Errorf("AC-5 sdlc %s decoded the backlog %d times, want once", c.name, got)
			}
		})
	}
	// What was decoded is not kept past its invocation.
	t.Run("AC-5 the next invocation decodes again", func(t *testing.T) {
		n := u159Counting(t)
		wtMust(t, wt, ldSession, "", "story", "list")
		wtMust(t, wt, ldSession, "", "story", "list")
		if got := n.Load(); got != 2 {
			t.Errorf("AC-5 two invocations of story list decoded the backlog %d times, want once each", got)
		}
	})
}

// AC-4 has held since 1082c8c, so this passes before the story: it is here so
// that it goes on holding. A gate's stamp is the tree hashed, or at
// tests_frozen the project's files listed and every test file hashed, and git
// is asked for either. Listing gates nobody has reviewed asks git for nothing.
// A recorded review at each of those two kinds of gate is the control: its
// stamp is worked out, and the count sees it.
func TestUS159AC4ReviewListWorksOutNoStampForAReviewerWithNoReview(t *testing.T) {
	root := gitProjectInitialised(t)
	mustRun(t, "start")
	u159Team(t, root, "test-reviewer", map[string]any{"enabled": true})
	log := countingGit(t)
	for _, args := range [][]string{
		{"review", "list"},
		{"review", "list", "--json"},
		{"review", "list", "--gate", "tests_frozen"},
		{"review", "list", "--gate", "design_review"},
		{"review", "list", "--gate", "verifier_review"},
		{"review", "list", "--gate", "code_review"},
	} {
		if got := asked(t, log, "", args...); got.all != 0 {
			t.Errorf("AC-4 sdlc %s with no review recorded ran git %d times, want none: there is no stamp to compare",
				strings.Join(args, " "), got.all)
		}
	}
	mustRunWith(t, "# Test reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "approve")
	if got := asked(t, log, "", "review", "list", "--gate", "tests_frozen"); got.all == 0 {
		t.Error("AC-4 the control: with a review recorded at tests_frozen its stamp asked git for nothing, so the count sees nothing")
	}
	startedAt(t, model.GateCodeReview)
	if got := asked(t, log, "", "review", "list", "--gate", "verifier_review"); got.all == 0 {
		t.Error("AC-4 the control: with a review recorded at verifier_review its stamp asked git for nothing, so the count sees nothing")
	}
}
