package gitx

// US-132: the scratch worktree sdlc refreeze runs a correction in. It is
// checked out detached at the commit the story was cut from, given by full
// object id only, and taken away with git's entry for it.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC-2(b): AddDetached checks out the commit, not the branch's tip, in a
// worktree git lists; RemoveDetached takes the directory and the entry away.
func TestAC2AScratchWorktreeIsTheCommitDetachedAndRemovedWithItsEntry(t *testing.T) {
	t.Parallel()
	root := repo(t)
	cut := commitFile(t, root, "at-the-cut.txt", "the commit the story was cut from")
	commitFile(t, root, "after-the-cut.txt", "trunk moves on")
	dir := filepath.Join(t.TempDir(), "sdlc-refreeze-US-001-1234567890")

	if err := AddDetached(t.Context(), root, dir, cut); err != nil {
		t.Fatalf("AC-2 the scratch worktree was not made: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "at-the-cut.txt")); err != nil {
		t.Errorf("AC-2 the scratch worktree does not hold the commit's files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "after-the-cut.txt")); err == nil {
		t.Error("AC-2 the scratch worktree holds a file of a later commit: it is not at the cut")
	}
	if head, err := Resolve(t.Context(), dir, "HEAD"); err != nil || head != cut {
		t.Errorf("AC-2 the scratch worktree's HEAD is %q (%v), want the cut %s", head, err, cut)
	}
	listed := func() bool {
		trees, err := Worktrees(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		for _, tree := range trees {
			if sameDir(t, tree.Path, dir) || strings.HasSuffix(tree.Path, filepath.Base(dir)) {
				return true
			}
		}
		return false
	}
	if !listed() {
		t.Error("AC-2 git does not list the scratch worktree")
	}

	if err := RemoveDetached(t.Context(), root, dir); err != nil {
		t.Fatalf("AC-2 the scratch worktree was not removed: %v", err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("AC-2 the scratch worktree's directory is still there")
	}
	if listed() {
		t.Error("AC-2 git still lists the removed scratch worktree")
	}
}

// AC-2(b): the commit reaches git only as a full object id, so that nothing
// read from loop state is taken for an option or a revision expression; and
// a worktree git does not know is not removed quietly.
func TestAC2AScratchWorktreeTakesOnlyAFullObjectIDAndRemovesOnlyAKnownTree(t *testing.T) {
	t.Parallel()
	root := repo(t)
	commitFile(t, root, "a.txt", "one")
	for _, commit := range []string{"HEAD", "--orphan", "main~1", ""} {
		dir := filepath.Join(t.TempDir(), "tree")
		if err := AddDetached(t.Context(), root, dir, commit); err == nil {
			t.Errorf("AC-2 AddDetached took %q, which is not a full object id", commit)
		}
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("AC-2 AddDetached made %s for %q", dir, commit)
		}
	}
	if err := RemoveDetached(t.Context(), root, filepath.Join(t.TempDir(), "no-such-tree")); err == nil {
		t.Error("AC-2 RemoveDetached reported a tree git does not know as removed")
	}
}
