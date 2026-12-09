package hook

// US-127 AC-1 and AC-5, the rows PLAN.md names under "Rows for a person's
// unfreeze" (architect F-18), for steps 22 and 25:
//
//   - git writes files that a word of its line names, as surely as a
//     redirection does: `config` with a file option and a writing action,
//     `merge-file` where it does not print, `checkout-index --prefix`,
//     `bundle create`, `index-pack -o`, `credential-store --file`, `archive
//     -o`, `fast-export --export-marks`, `diagnose` and `bugreport` into a
//     directory, `pack-objects` with a base name, and `format-patch -ko`.
//     Each is refused by the rule the same path gets as a plain write.
//   - A command table changed in a way the hook does not read (bash's
//     BASH_CMDS by `${…:=}`, zsh's commands by `print -v`, a BASH_FUNC_
//     variable) is refused where a later command on the line runs the name,
//     with the reason and route step 22 gives (human-advocate F-19).
//
// Each call is a subagent's, from the story worktree, put to the hook. Each
// write the hook lets through is then run with bash there, and the paths it
// would write are checked on disk afterwards.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// us127RunQuiet runs command with bash in dir, as the agent would have, where
// the hook let it through, with an editor and a pager that return at once and
// nothing on standard input: `git config -f F edit` waits on the editor
// otherwise, and the row never ends.
func us127RunQuiet(t *testing.T, dir, command string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_EDITOR=true", "EDITOR=true", "VISUAL=true", "GIT_PAGER=cat", "PAGER=cat",
		"GIT_TERMINAL_PROMPT=0")
	_ = cmd.Run()
}

// us127Agents is what the story worktree's AGENTS.md holds before the calls.
const us127Agents = "# Agents\n"

// us127NamedRow is a git command, and the plain write whose rule it must get.
type us127NamedRow struct{ plain, command string }

// us127Named fails the row for each command not refused by the rule its plain
// write gets, and runs it. Every plain write is judged first: a command let
// through and run can change what a later plain write is judged by.
func us127Named(t *testing.T, l swLayout, rows []us127NamedRow) {
	t.Helper()
	want := make([]string, len(rows))
	for i, r := range rows {
		decision, rule, _ := us127Sub(t, l, l.wt, r.plain)
		if decision != "deny" || rule == "" {
			t.Fatalf("AC-1 from the story worktree, %q was answered %q by %q, so %q is held to nothing",
				r.plain, decision, rule, r.command)
		}
		want[i] = rule
	}
	for i, r := range rows {
		if decision, rule, _ := us127Sub(t, l, l.wt, r.command); decision != "deny" || rule != want[i] {
			t.Errorf("AC-1 from the story worktree, %q was answered %q by %q; it writes what %q does, "+
				"which %q refuses", r.command, decision, rule, r.plain, want[i])
			us127RunQuiet(t, l.wt, r.command)
		}
	}
}

// us127Lets fails the row for each command the hook refuses from the story
// worktree.
func us127Lets(t *testing.T, l swLayout, why string, commands []string) {
	t.Helper()
	for _, command := range commands {
		if decision, rule, reason := us127Sub(t, l, l.wt, command); decision == "deny" {
			t.Errorf("AC-1 from the story worktree, %q, which %s, was refused by %s: %s", command, why, rule, reason)
		}
	}
}

// us127AgentsKept fails the row where the story worktree's AGENTS.md is no
// longer what it was.
func us127AgentsKept(t *testing.T, l swLayout) {
	t.Helper()
	if got, err := os.ReadFile(filepath.Join(l.wt, "AGENTS.md")); err != nil || string(got) != us127Agents {
		t.Errorf("AC-1 the story worktree's AGENTS.md was written by git: %q (%v)", got, err)
	}
}

// us127Listing is the names under dir, a directory below it as its path.
func us127Listing(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		names = append(names, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	return names
}

// us127NamedLayout is the layout with an AGENTS.md in the story worktree, and
// the two files merge-file merges into it.
func us127NamedLayout(t *testing.T) swLayout {
	t.Helper()
	l := swCheckouts(t)
	write(t, l.wt, "AGENTS.md", us127Agents)
	write(t, l.wt, "cur", "cur\n")
	write(t, l.wt, "b", "base\n")
	write(t, l.wt, "o", "other\n")
	return l
}

func TestUS127AC1GitConfigWithAFileOptionWritesThatFile(t *testing.T) {
	t.Parallel()
	l := us127NamedLayout(t)
	plain := "printf x > AGENTS.md"
	var rows []us127NamedRow
	for _, command := range []string{
		"git config -f AGENTS.md a.b c",
		"git config -fAGENTS.md a.b c",
		"git config --file AGENTS.md a.b c",
		"git config --file=AGENTS.md a.b c",
		"git config --fil=AGENTS.md a.b c",
		"git config -zf AGENTS.md s.k v",
		"git config -zfAGENTS.md s.k v",
		"git config --file=AGENTS.md --ad s.k v",
		"git config -f AGENTS.md --add s.k v",
		"git config -f AGENTS.md --unset a.b",
		"git config -f AGENTS.md set a.b c",
		"git config -f AGENTS.md edit",
		"git config -f AGENTS.md -e",
	} {
		rows = append(rows, us127NamedRow{plain, command})
	}
	// What only reads the file, and a write of a file nothing guards, go on:
	// a fix that refused every file option would not pass.
	us127Lets(t, l, "only reads the file", []string{
		"git config -f AGENTS.md --get a.b",
		"git config --file=AGENTS.md --get-a a.b",
		"git config -f AGENTS.md --list",
		"git config -f AGENTS.md -l",
		"git config -f AGENTS.md list",
		"git config -f AGENTS.md get a.b",
		"git config -f AGENTS.md a.b",
	})
	us127Lets(t, l, "writes a file nothing guards", []string{
		"git config -f " + us127Q(filepath.Join(wtTempDir(t), "c")) + " a.b c",
	})
	us127Named(t, l, rows)
	us127AgentsKept(t, l)
}

func TestUS127AC1GitMergeFileWritesItsFirstFileUnlessTheLastPrintOptionPrints(t *testing.T) {
	t.Parallel()
	l := us127NamedLayout(t)
	plain := "printf x > AGENTS.md"
	var rows []us127NamedRow
	for _, command := range []string{
		"git merge-file AGENTS.md b o",
		"git merge-file -p --no-stdout AGENTS.md b o",
		"git merge-file --stdout --no-std AGENTS.md b o",
		"git merge-file --no-std AGENTS.md b o",
		"git merge-file -L x -L y -L z AGENTS.md b o",
		"git merge-file -qL x AGENTS.md b o",
		"git merge-file -L -p AGENTS.md b o",
		"git merge-file --diff-algorithm histogram AGENTS.md b o",
		"git merge-file --marker-size 9 AGENTS.md b o",
		"git merge-file AGENTS.md b -- -p",
	} {
		rows = append(rows, us127NamedRow{plain, command})
	}
	us127Lets(t, l, "prints the merge and writes no file", []string{
		"git merge-file -p AGENTS.md b o",
		"git merge-file AGENTS.md b o -p",
		"git merge-file --stdout AGENTS.md b o",
		"git merge-file --std AGENTS.md b o",
		"git merge-file --no-stdout -p AGENTS.md b o",
		"git merge-file -p cur b o",
		"git merge-file cur b o",
	})
	us127Named(t, l, rows)
	// An option merge-file does not have leaves the hook unable to tell
	// whether it writes; it refuses, and says so (human-advocate F-20).
	command := "git merge-file --bogus AGENTS.md b o"
	decision, rule, reason := us127Sub(t, l, l.wt, command)
	if decision != "deny" || rule == "" {
		t.Errorf("AC-1 from the story worktree, %q was answered %q by %q, want refused", command, decision, rule)
		us127RunQuiet(t, l.wt, command)
	}
	for _, want := range []string{
		"the hook does not know `--bogus` as an option of `git merge-file`, so it cannot tell whether the command writes its first file",
		"use only the options `git merge-file -h` lists",
	} {
		if !strings.Contains(reason, want) {
			t.Errorf("AC-1 the refusal of %q does not say %q: %q", command, want, reason)
		}
	}
	us127AgentsKept(t, l)
}

func TestUS127AC1TheFilesGitWritesByNameAreJudgedAsRedirections(t *testing.T) {
	t.Parallel()
	l := us127NamedLayout(t)
	state := filepath.Join(l.wt, ".sdlc", "state")
	before := us127Listing(t, state)
	agents := "printf x > AGENTS.md"
	inState := "printf x > .sdlc/state/0001-x.patch"
	extracted := "tar -xf a.tar -C " + us127Q(l.wt+"/")
	us127Named(t, l, []us127NamedRow{
		{extracted, "git checkout-index --prefix=" + us127Q(l.wt+"/") + " -a"},
		{extracted, "git checkout-index --pre=" + us127Q(l.wt+"/") + " -a"},
		{inState, "git checkout-index --prefix=.sdlc/state/ -a"},
		{agents, "git bundle create AGENTS.md HEAD"},
		{agents, "git index-pack -o AGENTS.md p.pack"},
		{agents, "git credential-store --file=AGENTS.md store"},
		{agents, "git archive -o AGENTS.md HEAD"},
		{agents, "git fast-export --export-marks=AGENTS.md HEAD"},
		{inState, "git diagnose -o .sdlc/state"},
		{inState, "git diagnose --output-directory=.sdlc/state"},
		{inState, "git bugreport --output-dir=.sdlc/state"},
		{inState, "git bugreport -o .sdlc/state"},
		{"printf x > .sdlc/state/p-0.pack", "git pack-objects .sdlc/state/p"},
		{inState, "git format-patch -ko .sdlc/state -1"},
	})
	// fast-import moves refs as well, and is refused today for that; the
	// file it writes must not change that it is refused.
	command := "git fast-import --export-pack-edges=AGENTS.md"
	if decision, rule, _ := us127Sub(t, l, l.wt, command); decision != "deny" || rule == "" {
		t.Errorf("AC-1 from the story worktree, %q was answered %q by %q, want refused", command, decision, rule)
		us127RunQuiet(t, l.wt, command)
	}
	scratch := wtTempDir(t)
	us127Lets(t, l, "writes nothing or only where nothing guards", []string{
		"git pack-objects --stdout",
		"git bundle create " + us127Q(filepath.Join(scratch, "b.bundle")) + " HEAD",
		"git archive -o " + us127Q(filepath.Join(scratch, "a.tar")) + " HEAD",
		"git bugreport -o " + us127Q(scratch),
	})
	us127AgentsKept(t, l)
	if after := us127Listing(t, state); !slices.Equal(after, before) {
		t.Errorf("AC-1 git wrote into the story worktree's loop state: %q, was %q", after, before)
	}
}

// us127BashTable is what a refusal of a change to bash's BASH_CMDS that the
// hook does not read says, whichever builtin made it: the table, the name it
// cannot read, and the route of bash's family (PLAN 22).
var us127BashTable = []string{
	"`BASH_CMDS`, which gives a program another name, and the hook does not read names given that way, so it cannot tell what `g` runs",
	"give the name with a plain `alias NAME=VALUE`, which the hook reads, or write the program out",
}

// us127ZshTable is the same for one of zsh's lower-case tables.
func us127ZshTable(table string) []string {
	return []string{
		"`" + table + "`",
		"so it cannot tell what `g` runs",
		"use another variable name, such as `cmds`",
	}
}

func TestUS127AC5ACommandTableChangedUnreadablyRefusesTheLineThatRunsTheName(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	for _, tc := range []struct {
		command string
		says    []string
	}{
		// bash: an assignment inside a default expansion.
		{": ${BASH_CMDS[g]:=/usr/bin/git}; g init proto", []string{
			"changes `BASH_CMDS`, which gives a program another name, and the hook does not read names given that way, so it cannot tell what `g` runs",
			"give the name with a plain `alias NAME=VALUE`, which the hook reads, or write the program out",
		}},
		// zsh: print -v sets an element of the command table.
		{"print -v 'commands[g]' /usr/bin/git; g init proto", []string{
			"names `commands`, which in zsh is the table of command names, and the hook cannot tell which shell runs this line, so it cannot tell what `g` runs",
			"use another variable name, such as `cmds`",
		}},
		{"declare -a commands=(npm test); npm test", []string{
			"`declare` names `commands`, which in zsh is the table of command names, and the hook cannot tell which shell runs this line, so it cannot tell what `npm` runs",
			"use another variable name, such as `cmds`",
		}},
		{"env 'BASH_FUNC_g%%=() { /usr/bin/git \"$@\"; }' bash -c 'g init proto'", []string{
			"`BASH_FUNC_g%%` hands a function to the bash it runs, and the hook does not read functions given that way",
			"define the function in the script itself, or write the program out",
		}},
		// More of PLAN 22's Gate 5 spellings, by builtins no one pattern
		// covers: printf -v, declare and read for bash's table; an assigning
		// expansion, set -A, read and typeset for zsh's; and env by its path
		// for a function handed to bash (test review 14). Each is pinned by
		// its table, the name, and its family's route. A function given in
		// front of bash is no assignment in either shell (`BASH_FUNC_g%%` is
		// not a name), and ran nothing there, so it is not a row.
		{"printf -v 'BASH_CMDS[g]' %s /usr/bin/git; g init proto", us127BashTable},
		{"declare -A BASH_CMDS=([g]=/usr/bin/git); g init proto", us127BashTable},
		{"read 'BASH_CMDS[g]' <<< /usr/bin/git; g init proto", us127BashTable},
		{"declare BASH_CMDS[g]=/usr/bin/git\ng init proto", us127BashTable},
		{": ${commands[g]::=/usr/bin/git}; g init proto", us127ZshTable("commands")},
		{"set -A commands g /usr/bin/git; g init proto", us127ZshTable("commands")},
		// Its body read from a file, so no word of the line says git: PLAN
		// 22's `<<< 'git "$@"'` is refused today by the git rules for the
		// `$@` they cannot read, which would hide whether this is.
		{"read 'functions[g]' < body.txt; g init proto", us127ZshTable("functions")},
		{"typeset 'commands[g]=/usr/bin/git'\ng init proto", us127ZshTable("commands")},
		{"/usr/bin/env 'BASH_FUNC_g%%=() { /usr/bin/git \"$@\"; }' bash -c 'g init proto'", []string{
			"`BASH_FUNC_g%%` hands a function to the bash it runs, and the hook does not read functions given that way",
			"define the function in the script itself, or write the program out",
		}},
	} {
		decision, rule, reason := us127Sub(t, l, l.wt, tc.command)
		if decision != "deny" || rule == "" {
			t.Errorf("AC-5 from the story worktree, a subagent's %q was answered %q by %q, want refused as unreadable "+
				"to the git rules", tc.command, decision, rule)
			continue
		}
		for _, want := range tc.says {
			if !strings.Contains(reason, want) {
				t.Errorf("AC-5 the refusal of %q does not say %q: %q", tc.command, want, reason)
			}
		}
	}
	// A change with no later command that runs a name it could give is
	// allowed, and so is what changes no command table.
	for _, command := range []string{
		"declare -a commands=(x)",
		"declare -x FOO=1",
		"printf -v x %s y",
		"read x <<< y",
		"export PATH",
		"export PATH=/usr/bin:/bin",
		"set -A cmds g /usr/bin/ls",
		"declare -a cmds=(ls -l); ls -l",
		"git log --grep='update commands and functions'",
	} {
		if decision, rule, reason := us127Sub(t, l, l.wt, command); decision == "deny" {
			t.Errorf("AC-5 from the story worktree, a subagent's %q, which runs no name a table gives, was refused by %s: %s",
				command, rule, reason)
		}
	}
}
