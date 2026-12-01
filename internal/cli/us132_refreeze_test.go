package cli

// US-132, the binary's share: `sdlc refreeze <ID> --reason "..."` takes a
// fresh SDET's correction of a frozen test into tests.lock only where the
// binary itself finds (a) the criteria byte for byte as at the freeze, (b) the
// changed tests failing at the commit the story was cut from, in a scratch
// worktree, (c) no frozen test function or file gone, (d) the test reviewer's
// latest review of tests_frozen an approve of the new hashes, and (e) fewer
// corrections than freeze.max_corrections (AC-2). Anything else is refused
// under one new code that names each condition that failed and changes
// nothing (AC-3); so is a refreeze while the freeze is lifted (AC-4, D-7). An
// accepted one is a decision on the record and reopens Gate 3 as an unfreeze
// does (AC-5), and `sdlc unfreeze` is the person's as before (AC-6). The
// hook's rule for the implementer is internal/shellpolicy's.
//
// The rows name no symbol the story has still to write: the command is run
// as a person or a model types it, and what it wrote is read from disk.
// Implementation choices the rows rest on, from the test plan: the test-name
// setting is paths.tests.name_pattern, a regular expression whose first
// group, or whole match where it has none, is a test's name (D-4); a refusal
// names a condition that failed by its letter, "(a)" to "(e)", and names no
// letter of one that held, but for (b), which it says was not run (D-8).
//
// Helpers carry an rf prefix, for refreeze.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

const (
	rfCode   = "SDLC-E0097"
	rfReason = "TestAC1RefusesAZeroTotal asserted the wrong message; AC-1 names the zero total"
	// rfTest and rfOther are the story's two frozen test files.
	rfTest  = "internal/invoice_test.go"
	rfOther = "internal/refund_test.go"
	// rfPattern is a Go test's name, as sdlc init writes it for Go.
	rfPattern = `(?m)^func (Test\w*)\(`
	// rfAtTheCut is the story's narrow command as frozen: it passes where the
	// behaviour is, billing.go with an Invoice, and fails where it is not, as
	// a new test does.
	rfAtTheCut = `if grep -q Invoice billing.go; then exit 0; fi; exit 1`
	// rfVacuous is the mark of a corrected test that passes without the
	// behaviour: rfRecorder's command exits 0 for a file holding it.
	rfVacuous = "PASSES-AT-THE-CUT"
	// rfNotUnderstood is how sdlc refuses a command line it has no command
	// or flag for, which no row may take for a refreeze's refusal.
	rfNotUnderstood = "did not understand its command line"
)

const rfFrozen = "package internal\n\nimport \"testing\"\n\n" +
	"// AC-1\nfunc TestAC1RefusesANonPositiveTotal(t *testing.T) { t.Fatal(\"no invoice yet\") }\n\n" +
	"// AC-1\nfunc TestAC1RefusesAZeroTotal(t *testing.T) { t.Fatal(\"SDLC-E0001\") }\n"

const rfOtherBody = "package internal\n\nimport \"testing\"\n\n" +
	"// AC-2\nfunc TestAC2RefundsTheWholeTotal(t *testing.T) { t.Fatal(\"no refund yet\") }\n"

// rfCorrected is the SDET's correction of rfTest: a body changed, every name kept.
var rfCorrected = strings.Replace(rfFrozen, `t.Fatal("SDLC-E0001")`, `t.Fatal("a zero total is not refused yet")`, 1)

// rfPOSIX skips a row whose configured command is a POSIX shell line.
func rfPOSIX(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the story's configured commands here are POSIX shell lines; the e2e sandbox covers Windows")
	}
}

// rfSet sets the configuration key at path in root's .sdlc/config.json,
// making the objects on the way where there are none.
func rfSet(t *testing.T, root string, value any, path ...string) {
	t.Helper()
	file := filepath.Join(root, ".sdlc", "config.json")
	var cfg map[string]any
	wtReadJSON(t, file, &cfg)
	at := cfg
	for _, key := range path[:len(path)-1] {
		next, ok := at[key].(map[string]any)
		if !ok {
			next = map[string]any{}
			at[key] = next
		}
		at = next
	}
	at[path[len(path)-1]] = value
	wtWriteJSON(t, file, cfg)
}

// rfWalked is US-001 at the implementation in its worktree, its work written,
// with rfTest and rfOther frozen under rfAtTheCut and rfPattern, the test
// reviewer staffed and approving, and the commit the story was cut from.
func rfWalked(t *testing.T) (main, wt, cut string) {
	t.Helper()
	rfPOSIX(t)
	main, notes := walkedCopyNoted(t, "us132 refreeze", func(t *testing.T, root string) map[string]string {
		t.Helper()
		ldRepositoryAt(t, root, func(root string) {
			rfSet(t, root, rfAtTheCut, "commands", "test_files")
			rfSet(t, root, rfPattern, "paths", "tests", "name_pattern")
			rfSet(t, root, true, "team", "agents", "test-reviewer", "enabled")
			rfSet(t, root, true, "team", "agents", "test-reviewer", "can_block")
		})
		cut := ldTrunk(t, root)
		wt := swCheckStarted(t, root, "US-001", ldSession, swStarted(t, root, ldSession))
		swReach(t, wt, ldSession, model.GateTestsFrozen)
		writeFile(t, wt, rfTest, rfFrozen)
		writeFile(t, wt, rfOther, rfOtherBody)
		mustRunWith(t, "# Test plan\n", "artifact", "write", "test_plan")
		approveWaited(t, model.GateTestsFrozen)
		mustRun(t, "freeze")
		mustRun(t, "gate", "tests_frozen", "pass", "--note", "frozen by the test helper")
		swPass(t, wt, ldSession, model.GatePlan, model.GateImplementation)
		ldWork(t, wt)
		return map[string]string{"cut": cut}
	})
	wt = swWorktreeOf(main, "US-001")
	chdir(t, wt)
	setenv(t, store.SessionEnv, ldSession)
	return main, wt, notes["cut"]
}

// rfRecorder makes the story's narrow command rfAtTheCut that also writes, in
// a directory of the test's own, where it ran, the files it was given, and
// the copy of rfTest it found; it passes for a file that holds rfVacuous. key
// is test_files, or test with test_files empty. It returns the directory.
func rfRecorder(t *testing.T, wt, key string) string {
	t.Helper()
	rec := t.TempDir()
	line := "d='" + rec + `'; pwd > "$d/pwd"; cp "$SDLC_TEST_FILES" "$d/files"; ` +
		`cp ` + rfTest + ` "$d/test" 2>/dev/null; ` +
		`if grep -q ` + rfVacuous + ` $(cat "$SDLC_TEST_FILES") 2>/dev/null; then exit 0; fi; ` + rfAtTheCut
	if key == "test" {
		rfSet(t, wt, "", "commands", "test_files")
	}
	rfSet(t, wt, line, "commands", key)
	return rec
}

// rfApprove records the test reviewer's approve of the tests as they are now.
func rfApprove(t *testing.T, wt string) {
	t.Helper()
	wtMust(t, wt, ldSession, "# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "approve")
}

// rfCorrect writes the SDET's correction of rfTest and the test reviewer's
// approve of it.
func rfCorrect(t *testing.T, wt string) {
	t.Helper()
	writeFile(t, wt, rfTest, rfCorrected)
	rfApprove(t, wt)
}

func rfRefreeze(t *testing.T, wt string) result {
	t.Helper()
	return wtRun(t, wt, ldSession, "", "refreeze", "US-001", "--reason", rfReason)
}

// rfUnread is the decisions_unread that sdlc status --json gives.
func rfUnread(t *testing.T, wt string) int {
	t.Helper()
	got := decode[struct {
		DecisionsUnread *int `json:"decisions_unread"`
	}](t, wtMust(t, wt, ldSession, "", "status", "--json"))
	if got.DecisionsUnread == nil {
		t.Fatal("AC-5 sdlc status --json has no decisions_unread")
	}
	return *got.DecisionsUnread
}

// rfState is what a refused refreeze must leave as it was: the record, the
// freeze, the story's decisions and the checkouts git knows.
func rfState(t *testing.T, main, wt string) string {
	t.Helper()
	lock := "(no freeze)"
	if raw, err := os.ReadFile(auLock(wt)); err == nil {
		lock = string(raw)
	}
	decisions := "(no decisions)"
	if raw, err := os.ReadFile(filepath.Join(main, ".sdlc", "stories", "US-001", "DECISIONS.md")); err == nil {
		decisions = string(raw)
	}
	return wtRead(t, wtRecordPath(main, "US-001")) + "\n--- lock\n" + lock +
		"\n--- decisions\n" + decisions + "\n--- worktrees\n" + swGit(t, main, "worktree", "list", "--porcelain")
}

// rfHash is the SHA-256 the freeze keeps for body.
func rfHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// rfLockFiles is the hash tests.lock keeps for each file.
func rfLockFiles(t *testing.T, wt string) map[string]string {
	t.Helper()
	var files map[string]string
	if err := json.Unmarshal(mgLockJSON(t, wt)["files"], &files); err != nil {
		t.Fatalf("tests.lock has no files that read: %v", err)
	}
	return files
}

// rfRefused holds r to AC-3: refused under rfCode, every condition in failed
// named by its letter and no other but (b), which is named as not run where
// it is not in failed, and the fix sends the story to a person with the
// escalate command as it is typed (decision D-9).
func rfRefused(t *testing.T, r result, failed ...string) (said, fix string) {
	t.Helper()
	out := r.stdout + r.stderr
	if r.code == 0 {
		t.Fatalf("sdlc refreeze went ahead:\n%s", out)
	}
	if !strings.Contains(out, rfCode) || strings.Contains(out, rfNotUnderstood) {
		t.Fatalf("sdlc refreeze was not refused with %s:\n%s", rfCode, out)
	}
	said, fix = ldRefusal(t, out, rfCode)
	for _, letter := range []string{"a", "b", "c", "d", "e"} {
		named := strings.Contains(said, "("+letter+")")
		want := slices.Contains(failed, letter)
		switch {
		case want && !named:
			t.Errorf("AC-3 the refusal does not name condition (%s), which failed:\n%s", letter, said)
		case letter == "b" && !want && len(failed) > 0:
			if !named || !strings.Contains(said, "not run") {
				t.Errorf("AC-3 with D-8 the refusal does not say (b) was not run:\n%s", said)
			}
		case !want && named:
			t.Errorf("AC-3 the refusal names condition (%s), which held:\n%s", letter, said)
		}
	}
	if !strings.Contains(fix, "sdlc escalate frozen_test_wrong --message") {
		t.Errorf("AC-3 with D-9 the fix does not give `sdlc escalate frozen_test_wrong --message`:\n%s", fix)
	}
	if strings.Contains(fix, "sdlc escalate US-001") || strings.Contains(fix, "sdlc escalate <ID>") {
		t.Errorf("AC-3 with D-9 the fix gives an escalate form that fails when pasted:\n%s", fix)
	}
	return said, fix
}

// AC-2 and AC-5: a correction that meets every condition is taken into the
// freeze. The run that judged it ran at the cut in a scratch worktree, on the
// changed file alone, over the corrected bytes, and the scratch worktree is
// gone after. The lock holds the new hash and a blob of the new bytes (THREATS
// T-9), the freeze stands intact, the criteria snapshot is the freeze's, the
// record says freeze, refreeze and decision, the decision is the sdet's and
// names the file, the conditions and the reason, Gate 3 and every later gate
// reopen, tests_frozen is recorded again at once, and status counts the
// decision unread. The decision names the verifier's finding it answers.
func TestAC2AC5ACorrectionThatMeetsEveryConditionIsRefrozenAndRecordedAsADecision(t *testing.T) {
	t.Parallel()
	main, wt, cut := rfWalked(t)
	// The verifier's finding that only a test change fixes is the one the
	// correction answers, so the decision has a finding to name (D-10).
	swPass(t, wt, ldSession, model.GateImplementation, model.GateVerifierReview)
	wtMust(t, wt, ldSession, "# verifier\n", "review", "add", "verifier_review", "verifier", "block",
		"--important", "1", "--needs-test-change", pvTestFinding)
	rec := rfRecorder(t, wt, "test_files")
	before := mgLockJSON(t, wt)
	events := len(swRecord(t, main, "US-001").Events)
	unread := rfUnread(t, wt)
	rfCorrect(t, wt)

	r := rfRefreeze(t, wt)
	if r.code != 0 {
		t.Fatalf("AC-2 sdlc refreeze refused a correction that meets every condition, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}

	ran := strings.TrimSpace(wtRead(t, filepath.Join(rec, "pwd")))
	for _, checkout := range []string{wt, main} {
		if same, _ := filepath.EvalSymlinks(checkout); ran == checkout || ran == same {
			t.Errorf("AC-2(b) the narrow command ran in %s, a checkout of the story, not a scratch worktree at the cut", ran)
		}
	}
	if wtExists(ran) {
		t.Errorf("AC-2(b) the scratch worktree %s is still there after the run", ran)
	}
	if strings.Contains(swGit(t, main, "worktree", "list", "--porcelain"), filepath.Base(ran)) {
		t.Errorf("AC-2(b) git still lists the scratch worktree %s", ran)
	}
	if got := strings.Fields(wtRead(t, filepath.Join(rec, "files"))); !slices.Equal(got, []string{rfTest}) {
		t.Errorf("AC-2(b) SDLC_TEST_FILES named %v, want the changed file alone, %s", got, rfTest)
	}
	if got := wtRead(t, filepath.Join(rec, "test")); got != rfCorrected {
		t.Errorf("AC-2(b) the scratch worktree held %s as\n%s\nnot the correction", rfTest, got)
	}
	if cut == "" {
		t.Fatal("the walk noted no cut")
	}

	files := rfLockFiles(t, wt)
	if files[rfTest] != rfHash(rfCorrected) {
		t.Errorf("AC-2 tests.lock keeps %s as %s, want the correction's %s", rfTest, files[rfTest], rfHash(rfCorrected))
	}
	if files[rfOther] != rfHash(rfOtherBody) {
		t.Errorf("AC-2 tests.lock changed %s, which the correction did not touch", rfOther)
	}
	if _, blobs := mgBlobField(t, mgLockJSON(t, wt)); swGitRaw(t, wt, "cat-file", "blob", blobs[rfTest]) != rfCorrected {
		t.Errorf("AC-2 with THREATS T-9 the blob tests.lock keeps for %s is not the correction's bytes", rfTest)
	}
	after := mgLockJSON(t, wt)
	for name, raw := range before {
		if name == "files" || name == "blobs" || name == "at" {
			continue
		}
		if string(after[name]) != string(raw) {
			t.Errorf("AC-2(a) with THREATS T-7 the refreeze rewrote tests.lock's %q from %s to %s; the snapshot is the freeze's", name, raw, after[name])
		}
	}
	if fr := decode[statusPayload](t, wtMust(t, wt, ldSession, "", "status", "--json")).Freeze; fr == nil || !fr.Intact {
		t.Errorf("AC-2 the freeze is not standing intact after the refreeze: %+v", fr)
	}

	record := swRecord(t, main, "US-001")
	kinds := swEventsSince(record, events)
	for _, want := range []string{"freeze", "refreeze", model.EventDecision, model.EventGatesReopened} {
		if !slices.Contains(kinds, want) {
			t.Errorf("AC-5 the record gained %v, with no %s event", kinds, want)
		}
	}
	var choice *model.Choice
	for _, e := range record.Events[events:] {
		if e.Type == model.EventDecision && e.Choice != nil {
			choice = e.Choice
		}
	}
	if choice == nil {
		t.Fatal("AC-5 the refreeze recorded no decision with its choice")
	}
	if choice.By != "sdet" {
		t.Errorf("AC-5 with D-10 the decision is by %q, want sdet, whose correction was applied", choice.By)
	}
	all := choice.Question + "\n" + choice.Chosen + "\n" + choice.Reason
	for _, want := range []string{rfReason, rfTest, "(a)", "(b)", "(c)", "(d)", "(e)", "verifier", "F-1"} {
		if !strings.Contains(all, want) {
			t.Errorf("AC-5 with D-10 the decision does not name %q, among the file changed, the finding answered, the conditions and the reason:\n%s", want, all)
		}
	}
	for _, g := range []model.Gate{model.GateTestsFrozen, model.GateImplementation} {
		if record.Gates[g].Status == model.GatePass {
			t.Errorf("AC-5 gate %s still stands passed after the refreeze", g)
		}
	}
	if next := decode[statusPayload](t, wtMust(t, wt, ldSession, "", "status", "--json")).NextGate; next != string(model.GateTestsFrozen) {
		t.Errorf("AC-5 the next gate is %q after the refreeze, want tests_frozen", next)
	}
	decisions := wtRead(t, filepath.Join(main, ".sdlc", "stories", "US-001", "DECISIONS.md"))
	if !strings.Contains(decisions, rfReason) || !strings.Contains(decisions, "sdlc refreeze") || !strings.Contains(decisions, "F-1") {
		t.Errorf("AC-5 with D-10 DECISIONS.md does not hold the refreeze's decision, naming sdlc refreeze as a writer and the finding F-1 it answers:\n%s", decisions)
	}
	// sdlc log lists committed stories only; mid-story the person learns of
	// the decision from status, and the e2e sandbox reads the log after the
	// commit.
	if got := rfUnread(t, wt); got != unread+1 {
		t.Errorf("AC-5 decisions_unread went from %d to %d over the refreeze, want one more", unread, got)
	}
	if got := wtRun(t, wt, ldSession, "", "gate", "tests_frozen", "pass", "--note", "the correction is frozen"); got.code != 0 {
		t.Errorf("AC-5 tests_frozen is not recorded again at once after the refreeze, exit %d:\n%s", got.code, got.stderr)
	}
}

// AC-2(b) where commands.test_files is empty: commands.test is the run at the
// cut, in a scratch worktree.
func TestAC2TheRunAtTheCutIsCommandsTestWhereTestFilesIsEmpty(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rec := rfRecorder(t, wt, "test")
	rfCorrect(t, wt)
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("AC-2 sdlc refreeze refused with commands.test as the run, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	ran := strings.TrimSpace(wtRead(t, filepath.Join(rec, "pwd")))
	if same, _ := filepath.EvalSymlinks(wt); ran == "" || ran == wt || ran == same || ran == main {
		t.Errorf("AC-2(b) commands.test ran in %q, not a scratch worktree at the cut", ran)
	}
}

// AC-2(a) and THREATS T-7: the criteria are compared byte for byte, id, type
// and text, with the snapshot the freeze took; a lock an older sdlc took has
// none and fails (a) closed. A backlog only reformatted is not a change.
func TestAC2AC3ACorrectionIsRefusedWhenTheCriteriaChangedSinceTheFreeze(t *testing.T) {
	t.Parallel()
	edit := func(change func(c map[string]any)) func(t *testing.T, main, wt string) {
		return func(t *testing.T, main, wt string) {
			t.Helper()
			for _, root := range []string{main, wt} {
				path := filepath.Join(root, "user_stories.json")
				var backlog map[string]any
				wtReadJSON(t, path, &backlog)
				for _, s := range wtStoriesIn(t, backlog) {
					if s["id"] != "US-001" {
						continue
					}
					criteria, _ := s["acceptance_criteria"].([]any)
					if len(criteria) == 0 {
						t.Fatalf("US-001 has no criteria to change: %v", s)
					}
					first, _ := criteria[0].(map[string]any)
					change(first)
				}
				wtWriteJSON(t, path, backlog)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, main, wt string)
	}{
		{"AC-2a a zero-width space in a criterion's text", edit(func(c map[string]any) { text, _ := c["text"].(string); c["text"] = text + "\u200b" })},
		{"AC-2a a criterion's type", edit(func(c map[string]any) { c["type"] = "ubiquitous-changed" })},
		{"AC-2a a criterion's id", edit(func(c map[string]any) { c["id"] = "AC-9" })},
		{"AC-2a a lock with no snapshot", func(t *testing.T, _, wt string) {
			t.Helper()
			lock := mgLockJSON(t, wt)
			old := map[string]json.RawMessage{}
			for _, k := range []string{"schema", "story", "at", "files", "blobs"} {
				old[k] = lock[k]
			}
			wtWriteJSON(t, auLock(wt), old)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rec := rfRecorder(t, wt, "test_files")
			rfCorrect(t, wt)
			tc.change(t, main, wt)
			before := rfState(t, main, wt)
			rfRefused(t, rfRefreeze(t, wt), "a")
			if after := rfState(t, main, wt); after != before {
				t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
			}
			if wtExists(filepath.Join(rec, "pwd")) {
				t.Errorf("AC-3 with D-8 the run at the cut was made though (a) had already failed")
			}
		})
	}
}

// AC-2(a): reformatting the backlog changes no criterion, so the correction
// is taken.
func TestAC2ABacklogOnlyReformattedIsNotAChangeOfTheCriteria(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	for _, root := range []string{main, wt} {
		path := filepath.Join(root, "user_stories.json")
		var backlog any
		wtReadJSON(t, path, &backlog)
		out, err := json.Marshal(backlog) // one line, keys sorted
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, out, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("AC-2(a) a reformatted backlog refused the correction, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// AC-2(b) and THREATS T-2: a corrected test that passes at the cut no longer
// asks for the behaviour, and a run that could not run proves nothing; both
// are refused, and the scratch worktree is gone after either.
func TestAC2AC3ACorrectionIsRefusedWhenItsTestDoesNotFailAtTheCut(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(t *testing.T, wt string)
	}{
		{"AC-2b the corrected test passes at the cut", func(t *testing.T, wt string) {
			t.Helper()
			rfRecorder(t, wt, "test_files")
			writeFile(t, wt, rfTest, rfCorrected+"\n// "+rfVacuous+"\n")
		}},
		{"AC-2b the run could not run", func(t *testing.T, wt string) {
			t.Helper()
			rfSet(t, wt, "exit 127", "commands", "test_files")
			writeFile(t, wt, rfTest, rfCorrected)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			tc.set(t, wt)
			rfApprove(t, wt)
			before := rfState(t, main, wt)
			rfRefused(t, rfRefreeze(t, wt), "b")
			if after := rfState(t, main, wt); after != before {
				t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or left a worktree")
			}
		})
	}
}

// AC-2(c) and THREATS T-5: a frozen test function renamed or removed, a
// frozen file deleted, a lock with no blobs to read the names from, and a
// project with no test-name setting are each refused under (c); a function
// moved from one held file to another is not.
func TestAC2AC3ACorrectionIsRefusedWhenAFrozenTestFunctionOrFileIsGone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(t *testing.T, wt string)
		// says is a name the refusal has to give.
		says string
	}{
		{"AC-2c a frozen function renamed", func(t *testing.T, wt string) {
			t.Helper()
			writeFile(t, wt, rfTest, strings.Replace(rfCorrected, "TestAC1RefusesAZeroTotal(", "TestAC1RefusesAZeroTotalLater(", 1))
		}, "TestAC1RefusesAZeroTotal"},
		{"AC-2c a frozen function removed", func(t *testing.T, wt string) {
			t.Helper()
			body, _, _ := strings.Cut(rfCorrected, "// AC-1\nfunc TestAC1RefusesAZeroTotal")
			writeFile(t, wt, rfTest, body)
		}, "TestAC1RefusesAZeroTotal"},
		{"AC-2c a frozen file deleted", func(t *testing.T, wt string) {
			t.Helper()
			writeFile(t, wt, rfTest, rfCorrected)
			if err := os.Remove(filepath.Join(wt, filepath.FromSlash(rfOther))); err != nil {
				t.Fatal(err)
			}
		}, rfOther},
		{"AC-2c a lock with no blobs", func(t *testing.T, wt string) {
			t.Helper()
			writeFile(t, wt, rfTest, rfCorrected)
			lock := mgLockJSON(t, wt)
			name, _ := mgBlobField(t, lock)
			delete(lock, name)
			wtWriteJSON(t, auLock(wt), lock)
		}, ""},
		{"AC-2c no test-name setting", func(t *testing.T, wt string) {
			t.Helper()
			writeFile(t, wt, rfTest, rfCorrected)
			rfSet(t, wt, "", "paths", "tests", "name_pattern")
		}, "name_pattern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rfRecorder(t, wt, "test_files")
			tc.set(t, wt)
			rfApprove(t, wt)
			before := rfState(t, main, wt)
			said, _ := rfRefused(t, rfRefreeze(t, wt), "c")
			if tc.says != "" && !strings.Contains(said, tc.says) {
				t.Errorf("AC-3 the refusal under (c) does not name %s:\n%s", tc.says, said)
			}
			if after := rfState(t, main, wt); after != before {
				t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
			}
		})
	}
}

// AC-2(c) with D-4: the names are compared over every held file, so a test
// moved from one frozen file to the other is not a test gone.
func TestAC2AFrozenTestMovedToAnotherHeldFileIsNotRefused(t *testing.T) {
	t.Parallel()
	_, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	kept, moved, _ := strings.Cut(rfFrozen, "// AC-1\nfunc TestAC1RefusesAZeroTotal")
	writeFile(t, wt, rfTest, kept)
	writeFile(t, wt, rfOther, rfOtherBody+"\n// AC-1\nfunc TestAC1RefusesAZeroTotal"+moved)
	rfApprove(t, wt)
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("AC-2(c) a test moved between held files was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if files := rfLockFiles(t, wt); len(files) != 2 {
		t.Errorf("AC-2 tests.lock holds %v after the move, want both files", files)
	}
}

// AC-2 and AC-1's third kind: a correction may add a test file for a
// criterion that had none. The lock takes the new file with a blob of its
// bytes, the run at the cut is given it beside the changed file, and a new
// file that passes at the cut is refused under (b) like a changed one.
func TestAC2ACorrectionThatAddsATestFileTakesItIntoTheFreeze(t *testing.T) {
	t.Parallel()
	const added = "internal/credit_test.go"
	body := "package internal\n\nimport \"testing\"\n\n" +
		"// AC-1\nfunc TestAC1RefusesANegativeCredit(t *testing.T) {\n\tt.Fatal(\"a negative credit is not refused yet\")\n}\n"

	t.Run("AC-2 a new failing file is frozen with its blob", func(t *testing.T) {
		t.Parallel()
		_, wt, _ := rfWalked(t)
		rec := rfRecorder(t, wt, "test_files")
		writeFile(t, wt, rfTest, rfCorrected)
		writeFile(t, wt, added, body)
		rfApprove(t, wt)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("AC-2 a correction that adds a failing test file was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		files := rfLockFiles(t, wt)
		if files[added] != rfHash(body) {
			t.Errorf("AC-2 tests.lock holds %s as %q, want the hash of its bytes; it holds %v", added, files[added], files)
		}
		if _, blobs := mgBlobField(t, mgLockJSON(t, wt)); blobs[added] == "" || swGitRaw(t, wt, "cat-file", "blob", blobs[added]) != body {
			t.Errorf("AC-2 with THREATS T-9 tests.lock keeps no blob of %s's bytes: %v", added, blobs)
		}
		got := strings.Fields(wtRead(t, filepath.Join(rec, "files")))
		slices.Sort(got)
		if want := []string{added, rfTest}; !slices.Equal(got, want) {
			t.Errorf("AC-2(b) SDLC_TEST_FILES named %v, want the new file beside the changed one, %v", got, want)
		}
	})

	t.Run("AC-2b a new file that passes at the cut is refused", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		writeFile(t, wt, added, body+"\n// "+rfVacuous+"\n")
		rfApprove(t, wt)
		state := rfState(t, main, wt)
		rfRefused(t, rfRefreeze(t, wt), "b")
		if got := rfState(t, main, wt); got != state {
			t.Errorf("AC-3 a refused refreeze changed the story's state:\nbefore %s\nafter  %s", state, got)
		}
	})
}

// AC-2(d) with D-6: only the test reviewer's latest review of tests_frozen,
// an approve of exactly the hashes about to be locked, will do, whatever
// can_block says; no review of the new content, a stale approve, a latest
// block, a non-blocking reviewer's note and a reviewer not staffed each fail.
func TestAC2AC3ACorrectionIsRefusedWithoutTheTestReviewersApproveOfTheNewHashes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(t *testing.T, wt string)
	}{
		{"AC-2d only the freeze's approve, of the old bytes", func(t *testing.T, wt string) {
			t.Helper()
			writeFile(t, wt, rfTest, rfCorrected)
		}},
		{"AC-2d an approve gone stale by a later edit", func(t *testing.T, wt string) {
			t.Helper()
			rfCorrect(t, wt)
			writeFile(t, wt, rfTest, rfCorrected+"\n// and one more line\n")
		}},
		{"AC-2d a block after the approve", func(t *testing.T, wt string) {
			t.Helper()
			rfCorrect(t, wt)
			wtMust(t, wt, ldSession, "# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "block",
				"--important", "1", "--finding", "important "+rfTest+": the correction drops the zero case")
		}},
		{"AC-2d a non-blocking test reviewer's note", func(t *testing.T, wt string) {
			t.Helper()
			rfSet(t, wt, false, "team", "agents", "test-reviewer", "can_block")
			writeFile(t, wt, rfTest, rfCorrected)
			wtMust(t, wt, ldSession, "# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "note")
		}},
		{"AC-2d no test reviewer staffed", func(t *testing.T, wt string) {
			t.Helper()
			rfSet(t, wt, false, "team", "agents", "test-reviewer", "enabled")
			writeFile(t, wt, rfTest, rfCorrected)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rec := rfRecorder(t, wt, "test_files")
			tc.set(t, wt)
			before := rfState(t, main, wt)
			rfRefused(t, rfRefreeze(t, wt), "d")
			if after := rfState(t, main, wt); after != before {
				t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
			}
			if wtExists(filepath.Join(rec, "pwd")) {
				t.Errorf("AC-3 with D-8 the run at the cut was made though (d) had already failed")
			}
		})
	}
}

// AC-2(d) with D-6: a non-blocking test reviewer's approve of the new hashes
// is an approve.
func TestAC2ANonBlockingTestReviewersApproveOfTheNewHashesWillDo(t *testing.T) {
	t.Parallel()
	_, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfSet(t, wt, false, "team", "agents", "test-reviewer", "can_block")
	rfCorrect(t, wt)
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("AC-2(d) a non-blocking test reviewer's approve was refused, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// AC-2(e), D-11 and THREATS T-8: freeze.max_corrections counts the refreezes
// on the record, all time. Absent, it is 3, so a fourth is refused; 0 turns
// corrections off; a refused refreeze is not counted; and a person's unfreeze
// and freeze do not reset the count.
func TestAC2AC3ACorrectionIsRefusedAtTheCapAndZeroTurnsCorrectionsOff(t *testing.T) {
	t.Parallel()
	correction := func(t *testing.T, wt string, n int) {
		t.Helper()
		writeFile(t, wt, rfTest, strings.Replace(rfCorrected, "not refused yet", "not refused yet, take "+string(rune('0'+n)), 1))
		rfApprove(t, wt)
	}
	t.Run("AC-2e absent is three", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		for n := 1; n <= 3; n++ {
			correction(t, wt, n)
			if r := rfRefreeze(t, wt); r.code != 0 {
				t.Fatalf("AC-2(e) correction %d of the default three was refused, exit %d:\n%s%s", n, r.code, r.stdout, r.stderr)
			}
		}
		correction(t, wt, 4)
		before := rfState(t, main, wt)
		said, _ := rfRefused(t, rfRefreeze(t, wt), "e")
		if !strings.Contains(said, "max_corrections") {
			t.Errorf("AC-3 the refusal at the cap does not name freeze.max_corrections:\n%s", said)
		}
		if after := rfState(t, main, wt); after != before {
			t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
		}
	})
	t.Run("AC-2e zero is off", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		rfSet(t, wt, 0, "freeze", "max_corrections")
		correction(t, wt, 1)
		before := rfState(t, main, wt)
		rfRefused(t, rfRefreeze(t, wt), "e")
		if after := rfState(t, main, wt); after != before {
			t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
		}
	})
	t.Run("AC-2e a refusal is not counted and an unfreeze does not reset the count", func(t *testing.T) {
		t.Parallel()
		_, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		rfSet(t, wt, 1, "freeze", "max_corrections")
		writeFile(t, wt, rfTest, rfCorrected) // no approve: refused under (d)
		rfRefused(t, rfRefreeze(t, wt), "d")
		correction(t, wt, 1)
		if r := rfRefreeze(t, wt); r.code != 0 {
			t.Fatalf("AC-2(e) the one correction allowed was refused after a refused one, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
		}
		wtMust(t, wt, "", "", "unfreeze", "--reason", "a person looks again")
		rfApprove(t, wt)
		// After an unfreeze the freeze is a first one and runs the narrow
		// command, which ldWork's billing.go would pass; (e) is checked
		// first and D-8 runs no (b) once it fails, so the run is not needed.
		rfSet(t, wt, "exit 1", "commands", "test_files")
		wtMust(t, wt, ldSession, "", "freeze")
		correction(t, wt, 2)
		rfRefused(t, rfRefreeze(t, wt), "e")
	})
}

// AC-3: every condition that failed is named, not only the first.
func TestAC3TheRefusalNamesEveryConditionThatFailed(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	writeFile(t, wt, rfTest, strings.Replace(rfCorrected, "TestAC1RefusesAZeroTotal(", "TestAC1Gone(", 1)) // (c), and no approve: (d)
	rfSet(t, wt, 0, "freeze", "max_corrections")                                                           // (e)
	before := rfState(t, main, wt)
	rfRefused(t, rfRefreeze(t, wt), "c", "d", "e")
	if after := rfState(t, main, wt); after != before {
		t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
	}
}

// AC-3 and AC-6: the refusal's fix, pasted as it is given, hands the story to
// a person as frozen_test_wrong, as today.
func TestAC3AC6TheRefusalsEscalationHandsTheStoryToAPersonAsFrozenTestWrong(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	writeFile(t, wt, rfTest, rfCorrected)
	rfRefused(t, rfRefreeze(t, wt), "d")
	wtMust(t, wt, ldSession, "", "escalate", "frozen_test_wrong", "--message", "AC-1: the correction was refused under (d)")
	if pending, ok := swRecord(t, main, "US-001").PendingEscalation(); !ok || !strings.Contains(pending.Message, "(d)") {
		t.Errorf("AC-6 the story is not with a person as frozen_test_wrong: %+v", pending)
	}
}

// AC-4 with D-7: while the freeze is lifted, refreeze is refused binary-side
// under the new code, and takes no freeze.
func TestAC4RefreezeIsRefusedWhileTheFreezeIsLifted(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	wtMust(t, wt, "", "", "unfreeze", "--reason", "a person rewrites the tests")
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	r := rfRefreeze(t, wt)
	out := r.stdout + r.stderr
	if r.code == 0 || !strings.Contains(out, rfCode) {
		t.Fatalf("AC-4 sdlc refreeze was not refused with %s while the freeze is lifted, exit %d:\n%s", rfCode, r.code, out)
	}
	if strings.Contains(out, "SDLC-E0023") {
		t.Errorf("AC-4 with D-7 the refusal is SDLC-E0023's, not the refreeze's own code:\n%s", out)
	}
	if said, _ := ldRefusal(t, out, rfCode); !strings.Contains(said, "lifted") {
		t.Errorf("AC-4 the refusal does not say the freeze is lifted:\n%s", said)
	}
	if wtExists(auLock(wt)) {
		t.Error("AC-4 the refused refreeze took a freeze")
	}
	if after := rfState(t, main, wt); after != before {
		t.Errorf("AC-3 the refused refreeze changed the record, the freeze, the decisions or the worktrees")
	}
}

// AC-2 and THREATS T-6: a test file changed while the run at the cut is
// going is refused, and the lock is as it was.
func TestAC2ATestFileChangedDuringTheRunIsRefused(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfSet(t, wt, `printf '\n// changed during the run\n' >> '`+filepath.Join(wt, filepath.FromSlash(rfTest))+`'; exit 1`, "commands", "test_files")
	rfCorrect(t, wt)
	lock := wtRead(t, auLock(wt))
	record := wtRead(t, wtRecordPath(main, "US-001"))
	r := rfRefreeze(t, wt)
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "SDLC-E") || strings.Contains(r.stdout+r.stderr, rfNotUnderstood) {
		t.Fatalf("AC-2 a test file changed during the run was taken into the freeze, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(wtRead(t, filepath.Join(wt, filepath.FromSlash(rfTest))), "changed during the run") {
		t.Fatalf("AC-2 the refreeze was refused before its run at the cut, so a change during the run was never tried:\n%s", r.stderr)
	}
	if wtRead(t, auLock(wt)) != lock || wtRead(t, wtRecordPath(main, "US-001")) != record {
		t.Error("AC-3 the refused refreeze changed the freeze or the record")
	}
}

// AC-6: refreeze is the model's command, so it is not refused inside Claude
// Code, and `sdlc unfreeze` is still the person's: refused there with
// SDLC-E0079, and in a person's terminal it lifts a refrozen freeze as before.
// Not parallel: the marker is the process's own variable.
func TestAC6RefreezeRunsInsideClaudeCodeAndUnfreezeStaysAPersonsCommand(t *testing.T) {
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	t.Setenv(store.ClaudeCodeMarkers()[0], "1")
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("AC-2 sdlc refreeze was refused inside Claude Code, where the loop runs it, exit %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	r := wtRun(t, wt, ldSession, "", "unfreeze", "--reason", "a model tries")
	if r.code == 0 || !strings.Contains(r.stderr, "SDLC-E0079") {
		t.Errorf("AC-6 sdlc unfreeze went ahead, or was refused otherwise, inside Claude Code, exit %d:\n%s", r.code, r.stderr)
	}
	if !wtExists(auLock(wt)) {
		t.Fatal("AC-6 the freeze was lifted from inside Claude Code")
	}
	t.Setenv(store.ClaudeCodeMarkers()[0], "")
	wtMust(t, wt, "", "", "unfreeze", "--reason", "a person looks again")
	if wtExists(auLock(wt)) {
		t.Error("AC-6 a person's unfreeze did not lift a refrozen freeze")
	}
	lifted := false
	for _, e := range swRecord(t, main, "US-001").Events {
		lifted = lifted || e.Type == "unfreeze" && strings.Contains(e.Message, "a person looks again")
	}
	if !lifted {
		t.Error("AC-6 no unfreeze event carries the person's reason")
	}
}
