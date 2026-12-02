package shellx

import (
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// interruption is the signal sdlc's own handler was sent, nil until it runs.
// Nothing else sets it and nothing takes it back: a command's exit status, its
// output or the environment can never make a failure read as an interruption
// (US-157 THREATS T12).
var interruption atomic.Pointer[os.Signal]

// finished is closed once the main path has said all it has to say.
var (
	finished     = make(chan struct{})
	finishedOnce sync.Once
)

// reportPatience bounds how long the handler waits for the main path to say
// what the command it stopped was cut short of (THREATS T10): a main path that
// hangs cannot keep the process, and with it the landing's lock, alive.
const reportPatience = 2 * time.Second

// Interrupted reports whether sdlc's own signal handler has run in this
// process. A landing reads a command that ended once it had as interrupted,
// and never as failed (US-157 AC-3).
func Interrupted() bool { return interruption.Load() != nil }

// Interrupt is what sdlc does when it is sent sig. It marks the process
// interrupted before anything is stopped, so that the command the stop ends is
// read as interrupted; stops every command, with all each started; where one
// was running, gives the main path up to reportPatience to say so, which
// without the wait raced the exit and lost; then lets the locks go with
// release, only once the commands are gone, so that another stop cannot take
// the landing's lock while they still run. It returns the status to exit with.
func Interrupt(sig os.Signal, release func()) int {
	interruption.Store(&sig)
	if stopAll() {
		select {
		case <-finished:
		case <-time.After(reportPatience):
		}
	}
	release()
	return signalStatus(sig)
}

// Finished is the main path's end, with the status it would exit with: where
// sdlc was interrupted, the signal's, so that whichever of the main path and
// the handler ends the process ends it the same way. The main path cannot end
// before the command it was running is gone: Wait returns only once the
// command's Cancel, which kills its group, has.
func Finished(code int) int {
	finishedOnce.Do(func() { close(finished) })
	if sig := interruption.Load(); sig != nil {
		return signalStatus(*sig)
	}
	return code
}

// signalStatus is the shell's status for a process sig ended: 128 plus its
// number.
func signalStatus(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 1
}
