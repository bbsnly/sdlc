package gitx

// US-128's git primitives, held where they are written: the frozen files kept
// as blobs (AC-3, D-3), the three-way merge of a frozen test (AC-1, D-2), the
// check that only a full object id reaches git (security F-4), and the
// written tree a review of the work is stamped with and diffed from (AC-4).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mfID is the full object id git prints for rev.
func mfID(t *testing.T, root, rev string) string {
	t.Helper()
	return strings.TrimSpace(mfGit(t, root, "rev-parse", "--verify", rev))
}

// The blob is the file as the disk has it: no line-ending setting or
// attribute shapes it, and each path gets the id of its own bytes.
func TestWriteBlobsKeepsEachFileAsTheDiskHasIt(t *testing.T) {
	t.Parallel()
	root := repo(t)
	run(t, root, "config", "core.autocrlf", "true")
	write(t, root, ".gitattributes", "*.txt text eol=lf\n")
	write(t, root, "a.txt", "one\r\ntwo\r\n")
	write(t, root, "b.txt", "three\n")
	ids, err := WriteBlobs(t.Context(), root, []string{"a.txt", "b.txt"})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"a.txt": "one\r\ntwo\r\n", "b.txt": "three\n"} {
		if !fullHash(ids[path]) {
			t.Errorf("%s was given %q, which is not a full object id", path, ids[path])
			continue
		}
		got, err := Blob(t.Context(), root, ids[path])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("the blob of %s holds %q, want the disk's %q", path, got, want)
		}
	}
}

// A path holding a line break would be read by git as two, so it is given no
// id, and the others still are; with none left there is nothing to ask.
func TestWriteBlobsGivesNoIDToAPathHoldingALineBreak(t *testing.T) {
	t.Parallel()
	root := repo(t)
	write(t, root, "a.txt", "one\n")
	ids, err := WriteBlobs(t.Context(), root, []string{"a.txt", "b\nc.txt", "d\re.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids["a.txt"] == "" {
		t.Errorf("WriteBlobs gave %v, want an id for a.txt alone", ids)
	}
	none, err := WriteBlobs(t.Context(), root, []string{"b\nc.txt"})
	if err != nil || len(none) != 0 {
		t.Errorf("WriteBlobs of a line-broken path alone gave %v, %v; want nothing and no error", none, err)
	}
}

// A file that is not there cannot be kept, and the freeze is told so.
func TestWriteBlobsRefusesAFileThatIsNotThere(t *testing.T) {
	t.Parallel()
	root := repo(t)
	if ids, err := WriteBlobs(t.Context(), root, []string{"missing.txt"}); err == nil {
		t.Errorf("WriteBlobs of a missing file gave %v and no error", ids)
	}
}

// Only a full object id reaches git: an option, a short id, capitals and a
// revision expression are refused before git is asked, even where git would
// read them as the frozen blob, and a full id git does not have is git's
// refusal.
func TestBlobReadsOnlyAFullObjectID(t *testing.T) {
	t.Parallel()
	root := repo(t)
	write(t, root, "a.txt", "one\n")
	ids, err := WriteBlobs(t.Context(), root, []string{"a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	id := ids["a.txt"]
	written := filepath.Join(t.TempDir(), "written")
	for _, bad := range []string{"", "--output=" + written, id[:12], strings.ToUpper(id), id + "^{blob}", "HEAD", id + "0"} {
		if got, err := Blob(t.Context(), root, bad); err == nil {
			t.Errorf("Blob(%q) gave %q and no error", bad, got)
		}
	}
	if _, err := os.Stat(written); err == nil {
		t.Error("an id read as an option wrote a file")
	}
	if _, err := Blob(t.Context(), root, strings.Repeat("0", len(id))); err == nil {
		t.Error("Blob of an id git does not have gave no error")
	}
}

// The merge is git merge-file's: two changes apart merge cleanly, two over the
// same line do not, and the repository's attributes and settings, a union
// driver among them, do not shape it.
func TestMergeFileIsTheCleanMergeOrNone(t *testing.T) {
	t.Parallel()
	root := repo(t)
	write(t, root, ".gitattributes", "* merge=union\n")
	run(t, root, "config", "merge.conflictStyle", "diff3")
	base := []byte("1\n2\n3\n4\n5\n6\n7\n")
	ours := []byte("1, ours\n2\n3\n4\n5\n6\n7\n")
	theirs := []byte("1\n2\n3\n4\n5\n6\n7, theirs\n")
	merged, clean, err := MergeFile(t.Context(), root, base, ours, theirs)
	if err != nil || !clean {
		t.Fatalf("MergeFile of two changes apart gave clean %v, %v", clean, err)
	}
	if want := "1, ours\n2\n3\n4\n5\n6\n7, theirs\n"; string(merged) != want {
		t.Errorf("the merge is %q, want %q", merged, want)
	}
	merged, clean, err = MergeFile(t.Context(), root, base, []byte("1\n2\n3, ours\n4\n5\n6\n7\n"), []byte("1\n2\n3, theirs\n4\n5\n6\n7\n"))
	if err != nil || clean || merged != nil {
		t.Errorf("MergeFile of two changes to one line gave %q, clean %v, %v; want nothing, not clean, and no error", merged, clean, err)
	}
}

// With nowhere to write the merge's files, the merge is refused, not taken.
func TestMergeFileRefusesWhereItCannotWriteItsFiles(t *testing.T) {
	root := repo(t)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "gone"))
	t.Setenv("TMP", filepath.Join(t.TempDir(), "gone"))
	t.Setenv("TEMP", filepath.Join(t.TempDir(), "gone"))
	if merged, clean, err := MergeFile(t.Context(), root, nil, nil, nil); err == nil || clean {
		t.Errorf("MergeFile with no temporary directory gave %q, clean %v, and no error", merged, clean)
	}
}

// WriteTree gives TreeHash's id, with the tree and every override's bytes in
// the repository, so that the tree can be diffed later.
func TestWriteTreeIsTreeHashWritten(t *testing.T) {
	t.Parallel()
	root := repo(t)
	commitFile(t, root, "a.txt", "one")
	write(t, root, "b.txt", "two\n")
	over := Override{Path: "a.txt", Content: []byte("other\n")}
	want, err := TreeHash(t.Context(), root, over)
	if err != nil {
		t.Fatal(err)
	}
	got, err := WriteTree(t.Context(), root, over)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("WriteTree gave %s, TreeHash %s", got, want)
	}
	if kind := strings.TrimSpace(mfGit(t, root, "cat-file", "-t", got)); kind != "tree" {
		t.Errorf("the written id names a %q, want a tree", kind)
	}
	if body := mfGit(t, root, "show", got+":a.txt"); body != "other\n" {
		t.Errorf("the written tree holds a.txt as %q, want the override's bytes", body)
	}
}

// A written tree is measured as the commit holding it would be, and anything
// but a full object id is refused before git sees it.
func TestTreeLinesFingerprintMeasuresATreeAsItsCommit(t *testing.T) {
	t.Parallel()
	root := repo(t)
	first := commitFile(t, root, "a.txt", "one")
	second := commitFile(t, root, "a.txt", "two")
	byCommit, err := TreeLinesFingerprint(t.Context(), root, first, second)
	if err != nil {
		t.Fatal(err)
	}
	byTree, err := TreeLinesFingerprint(t.Context(), root, mfID(t, root, first+"^{tree}"), mfID(t, root, second+"^{tree}"))
	if err != nil {
		t.Fatal(err)
	}
	if byCommit != byTree {
		t.Errorf("a commit measures %s and its tree %s", byCommit, byTree)
	}
	same, err := TreeLinesFingerprint(t.Context(), root, first, first)
	if err != nil || same == byCommit {
		t.Errorf("no change measures %q (%v), the same as a change", same, err)
	}
	for _, bad := range [][2]string{{"HEAD", second}, {first, "--output=x"}, {first[:12], second}} {
		if _, err := TreeLinesFingerprint(t.Context(), root, bad[0], bad[1]); err == nil {
			t.Errorf("TreeLinesFingerprint(%q, %q) gave no error", bad[0], bad[1])
		}
	}
}

// mfGit is what git prints for args in root.
func mfGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}
