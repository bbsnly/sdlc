package gitx

// US-127 AC-1, code review (code-reviewer F-1): WorkingTree built its tree from
// an empty index, so a file force-added under an ignore pattern was left out,
// and the sandbox made from it showed that file as a staged deletion.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUS127AC1WorkingTreeHoldsAFileForceAddedUnderAnIgnorePattern(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := us127Repository(t)
	put := func(rel, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(".gitignore", "*.log\n")
	put("a.log", "one\n")
	put("gone.txt", "gone\n")
	us127Quiet(t, root, "add", ".gitignore", "gone.txt")
	us127Quiet(t, root, "add", "-f", "a.log")
	us127Quiet(t, root, "commit", "--quiet", "-m", "forced")
	put("a.log", "two\n")
	put("staged.log", "staged\n")
	us127Quiet(t, root, "add", "-f", "staged.log")
	put("x.log", "ignored\n")
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	index := func() string {
		out, err := Sealed(ctx, root, "ls-files", "--stage")
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	ids := func() (string, string) {
		written, err := WriteTree(ctx, root)
		if err != nil {
			t.Fatalf("AC-1 WriteTree: %v", err)
		}
		hashed, err := TreeHash(ctx, root)
		if err != nil {
			t.Fatalf("AC-1 TreeHash: %v", err)
		}
		return written, hashed
	}
	beforeIndex := index()
	writtenBefore, hashedBefore := ids()
	if writtenBefore != hashedBefore {
		t.Errorf("AC-1 WriteTree gave %s and TreeHash %s for the same checkout", writtenBefore, hashedBefore)
	}
	tree, err := WorkingTree(ctx, root)
	if err != nil {
		t.Fatalf("AC-1 WorkingTree: %v", err)
	}
	for rel, want := range map[string]string{"a.log": "two\n", "staged.log": "staged\n", "a.txt": "changed\n", "b.txt": "new\n"} {
		got, err := Sealed(ctx, root, "cat-file", "blob", tree+":"+rel)
		if err != nil || string(got) != want {
			t.Errorf("AC-1 the tree WorkingTree wrote has %s as %q (%v), want %q, its content on disk", rel, got, err, want)
		}
	}
	for _, rel := range []string{"gone.txt", "x.log"} {
		if _, err := Sealed(ctx, root, "cat-file", "-e", tree+":"+rel); err == nil {
			t.Errorf("AC-1 the tree WorkingTree wrote holds %s, which is deleted or ignored and untracked", rel)
		}
	}
	if after := index(); after != beforeIndex {
		t.Errorf("AC-1 WorkingTree changed the checkout's index:\n%s\nwant\n%s", after, beforeIndex)
	}
	if written, hashed := ids(); written != writtenBefore || hashed != hashedBefore {
		t.Errorf("AC-1 after WorkingTree, WriteTree gave %s and TreeHash %s, want %s and %s as before it",
			written, hashed, writtenBefore, hashedBefore)
	}
}
