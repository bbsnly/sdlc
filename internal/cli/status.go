package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

type nextUp struct {
	Story string `json:"story"`
	Title string `json:"title"`
}

type statusPayload struct {
	OK     bool   `json:"ok"`
	Active string `json:"active,omitempty"`
	Title  string `json:"title,omitempty"`
	// NotInBacklog is set when the active story has gone from the backlog, so
	// that an empty title is not mistaken for a story with no title.
	NotInBacklog bool `json:"not_in_backlog,omitempty"`
	// Session is the Claude Code session working the active story, the only
	// one the hook holds to it. Empty, nothing is enforced anywhere until a
	// session picks the story up.
	Session string            `json:"session,omitempty"`
	Gates   map[string]string `json:"gates,omitempty"`
	// Maturity is the record's: how hard the active story is worked (US-070).
	Maturity string `json:"maturity,omitempty"`
	// NextGate is where a resumed loop picks up. A skill reads this rather
	// than working out the gate order for itself, which is the kind of
	// derivation that drifts from the tool that enforces it.
	NextGate string         `json:"next_gate,omitempty"`
	Backlog  map[string]int `json:"backlog"`
	Next     *nextUp        `json:"next,omitempty"`
	Freeze   *freezeState   `json:"freeze,omitempty"`
	Cost     *costState     `json:"cost,omitempty"`
	// Staffing is "none" or "recorded" for the active story where the project
	// has the staffing on, so a session knows whether to ask for one.
	Staffing string `json:"staffing,omitempty"`
	// Disabled is every agent the team disables.
	Disabled []string `json:"disabled,omitempty"`
	// Findings is every finding the active story's reviews listed, with its
	// closings; Referred is those closed as referred, which are the person's.
	Findings []findingInfo `json:"findings,omitempty"`
	Referred []findingInfo `json:"referred,omitempty"`
	// Waiting is every story handed to a person and not yet answered. The
	// iteration ended when it was handed over, so nothing else here says so.
	Waiting []waitingStory `json:"waiting,omitempty"`
	// Held is every story a checkout of the repository holds, where the
	// repository has more than one checkout.
	Held []heldStory `json:"held,omitempty"`
	// Sandboxes are the active story's sandboxes, one for each agent that
	// asked for one with `sdlc sandbox` (US-127 AC-2).
	Sandboxes []sandboxInfo `json:"sandboxes,omitempty"`
	// Landing is whoever holds the landing lock, and WaitingToLand every stop
	// or remap waiting for it, read alike from every checkout of the
	// repository. Neither is a story handed to a person, which is Waiting.
	Landing       *landingState   `json:"landing,omitempty"`
	WaitingToLand []landingWaiter `json:"waiting_to_land,omitempty"`
	// Consolidate is how many stories have finished since the last
	// /sdlc:consolidate, where that is consolidate.nudge_after or more.
	Consolidate *consolidateState `json:"consolidate,omitempty"`
	// PreCommitPause is whether the active story's commit will wait for a
	// person, and why, said from the first gate until the commit gate passes
	// in the checkout that works the story, so that nobody learns of a pause
	// only when the gate refuses.
	PreCommitPause *pausePayload `json:"pre_commit_pause,omitempty"`
	// DecisionsUnread is how many decisions no ack of a person's has covered,
	// said at 0 too: a script reads 0 as read, and a key left out as an older
	// sdlc. DecisionsUnknown is every story whose record could not be read, so
	// its decisions are not in the count (US-131 AC-9).
	DecisionsUnread  int      `json:"decisions_unread"`
	DecisionsUnknown []string `json:"decisions_unknown,omitempty"`
	decisionsLine    string
	// RealRun is Gate 2's answer for the active story, needed or not-needed,
	// left out until Gate 2 records one: the verifier and the human advocate
	// compare it with ANALYSIS.md (US-137). OwedRuns is every landed story
	// whose real run a person still owes, and OwedRunsUnknown every landed
	// story whose record could not be read, so its run is not known.
	RealRun         string   `json:"real_run,omitempty"`
	OwedRuns        []string `json:"owed_runs,omitempty"`
	OwedRunsUnknown []string `json:"owed_runs_unknown,omitempty"`
	// BelowProduction is every done story whose last record is below production,
	// which a person may raise with sdlc promote.
	BelowProduction []belowProduction `json:"below_production,omitempty"`
	// Commands is what the active story's implementation gate ran, given only
	// where it holds a result, and whether that result is for the tree and
	// the commands as they are now.
	Commands *commandsState `json:"commands,omitempty"`
}

// pausePayload is what status says of the commit's pause. Approved is a pause
// a person has answered for the work as it stands, which then does not pause
// again; a pause that could not be decided is one that will.
type pausePayload struct {
	WillPause  bool        `json:"will_pause"`
	Approved   bool        `json:"approved"`
	Tier       string      `json:"tier"`
	TierPauses bool        `json:"tier_pauses"`
	Paths      []pausePath `json:"paths,omitempty"`
	Reasons    []string    `json:"reasons"`
}

// pausePath is a file the story changes and the glob it matched.
type pausePath struct {
	File string `json:"file"`
	Glob string `json:"glob"`
}

// commandsState is the implementation gate's result: current first, since it
// is what a reader asks.
type commandsState struct {
	Current  bool               `json:"current"`
	TreeHash string             `json:"tree_hash"`
	Results  []model.CommandRun `json:"results"`
}

// readCommands gives --json the active story's result, and nothing where its
// implementation gate holds none, and then with no git: plain status starts
// none. current is resultHolds against this checkout's tree and
// configuration, and false, with no hashing, where the story is held by
// another checkout, and false where the tree cannot be measured: status is
// where a person looks to see why the gate refuses, so it answers rather than
// fails (code review F-2).
func (v *statusView) readCommands(cmd *cobra.Command, cfg config.Config) {
	gate := v.record.Gates[model.GateImplementation]
	if !wantJSON(cmd) || gate.TreeHash == "" && len(gate.Commands) == 0 {
		return
	}
	state := &commandsState{TreeHash: gate.TreeHash, Results: gate.Commands}
	// A holder that cannot be read counts as held elsewhere: not current.
	if _, elsewhere, err := v.s.HeldElsewhere(v.payload.Active); err == nil && !elsewhere {
		if tree, err := v.s.ReviewSubject(cmd.Context()); err == nil {
			state.Current = resultHolds(gate, cfg, tree)
		} else {
			slog.Debug("status could not measure the tree", "story", v.payload.Active, "err", err)
		}
	}
	v.payload.Commands = state
}

// landingState is whoever holds the landing lock, as far as its lock can be
// trusted: story, command and since are there together or not at all.
type landingState struct {
	Story   string `json:"story,omitempty"`
	Command string `json:"command,omitempty"`
	Since   string `json:"since,omitempty"`
	PID     int    `json:"pid,omitempty"`
	// Gone is a holder whose process is not running, and TakeableFrom the
	// time a stop can take its lock from.
	Gone         bool   `json:"gone"`
	TakeableFrom string `json:"takeable_from,omitempty"`
}

// landingWaiter is a stop or a remap waiting for the landing lock, and the
// story of the running stop it waits for, where a running stop holds it.
type landingWaiter struct {
	Story   string `json:"story"`
	Command string `json:"command"`
	For     string `json:"for,omitempty"`
	Since   string `json:"since"`
	PID     int    `json:"pid"`
}

// waitingStory is one question the loop stopped to ask a person.
type waitingStory struct {
	Story   string `json:"story"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Message string `json:"message"`
	At      string `json:"at"`
}

// costState is what the story has cost so far, against what it was expected to.
// A runner reads this to decide whether to start another iteration; a person
// reads it to find out before the invoice does.
type costState struct {
	SpentUSD  float64 `json:"spent_usd"`
	BudgetUSD float64 `json:"budget_usd,omitempty"`
	Fraction  float64 `json:"fraction,omitempty"`
}

// freezeState is what the freeze looks like from outside: how many acceptance
// tests it covers, and whether they are still what was frozen. A skill reads
// this to know whether Gate 3 has actually happened.
type freezeState struct {
	Story   string   `json:"story"`
	At      string   `json:"at"`
	Files   int      `json:"files"`
	Intact  bool     `json:"intact"`
	Changed []string `json:"changed,omitempty"`
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show what the loop is working on and where it has got to",
		Long: "status answers three questions: which story is being worked on, which\n" +
			"gates it has passed, and what is waiting in the backlog.\n\n" +
			"It changes nothing, so it is safe to run at any point.",
		Example: "  sdlc status\n  sdlc status --json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runStatus(cmd) },
	}
}

// statusView is what `sdlc status` has read: the payload it emits, and the
// parts of it the text version prints from.
type statusView struct {
	s       *store.Store
	backlog *model.Backlog
	payload statusPayload
	record  *model.Record
	holders map[string]store.Holder
	shown   bool
}

func runStatus(cmd *cobra.Command) error {
	s, p, err := openStore(cmd)
	if err != nil {
		return err
	}
	active, err := s.Active()
	if err != nil {
		return err
	}
	backlog, err := s.Backlog()
	if err != nil {
		return err
	}

	waiting, err := waitingStories(s, backlog)
	if err != nil {
		return err
	}

	holders, shown := holdersShown(s)
	v := &statusView{s: s, backlog: backlog, holders: holders, shown: shown,
		payload: statusPayload{OK: true, Active: active, Backlog: countStatuses(backlog), Waiting: waiting}}
	if shown {
		v.payload.Held = heldStories(backlog, holders)
	}
	v.payload.Landing, v.payload.WaitingToLand = landingOf(s.LandingQueue())
	if active != "" {
		if err := v.readActive(cmd, p); err != nil {
			return err
		}
	} else if sel, ok := pickable(backlog, holders).Next(); ok && !isWaiting(waiting, sel.Story.ID) {
		// A waiting story is the one start would pick, and start refuses
		// it, so offering it as next up would send the reader into a wall.
		v.payload.Next = &nextUp{Story: sel.Story.ID, Title: sel.Story.Title}
	}

	v.payload.Consolidate = consolidateOf(s, backlog)
	unread := countUnreadDecisions(cmd.Context(), s, backlog, cmd.ErrOrStderr())
	v.payload.DecisionsUnread, v.payload.DecisionsUnknown, v.payload.decisionsLine = unread.total, unread.unknown, unread.line()
	v.payload.OwedRuns, v.payload.OwedRunsUnknown = unread.owed, unread.owedUnknown
	v.payload.BelowProduction = belowProductionOf(s, backlog, cmd.ErrOrStderr())

	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), v.payload)
	}
	v.print(cmd.OutOrStdout())
	return nil
}

// readActive fills in what the payload says of the story being worked on.
func (v *statusView) readActive(cmd *cobra.Command, p *config.Project) error {
	payload, s, active := &v.payload, v.s, v.payload.Active
	var err error
	if story, ok := v.backlog.Find(active); ok {
		payload.Title = story.Title
	} else {
		payload.NotInBacklog = true
	}
	if v.record, err = s.Record(active); err != nil {
		return err
	}
	record := v.record
	// Only said: status changes nothing, so the event is left to the next gate
	// or review that saves.
	gateHoursOver(p.Config.Budget, record).say(cmd.ErrOrStderr())
	payload.Gates = map[string]string{}
	for gate, result := range record.Gates {
		payload.Gates[string(gate)] = string(result.Status)
	}
	payload.Maturity = string(record.MaturityLevel())
	payload.RealRun = realRunWord(record)
	if next, ok := record.NextGate(); ok {
		payload.NextGate = string(next)
	}
	if payload.Freeze, err = describeFreeze(cmd.Context(), s, active, record); err != nil {
		return err
	}
	payload.Cost = describeCost(p.Config.Budget, record)
	payload.Findings = findingsOf(record)
	for _, f := range payload.Findings {
		if f.State == model.ClosedReferred {
			payload.Referred = append(payload.Referred, f)
		}
	}
	payload.Disabled = disabledAgents(p.Config.Team)
	if p.Config.Team.StaffingOn() {
		payload.Staffing = "none"
		if staffed(record) {
			payload.Staffing = "recorded"
		}
	}
	if id, held := s.WorkingSession(); held {
		payload.Session = id
	}
	payload.PreCommitPause = describePause(cmd.Context(), s, active, record)
	if co, err := s.Checkout(); err == nil {
		payload.Sandboxes = sandboxesOf(co.Common, active)
	}
	v.readCommands(cmd, p.Config)
	return nil
}

// describePause is what status says of the commit's pause, while the commit
// gate has not passed and only in the checkout that works the story, whose
// work the pause is measured on. A story that cannot be read from the backlog
// gets nothing: status says it is not there, and the commit gate refuses it
// for that.
func describePause(ctx context.Context, s *store.Store, id string, record *model.Record) *pausePayload {
	if record.Pass(model.GateCommit) || !workedHere(s, id) {
		return nil
	}
	pause, err := s.PauseFor(ctx, id, record, "")
	if err != nil {
		slog.Debug("status: the story's pause could not be decided", "err", err)
		return nil
	}
	out := &pausePayload{WillPause: pause.Pauses(), Tier: pause.Tier, TierPauses: pause.TierPauses, Reasons: pause.Reasons()}
	for _, m := range pause.Matches {
		out.Paths = append(out.Paths, pausePath{File: m.File, Glob: m.Glob})
	}
	// A person who has just approved the work is not told it will pause. The
	// tree is hashed, five git processes, only where an answer on the record
	// could be for it: status hashed no tree before, and a story nobody has
	// answered for waits whatever its tree (US-133 design review, perf F-1).
	if out.WillPause && slices.ContainsFunc(record.Approvals, model.Approval.AnswersCommit) {
		// Matched as the commit gate matches it, so that an approval that
		// stands across a rebase reads as approved here too (US-128 AC-12).
		rd := readingOf(s)
		if tree, err := rd.subject(ctx); err == nil && pause.WaitsWhere(record, rd.approvalStands(ctx, record, tree)) == "" {
			out.WillPause, out.Approved = false, true
		}
	}
	return out
}

// workedHere reports whether this checkout is the one that works the story,
// as far as the claims on it can tell.
func workedHere(s *store.Store, id string) bool {
	_, elsewhere, err := s.HeldElsewhere(id)
	return err == nil && !elsewhere
}

// printPause is status's line about the commit's pause.
func printPause(w io.Writer, p *pausePayload) {
	if p == nil {
		return
	}
	reasons := strings.Join(p.Reasons, "; ")
	switch {
	case p.Approved:
		fmt.Fprintf(w, "  pause  a person has approved the work as it stands, so the commit will not pause again: %s\n", reasons)
	case p.WillPause:
		fmt.Fprintf(w, "  pause  the commit will pause for a person's approval: %s\n", reasons)
	default:
		fmt.Fprintf(w, "  pause  the commit will not pause: %s\n", reasons)
	}
}

// print writes the status as text.
func (v *statusView) print(w io.Writer) {
	payload, s, active := &v.payload, v.s, v.payload.Active
	// An active story with no gate left is finished but not yet put
	// down, and calling that "in progress" would invite a session to
	// carry on working something that has nothing left to work.
	finished := active != "" && payload.NextGate == ""
	notHereNext := ""
	if active != "" {
		var notHere string
		notHere, notHereNext = notHeldHere(active, finished, v.holders, v.shown, s.HasLinkedWorktree())
		v.printActive(w, finished, notHere, notHereNext)
	} else {
		fmt.Fprintln(w, "No iteration running.")
	}
	printHeldFindings(w, payload.Findings)
	for _, f := range payload.Referred {
		printFinding(w, "referred", f)
	}
	fmt.Fprintf(w, "\n  backlog  %s\n", describeCounts(payload.Backlog))
	for _, ws := range payload.Waiting {
		fmt.Fprintf(w, "  waiting  %s  %s: %s\n", ws.Story, oneLine(ws.Type), oneLine(ws.Message))
	}
	for _, hs := range payload.Held {
		fmt.Fprintf(w, "  held     %s  %s\n", hs.Story, strings.TrimPrefix(heldIn(hs.Story, v.holders[hs.Story]), "held "))
	}
	for _, b := range payload.BelowProduction {
		fmt.Fprintf(w, "  hardening  %s\n", b.line())
	}
	if payload.Landing != nil {
		fmt.Fprintf(w, "  landing  %s\n", landingLine(payload.Landing))
	}
	for _, lw := range payload.WaitingToLand {
		fmt.Fprintf(w, "  to land  %s  sdlc %s, pid %d, since %s, waits for %s\n",
			lw.Story, lw.Command, lw.PID, lw.Since, cmp.Or(lw.For, "the landing lock"))
	}
	if payload.decisionsLine != "" {
		fmt.Fprintf(w, "\n%s\n", payload.decisionsLine)
	}
	if line := owedRunsLine(payload.OwedRuns, payload.OwedRunsUnknown); line != "" {
		fmt.Fprintln(w, line)
	}
	v.printAdvice(w, finished, notHereNext)
	if payload.Consolidate != nil {
		fmt.Fprintln(w, consolidateLine(payload.Consolidate))
	}
}

// landingOf is what status says of the landing lock and of who waits for it.
// Every value comes from the store, which passes on only what it can trust of
// a lock.
func landingOf(q store.Landings) (*landingState, []landingWaiter) {
	var state *landingState
	if l := q.Landing; l != nil {
		state = &landingState{Story: l.Story, Command: string(l.Command), Since: l.Since, PID: l.PID,
			Gone: l.Gone, TakeableFrom: l.From}
	}
	var waiting []landingWaiter
	for _, w := range q.Waiting {
		waiting = append(waiting, landingWaiter{Story: w.Story, Command: string(w.Command), For: w.For, Since: w.Since, PID: w.PID})
	}
	return state, waiting
}

// landingLine is status's line for whoever holds the landing lock. Only a
// running stop is a story landing: a remap holds the lock without landing
// anything, and a holder that has gone is landing nothing.
func landingLine(l *landingState) string {
	who := "another command"
	if l.Story != "" {
		who = "sdlc " + l.Command + " " + l.Story
	}
	switch {
	case l.Gone:
		return fmt.Sprintf("none: %s left the landing lock, and pid %d is not running; a stop can take it from about %s",
			who, l.PID, l.TakeableFrom)
	case l.Story != "" && l.Command == string(store.LandingStop):
		return fmt.Sprintf("%s  sdlc stop, pid %d%s", l.Story, l.PID, clause("since", l.Since))
	case l.PID > 0:
		return fmt.Sprintf("none: %s holds the landing lock, pid %d%s", who, l.PID, clause("since", l.Since))
	}
	return "none: " + who + " holds the landing lock"
}

// clause is ", name value" for a status line, or nothing where value is "".
func clause(name, value string) string {
	if value == "" {
		return ""
	}
	return ", " + name + " " + value
}

// printActive prints the story being worked on and where it has got to.
func (v *statusView) printActive(w io.Writer, finished bool, notHere, notHereNext string) {
	payload, active, record := &v.payload, v.payload.Active, v.record
	state := "in progress"
	if finished {
		state = "finished   "
	}
	title := oneLine(payload.Title)
	if payload.NotInBacklog {
		title = "(not in the backlog)"
	}
	fmt.Fprintf(w, "%s  %s  %s%s\n\n", active, state, title, notHere)
	printGates(w, record)
	fmt.Fprintf(w, "\n  maturity  %s\n", payload.Maturity)
	printFreeze(w, payload.Freeze)
	printCost(w, payload.Cost)
	if payload.Staffing != "" {
		fmt.Fprintf(w, "\n  staffing  %s\n", describeStaffing(v.s.Config().Team, record))
	}
	if payload.NextGate != "" {
		fmt.Fprintf(w, "\n  next   %s\n", payload.NextGate)
	}
	printPause(w, payload.PreCommitPause)
	if len(payload.Sandboxes) > 0 {
		fmt.Fprintln(w)
		for _, sb := range payload.Sandboxes {
			fmt.Fprintf(w, "  sandbox  %s  %s\n", sb.Agent, sb.Path)
		}
	}
	if payload.NextGate != "" {
		gate := model.Gate(payload.NextGate)
		names, counts := failuresSince(record, gate)
		for _, name := range names {
			fmt.Fprintf(w, "  %s has failed %d %s at %s; a person is asked at %d\n", name, counts[name],
				plural(counts[name], "time", "times"), gate, v.s.Config().Team.RetriesAllowed()+1)
		}
	}
	if team := v.s.Config().Team; teamHasNews(team) {
		fmt.Fprintln(w)
		sayTeam(w, team, gateDisabled(team))
		if payload.NextGate != "" {
			sayByHand(w, team, model.Gate(payload.NextGate))
		}
	}
	// Started from a terminal, or with the record of the session
	// spoiled, the story holds no session, and nothing tells the
	// sessions in the repository so: the hook speaks only in the one
	// working it. Not for a story that cannot be carried on, where it
	// would send the reader towards a commit that is refused.
	if payload.Session == "" && !finished && !payload.NotInBacklog && notHereNext == "" {
		fmt.Fprint(w, "\n  No Claude Code session is working it, so nothing is enforced "+
			"until a person picks it up by typing /sdlc:next in Claude Code.\n")
	}
}

// printAdvice closes the status with what a person does next.
func (v *statusView) printAdvice(w io.Writer, finished bool, notHereNext string) {
	payload, s, active := &v.payload, v.s, v.payload.Active
	switch {
	case payload.NotInBacklog:
		// Carrying on would end at the commit gate, which refuses a story
		// whose risk tier it cannot read.
		fmt.Fprintf(w, "\n%s is not in %s any more, so it cannot be committed. "+
			"Put it back, or run `sdlc stop` to end the iteration.\n", active, s.Config().Backlog.Path)
	case finished && inItsWorktree(s, active):
		// Not done until it lands, and the stop here is what lands it.
		fmt.Fprintf(w, "\nEvery gate has passed. Run `sdlc stop` here to land it on %s.\n", trunkName(s))
	case finished:
		fmt.Fprint(w, "\nEvery gate has passed. Run `sdlc stop` to end the iteration.\n")
	case notHereNext != "":
		fmt.Fprintf(w, "\n%s\n", notHereNext)
	case active == "" && payload.Next == nil && len(payload.Waiting) > 0:
		waiting := payload.Waiting[0].Story
		fmt.Fprintf(w, "\nA person answers first, in Claude Code or in their own terminal: `/sdlc:approve %s`, or `sdlc approve %s`, "+
			"or `sdlc approve %s --reject \"why\"`.\n", waiting, waiting, waiting)
	case active != "":
		fmt.Fprint(w, "\nA person types /sdlc:next in Claude Code to carry on, "+
			"or runs `sdlc stop` to put it down.\n")
	case payload.Next != nil:
		fmt.Fprintf(w, "  next up  %s  %s\n", payload.Next.Story, oneLine(payload.Next.Title))
		fmt.Fprint(w, "\nA person runs `sdlc start`, or types /sdlc:next in Claude Code, to begin.\n")
	default:
		fmt.Fprint(w, nothingToStart(v.backlog, s.Config().Backlog.Path, elsewhere(v.backlog, v.holders)))
	}
}

// notHeldHere is what the story line adds about an iteration this checkout is
// not the one to carry on: its active names a story another checkout holds, or
// one nobody holds, which start passes over where there is another checkout.
// next is what status then closes with instead of sending the reader to carry
// on, which start here would refuse. Nothing for a finished story, which only
// "sdlc stop" is left to do.
//
// linked is whether the repository has a linked worktree. Without one, start
// carries on an active nothing holds, as decideStart does, so status says
// nothing about it: a claim naming a gone checkout shows holders, and status
// said start would not resume a story it did.
func notHeldHere(active string, finished bool, holders map[string]store.Holder, shown, linked bool) (mark, next string) {
	if !shown || finished {
		return "", ""
	}
	h, ok := holders[active]
	switch {
	case !ok && !linked:
		return "", ""
	case !ok:
		return `  (held by no checkout: "sdlc start" here does not resume it, and picks from the backlog)`,
			"`sdlc start` here will not carry " + active + " on; a person runs `sdlc stop` to put it down."
	case h.Tied():
		return "  (" + heldIn(active, h) + ")",
			"More than one checkout names " + active + ": a person keeps the one whose session they recognise, " +
				"and runs `sdlc stop` in each of the others."
	case !h.Live:
		return "  (" + heldIn(active, h) + ")",
			"The checkout holding " + active + " is gone: a person moves it here with " +
				"`/sdlc:release " + active + " --reason \"" + checkoutGone + "\"`, or `sdlc release " + active + " --reason \"" +
				checkoutGone + "\"` in their own terminal, with their own words in the quotes where they have them, " +
				"then `sdlc start " + active + "`."
	case !h.Here:
		return "  (" + heldIn(active, h) + ")",
			"This checkout's copy of " + active + " is stale: a person runs `sdlc stop` here to put it down, " +
				"and the story carries on in the checkout named above."
	}
	return "", ""
}

// checkoutGone is the reason status gives a release of a story from a checkout
// that is gone: a reason, where "..." pasted as it stood recorded three dots.
const checkoutGone = "the checkout that held it is gone"

// waitingStories is every story handed to a person that nobody has answered.
func waitingStories(s *store.Store, b *model.Backlog) ([]waitingStory, error) {
	var waiting []waitingStory
	for i := range b.Stories {
		story := &b.Stories[i]
		if story.Status != model.StatusAwaitingHuman {
			continue
		}
		record, err := s.Record(story.ID)
		if err != nil {
			return nil, err
		}
		if e, ok := record.PendingEscalation(); ok {
			waiting = append(waiting, waitingStory{
				Story: story.ID, Title: story.Title, Type: e.Type, Message: e.Message, At: e.At,
			})
		}
	}
	return waiting, nil
}

func isWaiting(waiting []waitingStory, id string) bool {
	for _, ws := range waiting {
		if ws.Story == id {
			return true
		}
	}
	return false
}

// describeFreeze reports the freeze as it applies to this story. A freeze taken
// for a different story is stale, and reporting it here would be worse than
// reporting nothing: a skill would read it as this story's tests being locked.
//
// In the story's own worktree a frozen test that only trunk changed is not one
// that changed since, as no gate holds it against the story.
func describeFreeze(ctx context.Context, s *store.Store, story string, record *model.Record) (*freezeState, error) {
	lock, err := s.Lock()
	if err != nil || lock == nil || lock.Story != story {
		return nil, err
	}
	changed := verifyFreeze(s, lock)
	if len(changed) > 0 && record.Cut != "" && inItsWorktree(s, story) {
		if h, err := heldTests(ctx, s, story, lock, freezeAt{cut: record.Cut, forks: forksOf(record), base: record.Base}); err == nil {
			changed = h.broken
		}
	}
	return &freezeState{
		Story: lock.Story, At: lock.At, Files: len(lock.Files),
		Intact: len(changed) == 0, Changed: changed,
	}, nil
}

func printFreeze(w io.Writer, f *freezeState) {
	switch {
	case f == nil:
		fmt.Fprintf(w, "\n  tests  not frozen\n")
	case f.Intact:
		fmt.Fprintf(w, "\n  tests  %s frozen at %s\n", countFiles(f.Files), oneLine(f.At))
	default:
		fmt.Fprintf(w, "\n  tests  %s frozen at %s, and %s changed since\n",
			countFiles(f.Files), oneLine(f.At), oneLine(strings.Join(f.Changed, ", ")))
	}
}

func countStatuses(b *model.Backlog) map[string]int {
	counts := map[string]int{}
	for i := range b.Stories {
		counts[string(b.Stories[i].Status)]++
	}
	return counts
}

// describeCounts renders the backlog in the order a story moves through it, so
// the same backlog always reads the same way.
func describeCounts(counts map[string]int) string {
	var parts []string
	seen := map[string]bool{}
	for _, s := range model.Statuses {
		if n := counts[string(s)]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ReplaceAll(string(s), "_", " ")))
			seen[string(s)] = true
		}
	}
	// A status the backlog invented still gets counted rather than vanishing.
	var extra []string
	for name := range counts {
		if !seen[name] {
			extra = append(extra, fmt.Sprintf("%d %s", counts[name], name))
		}
	}
	sort.Strings(extra)
	parts = append(parts, extra...)

	if len(parts) == 0 {
		return "empty"
	}
	return strings.Join(parts, " · ")
}

// describeCost is nil until something has been spent or a budget is set, so a
// project that does not track cost never has to look at a line about it.
func describeCost(b config.Budget, record *model.Record) *costState {
	spent := record.SpentUSD()
	if spent == 0 && b.PerStoryUSD <= 0 {
		return nil
	}
	c := &costState{SpentUSD: spent, BudgetUSD: b.PerStoryUSD}
	if b.PerStoryUSD > 0 {
		c.Fraction = spent / b.PerStoryUSD
	}
	return c
}

func printCost(w io.Writer, c *costState) {
	switch {
	case c == nil:
	case c.BudgetUSD > 0:
		fmt.Fprintf(w, "  cost   %s of %s (%s)\n", money(c.SpentUSD), money(c.BudgetUSD), percent(c.Fraction))
	default:
		fmt.Fprintf(w, "  cost   %s\n", money(c.SpentUSD))
	}
}
