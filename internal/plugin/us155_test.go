package plugin

// US-155: the runbook ends the session's turn while the work of the story runs
// elsewhere, and is woken by the host's report of it, instead of polling in the
// foreground. Once it has delegated a gate's work it says to end the turn and
// act on the report (AC-1), and no longer says a stop mid-story is always sent
// back; it starts `sdlc stop`, and the loop's other commands that can outlast
// the host's foreground limit, with the host's background-run option and acts
// on the exit notice, and where the host has none a person runs the stop
// (AC-3). docs/configuration.md says the same of the stop.
//
// Each row reads what the text tells the session to do, a sentence at a time,
// with lines joined and fenced code left out (us134Prose). An instruction is
// found only where no negation comes ahead of the words that make it
// (us155Says), so a sentence that forbids what the story asks for does not
// meet the row that asks for it; and the instruction the story removes, to
// wait in the foreground, is looked for as an instruction, not as a word.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// us155Paragraphs is body's paragraphs, each as prose, with fenced blocks left
// out and list items each a paragraph of their own.
func us155Paragraphs(body string) []string {
	var paragraphs []string
	var current []string
	flush := func() {
		if p := us134Prose(strings.Join(current, "\n")); p != "" {
			paragraphs = append(paragraphs, p)
		}
		current = nil
	}
	fenced := false
	for line := range strings.SplitSeq(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			flush()
			fenced = !fenced
		case fenced:
		case trimmed == "", strings.HasPrefix(trimmed, "#"):
			flush()
		case strings.HasPrefix(trimmed, "- "):
			flush()
			current = append(current, line)
		default:
			current = append(current, line)
		}
	}
	flush()
	return paragraphs
}

// us155Sentences is prose split where a sentence ends.
func us155Sentences(prose string) []string {
	return regexp.MustCompile(`[.!?](\s|$)`).Split(prose, -1)
}

// us155SentencesOf is every sentence of the paragraphs given.
func us155SentencesOf(paragraphs []string) []string {
	var all []string
	for _, p := range paragraphs {
		all = append(all, us155Sentences(p)...)
	}
	return all
}

// us155Matches reports whether text matches every one of patterns, each read
// without regard to case.
func us155Matches(text string, patterns ...string) bool {
	for _, p := range patterns {
		if !regexp.MustCompile(`(?i)` + p).MatchString(text) {
			return false
		}
	}
	return true
}

// us155Holding is those of texts that match every one of patterns.
func us155Holding(texts []string, patterns ...string) []string {
	var found []string
	for _, s := range texts {
		if us155Matches(s, patterns...) {
			found = append(found, s)
		}
	}
	return found
}

// us155Negation is a word that turns an instruction round.
var us155Negation = regexp.MustCompile(`(?i)\b(not|never|no|don't|cannot|can't)\b`)

// us155Says reports whether sentence says what every one of patterns does,
// with no negation ahead of the last of them to be found: "end your turn"
// says it, "do not end your turn" and "never ... in the background" do not.
func us155Says(sentence string, patterns ...string) bool {
	end := 0
	for _, p := range patterns {
		at := regexp.MustCompile(`(?i)` + p).FindStringIndex(sentence)
		if at == nil {
			return false
		}
		end = max(end, at[1])
	}
	return !us155Negation.MatchString(sentence[:end])
}

// us155Saying is those of sentences that say what patterns do.
func us155Saying(sentences []string, patterns ...string) []string {
	var found []string
	for _, s := range sentences {
		if us155Says(s, patterns...) {
			found = append(found, s)
		}
	}
	return found
}

// us155RunbookSentences is every sentence of the runbook's prose.
func us155RunbookSentences(t *testing.T) []string {
	t.Helper()
	return us155SentencesOf(us155Paragraphs(us134Runbook(t)))
}

// us155SectionParagraphs is the paragraphs of the runbook's section whose
// heading starts with heading.
func us155SectionParagraphs(t *testing.T, heading string) []string {
	t.Helper()
	for _, section := range regexp.MustCompile(`(?m)^## `).Split(us134Runbook(t), -1) {
		if strings.HasPrefix(section, heading) {
			return us155Paragraphs(section)
		}
	}
	t.Fatalf("the next runbook has no section %q", heading)
	return nil
}

const (
	us155EndTurn     = `\bend (your|the|its) turn\b`
	us155Delegated   = `\b(delegat\w*|agents?|subagents?|reviewers?)\b`
	us155OnTheReport = `\b(when|once|until)\b[^.]*\b(reports?|reported|hands? back|handed back|results?|notices?|notifi\w*|wakes?|woken)\b`
	us155Background  = `\b(background|run_in_background)\b`
	us155ExitNotice  = `\b(exit notice|exits|exited|its exit|notice|notifi\w*)\b`
	us155OwnTerminal = `\b(own|their) terminal\b|\bterminal of (your|their) own\b`
	us155NoBackgound = `\b(no|not|without|cannot|can't|lacks?|none)\b[^.]*\bbackground\b|\bbackground\b[^.]*\b(off|disabled|unavailable|not available)\b`
)

// us155WaitsInTheForeground is a sentence that tells the session to wait, or
// poll, in the foreground. One that only names the foreground limit, or forbids
// the wait, does not.
func us155WaitsInTheForeground(s string) bool {
	return us155Says(s, `\b(wait\w*|poll\w*)\b[^.]*\bforeground\b|\bforeground\b[^.]*\b(wait\w*|poll\w*|calls?)\b`) ||
		us155Says(s, `\b(poll|polling|until-loop)\b`)
}

// AC-1: once a gate's work is delegated, the runbook tells the session to end
// its turn and to act when the host reports the result, in a sentence that
// says both, and that sentence does not also tell it to wait.
func TestAC1OnceAGatesWorkIsDelegatedTheRunbookEndsTheTurnAndActsOnTheHostsReport(t *testing.T) {
	found := us155Saying(us155RunbookSentences(t), us155Delegated, us155EndTurn, us155OnTheReport)
	if len(found) == 0 {
		t.Fatal("AC-1 no sentence of the runbook tells the session, once it has delegated a gate's work, " +
			"to end its turn and act when the host reports the result")
	}
	for _, s := range found {
		if us155WaitsInTheForeground(s) {
			t.Errorf("AC-1 the sentence that ends the turn also tells the session to wait for the agents itself:\n%s", s)
		}
	}
}

// AC-1: the sentence that said every stop mid-story is sent back is gone. A
// sentence that says the Stop hook sends the session back says when; and none
// forbids ending the turn while agents or a background command run, which is
// the opposite of AC-1.
func TestAC1TheRunbookNoLongerSaysAStopMidStoryIsAlwaysSentBack(t *testing.T) {
	sentences := us155RunbookSentences(t)
	for _, s := range us155Holding(sentences, `\bstop hook\b[^.]*\b(sends?|sent)\b[^.]*\bback\b`) {
		if !us155Matches(s, `\b(if|while|when|whenever|unless)\b[^.]*\b(sends?|sent)\b`) || us155Matches(s, `\balways\b`) {
			t.Errorf("AC-1 the runbook still says the Stop hook sends a stop mid-story back, with no word of when:\n%s", s)
		}
	}
	for _, s := range us155Holding(sentences, `\b(do not|don't|never|must not)\b[^.]*\bend (your|the) turn\b`) {
		if us155Matches(s, `\b(agents?|subagents?|delegat\w*|reports?|background|running|runs)\b`) {
			t.Errorf("AC-1 the runbook forbids ending the turn while work of the story runs:\n%s", s)
		}
	}
}

// AC-1 and AC-3: nowhere does the runbook tell the session to wait for an
// agent or a command in the foreground: that wait is what the story removes.
func TestAC1AndAC3TheRunbookNeverTellsTheSessionToWaitInTheForeground(t *testing.T) {
	for _, s := range us155RunbookSentences(t) {
		if us155WaitsInTheForeground(s) {
			t.Errorf("AC-1 AC-3 the runbook tells the session to wait in the foreground:\n%s", s)
		}
	}
}

// THREATS (model-generated content): woken by an agent's report, the session
// still reads the loop's state from sdlc, not from the report.
func TestAC1TheSessionWokenByAReportStillReadsTheLoopsStateFromSdlc(t *testing.T) {
	if len(us155Holding(us155RunbookSentences(t), `\bstate\b`, "`sdlc`", `\bnot\b[^.]*\bconversation\b`)) == 0 {
		t.Error("AC-1 the runbook no longer says the loop's state comes from the sdlc command and not the conversation")
	}
}

// AC-3: at Gate 9 the session starts `sdlc stop` with the host's background
// run and acts on its exit notice; the foreground timeout it gave is gone.
func TestAC3AtGate9TheRunbookStartsSdlcStopInTheBackgroundAndActsOnItsExitNotice(t *testing.T) {
	gate9 := us155SectionParagraphs(t, "Gate 9")
	if len(us155Saying(us155SentencesOf(gate9), "`sdlc stop`", us155Background, us155ExitNotice)) == 0 {
		t.Error("AC-3 no sentence of Gate 9 says to start `sdlc stop` with the host's background run and act on its exit notice")
	}
	for _, p := range gate9 {
		if us155Matches(p, `\b600000\b|\blongest timeout\b|\bten minutes\b`) {
			t.Errorf("AC-3 Gate 9 still runs the stop in the foreground under the host's timeout:\n%s", p)
		}
	}
}

// AC-3: where the host has no background run, the stop goes to a person as it
// does today, with the warning that it runs the story's code as them
// (THREATS, elevation of privilege). This is the one place a clause with no
// background run in it belongs.
func TestAC3WhereTheHostHasNoBackgroundRunAPersonRunsTheStopAfterReadingTheStory(t *testing.T) {
	found := us155Holding(us155SectionParagraphs(t, "Gate 9"),
		us155NoBackgound, `\bperson\b`, us155OwnTerminal, `\bread(ing)? the story\b`, `\bas them\b`)
	if len(found) == 0 {
		t.Error("AC-3 Gate 9 does not hand the stop to a person, in their own terminal and after reading the story, " +
			"where the host has no background run")
	}
}

// AC-3: the loop's other commands that run the configured commands and can
// outlast the foreground limit, the freeze at Gate 3 and the implementation
// gate at Gate 5, start in the background too and are acted on at their exit.
// Gate 5 may say so by sending the session to Gate 3's way, which the Gate 3
// row holds to the exit notice: the runbook has bytes for one of the two.
func TestAC3TheFreezeAndTheImplementationGateStartInTheBackgroundAndAreActedOnAtTheirExit(t *testing.T) {
	gate3 := us155SentencesOf(us155SectionParagraphs(t, "Gate 3"))
	if len(us155Saying(gate3, `\bfreeze\b`, us155Background, us155ExitNotice)) == 0 {
		t.Error("AC-3 Gate 3 does not say to start the freeze in the background and act on its exit notice")
	}
	gate5 := us155SentencesOf(us155SectionParagraphs(t, "Gate 5"))
	if len(us155Saying(gate5, `\bgate\b`, us155Background, us155ExitNotice+`|\bas at Gate 3\b`)) == 0 {
		t.Error("AC-3 Gate 5 does not say to record the implementation gate in the background and act on its exit notice, " +
			"or to do it as at Gate 3")
	}
	for name, sentences := range map[string][]string{"Gate 3": gate3, "Gate 5": gate5} {
		for _, s := range sentences {
			if us155WaitsInTheForeground(s) {
				t.Errorf("AC-3 %s still waits on a command in the foreground:\n%s", name, s)
			}
		}
	}
}

// The person's reading A-2 (with AC-3): only the story's own `sdlc stop`
// holds the count. A stop made while a backgrounded freeze or implementation
// gate runs is sent back once; the runbook says to end the turn again, not to
// work round the hook.
func TestAC3TheRunbookSaysAStopSentBackWhileABackgroundCommandRunsIsEndedAgain(t *testing.T) {
	found := us155Saying(us155RunbookSentences(t),
		`\b(sent back|sends? (you|it|the session) back|stop hook)\b`, us155Background, `\bend (your|the|its) turn again\b|\bend it again\b`)
	if len(found) == 0 {
		t.Error("A-2 the runbook does not say that a stop sent back while a backgrounded command runs is ended again")
	}
}

// AC-3: docs/configuration.md, where it says how long a session's stop has,
// says what the runbook does: the session starts the stop in the background,
// and a person runs it in their own terminal only where the host has no
// background run, with the warning kept.
func TestAC3TheConfigurationPageSaysTheSessionsStopRunsInTheBackground(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(raw), "\n### At landing\n")
	if !found {
		t.Fatal("docs/configuration.md has no \"At landing\" section")
	}
	section, _, _ = strings.Cut(section, "\n#")
	paragraphs := us155Paragraphs(section)
	sentences := us155SentencesOf(paragraphs)
	if len(us155Saying(sentences, "`sdlc stop`", us155Background)) == 0 {
		t.Error("AC-3 docs/configuration.md does not say the session starts `sdlc stop` in the background")
	}
	if len(us155Holding(paragraphs, us155OwnTerminal, us155NoBackgound)) == 0 {
		t.Error("AC-3 docs/configuration.md does not keep a stop in your own terminal for a host with no background run")
	}
	if len(us155Holding(sentences, `\bten minutes\b`, "`sdlc stop`|stop")) != 0 {
		t.Error("AC-3 docs/configuration.md still gives a session's stop ten minutes for the landing")
	}
	if !strings.Contains(strings.Join(strings.Fields(section), " "), "Read the story before you run it") {
		t.Error("AC-3 docs/configuration.md lost the warning that a stop you run yourself runs the story's code as you")
	}
}

// The rows above must not be met by a text that says the opposite: each
// evasion the test review found, and each wording AC-3 itself uses, is put to
// the helper the rows go by.
func TestAC1AndAC3TheRunbookRowsReadInstructionsAndNotWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		sentence string
		says     bool
		patterns []string
	}{
		{"After delegating a gate's work, end your turn; act when the host reports a result", true,
			[]string{us155Delegated, us155EndTurn, us155OnTheReport}},
		{"Once you have delegated a gate's work to agents, do not end your turn until the agents report", false,
			[]string{us155Delegated, us155EndTurn, us155OnTheReport}},
		{"With one, start `sdlc stop` in `<worktree>` in the background and act on its exit notice", true,
			[]string{"`sdlc stop`", us155Background, us155ExitNotice}},
		{"Never run `sdlc stop` in the background; there is no exit notice", false,
			[]string{"`sdlc stop`", us155Background, us155ExitNotice}},
		{"If the Stop hook sends you back while a background command runs, end your turn again", true,
			[]string{`\bstop hook\b`, us155Background, `\bend (your|the|its) turn again\b`}},
		{"If the Stop hook sends you back while a background command runs, do not end your turn again", false,
			[]string{`\bstop hook\b`, us155Background, `\bend (your|the|its) turn again\b`}},
	} {
		if got := us155Says(c.sentence, c.patterns...); got != c.says {
			t.Errorf("AC-1 AC-3 %q is read as saying it: %t, want %t", c.sentence, got, c.says)
		}
	}
	for sentence, waits := range map[string]bool{
		"Then freeze in the background, waiting in bounded foreground calls":                          true,
		"Wait for each agent in the foreground":                                                       true,
		"Poll its output until it ends":                                                               true,
		"Start a command that can outlast the host's foreground limit with the host's background run": false,
		"Never wait in the foreground":                                                                false,
	} {
		if got := us155WaitsInTheForeground(sentence); got != waits {
			t.Errorf("AC-1 AC-3 %q is read as a wait in the foreground: %t, want %t", sentence, got, waits)
		}
	}
}
