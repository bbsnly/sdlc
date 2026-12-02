package cli

// US-157: a landing that was cut short carries on where it stopped, takes its
// commands down with it, and is not reported as a failed story.
//
// AC-1: each landing command that passes is put on the record as it passes,
// in landing_run (D-1), by its key, its digest (D-2) and the tree it ran on,
// and a later stop that finds all three, measured afresh, does not run it
// again and says so in one line. A pass recorded for another tree, another
// command or threshold, another key, or with an exit that is not 0, is not
// trusted (THREATS T1, T3, T4); nor are the passes of a run that failed for
// real (D-7, T9).
//
// AC-3: a command that could not run is not sent back for rework (D-8), and a
// command that ends itself by a signal is not taken for sdlc interrupted
// (THREATS T12). That sdlc's own interruption gives SDLC-E0098 is held end to
// end, in test/e2e/us157_test.go, where the signal handler is.
//
// AC-4: the landing runs fmt_check, lint, build, test, coverage and mutation,
// in that order; a Gate 5 result recorded in the old order still holds for
// the same commands (D-6); and the pages that state the order state this one.
//
// Every command is the project's own, marked as run at the landing only, and
// writes what it does to a file in the repository's git directory: outside
// every tree, and shared by the main checkout and the story's worktree, so
// that the walked template the tests start from is one for all of them.
// Helpers carry an lrs prefix, for landing resumed.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// The files the commands read and write, in the repository's git directory.
const (
	// lrsRan has a line for each command the landing ran, its key.
	lrsRan = "us157-ran"
	// lrsSeen is the story's record as it was on disk when build began.
	lrsSeen = "us157-seen.json"
	// lrsFailTest, where it is there, makes test fail: a real failure.
	lrsFailTest = "us157-fail-test"
	// lrsCannot, where it is there, makes lint answer 127, not found.
	lrsCannot = "us157-lint-127"
	// lrsKilled, where it is there, has lint end its own shell by SIGTERM.
	lrsKilled = "us157-lint-killed"
)

// lrsOrder is AC-4's order: cheapest first.
var lrsOrder = []string{"fmt_check", "lint", "build", "test", "coverage", "mutation"}

// lrsGit is the repository's git directory as a word of a POSIX shell command
// run in the story's worktree.
const lrsGit = `"$(git rev-parse --git-common-dir)"`

// lrsCommands is every landing command, each saying it ran, marked to run at
// the landing only: the implementation gate runs passing stand-ins.
func lrsCommands() map[string]string {
	spy := func(key string) string { return "echo " + key + " >> " + lrsGit + "/" + lrsRan }
	flag := func(name string) string { return "test -f " + lrsGit + "/" + name }
	return ldAllAtTheLanding(map[string]string{
		"fmt_check": spy("fmt_check"),
		"lint": spy("lint") + "; if " + flag(lrsCannot) + "; then exit 127; fi; if " + flag(lrsKilled) +
			"; then kill -TERM $$; fi; exit 0",
		"build": spy("build") + " && cp " + lrsGit + "/../.sdlc/stories/US-001/" + model.RecordFile + " " +
			lrsGit + "/" + lrsSeen,
		"test":     spy("test") + " && ! " + flag(lrsFailTest),
		"coverage": spy("coverage") + " && echo 95",
		"mutation": spy("mutation") + " && echo 90",
	})
}

// lrsFinished is US-001 finished in its worktree, the bookkeeper's commit on
// its branch, in a project with lrsCommands: trunk has not moved, and the
// landing runs its commands because they are not the ones Gate 5 ran.
func lrsFinished(t *testing.T) (main, wt string) {
	t.Helper()
	return ldWalked(t, ldWalk{finished: true, lx: true, set: lrsCommands(), bookkept: true})
}

// lrsGitDir is the main checkout's git directory.
func lrsGitDir(main string) string { return filepath.Join(main, ".git") }

// lrsFlag puts name in the git directory, or takes it away.
func lrsFlag(t *testing.T, main, name string, on bool) {
	t.Helper()
	path := filepath.Join(lrsGitDir(main), name)
	if !on {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// lrsRanKeys is every command the landing ran since the log was last cleared,
// in the order it ran them.
func lrsRanKeys(t *testing.T, main string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(lrsGitDir(main), lrsRan))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

// lrsAll reports whether ran holds every landing command once, in whatever
// order: the rows that hold what is not skipped leave the order to AC-4's.
func lrsAll(ran []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(ran)), slices.Sorted(slices.Values(lrsOrder)))
}

// lrsClearRan forgets what the landing ran so far.
func lrsClearRan(t *testing.T, main string) {
	t.Helper()
	lrsFlag(t, main, lrsRan, false)
}

// lrsConfig is the configuration trunk commits, which the landing reads.
func lrsConfig(t *testing.T, main string) config.Config {
	t.Helper()
	cfg, err := config.Load(main)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// lrsTree is the tree the landing measures on the story's tip, as the
// implementation gate measures it.
func lrsTree(t *testing.T, main, wt string) string {
	t.Helper()
	s := store.New(&config.Project{Root: wt, Config: lrsConfig(t, main)})
	tree, err := s.ReviewSubjectAt(t.Context(), swRev(t, wt, "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// lrsPass is a recorded pass of key.
func lrsPass(name, digest string, exit int) model.CommandRun {
	return model.CommandRun{Name: commandsPrefix + name, Exit: exit, DurationMS: 1, Digest: digest}
}

// lrsSeed puts run on the story's record as landing_run, as an earlier stop
// that was cut short would have left it.
func lrsSeed(t *testing.T, main string, run model.CommandSetRun) {
	t.Helper()
	r := lxRecord(t, main)
	r["landing_run"] = run
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wtRecordPath(main, "US-001"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lrsStop is `sdlc stop` in the worktree, by the session.
func lrsStop(t *testing.T, wt string) result {
	t.Helper()
	return wtRun(t, wt, ldSession, "", "stop")
}

// lrsLands holds a stop to having landed the story.
func lrsLands(t *testing.T, main string, r result) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("sdlc stop exited %d where it should have landed the story:\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := wtStatuses(t, main)["US-001"]; got != string(model.StatusDone) {
		t.Fatalf("US-001 is %s after the stop, want done:\n%s", got, r.stderr)
	}
}

// lrsLinesNaming is every line of text that names commands.<key> as a word.
func lrsLinesNaming(text, key string) []string {
	word := regexp.MustCompile(`\bcommands\.` + regexp.QuoteMeta(key) + `\b`)
	var found []string
	for line := range strings.SplitSeq(text, "\n") {
		if word.MatchString(line) {
			found = append(found, line)
		}
	}
	return found
}

// ---------------------------------------------------------------- AC-1

// AC-1: a command that passes is on the record, with its key, its digest and
// the tree it ran on, before the next command starts: build finds fmt_check
// and lint there, and nothing after them. A stop cut short at build keeps
// them.
func TestAC1EachLandingCommandIsOnTheRecordWithItsDigestAndTreeAsSoonAsItPasses(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	tree := lrsTree(t, main, wt)
	cfg := lrsConfig(t, main)

	lrsLands(t, main, lrsStop(t, wt))
	var seen model.Record
	wtReadJSON(t, filepath.Join(lrsGitDir(main), lrsSeen), &seen)
	if seen.LandingRun == nil {
		t.Fatal("AC-1 when commands.build began, the record held no landing_run: the commands that passed before it were not recorded")
	}
	if seen.LandingRun.TreeHash != tree {
		t.Errorf("AC-1 the passes on the record are for tree %q, want the tree they ran on, %s", seen.LandingRun.TreeHash, tree)
	}
	var names []string
	for _, c := range seen.LandingRun.Commands {
		names = append(names, c.Name)
		key := strings.TrimPrefix(c.Name, commandsPrefix)
		if c.Digest != commandDigest(cfg, key) {
			t.Errorf("AC-1 %s is recorded with digest %q, want %q, of its key, command and threshold", c.Name, c.Digest, commandDigest(cfg, key))
		}
		if c.Exit != 0 {
			t.Errorf("AC-1 %s is recorded as a pass with exit %d", c.Name, c.Exit)
		}
	}
	if want := []string{"commands.fmt_check", "commands.lint"}; !slices.Equal(names, want) {
		t.Errorf("AC-1 when commands.build began the record held %q, want %q: the commands that had passed, and none after", names, want)
	}

	// T5: what the landing stood on stays on the record once it has landed.
	final := swRecord(t, main, "US-001").LandingRun
	if final == nil || final.TreeHash != tree || len(final.Commands) != len(lrsOrder) {
		t.Errorf("AC-1 after the landing the record's landing_run is %+v, want all %d commands on tree %s", final, len(lrsOrder), tree)
	}
}

// AC-1: a stop that finds a recorded pass equal on key, digest and tree, each
// measured afresh, does not run that command, says so in one line naming the
// tree it passed on, runs the rest and lands; and the record then holds what
// it landed on, the passes it took as well as the ones it ran.
func TestAC1AStopSkipsACommandWhosePassIsRecordedForThisTreeAndSaysSoInOneLine(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	tree := lrsTree(t, main, wt)
	cfg := lrsConfig(t, main)
	lrsSeed(t, main, model.CommandSetRun{TreeHash: tree, Commands: []model.CommandRun{
		lrsPass("fmt_check", commandDigest(cfg, "fmt_check"), 0),
		lrsPass("lint", commandDigest(cfg, "lint"), 0),
	}})

	r := lrsStop(t, wt)
	lrsLands(t, main, r)
	if got, want := lrsRanKeys(t, main), []string{"build", "test", "coverage", "mutation"}; !slices.Equal(got, want) {
		t.Errorf("AC-1 the stop ran %q, want %q: the passes recorded for this tree are not run again", got, want)
	}
	for _, key := range []string{"fmt_check", "lint"} {
		lines := lrsLinesNaming(r.stderr, key)
		if len(lines) != 1 {
			t.Errorf("AC-1 the stop said %d lines about commands.%s, want one saying it was not run:\n%s", len(lines), key, r.stderr)
			continue
		}
		if strings.Contains(lines[0], "running commands.") {
			t.Errorf("AC-1 the one line about commands.%s says it ran: %s", key, lines[0])
		}
		if !strings.Contains(lines[0], short(tree)) {
			t.Errorf("AC-1 with THREATS T5 the line about commands.%s does not name the tree it passed on, %s: %s", key, short(tree), lines[0])
		}
	}
	final := swRecord(t, main, "US-001").LandingRun
	if final == nil || final.TreeHash != tree {
		t.Fatalf("AC-1 after the landing the record's landing_run is %+v, want it on tree %s", final, tree)
	}
	var names []string
	for _, c := range final.Commands {
		names = append(names, strings.TrimPrefix(c.Name, commandsPrefix))
	}
	if !slices.Equal(names, lrsOrder) {
		t.Errorf("AC-1 with THREATS T5 the record says the landing stood on %q, want %q", names, lrsOrder)
	}
}

// AC-1 with THREATS T1, T3 and T4: a recorded pass is trusted only where all
// three agree with what this stop measures, and it says it passed. Another
// tree, another command text, another threshold, another key's digest, or an
// exit that is not 0, and the command runs.
func TestAC1ARecordedPassIsTrustedOnlyWhereItsKeyDigestTreeAndExitAllMatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, key string
		seed      func(cfg config.Config, tree, gateTree string) model.CommandSetRun
	}{
		{"AC-1 another tree", "fmt_check", func(cfg config.Config, _, gateTree string) model.CommandSetRun {
			return model.CommandSetRun{TreeHash: gateTree, Commands: []model.CommandRun{lrsPass("fmt_check", commandDigest(cfg, "fmt_check"), 0)}}
		}},
		{"AC-1 another command text", "fmt_check", func(cfg config.Config, tree, _ string) model.CommandSetRun {
			other := cfg
			other.Commands = map[string]string{"fmt_check": "exit 0"}
			return model.CommandSetRun{TreeHash: tree, Commands: []model.CommandRun{lrsPass("fmt_check", commandDigest(other, "fmt_check"), 0)}}
		}},
		{"AC-1 another threshold", "coverage", func(cfg config.Config, tree, _ string) model.CommandSetRun {
			other := cfg
			other.Thresholds.CoverageMin = 50
			return model.CommandSetRun{TreeHash: tree, Commands: []model.CommandRun{lrsPass("coverage", commandDigest(other, "coverage"), 0)}}
		}},
		{"AC-1 another key's digest", "fmt_check", func(cfg config.Config, tree, _ string) model.CommandSetRun {
			return model.CommandSetRun{TreeHash: tree, Commands: []model.CommandRun{lrsPass("fmt_check", commandDigest(cfg, "lint"), 0)}}
		}},
		{"AC-1 an exit that is not 0", "fmt_check", func(cfg config.Config, tree, _ string) model.CommandSetRun {
			return model.CommandSetRun{TreeHash: tree, Commands: []model.CommandRun{lrsPass("fmt_check", commandDigest(cfg, "fmt_check"), 1)}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main, wt := lrsFinished(t)
			tree := lrsTree(t, main, wt)
			gateTree := swRecord(t, main, "US-001").Gates[model.GateImplementation].TreeHash
			if gateTree == "" || gateTree == tree {
				t.Fatalf("Gate 5's tree %q is not another tree than the one that lands, %s", gateTree, tree)
			}
			lrsSeed(t, main, tc.seed(lrsConfig(t, main), tree, gateTree))

			r := lrsStop(t, wt)
			lrsLands(t, main, r)
			if got := lrsRanKeys(t, main); !lrsAll(got) {
				t.Errorf("%s: the stop ran %q, want all of %q: commands.%s's recorded pass is not this one", tc.name, got, lrsOrder, tc.key)
			}
		})
	}
}

// AC-1 with D-7 and THREATS T9: the passes of a run that ended in a real
// failure are not kept for the next stop, since a later command can need what
// an earlier one left in an ignored path; once the failure is put right, the
// next stop runs every command again.
func TestAC1WithD7ThePassesBeforeARealFailureAreNotSkippedByTheNextStop(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	lrsFlag(t, main, lrsFailTest, true)
	swRefused(t, ldCheckFailed, wt, ldSession, "stop")

	lrsFlag(t, main, lrsFailTest, false)
	lrsClearRan(t, main)
	lrsLands(t, main, lrsStop(t, wt))
	if got := lrsRanKeys(t, main); !lrsAll(got) {
		t.Errorf("AC-1 with D-7 the stop after a real failure ran %q, want all of %q", got, lrsOrder)
	}
}

// ---------------------------------------------------------------- AC-3

// AC-3 with D-8: a landing command that could not run, the shell's 127, says
// nothing about the work, as at Gate 5: the refusal does not send the story
// back through its gates, and it is not the interrupted code either.
func TestAC3WithD8ALandingCommandThatCouldNotRunIsNotSentBackForRework(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	lrsFlag(t, main, lrsCannot, true)

	out := swRefused(t, ldAny, wt, ldSession, "stop")
	if strings.Contains(out, "gate implementation fail") {
		t.Errorf("AC-3 with D-8 a command that could not run is sent back for rework:\n%s", out)
	}
	if strings.Contains(out, "SDLC-E0098") {
		t.Errorf("AC-3 a command that could not run is reported as sdlc interrupted:\n%s", out)
	}
	ldStillHeld(t, main, wt)
}

// AC-3 with THREATS T12: a command of the story's own that ends itself by a
// signal is not sdlc interrupted. Nothing but sdlc's own handler makes a
// landing interrupted, so a test cannot turn its failure into "stop again".
func TestAC3ACommandThatEndsItselfByASignalIsNotTakenForSdlcInterrupted(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	lrsFlag(t, main, lrsKilled, true)

	r := lrsStop(t, wt)
	out := r.stdout + r.stderr
	if r.code == 0 {
		t.Fatalf("the stop went ahead though commands.lint was killed:\n%s", out)
	}
	if strings.Contains(out, "SDLC-E0098") {
		t.Errorf("AC-3 with THREATS T12 a command that killed itself is reported as sdlc interrupted:\n%s", out)
	}
	if r.code >= 128 {
		t.Errorf("AC-3 with THREATS T12 the stop exited %d, an interrupted stop's status, for a command that killed itself", r.code)
	}
	ldStillHeld(t, main, wt)
}

// ---------------------------------------------------------------- AC-4

// AC-4: the landing runs its commands cheapest first.
func TestAC4TheLandingRunsItsCommandsCheapestFirst(t *testing.T) {
	t.Parallel()
	main, wt := lrsFinished(t)
	lrsLands(t, main, lrsStop(t, wt))
	if got := lrsRanKeys(t, main); !slices.Equal(got, lrsOrder) {
		t.Errorf("AC-4 the landing ran %q, want %q in that order", got, lrsOrder)
	}
}

// AC-4 with D-6: Gate 5's result is matched as a set, so one recorded in the
// old order by an earlier sdlc still holds for the same commands on the same
// tree; and the set is not loosened by it: a command missing, one more, or a
// digest that differs, and it does not hold.
func TestAC4WithD6AGate5ResultInTheOldOrderStillHoldsForTheSameCommands(t *testing.T) {
	t.Parallel()
	cfg := config.Config{Commands: map[string]string{}}
	for _, key := range lrsOrder {
		cfg.Commands[key] = "echo " + key
	}
	cfg.Thresholds.CoverageMin, cfg.Thresholds.MutationMin = 80, 70
	const tree = "0123456789abcdef0123456789abcdef01234567"
	gate := func(keys ...string) model.GateResult {
		g := model.GateResult{Status: model.GatePass, TreeHash: tree}
		for _, key := range keys {
			g.Commands = append(g.Commands, lrsPass(key, commandDigest(cfg, key), 0))
		}
		return g
	}
	old := []string{"build", "test", "lint", "fmt_check", "coverage", "mutation"}
	if !resultHolds(gate(old...), cfg, tree) {
		t.Error("AC-4 with D-6 a Gate 5 result recorded in the old order does not hold for the same commands on the same tree")
	}
	if !resultHolds(gate(lrsOrder...), cfg, tree) {
		t.Error("AC-4 a Gate 5 result recorded in the new order does not hold")
	}
	if resultHolds(gate(old[:5]...), cfg, tree) {
		t.Error("AC-4 with D-6 a result missing commands.mutation holds")
	}
	more := gate(old...)
	more.Commands = append(more.Commands, lrsPass("smoke", commandDigest(cfg, "smoke"), 0))
	if resultHolds(more, cfg, tree) {
		t.Error("AC-4 with D-6 a result with a command the configuration does not set holds")
	}
	twice := gate(old...)
	twice.Commands[5] = twice.Commands[0]
	if resultHolds(twice, cfg, tree) {
		t.Error("AC-4 with D-6 a result naming commands.build twice and commands.mutation never holds")
	}
	changed := gate(old...)
	changed.Commands[3].Digest = commandDigest(config.Config{Commands: map[string]string{"fmt_check": "exit 0"}}, "fmt_check")
	if resultHolds(changed, cfg, tree) {
		t.Error("AC-4 with D-6 a result whose commands.fmt_check is another command holds")
	}
}

// lrsList is a list of six names in backticks as a sentence gives one, with
// a comma or an "and" between each and the next, its white space collapsed.
var lrsList = regexp.MustCompile("`[a-z_]+`(?:(?:, |,? and |,? then )`[a-z_]+`){5}")

// lrsNamed is a name in backticks.
var lrsNamed = regexp.MustCompile("`([a-z_]+)`")

// lrsOrdersStated is each list in text of the six landing commands, all six
// different and nothing else: a statement of the order they run in. A table
// of the commands, a row each, is not one.
func lrsOrdersStated(text string) [][]string {
	var stated [][]string
	for _, list := range lrsList.FindAllString(strings.Join(strings.Fields(text), " "), -1) {
		var names []string
		for _, m := range lrsNamed.FindAllStringSubmatch(list, -1) {
			names = append(names, m[1])
		}
		if slices.Equal(slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(lrsOrder))) {
			stated = append(stated, names)
		}
	}
	return stated
}

// AC-4: docs/configuration.md states the landing's order where it describes
// the landing, and every page that lists the six commands lists them in it.
func TestAC4TheDocsStateTheLandingsOrderCheapestFirst(t *testing.T) {
	t.Parallel()
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	configuration := read("docs/configuration.md")
	if stated := lrsOrdersStated(ltSection(t, configuration, "### At landing")); len(stated) == 0 {
		t.Error("AC-4 docs/configuration.md's At landing section does not name the six commands in the order they run")
	}
	for _, rel := range []string{
		"docs/configuration.md", "docs/commands.md", "docs/the-loop.md", "docs/troubleshooting.md",
		"docs/guides/tuning-commands-for-your-stack.md", "CODEMAP.md",
	} {
		for _, stated := range lrsOrdersStated(read(rel)) {
			if !slices.Equal(stated, lrsOrder) {
				t.Errorf("AC-4 %s gives the order %q, want %q", rel, stated, lrsOrder)
			}
		}
	}
}

// AC-3: the runbook counts a stop that was interrupted, SDLC-E0098, among the
// stops cut short that are stopped again, up to three times, and not among
// the failed commands that are reworked.
func TestAC3TheRunbookStopsAnInterruptedLandingAgainWithinTheThree(t *testing.T) {
	t.Parallel()
	_, gate9 := ltRunbook(t)
	items := ltItems(gate9)
	item := ltItem(t, "the runbook's Gate 9", items, "SDLC-E0098")
	if counted := ltItem(t, "the runbook's Gate 9", items, "SDLC-E0006"); item != counted {
		t.Errorf("AC-3 the runbook does not stop again on SDLC-E0098 as it does on SDLC-E0006:\n%s", item)
	}
	if strings.Contains(item, "gate implementation fail") {
		t.Errorf("AC-3 the runbook sends an interrupted landing back for rework:\n%s", item)
	}
}
