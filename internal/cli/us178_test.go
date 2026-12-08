package cli

// US-178: a freeze after a person's unfreeze, once the story's implementation
// gate has been recorded, can be taken though its new and changed tests pass:
// the code they hold was written before them. The narrow run takes only the
// test files added or changed since the freeze that was lifted (AC-1); where
// an implementation gate, a pass or a fail, was recorded after that freeze and
// before the person's unfreeze, a passing run freezes and says so in one line,
// kept on the record with the unfreeze (AC-2, D-3); anywhere else a passing
// run is refused with SDLC-E0085 as before (AC-3). The criteria as written
// govern over D-2: the gate counts wherever it was recorded before the
// person's latest unfreeze, not only after the freeze that unfreeze lifted. The check still runs
// first (AC-4), a run that could not run is still refused (AC-5), and only a
// person's unfreeze opens the rule (AC-6, D-4). A record from either side of
// the change loads on the other (AC-7).
//
// Every narrow run here reports from inside itself, into a file outside the
// project, the list of test files it was handed in $SDLC_TEST_FILES. Nothing
// reads a command's text back. Refusals are matched by the code they print, and
// a refusal of a passing run by the run having been made. Helpers carry a u178
// prefix.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

const (
	// u178Passes is what AC-2 has the freeze say of the new and changed tests,
	// in the criterion's own words.
	u178Passes = "pass against code written before them"
	// u178Reason is the person's reason for the late unfreeze, as US-127 gave it.
	u178Reason = "coverage needs rows that the code already passes"
	// u178EndOfRun closes each run's report.
	u178EndOfRun = "--- end of run"
)

// u178Spy is what the narrow runs of one test reported: the list each was
// handed, a run to a block.
type u178Spy struct{ log string }

func newU178Spy(t *testing.T) u178Spy {
	t.Helper()
	return u178Spy{log: filepath.Join(wtTempDir(t), "runs")}
}

// ends is the shell words with which a narrow run reports the list it was
// handed and then does then.
func (s u178Spy) ends(then string) string {
	return `{ cat "$SDLC_TEST_FILES"; printf '\n%s\n' '` + u178EndOfRun + `'; } >> ` + suSh(s.log) + `; ` + then
}

// lists is the list each run was handed, sorted, in the order they ran.
func (s u178Spy) lists(t *testing.T) [][]string {
	t.Helper()
	raw, err := os.ReadFile(s.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	var current []string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimRight(line, "\r\n")
		switch line {
		case "":
		case u178EndOfRun:
			slices.Sort(current)
			out = append(out, current)
			current = nil
		default:
			current = append(current, line)
		}
	}
	return out
}

// times is how many narrow runs there have been.
func (s u178Spy) times(t *testing.T) int {
	t.Helper()
	return len(s.lists(t))
}

// last is the list the latest run was handed.
func (s u178Spy) last(t *testing.T) []string {
	t.Helper()
	lists := s.lists(t)
	if len(lists) == 0 {
		t.Fatal("the narrow run never ran")
	}
	return lists[len(lists)-1]
}

// u178Narrow makes the narrow run commands.test_files, reporting into spy and
// then doing then, and the project's only command.
func u178Narrow(t *testing.T, root string, spy u178Spy, then string) {
	t.Helper()
	setConfigOnDisk(t, root, "commands", map[string]string{"test_files": spy.ends(then)})
}

// u178Frozen is US-001 under way in a checkout of its own, with old_test.go
// trunk's, and kept_test.go and reworked_test.go written for the story and
// frozen over a narrow run that failed, as tests written before their code do.
func u178Frozen(t *testing.T) (string, u178Spy) {
	t.Helper()
	spy := newU178Spy(t)
	root := fcStarted(t, map[string]string{"old_test.go": fcTest})
	u178Narrow(t, root, spy, "exit 1")
	writeFile(t, root, "kept_test.go", fcTest)
	writeFile(t, root, "reworked_test.go", fcTest)
	mustRun(t, "freeze")
	if got := spy.times(t); got != 1 {
		t.Fatalf("the first freeze made %d narrow runs, want one", got)
	}
	return root, spy
}

// u178Implemented records the implementation gate as failed, which the gate
// takes at any time (ANALYSIS §2).
func u178Implemented(t *testing.T) {
	t.Helper()
	mustRun(t, "gate", "implementation", "fail", "--note", "the code is written and a frozen row is wrong")
}

// u178Unfrozen is a person's unfreeze, from a terminal.
func u178Unfrozen(t *testing.T) {
	t.Helper()
	mustRun(t, "unfreeze", "--reason", u178Reason)
}

// u178Reworked is the test author's work after the unfreeze: added_test.go
// new, reworked_test.go changed, kept_test.go left as it was frozen.
func u178Reworked(t *testing.T, root string) {
	t.Helper()
	writeFile(t, root, "added_test.go", fcTest)
	writeFile(t, root, "reworked_test.go", fcTwo)
}

// u178Opened is the story with the rule of AC-2 open: the implementation gate
// recorded after the freeze, the freeze lifted by a person, the tests reworked,
// and the narrow run now passing, as tests written after their code do.
func u178Opened(t *testing.T) (string, u178Spy) {
	t.Helper()
	root, spy := u178Frozen(t)
	u178Implemented(t)
	u178Unfrozen(t)
	u178Reworked(t, root)
	u178Narrow(t, root, spy, "exit 0")
	return root, spy
}

// u178Closed is the story with every step of u178Opened but the
// implementation gate.
func u178Closed(t *testing.T) (string, u178Spy) {
	t.Helper()
	root, spy := u178Frozen(t)
	u178Unfrozen(t)
	u178Reworked(t, root)
	u178Narrow(t, root, spy, "exit 0")
	return root, spy
}

// u178RefusedAPassingRun holds that r refused a freeze whose narrow run was
// made, ran+1 runs in all, and passed: SDLC-E0085, nothing on stdout, no
// freeze on disk and the record as it was.
func u178RefusedAPassingRun(t *testing.T, r result, root, record string, spy u178Spy, ran int) {
	t.Helper()
	if got := spy.times(t); got != ran+1 {
		t.Errorf("the narrow run ran %d times, want %d: the refusal is not of a run that passed", got, ran+1)
	}
	fcRefused(t, r, root, record)
}

// u178PassLine is the one line of stdout that says the tests pass against code
// written before them.
func u178PassLine(t *testing.T, stdout string) string {
	t.Helper()
	var said []string
	for line := range strings.Lines(stdout) {
		if strings.Contains(line, u178Passes) {
			said = append(said, line)
		}
	}
	if len(said) != 1 {
		t.Fatalf("AC-2 the freeze printed %d lines saying the tests %s, want one:\n%s", len(said), u178Passes, stdout)
	}
	return said[0]
}

// u178Names holds that text names each of want and none of not.
func u178Names(t *testing.T, what, text string, want, not []string) {
	t.Helper()
	for _, name := range want {
		if !strings.Contains(text, name) {
			t.Errorf("%s does not name %s: %q", what, name, text)
		}
	}
	for _, name := range not {
		if strings.Contains(text, name) {
			t.Errorf("%s names %s, which is neither new nor changed since the lifted freeze: %q", what, name, text)
		}
	}
}

// u178FreezeAfterUnfreeze is the message of the first freeze event after the
// record's latest unfreeze.
func u178FreezeAfterUnfreeze(t *testing.T, recordPath string) string {
	t.Helper()
	var record model.Record
	wtReadJSON(t, recordPath, &record)
	latest := -1
	for i, e := range record.Events {
		if e.Type == unfreezeEvent {
			latest = i
		}
	}
	if latest < 0 {
		t.Fatal("the record holds no unfreeze")
	}
	for _, e := range record.Events[latest+1:] {
		if e.Type == "freeze" {
			return e.Message
		}
	}
	t.Fatalf("the record holds no freeze after its latest unfreeze: %+v", record.Events[latest:])
	return ""
}

// u178Holds holds that the freeze on disk at root holds each of names.
func u178Holds(t *testing.T, root string, names ...string) {
	t.Helper()
	lock := lockOnDisk(t, root)
	for _, name := range names {
		if len(lock.Files[name]) != 64 {
			t.Errorf("the freeze does not hold %s: %v", name, slices.Sorted(maps.Keys(lock.Files)))
		}
	}
}

// ---------------------------------------------------------------------- AC-1

// AC-1: after a person's unfreeze the narrow run is handed the test files
// added or changed since the freeze that was lifted, judged by content, and
// not every test file touched since the story's cut. The runs here fail, so
// the freeze is taken whatever gates were recorded.
func TestAC1AfterAPersonsUnfreezeTheNarrowRunTakesOnlyTheTestsAddedOrChangedSinceTheLiftedFreeze(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// commands is the configuration the second freeze runs under.
		commands func(spy u178Spy) map[string]string
		// rework is the test author's work after the unfreeze.
		rework func(t *testing.T, root string)
		want   []string
	}{
		{
			"AC-1 commands.test_files",
			func(spy u178Spy) map[string]string { return map[string]string{"test_files": spy.ends("exit 1")} },
			u178Reworked,
			[]string{"added_test.go", "reworked_test.go"},
		},
		{
			"AC-1 commands.test where commands.test_files is empty",
			func(spy u178Spy) map[string]string {
				return map[string]string{"test": spy.ends("exit 1"), "test_files": ""}
			},
			u178Reworked,
			[]string{"added_test.go", "reworked_test.go"},
		},
		{
			"AC-1 a frozen test changed and put back as it was frozen is not among them",
			func(spy u178Spy) map[string]string { return map[string]string{"test_files": spy.ends("exit 1")} },
			func(t *testing.T, root string) {
				t.Helper()
				writeFile(t, root, "reworked_test.go", fcTwo)
				writeFile(t, root, "reworked_test.go", fcTest)
				writeFile(t, root, "added_test.go", fcTest)
			},
			[]string{"added_test.go"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, spy := u178Frozen(t)
			u178Unfrozen(t)
			tc.rework(t, root)
			setConfigOnDisk(t, root, "commands", tc.commands(spy))
			r := mustRun(t, "freeze")
			if got := spy.last(t); !slices.Equal(got, tc.want) {
				t.Errorf("%s: the narrow run after the unfreeze was handed %q, want %q", tc.name, got, tc.want)
			}
			u178Holds(t, root, "old_test.go", "kept_test.go", "reworked_test.go", "added_test.go")
			if strings.Contains(r.stdout, u178Passes) {
				t.Errorf("%s: a run that failed is said to pass:\n%s", tc.name, r.stdout)
			}
		})
	}
}

// AC-1: with nothing added or changed since the lifted freeze there is nothing
// to run, so the freeze is taken with no narrow run, though every test the
// story wrote would pass against its code.
func TestAC1WithNothingAddedOrChangedSinceTheLiftedFreezeNoNarrowRunIsMade(t *testing.T) {
	t.Parallel()
	root, spy := u178Frozen(t)
	u178Implemented(t)
	u178Unfrozen(t)
	u178Narrow(t, root, spy, "exit 0")
	r := run(t, "freeze")
	if r.code != 0 {
		t.Fatalf("AC-1 the freeze of the tests as they were frozen was refused: exit %d\n%s", r.code, r.stderr)
	}
	if got := spy.times(t); got != 1 {
		t.Errorf("AC-1 the narrow run ran again over nothing new or changed: %d runs, lists %q", got, spy.lists(t))
	}
	u178Holds(t, root, "old_test.go", "kept_test.go", "reworked_test.go")
}

// AC-1 and THREATS T-4: where the freeze lifted was lost before a person lifted
// it, there are no lifted files to judge against, and the run takes every test
// file touched since the cut: it sees more, never less. The rule of AC-2 still
// holds, since the record says what came before the unfreeze.
func TestAC1WhereTheLiftedFreezeWasLostTheRunTakesEveryTestTouchedSinceTheCut(t *testing.T) {
	t.Parallel()
	root, spy := u178Frozen(t)
	u178Implemented(t)
	if err := os.Remove(fcLockPath(root)); err != nil {
		t.Fatal(err)
	}
	u178Unfrozen(t)
	u178Reworked(t, root)
	u178Narrow(t, root, spy, "exit 0")
	r := run(t, "freeze")
	if r.code != 0 {
		t.Fatalf("AC-1 the freeze after a lost freeze was lifted was refused: exit %d\n%s", r.code, r.stderr)
	}
	want := []string{"added_test.go", "kept_test.go", "reworked_test.go"}
	if got := spy.last(t); !slices.Equal(got, want) {
		t.Errorf("AC-1 with no lifted freeze kept the run was handed %q, want every test touched since the cut %q", got, want)
	}
	u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), want, []string{"old_test.go"})
}

// ---------------------------------------------------------------------- AC-2

// AC-2: an implementation gate recorded as a fail after the freeze and before
// the person's unfreeze opens the rule. The passing run freezes, the command
// says so in one line naming the files the run took, and the freeze event that
// follows the unfreeze keeps that note, without the command's text (THREATS
// T-6, T-7).
func TestAC2AfterAnImplementationFailAndAPersonsUnfreezeAPassingRunIsFrozenAndSaysSo(t *testing.T) {
	t.Parallel()
	root, spy := u178Opened(t)
	r := run(t, "freeze")
	if r.code != 0 {
		t.Fatalf("AC-2 the freeze was refused though the implementation came before the person's unfreeze: exit %d\n%s%s",
			r.code, r.stdout, r.stderr)
	}
	if got := spy.times(t); got != 2 {
		t.Errorf("AC-2 the narrow run ran %d times, want twice: at the first freeze and at this one", got)
	}
	u178Holds(t, root, "old_test.go", "kept_test.go", "reworked_test.go", "added_test.go")
	changed, unchanged := []string{"added_test.go", "reworked_test.go"}, []string{"kept_test.go", "old_test.go"}
	u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), changed, unchanged)
	if strings.Contains(r.stdout, "failed with status") {
		t.Errorf("AC-2 a run that passed is said to have failed:\n%s", r.stdout)
	}

	note := u178FreezeAfterUnfreeze(t, fcRecord(root))
	if !strings.Contains(note, u178Passes) {
		t.Errorf("AC-2 the freeze after the unfreeze does not keep the note that the tests %s: %q", u178Passes, note)
	}
	u178Names(t, "AC-2 the record's note", note, changed, unchanged)
	if raw := wtRead(t, fcRecord(root)); strings.Contains(raw, spy.log) || strings.Contains(raw, u178EndOfRun) {
		t.Error("AC-2 the record holds the narrow command's text, which can hold a token (THREATS T-7)")
	}
}

// AC-2: an implementation gate recorded as a pass, by the gate's own run over
// the code, opens the rule as a fail does.
func TestAC2AfterAnImplementationPassAndAPersonsUnfreezeAPassingRunIsFrozen(t *testing.T) {
	t.Parallel()
	spy, narrow := newRCSpy(t), newU178Spy(t)
	commands := spy.rcEvery()
	commands["test_files"] = narrow.ends("exit 0")
	_, wt := rcAtTheGate(t, commands)
	rcGatePasses(t, wt)
	wtMust(t, wt, "", "", "unfreeze", "--reason", u178Reason)
	writeFile(t, wt, "internal/refund_test.go", "package internal\n\n// AC-1, the row coverage asked for\n")
	setenv(t, store.SessionEnv, ldSession)
	approveWaited(t, model.GateTestsFrozen)

	r := wtRun(t, wt, ldSession, "", "freeze")
	if r.code != 0 {
		t.Fatalf("AC-2 the freeze was refused though the implementation passed before the person's unfreeze: exit %d\n%s%s",
			r.code, r.stdout, r.stderr)
	}
	if got := narrow.last(t); !slices.Equal(got, []string{"internal/refund_test.go"}) {
		t.Errorf("AC-1 the narrow run was handed %q, want only the test added since the lifted freeze", got)
	}
	u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), []string{"internal/refund_test.go"}, []string{"internal/invoice_test.go"})
	u178Holds(t, wt, "internal/invoice_test.go", "internal/refund_test.go")
}

// AC-2: with --json the freeze prints one JSON object and nothing else, which
// a skill parses, and the object is a freeze taken.
func TestAC2AFreezeTakenUnderTheRuleWithJSONPrintsOneObject(t *testing.T) {
	t.Parallel()
	_, _ = u178Opened(t)
	r := run(t, "freeze", "--json")
	if r.code != 0 {
		t.Fatalf("AC-2 the freeze was refused: exit %d\n%s", r.code, r.stderr)
	}
	got := decode[freezePayload](t, r)
	if !got.OK || got.Story != "US-001" || !slices.Contains(got.Files, "added_test.go") {
		t.Errorf("AC-2 --json said %+v, want the freeze of US-001 holding added_test.go", got)
	}
}

// AC-2 as written: the rule opens where the implementation gate was recorded
// before the person's latest unfreeze, whatever freeze that unfreeze lifted.
// The criteria govern over D-2's narrower reading, which the backlog does not
// state: a gate before an earlier unfreeze still opens a later one, and so
// does one recorded before the first freeze (THREATS T-1's wider window, which
// the docs state).
func TestAC2AnImplementationGateBeforeTheLatestUnfreezeOpensTheRuleWhateverFreezeItLifted(t *testing.T) {
	t.Parallel()
	t.Run("AC-2 a gate before an earlier unfreeze opens a later one", func(t *testing.T) {
		t.Parallel()
		root, spy := u178Opened(t)
		if r := run(t, "freeze"); r.code != 0 {
			t.Fatalf("AC-2 the first freeze under the rule was refused: exit %d\n%s", r.code, r.stderr)
		}
		mustRun(t, "unfreeze", "--reason", "and one more row")
		writeFile(t, root, "another_test.go", fcTest)
		r := run(t, "freeze")
		if r.code != 0 {
			t.Fatalf("AC-2 the freeze after the second unfreeze was refused: exit %d\n%s", r.code, r.stderr)
		}
		if got := spy.last(t); !slices.Equal(got, []string{"another_test.go"}) {
			t.Errorf("AC-1 the run after the second unfreeze was handed %q, want only another_test.go", got)
		}
		u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), []string{"another_test.go"}, []string{"added_test.go", "kept_test.go"})
	})
	t.Run("AC-2 a gate recorded before the first freeze opens the rule", func(t *testing.T) {
		t.Parallel()
		spy := newU178Spy(t)
		root := fcStarted(t, map[string]string{"old_test.go": fcTest})
		u178Narrow(t, root, spy, "exit 1")
		writeFile(t, root, "kept_test.go", fcTest)
		writeFile(t, root, "reworked_test.go", fcTest)
		u178Implemented(t)
		mustRun(t, "freeze")
		u178Unfrozen(t)
		u178Reworked(t, root)
		u178Narrow(t, root, spy, "exit 0")
		r := run(t, "freeze")
		if r.code != 0 {
			t.Fatalf("AC-2 the freeze was refused though a gate was recorded since the cut and before the unfreeze: exit %d\n%s",
				r.code, r.stderr)
		}
		u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), []string{"added_test.go", "reworked_test.go"}, []string{"kept_test.go"})
	})
}

// ---------------------------------------------------------------------- AC-3

// u178BeforeTheCut is AC-3's "since its cut" through the real flow: US-001's
// implementation gate is recorded in one worktree, the iteration ends, a
// person releases the story, and it is begun again in a new worktree cut from
// a trunk that has moved, on the record it already had. There the freeze is
// taken over a failing run and lifted by a person, and a passing test is then
// refused: the only implementation gate on the record came before the cut.
// The outcome is pinned, not how the code tells the cut apart; nothing here
// compares times, which are stamped to the second.
func u178BeforeTheCut(t *testing.T) {
	t.Helper()
	main, wt := ldWalked(t, ldWalk{})
	wtMust(t, wt, ldSession, "", "gate", "implementation", "fail", "--note", "the first attempt's code is wrong")
	wtMust(t, wt, "", "", "stop")
	wtMust(t, main, "", "", "release", "US-001", "--reason", "the story is begun again from trunk")
	wtGit(t, main, "worktree", "remove", "--force", wt)
	wtGit(t, main, "branch", "-D", swBranchOf("US-001"))
	oldCut := swRecord(t, main, "US-001").Cut
	ldMoveTrunk(t, main)

	// A person puts the story back to be begun again, as for a story
	// reopened: in progress, start would carry it on where it is.
	wtSetStatus(t, main, "US-001", model.StatusReady)
	wtMust(t, main, ldSession, "", "start", "US-001")
	again := swWorktreeOf(main, "US-001")
	record := swRecord(t, main, "US-001")
	if record.Cut == "" || record.Cut == oldCut {
		t.Fatalf("the story was not begun again from a new cut: cut %q, was %q", record.Cut, oldCut)
	}
	if !strings.Contains(wtRead(t, wtRecordPath(main, "US-001")), "the first attempt's code is wrong") {
		t.Fatal("the record begun again does not carry the first attempt's implementation gate")
	}
	// The freeze stayed with the old worktree (release says so): a person
	// lifts it on the record before this worktree freezes.
	wtMust(t, again, "", "", "unfreeze", "--reason", "the freeze stayed in the worktree that was removed")

	spy := newU178Spy(t)
	setConfigOnDisk(t, again, "commands", map[string]string{"test_files": spy.ends("exit 1")})
	writeFile(t, again, "internal/invoice_test.go", "package internal\n\n// AC-1\n")
	setenv(t, store.SessionEnv, ldSession)
	approveWaited(t, model.GateTestsFrozen)
	wtMust(t, again, ldSession, "", "freeze")
	wtMust(t, again, "", "", "unfreeze", "--reason", u178Reason)

	setConfigOnDisk(t, again, "commands", map[string]string{"test_files": spy.ends("exit 0")})
	writeFile(t, again, "internal/refund_test.go", "package internal\n\n// AC-1, a row the code already passes\n")
	setenv(t, store.SessionEnv, ldSession)
	approveWaited(t, model.GateTestsFrozen)
	kept := wtRead(t, wtRecordPath(main, "US-001"))
	r := wtRun(t, again, ldSession, "", "freeze")
	if got := spy.times(t); got != 2 {
		t.Errorf("AC-3 the narrow run ran %d times, want twice: the refusal is not of a run that passed", got)
	}
	if r.code == 0 || !strings.Contains(r.stderr, fcCode) || r.stdout != "" {
		t.Errorf("AC-3 a passing run was frozen though the only implementation gate came before the cut: exit %d\n%s%s",
			r.code, r.stdout, r.stderr)
	}
	if wtExists(fcLockPath(again)) {
		t.Error("AC-3 the refused freeze left a freeze on disk")
	}
	if got := wtRead(t, wtRecordPath(main, "US-001")); got != kept {
		t.Error("AC-3 the refused freeze changed the record")
	}
}

// AC-3 and THREATS T-2: where no implementation gate has been recorded since
// the cut, or the freeze was lifted by the stop and not by a person, a passing
// run is refused with SDLC-E0085 as it is on a first freeze. These hold what
// is refused today, and
// TestAC2AfterAnImplementationFailAndAPersonsUnfreezeAPassingRunIsFrozenAndSaysSo
// holds that the same steps with the gate recorded are not.
func TestAC3WithNoImplementationGateSinceTheCutAPassingRunIsStillRefused(t *testing.T) {
	t.Parallel()
	t.Run("AC-3 no implementation gate since the cut", func(t *testing.T) {
		t.Parallel()
		root, spy := u178Closed(t)
		record := wtRead(t, fcRecord(root))
		u178RefusedAPassingRun(t, run(t, "freeze"), root, record, spy, 1)
	})
	t.Run("AC-3 an implementation gate from before the story's current cut", func(t *testing.T) {
		t.Parallel()
		u178BeforeTheCut(t)
	})
	t.Run("AC-3 the freeze lifted by the stop, not by a person", func(t *testing.T) {
		t.Parallel()
		root, spy := u178Frozen(t)
		u178Implemented(t)
		// What the stop does to a finished story's freeze (releaseFreeze).
		if err := os.Remove(fcLockPath(root)); err != nil {
			t.Fatal(err)
		}
		var r model.Record
		wtReadJSON(t, fcRecord(root), &r)
		r.Append(unfreezeEvent, finishedUnfreeze, time.Now())
		wtWriteJSON(t, fcRecord(root), r)
		u178Reworked(t, root)
		u178Narrow(t, root, spy, "exit 0")
		record := wtRead(t, fcRecord(root))
		u178RefusedAPassingRun(t, run(t, "freeze"), root, record, spy, 1)
	})
}

// ---------------------------------------------------------------------- AC-4

// AC-4: where the rule is open, commands.freeze_check still runs first and its
// failure refuses as today, before the narrow run is made; once it passes the
// freeze is taken.
func TestAC4TheCheckStillRunsFirstAndRefusesWhereThePassingRunWouldBeFrozen(t *testing.T) {
	t.Parallel()
	root, spy := u178Opened(t)
	check := newFCSpy(t)
	commands := map[string]string{"test_files": spy.ends("exit 0"), "freeze_check": check.reports() + "; exit 1"}
	setConfigOnDisk(t, root, "commands", commands)
	record := wtRead(t, fcRecord(root))
	r := run(t, "freeze")
	fcRefused(t, r, root, record)
	suSays(t, r.stderr, fcKey)
	if check.times(t) != 1 {
		t.Errorf("AC-4 the check ran %d times, want once", check.times(t))
	}
	if got := spy.times(t); got != 1 {
		t.Errorf("AC-4 the narrow run was made after the check failed: %d runs", got)
	}

	commands["freeze_check"] = check.reports()
	setConfigOnDisk(t, root, "commands", commands)
	if r := run(t, "freeze"); r.code != 0 {
		t.Fatalf("AC-4 the freeze was refused once the check passed: exit %d\n%s", r.code, r.stderr)
	}
	note := u178FreezeAfterUnfreeze(t, fcRecord(root))
	if !strings.Contains(note, fcKey) || !strings.Contains(note, u178Passes) {
		t.Errorf("AC-4 the freeze's note does not say both the check passed and the tests %s: %q", u178Passes, note)
	}
}

// ---------------------------------------------------------------------- AC-5

// AC-5: where the rule is open, a narrow run that could not run is refused
// whatever gates were recorded, and a name a run cannot be handed is refused
// before any run (THREATS T-9). The last row takes the same freeze once the
// run passes, so each refusal before it is of the rule open.
func TestAC5ARunThatCouldNotRunIsRefusedWhateverGatesWereRecorded(t *testing.T) {
	t.Parallel()
	root, spy := u178Opened(t)
	for _, tc := range []struct{ name, then string }{
		{"AC-5 status 127", "exit 127"},
		{"AC-5 status 126", "exit 126"},
		{"AC-5 a signal", "kill -KILL $$"},
		// The program the run names is not there, so it cannot start: the
		// shell answers 127 for it. A missing shell is refused before any run,
		// as noShell, and cannot be made here without taking git off PATH too.
		{"AC-5 a program that is not there", "u178-no-such-program --run-tests"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.then == "kill -KILL $$" && runtime.GOOS == "windows" {
				t.Skip("Git Bash on Windows does not end a shell by a signal it sends itself")
			}
			u178Narrow(t, root, spy, tc.then)
			before, record := spy.times(t), wtRead(t, fcRecord(root))
			r := run(t, "freeze")
			fcRefused(t, r, root, record)
			suSays(t, r.stderr, "could not be run")
			if got := spy.times(t); got != before+1 {
				t.Errorf("%s: the narrow run ran %d times, want one more than %d", tc.name, got, before)
			}
		})
	}
	t.Run("AC-5 a name the run cannot be handed one to a line", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows does not allow a line break in a file name")
		}
		u178Narrow(t, root, spy, "exit 0")
		writeFile(t, root, "line\nbreak_test.go", fcTest)
		before, record := spy.times(t), wtRead(t, fcRecord(root))
		fcRefused(t, run(t, "freeze"), root, record)
		if got := spy.times(t); got != before {
			t.Errorf("AC-5 the narrow run was handed a name with a line break: %d runs, want %d", got, before)
		}
		if err := os.Remove(filepath.Join(root, "line\nbreak_test.go")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("AC-5 and the same freeze with the run passing is taken", func(t *testing.T) {
		u178Narrow(t, root, spy, "exit 0")
		if r := run(t, "freeze"); r.code != 0 {
			t.Fatalf("AC-2 the freeze was refused with the rule open and the run passing: exit %d\n%s", r.code, r.stderr)
		}
	})
}

// ---------------------------------------------------------------------- AC-6

// AC-6: no command a model can run opens the rule. The implementation gate it
// can record at any time, recorded after the person's unfreeze rather than
// before it, does not.
func TestAC6AnImplementationGateAModelRecordsAfterThePersonsUnfreezeDoesNotOpenTheRule(t *testing.T) {
	t.Parallel()
	root, spy := u178Frozen(t)
	u178Unfrozen(t)
	u178Implemented(t)
	u178Reworked(t, root)
	u178Narrow(t, root, spy, "exit 0")
	record := wtRead(t, fcRecord(root))
	u178RefusedAPassingRun(t, run(t, "freeze"), root, record, spy, 1)
}

// AC-6: no configuration setting opens the rule where no implementation gate
// preceded the person's unfreeze: not the settings of the freeze, not a narrow
// run spelled as commands.test, and not a check that passes.
func TestAC6NoSettingOpensTheRuleWithoutAnImplementationGate(t *testing.T) {
	t.Parallel()
	root, spy := u178Closed(t)
	for _, tc := range []struct {
		name     string
		section  string
		settings func() any
	}{
		{"AC-6 freeze.allow_new_test_files", "freeze", func() any { return map[string]any{"allow_new_test_files": true} }},
		{"AC-6 freeze.max_corrections", "freeze", func() any { return map[string]any{"max_corrections": 99} }},
		{"AC-6 commands.test in place of commands.test_files", "commands", func() any {
			return map[string]string{"test": spy.ends("exit 0"), "test_files": ""}
		}},
		{"AC-6 a commands.freeze_check that passes", "commands", func() any {
			return map[string]string{"test_files": spy.ends("exit 0"), "freeze_check": "exit 0"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u178Narrow(t, root, spy, "exit 0")
			setConfigOnDisk(t, root, "freeze", map[string]any{"allow_new_test_files": false})
			setConfigOnDisk(t, root, tc.section, tc.settings())
			before, record := spy.times(t), wtRead(t, fcRecord(root))
			u178RefusedAPassingRun(t, run(t, "freeze"), root, record, spy, before)
		})
	}
}

// u178Variables is every SDLC_ variable the binary's source names, with the
// ones a command sdlc runs is handed left out: either set, the freeze refuses
// to start inside a run, which says nothing of this rule. Read from the source
// as it is, so a variable added to open the rule is among them.
func u178Variables(t *testing.T) []string {
	t.Helper()
	named := regexp.MustCompile(`"(SDLC_[A-Z0-9_]+)`)
	found := map[string]bool{}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case "release", "testscan", "tools", "testenv", "testdata":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range named.FindAllSubmatch(raw, -1) {
				found[string(m[1])] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	delete(found, freezeFilesVariable)
	delete(found, "SDLC_RUN_DIR")
	if len(found) == 0 {
		t.Fatal("the source names no SDLC_ variable, so this row would hold nothing")
	}
	return slices.Sorted(maps.Keys(found))
}

// AC-6: no environment variable opens the rule where no implementation gate
// preceded the person's unfreeze. Each is set for the process, so this test is
// not parallel.
func TestAC6NoEnvironmentVariableOpensTheRuleWithoutAnImplementationGate(t *testing.T) {
	root, spy := u178Closed(t)
	for _, name := range u178Variables(t) {
		for _, value := range []string{"1", "off"} {
			t.Run("AC-6 "+name+"="+value, func(t *testing.T) {
				if strings.HasSuffix(name, "_FILE") || strings.HasSuffix(name, "_DIR") || strings.HasSuffix(name, "_BIN") {
					value = filepath.Join(wtTempDir(t), value)
				}
				t.Setenv(name, value)
				before, record := spy.times(t), wtRead(t, fcRecord(root))
				u178RefusedAPassingRun(t, run(t, "freeze"), root, record, spy, before)
			})
		}
	}
}

// ---------------------------------------------------------------------- AC-7

// u178KeysBefore is every top-level key of a record that the release before
// this change, v0.7.1, knows: what it keeps when it saves one.
var u178KeysBefore = []string{
	"story", "created", "base", "commit_base", "commit", "range_unknown", "head_past_commit", "cut", "forks",
	"codemap_commit", "change", "change_base", "landing", "replay", "trunk_tests", "gates", "events",
	"escalations", "approvals", "reviews", "security_sensitive", "flags", "metrics", "spend", "staffing",
	"freeze_run", "landing_run",
}

// u178RecordBefore is a record as v0.7.1 decodes it, kind for kind: its
// strings, its flags, the objects and lists it holds, its events field by field
// and its freeze run. A key it does not know it ignores, as json.Unmarshal
// does; a key it knows with a value of another kind it cannot load.
type u178RecordBefore struct {
	Story          string                    `json:"story"`
	Created        string                    `json:"created"`
	Base           string                    `json:"base"`
	CommitBase     string                    `json:"commit_base"`
	Commit         string                    `json:"commit"`
	RangeUnknown   bool                      `json:"range_unknown"`
	HeadPastCommit string                    `json:"head_past_commit"`
	Cut            string                    `json:"cut"`
	Forks          json.RawMessage           `json:"forks"`
	CodemapCommit  string                    `json:"codemap_commit"`
	Change         string                    `json:"change"`
	ChangeBase     string                    `json:"change_base"`
	Landing        map[string]any            `json:"landing"`
	Replay         map[string]any            `json:"replay"`
	TrunkTests     map[string]any            `json:"trunk_tests"`
	Gates          map[string]map[string]any `json:"gates"`
	Events         []struct {
		At        string         `json:"at"`
		Type      string         `json:"type"`
		Message   string         `json:"message"`
		AgentType string         `json:"agent_type"`
		AgentID   string         `json:"agent_id"`
		Reason    string         `json:"reason"`
		Choice    map[string]any `json:"choice"`
	} `json:"events"`
	Escalations []map[string]any `json:"escalations"`
	Approvals   []map[string]any `json:"approvals"`
	Reviews     []map[string]any `json:"reviews"`
	Security    *bool            `json:"security_sensitive"`
	Flags       map[string]any   `json:"flags"`
	Metrics     map[string]any   `json:"metrics"`
	Spend       []map[string]any `json:"spend"`
	Staffing    map[string]any   `json:"staffing"`
	FreezeRun   *struct {
		Name       string `json:"name"`
		Exit       int    `json:"exit"`
		DurationMS int64  `json:"duration_ms"`
		Digest     string `json:"digest"`
		TreeHash   string `json:"tree_hash"`
	} `json:"freeze_run"`
	LandingRun map[string]any `json:"landing_run"`
}

// u178LoadsBefore holds that the record at path loads as v0.7.1 loads it, with
// every event of the record as this release reads it, and gives its events.
func u178LoadsBefore(t *testing.T, path string) u178RecordBefore {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var before u178RecordBefore
	if err := json.Unmarshal(raw, &before); err != nil {
		t.Fatalf("AC-7 the record does not load in the release before: %v\n%s", err, raw)
	}
	var now model.Record
	if err := model.DecodeRecord(raw, &now); err != nil {
		t.Fatalf("AC-7 the record does not load in this release: %v", err)
	}
	if len(before.Events) != len(now.Events) {
		t.Fatalf("AC-7 the release before reads %d events, this one %d", len(before.Events), len(now.Events))
	}
	for i, e := range now.Events {
		if before.Events[i].Type != e.Type || before.Events[i].Message != e.Message {
			t.Errorf("AC-7 event %d reads as %q %q in the release before, %q %q in this one",
				i, before.Events[i].Type, before.Events[i].Message, e.Type, e.Message)
		}
	}
	return before
}

// AC-7: a record written after the change loads in the release before, both
// while the unfreeze holds what it lifted and once the freeze under the rule
// is taken, and that release reads the note with the freeze.
func TestAC7ARecordWrittenAfterTheChangeLoadsInTheReleaseBefore(t *testing.T) {
	t.Parallel()
	root, _ := u178Opened(t)
	u178LoadsBefore(t, fcRecord(root))
	mustRun(t, "freeze")
	before := u178LoadsBefore(t, fcRecord(root))
	noted := false
	for _, e := range before.Events {
		noted = noted || e.Type == "freeze" && strings.Contains(e.Message, u178Passes)
	}
	if !noted {
		t.Error("AC-7 the release before does not read the note of AC-2 with the freeze")
	}
}

// AC-7 and THREATS T-4: a record the release before saved after the person's
// unfreeze keeps only the keys it knows. It loads in this release, the rule
// still opens from its events, and the run, with nothing to say what was
// lifted, takes every test file touched since the cut.
func TestAC7ARecordSavedByTheReleaseBeforeAfterTheUnfreezeStillFreezes(t *testing.T) {
	t.Parallel()
	root, spy := u178Frozen(t)
	u178Implemented(t)
	u178Unfrozen(t)
	var kept map[string]json.RawMessage
	wtReadJSON(t, fcRecord(root), &kept)
	for key := range kept {
		if !slices.Contains(u178KeysBefore, key) {
			delete(kept, key)
		}
	}
	raw, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fcRecord(root), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"maturity"`)) {
		t.Fatal("the record still holds a key the release before does not know")
	}
	u178Reworked(t, root)
	u178Narrow(t, root, spy, "exit 0")

	r := run(t, "freeze")
	if r.code != 0 {
		t.Fatalf("AC-7 the freeze on a record the release before saved was refused: exit %d\n%s", r.code, r.stderr)
	}
	want := []string{"added_test.go", "kept_test.go", "reworked_test.go"}
	if got := spy.last(t); !slices.Equal(got, want) {
		t.Errorf("AC-7 the run was handed %q, want every test touched since the cut %q", got, want)
	}
	u178Names(t, "AC-2 the line", u178PassLine(t, r.stdout), want, []string{"old_test.go"})
}
