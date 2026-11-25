package hook

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/store"
)

// blocked is the decision that stops what Claude Code was about to do: on Stop
// and PostToolUse it sends the session back to work, and on UserPromptExpansion
// it keeps the command's text from the model.
const blocked = "block"

// turnReply is what Claude Code reads from a Stop or PostToolUse hook. Decision
// "block" sends the session back to work, and Reason is what it is told.
type turnReply struct {
	Continue      bool   `json:"continue"`
	Decision      string `json:"decision,omitempty"`
	Reason        string `json:"reason,omitempty"`
	SystemMessage string `json:"systemMessage,omitempty"`
}

// RunbookLastSection is the last section of the /sdlc:next runbook. Compaction
// keeps only the start of a long skill, so a runbook that no longer ends with it
// was cut short, and a stop sent back says so.
const RunbookLastSection = "Rework, at any gate"

// subagentWait is how long a listed subagent holds the count once a stop at the
// story's recorded progress has been made with none listed. Until that stop, a
// listed subagent holds it for as long as it is listed: measured from the first
// stop let through, as it was, the wait ran out under a wave of agents, and
// US-091 was handed to a person after three stops each made as one agent
// reported and the others ran on (US-155). After it, a session that lets its
// agents end and starts more without recording anything is handed over as
// before. It is fixed and not a setting, so the session it bounds cannot
// lengthen it.
const subagentWait = 30 * time.Minute

// decideStop is the stop guard.
//
// A session that ends its turn mid-story -- without finishing the gate, handing
// the story to a person, or ending the iteration -- leaves the story where
// nobody is looking: the next session may not come, and nothing says this one
// gave up. So the stop is sent back once, with what to do instead.
//
// A stop already sent back goes through, so the session is never held in a
// loop. The count is per story and starts again whenever anything is recorded
// on it, and when it reaches loop.max_stop_blocks the story goes to a person.
// Like every other rule here it fails open: anything it cannot read lets the
// stop through.
//
// A stop made while a subagent of the session is still running is not the
// session giving up: it has nothing to record until the subagent reports, and
// the host wakes it then. US-006 was handed to a person after three such stops,
// with its researcher still at work. So while the host's reader finds a
// subagent in the Stop event, the stop is let through with the ordinary allow
// and is not counted. The one thing the task list cannot do is make the payload
// unreadable or the stop uncounted by being wrong: a list the reader cannot
// read, or a host that gave no reader, counts the stop as before, and the
// debug log says so.
//
// That wait is open for as long as a subagent stays listed. Its end is
// subagentWait from the first stop at the story's recorded progress that found
// none listed, or could not tell, kept as unlisted_since beside the count. No
// stop moves that time once it is kept; only recording something on the story
// starts the clock again. A session that keeps a subagent listed without a
// break holds the count for good: that is accepted (US-155, the person's answer
// A-1), and the enforcement page says so. The clock is a parameter because the
// end of a wait is tested by moving time, not by waiting for it.
//
// Nor is a stop made while the story's own sdlc stop runs, which the runbook
// starts in the background and acts on at its exit (ownStopRuns).
func decideStop(raw []byte, getenv func(string) string, warn func(string), now func() time.Time, subagents Subagents) turnReply {
	return decideStopIn(raw, getenv, warn, now, subagents, nil)
}

// decideStopIn is decideStop sharing what the call has read.
func decideStopIn(raw []byte, getenv func(string) string, warn func(string), now func() time.Time,
	subagents Subagents, call *callReads) turnReply {
	allow := turnReply{Continue: true}
	project, story, ok := stopStory(raw, getenv, warn)
	if !ok {
		return allow
	}

	pl := call.placeOf(project)
	cfg, err := pl.config(project)
	if err != nil {
		cfg = config.Default()
	}
	limit := cfg.Loop.MaxStopBlocks
	if limit <= 0 {
		return allow
	}
	s := pl.store(cfg)
	// Decided from what is there once the lock is held. Read before it, a stop
	// that arrived while a command was recording progress counted the record as
	// it was, and handed the story to a person the moment after it moved; two
	// sessions stopping at once each kept a count the other overwrote.
	g, err := store.Lock(s.LockRoot(), "hook Stop")
	if err != nil {
		slog.Debug("stop guard could not take the lock", "err", err)
		return allow
	}
	defer g.Release()
	s.Reads().Forget()
	if !stopIsHeldHere(s, story) {
		return allow
	}
	progress, err := s.RecordProgress(story)
	if err != nil {
		slog.Debug("stop guard could not read the record", "err", err)
		return allow
	}
	count := s.StopCount()
	if count.Story != story || count.Progress != progress {
		count = store.StopCount{Story: story, Progress: progress}
	}
	// Read last, and only for a stop that would otherwise be counted: a session
	// not working the story, a stop already sent back and a guard turned off are
	// answered above with nothing read from the list or the landing lock.
	//
	// And before the limit: a story already at it is not handed over on the
	// strength of one more stop made while its subagent or its landing is still
	// at work.
	//
	// The lines logged here carry a fixed message, the wait's label and the
	// count. Never the list, never the lock's owner, and never the stored time,
	// which is whatever the file held.
	if ownStopRuns(s, story) {
		slog.Debug("stop guard let the stop through: its own sdlc stop is running", "blocks", count.Blocks)
		return allow
	}
	count, letThrough := applySubagentWait(raw, count, now, subagents)
	if letThrough {
		return allow
	}
	if count.Blocks >= limit {
		return handOver(s, story, count.Blocks)
	}
	count.Blocks++
	if err := s.SaveStopCount(count); err != nil {
		slog.Debug("stop guard could not keep its count", "err", err)
		return allow
	}
	return turnReply{Continue: true, Decision: blocked, Reason: stopReason(pl, story, count.Blocks, limit)}
}

// stopStory is the story a Stop event could send back to, and whether there is
// one: not with enforcement turned off, an unreadable event, a session that
// holds no story, or a stop the hook has already sent back once.
func stopStory(raw []byte, getenv func(string) string, warn func(string)) (project, story string, ok bool) {
	if getenv("SDLC_ENFORCE") == "0" {
		return "", "", false
	}
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", "", false
	}
	project, story = findLoop(getenv, p, "", warn)
	if story == "" || p.StopHookActive {
		return "", "", false
	}
	return project, story, true
}

// stopIsHeldHere reports whether the story is the active one and this checkout
// holds it.
func stopIsHeldHere(s *store.Store, story string) bool {
	if active, err := s.Active(); err != nil || active != story {
		return false
	}
	// A copy of a story another checkout holds is not this session's to be
	// sent back to: the work carries on where it is held.
	if _, elsewhere, err := s.HeldElsewhere(story); err == nil && elsewhere {
		return false
	}
	return true
}

// ownStopRuns reports whether the story's own sdlc stop is running: a stop of
// the story holds the landing lock and its process is alive, or a stop of the
// story waits for the lock. A real stop takes the lock only once every gate has
// passed, and the runbook starts it in the background, so a stop of the
// session while it lands is the session waiting for its exit notice. It is
// decided from the lock and never from a task's text, which the model writes
// (US-155, D-2). A backgrounded freeze or implementation gate takes no landing
// lock, and a remap of the story is not its stop.
//
// The lock is the strongest sign the hook has, not proof. It sits in the
// user's cache, outside the project, and an owner file forged to name a stop
// of the story and a live process has the story's stops let through until it
// goes. That reaches no further than a subagent kept listed without a break,
// or a forged project lock that lets every stop through after guardWait, both
// of which were there before (US-155 design review, red-team F-1).
func ownStopRuns(s *store.Store, story string) bool {
	q := s.LandingQueue()
	if l := q.Landing; l != nil && !l.Gone && l.Command == store.LandingStop && l.Story == story {
		return true
	}
	for _, w := range q.Waiting {
		if w.Command == store.LandingStop && w.Story == story {
			return true
		}
	}
	return false
}

// applySubagentWait applies the wait a listed subagent earns a stop. letThrough
// is true when the stop is let through uncounted, and then nothing is written.
// A counted stop comes back with the time the thirty minutes run from, if it is
// the stop that starts them, for the caller to save with the count.
func applySubagentWait(raw []byte, count store.StopCount, now func() time.Time, subagents Subagents) (store.StopCount, bool) {
	listed, known := false, false
	if subagents != nil {
		listed, known = subagents(raw)
	}
	if listed {
		// A wait that is open writes nothing: the stop gains the session the
		// wait and no more, and a listed stop starts no clock.
		wait := waitFrom(count.UnlistedSince, now().UTC())
		if wait == waitOpen || wait == waitRunning {
			slog.Debug("stop guard let the stop through for a subagent", "wait", wait, "blocks", count.Blocks)
			return count, true
		}
		slog.Debug("stop guard counted the stop with a subagent listed", "wait", wait, "blocks", count.Blocks)
		return count, false
	}
	if !known {
		slog.Debug("stop guard cannot tell whether a subagent is running, so the stop is counted")
	}
	// A list that cannot be read starts the clock as well (D-5): the stop is
	// counted as one with no subagent known, and starting the clock can only
	// shorten a later wait. A time already kept is never moved.
	if count.UnlistedSince == "" {
		// To the second, so the time kept is never after the moment it was
		// taken, which would read back as a clock that had gone backwards.
		count.UnlistedSince = now().UTC().Format(time.RFC3339)
		slog.Debug("stop guard counted the stop and the thirty minutes begin "+
			"(no subagent listed, or the list could not be read)", "blocks", count.Blocks)
	}
	return count, false
}

// What waitFrom says of the wait a count holds. They are also what the debug
// log calls it.
const (
	waitOpen       = "open"
	waitRunning    = "running"
	waitRunOut     = "run out"
	waitUnreadable = "unreadable"
	waitAhead      = "ahead of the clock"
)

// waitFrom reads when a count says the thirty minutes began, against the time
// now.
//
// The wait is open, with no end yet, only when since is the empty string,
// which is a count file with no time in it. It is not trimmed, and the year 1
// is not taken for absent: a value that is there and is not a time the wait can
// be measured from counts the stop, and is never replaced. Read as absent,
// spoiling the time would have been the way to a wait without end.
//
// A time after now is asked about on its own, before the subtraction. Left to
// "less than thirty minutes have passed", it is a wait that never ends.
func waitFrom(since string, now time.Time) string {
	if since == "" {
		return waitOpen
	}
	began, err := time.Parse(time.RFC3339, since)
	switch {
	case err != nil:
		return waitUnreadable
	case began.After(now):
		return waitAhead
	case now.Sub(began) >= subagentWait:
		return waitRunOut
	}
	return waitRunning
}

// stopReason says what to do instead of stopping, naming the gate to work.
// The record is decoded whole, as it always was: decoded for its gates alone,
// to save the events' bytes, a record whose events do not decode named a gate
// where this says "the next gate" (US-129 code review, F-2).
func stopReason(pl place, story string, blocks, limit int) string {
	next := "the next gate"
	if record, _, err := pl.record(story); record != nil && err == nil {
		gate, remaining := record.NextGate()
		if !remaining {
			return fmt.Sprintf("every gate on %s has passed and the iteration is still open: "+
				"end it with `sdlc stop`.", story)
		}
		next = string(gate)
	}
	return fmt.Sprintf("%s is still being worked on. Work %s and record it, or hand the story to a "+
		"person with `sdlc escalate <type> --message \"...\"` if it needs one. If the /sdlc:next "+
		"runbook in this conversation no longer ends with %q, compaction cut it short: do not work from "+
		"memory, tell the person to type /sdlc:next to pick the story up where it is, and stop. A story "+
		"left mid-gate "+
		"is one nobody is looking at, so after %d stops in a "+
		"row with nothing recorded the loop hands it to a person itself (this was %d).",
		story, next, RunbookLastSection, limit, blocks)
}

// handOver gives a story that keeps stopping to a person, and lets the stop
// through. Holding the session any longer would not change what it does. The
// caller holds the project's lock.
func handOver(s *store.Store, story string, blocks int) turnReply {
	reply := turnReply{Continue: true}
	failed := "sdlc: " + story + " kept stopping with nothing recorded, and could not be handed " +
		"to a person. Run `sdlc doctor` to see why."

	ctx, cancel := context.WithTimeout(context.Background(), treeTimeout)
	defer cancel()
	ctx = gitx.WithMemo(ctx)
	defer gitx.Close(ctx)
	// Read from a linked worktree, the record is not beside the reader: the
	// worktree's own copy, if git checked one out, is not it.
	where := ""
	if co, err := s.Checkout(); err == nil && co.Linked() {
		where = " in the repository's main checkout"
	}
	question := fmt.Sprintf("the session stopped %d times in a row without recording anything on "+
		"the story. Read .sdlc/stories/%s/gate-record.json%s for where it got to, and answer with "+
		"`/sdlc:approve %s`, or `sdlc approve %s` to let the loop carry on.", blocks+1, story, where, story, story)
	if _, err := s.Escalate(ctx, story, "loop_stalled", question); err != nil {
		slog.Debug("stop guard could not escalate", "err", err)
		reply.SystemMessage = failed
		return reply
	}
	if err := s.ClearStopCount(); err != nil {
		slog.Debug("stop guard could not clear its count", "err", err)
	}
	reply.SystemMessage = fmt.Sprintf("sdlc: %s stopped %d times in a row with nothing recorded, so "+
		"it has been handed to a person and the iteration has ended. `sdlc status` shows the question; "+
		"answer it with `/sdlc:approve %s`, or `sdlc approve %s`.", story, blocks+1, story, story)
	return reply
}
