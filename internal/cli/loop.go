package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/scaffold"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
	"github.com/bbsnly/sdlc/internal/trace"
)

const securityFlag = "security-sensitive"

// realRunFlag is Gate 2's answer to whether a person must run the landed story
// for real (US-137 AC-4).
const realRunFlag = "real-run"

// ---------------------------------------------------------------- start

type startPayload struct {
	OK     bool   `json:"ok"`
	Story  string `json:"story"`
	Title  string `json:"title"`
	Resume bool   `json:"resume"`
	// NextGate is the gate to work now. A resumed story has passed some gates
	// already, and a session told only that it resumed starts again at Gate 1.
	NextGate string `json:"next_gate,omitempty"`
	// Session is the Claude Code session this start ran in and recorded as the
	// one working the story, and empty when it ran in none. The hook holds only
	// that session to the loop's rules, so a runbook that finds it empty has
	// nothing enforcing anything, and stops.
	Session string `json:"session"`
	// Worktree and Branch are the story's own worktree and its branch, where
	// the checkout the story is held by is one; Main is then the main
	// checkout, where the backlog and the story's record are kept. A story
	// held anywhere else has none of the three.
	Worktree string `json:"worktree,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Main     string `json:"main,omitempty"`
}

func newStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start [STORY]",
		Short: "Begin an iteration on the next story, or on the one you name",
		Long: "start marks a story as the one being worked on. Everything the loop does\n" +
			"afterwards -- gates, hooks, the record it keeps -- is about that story.\n\n" +
			"With no argument it takes the next runnable story: one already under way\n" +
			"if there is one, otherwise the highest-priority story marked ready whose\n" +
			"dependencies are done. It never takes a todo story: name one to start it.\n" +
			"Running it again on the same story is safe and changes nothing.",
		Example: "  sdlc start\n  sdlc start AUTH-3",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asked := ""
			if len(args) == 1 {
				asked = args[0]
			}
			said := &startSaid{}
			err := runStart(cmd, asked, said)
			// Once start knows where it went on to, if anywhere. A refusal is
			// printed after the command returns, so this still comes first.
			notePassedOver(cmd.ErrOrStderr(), said)
			removeDroppedAfterStart(cmd, said)
			if err == nil && said.went != "" {
				ignoreTraces(cmd, said.went)
			}
			return err
		},
	}
}

// ignoreTraces writes .sdlc/.gitignore where a project initialised before
// there were traces has none: with worktrees off, a trace not ignored is an
// untracked file the commit gate meets on every story for good. It is written
// in the checkout that holds the story's records, where the trace is. A
// failure is a debug line: start's output and exit code are API.
func ignoreTraces(cmd *cobra.Command, id string) {
	s, _, err := openStore(cmd)
	var dir string
	if err == nil {
		dir, err = s.StoryDir(id)
	}
	if err == nil {
		// StoryDir is <checkout>/.sdlc/stories/<ID>, so the checkout is three
		// levels above it, as the trace writer finds it (trace.inCheckout).
		err = scaffold.IgnoreTraces(filepath.Dir(filepath.Dir(filepath.Dir(dir))))
	}
	if err != nil {
		slog.Debug("start: .sdlc/.gitignore was not written", "err", pathless(err))
	}
}

// runStart is start: in a worktree of the story's own where git.worktrees is
// on in this checkout, and in this checkout, as the released tool did,
// where it is off.
func runStart(cmd *cobra.Command, asked string, said *startSaid) error {
	// A store that will not open is said by the start below that opens it.
	if s, _, err := openStore(cmd); err == nil {
		if s.Config().Git.WorktreesOn() {
			return startInWorktree(cmd, asked, said)
		}
		slog.Debug("start begins new work in this checkout: git.worktrees is false")
	}
	// Decided under the lock first: a story that is picked up is picked up
	// there, its files read once. Only new work comes back out, for trunk to
	// be checked outside the lock, and start then decides once more: the
	// decision was once made outside the lock as well, to save taking it, and
	// the files read for it had to be read again under it (US-129, AC-4 and
	// AC-5).
	// Checked before the wait for a held lock, trunk is not checked again
	// after it: it is the same trunk, and the smoke is the project's own
	// command.
	checked := false
	trunk := func(s *store.Store, _ startPlan) error {
		if err := checkTrunk(cmd, s, len(said.passed) > 0); err != nil {
			return err
		}
		checked = true
		return nil
	}
	if _, unchecked, err := startLocked(cmd, asked, false, said, trunk); err != nil || !unchecked {
		return err
	}
	if !checked {
		if err := checkTrunkForNewWork(cmd, said); err != nil {
			return err
		}
	}
	_, _, err := startLocked(cmd, asked, true, said, trunk)
	return err
}

// startLocked is start under the repository's lock. It does nothing and says so
// when the story it would begin is new and trunk has not been checked for it:
// the check runs the project's own command, and is never run holding the lock.
// The plan is what it decided, for the caller that goes on outside the lock.
//
// trunk is the path's own check of trunk for new work, run before the wait
// for a lock another command holds (below), and otherwise outside the lock by
// the caller, as checked says. It changes nothing of what the lock decides:
// new work comes back out as unchecked all the same, for the caller to make
// what it makes outside the lock (two starts at one moment each began the
// story in the main checkout when it did not; the e2e AC-8 row).
func startLocked(cmd *cobra.Command, asked string, checked bool, said *startSaid,
	trunk func(s *store.Store, plan startPlan) error) (plan startPlan, unchecked bool, err error) {
	s, _, unlock, err := openStoreLocking(cmd, func(s *store.Store) error {
		// Another command holds the lock: every refusal start gave before the
		// lock at the base is given now, in its words, rather than the lock's
		// after the wait -- held by another checkout or session, finished,
		// waiting on a person, and for new work trunk's: not on it, uncommitted
		// work, behind the remote, a failed smoke (US-129 verification 3). A
		// named story that is not runnable is refused under the lock, after
		// trunk, as it always was.
		plan, err := decideStart(s, asked, s.CommandSession())
		said.passed = plan.passedOver
		if plan.raced {
			// Read while the start holding the lock was claiming the story
			// this one picked: refused here, a bare start lost a story it
			// passes over under the lock (the e2e AC-4 row, CI run
			// 45265124445). The lock decides.
			return nil
		}
		if err != nil || !plan.fresh || checked {
			return err
		}
		return trunk(s, plan)
	})
	if err != nil {
		return startPlan{}, false, err
	}
	defer unlock()

	plan, err = decideStart(s, asked, s.CommandSession())
	said.passed = plan.passedOver
	if err == nil && plan.refused == nil {
		said.dropped = droppedWithSandboxes(s)
	}
	switch {
	case err != nil:
		return plan, false, err
	case plan.fresh && !checked:
		return plan, true, nil
	case plan.refused != nil:
		return plan, false, plan.refused
	}
	// The iteration's own files go to the checkout that holds the story: the
	// story's worktree, where the plan names it, or this checkout. The backlog
	// and the record are the repository's, and go through this store.
	target := s
	if plan.at != "" {
		if target, err = s.At(plan.at); err != nil {
			return plan, false, err
		}
	}
	if plan.running {
		return plan, false, carryOnStory(cmd, target, plan, said)
	}
	return plan, false, beginIteration(cmd, s, target, plan, said)
}

// carryOnStory picks up an iteration that is already running in the target.
func carryOnStory(cmd *cobra.Command, target *store.Store, plan startPlan, said *startSaid) error {
	// Picked up in another session, the story is that session's now.
	was, _ := target.WorkingSession()
	session, err := target.BindSession(true)
	if err != nil {
		return err
	}
	if session != "" && was != "" && was != session {
		slog.Debug("start took the story over from the session working it",
			"story", plan.id, "checkout", target.Root(), "from", was, "to", session)
	}
	if err := target.Claim(plan.id); err != nil {
		return err
	}
	said.went = plan.id
	return reportStart(cmd, target, plan.id, true, session, plan.at != "")
}

// startingRecord is the record an iteration begins with. The maturity is read
// once, when the story has no record yet, and is the record's from then on: a
// backlog edited after the start, or a record that lost the field, never
// changes how hard the story is worked (AC-2). Both ways a story starts, in
// place and in its own worktree, take it from here.
func startingRecord(s *store.Store, id string) (*model.Record, error) {
	stored := s.RecordStored(id)
	record, err := s.Record(id)
	if err != nil || stored {
		return record, err
	}
	story, _, err := s.Story(id)
	if err != nil {
		return nil, err
	}
	record.Maturity = string(cmp.Or(story.Maturity, s.Config().Backlog.Maturity()))
	return record, nil
}

// beginIteration starts an iteration on the story the plan names, or picks it
// up again.
func beginIteration(cmd *cobra.Command, s, target *store.Store, plan startPlan, said *startSaid) error {
	id := plan.id
	// A story that is already in progress is being picked up again, whether
	// or not the iteration that started it is still running.
	resume := !plan.fresh
	// Picking a story up again is the no-op the help promises it is:
	// SetStoryStatus writes nothing when the status is already the one asked
	// for, which keeps a resume out of the tree the reviewers were stamped
	// against.
	if err := s.SetStoryStatus(id, model.StatusInProgress); err != nil {
		return err
	}
	if err := target.SetActive(id); err != nil {
		return err
	}
	session, err := target.BindSession(false)
	if err != nil {
		return err
	}

	record, err := startingRecord(s, id)
	if err != nil {
		return err
	}
	released := releasedSinceStart(record)
	// Where trunk is now is where this iteration's work starts from. Outside a
	// repository there is no trunk to hold it to.
	if head, err := gitx.Head(cmd.Context(), target.Root()); err == nil {
		record.Base = head
	}
	// Not on a resume: what the story's bookkeeper stored is still its own.
	if plan.fresh {
		withdrawMap(s, record, id, "the story was begun afresh")
	}
	appendStart(record, plan.fresh, s.Now())
	if err := s.SaveRecord(record); err != nil {
		return err
	}
	// Last, so that a start killed before it leaves a story in progress,
	// which the next start in any checkout picks up first.
	if err := target.Claim(id); err != nil {
		return err
	}
	if released {
		noteRelease(cmd.ErrOrStderr(), target, id)
	}
	said.went = id
	return reportStart(cmd, target, id, resume, session, plan.at != "")
}

// refuseIfNotRunnable holds a story named to `sdlc start` to what picking one
// would. Naming a story chooses it over the priority order; it did not mean
// starting one that was dropped, blocked, marked done, or waiting on a story
// that is not done -- and all four started without a word.
func refuseIfNotRunnable(b *model.Backlog, story *model.Story) error {
	id := story.ID
	switch story.Status {
	case model.StatusDropped:
		return sdlcerr.New(sdlcerr.NoRunnableStory,
			quote(id)+" is dropped",
			"the backlog marks it dropped, and nobody is coming back to a dropped story").
			WithFix("set its status to ready in the backlog if it is wanted after all")
	case model.StatusBlocked:
		return sdlcerr.New(sdlcerr.NoRunnableStory,
			quote(id)+" is blocked",
			"the backlog marks it blocked, so something has to change before it can be worked").
			WithFix("set its status back to ready once what blocked it is dealt with")
	case model.StatusDone:
		return sdlcerr.New(sdlcerr.NoRunnableStory,
			quote(id)+" is marked done",
			"the backlog says it is finished, though its gate record does not").
			WithFix("set its status back to ready in the backlog if the work is not finished")
	case model.StatusTodo, model.StatusReady, model.StatusInProgress, model.StatusAwaitingHuman:
		// Runnable by status; what it waits on is checked below.
	}
	blocked := b.BlockedBy(story)
	if len(blocked) == 0 {
		return nil
	}
	refusal := sdlcerr.New(sdlcerr.NoRunnableStory,
		quote(id)+" waits on "+strings.Join(b.Waiting(story), ", "),
		"a story starts once every story in its depends_on is done")
	if b.NeverDone(story) {
		return refusal.WithFix("take the dropped or missing story out of " + id + "'s depends_on " +
			"-- it will never be done, so nothing else unblocks this one")
	}
	return refusal.WithFix("finish " + strings.Join(blocked, ", ") + " first, or take " +
		plural(len(blocked), "it", "them") + " out of " + id + "'s depends_on")
}

// resuming is whether starting a story in this status picks it up again rather
// than beginning it.
func resuming(status model.Status) bool {
	return status == model.StatusInProgress || status == model.StatusAwaitingHuman
}

// refuseIfFinished stops a story whose gates have all passed from being put
// back to work by starting it. Without this, `sdlc start US-001` would reset a
// finished story to in_progress with nothing on the record saying why, and the
// loop would work it a second time -- which is the thing the gate record was
// made the authority on status to prevent.
//
// The way back in is a gate recorded as failed, so that reopening is a decision
// somebody made and not a side effect of a command.
//
// It returns the concrete type so that a caller can aim the fix at its own
// case; nothing assigns the result to an error before checking it for nil.
func refuseIfFinished(s *store.Store, id string) (*sdlcerr.Error, error) {
	record, err := s.Record(id)
	if err != nil {
		return nil, err
	}
	if _, remaining := record.NextGate(); remaining {
		return nil, nil //nolint:nilnil // nil, nil is the documented "not finished": every caller tests the refusal for nil
	}
	// The story is named: no iteration runs when this refuses a start, and a
	// gate recorded without --story is refused for that, which sent whoever
	// followed the fix back to start and round again.
	return sdlcerr.New(sdlcerr.StoryAlreadyFinished,
		quote(id)+" is finished",
		"every gate on it has passed, so starting it would put work that is "+
			"already done back in progress").
		WithFix(`record a gate as failed to reopen it -- "sdlc gate code_review fail --story ` + id +
			` --note ..." says on the record why the work came back`), nil
}

// nextRunnable picks the story to work on, and explains itself when there is
// none rather than just refusing.
//
// A story another checkout holds is not there to pick, and one waiting on it
// waits as if it were not done: resuming the first story under way handed a
// worktree the story the main checkout was working.
//
// It also returns the stories it passed over because the checkout holding
// them no longer exists, whether or not it found one to pick.
func nextRunnable(s *store.Store) (string, []goneHolder, error) {
	backlog, err := s.Backlog()
	if err != nil {
		return "", nil, err
	}
	holders, err := s.Holders()
	if err != nil {
		return "", nil, err
	}
	held, passed := elsewhere(backlog, holders), goneHolders(backlog, holders)
	free := backlog.Without(held...)
	if sel, ok := free.Next(); ok {
		return sel.Story.ID, passed, nil
	}
	why := describeWhyNothingRuns(backlog) + heldNote(held)
	refusal := sdlcerr.New(sdlcerr.NoRunnableStory, "there is no story to start", why)
	if todo := free.TodoToStart(); len(todo) > 0 {
		// Left to the default, the fix would send a person to add a story or
		// unblock one, and neither is what a backlog of to-do stories wants.
		refusal = sdlcerr.New(sdlcerr.NoRunnableStory, "there is no story to start",
			why+"; "+todoPassedOver(todo)).WithFix(todoNextStep)
	}
	return "", passed, refusal
}

// maxTodoNamed is how many of the to-do stories a bare start passed over its
// message names: the first few say what is waiting for a person, and a list of
// a hundred ids hides the sentence that says what to do.
const maxTodoNamed = 5

// todoNextStep is what to do when a bare start has only to-do stories to take.
// It carries no number, so that it is never read as a count of them.
const todoNextStep = `mark a todo story ready once its criteria are settled, or name one with "sdlc start <ID>"`

// todoPassedOver says how many to-do stories a bare start passed over, and
// which, in the order it would have offered them. Ids are quoted as elsewhere
// in this file, and titles are left out: an id is what the person types. Past
// five the count comes first and nothing with a number follows it.
func todoPassedOver(ids []string) string {
	named := make([]string, 0, maxTodoNamed)
	for _, id := range ids[:min(len(ids), maxTodoNamed)] {
		named = append(named, quote(id))
	}
	sep := ": "
	if len(ids) > maxTodoNamed {
		sep = ", the first five being "
	}
	return fmt.Sprintf("a bare start takes only a story marked ready, and it passed over %d todo %s%s%s",
		len(ids), plural(len(ids), "story", "stories"), sep, strings.Join(named, ", "))
}

// nothingToStartSaid is the line status and story list give when nothing can
// start. Where to-do stories could, it says so, and what to do, in the words the
// refusal uses; the second result is whether it did. held is every story
// another checkout holds.
func nothingToStartSaid(b *model.Backlog, held []string) (string, bool) {
	said := "\nNothing to start: " + describeWhyNothingRuns(b) + heldNote(held)
	todo := b.Without(held...).TodoToStart()
	if len(todo) == 0 {
		return said + ".\n", false
	}
	return said + "; " + todoPassedOver(todo) + ".\nTo go on, " + todoNextStep + ".\n", true
}

func describeWhyNothingRuns(b *model.Backlog) string {
	if len(b.Stories) == 0 {
		return "the backlog has no stories in it"
	}
	counts := map[model.Status]int{}
	waiting := 0
	blockedBy := b.Blocked()
	for i := range b.Stories {
		counts[b.Stories[i].Status]++
		if len(blockedBy(&b.Stories[i])) > 0 {
			waiting++
		}
	}
	total := len(b.Stories)
	switch {
	case counts[model.StatusDone] == total:
		return plural(total, "the one story in the backlog is finished",
			"every story in the backlog is finished")
	case counts[model.StatusDone]+counts[model.StatusDropped] == total:
		// Dropped is abandoned, not finished, and saying "finished" would
		// credit the loop with work nobody did.
		return "every story in the backlog is either finished or dropped"
	}
	desc := fmt.Sprintf("of %d %s, %d done and %d blocked",
		total, plural(total, "story", "stories"),
		counts[model.StatusDone], counts[model.StatusBlocked])
	if waiting > 0 {
		desc += fmt.Sprintf(", and %d waiting on a dependency that is not done", waiting)
	}
	return desc
}

// nothingLeftToStart separates a backlog the loop has worked through from one
// it is stuck on. The two want opposite things from the reader -- write the
// next story, or go and look at what is blocking -- so one sentence for both
// sends half of them the wrong way.
func nothingLeftToStart(b *model.Backlog) bool {
	for i := range b.Stories {
		switch b.Stories[i].Status {
		case model.StatusDone, model.StatusDropped:
		default:
			return false
		}
	}
	return true
}

// writeAStory is the action in both cases where there is nothing to be stuck on.
// It names the backlog the project configured: backlog.path need not be the
// default, and there is no command that writes a story for you.
func writeAStory(path string) string {
	return "Add a story to " + path + " (schema: .sdlc/templates/story.schema.json).\n"
}

// nothingToStart is what `sdlc status` says when no story can be started.
// held is every story another checkout holds.
func nothingToStart(b *model.Backlog, path string, held []string) string {
	if len(b.Stories) == 0 {
		return "\nThe backlog is empty. " + writeAStory(path)
	}
	said, todo := nothingToStartSaid(b, held)
	if todo {
		return said
	}
	if nothingLeftToStart(b) {
		return said + writeAStory(path)
	}
	return said + "`sdlc story list` shows what is holding each story back.\n"
}

// reportStart says what start did. elsewhere is whether it ran in another
// checkout than the one it acted in, the story's worktree.
func reportStart(cmd *cobra.Command, s *store.Store, id string, resume bool, session string, elsewhere bool) error {
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	tree := storyTreeOf(cmd.Context(), s, id)
	if wantJSON(cmd) {
		payload := startPayload{OK: true, Story: id, Title: story.Title, Resume: resume, Session: session,
			Worktree: tree.path, Branch: tree.branch, Main: tree.main}
		if next, ok := record.NextGate(); ok {
			payload.NextGate = string(next)
		}
		return emitJSON(cmd.OutOrStdout(), payload)
	}
	w := cmd.OutOrStdout()
	verb := "Started"
	if resume {
		verb = "Resumed"
	}
	fmt.Fprintf(w, "%s %s  %s\n\n", verb, id, oneLine(story.Title))
	if tree.path == "" {
		printGates(w, record)
		fmt.Fprint(w, "\nNext: a person types /sdlc:next in Claude Code to work the story.\n")
		return nil
	}
	fmt.Fprintf(w, "Worktree: %s\nBranch: %s\n\n", sdlcerr.QuotePath(tree.path), tree.branch)
	printGates(w, record)
	if elsewhere {
		// A session opened here holds no story, so /sdlc:next here starts
		// again, and passes this story over as held by its worktree. The
		// session that ran start holds it, which is why a new one is named.
		fmt.Fprint(w, "\nNext: a person opens Claude Code in the worktree above and types /sdlc:next there to work "+
			"the story; /sdlc:next typed in a new session in this checkout begins the next story instead.\n")
		return nil
	}
	fmt.Fprint(w, "\nNext: a person types /sdlc:next in Claude Code, opened in this checkout or in the worktree above, "+
		"to work the story there.\n")
	return nil
}

// storyTree is where a story's own worktree is, as start reports it.
type storyTree struct{ path, branch, main string }

// storyTreeOf is the story's own worktree, where s is it, and nothing for any
// other checkout: a story the main checkout holds, or a worktree a person made,
// is reported as the released tool reported it. The path is the one start
// makes it at, spelled the same from every checkout, so that a runbook can
// compare what two starts said.
func storyTreeOf(ctx context.Context, s *store.Store, id string) storyTree {
	if of, ok := s.StoryWorktreeOf(); !ok || of != id {
		return storyTree{}
	}
	path, err := s.StoryWorktree(id)
	if err != nil {
		return storyTree{}
	}
	co, _ := s.Checkout()
	branch, err := gitx.Branch(ctx, s.Root())
	if err != nil || branch == "" {
		// Detached, or unreadable: the branch start made it on.
		branch = store.StoryBranch(id)
	}
	return storyTree{path: path, branch: branch, main: co.Main}
}

// ---------------------------------------------------------------- stop

type stopPayload struct {
	OK    bool   `json:"ok"`
	Story string `json:"story,omitempty"`
	WasA  bool   `json:"was_active"`
	// Done distinguishes putting a story down from finishing it, which is the
	// difference between `sdlc start` picking it up again and moving on.
	Done bool `json:"done"`
	// CodemapCommit is the commit a landing made for the story's sections of
	// CODEMAP.md. CodemapKept is set where the story landed and that change did
	// not reach trunk: the stop exited 0 all the same, and the warning on
	// standard error says what a person runs.
	CodemapCommit string `json:"codemap_commit,omitempty"`
	CodemapKept   bool   `json:"codemap_kept,omitempty"`
}

func newStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "End the iteration; in a finished story's worktree, land it on trunk",
		Long: "stop ends the iteration. It records nothing about the story and changes no\n" +
			"gate: the work stays exactly where it was, and starting again picks it up.\n\n" +
			"In a finished story's own worktree, .sdlc/worktrees/<ID>, stop lands the story\n" +
			"instead: it checks the story's branch against trunk, runs the configured\n" +
			"commands where the story was rebased or its change is not the one reviewed,\n" +
			"moves trunk to the story's commits by fast-forward, marks the story done, and\n" +
			"takes the worktree and its branch away. A finished story a person answered for\n" +
			"after an escalation lands the same way, with no iteration running. To put a\n" +
			"finished story down without landing it, hand it to a person with\n" +
			"`sdlc escalate`.\n\n" +
			"Stopping when nothing is running is not an error.",
		Example: "  sdlc stop",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runStop(cmd) },
	}
}

func runStop(cmd *cobra.Command) error {
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	// Called through the variable: a landing lets the lock go while
	// its commands run, and takes it again.
	defer func() { unlock() }()
	active, broken, err := activeToStop(cmd, s)
	if err != nil {
		return err
	}
	if !broken {
		if landed, err := landIfFinished(cmd, s, active, &unlock); landed || err != nil {
			return err
		}
	}
	done, closing, err := endIteration(cmd, s, active)
	if err != nil {
		return err
	}
	if err := s.ClearActive(); err != nil {
		return err
	}

	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(),
			stopPayload{OK: true, Story: active, WasA: active != "", Done: done})
	}
	switch {
	case active == "":
		fmt.Fprintln(cmd.OutOrStdout(), "No iteration was running.")
	case done:
		fmt.Fprintf(cmd.OutOrStdout(),
			"Ended the iteration on %s. Every gate passed, so the story is done "+
				"and `sdlc start` moves on to the next one.\n", active)
	case closing != "":
		fmt.Fprint(cmd.OutOrStdout(), closing)
	default:
		fmt.Fprintf(cmd.OutOrStdout(),
			stoppedIterationOn+"%s. Nothing was recorded; `sdlc start` picks it up again.\n",
			active)
	}
	if active != "" {
		// Counting reads every done story's record, and everything this stop
		// writes is written: let the project's lock go first, so that nothing
		// waits on a read. Another stop landing in between only adds a story.
		unlock()
		printConsolidateNudge(cmd.OutOrStdout(), s)
	}
	return nil
}

// activeToStop is the story the iteration is on. broken is set where the file
// that names it cannot be used, and the iteration is ended without one.
func activeToStop(cmd *cobra.Command, s *store.Store) (active string, broken bool, err error) {
	active, err = s.Active()
	var unusable *sdlcerr.Error
	switch {
	case errors.As(err, &unusable) &&
		(unusable.Code == sdlcerr.UnsafeStoryID || unusable.Code == sdlcerr.StateUnreadable):
		// While the file names no story the hook enforces nothing, and
		// doctor sends you here. Stop is the way out of a broken state,
		// so it ends the iteration rather than refuse over the file.
		fmt.Fprintln(cmd.ErrOrStderr(), "sdlc: .sdlc/state/active does not name a story, "+
			"so this stop removes it without writing to any record.")
		return "", true, nil
	case err != nil:
		return active, true, err
	}
	return active, false, nil
}

// endIteration writes the end of the iteration to the story's record where
// stop may, and reports whether that finished the story. closing is the line
// stop ends with in place of its usual one.
func endIteration(cmd *cobra.Command, s *store.Store, active string) (done bool, closing string, err error) {
	if active == "" {
		return false, "", nil
	}
	onRecord, closing := onTheRecord(cmd, s, active)
	if !onRecord {
		return false, closing, nil
	}
	done, err = recordLoopEnd(cmd, s, active)
	return done, closing, err
}

// recordLoopEnd appends the end of the iteration to the story's record, and
// settles the story if every gate has passed.
func recordLoopEnd(cmd *cobra.Command, s *store.Store, active string) (bool, error) {
	record, err := s.Record(active)
	var unreadable *sdlcerr.Error
	switch {
	case errors.As(err, &unreadable) && unreadable.Code == sdlcerr.StateUnreadable:
		// The hook refuses a commit while the record cannot be
		// read, and its refusal sends you here to commit as
		// yourself. So stop must not be one more thing the broken
		// record traps: the iteration ends, off the record.
		fmt.Fprintln(cmd.ErrOrStderr(), "sdlc: .sdlc/stories/"+active+"/"+model.RecordFile+
			" could not be read, so this stop is not written to it. Run `sdlc doctor` to see why.")
		return false, nil
	case err != nil:
		return false, err
	}
	record.Append(model.EventLoopEnd, "iteration ended", s.Now())
	if err := s.SaveRecord(record); err != nil {
		return false, err
	}
	// The same function that owns the invariant, so that the
	// sentence stop prints and the backlog cannot disagree.
	done, err := settleStory(s, active, record)
	if err != nil {
		// A story the backlog has lost must not trap the
		// iteration: stop is the way out of a broken state.
		var known *sdlcerr.Error
		if !errors.As(err, &known) || known.Code != sdlcerr.StoryNotFound {
			return done, err
		}
	}
	if done {
		if err := releaseFreeze(s, active); err != nil {
			return done, err
		}
		forgetWatched(cmd.Context(), s, active)
	} else if err := s.KeepClaim(active); err != nil {
		// Put down, the story stays this checkout's until it is
		// finished or a person releases it.
		return done, err
	}
	return done, nil
}

// What stop says when it puts an iteration down without writing to a record.
const (
	stoppedIterationOn = "Stopped the iteration on "
	notRecordedHere    = " in this checkout. Nothing was recorded; "
)

// onTheRecord reports whether stop writes to the story's record. It does not
// where this checkout has no business writing it: with no main checkout to keep
// it in, or when another checkout holds the story. Stop is the way out of
// either, so it says why nothing is recorded and ends the iteration anyway.
//
// closing is the line stop ends with instead of its usual one, where that one
// would send the reader to a start that refuses the story or passes it over.
func onTheRecord(cmd *cobra.Command, s *store.Store, active string) (onRecord bool, closing string) {
	if s.SharedErr() != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), "sdlc: the backlog and the story's record are kept in the repository's "+
			"main checkout, and this repository has none, so this stop is not written to any record. "+
			"Run `sdlc doctor` to see why.")
		return false, ""
	}
	h, elsewhere, err := s.HeldElsewhere(active)
	switch {
	case err != nil || !elsewhere:
		// What cannot be read is said by the stop that reads it.
		return true, ""
	case h.Tied():
		fmt.Fprintf(cmd.ErrOrStderr(), "sdlc: %s is named by more than one checkout of this repository, "+
			"so this stop puts it down here and writes nothing to its record.\n", active)
		return false, stoppedIterationOn + active + notRecordedHere +
			"once one checkout alone names it, `sdlc start` there picks it up again.\n"
	case !h.Live:
		fmt.Fprintf(cmd.ErrOrStderr(), "sdlc: %s is held by a checkout that no longer exists, "+
			"so this stop puts down this checkout's copy and writes nothing to its record.\n", active)
		return false, stoppedIterationOn + active + notRecordedHere +
			"the checkout that holds it is gone: a person runs `/sdlc:release " + active + " --reason \"...\"`, or `sdlc release " + active + " --reason \"...\"` " +
			"in their own terminal, then `sdlc start " + active + "`.\n"
	default:
		fmt.Fprintf(cmd.ErrOrStderr(), "sdlc: %s is held by another checkout of this repository, "+
			"so this stop puts down this checkout's copy and writes nothing to its record.\n", active)
		return false, stoppedIterationOn + active + notRecordedHere +
			"the story carries on in the checkout that holds it.\n"
	}
}

// ---------------------------------------------------------------- gate

type gatePayload struct {
	OK     bool   `json:"ok"`
	Story  string `json:"story"`
	Gate   string `json:"gate"`
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
	// CommitBase and Commit bound the story's commits, when this was the commit
	// gate passing: they are the ones after CommitBase, up to and including
	// Commit. CommitBase is left out when it is not known.
	CommitBase string `json:"commit_base,omitempty"`
	Commit     string `json:"commit,omitempty"`
	// RangeUnknown is the commit gate recording, deliberately, no range.
	RangeUnknown bool `json:"range_unknown,omitempty"`
	// HeadPastCommit is HEAD at this pass, where it was past Commit.
	HeadPastCommit string `json:"head_past_commit,omitempty"`
	// Reopened is the gates this record took back, in gate order.
	Reopened []string `json:"reopened,omitempty"`
	// Done reports that this gate was the last one: the story left the backlog.
	Done bool `json:"done"`
	// HandedOver is the kind of escalation, when this failure was one too many
	// and the story went to a person.
	HandedOver string `json:"handed_over,omitempty"`
	// Disabled is every agent the team disables but the project manager,
	// which takes no part in a gate.
	Disabled []string `json:"disabled,omitempty"`
	// Commands and TreeHash are what the implementation gate's pass ran, and
	// the tree it ran them on.
	Commands []model.CommandRun `json:"commands,omitempty"`
	TreeHash string             `json:"tree_hash,omitempty"`
}

// settleStory keeps the backlog honest about a story whose gates have all
// passed. Nothing else moves a story to done, and a story that stays
// in_progress after its retro is one `sdlc start` picks up again forever.
//
// The record decides, not the caller: "done" means there is no gate left, and
// a gate recorded as failed afterwards puts the story back to work.
//
// It reads the backlog itself so that every caller gets the write as well as
// the answer. A caller that worked out "finished" for itself and only printed
// it would say one thing while the backlog said another.
func settleStory(s *store.Store, id string, record *model.Record) (bool, error) {
	story, _, err := s.Story(id)
	if err != nil {
		return false, err
	}
	_, remaining := record.NextGate()
	switch {
	case !remaining && story.Status != model.StatusDone && inItsWorktree(s, id):
		// In its own worktree a story is done once trunk has its commits, and
		// only the landing gives it them: until then it keeps its claim.
		return false, nil
	case !remaining && story.Status != model.StatusDone:
		if err := s.SetStoryStatus(id, model.StatusDone); err != nil {
			return false, err
		}
		// Finished, the story is nobody's to hold.
		return true, s.ReleaseClaim(id)
	case remaining && story.Status == model.StatusDone:
		return false, s.SetStoryStatus(id, model.StatusInProgress)
	}
	return !remaining, nil
}

// releaseFreeze lifts a finished story's test freeze.
//
// The freeze belongs to the iteration it was taken in. It holds across every
// gate and across sessions, which is the whole point -- and it is lifted only
// where the iteration ends, on a story that has nothing left to do. Lifting it
// when the last gate passes instead would be a step too early: a gate can be
// re-recorded as a failure, which puts the story back in progress, and it
// would then run gates 5 to 8 again with nothing frozen.
//
// Left behind, it becomes the next story's problem: `sdlc freeze` at Gate 3
// refuses with "already frozen" and sends the reader to `sdlc unfreeze`, an
// override meant for changing tests mid-story and recorded as a deviation.
// Every project's second story stopped there.
//
// Only the finished story's own freeze is lifted. One that names a different
// story is not this story's to release.
//
// It goes on the record like any other lifting. `sdlc freeze` refuses a story
// whose freeze is gone without one, and a finished story can be put back in
// progress by re-recording a gate.
func releaseFreeze(s *store.Store, id string) error {
	lock, err := s.Lock()
	if err != nil || lock == nil || lock.Story != id {
		return err
	}
	if err := s.ClearLock(); err != nil {
		return err
	}
	return appendEvent(s, id, unfreezeEvent, finishedUnfreeze)
}

// forgetWatched clears what the hook wrote down about a finished story's
// commits, in the git directory, where nothing else would ever remove it. It
// runs where the freeze is lifted, on a story with nothing left to do, and not
// at a gate: a commit gate passed a second time needs the first pass's
// observations. Best effort, because stop is the way out of a broken state and
// a leftover observation costs one small file.
//
// Two things can leave one behind. The hook asks only for the gates before the
// commit, so a commit made after the commit gate passed is still watched, and
// that write can land after this clear: one file for a finished story, cleared
// the next time it finishes. And a second session that runs /sdlc:next mid-story
// takes the story over, so the first session's later commits are neither
// refused nor watched, and drop out of what the gate reads: whichever session
// most recently claimed the story is the one watched, which under-claims and
// answers no range rather than a wrong one.
func forgetWatched(ctx context.Context, s *store.Store, id string) {
	if err := s.ClearObservedCommits(ctx, id); err != nil {
		slog.Debug("stop could not forget the commits the loop watched", "story", id, "err", err)
	}
}

// finishedUnfreeze is what lifting a finished story's freeze says on its
// record. It is the loop tidying up rather than somebody changing the tests,
// and `sdlc log` leaves it out of what it flags.
const finishedUnfreeze = "the story is finished, so its freeze is lifted"

// freezeEvent is the type of the event that records a freeze taken.
const freezeEvent = "freeze"

// unfreezeEvent is the type of the event that records a freeze lifted, by a
// person or by the stop.
const unfreezeEvent = "unfreeze"

// beganAfresh is what the start of a new attempt at a story says on a record
// an earlier attempt left: a new cut, before which nothing the record holds is
// this attempt's. A freeze reads it to keep an earlier attempt's
// implementation gate and unfreeze from letting new tests that pass be frozen
// over a cut that has none of its code (US-178 AC-3). Records are read by
// this exact sentence, so it is never reworded.
const beganAfresh = "iteration started afresh; what is above it is an earlier attempt's"

// appendStart puts the start of an iteration on the record. A start that
// begins the story afresh, on a record an earlier attempt left, says so, and
// lets go of the freeze that attempt's person lifted: its files say nothing of
// the tests on the new cut. A first start has nothing before it, and a resume
// is the same attempt.
func appendStart(record *model.Record, fresh bool, at time.Time) {
	message := "iteration started"
	if fresh && len(record.Events) > 0 {
		message, record.LiftedFreeze = beganAfresh, nil
	}
	record.Append(model.EventLoopStart, message, at)
}

func newGateCmd() *cobra.Command {
	var note, storyID, realRun string
	var securitySensitive bool
	cmd := &cobra.Command{
		Use:   "gate GATE STATUS",
		Short: "Record the outcome of one gate",
		Long: "gate writes down what happened at one of the loop's checkpoints. It records\n" +
			"a decision; it does not make one.\n\n" +
			"Gates: " + model.GateNames() + "\n" +
			"Outcomes: pass, fail, pending",
		Example: "  sdlc gate analysis pass --note \"threats assessed, no trust boundary crossed\"\n" +
			"  sdlc gate code_review fail --note \"AC-2 is untested\"",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGate(cmd, args, gateFlags{note: note, story: storyID, securitySensitive: securitySensitive,
				realRun: realRun, realRunSet: cmd.Flags().Changed(realRunFlag)})
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "why the gate came out this way, in one line")
	cmd.Flags().BoolVar(&securitySensitive, securityFlag, false,
		"the story touches a trust boundary, so the security review blocks "+
			"(set at the analysis gate; assumed true until it is set)")
	cmd.Flags().StringVar(&realRun, realRunFlag, "",
		"needed or not-needed: whether a person must run the story for real once it has landed, "+
			"as \"## Real run\" in ANALYSIS.md says (taken by the analysis gate, with pass only)")
	cmd.Flags().StringVar(&storyID, "story", "",
		"record against this story instead of the one being worked on")
	return cmd
}

// gateFlags are the flags `sdlc gate` was given.
type gateFlags struct {
	note, story       string
	securitySensitive bool
	realRun           string
	realRunSet        bool
}

// gateRun is one `sdlc gate` in progress: the story, the gate and outcome being
// recorded, and the record they are recorded on.
type gateRun struct {
	cmd    *cobra.Command
	s      *store.Store
	rd     *reading
	id     string
	gate   model.Gate
	status model.GateStatus
	note   string
	record *model.Record
	// ran is what the implementation gate's pass ran, set only once every
	// command passed on a tree that held.
	ran *gateResult
}

// runGate is `sdlc gate`. It works in this order: noteForks, which may save
// the record as it was read with the list grown; checkAndStaff; SetGate;
// noteAccepted; noteCommits; then the gate's one save. A refusal from
// checkAndStaff or noteCommits returns before that save, so a refused gate
// leaves nothing of itself on the record but the forks.
func runGate(cmd *cobra.Command, args []string, flags gateFlags) (err error) {
	gate, status, err := parseGate(args)
	if err != nil {
		return err
	}
	if err := refuseRealRunFlag(gate, status, flags); err != nil {
		return err
	}

	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	// Through the variable: the implementation gate's run lets the lock go
	// for its commands and takes it back after them.
	defer func() { unlock() }()
	id := flags.story
	if id == "" {
		if id, err = activeStory(s, "gate records an outcome for the story being worked on"); err != nil {
			return err
		}
	}
	if err := refuseIfHeldElsewhere(s, id, "what a gate records is measured on the work in that checkout, not this one"); err != nil {
		return err
	}

	// A gate is recorded against a story in the backlog, and the
	// backlog is read before anything is written: a mistyped --story
	// is refused rather than starting a record nothing will ever read.
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	// Before anything is said or saved, so a refused answer leaves nothing.
	if err := refuseRealRunOnRecord(id, story, record, flags); err != nil {
		return err
	}
	// Said before anything below can refuse the gate: one refused again and
	// again is the circle the line is for. Nothing goes on the record here,
	// since noteForks saves it next, and a gate refused by its checks changes
	// nothing; one refused by the commands it ran is recorded as a fail.
	late := gateHoursOver(s.Config().Budget, record)
	late.say(cmd.ErrOrStderr())
	// What this gate asks git about the tree and HEAD, up to saving the
	// record, which writes nothing either of them measures.
	g := &gateRun{cmd: cmd, s: s, rd: readingOf(s), id: id, gate: gate, status: status, note: flags.note, record: record}
	defer sayTeamOnRefusal(cmd, s, &err)
	// The one thing a gate writes whether or not it is then refused, and before
	// checkAndStaff has put anything else on the record: which commits are the
	// story's own.
	if err := noteForks(cmd.Context(), s, g.rd, id, record); err != nil {
		return err
	}
	if err := g.checkAndStaff(flags); err != nil {
		return err
	}
	if g.runsCommands() {
		return g.runCommands(&unlock, late)
	}
	w, err := g.write(late)
	if err != nil {
		return err
	}
	return g.report(w.reopened, w.done, w.handedOver, w.message)
}

// gateWritten is what a gate's write did, for its report.
type gateWritten struct {
	reopened            []string
	done                bool
	handedOver, message string
}

// write records the gate on g.record and saves it, settling the story where
// that was its last gate.
func (g *gateRun) write(late gateOvers) (gateWritten, error) {
	s, record, id := g.s, g.record, g.id
	g.keepCommit()
	var w gateWritten
	w.reopened = record.SetGate(g.gate, g.status, g.note, s.Now())
	if g.ran != nil {
		gate := record.Gates[g.gate]
		gate.TreeHash, gate.Commands = g.ran.tree, g.ran.commands
		record.Gates[g.gate] = gate
	}
	g.noteAccepted()
	if err := g.noteCommits(); err != nil {
		return w, err
	}
	record.Append(model.EventGate, model.GateEvent(g.gate, g.status), s.Now())
	g.noteNoPause()
	// On the record before the save, which a hand-over makes with it.
	late.record(record, s.Now())
	var err error
	if w.handedOver, w.message, err = g.save(); err != nil {
		return w, err
	}
	g.noteDiff()
	// A story handed over is the backlog's awaiting_human, written with
	// the hand-over; there is nothing left to settle, and nothing left
	// that could fail once a person has been asked.
	if w.handedOver == "" {
		if w.done, err = settleStory(s, id, record); err != nil {
			return w, err
		}
	}
	return w, nil
}

// sayTeamOnRefusal names the disabled agents on stderr where the gate was
// refused: a refused gate is where a person most wants to know who is not
// coming.
func sayTeamOnRefusal(cmd *cobra.Command, s *store.Store, err *error) {
	if *err != nil {
		team := s.Config().Team
		sayTeam(cmd.ErrOrStderr(), team, gateDisabled(team))
	}
}

// parseGate is the gate and the outcome the command line names.
func parseGate(args []string) (model.Gate, model.GateStatus, error) {
	gate := model.Gate(args[0])
	if !gate.Valid() {
		return "", "", sdlcerr.New(sdlcerr.UnknownGate,
			"there is no gate called "+quote(args[0]),
			"this version knows "+model.GateNames())
	}
	status := model.GateStatus(args[1])
	if !status.Valid() {
		return "", "", sdlcerr.New(sdlcerr.UnknownGateStatus,
			quote(args[1])+" is not a gate outcome",
			"a gate either passed, failed, or has not been reached yet")
	}
	return gate, status, nil
}

// checkAndStaff holds the gate to the evidence it needs, and takes what it
// measures onto the record, short of recording the gate itself.
func (g *gateRun) checkAndStaff(flags gateFlags) error {
	ctx, rd, record := g.cmd.Context(), g.rd, g.record
	// A passed code review is where the story's own commit is allowed,
	// so HEAD moved since then is that commit, and a gate reopened on it
	// measures from there. Held to where the story started, a code review
	// reopened on work already committed could never pass again.
	//
	// The commit gate passing reads HEAD once, after its checks, below:
	// read here, the HEAD it records would come before the clean check,
	// and a commit made in between would hold work the record leaves out.
	committing := g.gate == model.GateCommit && g.status == model.GatePass
	if record.Pass(model.GateCodeReview) && !committing {
		g.moveBase(ctx)
	}
	if g.status == model.GatePass {
		if err := requireEvidence(ctx, rd, g.id, g.gate, record); err != nil {
			return err
		}
	}
	if err := staffTheGate(ctx, rd, g.id, g.gate, g.status, record); err != nil {
		return err
	}
	if g.gate == model.GateAnalysis && g.cmd.Flags().Changed(securityFlag) {
		if err := refuseSensitiveLeftOut(g.s.Config().Team, record, flags.securitySensitive); err != nil {
			return err
		}
		noteSensitivity(g.s, record, flags.securitySensitive)
		record.SetSecuritySensitive(flags.securitySensitive)
	}
	if flags.realRunSet {
		record.SetRealRun(flags.realRun == realRunNeeded, g.s.Now())
	}
	return nil
}

// keepCommit writes the commit the record names into its history, for a story
// in its own worktree.
//
// It comes before SetGate, which drops the commit a failed or reopened commit
// gate recorded: a record an older sdlc wrote has that commit and no event that
// keeps it. And after checkAndStaff, so a gate refused leaves nothing.
func (g *gateRun) keepCommit() {
	if inItsWorktree(g.s, g.id) {
		rememberCommit(g.record, g.s.Now(), true)
	}
}

// noteAccepted puts the test files this gate accepted as trunk's own on the
// record, and says so. Only a gate that judged the freeze says what it
// accepted: a pass of any other would wipe what the last one that did had
// recorded.
//
// It comes straight after SetGate, which has by then dropped what a commit
// gate this gate reopened had recorded. Compared before it, a gate passed again
// on a finished story found its own files already named by the commit gate and
// wrote no event, and SetGate then emptied the field: the record said nothing
// of what the gate had just printed. Nothing that can fail or save stands
// between the two, so the gate is never saved without what it accepted.
func (g *gateRun) noteAccepted() {
	if g.status != model.GatePass || !g.rd.judged {
		return
	}
	if recordAccepted(g.s, g.id, g.record, g.rd.trunkTests) != nil {
		fmt.Fprintln(g.cmd.ErrOrStderr(), "sdlc: "+acceptedLine(g.id, trunkName(g.s), g.rd.trunkTests, false)+".")
	}
}

// noteNoPause writes landed_without_pause where the commit gate passed with
// nothing pausing it for a person, so that `sdlc log` shows a person what was
// committed without their sign-off. It is appended after the gate's event and
// saved with it, and nothing between the two can fail: a pass is never on the
// record without it. A pause a person approved writes none.
func (g *gateRun) noteNoPause() {
	if g.gate != model.GateCommit || g.status != model.GatePass || !g.rd.pauseOK || g.rd.pause.Pauses() {
		return
	}
	g.record.Append(model.EventLandedWithoutPause, g.rd.pause.NoPause(), g.s.Now())
}

// moveBase measures the story from HEAD as it is now, where HEAD can be read.
func (g *gateRun) moveBase(ctx context.Context) {
	if head, err := g.rd.headOf(ctx); err == nil {
		g.record.Base = head
	}
}

// noteCommits takes the story's commits onto the record when the gate that
// passes is the one that bounds them.
//
// The story's commits are among the ones after HEAD when code review
// first passed, up to and including HEAD when the commit gate last
// passed.
//
// The hook refuses them until code review has passed, and
// requireUnmoved has just held HEAD to where the story started, so
// HEAD at the first pass is trunk before any of them. Only that pass
// takes the start, and the record's history says which pass it was,
// not an empty field: a later pass would take a HEAD after whatever
// the story had committed by then. A first pass with no commit to
// name, or one an older sdlc recorded, leaves the start unknown.
//
// The commit gate refused anything uncommitted, so HEAD at its pass
// holds all of the reviewed work, and a pass where HEAD names no
// commit is not recorded. Which of the commits since the code review
// are the story's is placeCommits' to say.
func (g *gateRun) noteCommits() error {
	if g.status != model.GatePass {
		return nil
	}
	switch {
	case g.gate == model.GateCodeReview &&
		g.record.Count(model.EventGate, model.GateEvent(model.GateCodeReview, model.GatePass)) == 0:
		var err error
		g.record.CommitBase, err = headCommit(g.cmd.Context(), g.rd)
		return err
	case g.gate == model.GateCommit:
		return g.noteCommitGate()
	}
	return nil
}

// noteCommitGate records where the story landed when the commit gate passes.
func (g *gateRun) noteCommitGate() error {
	ctx, record := g.cmd.Context(), g.record
	head, err := headCommit(ctx, g.rd)
	if err != nil {
		return err
	}
	// Keyed on HEAD, not on what the record ends up naming: no
	// range is an outcome now, and a pass everywhere else.
	if head == "" {
		return sdlcerr.New(sdlcerr.RepositoryUnreadable,
			"HEAD names no commit, so the commit gate cannot record where the story landed",
			"the gate records the commit that holds the story's work, and git reports none")
	}
	// requireEvidence has just held this gate to a passed code
	// review, so this is the HEAD a gate reopened on the story
	// measures from, as every other gate takes it above.
	began := record.Base
	record.Base = head
	var at changeStart
	own := inItsWorktree(g.s, g.id)
	if own {
		if at, err = startOfChange(ctx, g.s, record, head); err != nil {
			return err
		}
	}
	// Read before placeCommits, which records this pass's commit over it.
	known := recordedAtGate(record)
	// Also before it, which moves the start to the oldest commit the hook
	// watched: a commit before that one, a person's hand-resolved
	// "git pull --rebase" for one, is still the story's change.
	started := record.CommitBase
	landed := placeCommits(ctx, g.s, g.id, record, head, at)
	if err := requireNoteInRange(ctx, g.s.Root(), landed, g.note); err != nil {
		return err
	}
	if !own {
		return g.requireNoMarkersFrom(ctx, started, began, head)
	}
	if err := requireAnAnchorLeft(g.s, g.id, record, known, g.rd.pause.Pauses()); err != nil {
		return err
	}
	if err := requireNoConflictMarkers(ctx, g.s.Root(), at.base, head, g.s.Config().Paths,
		atTheGate(trunkName(g.s))); err != nil {
		return err
	}
	if err := recordChange(g.cmd, g.s, g.id, record, head, at); err != nil {
		return err
	}
	rememberCommit(record, g.s.Now(), false)
	return nil
}

// measureChange is how the commit gate measures the story's change for its
// trace. It is a variable so that a test can make the measurement fail and
// nothing else.
var measureChange = gitx.Numstat

// noteDiff records in the story's trace the size of the change the commit gate
// passed, in all and for the frozen tests, naming no file (US-112, AC-10). The
// gate's outcome is settled before it runs: nothing is printed and nothing is
// refused, and a change that cannot be measured is a debug line. The change
// is the one the landing fingerprints, so it leaves out the loop's own files
// as that does.
func noteDiff(ctx context.Context, s *store.Store, record *model.Record) {
	stage, err := func() (string, error) {
		freeze, err := s.Lock()
		if err != nil {
			return "freeze", err
		}
		// A story in its own worktree is measured from where its change
		// starts, which recordChange set in this pass; any other from the
		// start of its commits.
		base := record.ChangeBase
		if base == "" {
			base = record.CommitBase
		}
		stats, err := measureChange(ctx, s.Root(), base, record.Base, leftOut...)
		if err != nil {
			return "measure", err
		}
		dir, err := s.StoryDir(record.Story)
		if err != nil {
			return "story directory", err
		}
		return "append", trace.Append(dir, diffRecord(stats, freeze))
	}()
	if err != nil {
		slog.Debug("trace: the commit gate's change was not recorded", "stage", stage, "err", pathless(err))
	}
}

// noteDiff records the change a commit gate's pass took, and nothing for any
// other gate or outcome.
func (g *gateRun) noteDiff() {
	if g.gate == model.GateCommit && g.status == model.GatePass {
		noteDiff(g.cmd.Context(), g.s, g.record)
	}
}

// diffRecord is a change's size as the trace keeps it: files and lines, and
// the share of them the freeze holds. A file git reads as binary is a file
// with no lines.
func diffRecord(stats []gitx.FileStat, freeze *model.Lock) trace.Record {
	var files, added, removed, testFiles, testAdded, testRemoved int
	for _, f := range stats {
		files, added, removed = files+1, added+f.Added, removed+f.Removed
		if freeze.Holds(f.Path) {
			testFiles, testAdded, testRemoved = testFiles+1, testAdded+f.Added, testRemoved+f.Removed
		}
	}
	return trace.Record{
		"kind": "diff", "files": files, "added": added, "removed": removed,
		"test_files": testFiles, "test_added": testAdded, "test_removed": testRemoved,
	}
}

// save writes the record. A failure is counted on it before it is saved: one
// that reaches the limit is saved with the hand-over, or not at all.
func (g *gateRun) save() (handedOver, message string, err error) {
	if g.status != model.GateFail {
		return "", "", g.s.SaveRecord(g.record)
	}
	limit := g.s.Config().Loop.MaxReworkRounds
	failures := g.record.SinceDecision(model.EventGate, model.GateEvent(g.gate, model.GateFail))
	message = fmt.Sprintf("%s has failed %d times, and loop.max_rework_rounds is %d, "+
		"so another attempt would meet the same wall. The last note: %s",
		g.gate, failures, limit, lastNote(g.note))
	handedOver, err = handOverAt(g.cmd, g.s, g.record, nil, limitCount{
		count: failures, limit: limit, kind: "gate_failing", message: message, what: "the gate failure",
	})
	return handedOver, message, err
}

// report says, or emits, what the gate recorded.
func (g *gateRun) report(reopened []string, done bool, handedOver, message string) error {
	cmd, record, id, gate, note := g.cmd, g.record, g.id, g.gate, g.note
	start, end, past := "", "", ""
	if gate == model.GateCommit {
		start, end, past = record.CommitBase, record.Commit, record.HeadPastCommit
	}
	if wantJSON(cmd) {
		payload := gatePayload{
			OK: true, Story: id, Gate: string(gate), Status: string(g.status), Note: note,
			CommitBase: start, Commit: end, RangeUnknown: gate == model.GateCommit && record.RangeUnknown,
			HeadPastCommit: past, Reopened: reopened,
			Done: done, HandedOver: handedOver, Disabled: gateDisabled(g.s.Config().Team),
		}
		return emitJSON(cmd.OutOrStdout(), g.withRun(payload))
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s  %s  %s\n", id, gate, g.status)
	if note != "" {
		fmt.Fprintf(w, "  %s\n", oneLine(note))
	}
	if g.ran != nil {
		fmt.Fprintf(w, "  ran %s on tree %s\n", ranLine(g.ran.commands), short(g.ran.tree))
	}
	if len(reopened) > 0 {
		fmt.Fprintf(w, "  reopened: %s\n", strings.Join(reopened, ", "))
	}
	if end != "" {
		g.sayLanded(start, end, past)
	}
	if gate == model.GateCommit && record.RangeUnknown {
		fmt.Fprintln(w, "  no range recorded: "+noSingleRange)
	}
	if done {
		fmt.Fprintf(w, "\n%s is done: every gate has passed.\n", id)
	} else if _, remaining := record.NextGate(); !remaining && inItsWorktree(g.s, id) {
		fmt.Fprintf(w, "\nEvery gate on %s has passed. `sdlc stop` in %s lands it on %s.\n",
			id, worktreeIn(id), trunkName(g.s))
	}
	team := g.s.Config().Team
	sayTeam(w, team, gateDisabled(team))
	if next, remaining := record.NextGate(); remaining {
		sayByHand(w, team, next)
	}
	if handedOver != "" {
		sayHandedOver(w, id, message)
	}
	return nil
}

// withRun is payload with the commands the gate ran and the tree they ran on,
// where it ran them.
func (g *gateRun) withRun(payload gatePayload) gatePayload {
	if g.ran != nil {
		payload.Commands, payload.TreeHash = g.ran.commands, g.ran.tree
	}
	return payload
}

// sayLanded says where the commit gate found the story's commits.
func (g *gateRun) sayLanded(start, end, past string) {
	w := g.cmd.OutOrStdout()
	landed := end[:min(len(end), 12)]
	if start != "" {
		landed = start[:min(len(start), 12)] + ".." + landed
	}
	if inItsWorktree(g.s, g.id) {
		// Committed on its branch: trunk has none of it until the
		// story lands.
		fmt.Fprintf(w, "  committed on %s in %s\n", store.StoryBranch(g.id), landed)
	} else {
		fmt.Fprintf(w, "  landed in %s\n", landed)
	}
	// Not a refusal: the sign that the range may stop short, kept on
	// the record for `sdlc log`, and true in every case it fires, the
	// ordinary one included, where a person committed after the
	// session did. The reverse carries no sign: an end that is HEAD
	// can still be somebody else's commit.
	if past != "" {
		fmt.Fprintln(w, "  "+headPast(past, end))
	}
}

// ---------------------------------------------------------------- shared

func printGates(w io.Writer, record *model.Record) {
	recorded := 0
	for _, g := range model.Gates {
		result, ok := record.Gates[g]
		if !ok {
			continue
		}
		recorded++
		line := fmt.Sprintf("  %-16s %s", g, oneLine(string(result.Status)))
		if result.Note != "" {
			line += "  " + oneLine(result.Note)
		}
		fmt.Fprintln(w, line)
	}
	if recorded == 0 {
		fmt.Fprintln(w, "  no gates recorded yet")
	}
}

// quote escapes as well as quotes, as store's does: an id or a name can come
// from a file a clone brought, and one that ended the quotation would read as
// sdlc's.
func quote(s string) string { return strconv.Quote(s) }

// requireEvidence refuses to record a pass for a gate that has not left behind
// what the gates after it read.
//
// This is where the tool stops being a notebook. Asking the assistant to check
// first is exactly the instruction this project exists to stop relying on: the
// hole that started this line of work was a skill saying "do not do this
// yourself" and the model doing it anyway.
func requireEvidence(ctx context.Context, rd *reading, id string, gate model.Gate, record *model.Record) error {
	s := rd.s
	if err := requireOrder(gate, record); err != nil {
		return err
	}
	if err := requireDocuments(s, id, gate); err != nil {
		return err
	}
	if err := requireReviews(ctx, rd, id, gate, record); err != nil {
		return err
	}
	if slices.Contains(model.GateCommit.Before(), gate) {
		if err := requireUnmoved(ctx, rd, record); err != nil {
			return err
		}
	}
	switch gate {
	case model.GateDoR:
		return requireCriteria(s, id)
	case model.GateTestsFrozen:
		return requireFreeze(ctx, rd, id, record)
	case model.GatePlan, model.GateImplementation:
		// The freeze is only worth anything if it is still intact every time
		// the loop moves. Checking once at Gate 3 would let it be lifted in
		// silence the moment the implementation got difficult.
		return rd.requireIntactFreeze(ctx, id, record)
	case model.GateVerification:
		if err := rd.requireIntactFreeze(ctx, id, record); err != nil {
			return err
		}
		if err := requireFindings(ctx, rd, gate, record, model.GateDesignReview); err != nil {
			return err
		}
		return requireRun(s, id)
	case model.GateCommit:
		return requireCommitEvidence(ctx, rd, id, record)
	default:
		return nil
	}
}

// requireCommitEvidence is what the commit gate holds the story to, in the order
// a person would want to hear it.
func requireCommitEvidence(ctx context.Context, rd *reading, id string, record *model.Record) error {
	if err := rd.requireIntactFreeze(ctx, id, record); err != nil {
		return err
	}
	// Before the reviews are re-asked: a finding fixed now changes the tree,
	// and a reviewer asked about the tree before that would be asked again.
	if err := requireFindings(ctx, rd, model.GateCommit, record, model.GateDesignReview, model.GateCodeReview); err != nil {
		return err
	}
	if err := requireFreshReviews(ctx, rd, id, record); err != nil {
		return err
	}
	if err := requireApproval(ctx, rd, id, record); err != nil {
		return err
	}
	return requireCommitted(ctx, rd.s)
}

// headCommit is the commit HEAD is on, for a record to name. A repository with
// no commits yet has none, and git's all-zero name for that is not a commit, so
// it comes back as "".
func headCommit(ctx context.Context, rd *reading) (string, error) {
	head, err := rd.headOf(ctx)
	if err != nil || head == gitx.NoCommits {
		return "", err
	}
	return head, nil
}

// requireUnmoved holds the gates before the commit to a trunk the story has not
// moved. The hook refuses the ways to commit that it can read, and git has more:
// an alias in the user's own configuration, a commit made in a clone and
// fetched. Work committed that way was on trunk with no gate passed, and every
// gate after it measured the change against a HEAD that already held it, so the
// reviewers were shown a diff without it.
func requireUnmoved(ctx context.Context, rd *reading, record *model.Record) error {
	if record.Base == "" {
		return nil
	}
	head, err := rd.headOf(ctx)
	if err != nil {
		return err
	}
	if head == record.Base {
		return nil
	}
	brought, notBrought := broughtOntoTrunk(ctx, rd.s, record, head)
	if brought {
		record.Append(model.EventBaseMoved, fmt.Sprintf("HEAD brought forward onto %s with no commit of the story's own: "+
			"the base is now %s, was %s", trunkName(rd.s), head[:12], record.Base[:min(len(record.Base), 12)]), rd.s.Now())
		record.Base = head
		return nil
	}
	return sdlcerr.New(sdlcerr.TrunkMoved,
		fmt.Sprintf("HEAD has moved since the story started, from %s to %s",
			record.Base[:min(len(record.Base), 12)], head[:min(len(head), 12)]),
		"the story's work is committed at the commit gate, so a commit before it reached trunk "+
			"with no gate passed, and the reviewers read the change against a HEAD that holds it; it was not "+
			"taken as HEAD brought forward onto trunk because "+notBrought)
}

// broughtOntoTrunk reports whether HEAD moved from the story's base only by
// being brought forward onto trunk, which the next gate takes as the base
// (US-128 AC-5). Every part has to hold, and anything git cannot answer is a
// no, which leaves SDLC-E0046, and the first part that did not hold is what it
// says: a person who rebased onto trunk and was still refused could not tell
// which (human-advocate F-8 of the code review):
//   - the story is in its own worktree, on its own branch. With git.worktrees
//     off HEAD is trunk itself, and a commit made by a route the hook cannot
//     read would meet every other part (THREATS T-5);
//   - HEAD descends from the base, and trunk's tip, as the main checkout names
//     trunk, descends from HEAD;
//   - no commit between the base and HEAD is one the hook watched the story's
//     session make, or one the story's list of its own commits names.
func broughtOntoTrunk(ctx context.Context, s *store.Store, record *model.Record, head string) (bool, string) {
	id, root := record.Story, s.Root()
	if record.Base == gitx.NoCommits || head == gitx.NoCommits {
		return false, "there was no commit to measure from"
	}
	if !inItsWorktree(s, id) {
		return false, "the story is not in its own worktree"
	}
	if branch, err := gitx.Branch(ctx, root); err != nil || branch != store.StoryBranch(id) {
		return false, "HEAD is not on " + store.StoryBranch(id)
	}
	m, err := mainSettingsOf(s)
	if err != nil {
		return false, "trunk's tip could not be read"
	}
	tip, err := gitx.BranchTip(ctx, root, m.trunk)
	if err != nil {
		return false, "trunk's tip could not be read"
	}
	fromBase, berr := gitx.IsAncestor(ctx, root, record.Base, head)
	onTrunk, terr := gitx.IsAncestor(ctx, root, head, tip)
	switch {
	case berr != nil || terr != nil:
		return false, "git could not say how HEAD, the base and trunk's tip are related"
	case !fromBase:
		return false, "HEAD does not descend from the story's base"
	case !onTrunk:
		return false, "trunk's tip does not descend from HEAD"
	case !noCommitOfItsOwn(ctx, s, id, forksOf(record), record.Base, head):
		return false, "a commit since the base is the story's own, or the story's commits could not be read"
	}
	return true, ""
}

// noCommitOfItsOwn reports whether no commit after from up to head is the
// story's: one the hook watched its session make, or one its list of its own
// commits names. What cannot be read is a no.
func noCommitOfItsOwn(ctx context.Context, s *store.Store, id string, forks []model.Fork, from, head string) bool {
	commits, err := gitx.CommitsBetween(ctx, s.Root(), from, head)
	if err != nil {
		return false
	}
	// A watched head is the one a commit was made on, so it names the commit
	// whose first parent it is, as watchedRange reads it; the list names the
	// story's first commit itself.
	watched, err := s.ObservedCommits(ctx, id)
	if err != nil {
		return false
	}
	var own []string
	for _, f := range forks {
		own = append(own, f.First)
	}
	return !slices.ContainsFunc(commits, func(c gitx.Commit) bool {
		return slices.Contains(watched, c.Parent) || slices.Contains(own, c.Hash)
	})
}

// requireOrder keeps the loop a loop.
//
// Gates are not a checklist to tick off in any order: each one is done by
// somebody who could only do it because the one before it happened. Recording
// a pass out of order is how a story arrives at the commit gate having skipped
// the one that would have stopped it.
func requireOrder(gate model.Gate, record *model.Record) error {
	var missing []string
	for _, earlier := range gate.Before() {
		if !record.Pass(earlier) {
			missing = append(missing, string(earlier))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return sdlcerr.New(sdlcerr.GateOutOfOrder,
		string(gate)+" comes after "+strings.Join(missing, ", "),
		"each gate is done by somebody who could only do it because the one "+
			"before it happened, so "+plural(len(missing), "that gate has", "those gates have")+
			" to be recorded first")
}

// requireApproval holds a story the project pauses for a person, by its risk
// tier or by a path its change touches, until that person has approved the
// work being committed. A decision that could not be made on what it needs
// pauses too: the reason says what did not read, and a person's approval of
// the work answers it as it answers any pause.
//
// It comes before requireCommitted because the loop asks before committing: a
// story that was never handed over is told that first, not that the tree is
// dirty, and an untracked file under a listed path is said as the pause.
func requireApproval(ctx context.Context, rd *reading, id string, record *model.Record) error {
	// The HEAD this command has read, where it has read one, and otherwise
	// HEAD read for the pause alone: the gate reads the HEAD it records after
	// the clean check, and work committed in between is still in the change
	// the pause measured, as uncommitted work.
	head := ""
	if rd.headOK {
		head = rd.head
	}
	pause, err := rd.s.PauseFor(ctx, id, record, head)
	if err != nil {
		return err
	}
	rd.pause, rd.pauseOK = pause, true
	if !pause.Pauses() {
		return nil
	}
	tree, err := rd.subject(ctx)
	if err != nil {
		return err
	}
	stands := rd.approvalStands(ctx, record, tree)
	why := pause.WaitsWhere(record, stands)
	if why == "" {
		noteCarriedApproval(rd, record, tree, stands)
		return requireSameCommits(ctx, rd, id, record)
	}
	return sdlcerr.New(sdlcerr.ApprovalRequired,
		quote(id)+" has not been approved by a person for committing", why)
}

// noteCarriedApproval puts on the record, where the approval that answers the
// commit was given for a tree before a rebase, that it stood across it and
// between which bases, so that a person reading the record sees what their
// answer was taken for (US-128 AC-12).
func noteCarriedApproval(rd *reading, record *model.Record, tree string, stands func(model.Approval) bool) {
	d, ok := record.DecisionWhere(stands)
	if !ok || d.TreeHash == tree || !rd.nowOK || d.Base == rd.now.Base {
		return
	}
	record.Append(model.EventCarried, fmt.Sprintf("the approval given at %s stands across a rebase that left the change "+
		"line for line as approved: base %s to %s", d.At, short(d.Base), short(rd.now.Base)), rd.s.Now())
}

// requireIntactFreeze is the freeze, checked again, at a gate: the story's test
// files are judged at HEAD, and what was accepted as trunk's own is kept for
// the gate to say and record.
func (r *reading) requireIntactFreeze(ctx context.Context, id string, record *model.Record) error {
	h, err := requireIntactFreeze(ctx, r.s, id, r.freezeAt(ctx, id, record))
	r.trunkTests, r.judged, r.files = h.accepted, err == nil, h.files
	return err
}

// freezeAt is where a gate judges the story's test files: at HEAD, which the
// command has asked for already or asks for once here, and only where a test
// file could be trunk's own.
func (r *reading) freezeAt(ctx context.Context, id string, record *model.Record) freezeAt {
	at := freezeAt{cut: record.Cut, forks: forksOf(record), base: record.Base}
	if at.cut != "" && inItsWorktree(r.s, id) {
		at.tip, _ = r.headOf(ctx)
	}
	return at
}

// requireIntactFreeze is the freeze, checked again. It returns the freeze as
// it was judged, with the test files accepted as trunk's own.
func requireIntactFreeze(ctx context.Context, s *store.Store, id string, at freezeAt) (heldState, error) {
	lock, err := s.Lock()
	if err != nil {
		return heldState{}, err
	}
	if lock == nil || lock.Story != id {
		return heldState{}, sdlcerr.New(sdlcerr.NotFrozen,
			"the acceptance tests are not frozen for this story",
			"every gate from here on is measured against them, and a freeze that "+
				"is not there cannot say whether they changed")
	}
	return requireHeldTests(ctx, s, id, lock, at)
}

// unfreezeRouteAtAGate is how a person has the tests frozen again from a gate.
const unfreezeRouteAtAGate = `"/sdlc:unfreeze", or "sdlc unfreeze --reason ..." in their own terminal, which sends the story back to Gate 3, where ` +
	`"sdlc freeze" takes the test files as they are then`

// requireHeldTests refuses a freeze that no longer describes the tests: a
// frozen file that changed or went, or a test file it never held.
//
// A test added after the freeze was checked by nothing. The hook refuses one
// written through an agent's tools, but one that arrived any other way -- or
// one the test author added with freeze.allow_new_test_files on and nobody
// froze -- ran at verification as though it had been written before the code,
// and could have been written to pass.
//
// In a story's own worktree a test file that only trunk changed since the
// story was cut is neither: heldTests says which those are, and they come back
// for the caller to say and record.
//
// Where the story's list of its own commits is why a file is refused, the
// refusal says so and sorts the files by what a person does about each
// (listed.explain), with the way to freeze again that a gate has.
func requireHeldTests(ctx context.Context, s *store.Store, id string, lock *model.Lock, at freezeAt) (heldState, error) {
	h, err := heldTests(ctx, s, id, lock, at)
	switch {
	case len(h.broken) > 0:
		return h, h.list.explain(s, id, h.refusedFreeze(trunkName(s), h.list.here(h.broken)), unfreezeRouteAtAGate)
	case err != nil:
		return h, err
	case len(h.unheld)+len(h.taken) == 0:
		return h, nil
	}
	var why []string
	if unheld := h.list.here(h.unheld); len(unheld) > 0 {
		why = append(why, strings.Join(unheld, ", ")+" appeared after the freeze was taken, so nothing says "+
			"it was written before the code")
	}
	if len(h.taken) > 0 {
		why = append(why, takenWhy(trunkName(s), h.taken))
	}
	refusal := sdlcerr.New(sdlcerr.UnfrozenTests,
		"there are test files the freeze does not hold", strings.Join(why, "; "))
	switch {
	case h.list.is():
		return h, h.list.explain(s, id, refusal, unfreezeRouteAtAGate)
	case len(h.taken) > 0:
		return h, refusal.WithFix(takenFix(s, id, h.taken[0]) + `; or, to change the tests, they reopen the story in Claude Code or in their own terminal: ` +
			`"/sdlc:unfreeze", or "sdlc unfreeze --reason ...", which is theirs alone`)
	case s.Config().Freeze.AllowNewTestFiles:
		return h, refusal.WithFix(`run "sdlc freeze" again -- freeze.allow_new_test_files is on, ` +
			"so it adds them to the freeze")
	}
	return h, refusal
}

// requireFreshReviews re-asks the reviewed gates about the tree as it is now.
//
// An approval is stamped with what was in front of it, and that is checked
// when the gate it belongs to is recorded -- but nothing was checking it
// again afterwards. Between `code_review pass` and `commit pass` the code
// could be changed freely: the freeze covers test files, and the commit gate
// asked only that the tree be committed, not that it be the tree anybody
// reviewed. Adding a function to a source file after the review and
// committing it went through without a word.
//
// The subject for both review gates is the whole tree, and computing it stages
// the working tree into a temporary index, so it does not change when the work
// is committed. A story that goes straight from review to commit passes here
// untouched; one that was edited in between does not.
func requireFreshReviews(ctx context.Context, rd *reading, id string, record *model.Record) error {
	var stale, why []string
	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		err := requireReviews(ctx, rd, id, gate, record)
		if err == nil {
			continue
		}
		var known *sdlcerr.Error
		if !errors.As(err, &known) {
			return err
		}
		stale = append(stale, string(gate))
		why = append(why, known.Why)
	}
	if len(stale) == 0 {
		noteCarriedReviews(ctx, rd, id, record)
		return nil
	}
	// Both gates, not the first one found: a change to the tree makes every
	// review of it stale at once, and being sent back twice in a row is worse
	// than being told the whole of it.
	return sdlcerr.New(sdlcerr.ReviewsMissing,
		"the code being committed is not the code that was reviewed",
		strings.Join(why, "; ")).
		WithFix("send it back to " + strings.Join(stale, " and ") +
			": what changed after they approved has been reviewed by nobody")
}

// noteCarriedReviews puts on the record, once, each review of the work that
// stands only because its change stood across a rebase, by reviewer, with the
// base it was recorded on and the one the story is on now (US-128 AC-4, plan
// step 11). Only the approval was noted, so a commit gate that took both
// reviews across a rebase left a person nothing to read later (code-reviewer
// F-2 of the code review).
func noteCarriedReviews(ctx context.Context, rd *reading, id string, record *model.Record) {
	var named []string
	for _, gate := range []model.Gate{model.GateVerifierReview, model.GateCodeReview} {
		subject, err := gateSubject(ctx, rd, id, gate)
		if err != nil {
			return
		}
		for _, r := range rd.s.Config().Team.ReviewersFor(gate) {
			latest, ok := record.StandingReview(gate, r.Role)
			if !ok || isStale(ctx, rd, record, id, latest, subject) {
				continue
			}
			if c := carriedOf(rd, latest, subject, false); c != nil {
				named = append(named, latest.Role+" at "+string(gate)+" from base "+c.From)
			}
		}
	}
	if len(named) == 0 {
		return
	}
	noteCarried(record, rd.s.Now(), "the reviews by "+strings.Join(named, ", ")+" stand across a rebase that left "+
		"the change line for line as each reviewed it: to base "+short(rd.now.Base))
}

// requireCommitted holds the commit gate to its own name.
func requireCommitted(ctx context.Context, s *store.Store) error {
	clean, err := gitx.Clean(ctx, s.Root())
	if err != nil {
		return err
	}
	if !clean {
		why := "the gate records that this story reached trunk, and a working tree with changes in it has not"
		if id, ok := s.StoryWorktreeOf(); ok {
			// In its worktree the story is committed on its branch, and trunk
			// does not move until the story lands.
			why = "the gate records that the story is committed on " + store.StoryBranch(id) +
				", and a working tree with changes in it is not"
		}
		err := sdlcerr.New(sdlcerr.TreeNotCommitted, "the commit gate cannot pass while there is uncommitted work", why)
		// The one file a person may not know is theirs to commit: sdlc start
		// wrote it into a project initialised before traces, and with
		// .sdlc/stories tracked the gate refused on it with nothing to say
		// what it was (US-112, human advocate).
		if paths, lerr := gitx.Uncommitted(ctx, s.Root(), true); lerr == nil && slices.Contains(paths, scaffold.TraceIgnoreFile) {
			err = err.WithFix(commitVerb + scaffold.TraceIgnoreFile + " with the work: sdlc wrote it so that each story's " +
				model.TraceFile + " stays out of git, and it belongs in this story's commit; stash anything else " +
				`that does not belong to this story by path with "git stash push -- <path>", then record the gate`)
		}
		return err
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// requireFreeze holds the test gate to the thing it exists for.
func requireFreeze(ctx context.Context, rd *reading, id string, record *model.Record) error {
	s := rd.s
	lock, err := s.Lock()
	if err != nil {
		return err
	}
	switch {
	case lock == nil:
		return sdlcerr.New(sdlcerr.NotFrozen,
			"the test gate cannot pass until the tests are frozen",
			"nothing has been recorded, so a later edit to an acceptance test would "+
				"leave no trace, and every gate after this one assumes it would")
	case lock.Story != id:
		return sdlcerr.New(sdlcerr.NotFrozen,
			"the freeze on disk belongs to "+lock.Story+", not "+id,
			"a freeze covers one story's acceptance tests, and this one was taken "+
				"for a different story")
	}
	h, err := requireHeldTests(ctx, s, id, lock, rd.freezeAt(ctx, id, record))
	rd.trunkTests, rd.judged = h.accepted, err == nil
	return err
}

// requireDocuments refuses to record a pass for a gate whose documents are not
// on disk.
//
// The gates after this one read the documents, not the summary that said they
// exist. Checking here rather than asking the assistant to check is the whole
// argument of this tool: a gate nobody verifies is a gate that will eventually
// be passed on a story where the work did not happen.
//
// Only a pass is held to this. A gate can fail precisely because its work could
// not be done, and refusing to record that would leave the loop with no way to
// say so.
func requireDocuments(s *store.Store, id string, gate model.Gate) error {
	var missing []string
	for _, a := range model.ArtifactsFor(gate) {
		if !s.ArtifactStored(id, a) {
			missing = append(missing, a.Name+" ("+store.ArtifactPath(id, a)+")")
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return sdlcerr.New(sdlcerr.GateDocumentsMissing,
		string(gate)+" cannot pass until its documents are stored",
		"the gates after this one read "+strings.Join(missing, " and ")+
			", and nothing is there")
}

// requireCriteria refuses to pass Gate 1 for a story with nothing to test.
//
// Reading the criteria as a test author would is the conversation's job, but a
// story with none gives it nothing to read: Gate 3 would freeze tests for no
// behaviour, and every gate after it would check the work against an empty
// spec. A criterion with no text is no criterion.
func requireCriteria(s *store.Store, id string) error {
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	for _, ac := range story.AcceptanceCriteria {
		if strings.TrimSpace(ac.Text) != "" {
			return nil
		}
	}
	what := "dor cannot pass for " + quote(id) + ", which has no acceptance criteria"
	if len(story.AcceptanceCriteria) > 0 {
		// Criteria written in some other shape -- given/when/then, say -- are
		// there to a person reading the file and empty to the loop, which reads
		// only "text". Saying "none" would send that person looking for nothing.
		what = "dor cannot pass for " + quote(id) + ": none of its acceptance criteria has a \"text\""
	}
	return sdlcerr.New(sdlcerr.NoAcceptanceCriteria, what,
		"Gate 3 writes and freezes the tests from them, and with none there is nothing "+
			"to test and nothing to verify the work against")
}

// ranLine is each command a run passed, with the time it took.
func ranLine(commands []model.CommandRun) string {
	parts := make([]string, 0, len(commands))
	for _, c := range commands {
		parts = append(parts, fmt.Sprintf("%s (%s)", c.Name, humanTime(time.Duration(c.DurationMS)*time.Millisecond)))
	}
	return strings.Join(parts, ", ")
}
