package gitx

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// WriteBlobs writes each path's bytes, as the disk has them, into the
// repository as a blob, and gives each path's object id. No filter, line-ending
// setting or attribute shapes the bytes (--no-filters): the object has to be
// the file as it was frozen, so that the frozen copy can be rebuilt after a
// rebase (US-128 AC-3). One process for every path. A path holding a line break
// is never handed to git, since the paths go to it a line each, and is given no
// id (security F-7 of the design review): a frozen file with none is judged by
// the rule that held before there were ids.
func WriteBlobs(ctx context.Context, root string, paths []string) (map[string]string, error) {
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return strings.ContainsAny(p, "\r\n") })
	if len(paths) == 0 {
		return map[string]string{}, nil
	}
	out, err := gitInput(ctx, root, nil, []byte(strings.Join(paths, "\n")+"\n"),
		"hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) != len(paths) {
		return nil, sdlcerr.New(sdlcerr.RepositoryUnreadable,
			"git did not write every frozen file",
			"it gave "+strconv.Itoa(len(ids))+" object ids for "+strconv.Itoa(len(paths))+" files")
	}
	blobs := make(map[string]string, len(paths))
	for i, p := range paths {
		blobs[p] = ids[i]
	}
	return blobs, nil
}

// Blob is the bytes of the blob id names. The id is checked to be a full
// object id first, so that nothing read from loop state reaches git as an
// option or a revision expression.
func Blob(ctx context.Context, root, id string) ([]byte, error) {
	if err := fullObjectIDs(id); err != nil {
		return nil, err
	}
	return sealed(ctx, root, "cat-file", "blob", id)
}

// MergeFile is the three-way merge of ours and theirs over base, as
// `git merge-file -p` makes it, and whether it merged cleanly. The three are
// written to files of a private temporary directory, so that no attribute,
// merge driver or merge.* setting of the repository's can shape the result:
// merge-file reads none of them, and has since before git 2.17. Any failure,
// a conflict or git's own, is not clean, and the caller refuses either way.
func MergeFile(ctx context.Context, root string, base, ours, theirs []byte) (merged []byte, clean bool, err error) {
	dir, err := os.MkdirTemp("", "sdlc-merge-")
	if err != nil {
		return nil, false, sdlcerr.New(sdlcerr.RepositoryUnreadable,
			"the frozen file could not be merged with trunk's",
			"a private temporary directory could not be made").WithCause(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	names := [3]string{"ours", "base", "theirs"}
	for i, content := range [3][]byte{ours, base, theirs} {
		if err := os.WriteFile(filepath.Join(dir, names[i]), content, 0o600); err != nil {
			return nil, false, sdlcerr.New(sdlcerr.RepositoryUnreadable,
				"the frozen file could not be merged with trunk's",
				"a file of the merge could not be written").WithCause(err)
		}
	}
	// The end of options before the paths: they are under TMPDIR, and one that
	// starts with a dash would be read as an option (security F-2 of the code
	// review). merge-file has taken it since its options were parsed by
	// parse-options, well before git 2.17.
	out, err := sealed(ctx, root, "merge-file", "-p", "-q", "--",
		filepath.Join(dir, "ours"), filepath.Join(dir, "base"), filepath.Join(dir, "theirs"))
	if err != nil {
		// A conflict is git's exit status, not a failure to report: the
		// caller refuses either way.
		return nil, false, nil
	}
	return bytes.Clone(out), true, nil
}

// fullObjectIDs refuses a value that is not shaped as a full object id,
// before git sees it. It checks the shape only: what kind of object the id
// names is for the call to say.
func fullObjectIDs(values ...string) error {
	for _, v := range values {
		if !fullHash(v) {
			return sdlcerr.New(sdlcerr.RepositoryUnreadable,
				strconv.Quote(v)+" is not a full object id",
				"an object is named here only by the full id git printed for it, so that nothing handed "+
					"to git can be read as an option or as another object")
		}
	}
	return nil
}

// TreeLinesFingerprint is LinesFingerprint of two tree-ishes: a commit, or a
// tree WriteTree wrote, which a review of the work is stamped with (US-128
// AC-4). Both sides are peeled to their trees, so a commit measures as its
// tree does, by the same sealed, option-fixed patch.
func TreeLinesFingerprint(ctx context.Context, root, base, tip string, leaveOut ...string) (string, error) {
	if err := fullObjectIDs(base, tip); err != nil {
		return "", err
	}
	return patchFingerprint(ctx, root, "-U0", base+"^{tree}", tip+"^{tree}", leaveOut)
}

// WriteTree is TreeHash with the tree written into the repository, so that a
// review of it can later be diffed against what the work has become. The id is
// the one TreeHash gives for the same tree.
func WriteTree(ctx context.Context, root string, overrides ...Override) (string, error) {
	return treeHash(ctx, root, true, false, withoutLoop, overrides)
}
