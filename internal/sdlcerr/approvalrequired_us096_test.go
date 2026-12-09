package sdlcerr

// US-096 AC-9 (from US-097): the fix of SDLC-E0037 says what a person types
// and, apart from it, what an assistant does, with no literal "..." in a
// command a person would paste. The story adds no code and retires none, so no
// `released` row changes.

import (
	"regexp"
	"strings"
	"testing"
)

// assistantSentence is where a fix turns to the assistant: a sentence, or a
// clause after a semicolon, that begins with it.
var assistantSentence = regexp.MustCompile(`(?:^|[.;] )[Aa]n assistant\b[^.]*(?:\.|$)`)

// personAndAssistant is fix split into the part an assistant is told, and the
// rest, which is the person's; ok is false where no part is the assistant's.
func personAndAssistant(fix string) (person, assistant string, ok bool) {
	flat := strings.Join(strings.Fields(fix), " ")
	at := assistantSentence.FindStringIndex(flat)
	if at == nil {
		return flat, "", false
	}
	return flat[:at[0]] + flat[at[1]:], flat[at[0]:at[1]], true
}

// AC-9: the catalogue's fix, which `sdlc gate commit pass` gives, says what a
// person types -- the slash command first, then the terminal command, as US-108
// AC-12 has it -- and apart from it what an assistant does, which is to hand
// the story over with `sdlc escalate` and stop. Nothing in it is a literal
// "...", which a person pastes as it stands.
func TestAC9E0037sFixSaysWhatAPersonTypesAndApartFromItWhatAnAssistantDoes(t *testing.T) {
	fix := fixFor(ApprovalRequired)
	for _, dots := range []string{"...", "…"} {
		if strings.Contains(fix, dots) {
			t.Errorf("SDLC-E0037's fix prints a literal %q, which a person pastes as it stands:\n%s", dots, fix)
		}
	}
	person, assistant, ok := personAndAssistant(fix)
	if !ok {
		t.Fatalf("SDLC-E0037's fix has no sentence of its own for an assistant:\n%s", fix)
	}
	if !strings.Contains(assistant, `"sdlc escalate pre_commit_approval --message `) || !strings.Contains(assistant, "stop") {
		t.Errorf("SDLC-E0037's fix does not tell an assistant to hand the story over with sdlc escalate and stop:\n%s", assistant)
	}
	for _, never := range []string{"sdlc approve", "/sdlc:approve"} {
		if strings.Contains(assistant, never) && !strings.Contains(assistant, "not") {
			t.Errorf("SDLC-E0037's fix sends an assistant to %s, a person's command:\n%s", never, assistant)
		}
	}
	if !strings.Contains(person, `"/sdlc:approve <ID>", or "sdlc approve <ID>"`) || !strings.Contains(strings.ToLower(person), "a person") {
		t.Errorf("SDLC-E0037's fix does not say what a person types, slash command first:\n%s", person)
	}
	if strings.Contains(person, "sdlc escalate") {
		t.Errorf("SDLC-E0037's fix sets the assistant's sdlc escalate among what a person does:\n%s", person)
	}
}
