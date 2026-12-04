package cli

// US-109 AC-2: a project whose configuration has no team section behaves with every
// default, and a project that changed nothing in the one `sdlc init` writes behaves the
// same. No command's output changes beyond what the staffing being on prints.
// The file and testdata/staffing-off keep trunk's names; staffing off now means the
// project manager is turned off.
//
// "No output changes" is held against the output itself, not against a description
// of it. The files under testdata/staffing-off were written by the tree as it stood
// before the story (6a88c57), from the walk below, with the old section's staffing
// turned on and the lists at the new defaults: one story taken from `sdlc init` to
// `sdlc ack`, with a refusal at each reviewed gate and a hand-over to a person, every
// command in prose in one project and with --json in another, and the story's record
// as it is on disk at the end. They are compared byte for byte after what differs
// between two runs is replaced: where the project is, the time, and the names of
// commits and trees.
//
// US-128 AC-14 rewrote SDLC-E0029's fix in them, to the text
// internal/sdlcerr/us128_test.go pins, and nothing else.
//
// US-112.4 added the test reviewer to them, and nothing else: its approve before
// the freeze, its row in every review list, the thirteenth agent in the staffing,
// and what the record and the log then hold of the three. The freeze itself prints
// what it did (decision D2).
//
// The configuration `sdlc init` writes, which the walk prints, is compared with its
// top-level `_` keys and the team section cut out (stfWithoutConfigComments, in
// configcomments_test.go): the block's wording and the section's layout are not what
// this is about, and team_test.go holds what the section says. The golden has no
// `reviews` line, because `init` no longer writes one (ANALYSIS.md, section 10).
//
// test/e2e's TestAC2EveryCommandThatNeedsNoPersonRunsToTheEndInTheSandbox holds
// the prose of the built binary the same way, with story worktrees on.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

var (
	stfTimePattern = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})`)
	stfShaPattern  = regexp.MustCompile(`\b[0-9a-f]{40,64}\b|\b[0-9a-f]{12}\b`)
)

// stfTranscript is what a run of commands printed, in the order they ran.
type stfTranscript struct {
	t     *testing.T
	root  string
	json  bool
	paths []struct{ path, name string }
	out   strings.Builder
}

// normalise replaces what differs between two runs. Each path is replaced as
// it is, slash-separated, and as %q prints either, so that a Windows path a
// message quotes is found too.
func (tr *stfTranscript) normalise(text string) string {
	for _, p := range tr.paths {
		for _, spelling := range []string{p.path, filepath.ToSlash(p.path)} {
			quoted := strconv.Quote(spelling)
			text = strings.ReplaceAll(text, quoted[1:len(quoted)-1], p.name)
			text = strings.ReplaceAll(text, spelling, p.name)
		}
	}
	text = stfTimePattern.ReplaceAllString(text, "<time>")
	return stfShaPattern.ReplaceAllString(text, "<sha>")
}

// run is one command, with --json after it in the project that asks for JSON.
func (tr *stfTranscript) run(stdin string, args ...string) {
	tr.t.Helper()
	if tr.json {
		args = append(append([]string{}, args...), "--json")
	}
	r := runWith(tr.t, stdin, args...)
	tr.out.WriteString("$ sdlc " + strings.Join(args, " ") + "\n")
	tr.out.WriteString("exit " + strconv.Itoa(r.code) + "\n")
	tr.out.WriteString("stdout:\n" + tr.normalise(r.stdout))
	tr.out.WriteString("stderr:\n" + tr.normalise(r.stderr))
	tr.out.WriteString("\n")
}

// reads is every command that only reads, at one point of the walk.
func (tr *stfTranscript) reads() {
	tr.t.Helper()
	for _, args := range [][]string{
		{"status"},
		{"story", "list"},
		{"artifact", "list"},
		{"review", "list"},
		{"review", "list", "--gate", "design_review"},
		{"review", "list", "--gate", "code_review", "--story", "US-001"},
		{"log"},
		{"log", "--since", "HEAD"},
		{"cost"},
		{"cost", "--story", "US-001"},
		{"doctor"},
	} {
		tr.run("", args...)
	}
}

// file is a file of the loop's own, as it is on disk.
func (tr *stfTranscript) file(rel string) {
	tr.t.Helper()
	raw, err := os.ReadFile(filepath.Join(tr.root, filepath.FromSlash(rel)))
	if err != nil {
		tr.t.Fatalf("%s: %v", rel, err)
	}
	tr.out.WriteString("== " + rel + "\n" + tr.normalise(string(raw)) + "\n")
}

// stfOffWalk takes one story from `sdlc init` to `sdlc ack` in a project that sets
// nothing in the team section, and returns everything the commands printed. With
// noTeam, the section `init` wrote is taken out before the story starts.
func stfOffWalk(t *testing.T, asJSON, noTeam bool) string {
	t.Helper()
	root := gitProject(t)
	// doctor reports the binary the hook would run: one of the test's own,
	// named outright, so that what is installed on this machine is not read.
	name := "sdlc"
	if runtime.GOOS == "windows" {
		name = "sdlc.exe"
	}
	bin := filepath.Join(wtTempDir(t), name)
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	home := wtTempDir(t)
	setenv(t, "SDLC_BIN", bin)
	setenv(t, "HOME", home)
	setenv(t, "LOCALAPPDATA", home)

	tr := &stfTranscript{t: t, root: root, json: asJSON}
	tr.paths = []struct{ path, name string }{{bin, "<bin>"}, {home, "<home>"}, {root, "<root>"}}

	// No stack, so no commands: a configured program doctor would look for on
	// this machine's PATH is one the output would then depend on.
	tr.run("", "init")
	tr.file(".sdlc/config.json")
	worktreesOff(t, root)
	if noTeam {
		teamOutOfTheFile(t, root)
	}
	commitEverything(t, root)

	tr.reads()
	tr.run("", "start")
	tr.reads()

	tr.run("", "gate", "dor", "pass", "--note", "the criteria are testable")
	tr.run(stfFull().text(t), "staffing", "set")
	tr.run("", "gate", "analysis", "pass")
	tr.run("# Analysis\n", "artifact", "write", "analysis")
	tr.run("# Threats\n", "artifact", "write", "threats")
	tr.run("", "gate", "analysis", "pass", "--security-sensitive=false")

	writeFile(t, root, "internal/invoice_test.go", "package internal\n\n// AC-1\n")
	tr.run("# Test plan\n", "artifact", "write", "test_plan")
	// US-112.4 decision D1: the staffing needs the test reviewer, so the freeze
	// waits for its approve of the tests as they are.
	tr.run("# test-reviewer\n", "review", "add", "tests_frozen", "test-reviewer", "approve")
	tr.run("", "freeze")
	tr.run("", "gate", "tests_frozen", "pass", "--note", "1 criterion, 1 failing test")
	tr.run("# Plan\n", "artifact", "write", "plan")
	tr.run("", "gate", "plan", "pass", "--note", "one step")

	// Gate 4: nobody has reviewed, then the architect blocks, then everybody
	// reports and the gate passes.
	tr.run("", "gate", "design_review", "pass", "--note", "nobody objected")
	tr.run("# architect\n", "review", "add", "design_review", "architect", "block", "--important", "1", "--note", "AC-1 has no step",
		"--finding", "important AC-1 has no step")
	tr.run("", "gate", "design_review", "pass")
	tr.run("# nobody\n", "review", "add", "design_review", "code-reviewer", "approve")
	tr.run("# architect\n", "review", "add", "design_review", "architect", "approve")
	tr.run("# red-team\n", "review", "add", "design_review", "red-team", "note", "--note", "nothing to add")
	tr.run("# security\n", "review", "add", "design_review", "security", "approve")
	tr.run("# perf\n", "review", "add", "design_review", "perf", "approve")
	tr.run("", "review", "list")
	tr.run("", "gate", "design_review", "pass")
	tr.run("# human-advocate\n", "review", "add", "design_review", "human-advocate", "approve")
	tr.run("", "gate", "design_review", "pass", "--note", "approved")
	// US-117: the block's finding holds the verification gate until it is
	// closed. The closing is out of the transcript, which is about the staffing.
	mustRun(t, "finding", "close", "design_review", "architect", "F-1", "--fixed")

	writeFile(t, root, "internal/invoice.go", "package internal\n\nfunc Invoice() {}\n")
	tr.run("", "gate", "implementation", "pass", "--note", "frozen tests green")
	tr.run("# Verification\n", "artifact", "write", "verification")
	tr.run("", "gate", "verification", "pass", "--note", "all commands green")
	tr.run("", "gate", "verifier_review", "pass")
	tr.run("# verifier\n", "review", "add", "verifier_review", "verifier", "approve")
	tr.run("", "gate", "verifier_review", "pass", "--note", "approved")

	// Gate 7: every listed reviewer is waited for, the advisory ones too.
	tr.run("# code-reviewer\n", "review", "add", "code_review", "code-reviewer", "approve")
	tr.run("", "gate", "code_review", "pass")
	tr.run("# security\n", "review", "add", "code_review", "security", "note")
	tr.run("# perf\n", "review", "add", "code_review", "perf", "approve")
	tr.run("", "gate", "code_review", "pass")
	tr.run("# human-advocate\n", "review", "add", "code_review", "human-advocate", "approve")
	tr.reads()
	tr.run("", "gate", "code_review", "pass", "--note", "approved")
	tr.run("", "cost", "add", "--usd", "1.25")

	// A hand-over to a person, and their answer.
	tr.run("", "escalate", "spec_unclear", "--message", "is a zero total refused too?")
	tr.reads()
	tr.run("", "approve", "US-001")
	tr.run("", "start")

	tr.run("", "gate", "commit", "pass", "--note", "not yet")
	commitEverything(t, root)
	tr.run("", "gate", "commit", "pass", "--note", "committed")
	tr.run("# Retro\n", "artifact", "write", "retro")
	tr.run("", "gate", "retro", "pass", "--note", "no deviations")
	tr.reads()
	tr.file(".sdlc/stories/US-001/gate-record.json")
	tr.run("", "stop")
	tr.reads()
	tr.run("", "ack", "--through", "HEAD")
	tr.run("", "log")
	return tr.out.String()
}

// stfGolden is one file under testdata/staffing-off.
func stfGolden(name string) string {
	return filepath.Join("testdata", "staffing-off", name)
}

// stfWithoutReviewPolicy is a transcript with what US-115 added taken out: this
// test is about the staffing, and US-115's own tests hold what it prints. The
// walk's one block carries a count, which the record, `review add` and `sdlc log`
// repeat; every project now has a policy, which init, `review list` and doctor
// name. In that order: the JSON first, as a line of it can hold the words that
// take out a line of prose.
func stfWithoutReviewPolicy(transcript string) string {
	for _, gone := range []*regexp.Regexp{
		regexp.MustCompile(`,\s*"review_counts":\s*\[[^\]]*\]`),
		regexp.MustCompile(`\{"name":"review policy"[^{}]*\},`),
		regexp.MustCompile(`,\s*"(important|nits)":\s*\d+`),
		regexp.MustCompile(`"(important|nits)":\s*\d+,\s*`),
		regexp.MustCompile(`,\s*"policy":\s*"[^"]*"`),
		regexp.MustCompile(`"policy":\s*"[^"]*",\s*`),
		regexp.MustCompile(`,"REVIEW\.md"`),
		// --important and --finding are in the walk's command line, which the
		// goldens have. A line about the block's finding is US-117's.
		regexp.MustCompile(`(?mi)^[^$\n].*(review policy|REVIEW\.md|\bimportant\b|\bfindings?\b|\bF-\d+\b|\bfixed\b).*\n`),
	} {
		transcript = gone.ReplaceAllString(transcript, "")
	}
	return transcript
}

// stfPauseKey is a JSON key of what US-133 added: pre_commit_pause in status,
// pre_commit_pause_paths in the configuration, and whatever the log calls the
// landing without a pause.
var stfPauseKey = regexp.MustCompile(`"[a-z_]*pause[a-z_]*":\s*`)

// stfWithoutCommitPause is a transcript with what US-133 added taken out: this
// test is about the staffing, and commitpause_us133_test.go holds what the
// pause prints. In that order: every value under a key that names the pause,
// with the comma that joined it to its object; every event of the kind US-133
// adds; then every line of prose about the pause, which in this walk, with no
// path listed, names it.
func stfWithoutCommitPause(transcript string) string {
	for from := 0; ; {
		loc := stfPauseKey.FindStringIndex(transcript[from:])
		if loc == nil {
			break
		}
		start, end := from+loc[0], stfJSONValueEnd(transcript, from+loc[1])
		trimmed := strings.TrimRight(transcript[:start], " \t\r\n")
		switch {
		case strings.HasSuffix(trimmed, ","):
			start = len(trimmed) - 1
		default:
			rest := strings.TrimLeft(transcript[end:], " \t\r\n")
			if strings.HasPrefix(rest, ",") {
				end = len(transcript) - len(rest) + 1
				end += len(transcript[end:]) - len(strings.TrimLeft(transcript[end:], " \t\r\n"))
			}
		}
		transcript = transcript[:start] + transcript[end:]
		from = start
	}
	for _, gone := range []*regexp.Regexp{
		regexp.MustCompile(`\{[^{}]*landed_without_pause[^{}]*\},\s*`),
		regexp.MustCompile(`,\s*\{[^{}]*landed_without_pause[^{}]*\}`),
		// With the blank line before it, where the pause is a block of its own.
		regexp.MustCompile(`(?mi)(^\n)?^[^$\n].*pause.*\n`),
	} {
		transcript = gone.ReplaceAllString(transcript, "")
	}
	return transcript
}

// stfFindingKey is a JSON key of what US-117 added: the findings of a review,
// and the referred findings status lists.
var stfFindingKey = regexp.MustCompile(`"(findings?|referred)[a-z_]*":\s*`)

// stfWithoutFindings is a transcript with every value under a key of US-117's
// taken out, with the comma that joined it to its object, and every event that
// names a finding: the walk's one block lists a finding, and a closing outside
// the transcript closes it. US-117's own tests hold what they print. A value
// holds brackets of its own, so it is read to its end rather than matched.
func stfWithoutFindings(transcript string) string {
	transcript = stfWithoutKeys(transcript, stfFindingKey)
	return regexp.MustCompile(`\{[^{}]*\bfindings?\b[^{}]*\},\s*`).ReplaceAllString(transcript, "")
}

// stfRunKey is a JSON key of what US-134 added to the record: the commands the
// implementation gate ran and the tree they ran on, and the runs of the freeze
// and the landing.
var (
	stfRunKey            = regexp.MustCompile(`"(commands|tree_hash)":\s*`)
	stfRecordRunKey      = regexp.MustCompile(`"(freeze_run|landing_run)":\s*`)
	stfImplementationKey = regexp.MustCompile(`"implementation":\s*\{`)
	stfTestFilesLine     = regexp.MustCompile(`(?m)^[ \t]*"test_files":[ \t]*"[^"\n]*",?[ \t]*\n`)
	stfLandedOnResult    = regexp.MustCompile(`(?mi)^.*(\bresults?\b.*<sha>|<sha>.*\bresults?\b).*\n`)
	// stfStatusCommands is the status's commands object, renamed to
	// stfStatusCommandsKey so that stfWithoutKeys takes it out alone.
	stfStatusCommands = regexp.MustCompile(`"commands":\s*\{\s*"current"`)
)

const stfStatusCommandsKey = "us134_status_commands"

// stfWithoutGateRuns is a transcript with what US-134 added taken out: this test
// is about the staffing, and US-134's own tests hold what it prints. The walk's
// implementation gate now runs the commands and records them with its tree; the
// freeze and the landing may record a run; the stop says in one line, naming the
// tree, that it landed on the recorded result; `sdlc status --json` gives the
// recorded results and whether they are the tree's as it is (AC-4), in a
// `commands` object that starts with `current`, which the configuration's
// `commands` never does; and init writes a narrow test command. A tree hash
// another gate records is kept: only the implementation gate's is the story's.
func stfWithoutGateRuns(transcript string) string {
	transcript = stfWithoutKeys(transcript, stfRecordRunKey)
	transcript = stfWithoutKeys(stfStatusCommands.ReplaceAllString(transcript, `"`+stfStatusCommandsKey+`":{"current"`),
		regexp.MustCompile(`"`+stfStatusCommandsKey+`":\s*`))
	for from := 0; ; {
		loc := stfImplementationKey.FindStringIndex(transcript[from:])
		if loc == nil {
			break
		}
		start := from + loc[1] - 1
		end := stfJSONValueEnd(transcript, start)
		inner := stfWithoutKeys(transcript[start:end], stfRunKey)
		transcript = transcript[:start] + inner + transcript[end:]
		from = start + len(inner)
	}
	transcript = stfTestFilesLine.ReplaceAllString(transcript, "")
	return stfLandedOnResult.ReplaceAllString(transcript, "")
}

// stfMaturityKey is a JSON key of what US-070 adds: the story's maturity on the
// record, in status, the staffing and the trace, the frozen test rows the first
// freeze records, the findings declined for maturity, and the done stories below
// production that status lists. stfMaturityLine is the line status and the
// staffing print of the maturity, with the blank line before it where it is a
// block of its own.
var (
	stfMaturityKey  = regexp.MustCompile(`"(maturity|frozen_test_rows|maturity_declines|below_production)":\s*`)
	stfMaturityLine = regexp.MustCompile(`(?m)(^\n)?^  maturity  (poc|mvp|production)\n`)
)

// stfWithoutMaturity is a transcript with what US-070 adds taken out: this test
// is about the staffing, and us070_test.go holds what the maturity prints. The
// walk's story is worked at production, so nothing else of US-070's is in it: no
// HARDENING.md, no decline for maturity and no story below production.
func stfWithoutMaturity(transcript string) string {
	return stfMaturityLine.ReplaceAllString(stfWithoutKeys(transcript, stfMaturityKey), "")
}

// stfRealRunKey is a JSON key of what US-137 adds: the real run a story's
// record keeps and the owed runs status and trace list.
var stfRealRunKey = regexp.MustCompile(`"(real_run|owed_runs)[a-z_]*":\s*`)

// stfWithoutUS137 is a transcript with what US-137 added taken out: this test
// is about the staffing, and us137_test.go and the sandbox's doctor golden
// hold what it prints. In that order: doctor's run command check in the JSON,
// with the comma that joined it to the next; its line and fix in prose; the
// members of stfRealRunKey; and a line of prose naming owed runs.
func stfWithoutUS137(transcript string) string {
	for _, gone := range []*regexp.Regexp{
		regexp.MustCompile(`\{"name":"run command"[^{}]*\},`),
		regexp.MustCompile(`,\{"name":"run command"[^{}]*\}`),
		regexp.MustCompile(`(?m)^  [a-z]+ +run command +.*\n(^ +fix: .*\n)?`),
	} {
		transcript = gone.ReplaceAllString(transcript, "")
	}
	transcript = stfWithoutKeys(transcript, stfRealRunKey)
	return regexp.MustCompile(`(?m)^[^$\n].*\bowed runs?\b.*\n`).ReplaceAllString(transcript, "")
}

// stfWithoutKeys is transcript with every value under a key that key matches
// taken out, with the comma that joined it to its object.
func stfWithoutKeys(transcript string, key *regexp.Regexp) string {
	for from := 0; ; {
		loc := key.FindStringIndex(transcript[from:])
		if loc == nil {
			break
		}
		start, end := from+loc[0], stfJSONValueEnd(transcript, from+loc[1])
		trimmed := strings.TrimRight(transcript[:start], " \t\r\n")
		switch {
		case strings.HasSuffix(trimmed, ","):
			start = len(trimmed) - 1
		default:
			rest := strings.TrimLeft(transcript[end:], " \t\r\n")
			if strings.HasPrefix(rest, ",") {
				end = len(transcript) - len(rest) + 1
				end += len(transcript[end:]) - len(strings.TrimLeft(transcript[end:], " \t\r\n"))
			}
		}
		transcript = transcript[:start] + transcript[end:]
		from = start
	}
	return transcript
}

// stfJSONValueEnd is where the JSON value that starts at from ends: past its
// closing bracket, string or word.
func stfJSONValueEnd(text string, from int) int {
	depth, inString := 0, false
	for i := from; i < len(text); i++ {
		c := text[i]
		switch {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
			if !inString && depth == 0 {
				return i + 1
			}
		case inString:
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
			if depth == 0 {
				return i + 1
			}
			if depth < 0 {
				return i
			}
		case depth == 0 && (c == ',' || c == '\n'):
			return i
		}
	}
	return len(text)
}

// teamOutOfTheFile takes the team section out of root's configuration, as a project
// from before the story has it.
func teamOutOfTheFile(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".sdlc", "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	delete(cfg, "team")
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAC2WithEveryDefaultEveryCommandPrintsWhatTheStaffingPrintedBeforeTheStory(t *testing.T) {
	t.Parallel()
	for _, form := range []struct {
		name, file   string
		json, noTeam bool
	}{
		{"AC_2 the section init wrote, in prose", "prose.golden", false, false},
		{"AC_2 the section init wrote, with --json", "json.golden", true, false},
		{"AC_2 no team section, in prose", "prose.golden", false, true},
		{"AC_2 no team section, with --json", "json.golden", true, true},
	} {
		t.Run(form.name, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile(stfGolden(form.file))
			if err != nil {
				t.Fatalf("the output the tool printed before the story is not there to compare with: %v", err)
			}
			got := stfWithoutMaturity(stfWithoutGateRuns(stfWithoutCommitPause(stfWithoutReviewPolicy(stfWithoutFindings(
				stfWithoutUS137(stfWithoutConfigComments(t, stfOffWalk(t, form.json, form.noTeam))))))))
			wanted := stfWithoutMaturity(stfWithoutGateRuns(stfWithoutCommitPause(stfWithoutReviewPolicy(stfWithoutFindings(
				stfWithoutUS137(stfWithoutConfigComments(t, string(want))))))))
			if got == wanted {
				return
			}
			gotLines, wantLines := strings.Split(got, "\n"), strings.Split(wanted, "\n")
			for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
				var g, w string
				if i < len(gotLines) {
					g = gotLines[i]
				}
				if i < len(wantLines) {
					w = wantLines[i]
				}
				if g != w {
					from := max(0, i-12)
					t.Fatalf("with every default the output changed at line %d of %s:\n got  %q\n want %q\n\nthe lines before it:\n%s",
						i+1, form.file, g, w, strings.Join(gotLines[from:i], "\n"))
				}
			}
		})
	}
}
