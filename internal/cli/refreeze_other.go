//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// ownedByMe reports whether the account running sdlc owns what info
// describes. The temporary directory is shared by every account here, so a
// leftover scratch tree another account made under this story's name is left
// alone rather than removed through.
func ownedByMe(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
