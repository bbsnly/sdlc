package cli

// US-132, the rest of the rows the design review asked for: PLAN.md's R-14
// to R-17, R-20 and R-21, and R-22 to R-27 from the round-2 findings of the
// architect, the security arbiter and the red team. R-19 is the shell's, in
// internal/shellpolicy. The helpers are us132_refreeze_test.go's and
// us132_rows_test.go's.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

// rnLog is refreeze-<n>.log in the story's directory: the evidence of the
// nth accepted correction.
func rnLog(main string, n int) string {
	return filepath.Join(rnStoryDir(main), fmt.Sprintf("refreeze-%d.log", n))
}

// rnDecision is the text of the last decision on the story's record.
func rnDecision(t *testing.T, main string) string {
	t.Helper()
	var choice *model.Choice
	for _, e := range swRecord(t, main, "US-001").Events {
		if e.Type == model.EventDecision && e.Choice != nil {
			choice = e.Choice
		}
	}
	if choice == nil {
		t.Fatal("the story's record holds no decision")
	}
	return choice.Question + "\n" + choice.Chosen + "\n" + choice.Reason
}

// rnAccepted runs the refreeze and fails the row unless it was taken.
func rnAccepted(t *testing.T, wt, row string) {
	t.Helper()
	if r := rfRefreeze(t, wt); r.code != 0 {
		t.Fatalf("%s the correction was refused, exit %d:\n%s%s", row, r.code, r.stdout, r.stderr)
	}
}

// R-14, AC-2(b), with red-team vector 2: the tree is the commit the story was
// cut from, not trunk's tip. With trunk moved on by a commit that adds
// CHANGES.md, a command that passes where CHANGES.md is still takes the
// correction.
func TestR14AC2TheRunIsAtTheCutNotAtTrunksTip(t *testing.T) {
	t.Parallel()
	main, wt, cut := rfWalked(t)
	if strings.TrimSpace(swGit(t, main, "ls-tree", "--name-only", cut, "CHANGES.md")) != "" {
		t.Fatal("the cut already holds CHANGES.md, so this row proves nothing")
	}
	ldMoveTrunk(t, main)
	rfSet(t, wt, "test -f CHANGES.md && exit 0; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-14 with trunk moved past the start,")
}

// R-15, AC-2(b), with red-team vector 3: every held test file is copied into
// the scratch tree, not only the changed ones. With only rfTest changed, a
// command that passes where rfOther is missing still takes the correction.
func TestR15AC2EveryHeldTestFileIsCopiedIntoTheScratchTree(t *testing.T) {
	t.Parallel()
	_, wt, _ := rfWalked(t)
	rfSet(t, wt, "test -f "+rfOther+" || exit 0; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-15 with only "+rfTest+" changed,")
}

// R-16, AC-2(b), with red-team vector 4: could-not-run is wider than exit
// 127. Exit 126, and the shell killed by a signal, each fail (b) as could not
// run, naming the run's log by its path from the repository root.
func TestR16AC2Exit126AndAKilledShellFailBAsCouldNotRun(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"exit 126", "kill -KILL $$"} {
		t.Run("R-16 AC-2b "+command, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := rfWalked(t)
			rfSet(t, wt, command, "commands", "test_files")
			rfCorrect(t, wt)
			before := rfState(t, main, wt)
			said, fix := rfRefused(t, rfRefreeze(t, wt), "b")
			if !strings.Contains(said, "could not run") {
				t.Errorf("R-16 the refusal under (b) does not say the run could not run:\n%s", said)
			}
			if !strings.Contains(said+fix, ".sdlc/stories/US-001/refreeze-run.log") {
				t.Errorf("R-16 the refusal does not name the run's log by its path from the repository root:\n%s\n%s", said, fix)
			}
			if after := rfState(t, main, wt); after != before {
				t.Error("R-16 AC-3 the refused refreeze changed the story's state")
			}
		})
	}
}

// R-17, AC-2(c), with red-team vector 8: names are read by the anchored
// pattern, not found as a substring. A frozen function renamed, with its old
// name kept in a comment, is a frozen name gone.
func TestR17AC2CARenamedFunctionWhoseOldNameIsKeptInACommentIsRefused(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	writeFile(t, wt, rfTest, strings.Replace(rfCorrected, "func TestAC1RefusesAZeroTotal(",
		"// func TestAC1RefusesAZeroTotal(t *testing.T) was its name\nfunc TestAC1RefusesAZeroTotalSoon(", 1))
	rfApprove(t, wt)
	before := rfState(t, main, wt)
	said, _ := rfRefused(t, rfRefreeze(t, wt), "c")
	if !strings.Contains(said, "TestAC1RefusesAZeroTotal") {
		t.Errorf("R-17 the refusal under (c) does not name TestAC1RefusesAZeroTotal:\n%s", said)
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("R-17 AC-3 the refused refreeze changed the story's state")
	}
}

// R-20, AC-2, with architect F-12: the narrow-run helper the freeze and the
// refreeze share must not change what sdlc freeze accepts. A test file whose
// name holds a tab is frozen, through the narrow run, as on trunk. A guard: it
// passes today and has to after the helper moves.
func TestR20AC2SdlcFreezeStillFreezesATestFileWhoseNameHoldsATab(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow a tab in a file name")
	}
	const name = "internal/tab\there_test.go"
	root := rcAtTheFreeze(t, nil, map[string]string{"test_files": "exit 1"})
	writeFile(t, root, name, fcTest)
	if r := run(t, "freeze"); r.code != 0 {
		t.Fatalf("R-20 sdlc freeze refused a test file whose name holds a tab, exit %d:\n%s", r.code, r.stderr)
	}
	if lock := lockOnDisk(t, root); len(lock.Files[name]) != 64 {
		t.Errorf("R-20 the freeze does not hold %q: %v", name, lock.Files)
	}
}

// R-21, AC-5, with red-team F-15: each accepted correction keeps its own
// evidence. An accepted refreeze, then one refused under (b) after its run,
// leaves the first decision's refreeze-1.log holding the first run.
func TestR21AC5ARefusedRunLeavesTheAcceptedCorrectionsLogAsItWas(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfSet(t, wt, "echo FIRST-RUN-AT-THE-CUT; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-21 the first")
	first := wtRead(t, rnLog(main, 1))
	if !strings.Contains(first, "FIRST-RUN-AT-THE-CUT") {
		t.Fatalf("R-21 refreeze-1.log does not hold the first run's output:\n%s", first)
	}
	rfSet(t, wt, "echo SECOND-RUN-AT-THE-CUT; exit 0", "commands", "test_files")
	writeFile(t, wt, rfTest, rfCorrected+"\n// a second correction\n")
	rfApprove(t, wt)
	rfRefused(t, rfRefreeze(t, wt), "b")
	if got := wtRead(t, rnLog(main, 1)); got != first {
		t.Errorf("R-21 the refused run rewrote refreeze-1.log, the first decision's evidence:\n%s", got)
	}
	if wtExists(rnLog(main, 2)) {
		t.Error("R-21 a refused refreeze kept its log as a correction's evidence, refreeze-2.log")
	}
}

// R-22, AC-5, with architect F-16 and security-arbiter F-1: a project that
// commits its story directories does not commit a run's output. The story's
// .gitignore lists refreeze-run.log and a pattern for refreeze-<n>.log, as it
// lists freeze-run.log.
func TestR22AC5TheStoryGitignoreListsTheRefreezeLogs(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-22")
	lines := map[string]bool{}
	for line := range strings.Lines(wtRead(t, filepath.Join(rnStoryDir(main), ".gitignore"))) {
		lines[strings.TrimPrefix(strings.TrimSpace(line), "/")] = true
	}
	// Both names, or one pattern that covers both, will do (security-arbiter
	// F-1, test review F-4): a name is ignored where any line matches it.
	ignored := func(name string) bool {
		for line := range lines {
			if ok, _ := filepath.Match(line, name); ok {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"refreeze-run.log", "refreeze-1.log", "refreeze-12.log"} {
		if !ignored(name) {
			t.Errorf("R-22 the story's .gitignore leaves %s unignored: %v", name, lines)
		}
	}
}

// R-23, AC-5, with security-arbiter F-2: the log a decision names as its
// evidence can be rewritten by any agent with a file tool, so the refreeze
// event holds the log's SHA-256 and the decision's reason says it. Comparing a
// log rewritten afterwards with that hash is a person's check, which nothing
// in the plan makes sdlc repeat, so the row holds no rewrite (test review F-2).
func TestR23AC5TheRefreezeEventHoldsTheSHA256OfItsLog(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-23")
	sum := rfHash(wtRead(t, rnLog(main, 1)))
	var record struct {
		Events []json.RawMessage `json:"events"`
	}
	wtReadJSON(t, wtRecordPath(main, "US-001"), &record)
	held := false
	for _, raw := range record.Events {
		var e struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Type == "refreeze" {
			held = held || strings.Contains(string(raw), sum)
		}
	}
	if !held {
		t.Errorf("R-23 no refreeze event holds refreeze-1.log's SHA-256 %s", sum)
	}
	if !strings.Contains(rnDecision(t, main), sum) {
		t.Errorf("R-23 the decision's reason does not give refreeze-1.log's SHA-256 %s", sum)
	}
}

// R-24, AC-5, with security-arbiter F-3: a padded correction must not hide
// the file that matters. A correction of 40 files lists every changed and new
// path, with its old and new SHA-256, at the head of refreeze-1.log, before
// the run's output; and a reason of the full 1000 bytes leaves sdlc's own
// parts of the decision whole.
func TestR24AC5EveryChangedPathIsInTheLogAndAFullReasonKeepsSdlcsParts(t *testing.T) {
	t.Parallel()
	t.Run("R-24 AC-5 forty files at the head of the log", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		const begins = "THE-RUN-AT-THE-CUT-BEGINS"
		rfSet(t, wt, "echo "+begins+"; exit 1", "commands", "test_files")
		added := map[string]string{}
		for i := 1; i < 40; i++ {
			name := fmt.Sprintf("internal/many_%02d_test.go", i)
			body := fmt.Sprintf("package internal\n\nimport \"testing\"\n\n// AC-1\nfunc TestAC1Many%02d(t *testing.T) { t.Fatal(\"not yet\") }\n", i)
			writeFile(t, wt, name, body)
			added[name] = body
		}
		rfCorrect(t, wt)
		rnAccepted(t, wt, "R-24 a correction of forty files:")
		log := wtRead(t, rnLog(main, 1))
		head, _, found := strings.Cut(log, begins)
		if !found {
			t.Fatalf("R-24 refreeze-1.log does not hold the run's output:\n%s", log)
		}
		// A summary line may name a path too; what counts is a line of the
		// head with the path and each of its hashes (test review F-5).
		lineWith := func(path string, sums ...string) bool {
			for line := range strings.Lines(head) {
				if strings.Contains(line, path) && !slices.ContainsFunc(sums, func(sum string) bool { return !strings.Contains(line, sum) }) {
					return true
				}
			}
			return false
		}
		if !lineWith(rfTest, rfHash(rfFrozen), rfHash(rfCorrected)) {
			t.Errorf("R-24 the head of refreeze-1.log does not give %s with its old and new SHA-256:\n%s", rfTest, head)
		}
		for name, body := range added {
			if !lineWith(name, rfHash(body)) {
				t.Errorf("R-24 the head of refreeze-1.log does not give %s with its SHA-256", name)
			}
		}
		if decision := rnDecision(t, main); !strings.Contains(decision, "more") || !strings.Contains(decision, ".sdlc/stories/US-001/refreeze-1.log") {
			t.Errorf("R-24 the decision does not bound the files with \"and N more\" pointing at refreeze-1.log:\n%s", decision)
		}
	})
	t.Run("R-24 AC-5 a reason of the full 1000 bytes", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := rfWalked(t)
		rfRecorder(t, wt, "test_files")
		rfCorrect(t, wt)
		reason := strings.Repeat("padding-", model.MaxDecisionBytes/8)[:model.MaxDecisionBytes]
		if r := wtRun(t, wt, ldSession, "", "refreeze", "US-001", "--reason", reason); r.code != 0 {
			t.Fatalf("R-24 a reason of %d bytes was refused, exit %d:\n%s%s", len(reason), r.code, r.stdout, r.stderr)
		}
		decision := rnDecision(t, main)
		for _, want := range []string{"(a)", "(b)", "(c)", "(d)", "(e)", rfTest, ".sdlc/stories/US-001/refreeze-1.log"} {
			if !strings.Contains(decision, want) {
				t.Errorf("R-24 with a full reason the decision lost sdlc's own part %q:\n%s", want, decision)
			}
		}
	})
}

// R-25, AC-2(b), with red-team F-20 and security-arbiter F-5: a story id may
// hold a hyphen, so US-001's prefix also begins the trees of US-001-2. The
// sweep for US-001 takes only the digits os.MkdirTemp adds after its prefix,
// so US-001-2's tree is left alone. Not parallel: TMPDIR is the process's.
func TestR25AC2TheSweepOfAStoryLeavesTheTreeOfAStoryWhoseIdItBegins(t *testing.T) {
	main, wt, cut := rfWalked(t)
	rfRecorder(t, wt, "test_files")
	tmp := rnTmpdir(t)
	ours := filepath.Join(tmp, "sdlc-refreeze-US-001-1234567890")
	theirs := filepath.Join(tmp, "sdlc-refreeze-US-001-2-1234567890")
	for _, dir := range []string{ours, theirs} {
		swGit(t, main, "worktree", "add", "--detach", "--quiet", dir, cut)
	}
	rfCorrect(t, wt)
	rnAccepted(t, wt, "R-25")
	list := swGit(t, main, "worktree", "list", "--porcelain")
	if !wtExists(filepath.Join(theirs, "README.md")) || !strings.Contains(list, filepath.Base(theirs)) {
		t.Errorf("R-25 the sweep for US-001 removed US-001-2's scratch tree %s:\n%s", theirs, list)
	}
	if wtExists(ours) {
		t.Errorf("R-25 the sweep left US-001's own leftover %s", ours)
	}
}

// R-26, AC-3, with red-team F-19: the conditions are each asked, so a changed
// criterion, a renamed function and no approve are refused together, naming
// (a), (c) and (d), with no run.
func TestR26AC3ACriterionARenameAndNoApproveAreRefusedTogether(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rec := rfRecorder(t, wt, "test_files")
	writeFile(t, wt, rfTest, strings.Replace(rfCorrected, "TestAC1RefusesAZeroTotal(", "TestAC1Gone(", 1))
	for _, root := range []string{main, wt} {
		path := filepath.Join(root, "user_stories.json")
		wtWriteJSON(t, path, rnEditedBacklog(t, path, " Changed since the freeze."))
	}
	before := rfState(t, main, wt)
	rfRefused(t, rfRefreeze(t, wt), "a", "c", "d")
	if after := rfState(t, main, wt); after != before {
		t.Error("R-26 the refused refreeze changed the story's state")
	}
	if wtExists(filepath.Join(rec, "pwd")) {
		t.Error("R-26 the run at the cut was made though (a), (c) and (d) had failed")
	}
}

// R-27, AC-2(b), with red-team F-21: a narrow command that removes a copied
// test file and exits 1 has not judged the correction, so (b) fails as could
// not run; and it ran in the scratch tree, so the story's file is still there.
func TestR27AC2ACommandThatRemovesACopiedTestFileFailsBAsCouldNotRun(t *testing.T) {
	t.Parallel()
	main, wt, _ := rfWalked(t)
	rfSet(t, wt, "rm -f "+rfTest+"; exit 1", "commands", "test_files")
	rfCorrect(t, wt)
	before := rfState(t, main, wt)
	said, _ := rfRefused(t, rfRefreeze(t, wt), "b")
	if !strings.Contains(said, "could not run") {
		t.Errorf("R-27 the refusal under (b) does not say the run could not run:\n%s", said)
	}
	if got := wtRead(t, filepath.Join(wt, filepath.FromSlash(rfTest))); got != rfCorrected {
		t.Error("R-27 the command removed the story's own test file: it did not run in a scratch tree")
	}
	if after := rfState(t, main, wt); after != before {
		t.Error("R-27 AC-3 the refused refreeze changed the story's state")
	}
}
