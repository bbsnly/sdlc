package testenv

import (
	"os"
	"syscall"
)

// WriteExecutable is os.WriteFile for a file a test is going to run, or have a
// program it starts run. A process forked while the file is open for writing
// inherits the descriptor and holds it until it execs, and until then Linux
// refuses to run the file: a parallel end-to-end test failed with
// "fork/exec .../sdlc: text file busy" (golang/go#22315).
func WriteExecutable(path string, body []byte) error {
	return WithoutForks(func() error {
		return os.WriteFile(path, body, 0o755) //nolint:gosec // the file is there to be run
	})
}

// WithoutForks calls write while this process can start no other, for what
// WriteExecutable does not cover, such as copying a tree of scripts. write must
// not start a process itself: it would wait for itself.
func WithoutForks(write func() error) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return write()
}
