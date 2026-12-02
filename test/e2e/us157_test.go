// US-157 end to end: a stop killed while its second command runs. The
// session works a story through every gate, another story moves trunk, and
// the session stops it: the stop puts the story onto trunk and runs its
// commands, cheapest first (AC-4). While lint, the second, runs, sdlc is sent
// a signal. The command and the process it started go with it, and the
// landing lock is given back (AC-2); the stop exits as interrupted, with a
// code and fix that say to stop again and not to rework the story (AC-3).
// The next stop does not run fmt_check again, which passed on this tree,
// says so in one line, and lands (AC-1, AC-5).
//
// Each catchable signal is its own story: Ctrl+C, a request to terminate,
// and the terminal closing. A stop killed outright on macOS or Linux leaves
// its commands running and its lock to go stale, and that is documented, not
// tested (D-10). Windows skips: a test cannot send a console control event to
// the stop, and AC-2 there is held by internal/shellx's tests of the job
// object (D-9).
//
// The commands are the project's own and do what the test's environment
// asks of them: say they ran, into US157_RAN, and in lint, start a child that
// writes its pid to the named pipe US157_HOLD and holds it open for as long
// as it lives, so that its end is seen without a clock. The implementation
// gate runs them with neither set. Helpers carry an itr prefix, for
// interrupted.

package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// itrCode is the code of a landing interrupted by a signal to sdlc (D-3).
const itrCode = "SDLC-E0098"

// itrOrder is AC-4's order.
var itrOrder = []string{"fmt_check", "lint", "build", "test", "coverage", "mutation"}

// itrPatience bounds every wait here. It is a deadline, not a pause: nothing
// waits for it once what is waited for has happened.
const itrPatience = 2 * time.Minute

// itrCommands is each landing command saying it ran, where the test asks,
// and lint holding the test's pipe through a child, where the test asks.
func itrCommands() map[string]string {
	said := func(key string) string { return `[ -z "${US157_RAN-}" ] || echo ` + key + ` >> "$US157_RAN"` }
	commands := map[string]string{}
	for _, key := range itrOrder {
		commands[key] = said(key)
	}
	commands["lint"] += `; if [ -n "${US157_HOLD-}" ]; then sh -c 'echo $$; exec tail -f /dev/null' > "$US157_HOLD" 2>&1 & wait; fi; exit 0`
	commands["coverage"] += "; echo 100"
	commands["mutation"] += "; echo 100"
	return commands
}

// itrRepository is storyRepository with the loop's state ignored, itrCommands
// committed, and a committer, which the stop's replay of the story needs.
func itrRepository(t *testing.T, binary string) checkout {
	t.Helper()
	main := storyRepository(t, binary, spec{id: "US-001", priority: 1})
	git(t, main.dir, "rm", "-r", "--cached", "--quiet", "--ignore-unmatch", "--", ".sdlc/state")
	writeFile(t, filepath.Join(main.dir, ".gitignore"), "/.sdlc/state/\n")
	for key, command := range itrCommands() {
		setConfig(t, main.dir, "commands", key, command)
	}
	git(t, main.dir, "config", "user.email", "t@example.com")
	git(t, main.dir, "config", "user.name", "Test")
	commitEverything(t, main.dir, "ignore the loop's state, and commands that say they ran")
	return main
}

// itrRan is the keys of the commands that said they ran into path, in order.
func itrRan(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

// itrHeld is a reader of the named pipe at path: the pid of the child that
// opened it, once it has said it, and gone, closed once every process that
// held it has ended.
func itrHeld(t *testing.T, path string) (said <-chan string, gone <-chan struct{}) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "mkfifo", path).CombinedOutput(); err != nil {
		t.Skipf("no named pipe can be made here: %v\n%s", err, out)
	}
	line := make(chan string, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		f, err := os.Open(path)
		if err != nil {
			line <- ""
			return
		}
		defer func() { _ = f.Close() }()
		r := bufio.NewReader(f)
		first, err := r.ReadString('\n')
		if err != nil {
			line <- ""
			return
		}
		line <- strings.TrimSpace(first)
		_, _ = io.Copy(io.Discard, r)
	}()
	return line, ended
}

// AC-2, AC-3, AC-4 and AC-5: a stop killed during its second command by each
// signal sdlc can catch takes the command and its child down, gives the
// landing lock back and says it was interrupted; the next stop skips the
// first command, which passed on this tree, says so in one line, and lands.
func TestAC2AC3AC5AStopKilledDuringItsSecondCommandTakesItDownAndTheNextSkipsTheFirstAndLands(t *testing.T) {
	parallel(t)
	if runtime.GOOS == "windows" {
		t.Skip("a test cannot send a console control event to the stop on Windows, and the child is a POSIX background job; " +
			"internal/shellx's job object tests hold AC-2 there (D-9)")
	}
	skipWithoutTheLauncher(t)
	binary := build(t)
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run("AC-5 "+sig.String(), func(t *testing.T) {
			parallel(t)
			main := itrRepository(t, binary)
			s := ontoBegun(t, binary, main, sessionFirst, "US-001")
			s.worked()
			writeFile(t, filepath.Join(main.dir, "CHANGES.md"), "another story's work\n")
			git(t, main.dir, "add", "--", "CHANGES.md")
			git(t, main.dir, "commit", "--quiet", "-m", "another story lands")
			moved := landTrunk(t, main)

			dir := scratch(t)
			pipe := filepath.Join(dir, "held")
			said, gone := itrHeld(t, pipe)
			first := filepath.Join(dir, "first")
			s.do("", "Bash", running(s.at.in(s.tree, "sdlc stop")))
			cmd := s.here().command(t, "", "stop")
			cmd.Env = append(cmd.Env, "US157_RAN="+first, "US157_HOLD="+pipe)
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()

			guard := time.After(itrPatience)
			select {
			case line := <-said:
				pid, err := strconv.Atoi(line)
				if err != nil {
					t.Fatalf("lint's child did not say its process id: %q\n%s", line, out.String())
				}
				t.Cleanup(func() {
					if p, err := os.FindProcess(pid); err == nil {
						_ = p.Kill()
					}
				})
			case err := <-waited:
				t.Fatalf("sdlc stop ended before lint's child had started: %v\n%s", err, out.String())
			case <-guard:
				t.Fatalf("lint's child did not start:\n%s", out.String())
			}
			if got := itrRan(t, first); !slices.Equal(got, itrOrder[:2]) {
				t.Errorf("AC-4 and AC-5 the stop ran %q before it was killed, want %q: lint is its second command", got, itrOrder[:2])
			}

			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			var exit *exec.ExitError
			select {
			case err := <-waited:
				if !errors.As(err, &exit) {
					t.Fatalf("sdlc stop did not exit with a status after %s: %v\n%s", sig, err, out.String())
				}
			case <-guard:
				t.Fatalf("sdlc stop did not end after %s:\n%s", sig, out.String())
			}
			select {
			case <-gone:
			case <-guard:
				t.Errorf("AC-2 after %s, a process the stop's command started is still running", sig)
			}
			printed := out.String()
			if got, want := exit.ExitCode(), 128+int(sig); got != want {
				t.Errorf("AC-3 with D-5 the stop interrupted by %s exited %d, want %d", sig, got, want)
			}
			if !strings.Contains(printed, itrCode) {
				t.Errorf("AC-3 the stop interrupted by %s does not say %s", sig, itrCode)
			}
			if !regexp.MustCompile(`"sdlc stop"[^\n]*again|again[^\n]*"sdlc stop"`).MatchString(printed) {
				t.Errorf("AC-3 the stop interrupted by %s does not say to run \"sdlc stop\" again", sig)
			}
			for _, not := range []string{"gate implementation fail", "SDLC-E0055"} {
				if strings.Contains(printed, not) {
					t.Errorf("AC-3 the stop interrupted by %s says %q, the advice for a command that failed", sig, not)
				}
			}
			if t.Failed() {
				t.Logf("the stop interrupted by %s printed:\n%s", sig, printed)
			}
			if got := landTrunk(t, main); got != moved {
				t.Fatalf("trunk moved to %s though the stop was interrupted", got)
			}

			next := filepath.Join(dir, "next")
			again := s.here().command(t, "", "stop")
			again.Env = append(again.Env, "US157_RAN="+next)
			var stdout, stderr bytes.Buffer
			again.Stdout, again.Stderr = &stdout, &stderr
			if err := again.Run(); err != nil {
				t.Fatalf("AC-5 the stop after the interrupted one did not land the story: %v\n%s%s", err, stdout.String(), stderr.String())
			}
			if strings.Contains(stderr.String(), "left the landing lock") {
				t.Errorf("AC-2 the stop after the interrupted one found the landing lock left behind:\n%s", stderr.String())
			}
			if got := itrRan(t, next); !slices.Equal(got, itrOrder[1:]) {
				t.Errorf("AC-1 and AC-5 the next stop ran %q, want %q: fmt_check passed on this tree", got, itrOrder[1:])
			}
			var about []string
			for line := range strings.SplitSeq(stderr.String(), "\n") {
				if regexp.MustCompile(`\bcommands\.fmt_check\b`).MatchString(line) {
					about = append(about, line)
				}
			}
			if len(about) != 1 || strings.Contains(about[0], "running commands.") {
				t.Errorf("AC-1 the next stop said %q about commands.fmt_check, want one line saying it was not run again:\n%s", about, stderr.String())
			}
			if got := landTrunk(t, main); got == moved || !ontoHolds(t, main, s.source) {
				t.Errorf("AC-5 trunk is at %s after the next stop, without the story's %s: it did not land", got, s.source)
			}
		})
	}
}
