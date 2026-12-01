package cli

// US-132, the rows the design review asked for (PLAN.md, "Rows the frozen
// tests do not have"), added under a person's unfreeze. Each function's name
// carries its row, R-n, and the criterion it serves. They reuse the walk and
// the helpers of us132_refreeze_test.go, and like those rows they name no
// symbol the story has still to write: the command is run as it is typed, and
// what it wrote is read from disk.
//
// Helpers here carry an rn prefix, for refreeze rows.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/shellx"
)

// rnStoryDir is the story's directory in the main checkout, where the
// refreeze logs go.
func rnStoryDir(main string) string { return filepath.Join(main, ".sdlc", "stories", "US-001") }

// rnRefusal holds r to a refusal under rfCode that the command itself made,
// and gives what it said and its fix. It asks nothing of the letters: the
// refusals here come before the conditions or after the run, where
// rfRefused's rule for (b) does not apply.
func rnRefusal(t *testing.T, r result) (said, fix string) {
	t.Helper()
	out := r.stdout + r.stderr
	if r.code == 0 {
		t.Fatalf("sdlc refreeze went ahead:\n%s", out)
	}
	if !strings.Contains(out, rfCode) || strings.Contains(out, rfNotUnderstood) {
		t.Fatalf("sdlc refreeze was not refused with %s:\n%s", rfCode, out)
	}
	if strings.Contains(out, "panic") || strings.Contains(out, "goroutine ") {
		t.Errorf("sdlc refreeze panicked rather than refusing:\n%s", out)
	}
	return ldRefusal(t, out, rfCode)
}

// rnEditedBacklog is the backlog at path with US-001's first criterion's
// text extended by more: a change of the criteria since the freeze.
func rnEditedBacklog(t *testing.T, path, more string) map[string]any {
	t.Helper()
	var backlog map[string]any
	wtReadJSON(t, path, &backlog)
	changed := false
	for _, s := range wtStoriesIn(t, backlog) {
		if s["id"] != "US-001" {
			continue
		}
		criteria, _ := s["acceptance_criteria"].([]any)
		if len(criteria) == 0 {
			t.Fatalf("US-001 has no criteria to change: %v", s)
		}
		first, _ := criteria[0].(map[string]any)
		text, _ := first["text"].(string)
		first["text"] = text + more
		changed = true
	}
	if !changed {
		t.Fatalf("no US-001 in %s", path)
	}
	return backlog
}

// rnRefreezes is how many refreeze events the story's record holds.
func rnRefreezes(t *testing.T, main string) int {
	t.Helper()
	n := 0
	for _, e := range swRecord(t, main, "US-001").Events {
		if e.Type == "refreeze" {
			n++
		}
	}
	return n
}

// rnNoRunLog fails where a refused refreeze left a run log in the story's
// directory: nothing was to be written.
func rnNoRunLog(t *testing.T, main string) {
	t.Helper()
	entries, _ := os.ReadDir(rnStoryDir(main))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "refreeze-") {
			t.Errorf("AC-3 the refused refreeze wrote %s in the story's directory", e.Name())
		}
	}
}

// rnTmpdir points TMPDIR, which os.TempDir reads, at a directory of the
// test's own, and gives it as the command will resolve it. Not for a
// parallel test: it is the process's variable.
func rnTmpdir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// rnFifo makes a named pipe at path, which the row's commands use to wait
// for the test without a sleep.
func rnFifo(t *testing.T, path string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "mkfifo", path).CombinedOutput(); err != nil {
		t.Skipf("no mkfifo here to hold the first refreeze at its run: %v %s", err, out)
	}
}

// R-1, AC-2(b) and AC-3: a new test file whose name holds a line feed would
// arrive as two names in SDLC_TEST_FILES, so (b) would hold whatever the test
// asserts; one with a zero-width character would forge a line of DECISIONS.md.
// Each is refused under (b) before any run, the fix says to rename the file,
// and nothing is written.
func TestR1AC2AC3ANewTestFileWhoseNameBreaksALineOrHidesACharacterIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, file string }{
		{"R-1 AC-2b a line feed in the name", "internal/credit\n_test.go"},
		{"R-1 AC-2b a zero-width space in the name", "internal/cre\u200bdit_test.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rec := rfRecorder(t, wt, "test_files")
			writeFile(t, wt, rfTest, rfCorrected)
			writeFile(t, wt, tc.file, "package internal\n\nimport \"testing\"\n\n// AC-1\nfunc TestAC1RefusesANegativeCredit(t *testing.T) { t.Fatal(\"not yet\") }\n")
			rfApprove(t, wt)
			before := rfState(t, main, wt)
			said, fix := rfRefused(t, rfRefreeze(t, wt), "b")
			if !strings.Contains(said+fix, "rename the file") {
				t.Errorf("R-1 the refusal does not say to rename the file:\n%s\n%s", said, fix)
			}
			if after := rfState(t, main, wt); after != before {
				t.Errorf("R-1 AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
			}
			if wtExists(filepath.Join(rec, "pwd")) {
				t.Errorf("R-1 the run at the cut was made with a name it cannot be given")
			}
			rnNoRunLog(t, main)
		})
	}
}

// R-2, AC-2 and AC-3: a refreeze with nothing changed would spend a
// correction and reopen every gate for no change, so it is refused and the
// record stays as it was; so is a second one after an accepted correction.
func TestR2AC2AC3ARefreezeWithNothingChangedIsRefusedAndTheRecordIsUnchanged(t *testing.T) {
	t.Parallel()
	t.Run("R-2 AC-2 nothing changed since the freeze", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rec := rfRecorder(t, wt, "test_files")
		rfApprove(t, wt)
		before := rfState(t, main, wt)
		said, fix := rnRefusal(t, rfRefreeze(t, wt))
		if !strings.Contains(said+fix, "no correction") {
			t.Errorf("R-2 the refusal does not say there is no correction to take:\n%s\n%s", said, fix)
		}
		if after := rfState(t, main, wt); after != before {
			t.Error("R-2 AC-3 a refreeze with nothing changed changed the story's state")
		}
		if wtExists(filepath.Join(rec, "pwd")) {
			t.Error("R-2 a refreeze with nothing changed made the run at the cut")
		}
	})
	t.Run("R-2 AC-2 a second refreeze after an accepted one", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rec := rfRecorder(t, wt, "test_files")
		rfCorrect(t, wt)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("R-2 the first correction was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		if err := os.Remove(filepath.Join(rec, "pwd")); err != nil {
			t.Fatalf("R-2 the first refreeze made no run at the cut: %v", err)
		}
		rfApprove(t, wt)
		before, counted := rfState(t, main, wt), rnRefreezes(t, main)
		said, fix := rnRefusal(t, rfRefreeze(t, wt))
		if !strings.Contains(said+fix, "no correction") {
			t.Errorf("R-2 the refusal does not say there is no correction to take:\n%s\n%s", said, fix)
		}
		if after := rfState(t, main, wt); after != before {
			t.Error("R-2 AC-3 the second refreeze changed the story's state")
		}
		if got := rnRefreezes(t, main); got != counted {
			t.Errorf("R-2 AC-2e the second refreeze was counted: %d refreezes, was %d", got, counted)
		}
		if wtExists(filepath.Join(rec, "pwd")) {
			t.Error("R-2 the second refreeze made the run at the cut")
		}
	})
}

// R-3, AC-4 and AC-3: the lifted check reads both halves of the freeze. A
// lock put back while the record shows the freeze lifted, and a record that
// shows a freeze whose lock is gone, are each refused under the new code with
// the freeze_broken escalation, and neither panics.
func TestR3AC4AC3AFreezeWhoseLockAndRecordDisagreeIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		breakIt func(t *testing.T, wt string)
	}{
		{"R-3 AC-4 a lock while the record shows the freeze lifted", func(t *testing.T, wt string) {
			t.Helper()
			lock := wtRead(t, auLock(wt))
			wtMust(t, wt, "", "", "unfreeze", "--reason", "a person rewrites the tests")
			if err := os.WriteFile(auLock(wt), []byte(lock), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"R-3 AC-4 a record showing a freeze with the lock gone", func(t *testing.T, wt string) {
			t.Helper()
			if err := os.Remove(auLock(wt)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rec := rfRecorder(t, wt, "test_files")
			tc.breakIt(t, wt)
			rfCorrect(t, wt)
			before := rfState(t, main, wt)
			_, fix := rnRefusal(t, rfRefreeze(t, wt))
			if !strings.Contains(fix, "sdlc escalate freeze_broken --message") {
				t.Errorf("R-3 the fix does not hand the broken freeze to a person with sdlc escalate freeze_broken --message:\n%s", fix)
			}
			if after := rfState(t, main, wt); after != before {
				t.Error("R-3 AC-3 the refused refreeze changed the story's state")
			}
			if wtExists(filepath.Join(rec, "pwd")) {
				t.Error("R-3 the run at the cut was made on a broken freeze")
			}
		})
	}
}

// R-4, AC-2: commands.freeze_check runs in the story's checkout over the
// changed set. One that fails refuses the correction with its output, and
// nothing is written; one that holds only where the story's work is, there
// being no Invoice in billing.go at the cut, is accepted, and is given the
// changed set in SDLC_FREEZE_FILES.
func TestR4AC2CommandsFreezeCheckRunsInTheStoryCheckoutOverTheChangedSet(t *testing.T) {
	t.Parallel()
	t.Run("R-4 AC-2 a failing freeze_check refuses", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		const said = "THE-CHECK-FOUND-A-LINT-ERROR"
		rfSet(t, wt, "echo "+said+"; exit 3", "commands", "freeze_check")
		rfCorrect(t, wt)
		before := rfState(t, main, wt)
		r := rfRefreeze(t, wt)
		what, fix := rnRefusal(t, r)
		if !strings.Contains(what+fix, "freeze_check") {
			t.Errorf("R-4 the refusal does not name commands.freeze_check:\n%s\n%s", what, fix)
		}
		if !strings.Contains(r.stdout+r.stderr, said) {
			t.Errorf("R-4 the refusal does not give the tail of the check's output:\n%s%s", r.stdout, r.stderr)
		}
		if after := rfState(t, main, wt); after != before {
			t.Error("R-4 AC-3 the refused refreeze changed the story's state")
		}
	})
	t.Run("R-4 AC-2 a freeze_check that holds only in the story checkout is accepted", func(t *testing.T) {
		t.Parallel()
		_, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		seen := filepath.Join(t.TempDir(), "freeze-files")
		rfSet(t, wt, `grep -q Invoice billing.go || exit 1; printf '%s' "${SDLC_FREEZE_FILES-UNSET}" > '`+seen+`'`,
			"commands", "freeze_check")
		writeFile(t, wt, "internal/credit_test.go", "package internal\n\nimport \"testing\"\n\n"+
			"// AC-1\nfunc TestAC1RefusesANegativeCredit(t *testing.T) { t.Fatal(\"not yet\") }\n")
		rfCorrect(t, wt)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("R-4 a freeze_check that holds in the story checkout refused the correction, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		got := strings.Fields(wtRead(t, seen))
		slices.Sort(got)
		if want := []string{"internal/credit_test.go", rfTest}; !slices.Equal(got, want) {
			t.Errorf("R-4 SDLC_FREEZE_FILES named %v, want the changed set %v", got, want)
		}
	})
}

// R-5, AC-2(b): no run must never mean (b) holds. With commands.test_files
// and commands.test both empty, (b) fails, naming both keys.
func TestR5AC2BFailsNamingBothKeysWhereThereIsNoCommandToRun(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfSet(t, wt, "", "commands", "test_files")
	rfSet(t, wt, "", "commands", "test")
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	said, fix := rfRefused(t, rfRefreeze(t, wt), "b")
	both := said + "\n" + fix
	if !strings.Contains(both, "commands.test_files") {
		t.Errorf("R-5 the refusal does not name commands.test_files:\n%s", both)
	}
	if !strings.Contains(strings.ReplaceAll(both, "commands.test_files", ""), "commands.test") {
		t.Errorf("R-5 the refusal does not name commands.test:\n%s", both)
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("R-5 AC-3 the refused refreeze changed the story's state")
	}
}

// R-6, AC-2(c): a frozen file that the test listing no longer gives, here
// because .gitignore now leaves it out, is a frozen file gone. Otherwise it
// would drop from the freeze in silence.
func TestR6AC2CAFrozenFileTheListingNoLongerGivesFailsAndIsNamed(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rec := rfRecorder(t, wt, "test_files")
	swGit(t, wt, "rm", "--cached", "--quiet", "--ignore-unmatch", "--", rfOther)
	// Appended, so that the seeded lines, /.sdlc/state/ among them, still hold
	// (test review F-3).
	ignore, err := os.OpenFile(filepath.Join(wt, ".gitignore"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ignore.WriteString("\n" + rfOther + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := ignore.Close(); err != nil {
		t.Fatal(err)
	}
	if listed := swGit(t, wt, "ls-files", "--cached", "--others", "--exclude-standard", "--", rfOther); strings.TrimSpace(listed) != "" {
		t.Fatalf("git still lists %s after .gitignore names it: %q", rfOther, listed)
	}
	if !wtExists(filepath.Join(wt, filepath.FromSlash(rfOther))) {
		t.Fatalf("%s is gone from the disk, so this row would be the deleted-file row", rfOther)
	}
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	said, _ := rfRefused(t, rfRefreeze(t, wt), "c")
	if !strings.Contains(said, rfOther) {
		t.Errorf("R-6 the refusal under (c) does not name %s, which the listing let go:\n%s", rfOther, said)
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("R-6 AC-3 the refused refreeze changed the story's state")
	}
	if wtExists(filepath.Join(rec, "pwd")) {
		t.Error("R-6 AC-3 the run at the cut was made though (c) had already failed")
	}
}

// R-7, AC-2(c): a name_pattern that finds no name in the frozen blobs holds
// nothing against a rename, so it fails (c), naming the key.
func TestR7AC2CANamePatternThatFindsNoNameInTheFrozenBlobsFails(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfSet(t, wt, `(?m)^\s*def (test\w*)\(`, "paths", "tests", "name_pattern") // Python's, over Go files
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	said, _ := rfRefused(t, rfRefreeze(t, wt), "c")
	if !strings.Contains(said, "name_pattern") {
		t.Errorf("R-7 the refusal under (c) does not name paths.tests.name_pattern:\n%s", said)
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("R-7 AC-3 the refused refreeze changed the story's state")
	}
}

// R-8, AC-2(d): every staffed instance of the test reviewer counts. With two,
// the first approving the new hashes and the second blocking, the correction
// is refused under (d).
func TestR8AC2DEveryStaffedTestReviewerInstanceHasToApprove(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rec := rfRecorder(t, wt, "test_files")
	rfSet(t, wt, 2, "team", "agents", "test-reviewer", "instances")
	rfCorrect(t, wt)
	wtMust(t, wt, ldSession, "# test-reviewer-2\n", "review", "add", "tests_frozen", "test-reviewer-2", "block",
		"--important", "1", "--finding", "important "+rfTest+": the correction drops the zero case")
	before := rfState(t, main, wt)
	rfRefused(t, rfRefreeze(t, wt), "d")
	if after := rfState(t, main, wt); after != before {
		t.Error("R-8 AC-3 the refused refreeze changed the story's state")
	}
	if wtExists(filepath.Join(rec, "pwd")) {
		t.Error("R-8 AC-3 the run at the cut was made though (d) had already failed")
	}
}

// R-9, AC-2(a): (a) is asked again after the run, so a criterion edited while
// the run at the cut is going, by the run's own command as the THREATS T-6
// row edits a test file, is refused under (a), and the freeze and the record
// are as they were.
func TestR9AC2AACriterionEditedDuringTheRunIsRefusedUnderA(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	edited := t.TempDir()
	var copies []string
	for i, root := range []string{main, wt} {
		path := filepath.Join(root, "user_stories.json")
		copyOf := filepath.Join(edited, string(rune('a'+i)))
		wtWriteJSON(t, copyOf, rnEditedBacklog(t, path, " Edited during the run."))
		copies = append(copies, "cp '"+copyOf+"' '"+path+"'")
	}
	rfSet(t, wt, strings.Join(copies, "; ")+"; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	lock := wtRead(t, auLock(wt))
	record := wtRead(t, wtRecordPath(main, "US-001"))
	said, fix := rnRefusal(t, rfRefreeze(t, wt))
	if !strings.Contains(wtRead(t, filepath.Join(wt, "user_stories.json")), "Edited during the run.") {
		t.Fatalf("R-9 the refreeze was refused before its run at the cut, so an edit during the run was never tried:\n%s", said)
	}
	if !strings.Contains(said, "(a)") {
		t.Errorf("R-9 the refusal after the run does not name (a), the criteria changed:\n%s", said)
	}
	for _, held := range []string{"(c)", "(d)", "(e)"} {
		if strings.Contains(said, held) {
			t.Errorf("R-9 AC-3 the refusal names %s, which held:\n%s", held, said)
		}
	}
	if !strings.Contains(fix, "sdlc escalate frozen_test_wrong --message") {
		t.Errorf("R-9 AC-3 the fix does not give `sdlc escalate frozen_test_wrong --message`:\n%s", fix)
	}
	if wtRead(t, auLock(wt)) != lock || wtRead(t, wtRecordPath(main, "US-001")) != record {
		t.Error("R-9 AC-3 the refused refreeze changed the freeze or the record")
	}
}

// R-10, AC-2(b), with architect F-13 and red-team vector 22: the sweep
// removes only dead scratch trees of this story. A leftover named, as
// os.MkdirTemp names it, sdlc-refreeze-US-001- and digits, is removed by the
// next refreeze; one named for
// another story, and a symlink named as
// this story's leftover is, are left alone. A
// second refreeze while the first's command is still running is refused
// under the run lock before anything is removed, and the first is then
// accepted on its whole tree. Not parallel: TMPDIR is the process's.
func TestR10AC2TheSweepRemovesOnlyThisStorysDeadScratchTrees(t *testing.T) {
	t.Run("R-10 AC-2b a leftover of this story goes, another story's and a symlink stay", func(t *testing.T) {
		main, wt, cut := rfWalked(t)
		elsewhere := t.TempDir()
		rfRecorder(t, wt, "test_files")
		tmp := rnTmpdir(t)
		leftover := filepath.Join(tmp, "sdlc-refreeze-US-001-1234567890")
		other := filepath.Join(tmp, "sdlc-refreeze-US-002-1234567890")
		// Named as a leftover of this story is named, so that only the
		// symlink check, not the name, can leave it alone (test review F-1).
		link := filepath.Join(tmp, "sdlc-refreeze-US-001-2222222222")
		for _, dir := range []string{leftover, other, link} {
			swGit(t, main, "worktree", "add", "--detach", "--quiet", dir, cut)
		}
		// The link's tree is moved out of the temporary directory and a
		// symlink with this story's leftover name put where git still lists it.
		moved := filepath.Join(elsewhere, "kept")
		if err := os.Rename(link, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, link); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		writeFile(t, moved, "kept.txt", "a tree a symlink names\n")
		rfCorrect(t, wt)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("R-10 the correction was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		list := swGit(t, main, "worktree", "list", "--porcelain")
		if wtExists(leftover) || strings.Contains(list, filepath.Base(leftover)) {
			t.Errorf("R-10 this story's leftover scratch tree %s is still there, or still listed:\n%s", leftover, list)
		}
		if !wtExists(filepath.Join(other, "README.md")) || !strings.Contains(list, filepath.Base(other)) {
			t.Errorf("R-10 another story's scratch tree %s was removed, or dropped from git's list:\n%s", other, list)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("R-10 the symlink %s with this story's prefix was removed or replaced: %v", link, err)
		}
		if !wtExists(filepath.Join(moved, "kept.txt")) {
			t.Errorf("R-10 the tree the symlink names, %s, was removed through it", moved)
		}
	})

	t.Run("R-10 AC-2b a second refreeze during the first's run is refused and removes nothing", func(t *testing.T) {
		main, wt, cut := rfWalked(t)
		sync := t.TempDir()
		tmp := rnTmpdir(t)
		ready, gate := filepath.Join(sync, "ready"), filepath.Join(sync, "gate")
		rnFifo(t, ready)
		rnFifo(t, gate)
		// The first's command says it is running, waits for the test, and
		// then holds (b) only on a whole tree: the frozen files are there.
		rfSet(t, wt, `: > '`+ready+`'; read x < '`+gate+`'; `+
			`test -f `+rfTest+` && test -f `+rfOther+` || exit 0; exit 1`, "commands", "test_files")
		rfCorrect(t, wt)
		wtRun(t, wt, ldSession, "", "status") // the invocation's directory and session, set once, before the goroutines

		first := make(chan result, 1)
		go func() {
			var out, errb bytes.Buffer
			code := execute(t, []string{"refreeze", "US-001", "--reason", rfReason}, strings.NewReader(""), &out, &errb)
			first <- result{stdout: out.String(), stderr: errb.String(), code: code}
		}()
		running := make(chan error, 1)
		go func() {
			_, err := os.ReadFile(ready)
			running <- err
		}()
		t.Cleanup(func() {
			select {
			case <-running:
			default:
				// The first never reached its run: let the reader go. Without a
				// reader the open fails at once; a blocking open here hung the
				// row once the body had already taken running's one value.
				if f, err := os.OpenFile(ready, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
					_ = f.Close()
				}
			}
			// A shell still waiting on the gate reads an end of file and goes
			// on; with no reader there, the open fails at once rather than
			// waiting (test review F-6).
			if f, err := os.OpenFile(gate, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				_ = f.Close()
			}
		})
		select {
		case err := <-running:
			if err != nil {
				t.Fatal(err)
			}
		case r := <-first:
			t.Fatalf("R-10 the first refreeze ended before its run, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}

		leftover := filepath.Join(tmp, "sdlc-refreeze-US-001-1234567890")
		swGit(t, main, "worktree", "add", "--detach", "--quiet", leftover, cut)
		// A second refreeze that waited on the run lock, rather than refusing,
		// would wait for ever on a first held at the gate; the bound turns that
		// into this row's own failure, well inside the package's timeout
		// (test review F-6).
		done := make(chan result, 1)
		go func() {
			var out, errb bytes.Buffer
			code := execute(t, []string{"refreeze", "US-001", "--reason", rfReason}, strings.NewReader(""), &out, &errb)
			done <- result{stdout: out.String(), stderr: errb.String(), code: code}
		}()
		bound := time.NewTimer(2 * time.Minute)
		defer bound.Stop()
		var second result
		waited := false
		select {
		case second = <-done:
		case <-bound.C:
			waited = true
		}
		// The first goes on whatever the second did.
		if err := os.WriteFile(gate, []byte("go\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := <-first
		if waited {
			second = <-done
			t.Fatalf("R-10 the second refreeze waited on the first's run lock for two minutes instead of refusing, exit %d:\n%s%s",
				second.code, second.stdout, second.stderr)
		}

		_, fix := rnRefusal(t, second)
		if !strings.Contains(fix, "sdlc refreeze") || !strings.Contains(fix, "wait") {
			t.Errorf("R-10 the second refreeze's fix does not say to wait for the first and run sdlc refreeze again:\n%s", fix)
		}
		if !wtExists(filepath.Join(leftover, "README.md")) {
			t.Error("R-10 the refused second refreeze removed a scratch tree")
		}
		if r.code != 0 {
			t.Errorf("R-10 the first refreeze was refused after the second, so its tree was not whole, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		if rnRefreezes(t, main) != 1 {
			t.Errorf("R-10 the record holds %d refreezes, want the first alone", rnRefreezes(t, main))
		}
	})
}

// R-11, AC-2: a refreeze nested in a configured command would start the run
// again with the project's lock let go, to any depth. Either variable a
// command sdlc runs is given refuses it, and the fix says a person takes
// sdlc refreeze out of the command. Not parallel: the guard reads the
// process's environment.
func TestR11AC2ARefreezeNestedInAConfiguredCommandIsRefused(t *testing.T) {
	for _, variable := range []string{"SDLC_FREEZE_FILES", shellx.RunDirVar} {
		t.Run("R-11 AC-2 "+variable+" set", func(t *testing.T) {
			main, wt, _ := rfWalked(t)
			rec := rfRecorder(t, wt, "test_files")
			rfCorrect(t, wt)
			before := rfState(t, main, wt)
			t.Setenv(variable, rfTest)
			// Fix (iii) does not fix the words that name the variable, so the
			// row asks only for what it does fix.
			_, fix := rnRefusal(t, rfRefreeze(t, wt))
			if !strings.Contains(fix, "a person") || !strings.Contains(fix, "sdlc refreeze") {
				t.Errorf("R-11 the fix does not say a person takes sdlc refreeze out of the configured command:\n%s", fix)
			}
			if after := rfState(t, main, wt); after != before {
				t.Error("R-11 AC-3 the refused refreeze changed the story's state")
			}
			if wtExists(filepath.Join(rec, "pwd")) {
				t.Error("R-11 the nested refreeze made the run at the cut")
			}
		})
	}
}

// R-12, AC-2(b), with architect F-14: the scratch tree is made directly in
// the temporary directory, under no shared parent another account could make
// first, with the prefix sdlc-refreeze-US-001-; and a TMPDIR that resolves
// through a symlink to inside the repository is refused, naming TMPDIR. Not
// parallel: TMPDIR is the process's.
func TestR12AC2TheScratchTreeIsMadeDirectlyInTheTemporaryDirectory(t *testing.T) {
	rfPOSIX(t)
	t.Run("R-12 AC-2b directly in TMPDIR with the story's prefix", func(t *testing.T) {
		_, wt, _ := rfWalked(t)
		rec := rfRecorder(t, wt, "test_files")
		tmp := rnTmpdir(t)
		rfCorrect(t, wt)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("R-12 the correction was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		ran := strings.TrimSpace(wtRead(t, filepath.Join(rec, "pwd")))
		if parent := filepath.Dir(ran); parent != tmp && parent != os.Getenv("TMPDIR") {
			t.Errorf("R-12 the scratch tree %s is not directly in the temporary directory %s", ran, tmp)
		}
		if !strings.HasPrefix(filepath.Base(ran), "sdlc-refreeze-US-001-") {
			t.Errorf("R-12 the scratch tree %s does not carry the prefix sdlc-refreeze-US-001-", ran)
		}
		if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
			t.Errorf("R-12 the refreeze left %v in the temporary directory", entries)
		}
	})
	t.Run("R-12 AC-2b a TMPDIR that resolves inside the repository is refused", func(t *testing.T) {
		main, wt, _ := rfWalked(t)
		inside := filepath.Join(wt, "scratch-inside")
		if err := os.Mkdir(inside, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(t.TempDir(), "tmp")
		if err := os.Symlink(inside, link); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		rec := rfRecorder(t, wt, "test_files")
		rfCorrect(t, wt)
		before := rfState(t, main, wt)
		t.Setenv("TMPDIR", link)
		said, fix := rnRefusal(t, rfRefreeze(t, wt))
		if !strings.Contains(said+fix, "TMPDIR") {
			t.Errorf("R-12 the refusal does not name TMPDIR:\n%s\n%s", said, fix)
		}
		if after := rfState(t, main, wt); after != before {
			t.Error("R-12 AC-3 the refused refreeze changed the story's state")
		}
		if entries, _ := os.ReadDir(inside); len(entries) != 0 || wtExists(filepath.Join(rec, "pwd")) {
			t.Errorf("R-12 a scratch tree was made inside the repository: %v", entries)
		}
	})
}

// R-13, AC-2(b), with red-team vector 1: the run is in a checkout of the
// cut. A command that holds only where README.md is, which an empty
// directory does not have, takes the correction.
func TestR13AC2TheRunAtTheCutIsInACheckoutOfTheCut(t *testing.T) {
	t.Parallel()
	main, wt, cut := rfWalked(t)
	if strings.TrimSpace(swGit(t, main, "ls-tree", "--name-only", cut, "README.md")) != "README.md" {
		t.Fatal("the cut holds no README.md, so this row proves nothing")
	}
	rfSet(t, wt, "test -f README.md || exit 0; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("R-13 a run that holds only in a checkout of the cut refused the correction, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
}
