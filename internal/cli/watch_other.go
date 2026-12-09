//go:build !windows

package cli

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/bbsnly/sdlc/internal/gitx"
)

// mayBeWatched reports whether an fsmonitor daemon could be watching dir: the
// daemon keeps its socket in the checkout's git directory. Only then does
// stopWatching start git, so a landing on a machine with no daemon starts no
// git process it did not start before (US-129's caps). A git directory that
// is network-mounted has its daemon's socket elsewhere, and that daemon is
// not stopped here.
func mayBeWatched(dir string) bool {
	gitDir, _, err := gitx.GitDirOf(dir)
	if err != nil {
		return true
	}
	info, err := os.Lstat(filepath.Join(gitDir, "fsmonitor--daemon.ipc"))
	return err == nil && info.Mode()&fs.ModeSocket != 0
}
