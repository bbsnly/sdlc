package gitx

// US-127 AC-4: where the person's global git configuration sets
// core.fsmonitor=true, no git process sdlc runs starts a git fsmonitor--daemon,
// and neither the global configuration nor the repository's own is changed to
// get there. git has a built-in fsmonitor daemon on macOS and Windows only, so
// the rows skip elsewhere with that reason.
//
// The global configuration is the test's own file, named by GIT_CONFIG_GLOBAL
// for the length of the test (testenv points it at a file of the run's, never
// the person's). Not parallel: the variable is the process's. Every daemon a
// row may have started is stopped before the directory goes, whether the row
// passed or not.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// us127FsmonitorOn points git's global configuration at a file of the test's
// that turns fsmonitor on, and returns it. It first shows that this git, with
// that configuration, does start a daemon for a plain git status, and skips
// the row where it does not: a row that sees no daemon after sdlc's git would
// otherwise pass on a git that starts none at all.
func us127FsmonitorOn(t *testing.T) string {
	t.Helper()
	switch runtime.GOOS {
	case "darwin", "windows":
	default:
		t.Skipf("git has a built-in fsmonitor daemon on macOS and Windows only, not on %s", runtime.GOOS)
	}
	global := filepath.Join(t.TempDir(), "gitconfig")
	body := "[core]\n\tfsmonitor = true\n[maintenance]\n\tauto = false\n[gc]\n\tauto = 0\n" +
		"[user]\n\tname = Test\n\temail = t@example.com\n"
	if err := os.WriteFile(global, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	probe := us127Repository(t)
	cmd := exec.CommandContext(t.Context(), "git", "status", "--porcelain")
	cmd.Dir = probe
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if !us127Watched(t, probe) {
		t.Skip("this git starts no fsmonitor daemon even with core.fsmonitor=true, so AC-4 cannot be shown here")
	}
	return global
}

// us127Quiet is git run by the test itself, with fsmonitor off for the one
// call, so that nothing the test does starts a daemon sdlc would be blamed for.
func us127Quiet(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "core.fsmonitor="}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// us127Repository is a repository with a commit and a change not committed,
// made with fsmonitor off, whose daemon is stopped when the test ends.
func us127Repository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	t.Cleanup(func() {
		stop := exec.CommandContext(context.Background(), "git", "-c", "core.fsmonitor=", "fsmonitor--daemon", "stop")
		stop.Dir = root
		_ = stop.Run()
	})
	us127Quiet(t, root, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	us127Quiet(t, root, "add", "-A")
	us127Quiet(t, root, "commit", "--quiet", "-m", "first")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// us127Watched reports whether a fsmonitor daemon watches root.
func us127Watched(t *testing.T, root string) bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "-c", "core.fsmonitor=", "fsmonitor--daemon", "status")
	cmd.Dir = root
	return cmd.Run() == nil
}

func TestUS127AC4NoGitCallOfSdlcsStartsAFsmonitorDaemonWhereTheGlobalConfigurationTurnsItOn(t *testing.T) {
	global := us127FsmonitorOn(t)
	before, err := os.ReadFile(global)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for name, call := range map[string]func(root string) error{
		"Clean":    func(root string) error { _, err := Clean(ctx, root); return err },
		"Changes":  func(root string) error { _, err := Changes(ctx, root); return err },
		"Touched":  func(root string) error { _, err := Touched(ctx, root); return err },
		"TreeHash": func(root string) error { _, err := TreeHash(ctx, root); return err },
		"Head":     func(root string) error { _, err := Head(ctx, root); return err },
	} {
		root := us127Repository(t)
		local, err := os.ReadFile(filepath.Join(root, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		if err := call(root); err != nil {
			t.Fatalf("AC-4 %s: %v", name, err)
		}
		if us127Watched(t, root) {
			t.Errorf("AC-4 %s started a git fsmonitor--daemon in %s", name, root)
		}
		if after, _ := os.ReadFile(filepath.Join(root, ".git", "config")); !bytes.Equal(after, local) {
			t.Errorf("AC-4 %s changed the repository's own configuration:\n%s", name, after)
		}
	}
	if after, _ := os.ReadFile(global); !bytes.Equal(after, before) {
		t.Errorf("AC-4 the global configuration was changed:\n%s", after)
	}
}

func TestUS127AC4MakingAStoryWorktreeStartsNoFsmonitorDaemonInEitherCheckout(t *testing.T) {
	us127FsmonitorOn(t)
	root := us127Repository(t)
	us127Quiet(t, root, "add", "-A")
	us127Quiet(t, root, "commit", "--quiet", "-m", "second")
	wt := filepath.Join(root, ".sdlc", "worktrees", "US-001")
	t.Cleanup(func() {
		stop := exec.CommandContext(context.Background(), "git", "-c", "core.fsmonitor=", "fsmonitor--daemon", "stop")
		stop.Dir = wt
		_ = stop.Run()
	})
	if err := AddWorktree(context.Background(), root, wt, "story/US-001", "main"); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, wt} {
		if us127Watched(t, dir) {
			t.Errorf("AC-4 adding the story's worktree started a git fsmonitor--daemon in %s", dir)
		}
	}
	if err := RemoveWorktree(context.Background(), root, wt, "story/US-001"); err != nil {
		t.Fatal(err)
	}
	if us127Watched(t, root) {
		t.Errorf("AC-4 removing the story's worktree started a git fsmonitor--daemon in %s", root)
	}
}
