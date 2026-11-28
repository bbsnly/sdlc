package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/gitx"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// reading is what one command has asked git about the checkout it measures:
// the tree its reviews are stamped with, and HEAD. Each answer costs git
// processes, five for the tree, and the same command asked again with nothing
// written in between: `gate commit pass` hashed the same tree up to three
// times, it and `gate code_review pass` each read HEAD twice, and `review list`
// hashed the tree once for every reviewer it listed (US-055).
//
// It belongs to one command. It is made where that command starts asking, and
// is not asked again once the command has written the tree or moved HEAD: a
// command that needs to ask after that makes a new one. It is never package
// state, because tests run many commands at once in one process, and a tree
// changed between two commands is the one the second reads.
//
// A failure is returned and not kept, so the next ask runs git again, as every
// ask did before there was a reading.
type reading struct {
	s              *store.Store
	tree, head     string
	treeOK, headOK bool
	// changed is every path the story has changed, asked only where a staffing
	// has a reviewer a changed path could bring back. unreadRange is set where
	// the story's commits could not be among them.
	changed     []string
	changedOK   bool
	unreadRange bool
	// trunkTests is what the gate's check of the freeze accepted as trunk's
	// own, and judged whether this gate checked the freeze at all.
	trunkTests *model.TrunkTests
	judged     bool
	// pause is what the commit gate decided about waiting for a person, and
	// pauseOK whether it decided, which the event written at its pass is
	// written from.
	pause   config.CommitPause
	pauseOK bool
	// tests is the subject of a review of tests_frozen, and testsOK whether it
	// was asked. The freeze seeds it with the hashes it is about to lock.
	tests   string
	testsOK bool
	// manifest is the lines tests is the hash of, where this reading hashed
	// them, which a review of the tests keeps.
	manifest []byte
	// files is every file the check of the freeze listed, which the
	// implementation gate's run checks the tree by; nil where none was taken.
	files []string
	// now is the story's change as it stands, measured only where a stamp
	// differs from the tree, and carried whether each stamped change stood
	// across a rebase to it, asked once for each (US-128 AC-4, AC-12).
	now     store.Change
	nowOK   bool
	carried map[carry]bool
	// named is what changedSince named for each stamped change, asked once.
	named map[carry][]string
}

// carry is one question carries answers: whether was stood across a rebase,
// with the root CODEMAP.md left out where the story is finished.
type carry struct {
	was      store.Change
	finished bool
}

func readingOf(s *store.Store) *reading { return &reading{s: s} }

// change is the story's change as it stands, asked once.
func (r *reading) change(ctx context.Context) (store.Change, error) {
	if r.nowOK {
		return r.now, nil
	}
	now, err := r.s.MeasureChange(ctx, trunkName(r.s))
	if err != nil {
		return store.Change{}, err
	}
	r.now, r.nowOK = now, true
	return now, nil
}

// carries reports whether was, a change a review of the work or an approval
// was given for, is line for line the change as it stands. A change with no
// base, one an older sdlc stamped or one whose backlog was not its base's,
// carries nothing, and anything git cannot answer is a no.
//
// Once every gate of record has passed, the root CODEMAP.md is left out, as
// the landing leaves it out and the hook's route R1 lets the bookkeeper's
// commit of it through: the commit gate run again on a finished story met that
// commit, which no review or approval of the work saw, and asked a person
// again for the change they had approved.
func (r *reading) carries(ctx context.Context, record *model.Record, was store.Change) bool {
	if was.Base == "" {
		return false
	}
	_, remaining := record.NextGate()
	key := carry{was: was, finished: !remaining}
	if got, ok := r.carried[key]; ok {
		return got
	}
	now, err := r.change(ctx)
	got := false
	if err == nil {
		var also []string
		if key.finished {
			also = append(also, codemap)
		}
		got, err = r.s.CarriesWork(ctx, was, now, also...)
		got = got && err == nil
	}
	if r.carried == nil {
		r.carried = map[carry]bool{}
	}
	r.carried[key] = got
	return got
}

// changedSince is every path whose part of the story's change is not what a
// review of the work saw in was, or nil where that cannot be told: a review
// with no base, or a question git cannot answer, names none, as before.
func (r *reading) changedSince(ctx context.Context, record *model.Record, was store.Change) []string {
	if was.Base == "" {
		return nil
	}
	_, remaining := record.NextGate()
	key := carry{was: was, finished: !remaining}
	if got, ok := r.named[key]; ok {
		return got
	}
	now, err := r.change(ctx)
	if err != nil {
		return nil
	}
	var also []string
	if key.finished {
		also = append(also, codemap)
	}
	changed, err := r.s.ChangedSinceWork(ctx, was, now, also...)
	if err != nil {
		changed = nil
	}
	// Asked once for each change, as carries is: every stale reviewer of a
	// gate was stamped with the same one, and each asked git again (perf F-1
	// of the code review).
	if r.named == nil {
		r.named = map[carry][]string{}
	}
	r.named[key] = changed
	return changed
}

// changedParts is what changed since was, a stale review of the story or of
// its tests, told from what it read as the store kept it: the story's fields
// that differ, or the test files whose hash differs, added or taken away.
// Nothing kept, as for a review an older sdlc recorded, or a story or tests
// that cannot be read now, names none, as before.
func (r *reading) changedParts(ctx context.Context, id string, was model.Review) []string {
	kept, ok := keptSubject(r.s, id, was.Subject)
	if !ok {
		return nil
	}
	if was.Gate == model.GateDoR {
		now, err := r.s.StorySubjectContent(id)
		if err != nil {
			return nil
		}
		return partsChanged(storyParts(kept), storyParts(now))
	}
	if _, err := r.testsSubject(ctx); err != nil {
		return nil
	}
	return partsChanged(manifestHashes(kept), manifestHashes(r.manifest))
}

// keptSubject is what a review stamped with subject read, as the store kept
// it, and false where nothing was kept or the file no longer holds the bytes
// its name is the hash of: a resumed reviewer told less changed than did would
// pass over the rest. The subject is checked to be a hash first, since it
// comes from a record a clone can bring.
func keptSubject(s *store.Store, story, subject string) ([]byte, bool) {
	dir, err := s.StoryDir(story)
	if err != nil || !store.IsPlanRevision(subject) {
		return nil, false
	}
	content, why, _ := store.ReadBounded(filepath.Join(dir, store.SubjectsDir, subject))
	return content, why == "" && store.ContentHash(content) == subject
}

// storyParts is a story's subject a field at a time, by its name in the
// backlog. A subject is always the encoding of a story, so a field it does not
// hold is one taken away.
func storyParts(subject []byte) map[string]string {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(subject, &fields)
	parts := make(map[string]string, len(fields))
	for name, value := range fields {
		parts[name] = string(value)
	}
	return parts
}

// partsChanged is every part named in was or now that differs between them,
// sorted: one added or taken away is changed too.
func partsChanged(was, now map[string]string) []string {
	var changed []string
	for name, part := range was {
		if got, ok := now[name]; !ok || got != part {
			changed = append(changed, name)
		}
	}
	for name := range now {
		if _, ok := was[name]; !ok {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

// approvalStands is the match a pause asks of an approval: given for the tree,
// or for a change that stood across a rebase to it.
func (r *reading) approvalStands(ctx context.Context, record *model.Record, tree string) func(model.Approval) bool {
	return func(a model.Approval) bool {
		return a.TreeHash == tree || r.carries(ctx, record, store.Change{Base: a.Base, Tree: a.TreeHash})
	}
}

// subject is the store's review subject, asked once.
func (r *reading) subject(ctx context.Context) (string, error) {
	if r.treeOK {
		return r.tree, nil
	}
	tree, err := r.s.ReviewSubject(ctx)
	if err != nil {
		return "", err
	}
	r.tree, r.treeOK = tree, true
	return tree, nil
}

// testsSubject is every test file the freeze finds, by name and content, asked
// once.
func (r *reading) testsSubject(ctx context.Context) (string, error) {
	if r.testsOK {
		return r.tests, nil
	}
	files, err := listedTests(ctx, r.s)
	if err != nil {
		return "", err
	}
	hashes := make(map[string]string, len(files))
	for _, f := range files {
		// A test git lists that cannot be read, a tracked one deleted from the
		// checkout, goes in with no hash: failing here failed every review list
		// and review add while it was gone. The freeze still refuses it, in
		// hashAll, and an approve stamped this way matches no freeze.
		hashes[f], _ = r.s.HashFile(f)
	}
	r.manifest = testsManifest(files, hashes)
	r.tests, r.testsOK = store.ContentHash(r.manifest), true
	return r.tests, nil
}

// changedPaths is every path the story has changed in the store's checkout,
// asked once: what git status lists, with both names of a file that moved and
// every file of a directory git does not track yet, and what the story has
// committed since code review first passed. Before that pass nothing of the
// story is committed, because every earlier gate is held to a HEAD that has
// not moved. Three git calls, whatever a staffing lists.
//
// Where code review has passed and the record does not say where HEAD was
// then, the story's commits cannot be read, and unreadRange says so: a
// reviewer a path could bring back is then brought back.
func (r *reading) changedPaths(ctx context.Context, record *model.Record) ([]string, error) {
	if r.changedOK {
		return r.changed, nil
	}
	root := r.s.Root()
	listed, err := gitx.Changes(ctx, root)
	if err != nil {
		return nil, err
	}
	files, err := gitx.Uncommitted(ctx, root, true)
	if err != nil {
		return nil, err
	}
	head, err := r.headOf(ctx)
	if err != nil {
		return nil, err
	}
	committed, err := r.committedSince(ctx, record, head)
	if err != nil {
		return nil, err
	}
	r.changed, r.changedOK = slices.Concat(listed, files, committed), true
	return r.changed, nil
}

// committedSince is what the story has committed since code review first
// passed, as far as the record says where that was.
func (r *reading) committedSince(ctx context.Context, record *model.Record, head string) ([]string, error) {
	root := r.s.Root()
	var committed []string
	var err error
	switch {
	case head == gitx.NoCommits || !record.Pass(model.GateCodeReview) && record.CommitBase == "":
	case record.CommitBase == "":
		r.unreadRange = true
	case head != record.CommitBase:
		from := record.CommitBase
		// A story rebased in its own worktree sits on a later trunk commit
		// than the one HEAD was at then, and what trunk gained in between is
		// not the story's.
		if _, ok := r.s.StoryWorktreeOf(); ok && record.Cut != "" {
			if on := sittingOn(ctx, r.s, head); sitsPastCut(on, record.Cut, head) {
				from = on
			}
		}
		if committed, err = gitx.ChangedBetween(ctx, root, from, head); err != nil {
			return nil, err
		}
	}
	return committed, nil
}

// headOf is HEAD in the store's checkout, asked once.
func (r *reading) headOf(ctx context.Context) (string, error) {
	if r.headOK {
		return r.head, nil
	}
	head, err := gitx.Head(ctx, r.s.Root())
	if err != nil {
		return "", err
	}
	r.head, r.headOK = head, true
	return head, nil
}
