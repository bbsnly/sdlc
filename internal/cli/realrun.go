package cli

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

// The answers --real-run takes, as ANALYSIS.md's "## Real run" gives them.
const (
	realRunNeeded    = "needed"
	realRunNotNeeded = "not-needed"
)

// refuseRealRunFlag holds --real-run to what the command line alone can tell:
// the analysis gate, a pass, and one of the two answers. Nothing has been
// opened yet, so a refusal here leaves nothing behind.
func refuseRealRunFlag(gate model.Gate, status model.GateStatus, flags gateFlags) error {
	if !flags.realRunSet {
		return nil
	}
	switch {
	case gate != model.GateAnalysis:
		return sdlcerr.New(sdlcerr.BadArgument,
			"--real-run is taken by the analysis gate alone",
			"it records Gate 2's answer to whether a person must run the landed story for real").
			WithFix("leave --real-run out, or give it to sdlc gate analysis pass; nothing was recorded")
	case status != model.GatePass:
		return sdlcerr.New(sdlcerr.BadArgument,
			"--real-run is taken only with a pass",
			"the answer is what Gate 2 found, and only a pass of it has found anything").
			WithFix("give --real-run with sdlc gate analysis pass only; nothing was recorded")
	case flags.realRun != realRunNeeded && flags.realRun != realRunNotNeeded:
		return sdlcerr.New(sdlcerr.BadArgument,
			"--real-run takes needed or not-needed, not "+quote(flags.realRun),
			"the answer is a person's run owed after the landing, or none").
			WithFix("give --real-run needed or --real-run not-needed, as ## Real run in ANALYSIS.md says; nothing was recorded")
	}
	return nil
}

// refuseRealRunOnRecord holds --real-run to what the record allows. After a
// commit-gate pass, which the history keeps in either mode and `gate retro
// pending` does not undo, the answer is the person's to settle with --ran:
// not-needed is refused, and needed is taken only while a gate before the
// commit gate has reopened it on a story not done, where the commit gate has to
// pass again anyway. A recorded needed is never lowered by a session, since the
// reviews that passed the later gates read it.
func refuseRealRunOnRecord(id string, story *model.Story, record *model.Record, flags gateFlags) error {
	if !flags.realRunSet {
		return nil
	}
	committed := record.Count(model.EventGate, model.GateEvent(model.GateCommit, model.GatePass)) > 0
	if committed && (flags.realRun == realRunNotNeeded || record.Pass(model.GateCommit) || story.Status == model.StatusDone) {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--real-run is not taken once "+id+"'s commit gate has passed, except needed while a gate before the commit gate has reopened it",
			"the answer recorded at Gate 2 is what the landed work was judged on, and a person settles it after the landing").
			WithFix("where sdlc status lists " + id + " under owed runs, a person records the run with sdlc approve " + id +
				" --ran \"<what you ran and what it showed>\"; otherwise its record keeps what Gate 2 said, so carry on without " +
				"--real-run, and where a run is needed that the record does not ask for, a person makes it once " + id +
				" has landed and writes anything it finds as a new story; nothing was recorded")
	}
	if now, ok := record.RealRunNow(); flags.realRun == realRunNotNeeded && ok && now.Needed {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--real-run not-needed is not taken once "+id+" is recorded as needing a real run",
			"a session raises the answer and never lowers it: the reviews that passed the later gates read needed").
			WithFix("have ## Real run in ANALYSIS.md say the run is needed; where the work no longer needs it, a person says so " +
				"after the landing with sdlc approve " + id + " --ran \"<why the run is moot>\"; nothing was recorded")
	}
	return nil
}

// realRunWord is the answer as status prints it, and "" where Gate 2 recorded
// none.
func realRunWord(record *model.Record) string {
	run, ok := record.RealRunNow()
	switch {
	case !ok:
		return ""
	case run.Needed:
		return realRunNeeded
	default:
		return realRunNotNeeded
	}
}

// landedForRun reports whether a story's real run can be owed: the backlog
// marks it done, or its commit gate has passed and no checkout holds it. The
// second is a landed story a gate has put back in progress, such as `gate
// retro pending --story`; keyed on done alone, its owed run left every list
// until the gate passed again (US-137 design review, red-team F-16). A story
// still worked in a checkout, between its commit and its landing, is held, so
// it is not yet listed. held is asked only where the rest holds, since it reads
// every checkout's claims.
func landedForRun(status model.Status, record *model.Record, held func() bool) bool {
	if status == model.StatusDone {
		return true
	}
	return status == model.StatusInProgress &&
		record.Count(model.EventGate, model.GateEvent(model.GateCommit, model.GatePass)) > 0 && !held()
}

// holdsAny is a lookup of whether any checkout holds a story, reading the claims
// once and only when first asked. A claim that cannot be read counts as held,
// the side that lists nothing it is not sure of.
func holdsAny(s *store.Store) func(id string) bool {
	var holders map[string]store.Holder
	var err error
	read := false
	return func(id string) bool {
		if !read {
			holders, err = s.Holders()
			read = true
		}
		if err != nil {
			return true
		}
		_, ok := holders[id]
		return ok
	}
}

// owedRunsLine is the line status and trace print for the runs a person owes,
// and for the landed stories whose record could not be read. It is "" where
// there is neither.
func owedRunsLine(owed, unknown []string) string {
	if len(owed) == 0 && len(unknown) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("  owed runs: ")
	if len(owed) > 0 {
		b.WriteString(strings.Join(owed, ", "))
		if len(unknown) > 0 {
			b.WriteString("; ")
		}
	}
	if len(unknown) > 0 {
		b.WriteString("not known for " + strings.Join(unknown, ", ") + ", whose record could not be read")
	}
	if len(owed) > 0 {
		b.WriteString("; make the run each one's .sdlc/stories/<ID>/ANALYSIS.md names under ## Real run, " +
			"then record it: sdlc approve <ID> --ran \"<what you ran and what it showed>\"")
	}
	return b.String()
}

// requireRun holds a verification pass to a "## Run" section in
// VERIFICATION.md that names one of the story's criteria, where the project
// sets commands.run (US-137 AC-2). The ids come from the story, so a criterion
// the story does not have counts for nothing.
func requireRun(s *store.Store, id string) error {
	if strings.TrimSpace(s.Config().Commands["run"]) == "" {
		return nil
	}
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	a, _ := model.FindArtifact("verification")
	doc, err := s.ReadArtifact(id, a)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(story.AcceptanceCriteria))
	for _, c := range story.AcceptanceCriteria {
		ids = append(ids, c.ID)
	}
	if runNamesCriterion(string(doc), ids) {
		return nil
	}
	return sdlcerr.New(sdlcerr.RunNotRecorded,
		"VERIFICATION.md has no \"## Run\" section naming one of "+id+"'s criteria, and commands.run is set",
		"the heading is exactly \"## Run\", and under it the verifier records what running commands.run showed for a "+
			"criterion, named by its id: without it the story would be called done on its tests alone")
}

// runNamesCriterion reports whether a "## Run" section of doc names one of ids
// whole. A heading inside a fenced block is not one, a section runs to the
// next heading of level one or two, and AC-1 is not found inside AC-10.
func runNamesCriterion(doc string, ids []string) bool {
	fence, in := "", false
	for line := range strings.SplitSeq(doc, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		body := strings.TrimLeft(trimmed, " ")
		indented := len(trimmed)-len(body) > 3
		if next, ok := fenceAfter(body, indented, fence); ok {
			fence = next
			continue
		}
		if fence == "" && !indented && topHeading(body) {
			in = body == "## Run"
			continue
		}
		if in && namesAny(line, ids) {
			return true
		}
	}
	return false
}

// fenceAfter is the fence a line opens or closes, and false for a line that
// does neither: one indented as code, or one inside a fence it cannot close. A
// fence is the whole run of marks that opened it, and only a bare run of the
// same mark at least as long closes it: keeping three marks let a "```" line
// close a "````" block, so a "## Run" quoted inside one counted and a real one
// after it did not (US-137 test-reviewer-arbiter F-11). A backtick run with a
// backtick after it is inline code, not a fence: taken for one, it hid the Run
// section below it (F-16).
func fenceAfter(body string, indented bool, fence string) (string, bool) {
	if indented || !strings.HasPrefix(body, "```") && !strings.HasPrefix(body, "~~~") {
		return fence, false
	}
	rest := strings.TrimLeft(body, body[:1])
	marks := body[:len(body)-len(rest)]
	switch {
	case fence == "" && marks[0] == '`' && strings.Contains(rest, "`"):
		return fence, false
	case fence == "":
		return marks, true
	case rest == "" && marks[0] == fence[0] && len(marks) >= len(fence):
		return "", true
	}
	return fence, false
}

// topHeading reports whether a line is a heading of level one or two, which
// ends a section; a "###" heading stays inside it.
func topHeading(body string) bool {
	return body == "#" || body == "##" || strings.HasPrefix(body, "# ") || strings.HasPrefix(body, "## ")
}

// namesAny reports whether line holds one of ids, not as part of a longer
// word: AC-1 followed by a digit or a letter is another id.
func namesAny(line string, ids []string) bool {
	for _, id := range ids {
		if id == "" {
			continue
		}
		for rest, at := line, 0; ; {
			i := strings.Index(rest, id)
			if i < 0 {
				break
			}
			start, end := at+i, at+i+len(id)
			if !idChar(line, start-1) && !idChar(line, end) {
				return true
			}
			rest, at = line[end:], end
		}
	}
	return false
}

// idChar reports whether line has a letter, a digit, '-' or '_' at i, which
// would make an id found there part of a longer one.
func idChar(line string, i int) bool {
	if i < 0 || i >= len(line) {
		return false
	}
	c := line[i]
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// ranPayload is what `sdlc approve <ID> --ran --json` prints.
type ranPayload struct {
	OK    bool   `json:"ok"`
	Story string `json:"story"`
	Ran   string `json:"ran"`
}

// refuseRanWith holds --ran to a record of its own: a story named, text given,
// and no answer to an escalation beside it.
func refuseRanWith(cmd *cobra.Command, args []string, ran string) error {
	flags := cmd.Flags()
	if flags.Changed("reject") || flags.Changed("unfreeze") || flags.Changed("reason") {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--ran was given with --reject, --unfreeze or --reason",
			"a real run is recorded on a landed story, and an answer goes to a story that waits; one command does one").
			WithFix("record the run alone, then answer separately; nothing was recorded")
	}
	if len(args) == 0 {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--ran needs the story's id",
			"a run is recorded on a landed story, which an approval without an id never names").
			WithFix("name it: sdlc approve <ID> --ran \"<what you ran and what it showed>\"; sdlc status lists the owed runs; " +
				"nothing was recorded")
	}
	if strings.TrimSpace(ran) == "" {
		return sdlcerr.New(sdlcerr.BadArgument,
			"--ran was given no text",
			"the text is what stays on the story's record of the run").
			WithFix("say what you ran and what it showed: sdlc approve " + args[0] +
				" --ran \"<what you ran and what it showed>\"; nothing was recorded")
	}
	return nil
}

// runRan records a person's real run of a landed story that owes one (US-137
// AC-5, D-8). It touches neither the backlog nor the story under way.
func runRan(cmd *cobra.Command, id, ran string) error {
	s, _, unlock, err := openStoreForWriting(cmd)
	if err != nil {
		return err
	}
	defer unlock()
	story, _, err := s.Story(id)
	if err != nil {
		return err
	}
	record, err := s.Record(id)
	if err != nil {
		return err
	}
	// Claims that cannot be read count as held, the safe side, but the refusal
	// names their error rather than calling the story not landed.
	var claimsErr error
	held := func() bool {
		holders, err := s.Holders()
		_, ok := holders[id]
		claimsErr = err
		return ok || err != nil
	}
	if !landedForRun(story.Status, record, held) {
		if claimsErr != nil {
			return claimsErr
		}
		return sdlcerr.New(sdlcerr.NothingToApprove,
			id+" has not landed, so it owes no real run yet",
			"a real run is made on the landed work, and recorded once sdlc stop has landed it").
			WithFix("record it once sdlc stop has landed the story; nothing was recorded")
	}
	run, ok := record.RealRunNow()
	switch {
	case !ok || !run.Needed:
		answer := "recorded no real run as needed"
		if ok {
			answer = "recorded the real run as not-needed"
		}
		return sdlcerr.New(sdlcerr.NothingToApprove,
			id+" owes no real run: Gate 2 "+answer,
			"only a run Gate 2 recorded as needed is owed, and only an owed run is recorded").
			WithFix("sdlc status lists the stories that owe a run; nothing was recorded")
	case run.Ran != "":
		return sdlcerr.New(sdlcerr.NothingToApprove,
			id+"'s real run is recorded already, at "+cmp.Or(run.RanAt, "an unknown time")+": "+oneLine(run.Ran),
			"a story owes one real run, and a person recorded it").
			WithFix("nothing more to record: the record keeps that run; write anything a later run finds as a new story")
	}
	line := oneLine(ran)
	record.RecordRealRun(ran, line, s.Now())
	if err := s.SaveRecord(record); err != nil {
		return err
	}
	if wantJSON(cmd) {
		return emitJSON(cmd.OutOrStdout(), ranPayload{OK: true, Story: id, Ran: ran})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s  real run recorded: %s\n", id, line)
	return nil
}
