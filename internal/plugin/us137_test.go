package plugin

// US-137: the verifier drives the built program through commands.run at Gate 6
// and says what it saw under `## Run` (AC-1), or, where the project configures
// none, says so and names the criterion it checked by hand (AC-3). The
// researcher says under `## Real run` whether a person must run the story once
// for real, the runbook records it at Gate 2 with --real-run, and the verifier
// and the human advocate block a `not-needed` they find wrong (AC-4). The retro
// carries `## Validation` (AC-7), and the approve skill offers --ran, the
// person's record of the run (AC-5, THREATS: the slash route).

import (
	"regexp"
	"strings"
	"testing"
)

// us137Sentences is the body folded and cut into sentences, so that a
// requirement is met by one sentence and not by words scattered over a page.
func us137Sentences(body string) []string {
	return regexp.MustCompile(`[.!?;:]\s`).Split(fold(body), -1)
}

// us137Said reports whether one sentence of body matches every pattern.
func us137Said(body string, patterns ...string) bool {
	res := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		res[i] = regexp.MustCompile(p)
	}
	for _, sentence := range us137Sentences(body) {
		all := true
		for _, re := range res {
			if !re.MatchString(sentence) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// us137Document is the heredoc the body stores the named artefact with, from
// `sdlc artifact write <name>` up to its closing delimiter.
func us137Document(t *testing.T, body, name string) string {
	t.Helper()
	open := "sdlc artifact write " + name + " <<'SDLC_DOCUMENT'\n"
	at := strings.Index(body, open)
	if at < 0 {
		t.Fatalf("the definition does not store %s with %q", name, strings.TrimSpace(open))
	}
	rest := body[at+len(open):]
	end := strings.Index(rest, "\nSDLC_DOCUMENT")
	if end < 0 {
		t.Fatalf("the %s document is not closed", name)
	}
	return rest[:end+1]
}

// us137SectionOf is the text of doc under the heading line given, up to the
// next heading of level two or above, or "" where there is no such line.
func us137SectionOf(doc, heading string) string {
	at := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(heading) + `[ \t]*$`).FindStringIndex(doc)
	if at == nil {
		return ""
	}
	rest := doc[at[1]:]
	if end := regexp.MustCompile(`(?m)^#{1,2} `).FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return rest
}

// us137HasHeading reports whether the document has the heading as a line of
// its own, so that `## Runs` or `### Run` is not taken for it.
func us137HasHeading(doc, heading string) bool {
	return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(heading) + `[ \t]*$`).MatchString(doc)
}

func TestUS137AC1TheVerifierRunsCommandsRunInTheWorktreeAndRecordsItUnderRun(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "verifier")
	doc := us137Document(t, body, "verification")
	if !us137HasHeading(doc, "## Run") {
		t.Errorf("AC-1 the VERIFICATION.md the verifier stores has no `## Run` section:\n%s", doc)
	}
	// The verb, not the key: `\brun` alone matched inside `commands.run`, so a
	// sentence that only named the key and the worktree passed.
	// The heading is taken out first, or the " Run" of a sentence that only
	// named `## Run` stood in for the verb.
	key, worktree := regexp.MustCompile("`commands\\.run`"), regexp.MustCompile(`(?i)\bworktree\b`)
	runVerb := regexp.MustCompile(`(?i)(^|[^.\w])(run|runs|running)\b`)
	toldToRun := false
	for _, sentence := range us137Sentences(body) {
		if key.MatchString(sentence) && worktree.MatchString(sentence) &&
			runVerb.MatchString(strings.ReplaceAll(sentence, "## Run", "")) {
			toldToRun = true
			break
		}
	}
	if !toldToRun {
		t.Error("AC-1 no sentence of verifier.md says to run `commands.run` in the story's worktree")
	}
	// AC-1 names the command first of what `## Run` carries: the stored section
	// asks for it, or a sentence about the section says it is recorded there.
	// `\bcommand\b` is the word on its own, which `commands.run` is not.
	command := `(?i)\bcommand\b`
	if !regexp.MustCompile(command).MatchString(us137SectionOf(doc, "## Run")) && !us137Said(body, "## Run", command) {
		t.Errorf("AC-1 neither the `## Run` section the verifier stores nor a sentence about it records the command it ran:\n%s",
			us137SectionOf(doc, "## Run"))
	}
	if !us137Said(body, `(?i)exit (status|code)`) || !us137Said(body, "## Run|`commands\\.run`", `(?i)exit (status|code)`) {
		t.Error("AC-1 verifier.md does not say that `## Run` records the command's exit status")
	}
	if !us137Said(body, "## Run|`commands\\.run`", `(?i)\b(criterion|criteria)\b`, `(?i)\bobserv|\bsaw\b|\bshowed\b`) {
		t.Error("AC-1 verifier.md does not say that `## Run` records, for each criterion the run exercised, what was observed")
	}
}

func TestUS137AC3WithoutCommandsRunTheRunSectionSaysSoAndNamesTheCriterionCheckedByHand(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "verifier")
	if !us137Said(body, "`commands\\.run`", `(?i)\b(not set|unset|not configured|isn't set|is empty)\b`,
		`(?i)by hand|step 6`) {
		t.Error("AC-3 no sentence of verifier.md says that, where `commands.run` is not set, `## Run` says so " +
			"and names the criterion checked by hand at step 6")
	}
}

func TestUS137AC4TheResearcherSaysUnderRealRunWhetherAPersonMustRunTheStory(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "researcher")
	if !us137HasHeading(body, "## Real run") && !strings.Contains(body, "`## Real run`") {
		t.Fatal("AC-4 researcher.md does not give ANALYSIS.md a `## Real run` section")
	}
	for _, want := range []struct{ what, pattern string }{
		{"a tool the project does not build", `(?i)\btool\b[^.]*\bnot build`},
		{"a command a person runs", `(?i)\bcommand\b[^.]*\bperson\b[^.]*\bruns?\b`},
		{"the one real run a person must make", `(?i)\b(one|the) real run\b`},
		{"`needed`", "`needed`"},
		{"`not-needed`", "`not-needed`"},
	} {
		if !regexp.MustCompile(want.pattern).MatchString(fold(body)) {
			t.Errorf("AC-4 researcher.md does not say %s for `## Real run`", want.what)
		}
	}
}

func TestUS137AC4TheVerifierAndTheHumanAdvocateBlockANotNeededTheyFindWrong(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"verifier", "human-advocate"} {
		t.Run("AC-4 "+name, func(t *testing.T) {
			t.Parallel()
			if !us137Said(rpAgentBody(t, name), "`not-needed`", `(?i)\bblock`) {
				t.Errorf("AC-4 no sentence of %s.md says it blocks a real run recorded `not-needed` that it finds wrong", name)
			}
		})
	}
}

func TestUS137AC4TheRunbookRecordsTheRealRunWhenItPassesGate2(t *testing.T) {
	t.Parallel()
	body := us137Skill(t, "next").Body
	found := false
	for line := range strings.SplitSeq(body, "\n") {
		if !strings.Contains(line, "sdlc gate analysis pass") {
			continue
		}
		found = true
		if !regexp.MustCompile(`--real-run[ =]<?(needed\|not-needed|needed or not-needed|needed|not-needed)`).MatchString(line) {
			t.Errorf("AC-4 the runbook passes Gate 2 without --real-run needed|not-needed: %s", line)
		}
	}
	if !found {
		t.Fatal("AC-4 the runbook has no `sdlc gate analysis pass` line")
	}
}

func TestUS137AC7TheRetroCarriesValidation(t *testing.T) {
	t.Parallel()
	body := rpAgentBody(t, "bookkeeper")
	if doc := us137Document(t, body, "retro"); !us137HasHeading(doc, "## Validation") {
		t.Errorf("AC-7 the retro the bookkeeper stores has no `## Validation` section:\n%s", doc)
	}
	if !us137Said(body, "Validation", `Gate 6`) {
		t.Error("AC-7 bookkeeper.md does not say that `## Validation` holds what ran for real at Gate 6")
	}
	if !us137Said(body, "Validation", `(?i)\bowed\b`, `(?i)\bmade\b|\bran\b|\brun\b`) {
		t.Error("AC-7 bookkeeper.md does not say that `## Validation` says whether a person's run is owed or was made")
	}
}

func TestUS137AC5TheApproveSkillOffersRan(t *testing.T) {
	t.Parallel()
	s := us137Skill(t, "approve")
	if hint := s.Front["argument-hint"]; !strings.Contains(hint, "--ran") {
		t.Errorf("AC-5 the approve skill's argument-hint does not offer --ran: %q", hint)
	}
	if !strings.Contains(s.Body, "--ran") {
		t.Error("AC-5 the approve skill's body does not say what --ran records")
	}
}

// us137Skill is the plugin's skill of that name.
func us137Skill(t *testing.T, name string) Component {
	t.Helper()
	skills, err := Skills(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("there is no %s skill", name)
	return Component{}
}
