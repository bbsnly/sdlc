package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
	"github.com/bbsnly/sdlc/internal/testset"
)

type freezePayload struct {
	OK    bool     `json:"ok"`
	Story string   `json:"story"`
	Files []string `json:"files"`
	Count int      `json:"count"`
	Added []string `json:"added,omitempty"`
	// Run is the narrow run of the new tests a first freeze made.
	Run *model.FreezeRun `json:"run,omitempty"`
	// Passed is the files that run passed over, where the freeze was taken
	// after a person's late unfreeze (US-178 AC-2).
	Passed []string `json:"passed,omitempty"`
}

type unfreezePayload struct {
	OK       bool     `json:"ok"`
	Story    string   `json:"story"`
	Reason   string   `json:"reason"`
	Count    int      `json:"count"`
	Reopened []string `json:"reopened,omitempty"`
}

func newFreezeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "freeze",
		Short: "Lock the acceptance tests by content",
		Long: "freeze records what every test file contains, so that a later change to any\n" +
			"of them is visible rather than arguable.\n\n" +
			"This is the hinge the loop turns on. An agent that can edit its own\n" +
			"acceptance tests will eventually edit them -- not out of malice, just by\n" +
			"taking the shortest path to green -- and every gate after that is theatre.\n\n" +
			"Which files count as tests comes from paths.tests in .sdlc/config.json.\n\n" +
			"Where commands.freeze_check is set there, freeze runs it first over the new and\n" +
			"changed test files and takes the freeze only if it passes.\n\n" +
			"Where the test reviewer is staffed, freeze waits for its review of the test\n" +
			"files as they are: its approve, or, where its can_block is false, any review.",
		Example: "  sdlc freeze\n  sdlc freeze --json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runFreeze(cmd) },
	}
}

// heldLock is the project's lock as one freeze holds it. The check runs with the
// lock let go and takes it back afterwards, so the guard the deferred call gives
// up has to be the one held then, not the one the command opened with.
type heldLock struct{ release func() }

// letGo gives the lock up, and puts in its place something that gives up
// nothing, so that a second call is harmless.
func (l *heldLock) letGo() {
	l.release()
	l.release = noUnlock
}

// freezer is one run of `sdlc freeze`. A check configured for the project runs
// in the middle of it, with the lock let go, and the freeze is then taken again
// from the top: passed says so, and id and extending say what the first pass
// was doing, which is the one thing the second cannot find out for itself.
type freezer struct {
	cmd       *cobra.Command
	s         *store.Store
	p         *config.Project
	lock      heldLock
	check     string
	passed    bool
	id        string
	extending bool
	// narrow is the command a first freeze runs over its new and changed
	// tests, and narrowKey its key; ran is that run, once it has failed as new
	// tests do, and files the test files the first pass judged, which a
	// second pass after the narrow run alone hashes again instead of asking
	// git for the list.
	narrow, narrowKey string
	ran               *model.FreezeRun
	ranLog            string
	// passing is the narrow run where it passed, and passedOver the files it
	// was handed: frozen only after a person's late unfreeze (US-178).
	passing    *ranCommand
	passedOver []string
	judged     map[string]string
	fellBack   bool
	files      []string
	// newer is the first pass's new and changed test files, and newerKnown
	// whether git could say which they are: the record counts its frozen test
	// rows from them rather than asking git a second time.
	newer      []string
	newerKnown bool
	// keys is the commands the first pass ran, as a refusal names them.
	keys string
}

func runFreeze(cmd *cobra.Command) error {
	s, p, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	f := &freezer{
		cmd: cmd, s: s, p: p, lock: heldLock{release: unlock},
		check: strings.TrimSpace(p.Config.Commands["freeze_check"]),
	}
	f.narrowKey, f.narrow = narrowCommand(p.Config)
	defer f.lock.letGo()
	return f.take()
}

// take is the freeze itself: everything it asks, it asks of the project as it
// stands now.
func (f *freezer) take() error {
	id, err := f.ground()
	if err != nil {
		return err
	}
	lock, err := f.freezeOnDisk(id)
	if err != nil {
		return err
	}
	if err := f.refuseAHollowRun(id); err != nil {
		return err
	}
	if lock != nil {
		return f.refuseOrExtend(id, lock)
	}
	files, hashes, err := f.testsToHold(id)
	if err != nil {
		return err
	}
	if f.vetting() || f.narrowing() {
		f.files = files
		return f.vet(id, false, hashes)
	}
	if err := f.saveFirstLock(id, hashes); err != nil {
		return err
	}
	return f.sayFrozen(id, files, nil)
}

// saveFirstLock saves a first freeze of hashes with the snapshot of the
// story's criteria, which a correction is held to (US-132 AC-2(a)). Only a
// first freeze takes it: one added to keeps the snapshot it was taken with,
// and a correction never takes it again, so a criterion moved since the freeze
// stays a person's to settle.
func (f *freezer) saveFirstLock(id string, hashes map[string]string) error {
	story, _, err := f.s.Story(id)
	if err == nil {
		lock := model.NewLock(id, hashes, f.s.Now())
		lock.Criteria = story.CriteriaDigest()
		err = f.saveLock(lock)
	}
	return err
}

// saveLock saves the freeze with the git blob of each frozen file it names
// none for yet (US-128 AC-3): the frozen copy, kept as an object whatever a
// rebase does to the story's commits, from which a frozen test both sides
// changed is merged again with trunk's. Written from the disk's bytes as the
// lock hashes them, and used only where its bytes hash to the lock's SHA-256
// (THREATS T-2), so a blob of bytes that changed in between is never taken.
// A blob already named is kept: a frozen file's bytes may since be trunk's.
func (f *freezer) saveLock(lock *model.Lock) error {
	var missing []string
	for _, p := range slices.Sorted(maps.Keys(lock.Files)) {
		if _, ok := lock.Blobs[p]; !ok {
			missing = append(missing, p)
		}
	}
	blobs, err := gitx.WriteBlobs(f.cmd.Context(), f.s.Root(), missing)
	if err != nil {
		return err
	}
	if len(blobs) > 0 && lock.Blobs == nil {
		lock.Blobs = map[string]string{}
	}
	maps.Copy(lock.Blobs, blobs)
	return f.s.SaveLock(lock)
}

// testsToHold is the test files a first freeze would hold, with their hashes,
// once the test reviewer's wait is met and the narrow run, where it ran alone,
// changed none of them. That pass keeps the first listing, so a test file the
// run created is not among them: from Gate 3 on, the tests_frozen gate and each
// one after it refuse it as one the freeze does not hold (SDLC-E0043), where a
// check would have had it refused here.
func (f *freezer) testsToHold(id string) ([]string, map[string]string, error) {
	files := f.files
	if !f.passed || f.check != "" || files == nil {
		var err error
		if files, err = findTests(f.cmd, f.p, f.s); err != nil {
			return nil, nil, err
		}
	}
	hashes, err := hashAll(f.s, files)
	if err == nil {
		err = f.reviewed(id, files, hashes)
	}
	if err != nil {
		return nil, nil, err
	}
	if f.passed && f.ran != nil && f.check == "" {
		// The narrow run alone ran: a test file it changed is refused as the
		// check's change is.
		if changed := changedFiles(f.files, f.judged, hashes); len(changed) > 0 {
			return nil, nil, f.changed(commandsPrefix+f.narrowKey, changed)
		}
	}
	return files, hashes, nil
}

// narrowCommand is the command a first freeze runs over its new and changed
// tests, and its key: commands.test_files, or the whole commands.test where
// that is empty; none where neither is set.
func narrowCommand(cfg config.Config) (key, command string) {
	if command = strings.TrimSpace(cfg.Commands["test_files"]); command != "" {
		return "test_files", command
	}
	if command = strings.TrimSpace(cfg.Commands[commandTest]); command != "" {
		return commandTest, command
	}
	return "", ""
}

// narrowing is whether this first freeze still has its narrow run to make.
func (f *freezer) narrowing() bool { return f.narrow != "" && !f.passed }

// changedFiles is each of files whose hash differs between before and now.
func changedFiles(files []string, before, now map[string]string) []string {
	var changed []string
	for _, name := range files {
		if before[name] != now[name] {
			changed = append(changed, name)
		}
	}
	return changed
}

// ground is the story the freeze is for, once the session and the claim have
// agreed that it is this checkout's to freeze. The session is asked every time
// the freeze begins: a person may move the story to another session while the
// lock is let go.
func (f *freezer) ground() (string, error) {
	if err := refuseAnotherSession(f.s); err != nil {
		return "", err
	}
	id, err := activeStory(f.s, "freeze locks the tests for the story being worked on")
	if err != nil {
		return "", err
	}
	return id, refuseIfHeldElsewhere(f.s, id, "the freeze holds the tests in that checkout, not this one's")
}

// freezeOnDisk is the freeze that stands, or nil where there is none to meet: no
// freeze at all, or one a finished story left, which is cleared.
func (f *freezer) freezeOnDisk(id string) (*model.Lock, error) {
	lock, err := f.s.Lock()
	if err != nil {
		return nil, err
	}
	if lock == nil {
		if err := refuseALostFreeze(f.s, id); err != nil {
			return nil, err
		}
	}
	// After the check, whether this is the freeze it began for: another story
	// is being worked on, or the freeze it was to add to was lifted on the
	// record while the lock was let go, and putting it back would undo that.
	if f.passed && (id != f.id || lock == nil && f.extending) {
		return nil, f.moved(id)
	}
	if lock == nil {
		return lock, nil
	}
	stale, err := freezeIsALeftover(f.s, lock, id)
	if err != nil {
		return nil, err
	}
	if !stale {
		return lock, nil
	}
	return nil, f.s.ClearLock()
}

// hashAll is the content hash of each of the files.
func hashAll(s *store.Store, files []string) (map[string]string, error) {
	hashes := make(map[string]string, len(files))
	for _, f := range files {
		sum, err := s.HashFile(f)
		if err != nil {
			return nil, err
		}
		hashes[f] = sum
	}
	return hashes, nil
}

// reviewed holds the freeze to the test reviewer's verdict, where the story
// waits for one, on the files given with the hashes about to be locked. It
// compares against the digest of those hashes and not a second listing, so a
// test written in between is not frozen under an approve of a smaller set. The
// check runs with the lock let go and take runs again from the top, so a review
// recorded meanwhile is read here on the second pass.
func (f *freezer) reviewed(id string, files []string, hashes map[string]string) error {
	record, err := f.s.Record(id)
	if err == nil {
		rd := readingOf(f.s)
		rd.tests, rd.testsOK = testsDigest(files, hashes), true
		err = forTheFreeze(requireReviews(f.cmd.Context(), rd, id, model.GateTestsFrozen, record))
	}
	return err
}

// forTheFreeze is the tests gate's refusal said as the freeze's own: worded
// for a gate that cannot pass, it sent a person who ran sdlc freeze looking
// for a gate to run. The code, the why and the fix are the gate's: built
// afresh, the error took the catalogue's fix, which dropped the one naming the
// test reviewer's arbiter at its limit.
func forTheFreeze(err error) error {
	refused, ok := errors.AsType[*sdlcerr.Error](err)
	if !ok || refused.Code != sdlcerr.ReviewsMissing && refused.Code != sdlcerr.ReviewBlocks {
		return err
	}
	return sdlcerr.New(refused.Code, "the freeze waits for the test reviewer's review of the tests as they are",
		refused.Why).WithFix(refused.Fix)
}

// testsDigest is the subject of a review of tests_frozen: one line per file,
// in path order, of its quoted name and its content hash. Quoted, no name can
// carry the separator or a line break; beside its own hash, a rename or two
// files' contents swapped is a change.
func testsDigest(files []string, hashes map[string]string) string {
	return store.ContentHash(testsManifest(files, hashes))
}

// testsManifest is the lines testsDigest is the hash of, which a review of the
// tests keeps so that the files changed since it can be named (US-128 AC-7).
func testsManifest(files []string, hashes map[string]string) []byte {
	var b strings.Builder
	for _, name := range slices.Sorted(slices.Values(files)) {
		fmt.Fprintf(&b, "%q %s\n", name, hashes[name])
	}
	return []byte(b.String())
}

// manifestHashes is each file a tests manifest names, to its hash. A line that
// does not read as one names nothing.
func manifestHashes(manifest []byte) map[string]string {
	hashes := map[string]string{}
	for line := range strings.Lines(string(manifest)) {
		quoted, err := strconv.QuotedPrefix(line)
		if err != nil {
			continue
		}
		name, _ := strconv.Unquote(quoted)
		hashes[name] = strings.TrimSpace(line[len(quoted):])
	}
	return hashes
}

// refuseOrExtend is what a freeze that still stands means for a second
// `sdlc freeze`: new test files taken into it where the project allows them,
// and a refusal otherwise.
func (f *freezer) refuseOrExtend(id string, lock *model.Lock) error {
	// A project that allows new test files after the freeze
	// takes them into it here, so that from now on they are
	// held like the rest. With nothing new to add this is a
	// second freeze over the top, and refused as one.
	if lock.Story == id && f.p.Config.Freeze.AllowNewTestFiles {
		if done, err := f.addToFreeze(id, lock); done || err != nil {
			return err
		}
	}
	refusal := sdlcerr.New(sdlcerr.AlreadyFrozen,
		"the tests are already frozen",
		"they were frozen for "+lock.Story+" at "+lock.At+", covering "+
			countFiles(len(lock.Files)))
	// Another story's freeze is not this story's to lift. The
	// usual fix, unfreeze, would take it off a story that is
	// still under way.
	if lock.Story != "" && lock.Story != id {
		return refusal.WithFix(lock.Story + " still holds it: finish that story " +
			`("sdlc stop", then "sdlc start ` + lock.Story + `"), or mark it dropped ` +
			"in the backlog, which releases its freeze")
	}
	return refusal
}

// frozenTestRows is how many of the files a first freeze holds are new or
// changed since the story's cut or base (D-6): trunk's own test files are frozen
// too, and counting them, every story of a project reported the same number. It
// is nil where git cannot say, which trace shows as not recorded.
func frozenTestRows(ctx context.Context, s *store.Store, record *model.Record, files []string) *int {
	touched, ok := touchedSince(ctx, s.Root(), cmp.Or(record.Cut, record.Base))
	if !ok {
		return nil
	}
	return countHeld(touched, files)
}

// countHeld is how many of files are among touched.
func countHeld(touched, files []string) *int {
	n := 0
	for _, name := range files {
		if slices.Contains(touched, name) {
			n++
		}
	}
	return &n
}

// sayFrozen puts a freeze on the record and reports it: the files it holds,
// and, when it was extended rather than taken, the ones just added to it.
func (f *freezer) sayFrozen(id string, files, added []string) error {
	s, cmd := f.s, f.cmd
	message, listed := countFiles(len(files))+" frozen", files
	if len(added) > 0 {
		message, listed = countFiles(len(added))+" added to the freeze", added
	}
	record, err := s.Record(id)
	if err == nil {
		record.Append(freezeEvent, message+f.lateNote()+f.passedNote(), s.Now())
		if len(added) == 0 {
			f.firstFreeze(id, record, files)
		}
		err = s.SaveRecord(record)
	}
	if err != nil {
		return err
	}
	var ran *model.FreezeRun
	if len(added) == 0 {
		ran = f.ran
	}
	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), freezePayload{
			OK: true, Story: id, Files: files, Count: len(files), Added: added, Run: ran, Passed: f.passedOver,
		})
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s  %s\n", id, message)
	for _, name := range listed {
		fmt.Fprintf(w, "  %s\n", name)
	}
	switch {
	case ran == nil:
	case f.passing != nil:
		fmt.Fprintf(w, "  %s ran over %s and passed. They %s, so none was seen to fail; the freeze is taken "+
			"because a person lifted it after the implementation gate. Its output is in %s\n",
			ran.Name, quoteAll(f.passedOver), writtenBefore, f.ranLog)
	default:
		over := "the new and changed test files"
		if f.fellBack {
			over = "every test file, since the story's base could not be read"
		}
		fmt.Fprintf(w, "  %s ran over %s and failed with status %d, as new tests do; its output is in %s\n",
			ran.Name, over, ran.Exit, f.ranLog)
	}
	return nil
}

// firstFreeze is what a freeze taken, and not one added to, puts on the record
// before it is saved.
func (f *freezer) firstFreeze(id string, record *model.Record, files []string) {
	// It puts its narrow run on the record, and one that ran none takes an
	// earlier one off.
	record.FreezeRun = f.ran
	// The freeze a person lifted is taken again, so its files say nothing now.
	record.LiftedFreeze = nil
	// It holds every test file there is, so the story's list of its own
	// commits starts again, in the save that says so, unless it was the stop
	// that lifted the last one (restartForks).
	restartForks(f.cmd.Context(), f.s, id, record)
	if record.FrozenTestRows != nil {
		return
	}
	if !f.passed {
		record.FrozenTestRows = frozenTestRows(f.cmd.Context(), f.s, record, files)
		return
	}
	if f.newerKnown {
		record.FrozenTestRows = countHeld(f.newer, files)
	}
}

// passedNote is what the record says of a check that ran, apart from the
// message the command prints, which a skill reads.
func (f *freezer) passedNote() string {
	if f.passed && f.check != "" {
		return "; " + freezeCheckKey + " ran and passed"
	}
	return ""
}

// addToFreeze adds the test files written since the freeze was taken to it. It
// reports done when the command has ended there, with the error it ended on;
// with nothing to add the freeze is a second one, and refused as one.
func (f *freezer) addToFreeze(id string, lock *model.Lock) (bool, error) {
	added, listed, err := pendingAdditions(f.cmd.Context(), f.s, lock)
	if err != nil || len(added) == 0 {
		return false, err
	}
	// The approve is of the files review add lists, by the names it lists them
	// under and their contents, not of lock.Files. A frozen file that
	// paths.tests or .gitignore has let go of since stays held, and one renamed
	// only in case is held under its old spelling (Holds folds case): looked up
	// as lock keys, either left a digest no approve could ever match.
	hashes, err := hashAll(f.s, listed)
	if err == nil {
		for _, name := range added {
			lock.Files[name] = hashes[name]
		}
		err = f.reviewed(id, listed, hashes)
	}
	if err != nil {
		return true, err
	}
	if f.vetting() {
		return true, f.vet(id, true, lock.Files)
	}
	if err := f.saveLock(lock); err != nil {
		return true, err
	}
	return true, f.sayFrozen(id, lock.Paths(), added)
}

// pendingAdditions is the test files written since the freeze was taken, which
// it does not yet hold, and every test file listed. A freeze whose own files
// have changed gets nothing added: the new files would go in, and the change
// would go through with them. Changed is as every gate judges it, so a frozen
// file that is trunk's, or the clean merge of the freeze and trunk's, does not
// stop the freeze growing where the gates take it.
func pendingAdditions(ctx context.Context, s *store.Store, lock *model.Lock) (added, listed []string, err error) {
	if len(differingFrozen(s, lock)) > 0 {
		record, err := s.Record(lock.Story)
		if err != nil {
			return nil, nil, err
		}
		if err := refuseChangedFreeze(ctx, s, lock.Story, lock, freezeAt{cut: record.Cut, forks: forksOf(record)}); err != nil {
			return nil, nil, err
		}
	}
	listed, err = listedTests(ctx, s)
	return unheldOf(lock, listed), listed, err
}

// refuseALostFreeze refuses to freeze a story whose freeze was taken and is
// gone without ever being lifted.
//
// Freezing again would lock the tests as they are now, whatever happened to
// them since. Removing .sdlc/state/tests.lock and running `sdlc freeze` was the
// whole of the way to edit a frozen test and have every later gate agree: the
// check that notices a changed test compares it against the freeze, and the
// freeze had just been taken again.
func refuseALostFreeze(s *store.Store, id string) error {
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	at, standing := record.StandingFreeze()
	if !standing {
		return nil
	}
	return sdlcerr.New(sdlcerr.FreezeBroken,
		"the tests for "+id+" were frozen and the freeze is gone",
		"it was taken at "+at+" and never lifted, and a freeze taken now would hold the "+
			"tests as they are today, whatever happened to them since").
		WithFix(`if a person removed it on purpose, they lift it on the record with ` +
			`"/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal, and then run "sdlc freeze"; ` +
			`otherwise hand it over with "sdlc escalate freeze_broken --message ..."`)
}

// freezeIsALeftover reports whether an existing freeze belongs to a story that
// has finished, which makes it this story's to replace rather than to refuse
// over.
//
// A finished story's freeze is normally lifted when the story is settled, so
// this is the second line of defence: a project that ran a story before that
// existed, or one whose last iteration ended some other way, would otherwise
// be stuck at Gate 3 forever with the only way out an override meant for
// something else.
//
// A dropped story is finished too, as far as its freeze is concerned: nobody
// is coming back to it, and its freeze is how "drop it" was offered as the way
// past one.
//
// A freeze naming a story that is still in progress is not a leftover, and
// still refuses. So does one naming a story that is not in the backlog at all:
// that is a state nobody should walk past.
func freezeIsALeftover(s *store.Store, lock *model.Lock, active string) (bool, error) {
	if lock.Story == "" || lock.Story == active {
		return false, nil
	}
	story, _, err := s.Story(lock.Story)
	if err != nil {
		var known *sdlcerr.Error
		if errors.As(err, &known) && known.Code == sdlcerr.StoryNotFound {
			return false, nil
		}
		return false, err
	}
	return story.Status == model.StatusDone || story.Status == model.StatusDropped, nil
}

func newUnfreezeCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "unfreeze",
		Short: "Lift the test freeze, on the record",
		Long: "unfreeze lets the acceptance tests change again.\n\n" +
			"It asks for a reason because that is the whole point: lifting the freeze is\n" +
			"sometimes right -- a test encoded the wrong behaviour -- and it is exactly\n" +
			"the move an agent would make to get to green. Recording why turns one into\n" +
			"a decision somebody can review and the other into evidence.",
		Example: `  sdlc unfreeze --reason "AC-2's test asserted the old error message"`,
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runUnfreeze(cmd, reason) },
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why the frozen tests have to change")
	return cmd
}

func runUnfreeze(cmd *cobra.Command, reason string) error {
	if err := refuseInsideClaudeCode(cmd, "/sdlc:unfreeze"); err != nil {
		return err
	}
	if strings.TrimSpace(reason) == "" {
		return sdlcerr.New(sdlcerr.ReasonRequired,
			"lifting the freeze needs a reason",
			"the freeze is what stops an agent editing its way to green, so "+
				"lifting it belongs on the record")
	}
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	defer unlock()
	id, err := activeStory(s, "unfreeze lifts the freeze on the story being worked on")
	if err != nil {
		return err
	}
	if err := refuseIfHeldElsewhere(s, id, "the freeze holds the tests in that checkout, not this one's"); err != nil {
		return err
	}
	lock, err := liftableFreeze(s, id)
	if err != nil {
		return err
	}
	return liftFreeze(cmd, s, id, lock, reason)
}

// liftFreeze lifts the freeze on id, under the lock the caller holds, once
// everything that could refuse it has been asked: the lock goes, the reason
// goes on the record, and Gate 3 and every gate after it are open again.
func liftFreeze(cmd *cobra.Command, s *store.Store, id string, lock *model.Lock, reason string) error {
	if err := s.ClearLock(); err != nil {
		return err
	}
	// The tests are about to change, so Gate 3 no longer stands, and
	// nor does anything passed on top of it. Left passed, the loop
	// carried on from where it was: nobody was sent back to change the
	// test, the design review passed on tests nobody had frozen, and the
	// first gate to notice said to freeze the wrong test again.
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	record.Append(unfreezeEvent, reason, s.Now())
	// What the freeze held, so that the next freeze runs only the tests added
	// or changed since (US-178 AC-1). A freeze that was lost or would not read
	// held nothing to keep, and the next freeze runs every test since the cut.
	record.LiftedFreeze = nil
	if lock != nil {
		record.LiftedFreeze = lock.Files
	}
	reopened := record.Reopen(model.GateTestsFrozen, "the freeze was lifted: "+reason, s.Now())
	// What a gate accepted as trunk's under the freeze being lifted says
	// nothing of the tests as they are about to be. Reopen drops it only
	// where the commit gate stood, and does nothing at all where Gate 3 had
	// not passed, so a gate that had accepted files before the commit gate
	// left them named on a record whose freeze was gone.
	record.TrunkTests = nil
	if err := s.SaveRecord(record); err != nil {
		return err
	}
	held := 0
	if lock != nil {
		held = len(lock.Files)
	}

	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), unfreezePayload{
			OK: true, Story: id, Reason: reason, Count: held, Reopened: reopened,
		})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s  freeze lifted on %s\n  %s\n",
		id, countFiles(held), reason)
	if len(reopened) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "  reopened: %s\n", strings.Join(reopened, ", "))
	}
	return nil
}

// liftableFreeze reads the freeze that `sdlc unfreeze` is to lift, and refuses
// when there is none of this story's to lift.
func liftableFreeze(s *store.Store, id string) (*model.Lock, error) {
	// A freeze that will not read, or one that went missing without
	// being lifted, is lifted here like any other. Freezing again is
	// refused over both, and this is the one way past them that puts a
	// reason on the record.
	lock, err := s.Lock()
	var unreadable *sdlcerr.Error
	if err != nil && (!errors.As(err, &unreadable) || unreadable.Code != sdlcerr.StateUnreadable) {
		return nil, err
	}
	if err == nil && lock == nil {
		record, err := s.Record(id)
		if err != nil {
			return nil, err
		}
		if _, standing := record.StandingFreeze(); !standing {
			return nil, sdlcerr.New(sdlcerr.NotFrozen,
				"there is no freeze to lift",
				"the acceptance tests have not been frozen for this story")
		}
	}
	// The freeze belongs to the story it was taken for. Lifting another
	// story's freeze from this one put the event on the wrong record and
	// left that story's tests editable when it was picked up again --
	// and "already frozen" on this story used to send people here.
	if lock != nil && lock.Story != "" && lock.Story != id {
		return nil, sdlcerr.New(sdlcerr.NotFrozen,
			"there is no freeze on "+quote(id)+" to lift",
			"the tests are frozen for "+lock.Story+", which is not the story being worked on").
			WithFix("finish " + lock.Story + ` ("sdlc stop", then "sdlc start ` + lock.Story +
				`") and lift it there if it has to be lifted, or mark it dropped in the backlog`)
	}
	return lock, nil
}

// findTests lists the project's test files as git sees the working tree, so
// that build output and vendored code cannot be mistaken for acceptance tests.
func findTests(cmd *cobra.Command, p *config.Project, s *store.Store) ([]string, error) {
	m := testset.New(p.Config.Paths.Tests)
	if !m.Configured() {
		return nil, sdlcerr.New(sdlcerr.NoTestsFound,
			"this project has not said what a test file looks like",
			"paths.tests in "+config.File+" names no directories and no patterns, "+
				"so there is nothing to freeze")
	}
	all, err := gitx.Files(cmd.Context(), s.Root())
	if err != nil {
		return nil, err
	}
	files := m.Filter(all)
	if len(files) == 0 {
		return nil, sdlcerr.New(sdlcerr.NoTestsFound,
			"there are no test files to freeze",
			"nothing in the repository matches paths.tests in "+config.File)
	}
	return files, nil
}

// verifyFreeze reports the frozen files that no longer match what was recorded.
func verifyFreeze(s *store.Store, lock *model.Lock) []string {
	return namesOf(differingFrozen(s, lock))
}

// differingFrozen is each frozen file that no longer matches what was recorded,
// and whether it is gone.
func differingFrozen(s *store.Store, lock *model.Lock) []frozenFile {
	var changed []frozenFile
	for _, path := range lock.Paths() {
		sum, err := s.HashFile(path)
		switch {
		case err != nil:
			changed = append(changed, frozenFile{path: path, gone: true})
		case sum != lock.Files[path]:
			changed = append(changed, frozenFile{path: path})
		}
	}
	return changed
}

// brokenFreeze is the refusal for frozen files that are not what was frozen.
// It says why of the ones changed in the checkout, where there are any.
func brokenFreeze(changed []string) *sdlcerr.Error {
	why := ""
	if len(changed) > 0 {
		why = oneLine(strings.Join(changed, ", ")) + " changed after the freeze was taken"
	}
	return sdlcerr.New(sdlcerr.FreezeBroken, "the frozen tests are not what was frozen", why)
}

// unfrozenTests lists the project's test files that the freeze does not hold,
// found the way the freeze found the ones it does, and every file the listing
// gave, nil where none was taken. The implementation gate's run checks the
// tree by that listing, so that it asks git for the files once.
func unfrozenTests(ctx context.Context, s *store.Store, lock *model.Lock) (unheld, all []string, err error) {
	listed, all, err := testsListed(ctx, s)
	return unheldOf(lock, listed), all, err
}

// listedTests is the project's test files as the freeze finds them, and none
// where paths.tests names nothing.
func listedTests(ctx context.Context, s *store.Store) ([]string, error) {
	listed, _, err := testsListed(ctx, s)
	return listed, err
}

// testsListed is listedTests, and every file the listing gave, nil where none
// was taken.
func testsListed(ctx context.Context, s *store.Store) (listed, all []string, err error) {
	m := testset.New(s.Config().Paths.Tests)
	if !m.Configured() {
		return nil, nil, nil
	}
	all, err = gitx.Files(ctx, s.Root())
	if err != nil {
		return nil, nil, err
	}
	return m.Filter(all), all, nil
}

// unheldOf is the files listed that the freeze does not hold.
func unheldOf(lock *model.Lock, listed []string) []string {
	var unheld []string
	for _, f := range listed {
		if !lock.Holds(f) {
			unheld = append(unheld, f)
		}
	}
	return unheld
}

func countFiles(n int) string {
	if n == 1 {
		return "1 test file"
	}
	return strconv.Itoa(n) + " test files"
}
