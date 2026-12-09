package testenv

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// A fork takes ForkLock for writing, so a write lock that cannot be had is a
// process that cannot be started.
func TestNoProcessCanBeStartedWhileWithoutForksRuns(t *testing.T) {
	wrote := errors.New("what write returned")
	err := WithoutForks(func() error {
		if syscall.ForkLock.TryLock() {
			syscall.ForkLock.Unlock()
			t.Error("ForkLock could be taken for writing while write ran")
		}
		return wrote
	})
	if !errors.Is(err, wrote) {
		t.Errorf("WithoutForks returned %v, want what write returned", err)
	}
	if !syscall.ForkLock.TryLock() {
		t.Fatal("ForkLock is still held after WithoutForks returned")
	}
	syscall.ForkLock.Unlock()
}

func TestWriteExecutableWritesAFileItsOwnerCanRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shim")
	if err := WriteExecutable(path, []byte("#!/bin/sh\n")); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "#!/bin/sh\n" {
		t.Errorf("the file holds %q (%v)", body, err)
	}
	if runtime.GOOS == "windows" {
		return // Windows has no mode that says a file can be run.
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the file is not executable: %v (%v)", info.Mode(), err)
	}
}
