package cli

// US-132 AC-7: docs/the-loop.md (Gate 3 and the freeze), docs/enforcement.md,
// docs/commands.md and SECURITY.md describe the correction and say plainly
// what it guarantees and what it does not. Each statement is a group of words
// in one sentence, any word of a group, so that the prose is the writer's.
// enforcement.md and SECURITY.md also say what P-1 settled (D-15): the
// correction holds only through commands the hook reads, a script it does not
// read reaches refreeze, and a person notices it in sdlc log.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// u132Sentences is text with its whitespace folded, split where a sentence,
// a heading or a list item ends.
func u132Sentences(text string) []string {
	var out []string
	for _, block := range regexp.MustCompile(`\n\s*\n|\n\s*[-*#]+\s`).Split(text, -1) {
		flat := strings.ToLower(strings.Join(strings.Fields(block), " "))
		for _, s := range regexp.MustCompile(`[.!?:;](\s+|$)`).Split(flat, -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// u132Says reports whether one sentence of text holds a word of every group.
func u132Says(text string, groups ...[]string) bool {
	return slices.ContainsFunc(u132Sentences(text), func(s string) bool {
		for _, g := range groups {
			if !slices.ContainsFunc(g, func(w string) bool { return strings.Contains(s, w) }) {
				return false
			}
		}
		return true
	})
}

// u132Statements are what every page says of the correction.
var u132Statements = []struct {
	name   string
	groups [][]string
}{
	{"AC-7 the implementer cannot change its own tests",
		[][]string{{"implementer"}, {"cannot", "never", "may not"}, {"test"}, {"refreeze", "correct"}}},
	{"AC-7 a corrected test still fails without the behaviour",
		[][]string{{"correct", "refreeze"}, {"fail"}, {"without the behaviour", "at the cut", "cut from"}}},
	{"AC-7 the criteria cannot move",
		[][]string{{"criteria"}, {"cannot", "byte for byte", "unchanged", "not move", "cannot move"}, {"refreeze", "correct", "freeze"}}},
	{"AC-7 two agents other than the implementer may loosen a test, which sdlc log shows",
		[][]string{{"loosen", "weaken"}, {"criterion", "criteria"}, {"two agents", "sdet", "test reviewer"}}},
	{"AC-7 the person sees a correction afterwards in sdlc log",
		[][]string{{"sdlc log"}, {"correction", "refreeze"}}},
}

// u132Page is a file of the repository, by its path from the root.
func u132Page(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// u132Section is the part of md from the heading that starts with opening to
// the next heading of the same level or above.
func u132Section(t *testing.T, md, opening string) string {
	t.Helper()
	at := strings.Index(md, opening)
	if at < 0 {
		t.Fatalf("there is no heading %q", opening)
	}
	level := strings.Index(opening, " ")
	rest := md[at+len(opening):]
	end := regexp.MustCompile(`(?m)^#{1,` + string(rune('0'+level)) + `} `).FindStringIndex(rest)
	if end == nil {
		return md[at:]
	}
	return md[at : at+len(opening)+end[0]]
}

func TestAC7EveryPageSaysWhatTheCorrectionGuaranteesAndWhatItDoesNot(t *testing.T) {
	t.Parallel()
	pages := map[string]string{
		"docs/the-loop.md, Gate 3": u132Section(t, u132Page(t, "docs/the-loop.md"), "### Gate 3"),
		"docs/enforcement.md":      u132Page(t, "docs/enforcement.md"),
		"docs/commands.md":         u132Page(t, "docs/commands.md"),
		"SECURITY.md":              u132Page(t, "SECURITY.md"),
	}
	for where, text := range pages {
		for _, s := range u132Statements {
			if !u132Says(text, s.groups...) {
				t.Errorf("%s does not say, in one sentence: %s", where, s.name)
			}
		}
	}
}

// AC-7 with P-1 (D-15): enforcement.md and SECURITY.md say the correction
// holds only through commands the hook reads, that a script it does not read
// reaches refreeze, and how a person notices that in sdlc log.
func TestAC7EnforcementAndSecuritySayTheScriptRouteIsNotHeldAndHowToNoticeIt(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{"docs/enforcement.md", "SECURITY.md"} {
		text := u132Page(t, rel)
		if !u132Says(text, []string{"script"}, []string{"refreeze"}, []string{"not held", "does not read", "is not read", "cannot read"}) {
			t.Errorf("AC-7 %s does not say that a script the hook does not read reaches sdlc refreeze", rel)
		}
		if !u132Says(text, []string{"sdlc log", "sdlc trace"}, []string{"notice", "see", "spot", "look for", "shows"}, []string{"refreeze", "correction", "decision"}) {
			t.Errorf("AC-7 %s does not say how a person notices a correction made that way", rel)
		}
	}
}

// AC-7 and AC-4: docs/enforcement.md gives the implementer's rule a section,
// and the freeze's file-tool rules say the SDET writes the correction.
func TestAC7EnforcementNamesTheImplementersRuleAndTheSDETsWrites(t *testing.T) {
	t.Parallel()
	doc := page(t, "enforcement.md")
	section := u132Section(t, doc, "### `implementer-does-not-refreeze`")
	if !u132Says(section, []string{"implementer"}, []string{"sdlc refreeze"}) {
		t.Errorf("AC-4 the implementer-does-not-refreeze section does not say what it refuses:\n%s", section)
	}
	frozen := u132Section(t, doc, "### `frozen-test-is-not-edited`")
	if !u132Says(frozen, []string{"sdet"}, []string{"refreeze", "correction"}) {
		t.Errorf("AC-4 the frozen-test-is-not-edited section does not say the SDET writes a correction:\n%s", frozen)
	}
}

// AC-7: docs/commands.md has a section for sdlc refreeze that names its
// --reason, its conditions and the code it refuses with.
func TestAC7TheCommandsPageDescribesRefreeze(t *testing.T) {
	t.Parallel()
	doc := page(t, "commands.md")
	at := regexp.MustCompile("(?m)^#+ .*`?sdlc refreeze").FindStringIndex(doc)
	if at == nil {
		t.Fatal("AC-7 docs/commands.md has no heading for sdlc refreeze")
	}
	section := doc[at[0]:]
	if next := regexp.MustCompile(`(?m)^#{1,3} `).FindAllStringIndex(section, 2); len(next) == 2 {
		section = section[:next[1][0]]
	}
	for _, want := range []string{"--reason", "SDLC-E0097", "max_corrections", "frozen_test_wrong", "name_pattern"} {
		if !strings.Contains(section, want) {
			t.Errorf("AC-7 the sdlc refreeze section of docs/commands.md does not name %s:\n%s", want, section)
		}
	}
}
