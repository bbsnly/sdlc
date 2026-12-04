package cli

// US-137 AC-8: docs/configuration.md gives commands.run an example for a Go
// CLI, a Node service and a Python web app; docs/commands.md, docs/the-loop.md
// and docs/troubleshooting.md describe the rest: the refusal at Gate 6, the
// real run recorded at Gate 2, the owed runs status and trace list, and the
// person's --ran. SDLC-E0100's own section is held by internal/sdlcerr.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestUS137AC8TheConfigurationPageGivesCommandsRunAnExampleForEachKindOfProgram(t *testing.T) {
	t.Parallel()
	text := page(t, "configuration.md")
	flat := strings.Join(strings.Fields(text), " ")
	for _, want := range []string{"commands.run", "SDLC-E0100", "troubleshooting.md#sdlc-e0100", "## Run"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-8 docs/configuration.md does not say %q", want)
		}
	}
	// A label alone is a sentence, not an example: each kind of program has a
	// `"run":` value of its own in a fence of the page, which drives the
	// program with its own toolchain. One value counts for one kind only, so a
	// single command naming go, npm and python is not three examples.
	kinds := []struct{ what, label, toolchain string }{
		{"a Go CLI", `(?i)\bGo\b[^\n]{0,40}\bCLI\b`, `\bgo (build|run|install)\b`},
		{"a Node service", `(?i)\bNode(\.js)?\b[^\n]{0,40}\bservice\b`, `\b(node|npm|npx)\b`},
		{"a Python web app", `(?i)\bPython\b[^\n]{0,40}\bweb (app|application)\b`, `\bpython3?\b`},
	}
	var values []string
	value := regexp.MustCompile(`"run"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	for _, f := range fdFences(text) {
		for _, m := range value.FindAllStringSubmatch(f.body, -1) {
			if strings.TrimSpace(m[1]) != "" {
				values = append(values, m[1])
			}
		}
	}
	fits := func(k, v int) bool { return regexp.MustCompile(kinds[k].toolchain).MatchString(values[v]) }
	for _, kind := range kinds {
		if !regexp.MustCompile(kind.label).MatchString(text) {
			t.Errorf("AC-8 docs/configuration.md does not name %s beside its commands.run example", kind.what)
		}
		if !slices.ContainsFunc(values, func(v string) bool { return regexp.MustCompile(kind.toolchain).MatchString(v) }) {
			t.Errorf("AC-8 docs/configuration.md has no fenced \"run\": value that drives %s (one matching %s); the values are %q",
				kind.what, kind.toolchain, values)
		}
	}
	distinct := false
	for a := range values {
		for b := range values {
			for c := range values {
				if a != b && b != c && a != c && fits(0, a) && fits(1, b) && fits(2, c) {
					distinct = true
				}
			}
		}
	}
	if !distinct {
		t.Errorf("AC-8 docs/configuration.md does not give three fenced \"run\": values, one for each kind of program: %q", values)
	}
	// THREATS: a run that writes into the worktree leaves untracked files the
	// commit gate refuses, so the examples build somewhere else.
	if !regexp.MustCompile(`(?i)\btemporary director|mktemp`).MatchString(text) {
		t.Error("AC-8 docs/configuration.md does not say commands.run builds into a temporary directory")
	}
	if !regexp.MustCompile("(?i)`?sdlc init`?[^.]{0,80}\\b(writes no|does not write|never writes)\\b[^.]{0,40}`?(commands\\.)?run`?").MatchString(flat) {
		t.Error("AC-8 docs/configuration.md does not say that sdlc init writes no commands.run")
	}
}

func TestUS137AC8TheCommandsPageDescribesRealRunOwedRunsAndRan(t *testing.T) {
	t.Parallel()
	text := page(t, "commands.md")
	for _, c := range []struct{ section, want string }{
		{"## `sdlc gate GATE STATUS`", "--real-run"},
		{"## `sdlc gate GATE STATUS`", "SDLC-E0100"},
		{"## `sdlc gate GATE STATUS`", "commands.run"},
		{"## `sdlc status`", "owed runs:"},
		{"## `sdlc status`", "owed_runs"},
		{"## `sdlc trace`", "owed runs"},
		{"## `sdlc approve`", "--ran"},
		{"## `sdlc doctor`", "commands.run"},
	} {
		if !strings.Contains(us137Section(t, text, c.section), c.want) {
			t.Errorf("AC-8 docs/commands.md, under %s, does not say %q", c.section, c.want)
		}
	}
}

func TestUS137AC8TheLoopPageDescribesTheRunAtGate6AndTheOwedRun(t *testing.T) {
	t.Parallel()
	flat := strings.Join(strings.Fields(page(t, "the-loop.md")), " ")
	for _, want := range []string{"commands.run", "## Run", "## Real run", "--real-run", "owed", "--ran", "## Validation"} {
		if !strings.Contains(flat, want) {
			t.Errorf("AC-8 docs/the-loop.md does not say %q", want)
		}
	}
}

// D-6: approve --ran on a story that owes no run is refused with SDLC-E0035,
// so that code's section says when.
func TestUS137AC8TheTroubleshootingPageSaysWhenRanIsRefused(t *testing.T) {
	t.Parallel()
	section := us137Section(t, page(t, "troubleshooting.md"), "### SDLC-E0035")
	if !strings.Contains(section, "--ran") {
		t.Errorf("AC-8 D-6 the SDLC-E0035 section of docs/troubleshooting.md does not say --ran is refused for a story that owes no run:\n%s", section)
	}
}

// docs/ reproduces command output, and these pages quote doctor's whole
// report: AC-3's line goes in each where doctor prints it, after the freeze
// check and before sdlc on PATH, as US-112.2's freeze check line did.
func TestUS137AC3AC8ThePagesThatQuoteDoctorsReportShowTheRunCommandLine(t *testing.T) {
	t.Parallel()
	line := regexp.MustCompile(`(?m)^ {2}warning {2}run command {10}commands\.run is not set`)
	freeze := regexp.MustCompile(`(?m)^ {2}ok {7}freeze check `)
	for _, rel := range []string{"docs/commands.md", "docs/guides/adding-to-an-existing-project.md", "docs/guides/why-was-i-refused.md"} {
		quoted := false
		for _, f := range fdFences(us1121Source(t, rel)) {
			at := strings.Index(f.body, "sdlc on PATH")
			if at < 0 || !freeze.MatchString(f.body) {
				continue
			}
			quoted = true
			found, after := line.FindStringIndex(f.body), freeze.FindStringIndex(f.body)
			if found == nil || found[0] > at || found[0] < after[0] {
				t.Errorf("AC-3 %s quotes doctor's report without the run command line between the freeze check and sdlc on PATH:\n%s", rel, f.body)
			}
		}
		if !quoted {
			t.Errorf("%s no longer quotes doctor's report, so this holds nothing", rel)
		}
	}
}

// us137Section is the text under the heading given, up to the next heading of
// the same level or above.
func us137Section(t *testing.T, text, heading string) string {
	t.Helper()
	at := strings.Index(text, "\n"+heading)
	if at < 0 {
		t.Fatalf("there is no %q", heading)
	}
	level := strings.Index(heading, " ")
	rest := text[at+1+len(heading):]
	end := regexp.MustCompile(`\n#{1,` + string(rune('0'+level)) + `} `).FindStringIndex(rest)
	if end != nil {
		rest = rest[:end[0]]
	}
	return strings.Join(strings.Fields(rest), " ")
}
