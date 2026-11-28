package cli

// US-128 AC-11: a person answers an escalation, starts the story and lifts its
// freeze in one act, `sdlc approve <ID> --unfreeze --reason "..."`, in their
// own terminal, and the session's next start resumes at Gate 3 with nothing
// more asked of them. Everything that can be checked is checked before
// anything is written, so the story is never left unfrozen and unapproved
// (D-8, THREATS T-3); any pending escalation may be answered so (D-9). Inside
// Claude Code it is refused as `sdlc approve` and `sdlc unfreeze` are, before
// anything is read (C-9). The shell's readings are internal/shellpolicy's
// us128_test.go.
//
// Helpers carry an au prefix, for approve and unfreeze.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

const auReason = "invoice_test asserts SDLC-E0001 where AC-1 names SDLC-E0002"

// auLock is the story's freeze file in its worktree.
func auLock(wt string) string { return filepath.Join(wt, ".sdlc", "state", "tests.lock") }

// auEscalated is US-001 in its worktree at the implementation, with its work
// written and the story handed to a person as frozen_test_wrong.
func auEscalated(t *testing.T) (main, wt string) {
	t.Helper()
	main, wt, _ = ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	wtMust(t, wt, ldSession, "", "escalate", "frozen_test_wrong", "--message", "AC-1: "+auReason)
	return main, wt
}

// auState is what a refused command must leave as it was: the record's bytes
// and the freeze's.
func auState(t *testing.T, main, wt string) string {
	t.Helper()
	lock := "(no freeze)"
	if raw, err := os.ReadFile(auLock(wt)); err == nil {
		lock = string(raw)
	}
	return wtRead(t, wtRecordPath(main, "US-001")) + "\n--- lock\n" + lock
}

// AC-11: the one act. From the person's terminal in the story's worktree the
// answer is recorded, the story is started, and the freeze is lifted with the
// person's reason on the record; Gate 3 and every gate after it are open
// again. The session's next start resumes the story, and its next gate is
// tests_frozen.
func TestAC11ApproveWithUnfreezeApprovesStartsAndLiftsTheFreezeInOneAct(t *testing.T) {
	t.Parallel()
	main, wt := auEscalated(t)
	approvals := len(swRecord(t, main, "US-001").Approvals)

	r := wtRun(t, wt, "", "", "approve", "US-001", "--unfreeze", "--reason", auReason)
	if r.code != 0 {
		t.Fatalf("sdlc approve US-001 --unfreeze --reason exited %d in a person's terminal:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if wtExists(auLock(wt)) {
		t.Error("tests.lock is still there: the freeze was not lifted")
	}
	rec := swRecord(t, main, "US-001")
	if got := len(rec.Approvals); got != approvals+1 {
		t.Errorf("the record has %d approvals, want %d: the answer is not on it", got, approvals+1)
	}
	if pending, ok := rec.PendingEscalation(); ok {
		t.Errorf("the escalation is still open: %+v", pending)
	}
	lifted := false
	for _, e := range rec.Events {
		lifted = lifted || e.Type == "unfreeze" && strings.Contains(e.Message, auReason)
	}
	if !lifted {
		t.Error("no unfreeze event carries the person's reason")
	}
	for _, g := range []model.Gate{model.GateTestsFrozen, model.GateImplementation} {
		if rec.Gates[g].Status == model.GatePass {
			t.Errorf("gate %s still stands passed after the freeze was lifted", g)
		}
	}
	if got := wtStatuses(t, main)["US-001"]; got != string(model.StatusInProgress) {
		t.Errorf("US-001 is %s after the one act, want in_progress", got)
	}

	if got := swStarted(t, wt, ldSession); got.Story != "US-001" || !got.Resume {
		t.Fatalf("the session's start gave %+v, want US-001 resumed", got)
	}
	if next := decode[statusPayload](t, wtMust(t, wt, ldSession, "", "status", "--json")).NextGate; next != string(model.GateTestsFrozen) {
		t.Errorf("the next gate is %q after the one act, want tests_frozen", next)
	}
}

// AC-11 with D-8: everything that can be checked is checked before anything
// is written. With no question open, with no reason, beside --reject, with no
// freeze to lift, with --reason and no --unfreeze, or run in a checkout other
// than the one holding the story, the command is refused for that, by a code,
// and the record, the story's status and the freeze are as they were: never
// unfrozen and not approved. The design review (architect F-3 and F-7,
// human-advocate F-1) asks that every such refusal say nothing was recorded,
// that a reason is never dropped without a word, that start's own refusals be
// checked before the approval is written, and that with nothing frozen the
// person be told to answer with plain approve.
func TestAC11ApproveWithUnfreezeChecksEverythingBeforeItWritesAnything(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T) (main, wt string)
		args  []string
		// inMain runs the command in the main checkout, not the story's.
		inMain bool
		// code is the refusal's code, where the row names one.
		code string
		// says is what more the refusal must say, where the row asks it.
		says func(t *testing.T, said string)
	}{
		{"AC-11 no question open", func(t *testing.T) (string, string) {
			t.Helper()
			main, wt, _ := ldWalkedFrom(t, ldWalk{})
			return main, wt
		}, []string{"approve", "US-001", "--unfreeze", "--reason", auReason}, false, "", nil},
		{"AC-11 no reason", auEscalated, []string{"approve", "US-001", "--unfreeze"}, false, "", nil},
		{"AC-11 an empty reason", auEscalated, []string{"approve", "US-001", "--unfreeze", "--reason", "  "}, false, "", nil},
		{"AC-11 beside --reject", auEscalated, []string{"approve", "US-001", "--unfreeze", "--reason", auReason, "--reject", "not this"}, false, "", nil},
		{"AC-11 no freeze to lift", func(t *testing.T) (string, string) {
			t.Helper()
			main := ldRepository(t, nil)
			wt := swCheckStarted(t, main, "US-001", ldSession, swStarted(t, main, ldSession))
			wtMust(t, wt, ldSession, "", "escalate", "spec_unclear", "--message", "which reading of AC-1?")
			return main, wt
		}, []string{"approve", "US-001", "--unfreeze", "--reason", auReason}, false, "", auPlainApprove},
		{"AC-11 --reason without --unfreeze", auEscalated, []string{"approve", "US-001", "--reason", auReason},
			false, "SDLC-E0034", func(t *testing.T, said string) {
				t.Helper()
				if !strings.Contains(said, "--reason") || !strings.Contains(said, "--unfreeze") {
					t.Errorf("the refusal of a reason given without --unfreeze does not name both flags:\n%s", said)
				}
			}},
		{"AC-11 the story held by another checkout", auEscalated, []string{"approve", "US-001", "--unfreeze", "--reason", auReason},
			true, "SDLC-E0050", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt := tc.setup(t)
			before := auState(t, main, wt)
			status := wtStatuses(t, main)["US-001"]
			dir := map[bool]string{false: wt, true: main}[tc.inMain]
			r := wtRun(t, dir, "", "", tc.args...)
			said := r.stdout + r.stderr
			if r.code == 0 {
				t.Fatalf("sdlc %s went ahead:\n%s", strings.Join(tc.args, " "), said)
			}
			if !strings.Contains(said, "SDLC-E") || strings.Contains(said, "unknown flag") {
				t.Errorf("sdlc %s was not refused by a code of its own:\n%s", strings.Join(tc.args, " "), said)
			}
			if tc.code != "" && !strings.Contains(said, tc.code) {
				t.Errorf("sdlc %s was not refused with %s:\n%s", strings.Join(tc.args, " "), tc.code, said)
			}
			if !strings.Contains(strings.ToLower(said), "nothing was recorded") {
				t.Errorf("the refusal does not say that nothing was recorded:\n%s", said)
			}
			if tc.says != nil {
				tc.says(t, said)
			}
			if after := auState(t, main, wt); after != before {
				t.Errorf("the refused command changed the record or the freeze")
			}
			if after := wtStatuses(t, main)["US-001"]; after != status {
				t.Errorf("US-001 is %s after the refused command, want %s as it was", after, status)
			}
		})
	}
}

// auPlainApprove holds the refusal of the one act with nothing frozen to
// naming plain `sdlc approve <ID>`, with no --unfreeze, as the answer.
func auPlainApprove(t *testing.T, said string) {
	t.Helper()
	if !regexp.MustCompile(`sdlc approve (?:US-001|<ID>)(?:$|[^ -]| [^-])`).MatchString(said) {
		t.Errorf("the refusal with nothing frozen does not name sdlc approve US-001 with no --unfreeze:\n%s", said)
	}
}

// AC-11 and THREATS T-3: inside Claude Code the one act is refused as approve
// and unfreeze are, whatever the order of its flags, before anything is read
// or written, by every marker Claude Code sets.
func TestAC11ApproveWithUnfreezeIsRefusedInsideClaudeCode(t *testing.T) {
	t.Parallel()
	main, wt := auEscalated(t)
	before := auState(t, main, wt)
	for _, args := range [][]string{
		{"approve", "US-001", "--unfreeze", "--reason", auReason},
		{"approve", "--unfreeze", "--reason", auReason, "US-001"},
		{"approve", "--unfreeze=true", "--reason=" + auReason, "US-001"},
	} {
		for _, m := range icMarkers {
			r := icRun(t, wt, map[string]string{m.name: m.value}, args...)
			if r.code == 0 || !strings.Contains(r.stderr, icInClaudeCode) {
				t.Errorf("sdlc %s with %s set exited %d, want %s:\n%s", strings.Join(args, " "), m.name, r.code, icInClaudeCode, r.stderr)
			}
		}
	}
	if after := auState(t, main, wt); after != before {
		t.Error("a refused approve --unfreeze changed the record or the freeze")
	}
}

// AC-11 with AC-10: the SDET's brief. The verifier marked a finding as one
// only a frozen test change fixes; after the one act and the session's start,
// status --json still lists it, marked, for the runbook to hand to the SDET at
// Gate 3.
func TestAC11TheFindingsThatAskedForATestChangeAreStillListedAfterTheOneAct(t *testing.T) {
	t.Parallel()
	_, wt, _ := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateVerifierReview)
	wtMust(t, wt, ldSession, "# verifier\n", "review", "add", "verifier_review", "verifier", "block",
		"--important", "1", "--needs-test-change", pvTestFinding)
	wtMust(t, wt, ldSession, "", "escalate", "frozen_test_wrong", "--message", "AC-1: "+auReason)
	wtMust(t, wt, "", "", "approve", "US-001", "--unfreeze", "--reason", auReason)
	swStarted(t, wt, ldSession)

	text := strings.TrimPrefix(pvTestFinding, "important internal/invoice_test.go: ")
	if marked := pvMarked(t, wtMust(t, wt, ldSession, "", "status", "--json")); !marked["verifier_review verifier: "+text] {
		t.Errorf("status --json no longer lists the verifier's marked finding after the one act: %v", marked)
	}
}
