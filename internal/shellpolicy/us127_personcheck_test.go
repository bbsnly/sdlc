package shellpolicy

// US-127 AC-5, PLAN step 22 (the classifier's reading of other names, which
// AC-5's "any spelling the classifier reads; ambiguous counts" stands on),
// from architect F-20 and security F-26 and the person's unfreeze for them.
//
//   - trunk's review and person check is order-free (red-team F-17): a
//     person's command written before the change that gives its name, in a
//     function, a loop or a trap, is read with the line's final changes. It
//     read only the runs after the first change, so `f() { s approve US-127;
//     }; BASH_CMDS[s]=/usr/local/bin/sdlc; f` reached the approve.
//   - an assigning expansion's default to a code table is that entry's
//     value, read where it stands as a plain assignment's is (security F-26):
//     `: ${functions[s]:=sdlc approve US-127}; s` passed the released hook,
//     and under zsh the same shape with /bin/echo ran the body.
//
// Judged by Inspect only; nothing here runs.

import "testing"

func TestUS127AC5APersonsCommandBeforeTheChangeThatNamesItIsStillRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, command string }{
		{"AC5_function", "f() { s approve US-127; }; BASH_CMDS[s]=/usr/local/bin/sdlc; f"},
		{"AC5_function_unfreeze", "f() { s unfreeze US-127; }; BASH_CMDS[s]=/usr/local/bin/sdlc; f"},
		{"AC5_function_zsh", "f() { s approve US-127; }; print -v 'commands[s]' /usr/local/bin/sdlc; f"},
		{"AC5_for_loop", "for i in 1 2; do s approve US-127; BASH_CMDS[s]=/usr/local/bin/sdlc; done"},
		{"AC5_while_loop", "while :; do s approve US-127; BASH_CMDS[s]=/usr/local/bin/sdlc; done"},
		{"AC5_for_loop_zsh", "for i in 1 2; do s approve US-127; commands[s]=/usr/local/bin/sdlc; done"},
		{"AC5_trap", "trap 's approve US-127' EXIT; BASH_CMDS[s]=/usr/local/bin/sdlc"},
		{"AC5_trap_zsh", "trap 's approve US-127' EXIT; commands[s]=/usr/local/bin/sdlc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, ok := Inspect(tc.command, ready)
			if !ok || f.Rule != assignmentRule {
				t.Errorf("AC-5 %q was answered %+v, want refused by %s: the person's command is written before "+
					"the change that makes `s` sdlc, and runs after it", tc.command, f, assignmentRule)
			}
		})
	}
	// sdlc written out keeps the answer it has where it stands, whatever the
	// line changes after it, and a command no person's is let through.
	for _, tc := range []struct{ name, command, rule string }{
		{"AC5_written_out", "sdlc approve US-127", "approval-is-a-human-decision"},
		{"AC5_written_out_before_a_change", "sdlc approve US-127; BASH_CMDS[s]=/usr/local/bin/sdlc", "approval-is-a-human-decision"},
		{"AC5_written_out_in_a_function", "f() { sdlc approve US-127; }; BASH_CMDS[s]=/usr/local/bin/sdlc; f", "approval-is-a-human-decision"},
		{"AC5_not_a_persons_command", "f() { s status; }; BASH_CMDS[s]=/usr/local/bin/sdlc; f", ""},
		{"AC5_not_a_persons_command_for_loop", "for i in 1 2; do s status; BASH_CMDS[s]=/usr/local/bin/sdlc; done", ""},
		{"AC5_not_a_persons_command_for_loop_zsh", "for i in 1 2; do s status; commands[s]=/usr/local/bin/sdlc; done", ""},
		{"AC5_not_a_persons_command_trap", "trap 's status' EXIT; BASH_CMDS[s]=/usr/local/bin/sdlc", ""},
		{"AC5_not_a_persons_command_trap_zsh", "trap 's status' EXIT; commands[s]=/usr/local/bin/sdlc", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, ok := Inspect(tc.command, ready)
			switch {
			case tc.rule == "" && ok:
				t.Errorf("AC-5 %q, which runs no person's command, was refused by %s: %s", tc.command, f.Rule, f.Reason)
			case tc.rule != "" && (!ok || f.Rule != tc.rule):
				t.Errorf("AC-5 %q was answered %+v, want refused by %s as it is today", tc.command, f, tc.rule)
			}
		})
	}
}

func TestUS127AC5AnAssigningExpansionsDefaultToACodeTableIsReadAsThatEntrysValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, plain, command string }{
		{"AC5_zsh_functions", "functions[s]='sdlc approve US-127'; s",
			": ${functions[s]:=sdlc approve US-127}; s"},
		{"AC5_zsh_functions_quoted", "functions[s]='sdlc approve US-127'; s",
			`: "${functions[s]:=sdlc approve US-127}"; s`},
		{"AC5_zsh_functions_double_colon", "functions[s]='sdlc approve US-127'; s",
			": ${functions[s]::=sdlc approve US-127}; s"},
		{"AC5_zsh_aliases", "aliases[s]='sdlc approve US-127'\ns",
			": ${aliases[s]:=sdlc approve US-127}\ns"},
		{"AC5_bash_aliases", "shopt -s expand_aliases; BASH_ALIASES[s]='sdlc approve US-127'\ns",
			"shopt -s expand_aliases; : ${BASH_ALIASES[s]:=sdlc approve US-127}\ns"},
		// Refused today, as a change to the name; a guard that reading the
		// default keeps it refused.
		{"AC5_bash_cmds_path", "BASH_CMDS[s]=/usr/local/bin/sdlc; s approve US-127",
			": ${BASH_CMDS[s]:=/usr/local/bin/sdlc}; s approve US-127"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want, ok := Inspect(tc.plain, ready)
			if !ok || want.Rule == "" {
				t.Fatalf("AC-5 the plain assignment %q was let through, so %q is held to nothing", tc.plain, tc.command)
			}
			// Read as the entry's value, the default gets the plain
			// assignment's rule; read as a change to every name, the later
			// run gets the assignment rule. Security F-26 accepts either.
			if f, ok := Inspect(tc.command, ready); !ok || f.Rule != want.Rule && f.Rule != assignmentRule {
				t.Errorf("AC-5 %q was answered %+v; its default is the entry's value, as in %q, which is refused by %s",
					tc.command, f, tc.plain, want.Rule)
			}
		})
	}
	// A default that is no person's command, and a default not given to a
	// code table, are let through.
	for _, command := range []string{
		": ${functions[s]:=echo hi}; s",
		`echo "${BASH_CMDS[s]:=/usr/local/bin/sdlc}" >/dev/null`,
		": ${x:=sdlc approve US-127}; echo \"$x\"",
	} {
		if f, ok := Inspect(command, ready); ok {
			t.Errorf("AC-5 %q was refused by %s: %s", command, f.Rule, f.Reason)
		}
	}
}
