package cli

// US-128 AC-4, AC-5 and AC-12: a rebase costs only what it changed.
//
//   - AC-4: where the story's own change, measured from where the reviewed
//     branch met trunk, is line for line the reviewed change in both
//     directions after a rebase, whether a person or the stop ran it, the
//     Gate 6 and Gate 7 reviews stand, during the iteration and at the stop,
//     without SDLC-E0029. That takes in US-048's case: a story rebased,
//     reopened and reworked, and rebased again.
//   - AC-5: HEAD moved before Gate 8 only onto a trunk commit that holds the
//     story's recorded base, with no commits of the story's own, is taken as
//     the base by the next gate, without SDLC-E0046.
//   - AC-12: a person's pre-commit approval stands across such a rebase, and
//     neither the commit gate nor the stop asks for it again with SDLC-E0037.
//
// Each holds the other side too: a rebase that brings a line of its own, or a
// HEAD moved by a commit of the story's or onto one trunk does not hold, is
// refused as today. Everything here reads what a caller sees; helpers carry an
// rb prefix, for rebased.

import (
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// rbFresh holds `sdlc review list --json` to no stale review at the gates
// given.
func rbFresh(t *testing.T, wt string, gates ...model.Gate) {
	t.Helper()
	listed := decode[reviewListPayload](t, wtMust(t, wt, ldSession, "", "review", "list", "--json"))
	for _, r := range listed.Reviews {
		for _, g := range gates {
			if r.Gate == string(g) && r.Stale {
				t.Errorf("review list says %s's review at %s is stale after a rebase that left the change as reviewed", r.Role, r.Gate)
			}
		}
	}
}

// rbReviews is how many reviews US-001's record holds.
func rbReviews(t *testing.T, main string) int {
	t.Helper()
	return len(swRecord(t, main, "US-001").Reviews)
}

// rbNoneAgain holds the record to the reviews it had.
func rbNoneAgain(t *testing.T, main string, reviews int) {
	t.Helper()
	if got := rbReviews(t, main); got != reviews {
		t.Errorf("the record has %d reviews, want the %d it had: none was asked for again", got, reviews)
	}
}

// rbPasses runs a gate that has to pass, and holds what it printed to none of
// the refusals named.
func rbPasses(t *testing.T, wt string, gate model.Gate, note string, codes ...string) {
	t.Helper()
	r := wtRun(t, wt, ldSession, "", "gate", string(gate), "pass", "--note", note)
	said := r.stdout + r.stderr
	if r.code != 0 {
		t.Fatalf("gate %s pass exited %d:\n%s", gate, r.code, said)
	}
	for _, code := range codes {
		if strings.Contains(said, code) {
			t.Errorf("gate %s pass printed %s:\n%s", gate, code, said)
		}
	}
}

// rbLedgerStory is a finished story in its worktree in a repository whose
// trunk holds ledger.go, otLedger, with the story's own line in it beside
// "// seven", and the bookkeeper's commit on its branch.
func rbLedgerStory(t *testing.T) (main, wt string) {
	t.Helper()
	main = lxRepository(t, nil, nil)
	otIdentity(t, main)
	swCommitFile(t, main, "ledger.go", otLedger, "the ledger")
	wt = ldStarted(t, main)
	ldWork(t, wt)
	writeFile(t, wt, "ledger.go", strings.Replace(otLedger, "// seven\n", "// seven, as the story has it\n", 1))
	swPass(t, wt, ldSession, model.GateImplementation, "")
	ldBookkeeping(t, wt)
	return main, wt
}

// rbTrunkLine is another story changing one line of ledger.go on trunk, as
// trunk has the file then.
func rbTrunkLine(t *testing.T, main, from, to string) string {
	t.Helper()
	ledger, _ := otAt(t, main, "refs/heads/main", "ledger.go")
	return swCommitFile(t, main, "ledger.go", strings.Replace(ledger, from, to, 1), "another story's line in ledger.go")
}

// ---------------------------------------------------------------- AC-4

// AC-4 during the iteration: the verifier's and the code reviews were
// recorded on the story's work, which is then committed and rebased by hand
// onto a trunk that moved. The story's change is the one reviewed, line for
// line, so review list shows no review stale, and the commit gate passes with
// no SDLC-E0029 and no review recorded again.
func TestAC4TheReviewsOfTheWorkStandAcrossARebaseBeforeTheCommitGate(t *testing.T) {
	t.Parallel()
	main, wt, _ := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	moved := ldMoveTrunk(t, main)
	ldRebase(t, wt)
	reviews := rbReviews(t, main)

	rbFresh(t, wt, model.GateVerifierReview, model.GateCodeReview)
	rbPasses(t, wt, model.GateCommit, "committed after a rebase, on the reviews it had", ldStale)
	rbNoneAgain(t, main, reviews)
	if got := lxRecord(t, main)["change_base"]; got != moved {
		t.Errorf("change_base is %v, want the trunk commit the story sits on, %s", got, moved)
	}
}

// AC-4 at the stop, after a rebase by hand: trunk changed a line two above
// the story's own in the same file, so the patch with its context differs and
// the change itself does not. The stop lands the story on the reviews it had,
// with no SDLC-E0029, as it does after its own replay (US-088 AC-9).
func TestAC4TheReviewsStandAtTheStopAfterAPersonsRebaseBesideTheStorysLines(t *testing.T) {
	t.Parallel()
	main, wt := rbLedgerStory(t)
	reviews := rbReviews(t, main)
	moved := rbTrunkLine(t, main, "// five\n", "// five, as trunk has it\n")
	ldRebase(t, wt)

	landed := otLands(t, main, wt, moved)
	got, _ := otAt(t, main, landed.tip, "ledger.go")
	for _, want := range []string{"// seven, as the story has it\n", "// five, as trunk has it\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("trunk's ledger.go does not hold %q after the landing:\n%s", want, got)
		}
	}
	rbNoneAgain(t, main, reviews)
}

// AC-4, US-048's case: a finished story is rebased by hand, handed to a person
// and picked up again, reworked through every gate on the rebased tree, and
// rebased by hand once more onto a trunk that changed a line beside the
// story's own. The second rebase leaves the change as the rework's reviews
// saw it, and the stop lands it with no SDLC-E0029 and no review asked for
// again.
func TestAC4AStoryReworkedAfterOneRebaseAndRebasedAgainLandsOnTheReviewsOfTheRework(t *testing.T) {
	t.Parallel()
	main, wt := rbLedgerStory(t)
	rbTrunkLine(t, main, "// one\n", "// one, as trunk has it\n")
	ldRebase(t, wt)
	// Reopened: a gate recorded as failed, and the story handed to a person,
	// who picks it up again from where its branch now is.
	wtMust(t, wt, ldSession, "", "gate", "implementation", "fail", "--note", "reworked on the rebased tree")
	wtMust(t, wt, ldSession, "", "escalate", "spec_unclear", "--message", "rework it on the rebased tree?")
	wtMust(t, wt, "", "", "approve", "US-001")
	if got := swStarted(t, wt, ldSession); got.Story != "US-001" || !got.Resume {
		t.Fatalf("start after the approval gave %+v, want US-001 resumed", got)
	}
	writeFile(t, wt, "FIXED.md", "what the rework changed\n")
	swPass(t, wt, ldSession, model.GateImplementation, "")
	reviews := rbReviews(t, main)
	moved := rbTrunkLine(t, main, "// five\n", "// five, as trunk has it\n")
	ldRebase(t, wt)

	landed := otLands(t, main, wt, moved)
	if _, ok := otAt(t, main, landed.tip, "FIXED.md"); !ok {
		t.Error("trunk does not hold the rework's FIXED.md after the landing")
	}
	rbNoneAgain(t, main, reviews)
}

// AC-4 against the other side (THREATS T-4): a rebase is held to the change
// in both directions. Rebased by hand, with a line the reviewers never saw
// slipped into the story's commits beside its own line, the change is not the
// one reviewed: SDLC-E0029 at the stop, and nothing lands.
func TestAC4ARebaseThatBringsALineOfItsOwnIsStaleAtTheStop(t *testing.T) {
	t.Parallel()
	main, wt := rbLedgerStory(t)
	rbTrunkLine(t, main, "// ten\n", "// ten, as trunk has it\n")
	ldRebase(t, wt)
	ledger, _ := otAt(t, wt, "HEAD", "ledger.go")
	writeFile(t, wt, "ledger.go", strings.Replace(ledger, "// seven, as the story has it\n",
		"// seven, as the story has it\n// and a line nobody reviewed\n", 1))
	swGit(t, wt, "add", "--", "ledger.go")
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "--amend", "--no-edit")
	trunk := ldTrunk(t, main)

	swRefused(t, ldStale, wt, ldSession, "stop")
	hcNotLanded(t, main, wt, trunk, "with a change nobody reviewed where it is")
}

// ---------------------------------------------------------------- AC-5

// AC-5: before Gate 8, the story's work uncommitted, a person brings the
// worktree forward to trunk, which moved on from the commit the story
// started on. The next gate takes the new HEAD as the story's base, records
// it, and says so in an event: no SDLC-E0046, and nobody is asked.
func TestAC5AFastForwardOntoTrunkWithNoCommitsOfTheStorysOwnMovesTheBase(t *testing.T) {
	t.Parallel()
	main, wt, cut := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	moved := ldMoveTrunk(t, main)
	swGit(t, wt, "merge", "--quiet", "--ff-only", "main")
	since := len(swRecord(t, main, "US-001").Events)

	rbPasses(t, wt, model.GateImplementation, "on the trunk a person brought the worktree to", ldTrunkMovedCode)
	r := swRecord(t, main, "US-001")
	if r.Base != moved {
		t.Errorf("the record's base is %s, want the new HEAD %s", r.Base, moved)
	}
	if r.Cut != cut {
		t.Errorf("the record's cut is %s, want the commit the branch was cut from, %s, as it was", r.Cut, cut)
	}
	said := false
	for _, e := range r.Events[min(since, len(r.Events)):] {
		said = said || strings.Contains(e.Message, moved[:12])
	}
	if !said {
		t.Errorf("no event after the first %d names the new base %s", since, moved[:12])
	}
	if pending, ok := r.PendingEscalation(); ok {
		t.Errorf("a question to a person is open: %+v", pending)
	}
}

// ldTrunkMovedCode is SDLC-E0046.
const ldTrunkMovedCode = "SDLC-E0046"

// AC-5 against the other side (THREATS T-5): the base moves only onto trunk,
// only forward from the base, and only with no commit of the story's own.
// Each of these is SDLC-E0046 at the next gate, as today, and the base stays.
func TestAC5AHeadMovedAnyOtherWayIsStillRefusedWithE0046(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		move func(t *testing.T, main, wt string)
		// setup is the story where the row needs other than its own worktree.
		setup func(t *testing.T) (main, wt string)
	}{
		// The design review (security F-2, D-12): with git.worktrees off HEAD is
		// trunk itself, and a commit the hook did not see lands on it. That is
		// never taken as the base.
		{"AC-5 with worktrees off, a commit on trunk the hook did not see", func(t *testing.T, main, _ string) {
			t.Helper()
			commitEverything(t, main)
		}, rbTrunkOnly},
		{"AC-5 a commit of the story's own, then trunk's", func(t *testing.T, main, wt string) {
			t.Helper()
			commitEverything(t, wt)
			ldMoveTrunk(t, main)
			ldRebase(t, wt)
		}, nil},
		{"AC-5 onto a commit trunk does not hold", func(t *testing.T, main, wt string) {
			t.Helper()
			swGit(t, main, "switch", "--quiet", "-c", "spike")
			ldMoveTrunk(t, main)
			swGit(t, main, "switch", "--quiet", "main")
			swGit(t, wt, "merge", "--quiet", "--ff-only", "spike")
		}, nil},
		{"AC-5 back onto a trunk commit below the base", func(t *testing.T, _, wt string) {
			t.Helper()
			// The copied template's index has stale stat data, which
			// reset --keep reads as a change to the file.
			swGitTry(t, wt, "update-index", "-q", "--refresh")
			swGit(t, wt, "reset", "--quiet", "--keep", "HEAD~1")
		}, nil},
		// Test review F-1: trunk moved onto a commit of the story's own, which
		// the hook watched, with the worktree at it, is not "no commits of its
		// own".
		{"AC-5 onto a trunk a person moved onto a commit of the story's own", func(t *testing.T, main, wt string) {
			t.Helper()
			swGit(t, wt, "merge", "--quiet", "--ff-only", "main")
			watched(t, wt, swRev(t, wt, "HEAD"))
			tsMoveTrunk(t, main, tsCommit(t, wt, "a commit of the story's own, before Gate 8"))
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var main, wt string
			if tc.setup != nil {
				main, wt = tc.setup(t)
			} else {
				main, wt, _ = ldWalkedFrom(t, ldWalk{trunkMoved: true})
			}
			ldWork(t, wt)
			base := swRecord(t, main, "US-001").Base
			tc.move(t, main, wt)

			swRefused(t, ldTrunkMovedCode, wt, ldSession, "gate", "implementation", "pass", "--note", "after HEAD moved")
			if got := swRecord(t, main, "US-001").Base; got != base {
				t.Errorf("the record's base moved from %s to %s past SDLC-E0046", base, got)
			}
		})
	}
}

// ---------------------------------------------------------------- AC-12

// rbApprovedAtTheCommitGate is US-001 in a tier that waits for a person, its
// work committed and approved by a person before the commit gate, and the
// number of approvals the record then holds.
func rbApprovedAtTheCommitGate(t *testing.T) (main, wt string, approvals int) {
	t.Helper()
	main, wt, _ = otWalked(t, ldWalk{tier: "high"})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	ldApproved(t, wt)
	return main, wt, len(swRecord(t, main, "US-001").Approvals)
}

// rbNoApprovalAgain holds the record to the approvals it had, with no question
// to a person open.
func rbNoApprovalAgain(t *testing.T, main string, approvals int) {
	t.Helper()
	r := swRecord(t, main, "US-001")
	if got := len(r.Approvals); got != approvals {
		t.Errorf("the record has %d approvals, want the %d it had: nobody was asked again", got, approvals)
	}
	if pending, ok := r.PendingEscalation(); ok {
		t.Errorf("a question to a person is open: %+v", pending)
	}
}

// AC-12 at the commit gate: the approval a person gave of the committed work
// stands across a rebase by hand onto a trunk that moved, which leaves the
// change line for line the one approved. The commit gate passes with no
// SDLC-E0037, and the stop lands the story on that approval.
func TestAC12ThePreCommitApprovalStandsAtTheCommitGateAfterALineForLineRebase(t *testing.T) {
	t.Parallel()
	main, wt, approvals := rbApprovedAtTheCommitGate(t)
	ldMoveTrunk(t, main)
	ldRebase(t, wt)

	rbPasses(t, wt, model.GateCommit, "committed after a rebase, on the approval it had", ldNotApproved, ldStale)
	swPass(t, wt, ldSession, model.GateRetro, "")
	otLands(t, main, wt, ldTrunk(t, main))
	rbNoApprovalAgain(t, main, approvals)
}

// AC-12 at the stop: a finished story in a tier that pauses, approved at
// Gate 8 and rebased by hand onto a trunk that moved, lands on the approval it
// had, with no SDLC-E0037. The approval stood for the change, and the change
// is the same.
func TestAC12AFinishedStoryRebasedByHandLandsOnTheApprovalItHad(t *testing.T) {
	t.Parallel()
	main, wt, _ := otWalked(t, ldWalk{tier: "high"})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	ldApproved(t, wt)
	swPass(t, wt, ldSession, model.GateCommit, "")
	ldBookkeeping(t, wt)
	approvals := len(swRecord(t, main, "US-001").Approvals)
	moved := ldMoveTrunk(t, main)
	ldRebase(t, wt)

	otLands(t, main, wt, moved)
	rbNoApprovalAgain(t, main, approvals)
}

// AC-12, the commit gate run again: a finished story in a tier that pauses,
// rebased by hand onto a trunk that changed the loop's configuration, passes
// the commit gate run again on the approval it had, and the stop lands it.
// Before this story both refused with SDLC-E0037 (US-059 AC-3).
func TestAC12AFinishedStoryRebasedByHandPassesTheCommitGateRunAgainAndLandsOnItsApproval(t *testing.T) {
	t.Parallel()
	main, wt, _ := otWalked(t, ldWalk{tier: "high"})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	ldApproved(t, wt)
	swPass(t, wt, ldSession, model.GateCommit, "")
	ldBookkeeping(t, wt)
	approvals := len(swRecord(t, main, "US-001").Approvals)
	on := cgTrunkMoves(t, main)
	head := ldRebase(t, wt)

	rbPasses(t, wt, model.GateCommit, "the commit gate, run again", ldNotApproved, ldStale)
	if r := swRecord(t, main, "US-001"); r.Commit != head || r.ChangeBase != on {
		t.Errorf("the gate run again records %s..%s, change from %s; want the range up to %s, from %s", r.CommitBase, r.Commit, r.ChangeBase, head, on)
	}
	cgRetro(t, wt)
	otLands(t, main, wt, on)
	rbNoApprovalAgain(t, main, approvals)
}

// AC-12 after the stop's own replay: a story the stop put onto the trunk that
// moved, and refused for a command that failed there, is rebased by hand onto
// a trunk that moved once more. Its change is the one approved, line for line,
// so once the command passes the stop lands it on the approval it had.
func TestAC12TheApprovalStandsForAPersonsRebaseAfterTheStopsOwnReplay(t *testing.T) {
	t.Parallel()
	main, wt, _, open := hcApprovedAndReplayed(t)
	approvals := len(swRecord(t, main, "US-001").Approvals)
	open()
	again := swCommitFile(t, main, "NOTES.md", "a second story's work\n", "a second story lands")
	ldRebase(t, wt)

	otLands(t, main, wt, again)
	rbNoApprovalAgain(t, main, approvals)
}

// rbRebasedByHandThenTrunkMoves is US-001 in a tier that waits for a person,
// approved at Gate 8, past the commit gate and with the bookkeeper's
// CODEMAP.md commit, which a person rebases by hand onto trunk at A, after
// which trunk moves on to B. rebase is the person's rebase, and gives the tip
// it leaves. by is that rebase as the record should name it: from the commit
// the gate recorded, onto A, to the person's tip. The test command fails on a
// tree holding A's CHANGES.md until open is called, so that a stop can be
// refused after its own replay onto B.
func rbRebasedByHandThenTrunkMoves(t *testing.T, rebase func(*testing.T, string) string) (main, wt string, by model.Replay, b string, approvals int, open func()) {
	t.Helper()
	command, open := hcDoor(t)
	commands := ldPassing()
	commands["test"] = command
	main = ldRepository(t, func(root string) {
		ldTier(t, root, "high")
		setConfigOnDisk(t, root, "commands", commands)
		ldThresholds(t, root)
	})
	otIdentity(t, main)
	wt = ldStarted(t, main)
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	ldApproved(t, wt)
	swPass(t, wt, ldSession, model.GateCommit, "")
	ldBookkeeping(t, wt)
	r := swRecord(t, main, "US-001")
	if r.Commit == "" {
		t.Fatal("precondition: the commit gate recorded no commit for the stop to hold the story to")
	}
	a := ldMoveTrunk(t, main)
	by = model.Replay{From: r.Commit, Onto: a, To: rebase(t, wt)}
	b = swCommitFile(t, main, "NOTES.md", "a second story's work\n", "a second story lands")
	return main, wt, by, b, len(r.Approvals), open
}

// rbRebaseSayingACommitAnotherWay is a person's rebase onto trunk that leaves
// every line as it was, and says the last commit the gate recorded another way.
func rbRebaseSayingACommitAnotherWay(t *testing.T, wt string) string {
	t.Helper()
	bookkeeping := ldRebase(t, wt)
	if swRev(t, wt, "HEAD~1") == swRev(t, wt, "refs/heads/main") {
		t.Fatal("precondition: the rebase left no commit of the story's below the bookkeeper's")
	}
	swGit(t, wt, "reset", "--quiet", "--hard", "HEAD~1")
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "--amend", "-m", "feat: US-001, said another way")
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "cherry-pick", bookkeeping)
	return swRev(t, wt, "HEAD")
}

// rbRecordsTheRebaseBeforeTheReplay holds the record to a rebased event that
// names the person's rebase in full, from, onto and to in that order, ahead of
// a replayed event of the stop's.
func rbRecordsTheRebaseBeforeTheReplay(t *testing.T, main string, by model.Replay) {
	t.Helper()
	rebased, replayed := -1, -1
	for i, e := range swRecord(t, main, "US-001").Events {
		switch {
		case e.Type == "rebased":
			from, onto, to := strings.Index(e.Message, by.From), strings.Index(e.Message, by.Onto), strings.Index(e.Message, by.To)
			if from < 0 || onto < from || to < onto {
				t.Errorf("the rebased event says %q; want it to name %s, then %s, then %s", e.Message, by.From, by.Onto, by.To)
			}
			rebased = i
		case e.Type == "replayed" && rebased >= 0 && replayed < 0:
			replayed = i
		}
	}
	if rebased < 0 || replayed < 0 {
		t.Errorf("the record has the rebased event at %d and a replayed event after it at %d; want both", rebased, replayed)
	}
}

// AC-12, a person's rebase before the stop's own replay: the story is rebased
// by hand line for line onto trunk at A, and trunk moves on to B before the
// stop. The stop puts it onto B and lands it on the approval it had, and the
// record says, before its replay, that the commit the gate recorded was
// rebased by hand onto A as the person's tip: the one link of the chain that
// no replay of the stop's names, which a later stop reads back.
func TestAC12APersonsRebaseBeforeTheStopsOwnReplayIsRecordedAndLandsOnTheApproval(t *testing.T) {
	t.Parallel()
	main, wt, by, b, approvals, open := rbRebasedByHandThenTrunkMoves(t, ldRebase)
	open()

	otLands(t, main, wt, b)
	rbNoApprovalAgain(t, main, approvals)
	rbRecordsTheRebaseBeforeTheReplay(t, main, by)
}

// AC-12 against a link the stop cannot hold to the approved commits: the
// person's rebase says a story commit another way, or, after a stop that
// recorded the rebase, replayed the story onto B and was refused for a command
// that failed there, the rebased event is edited to name another commit or cut
// short. The event is only a pointer, read again from git each time, so a
// later stop asks for the approval again with SDLC-E0037 and nothing lands.
func TestAC12AStopRefusesAPersonsRebaseItCannotHoldToTheApprovedCommits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		rebase func(*testing.T, string) string
		// edit, where given, is what becomes of the rebased event's line.
		edit func(line string, by model.Replay, b string) string
	}{
		{"AC-12 the rebase says a story commit another way", rbRebaseSayingACommitAnotherWay, nil},
		{"AC-12 the rebased event names another commit as the one rebased", ldRebase, func(line string, by model.Replay, _ string) string {
			return strings.Replace(line, "from "+by.From, "from "+by.Onto, 1)
		}},
		{"AC-12 the rebased event names another commit as the person's tip", ldRebase, func(line string, by model.Replay, b string) string {
			return strings.Replace(line, by.To, b, 1)
		}},
		{"AC-12 the rebased event is cut short", ldRebase, func(line string, _ model.Replay, _ string) string {
			short, _, _ := strings.Cut(line, "; ")
			return short
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, by, b, approvals, open := rbRebasedByHandThenTrunkMoves(t, tc.rebase)
			if tc.edit != nil {
				swRefused(t, ldCheckFailed, wt, ldSession, "stop")
				hcReplayed(t, main, wt, b)
				rbRecordsTheRebaseBeforeTheReplay(t, main, by)
				edited := 0
				editRecord(t, main, func(record map[string]any) {
					events, _ := record["events"].([]any)
					for _, raw := range events {
						if e, _ := raw.(map[string]any); e["type"] == "rebased" {
							line, _ := e["message"].(string)
							if e["message"] = tc.edit(line, by, b); e["message"] != line {
								edited++
							}
						}
					}
				})
				if edited != 1 {
					t.Fatalf("precondition: %d rebased events were edited, want one", edited)
				}
			}
			open()

			swRefused(t, ldNotApproved, wt, ldSession, "stop")
			hcNotLanded(t, main, wt, b, "on a rebase by hand the stop could not hold to the approved commits")
			if got := len(swRecord(t, main, "US-001").Approvals); got != approvals {
				t.Errorf("the record has %d approvals, want the %d it had", got, approvals)
			}
		})
	}
}

// ------------------------------------- the other side after a person's rebase

// rbStale holds `sdlc review list --json` to a stale review at each gate given.
func rbStale(t *testing.T, wt string, gates ...model.Gate) {
	t.Helper()
	listed := decode[reviewListPayload](t, wtMust(t, wt, ldSession, "", "review", "list", "--json"))
	for _, g := range gates {
		stale := false
		for _, r := range listed.Reviews {
			stale = stale || r.Gate == string(g) && r.Stale
		}
		if !stale {
			t.Errorf("review list has no stale review at %s after a rebase that changed what was reviewed", g)
		}
	}
}

// rbAmended is the story's last commit amended so that rel is as edit makes
// it from what HEAD holds.
func rbAmended(t *testing.T, wt, rel string, edit func(string) string) {
	t.Helper()
	body, ok := otAt(t, wt, "HEAD", rel)
	if !ok {
		t.Fatalf("precondition: HEAD has no %s", rel)
	}
	if after := edit(body); after != body {
		writeFile(t, wt, rel, after)
	} else {
		t.Fatalf("precondition: the edit leaves %s as it is", rel)
	}
	swGit(t, wt, "add", "--", rel)
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "commit", "--quiet", "--amend", "--no-edit")
}

// rbSlipped is a line nobody reviewed added at the end of rel.
func rbSlipped(body string) string { return body + "// a line nobody reviewed\n" }

// AC-4 against THREATS T-4 (test review F-2 a): after a person's rebase the
// story's own line is moved up its file. The lines added and taken away are
// the reviewed ones, so only the two-sided test sees that the change is not
// the one reviewed: review list says stale, the stop refuses with SDLC-E0029,
// and nothing lands.
func TestAC4AStorysLineMovedWithinItsFileByAPersonsRebaseIsStaleAtTheStop(t *testing.T) {
	t.Parallel()
	main, wt := rbLedgerStory(t)
	rbTrunkLine(t, main, "// ten\n", "// ten, as trunk has it\n")
	ldRebase(t, wt)
	rbAmended(t, wt, "ledger.go", func(ledger string) string {
		ledger = strings.Replace(ledger, "// seven, as the story has it\n", "", 1)
		return strings.Replace(ledger, "// three\n", "// seven, as the story has it\n// three\n", 1)
	})
	trunk := ldTrunk(t, main)

	rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
	swRefused(t, ldStale, wt, ldSession, "stop")
	hcNotLanded(t, main, wt, trunk, "with the story's line moved where nobody reviewed it")
}

// AC-4 during the iteration against T-4 (test review F-2 b): the work is
// committed, rebased by hand onto a trunk that moved, and a line is slipped
// into it. Review list says stale, and the commit gate refuses with
// SDLC-E0029. The hook's refusal of the git commit is test/e2e's.
func TestAC4ALineSlippedInAfterAPersonsRebaseBeforeTheCommitGateIsStale(t *testing.T) {
	t.Parallel()
	main, wt, _ := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	ldMoveTrunk(t, main)
	ldRebase(t, wt)
	rbAmended(t, wt, "refund.go", rbSlipped)

	rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
	swRefused(t, ldStale, wt, ldSession, "gate", "commit", "pass", "--note", "with a line nobody reviewed")
}

// AC-12 against T-4 (test review F-2 c): in a tier that waits, a person
// approved the work before the commit gate; it is rebased by hand, a line is
// slipped in, and the reviews are recorded again over it. The change is not
// the one the person approved, so the commit gate asks for the approval again
// with SDLC-E0037.
func TestAC12ALineSlippedInAfterAPersonsRebaseIsNotTheApprovedChangeWhateverTheReviewsSay(t *testing.T) {
	t.Parallel()
	main, wt, approvals := rbApprovedAtTheCommitGate(t)
	ldMoveTrunk(t, main)
	ldRebase(t, wt)
	rbAmended(t, wt, "refund.go", rbSlipped)
	ldReviewAgain(t, wt)

	swRefused(t, ldNotApproved, wt, ldSession, "gate", "commit", "pass", "--note", "with a line the person did not approve")
	if got := len(swRecord(t, main, "US-001").Approvals); got != approvals {
		t.Errorf("the record has %d approvals, want the %d it had", got, approvals)
	}
}

// ------------------------------------------------ rows the design review asked

// rbTrunkOnly is US-001 started in the main checkout of a project with
// git.worktrees off, at the implementation: HEAD is trunk itself.
func rbTrunkOnly(t *testing.T) (main, wt string) {
	t.Helper()
	main = ldRepository(t, nil)
	worktreesOff(t, main)
	suCommit(t, main, "turn story worktrees off", ".sdlc/config.json")
	if got := swStarted(t, main, ldSession); got.Story != "US-001" {
		t.Fatalf("precondition: start with worktrees off gave %+v, want US-001", got)
	}
	swReach(t, main, ldSession, model.GateImplementation)
	if swRecord(t, main, "US-001").Base == "" {
		t.Fatal("precondition: the story started with no base, so no move of HEAD is measured")
	}
	return main, main
}

// rbGuard is the story's own line in ledger.go: a line added, none changed.
const rbGuard = "// the story's guard\n"

// rbGuardStory is US-001 in its worktree in a repository whose trunk holds
// ledger.go, otLedger, with the story's guard added after "// seven". tier is
// US-001's risk tier where one is given. The story is taken to the commit gate
// with its work committed, or, where finished is set, through the retro with
// the bookkeeper's commit on its branch.
func rbGuardStory(t *testing.T, tier string, finished bool) (main, wt string) {
	t.Helper()
	main = lxRepository(t, nil, nil)
	otIdentity(t, main)
	if tier != "" {
		ldTier(t, main, tier)
		commitEverything(t, main)
	}
	swCommitFile(t, main, "ledger.go", otLedger, "the ledger")
	wt = ldStarted(t, main)
	ldWork(t, wt)
	writeFile(t, wt, "ledger.go", strings.Replace(otLedger, "// seven\n", "// seven\n"+rbGuard, 1))
	if finished {
		swPass(t, wt, ldSession, model.GateImplementation, "")
		ldBookkeeping(t, wt)
		return main, wt
	}
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	return main, wt
}

// rbGuardMoved is a person's rebase onto a trunk that changed "// two" in
// ledger.go, after which the story's guard is moved below "// nine". The
// story's lines read as a patch with no context are what they were; only
// what came under the story, which is no longer trunk's change alone, tells
// the two apart.
func rbGuardMoved(t *testing.T, main, wt string) {
	t.Helper()
	rbTrunkLine(t, main, "// two\n", "// two, as trunk has it\n")
	ldRebase(t, wt)
	rbAmended(t, wt, "ledger.go", func(ledger string) string {
		ledger = strings.Replace(ledger, rbGuard, "", 1)
		return strings.Replace(ledger, "// nine\n", "// nine\n"+rbGuard, 1)
	})
}

// AC-4 and AC-12, from the design review (red-team F-4): a person's rebase,
// trunk having changed another part of the file, and the story's added line
// moved within it. Its -U0 lines are the reviewed ones, so a test of the
// story's own change alone carries the reviews; the change is not the one
// reviewed or approved. Gates 6 and 7 are stale, the commit gate and the stop
// refuse with SDLC-E0029, a tier that pauses asks again with SDLC-E0037, and
// nothing lands.
func TestAC4AStorysAddedLineMovedWithinItsFileByAPersonsRebaseIsNotTheReviewedChange(t *testing.T) {
	t.Parallel()
	t.Run("AC-4 at the commit gate", func(t *testing.T) {
		t.Parallel()
		main, wt := rbGuardStory(t, "", false)
		rbGuardMoved(t, main, wt)
		trunk := ldTrunk(t, main)
		rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
		swRefused(t, ldStale, wt, ldSession, "gate", "commit", "pass", "--note", "with the story's guard moved")
		hcNotLanded(t, main, wt, trunk, "with the story's guard moved where nobody reviewed it")
	})
	t.Run("AC-4 at the stop", func(t *testing.T) {
		t.Parallel()
		main, wt := rbGuardStory(t, "", true)
		rbGuardMoved(t, main, wt)
		trunk := ldTrunk(t, main)
		rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
		swRefused(t, ldStale, wt, ldSession, "stop")
		hcNotLanded(t, main, wt, trunk, "with the story's guard moved where nobody reviewed it")
	})
	t.Run("AC-12 in a tier that pauses", func(t *testing.T) {
		t.Parallel()
		main, wt := rbGuardStory(t, "high", false)
		ldApproved(t, wt)
		approvals := len(swRecord(t, main, "US-001").Approvals)
		rbGuardMoved(t, main, wt)
		ldReviewAgain(t, wt)
		trunk := ldTrunk(t, main)
		swRefused(t, ldNotApproved, wt, ldSession, "gate", "commit", "pass", "--note", "with the story's guard moved")
		if got := len(swRecord(t, main, "US-001").Approvals); got != approvals {
			t.Errorf("the record has %d approvals, want the %d it had", got, approvals)
		}
		hcNotLanded(t, main, wt, trunk, "with the story's guard moved where nobody approved it")
	})
}

// rbMapEdited is CODEMAP.md with a line added, in the story's last commit.
func rbMapEdited(t *testing.T, wt string) {
	t.Helper()
	rbAmended(t, wt, "CODEMAP.md", func(m string) string { return m + "\n- refund.go: what nobody reviewed\n" })
}

// AC-4 and AC-12, from the design review (red-team F-2): CODEMAP.md is left
// out only for the bookkeeper's commit after the commit gate. An edit to it
// alone after the reviews and a person's approval, with no rebase, is a
// change nobody reviewed: Gates 6 and 7 are stale, the commit gate refuses
// with SDLC-E0029, and in a tier that pauses with SDLC-E0037.
func TestAC4AnEditToTheCodeMapAloneAfterTheReviewsIsNotTheReviewedChange(t *testing.T) {
	t.Parallel()
	t.Run("AC-4 at the commit gate", func(t *testing.T) {
		t.Parallel()
		_, wt, _ := ldWalkedFrom(t, ldWalk{})
		ldWork(t, wt)
		swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
		commitEverything(t, wt)
		rbMapEdited(t, wt)
		rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
		swRefused(t, ldStale, wt, ldSession, "gate", "commit", "pass", "--note", "with CODEMAP.md changed")
	})
	t.Run("AC-12 in a tier that pauses", func(t *testing.T) {
		t.Parallel()
		main, wt, approvals := rbApprovedAtTheCommitGate(t)
		rbMapEdited(t, wt)
		rbStale(t, wt, model.GateVerifierReview, model.GateCodeReview)
		ldReviewAgain(t, wt)
		swRefused(t, ldNotApproved, wt, ldSession, "gate", "commit", "pass", "--note", "with CODEMAP.md changed")
		if got := len(swRecord(t, main, "US-001").Approvals); got != approvals {
			t.Errorf("the record has %d approvals, want the %d it had", got, approvals)
		}
	})
}

// rbPause is status --json's pre_commit_pause.
type rbPause struct {
	PreCommitPause *struct {
		WillPause bool `json:"will_pause"`
		Approved  bool `json:"approved"`
	} `json:"pre_commit_pause"`
}

// AC-12, from the design review (architect F-1): after a person's
// line-for-line rebase, status --json says the approval stands for the
// rebased tree, as the commit gate does. Gate 8 reads that field, so a status
// that disagrees asks the person again.
func TestAC12StatusSaysTheApprovalStandsAcrossALineForLineRebaseAsTheCommitGateDoes(t *testing.T) {
	t.Parallel()
	main, wt, approvals := rbApprovedAtTheCommitGate(t)
	ldMoveTrunk(t, main)
	ldRebase(t, wt)

	status := decode[rbPause](t, wtMust(t, wt, ldSession, "", "status", "--json"))
	if status.PreCommitPause == nil || !status.PreCommitPause.Approved {
		t.Errorf("status --json's pre_commit_pause is %+v after a line-for-line rebase, want approved", status.PreCommitPause)
	}
	rbPasses(t, wt, model.GateCommit, "committed after a rebase, on the approval it had", ldNotApproved, ldStale)
	rbNoApprovalAgain(t, main, approvals)
}

// rbSameCommit reports whether short names the commit full, by at least seven
// of its characters.
func rbSameCommit(short, full string) bool {
	return len(short) >= 7 && strings.HasPrefix(full, short)
}

// rbCarriedList is review list --json with the field the design review asked.
type rbCarriedList struct {
	Reviews []struct {
		Gate    string `json:"gate"`
		Role    string `json:"role"`
		Verdict string `json:"verdict"`
		Carried *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"carried"`
	} `json:"reviews"`
}

// AC-4, from the design review (human-advocate F-3): a review of the work
// that stands across a person's line-for-line rebase says so. Review list's
// JSON gives carried, from the base the review was recorded on to the one the
// story is on now, and its prose says the review stands across a rebase.
func TestAC4AReviewThatStandsAcrossARebaseSaysSoWithBothBases(t *testing.T) {
	t.Parallel()
	main, wt, _ := ldWalkedFrom(t, ldWalk{})
	ldWork(t, wt)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	from := swGit(t, wt, "merge-base", "HEAD", "main")
	to := ldMoveTrunk(t, main)
	ldRebase(t, wt)

	listed := decode[rbCarriedList](t, wtMust(t, wt, ldSession, "", "review", "list", "--json"))
	seen := 0
	for _, r := range listed.Reviews {
		// A reviewer listed with no review has nothing to carry.
		if r.Verdict == "" || r.Gate != string(model.GateVerifierReview) && r.Gate != string(model.GateCodeReview) {
			continue
		}
		seen++
		if r.Carried == nil || !rbSameCommit(r.Carried.From, from) || !rbSameCommit(r.Carried.To, to) {
			t.Errorf("%s's review at %s gives carried %+v, want from %s to %s", r.Role, r.Gate, r.Carried, from[:12], to[:12])
		}
	}
	if seen == 0 {
		t.Fatal("precondition: review list lists no review of the work")
	}
	if prose := wtMust(t, wt, ldSession, "", "review", "list").stdout; !strings.Contains(prose, "stands across a rebase") {
		t.Errorf("review list does not say a review stands across a rebase:\n%s", prose)
	}
}

// AC-12, from the design review (human-advocate F-3): an approval the commit
// gate takes as carried across a person's rebase leaves a carried event that
// names the approval and both bases.
func TestAC12AnApprovalCarriedAtTheCommitGateIsRecordedWithBothBases(t *testing.T) {
	t.Parallel()
	main, wt, _ := rbApprovedAtTheCommitGate(t)
	from := swGit(t, wt, "merge-base", "HEAD", "main")
	since := len(swRecord(t, main, "US-001").Events)
	to := ldMoveTrunk(t, main)
	ldRebase(t, wt)

	rbPasses(t, wt, model.GateCommit, "committed after a rebase, on the approval it had", ldNotApproved, ldStale)
	events := swRecord(t, main, "US-001").Events
	said := false
	for _, e := range events[min(since, len(events)):] {
		said = said || e.Type == "carried" && strings.Contains(strings.ToLower(e.Message), "approv") &&
			strings.Contains(e.Message, from[:7]) && strings.Contains(e.Message, to[:7])
	}
	if !said {
		t.Errorf("no carried event after the first %d names the approval and the bases %s and %s", since, from[:12], to[:12])
	}
}
