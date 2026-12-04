package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

type promotePayload struct {
	OK      bool   `json:"ok"`
	Story   string `json:"story"`
	From    string `json:"from"`
	To      string `json:"to"`
	Status  string `json:"status"`
	Kept    string `json:"kept"`
	Carried string `json:"carried,omitempty"`
}

func newPromoteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "promote ID MATURITY",
		Short: "Raise a done story's maturity, so that it is worked again from Gate 1",
		Long: "promote is a person's decision that a story done at poc or mvp is to be worked again\n" +
			"at a higher maturity: mvp or production.\n\n" +
			"Run it in your own terminal, or type /sdlc:promote in Claude Code. It sets the story's\n" +
			"maturity in the backlog and its status to ready, keeps the record it was done with in\n" +
			".sdlc/stories/<ID>/<level>/, which sdlc log and sdlc trace still read, and leaves\n" +
			"HARDENING.md where it is for the next Gate 2.\n\n" +
			"It refuses a story that is not done, and a story that owes a real run, until a\n" +
			"person records it, and a maturity that is not above the one the story was done at:\n" +
			"no command lowers a maturity.",
		Example: "  sdlc promote US-001 mvp\n  sdlc promote US-001 production",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			// First, as approve does: a model's session is refused before anything
			// is read (D-5).
			if err := refuseInsideClaudeCode(cmd, "/sdlc:promote"); err != nil {
				return err
			}
			return runPromote(cmd, args[0], args[1])
		},
	}
}

func runPromote(cmd *cobra.Command, id, typed string) error {
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	defer unlock()
	// Checked before it is used anywhere: the level names a directory (E-4).
	to := model.Maturity(typed)
	if !to.Valid() {
		return promoteRefused(quote(typed) + " is not a maturity: use poc, mvp or production")
	}
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	latest, err := recordToPromote(s, id)
	if err != nil {
		return err
	}
	switch {
	case story.Status != model.StatusDone && latest != nil && !s.RecordStored(id):
		// Only a kept record and no live one: a promote ran, and a person who
		// ran it twice was told only that the story was in a wrong state.
		return promoteRefused(id + " is " + string(story.Status) + ", not done: it was already promoted from " +
			string(latest.Level) + " and waits to be worked again, with /sdlc:next " + id + " or sdlc start " + id)
	case story.Status != model.StatusDone:
		return promoteRefused(id + " is " + string(story.Status) + ", not done: promote raises a finished story")
	case latest == nil:
		return promoteRefused(id + " is done, but this checkout holds no gate record for it, so it cannot tell which " +
			"maturity it was done at: run promote where the story was worked")
	}
	if _, left := latest.Record.NextGate(); left {
		return promoteRefused(id + " is done in the backlog, but its record has gates still to pass: " +
			"promote raises a story every gate has passed")
	}
	from := latest.Level
	if !to.Above(from) {
		return promoteRefused(id + " was done at " + string(from) + ", and " + string(to) +
			" is not above it: no command lowers a maturity")
	}
	// A promote starts a fresh record, and the owed run would leave every list
	// with the old one, never recorded (US-137 Q-1).
	if latest.Record.OwesRealRun() {
		return sdlcerr.New(sdlcerr.PromoteRefused, "the story's maturity was not raised",
			id+" owes a real run that sdlc status lists under owed runs, and promote would take it off that list unrecorded").
			WithFix("a person records the run first, in their own terminal with sdlc approve " + id +
				" --ran \"<what you ran and what it showed>\" or in Claude Code with /sdlc:approve and the same arguments, " +
				"then promotes again; a run the raise makes moot is recorded saying so; nothing was moved")
	}
	// The record first: a promote stopped before the backlog is written is
	// finished by running it again, which reads the kept record and moves
	// nothing more.
	kept, err := s.KeepRecord(id, from)
	if err != nil {
		return err
	}
	if err := s.PromoteStory(id, to); err != nil {
		return err
	}
	p := promotePayload{OK: true, Story: id, From: string(from), To: string(to), Status: string(model.StatusReady), Kept: kept}
	if s.HardeningStored(id) {
		p.Carried = store.HardeningPath(id)
	}
	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), p)
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s  maturity %s -> %s, status ready: type /sdlc:next %s in Claude Code, or run sdlc start %s, "+
		"to work it again from Gate 1\n", id, from, to, id, id)
	fmt.Fprintf(w, "  kept  %s, which sdlc log and sdlc trace read\n", kept)
	if p.Carried != "" {
		fmt.Fprintf(w, "  carried  %s, for the next Gate 2\n", p.Carried)
	}
	return nil
}

// recordToPromote is the story's latest record. A level's name that is not a
// plain directory is refused, not skipped as log and trace skip it: promote
// writes there, and a record it could not see is one it might move a second
// over (red-team F-12).
func recordToPromote(s *store.Store, id string) (*store.KeptRecord, error) {
	if _, skipped, err := s.KeptRecords(id); err != nil || len(skipped) > 0 {
		if err == nil {
			err = skipped[0]
		}
		return nil, err
	}
	latest, _, err := s.LatestRecord(id)
	return latest, err
}

func promoteRefused(why string) error {
	return sdlcerr.New(sdlcerr.PromoteRefused, "the story's maturity was not raised", why)
}
