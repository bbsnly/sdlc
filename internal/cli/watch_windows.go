package cli

// mayBeWatched reports whether an fsmonitor daemon could be watching dir.
// Here its socket is a named pipe, which no file in the git directory shows,
// so git is asked every time: a watched directory cannot be removed.
func mayBeWatched(string) bool { return true }
