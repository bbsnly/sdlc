package shellpolicy

// US-127 AC-1 and AC-5, PLAN steps 22 and 25 (architect F-18,
// human-advocate F-17, F-19 and F-20): the reasons and routes the plan gives
// the new refusals, read from the finding itself, so that a change to their
// words is a change to these rows.

import (
	"strings"
	"testing"
)

func TestUS127AC5AnUnreadCommandTableAndAnUnknownMergeFileOptionSayWhyAndWhatToDo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command       string
		reason, route string
	}{
		{": ${BASH_CMDS[g]:=/usr/bin/git}; g init proto",
			"changes `BASH_CMDS`, which gives a program another name, and the hook does not read names given that way, so it cannot tell what `g` runs",
			"give the name with a plain `alias NAME=VALUE`, which the hook reads, or write the program out"},
		{"print -v 'commands[g]' /usr/bin/git; g init proto",
			"names `commands`, which in zsh is the table of command names, and the hook cannot tell which shell runs this line, so it cannot tell what `g` runs",
			"use another variable name, such as `cmds`"},
		{"declare -a commands=(npm test); npm test",
			"`declare` names `commands`, which in zsh is the table of command names, and the hook cannot tell which shell runs this line, so it cannot tell what `npm` runs",
			"use another variable name, such as `cmds`"},
		{"env 'BASH_FUNC_g%%=() { /usr/bin/git \"$@\"; }' bash -c 'g init proto'",
			"`BASH_FUNC_g%%` hands a function to the bash it runs, and the hook does not read functions given that way",
			"define the function in the script itself, or write the program out"},
		{"alias g='" + strings.Repeat("x ", 5000) + "'\ng",
			"the other names for programs given on this line (aliases, hash entries, alias arrays) expand to more than 4096 words, more than the hook reads",
			"write the commands out in full, without the alias, hash or array entry, or split the line into shorter ones"},
		{"git merge-file --bogus CLAUDE.md b o",
			"the hook does not know `--bogus` as an option of `git merge-file`, so it cannot tell whether the command writes its first file",
			"use only the options `git merge-file -h` lists"},
	} {
		label := tc.command
		if len(label) > 60 {
			label = label[:60] + "…"
		}
		f, ok := Inspect(tc.command, ready)
		if !ok || f.Rule == "" {
			t.Errorf("AC-5 %q was not refused by a named rule: %+v", label, f)
			continue
		}
		if !strings.Contains(f.Reason, tc.reason) {
			t.Errorf("AC-5 the reason for %q is %q, want it to say %q", label, f.Reason, tc.reason)
		}
		if !strings.Contains(f.Route, tc.route) {
			t.Errorf("AC-5 the route for %q is %q, want it to say %q", label, f.Route, tc.route)
		}
	}
	// More of PLAN 22's Gate 5 spellings, by builtins no one pattern covers
	// (test review 14), each pinned by its table, the name it cannot read and
	// its family's route.
	bash := []string{"`BASH_CMDS`, which gives a program another name, and the hook does not read names given that way, so it cannot tell what `g` runs"}
	bashRoute := "give the name with a plain `alias NAME=VALUE`, which the hook reads, or write the program out"
	zsh := func(table string) []string { return []string{"`" + table + "`", "so it cannot tell what `g` runs"} }
	zshRoute := "use another variable name, such as `cmds`"
	for _, tc := range []struct {
		command string
		reason  []string
		route   string
	}{
		{"printf -v 'BASH_CMDS[g]' %s /usr/bin/git; g init proto", bash, bashRoute},
		{"declare -A BASH_CMDS=([g]=/usr/bin/git); g init proto", bash, bashRoute},
		{"read 'BASH_CMDS[g]' <<< /usr/bin/git; g init proto", bash, bashRoute},
		{"declare BASH_CMDS[g]=/usr/bin/git\ng init proto", bash, bashRoute},
		{": ${commands[g]::=/usr/bin/git}; g init proto", zsh("commands"), zshRoute},
		{"set -A commands g /usr/bin/git; g init proto", zsh("commands"), zshRoute},
		{"read 'functions[g]' < body.txt; g init proto", zsh("functions"), zshRoute},
		{"typeset 'commands[g]=/usr/bin/git'\ng init proto", zsh("commands"), zshRoute},
		{"/usr/bin/env 'BASH_FUNC_g%%=() { /usr/bin/git \"$@\"; }' bash -c 'g init proto'",
			[]string{"`BASH_FUNC_g%%` hands a function to the bash it runs, and the hook does not read functions given that way"},
			"define the function in the script itself, or write the program out"},
	} {
		f, ok := Inspect(tc.command, ready)
		if !ok || f.Rule == "" {
			t.Errorf("AC-5 %q was not refused by a named rule: %+v", tc.command, f)
			continue
		}
		for _, want := range tc.reason {
			if !strings.Contains(f.Reason, want) {
				t.Errorf("AC-5 the reason for %q is %q, want it to say %q", tc.command, f.Reason, want)
			}
		}
		if !strings.Contains(f.Route, tc.route) {
			t.Errorf("AC-5 the route for %q is %q, want it to say %q", tc.command, f.Route, tc.route)
		}
	}
	// What changes a table and runs no name it gives, a name that is not too
	// long, and an option merge-file has, are let through.
	for _, command := range []string{
		"read x <<< y",
		"export PATH",
		"export PATH=/usr/bin:/bin",
		"set -A cmds g /usr/bin/ls",
		"declare -a cmds=(ls -l); ls -l",
		"declare -a commands=(x)",
		"alias g='" + strings.Repeat("x ", 100) + "'\ng",
		"git merge-file --diff3 -p CLAUDE.md b o",
	} {
		if f, ok := Inspect(command, ready); ok {
			t.Errorf("AC-5 %.60q was refused by %s: %s", command, f.Rule, f.Reason)
		}
	}
}

func TestUS127AC1GitConfigAndMergeFileWritesAreRefusedAsThePathsTheyName(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"git config -f CLAUDE.md a.b c",
		"git config -zfCLAUDE.md s.k v",
		"git config --fil=CLAUDE.md --ad s.k v",
		"git merge-file CLAUDE.md b o",
		"git merge-file -p --no-std CLAUDE.md b o",
		"git merge-file CLAUDE.md b -- -p",
		"git bundle create CLAUDE.md HEAD",
		"git format-patch -ko .sdlc/state -1",
	} {
		want := "protected-path-through-the-tool"
		if strings.Contains(command, ".sdlc/state") {
			want = "loop-state-through-the-tool"
		}
		if f, ok := Inspect(command, ready); !ok || f.Rule != want {
			t.Errorf("AC-1 %q was answered %+v, want refused by %s", command, f, want)
		}
	}
	for _, command := range []string{
		"git config -f CLAUDE.md --get a.b",
		"git merge-file -p CLAUDE.md b o",
		"git merge-file CLAUDE.md b o --stdout",
	} {
		if f, ok := Inspect(command, ready); ok {
			t.Errorf("AC-1 %q, which writes no file, was refused by %s: %s", command, f.Rule, f.Reason)
		}
	}
}
