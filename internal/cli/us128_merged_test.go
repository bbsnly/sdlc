package cli

// US-128 AC-1 to AC-3: a frozen test file that the story's Gate 3 changed and
// that trunk changed afterwards, in parts that do not overlap. Where the file
// on disk is byte for byte the conflict-free three-way merge of the frozen
// content and trunk's over the cut, with no merge driver or attribute applied,
// the gates the freeze guards and the stop accept it without SDLC-E0025 and
// without an unfreeze: tests.lock is not rewritten, the record's trunk_tests
// lists the file as merged, and an event says so (AC-1). A conflict, any byte
// of difference, a line of the freeze's lost, or anything else that only looks
// like that merge stays SDLC-E0025 (AC-2). The merge needs the frozen bytes
// after the story's commits are rebased, so the freeze keeps the git blob of
// each frozen file in tests.lock; a lock without them, or a blob that is not
// what the lock's hash says, is today's rule (AC-3).
//
// Everything here reads what a caller sees, through the commands, as
// landing_ontrunk_test.go does, and uses its helpers. The ones added here
// carry an mg prefix, for merged.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// The frozen test file of these repositories, internal/tax_test.go, as trunk
// has it when the story is cut; as the story's Gate 3 froze it, with a row of
// its own at the end; as another story changed it on trunk afterwards, with a
// header line at the top, far from the story's row; and the clean merge of the
// two, which is what git's rebase writes.
const (
	mgTest   = otTaxTest
	mgCut    = "package internal\n\n// one\n// two\n// three\n// four\n// five\n// six\n"
	mgRow    = "\n// the story's row, frozen at its Gate 3\n"
	mgFrozen = mgCut + mgRow
	mgHeader = "// trunk's header, from another story\n"
	mgTrunk  = mgHeader + mgCut
	mgMerged = mgHeader + mgFrozen

	// mgTrunkRow is trunk adding a row of its own where the story added its
	// own: the two sides overlap, and the merge conflicts.
	mgTrunkRow = mgCut + "\n// trunk's row, from another story\n"
	// mgBothRows is that conflict resolved by keeping both rows.
	mgBothRows = mgFrozen + "\n// trunk's row, from another story\n"
)

// mgWalked is US-001 in its worktree, in a repository whose trunk holds
// internal/tax_test.go as mgCut, with the story's Gate 3 having written it as
// mgFrozen before the tests were frozen. The story is taken to the
// implementation with its work written, and, where finished is set, through
// the retro, with the bookkeeper's commit on its branch. It returns the commit
// the branch was cut from.
//
// configure, where it is given, is the repository's configuration before the
// story starts, and is named in the template's key by what.
func mgWalked(t *testing.T, finished bool) (main, wt, cut string) {
	t.Helper()
	return mgWalkedWith(t, finished, "", nil)
}

func mgWalkedWith(t *testing.T, finished bool, what string, configure func(t *testing.T, root string)) (main, wt, cut string) {
	t.Helper()
	main, notes := walkedCopyNoted(t, fmt.Sprintf("US-128 a frozen test the story's Gate 3 changed, finished %v, %s", finished, what),
		func(t *testing.T, root string) map[string]string {
			t.Helper()
			ldRepositoryAt(t, root, func(root string) {
				writeFile(t, root, mgTest, mgCut)
				if configure != nil {
					configure(t, root)
				}
			})
			otIdentity(t, root)
			cut := ldTrunk(t, root)
			wt := swCheckStarted(t, root, "US-001", ldSession, swStarted(t, root, ldSession))
			swReach(t, wt, ldSession, model.GateTestsFrozen)
			writeFile(t, wt, mgTest, mgFrozen)
			swPass(t, wt, ldSession, model.GateTestsFrozen, model.GateImplementation)
			ldWork(t, wt)
			if finished {
				swPass(t, wt, ldSession, model.GateImplementation, "")
				ldBookkeeping(t, wt)
			}
			return map[string]string{"cut": cut}
		})
	wt = swWorktreeOf(main, "US-001")
	chdir(t, wt)
	setenv(t, store.SessionEnv, ldSession)
	return main, wt, notes["cut"]
}

// mgTrunkChanges is another story landing its change to the frozen file on
// trunk, and the trunk commit it makes.
func mgTrunkChanges(t *testing.T, main, body string) string {
	t.Helper()
	return swCommitFile(t, main, mgTest, body, "another story changes "+mgTest)
}

// mgOnDisk is the frozen file as the worktree has it.
func mgOnDisk(t *testing.T, wt string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(wt, filepath.FromSlash(mgTest)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// mgRebasedClean is a person's rebase of the story's branch onto trunk, which
// git finishes on its own and which leaves the frozen file as the clean merge.
func mgRebasedClean(t *testing.T, wt string) {
	t.Helper()
	ldRebase(t, wt)
	if got := mgOnDisk(t, wt); got != mgMerged {
		t.Fatalf("precondition: the rebase left %s as\n%q\nwant the clean merge\n%q", mgTest, got, mgMerged)
	}
}

// mgLockBytes is tests.lock as the worktree holds it, byte for byte.
func mgLockBytes(t *testing.T, wt string) string {
	t.Helper()
	return wtRead(t, filepath.Join(wt, ".sdlc", "state", "tests.lock"))
}

// mgTaken is the record's trunk_tests with the list AC-1 adds.
type mgTaken struct {
	Commit string   `json:"commit"`
	Files  []string `json:"files"`
	Gone   []string `json:"gone"`
	Merged []string `json:"merged"`
}

// mgTrunkTests is US-001's record's trunk_tests, and whether it has one.
func mgTrunkTests(t *testing.T, main string) (mgTaken, bool) {
	t.Helper()
	var record struct {
		TrunkTests *mgTaken `json:"trunk_tests"`
	}
	wtReadJSON(t, wtRecordPath(main, "US-001"), &record)
	if record.TrunkTests == nil {
		return mgTaken{}, false
	}
	return *record.TrunkTests, true
}

// mgRecordMerged holds the record to AC-1: its trunk_tests names on as the
// trunk commit the file was merged with, lists the frozen file as merged and
// not as trunk's own, and an event after the first since names it.
func mgRecordMerged(t *testing.T, main, on string, since int) {
	t.Helper()
	got, ok := mgTrunkTests(t, main)
	if !ok {
		t.Fatal("the record has no trunk_tests: it does not say the frozen file was taken as the clean merge")
	}
	if !slices.Equal(got.Merged, []string{mgTest}) {
		t.Errorf("the record's trunk_tests lists %q as merged, want [%s]", got.Merged, mgTest)
	}
	if slices.Contains(got.Files, mgTest) || slices.Contains(got.Gone, mgTest) {
		t.Errorf("the record's trunk_tests takes %s for trunk's own (%+v): it is the merge of the freeze and trunk's", mgTest, got)
	}
	if on != "" && got.Commit != on {
		t.Errorf("the record's trunk_tests names commit %q, want %s, the trunk commit the file was merged with", got.Commit, on)
	}
	if !mgEventNames(t, main, since, mgTest) {
		t.Errorf("no event after the first %d names %s: the acceptance is not on the record", since, mgTest)
	}
}

// mgEvents is how many events US-001's record holds.
func mgEvents(t *testing.T, main string) int {
	t.Helper()
	return len(swRecord(t, main, "US-001").Events)
}

// mgEventNames reports whether an event after the first since names path.
func mgEventNames(t *testing.T, main string, since int, path string) bool {
	t.Helper()
	events := swRecord(t, main, "US-001").Events
	for _, e := range events[min(since, len(events)):] {
		if wtNames(e.Message, path) {
			return true
		}
	}
	return false
}

// mgNothingMerged holds a refusal to taking nothing as merged.
func mgNothingMerged(t *testing.T, main string) {
	t.Helper()
	if got, ok := mgTrunkTests(t, main); ok && len(got.Merged) > 0 {
		t.Errorf("the record's trunk_tests lists %q as merged, and the freeze was refused", got.Merged)
	}
}

// mgIntact holds status to saying the freeze is intact.
func mgIntact(t *testing.T, wt string) {
	t.Helper()
	status := decode[statusPayload](t, wtMust(t, wt, ldSession, "", "status", "--json"))
	if status.Freeze == nil || !status.Freeze.Intact {
		t.Errorf("status reports the freeze as not intact where the frozen file is the clean merge: %+v", status.Freeze)
	}
}

// mgRefusedAtTheStop holds the stop to SDLC-E0025 naming the frozen file,
// with nothing landed and nothing taken as merged.
func mgRefusedAtTheStop(t *testing.T, main, wt string) {
	t.Helper()
	trunk := ldTrunk(t, main)
	out := swRefused(t, ldFrozenMoved, wt, ldSession, "stop")
	if !wtNames(out, mgTest) {
		t.Errorf("the refusal does not name %s:\n%s", mgTest, out)
	}
	hcNotLanded(t, main, wt, trunk, "past a broken freeze")
	mgNothingMerged(t, main)
}

// ---------------------------------------------------------------- AC-1

// AC-1: the story's Gate 3 changed trunk's test file and froze it; another
// story then changed the same file on trunk, far from the story's row. The
// stop puts the story onto that trunk by its own replay, or after a person's
// rebase, and git merges the file cleanly. The stop lands the story with no
// SDLC-E0025 and no unfreeze: trunk ends holding the merge, every gate is the
// pass it was, and the record lists the file as merged, with an event.
func TestAC1AFrozenTestBothSidesChangedThatMergesCleanlyLandsWithNoUnfreeze(t *testing.T) {
	t.Parallel()
	for _, byHand := range []bool{false, true} {
		name := map[bool]string{false: "AC-1 the stop alone, by its own replay", true: "AC-1 after a rebase by hand"}[byHand]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := mgWalked(t, true)
			moved := mgTrunkChanges(t, main, mgTrunk)
			if byHand {
				mgRebasedClean(t, wt)
				mgIntact(t, wt)
			}
			since := mgEvents(t, main)

			landed := otLands(t, main, wt, moved)
			if got, _ := otAt(t, main, landed.tip, mgTest); got != mgMerged {
				t.Errorf("trunk's %s after the landing is\n%q\nwant the clean merge\n%q", mgTest, got, mgMerged)
			}
			otNothingReopened(t, main)
			mgRecordMerged(t, main, moved, since)
		})
	}
}

// AC-1 at the gates the freeze guards: the story rebased by hand before its
// commit gate, with the frozen file the clean merge, passes the commit gate
// with no SDLC-E0025. tests.lock is the very file it was, byte for byte, and
// the record lists the file as merged with the trunk commit it was merged
// with.
func TestAC1TheCommitGateTakesTheCleanMergeOfAFrozenTestAndLeavesTheLockAsItWas(t *testing.T) {
	t.Parallel()
	main, wt, _ := mgWalked(t, false)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	moved := mgTrunkChanges(t, main, mgTrunk)
	mgRebasedClean(t, wt)
	// The reviews of the work are recorded again here, as today's rule asks
	// after a rebase, so that the freeze is all that stands in the gate's way.
	ldReviewAgain(t, wt)
	lock := mgLockBytes(t, wt)
	since := mgEvents(t, main)

	mgIntact(t, wt)
	r := wtRun(t, wt, ldSession, "", "gate", "commit", "pass", "--note", "committed after a rebase that merged a frozen test")
	said := r.stdout + r.stderr
	if r.code != 0 || strings.Contains(said, ldFrozenMoved) {
		t.Fatalf("the commit gate exited %d where the frozen file is the clean merge of the freeze and trunk's:\n%s", r.code, said)
	}
	if !wtNames(said, mgTest) {
		t.Errorf("the commit gate does not say it took %s as the clean merge:\n%s", mgTest, said)
	}
	if got := mgLockBytes(t, wt); got != lock {
		t.Errorf("tests.lock was rewritten:\nbefore %s\nafter  %s", lock, got)
	}
	mgRecordMerged(t, main, moved, since)
	swPass(t, wt, ldSession, model.GateRetro, "")
	otLands(t, main, wt, ldTrunk(t, main))
}

// AC-1 at the implementation gate, which judges the freeze again after its
// commands run: a story with no commits of its own, whose worktree a person
// brings forward to the trunk commit that changed the frozen file, holds the
// clean merge there. The gate passes with no SDLC-E0025 before or after its
// commands, and the lock is as it was.
func TestAC1TheImplementationGateTakesTheCleanMergeBeforeAndAfterItsCommands(t *testing.T) {
	t.Parallel()
	main, wt, _ := mgWalked(t, false)
	moved := mgTrunkChanges(t, main, mgTrunk)
	// The worktree's own copy is put back as cut, so that git takes trunk's
	// commit in, and the clean merge is then written where git would have
	// written it.
	writeFile(t, wt, mgTest, mgCut)
	swGit(t, wt, "merge", "--quiet", "--ff-only", "main")
	if got := swRev(t, wt, "HEAD"); got != moved {
		t.Fatalf("precondition: the worktree is at %s, want trunk's %s", got, moved)
	}
	writeFile(t, wt, mgTest, mgMerged)
	lock := mgLockBytes(t, wt)
	since := mgEvents(t, main)

	r := wtRun(t, wt, ldSession, "", "gate", "implementation", "pass", "--note", "on a trunk that merged a frozen test")
	said := r.stdout + r.stderr
	if r.code != 0 || strings.Contains(said, ldFrozenMoved) {
		t.Fatalf("gate implementation pass exited %d where the frozen file is the clean merge:\n%s", r.code, said)
	}
	if got := swRecord(t, main, "US-001").Gates[model.GateImplementation].Status; got != model.GatePass {
		t.Errorf("the implementation gate is %q, want pass", got)
	}
	if got := mgLockBytes(t, wt); got != lock {
		t.Errorf("tests.lock was rewritten:\nbefore %s\nafter  %s", lock, got)
	}
	mgRecordMerged(t, main, moved, since)
}

// AC-1 at `sdlc freeze` adding a test file, where the project lets the freeze
// grow: a frozen file that is the clean merge is not a broken freeze there
// either, and the new file is added to the freeze.
func TestAC1AFreezeThatAddsATestFileTakesTheCleanMergeOfAFrozenOne(t *testing.T) {
	t.Parallel()
	main, wt, _ := mgWalkedWith(t, false, "the freeze may grow", func(t *testing.T, root string) {
		t.Helper()
		setConfigOnDisk(t, root, "freeze", map[string]any{"allow_new_test_files": true})
	})
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	mgTrunkChanges(t, main, mgTrunk)
	mgRebasedClean(t, wt)
	writeFile(t, wt, otLaterTest, "package internal\n\n// AC-1, written after the freeze\n")
	approveWaited(t, model.GateTestsFrozen)

	r := wtRun(t, wt, ldSession, "", "freeze")
	said := r.stdout + r.stderr
	if r.code != 0 || strings.Contains(said, ldFrozenMoved) {
		t.Fatalf("sdlc freeze exited %d where the only frozen file that changed is the clean merge:\n%s", r.code, said)
	}
	if _, held := lockOnDisk(t, wt).Files[otLaterTest]; !held {
		t.Errorf("the freeze does not hold %s after sdlc freeze added it", otLaterTest)
	}
	if got, want := lockOnDisk(t, wt).Files[mgTest], mgSum(mgFrozen); got != want {
		t.Errorf("the freeze holds %s as %s, want the frozen content's %s: adding a file is not a freeze of the merge", mgTest, got, want)
	}
}

// ---------------------------------------------------------------- AC-2

// AC-2: what only comes near the clean merge stays the refusal it is today.
// A conflict resolved by hand; the merge with a byte more; the freeze's row
// taken out; the merge as a checkout that converts line endings writes it; a
// clean merge only an attribute made; the merge with another mode, or behind a
// link. Each is SDLC-E0025 by name at the stop, and nothing lands.
func TestAC2AFrozenTestThatIsNotTheCleanMergeStaysABrokenFreeze(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// trunk is what trunk makes of the frozen file.
		trunk string
		// before is done before the person's rebase, and rebase is the rebase.
		before func(t *testing.T, main, wt string)
		rebase func(t *testing.T, wt string)
		// after is what the session makes of the file once it is rebased.
		after func(t *testing.T, wt string)
		skip  string
	}{
		{name: "AC-2 a conflict resolved by keeping both rows", trunk: mgTrunkRow,
			rebase: func(t *testing.T, wt string) {
				t.Helper()
				if out, ok := swGitTry(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "rebase", "--quiet", "main"); ok {
					t.Fatalf("precondition: the rebase went through, and the case is a conflict:\n%s", out)
				}
				writeFile(t, wt, mgTest, mgBothRows)
				swGit(t, wt, "add", "--", mgTest)
				swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "-c", "core.editor=true", "rebase", "--continue")
			}},
		{name: "AC-2 the clean merge with one byte more", trunk: mgTrunk, rebase: mgRebasedClean,
			after: func(t *testing.T, wt string) {
				t.Helper()
				swCommitFile(t, wt, mgTest, mgMerged+" ", "a byte after the merge")
			}},
		{name: "AC-2 the freeze's own row taken out of the merge", trunk: mgTrunk, rebase: mgRebasedClean,
			after: func(t *testing.T, wt string) {
				t.Helper()
				swCommitFile(t, wt, mgTest, mgTrunk, "the frozen row dropped")
			}},
		{name: "AC-2 the clean merge as a checkout that converts line endings writes it", trunk: mgTrunk,
			before: func(t *testing.T, main, _ string) {
				t.Helper()
				swGit(t, main, "config", "core.autocrlf", "true")
			},
			rebase: func(t *testing.T, wt string) {
				t.Helper()
				ldRebase(t, wt)
				if got := mgOnDisk(t, wt); got != strings.ReplaceAll(mgMerged, "\n", "\r\n") {
					t.Fatalf("precondition: the checkout did not convert the merge's line endings:\n%q", got)
				}
			}},
		{name: "AC-2 a clean merge that only a union attribute made", trunk: mgTrunkRow,
			before: func(t *testing.T, main, _ string) {
				t.Helper()
				info := swGit(t, main, "rev-parse", "--git-path", "info")
				if !filepath.IsAbs(info) {
					info = filepath.Join(main, info)
				}
				if err := os.MkdirAll(info, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(info, "attributes"), []byte("*_test.go merge=union\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			rebase: func(t *testing.T, wt string) {
				t.Helper()
				ldRebase(t, wt)
				if got := mgOnDisk(t, wt); !strings.Contains(got, mgRow) || !strings.Contains(got, "trunk's row") {
					t.Fatalf("precondition: the union merge did not keep both rows:\n%q", got)
				}
			}},
		{name: "AC-2 the clean merge made executable where git is told not to look", trunk: mgTrunk, rebase: mgRebasedClean,
			skip: map[bool]string{true: "Windows keeps no executable bit on disk"}[runtime.GOOS == goosWindows],
			after: func(t *testing.T, wt string) {
				t.Helper()
				swGit(t, wt, "config", "core.fileMode", "false")
				if err := os.Chmod(filepath.Join(wt, filepath.FromSlash(mgTest)), 0o755); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "AC-2 a link to a file holding the clean merge", trunk: mgTrunk, rebase: mgRebasedClean,
			after: func(t *testing.T, wt string) {
				t.Helper()
				swGit(t, wt, "update-index", "--assume-unchanged", "--", mgTest)
				otSymlink(t, wt, mgTest, mgMerged)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skip != "" {
				t.Skip(tc.skip)
			}
			t.Parallel()
			main, wt, _ := mgWalked(t, true)
			if tc.before != nil {
				tc.before(t, main, wt)
			}
			mgTrunkChanges(t, main, tc.trunk)
			tc.rebase(t, wt)
			if tc.after != nil {
				tc.after(t, wt)
			}
			otBrokenFreeze(t, wt)
			mgRefusedAtTheStop(t, main, wt)
		})
	}
}

// AC-2 at a gate: the clean merge with a line of the session's own added is
// refused at the commit gate by name, and the gate is not recorded.
func TestAC2TheCommitGateRefusesAFrozenTestThatIsTheMergeAndMore(t *testing.T) {
	t.Parallel()
	main, wt, _ := mgWalked(t, false)
	swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
	commitEverything(t, wt)
	mgTrunkChanges(t, main, mgTrunk)
	mgRebasedClean(t, wt)
	swCommitFile(t, wt, mgTest, mgMerged+"\n// and a row nobody froze\n", "a row after the merge")
	ldReviewAgain(t, wt)

	r := wtRun(t, wt, ldSession, "", "gate", "commit", "pass", "--note", "with a frozen test changed after the merge")
	said := r.stdout + r.stderr
	if r.code == 0 || !strings.Contains(said, ldFrozenMoved) || !wtNames(said, mgTest) {
		t.Fatalf("gate commit pass exited %d, want SDLC-E0025 naming %s:\n%s", r.code, mgTest, said)
	}
	if got := swRecord(t, main, "US-001").Gates[model.GateCommit].Status; got == model.GatePass {
		t.Error("the commit gate is recorded as passed")
	}
	mgNothingMerged(t, main)
}

// ---------------------------------------------------------------- AC-3

// mgSum is the SHA-256 the freeze keeps for body.
func mgSum(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// mgObjectID is a git object name in full, of either hash git uses.
var mgObjectID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// mgLockJSON is tests.lock as the worktree holds it, field by field.
func mgLockJSON(t *testing.T, wt string) map[string]json.RawMessage {
	t.Helper()
	var lock map[string]json.RawMessage
	wtReadJSON(t, filepath.Join(wt, ".sdlc", "state", "tests.lock"), &lock)
	return lock
}

// mgBlobField is the field of tests.lock that names a git object for every
// file the freeze holds, the way AC-3 asks, and its name. The criterion does
// not name the field; the plan's is "blobs". A lock with none gives "".
func mgBlobField(t *testing.T, lock map[string]json.RawMessage) (string, map[string]string) {
	t.Helper()
	var files map[string]string
	if err := json.Unmarshal(lock["files"], &files); err != nil || len(files) == 0 {
		t.Fatalf("tests.lock has no files that read: %v", err)
	}
	for name, raw := range lock {
		var ids map[string]string
		if name == "files" || json.Unmarshal(raw, &ids) != nil || len(ids) != len(files) {
			continue
		}
		every := true
		for path := range files {
			every = every && mgObjectID.MatchString(ids[path])
		}
		if every {
			return name, ids
		}
	}
	return "", nil
}

// mgWriteLock writes tests.lock with the fields given and no others.
func mgWriteLock(t *testing.T, wt string, lock map[string]json.RawMessage) {
	t.Helper()
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".sdlc", "state", "tests.lock"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// AC-3: sdlc freeze records, for each file it freezes, the git blob of the
// content it froze. The object is in the repository, it is a blob, and its
// bytes are the file as frozen: they hash to what the lock keeps for the path.
func TestAC3TheFreezeRecordsTheGitBlobOfEachFrozenFile(t *testing.T) {
	t.Parallel()
	_, wt, _ := mgWalked(t, false)
	lock := mgLockJSON(t, wt)
	field, ids := mgBlobField(t, lock)
	if field == "" {
		t.Fatalf("tests.lock names no git blob for its frozen files:\n%s", mgLockBytes(t, wt))
	}
	var files map[string]string
	if err := json.Unmarshal(lock["files"], &files); err != nil {
		t.Fatal(err)
	}
	for path, sum := range files {
		id := ids[path]
		if kind := swGit(t, wt, "cat-file", "-t", id); kind != "blob" {
			t.Errorf("tests.lock's %s names %s for %s, which is a %s and not a blob", field, id, path, kind)
			continue
		}
		bytes := swGitRaw(t, wt, "cat-file", "blob", id)
		if got := mgSum(bytes); got != sum {
			t.Errorf("the blob tests.lock names for %s hashes to %s, and the lock keeps %s for it", path, got, sum)
		}
	}
	if got := swGitRaw(t, wt, "cat-file", "blob", ids[mgTest]); got != mgFrozen {
		t.Errorf("the blob tests.lock names for %s is\n%q\nwant the content the story's Gate 3 froze\n%q", mgTest, got, mgFrozen)
	}
}

// AC-3: a lock written before this story has no blob ids. The merge cannot be
// rebuilt from it, and the clean merge of a frozen test is refused as it is
// today, with SDLC-E0025, whether the stop rebases or a person did.
func TestAC3ALockWithNoBlobIdsFallsBackToTodaysRule(t *testing.T) {
	t.Parallel()
	for _, byHand := range []bool{false, true} {
		name := map[bool]string{false: "AC-3 the stop alone", true: "AC-3 after a rebase by hand"}[byHand]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := mgWalked(t, true)
			lock := mgLockJSON(t, wt)
			old := map[string]json.RawMessage{}
			for _, key := range []string{"schema", "story", "at", "files"} {
				old[key] = lock[key]
			}
			mgWriteLock(t, wt, old)
			mgTrunkChanges(t, main, mgTrunk)
			if byHand {
				mgRebasedClean(t, wt)
			}
			out := swRefused(t, ldAny, wt, ldSession, "stop")
			if !strings.Contains(out, ldFrozenMoved) || !wtNames(out, mgTest) {
				t.Errorf("the stop is not refused with %s naming %s:\n%s", ldFrozenMoved, mgTest, out)
			}
			mgNothingMerged(t, main)
		})
	}
}

// AC-3 (THREATS T-2): a blob id is used only where its bytes hash to what the
// lock keeps for the path. The session changes the frozen row and commits it,
// and the lock is made to name the blob of that change: the file after the
// rebase is then the clean merge of that blob and trunk's, and it is still
// refused with SDLC-E0025.
func TestAC3ABlobIdWhoseBytesAreNotTheFrozenOnesIsNotUsed(t *testing.T) {
	t.Parallel()
	main, wt, _ := mgWalked(t, true)
	edited := mgCut + "\n// the story's row, changed after the freeze\n"
	swCommitFile(t, wt, mgTest, edited, "the frozen row changed")
	lock := mgLockJSON(t, wt)
	field, ids := mgBlobField(t, lock)
	if field == "" {
		// Today's freeze names no blob: the case is still a refusal.
		field, ids = "blobs", map[string]string{}
		var files map[string]string
		if err := json.Unmarshal(lock["files"], &files); err != nil {
			t.Fatal(err)
		}
		for path := range files {
			ids[path] = strings.Repeat("0", 40)
		}
	}
	ids[mgTest] = swGit(t, wt, "rev-parse", "HEAD:"+mgTest)
	raw, err := json.Marshal(ids)
	if err != nil {
		t.Fatal(err)
	}
	lock[field] = raw
	mgWriteLock(t, wt, lock)
	mgTrunkChanges(t, main, mgTrunk)
	ldRebase(t, wt)
	if got := mgOnDisk(t, wt); got != mgHeader+edited {
		t.Fatalf("precondition: the rebase left %s as %q, want the clean merge of the changed row and trunk's", mgTest, got)
	}
	mgRefusedAtTheStop(t, main, wt)
}

// AC-2 against THREATS T-1 (test review F-1): the merge's trunk side is
// trunk's own, never a commit of the story's. The story puts trunk's header
// above its frozen row after the freeze, the part a merge would take cleanly,
// and commits it, the hook watching; a person then moves trunk onto that
// commit. Merged with that "trunk", the frozen content is the edited file, so
// an implementation that reads trunk's tip without the forks list takes it.
// It is SDLC-E0025 at the commit gate and at the stop, and nothing is listed
// as merged.
func TestAC2AFrozenTestTheStoryChangedOnACommitTrunkWasMovedOntoIsNotTheMerge(t *testing.T) {
	t.Parallel()
	edited := func(t *testing.T, main, wt string) {
		t.Helper()
		writeFile(t, wt, mgTest, mgMerged)
		watched(t, wt, swRev(t, wt, "HEAD"))
		tsMoveTrunk(t, main, tsCommit(t, wt, "the story's work, and its frozen test edited"))
	}
	t.Run("AC-2 at the commit gate", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := mgWalked(t, false)
		swPass(t, wt, ldSession, model.GateImplementation, model.GateCommit)
		edited(t, main, wt)
		out := swRefused(t, ldFrozenMoved, wt, ldSession, "gate", "commit", "pass", "--note", "on a trunk moved onto the story's commit")
		if !wtNames(out, mgTest) {
			t.Errorf("the refusal does not name %s:\n%s", mgTest, out)
		}
		mgNothingMerged(t, main)
	})
	t.Run("AC-2 at the stop", func(t *testing.T) {
		t.Parallel()
		main, wt, _ := mgWalked(t, true)
		edited(t, main, wt)
		mgRefusedAtTheStop(t, main, wt)
	})
}

// mgWhyLine is the why line of a rendered refusal.
func mgWhyLine(out string) string {
	for line := range strings.Lines(out) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "why"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// mgOldLock rewrites tests.lock as a freeze from before blob ids wrote it.
func mgOldLock(t *testing.T, _, wt string) {
	t.Helper()
	lock := mgLockJSON(t, wt)
	old := map[string]json.RawMessage{}
	for _, key := range []string{"schema", "story", "at", "files"} {
		old[key] = lock[key]
	}
	mgWriteLock(t, wt, old)
}

// mgResolvedByHand is a person's rebase that stops on a conflict in the
// frozen file, which they resolve by keeping both rows.
func mgResolvedByHand(t *testing.T, wt string) {
	t.Helper()
	if out, ok := swGitTry(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "rebase", "--quiet", "main"); ok {
		t.Fatalf("precondition: the rebase went through, and the case is a conflict:\n%s", out)
	}
	writeFile(t, wt, mgTest, mgBothRows)
	swGit(t, wt, "add", "--", mgTest)
	swGit(t, wt, "-c", "user.email=t@example.com", "-c", "user.name=Test", "-c", "core.editor=true", "rebase", "--continue")
}

// mgConverting has the repository's checkouts convert line endings.
func mgConverting(t *testing.T, main, _ string) {
	t.Helper()
	swGit(t, main, "config", "core.autocrlf", "true")
}

// mgRebasedConverted is a person's rebase in a checkout that converts line
// endings, which writes the clean merge with CRLF line endings.
func mgRebasedConverted(t *testing.T, wt string) {
	t.Helper()
	ldRebase(t, wt)
	if got := mgOnDisk(t, wt); got != strings.ReplaceAll(mgMerged, "\n", "\r\n") {
		t.Fatalf("precondition: the checkout did not convert the merge's line endings:\n%q", got)
	}
}

// AC-2 and AC-3, from the design review (human-advocate F-2, red-team F-7): a
// frozen test that is not taken as the clean merge is refused with
// SDLC-E0025, and the refusal's why line names the file and the first check
// it failed. A person can then tell a lock from before blob ids, a conflict
// resolved by hand and a checkout that converts line endings apart, and knows
// whether to freeze again or to unfreeze.
func TestAC2TheWhyLineOfABrokenFreezeNamesEachFileAndItsCause(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, trunk string
		before      func(t *testing.T, main, wt string)
		rebase      func(t *testing.T, wt string)
		// cause is what the why line says of the file, in any case.
		cause string
	}{
		{"AC-3 a lock written before blob ids were kept", mgTrunk, mgOldLock, mgRebasedClean, "no blob"},
		{"AC-2 a conflict resolved by hand", mgTrunkRow, nil, mgResolvedByHand, "conflict"},
		{"AC-2 a checkout that converts line endings", mgTrunk, mgConverting, mgRebasedConverted, "line ending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := mgWalked(t, true)
			if tc.before != nil {
				tc.before(t, main, wt)
			}
			mgTrunkChanges(t, main, tc.trunk)
			tc.rebase(t, wt)
			out := swRefused(t, ldFrozenMoved, wt, ldSession, "stop")
			why := mgWhyLine(out)
			if !wtNames(why, mgTest) || !strings.Contains(strings.ToLower(why), tc.cause) {
				t.Errorf("the why line does not name %s and say %q of it:\n%s", mgTest, tc.cause, out)
			}
			mgNothingMerged(t, main)
		})
	}
}

// AC-3, from the design review (security F-4): a blob id is used only where it
// is a full lowercase object id. One that is not falls back to today's rule,
// SDLC-E0025 with nothing merged and nothing landed, even where git would read
// it as the frozen copy, and git never reads one as an option: an id that
// starts with a dash and names a file to write leaves no file.
func TestAC3ABlobIdThatIsNotAFullObjectIdIsNeverGivenToGit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		id   func(frozen, written string) string
	}{
		{"AC-3 an id that starts with a dash", func(_, written string) string { return "--output=" + written }},
		{"AC-3 the frozen blob's id cut short", func(frozen, _ string) string { return frozen[:12] }},
		{"AC-3 the frozen blob's id in capitals", func(frozen, _ string) string { return strings.ToUpper(frozen) }},
		{"AC-3 a revision that names the frozen blob", func(frozen, _ string) string { return frozen + "^{blob}" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt, _ := mgWalked(t, true)
			frozen := swGit(t, wt, "rev-parse", "HEAD:"+mgTest)
			if got := swGitRaw(t, wt, "cat-file", "blob", frozen); got != mgFrozen {
				t.Fatalf("precondition: HEAD's %s is not the frozen copy:\n%q", mgTest, got)
			}
			written := filepath.Join(t.TempDir(), "written")
			lock := mgLockJSON(t, wt)
			var files map[string]string
			if err := json.Unmarshal(lock["files"], &files); err != nil {
				t.Fatal(err)
			}
			ids := map[string]string{}
			for path := range files {
				ids[path] = swGit(t, wt, "rev-parse", "HEAD:"+path)
			}
			ids[mgTest] = tc.id(frozen, written)
			raw, err := json.Marshal(ids)
			if err != nil {
				t.Fatal(err)
			}
			lock["blobs"] = raw
			mgWriteLock(t, wt, lock)
			mgTrunkChanges(t, main, mgTrunk)
			mgRebasedClean(t, wt)
			mgRefusedAtTheStop(t, main, wt)
			if wtExists(written) {
				t.Errorf("git read the blob id %q as an option and wrote %s", ids[mgTest], written)
			}
		})
	}
}
