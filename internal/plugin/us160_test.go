package plugin

// US-160: the agents' definitions say what keeps CODEMAP.md a map and a plan
// the design as it stands. The bookkeeper is told that a section states where
// something is and never how it behaves, that a section is at most twelve
// lines and that a package is added to the table by replacing the table whole
// (AC-1, AC-2); every definition that names CODEMAP.md says to list its
// headings and read the sections for the paths the story touches (AC-3); and
// the implementer is told a revision rewrites the plan as it now stands, with
// no section per revision and no record of where a finding landed (AC-4).
//
// A duty is read a sentence at a time, with lines joined and fenced blocks
// kept, and is met by a sentence that matches every one of its patterns, each
// read without regard to case. The patterns are the words the criterion uses,
// so the prose around them is the implementer's.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// us160Sentences is text split where a sentence, a clause set off by a colon or
// a semicolon, or a list item ends.
func us160Sentences(text string) []string {
	var out []string
	for _, block := range regexp.MustCompile(`\n\s*\n|\n\s*[-*#]+\s`).Split(strings.ReplaceAll(text, "\r\n", "\n"), -1) {
		flat := strings.Join(strings.Fields(block), " ")
		for _, s := range regexp.MustCompile(`[.!?:;](\s+|$)`).Split(flat, -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// us160Says reports whether some sentence of text matches every one of
// patterns.
func us160Says(text string, patterns ...string) bool {
	res := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		res[i] = regexp.MustCompile(`(?i)` + p)
	}
	return slices.ContainsFunc(us160Sentences(text), func(s string) bool {
		return !slices.ContainsFunc(res, func(re *regexp.Regexp) bool { return !re.MatchString(s) })
	})
}

// us160Turned is a word that turns an instruction round.
var us160Turned = regexp.MustCompile(`(?i)\b(no|not|never|don't|cannot|can't|without|nothing|neither|nor)\b`)

// us160Instructs reports whether some sentence of text says what every one of
// patterns does, as an instruction: each pattern is found, and no word that
// turns it round stands ahead of the last of them. "List its headings" says
// it; "do not list the headings" does not, and "read the sections, not the
// whole file" does, because its negation comes after what it negates.
func us160Instructs(text string, patterns ...string) bool {
	res := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		res[i] = regexp.MustCompile(`(?i)` + p)
	}
	return slices.ContainsFunc(us160Sentences(text), func(s string) bool {
		end := 0
		for _, re := range res {
			at := re.FindStringIndex(s)
			if at == nil {
				return false
			}
			end = max(end, at[1])
		}
		return !us160Turned.MatchString(s[:end])
	})
}

func us160Agent(t *testing.T, name string) Component {
	t.Helper()
	agents, err := Agents(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("there is no %s agent", name)
	return Component{}
}

const us160Negation = `\b(no|not|never|without|nothing)\b`

// AC-2: the bookkeeper is told what a section of the map holds.
func TestAC2TheBookkeeperIsToldASectionStatesWhereSomethingIsAndNeverHowItBehaves(t *testing.T) {
	body := us160Agent(t, "bookkeeper").Body
	if !us160Says(body, `\bsection\b`, `\bwhere\b.*\b(never|not|no)\b.*\bhow\b.*\bbehav`) {
		t.Error("AC-2 the bookkeeper's definition has no sentence that says a section states where something is and never how it behaves")
	}
}

// AC-1, AC-2: the bookkeeper writes sections that keep the map inside what the
// test holds it to, since `sdlc stop` puts them on trunk with no test run, and
// adds a package by replacing the table section whole, the one way
// `sdlc codemap write` reaches it.
func TestAC1TheBookkeeperIsToldASectionIsAtMostTwelveLinesAndATableChangesWhole(t *testing.T) {
	body := us160Agent(t, "bookkeeper").Body
	if !us160Says(body, `\bsection\b`, `\b(12|twelve)\b`, `\blines?\b`) {
		t.Error("AC-1 the bookkeeper's definition does not say a section of the map is at most twelve lines")
	}
	if !us160Says(body, `\btable\b`, `\breplac`, `\b(whole|entire|entirely|all of)\b`) {
		t.Error("AC-2 the bookkeeper's definition does not say a package is added to the table by replacing the table section whole")
	}
}

// AC-3: every agent definition that names CODEMAP.md says to list its headings
// and read the sections for the paths the story touches, so that an agent no
// longer reads the whole file on every run.
func TestAC3EveryDefinitionThatNamesTheMapSaysToListItsHeadingsAndReadTheSectionsForThePathsTheStoryTouches(t *testing.T) {
	agents, err := Agents(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, a := range agents {
		if !strings.Contains(a.Body, "CODEMAP.md") {
			continue
		}
		named[a.Name] = true
		if !us160Instructs(a.Body, `\blist\b`, `\bheadings?\b`, `CODEMAP`) {
			t.Errorf("AC-3 %s names CODEMAP.md and does not say to list its headings", a.Name)
		}
		if !us160Instructs(a.Body, `\bread\b`, `\bsections?\b`, `\bpaths?\b`, `\btouch`) {
			t.Errorf("AC-3 %s names CODEMAP.md and does not say to read the sections for the paths the story touches", a.Name)
		}
	}
	for _, want := range []string{"researcher", "architect", "sdet", "code-reviewer", "bookkeeper"} {
		if !named[want] {
			t.Errorf("AC-3 the %s definition no longer names CODEMAP.md, so it is not held to reading only a part of it", want)
		}
	}
}

// AC-4: the implementer's definition says a revision rewrites the plan as it
// now stands, with no section per revision and no record of where a finding
// landed, because sdlc keeps each revision and gives a reviewer the
// difference. The sentence it had, which gave the plan a section of
// cross-references to hold, is gone.
func TestAC4TheImplementerIsToldARevisionRewritesThePlanAsItNowStands(t *testing.T) {
	body := us160Agent(t, "implementer").Body
	if !us160Instructs(body, `\brevision`, `\brewrit\w*`, `\bplan\b`, `\bas it (now )?stands\b`) {
		t.Error("AC-4 the implementer's definition does not say a revision rewrites the plan as it now stands")
	}
	// The negation is tied to what it negates: no section, then per revision; no
	// record, then of where a finding landed. A sentence that adds a section or
	// records where a finding landed says the opposite and does not match.
	if !us160Says(body, `\b(no|not|never|without)\b[^,]{0,30}\bsection\b[^,]{0,30}\brevision\b`) &&
		!us160Says(body, `\brevision\b[^,]{0,40}\b(no|not|never|without)\b[^,]{0,20}\bsection\b`) {
		t.Error("AC-4 the implementer's definition does not say a revision gets no section of its own")
	}
	if !us160Says(body, `\b(no|not|never|without|nothing)\b[^,]{0,30}\brecord\w*\b[^,]{0,30}\bfinding\b[^,]{0,20}\blanded\b`) {
		t.Error("AC-4 the implementer's definition does not say the plan holds no record of where a finding landed")
	}
	keeps := us160Instructs(body, `\bsdlc\b`, `\b(keeps|kept|stores)\b`, `\brevision`, `\bdiff(erence)?\b`) ||
		us160Instructs(body, `\bsdlc\b`, `\b(keeps|kept|stores)\b`, `\brevision`) && us160Instructs(body, `\breviewer\b`, `\bdiff(erence)?\b`)
	if !keeps {
		t.Error("AC-4 the implementer's definition does not say sdlc keeps each revision and gives a reviewer the difference")
	}
}

// AC-4: nowhere does the implementer's definition still tell it to write the
// plan's "Where each finding landed" section; where it names it, it is to say
// there is none.
func TestAC4TheImplementerIsNoLongerToldToWriteAFindingsSectionInThePlan(t *testing.T) {
	body := us160Agent(t, "implementer").Body
	for _, s := range us160Sentences(body) {
		if regexp.MustCompile(`(?i)where each finding landed`).MatchString(s) &&
			!regexp.MustCompile(`(?i)`+us160Negation).MatchString(s) {
			t.Errorf("AC-4 the implementer's definition still names the plan's findings section without saying it is not written: %q", s)
		}
	}
}
