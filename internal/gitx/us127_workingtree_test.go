package gitx

// US-127 AC-1: `sdlc sandbox --at now` holds the story's worktree as it is,
// uncommitted changes included and what git ignores left out (D-3). The tree
// is written by WorkingTree, and the sandbox is made and read by git through
// Sealed.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUS127AC1WorkingTreeIsTheCheckoutAsItIsNowAndLeavesItsIndexAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := us127Repository(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "x.log"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		out, err := Sealed(ctx, root, "status", "--porcelain")
		if err != nil {
			t.Fatalf("AC-1 Sealed git status in a repository: %v", err)
		}
		return string(out)
	}
	before := status()
	tree, err := WorkingTree(ctx, root)
	if err != nil {
		t.Fatalf("AC-1 WorkingTree: %v", err)
	}
	head, err := Sealed(ctx, root, "rev-parse", "HEAD^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	if tree == "" || tree+"\n" == string(head) {
		t.Errorf("AC-1 WorkingTree gave %q, the commit's own tree, for a checkout with changes", tree)
	}
	for rel, want := range map[string]string{"a.txt": "changed\n", "b.txt": "new\n", ".gitignore": "*.log\n"} {
		got, err := Sealed(ctx, root, "cat-file", "blob", tree+":"+rel)
		if err != nil || string(got) != want {
			t.Errorf("AC-1 the tree WorkingTree wrote has %s as %q (%v), want %q", rel, got, err, want)
		}
	}
	if _, err := Sealed(ctx, root, "cat-file", "-e", tree+":x.log"); err == nil {
		t.Error("AC-1 the tree WorkingTree wrote holds x.log, which git ignores")
	}
	if after := status(); after != before {
		t.Errorf("AC-1 WorkingTree changed what git status says of the checkout:\n%s\nwant\n%s", after, before)
	}
	if _, err := Sealed(ctx, t.TempDir(), "rev-parse", "HEAD"); err == nil {
		t.Error("AC-1 Sealed git rev-parse HEAD outside any repository did not fail")
	}
	if _, err := WorkingTree(ctx, t.TempDir()); err == nil {
		t.Error("AC-1 WorkingTree outside any repository did not fail")
	}
}
