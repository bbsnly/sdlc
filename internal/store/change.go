package store

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
)

// Change is the story's change as a review of the work or a person's approval
// saw it: from Base, where HEAD met trunk, to Tree, the tree ReviewSubject
// measures, written into the repository so that it can be diffed later
// (US-128 AC-4, AC-12). One rule judges whether it still stands, here in the
// one package cli and hook both import, so that the gate, review list, status,
// the landing and the hook's commit check cannot disagree.
type Change struct{ Base, Tree string }

// WrittenSubject is ReviewSubject with the tree written: the same id, and the
// tree objects in the repository.
func (s *Store) WrittenSubject(ctx context.Context) (string, error) {
	return s.reviewSubject(ctx, gitx.WriteTree)
}

// MeasureChange is the change as it stands: the written review subject, from
// the merge base of HEAD and trunk's tip. Base is "" where the backlog is not
// its base's once the bookkeeping is taken out, so that a story that changed
// the backlog is judged as it was before there was a base: by its tree alone.
func (s *Store) MeasureChange(ctx context.Context, trunk string) (Change, error) {
	tree, err := s.WrittenSubject(ctx)
	if err != nil {
		return Change{}, err
	}
	head, err := gitx.Head(ctx, s.root)
	if err != nil || head == gitx.NoCommits {
		return Change{Tree: tree}, err
	}
	tip, err := gitx.BranchTip(ctx, s.root, trunk)
	if err != nil {
		return Change{Tree: tree}, nil //nolint:nilerr // no trunk to meet is no base, which carries nothing
	}
	base, err := gitx.MergeBase(ctx, s.root, tip, head)
	if err != nil || base == "" || !s.backlogAsAt(ctx, base) {
		return Change{Tree: tree}, nil //nolint:nilerr // a base git cannot give carries nothing, and the tree still judges
	}
	return Change{Base: base, Tree: tree}, nil
}

// backlogAsAt reports whether the backlog on disk is commit's once every
// story's status and updated time are taken out of both, or there is no
// backlog of the root's to compare: none on disk and none in commit, or one
// outside the root.
//
// The disk's copy is read through the invocation's reads, as reviewSubject
// read it a moment before, so a command reads the backlog once.
func (s *Store) backlogAsAt(ctx context.Context, commit string) bool {
	path := s.cfg.BacklogPath(s.root)
	rel, err := filepath.Rel(s.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true
	}
	disk, diskErr := s.reads.File(path)
	raw, err := gitx.FileAt(ctx, s.root, commit, filepath.ToSlash(rel))
	if diskErr != nil || err != nil {
		// None to compare only where neither has one. A disk copy that could
		// not be read was taken as the base's, so a review stood across the
		// backlog being deleted (security F-1 of the code review).
		return errors.Is(diskErr, fs.ErrNotExist) && errors.Is(err, fs.ErrNotExist)
	}
	return bytes.Equal(normalBacklog(raw), normalBacklog(disk))
}

// normalBacklog is a backlog less every story's bookkeeping, or as it is
// where it does not parse.
func normalBacklog(raw []byte) []byte {
	if n, parsed := withoutStoryFields(raw, storyBookkeeping...); parsed {
		return n
	}
	return raw
}

// CarriesWork is Carries for a review of the work or an approval: the loop's
// directory and the backlog are left out, the backlog being the base's at
// both points, which a Change with a base says of itself, and also with them.
// CODEMAP.md is kept in unless the caller leaves it out, so an edit to it
// after the reviews is a change nobody reviewed.
func (s *Store) CarriesWork(ctx context.Context, was, now Change, also ...string) (bool, error) {
	return s.Carries(ctx, was, now, s.workLeftOut(also)...)
}

// workLeftOut is what a review of the work or an approval is measured without:
// the loop's directory, the backlog where it is the root's, and also.
func (s *Store) workLeftOut(also []string) []string {
	leaveOut := append([]string{config.Dir}, also...)
	if rel, err := filepath.Rel(s.root, s.cfg.BacklogPath(s.root)); err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		leaveOut = append(leaveOut, filepath.ToSlash(rel))
	}
	return leaveOut
}

// ChangedSinceWork is every path whose part of the story's change differs
// between was and now, sorted, with what CarriesWork leaves out never among
// them: what a resumed reviewer of a stale review of the work reads again
// (US-128 AC-7). A path that differs only because trunk changed it in between
// is not the story's, and is not named. One both changed is named where
// Carries, asked of that path alone, does not hold. A change with no base
// names nothing, as before there was one.
func (s *Store) ChangedSinceWork(ctx context.Context, was, now Change, also ...string) ([]string, error) {
	if was.Base == "" || now.Base == "" || was.Tree == "" || now.Tree == "" {
		return nil, nil
	}
	leaveOut := s.workLeftOut(also)
	var sets [4][]string
	for i, pair := range [4][2]string{{was.Tree, now.Tree}, {was.Base, now.Base}, {was.Base, was.Tree}, {now.Base, now.Tree}} {
		paths, err := gitx.ChangedBetween(ctx, s.root, pair[0], pair[1])
		if err != nil {
			return nil, err
		}
		sets[i] = paths
	}
	// Each path both sides changed is judged alone by leaving out every other
	// path of the story's own change. A path trunk alone changed is kept in:
	// its lines are the same in both of Carries' trunk-side diffs, so it never
	// tells them apart. Leaving out every path either side changed grew the
	// list with trunk's change, past Windows' command line at about 400 paths
	// (perf F-2 of the code review). A story whose own change is that large
	// still passes it; git then fails, and nothing is named, as before.
	own := slices.Compact(slices.Sorted(slices.Values(slices.Concat(sets[2], sets[3]))))
	var changed []string
	for _, p := range sets[0] {
		switch {
		case slices.ContainsFunc(leaveOut, func(out string) bool { return p == out || strings.HasPrefix(p, out+"/") }):
			continue
		case !slices.Contains(sets[1], p):
			changed = append(changed, p)
			continue
		case !slices.Contains(sets[2], p) && !slices.Contains(sets[3], p):
			continue
		}
		alone := slices.DeleteFunc(slices.Clone(own), func(other string) bool { return other == p })
		same, err := s.Carries(ctx, was, now, slices.Concat(leaveOut, alone)...)
		if err != nil {
			return nil, err
		}
		if !same {
			changed = append(changed, p)
		}
	}
	slices.Sort(changed)
	return changed, nil
}

// Carries reports whether the change was is, line for line, the change now
// after a rebase: true where the trees are the same. Otherwise both sides have
// to hold, each by the -U0 lines of the sealed, option-fixed patch, with
// leaveOut left out of every one (THREATS T-4):
//   - the story's own change is the same: was's from its base to its tree is
//     now's from its base to its tree;
//   - what came under the story is trunk's change alone: from was's base to
//     now's is from was's tree to now's.
//
// The first alone takes a line the story moved within its file, or one a
// rebase slipped in beside trunk's, for the change reviewed; the second sees
// it. An empty base, or an object git does not have, carries nothing.
func (s *Store) Carries(ctx context.Context, was, now Change, leaveOut ...string) (bool, error) {
	if was.Tree != "" && was.Tree == now.Tree {
		return true, nil
	}
	if was.Base == "" || now.Base == "" || was.Tree == "" || now.Tree == "" {
		return false, nil
	}
	var sums [4]string
	for i, pair := range [4][2]string{{was.Base, was.Tree}, {now.Base, now.Tree}, {was.Base, now.Base}, {was.Tree, now.Tree}} {
		sum, err := gitx.TreeLinesFingerprint(ctx, s.root, pair[0], pair[1], leaveOut...)
		if err != nil {
			return false, err
		}
		sums[i] = sum
	}
	return sums[0] == sums[1] && sums[2] == sums[3], nil
}
