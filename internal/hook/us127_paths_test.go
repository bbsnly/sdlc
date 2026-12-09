package hook

// US-127 in units: what the hook makes of a sandbox's files (AC-1, AC-6) and
// of the trace a SubagentStop reads backwards (AC-7), at the edges the
// end-to-end rows do not reach.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/trace"
)

// us127Write writes body to path, making its directory.
func us127Write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// us127Unreadable makes path unreadable, or skips where a mode cannot do
// that.
func us127Unreadable(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a file's mode does not keep it from being read on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
}

func TestUS127AC1AHEADGitWouldReadARepositoryByIsTakenAsOneAndOtherTextIsNot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		body string
		want bool
	}{
		"a symbolic ref":           {"ref: refs/heads/main\n", true},
		"a SHA-1 object id":        {strings.Repeat("0a", 20) + "\n", true},
		"a SHA-256 object id":      {strings.Repeat("Fe", 32), true},
		"forty letters not hex":    {strings.Repeat("zz", 20), false},
		"a prototype's own HEAD":   {"the head of the queue\n", false},
		"an empty file":            {"", false},
		"a ref after white space":  {"  ref: refs/heads/x", true},
		"forty-one hex characters": {strings.Repeat("a", 41), false},
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_"))
		us127Write(t, p, tc.body)
		if got := gitHead(p); got != tc.want {
			t.Errorf("AC-1 a HEAD holding %s (%q) reads as git's: %v, want %v", name, tc.body, got, tc.want)
		}
	}
	if gitHead(filepath.Join(dir, "absent")) {
		t.Error("AC-1 a HEAD that is not there reads as git's")
	}
	if !gitHead(dir) {
		t.Error("AC-1 a HEAD that is a directory, which nothing can be sure of, does not read as git's")
	}
	locked := filepath.Join(dir, "locked")
	us127Write(t, locked, "the head of the queue\n")
	us127Unreadable(t, locked)
	if !gitHead(locked) {
		t.Error("AC-1 a HEAD that cannot be read, which nothing can be sure of, does not read as git's")
	}
}

func TestUS127AC1ASandboxConfigurationThatSetsAWorktreeOrIncludesAFileLeadsGitOut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for body, want := range map[string]bool{
		"[core]\n\tbare = false\n\tfsmonitor = false\n[user]\n\tname = x\n": false,
		"[core]\n\tworktree = /elsewhere\n":                                 true,
		"[core] worktree = /elsewhere\n":                                    true,
		"[CORE]\n\tWorkTree=/elsewhere\n":                                   true,
		"[remote \"x\"]\n\tworktree = /elsewhere\n":                         true,
		"[include]\n\tpath = other\n":                                       true,
		"[ includeIf \"gitdir:/x/\"]\n\tpath = other\n":                     true,
		"[core]\n\tworktrees = 2\n":                                         false,
	} {
		p := filepath.Join(dir, fmt.Sprintf("config-%d", len(body)), "config")
		us127Write(t, p, body)
		if got := configLeads(p); got != want {
			t.Errorf("AC-1 a sandbox configuration of %q leads git out: %v, want %v", body, got, want)
		}
	}
	if configLeads(filepath.Join(dir, "absent")) {
		t.Error("AC-1 a sandbox with no configuration file leads git out")
	}
	if !configLeads(dir) {
		t.Error("AC-1 a configuration that is a directory, which cannot be read line by line, does not lead git out")
	}
	locked := filepath.Join(dir, "locked")
	us127Write(t, locked, "[core]\n\tbare = false\n")
	us127Unreadable(t, locked)
	if !configLeads(locked) {
		t.Error("AC-1 a configuration that cannot be read does not lead git out")
	}
}

func TestUS127AC1ASandboxWhoseConfigurationLeadsGitOutIsNotExemptAndTheSessionIsToldOnce(t *testing.T) {
	t.Parallel()
	a := filepath.Join(t.TempDir(), "sdet")
	us127Write(t, filepath.Join(a, ".git", "config"), "[core]\n\tworktree = /elsewhere\n")
	clean := filepath.Join(t.TempDir(), "verifier")
	us127Write(t, filepath.Join(clean, ".git", "config"), "[core]\n\tbare = false\n")
	var told []string
	l := &landings{reconfig: map[string]bool{}, warn: func(s string) { told = append(told, s) }}
	for range 2 {
		if !l.reconfigured(a) {
			t.Error("AC-1 a sandbox whose .git/config sets a worktree is still exempt")
		}
	}
	if l.reconfigured(clean) {
		t.Error("AC-1 a sandbox whose .git/config leads nowhere is not exempt")
	}
	if len(told) != 1 || !strings.Contains(told[0], a) || !strings.Contains(told[0], "sdlc sandbox --agent sdet") {
		t.Errorf("AC-1 the session was told %q, want once, naming the sandbox and `sdlc sandbox --agent sdet`", told)
	}
}

func TestUS127AC1APathThroughAFileOrUnderANameNoAgentHasIsNotTheAgentsSandbox(t *testing.T) {
	t.Parallel()
	common := wtTempDir(t)
	root := filepath.Join(common, "sdlc", "sandboxes", "A-1")
	us127Write(t, filepath.Join(root, "sdet", "file.txt"), "a file\n")
	l := &landings{story: "A-1", common: common, candidates: []string{common}, reconfig: map[string]bool{}}
	if a, rel, ok := l.agentDir(filepath.Join(root, "sdet", "x", "y")); !ok || a != filepath.Join(root, "sdet") || rel != "x/y" {
		t.Errorf("AC-1 a path in the sdet's sandbox is in %q at %q (%v), want %q at x/y", a, rel, ok, filepath.Join(root, "sdet"))
	}
	for _, p := range []string{root, filepath.Join(root, "-sdet", "x"), filepath.Join(root, "..sdet", "x"), filepath.Join(common, "other")} {
		if a, _, ok := l.agentDir(p); ok {
			t.Errorf("AC-1 %s lies in an agent's sandbox, %s", p, a)
		}
	}
	if !plainPath(filepath.Join(root, "sdet"), []string{"x", "y"}) {
		t.Error("AC-1 a path not yet on disk in the sandbox is not plain")
	}
	if plainPath(filepath.Join(root, "sdet"), []string{"file.txt", "below"}) {
		t.Error("AC-1 a path below a file in the sandbox, which no Lstat can follow, is plain")
	}
}

func TestUS127AC1ARootThatIsNotOnDiskIsJudgedASandboxByItsSpelling(t *testing.T) {
	t.Parallel()
	gone := filepath.Join(t.TempDir(), "gone")
	for root, want := range map[string]bool{
		filepath.Join(gone, ".git", "sdlc", "sandboxes", "US-1", "sdet"):        true,
		filepath.Join(gone, ".git", "SDLC", "Sandboxes", "US-1", "sdet", "sub"): true,
		filepath.Join(gone, ".git", "sdlc", "sandboxes", "US-1"):                false,
		filepath.Join(gone, "sdlc", "other", "US-1", "sdet"):                    false,
	} {
		if got := sandboxShaped(root); got != want {
			t.Errorf("AC-1 %s, which is not on disk, is judged a sandbox: %v, want %v", root, got, want)
		}
	}
}

// us127FailingReader is a trace whose every read fails.
type us127FailingReader struct{}

func (us127FailingReader) ReadAt([]byte, int64) (int, error) {
	return 0, errors.New("the disk went away")
}

func TestUS127AC7TheBackwardReaderFindsTheNewestHandBackAcrossALineLongerThanABlock(t *testing.T) {
	t.Parallel()
	long := `{"kind":"shell","class":"` + strings.Repeat("x", 3*handBackBlock/2) + `"}`
	body := strings.Join([]string{
		`{"kind":"handback","agent_id":"a1","status":"blocked"}`,
		long,
		`{"kind":"handback","agent_id":"a1","status":"done"}`,
		long,
		`{"kind":"handback","agent_id":"b2","status":"blocked"}`,
	}, "\n") + "\n"
	r := bytes.NewReader([]byte(body))
	for id, want := range map[string]string{"a1": "done", "b2": "blocked", "c3": ""} {
		got, err := newestHandBack(r, int64(len(body)), id)
		if err != nil || got != want {
			t.Errorf("AC-7 the newest hand-back of %s across lines longer than a block is %q (%v), want %q", id, got, err, want)
		}
	}
	if got, err := newestHandBack(us127FailingReader{}, 10, "a1"); err == nil || got != "" {
		t.Errorf("AC-7 a trace that cannot be read gave %q and %v, want an error and no status", got, err)
	}
}

func TestUS127AC7ALineTheFastReadingIsNotSureOfIsReadAsTheForwardReaderReadsIt(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]int{
		`{"kind":"handback","agent_id":"a1","status":"done","n":1e3}`:   lineMatched,
		`{"kind":"handback","agent_id":"b2","status":"done","n":1e3}`:   lineOther,
		`{"kind":"handback","agent_id":"a1","status":"done","n":1e999}`: lineOther,
		`{"kind":"truncated","at":"x","n":1e3}`:                         lineTruncated,
		`{"kind":"shell","agent_id":"a1","n":1e3}`:                      lineOther,
		`{"kind":"handback","agent_id":"a1","status":"done"}`:           lineMatched,
	} {
		if got := handBackOf([]byte(line), "a1"); got != want {
			t.Errorf("AC-7 the hand-back reader made %d of %s for a1, want %d", got, line, want)
		}
	}
	if got := handBackStatusOf([]byte(`{"kind":"handback"`)); got != "" {
		t.Errorf("AC-7 a hand-back line that does not decode has the status %q, want none", got)
	}
	if got := handBackStatusOf([]byte(`{"kind":"handback","status":"later"}`)); got != "" {
		t.Errorf("AC-7 a hand-back with a status nobody knows has the status %q, want none", got)
	}
	for err, want := range map[error]string{
		trace.ErrNotOurs:                      "not one regular file",
		fmt.Errorf("x: %w", trace.ErrOutside): "outside the checkout",
		errors.New("the disk went away"):      "unreadable",
	} {
		if got := unreadTrace(err); got != want {
			t.Errorf("AC-7 a trace unread for %v is said to be %q, want %q", err, got, want)
		}
	}
}

func TestUS127AC1AC6AFileToolWriteByARelativePathIsAllowedOnlyWhereEveryReadingLandsInItsOwnSandbox(t *testing.T) {
	t.Parallel()
	l := swCheckouts(t)
	own := us127SandboxOf(t, l, "A-1")
	// From the story worktree, which is also the project, a path that climbs
	// into the own sandbox lands there read against either.
	climb := "../../../.git/sdlc/sandboxes/A-1/sdet/prototype.go"
	for _, tool := range []string{"Write", "Edit"} {
		input := map[string]any{"file_path": climb, "content": "package invoice\n",
			"old_string": "package invoice", "new_string": "package invoice // prototype"}
		if decision, rule := us127From(t, l.wt, l.wt, tool, input); decision == "deny" {
			t.Errorf("AC-1 a %s of %s from the story worktree, which lands in A-1's own sandbox, was refused by %s", tool, climb, rule)
		}
		// From the sandbox, the same words read against it land elsewhere.
		if decision, _ := us127From(t, own, l.wt, tool, input); decision != "deny" {
			t.Errorf("AC-1 a %s of %s from A-1's own sandbox, read against it outside every sandbox, was let through", tool, climb)
		}
	}
	// A relative path is read against the project as well as the sandbox, so
	// one that names the frozen test there is refused as it is from the
	// worktree, and so is one that names the loop's state.
	for _, rel := range []string{"invoice_test.go", ".sdlc/state/active"} {
		input := map[string]any{"file_path": rel, "content": "package invoice\n"}
		fromWorktree, wantRule := us127From(t, l.wt, l.wt, "Write", input)
		if fromWorktree != "deny" {
			t.Fatalf("AC-1 a Write of %s from the story worktree was not refused, so this row shows nothing", rel)
		}
		if decision, rule := us127From(t, own, l.wt, "Write", input); decision != "deny" || rule != wantRule {
			t.Errorf("AC-1 a Write of %s by a relative path from A-1's own sandbox was %q by %q, want refused by %s as from the worktree",
				rel, decision, rule, wantRule)
		}
	}
}

func TestUS127AC1AGitDirectoryLeadsIntoThisRepositoryOnlyWithAHEADAndACommondirThatNamesIt(t *testing.T) {
	t.Parallel()
	common := wtTempDir(t)
	l := &landings{candidates: []string{common}}
	dotgit := filepath.Join(t.TempDir(), "proto", ".git")
	us127Write(t, filepath.Join(dotgit, "commondir"), common+"\n")
	if l.commonOf(dotgit) {
		t.Error("AC-1 a .git with a commondir and no HEAD, which git does not read as a repository, leads into this one")
	}
	us127Write(t, filepath.Join(dotgit, "HEAD"), "ref: refs/heads/main\n")
	if !l.commonOf(dotgit) {
		t.Error("AC-1 a .git with a HEAD and a commondir naming this repository's does not lead into it")
	}
	us127Write(t, filepath.Join(dotgit, "commondir"), t.TempDir()+"\n")
	if l.commonOf(dotgit) {
		t.Error("AC-1 a .git whose commondir names another repository leads into this one")
	}
}
