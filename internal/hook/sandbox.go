package hook

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/pathrules"
	"github.com/bbsnly/sdlc/internal/shellpolicy"
	"github.com/bbsnly/sdlc/internal/store"
)

// The held story's own sandboxes (US-127, D-12, D-13). A sandbox lies inside
// the main checkout's .git, at <common>/sdlc/sandboxes/<ID>/<agent>, where
// every write is refused as another checkout's git directory. An agent works
// in its sandbox, so a path that lands in one of the held story's, A, lands
// as nothing: the agent's workspace. The exemption is a hole in what guards
// the main checkout's .git, so it is judged by where a path lands and by
// where git's repository resolves, never by how the path is spelt, and
// anything in A that could lead git out of it takes the exemption away.

// sandboxRoot is the held story's sandboxes, resolved once in a call, or ""
// where they cannot be: nothing is then exempt.
func (l *landings) sandboxRoot() string {
	if l.ownSandboxes == nil {
		root := ""
		if l.story != "" && l.common != "" {
			if resolved, err := filepath.EvalSymlinks(filepath.Join(l.common, filepath.FromSlash(store.SandboxesRel), l.story)); err == nil {
				root = resolved
			}
		}
		l.ownSandboxes = &root
	}
	return *l.ownSandboxes
}

// agentDir is A, the agent's sandbox of the held story that abs lies at or
// under, and the rest of abs below it, slash-separated and "." for A itself.
func (l *landings) agentDir(abs string) (a, rel string, ok bool) {
	if l.story == "" {
		return "", "", false
	}
	// Asked only of a path in the repository's git directory, so that every
	// other word costs nothing.
	under := false
	for _, c := range l.candidates {
		if _, inside := pathrules.Within(c, abs); inside {
			under = true
		}
	}
	root := ""
	if under {
		root = l.sandboxRoot()
	}
	if root == "" {
		return "", "", false
	}
	below, inside := pathrules.Within(root, abs)
	if !inside || below == "." {
		return "", "", false
	}
	agent, rest, _ := strings.Cut(below, "/")
	if store.CheckID(agent) != nil {
		return "", "", false
	}
	if rest == "" {
		rest = "."
	}
	return filepath.Join(root, agent), rest, true
}

// sandboxed is where abs lands, and true, where it lies in the held story's
// own sandbox for an agent: nothing, or the sandbox's own git directory. It
// is false where abs lands as it always has (PLAN 12.2).
func (l *landings) sandboxed(abs string) ([]shellpolicy.Landing, bool) {
	a, rel, ok := l.agentDir(abs)
	if !ok || l.reconfigured(a) {
		return nil, false
	}
	parts := strings.Split(rel, "/")
	// A's own git directory has to be a directory of its own, whose
	// commondir, where it has one, does not lead into this repository.
	if !plainPath(a, parts) || !plainDirectory(filepath.Join(a, ".git")) || l.belongs(a) {
		return nil, false
	}
	if pathrules.Fold(parts[0]) == ".git" {
		// The sandbox's own git directory: refused to the hand as any
		// landing is, and not another checkout to git.
		var out []shellpolicy.Landing
		for _, c := range l.candidates {
			if r, inside := pathrules.Within(c, abs); inside {
				out = append(out, shellpolicy.Landing{Rel: path.Join(".git", r), SandboxGit: true})
			}
		}
		return out, true
	}
	return nil, l.ownGitOnly(abs, a)
}

// plainPath reports whether nothing from a down along parts, as far as it is
// on disk, is a link or anything but a directory or a file: a junction on
// Windows reads as irregular, and Go does not follow it as a link.
func plainPath(a string, parts []string) bool {
	p := a
	for i := -1; i < len(parts); i++ {
		if i >= 0 {
			if parts[i] == "." {
				continue
			}
			p = filepath.Join(p, parts[i])
		}
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return true
		}
		if err != nil || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return false
		}
	}
	return true
}

// ownGitOnly reports whether, on the way up from abs to the sandbox a, a
// included, the first .git met is a's own, and no directory holds a HEAD git
// would read: a git directory brought in under any name would have git work
// elsewhere.
func (l *landings) ownGitOnly(abs, a string) bool {
	for d := l.deepestDirectory(abs); ; d = filepath.Dir(d) {
		top := config.SamePath(d, a)
		if !top && exists(filepath.Join(d, ".git")) || gitHead(filepath.Join(d, "HEAD")) {
			return false
		}
		if top {
			return true
		}
		if _, inside := pathrules.Within(a, d); !inside {
			return false
		}
	}
}

// deepestDirectory is the deepest directory of abs that is on disk.
func (l *landings) deepestDirectory(abs string) string {
	d := l.deepest(abs)
	if info, err := os.Lstat(d); err == nil && !info.IsDir() {
		d = filepath.Dir(d)
	}
	return d
}

// plainDirectory reports whether p is a directory and not a link to one.
func plainDirectory(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.IsDir()
}

// gitHead reports whether p is a HEAD git would read a repository by: a ref
// or an object id, or anything that is not a file it could be sure of. A file
// a prototype keeps under the name, with other text in it, is not one
// (design review, architect F-14).
func gitHead(p string) bool {
	info, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false
	case err != nil || !info.Mode().IsRegular():
		return true
	}
	f, err := os.Open(p)
	var head []byte
	if err == nil {
		head, err = io.ReadAll(io.LimitReader(f, 256))
		_ = f.Close()
	}
	if err != nil {
		return true
	}
	line := strings.TrimSpace(string(head))
	if strings.HasPrefix(line, "ref:") {
		return true
	}
	if len(line) != 40 && len(line) != 64 {
		return false
	}
	return strings.Trim(strings.ToLower(line), "0123456789abcdef") == ""
}

// reconfigured reports whether A's git configuration could send git out of
// A: a worktree key in any section, a file included, or a per-worktree
// configuration turned on, in .git/config or in .git/config.worktree. Nothing
// in A is then exempt, and the session is told why, once (PLAN 12.2 item 6).
// Reading .git/config alone let extensions.worktreeConfig and a core.worktree
// in config.worktree send a checkout in the sandbox into the story's worktree
// (code review, security F-1).
func (l *landings) reconfigured(a string) bool {
	if hit, seen := l.reconfig[a]; seen {
		return hit
	}
	hit := configLeads(filepath.Join(a, ".git", "config")) || configLeads(filepath.Join(a, ".git", "config.worktree"))
	l.reconfig[a] = hit
	if hit && l.warn != nil {
		l.warn(a + " is not treated as your sandbox, because its git configuration sets a worktree, includes " +
			"another file, turns on a per-worktree configuration or is too long to read whole, so git working " +
			"there could write somewhere else. Run `sdlc sandbox --agent " + filepath.Base(a) +
			"` from the story's worktree to make it afresh.")
	}
	return hit
}

// configLeads reports whether a git configuration file holds a worktree key,
// an include or worktreeConfig, read line by line and conservatively: a line
// it cannot be sure of counts, and so does a file longer than it reads, whose
// rest it has not seen. Cut at the limit and read as clean, a key padded past
// it was missed (code review, security F-5).
func configLeads(p string) bool {
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, configLimit+1))
	if err != nil || len(b) > configLimit {
		return true
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.ToLower(strings.TrimSpace(sc.Text()))
		if strings.HasPrefix(line, "[") {
			if strings.HasPrefix(strings.TrimSpace(line[1:]), "include") {
				return true
			}
			// A key may follow the section on its line.
			_, line, _ = strings.Cut(line, "]")
		}
		if key := configKey(line); key == "worktree" || key == "worktreeconfig" {
			return true
		}
	}
	return sc.Err() != nil
}

// configLimit is how much of a sandbox's git configuration file is read; one
// that sdlc made is a few hundred bytes.
const configLimit = 1 << 20

// configKey is the key a lower-cased line of a git configuration file sets:
// letters, digits and dashes, whatever follows them, a value, a comment or
// nothing.
func configKey(line string) string {
	line = strings.TrimSpace(line)
	end := strings.IndexFunc(line, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	})
	if end < 0 {
		return line
	}
	return line[:end]
}

// loopFileIn reports whether rel, below A, names a loop's state or
// configuration, at any depth and in any case: a loop forged in a sandbox
// by the file tools is refused there (PLAN 12.2 item 4).
func loopFileIn(rel string) bool {
	parts := strings.Split(pathrules.Fold(rel), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == ".sdlc" && (parts[i+1] == "state" || parts[i+1] == "config.json") {
			return true
		}
	}
	return false
}

// sandboxWrite reports whether a file tool's path lands, read every way the
// shell's words are, in the held story's own sandbox, where the agent works,
// and names no loop file there.
func sandboxWrite(l *landings, path, cwd string) bool {
	if l == nil || path == "" {
		return false
	}
	words := []string{path}
	if !filepath.IsAbs(path) && cwd != "" {
		words = append(words, filepath.Join(cwd, path))
	}
	seen := false
	for _, word := range words {
		for _, abs := range l.readings(word) {
			_, rel, ok := l.agentDir(abs)
			if !ok || loopFileIn(rel) {
				return false
			}
			if out, ok := l.sandboxed(abs); !ok || len(out) > 0 {
				return false
			}
			seen = true
		}
	}
	return seen
}

// sandboxShaped reports whether a project root found for a call lies at or
// under an agent's sandbox of any story: <C>/sdlc/sandboxes/<ID>/<agent>,
// where C holds HEAD and objects. Read where the root resolves, case folded;
// a root that cannot be resolved is judged by its spelling (D-13, PLAN 12.6).
func sandboxShaped(root string) bool {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return sandboxSpelt(pathrules.Fold(filepath.ToSlash(filepath.Clean(root))))
	}
	slashed := filepath.ToSlash(resolved)
	parts := strings.Split(slashed, "/")
	folded := strings.Split(pathrules.Fold(slashed), "/")
	for i := 1; i+3 < len(folded); i++ {
		if folded[i] != "sdlc" || folded[i+1] != "sandboxes" ||
			store.CheckID(parts[i+2]) != nil || store.CheckID(parts[i+3]) != nil {
			continue
		}
		common := filepath.FromSlash(strings.Join(parts[:i], "/"))
		if plainDirectory(filepath.Join(common, "objects")) && exists(filepath.Join(common, "HEAD")) {
			return true
		}
	}
	return false
}

// sandboxSpelt reports whether a folded, slash-separated path spells an agent's
// sandbox, sdlc/sandboxes/<ID>/<agent>.
func sandboxSpelt(folded string) bool {
	parts := strings.Split(folded, "/")
	for i := 1; i+3 < len(parts); i++ {
		if parts[i] == "sdlc" && parts[i+1] == "sandboxes" && parts[i+2] != "" && parts[i+3] != "" {
			return true
		}
	}
	return false
}
