package shellpolicy

// US-127 AC-5, PLAN step 22, trunk's person check (architect F-21, from
// security F-29, F-33 and F-34, and the person's unfreeze for it).
//
// A code table's value the hook cannot read can be a person's command: a
// `printf -v` format, `read` from a file, a made key, or a zsh glob
// qualifier's `e:…:` code. In zsh each ran the body, and the released hook
// let each through, so a model reached a person's command. A later run of
// the name, or every run where the name is any, is refused.
//
// Judged by HumanDecisions in a session that is not PowerShell, as the plan
// offers the row; nothing here runs.

import (
	"strings"
	"testing"
)

func TestUS127AC5ACodeTableValueTheHookCannotReadRefusesTheRunsItCouldReach(t *testing.T) {
	t.Parallel()
	none := func(string) bool { return false }
	const (
		cannotTell = "so the hook cannot tell whether"
		person     = "is a person's command"
		writeOut   = "write the function or alias out in full"
		writtenOut = "give the entry a written-out value"
		// HumanDecisions' qualifier reason (PLAN step 22, "The qualifier's
		// reason and route") quotes the qualifier between these two.
		qualifier  = "a glob qualifier's `e:…:`"
		runsCode   = "runs code the hook does not read"
		ownCommand = "write the code out as its own command"
		unread     = "a value the hook cannot read"
	)
	for _, tc := range []struct {
		name, command string
		reason, route []string
	}{
		{"AC5_printf_format", "printf -v 'functions[s]' '%s approve US-127' sdlc; s",
			[]string{"`printf -v` gives `functions[s]` a value the hook cannot read", "`s` runs it", cannotTell, person},
			[]string{writeOut, writtenOut}},
		{"AC5_read_from_a_file", "read -r 'functions[s]' < f.txt; s",
			[]string{"`read", "gives `functions[s]` a value the hook cannot read", "`s` runs it", cannotTell, person},
			[]string{writeOut, writtenOut}},
		// Any writer and any code table: an alias takes effect on a later
		// line, so `s` follows a newline.
		{"AC5_print_into_aliases", "print -v 'aliases[s]' 'sdlc approve US-127'\ns",
			[]string{"`aliases[s]`", unread, "`s` runs it", cannotTell, person},
			[]string{writeOut, writtenOut}},
		{"AC5_read_into_bash_aliases", "shopt -s expand_aliases; read -r 'BASH_ALIASES[s]' < f.txt\ns",
			[]string{"`BASH_ALIASES[s]`", unread, "`s` runs it", cannotTell, person},
			[]string{writeOut, writtenOut}},
		{"AC5_made_key", `k=s; printf -v "functions[$k]" '%s approve US-127' sdlc; s`,
			[]string{"`printf -v`", "`functions[$k]`", "whatever its name", "cannot read", cannotTell, person},
			[]string{writeOut, writtenOut}},
		{"AC5_glob_qualifier_functions", `: *(e:'functions[s]="sdlc approve US-127"':); s`,
			[]string{qualifier, runsCode, "any body", cannotTell, person},
			[]string{ownCommand, "`find`"}},
		{"AC5_glob_qualifier_commands", ": *(e:'commands[g]=/usr/bin/git':); g init proto",
			[]string{qualifier, runsCode, "any body", cannotTell, person},
			[]string{ownCommand, "`find`"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, ok := HumanDecisions(tc.command, false, none)
			if !ok || f.Rule != assignmentRule {
				t.Fatalf("AC-5 %q was answered %+v, want refused by %s: the hook cannot read the value the line "+
					"gives a code table, and a run it could reach may be a person's command", tc.command, f, assignmentRule)
			}
			for _, want := range tc.reason {
				if !strings.Contains(f.Reason, want) {
					t.Errorf("AC-5 the reason for %q does not say %q: %s", tc.command, want, f.Reason)
				}
			}
			for _, want := range tc.route {
				if !strings.Contains(f.Route, want) {
					t.Errorf("AC-5 the route for %q does not say %q: %s", tc.command, want, f.Route)
				}
			}
		})
	}
	// Honest lines stay allowed: a written-out entry, a plain run, a
	// `printf -v` or `read` to a plain variable, a qualifier that runs no
	// code, and a run of another name than the one with the unread value.
	for _, tc := range []struct{ name, command string }{
		{"AC5_written_out_entry", "functions[s]='echo hi'; s"},
		{"AC5_plain_run", "s status"},
		{"AC5_printf_to_a_variable", "printf -v x %s y; s"},
		{"AC5_read_to_a_variable", "read -r x < f.txt; s"},
		{"AC5_qualifier_without_code", "ls *(.N); s"},
		{"AC5_another_name", "printf -v 'functions[s]' '%s status' sdlc; t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if f, ok := HumanDecisions(tc.command, false, none); ok {
				t.Errorf("AC-5 %q, which runs no value the hook cannot read, was refused by %s: %s", tc.command, f.Rule, f.Reason)
			}
		})
	}
	// The corpus's glob qualifier lines beside the configured call keep the
	// configured-run answer Inspect gives them today (us134_gate7_test.go).
	t.Run("AC5_corpus_qualifier_lines", func(t *testing.T) {
		t.Parallel()
		for _, command := range us134Rows([]string{
			"echo *(e:'GOFLAGS=-v':); @RUN@",
			"echo *(+setflags); @RUN@",
			"echo *(P:-v:); @RUN@",
			"@SDLC@(e:'true':) @ARGS@",
		}) {
			refusedAsAChangedEnvironment(t, command, false)
		}
	})
}
