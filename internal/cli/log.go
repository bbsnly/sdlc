package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

// Where an entry's range came from. A range read from commit messages is a
// guess the record could not make for itself, and says so.
const (
	rangeFromRecord  = "record"
	rangeFromMessage = "message"
	rangeUnknown     = "unknown"
)

// Where the log starts.
const (
	sinceAcknowledged = "acknowledged"
	sinceFlag         = "flag"
	sinceAll          = "all"
	sinceNone         = "none"
)

type logPayload struct {
	OK bool `json:"ok"`
	// Since is the commit the log starts after. A story whose commits end in
	// its history was already read. Absent when the log shows every story.
	Since       string     `json:"since,omitempty"`
	SinceSource string     `json:"since_source"`
	Entries     []logEntry `json:"entries"`
}

// logEntry is one committed story, as somebody reading trunk after it needs it:
// where its commits are, and what it took to get them there.
type logEntry struct {
	Story string `json:"story"`
	Title string `json:"title"`
	// NotInBacklog is set when the story has gone from the backlog, so that an
	// empty title is not mistaken for a story with no title.
	NotInBacklog bool   `json:"not_in_backlog,omitempty"`
	CommittedAt  string `json:"committed_at"`
	CommitBase   string `json:"commit_base,omitempty"`
	Commit       string `json:"commit,omitempty"`
	RangeSource  string `json:"range_source"`
	// OffBranch is an end commit HEAD's history does not hold, and Missing one
	// this repository does not have at all: rewritten away, or never fetched.
	// Neither can be placed against the commit the log starts after, so both
	// are always listed.
	OffBranch bool `json:"off_branch,omitempty"`
	// RangeUnknown says which kind of unknown: the commit gate recorded no
	// range deliberately, rather than recording none at all.
	RangeUnknown bool `json:"range_unknown,omitempty"`
	// HeadPastCommit is HEAD when the commit gate passed, where it was past
	// the range's end.
	HeadPastCommit string           `json:"head_past_commit,omitempty"`
	Missing        bool             `json:"missing,omitempty"`
	Rounds         map[string]int   `json:"rounds,omitempty"`
	Blocks         []logBlock       `json:"blocks,omitempty"`
	ReviewCounts   []logReviewCount `json:"review_counts,omitempty"`
	Findings       []findingInfo    `json:"findings,omitempty"`
	Reopened       []logEvent       `json:"reopened,omitempty"`
	Unfrozen       []logEvent       `json:"unfrozen,omitempty"`
	Escalations    []logEscalation  `json:"escalations,omitempty"`
	SpentUSD       float64          `json:"spent_usd"`
	// Staffing is who the story was said to need and what each was asked for,
	// with every change to it. StaffingEvents is the record's own line for each
	// change, which is all that is left where an sdlc from before the staffing
	// wrote the record since.
	Staffing       *logStaffing `json:"staffing,omitempty"`
	StaffingEvents []logEvent   `json:"staffing_events,omitempty"`
	// Failures is every failed run of an agent the session reported, with its
	// reason, so a failure is seen before the budget for it is spent.
	Failures []logEvent `json:"failures,omitempty"`
	// LandedWithoutPause is the commit gate's latest pass where nothing paused
	// it for a person: what was committed without their sign-off.
	LandedWithoutPause []logEvent `json:"landed_without_pause,omitempty"`
	// Decisions is every implementation decision the loop recorded on the
	// story with `sdlc decide`, in the order made (US-131 AC-3).
	Decisions []logDecision `json:"decisions,omitempty"`
	// MaturityDeclines is every finding declined for the maturity the story was
	// worked at. One made at code_review is judged by no agent after it, so the
	// log, which a person reads and acknowledges, is where it reaches one
	// (architect F-2, security F-3).
	MaturityDeclines []logDecline `json:"maturity_declines,omitempty"`
	// HeldBy is the checkout holding a story not yet finished, where the
	// repository has more than one.
	HeldBy string `json:"held_by,omitempty"`
	heldIn string
}

type logStaffing struct {
	Agents     []staffedInfo     `json:"agents"`
	Amendments []model.Amendment `json:"amendments"`
}

type logBlock struct {
	Gate  string `json:"gate"`
	Role  string `json:"role"`
	Round int    `json:"round"`
	Note  string `json:"note,omitempty"`
}

// logReviewCount is one review's counts, where it has any. A row per review and
// not per reviewer, so that no round overwrites another.
type logReviewCount struct {
	Gate      string `json:"gate"`
	Role      string `json:"role"`
	Round     int    `json:"round"`
	Important *int   `json:"important,omitempty"`
	Nits      *int   `json:"nits,omitempty"`
}

// logDecision is one decision, as `sdlc decide` recorded it.
type logDecision struct {
	At       string   `json:"at"`
	Gate     string   `json:"gate"`
	By       string   `json:"by,omitempty"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Chosen   string   `json:"chosen,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

// logDecline is one finding declined for maturity.
type logDecline struct {
	Gate string `json:"gate"`
	Role string `json:"role"`
	ID   string `json:"id"`
	File string `json:"file,omitempty"`
	Text string `json:"text"`
}

type logEvent struct {
	At      string `json:"at"`
	Message string `json:"message"`
}

type logEscalation struct {
	At       string `json:"at"`
	Type     string `json:"type"`
	Message  string `json:"message"`
	Resolved bool   `json:"resolved"`
}

func newLogCmd() *cobra.Command {
	var since string
	var all bool
	cmd := &cobra.Command{
		Use:   "log",
		Short: "List the stories committed to trunk, and what each one went through",
		Long: "log lists every story whose commit gate has passed, oldest first: the\n" +
			"commits it landed in, how many rounds each gate's reviews took, what\n" +
			"blocked, and what is worth a second look -- a freeze lifted, gates\n" +
			"reopened, a question handed to a person, what it cost.\n\n" +
			"It starts after the last commit a person acknowledged, when there is one.\n" +
			"--since starts after another commit, and --all lists every story.\n\n" +
			"A range can hold commits somebody else made in the same window, so it is\n" +
			"a list to read, not a list to revert. log changes nothing.",
		Example: "  sdlc log\n  sdlc log --since HEAD~20\n  sdlc log --all --json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return runLog(cmd, since, all) },
	}
	cmd.Flags().StringVar(&since, "since", "",
		"list the stories committed after this commit, instead of after the last one acknowledged")
	cmd.Flags().BoolVar(&all, "all", false, "list every committed story, whatever has been acknowledged")
	return cmd
}

func runLog(cmd *cobra.Command, since string, all bool) error {
	sinceGiven := cmd.Flags().Changed("since")
	if all && sinceGiven {
		return usage(cmd, "--since and --all cannot be used together: --all already lists every story")
	}
	s, _, err := openStore(cmd)
	if err != nil {
		return err
	}
	backlog, err := s.Backlog()
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	head, err := gitx.Head(ctx, s.Root())
	if err != nil {
		return err
	}

	payload := logPayload{OK: true, Entries: []logEntry{}}
	if err := startLogAfter(ctx, s, &payload, since, all, sinceGiven); err != nil {
		return err
	}
	if err := listCommitted(ctx, s, backlog, head, &payload, cmd.ErrOrStderr()); err != nil {
		return err
	}
	// The stories are listed in name order, so two committed in the
	// same second read the same way every time.
	sort.SliceStable(payload.Entries, func(i, j int) bool {
		return payload.Entries[i].CommittedAt < payload.Entries[j].CommittedAt
	})

	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), payload)
	}
	printLog(cmd.OutOrStdout(), payload)
	return nil
}

// startLogAfter sets the commit the log starts after, and where that came from.
func startLogAfter(ctx context.Context, s *store.Store, payload *logPayload, since string, all, sinceGiven bool) error {
	var err error
	switch {
	case all:
		payload.SinceSource = sinceAll
	case sinceGiven:
		payload.SinceSource = sinceFlag
		if payload.Since, err = gitx.Resolve(ctx, s.Root(), since); err != nil {
			if !gitx.NamesNoCommit(err) {
				return err
			}
			return sdlcerr.New(sdlcerr.BadArgument,
				"--since "+quote(since)+" names no commit in this repository",
				"the log starts after the commit --since names, and git cannot read that as one").
				WithFix(`give a commit git knows: a hash, a tag, or a name like HEAD~20`).
				WithCause(err)
		}
	default:
		payload.Since, payload.SinceSource, err = acknowledged(ctx, s)
	}
	return err
}

// listCommitted adds an entry for each committed story the log has not already
// shown as read.
func listCommitted(ctx context.Context, s *store.Store, backlog *model.Backlog, head string, payload *logPayload,
	warn io.Writer,
) error {
	ids, err := s.StoriesOnDisk()
	if err != nil {
		return err
	}
	var claimed shownClaims
	claimed.holders, claimed.shown = holdersShown(s)
	for _, id := range ids {
		records, err := committedRecords(s, id, warn)
		if err != nil {
			return err
		}
		for _, record := range records {
			if err := listOne(ctx, s, backlog, head, payload, record, claimed); err != nil {
				return err
			}
		}
	}
	return nil
}

// shownClaims is what holdersShown gave: who holds each story, and whether to
// say so.
type shownClaims struct {
	holders map[string]store.Holder
	shown   bool
}

// listOne adds the entry of one committed record, where the log has not already
// shown it as read.
func listOne(ctx context.Context, s *store.Store, backlog *model.Backlog, head string, payload *logPayload,
	record *model.Record, claimed shownClaims,
) error {
	entry := describeCommitted(record, backlog)
	if h, ok := claimed.holders[record.Story]; ok && claimed.shown {
		entry.HeldBy, entry.heldIn = h.Checkout, heldIn(record.Story, h)
	}
	read, err := placeAndCheck(ctx, s.Root(), head, payload.Since, &entry, record)
	if err != nil {
		return err
	}
	if !read {
		payload.Entries = append(payload.Entries, entry)
	}
	return nil
}

// committedRecords is the records of a story that passed the commit gate: those
// sdlc promote kept, lowest level first, then the live one. A kept record that
// cannot be read is said on warn and left out (red-team F-12).
func committedRecords(s *store.Store, id string, warn io.Writer) ([]*model.Record, error) {
	kept, skipped, err := s.KeptRecords(id)
	if err != nil {
		return nil, err
	}
	warnSkipped(warn, skipped)
	var out []*model.Record
	for _, k := range kept {
		if k.Record.Pass(model.GateCommit) {
			out = append(out, k.Record)
		}
	}
	record, err := s.Record(id)
	if err != nil {
		return nil, err
	}
	if record.Pass(model.GateCommit) {
		out = append(out, record)
	}
	return out, nil
}

// placeAndCheck places the entry's range, and reports whether the commit the
// log starts after has already read it.
func placeAndCheck(ctx context.Context, root, head, since string, entry *logEntry, record *model.Record) (bool, error) {
	if err := placeRange(ctx, root, head, entry, record); err != nil {
		return false, err
	}
	return alreadyRead(ctx, root, since, *entry)
}

// acknowledged is the commit the log starts after by default. A file that names
// no commit git has is refused rather than read as none: listing every story
// again would bury the new ones under everything already read.
func acknowledged(ctx context.Context, s *store.Store) (string, string, error) {
	named, ok, err := s.Acknowledged()
	if err != nil || !ok {
		return "", sinceNone, err
	}
	sha, err := gitx.Resolve(ctx, s.Root(), named)
	if err != nil {
		if !gitx.NamesNoCommit(err) {
			return "", "", err
		}
		return "", "", sdlcerr.New(sdlcerr.AcknowledgedUnknown,
			store.AcknowledgedFile+" names "+quote(named)+", which is no commit in this repository",
			"the log starts after the last commit a person acknowledged, and git cannot read that as one").
			WithCause(err)
	}
	return sha, sinceAcknowledged, nil
}

// describeCommitted is what the record says about a committed story, apart
// from where its commits are.
func describeCommitted(r *model.Record, b *model.Backlog) logEntry {
	e := logEntry{Story: r.Story, CommittedAt: r.Gates[model.GateCommit].At, SpentUSD: r.SpentUSD()}
	if story, ok := b.Find(r.Story); ok {
		e.Title = story.Title
	} else {
		e.NotInBacklog = true
	}
	noteReviews(&e, r)
	e.Findings = findingsOf(r)
	noteEvents(&e, r)
	noteStaffing(&e, r)
	for _, d := range r.MaturityDeclines() {
		e.MaturityDeclines = append(e.MaturityDeclines, logDecline{
			Gate: string(d.Gate), Role: d.Role, ID: d.Finding.ID, File: d.Finding.Path, Text: d.Finding.Text,
		})
	}
	for _, esc := range r.Escalations {
		e.Escalations = append(e.Escalations, logEscalation{
			At: esc.At, Type: esc.Type, Message: esc.Message, Resolved: esc.Resolved,
		})
	}
	return e
}

// noteReviews counts the rounds each gate's reviews took, and what blocked.
func noteReviews(e *logEntry, r *model.Record) {
	for _, rev := range r.Reviews {
		if rev.Round > e.Rounds[string(rev.Gate)] {
			if e.Rounds == nil {
				e.Rounds = map[string]int{}
			}
			e.Rounds[string(rev.Gate)] = rev.Round
		}
		if rev.Verdict == model.VerdictBlock {
			e.Blocks = append(e.Blocks, logBlock{Gate: string(rev.Gate), Role: rev.Role, Round: rev.Round, Note: rev.Note})
		}
		important, nits := usableCount(rev.Important), usableCount(rev.Nits)
		if important != nil || nits != nil {
			e.ReviewCounts = append(e.ReviewCounts, logReviewCount{Gate: string(rev.Gate), Role: rev.Role, Round: rev.Round,
				Important: important, Nits: nits})
		}
	}
}

// noteEvents lists the events worth a second look.
func noteEvents(e *logEntry, r *model.Record) {
	for _, ev := range r.Events {
		switch {
		case ev.Type == model.EventGatesReopened:
			e.Reopened = append(e.Reopened, logEvent{At: ev.At, Message: ev.Message})
		// Lifting a finished story's freeze is the loop tidying up, not
		// somebody changing the tests.
		case ev.Type == "unfreeze" && ev.Message != finishedUnfreeze:
			e.Unfrozen = append(e.Unfrozen, logEvent{At: ev.At, Message: ev.Message})
		case ev.Type == model.EventStaffingSet || ev.Type == model.EventStaffingAmend || ev.Type == model.EventStaffingAssign:
			e.StaffingEvents = append(e.StaffingEvents, logEvent{At: ev.At, Message: ev.Type + ": " + ev.Message})
		case ev.Type == model.EventAgentFailure:
			// The reason is a model's, quoted so it cannot end the line.
			e.Failures = append(e.Failures, logEvent{At: ev.At, Message: "failed " + ev.Message + ": " + quote(ev.Reason)})
		case ev.Type == model.EventGate && ev.Message == model.GateEvent(model.GateCommit, model.GatePass):
			// Only the latest pass says what was committed.
			e.LandedWithoutPause = nil
		case ev.Type == model.EventLandedWithoutPause:
			e.LandedWithoutPause = []logEvent{{At: ev.At, Message: ev.Message + approvedAfter(r, ev.At)}}
		case ev.Type == model.EventDecision:
			c := ev.Decision()
			e.Decisions = append(e.Decisions, logDecision{At: ev.At, Gate: string(c.Gate), By: c.By,
				Question: c.Question, Options: c.Options, Chosen: c.Chosen, Reason: c.Reason})
		}
	}
}

// approvedAfter names a person's approval of the story's work given after a
// landing without a pause: the landing asks again of a story rebased or
// changed, and a person who answered then did sign off on what landed, or on
// a tree before it. The line is kept either way, with the answer beside it, so
// an approval given for other work hides nothing.
func approvedAfter(r *model.Record, at string) string {
	since, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return ""
	}
	for _, a := range slices.Backward(r.Approvals) {
		given, err := time.Parse(time.RFC3339, a.At)
		if err == nil && given.After(since) && a.Decision == model.DecisionApproved && a.AnswersCommit() {
			return "; a person approved the story's work after it, at " + a.At
		}
	}
	return ""
}

// noteStaffing copies the staffing the record holds, if it holds one.
func noteStaffing(e *logEntry, r *model.Record) {
	if !staffed(r) {
		return
	}
	e.Staffing = &logStaffing{Agents: staffingInfos(r), Amendments: append([]model.Amendment{}, r.Staffing.Amendments...)}
	// Who a changed path brought back when the code review last passed, as
	// the record keeps it: the log is read after the change is gone from
	// the tree, and without this a reviewer that reviewed read as left out.
	for i, a := range e.Staffing.Agents {
		if r.LeftOut(a.Agent) {
			e.Staffing.Agents[i].BroughtBackBy = r.Staffing.BroughtBack[a.Agent]
		}
	}
}

// placeRange finds where a committed story's commits are. The record says,
// when an sdlc that kept it passed the commit gate. Otherwise the commits in
// HEAD's history whose messages name the story stand in: the newest ends the
// range, and the one before the oldest starts it. Nothing else is guessed: a
// range worked out from timestamps would look right and be wrong.
func placeRange(ctx context.Context, root, head string, e *logEntry, r *model.Record) error {
	// Above the fall-through on purpose: the commit gate watched this story's
	// commits and said no single range holds only them, and the messages are
	// text a session wrote -- the answer this record has ruled out.
	if r.RangeUnknown && r.Commit == "" {
		e.RangeSource, e.RangeUnknown = rangeUnknown, true
		return nil
	}
	if r.Commit == "" {
		e.RangeSource = rangeUnknown
		if head == gitx.NoCommits {
			return nil
		}
		named, err := gitx.CommitsNaming(ctx, root, r.Story)
		if err != nil || len(named) == 0 {
			return err
		}
		// Found in HEAD's history, so on this branch by construction.
		e.CommitBase, e.Commit, e.RangeSource = named[len(named)-1].Parent, named[0].Hash, rangeFromMessage
		return nil
	}

	// What the record names is text somebody could have edited, so the entry
	// carries the commit git reads it as, and only that reaches git again. Only
	// git saying there is no such commit makes it missing: git that stopped
	// running has said nothing about it.
	e.CommitBase, e.Commit, e.RangeSource = r.CommitBase, r.Commit, rangeFromRecord
	e.HeadPastCommit = r.HeadPastCommit
	commit, unresolved := gitx.Resolve(ctx, root, r.Commit)
	if unresolved != nil {
		e.Missing = gitx.NamesNoCommit(unresolved)
		if !e.Missing {
			return unresolved
		}
		return nil
	}
	e.Commit = commit
	if r.CommitBase != "" {
		if base, err := gitx.Resolve(ctx, root, r.CommitBase); err == nil {
			e.CommitBase = base
		}
	}
	// A branch with no commits yet, such as a new orphan branch, holds none of
	// the commits the repository has.
	if head == gitx.NoCommits {
		e.OffBranch = true
		return nil
	}
	onBranch, err := gitx.IsAncestor(ctx, root, e.Commit, head)
	e.OffBranch = !onBranch
	return err
}

// alreadyRead reports whether a story's commits end in the history of the
// commit the log starts after. One that cannot be placed never is.
func alreadyRead(ctx context.Context, root, since string, e logEntry) (bool, error) {
	if since == "" || e.RangeSource == rangeUnknown || e.Missing || e.OffBranch {
		return false, nil
	}
	return gitx.IsAncestor(ctx, root, e.Commit, since)
}

func printLog(w io.Writer, p logPayload) {
	if len(p.Entries) == 0 {
		printNothingLogged(w, p)
		return
	}
	switch p.SinceSource {
	case sinceAcknowledged:
		fmt.Fprintf(w, "Committed since %s, the last commit acknowledged:\n\n", shortCommit(p.Since))
	case sinceFlag:
		fmt.Fprintf(w, "Committed since %s:\n\n", shortCommit(p.Since))
	}

	for i, e := range p.Entries {
		if i > 0 {
			fmt.Fprintln(w)
		}
		printLogEntry(w, e)
	}
}

// printNothingLogged says that the log has no story to list.
func printNothingLogged(w io.Writer, p logPayload) {
	switch p.SinceSource {
	case sinceAcknowledged:
		fmt.Fprintf(w, "No story has been committed since %s, the last commit acknowledged. "+
			"`sdlc log --all` lists every one.\n", shortCommit(p.Since))
	case sinceFlag:
		fmt.Fprintf(w, "No story has been committed since %s.\n", shortCommit(p.Since))
	default:
		fmt.Fprintln(w, "No story has been committed yet.")
	}
}

// printLogEntry prints one committed story and what it went through.
func printLogEntry(w io.Writer, e logEntry) {
	title := oneLine(e.Title)
	if e.NotInBacklog {
		title = "(not in the backlog)"
	}
	fmt.Fprintf(w, "%s  %s  %s\n", describeRange(e), e.Story, title)
	printLogRange(w, e)
	printLogReviews(w, e)
	for _, ev := range e.Reopened {
		fmt.Fprintf(w, "  reopened   %s\n", oneLine(ev.Message))
	}
	for _, ev := range e.Unfrozen {
		fmt.Fprintf(w, "  unfrozen   %s\n", oneLine(ev.Message))
	}
	for _, ev := range e.Failures {
		fmt.Fprintf(w, "  %s\n", oneLine(ev.Message))
	}
	for _, ev := range e.LandedWithoutPause {
		fmt.Fprintf(w, "  no pause   %s\n", oneLine(ev.Message))
	}
	for _, d := range e.Decisions {
		fmt.Fprintf(w, "  decided    %s\n", describeDecision(d))
	}
	for _, d := range e.MaturityDeclines {
		fmt.Fprintf(w, "  declined   %s\n", describeDecline(d))
	}
	for _, esc := range e.Escalations {
		answer := "waiting"
		if esc.Resolved {
			answer = "answered"
		}
		fmt.Fprintf(w, "  escalated  %s: %s (%s)\n", oneLine(esc.Type), oneLine(esc.Message), answer)
	}
	printLogStaffing(w, e)
	if e.SpentUSD > 0 {
		fmt.Fprintf(w, "  spent      %s\n", money(e.SpentUSD))
	}
	if e.heldIn != "" {
		fmt.Fprintf(w, "  held       %s\n", strings.TrimPrefix(e.heldIn, "held "))
	}
}

// printLogRange says how far the entry's range can be trusted.
func printLogRange(w io.Writer, e logEntry) {
	switch {
	case e.RangeUnknown:
		fmt.Fprintln(w, "  range      unknown: "+noSingleRange)
	case e.RangeSource == rangeUnknown:
		fmt.Fprintf(w, "  range      unknown: the record names no commit, and no commit message names %s\n", e.Story)
	case e.Missing:
		fmt.Fprintln(w, "  range      not in this repository")
	case e.OffBranch:
		fmt.Fprintln(w, "  range      not on this branch")
	case e.RangeSource == rangeFromMessage:
		fmt.Fprintln(w, "  range      inferred from commit messages")
	}
	if e.HeadPastCommit != "" {
		fmt.Fprintln(w, "  range      "+headPast(e.HeadPastCommit, e.Commit))
	}
}

// printLogReviews prints how many rounds each gate took, and what blocked.
func printLogReviews(w io.Writer, e logEntry) {
	var rounds []string
	for _, g := range model.Gates {
		if n := e.Rounds[string(g)]; n > 0 {
			rounds = append(rounds, fmt.Sprintf("%s %d", g, n))
		}
	}
	if len(rounds) > 0 {
		fmt.Fprintf(w, "  rounds     %s\n", strings.Join(rounds, " · "))
	}
	if len(e.Blocks) > 0 {
		blocks := make([]string, 0, len(e.Blocks))
		for _, b := range e.Blocks {
			blocks = append(blocks, fmt.Sprintf("%s %s (round %d)", oneLine(b.Gate), oneLine(b.Role), b.Round))
		}
		fmt.Fprintf(w, "  blocks     %d: %s\n", len(e.Blocks), strings.Join(blocks, ", "))
	}
	for _, c := range e.ReviewCounts {
		fmt.Fprintf(w, "  counts     %s %s (round %d): %s\n", oneLine(c.Gate), oneLine(c.Role), c.Round, describeReviewCounts(c))
	}
	for _, f := range e.Findings {
		printFinding(w, "finding", f)
	}
}

// describeDecline is one finding declined for maturity on a line of the log.
func describeDecline(d logDecline) string {
	line := fmt.Sprintf("for maturity: %s %s %s", oneLine(d.Gate), oneLine(d.Role), oneLine(d.ID))
	if d.File != "" {
		line += " " + oneLine(d.File)
	}
	line += ": " + oneLine(d.Text)
	if d.Gate == string(model.GateCodeReview) {
		line += " (no agent reviewed after this decline: it is yours to judge)"
	}
	return line
}

// describeReviewCounts says only the counts the review gave: an old review, or
// one with `--nits` alone, has no number to print for the other.
func describeReviewCounts(c logReviewCount) string {
	var parts []string
	if c.Important != nil {
		parts = append(parts, fmt.Sprintf("%d important", *c.Important))
	}
	if c.Nits != nil {
		parts = append(parts, fmt.Sprintf("%d nits", *c.Nits))
	}
	return strings.Join(parts, ", ")
}

// printLogStaffing prints the staffing the story had and how it changed.
func printLogStaffing(w io.Writer, e logEntry) {
	if e.Staffing != nil {
		for _, a := range e.Staffing.Agents {
			fmt.Fprintf(w, "  staffing   %s: %s\n", a.Agent, describeStaffed(a))
		}
		for _, a := range e.Staffing.Amendments {
			fmt.Fprintf(w, "  staffing   amended %s\n", describeAmendment(a))
		}
	}
	// The record's own line for each change, beside the staffing and not
	// only in its place: a staffing recorded a second time has the events
	// of the first and none of its rows.
	for _, ev := range e.StaffingEvents {
		fmt.Fprintf(w, "  staffing   %s  %s\n", oneLine(ev.At), oneLine(ev.Message))
	}
}

func describeRange(e logEntry) string {
	switch {
	case e.Commit == "":
		return "(unknown range)"
	case e.CommitBase == "":
		return shortCommit(e.Commit)
	}
	return shortCommit(e.CommitBase) + ".." + shortCommit(e.Commit)
}

// headPast says a range stops short of the HEAD its commit gate saw, in the
// same words wherever it is printed.
func headPast(head, end string) string {
	return fmt.Sprintf("head is %s, past %s: nothing that landed after %s was watched",
		shortCommit(head), shortCommit(end), shortCommit(end))
}

func shortCommit(sha string) string { return oneLine(sha[:min(len(sha), 12)]) }

// describeDecision is a decision on one line of the log. Each value is a
// model's and is quoted, as the staffing's reason is, so that a question that
// holds "-- chose" stays inside its quotes and none can end the line (security
// F-3 of the design review). The gate and --by are names sdlc checked when it
// recorded them, and are only made safe to print.
func describeDecision(d logDecision) string {
	gate := decisionGate(d.Gate)
	if d.By == "" {
		return oneLine(gate) + ": " + quote(d.Question)
	}
	return fmt.Sprintf("%s by %s: %s -- chose %s, because %s",
		oneLine(gate), oneLine(d.By), quote(d.Question), quote(d.Chosen), quote(d.Reason))
}
