package cli

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/shellx"
	"github.com/bbsnly/sdlc/internal/store"
)

const (
	// freezeCheckKey is how a refusal and the record name the check. Its text can
	// hold a token, and a record is committed.
	freezeCheckKey = commandsPrefix + "freeze_check"
	// freezeFilesVariable is what the check is handed: the test files that are
	// new or changed, one to a line.
	freezeFilesVariable = "SDLC_FREEZE_FILES"
	// freezeCheckBytes bounds what a failed check puts into a refusal. A linter's
	// last forty lines are a few kilobytes; one line as long as a minified file
	// would otherwise fill the session.
	freezeCheckBytes = 16 << 10
	freezeCheckLines = 40
	// notRunNothingFrozen follows the command that could not be run.
	notRunNothingFrozen = " could not be run, so nothing was frozen"
)

// vetting is whether this freeze still has a check to run: one is configured,
// and the freeze has not already been through it.
func (f *freezer) vetting() bool { return f.check != "" && !f.passed }

// vet runs what the freeze runs before it is taken, over the files it is about
// to hold: commands.freeze_check, and on a first freeze the narrow run of the
// new and changed tests (PLAN D8). The freeze is taken only where the check
// passes and the narrow run fails, as tests written before their code do, or
// passes after a person's unfreeze that came after the implementation gate
// (refuseAHollowRun, latefreeze.go), and neither changed a test file it was
// given. A test file the check creates is
// refused at the freeze too, since the second pass lists the tests again; one
// the narrow run alone creates is not, since that pass keeps the first
// listing, and from Gate 3 on the tests_frozen gate and each one after it
// refuse it as a test the freeze does not hold (SDLC-E0043). Its result is the
// result of the whole command.
//
// The project's lock is let go while they run, as it is for the landing's
// commands: a linter or a test run can take longer than any other command
// waits for the lock. So the world can move meanwhile, and nothing the first
// pass asked is trusted after it. The second pass is the whole freeze again
// from the top, with passed set so that it does not come back here.
func (f *freezer) vet(id string, extending bool, before map[string]string) error {
	// A check or a run that runs `sdlc freeze` would start them again with
	// the lock let go and no time limit, to any depth.
	if slices.ContainsFunc(os.Environ(), isFreezeFiles) || slices.ContainsFunc(os.Environ(), isRunDirVar) {
		return f.nested()
	}
	record, err := f.s.Record(id)
	if err != nil {
		return err
	}
	list, fellBack := f.newOrChanged(record, before)
	f.newer, f.newerKnown = list, !fellBack
	// After a person's unfreeze the narrow run takes only the tests added or
	// changed since the freeze they lifted (US-178 AC-1); the check keeps the
	// list since the cut. Without the lifted files, it runs that list too.
	tests, testsFellBack := list, fellBack
	if at, _ := lateFreeze(record); at >= 0 && len(record.LiftedFreeze) > 0 {
		tests, testsFellBack = changedSinceLifted(record.LiftedFreeze, before, list), false
	}
	narrow := f.narrow
	if extending || len(tests) == 0 {
		// An addition to a freeze keeps the check alone (ANALYSIS 3.2), and
		// with nothing new or changed there is nothing to run.
		narrow = ""
	}
	if f.check == "" && narrow == "" {
		return f.frozenWithNothingToRun(id, before)
	}
	// One name to a line cannot carry a name with a line break in it, nor one
	// a reader such as Python's splitlines splits at: it would arrive as two
	// names, neither of them real.
	if bad := refusedNames(list, breaksALine); len(bad) > 0 {
		return f.lineInName(bad)
	}
	held, err := f.s.LockRun(id, store.RunFreeze)
	if err != nil {
		return err
	}
	defer held.Release()
	f.keys = f.runKeys(narrow)
	if err := f.runCommands(id, list, tests, narrow, testsFellBack); err != nil {
		return err
	}
	if err := f.retake(before); err != nil {
		return err
	}
	f.passed, f.id, f.extending, f.judged = true, id, extending, before
	return f.take()
}

// frozenWithNothingToRun takes the freeze where neither the check nor the
// narrow run has anything to run.
func (f *freezer) frozenWithNothingToRun(id string, before map[string]string) error {
	if err := f.saveFirstLock(id, before); err != nil {
		return err
	}
	return f.sayFrozen(id, slices.Sorted(maps.Keys(before)), nil)
}

// freezeCommands are the freeze's two commands, made before the lock is let
// go.
type freezeCommands struct {
	check *oneCommand
	tests *narrowRun
}

// runCommands runs the check and then the narrow run, with the project's
// lock let go, and keeps the narrow run for the record: the check over list,
// the narrow run over tests.
func (f *freezer) runCommands(id string, list, tests []string, narrow string, fellBack bool) error {
	ctx := f.cmd.Context()
	var tree string
	var err error
	if narrow != "" {
		if tree, err = f.s.ReviewSubject(ctx); err != nil {
			return err
		}
	}
	run, err := shellx.NewRunDir()
	if err != nil {
		return f.noRunDir(f.keys, "the run's directory", err)
	}
	defer func() { _ = run.Close() }()
	fc, err := f.prepareCommands(ctx, id, run, list, tests, narrow)
	if err != nil {
		return err
	}
	if fc.tests != nil {
		defer fc.tests.log.discard()
	}

	f.lock.letGo()
	// A run that did not end as the freeze needs takes no lock back. The lock
	// was retaken here straight after the run once, and a Ctrl-C that landed on
	// that gap left it behind: the interrupt handler had already looked for a
	// lock held and found none, so the next write failed with SDLC-E0006 until
	// the lock went stale.
	if fc.check != nil {
		// How the check ended, not what it left holding its output: a pass
		// with a daemon behind it is still a pass.
		if ran := fc.check.run(ctx); ran.startErr != nil || ran.exit != 0 {
			return f.failed(ran.err, ran.printed)
		}
	}
	if fc.tests != nil {
		return f.runNarrow(ctx, id, fc, tree, tests, fellBack)
	}
	return nil
}

// prepareCommands makes the freeze's commands while the lock is still held:
// with no shell nothing has been let go. The check gets one writer for both
// streams, so that they keep the order they were written in.
func (f *freezer) prepareCommands(ctx context.Context, id string, run *shellx.RunDir, list, tests []string,
	narrow string) (freezeCommands, error) {
	var fc freezeCommands
	var err error
	if f.check != "" {
		if fc.check, err = prepareCheck(ctx, f.s.Root(), f.check, run, list); err != nil {
			return fc, f.noShell(freezeCheckKey, err)
		}
	}
	if narrow == "" {
		return fc, nil
	}
	fc.tests, err = prepareNarrow(ctx, f, f.s, id, narrowSpec{root: f.s.Root(), name: freezeLog, key: f.narrowKey,
		command: narrow, run: run, list: tests})
	return fc, err
}

// runNarrow runs the new and changed tests, and refuses where they could not
// run. Tests written before their code fail; a run that passed is kept, and
// refuseAHollowRun judges it under the lock taken back, since a person's stop
// and a fresh start can land while the lock is let go, and change what the
// record says of it.
func (f *freezer) runNarrow(ctx context.Context, id string, fc freezeCommands, tree string, tests []string, fellBack bool) error {
	key := commandsPrefix + f.narrowKey
	fmt.Fprintf(f.cmd.ErrOrStderr(), "sdlc: running %s for %s's freeze in %s; its output is put in %s when the run ends\n",
		key, id, f.s.Root(), fc.tests.log.final)
	ran, file := fc.tests.run(ctx)
	if ran.couldNotRun() {
		return f.narrowCouldNotRun(key, ran, file)
	}
	f.ran = &model.FreezeRun{CommandRun: model.CommandRun{Name: key, Exit: ran.exit,
		DurationMS: ran.duration.Milliseconds(), Digest: commandDigest(f.p.Config, f.narrowKey)}, TreeHash: tree}
	f.ranLog, f.fellBack = file, fellBack
	if ran.exit == 0 {
		f.passing, f.passedOver = &ran, tests
	}
	return nil
}

// ---------------------------------------------------------------- the shared run

// The narrow run and the check, as sdlc freeze and sdlc refreeze both run
// them (D-1, D-17). One core keeps the two from drifting: the first plan of
// refreeze called the free functions and dropped the guard on a name with a
// line break, which sat in a method of the freezer.

// runRefusals words the two ways a run cannot be made, each in its caller's
// own refusal: the freezer's under SDLC-E0085, refreeze's under SDLC-E0097.
// Each gives nil for a nil err, so that a step's outcome is handed through
// whether it failed or not.
type runRefusals interface {
	noRunDir(keys, what string, err error) error
	noShell(key string, err error) error
}

// refusedNames is the names of list that refused holds: a name a run cannot
// be handed one to a line. sdlc freeze passes breaksALine, so that it accepts
// and refuses the names it always has; sdlc refreeze adds hiddenText, since
// only it writes the names into a decision a person reads.
func refusedNames(list []string, refused func(string) bool) []string {
	return slices.DeleteFunc(slices.Clone(list), func(n string) bool { return !refused(n) })
}

// prepareCheck makes commands.freeze_check, to run from root over list, which
// it is handed as SDLC_FREEZE_FILES. Both streams go to one writer, so that
// they keep the order they were written in.
func prepareCheck(ctx context.Context, root, command string, run *shellx.RunDir, list []string) (*oneCommand, error) {
	check, err := prepareOne(ctx, root, "freeze_check", command, run, printing{keep: freezeCheckBytes},
		freezeFilesVariable+"="+strings.Join(list, "\n"))
	if err != nil {
		return nil, err
	}
	return check.inOrder(), nil
}

// narrowRun is the narrow run of a list of test files, made and not yet run,
// and the output file in the story's directory that keeps what it prints.
type narrowRun struct {
	tests *oneCommand
	log   *outputFile
}

// narrowSpec is what a narrow run is made from: command, the commands.<key>,
// to run from root; the run's directory and the list of test files; and the
// name of the output file.
type narrowSpec struct {
	root, name, key, command string
	run                      *shellx.RunDir
	list                     []string
}

// prepareNarrow makes the narrow run while the caller still holds the
// project's lock: list is written in run as SDLC_TEST_FILES, the output file
// name is opened in id's directory, and command, the commands.<key>, is made
// to run from root.
func prepareNarrow(ctx context.Context, r runRefusals, s *store.Store, id string, spec narrowSpec) (*narrowRun, error) {
	root, name, key, command, run, list := spec.root, spec.name, spec.key, spec.command, spec.run, spec.list
	err := r.noRunDir(commandsPrefix+key, "the list of test files it is handed as $"+shellx.TestFilesVar, run.ListTests(list))
	var dir string
	if err == nil {
		dir, err = s.StoryDir(id)
	}
	var log *outputFile
	if err == nil {
		log, err = openOutputFile(dir, name)
	}
	var tests *oneCommand
	if err == nil {
		tests, err = prepareOne(ctx, root, key, command, run, printing{out: log, keep: gateTailBytes})
		if err != nil {
			log.discard()
		}
		err = r.noShell(commandsPrefix+key, err)
	}
	// A caller reads the run only where err is nil.
	return &narrowRun{tests: tests, log: log}, err
}

// run runs the tests to their end between two lines of sdlc's own, puts the
// output file at its name, and gives how the run ended with the path a
// refusal names the file by. Tests written before their code fail, so an exit
// of 0 is a pass the caller refuses, and couldNotRun one that says nothing of
// the tests.
func (n *narrowRun) run(ctx context.Context) (ranCommand, string) {
	key := commandsPrefix + n.tests.key
	n.log.line("sdlc: " + key)
	ran := n.tests.run(ctx)
	n.log.line(fmt.Sprintf("sdlc: %s, exit %d, %s", key, ran.exit, humanTime(ran.duration)))
	shown, said := n.log.place()
	return ran, shown + said
}

// retake takes the project's lock back after the run, and refuses a check
// that changed a test file.
func (f *freezer) retake(before map[string]string) error {
	g, err := lockFresh(f.cmd.Context(), func() (*store.Guard, error) {
		return store.LockOn(f.s.LockRoot(), "freeze", envOf(f.cmd).lockClock)
	})
	if err != nil {
		return err
	}
	f.lock.release = g.Release
	if f.check == "" {
		return nil
	}
	changed, err := f.changedByCheck(before)
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return f.changed(freezeCheckKey, changed)
	}
	return nil
}

// breaksALine reports a name that one name to a line cannot carry: a C0
// control character, a line feed and a carriage return among them, DEL, the
// next-line character U+0085, or the separators U+2028 and U+2029 (security
// F-8, red-team F-7). A tab is kept: no reader splits a line at it, and git
// allows it in a name the check has always been handed as it is.
func breaksALine(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool {
		return r < 0x20 && r != '\t' || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029
	})
}

// isFreezeFiles is whether an entry of the environment sets the variable the
// check is handed, compared as Windows compares names.
func isFreezeFiles(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return strings.EqualFold(name, freezeFilesVariable)
}

// newOrChanged is the files of before that are new or changed since the story's
// base, sorted: the cut it was branched from, else the base its record holds. A
// base git cannot read, or none, cannot say what changed, so every file is listed,
// and fellBack says so: the check sees more, never less.
func (f *freezer) newOrChanged(record *model.Record, before map[string]string) (list []string, fellBack bool) {
	names := slices.Sorted(maps.Keys(before))
	touched, known := touchedSince(f.cmd.Context(), f.s.Root(), cmp.Or(record.Cut, record.Base))
	if !known {
		return names, true
	}
	return slices.DeleteFunc(names, func(n string) bool { return !slices.Contains(touched, n) }), false
}

// touchedSince is every path committed since base, plus every one staged,
// changed in the working tree or not yet tracked, and whether git could say. A
// file deleted or renamed away is among them by its old name, which is no file
// the freeze holds.
func touchedSince(ctx context.Context, root, base string) ([]string, bool) {
	head, headErr := gitx.Head(ctx, root)
	changed, changedErr := gitx.ChangedBetween(ctx, root, base, head)
	dirty, dirtyErr := gitx.Uncommitted(ctx, root, true)
	return append(changed, dirty...), cmp.Or(headErr, changedErr, dirtyErr) == nil
}

// changedByCheck is each test file, of those the freeze was about to hold and
// those there are now, that the check rewrote, deleted or created. Judgement is
// by content: one it touched or put back is not changed.
func (f *freezer) changedByCheck(before map[string]string) ([]string, error) {
	now, err := findTests(f.cmd, f.p, f.s)
	if err != nil {
		return nil, err
	}
	names := slices.Concat(now, slices.Collect(maps.Keys(before)))
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(name string) bool {
		sum, err := f.s.HashFile(name)
		return err == nil && sum == before[name]
	}), nil
}

// lastLines is the last n lines of text.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], "\n")
}

// ---------------------------------------------------------------- the refusals

// refuse is a refusal of the freeze check, whose code is the same for each state
// and whose fix is not: a test author whose file fails and a person without a
// shell are not told the same thing.
func refuse(what, why, fix string) *sdlcerr.Error {
	return sdlcerr.New(sdlcerr.FreezeCheckRefused, what, why).WithFix(fix)
}

// failed is a check that did not pass. What it printed is set apart under a line
// of its own, after everything sdlc says, so that none of it can pass for the
// refusal's own words.
func (f *freezer) failed(runErr error, printed string) error {
	return refuse(freezeCheckKey+" failed, so nothing was frozen",
		"it ended with "+runErr.Error()+"\n\n  "+checkSaid(f.check, printed),
		`the test author corrects the files the check names and runs "sdlc freeze" again, and nobody needs a person `+
			`for this; but if the output says a program was not found or could not be started, the check fails `+
			`whatever the tests hold, or it fails only because a test names code that is not written yet `+
			`("undefined: X"), the author stops and does not change a test to clear it: a person installs the `+
			`program, settles the test, corrects `+freezeCheckKey+" in "+config.File+
			`, or shortens the list of test files if the output says the argument list is too long `+
			`("sdlc doctor" looks up the first word of each simple command as its scanner reads them, so it can `+
			`miss a program in a compound command, and it cannot see the programs a script calls)`)
}

// checkSaid is what a failed check printed, as a refusal of sdlc freeze or
// sdlc refreeze gives it: its last lines, set apart.
func checkSaid(check, printed string) string {
	// A command that does not parse is quoted back by the shell, and its text
	// can hold a token. A one-word command is left alone: it would turn a file
	// name that contains it into a name that does not exist.
	if len(strings.Fields(check)) > 1 {
		printed = shellx.Tail(strings.ReplaceAll(printed, check, freezeCheckKey), freezeCheckBytes)
	}
	if printed == "" {
		return freezeCheckKey + " printed nothing"
	}
	return freezeCheckKey + " printed (last 40 lines):\n" + setApart(lastLines(printed, freezeCheckLines))
}

// changed is a check or a run that left test files other than it found.
func (f *freezer) changed(key string, names []string) error {
	return refuse(key+" changed test files, so nothing was frozen",
		"it left "+countFiles(len(names))+" different from what it judged: "+quoteSome(names),
		`the test author looks at what the check changed: a change to a file not yet frozen is kept if it is `+
			`right, and "sdlc freeze" is run again, which judges the files as they now are; a change to a frozen `+
			`test is not kept, and the hook refuses the author's edit, so the author stops and a person restores `+
			`it or lifts the freeze. A check that rewrites a test file on every run cannot be cleared by `+
			"correcting tests, so a person changes "+freezeCheckKey+" in "+config.File)
}

func (f *freezer) lineInName(names []string) error {
	return refuse("a test file's name holds a line break or a character a reader splits lines at, so nothing was frozen",
		freezeFilesVariable+" and "+shellx.TestFilesVar+" list one name to a line, so "+quoteSome(names)+
			" would arrive as two names, neither of them real, and the freeze would hold a file the check or the run "+
			"never saw; a control character other than a tab, DEL, U+0085, U+2028 and U+2029 are refused",
		`rename it ("git mv") and run "sdlc freeze" again`)
}

// narrowPassed is a narrow run that passed where no person's late unfreeze
// lets it through: tests that pass before the code they test exists test
// nothing.
func (f *freezer) narrowPassed(key string, ran ranCommand, file string) error {
	return refuse(key+" passed over the new and changed tests, so nothing was frozen",
		"a test written before its code fails until the code exists, and these passed, so they test nothing yet; "+
			"everything it printed is in "+file+printedTail(&ran),
		`the test author makes each new test fail for the reason it is there, against the code as it is now, and runs `+
			`"sdlc freeze" again. A passing run is frozen only where a person's unfreeze came after the implementation `+
			`gate was recorded, as a pass or a fail, since rows added after the code cannot be seen to fail. Where the `+
			`code is written and the unfreeze came first, no test change clears this, and a person takes it from here: `+
			`record "sdlc gate implementation fail --note <why>", put the test files back as the lifted freeze held `+
			`them and move aside any added since, run "sdlc freeze" (where a test reviewer is staffed, it reviews the `+
			`tests as they are first), lift it again with "sdlc unfreeze", and have the tests corrected once more. `+
			`Where `+key+` runs tests other than the ones listed in $`+
			shellx.TestFilesVar+`, a person corrects it in `+config.File)
}

// narrowCouldNotRun is a narrow run that says nothing of the tests: it never
// started, a signal ended it, or the shell answered 126 or 127.
func (f *freezer) narrowCouldNotRun(key string, ran ranCommand, file string) error {
	why := "it ended with status " + strconv.Itoa(ran.exit)
	if ran.startErr != nil {
		why = "it could not be started: " + ran.startErr.Error()
	}
	return refuse(key+notRunNothingFrozen,
		why+", which says nothing of the tests, so it is not taken for tests that fail; everything it printed is in "+
			file+printedTail(&ran),
		`a person puts the program, the shell or `+key+` in `+config.File+` right, and "sdlc freeze" is run again; `+
			`the test author does not change a test to clear it`)
}

// runKeys names the commands this freeze runs: the check, the narrow run, or
// both, in the order they run.
func (f *freezer) runKeys(narrow string) string {
	var keys []string
	if f.check != "" {
		keys = append(keys, freezeCheckKey)
	}
	if narrow != "" {
		keys = append(keys, commandsPrefix+f.narrowKey)
	}
	return strings.Join(keys, " and ")
}

// noShell is a command that could not be made because neither sh nor bash is
// on PATH, the one cause shellx.Command has.
func (f *freezer) noShell(key string, err error) error {
	if err == nil {
		return nil
	}
	return refuse(key+notRunNothingFrozen, err.Error(),
		`a person puts sh or bash on PATH (Git Bash on Windows), and "sdlc freeze" is run again`).WithCause(err)
}

// noRunDir is a run that could not be set up in the temporary directory,
// where its directory and the list of test files are written. Named as no
// shell on PATH, it sent a person to install one when the temporary directory
// was full or not writable (code review, code-reviewer F-1).
func (f *freezer) noRunDir(keys, what string, err error) error {
	if err == nil {
		return nil
	}
	return refuse(keys+notRunNothingFrozen,
		what+" could not be made in the temporary directory: "+err.Error(),
		`a person makes the temporary directory writable and frees room in it (TMPDIR names it, TMP or TEMP on `+
			`Windows), and "sdlc freeze" is run again; the test author does not change a test to clear it`).WithCause(err)
}

// moved is a freeze whose story or freeze changed while its commands ran.
func (f *freezer) moved(now string) error {
	return refuse(f.keys+" ran while the freeze moved, so nothing was frozen",
		"the run was for "+f.id+", and when it ended the story being worked on was "+now+
			"; if both are one story, the freeze that stood when it began has been lifted",
		`run "sdlc status" to see which story is being worked on and whether its tests are frozen, `+
			`and run "sdlc freeze" again only if that is the story meant`)
}

func (f *freezer) nested() error {
	return refuse("sdlc freeze would start a freeze inside a run of the commands, so nothing was frozen",
		freezeFilesVariable+" or "+shellx.RunDirVar+" is already set, which is what a command sdlc runs is given, "+
			"so this freeze is running inside one and would start the run again with the project's lock let go",
		`a person removes "sdlc freeze" from `+freezeCheckKey+`, the command run or the script it runs, and whoever exported `+
			freezeFilesVariable+" or "+shellx.RunDirVar+` unsets it; then "sdlc freeze" is run again`)
}
