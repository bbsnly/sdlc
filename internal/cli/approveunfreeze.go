package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// approveUnfreezePayload is the one act's answer in --json: what each of its
// three steps printed, as each prints it alone.
type approveUnfreezePayload struct {
	OK       bool            `json:"ok"`
	Story    string          `json:"story"`
	Approved json.RawMessage `json:"approved"`
	Started  json.RawMessage `json:"started"`
	Unfrozen json.RawMessage `json:"unfrozen"`
}

// runApproveAndUnfreeze is `sdlc approve <ID> --unfreeze --reason "..."`: a
// person's answer to a frozen test that is wrong, given in one act where it
// took three commands and three pastes (US-128 AC-11). Everything that can
// refuse is asked before anything is written (D-8), each refusal saying that
// nothing was recorded. Then the answer, the start and the lifting of the
// freeze, in that order and each its own save, so the story is never unfrozen
// while unapproved. The lock is let go between them, since start takes it
// itself; in between, the story is approved with its freeze still held, which
// another command can do nothing with that it could not do before.
func runApproveAndUnfreeze(cmd *cobra.Command, args []string, reason string) error {
	if cmd.Flags().Changed("reject") {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--unfreeze and --reject were both given",
			"--unfreeze answers the escalation and lifts the freeze, and --reject sends the work back").
			WithFix("use --reject with a reason to send the work back, or --unfreeze with --reason to answer and " +
				"lift the freeze, not both; nothing was recorded")
	}
	if strings.TrimSpace(reason) == "" {
		return nothingRecorded(sdlcerr.New(sdlcerr.ReasonRequired,
			"lifting the freeze needs a reason",
			"the freeze is what stops an agent editing its way to green, so lifting it belongs on the record"))
	}
	act := &oneAct{cmd: cmd, kept: map[string]json.RawMessage{}}
	id, err := approveFirst(act, args)
	if err != nil {
		return err
	}
	if err := act.step("started", func() error {
		said := &startSaid{}
		err := runStart(cmd, id, said)
		notePassedOver(cmd.ErrOrStderr(), said)
		removeDroppedAfterStart(cmd, said)
		if err == nil && said.went != "" {
			ignoreTraces(cmd, said.went)
		}
		return err
	}); err != nil {
		return leftToDo(cmd, id, err, `"sdlc start `+id+`", then "sdlc unfreeze --reason ..."`)
	}
	if err := act.step("unfrozen", func() error {
		s, _, unlock, err := openStoreForWriting(cmd)
		if err != nil {
			return err
		}
		defer unlock()
		lock, err := liftableFreeze(s, id)
		if err != nil {
			return err
		}
		return liftFreeze(cmd, s, id, lock, reason)
	}); err != nil {
		return leftToDo(cmd, id, err, `"sdlc unfreeze --reason ..."`)
	}
	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), approveUnfreezePayload{OK: true, Story: id,
			Approved: act.kept["approved"], Started: act.kept["started"], Unfrozen: act.kept["unfrozen"]})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "\n%s is approved, started and unfrozen: /sdlc:next resumes it at Gate 3.\n", id)
	return nil
}

// approveFirst asks everything the one act can be refused for, then records
// the answer, under one hold of the lock. A story another checkout holds, which
// start would refuse too, or one with nothing waiting for a person or no
// freeze to lift, is refused before anything is written.
func approveFirst(act *oneAct, args []string) (string, error) {
	cmd := act.cmd
	var id string
	err := act.step("approved", func() error {
		s, _, unlock, err := openStoreForWriting(cmd)
		if err != nil {
			return err
		}
		defer unlock()
		found, record, err := answerable(s, args)
		if err != nil {
			return nothingRecorded(err)
		}
		id = found
		if _, err := liftableFreeze(s, id); err != nil {
			if e, ok := errors.AsType[*sdlcerr.Error](err); ok && e.Code == sdlcerr.NotFrozen {
				return e.WithFix("nothing is frozen on " + id + `, so answer with "sdlc approve ` + id +
					`" and no --unfreeze; nothing was recorded`)
			}
			return nothingRecorded(err)
		}
		return answer(cmd, s, id, record, "", false)
	})
	return id, err
}

// nothingRecorded is a refusal of the one act before anything was written,
// saying so, so that a person need not go and look (human-advocate F-1 of the
// design review).
func nothingRecorded(err error) error {
	if e, ok := errors.AsType[*sdlcerr.Error](err); ok {
		return e.WithFix(e.Fix + "; nothing was recorded")
	}
	return err
}

// leftToDo is a step of the one act failing after the answer was recorded:
// what was done, and the commands still to run.
func leftToDo(cmd *cobra.Command, id string, err error, commands string) error {
	fmt.Fprintf(cmd.ErrOrStderr(), "sdlc: %s is approved, and the freeze is not lifted yet: in this checkout, "+
		"put right what is said below, then run %s\n", id, commands)
	return err
}

// oneAct is the one act's three steps, and in --json what each printed.
type oneAct struct {
	cmd  *cobra.Command
	kept map[string]json.RawMessage
}

// step runs one step of the one act. In --json its output is kept, to be
// given as one object at the end; in prose it is printed as it comes.
func (a *oneAct) step(name string, run func() error) error {
	if !wantJSON(a.cmd) {
		return run()
	}
	out := a.cmd.OutOrStdout()
	var buf bytes.Buffer
	a.cmd.SetOut(&buf)
	err := run()
	a.cmd.SetOut(out)
	if kept := bytes.TrimSpace(buf.Bytes()); json.Valid(kept) {
		a.kept[name] = kept
	} else {
		a.kept[name] = json.RawMessage("null")
	}
	return err
}
