package cli

// US-159 AC-6, the page: docs/commands.md documents the three new forms. And
// what the page on enforcement lists as the project manager's has to keep up
// with the two new commands that only read.

import (
	"regexp"
	"strings"
	"testing"
)

// u159Section is the part of a page under the `## ` heading that is exactly
// this command, with what may follow it in the heading, up to the next.
func u159Section(t *testing.T, doc, heading string) string {
	t.Helper()
	at := regexp.MustCompile("(?m)^## `" + regexp.QuoteMeta(heading) + "[^`\n]*`$").FindStringIndex(doc)
	if at == nil {
		t.Fatalf("docs/commands.md has no section for `%s`", heading)
	}
	rest := doc[at[1]:]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		rest = rest[:next]
	}
	return rest
}

func TestUS159AC6TheCommandsPageDocumentsTheThreeNewForms(t *testing.T) {
	t.Parallel()
	doc := page(t, "commands.md")
	contents, _, _ := strings.Cut(doc, "\n## Introduction")
	for _, c := range []struct {
		heading string
		says    []string
	}{
		{"sdlc finding list", []string{"`--gate`", "`--role`", "`--story`", "--json", "sdlc finding list --gate", "closing"}},
		{"sdlc story show", []string{"--json", "sdlc story show ", "backlog"}},
		{"sdlc staffing show", []string{"`--brief`", "--json", "`at_gate`", "`by_hand`"}},
	} {
		t.Run("AC-6 "+c.heading, func(t *testing.T) {
			section := u159Section(t, doc, c.heading)
			for _, want := range c.says {
				if !strings.Contains(section, want) {
					t.Errorf("AC-6 the section on `%s` does not say %q", c.heading, want)
				}
			}
			if !strings.Contains(contents, "- [`"+c.heading) {
				t.Errorf("AC-6 the contents of docs/commands.md do not list `%s`", c.heading)
			}
		})
	}
}

func TestUS159AC6TheEnforcementPageListsTheNewReadingCommandsAsTheProjectManagers(t *testing.T) {
	t.Parallel()
	_, rest, found := strings.Cut(page(t, "enforcement.md"), "### `project-manager-only-staffs`")
	if !found {
		t.Fatal("docs/enforcement.md has no section on project-manager-only-staffs")
	}
	section, _, _ := strings.Cut(rest, "\n### ")
	section = strings.Join(strings.Fields(section), " ")
	for _, want := range []string{"`sdlc story show`", "`sdlc finding list`"} {
		if !strings.Contains(section, want) {
			t.Errorf("AC-6 the project manager's rule does not list %s", want)
		}
	}
}
