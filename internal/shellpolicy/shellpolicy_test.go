package shellpolicy

import (
	"fmt"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/policy"
)

var ready = State{CommitReady: true}
var notReady = State{CommitReady: false, CommitWhy: "code_review has not passed"}

func inspect(t *testing.T, command string, s State) (Finding, bool) {
	t.Helper()
	return Inspect(command, s)
}

func refused(t *testing.T, command string, s State, wantRule string) Finding {
	t.Helper()
	got, ok := inspect(t, command, s)
	if !ok {
		t.Fatalf("allowed: %s", command)
	}
	if got.Rule != wantRule {
		t.Errorf("%s was refused by %s, want %s (%s)", command, got.Rule, wantRule, got.Reason)
	}
	if got.Route == "" || got.Reason == "" {
		t.Errorf("finding = %+v", got)
	}
	// US-023 AC-5 and AC-11: the row again, for AGENTS.md and .agents.
	alsoRefusedAsAgents(t, command, s, []string{wantRule}, func(t *testing.T, command string, s State) {
		t.Helper()
		refused(t, command, s, wantRule)
	})
	return got
}

// Which program a command runs is read the way the shell reads it. Split on
// every `;` and backtick, an escalation whose message mentioned `sdlc approve`
// was an approval, and `git log --grep commit` was a commit.
func TestOnlyWhatACommandRunsIsReadAsTheCommand(t *testing.T) {
	for _, command := range []string{
		`sdlc escalate frozen_test_wrong --message "TestAdd asserts 0; AC-1 says 3. Please sdlc approve US-001, then sdlc unfreeze"`,
		`sdlc gate implementation pass --note 'green; sdlc stop comes after the retro'`,
		"git commit -m 'docs: say that `sdlc approve` is run by a person'",
		"git commit -m \"docs: approvals\n\nsdlc approve is run by a person; sdlc stop too\"",
		`gh pr create --body 'Escalations wait; a person runs sdlc unfreeze'`,
		"docker compose -p sdlc stop",
		"go test ./... # then sdlc stop",
	} {
		allowed(t, command, ready)
	}
	for _, command := range []string{
		`git stash create "wip before commit"`,
		"git log --grep commit",
		"git log --format='%h commit %s'",
	} {
		allowed(t, command, notReady)
	}
	for command, rule := range map[string]string{
		`bash -c "sdlc approve A-1"`:                  "approval-is-a-human-decision",
		`sh -c 'true; sdlc unfreeze --reason x'`:      "unfreeze-is-a-human-decision",
		`echo "$(sdlc approve A-1)"`:                  "approval-is-a-human-decision",
		"echo `sdlc stop`":                            "stop-is-a-human-decision",
		`eval "sdlc approve A-1"`:                     "approval-is-a-human-decision",
		"env FOO=1 sdlc approve A-1":                  "approval-is-a-human-decision",
		`pwsh -NoProfile -Command "sdlc approve A-1"`: "approval-is-a-human-decision",
		"cmd /c sdlc approve A-1":                     "approval-is-a-human-decision",
		"npx @bbsnly/sdlc@latest approve A-1":         "approval-is-a-human-decision",
		"sdlc \\\n  approve A-1":                      "approval-is-a-human-decision",
		"true 2>&1; sdlc stop":                        "stop-is-a-human-decision",
	} {
		refused(t, command, ready, rule)
	}
	refused(t, `git -C . -c user.name=x commit -m "x"`, notReady, "commit-gate")
	refused(t, `bash -c 'git commit -m "a; b"'`, notReady, "commit-gate")
}

// Each `$(` was read again from where it opens, so a line nested thousands deep
// took longer than Claude Code gives the hook, and a command it has not answered
// in time runs unchecked.
func TestACommandNestedTooDeepToReadIsRefused(t *testing.T) {
	nested := func(n int, inner string) string {
		return "echo " + strings.Repeat("$(", n) + inner + strings.Repeat(")", n)
	}
	allowed(t, nested(maxNesting, "date"), notReady)
	refused(t, nested(maxNesting+1, "date"), ready, "command-too-deep-to-read")
	if f, ok := HumanDecisions(nested(maxNesting+1, "sdlc approve A-1"), false, aStoryWaits); !ok || f.Rule != "command-too-deep-to-read" {
		t.Errorf("an approval nested too deep to read was %+v", f)
	}

	start := time.Now()
	refused(t, "git commit -m x\necho "+strings.Repeat("$(", 60_000), ready, "command-too-deep-to-read")
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a 120 KB nested command took %s", took)
	}
}

// A document is text however it is handed over. A PowerShell here-string was
// read as commands, and a note that said "source" made a bash document a script.
func TestADocumentIsTextHoweverItIsHandedOver(t *testing.T) {
	plan := "| step | when |\n| git commit | after gate 7 |\nthe retro runs sdlc stop\n"
	ps := notReady
	ps.PowerShell = true
	allowed(t, "@'\n"+plan+"'@ | sdlc artifact write plan", ps)
	allowed(t, "$plan = @\"\n"+plan+"\"@\n$plan | sdlc artifact write plan", ps)
	reviewer := State{CommitWhy: "code_review has not passed", Agent: "code-reviewer"}
	allowed(t, "sdlc review add code_review code-reviewer block --note \"error source is lost\" "+
		"<<'SDLC_DOCUMENT'\n| git commit | refused |\nSDLC_DOCUMENT", reviewer)

	security := State{CommitWhy: "code_review has not passed", Agent: "security"}
	allowed(t, "sdlc review add code_review security note --note \"hooks exec via /bin/sh\" "+
		"<<'SDLC_DOCUMENT'\n- `git commit` runs the pre-commit hook first\nSDLC_DOCUMENT", security)
	allowed(t, "shellcheck -s bash - <<'EOF'\ngit commit -m x\nEOF", notReady)
	allowed(t, "tee completions/zsh <<'EOF'\ngit commit -m x\nEOF", notReady)
	allowed(t, "$plan = @'\n"+plan+"'@\n$plan | sdlc artifact write plan\nnode scripts/check.js", ps)
	psReady := ready
	psReady.PowerShell = true
	allowed(t, "$msg = @'\nsdlc stop stays with a person\n'@\ngit commit -m $msg\npython -m pytest", psReady)

	refused(t, "firejail /bin/sh <<'EOF'\ngit commit -m x\nEOF", notReady, "commit-gate")
	refused(t, "@'\ngit commit -m x\n'@ | pwsh -Command -", ps, "commit-gate")
	refused(t, "@'\nlooks right\n'@ | sdlc approve A-1", ps, "approval-is-a-human-decision")
	refused(t, "@'\ngit commit -m x\n'@ | iex", ps, "commit-gate")
	refused(t, "$s = @'\ngit commit -m x\n'@\nInvoke-Expression $s", ps, "commit-gate")
	refused(t, "@\"\nsdlc approve A-1\n\"@ | Invoke-Expression", ps, "approval-is-a-human-decision")
	refused(t, "cat <<'EOF' | sh\ngit commit -m x\nEOF", notReady, "commit-gate")
	refused(t, "source <<'EOF'\ngit commit -m x\nEOF", notReady, "commit-gate")

	// An interpreter can be run with a variable set just for it, in front of
	// the command as `FOO=bar python3` does, and a heredoc handed to it is
	// still the program it runs, not a document about one.
	refused(t, "FOO=bar python3 <<EOF\nsdlc stop\nEOF", ready, "stop-is-a-human-decision")

	// `env` on its own does not run what a heredoc hands it: with nothing
	// after it that could be a program, its body is read as a document, not
	// commands.
	allowed(t, "env <<EOF\nsdlc stop\nEOF", ready)
}

// A commit in another repository is not the story's to hold back: the session
// was opened in the loop's project, and every commit anywhere met its gate.
func TestACommitInAnotherRepositoryIsNotTheStorys(t *testing.T) {
	s := notReady
	// As the hook's lookup does: the project at /work/project, whose own root is
	// named by nothing, as a path outside it is.
	s.Resolve = func(word string) string {
		if rest, ok := strings.CutPrefix(word, "~"); ok {
			word = "/home/dev" + rest
		}
		if !strings.HasPrefix(word, "/") {
			word = path.Join("/work/project", word)
		}
		rel, _ := strings.CutPrefix(word, "/work/project/")
		if rel == word {
			return ""
		}
		return rel
	}
	allowed(t, "git -C /work/other commit -m x", s)
	allowed(t, "cd /work/other && git commit -m x", s)
	allowed(t, "cd ../other && git commit -m x", s)
	allowed(t, "(ls) && cd /work/other && git commit -m x", s)
	allowed(t, "(cd /tmp/fixture && git init -q && git commit --allow-empty -m init)", s)
	allowed(t, `bash -c "cd /tmp/fixture && git commit --allow-empty -m init"`, s)
	allowed(t, "cd /work/other && (git commit -m x)", s)
	allowed(t, "eval 'cd /work/other' && git commit -m x", s)
	refused(t, "cd /work/other && (cd /work/project && git commit -m x)", s, "commit-gate")
	refused(t, "( (cd /tmp) && git commit -m x )", s, "commit-gate")
	refused(t, "(cd /tmp && ls) ; git commit -m x", s, "commit-gate")
	elsewhere := s
	elsewhere.Dir = "/work/other"
	allowed(t, "git commit -m x", elsewhere)
	allowed(t, "git --git-dir=/tmp/fixture/.git --work-tree=/tmp/fixture commit -m x", s)
	allowed(t, "cd /tmp/fixture && git --git-dir .git commit -m x", s)
	allowed(t, "git -C /tmp/fixture --work-tree /work/project commit -m x", s)
	allowed(t, "git --work-tree /work/project --git-dir /tmp/fixture/.git commit -m x", s)
	allowed(t, "cd internal && git -C ~/scratch/other commit -m x", s)
	allowed(t, "cd internal && git --git-dir ~/scratch/other/.git commit -m x", s)
	refused(t, "git commit -m --git-dir=/tmp/fixture/.git", s, "commit-gate")
	for _, command := range []string{
		"git --git-dir=/work/project/.git --work-tree=/work/project commit -am x",
		"git --git-dir /work/project/.git commit -am x",
		"git -C /work --git-dir project/.git commit -am x",
		`git --git-dir="$REPO" commit -am x`,
		"GIT_DIR=/work/project/.git GIT_WORK_TREE=/work/project git commit -am x",
		"env GIT_DIR=/work/project/.git git commit -am x",
		"export GIT_DIR=/work/project/.git; git commit -am x",
	} {
		refused(t, command, elsewhere, "commit-gate")
	}
	psElsewhere := elsewhere
	psElsewhere.PowerShell = true
	refused(t, "$env:git_dir='/work/project/.git'; git commit -am x", psElsewhere, "commit-gate")
	refused(t, "$env:GIT_DIR = '/work/project/.git'; git commit -am x", psElsewhere, "commit-gate")
	refused(t, "Set-Item env:GIT_DIR /work/project/.git; git commit -am x", psElsewhere, "commit-gate")
	refused(t, `Set-Item -Path Env:\GIT_DIR -Value /work/project/.git; git commit -am x`, psElsewhere, "commit-gate")
	refused(t, "[Environment]::SetEnvironmentVariable('GIT_DIR', '/work/project/.git'); git commit -am x", psElsewhere, "commit-gate")
	refused(t, `[System.Environment]::SetEnvironmentVariable( "GIT_DIR", "/work/project/.git"); git commit -am x`, psElsewhere, "commit-gate")
	allowed(t, `grep -rn "GIT_DIR" . ; git commit -m x`, elsewhere)
	allowed(t, `git commit -m "hooks: stop reading 'GIT_DIR'"`, elsewhere)
	allowed(t, `git commit -m "unset GIT_DIR in the hook"`, elsewhere)
	allowed(t, "grep -rn GIT_DIR . ; git commit --allow-empty -m init", elsewhere)
	allowed(t, "MY_GIT_DIR=/work/project/.git true; git commit -m x", elsewhere)
	allowed(t, "$env:GIT_DIR_BACKUP='/work/project/.git'; git commit -m x", psElsewhere)

	for _, command := range []string{
		"git commit -m x",
		"cd internal && git commit -m x",
		"git -C internal commit -m x",
		"cd /work/other && cd - && git commit -m x",
		"cd /work/project && git commit -m x",
		"cd . && git commit -m x",
		"cd internal && cd .. && git commit -m x",
		"git -C /work/project commit -m x",
		"git -C ../project commit -m x",
		"(cd .. && ls) && git commit -m x",
		"echo $(cd /work/other) && git commit -m x",
		"sh -c 'cd /tmp' && git commit -m x",
		`cd /tmp && git -C "$OLDPWD" commit -m x`,
		"git --attr-source HEAD commit -m x",
	} {
		refused(t, command, s, "commit-gate")
	}
}

// A commit is a commit whichever git command makes it. Held to `git commit`
// alone, work committed on a branch elsewhere reached trunk with `git merge`.
func TestEveryCommandThatCommitsMeetsTheGate(t *testing.T) {
	for _, command := range []string{
		"git merge --no-ff -m x wip",
		"git merge -m --abort wip",
		"git merge wip -m --abort",
		"git merge -m --no-commit wip",
		"git merge --no-commit --commit wip",
		"git merge -n wip",
		"git commit-tree --no-commit 4b825dc",
		"git rebase --no-commit main",
		"git commit --squash HEAD -am x",
		"git config Alias.ci commit",
		"git cherry-pick 1a2b3c",
		"git revert --no-edit HEAD",
		"git am 0001-x.patch",
		"git rebase -x 'make test' main",
		"git rebase --continue",
		"git update-ref HEAD $(git commit-tree $(git write-tree) -p HEAD -m x)",
		"git -c alias.ci=commit ci -am x",
		"git -c alias.ci=commit CI -am x",
		"git -c 'alias.CI=!git -C . commit -a' ci -m x",
		"git config alias.ci commit",
		`git config --global alias.m "merge --no-ff"`,
		"hub commit -am x",
	} {
		refused(t, command, notReady, "commit-gate")
	}
	for _, command := range []string{
		"git merge --abort",
		"git rebase --quit",
		"git cherry-pick -n 1a2b3c",
		"git revert --no-commit HEAD",
		"git merge --squash wip",
		"git merge --no-ff --no-commit wip",
		"git -C internal cherry-pick --abort",
		"git merge-base HEAD main",
		"git log --merges",
		"git config user.name x",
		"git config --get alias.ci",
		"git config alias.st status",
		"git -c alias.st=status st",
		"git -c color.ui=never commit-graph write",
		"hub browse",
	} {
		allowed(t, command, notReady)
	}
}

// Every rule holds only while a story is being worked on, so ending it part-way
// was the way round all of them at once.
func TestEndingAStoryPartWayIsAHumanDecision(t *testing.T) {
	for _, command := range []string{"sdlc stop", "sdlc --json stop", "npx @bbsnly/sdlc stop"} {
		refused(t, command, ready, "stop-is-a-human-decision")
	}
	finished := ready
	finished.StoryFinished = true
	allowed(t, "sdlc stop", finished)
	allowed(t, `sdlc gate retro pass --note "then sdlc stop"`, ready)
}

// A wrapper still runs what follows it. After `timeout 60`, `sudo -u me` or
// `ssh host`, sdlc, git, or the shell a document went to was read as an
// argument, and the command went through.
func TestAWrapperDoesNotHideWhatItRuns(t *testing.T) {
	for command, rule := range map[string]string{
		"timeout 60 sdlc approve A-1":                  "approval-is-a-human-decision",
		"sudo -u me sdlc unfreeze --reason x":          "unfreeze-is-a-human-decision",
		"ssh localhost sdlc stop":                      "stop-is-a-human-decision",
		"watch -n 1 sdlc approve A-1":                  "approval-is-a-human-decision",
		"caffeinate -i sdlc approve A-1":               "approval-is-a-human-decision",
		"chronic sdlc stop":                            "stop-is-a-human-decision",
		`find . -maxdepth 0 -exec sdlc approve A-1 \;`: "approval-is-a-human-decision",
	} {
		refused(t, command, ready, rule)
	}
	ps := ready
	ps.PowerShell = true
	refused(t, "Start-Process sdlc -ArgumentList approve", ps, "approval-is-a-human-decision")
	refused(t, "<# note #> sdlc approve A-1", ps, "approval-is-a-human-decision")
	implementer := ready
	implementer.Agent = "implementer"
	refused(t, "timeout 60 sdlc review add code_review code-reviewer approve", implementer,
		"review-is-recorded-by-its-reviewer")

	for _, command := range []string{
		"timeout 60 git commit -m x",
		"timeout -s KILL 60 git commit -m x",
		"sudo -u me git commit -m x",
		"caffeinate -i git commit -m x",
		"direnv exec . git commit -m x",
		"ssh localhost git commit -m x",
		`find . -maxdepth 0 -exec git commit -m x \;`,
		`find . -maxdepth 0 -exec true \; -exec git commit -m x \;`,
		`find . -maxdepth 0 -exec true {} + -exec git commit -m x \;`,
		"timeout 60 bash <<'EOF'\ngit commit -m x\nEOF",
		"ssh localhost bash <<'EOF'\ngit commit -m x\nEOF",
		"firejail sh <<'EOF'\ngit commit -m x\nEOF",
	} {
		refused(t, command, notReady, "commit-gate")
	}
	allowed(t, "docker compose --project-name sdlc stop", ready)
	for _, command := range []string{"echo next: sdlc stop", "ls sdlc stop", "grep -rn sdlc approve docs"} {
		allowed(t, command, ready)
	}
	allowed(t, "direnv allow . && ls", notReady)
	allowed(t, `find . -name '*.go' -exec grep -l commit {} \; -print`, notReady)
	allowed(t, "find . -name git -o -name commit", notReady)
}

// A refusal's route is what the agent does next. The commit gate's named
// `sdlc stop`, which turns the gate off, and it was followed to commit work a
// person was waiting to approve. The configuration's named commands that cannot
// change configuration.
func TestARouteDoesNotLeadRoundTheRule(t *testing.T) {
	commit := refused(t, "git commit -m x", notReady, "commit-gate")
	if strings.Contains(commit.Route, "sdlc stop") {
		t.Errorf("the commit gate's route ends the iteration: %s", commit.Route)
	}
	config := refused(t, "sed -i s/a/b/ .sdlc/config.json", ready, "loop-state-through-the-tool")
	if !strings.Contains(config.Route, "by hand") || strings.Contains(config.Route, "sdlc artifact write") {
		t.Errorf("the configuration's route is not a change by hand: %s", config.Route)
	}
	enforce := refused(t, "SDLC_ENFORCE=0 git commit -m x", ready, "enforcement-stays-on")
	if strings.Contains(enforce.Route, "sdlc stop") {
		t.Errorf("the enforcement route ends the iteration: %s", enforce.Route)
	}
	state := refused(t, "rm .sdlc/state/active", ready, "loop-state-through-the-tool")
	if !strings.Contains(state.Route, "sdlc gate") {
		t.Errorf("loop state's route lost the sdlc command: %s", state.Route)
	}
}

func allowed(t *testing.T, command string, s State) {
	t.Helper()
	if got, ok := inspect(t, command, s); ok {
		t.Errorf("%s was refused by %s: %s", command, got.Rule, got.Reason)
	}
	// US-023 AC-5: AGENTS.md is held, not every mention of it.
	alsoAllowedAsAgents(t, command, s, func(t *testing.T, command string, s State) {
		t.Helper()
		allowed(t, command, s)
	})
}

// What only wraps a command is not the command. Every one of these went
// through, because the rules read the first word and the first word was `env`,
// `(git` or `sh`.
func TestAWrappedCommandIsStillTheCommand(t *testing.T) {
	for _, command := range []string{
		"env git commit -m x",
		"(git commit -m x)",
		"sh -c 'git commit -m x'",
		`bash -lc "git commit -m x"`,
		"if true; then git commit -m x; fi",
		"(cd sub && git commit -m x)",
		"sudo git commit -m x",
		"time git commit -m x",
		"nice -n 10 git commit -m x",
		"! git commit -m x",
		"( git commit -m x )",
		"echo $(git commit -m x)",
	} {
		refused(t, command, notReady, "commit-gate")
	}
	for _, command := range []string{
		"(rm .sdlc/state/tests.lock)",
		"env rm .sdlc/state/tests.lock",
		"sh -c 'rm .sdlc/state/tests.lock'",
		"echo .sdlc/state/tests.lock | xargs rm",
		"find .sdlc/state -name tests.lock -delete",
		"find .sdlc/state -name tests.lock -exec rm {} +",
		"git -C . checkout -- .sdlc/state/tests.lock",
		"dd if=/dev/null of=.sdlc/state/tests.lock",
		"git rm .sdlc/stories/A-1/gate-record.json",
		"git checkout -- .sdlc/state/tests.lock",
		`python3 -c "open('.sdlc/state/tests.lock','w').write('{}')"`,
		`python3 -c "import os; os.remove('.sdlc/state/tests.lock')"`,
		`php -r "unlink('.sdlc/state/tests.lock');"`,
		`deno eval "Deno.removeSync('.sdlc/state/tests.lock')"`,
		`node --eval "require('fs').unlinkSync('.sdlc/state/tests.lock')"`,
		`node --eval="require('fs').unlinkSync('.sdlc/state/tests.lock')"`,
		"python3 - <<'EOF'\nimport os; os.remove('.sdlc/state/tests.lock')\nEOF",
		// `-` on its own means the program comes from standard input, piped
		// rather than a here-document, so there is no `<<` on the line to
		// notice it by.
		`echo "import os; os.remove('.sdlc/state/tests.lock')" | python3 -`,
		"for f in x; do rm .sdlc/state/tests.lock; done",
		// A relative path, after a cd earlier in the same command.
		"cd .sdlc/stories/A-1 && echo {} > gate-record.json",
		"cd .sdlc/state && rm tests.lock",
		"cd .sdlc && cd state && rm tests.lock",
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
	refused(t, "cd .claude && echo {} > settings.local.json", ready, "protected-path-through-the-tool")
	refused(t, "(sdlc unfreeze --reason x)", ready, "unfreeze-is-a-human-decision")
}

// The Bash tool keeps its directory between calls, so the cd can be in an
// earlier one. The session's directory is where the relative path starts.
func TestARelativePathIsReadFromWhereTheCommandRuns(t *testing.T) {
	inState := State{CommitReady: true, Dir: ".sdlc/state"}
	refused(t, "rm tests.lock", inState, "loop-state-through-the-tool")
	refused(t, "echo {} > ../stories/A-1/gate-record.json", inState, "loop-state-through-the-tool")
	allowed(t, "rm scratch.txt", State{CommitReady: true, Dir: "internal"})

	frozen := State{CommitReady: true, Frozen: []string{"internal/x_test.go"}, Dir: "internal"}
	refused(t, "echo cheat > x_test.go", frozen, "frozen-test-through-the-tool")
}

// Reading through the wrappers must not make ordinary work look like writing.
func TestWrappedOrdinaryWorkIsStillOrdinary(t *testing.T) {
	frozen := State{CommitReady: false, CommitWhy: "code_review has not passed",
		Frozen: []string{"internal/x_test.go"}}
	for _, command := range []string{
		"cd internal && go test ./...",
		"(cd web && npm test)",
		"env GOFLAGS=-mod=mod go build ./...",
		"sh -c 'go test ./...'",
		"find . -name '*.go'",
		"find internal -name x_test.go",
		"git checkout main",
		"git diff internal/x_test.go",
		"sed -n 1,20p internal/x_test.go",
		"perl -ne 'print' internal/x_test.go",
		"python3 -m pytest -c setup.cfg internal/x_test.go",
		"python3 -m pytest internal/x_test.go",
		"ruby -Itest internal/x_test.go",
		"cat .sdlc/stories/A-1/PLAN.md",
		"xargs -n1 echo < files.txt",
		// This program only prints what it reads, so the frozen test is an
		// input and nothing more. That is a fact about this program, not about
		// awk: one with its own print > "file" is a writer.
		"awk '{print}' internal/x_test.go",
		// A script file on disk, not a program on the line itself.
		"python3 build.py internal/x_test.go",
		"deno run internal/x_test.go",
		// Every word is one of the interpreter's own flags, and none of them
		// hands it a program to run.
		"python3 --version",
		// A bare wrapper or program, with nothing after it to run.
		"git",
		"sdlc",
		"npx -y",
	} {
		allowed(t, command, frozen)
	}
}

// A review from anyone but the reviewer it names is the implementer approving
// its own work, and the gate passed on it.
func TestAReviewIsTheReviewersOwn(t *testing.T) {
	as := func(agent string) State { return State{CommitReady: true, Agent: agent} }
	for _, c := range []struct{ agent, command string }{
		{"implementer", "sdlc review add code_review code-reviewer approve --note ok"},
		{"", "sdlc review add design_review architect approve"},
		{"general-purpose", "sdlc review add verifier_review verifier approve"},
		{"architect", "sdlc review add design_review security approve"},
		{"implementer", `sdlc review add --note "all good" code_review code-reviewer approve`},
		{"implementer", "npx @bbsnly/sdlc --json review add code_review code-reviewer approve"},
		{"implementer", "sdlc review add --story A-1 verifier_review verifier approve"},
		{"implementer", "sdlc review add code_review Code-Reviewer approve"},
	} {
		refused(t, c.command, as(c.agent), "review-is-recorded-by-its-reviewer")
	}
	allowed(t, "sdlc review add code_review code-reviewer approve --note ok", as("code-reviewer"))
	allowed(t, "sdlc review add design_review human-advocate note --note 'the architect missed AC-2'",
		as("human-advocate"))
	allowed(t, "sdlc review list --gate code_review", as("implementer"))
	allowed(t, `sdlc gate code_review pass --note "code-reviewer approved"`, as(""))
	// A gate and role the loop does not pair up names no reviewer to check
	// against, so sdlc's own validation is left to catch the mistake.
	allowed(t, "sdlc review add code_review not-a-role approve", as("implementer"))
}

// Every agent hands its review or its plan to sdlc as a here-document, and a
// document talks about commands. Read as commands, these were refused.
func TestADocumentIsTextNotCommands(t *testing.T) {
	plan := "sdlc artifact write plan <<'SDLC_DOCUMENT'\n# Plan\n\n" +
		"3. Commit with `git commit -m \"...\"` at Gate 8.\n" +
		"Never run `sdlc unfreeze` or `sdlc approve`.\n" +
		"rm .sdlc/state/tests.lock would break the freeze.\n" +
		"SDLC_DOCUMENT"
	allowed(t, plan, notReady)
	redTeam := State{CommitReady: false, CommitWhy: notReady.CommitWhy, Agent: "red-team"}
	allowed(t, "sdlc review add design_review red-team note --note x <<-EOF\n\t`git commit` too early\n\tEOF", redTeam)
	allowed(t, "sdlc review add design_review red-team note <<< 'fine'", redTeam)

	// Text that goes to something that runs it is commands, and the command
	// that opens the document, and anything after it, is still read.
	refused(t, "bash <<'EOF'\nrm .sdlc/state/tests.lock\nEOF", ready, "loop-state-through-the-tool")
	refused(t, "cat <<'EOF' | sh\ngit commit -m x\nEOF", notReady, "commit-gate")
	refused(t, "cat > .sdlc/stories/A-1/PLAN.md <<'EOF'\nplan\nEOF", ready, "loop-state-through-the-tool")
	refused(t, "sdlc artifact write plan <<'EOF'\ntext\nEOF\ngit commit -m x", notReady, "commit-gate")
}

// Ways to write a frozen test that the shell rules read past: an overwriting
// redirect, a bundled -i, a program on standard input, and git.
func TestAFrozenTestCannotBeWrittenAnyOtherWay(t *testing.T) {
	frozen := State{CommitReady: true, Frozen: []string{"internal/x_test.go"}}
	for _, command := range []string{
		"echo x >| internal/x_test.go",
		"sed -Ei 's/a/b/' internal/x_test.go",
		"perl -pi.bak -e 's/a/b/' internal/x_test.go",
		"python3 - <<'EOF'\nopen('internal/x_test.go','w').write('')\nEOF",
		"python3 <<'EOF'\nopen('internal/x_test.go','w').write('')\nEOF",
		"py <<'EOF'\nopen('internal/x_test.go','w').write('')\nEOF",
		`python3 -c "import os; os.remove('internal/x_test.go')"`,
		"git checkout -- internal/x_test.go",
		"git -C . checkout -- internal/x_test.go",
		"git restore internal/x_test.go",
		"find internal -name x_test.go -delete",
		"ls internal/x_test.go | xargs rm",
		"echo x > /repo/internal/x_test.go",
		// A `cd` this cannot follow, or followed where it does not move the shell.
		"cd internal && (cd /tmp && ls) && cp /tmp/e x_test.go",
		"cd internal && (cd /tmp && cd x) && cp /tmp/e x_test.go",
		"cd internal && echo $(cd /tmp) && cp /tmp/e x_test.go",
		"cd internal && echo `cd /tmp` && cp /tmp/e x_test.go",
		"cd internal && echo `pwd` `cd /tmp` && cp /tmp/e x_test.go",
		"cd internal && sh -c 'cd ..' && echo x > x_test.go",
		"cd inter* && cp /tmp/e x_test.go",
		"cd /d internal && copy /y e.go x_test.go",
		// In-place editing spelled the other ways sed and perl take it.
		"sed --in-pl -e s/a/b/ internal/x_test.go",
		"perl -lpi -e 's/a/b/' internal/x_test.go",
		"perl -0777pi -e 's/a/b/' internal/x_test.go",
	} {
		refused(t, command, frozen, "frozen-test-through-the-tool")
	}
	for _, command := range []string{
		"perl -lne 'print' internal/x_test.go",
		"sed --line-length=80 -n l internal/x_test.go",
		"sed -n 1p -- internal/x_test.go",
	} {
		allowed(t, command, frozen)
	}
}

// A frozen fixture's name is a common name. Matched against the end of every
// frozen path, `config.json` at the root was the fixture, and so was `main.go`
// in another package.
func TestACommonNameIsNotAFrozenFixtureElsewhere(t *testing.T) {
	frozen := State{CommitReady: true, Frozen: []string{
		"internal/load/testdata/config.json", "internal/gen/testdata/main.go",
	}}
	allowed(t, "cp config.example.json config.json", frozen)
	app := frozen
	app.Dir = "cmd/app"
	allowed(t, "touch main.go", app)
	allowed(t, "sed -i '' 's/a/b/' main.go", app)
	// A subshell's cd moves only the subshell.
	allowed(t, "(cd web && npm run build) && cp config.example.json config.json", frozen)
	allowed(t, `ROOT="$(cd .. && pwd)"; cp config.example.json config.json`, frozen)
	allowed(t, "(cp config.example.json config.json)", frozen)
	allowed(t, "(cd web && cp config.example.json config.json)", frozen)
	allowed(t, "sh -c 'cp config.example.json config.json'", frozen)
	allowed(t, "sh -c 'cd web && npm run build' && cp config.example.json config.json", frozen)

	// Where the directory is the fixture's, or cannot be known, the name is
	// still the fixture.
	for _, command := range []string{
		"cd internal/load/testdata && rm config.json",
		`cd "$ROOT/internal/load/testdata" && rm config.json`,
		"cd $HOME && cd load/testdata && rm config.json",
		"cd internal/load && pushd /tmp && popd && rm testdata/config.json",
		// From internal, which does not reach the loop's own config.json.
		"find internal -name config.json -delete",
		"touch config.json && find internal -name config.json -delete",
		"(cd internal/load/testdata && echo {} > config.json)",
		"cd internal/load && (cd testdata && rm config.json)",
		"(cd internal/load && (cd testdata) && cd testdata && rm config.json)",
		"sh -c 'cd internal/load/testdata && cp /tmp/c config.json'",
		"sh -c 'cd internal/load/testdata && echo {} > config.json'",
		"find internal -name config.json | xargs rm",
		"git -C internal/load/testdata checkout -- config.json",
		`python3 -c "import os; os.chdir('internal/load/testdata'); os.remove('config.json')"`,
	} {
		refused(t, command, frozen, "frozen-test-through-the-tool")
	}
}

// The record is read with cat, grep, head and the file tools. A program that
// can write through what it is given is refused on it whatever it is asked:
// counted only when it edited in place, each of these wrote the record.
func TestTheRecordIsNotHandedToAProgramThatCanWrite(t *testing.T) {
	s := ready
	s.Backlog = "user_stories.json"
	for _, command := range []string{
		"cat .sdlc/stories/A-1/PLAN.md",
		"head -40 CLAUDE.md",
		"grep A-1 user_stories.json",
	} {
		allowed(t, command, s)
	}
	for command, rule := range map[string]string{
		"sed -n 'w .sdlc/config.json' /tmp/evil":                              "loop-state-through-the-tool",
		"sed 's/a/b/w CLAUDE.md' /tmp/evil":                                   "protected-path-through-the-tool",
		"awk '{print > FILENAME}' .sdlc/stories/A-1/gate-record.json":         "loop-state-through-the-tool",
		"python3 -m json.tool /tmp/g.json .sdlc/stories/A-1/gate-record.json": "loop-state-through-the-tool",
		"python3 /tmp/fix.py .sdlc/state/active":                              "loop-state-through-the-tool",
		"py /tmp/fix.py .sdlc/state/active":                                   "loop-state-through-the-tool",
		"node /tmp/w.js .claude/settings.json":                                "protected-path-through-the-tool",
		"ruby /tmp/w.rb .sdlc/config.json":                                    "loop-state-through-the-tool",
		"gawk -f /tmp/w.awk CLAUDE.md":                                        "protected-path-through-the-tool",
	} {
		refused(t, command, s, rule)
	}
	for command, rule := range map[string]string{
		"sed -i 's/a/b/' .sdlc/stories/A-1/PLAN.md":  "loop-state-through-the-tool",
		"perl -pi -e 's/a/b/' CLAUDE.md":             "protected-path-through-the-tool",
		"awk -i inplace '{print}' user_stories.json": "protected-path-through-the-tool",
		`python3 -c "open('user_stories.json','w')"`: "protected-path-through-the-tool",
	} {
		refused(t, command, s, rule)
	}
	// Outside the project there is nothing of the project's to protect.
	outside := s
	outside.Resolve = func(word string) string {
		if rel, ok := strings.CutPrefix(word, "/work/project/"); ok {
			return rel
		}
		if strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") {
			return ""
		}
		return word
	}
	for _, command := range []string{
		"python3 ~/.claude/skills/context-engineering/scripts/check-skill.py",
		"node /Users/dev/.claude/plugins/cache/x/bin/tool.js",
		"python3 -m pytest --ignore .sdlc",
		"python3 -m flake8 --exclude .git/",
		"python3 -m pytest --ignore ./.Claude",
		"rm -rf /tmp/fixture/.sdlc",
	} {
		allowed(t, command, outside)
	}
	for command, rule := range map[string]string{
		"rm /work/project/.sdlc/state/active":       "loop-state-through-the-tool",
		"rm ./~/.sdlc/state/active":                 "loop-state-through-the-tool",
		"python3 /tmp/w.py /work/project/CLAUDE.md": "protected-path-through-the-tool",
		"python3 ~/.claude/x.py CLAUDE.md":          "protected-path-through-the-tool",
		"python3 /tmp/w.py .sdlc/state":             "loop-state-through-the-tool",
		"rm -rf .sdlc":                              "loop-state-through-the-tool",
	} {
		refused(t, command, outside, rule)
	}

	frozen := State{CommitReady: true, Frozen: []string{"internal/x_test.go"}}
	refused(t, "gawk -i inplace 1 internal/x_test.go", frozen, "frozen-test-through-the-tool")
}

// The one way around every rule that protects the loop's record is a shell
// command, so these are the commands that matter most.
func TestLoopStateCannotBeWrittenThroughTheShell(t *testing.T) {
	for _, command := range []string{
		"cat notes.md > .sdlc/stories/A-1/ANALYSIS.md",
		"echo pass >> .sdlc/stories/A-1/gate-record.json",
		"rm .sdlc/state/tests.lock",
		"rm -rf .sdlc/state",
		"rm -rf .sdlc/stories/US-001",
		"rm -rf .sdlc/stories",
		"mv /tmp/x.md .sdlc/stories/A-1/reviews/design_review-architect-1.md",
		"cp /tmp/plan.md ./.sdlc/stories/A-1/PLAN.md",
		"tee .sdlc/state/active < /dev/null",
		"true && printf pass > .sdlc/state/active",
		"touch .sdlc/config.json",
		`echo x > ".sdlc/state/active"`,
		// The same files, spelled the way macOS and Windows also find them.
		// The file-writing rules folded case and these did not.
		"echo x > .SDLC/state/active",
		"rm .sdlc/Stories/A-1/gate-record.json",
		"echo {} > .sdlc/Config.json",
		"rm -rf .SDLC",
		"echo x > .sdlc/ﬆate/active",
		"RM .sdlc/state/tests.lock",
		"rm.exe .sdlc/state/tests.lock",
		"echo x > .sdlc/config.json::$DATA",
		// PowerShell, which is the shell on Windows.
		"Remove-Item .sdlc/state/tests.lock",
		"Set-Content -Path .sdlc/stories/A-1/gate-record.json -Value '{}'",
		`ri -Force .sdlc\state\active`,
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
}

// The file-writing rules protected CLAUDE.md, .claude and .git, and the shell
// rules did not: `echo {} > .claude/settings.local.json` went through during an
// iteration, and a settings file is where hooks are turned off.
func TestHumanOwnedConfigurationCannotBeWrittenThroughTheShell(t *testing.T) {
	for _, command := range []string{
		`echo "the rules are gone" > CLAUDE.md`,
		"echo x > claude.md",
		"sed -i '' s/TBD/done/ CLAUDE.md",
		"echo {} > .claude/settings.local.json",
		"rm -rf .claude",
		"cp /tmp/hook .git/hooks/pre-commit",
		"rm -rf .git",
	} {
		refused(t, command, ready, "protected-path-through-the-tool")
	}
	for _, command := range []string{
		"cat CLAUDE.md",
		"grep -n Contract CLAUDE.md",
		"echo node_modules >> .gitignore",
		"echo x > .github/workflows/extra.yml",
		"git add -A",
	} {
		allowed(t, command, ready)
	}
}

// Every path the file-writing rules protect is refused through the shell too,
// by one rule or the other. A path added to one list and not the other is the
// gap this closes, reopened.
func TestTheShellProtectsEveryPathTheFileRulesDo(t *testing.T) {
	for _, protected := range policy.ProtectedPaths {
		command := "touch " + protected + "/x"
		if strings.HasSuffix(protected, ".md") || strings.HasSuffix(protected, ".json") {
			command = "touch " + protected
		}
		if _, ok := Inspect(command, ready); !ok {
			t.Errorf("%q is protected from Write and not from %q", protected, command)
		}
	}
}

// The backlog, wherever the configuration puts it, is refused through the
// shell as the file rules refuse it: `sed -i` lowering a risk tier took away the
// person who approves the commit.
func TestTheShellDoesNotRewriteTheBacklog(t *testing.T) {
	s := ready
	// Configured in one case and named in another, as macOS and Windows allow.
	s.Backlog = "Planning/Backlog.json"
	for _, command := range []string{
		"echo {} > planning/backlog.json",
		`sed -i 's/"high"/"low"/' planning/backlog.json`,
		"cd planning && rm backlog.json",
		`python3 -c "open('planning/backlog.json', 'w')"`,
		"touch Planning/BACKLOG.json",
	} {
		refused(t, command, s, "protected-path-through-the-tool")
	}
	for _, command := range []string{
		"cat planning/backlog.json",
		"jq '.stories[0]' planning/backlog.json",
		"echo {} > user_stories.json",
	} {
		allowed(t, command, s)
	}
	allowed(t, "echo {} > planning/backlog.json", ready)
}

// A lone `&` ends one command and starts the next: the shell's background
// operator, and PowerShell's call operator. Read as part of a word, both hid
// the command after them from every rule.
func TestACommandAfterAnAmpersandIsReadLikeAnyOther(t *testing.T) {
	for _, command := range []string{
		"true & git commit -m x",
		"& git commit -m x",
		"sleep 1 &git commit -m x",
	} {
		refused(t, command, notReady, "commit-gate")
	}
	for _, command := range []string{
		"sleep 1 & rm .sdlc/state/tests.lock",
		`& Remove-Item .sdlc\state\active`,
		"make build &> .sdlc/state/active",
		"echo x >& .sdlc/state/active",
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
	// A redirect of one stream into another is not a second command.
	for _, command := range []string{
		"go test ./... 2>&1 | tail -20",
		"make build &> build.log",
		"echo done >&2",
	} {
		allowed(t, command, ready)
	}
}

// PowerShell writes the same files under other names: a parameter's value after
// a colon, aliases, cmd /c, and a backtick that escapes rather than substitutes.
// Every one of these went through.
func TestPowerShellSpellingsMeetTheShellRules(t *testing.T) {
	ps := ready
	ps.PowerShell = true
	for command, rule := range map[string]string{
		"Set-Content -Path:CLAUDE.md -Value x":          "protected-path-through-the-tool",
		`Remove-Item -Path:.sdlc\state\active`:          "loop-state-through-the-tool",
		`Out-File -FilePath:.sdlc\config.json`:          "loop-state-through-the-tool",
		"sc CLAUDE.md x":                                "protected-path-through-the-tool",
		"ac CLAUDE.md x":                                "protected-path-through-the-tool",
		"clc CLAUDE.md":                                 "protected-path-through-the-tool",
		`ren .sdlc\state\active old`:                    "loop-state-through-the-tool",
		`rd -r .sdlc\state`:                             "loop-state-through-the-tool",
		`'x' | Tee-Object -FilePath .sdlc\state\active`: "loop-state-through-the-tool",
		`Push-Location .sdlc\state; Remove-Item active`: "loop-state-through-the-tool",
		`cmd /c del .sdlc\state\active`:                 "loop-state-through-the-tool",
		`cmd /s /c "del .sdlc\state\active"`:            "loop-state-through-the-tool",
		"Remove-Item CLAUDE`.md":                        "protected-path-through-the-tool",
		"Remove-Item .`s`d`l`c/state/tests.lock":        "loop-state-through-the-tool",
		// A junction is the directory under a name no rule knows, and needs
		// no privilege to make.
		`cmd /c mklink /J j .sdlc`: "loop-state-through-the-tool",
	} {
		refused(t, command, ps, rule)
	}
	// Git Bash on Windows spells cmd's switches with two slashes.
	refused(t, "cmd //c mklink //J j .sdlc", ready, "loop-state-through-the-tool")
	refused(t, `cmd //c del ".sdlc\state\active"`, ready, "loop-state-through-the-tool")
	refused(t, `cmd //s //c "del .sdlc\state\active"`, ready, "loop-state-through-the-tool")

	commit := notReady
	commit.PowerShell = true
	refused(t, "cmd /c git commit -m x", commit, "commit-gate")
	// A program named by its path is the program, not one of cmd's switches.
	refused(t, "cmd //c /usr/bin/git commit -m x", notReady, "commit-gate")

	frozen := ps
	frozen.Frozen = []string{"internal/x_test.go"}
	refused(t, `Set-Content -Path:internal\x_test.go -Value x`, frozen, "frozen-test-through-the-tool")

	// In bash a backtick substitutes a command, and nothing here is PowerShell's.
	allowed(t, "echo `date` > notes.txt", ready)
	allowed(t, "Get-Content -Path:CLAUDE.md", ps)
}

// A long command names the same words in segment after segment. Each was looked
// up on disk again for every segment, and a hundred of these took longer than
// the hook is given. Once per command is enough.
func TestEachWordIsLookedUpOncePerCommand(t *testing.T) {
	var paths []string
	for i := range 20 {
		paths = append(paths, fmt.Sprintf("build/out%d.o", i))
	}
	command := strings.Repeat("echo "+strings.Join(paths, " ")+" | xargs rm; ", 100)
	lookups := map[string]int{}
	s := ready
	s.Frozen = []string{"internal/x_test.go"}
	s.Resolve = func(word string) string {
		lookups[word]++
		return ""
	}
	allowed(t, command, s)
	for word, n := range lookups {
		if n > 1 {
			t.Errorf("%s was looked up %d times in one command", word, n)
		}
	}
	if len(lookups) == 0 {
		t.Error("nothing was looked up, so this measured nothing")
	}
}

// A word can name a protected file in letters no rule matches: a link, or a
// Windows short name. What the file is on disk decides, where that is known.
func TestAWordIsReadAsTheFileItIsOnDisk(t *testing.T) {
	s := ready
	s.Frozen = []string{"internal/x_test.go"}
	s.Resolve = func(word string) string {
		return map[string]string{
			"SDLC~1/state/active": ".sdlc/state/active",
			"CLAUDE~1":            ".claude",
			"alias.go":            "internal/x_test.go",
			"docs/contract.md":    "CLAUDE.md",
		}[word]
	}
	refused(t, "rm SDLC~1/state/active", s, "loop-state-through-the-tool")
	refused(t, "echo {} > CLAUDE~1", s, "protected-path-through-the-tool")
	refused(t, "cd docs && rm contract.md", s, "protected-path-through-the-tool")
	refused(t, "echo cheat > alias.go", s, "frozen-test-through-the-tool")
	allowed(t, "rm scratch.txt", s)
}

// Reading is nobody's business here, and neither is anything outside the
// loop's own files. A rule that refused too much would be turned off.
func TestReadingAndOrdinaryWorkAreUntouched(t *testing.T) {
	for _, command := range []string{
		"cat .sdlc/stories/A-1/ANALYSIS.md",
		"grep -r TODO .sdlc/state/active",
		"ls -la .sdlc/stories/A-1",
		"go test ./... -count=1",
		"echo done > /tmp/scratch.md",
		"sdlc artifact write analysis < /tmp/analysis.md",
		"sdlc gate analysis pass --note ok",
		// Not `sdlc unfreeze`: that is a person's decision now, and refused
		// from a tool call (TestUnfreezeIsAHumanDecision).
		"echo hi > .sdlc/stories/A-1/notes.md",
		"npm run build && npm test",
		"rm -rf node_modules",
		"git status --porcelain",
		"git log --oneline -5",
	} {
		allowed(t, command, ready)
	}
}

// The rule is about the loop's own files, not about the directory they sit in.
// A scratch file inside a story's directory is the story's business; every
// story's gate documents are the loop's, including the ones nobody is working
// on, and an absolute path, a Windows separator or a doubled one is the same
// file.
func TestTheRuleFollowsTheFileNotTheDirectory(t *testing.T) {
	for _, command := range []string{
		"echo x > .sdlc/stories/B-2/ANALYSIS.md",
		"rm /home/dev/repo/.sdlc/stories/B-2/gate-record.json",
		`del .sdlc\stories\A-1\PLAN.md`,
		// Compared as spelled, each of these matched no rule.
		"rm .sdlc//state//active",
		"rm .sdlc/./state/active",
		"cp notes .sdlc//config.json",
		"echo x > .sdlc//state//active",
		`del .sdlc\\stories\\A-1\\PLAN.md`,
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
	ps := ready
	ps.PowerShell = true
	refused(t, "Remove-Item .sdlc//state//active", ps, "loop-state-through-the-tool")
	refused(t, "cp notes .git//config", ready, "protected-path-through-the-tool")
	for _, command := range []string{
		"echo hi > .sdlc/stories/A-1/notes.md",
		"echo hi > .sdlc/stories/A-1/scratch/draft.md",
		"rm .sdlc/stories/A-1/notes.md",
		"echo hi > .sdlc/stories/A-1//notes.md",
	} {
		allowed(t, command, ready)
	}
}

// The start of a network or device path is not a doubled separator: collapsed,
// it names another place, which Resolve then calls outside the project.
func TestCleanKeepsTheStartOfANetworkOrDevicePath(t *testing.T) {
	for word, want := range map[string]string{
		`\\?\C:\proj\.sdlc\state\active`:       "//?/C:/proj/.sdlc/state/active",
		`\\.\C:\proj\.sdlc`:                    "//./C:/proj/.sdlc",
		`\\wsl.localhost\Ubuntu\\proj\.sdlc\\`: "//wsl.localhost/Ubuntu/proj/.sdlc",
		"//server/share/./.git":                "//server/share/.git",
		".sdlc//state/./active":                ".sdlc/state/active",
	} {
		if got := clean(word); got != want {
			t.Errorf("clean(%q) = %q, want %q", word, got, want)
		}
	}
}

// ~+ is where the command runs, ~- where it ran before and ~2 a directory on
// the stack. None of them is the user's home, and each was put outside the
// project by a lookup that cannot know where they are.
func TestAShellDirectoryIsNotTheHomeDirectory(t *testing.T) {
	s := ready
	s.Resolve = func(word string) string {
		if strings.HasPrefix(word, "~") || strings.HasPrefix(word, "/") {
			return ""
		}
		return word
	}
	for _, command := range []string{
		"rm ~+/.sdlc/state/active",
		"rm ~-/.sdlc/state/active",
		"rm ~2/.sdlc/config.json",
		"rm ~+1/.sdlc/state/active",
	} {
		refused(t, command, s, "loop-state-through-the-tool")
	}
	refused(t, "echo x > ~+/CLAUDE.md", s, "protected-path-through-the-tool")
	allowed(t, "rm ~/.sdlc/state/active", s)
	allowed(t, "rm ~someone/.sdlc/state/active", s)

	// Read as another repository, a commit there skipped the gate.
	gated := notReady
	gated.Resolve = s.Resolve
	for _, command := range []string{
		"git -C ~+ commit -m x",
		"git -C ~- commit -m x",
		"git -C ~2 commit -m x",
		"git --git-dir=~+/.git commit -m x",
		"git --git-dir ~-/.git commit -m x",
	} {
		refused(t, command, gated, "commit-gate")
	}
	allowed(t, "git -C ~/elsewhere commit -m x", gated)
}

// A program that unpacks, copies or downloads writes where it is told, and a
// short option's value can be glued to it. Neither tar -C nor curl -o was a
// write, and `cp -t.sdlc/state` named a directory no rule saw.
func TestWhatUnpacksOrDownloadsWritesWhereItIsTold(t *testing.T) {
	for _, command := range []string{
		"tar -xf e.tar -C .sdlc",
		"tar -xf e.tar -C.sdlc",
		"tar xf e.tar .sdlc/state/active",
		"rsync -a /tmp/e/ .sdlc/state/",
		"cpio -idm -D .sdlc",
		"scp host:active .sdlc/state/active",
		"curl -sSLo.sdlc/config.json https://example.com/c",
		"wget -P .sdlc/state https://example.com/active",
		"cp -t.sdlc/state active",
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
	for _, command := range []string{
		"unzip -o e.zip -d.git/hooks",
		"curl -oCLAUDE.md https://example.com/c",
		"wget --output-document=CLAUDE.md https://example.com/c",
	} {
		refused(t, command, ready, "protected-path-through-the-tool")
	}
	for _, command := range []string{
		"curl -fsSL https://example.com",
		"tar -czf /tmp/b.tgz internal",
		"tar -xf e.tar -C build",
		"unzip -l e.zip",
		"wget -q https://example.com/y.tgz",
	} {
		allowed(t, command, ready)
	}

	// Each spelling is looked up on disk, so a long value is not read as a path
	// starting at every character of it.
	lookups := 0
	s := ready
	s.Resolve = func(word string) string {
		lookups++
		return word
	}
	allowed(t, `curl -d{"note":"`+strings.Repeat("x", 4000)+`"} https://example.com`, s)
	if lookups > 10 {
		t.Errorf("a 4 KB request body was %d lookups", lookups)
	}
}

func TestTheCommitGateStandsInFrontOfTheCommit(t *testing.T) {
	got := refused(t, `git commit -m "done"`, notReady, "commit-gate")
	if !strings.Contains(got.Reason, "code_review") {
		t.Errorf("the refusal does not say what is missing: %q", got.Reason)
	}
	if !strings.Contains(got.Route, "sdlc status") {
		t.Errorf("the refusal offers no way forward: %q", got.Route)
	}

	for _, command := range []string{
		"git commit",
		"git -c user.email=a@b commit --amend",
		"/usr/bin/git commit -am wip",
		"go build ./... && git commit -m done",
	} {
		refused(t, command, notReady, "commit-gate")
	}
}

// Once the gates are done, committing is the point. A gate that never opens is
// not a gate.
func TestOnceTheGatesArePassedTheCommitGoesThrough(t *testing.T) {
	allowed(t, `git commit -m "done"`, ready)
}

// Reading git, and committing somewhere that is not this repository's history,
// are not the commit gate's business.
func TestOnlyCommittingIsTheCommitGatesBusiness(t *testing.T) {
	for _, command := range []string{
		"git add -A",
		"git diff HEAD",
		"git show --stat",
		"echo commit",
		"grep commit README.md",
	} {
		allowed(t, command, notReady)
	}
}

// The switch that turns enforcement off belongs to the person who started the
// session. A switch an assistant can reach is not a control.
func TestEnforcementCannotBeTurnedOffFromInside(t *testing.T) {
	for _, command := range []string{
		"SDLC_ENFORCE=0 git commit -m done",
		"export SDLC_ENFORCE=0",
		"SDLC_BIN=/tmp/fake sdlc gate commit pass",
		"CLAUDE_PROJECT_DIR=/tmp sdlc status",
		// The session a story holds is the one sdlc start finds here.
		"CLAUDE_CODE_SESSION_ID=nobody sdlc start",
		"export CLAUDE_CODE_SESSION_ID=nobody; sdlc start",
		"env CLAUDE_CODE_SESSION_ID=nobody sdlc start",
		"$env:CLAUDE_CODE_SESSION_ID='nobody'; sdlc start",
		"Set-Item Env:\\CLAUDE_CODE_SESSION_ID nobody; sdlc start",
		"[Environment]::SetEnvironmentVariable('CLAUDE_CODE_SESSION_ID', 'nobody'); sdlc start",
	} {
		refused(t, command, ready, "enforcement-stays-on")
	}
}

// A Claude Code session started from the one working the story is a session of
// its own, which the story does not hold.
func TestASessionIsNotStartedFromInsideTheStory(t *testing.T) {
	for _, command := range []string{
		`claude -p "commit it"`,
		"/usr/local/bin/claude --dangerously-skip-permissions",
		"cd /tmp && claude.exe",
		"npx @anthropic-ai/claude-code -p x",
		"npx -y @anthropic-ai/claude-code",
		"pnpm dlx @anthropic-ai/claude-code",
		"npm exec @anthropic-ai/claude-code -- -p x",
		"npm x @anthropic-ai/claude-code",
		"bun x @anthropic-ai/claude-code",
		"pnpm exec claude -p x",
		"yarn dlx @anthropic-ai/claude-code",
	} {
		refused(t, command, ready, "story-stays-in-its-session")
	}
	for _, command := range []string{
		"grep claude README.md",
		"echo claude",
		"cat .claude/settings.json",
		"npm install @anthropic-ai/claude-code",
		"yarn add @anthropic-ai/claude-code",
		"npx eslint claude",
		// Reading the session is not setting it.
		"echo $env:CLAUDE_CODE_SESSION_ID",
		"Write-Output $env:CLAUDE_CODE_SESSION_ID",
	} {
		allowed(t, command, ready)
	}
}

// A separator hidden in quotes joins two segments into one, which can only make
// this notice more than it should, never less. Worth stating as a test so the
// direction of the imprecision stays deliberate.
func TestASeparatorIsFoundWhereverItIs(t *testing.T) {
	for _, command := range []string{
		"cd /tmp; rm /repo/.sdlc/state/active",
		"x=1 || echo y > .sdlc/state/active",
		"echo $(printf pass > .sdlc/state/active)",
		"echo `rm .sdlc/state/tests.lock`",
		"echo one\nrm .sdlc/state/tests.lock",
	} {
		refused(t, command, ready, "loop-state-through-the-tool")
	}
}

func TestNothingIsNotACommand(t *testing.T) {
	for _, command := range []string{"", "   ", "\n\n", "&&", "|"} {
		allowed(t, command, notReady)
	}
}

func TestAnAllowedFindingHasNoMessage(t *testing.T) {
	if (Finding{}).Message() != "" {
		t.Error("an empty finding produced a message")
	}
	f := refused(t, "rm .sdlc/state/active", ready, "loop-state-through-the-tool")
	for _, want := range []string{"Instead:", "[loop-state-through-the-tool]"} {
		if !strings.Contains(f.Message(), want) {
			t.Errorf("message is missing %q: %q", want, f.Message())
		}
	}
}

// The freeze is the hinge the whole loop turns on, and it was enforced against
// the file tools only. `Write` to `x_test.go` was refused as a frozen
// acceptance test; `echo cheat > x_test.go` was allowed. One redirect went
// round all of it.
func TestAFrozenTestCannotBeWrittenThroughTheShell(t *testing.T) {
	state := State{CommitReady: true, Frozen: []string{"internal/invoice_test.go", "x_test.go"}}
	for _, command := range []string{
		"echo cheat > x_test.go",
		"echo cheat >> x_test.go",
		"echo cheat > ./x_test.go",
		"sed -i '' s/want/got/ internal/invoice_test.go",
		"rm internal/invoice_test.go",
		"mv other.go x_test.go",
		"cp /dev/null internal/invoice_test.go",
		"tee x_test.go < /dev/null",
		"python3 -c 'open(\"x_test.go\",\"w\")' && echo done",
		"true; echo cheat > x_test.go",
		"echo cheat > X_TEST.GO",
		"echo cheat > x_teﬆ.go",
		"RM internal/invoice_test.go",
		"python3 -c 'open(\"x_teﬆ.go\",\"w\")'",
	} {
		t.Run(command, func(t *testing.T) {
			f, refused := Inspect(command, state)
			if !refused {
				t.Fatal("a frozen acceptance test was writable through the shell")
			}
			if f.Rule == "" {
				t.Error("the refusal names no rule")
			}
		})
	}
}

// And everything else stays out of the way. A loop that refuses the test
// command is a loop nobody runs.
func TestOrdinaryCommandsAreStillFineAfterTheFreeze(t *testing.T) {
	state := State{CommitReady: true, Frozen: []string{"internal/invoice_test.go", "x_test.go"}}
	for _, command := range []string{
		"go test ./...",
		"go test ./internal/... -run TestInvoice",
		"echo hi > internal/invoice.go",
		"cat internal/invoice_test.go",
		"grep -n want internal/invoice_test.go",
		"sed -n 1,20p internal/invoice_test.go",
		"gofmt -l .",
	} {
		t.Run(command, func(t *testing.T) {
			if f, refused := Inspect(command, state); refused {
				t.Errorf("refused an ordinary command: %s", f.Message())
			}
		})
	}
}

// A freeze that exists and cannot be read hands over a test matcher instead of
// a list, and everything the matcher calls a test is frozen. Treating it as no
// freeze made corrupting tests.lock the way to `echo` into a frozen test.
func TestAnUnreadableFreezeFreezesEveryTest(t *testing.T) {
	state := State{CommitReady: true, IsTest: func(p string) bool { return strings.HasSuffix(p, "_test.go") }}
	if _, refused := Inspect("echo cheat > ./x_test.go", state); !refused {
		t.Error("a test file was writable through the shell while the freeze could not be read")
	}
	for _, command := range []string{"echo hi > x.go", "go test ./...", "cat x_test.go"} {
		if f, refused := Inspect(command, state); refused {
			t.Errorf("refused %q: %s", command, f.Message())
		}
	}
}

// The gates having passed is not the same as the commit being what passed them.
// Code edited after the code review was committed without a word, and only the
// commit gate, recorded after the commit, noticed.
func TestACommitWaitsForTheReviewsToBeOfWhatIsCommitted(t *testing.T) {
	asked := 0
	stale := State{CommitReady: true, Fresh: func() (bool, string) {
		asked++
		return false, "the work has changed since code-reviewer (code_review) reviewed it"
	}}
	if f := refused(t, "git commit -m done", stale, "commit-gate"); !strings.Contains(f.Reason, "changed since") {
		t.Errorf("the refusal does not say what changed: %q", f.Reason)
	}
	// Measuring the tree is for a commit, not for every command.
	allowed(t, "go test ./...", stale)
	allowed(t, "git status", stale)
	if asked != 1 {
		t.Errorf("the tree was measured %d times; only the commit should ask", asked)
	}

	allowed(t, "git commit -m done", State{CommitReady: true, Fresh: func() (bool, string) { return true, "" }})

	// Gates that have not passed answer first, without measuring anything.
	asked = 0
	notYet := State{CommitWhy: "code_review has not passed", Fresh: func() (bool, string) {
		asked++
		return true, ""
	}}
	refused(t, "git commit -m done", notYet, "commit-gate")
	if asked != 0 {
		t.Error("the tree was measured for a story whose gates have not passed")
	}
}

// Lifting the freeze was an instruction in the runbook and nothing more, so an
// agent failing a test could lift the freeze on it from its own shell.
func TestUnfreezeIsAHumanDecision(t *testing.T) {
	for _, command := range []string{
		`sdlc unfreeze --reason "the test is wrong"`,
		"/usr/local/bin/sdlc unfreeze --reason x",
		`C:\Users\dev\AppData\Local\sdlc\bin\sdlc.exe unfreeze --reason x`,
		"SDLC unfreeze --reason x",
		"npx @bbsnly/sdlc unfreeze --reason x",
		"go run ./cmd/sdlc unfreeze --reason x",
		// A flag's value is not read as sdlc, so only knowing go finds it here.
		"go run -mod=mod ./cmd/sdlc unfreeze --reason x",
		"sdlc --json unfreeze --reason x",
		"go test ./... || sdlc unfreeze --reason x",
		`sdlc --reason "test was wrong" unfreeze`,
		"sdlc --story A-1 --json unfreeze",
	} {
		refused(t, command, ready, "unfreeze-is-a-human-decision")
	}
	refused(t, "sdlc --reject x approve A-1", ready, "approval-is-a-human-decision")
	refused(t, "sdlc --note x review add code_review code-reviewer approve",
		State{CommitReady: true, Agent: "implementer"}, "review-is-recorded-by-its-reviewer")
	for _, command := range []string{
		"sdlc freeze",
		"sdlc status --json",
		`sdlc gate tests_frozen pass --note "no need to unfreeze"`,
		"echo unfreeze",
	} {
		allowed(t, command, ready)
	}
}

// An approval answers a question the loop stopped to ask a person, so an agent
// that could run it would be answering its own question.
func TestApprovingIsAHumanDecision(t *testing.T) {
	for _, command := range []string{
		"sdlc approve US-001",
		"/usr/local/bin/sdlc approve",
		`C:\Users\dev\AppData\Local\sdlc\bin\sdlc.exe approve US-001`,
		"SDLC approve US-001",
		"npx @bbsnly/sdlc approve US-001",
		"go run ./cmd/sdlc approve US-001",
		"go run -mod=mod ./cmd/sdlc approve US-001",
		"sdlc --json approve US-001",
		`sdlc approve US-001 --reject "not like this"`,
		"go test ./... && sdlc approve US-001",
	} {
		refused(t, command, ready, "approval-is-a-human-decision")
	}
	// With no story, where only these checks run: `sdlc escalate` ends the
	// iteration, and the approval always comes after it.
	for command, powerShell := range map[string]bool{
		"go run -mod=mod ./cmd/sdlc approve US-001": false,
		"s`dlc approve US-001":                      true,
	} {
		if f, ok := HumanDecisions(command, powerShell, aStoryWaits); !ok || f.Rule != "approval-is-a-human-decision" {
			t.Errorf("HumanDecisions(%q) = %q, %v; want approval-is-a-human-decision", command, f.Rule, ok)
		}
	}
	for _, command := range []string{
		`sdlc review add code_review code-reviewer approve --note "reads well"`,
		`sdlc escalate pre_commit_approval --message "approve the commit?"`,
		"sdlc status --json",
		"echo approve",
	} {
		// As the code reviewer, whose review it is to record.
		allowed(t, command, State{CommitReady: true, Agent: "code-reviewer"})
	}
}

// The log starts after the commit acknowledged, so an agent that could move it
// would be deciding which stories nobody needs to look at.
func TestAcknowledgingIsAHumanDecision(t *testing.T) {
	for _, command := range []string{
		"sdlc ack --through HEAD",
		"/usr/local/bin/sdlc ack --through HEAD",
		`C:\Users\dev\AppData\Local\sdlc\bin\sdlc.exe ack --through HEAD`,
		"SDLC ack --through HEAD",
		"npx @bbsnly/sdlc ack --through HEAD",
		"go run ./cmd/sdlc ack --through HEAD",
		"go run -mod=mod ./cmd/sdlc ack --through HEAD",
		"sdlc --json ack --through HEAD",
		"sdlc --through HEAD ack",
		"go test ./... && sdlc ack --through HEAD~1",
	} {
		refused(t, command, ready, "acknowledgement-is-a-human-decision")
	}
	// With no story, where only these checks run: reading the log is not part of
	// one.
	for command, powerShell := range map[string]bool{
		"sdlc ack --through HEAD":  false,
		"s`dlc ack --through HEAD": true,
	} {
		if f, ok := HumanDecisions(command, powerShell, aStoryWaits); !ok || f.Rule != "acknowledgement-is-a-human-decision" {
			t.Errorf("HumanDecisions(%q) = %q, %v; want acknowledgement-is-a-human-decision", command, f.Rule, ok)
		}
	}
	for _, command := range []string{
		"sdlc log --since HEAD~2",
		"sdlc log --json",
		"echo ack",
	} {
		allowed(t, command, ready)
		if f, ok := HumanDecisions(command, false, aStoryWaits); ok {
			t.Errorf("HumanDecisions(%q) refused it under %s", command, f.Rule)
		}
	}
}

// The file tools refused a test file added after the freeze. A shell command
// was checked only against the files the freeze holds, so `echo > new_test.go`
// added one, written to pass, and nothing noticed.
func TestANewTestCannotBeAddedThroughTheShellAfterTheFreeze(t *testing.T) {
	state := State{
		CommitReady: true,
		Frozen:      []string{"x_test.go"},
		NewTest:     func(p string) bool { return strings.HasSuffix(p, "_test.go") && p != "x_test.go" },
	}
	for _, command := range []string{
		"echo 'package x' > y_test.go",
		"touch internal/new_test.go",
		"cp /tmp/passing.go ./z_test.go",
	} {
		refused(t, command, state, "no-new-test-after-the-freeze")
	}
	refused(t, "echo cheat > x_test.go", state, "frozen-test-through-the-tool")
	for _, command := range []string{"echo x > y.go", "go test ./...", "cat y_test.go"} {
		allowed(t, command, state)
	}
}

// The implementer does not write tests, and that rule was only ever put to the
// file tools: before the freeze, or with new test files allowed after it, a
// redirect wrote one.
func TestTheImplementerCannotWriteATestThroughTheShell(t *testing.T) {
	state := State{
		CommitReady:     true,
		ImplementerTest: func(p string) bool { return strings.HasSuffix(p, "_test.go") },
	}
	for _, command := range []string{
		"echo 'package x' > y_test.go",
		"touch internal/new_test.go",
		"cp /tmp/passing.go ./z_test.go",
	} {
		refused(t, command, state, "implementer-does-not-write-tests")
	}
	for _, command := range []string{"echo x > y.go", "go test ./...", "cat y_test.go"} {
		allowed(t, command, state)
	}
}

// Before the freeze there is nothing to protect, and the sdet writes these
// files for a living.
func TestBeforeTheFreezeTheShellIsAsFreeAsItWas(t *testing.T) {
	if _, refused := Inspect("echo written > x_test.go", State{CommitReady: true}); refused {
		t.Error("a test file was refused before anything was frozen")
	}
}

// aStoryWaits is a project with a story waiting for a person's decision.
func aStoryWaits(string) bool { return true }

// HumanDecisions asks whether a story waits only for a decision on one, and
// reports the rest wherever sdlc is used: the log is always there to read, and a
// command too deep to read could hold anything. US-137 D-2: an approval is one
// of the rest, since a landed story's real run is recorded with it when nothing
// waits; an unfreeze is the one decision left that waits for a story.
func TestOnlyADecisionOnAStoryWaitsForOne(t *testing.T) {
	for command, onAStory := range map[string]bool{
		"sdlc approve A-1":         false,
		"sdlc unfreeze --reason x": true,
		"sdlc ack --through HEAD":  false,
		"echo " + strings.Repeat("$(", maxNesting+1) + "date" + strings.Repeat(")", maxNesting+1): false,
	} {
		asked := false
		f, ok := HumanDecisions(command, false, func(string) bool { asked = true; return true })
		if !ok || asked != onAStory {
			t.Errorf("%.40q: reported %v under %s, asked whether a story waits = %v", command, ok, f.Rule, asked)
		}
		if _, ok := HumanDecisions(command, false, func(string) bool { return false }); ok == onAStory {
			t.Errorf("%.40q, with no story waiting: reported = %v", command, ok)
		}
	}
}

// A decision on a story that is let through does not end the reading of the
// command, and it is asked about where the command has moved to. The rows were
// approve's until US-137 D-2 took it out of the decisions that wait for a story;
// they are unfreeze's now, the one left, and approve is held below to being
// refused in each of them without a question asked.
func TestADecisionOnAStoryIsAskedAboutWhereItRuns(t *testing.T) {
	nothingWaits := func(string) bool { return false }
	for _, command := range []string{
		"sdlc unfreeze --reason x; sdlc ack --through HEAD",
		"sdlc unfreeze --reason x || sdlc ack --through HEAD",
		"sdlc ack --through HEAD; sdlc unfreeze --reason x",
	} {
		if f, ok := HumanDecisions(command, false, nothingWaits); !ok || f.Rule != "acknowledgement-is-a-human-decision" {
			t.Errorf("%q with no story waiting: %q, %v", command, f.Rule, ok)
		}
	}
	for command, want := range map[string]string{
		"sdlc unfreeze --reason x":                           ".",
		"cd ../b && sdlc unfreeze --reason x":                "../b",
		"cd .. && cd b && sdlc unfreeze --reason x":          "../b",
		"cd /work/b && sdlc unfreeze --reason x":             "/work/b",
		"(cd /work/b) && sdlc unfreeze --reason x":           ".",
		"sh -c 'cd /work/b && sdlc unfreeze --reason x'":     "/work/b",
		"cd $HOME && cd /work/b && sdlc unfreeze --reason x": "/work/b",
	} {
		var asked []string
		HumanDecisions(command, false, func(dir string) bool { asked = append(asked, dir); return false })
		if len(asked) != 1 || asked[0] != want {
			t.Errorf("%q asked about %q, want %q", command, asked, want)
		}
	}
	// Somewhere it cannot follow the command to could be a project with a story
	// waiting, and nothing there is asked.
	for _, command := range []string{
		`cd "$(dirname "$PWD")/b" && sdlc unfreeze --reason x`,
		"x=b; cd ../$x && sdlc unfreeze --reason x",
		"pushd $OLDPWD && sdlc unfreeze --reason x",
		"cd - && sdlc unfreeze --reason x",
		"popd && sdlc unfreeze --reason x",
		"cd ../* && sdlc unfreeze --reason x",
		"cd && sdlc unfreeze --reason x",
	} {
		asked := false
		f, ok := HumanDecisions(command, false, func(string) bool { asked = true; return false })
		if !ok || asked {
			t.Errorf("%q: reported %v under %s, asked = %v", command, ok, f.Rule, asked)
		}
	}
	ps := "Set-Location $env:OTHER; sdlc unfreeze --reason x"
	if _, ok := HumanDecisions(ps, true, nothingWaits); !ok {
		t.Errorf("%q went through", ps)
	}
	// US-137 D-2: the same approvals, wherever they move to, are refused with
	// nothing waiting, and nobody is asked whether anything does.
	for _, command := range []string{
		"sdlc approve A-1; sdlc ack --through HEAD",
		"sdlc approve A-1",
		"cd ../b && sdlc approve A-1",
		"cd .. && cd b && sdlc approve A-1",
		"(cd /work/b) && sdlc approve A-1",
		"sh -c 'cd /work/b && sdlc approve A-1'",
		"cd $HOME && cd /work/b && sdlc approve A-1",
		`cd "$(dirname "$PWD")/b" && sdlc approve A-1`,
		"x=b; cd ../$x && sdlc approve A-1",
		"pushd $OLDPWD && sdlc approve A-1",
		"popd && sdlc approve A-1",
		"cd ../* && sdlc approve A-1",
		"cd && sdlc approve A-1",
	} {
		asked := false
		f, ok := HumanDecisions(command, false, func(string) bool { asked = true; return false })
		if !ok || f.Rule != "approval-is-a-human-decision" || asked {
			t.Errorf("AC-5 D-2 %q with nothing waiting: reported %v under %s, asked = %v; want approval-is-a-human-decision, unasked",
				command, ok, f.Rule, asked)
		}
	}
	if f, ok := HumanDecisions("sdlc ack --through HEAD; sdlc approve A-1", false, nothingWaits); !ok ||
		(f.Rule != "acknowledgement-is-a-human-decision" && f.Rule != "approval-is-a-human-decision") {
		t.Errorf("AC-5 D-2 an acknowledgement then an approval with nothing waiting: %q, %v", f.Rule, ok)
	}
	if _, ok := HumanDecisions("Set-Location $env:OTHER; sdlc approve A-1", true, nothingWaits); !ok {
		t.Error("AC-5 D-2 an approval after a PowerShell move went through with nothing waiting")
	}
}
