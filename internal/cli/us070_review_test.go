package cli

// US-070 rows the design review asked for after the freeze (the person's
// unfreeze_for_review_rows). They hold where the lift of a block declined for
// maturity stops: never at verifier_review or tests_frozen, never for security
// on a story the record marks security-sensitive, never for a block with no
// listed important finding, never for a reason that only starts like one, and
// never at a level the record does not hold. They also hold what the kept
// record leaves readable once the promoted story starts again, what promote
// refuses at the level's directory, the count of frozen test rows, and the
// review limit's count of a block that can still be lifted. PLAN.md revision 2
// names the rules: LiftedForMaturity, MaturityLevel, KeepRecord's
// StateUnwritable (SDLC-E0006), trace's `earlier`, and saveReview's count.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// mrStartedAt is mtStarted for a story given maturity in the backlog, in a
// project set up by setup before the start, and taken through every gate before
// upTo. key names the template, which setup makes different.
func mrStartedAt(t *testing.T, key, maturity string, upTo model.Gate, setup func(t *testing.T, root string)) string {
	t.Helper()
	root := walkedCopy(t, "us070 review rows: "+key, func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		setup(t, root)
		mtSetStory(t, root, "maturity", maturity)
		mustRun(t, "start")
		reach(t, root, upTo)
	})
	chdir(t, root)
	return root
}

// mrSensitive is a poc story whose analysis found it security-sensitive, at the
// design review, with security given the instances named.
func mrSensitive(t *testing.T, instances int) string {
	t.Helper()
	root := walkedCopy(t, fmt.Sprintf("us070 review rows: security-sensitive poc, %d security", instances), func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		if instances > 1 {
			setTeamAgentOnDisk(t, root, "security", map[string]any{"instances": instances})
		}
		mtSetStory(t, root, "maturity", "poc")
		mustRun(t, "start")
		reach(t, root, model.GateAnalysis)
		satisfy(t, root, model.GateAnalysis)
		mustRun(t, "gate", "analysis", "pass", "--security-sensitive=true", "--note", "the story touches the session check")
		fdPassFrom(t, root, model.GateTestsFrozen, model.GateDesignReview)
	})
	chdir(t, root)
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Errorf("AC-6 the security-sensitive story is worked at %v, not poc", got)
	}
	return root
}

// mrReview is `sdlc review add` of one reviewer at a gate, with the important
// findings given, read as JSON.
func mrReview(t *testing.T, gate model.Gate, role, verdict string, findings ...string) arReview {
	t.Helper()
	args := []string{"review", "add", string(gate), role, verdict, "--json"}
	if verdict == "block" {
		args = append(args, "--important", strconv.Itoa(len(findings)))
	}
	for _, f := range findings {
		args = append(args, "--finding", f)
	}
	return decode[arReview](t, mustRunWith(t, "# "+role+"\n", args...))
}

// mrPasses holds whether `sdlc gate <gate> pass` passed.
func mrPasses(t *testing.T, gate model.Gate, why string, want bool) {
	t.Helper()
	r := run(t, "gate", string(gate), "pass", "--note", why)
	if got := r.code == 0; got != want {
		t.Errorf("%s: %s passed = %v, want %v:\n%s", why, gate, got, want, r.stderr)
	}
}

// mrWritten holds that HARDENING.md lists the text of a finding declined for
// maturity, whether or not the decline lifted its block (plan step 5).
func mrWritten(t *testing.T, root, text string) {
	t.Helper()
	got, ok := mtHardening(t, root)
	if !ok || !strings.Contains(got, text) {
		t.Errorf("AC-7 a finding declined as `maturity: poc` is not in HARDENING.md, %q (there: %v):\n%s", text, ok, got)
	}
}

// AC-6 and security F-1: the verifier's verdict is the floor's own check, so its
// block declined as `maturity: poc` still stops verifier_review until it
// reviews again, and the decline is in HARDENING.md all the same. The control:
// the code reviewer's block at code_review, declined the same way, is lifted.
func TestAC6AVerifierBlockIsNeverLiftedByADeclineForMaturity(t *testing.T) {
	t.Parallel()
	root := mrStartedAt(t, "poc at verifier_review", "poc", model.GateVerifierReview, func(*testing.T, string) {})
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Errorf("AC-6 the story is worked at %v, not poc", got)
	}
	const verifierFinding = "important internal/invoice_test.go: AC-1's test passes with a constant"
	mrReview(t, model.GateVerifierReview, "verifier", "block", verifierFinding)
	fdMustClose(t, model.GateVerifierReview, "verifier", "F-1", "--declined", "--reason", "maturity: poc")
	mrPasses(t, model.GateVerifierReview, "AC-6 the verifier's block declined as maturity: poc", false)
	mrWritten(t, root, "AC-1's test passes with a constant")
	mrReview(t, model.GateVerifierReview, "verifier", "approve")
	mrPasses(t, model.GateVerifierReview, "the verifier reviewed again and approved", true)

	approveWaited(t, model.GateCodeReview, "code-reviewer")
	mrReview(t, model.GateCodeReview, "code-reviewer", "block", "important internal/invoice.go: no test for an empty invoice")
	fdMustClose(t, model.GateCodeReview, "code-reviewer", "F-1", "--declined", "--reason", "maturity: poc")
	mrPasses(t, model.GateCodeReview, "AC-7 the control: the code reviewer's block declined as maturity: poc", true)
}

// AC-6 and security F-2: on a story the record marks security-sensitive, a
// block by security, by any instance of it or by its arbiter, declined as
// `maturity: poc`, still stops the gate until that reviewer reviews again, and
// the decline is in HARDENING.md. A block that is not lifted counts as any
// block does (the test reviewer's decision, round 4): at the limit the gate goes
// to security-arbiter, which reviews next, so a decline for maturity never keeps
// a sensitive story from the arbiter or a person. The architect's block on the
// same story is lifted (the control).
func TestAC6ASecurityBlockOnASecuritySensitiveStoryIsNeverLiftedByADeclineForMaturity(t *testing.T) {
	t.Parallel()
	t.Run("AC-6 security", func(t *testing.T) {
		t.Parallel()
		root := mrSensitive(t, 1)
		approveWaited(t, model.GateDesignReview, "architect", "security")
		mtBlock(t, mtImportant1)
		fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: poc")
		mrReview(t, model.GateDesignReview, "security", "block", "important internal/auth.go: the session check can be skipped")
		fdMustClose(t, model.GateDesignReview, "security", "F-1", "--declined", "--reason", "maturity: poc")
		if r := run(t, "gate", "design_review", "pass", "--note", "security's block declined as maturity: poc"); r.code == 0 ||
			!strings.Contains(r.stderr, "security blocked") {
			t.Errorf("AC-6 security's block declined as maturity: poc does not stand: the design review exit %d, want refused over security:\n%s",
				r.code, r.stderr)
		}
		mrWritten(t, root, "the session check can be skipped")
		second := mrReview(t, model.GateDesignReview, "security", "block", "important internal/auth.go: a second session is let through")
		if second.Arbiter != "security-arbiter" || second.HandedOver != "" {
			t.Errorf("AC-6 security's limit-th block, its first declined for maturity and not lifted, went to %q and handed over %q; "+
				"want security-arbiter, as for any block", second.Arbiter, second.HandedOver)
		}
		fdMustClose(t, model.GateDesignReview, "security", "F-2", "--declined", "--reason", "maturity: poc")
		mrPasses(t, model.GateDesignReview, "AC-6 security's limit-th block declined as maturity: poc", false)
		mrWritten(t, root, "a second session is let through")
		if r := runWith(t, "# security\n", "review", "add", "design_review", "security", "approve"); r.code == 0 {
			t.Error("AC-6 security reviewed again after its gate went to security-arbiter")
		}
		mrReview(t, model.GateDesignReview, "security-arbiter", "approve")
		mrPasses(t, model.GateDesignReview,
			"AC-7 the control: security-arbiter approved, and the architect's block is declined for maturity", true)
	})
	t.Run("AC-6 an instance of security", func(t *testing.T) {
		t.Parallel()
		root := mrSensitive(t, 2)
		approveWaited(t, model.GateDesignReview)
		mrReview(t, model.GateDesignReview, "security-2", "block", "important internal/auth.go: the token is compared in variable time")
		fdMustClose(t, model.GateDesignReview, "security-2", "F-1", "--declined", "--reason", "maturity: poc")
		mrPasses(t, model.GateDesignReview, "AC-6 security-2's block declined as maturity: poc", false)
		mrWritten(t, root, "the token is compared in variable time")
		mrReview(t, model.GateDesignReview, "security-2", "approve")
		mrPasses(t, model.GateDesignReview, "security-2 reviewed again and approved", true)
	})
	t.Run("AC-6 security's arbiter", func(t *testing.T) {
		t.Parallel()
		root := mrSensitive(t, 1)
		approveWaited(t, model.GateDesignReview, "security")
		mrReview(t, model.GateDesignReview, "security", "block", "important internal/auth.go: round 1")
		fdMustClose(t, model.GateDesignReview, "security", "F-1", "--declined", "--reason", "the plan's step 4 covers it")
		mrReview(t, model.GateDesignReview, "security", "block", "important internal/auth.go: round 2")
		fdMustClose(t, model.GateDesignReview, "security", "F-2", "--declined", "--reason", "the plan's step 4 covers it")
		mrReview(t, model.GateDesignReview, "security-arbiter", "block", "important internal/auth.go: the arbiter finds the check skippable")
		fdMustClose(t, model.GateDesignReview, "security-arbiter", "F-1", "--declined", "--reason", "maturity: poc")
		mrPasses(t, model.GateDesignReview, "AC-6 security-arbiter's block declined as maturity: poc", false)
		mrWritten(t, root, "the arbiter finds the check skippable")
		mrReview(t, model.GateDesignReview, "security-arbiter", "approve")
		mrPasses(t, model.GateDesignReview, "security-arbiter reviewed again and approved", true)
	})
}

// mrTestReviewed is a poc story at tests_frozen with the test reviewer on, its
// tests and test plan written, and no review of them yet.
func mrTestReviewed(t *testing.T) string {
	t.Helper()
	root := mrStartedAt(t, "poc at tests_frozen with the test reviewer on", "poc", model.GateTestsFrozen,
		func(t *testing.T, root string) {
			t.Helper()
			setTeamAgentOnDisk(t, root, "test-reviewer", map[string]any{"enabled": true})
		})
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Errorf("AC-6 the story is worked at %v, not poc", got)
	}
	writeFile(t, root, "internal/invoice_test.go", "package internal\n\n// AC-1\n")
	mustRunWith(t, "# Test plan\n", "artifact", "write", "test_plan")
	return root
}

// mrFrozen holds whether `sdlc freeze` went ahead.
func mrFrozen(t *testing.T, why string, want bool) {
	t.Helper()
	r := run(t, "freeze")
	if got := r.code == 0; got != want {
		t.Errorf("%s: the freeze went ahead = %v, want %v:\n%s%s", why, got, want, r.stdout, r.stderr)
	}
}

// AC-6 and red-team F-3: a block at tests_frozen is never lifted, so the test
// reviewer's block declined as `maturity: poc` still holds the freeze, and the
// decline is in HARDENING.md. A block whose important finding is counted and
// not listed has nothing a decline could name, and is never lifted either.
func TestAC6ABlockAtTestsFrozenOrOneWithNoImportantFindingListedIsNeverLifted(t *testing.T) {
	t.Parallel()
	t.Run("AC-6 the test reviewer's block declined for maturity", func(t *testing.T) {
		t.Parallel()
		root := mrTestReviewed(t)
		mrReview(t, model.GateTestsFrozen, "test-reviewer", "block", "important internal/invoice_test.go: AC-1 has no row")
		fdMustClose(t, model.GateTestsFrozen, "test-reviewer", "F-1", "--declined", "--reason", "maturity: poc")
		mrFrozen(t, "AC-6 the test reviewer's block declined as maturity: poc", false)
		mrPasses(t, model.GateTestsFrozen, "AC-6 the test reviewer's block declined as maturity: poc", false)
		mrWritten(t, root, "AC-1 has no row")
		mrReview(t, model.GateTestsFrozen, "test-reviewer", "approve")
		mrFrozen(t, "the test reviewer reviewed again and approved", true)
	})
	t.Run("AC-6 a block that counts an important finding and lists none", func(t *testing.T) {
		t.Parallel()
		mrTestReviewed(t)
		r := runWith(t, "# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "block", "--important", "1")
		if r.code != 0 {
			t.Fatalf("the test reviewer's block with no finding listed was refused, so nothing below means anything:\n%s", r.stderr)
		}
		mrFrozen(t, "AC-6 a block with no important finding listed", false)
		mrPasses(t, model.GateTestsFrozen, "AC-6 a block with no important finding listed", false)
	})
	t.Run("AC-6 the verifier's block that lists no finding", func(t *testing.T) {
		t.Parallel()
		mrStartedAt(t, "poc at verifier_review", "poc", model.GateVerifierReview, func(*testing.T, string) {})
		if got := mtStatus(t)["maturity"]; got != "poc" {
			t.Errorf("AC-6 the story is worked at %v, not poc", got)
		}
		r := runWith(t, "# verifier\n", "review", "add", "verifier_review", "verifier", "block", "--important", "1")
		if r.code != 0 {
			t.Fatalf("the verifier's block with no finding listed was refused, so nothing below means anything:\n%s", r.stderr)
		}
		mrPasses(t, model.GateVerifierReview, "AC-6 the verifier's block with no important finding listed", false)
	})
}

// AC-7 and the red team's prefix vector: only a reason that is exactly
// `maturity: <the record's level>` is a decline for maturity. One that starts
// so and says more, or spells the level otherwise, lifts nothing and is not
// written to HARDENING.md; the exact reason then does both (the control).
func TestAC7AReasonThatOnlyStartsWithTheMaturityIsNotADeclineForIt(t *testing.T) {
	t.Parallel()
	root := mtStarted(t, "poc", model.GateDesignReview)
	if got := mtStatus(t)["maturity"]; got != "poc" {
		t.Errorf("AC-7 the story is worked at %v, not poc", got)
	}
	approveWaited(t, model.GateDesignReview, "architect")
	mtBlock(t, mtImportant1)
	for _, reason := range []string{
		"maturity: poc and more", "maturity: poc.", "maturity: poc, mvp", "maturity: pocket",
		"maturity:poc", "maturity:  poc", "maturity: POC", "Maturity: poc",
	} {
		if r := fdClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", reason); r.code != 0 {
			continue // a decline refused is not a lift either
		}
		mrPasses(t, model.GateDesignReview, fmt.Sprintf("AC-7 the block declined as %q", reason), false)
		if text, _ := mtHardening(t, root); strings.Contains(text, "a negative total is not refused") {
			t.Errorf("AC-7 a decline as %q was written to HARDENING.md:\n%s", reason, text)
		}
	}
	fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "maturity: poc")
	mrPasses(t, model.GateDesignReview, "AC-7 the control: the block declined as exactly maturity: poc", true)
	mrWritten(t, root, "a negative total is not refused")
}

// AC-2, security F-4 and THREATS E-3: a record whose maturity is not one of the
// three, as a hand edit between stories can leave it, is read as production,
// the strictest, by status, the staffing and the trace, and no decline for
// maturity lifts its blocks or is written to HARDENING.md.
func TestAC2ARecordMaturityOutsideTheThreeReadsAsProduction(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"spike", "POC"} {
		t.Run("AC-2 the record says "+value, func(t *testing.T) {
			t.Parallel()
			root := mtStarted(t, "poc", model.GateDesignReview)
			if got := mtStatus(t)["maturity"]; got != "poc" {
				t.Errorf("AC-2 the story is worked at %v, not poc, before its record is edited", got)
			}
			editRecord(t, root, func(r map[string]any) { r["maturity"] = value })
			for what, args := range map[string][]string{
				"sdlc status --json":        {"status", "--json"},
				"sdlc staffing show --json": {"staffing", "show", "--json"},
				"sdlc trace US-001 --json":  {"trace", "US-001", "--json"},
			} {
				if got := decode[map[string]any](t, mustRun(t, args...))["maturity"]; got != "production" {
					t.Errorf("AC-2 %s reads the record's maturity %q as %v, want production", what, value, got)
				}
			}
			approveWaited(t, model.GateDesignReview, "architect")
			mtBlock(t, mtImportant1)
			for _, reason := range []string{"maturity: " + value, "maturity: poc"} {
				fdClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", reason)
				mrPasses(t, model.GateDesignReview, fmt.Sprintf("AC-2 a record of maturity %q, the block declined as %q", value, reason), false)
			}
			if text, ok := mtHardening(t, root); ok {
				t.Errorf("AC-2 a record of maturity %q, read as production, wrote HARDENING.md:\n%s", value, text)
			}
		})
	}
}

// mrEarlier is the `earlier` list of a story's trace entry, by key.
func mrEarlier(t *testing.T, what string, entry map[string]any) []map[string]any {
	t.Helper()
	list, ok := entry["earlier"].([]any)
	if !ok {
		t.Errorf("AC-10 %s has no `earlier` list: %v", what, entry["earlier"])
		return nil
	}
	var out []map[string]any
	for _, item := range list {
		if o, ok := item.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

// AC-10, AC-12 and architect F-1: once the promoted story is started again, its
// trace is the new iteration's, and the kept poc record is still read, as one
// item of `earlier` in JSON, on `sdlc trace US-001` and on the story's one row of
// `--all`, and as a block of its own in the text.
func TestAC10AC12TraceKeepsTheEarlierRecordAfterThePromotedStoryStartsAgain(t *testing.T) {
	t.Parallel()
	mtDoneWithDeclines(t)
	mustRun(t, "promote", "US-001", "mvp")
	mustRun(t, "start", "US-001")
	one := decode[map[string]any](t, mustRun(t, "trace", "US-001", "--json"))
	var all struct {
		Stories []map[string]any `json:"stories"`
	}
	if err := json.Unmarshal([]byte(mustRun(t, "trace", "--all", "--json").stdout), &all); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for _, s := range all.Stories {
		if s["story"] == "US-001" {
			rows = append(rows, s)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("AC-12 sdlc trace --all --json has %d rows for US-001, want one", len(rows))
	}
	for what, entry := range map[string]map[string]any{"sdlc trace US-001 --json": one, "sdlc trace --all --json": rows[0]} {
		if entry["maturity"] != "mvp" {
			t.Errorf("AC-12 %s gives maturity %v once the promoted story started again, want mvp", what, entry["maturity"])
		}
		earlier := mrEarlier(t, what, entry)
		if len(earlier) != 1 {
			t.Errorf("AC-10 %s holds %d earlier records, want the one poc record: %v", what, len(earlier), entry["earlier"])
			continue
		}
		e := earlier[0]
		if e["maturity"] != "poc" || e["frozen_test_rows"] != float64(1) || e["maturity_declines"] != float64(2) {
			t.Errorf("AC-10 %s gives the earlier record maturity %v, frozen_test_rows %v and maturity_declines %v, want poc, 1 and 2",
				what, e["maturity"], e["frozen_test_rows"], e["maturity_declines"])
		}
	}
	if text := mustRun(t, "trace", "US-001").stdout; mtLine(text, `(?i)^\s*earlier, at poc\b`) == "" {
		t.Errorf("AC-10 sdlc trace US-001 has no block headed `earlier, at poc`:\n%s", text)
	}
}

// AC-10 and security F-5: promote moves the record into the level's directory,
// so where a link or a file already stands at that name it refuses, with
// StateUnwritable naming it, and moves nothing.
func TestAC10PromoteRefusesALinkOrAFileWhereTheKeptRecordGoes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		put  func(t *testing.T, at string) func(t *testing.T)
	}{
		{"AC-10 a link at poc/", func(t *testing.T, at string) func(t *testing.T) {
			t.Helper()
			outside := t.TempDir()
			if err := os.Symlink(outside, at); err != nil {
				t.Skipf("symbolic links cannot be made here: %v", err)
			}
			return func(t *testing.T) {
				t.Helper()
				if fi, err := os.Lstat(at); err != nil || fi.Mode()&os.ModeSymlink == 0 {
					t.Errorf("AC-10 the link at poc/ was taken away or replaced (%v)", err)
				}
				if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
					t.Errorf("AC-10 promote wrote through the link: %v (%v)", entries, err)
				}
			}
		}},
		{"AC-10 a file at poc", func(t *testing.T, at string) func(t *testing.T) {
			t.Helper()
			writeFile(t, filepath.Dir(at), filepath.Base(at), "not a directory\n")
			return func(t *testing.T) {
				t.Helper()
				if raw, err := os.ReadFile(at); err != nil || string(raw) != "not a directory\n" {
					t.Errorf("AC-10 the file at poc was changed: %q (%v)", raw, err)
				}
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := mtDone(t, "poc")
			dir := filepath.Join(root, ".sdlc", "stories", "US-001")
			record, err := os.ReadFile(filepath.Join(dir, model.RecordFile))
			if err != nil {
				t.Fatal(err)
			}
			backlog, err := os.ReadFile(filepath.Join(root, "user_stories.json"))
			if err != nil {
				t.Fatal(err)
			}
			unchanged := c.put(t, filepath.Join(dir, "poc"))
			r := run(t, "promote", "US-001", "mvp")
			if r.code == 0 || !strings.Contains(r.stderr, "SDLC-E0006") || !strings.Contains(r.stderr, "poc") || !strings.Contains(r.stderr, "fix  ") {
				t.Errorf("AC-10 promote over %s: exit %d, want SDLC-E0006 naming poc and saying what to do:\n%s%s",
					c.name, r.code, r.stdout, r.stderr)
			}
			if after, err := os.ReadFile(filepath.Join(dir, model.RecordFile)); err != nil || string(after) != string(record) {
				t.Errorf("AC-10 the refused promote moved or changed the record (%v)", err)
			}
			if after, err := os.ReadFile(filepath.Join(root, "user_stories.json")); err != nil || string(after) != string(backlog) {
				t.Errorf("AC-10 the refused promote changed the backlog (%v)", err)
			}
			unchanged(t)
		})
	}
}

// AC-12, decision D-6 and the red team's constant vector: the frozen test rows
// are the test files new or changed since the story's base at its first freeze.
// That freeze holds three, one of them committed before the start, which is
// left out, so the rows are two, where the other rows' walks freeze one.
func TestAC12TwoNewTestFilesAtTheFirstFreezeAreTwoFrozenTestRows(t *testing.T) {
	t.Parallel()
	root := walkedCopy(t, "us070 review rows: two new test files frozen beside one from before the start", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		writeFile(t, root, "internal/tax_test.go", "package internal\n\n// trunk's, from before the story\n")
		commitEverything(t, root)
		mustRun(t, "start")
		reach(t, root, model.GateTestsFrozen)
		writeFile(t, root, "internal/refund_test.go", "package internal\n\n// AC-2\n")
		satisfy(t, root, model.GateTestsFrozen)
		mustRun(t, "gate", "tests_frozen", "pass", "--note", "2 criteria, 2 failing test files")
	})
	chdir(t, root)
	freeze, _ := mtStatus(t)["freeze"].(map[string]any)
	if freeze["files"] != float64(3) {
		t.Fatalf("the freeze holds %v test files, want the three, one of them from before the start, "+
			"so nothing below means anything: %v", freeze["files"], freeze)
	}
	if got := decode[map[string]any](t, mustRun(t, "trace", "US-001", "--json"))["frozen_test_rows"]; got != float64(2) {
		t.Errorf("AC-12 sdlc trace US-001 --json gives frozen_test_rows %v for a first freeze of two new test files "+
			"and one from before the start, want 2", got)
	}
	if text := mustRun(t, "trace", "US-001").stdout; mtLine(text, `(?i)\bfrozen test rows\b\D*\b2\b`) == "" {
		t.Errorf("AC-12 sdlc trace US-001 does not give 2 frozen test rows:\n%s", text)
	}
}

// AC-7 and architect F-4: the block being saved cannot have its findings
// declined yet, so where it could still be lifted it is not counted when the
// save decides on the arbiter or a hand-over. At poc the reviewer's limit-th
// block sends the gate to no arbiter, and the arbiter's limit-th hands nothing
// over; once declined as `maturity: poc` each is lifted and the gate passes.
// The control: at production the arbiter's limit-th block hands the story over.
func TestAC7ABlockAtTheReviewLimitThatIsDeclinedForMaturitySendsTheGateNowhere(t *testing.T) {
	t.Parallel()
	t.Run("AC-7 control: at production the arbiter's limit-th block hands the story over", func(t *testing.T) {
		t.Parallel()
		planned(t)
		arAdd(t, "architect", "block", 1)
		arAdd(t, "architect", "block", 2)
		arAdd(t, "architect-arbiter", "block", 1)
		if got := arAdd(t, "architect-arbiter", "block", 2); got.HandedOver != "review_not_converging" {
			t.Fatalf("the control does not hold: the arbiter's limit-th block at production gave %+v", got)
		}
	})
	t.Run("AC-7 at poc, the reviewer's limit-th block", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDesignReview)
		if got := mtStatus(t)["maturity"]; got != "poc" {
			t.Errorf("AC-7 the story is worked at %v, not poc", got)
		}
		approveWaited(t, model.GateDesignReview, "architect")
		mrReview(t, model.GateDesignReview, "architect", "block", "important internal/a.go: round 1")
		fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "the plan's step 2 covers it")
		second := mrReview(t, model.GateDesignReview, "architect", "block", "important internal/a.go: round 2")
		if second.Arbiter != "" || second.HandedOver != "" {
			t.Errorf("AC-7 the limit-th block, which could still be declined for maturity, went to %q and handed over %q",
				second.Arbiter, second.HandedOver)
		}
		fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "maturity: poc")
		if record := readRecord(t, root, "US-001"); len(record.Escalations) != 0 {
			t.Errorf("AC-7 the story was handed over: %+v", record.Escalations)
		}
		mrPasses(t, model.GateDesignReview, "AC-7 the limit-th block declined as maturity: poc", true)
	})
	t.Run("AC-7 at poc, the arbiter's limit-th block", func(t *testing.T) {
		t.Parallel()
		root := mtStarted(t, "poc", model.GateDesignReview)
		if got := mtStatus(t)["maturity"]; got != "poc" {
			t.Errorf("AC-7 the story is worked at %v, not poc", got)
		}
		approveWaited(t, model.GateDesignReview, "architect")
		arAdd(t, "architect", "block", 1)
		arAdd(t, "architect", "block", 2)
		fdMustClose(t, model.GateDesignReview, "architect", "F-1", "--declined", "--reason", "the arbiter rules on it")
		fdMustClose(t, model.GateDesignReview, "architect", "F-2", "--declined", "--reason", "the arbiter rules on it")
		mrReview(t, model.GateDesignReview, "architect-arbiter", "block", "important internal/a.go: the arbiter's round 1")
		fdMustClose(t, model.GateDesignReview, "architect-arbiter", "F-1", "--declined", "--reason", "the plan's step 2 covers it")
		limit := mrReview(t, model.GateDesignReview, "architect-arbiter", "block", "important internal/a.go: the arbiter's round 2")
		if limit.HandedOver != "" {
			t.Errorf("AC-7 the arbiter's limit-th block, which could still be declined for maturity, handed the story over: %q", limit.HandedOver)
		}
		if record := readRecord(t, root, "US-001"); len(record.Escalations) != 0 {
			t.Errorf("AC-7 the story was handed over: %+v", record.Escalations)
		}
		fdMustClose(t, model.GateDesignReview, "architect-arbiter", "F-2", "--declined", "--reason", "maturity: poc")
		mrPasses(t, model.GateDesignReview, "AC-7 the arbiter's limit-th block declined as maturity: poc", true)
	})
}
