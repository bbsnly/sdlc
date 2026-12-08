package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/shellx"
	"github.com/bbsnly/sdlc/internal/store"
)

// `sdlc refreeze <ID>` takes a fresh test author's correction of the frozen
// tests into the freeze without a person (US-132), where the binary itself
// finds (a) the acceptance criteria as the freeze took them, (b) the changed
// and new test files failing at the commit the story was cut from, in a
// scratch worktree of that commit, (c) every frozen test still there by name,
// (d) every staffed test reviewer's approve of the tests as they are, and (e)
// a correction left under freeze.max_corrections. Every refusal of a
// condition is SDLC-E0097, names each condition that failed, and writes
// nothing.

const (
	// refreezeLog is the run's output, and refreezeLogs the story .gitignore's
	// line for it and for refreeze-<n>.log, the log an accepted correction
	// keeps as its evidence, which a later run never overwrites.
	refreezeLog   = "refreeze-run.log"
	refreezeLogs  = "refreeze-*.log"
	refreezeEvent = "refreeze"
	// correctedBy is the agent a correction's decision is by: the test author
	// whose work it takes (D-10).
	correctedBy   = "sdet"
	scratchPrefix = "sdlc-refreeze-"
	nameKey       = "paths.tests.name_pattern"

	escalateWrong = `sdlc escalate frozen_test_wrong --message "<each test, its criterion, the condition refused>"`
	fixPerson     = `only a person clears this, so the story goes to one: run ` + escalateWrong +
		`. Only a person lifts the freeze, with "/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal`
	fixAuthor = `the test author changes what the message names, the test reviewer looks again, and "sdlc refreeze" ` +
		`is run once more; refused again, the story goes to a person with ` + escalateWrong
	optionRefreeze = "re-freeze it"
	optionHandOver = "hand the story to a person as frozen_test_wrong"
	// couldNotRunB opens a failure of condition (b) where there was no run to
	// judge.
	couldNotRunB = "(b) could not run: "
)

type refreezePayload struct {
	OK       bool     `json:"ok"`
	Story    string   `json:"story"`
	Files    []string `json:"files"`
	Count    int      `json:"count"`
	Reopened []string `json:"reopened,omitempty"`
}

func newRefreezeCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "refreeze <ID>",
		Short: "Take a test author's correction of the frozen tests into the freeze",
		Long: "refreeze takes a correction of the frozen tests, written by a fresh test author\n" +
			"for findings only a test change fixes, into the freeze, without a person.\n\n" +
			"It takes it only where (a) the acceptance criteria are as they were frozen,\n" +
			"(b) the changed and new test files fail at the commit the story was cut from,\n" +
			"run in a scratch worktree of that commit, (c) every frozen test is still there\n" +
			"by name, read by paths.tests.name_pattern, (d) every staffed test reviewer\n" +
			"approves the tests as they are, and (e) the story has a correction left under\n" +
			"freeze.max_corrections. A refusal names each that failed and writes nothing.\n\n" +
			"An accepted correction is a decision on the story's record, and reopens Gate 3\n" +
			"and every gate after it, as an unfreeze does. Lifting the freeze is still a\n" +
			"person's, with sdlc unfreeze.",
		Example: `  sdlc refreeze US-001 --reason "verifier F-1: AC-1's test asserted the wrong message"`,
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runRefreeze(cmd, args[0], reason) },
	}
	cmd.Flags().StringVar(&reason, "reason", "", "the findings the correction answers, in one line")
	return cmd
}

func runRefreeze(cmd *cobra.Command, id, reason string) error {
	reason = strings.TrimSpace(reason)
	// The input's refusals are held as data, first that holds wins.
	for _, c := range []struct {
		refused bool
		err     error
	}{
		{reason == "", sdlcerr.New(sdlcerr.ReasonRequired, "a correction of the frozen tests needs a reason",
			"it is recorded as a decision a person reads, naming the findings it answers")},
		{len(reason) > model.MaxDecisionBytes || strings.ContainsFunc(reason, hiddenText), refreezeRefused("--reason is longer than "+
			strconv.Itoa(model.MaxDecisionBytes)+" bytes, or holds a line break, a control character or an invisible one, so nothing was frozen",
			"it goes into a decision, shown on lines of sdlc's own", `give --reason on one line, in plain text, and run "sdlc refreeze" again`)},
		// A command that runs `sdlc refreeze` would start the run again with
		// the project's lock let go, to any depth.
		{slices.ContainsFunc(os.Environ(), isFreezeFiles) || slices.ContainsFunc(os.Environ(), isRunDirVar),
			refreezeRefused("sdlc refreeze would start inside a run of the commands, so nothing was frozen",
				freezeFilesVariable+" or "+shellx.RunDirVar+" is already set, which is what a command sdlc runs is given",
				`a person takes "sdlc refreeze" out of `+freezeCheckKey+`, the command run or the script it runs, and whoever exported `+
					freezeFilesVariable+" or "+shellx.RunDirVar+` unsets it; then "sdlc refreeze" is run again`)},
	} {
		if c.refused {
			return c.err
		}
	}
	s, p, unlock, err := openStoreForWriting(cmd)
	if err == nil {
		r := &refreezer{cmd: cmd, s: s, p: p, id: id, reason: reason, lock: heldLock{release: unlock},
			check: strings.TrimSpace(p.Config.Commands["freeze_check"])}
		r.narrowKey, r.narrow = narrowCommand(p.Config)
		defer r.lock.letGo()
		err = r.take()
	}
	return err
}

// refreezeRefused is SDLC-E0097 with what, why and fix.
func refreezeRefused(what, why, fix string) *sdlcerr.Error {
	return sdlcerr.New(sdlcerr.RefreezeRefused, what, why).WithFix(fix)
}

// refusedFor is err as SDLC-E0097, its why ending in err's own words, and nil
// where err is: a step's refusal is asked of its outcome whether it failed or
// not, so that the steps chain on one error.
func refusedFor(err error, what, why, fix string) error {
	if err == nil {
		return nil
	}
	return refreezeRefused(what, why+err.Error(), fix).WithCause(err)
}

// refreezer is one run of `sdlc refreeze`.
type refreezer struct {
	cmd               *cobra.Command
	s                 *store.Store
	p                 *config.Project
	id, reason, check string
	narrowKey, narrow string
	lock              heldLock
	frozen            *model.Lock
	record            *model.Record
	// listed is every test file git lists, and hashes each one's hash, ""
	// where it cannot be read, as the test reviewer's approve is a digest of
	// them; content is the bytes of each that reads, which is the set the
	// correction holds, and changed those of it that differ from the freeze
	// or are new to it.
	listed  []string
	hashes  map[string]string
	content map[string][]byte
	changed []string
	ran     ranCommand
	// runLog is the run's output and runSum its SHA-256 as sdlc wrote it.
	runLog, runSum string
}

// failure is one condition that failed: its letter, what failed and what
// clears it, and whether only a person can clear it.
type failure struct {
	letter, said string
	person       bool
}

// take is the correction, from the freeze as it stands to the lock written.
// The run at the cut is the slow part, so every condition that can be asked
// without it is asked first, and all of them (D-8, red-team F-19).
func (r *refreezer) take() error {
	err := r.ground()
	if err == nil {
		err = r.standing()
	}
	if err == nil {
		err = r.changeSet()
	}
	if err != nil {
		return err
	}
	if failed := r.conditions(true); len(failed) > 0 {
		return r.refusal(failed, true)
	}
	held, err := r.s.LockRun(r.id, store.RunRefreeze)
	if err != nil {
		return refusedFor(err, "another run of "+r.id+"'s commands is going, so nothing was frozen", "",
			`wait for it to finish, then run "sdlc refreeze" again; nothing is removed by hand`)
	}
	defer held.Release()
	ctx, stderr := r.cmd.Context(), r.cmd.ErrOrStderr()
	// The tree is removed on every way out, a refusal to make it included.
	tree, err := r.scratch()
	defer tree.remove(ctx, r.s.Root(), stderr)
	if err == nil {
		err = r.runs(tree)
	}
	if err == nil {
		err = r.after()
	}
	if err == nil {
		err = r.write(append(tree.left, tree.remove(ctx, r.s.Root(), stderr)...))
	}
	return err
}

// ground is the story the correction is for, once the session and the claim
// agree that it is this checkout's. It is asked again after the run, which
// lets the project's lock go.
func (r *refreezer) ground() error {
	err := refuseAnotherSession(r.s)
	active := r.id
	if err == nil {
		active, err = activeStory(r.s, "sdlc refreeze corrects the freeze of the story being worked on")
	}
	if err == nil && active != r.id {
		err = refreezeRefused(quote(r.id)+" is not the story being worked on, so nothing was frozen",
			"the story being worked on is "+active, `run "sdlc refreeze `+active+`" if its correction is the one meant`)
	}
	if err == nil {
		err = refuseIfHeldElsewhere(r.s, r.id, "the freeze holds the tests in that checkout, not this one's")
	}
	return err
}

// standing reads the freeze, which stands only where the record holds it and
// tests.lock is this story's (D-7): a lifted freeze is a person's to take
// again, and a half of one is broken.
func (r *refreezer) standing() error {
	lock, err := r.s.Lock()
	var record *model.Record
	if err == nil {
		record, err = r.s.Record(r.id)
	}
	if err == nil {
		err = r.stands(lock, record)
	}
	return err
}

// stands is the freeze read, judged: lock and record agree that it stands.
func (r *refreezer) stands(lock *model.Lock, record *model.Record) error {
	_, standing := record.StandingFreeze()
	switch {
	case lock == nil && !standing:
		// A story not yet frozen lands here too, so the words fit both.
		return refreezeRefused(r.id+" has no freeze standing, so there is no freeze to correct",
			"the record shows none taken, or the last one lifted by a person, and there is no tests.lock",
			`the test author's tests go through Gate 3, as before a first freeze or after any unfreeze: once the test reviewer `+
				`approves them, run "sdlc freeze"`)
	case lock == nil || lock.Story != r.id || !standing:
		return refreezeRefused("the freeze of "+r.id+" is broken, so nothing was frozen",
			"the record and .sdlc/state/tests.lock disagree on whether the tests of "+r.id+" are frozen",
			`no correction settles that: hand it to a person with sdlc escalate freeze_broken --message "<what you found>"`)
	}
	r.frozen, r.record = lock, record
	return nil
}

// changeSet reads every test file git lists, and refuses where none differs
// from the freeze: a correction of nothing would spend one and reopen every
// gate for no change (security F-5).
func (r *refreezer) changeSet() error {
	listed, err := findTests(r.cmd, r.p, r.s)
	r.listed, r.hashes, r.content, r.changed = listed, map[string]string{}, map[string][]byte{}, nil
	for _, name := range listed {
		// A tracked test deleted from the checkout is listed, holds nothing
		// and hashes to ""; (c) names it where it was frozen.
		raw, rerr := os.ReadFile(filepath.Join(r.s.Root(), filepath.FromSlash(name)))
		sum := ""
		if rerr == nil {
			r.content[name], sum = raw, store.ContentHash(raw)
		}
		r.hashes[name] = sum
		if rerr == nil && sum != r.frozen.Files[name] {
			r.changed = append(r.changed, name)
		}
	}
	if err == nil && len(r.changed) == 0 {
		err = refreezeRefused("there is no correction to take, so nothing was frozen",
			"every test file holds what the freeze holds",
			`the test author writes the correction first and the test reviewer approves it; then "sdlc refreeze" is run`)
	}
	return err
}

// conditions is each condition that failed. Before the run all five are
// asked but (b)'s run; after it, the three the run's own command could have
// moved, the backlog and the record, are asked again (architect F-5).
func (r *refreezer) conditions(before bool) []failure {
	failed := slices.Concat(r.criteria(), r.approved(), r.corrections())
	if before {
		failed = slices.Concat(failed, r.canRun(), r.names())
	}
	return failed
}

// refusal is one refusal naming every condition that failed, in their order,
// with (b) said not run where it was not reached.
func (r *refreezer) refusal(failed []failure, before bool) error {
	if before && !slices.ContainsFunc(failed, func(c failure) bool { return c.letter == "b" }) {
		failed = append(failed, failure{letter: "b", said: "(b) not run: a condition failed before it, and the run at the cut is the slow one"})
	}
	slices.SortStableFunc(failed, func(a, b failure) int { return strings.Compare(a.letter, b.letter) })
	said, fix := make([]string, len(failed)), fixAuthor
	for i, c := range failed {
		said[i] = c.said
		if c.person {
			fix = fixPerson
		}
	}
	return refreezeRefused("sdlc refreeze took no correction into the freeze of "+r.id+", and nothing was written",
		strings.Join(said, "; "), fix)
}

// criteria is (a): the criteria, id, type and text, as the freeze's snapshot
// of them (THREATS T-7). A freeze an older sdlc took has none, and fails.
func (r *refreezer) criteria() []failure {
	story, _, err := r.s.Story(r.id)
	switch {
	case r.frozen.Criteria == "":
		return []failure{{"a", "(a) the freeze kept no snapshot of the acceptance criteria, as an older sdlc took it, " +
			"so they cannot be shown as frozen; only a person takes the freeze again", true}}
	case err != nil || r.frozen.Criteria != story.CriteriaDigest():
		// A backlog that does not read cannot show them unchanged either.
		return []failure{{"a", "(a) the acceptance criteria of " + r.id + " have changed since the freeze, or could not " +
			"be read, and only a person takes a freeze of them again", true}}
	}
	return nil
}

// approved is (d): every staffed instance of the test reviewer stands on an
// approve, its own or its arbiter's, of the tests as they are, whatever
// can_block says (D-6). A seat the staffing or the configuration stood down
// is skipped, as the gates skip it, since it cannot review at all: counted,
// it failed (d) for good and sent the test author round again (code review
// F-1). With no seat left, nobody approves, and that is a person's.
func (r *refreezer) approved() []failure {
	team, subject := r.s.Config().Team, testsDigest(r.listed, r.hashes)
	seats, not := 0, []string{}
	for _, rv := range team.ReviewersFor(model.GateTestsFrozen) {
		// StandsDown, not StoodDown: bring_back brings a seat back at code
		// review only, so at the test gate it stays out (code review F-6).
		if out, _ := team.StandsDown(r.record, rv.Role); out {
			continue
		}
		seats++
		latest, ok := r.record.StandingReview(model.GateTestsFrozen, rv.Role)
		if !ok || latest.Verdict != model.VerdictApprove || latest.Subject != subject {
			not = append(not, rv.Role)
		}
	}
	switch {
	case seats == 0:
		return []failure{{"d", "(d) the test reviewer takes no part in " + r.id + ", left out by the configuration or the " +
			"staffing, so nobody approves the correction", true}}
	case len(not) > 0:
		return []failure{{"d", "(d) no approve of the tests as they are now from " + strings.Join(not, ", "), false}}
	}
	return nil
}

// corrections is (e): fewer corrections on the record, all time, than
// freeze.max_corrections allows (D-11).
func (r *refreezer) corrections() []failure {
	allowed := r.s.Config().Freeze.CorrectionsAllowed()
	if done := r.taken(); done >= allowed {
		return []failure{{"e", fmt.Sprintf("(e) %s has had %d corrections, and freeze.max_corrections allows %d", r.id, done, allowed), true}}
	}
	return nil
}

// taken is how many corrections the record holds.
func (r *refreezer) taken() int {
	n := 0
	for _, e := range r.record.Events {
		if e.Type == refreezeEvent {
			n++
		}
	}
	return n
}

// canRun is (b) as far as it can be asked before the run: a cut to run at, a
// command to run, and names the run can be handed and a decision can hold.
// No run never means (b) holds.
func (r *refreezer) canRun() []failure {
	bad := refusedNames(r.changed, refreezeRefusesName)
	var failed []failure
	for _, c := range []struct {
		fails bool
		f     failure
	}{
		{r.record.Cut == "", failure{"b", "(b) cannot run: " + r.id + " was not begun in a worktree of its own, " +
			"so there is no commit it was cut from to run the tests at", true}},
		{r.narrow == "", failure{"b", "(b) cannot run: commands.test_files and commands.test are both empty in " + config.File, true}},
		{len(bad) > 0, failure{"b", couldNotRunB + quoteSome(bad) + " cannot be handed to the run one name " +
			"to a line, or would hide a character in the decision a person reads; rename the file", false}},
	} {
		if c.fails {
			failed = append(failed, c.f)
		}
	}
	return failed
}

// refreezeRefusesName is a name the run cannot be handed one to a line, or
// that would hide a character in the decision (security F-1, red-team F-2).
func refreezeRefusesName(name string) bool {
	return breaksALine(name) || strings.ContainsFunc(name, hiddenText)
}

// names is (c): every frozen file still among the test files, and every name
// paths.tests.name_pattern finds in the frozen files found in the files held,
// counted over all of them, so that a test moved between files is not gone
// (D-4, THREATS T-5).
func (r *refreezer) names() []failure {
	pattern := r.s.Config().Paths.Tests.NamePattern
	re, err := regexp.Compile(pattern)
	if pattern == "" || err != nil {
		return []failure{{"c", "(c) " + nameKey + " is empty in " + config.File + ", so no frozen test can be found by name; " +
			"a person sets it to the pattern of a test's name", true}}
	}
	frozen, gone, unread := r.frozenNames(re)
	held := map[string]bool{}
	for _, body := range r.content {
		addNames(held, re, body)
	}
	var lost []string
	for _, n := range slices.Sorted(maps.Keys(frozen)) {
		if !held[n] {
			lost = append(lost, n)
		}
	}
	var failed []failure
	if len(gone) > 0 {
		failed = append(failed, failure{"c", "(c) " + quoteSome(gone) + " is frozen and no longer among the test files: " +
			"deleted, left out by .gitignore, or outside paths.tests", false})
	}
	switch {
	case len(unread) > 0:
		failed = append(failed, failure{"c", "(c) the freeze keeps no copy git can read of " + quoteSome(unread) +
			", so the test names frozen in it cannot be read", true})
	case len(frozen) == 0:
		failed = append(failed, failure{"c", "(c) " + nameKey + " finds no test name in the frozen files, so it holds none " +
			"of them against a rename; a person corrects it in " + config.File, true})
	}
	if len(lost) > 0 {
		failed = append(failed, failure{"c", "(c) the frozen tests " + quoteSome(lost) + " are in no test file now", false})
	}
	return failed
}

// frozenBytes is path's bytes as frozen: the checkout's where they still
// hash to the freeze's, and otherwise its blob, read only for a file changed
// or gone (perf F-3) and taken only where it hashes to the freeze's too.
func (r *refreezer) frozenBytes(path string) ([]byte, bool) {
	want := r.frozen.Files[path]
	if r.hashes[path] == want {
		return r.content[path], true
	}
	raw, err := gitx.Blob(r.cmd.Context(), r.s.Root(), r.frozen.Blobs[path])
	return raw, err == nil && store.ContentHash(raw) == want
}

// frozenNames is every name re finds in the frozen files, with the frozen
// files the correction no longer holds and those whose frozen bytes cannot be
// read.
func (r *refreezer) frozenNames(re *regexp.Regexp) (names map[string]bool, gone, unread []string) {
	names = map[string]bool{}
	for _, path := range r.frozen.Paths() {
		if _, ok := r.content[path]; !ok {
			gone = append(gone, path)
		}
		body, ok := r.frozenBytes(path)
		if !ok {
			unread = append(unread, path)
		}
		addNames(names, re, body)
	}
	return names, gone, unread
}

// addNames adds to names every name re finds in body: a match's first group
// that is not empty, or the whole match where none is.
func addNames(names map[string]bool, re *regexp.Regexp, body []byte) {
	for _, m := range re.FindAllSubmatch(body, -1) {
		name := m[0]
		for _, g := range m[1:] {
			if len(g) > 0 {
				name = g
				break
			}
		}
		names[string(name)] = true
	}
}

// ---------------------------------------------------------------- the scratch tree

// scratchTree is the worktree of the cut that the run is made in: where it
// is, what it was when it was made, and the hash of each file copied into it.
// left is the base name of each leftover the sweep left alone.
type scratchTree struct {
	dir    string
	added  bool
	info   os.FileInfo
	copied map[string]string
	left   []string
}

// scratch makes the tree directly in the temporary directory, under no
// parent another account could make first and swap a tree inside
// (architect F-14), once this story's dead trees are swept. Every file the
// correction holds is copied in from the bytes judged, so the run sees the
// held tests and not only the changed ones (red-team vector 3).
func (r *refreezer) scratch() (*scratchTree, error) {
	ctx := r.cmd.Context()
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	usable := err == nil
	for _, root := range []string{r.s.Root(), r.s.LockRoot()} {
		if resolved, err := filepath.EvalSymlinks(root); usable && err == nil && insideDir(resolved, tmp) {
			usable = false
		}
	}
	if !usable {
		return &scratchTree{}, refreezeRefused("the run at the cut cannot be made in the temporary directory, so nothing was frozen",
			sdlcerr.QuotePath(os.TempDir())+" cannot be resolved, or is inside the repository, where the run would be part of the tree it judges",
			`a person points TMPDIR (TMP or TEMP on Windows) at a directory outside the repository, and "sdlc refreeze" is run again`)
	}
	prefix := scratchPrefix + r.id + "-"
	t := &scratchTree{copied: map[string]string{}, left: r.sweep(ctx, tmp, prefix)}
	dir, err := os.MkdirTemp(tmp, prefix)
	if err == nil {
		// Registered as the output file is, so that an interrupt takes it
		// away; git's entry for it is the next sweep's.
		shellx.Register(dir)
		t.dir = dir
		err = gitx.AddDetached(ctx, r.s.Root(), dir, r.record.Cut)
		t.added = err == nil
	}
	if err == nil {
		t.info, err = os.Lstat(dir)
	}
	for _, name := range slices.Sorted(maps.Keys(r.content)) {
		if err == nil {
			err = copyIn(dir, name, r.content[name])
			t.copied[name] = r.hashes[name]
		}
	}
	// The caller removes t, whether it was made whole or not.
	return t, refusedFor(err, "the scratch worktree of the commit "+r.id+" was cut from could not be made, so nothing was frozen",
		"", fixPerson)
}

// sweep removes this story's scratch trees that a refreeze killed outright
// left, and gives the base name of each it left alone. The run lock is held,
// so none of them is in use. A tree is this story's only where git lists it
// directly in the temporary directory, named with the story's prefix and the
// digits os.MkdirTemp adds, so that a story whose id this one begins keeps its
// own (red-team F-20); and it is removed only where it is a directory of this
// account's, never a link (architect F-13). One whose directory is gone is
// taken off git's list (security-arbiter F-8).
func (r *refreezer) sweep(ctx context.Context, tmp, prefix string) []string {
	trees, _ := gitx.Worktrees(ctx, r.s.Root())
	var left []string
	for _, tree := range trees {
		base := filepath.Base(tree.Path)
		digits, ours := strings.CutPrefix(base, prefix)
		parent, err := filepath.EvalSymlinks(filepath.Dir(tree.Path))
		if !ours || digits == "" || strings.Trim(digits, "0123456789") != "" || err != nil || parent != tmp {
			continue
		}
		info, err := os.Lstat(tree.Path)
		why := ""
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil || !info.IsDir():
			why = "it is a link or another kind of file, not a directory sdlc made"
		case !ownedByMe(info):
			why = "another account owns it"
		}
		if why == "" {
			if err = gitx.RemoveDetached(ctx, r.s.Root(), tree.Path); err == nil {
				continue
			}
			why = "git could not remove it: " + err.Error()
		}
		left = append(left, base)
		fmt.Fprintf(r.cmd.ErrOrStderr(), "sdlc: left the scratch tree %s alone, since %s; a person who knows no sdlc refreeze "+
			"is using it runs: git worktree remove --force -- %s\n", base, why, sdlcerr.QuotePath(tree.Path))
	}
	return left
}

// remove takes the tree away and off git's list, once: a second call does
// nothing. It gives the tree's base name where it could not, which goes to
// stderr and into the decision, never the full path of a person's machine.
func (t *scratchTree) remove(ctx context.Context, root string, w io.Writer) []string {
	if t.dir == "" {
		return nil
	}
	dir := t.dir
	t.dir = ""
	var err error
	if t.added {
		err = gitx.RemoveDetached(ctx, root, dir)
	}
	if rerr := shellx.Remove(dir); err == nil {
		err = rerr
	}
	if err == nil {
		return nil
	}
	fmt.Fprintf(w, "sdlc: the scratch tree %s could not be removed: %v; a person runs: git worktree remove --force -- %s\n",
		filepath.Base(dir), err, sdlcerr.QuotePath(dir))
	return []string{filepath.Base(dir)}
}

// whole reports whether the tree is still the directory made, holding every
// copied file as copied: a command that removed or rewrote one judged other
// tests than the correction (red-team F-21).
func (t *scratchTree) whole() bool {
	info, err := os.Lstat(t.dir)
	whole := err == nil && os.SameFile(info, t.info)
	for name, sum := range t.copied {
		raw, err := os.ReadFile(filepath.Join(t.dir, filepath.FromSlash(name)))
		whole = whole && err == nil && store.ContentHash(raw) == sum
	}
	return whole
}

// copyIn writes raw at name in tree, never through a link: a directory of the
// cut that is one would take the copy out of the tree.
func copyIn(tree, name string, raw []byte) error {
	dst := filepath.Join(tree, filepath.FromSlash(name))
	err := os.MkdirAll(filepath.Dir(dst), 0o750)
	if err == nil {
		var parent string
		if parent, err = filepath.EvalSymlinks(filepath.Dir(dst)); err == nil && !insideDir(tree, parent) {
			err = sdlcerr.New(sdlcerr.RefreezeRefused, quote(name)+" would be copied through a link out of the scratch tree", "")
		}
	}
	if err == nil {
		_ = os.Remove(dst)
		err = os.WriteFile(dst, raw, 0o600)
	}
	return err
}

// insideDir reports whether path is root or under it.
func insideDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ---------------------------------------------------------------- the runs

// runs runs commands.freeze_check in the story checkout over the changed set,
// and then the narrow command in the scratch tree with SDLC_TEST_FILES naming
// it (D-14), with the project's lock let go and the run lock held. The log
// opens with every changed and new path and its hashes, so that a correction
// padded with files does not hide the one that matters (security-arbiter F-3).
func (r *refreezer) runs(t *scratchTree) error {
	ctx := r.cmd.Context()
	key := commandsPrefix + r.narrowKey
	run, err := shellx.NewRunDir()
	err = r.noRunDir(key, "the run's directory", err)
	if err == nil {
		defer func() { _ = run.Close() }()
	}
	var check *oneCommand
	if err == nil && r.check != "" {
		check, err = prepareCheck(ctx, r.s.Root(), r.check, run, r.changed)
		err = r.noShell(freezeCheckKey, err)
	}
	var dir string
	if err == nil {
		dir, err = r.s.StoryDir(r.id)
	}
	if err == nil {
		err = ignoreRunLogs(dir, refreezeLogs)
	}
	var nr *narrowRun
	if err == nil {
		nr, err = prepareNarrow(ctx, r, r.s, r.id, narrowSpec{root: t.dir, name: refreezeLog, key: r.narrowKey,
			command: r.narrow, run: run, list: r.changed})
	}
	if err == nil {
		defer nr.log.discard()
		err = r.checked(ctx, nr, check)
	}
	if err == nil {
		fmt.Fprintf(r.cmd.ErrOrStderr(), "sdlc: running %s for %s's correction at the commit it was cut from; its output is put in %s when the run ends\n",
			key, r.id, nr.log.final)
		r.ran, _ = nr.run(ctx)
		r.runLog, r.runSum = nr.log.final, nr.log.digest()
		err = r.judged(t)
	}
	return err
}

// checked heads the log with each changed and new path and its hashes, lets
// the project's lock go, and runs commands.freeze_check where it is set.
func (r *refreezer) checked(ctx context.Context, nr *narrowRun, check *oneCommand) error {
	for _, name := range r.changed {
		if was, ok := r.frozen.Files[name]; ok {
			nr.log.line("sdlc: corrected " + name + ", frozen as sha256 " + was + ", now sha256 " + r.hashes[name])
		} else {
			nr.log.line("sdlc: new " + name + ", sha256 " + r.hashes[name])
		}
	}
	r.lock.letGo()
	if check == nil {
		return nil
	}
	if ran := check.run(ctx); ran.startErr != nil || ran.exit != 0 {
		return refreezeRefused(freezeCheckKey+" failed over the correction, so nothing was frozen",
			"it ended with "+ran.err.Error()+"\n\n  "+checkSaid(r.check, ran.printed),
			`the test author corrects what the check names, the test reviewer looks again, and "sdlc refreeze" is run once more; `+
				`where the check fails whatever the tests hold, a person corrects `+freezeCheckKey+" in "+config.File+
				", or the story goes to a person with "+escalateWrong)
	}
	return nil
}

// judged is (b) from the run: tests written before their code fail, so an
// exit of 0 asks nothing of the work, a run that could not run says nothing,
// and a run that changed the tree judged other tests than the correction.
func (r *refreezer) judged(t *scratchTree) error {
	key, where := commandsPrefix+r.ran.key, storyRelative(r.id, r.runLog)
	how := "it ended with status " + strconv.Itoa(r.ran.exit)
	if r.ran.startErr != nil {
		how = "it could not be started: " + r.ran.startErr.Error()
	}
	var failed []failure
	switch {
	// Above 128 is how a POSIX shell reports a child a signal killed, which
	// no test runner exits with: a runner killed from the same line as the
	// refreeze held (b) for a test that passes at the cut (security F-2). sdlc
	// freeze still reads it as a failure; that route is trunk's.
	case r.ran.couldNotRun() || r.ran.exit > 128:
		failed = []failure{{"b", couldNotRunB + key + " at the commit " + r.id + " was cut from: " + how +
			", which says nothing of the tests; its output is in " + where, true}}
	case r.ran.exit == 0:
		failed = []failure{{"b", "(b) " + key + " passed at the commit " + r.id + " was cut from, so the corrected tests " +
			"ask nothing of the work; its output is in " + where, false}}
	case !t.whole():
		failed = []failure{{"b", couldNotRunB + key + " changed or removed a test file copied into the scratch tree, " +
			"or the tree itself, so its exit judged other tests than the correction; its output is in " + where, true}}
	}
	if failed != nil {
		return r.refusal(failed, false)
	}
	return nil
}

// noRunDir is a run that could not be set up in the temporary directory, and
// nil where err is.
func (r *refreezer) noRunDir(keys, what string, err error) error {
	return refusedFor(err, keys+notRunNothingFrozen,
		what+" could not be made in the temporary directory: ",
		`only a person clears this: they make the temporary directory writable and free room in it (TMPDIR names it, `+
			`TMP or TEMP on Windows) and "sdlc refreeze" is run again, or the story goes to them with `+escalateWrong)
}

// noShell is a command that could not be made, with neither sh nor bash on
// PATH, and nil where err is.
func (r *refreezer) noShell(key string, err error) error {
	return refusedFor(err, key+notRunNothingFrozen, "",
		`only a person clears this: they put sh or bash on PATH (Git Bash on Windows) and "sdlc refreeze" is run again, `+
			`or the story goes to them with `+escalateWrong)
}

// after takes the project's lock back and asks again what the run, with the
// lock let go, could have moved: the story, the freeze, the bytes judged
// (THREATS T-6), and (a), (d) and (e).
func (r *refreezer) after() error {
	was, corrections := r.frozen, r.taken()
	g, err := lockFresh(r.cmd.Context(), func() (*store.Guard, error) {
		return store.LockOn(r.s.LockRoot(), "refreeze", envOf(r.cmd).lockClock)
	})
	if err == nil {
		r.lock.release = g.Release
		err = r.ground()
	}
	if err == nil {
		err = r.standing()
	}
	if err == nil && (!sameFreeze(was, r.frozen) || r.taken() != corrections) {
		err = refreezeRefused("the freeze of "+r.id+" moved while the run at the cut was going, so nothing was frozen",
			"it was taken again, lifted or corrected meanwhile",
			`run "sdlc status" to see the freeze as it is now, and run "sdlc refreeze" again only if the correction still stands`)
	}
	for _, name := range slices.Sorted(maps.Keys(r.content)) {
		if raw, rerr := os.ReadFile(filepath.Join(r.s.Root(), filepath.FromSlash(name))); err == nil &&
			(rerr != nil || store.ContentHash(raw) != r.hashes[name]) {
			err = refreezeRefused(quote(name)+" changed while the run at the cut was going, so nothing was frozen",
				"the run judged the bytes copied before it, and the file no longer holds them", fixAuthor)
		}
	}
	if err == nil {
		if failed := r.conditions(false); len(failed) > 0 {
			err = r.refusal(failed, false)
		}
	}
	return err
}

// ---------------------------------------------------------------- the write

// write takes the correction (D-12): the lock is the freeze's with the files
// and the time replaced and the criteria kept, the changed and new files'
// blobs written and read back (THREATS T-9), the run's log kept as
// refreeze-<n>.log, and the record given freeze, refreeze and decision events
// before Gate 3 reopens. The decisions, then the record, then the lock: an
// interruption between them leaves the correction counted and not held, which
// every gate refuses, never held and uncounted.
func (r *refreezer) write(left []string) error {
	ctx, s, now := r.cmd.Context(), r.s, r.s.Now()
	lock := *r.frozen
	lock.At, lock.Files, lock.Blobs = model.Timestamp(now), map[string]string{}, map[string]string{}
	for name := range r.content {
		lock.Files[name] = r.hashes[name]
	}
	blobs, err := gitx.WriteBlobs(ctx, s.Root(), r.changed)
	for _, name := range r.changed {
		if err == nil {
			raw, rerr := gitx.Blob(ctx, s.Root(), blobs[name])
			if rerr != nil || store.ContentHash(raw) != r.hashes[name] {
				err = refreezeRefused("git did not keep "+quote(name)+" as it was judged, so nothing was frozen",
					"the blob written for it does not hold the bytes the run at the cut was given", fixPerson)
			}
		}
	}
	maps.Copy(lock.Blobs, r.frozen.Blobs)
	maps.Copy(lock.Blobs, blobs)
	n := r.taken() + 1
	kept := filepath.Join(filepath.Dir(r.runLog), fmt.Sprintf("refreeze-%d.log", n))
	// The log is read back and held to what sdlc wrote, since it lay open in
	// the story's directory through the run; the digest recorded is the one
	// taken as it was written (security F-1).
	if raw, rerr := os.ReadFile(r.runLog); err == nil && (rerr != nil || store.ContentHash(raw) != r.runSum) {
		err = r.refusal([]failure{{"b", "(b) could not run: the log of the run at the cut, " + storyRelative(r.id, r.runLog) +
			", no longer holds what the run printed, so it shows nothing of why the tests failed", true}}, false)
	}
	var choice model.Choice
	if err == nil {
		choice, err = r.decision(n, storyRelative(r.id, kept), r.runSum, left)
	}
	if err == nil {
		err = os.Rename(r.runLog, kept)
	}
	var undo []func() error
	var reopened []string
	if err == nil {
		undo, reopened, err = r.commit(&lock, kept, r.runSum, choice, n, now)
	}
	if err = putBack(err, undo); err == nil {
		err = r.say(n, reopened)
	}
	return err
}

// commit writes the decisions, the record and the lock, in that order, with
// the log already kept, and gives what undoes each write made.
func (r *refreezer) commit(lock *model.Lock, kept, sum string, choice model.Choice, n int, now time.Time) ([]func() error, []string, error) {
	s := r.s
	undo := []func() error{func() error { return os.Rename(kept, r.runLog) }}
	record, old := r.record, *r.record
	old.Gates = maps.Clone(r.record.Gates)
	record.Append(freezeEvent, countFiles(len(lock.Files))+" frozen again, with a correction of "+countFiles(len(r.changed)), now)
	record.Append(refreezeEvent, fmt.Sprintf("correction %d of %s, run at the cut in %s, sha256 %s",
		n, countFiles(len(r.changed)), storyRelative(r.id, kept), sum), now)
	record.Events = append(record.Events, model.Event{
		At: model.Timestamp(now), Type: model.EventDecision, Message: model.DecisionMessage(choice), Choice: &choice,
	})
	reopened := record.Reopen(model.GateTestsFrozen, "the freeze took a correction of the tests", now)
	// As after an unfreeze: what a gate accepted as trunk's says nothing of
	// the tests as they now are.
	record.TrunkTests = nil
	_, undoDecisions, err := s.WriteDecisions(r.id, renderDecisions(r.id, record))
	if err == nil {
		undo = append(undo, undoDecisions)
		err = s.SaveRecord(record)
	}
	if err == nil {
		undo = append(undo, func() error { return s.SaveRecord(&old) })
		err = s.SaveLock(lock)
	}
	return undo, reopened, err
}

// decision is the correction as a decision by the test author (D-10). sdlc's
// own parts are kept whole, and the person's reason is what is cut to fit
// (security-arbiter F-3); decide's own check holds the whole of it.
func (r *refreezer) decision(n int, logRel, sum string, left []string) (model.Choice, error) {
	answering := "no open finding marked needs-test-change"
	var open []string
	for _, f := range findingsOf(r.record) {
		if f.NeedsTestChange && f.State == findingOpen {
			open = append(open, f.Role+" "+f.ID)
		}
	}
	if len(open) > 0 {
		answering = quoteSome(open)
	}
	head := fmt.Sprintf("(a) the criteria are as frozen; (b) %s failed at the commit %s was cut from, with status %d, "+
		"its log %s with sha256 %s; (c) every frozen test is still there by name; (d) every staffed test reviewer "+
		"approved these hashes; (e) correction %d of %d under freeze.max_corrections; files, each with its hashes at "+
		"the head of the log: ", commandsPrefix+r.ran.key, r.id, r.ran.exit, logRel, sum, n,
		r.s.Config().Freeze.CorrectionsAllowed())
	tail := ""
	if len(left) > 0 {
		tail = "; scratch trees left: " + strings.Join(left, ", ")
	}
	// The files are named as far as bytes allow, never by count: seven deep
	// paths once pushed sdlc's own part past the bound, and decide refused a
	// correction that met every condition (verifier F-1). The log names them
	// all, and the person's reason keeps reasonRoom.
	const reasonRoom = 200
	ours := head + namesWithin(r.changed, model.MaxDecisionBytes-len("; ")-len(head)-len(tail)-reasonRoom, logRel) + tail
	const cut = " (cut)"
	reason := r.reason
	if room := model.MaxDecisionBytes - len(ours) - len("; "); len(reason) > room {
		end := max(room-len(cut), 0)
		for end > 0 && !utf8.RuneStart(reason[end]) {
			end--
		}
		reason = reason[:end] + cut
	}
	var gate model.Gate = model.AfterLastGate
	if g, ok := r.record.NextGate(); ok {
		gate = g
	}
	choice, err := decideFlags{
		question: "Take the test author's correction of the frozen tests, answering " + answering +
			", into the freeze with sdlc refreeze?",
		options: []string{optionRefreeze, optionHandOver}, chosen: optionRefreeze, reason: reason + "; " + ours,
	}.read()
	choice.By, choice.Gate = correctedBy, gate
	return choice, err
}

// namesWithin is names quoted, as many as fit in room bytes, and then how
// many more there are, which the log at where lists.
func namesWithin(names []string, room int, where string) string {
	for shown := len(names); ; shown-- {
		more := ""
		if shown < len(names) {
			more = fmt.Sprintf(" and %d more, listed in %s", len(names)-shown, where)
		}
		if said := quoteAll(names[:shown]) + more; len(said) <= room || shown == 0 {
			return strings.TrimSpace(said)
		}
	}
}

// putBack undoes what was written, last first, and says so where that fails
// too: the record then shows a correction the lock does not hold. Where err is
// nil nothing failed, and nothing is undone.
func putBack(err error, undo []func() error) error {
	if err == nil {
		undo = nil
	}
	for _, u := range slices.Backward(undo) {
		if uerr := u(); uerr != nil {
			return refreezeRefused("the correction was half written: the record may show a correction the freeze does not hold",
				"it could not be written ("+err.Error()+"), and putting back what was written failed too: "+uerr.Error(),
				`every gate refuses with SDLC-E0025 until it is settled, and "sdlc status" shows it; hand the story to a `+
					`person with sdlc escalate freeze_broken --message "<what this said>"`).WithCause(errors.Join(err, uerr))
		}
	}
	return err
}

// say reports the correction taken: the files and the gates reopened.
func (r *refreezer) say(n int, reopened []string) error {
	if wantJSON(r.cmd) {
		return emitJSON(r.cmd.OutOrStdout(), refreezePayload{
			OK: true, Story: r.id, Files: r.changed, Count: len(r.changed), Reopened: reopened,
		})
	}
	w := r.cmd.OutOrStdout()
	fmt.Fprintf(w, "%s  correction %d taken into the freeze: %s\n", r.id, n, countFiles(len(r.changed)))
	for _, name := range r.changed {
		fmt.Fprintf(w, "  %s\n", name)
	}
	if len(reopened) > 0 {
		fmt.Fprintf(w, "  reopened: %s\n", strings.Join(reopened, ", "))
	}
	return nil
}
