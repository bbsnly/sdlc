package cli

// US-137 AC-5, after the design review's red-team finding F-16: an owed run is
// keyed on the story having landed, not on the backlog saying done. A landed
// story that a gate puts back in progress, such as `gate retro pending
// --story`, while no checkout holds it, still owes its run; a story whose commit
// gate has passed but which a checkout still works, before `sdlc stop` lands
// it, owes none yet. The helpers are us137_test.go's.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
)

func TestUS137AC5ALandedStoryPutBackInProgressByAGateStillOwesItsRun(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	mustRun(t, "gate", "retro", "pending", "--story", "US-001", "--note", "the retro is written again")
	// The case is the one F-16 names only while the backlog says in progress:
	// a story still done is listed by the rule as it was before.
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusInProgress) {
		t.Fatalf("AC-5 US-001 is %q after gate retro pending --story, want %s", got, model.StatusInProgress)
	}
	us137Lists(t, "with landed US-001 put back in progress by gate retro pending", "US-001")

	const ran = "ran the landed story in a scratch repository"
	r := run(t, "approve", "US-001", "--ran", ran)
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("AC-5 sdlc approve US-001 --ran on a landed story put back in progress: exit %d\nstdout %q\nstderr %q",
			r.code, r.stdout, r.stderr)
	}
	if record := us137RecordBytes(t, root); !strings.Contains(record, ran) {
		t.Errorf("AC-5 the gate record does not keep what the person ran:\n%s", record)
	}
	us137Lists(t, "after the person recorded the run of the story put back in progress")
}

func TestUS137AC5ACommittedStoryACheckoutStillHoldsOwesNoRunYet(t *testing.T) {
	t.Parallel()
	root := walkedCopy(t, "US-137: US-001 through its commit gate with --real-run needed, the retro not passed", func(t *testing.T, root string) {
		t.Helper()
		gitProjectInitialisedAt(t, root)
		addStory(t, root)
		mustRun(t, "start", "US-001")
		// The retro's pass marks the story done, so the walk stops at the
		// commit gate: committed, in progress, and held by this checkout.
		for _, gate := range model.Gates {
			satisfy(t, root, gate)
			args := []string{"gate", string(gate), "pass", "--note", "reached by US-137's helper"}
			if gate == model.GateAnalysis {
				args = append(args, "--real-run", "needed")
			}
			mustRun(t, args...)
			if gate == model.GateCommit {
				break
			}
		}
	})
	chdir(t, root)
	if got := us137StoryStatus(t, root, "US-001"); got != string(model.StatusInProgress) {
		t.Fatalf("AC-5 US-001 is %q with its commit gate passed and no stop, want %s", got, model.StatusInProgress)
	}
	us137Lists(t, "with US-001 committed but still held by the checkout that works it")
	before := us137RecordBytes(t, root)
	r := run(t, "approve", "US-001", "--ran", "ran the work before it landed")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, us137Nothing) {
		t.Errorf("AC-5 D-8 --ran on a story still held: exit %d\nstdout %q\nstderr %q\nwant %s",
			r.code, r.stdout, r.stderr, us137Nothing)
	}
	if after := us137RecordBytes(t, root); after != before {
		t.Error("AC-5 D-8 the refused --ran changed the gate record")
	}
}

func TestUS137AC5RanOnAStoryTheBacklogDoesNotHaveIsRefused(t *testing.T) {
	t.Parallel()
	us137Landed(t, "needed")
	r := run(t, "approve", "NOPE-9", "--ran", "ran something")
	// The story lookup's own refusal: past it, the command would say NOPE-9 has
	// not landed (SDLC-E0035) and tell the person to land it.
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "NOPE-9") || !strings.Contains(r.stderr, "SDLC-E0009") {
		t.Errorf("AC-5 --ran on a story not in the backlog: exit %d\nstdout %q\nstderr %q\nwant exit 1 and SDLC-E0009 naming NOPE-9",
			r.code, r.stdout, r.stderr)
	}
	us137Lists(t, "after --ran was refused for a story not in the backlog", "US-001")
}

func TestUS137AC5RanOnAStoryWhoseRecordCannotBeReadIsRefusedAndTheRecordLeftAlone(t *testing.T) {
	t.Parallel()
	root := us137Landed(t, "needed")
	path := filepath.Join(root, ".sdlc", "stories", "US-001", "gate-record.json")
	const broken = "{ not a gate record"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	r := run(t, "approve", "US-001", "--ran", "ran it")
	// The record read's own refusal: past it, the command would say US-001 owes
	// no real run (SDLC-E0035), as if Gate 2 had recorded none.
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "SDLC-E0005") || !strings.Contains(r.stderr, "is not valid JSON") {
		t.Errorf("AC-5 --ran on a story whose record does not read: exit %d\nstdout %q\nstderr %q\nwant exit 1 and SDLC-E0005 saying the record is not valid JSON",
			r.code, r.stdout, r.stderr)
	}
	if got := us137RecordBytes(t, root); got != broken {
		t.Errorf("AC-5 the refused --ran rewrote the record:\n%s", got)
	}
}

// AC-2's "## Run" section is found by reading the document as Markdown: a
// heading inside a fenced block is not one, a fence closes only on a bare run
// of its own mark at least as long as the one that opened it, and an id is
// found only whole. Of the cases after test-reviewer-arbiter F-11, the first
// three failed against the code that kept only the first three characters of
// the opening fence; the fourth holds the fix to "at least as long". The F-16
// case failed against the code that took any line starting with three
// backticks for a fence.
func TestUS137AC2TheRunSectionIsReadAsMarkdown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		doc  string
		ids  []string
		want bool
	}{
		{"AC2 an id alone on its line", "## Run\nAC-1\n", []string{"AC-1"}, true},
		{"AC2 a heading inside a backtick fence is not one", "```\n## Run\nAC-1\n```\n", []string{"AC-1"}, false},
		{"AC2 a heading inside a tilde fence is not one", "~~~\n## Run\nAC-1\n~~~\n", []string{"AC-1"}, false},
		{"AC2 a fence of the other kind does not close one", "~~~\n```\n## Run\nAC-1\n", []string{"AC-1"}, false},
		{"AC2 a heading after a closed fence is one", "~~~\n```\n~~~\n## Run\nAC-1 ran\n", []string{"AC-1"}, true},
		{"AC2 a fence indented as code opens nothing", "    ```\n## Run\nAC-1 ran\n", []string{"AC-1"}, true},
		{"AC2 a heading indented as code is not one", "    ## Run\nAC-1 ran\n", []string{"AC-1"}, false},
		{"AC2 AC-1 is not found inside AC-10", "## Run\nAC-10 ran\n", []string{"AC-1"}, false},
		{"AC2 AC-1 is found after a longer id on its line", "## Run\nAC-1x and AC-1.\n", []string{"AC-1"}, true},
		{"AC2 an empty id names nothing", "## Run\nran it\n", []string{""}, false},
		{"AC2 an empty id is passed over", "## Run\nAC-2 ran\n", []string{"", "AC-2"}, true},
		{"AC2 a level-three heading stays inside the section", "## Run\n### detail\nAC-2 ran\n", []string{"AC-2"}, true},
		{"AC2 a level-two heading ends the section", "## Run\nran it\n## Next\nAC-1\n", []string{"AC-1"}, false},
		{"AC2 a bare level-one heading ends the section", "## Run\n#\nAC-1\n", []string{"AC-1"}, false},
		{"AC2 a heading with more words is not the section", "## Run notes\nAC-1\n", []string{"AC-1"}, false},
		{"AC2 a level-one heading with words ends the section", "## Run\n# Next part\nAC-1\n", []string{"AC-1"}, false},
		{"AC2 AC-1 is not found at the end of BAC-1", "## Run\nBAC-1 ran\n", []string{"AC-1"}, false},
		{"AC2 a document with CRLF endings", "## Run\r\nAC-1 ran\r\n", []string{"AC-1"}, true},
		{"AC2 F-11 a Run section after a four-backtick block holding a three-backtick line is found",
			"````\n```\n````\n## Run\nAC-1 ran\n", []string{"AC-1"}, true},
		{"AC2 F-11 a Run heading quoted in a four-backtick block after a three-backtick line is not one",
			"````\n```\n## Run\nAC-1 ran\n```\n````\n", []string{"AC-1"}, false},
		{"AC2 F-11 a fence line with an info string does not close one",
			"```\n```go\n## Run\nAC-1 ran\n```\n", []string{"AC-1"}, false},
		{"AC2 F-11 a longer run of the same mark closes one",
			"```\n## Run\n````\n## Run\nAC-1 ran\n", []string{"AC-1"}, true},
		{"AC2 F-16 inline code opening and closing on its line opens no fence",
			"```sdlc status``` printed this\n## Run\nAC-1 ran\n", []string{"AC-1"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := runNamesCriterion(c.doc, c.ids); got != c.want {
				t.Errorf("runNamesCriterion(%q, %q) = %v, want %v", c.doc, c.ids, got, c.want)
			}
		})
	}
}
