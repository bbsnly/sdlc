package cli

// US-127 AC-3: a command that removes a sandbox, or a worktree of the story it
// removes, first stops any git fsmonitor daemon watching it. A daemon that
// cannot be stopped is reported through internal/logging, and does not change
// the outcome. D-14 settles how: `git fsmonitor--daemon stop` run there, with
// fsmonitor off; where it fails, the failure is logged and the directory is
// removed anyway.
//
// The daemon in each row is the test's own child, `git fsmonitor--daemon run`
// in the directory, so the test knows when it exits. On macOS a daemon also
// exits once the directory it watches is removed (seen while writing these
// rows), so its exit alone cannot tell a stop from a removal. There the rows
// also put a git first on PATH that records every `fsmonitor--daemon stop`,
// where it ran and how it exited, and then runs the real git. A stop that
// exits 0 stopped a running daemon: git exits 128 where none is running. On
// Windows a directory a daemon watches cannot be removed at all (THREATS D-4),
// so the directory being gone shows the stop, and the recording git, a POSIX
// script, is not used.
//
// git has a built-in fsmonitor daemon on macOS and Windows only, so the rows
// skip elsewhere with that reason. Not parallel: PATH and the default logger
// are the process's.

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/testenv"
)

// us127DaemonPlatform skips a row where git has no fsmonitor daemon, and
// returns the git these rows run themselves, found before any row puts its
// own first on PATH.
func us127DaemonPlatform(t *testing.T) string {
	t.Helper()
	switch runtime.GOOS {
	case "darwin", "windows":
	default:
		t.Skipf("git has a built-in fsmonitor daemon on macOS and Windows only, not on %s", runtime.GOOS)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	return git
}

// us127Watching reports whether a fsmonitor daemon watches dir.
func us127Watching(t *testing.T, git, dir string) bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), git, "-c", "core.fsmonitor=", "fsmonitor--daemon", "status")
	cmd.Dir = dir
	return cmd.Run() == nil
}

// us127DaemonIn starts a fsmonitor daemon watching dir as the test's own
// child, waits until it answers, and returns a channel closed when it exits.
// The row is skipped where this git starts none. Whatever is still running
// when the test ends is killed.
func us127DaemonIn(t *testing.T, git, dir string) <-chan struct{} {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), git, "-c", "core.fsmonitor=false", "fsmonitor--daemon", "run")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatalf("git fsmonitor--daemon run in %s: %v", dir, err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			_ = cmd.Process.Kill()
			<-done
		}
	})
	// Bounded by tries, not by time: each try is a git process.
	for range 500 {
		select {
		case <-done:
			t.Skipf("this git's fsmonitor daemon exited before it watched %s, so AC-3's stop cannot be shown here", dir)
		default:
		}
		if us127Watching(t, git, dir) {
			return done
		}
	}
	t.Skipf("no fsmonitor daemon came to watch %s, so AC-3's stop cannot be shown here", dir)
	return nil
}

// us127Exits holds the daemon behind done to having exited by the time the
// command that removed its directory returned. The wait is a bound on a
// failure, not a pause: a stopped daemon has already exited.
func us127Exits(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Errorf("%s: the fsmonitor daemon watching it is still running", what)
	}
}

// us127Recorder puts a git first on PATH that records each
// `fsmonitor--daemon stop` it is given, as the exit code, the directory it
// ran in and its arguments, one line each, and returns the record. Where fail
// is set, that git refuses the stop and exits 1 without running it; every
// other git command goes to the real git.
func us127Recorder(t *testing.T, git string, fail bool) string {
	t.Helper()
	bin := t.TempDir()
	record := filepath.Join(t.TempDir(), "stops")
	stop := fmt.Sprintf("'%s' \"$@\"; code=$?", git)
	if fail {
		stop = "echo 'fatal: the test does not let this daemon be stopped' >&2; code=1"
	}
	script := fmt.Sprintf("#!/bin/sh\ncase \"$*\" in\n*fsmonitor--daemon*stop*)\n\t%s\n"+
		"\tprintf '%%s\\t%%s\\t%%s\\n' \"$code\" \"$(pwd -P)\" \"$*\" >> '%s'\n\texit \"$code\" ;;\nesac\nexec '%s' \"$@\"\n",
		stop, record, git)
	if err := testenv.WriteExecutable(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

// us127StoppedIn reports whether the record holds a stop that worked in dir,
// whether run there or pointed at it.
func us127StoppedIn(t *testing.T, record, dir string) bool {
	t.Helper()
	resolved := dir
	if r, err := filepath.EvalSymlinks(filepath.Dir(dir)); err == nil {
		resolved = filepath.Join(r, filepath.Base(dir))
	}
	for line := range strings.Lines(string(us127Bytes(t, record))) {
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), "\t", 3)
		if len(fields) != 3 || fields[0] != "0" {
			continue
		}
		if config.SamePath(fields[1], dir) || fields[1] == resolved ||
			strings.Contains(fields[2], dir) || strings.Contains(fields[2], resolved) {
			return true
		}
	}
	return false
}

// us127Stops holds each directory to being gone, its daemon to having exited,
// and, where the record is kept, to a stop that worked having run there first.
func us127Stops(t *testing.T, after, record string, dirs []string, done []<-chan struct{}) {
	t.Helper()
	for i, dir := range dirs {
		us127Exits(t, after+": "+dir, done[i])
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("AC-3 %s: %s is still there", after, dir)
		}
		if record != "" && !us127StoppedIn(t, record, dir) {
			t.Errorf("AC-3 %s: %s was removed without the daemon watching it being stopped first "+
				"(no `git fsmonitor--daemon stop` there that stopped one):\n%s", after, dir, us127Bytes(t, record))
		}
	}
}

func TestUS127AC3ReleaseStopsTheDaemonWatchingEachSandboxBeforeItRemovesIt(t *testing.T) {
	git := us127DaemonPlatform(t)
	main := us127Released(t)
	boxes := []string{us127Place(t, main, "US-001", "sdet"), us127Place(t, main, "US-001", "verifier")}
	var done []<-chan struct{}
	for _, box := range boxes {
		done = append(done, us127DaemonIn(t, git, box))
	}
	record := ""
	if runtime.GOOS != "windows" {
		record = us127Recorder(t, git, false)
	}
	if r := wtRun(t, main, "", "", "release", "US-001", "--reason", "taken up elsewhere"); r.code != 0 {
		t.Fatalf("AC-3 release exited %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
	us127Stops(t, "after sdlc release", record, boxes, done)
}

func TestUS127AC3TheLandingStopsTheDaemonsWatchingTheSandboxAndTheWorktreeBeforeItRemovesThem(t *testing.T) {
	git := us127DaemonPlatform(t)
	main, wt, _ := ldWalkedFrom(t, ldWalk{finished: true, bookkept: true})
	sandbox := us127Sandbox(t, wt, ldSession, "--agent", "sdet")
	dirs := []string{sandbox, wt}
	done := []<-chan struct{}{us127DaemonIn(t, git, sandbox), us127DaemonIn(t, git, wt)}
	record := ""
	if runtime.GOOS != "windows" {
		record = us127Recorder(t, git, false)
	}
	ldLanded(t, main, wt, swRev(t, wt, "HEAD"))
	us127Stops(t, "after the landing", record, dirs, done)
}

// A stop that fails is logged, the sandbox is removed anyway (D-14), and what
// release prints and how it exits are what they are where the stop works.
func TestUS127AC3ADaemonThatCannotBeStoppedIsLoggedAndChangesNothingReleasePrints(t *testing.T) {
	git := us127DaemonPlatform(t)
	if runtime.GOOS == "windows" {
		t.Skip("the git that refuses the stop is a POSIX shell script put first on PATH, and on Windows " +
			"a directory whose daemon was not stopped cannot be removed: " +
			"TestUS127AC3ReleaseStopsTheDaemonWatchingEachSandboxBeforeItRemovesIt holds the stop there")
	}
	release := func(fail bool) (main string, r result, log string) {
		main = us127Released(t)
		us127DaemonIn(t, git, us127Place(t, main, "US-001", "sdet"))
		us127Recorder(t, git, fail)
		var caught bytes.Buffer
		was := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&caught, &slog.HandlerOptions{Level: slog.LevelInfo})))
		r = wtRun(t, main, "", "", "release", "US-001", "--reason", "taken up elsewhere")
		slog.SetDefault(was)
		return main, r, caught.String()
	}
	stoppedMain, stopped, _ := release(false)
	failedMain, failed, log := release(true)

	if stopped.code != 0 || failed.code != 0 {
		t.Fatalf("AC-3 release exited %d where the daemon was stopped and %d where it could not be:\n%s%s",
			stopped.code, failed.code, failed.stdout, failed.stderr)
	}
	if got, want := strings.ReplaceAll(failed.stdout, failedMain, "<main>"), strings.ReplaceAll(stopped.stdout, stoppedMain, "<main>"); got != want {
		t.Errorf("AC-3 a daemon that could not be stopped changed what release printed:\n%s\nwant\n%s", got, want)
	}
	sandbox := us127Place(t, failedMain, "US-001", "sdet")
	if !strings.Contains(log, sandbox) && !strings.Contains(log, filepath.ToSlash(sandbox)) || !strings.Contains(log, "fsmonitor") {
		t.Errorf("AC-3 the daemon that could not be stopped in %s is not in what release logged:\n%s", sandbox, log)
	}
	for _, dir := range []string{sandbox, us127Place(t, failedMain, "US-001", "verifier")} {
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("AC-3 D-14 %s was not removed after the stop failed", dir)
		}
	}
	if _, err := os.Stat(us127Place(t, failedMain, "US-002", "sdet")); err != nil {
		t.Errorf("AC-3 a release whose stop failed removed another story's sandbox: %v", err)
	}
}
