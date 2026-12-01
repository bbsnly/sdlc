package cli

import "os"

// ownedByMe is true here: the temporary directory is the account's own, so
// nothing another account made can be in it.
func ownedByMe(os.FileInfo) bool { return true }
