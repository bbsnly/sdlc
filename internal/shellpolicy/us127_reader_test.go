package shellpolicy

// US-127 AC-5, PLAN step 22 and trunk's person check: the readers step 22
// added, held one behaviour at a time (the person's unfreeze for the rows
// coverage lacks). Each is judged and never run.
//
//   - The glob qualifier reader (security F-33, round 11) reads a body as zsh
//     5.9 reads it: code where zsh runs an `e` string or a `+` function, no
//     code where zsh stops on the list first, and code wherever its grammar
//     does not know a flag, so a gap refuses an honest line and never lets
//     code through.
//   - Step 22's verdict names the change it cannot read, by family, and the
//     first other command it leaves unread, with the route the plan gives.
//   - Trunk's person check reads every other name a line gives a program.

import (
	"strings"
	"testing"
)

func TestUS127AC5TheQualifierReaderReadsAGlobQualifierAsZshDoes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		code       bool
	}{
		// Each ran `print -n RAN` in zsh 5.9, in a directory holding one file
		// the earlier flags select.
		{"AC5_e_string", "e:print -n RAN:", true},
		{"AC5_e_braces", "e{print -n RAN}", true},
		{"AC5_e_brackets", "e[print -n RAN]", true},
		{"AC5_e_quoted_parentheses", "e'('print -n RAN')'", true},
		{"AC5_e_double_quoted", `"e:print -n \"RAN\":"`, true},
		{"AC5_plus_function", "+zz", true},
		{"AC5_plus_function_with_a_digit", "+z9", true},
		{"AC5_hash_q", "#qe:print -n RAN:", true},
		{"AC5_owner_by_number", "u501e:print -n RAN:", true},
		{"AC5_owner_by_name", "u:me:e:print -n RAN:", true},
		{"AC5_group_by_number", "g0e:print -n RAN:", true},
		{"AC5_prepend_word", "P:x:e:print -n RAN:", true},
		{"AC5_age_with_unit_and_sign", "mh-1e:print -n RAN:", true},
		{"AC5_size_with_unit_and_sign", "Lk-100e:print -n RAN:", true},
		{"AC5_links_with_sign", "l-2e:print -n RAN:", true},
		{"AC5_match_limit", "Y1e:print -n RAN:", true},
		{"AC5_range_one", "[1]e:print -n RAN:", true},
		{"AC5_range_from_the_end", "[-1]e:print -n RAN:", true},
		{"AC5_range_pair", "[1,2]e:print -n RAN:", true},
		{"AC5_range_pair_from_the_end", "[1,-1]e:print -n RAN:", true},
		{"AC5_sort_by_name", "one:print -n RAN:", true},
		{"AC5_sort_by_code", "oe:print -n RAN:", true},
		{"AC5_sort_by_function", "o+zz", true},
		{"AC5_character_device", "%ce:print -n RAN:", true},
		{"AC5_mode_spec_then_e", "f:u+r:e:print -n RAN:", true},
		{"AC5_expansion_as_the_flag", "`print -n e`:print -n RAN:", true},
		{"AC5_range_not_a_number", "[x]e:print -n RAN:", true},
		// Read fail-closed: a flag the grammar does not take in that form
		// ends the exact reading, and a closed `e` or a `+` name after it
		// counts. zsh ran none of these; each is refused all the same.
		{"AC5_e_angles", "e<print -n RAN>", true},
		{"AC5_unknown_age_unit", "mxe:print -n RAN:", true},
		{"AC5_age_sign_then_a_function", "m+zz", true},
		{"AC5_range_pair_open", "[1,]e:print -n RAN:", true},
		{"AC5_prepend_word_open_after_code", "e:print -n RAN:P", true},
		// zsh stopped on each, and ran nothing.
		{"AC5_rejected_at_a_flag", "ze:print -n RAN:", false},
		{"AC5_unknown_sort_specifier", "oxe:print -n RAN:", false},
		{"AC5_sort_with_nothing_after", "e:print -n RAN:o", false},
		{"AC5_e_never_closes", "e:print -n RAN", false},
		{"AC5_bar_at_its_own_level", "e:print -n RAN|x:", false},
		{"AC5_plus_alone", "+", false},
		{"AC5_owner_never_closes", "P:xe", false},
		{"AC5_owner_holds_the_e", "u:me:", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := qualifierCode(tc.body); got != tc.code {
				t.Errorf("AC-5 the qualifier body %q read as code %v, want %v", tc.body, got, tc.code)
			}
		})
	}
}

func TestUS127AC5StepTwentyTwoNamesTheChangeItCannotReadAndTheCommandItLeavesUnread(t *testing.T) {
	t.Parallel()
	const rule = "git-command-cannot-be-read"
	for _, tc := range []struct {
		name, command string
		reason        []string
		route         string
	}{
		{"AC5_key_made", "BASH_CMDS[$k]=/usr/bin/git; g init proto",
			[]string{"writes the table with a key written as", "reads only an entry with a plain key and `=`", "`g`"},
			"write the entry with a plain key and `=`"},
		{"AC5_key_appended", "BASH_CMDS[g]+=/usr/bin/git; g init proto",
			[]string{"writes the table with a key written as", "`g`"},
			"write the entry with a plain key and `=`"},
		{"AC5_name_only_mentioned", "echo BASH_CMDS; ls",
			[]string{"names `BASH_CMDS`", "a table of command names", "`echo`"},
			"if the name is only text, put it in a file and pass the file"},
		// A second expansion, or a made key, can change what any name runs,
		// so no exception but an assignment alone holds (PLAN 22, order-free
		// conditions), and the change's own run is the first other command.
		{"AC5_print_prompt", `print -P "$x"; g init proto`,
			[]string{"`print -P`", "`print`"}, "use `print` without `-P`"},
		{"AC5_zstyle_code", "zstyle -e ':x' s 'reply=(y)'; ls",
			[]string{"`zstyle -e`", "what `zstyle` runs"}, "store the value with `zstyle` without `-e`"},
		{"AC5_mapfile_callback_attached", `mapfile -C"$cb" x < f; ls`,
			[]string{"`mapfile -C`", "what `mapfile` runs"}, "read the lines in a `while read` loop"},
		{"AC5_emulate_string", `emulate sh -c "$x"; ls`,
			[]string{"`emulate -c`", "what `emulate` runs"}, "or run the commands without `emulate -c`"},
		{"AC5_ps4", "PS4='$(x)'; set -x; ls",
			[]string{"`PS4`", "what `set` runs"}, "write the expansion out"},
		{"AC5_e_flag", ": ${(e)x}; ls",
			[]string{"`(e)`", "what `:` runs"}, "write the expansion out"},
		{"AC5_percent_flag", ": ${(%)x}; ls",
			[]string{"`%`", "what `:` runs"}, "write the expansion out"},
		{"AC5_flag_list_never_closes", ": ${(L x; ls", []string{"what `:` runs"}, ""},
		{"AC5_flag_argument_never_closes", ": ${(l:5 x}; ls", []string{"what `:` runs"}, ""},
		{"AC5_flag_list_opens_and_ends", ": ${(x; ls", []string{"what `:` runs"}, ""},
		{"AC5_mapfile_into_the_table", "mapfile BASH_CMDS < f; g init proto", []string{"`BASH_CMDS`", "`g`"}, ""},
		{"AC5_table_whole", "BASH_CMDS=x; g init proto", []string{"`BASH_CMDS`", "`g`"}, ""},
		{"AC5_literal_key_not_plain", `declare -A BASH_CMDS=(["g"]=/usr/bin/git); g init proto`,
			[]string{"`BASH_CMDS`", "`g`"}, ""},
		{"AC5_zsh_pairs_key_not_plain", `typeset -A commands=('$g' /usr/bin/git); g init proto`,
			[]string{"`commands`", "`g`"}, ""},
		{"AC5_literal_value_escaped", `declare -A BASH_CMDS=([g]=/usr/bin/g\it); g init proto`,
			[]string{"`BASH_CMDS`", "`g`"}, ""},
		{"AC5_declare_after_double_dash", "declare -- BASH_CMDS[g]=/usr/bin/git; g init proto",
			[]string{"`BASH_CMDS`", "`g`"}, ""},
		{"AC5_code_default_unread", ": ${functions[g]:=$x}; g init proto", []string{"`functions`", "`g`"}, ""},
		{"AC5_code_default_made_key", ": ${functions[$k]:=x}; ls", []string{"`functions`", "what `:` runs"}, ""},
		{"AC5_default_renames_its_own_program", `ls "${BASH_CMDS[ls]:=x}"`, []string{"`ls`"}, ""},
		{"AC5_two_defaults_then_another_command", `: "${BASH_CMDS[a]:=x}${BASH_CMDS[b]:=y}"; ls`,
			[]string{"`BASH_CMDS`", "`ls`"}, ""},
		{"AC5_globsubst_by_options", `options[globsubst]=on; echo "*(e:print hi:)"; ls`, nil, ""},
		{"AC5_globsubst_by_setopt", `setopt globsubst; x="*(e:print hi:)"; echo $x`, nil, ""},
		{"AC5_globsubst_escaped_group", `setopt globsubst; echo \(e:x:\)`, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, ok := Inspect(tc.command, ready)
			if !ok || f.Rule != rule {
				t.Fatalf("AC-5 %q was answered %+v, want refused by %s: it changes what a name runs in a way the "+
					"hook does not read, beside another command", tc.command, f, rule)
			}
			for _, want := range tc.reason {
				if !strings.Contains(f.Reason, want) {
					t.Errorf("AC-5 the reason for %q does not say %q: %s", tc.command, want, f.Reason)
				}
			}
			if !strings.Contains(f.Route, tc.route) {
				t.Errorf("AC-5 the route for %q does not say %q: %s", tc.command, tc.route, f.Route)
			}
		})
	}
	// Honest lines stay allowed: prompt escapes written out, a callback
	// written out, flag lists that expand nothing twice, a plain zstyle, an
	// escaped dollar beside `${~…}` with no group to glob, and shopt with no
	// table change.
	for _, tc := range []struct{ name, command string }{
		{"AC5_prompt_written_out", "print -P '%F{red}hi%f'; ls"},
		{"AC5_callback_written_out", "mapfile -tC cb x < f; ls"},
		{"AC5_two_flag_lists", "echo ${(L)x} ${(U)y}; ls"},
		{"AC5_zstyle_plain", "zstyle ':x' s y; ls"},
		{"AC5_tilde_with_no_group", `echo \$x ${~y}; ls`},
		{"AC5_shopt_with_an_assignment_word", "shopt -s expand_aliases x=1\nls"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if f, ok := Inspect(tc.command, ready); ok {
				t.Errorf("AC-5 %q, which changes no name it cannot read, was refused by %s: %s", tc.command, f.Rule, f.Reason)
			}
		})
	}
}

func TestUS127AC5ThePersonCheckReadsEveryOtherNameALineGivesAProgram(t *testing.T) {
	t.Parallel()
	none := func(string) bool { return false }
	for _, tc := range []struct{ name, command string }{
		{"AC5_unalias_made", `unalias "$x"; s approve US-127`},
		{"AC5_unalias_every", "unalias -a; s approve US-127"},
		{"AC5_global_alias", "alias -g x='y'; s approve US-127"},
		{"AC5_alias_made_name", `alias "$n"=sdlc; s approve US-127`},
		{"AC5_function_keyword", "function s { :; }; s approve US-127"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if f, ok := HumanDecisions(tc.command, false, none); !ok || f.Rule != assignmentRule {
				t.Errorf("AC-5 %q was answered %+v, want refused by %s: the line gives `s` a meaning the rules "+
					"cannot read, and runs it as a person's command", tc.command, f, assignmentRule)
			}
		})
	}
	// A trap before a reviewer's review of its own says the review is the
	// reviewer's to record, and why this one is not read.
	t.Run("AC5_trap_before_a_review", func(t *testing.T) {
		t.Parallel()
		reviewer := State{CommitReady: true, Agent: "code-reviewer"}
		f, ok := Inspect("trap 'x' EXIT; sdlc review add code_review code-reviewer approve", reviewer)
		if !ok || !strings.Contains(f.Reason, "Your review is yours to record") || !strings.Contains(f.Reason, "sets a trap") {
			t.Errorf("AC-5 a trap before the agent's own review was answered %+v, want a refusal that says the review "+
				"is the agent's to record and that the line sets a trap", f)
		}
	})
	// A run renamed by an alias is read again as the program it runs, with
	// the assignments in front and a word the shell has yet to make.
	for _, tc := range []struct{ name, command string }{
		{"AC5_alias_renames_a_writer", "alias w=tee\nw .sdlc/state/x"},
		{"AC5_alias_renames_a_writer_with_an_assignment", "alias w=tee\nX=1 w .sdlc/state/x"},
		{"AC5_alias_renames_a_writer_with_a_made_word", "alias w=tee\nw \"$x\" .sdlc/state/x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if f, ok := Inspect(tc.command, ready); !ok || f.Rule != "loop-state-through-the-tool" {
				t.Errorf("AC-5 %q was answered %+v, want refused as `tee .sdlc/state/x` is", tc.command, f)
			}
		})
	}
}
