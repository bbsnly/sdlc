package gitx

// US-167 AC-4. A ladder is a test that runs one check over many shapes, each
// a subtest. Run one after the other they waited on each other's git
// processes; run in parallel on one repository, a shape that writes HEAD
// would be read by another. So each shape runs in parallel with the others,
// on a copy of the repository made for it alone, and us167Ladder holds both,
// for every ladder that uses it, without reading source text:
//
//   - parallel: go does not run a parallel subtest's body past t.Parallel
//     until the parent's function has returned, so a shape that finds another
//     already ran shows the shapes running one after the other;
//   - own copy: once every shape has run, the roots they were given are
//     distinct, none is the source or inside it, and the source is as it was.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type us167Ladder struct {
	src            string
	entered, ran   atomic.Int32
	mu             sync.Mutex
	roots          []string
	sourceAtTheTop string
}

// us167Start begins a ladder over the repository at src. With src "", each
// shape builds a repository of its own and gives it to own.
func us167Start(t *testing.T, src string) *us167Ladder {
	t.Helper()
	l := &us167Ladder{src: src}
	if src != "" {
		l.sourceAtTheTop = us167Fingerprint(t, src)
	}
	t.Cleanup(func() {
		if l.entered.Load() == 0 {
			return
		}
		if r, e := l.ran.Load(), l.entered.Load(); r != e {
			t.Errorf("AC-4 %d of the ladder's %d shapes ran", r, e)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		sorted := slices.Sorted(slices.Values(l.roots))
		if len(slices.Compact(sorted)) != len(l.roots) {
			t.Errorf("AC-4 two shapes of the ladder ran on one repository: %q", l.roots)
		}
		if src == "" {
			return
		}
		for _, root := range l.roots {
			if rel, err := filepath.Rel(src, root); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Errorf("AC-4 a shape ran on %s, which is the ladder's repository %s or inside it, not a copy", root, src)
			}
		}
		if now := us167Fingerprint(t, src); now != l.sourceAtTheTop {
			t.Errorf("AC-4 the ladder's repository %s changed while its shapes ran on their copies", src)
		}
	})
	return l
}

// shape is the first call of a shape's subtest: it marks the subtest parallel
// and, where the ladder has a repository, gives it a copy of its own.
func (l *us167Ladder) shape(t *testing.T) string {
	t.Helper()
	l.entered.Add(1)
	if n := l.ran.Load(); n != 0 {
		t.Errorf("AC-4 %d shapes of the ladder ran before this one was started: they run one after the other", n)
	}
	t.Parallel()
	l.ran.Add(1)
	if l.src == "" {
		return ""
	}
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.CopyFS(root, os.DirFS(l.src)); err != nil {
		t.Fatalf("copying the ladder's repository: %v", err)
	}
	l.own(root)
	return root
}

// own records the repository a shape runs on.
func (l *us167Ladder) own(root string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roots = append(l.roots, root)
}

// us167Fingerprint is every path under root with its kind, mode and content.
func us167Fingerprint(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		fmt.Fprintf(h, "%s\x00%v\x00", filepath.ToSlash(rel), info.Mode())
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%s\x00", target)
		case d.Type().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%x\x00", sha256.Sum256(body))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading %s: %v", root, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// The copy a shape is given is the repository: the same commit on the same
// branch, the same work tree as git sees it, an executable still executable,
// and a git directory of its own.
func TestAC4AShapeOfALadderRunsOnACopyOfTheRepositoryThatGitReadsAsTheSame(t *testing.T) {
	src, _, _ := us129Repo(t)
	us129Write(t, src, "run.sh", "#!/bin/sh\n")
	us129Run(t, src, nil, "", "add", "-A")
	us129Run(t, src, nil, "", "update-index", "--chmod=+x", "run.sh")
	us129Run(t, src, nil, "", "commit", "--quiet", "-m", "three")
	if err := os.Chmod(filepath.Join(src, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	us129Write(t, src, "a.txt", "changed on disk\n")
	head := strings.TrimSpace(us129Run(t, src, nil, "", "rev-parse", "HEAD"))
	status := us129Run(t, src, nil, "", "status", "--porcelain")
	l := us167Start(t, src)
	for _, name := range []string{"AC-4 one", "AC-4 two", "AC-4 three"} {
		t.Run(name, func(t *testing.T) {
			root := l.shape(t)
			if got := strings.TrimSpace(us129Run(t, root, nil, "", "rev-parse", "HEAD")); got != head {
				t.Errorf("AC-4 the copy is at %s, the repository at %s", got, head)
			}
			if got := us129Run(t, root, nil, "", "status", "--porcelain"); got != status {
				t.Errorf("AC-4 git status in the copy is %q, in the repository %q", got, status)
			}
			gitDir, _, err := GitDirOf(root)
			if err != nil {
				t.Fatal(err)
			}
			if !us167Inside(t, gitDir, root) {
				t.Errorf("AC-4 the copy's git directory is %s, outside the copy %s", gitDir, root)
			}
		})
	}
}

// us167Inside reports whether path is dir or under it, with links resolved:
// git writes a worktree's pointers with them resolved, and macOS's temporary
// directory is behind one.
func us167Inside(t *testing.T, path, dir string) bool {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(d, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
