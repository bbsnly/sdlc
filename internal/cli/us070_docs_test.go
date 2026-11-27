package cli

// US-070 AC-13: docs/the-loop.md (with a glossary entry that says maturity is
// not a gate and not the contract's phase), docs/configuration.md,
// docs/commands.md and docs/troubleshooting.md describe maturity,
// backlog.default_maturity, HARDENING.md and `sdlc promote`, and quote
// promote's output as it prints it. AC-9 and decision D-10: the experimental
// mark is one fixed phrase, defined in docs/the-loop.md.

import (
	"regexp"
	"strings"
	"testing"
)

// us070Mark is the experimental mark: "Experimental (maturity: poc)", or mvp,
// or the form with <level> that defines it.
var us070Mark = regexp.MustCompile(`Experimental \(maturity: (poc|mvp|<level>)\)`)

// us070Section is the `## ` or `### ` section of a page whose heading holds
// heading, with its white space folded, to the next heading of either level.
func us070Section(t *testing.T, name, heading string) string {
	t.Helper()
	for _, part := range regexp.MustCompile(`(?m)^##+ `).Split(page(t, name), -1) {
		first, _, _ := strings.Cut(part, "\n")
		if strings.Contains(first, heading) {
			return strings.Join(strings.Fields(part), " ")
		}
	}
	t.Errorf("docs/%s has no section headed with %q", name, heading)
	return ""
}

func TestAC13TheLoopsGlossarySaysMaturityIsNotAGateAndNotThePhase(t *testing.T) {
	t.Parallel()
	words := us070Section(t, "the-loop.md", "The words these pages use")
	entry := ""
	for bullet := range strings.SplitSeq(words, " - ") {
		if regexp.MustCompile(`(?i)^\*\*[^*]*maturity[^*]*\*\*`).MatchString(strings.TrimPrefix(bullet, "- ")) {
			entry = bullet
		}
	}
	if entry == "" {
		t.Fatal("AC-13 the glossary of docs/the-loop.md has no entry for maturity")
	}
	for _, want := range []string{"`poc`", "`mvp`", "`production`", "not a gate", "phase"} {
		if !strings.Contains(entry, want) {
			t.Errorf("AC-13 the glossary entry for maturity does not say %q: %s", want, entry)
		}
	}
	loop := strings.Join(strings.Fields(page(t, "the-loop.md")), " ")
	for _, want := range []string{"HARDENING.md", "`sdlc promote", "/sdlc:promote", "backlog.default_maturity", "## Likely failures", "maturity: <level>"} {
		if !strings.Contains(loop, want) {
			t.Errorf("AC-13 docs/the-loop.md does not say %q", want)
		}
	}
	if !us070Mark.MatchString(loop) {
		t.Error("AC-9 docs/the-loop.md does not define the experimental mark, Experimental (maturity: <level>)")
	}
}

func TestAC13ConfigurationMdDescribesBacklogDefaultMaturity(t *testing.T) {
	t.Parallel()
	backlog := us070Section(t, "configuration.md", "`backlog`")
	for _, want := range []string{"default_maturity", "`production`", "`poc`", "`mvp`", "sdlc doctor"} {
		if !strings.Contains(backlog, want) {
			t.Errorf("AC-13 the `backlog` section of docs/configuration.md does not say %q", want)
		}
	}
}

func TestAC13CommandsMdDescribesPromoteAndQuotesItsOutputAsItPrints(t *testing.T) {
	t.Parallel()
	promote := us070Section(t, "commands.md", "`sdlc promote")
	for _, want := range []string{"poc", "mvp", "production", "ready", "HARDENING.md", "SDLC-E0096", "SDLC-E0079", "/sdlc:promote"} {
		if !strings.Contains(promote, want) {
			t.Errorf("AC-13 the `sdlc promote` section of docs/commands.md does not say %q", want)
		}
	}
	for heading, want := range map[string]string{"`sdlc status`": "maturity", "`sdlc trace`": "maturity"} {
		if !strings.Contains(us070Section(t, "commands.md", heading), want) {
			t.Errorf("AC-12 and AC-13 the %s section of docs/commands.md does not say %q", heading, want)
		}
	}
	mtDone(t, "poc")
	out := mustRun(t, "promote", "US-001", "mvp").stdout
	if strings.TrimSpace(out) == "" {
		t.Fatal("AC-13 promote printed nothing to quote")
	}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.Contains(promote, strings.Join(strings.Fields(line), " ")) {
			t.Errorf("AC-13 the `sdlc promote` section does not quote the line promote prints: %q", line)
		}
	}
}
