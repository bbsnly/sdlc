package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

type escalatePayload struct {
	OK      bool   `json:"ok"`
	Story   string `json:"story"`
	Type    string `json:"type"`
	Message string `json:"message"`
	Tree    string `json:"tree,omitempty"`
}

type approvePayload struct {
	OK       bool   `json:"ok"`
	Story    string `json:"story"`
	Decision string `json:"decision"`
	Type     string `json:"type"`
	Reason   string `json:"reason,omitempty"`
	Tree     string `json:"tree,omitempty"`
	// Commit is the commit of the story the answer names, once it has been
	// committed in its own worktree.
	Commit string `json:"commit,omitempty"`
}

func newEscalateCmd() *cobra.Command {
	var message string
	cmd := &cobra.Command{
		Use:   "escalate <type>",
		Short: "Hand the story to a person, and end the iteration",
		Long: "escalate stops the loop to ask a person something it should not decide\n" +
			"for itself.\n\n" +
			"The type is a word for the kind of question -- pre_commit_approval,\n" +
			"spec_unclear, loop_stalled -- and --message is the question. It goes on the\n" +
			"story's record, bound to the work as it stands. The story becomes\n" +
			"awaiting_human and the iteration ends, so the session stops rather than\n" +
			"carrying on past the question. `sdlc start` refuses the story until a person\n" +
			"answers with `/sdlc:approve <ID>`, or `sdlc approve <ID>`.",
		Example: `  sdlc escalate pre_commit_approval --message "the migration has no down step"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := strings.TrimSpace(args[0])
			if kind == "" || strings.TrimSpace(message) == "" {
				return sdlcerr.New(sdlcerr.BadArgument,
					"an escalation needs a type and a --message",
					"the person it goes to reads the message to know what they are being asked")
			}
			s, _, unlock, err := openStoreForWriting(cmd)
			if err != nil {
				return err
			}
			defer unlock()
			id, err := activeStory(s, "escalate hands over the story being worked on")
			if err != nil {
				return err
			}
			tree, err := s.Escalate(cmd.Context(), id, kind, message)
			if err != nil {
				return err
			}

			if wantJSON(cmd) {
				return emitJSON(cmd.OutOrStdout(), escalatePayload{
					OK: true, Story: id, Type: kind, Message: message, Tree: tree,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  waiting for a person: %s\n  %s\n\n"+
				"The iteration has ended. A person reads the work and answers in Claude Code or in their own terminal:\n"+
				"  /sdlc:approve %s, or sdlc approve %s\n  sdlc approve %s --reject \"why\"\n",
				id, oneLine(kind), oneLine(message), id, id, id)
			return nil
		},
	}
	cmd.Flags().StringVar(&message, "message", "", "what the person is being asked to decide")
	return cmd
}

func newApproveCmd() *cobra.Command {
	var reject, reason, ran string
	var unfreeze bool
	cmd := &cobra.Command{
		Use:   "approve [story]",
		Short: "Answer an escalation, or record a landed story's real run",
		Long: "approve is a person's answer to `sdlc escalate`.\n\n" +
			"Run it in your own terminal. The hook refuses it from a tool call in every\n" +
			"session of a project set up for the loop, because an agent that could answer\n" +
			"would be approving its own work. The answer goes on the story's record\n" +
			"with the tree it was given for, the story goes back to in_progress, and\n" +
			"`sdlc start` picks it up again.\n\n" +
			"Without a story, it answers for the story being worked on.\n\n" +
			"With --unfreeze and --reason it also starts the story and lifts the test\n" +
			"freeze, in one act: the answer to a frozen test that is wrong, after which\n" +
			"/sdlc:next resumes the story at Gate 3.\n\n" +
			"With --ran it records instead that you ran a landed story for real, as Gate 2's\n" +
			"\"## Real run\" asked: `sdlc status` lists it under owed runs until you do. Name\n" +
			"the story. The text is kept in the story's gate-record.json.",
		Example: "  sdlc approve US-001\n" +
			`  sdlc approve US-001 --reject "the migration has no way back"` + "\n" +
			`  sdlc approve US-001 --unfreeze --reason "AC-2's test asserted the old message"` + "\n" +
			`  sdlc approve US-001 --ran "ran sdlc status in a scratch project; it listed nothing owed"`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Here and not in runApprove, which is long enough already: it is
			// still the first thing the command does.
			if err := refuseInsideClaudeCode(cmd, "/sdlc:approve"); err != nil {
				return err
			}
			if cmd.Flags().Changed("ran") {
				if err := refuseRanWith(cmd, args, ran); err != nil {
					return err
				}
				return runRan(cmd, args[0], ran)
			}
			if unfreeze {
				return runApproveAndUnfreeze(cmd, args, reason)
			}
			if cmd.Flags().Changed("reason") {
				return sdlcerr.New(sdlcerr.BadArgument,
					"--reason was given without --unfreeze",
					"--reason is why a person lifts the freeze, and only --unfreeze lifts it").
					WithFix("add --unfreeze to answer and lift the freeze in one act, or leave --reason out " +
						"to answer alone; nothing was recorded")
			}
			return runApprove(cmd, args, reject)
		},
	}
	cmd.Flags().StringVar(&reject, "reject", "", "send the work back instead, saying why")
	cmd.Flags().BoolVar(&unfreeze, "unfreeze", false, "also start the story and lift the test freeze, in one act")
	cmd.Flags().StringVar(&reason, "reason", "", "with --unfreeze, why the frozen tests have to change")
	cmd.Flags().StringVar(&ran, "ran", "", "record a landed story's real run: what you ran and what it showed. "+
		"It is kept in the story's gate-record.json, so never put a secret in it")
	return cmd
}

func runApprove(cmd *cobra.Command, args []string, reject string) error {
	rejected := cmd.Flags().Changed("reject")
	if rejected && strings.TrimSpace(reject) == "" {
		return sdlcerr.New(sdlcerr.BadArgument,
			"a rejection needs a reason",
			"the work goes back to whoever does it next, and they need to know what to change")
	}
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	defer unlock()
	id, record, err := answerable(s, args)
	if err != nil {
		return err
	}
	return answer(cmd, s, id, record, reject, rejected)
}

// answerable is the story an answer is for, and its record, refused where the
// story is held in another checkout or nothing on it waits for a person.
// Nothing is written.
func answerable(s *store.Store, args []string) (string, *model.Record, error) {
	id, err := approveTarget(s, args)
	if err != nil {
		return "", nil, err
	}
	if err := refuseIfHeldElsewhere(s, id, "a person's answer is about the work in that checkout, not this one"); err != nil {
		return "", nil, err
	}
	record, err := recordAwaitingAnswer(s, id)
	if err != nil {
		return "", nil, err
	}
	return id, record, nil
}

// answer records a person's answer on record, under the lock the caller holds,
// and says where the work goes next.
func answer(cmd *cobra.Command, s *store.Store, id string, record *model.Record, reject string, rejected bool) error {
	// Written, with where HEAD met trunk: the change the person answers,
	// which a later rebase is measured against (US-128 AC-12).
	now, err := s.MeasureChange(cmd.Context(), trunkName(s))
	if err != nil {
		return err
	}
	tree := now.Tree
	// Read before the record is touched: a tip that cannot be read fails the
	// command with nothing answered.
	commit, forCommits, err := answerForCommits(cmd.Context(), s, id, record, answersTheWork(record, rejected))
	if err != nil {
		return err
	}
	approval, _ := record.Decide(!rejected, reject, tree, s.Now())
	// On the stored answer: Decide returns a copy.
	record.Approvals[len(record.Approvals)-1].Commit = commit
	record.Approvals[len(record.Approvals)-1].Base = now.Base
	event := approvalEvent(approval, reject)
	record.Append(model.EventApproval, event, s.Now())
	if err := s.SaveRecord(record); err != nil {
		return err
	}
	if err := s.SetStoryStatus(id, model.StatusInProgress); err != nil {
		return err
	}
	if releasedSinceStart(record) {
		noteRelease(cmd.ErrOrStderr(), s, id)
	}

	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), approvePayload{
			OK: true, Story: id, Decision: approval.Decision, Type: approval.Type,
			Reason: approval.Reason, Tree: tree, Commit: commit,
		})
	}
	if err := sayWhatIsStillOpen(cmd.Context(), cmd.OutOrStdout(), s, record, id, approval); err != nil {
		return err
	}
	sayApproved(cmd.OutOrStdout(), s, record, id, event, rejected)
	if !rejected && forCommits != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "\n%s\n", forCommits)
	}
	return nil
}

// approvalEvent is the answer as the record's history keeps it: the kind
// alone for an approval, which answeredSince matches whole, and the reason
// after a rejection's.
func approvalEvent(approval model.Approval, reject string) string {
	event := model.ApprovalEvent(approval.Decision, approval.Type)
	if approval.Decision == model.DecisionRejected {
		event += ": " + reject
	}
	return event
}

// answersTheWork is whether the answer about to be given to the pending
// escalation answers the work, asked of the one predicate before Decide.
func answersTheWork(record *model.Record, rejected bool) bool {
	pending, _ := record.PendingEscalation()
	decision := model.DecisionApproved
	if rejected {
		decision = model.DecisionRejected
	}
	return model.Approval{Decision: decision, Type: pending.Type}.AnswersCommit()
}

// sayWhatIsStillOpen is said after an approval that does not answer the work:
// that the pre-commit question is still open, where the story waits for one,
// and after a by-hand gate's hand-over, that the gate is recorded before the
// story carries on, or /sdlc:next hands it over again at the same gate.
func sayWhatIsStillOpen(ctx context.Context, w io.Writer, s *store.Store, record *model.Record, id string, approval model.Approval) error {
	if approval.AnswersCommit() {
		return nil
	}
	asked, err := stillAsked(ctx, s, record, id)
	if err != nil {
		return err
	}
	switch asked {
	case askedNot:
	case askedForSure:
		fmt.Fprintf(w, doesNotAnswerPreCommit+
			"which %s is still asked before its commit.\n", id)
	case askedMaybe:
		fmt.Fprintf(w, doesNotAnswerPreCommit+
			"which %s may still be asked before its commit, if its change touches a path in "+
			"pre_commit_pause_paths.\n", id)
	case askedUnread:
		fmt.Fprintf(w, doesNotAnswerPreCommit+
			"which %s may still be asked before its commit.\n", id)
	}
	if gate, remaining := record.NextGate(); approval.Type == model.KindWorkByHand && remaining {
		fmt.Fprintf(w, "Do the %s gate's work by hand and record it first, with `sdlc gate %s pass --story %s`: "+
			"carrying on before then hands the story over again at the same gate.\n", gate, gate, id)
	}
	return nil
}

// doesNotAnswerPreCommit opens what an approval says where the pre-commit
// question is, or may be, still to come.
const doesNotAnswerPreCommit = "This approval lets the loop carry on; it does not answer the pre-commit question, "

// asking is whether the pre-commit question is still to be asked of a story.
type asking int

const (
	askedNot asking = iota
	askedForSure
	// askedMaybe is a story whose tier does not pause, where what its change
	// touches could not be measured to tell.
	askedMaybe
	// askedUnread is a story where what pauses it could not all be read: the
	// commit waits while that lasts, whatever the paths (US-133, verifier F-2).
	askedUnread
)

// stillAsked is whether the story's commit will wait for a person, as far as
// that can be told from here: the pause is measured on the story's work,
// wherever that is, and where it cannot be, a tier that does not pause leaves
// the question open rather than answered either way.
func stillAsked(ctx context.Context, s *store.Store, record *model.Record, id string) (asking, error) {
	pause, measured, err := s.PauseForStory(ctx, id, record)
	switch {
	case err != nil:
		return askedNot, err
	case measured && pause.Pauses(), pause.TierPauses:
		return askedForSure, nil
	case pause.Unread != "":
		return askedUnread, nil
	case !measured:
		return askedMaybe, nil
	}
	return askedNot, nil
}

// approveTarget is the story named, or the one being worked on.
func approveTarget(s *store.Store, args []string) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	return activeStory(s, "approve answers for the story named, or the one being worked on")
}

// recordAwaitingAnswer is the story's record, once it is known to hold an
// escalation nobody has answered.
func recordAwaitingAnswer(s *store.Store, id string) (*model.Record, error) {
	story, _, err := s.Story(id)
	if err != nil {
		return nil, err
	}
	record, err := s.Record(id)
	if err != nil {
		return nil, err
	}
	if _, ok := record.PendingEscalation(); !ok {
		refusal := sdlcerr.New(sdlcerr.NothingToApprove,
			"nothing on "+quote(id)+" is waiting for a decision",
			"no escalation is pending: a story waits for a person only after `sdlc escalate`")
		// A person who read owed runs and typed approve is told how to record
		// it, not only about escalations (US-137 human-advocate F-2).
		if record.OwesRealRun() && landedForRun(story.Status, record, func() bool { return holdsAny(s)(id) }) {
			refusal = refusal.WithFix(id + " owes a real run: record it with sdlc approve " + id +
				" --ran \"<what you ran and what it showed>\"")
		}
		return nil, refusal
	}
	return record, nil
}

// sayApproved prints what follows a person's answer: where the work carries on.
func sayApproved(w io.Writer, s *store.Store, record *model.Record, id, event string, rejected bool) {
	if _, remaining := record.NextGate(); !rejected && !remaining && inItsWorktree(s, id) {
		// Start refuses a finished story, and the stop here lands it.
		fmt.Fprintf(w, "%s  %s\n\n`sdlc stop` in %s lands it: run it in your own terminal, "+
			"or type /sdlc:next in Claude Code.\n", id, oneLine(event), worktreeIn(id))
		return
	}
	fmt.Fprintf(w, "%s  %s\n\nA person runs `sdlc start %s`, or types /sdlc:next in Claude Code, to carry on.\n",
		id, oneLine(event), id)
}

// handOverAt hands a story to a person when one of the loop's limits is reached:
// a gate that keeps failing, a reviewer that keeps blocking. Another attempt
// would meet the same wall, and a person deciding to carry on is what starts
// the count again. It returns the kind of hand-over, or "" when the limit has
// not been reached. A limit of zero is no limit.
//
// The record is the one the command has counted on and not yet saved, and this
// is the one place it is saved: below the limit as it always was, and at the
// limit together with the hand-over or not at all. Saved first, a failure whose
// hand-over git then refused was counted with nobody asked, and counted again
// each time the command was run. what names the thing being recorded, for the
// refusal.
//
// The caller holds the project's lock.
func handOverAt(cmd *cobra.Command, s *store.Store, record *model.Record, review *store.ReviewDocument,
	at limitCount,
) (string, error) {
	if at.limit <= 0 || at.count < at.limit {
		return "", saveRecorded(s, record, review)
	}
	_, err := s.HandOver(cmd.Context(), store.HandOver{
		Story: record.Story, Kind: at.kind, Message: at.message, Record: record, Review: review,
	})
	if err != nil {
		return "", notRecorded(err, at.what)
	}
	return at.kind, nil
}

// limitCount is how far a story has got towards one of the loop's limits, and
// the hand-over to make when it gets there.
type limitCount struct {
	count, limit int
	kind         string // the kind of hand-over the limit makes
	message      string // what the person is told
	what         string // the thing being recorded, for a refusal
}

// saveRecorded saves a record, after the reviewer's document it lists where
// there is one.
func saveRecorded(s *store.Store, record *model.Record, review *store.ReviewDocument) error {
	if review != nil {
		if _, err := s.WriteReview(record.Story, review.Gate, review.Role, review.Round, review.Content); err != nil {
			return err
		}
	}
	return s.SaveRecord(record)
}

// notRecorded ends the refusal of a hand-over at a limit by saying what the
// refusal means for the command: the failure it was recording is not on the
// record, so the command is run again and counts it once. It is said here and
// not in the store or the catalogue, where it would be said of refusals it is
// not true of, and not of a hand-over that could not be taken back.
func notRecorded(err error, what string) error {
	var e *sdlcerr.Error
	if !errors.As(err, &e) || store.PartlyHandedOver(err) {
		return err
	}
	out := *e
	why := strings.TrimSuffix(strings.TrimSpace(out.Why), ".")
	if why != "" {
		why += ". "
	}
	// what begins a sentence here and sits inside one in the fix.
	out.Why = why + strings.ToUpper(what[:1]) + what[1:] + " was not recorded, because recording it would reach the limit " +
		"at which the story is handed to a person, and the story could not be handed over"
	out.Fix = strings.TrimSuffix(strings.TrimSpace(out.Fix), ".") +
		"; then run the same command again, which is safe: " + what + " is counted once"
	return &out
}

// sayHandedOver is what a command prints after handOverAt handed a story over.
func sayHandedOver(w io.Writer, id, message string) {
	fmt.Fprintf(w, "\n%s is handed to a person: %s\n\n"+
		"A person reads the work and answers in Claude Code or in their own terminal:\n"+
		"  /sdlc:approve %s, or sdlc approve %s\n  sdlc approve %s --reject \"why\"\n", id, oneLine(message), id, id, id)
}

// lastNote is a note for a message that quotes it.
func lastNote(note string) string {
	if strings.TrimSpace(note) == "" {
		return "no note was given"
	}
	return note
}

// refuseIfWaiting keeps a story that was handed to a person with that person
// until they answer. Starting it again would carry on past the question the
// loop stopped to ask.
func refuseIfWaiting(s *store.Store, id string) error {
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	pending, ok := record.PendingEscalation()
	if !ok {
		return nil
	}
	return sdlcerr.New(sdlcerr.AwaitingPerson,
		quote(id)+" is waiting for a person",
		"it was handed over at "+pending.At+" ("+pending.Type+"): "+pending.Message)
}
