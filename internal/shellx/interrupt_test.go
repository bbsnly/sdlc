package shellx

// US-157 AC-2 and AC-3, with D-4 and D-5, architect F-2 and red-team F-4:
// sdlc's own handler interrupts the process through Interrupt, which stops the
// command Run started, waits for the main path to report it, gives the locks
// back and gives the status the process exits with, 128 plus the signal. The
// main path ends through Finished with the same status, and once interrupted,
// Run starts nothing more: a command made after StopAll took its snapshot
// would otherwise outlive the process that made it.
//
// The flag Interrupt sets lasts as long as the process, and nothing resets it
// (THREATS T12), so the row runs in a child: in this test binary it would make
// every later Run refuse. The child is this package's tests built again with
// one more file, irChildSource, laid over the package by go's -overlay, and
// started with irChildVar set, which TestMain answers. It calls Interrupt
// directly rather than being sent a signal, so it runs on Windows, macOS and
// Linux alike: on Windows it is the only row of AC-3.
//
// Interrupt, Interrupted, Finished and ErrInterrupted are PLAN.md's step 5,
// in interrupt.go. Only the overlaid file names them, so that this package
// keeps compiling and its other tests keep running until they exist; until
// then the child does not build, and the row fails saying so. Helpers carry
// an ir prefix, for interrupted.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	// irChildVar, set, has TestMain run irChild instead of the tests. It is
	// not an SDLC_ variable, which testenv would take away.
	irChildVar = "US157_SHELLX_CHILD"
	// irDirVar is the directory the child's commands run in.
	irDirVar = "US157_SHELLX_DIR"
	// irChildFile is the overlaid file's name in this package's directory,
	// which no file of the package has.
	irChildFile = "zz_us157_interrupt_child_test.go"
	// irPatience bounds the build of the child and its run. It is a deadline,
	// not a pause: nothing waits for it once the child has ended.
	irPatience = 5 * time.Minute
)

// irChild is the child's work, which the overlaid file sets; nil in a test
// binary built without it.
var irChild func() int

// irChildSource is the child. It starts a command that never ends of itself,
// through Command, InGroup and Run, in a goroutine that notes when Run has
// returned and then calls Finished(1). Once the command has said it started,
// on a pipe of the child's, it calls Interrupt(os.Interrupt, release), with a
// release that notes whether Run had returned by then. Then it tries a second
// command, which would leave a file, and says on stdout, a line each, what it
// saw. It exits with what Finished returned, as sdlc's main path does.
const irChildSource = `package shellx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
)

func init() { irChild = irInterruptedChild }

func irInterruptedChild() int {
	dir := os.Getenv(irDirVar)
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Println("error=" + err.Error())
		return 3
	}
	cmd, err := Command(context.Background(), dir, "echo started; exec tail -f /dev/null")
	if err != nil {
		fmt.Println("error=" + err.Error())
		return 3
	}
	InGroup(cmd)
	cmd.Stdout = w
	var ended atomic.Bool
	ran := make(chan error, 1)
	finished := make(chan int, 1)
	go func() {
		err := Run(cmd)
		ended.Store(true)
		_ = w.Close()
		ran <- err
		finished <- Finished(1)
	}()
	if _, err := bufio.NewReader(r).ReadString('\n'); err != nil {
		fmt.Println("error=the command did not say it had started: " + err.Error())
		return 3
	}
	released := make(chan bool, 1)
	code := Interrupt(os.Interrupt, func() { released <- ended.Load() })
	runErr := <-ran
	finishedCode := <-finished
	fmt.Printf("interrupt=%d\n", code)
	fmt.Printf("finished=%d\n", finishedCode)
	fmt.Printf("run-ended-of-itself=%t\n", runErr == nil)
	fmt.Printf("interrupted=%t\n", Interrupted())
	select {
	case after := <-released:
		fmt.Printf("released-after-the-command-ended=%t\n", after)
	default:
		fmt.Println("released-after-the-command-ended=never released")
	}
	second, err := Command(context.Background(), dir, "echo second > second")
	if err == nil {
		err = Run(second)
	}
	fmt.Printf("second-refused=%t\n", errors.Is(err, ErrInterrupted))
	fmt.Printf("second-started=%t\n", second != nil && second.Process != nil)
	_, statErr := os.Stat(filepath.Join(dir, "second"))
	fmt.Printf("second-ran=%t\n", statErr == nil)
	return finishedCode
}
`

// irBuilt is this package's test binary with irChildSource laid over it.
func irBuilt(ctx context.Context, t *testing.T) string {
	t.Helper()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is not on PATH, and the child is this package's tests built again")
	}
	pkg, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	source := filepath.Join(tmp, "child.go")
	if err := os.WriteFile(source, []byte(irChildSource), 0o600); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {filepath.Join(pkg, irChildFile): source}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(tmp, "shellx.test")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(ctx, goTool, "test", "-c", "-vet=off", "-overlay", overlayPath, "-o", binary, ".")
	build.Dir = pkg
	// Offline: everything the package needs is in the module cache the run
	// already built it from.
	build.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOPROXY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("AC-2 and AC-3 the child, this package's tests with the row's child laid over them, does not build "+
			"against shellx as it is; Interrupt, Interrupted, Finished and ErrInterrupted are PLAN.md's step 5: %v\n%s", err, out)
	}
	return binary
}

func TestAC2AC3AnInterruptedProcessStopsItsCommandStartsNoOtherAndExitsWithTheSignalsStatus(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("sh"); err != nil {
		if _, err := exec.LookPath("bash"); err != nil {
			t.Skip("neither sh nor bash is on PATH")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), irPatience)
	defer cancel()
	binary := irBuilt(ctx, t)

	work := t.TempDir()
	child := exec.CommandContext(ctx, binary, "-test.run=^$")
	child.Dir = work
	child.Env = append(os.Environ(), irChildVar+"=1", irDirVar+"="+work)
	var out bytes.Buffer
	child.Stdout, child.Stderr = &out, &out
	err := child.Run()
	code := 0
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		t.Fatalf("the child could not be run: %v\n%s", err, out.String())
	}
	said := map[string]string{}
	for line := range strings.SplitSeq(out.String(), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			said[key] = value
		}
	}
	if e, ok := said["error"]; ok {
		t.Fatalf("the child could not do its work: %s\n%s", e, out.String())
	}
	for _, c := range []struct{ key, want, why string }{
		{"run-ended-of-itself", "false", "AC-2 Run returned with the command not killed: the command never ends of itself"},
		{"interrupted", "true", "AC-3 with D-4 Interrupted() is not true once Interrupt has run"},
		{"second-refused", "true", "AC-2 with red-team F-4 a command run after the interrupt is not refused with ErrInterrupted"},
		{"second-started", "false", "AC-2 with red-team F-4 a command run after the interrupt was started"},
		{"second-ran", "false", "AC-2 with red-team F-4 a command run after the interrupt ran"},
		{"released-after-the-command-ended", "true", "AC-2 release, which gives the locks back, did not run after the command ended"},
		{"interrupt", "130", "AC-3 with D-5 Interrupt(os.Interrupt) did not return 128 plus the signal"},
		{"finished", "130", "AC-3 with D-5 Finished(1) on an interrupted process did not return 128 plus the signal"},
	} {
		if got := said[c.key]; got != c.want {
			t.Errorf("%s: %s=%q, want %q", c.why, c.key, got, c.want)
		}
	}
	if code != 130 {
		t.Errorf("AC-3 with D-5 the interrupted child exited %d, want 130, what Finished gave it", code)
	}
	if t.Failed() {
		t.Logf("the child said:\n%s", out.String())
	}
}
