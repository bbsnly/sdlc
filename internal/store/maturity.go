package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

// KeptRecord is one record of a story: the live one, or one sdlc promote kept
// in the directory named for the level the story was done at (US-070). Dir is
// the directory it is in, where its trace is too.
type KeptRecord struct {
	Level  model.Maturity
	Dir    string
	Record *model.Record
}

// keptAt is where a story's record done at level is kept. The name comes only
// from model.Maturities, never from what a person typed.
func keptAt(storyDir string, level model.Maturity) string {
	return filepath.Join(storyDir, string(level))
}

// notAKeptDirectory refuses what stands at a level's name and is not a plain
// directory, as keepPlanRevision refuses it at plans: a link there sent the
// record's move, and every read of it, wherever the link pointed.
func (s *Store) notAKeptDirectory(at string) *sdlcerr.Error {
	return sdlcerr.New(sdlcerr.StateUnwritable, relative(s.rootOf(at), at)+couldNotBeWritten,
		"it is a link or a file, and a story's earlier record is kept only in a directory of that name").
		WithFix("take away what stands there and run the command again; sdlc promote makes the directory")
}

// KeptRecords reads the records promote kept for a story, lowest level first.
// A level with nothing at its name is skipped. One where the name is not a
// plain directory, or whose record cannot be read, is left out and named in
// skipped, so that log, trace and status can warn and go on while promote
// refuses: one bad entry stopping the whole log hid every other story's.
func (s *Store) KeptRecords(id string) (kept []KeptRecord, skipped []error, err error) {
	dir, err := s.StoryDir(id)
	if err != nil {
		return nil, nil, err
	}
	for _, level := range model.Maturities {
		at := keptAt(dir, level)
		info, err := os.Lstat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			skipped = append(skipped, sdlcerr.New(sdlcerr.StateUnreadable, relative(s.rootOf(at), at)+couldNotBeRead,
				"it is there, but looking at it failed").WithCause(err))
			continue
		case !info.IsDir():
			skipped = append(skipped, s.notAKeptDirectory(at))
			continue
		}
		path := filepath.Join(at, recordFile)
		raw, why, cause := ReadBounded(path)
		if errors.Is(cause, fs.ErrNotExist) {
			continue
		}
		var r model.Record
		if why == "" {
			if decodeErr := model.DecodeRecord(raw, &r); decodeErr != nil {
				why, cause = "it does not parse", decodeErr
			}
		}
		if why != "" {
			skipped = append(skipped, sdlcerr.New(sdlcerr.StateUnreadable, relative(s.rootOf(path), path)+couldNotBeRead,
				why+", and sdlc writes it only by moving the record that was there").WithCause(cause))
			continue
		}
		if r.Gates == nil {
			r.Gates = map[model.Gate]model.GateResult{}
		}
		r.Story = id
		kept = append(kept, KeptRecord{Level: level, Dir: at, Record: &r})
	}
	return kept, skipped, nil
}

// LatestRecord is the story's live record where one is stored, else the kept
// record of the highest level, so that a story promote raised and nobody has
// started again is still traced and still promoted from what it was done at. It
// is nil where there is neither.
func (s *Store) LatestRecord(id string) (*KeptRecord, []error, error) {
	dir, err := s.StoryDir(id)
	if err != nil {
		return nil, nil, err
	}
	if s.RecordStored(id) {
		r, err := s.Record(id)
		if err != nil {
			return nil, nil, err
		}
		return &KeptRecord{Level: r.MaturityLevel(), Dir: dir, Record: r}, nil, nil
	}
	kept, skipped, err := s.KeptRecords(id)
	if err != nil || len(kept) == 0 {
		return nil, skipped, err
	}
	return &kept[len(kept)-1], skipped, nil
}

// KeepRecord moves everything of the story's iteration into the directory named
// for level, the record last, and leaves HARDENING.md and the level directories
// where they are: the next iteration starts from an empty directory, with the
// findings declined so far beside it. Nothing is moved before every check has
// passed, and an entry already moved is not there to move again, so a promote
// stopped part way is finished by running it again.
func (s *Store) KeepRecord(id string, level model.Maturity) (string, error) {
	dir, err := s.StoryDir(id)
	if err != nil {
		return "", err
	}
	at := keptAt(dir, level)
	shown := relative(s.rootOf(at), at)
	moving, err := s.toKeep(id, dir, at, shown)
	if err != nil {
		return "", err
	}
	// The story's own directory is made this way, by fsx, and the kept one is
	// read as it is.
	if err := os.MkdirAll(at, 0o755); err != nil { //nolint:gosec // G301: as the story's directory beside it
		return "", sdlcerr.New(sdlcerr.StateUnwritable, shown+couldNotBeWritten,
			"its directory may not be writable").WithCause(err)
	}
	for _, name := range moving {
		from, to := filepath.Join(dir, name), filepath.Join(at, name)
		s.reads.Forget(from, to)
		if err := os.Rename(from, to); err != nil {
			return "", sdlcerr.New(sdlcerr.StateUnwritable, relative(s.rootOf(from), from)+" could not be moved into "+shown,
				"its directory may not be writable").
				WithFix("make the story's directory writable and run sdlc promote again; it moves only what is left").
				WithCause(err)
		}
	}
	return shown + "/", nil
}

// toKeep is what KeepRecord moves out of the story's directory dir into at, in
// order, the record last; it refuses where at is not a plain directory, or
// where moving would overwrite anything already kept there.
func (s *Store) toKeep(id, dir, at, shown string) ([]string, error) {
	info, err := os.Lstat(at)
	switch {
	case err == nil && !info.IsDir():
		return nil, s.notAKeptDirectory(at)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, sdlcerr.New(sdlcerr.StateUnreadable, shown+couldNotBeRead,
			"it is there, but looking at it failed").WithCause(err)
	}
	live := filepath.Join(dir, recordFile)
	if fileThere(live) && fileThere(filepath.Join(at, recordFile)) {
		return nil, sdlcerr.New(sdlcerr.StateUnreadable,
			"the record for "+quote(id)+" is both at "+relative(s.rootOf(live), live)+" and in "+shown,
			"promote moves the one into the other and overwrites neither, so one of them was put there by hand").
			WithFix("keep the one that is the story's and move the other aside, then run sdlc promote again")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, sdlcerr.New(sdlcerr.StateUnreadable, relative(s.rootOf(dir), dir)+couldNotBeRead,
			"listing the story's directory failed").WithCause(err)
	}
	var moving []string
	for _, e := range entries {
		name := e.Name()
		if strings.EqualFold(name, model.HardeningFile) || strings.EqualFold(name, recordFile) || isLevelName(name) {
			continue
		}
		if fileThere(filepath.Join(at, name)) {
			return nil, sdlcerr.New(sdlcerr.StateUnwritable, shown+"/"+name+couldNotBeWritten,
				"something of that name is already there, and promote overwrites nothing it keeps").
				WithFix("move one of the two aside, then run sdlc promote again")
		}
		moving = append(moving, name)
	}
	if fileThere(live) {
		moving = append(moving, recordFile)
	}
	return moving, nil
}

// isLevelName reports whether a name in a story's directory is a level's, as a
// filesystem that ignores case reads it.
func isLevelName(name string) bool {
	for _, level := range model.Maturities {
		if strings.EqualFold(name, string(level)) {
			return true
		}
	}
	return false
}

// fileThere reports whether anything, a link among them, stands at path.
func fileThere(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// HardeningPath is where a story's HARDENING.md lives, relative to the
// repository root and slash-separated, whether or not it has been written yet.
func HardeningPath(story string) string {
	return storiesDir + "/" + story + "/" + model.HardeningFile
}

// WriteHardening writes a story's HARDENING.md and returns its path and undo, as
// WriteDecisions does: a closing whose record then could not be saved leaves no
// entry the record does not hold.
func (s *Store) WriteHardening(story string, content []byte) (string, func() error, error) {
	dir, err := s.StoryDir(story)
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, model.HardeningFile)
	was, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, sdlcerr.New(sdlcerr.StateUnreadable,
			HardeningPath(story)+couldNotBeRead,
			"the file exists but could not be opened, and a closing that could not be saved has to put it back as it was").
			WithFix("make the file readable, or move it aside: sdlc finding close writes it again whole from the story's records").
			WithCause(err)
	}
	if err := s.writeFile(path, content); err != nil {
		return "", nil, err
	}
	return relative(s.rootOf(path), path), func() error { return s.putBack(path, was) }, nil
}

// HardeningStored reports whether a story has a HARDENING.md, as RecordStored
// does for its record.
func (s *Store) HardeningStored(story string) bool {
	dir, err := s.StoryDir(story)
	if err != nil {
		return false
	}
	return fileThere(filepath.Join(dir, model.HardeningFile))
}

// HardeningEntries counts the entries of a story's HARDENING.md, one to each
// heading of the second level, and none where there is no file.
func (s *Store) HardeningEntries(story string) (int, error) {
	dir, err := s.StoryDir(story)
	if err != nil {
		return 0, err
	}
	path := filepath.Join(dir, model.HardeningFile)
	raw, why, cause := ReadBounded(path)
	if errors.Is(cause, fs.ErrNotExist) {
		return 0, nil
	}
	if why != "" {
		return 0, sdlcerr.New(sdlcerr.StateUnreadable, HardeningPath(story)+couldNotBeRead, why).WithCause(cause)
	}
	n := 0
	for line := range bytes.SplitSeq(raw, []byte("\n")) {
		if bytes.HasPrefix(line, []byte("## ")) {
			n++
		}
	}
	return n, nil
}

// PromoteStory sets a story's maturity and makes it ready again, in one write
// of the backlog, editing only those keys and its updated time, as
// SetStoryStatus does.
func (s *Store) PromoteStory(id string, level model.Maturity) error {
	raw, b, err := s.readBacklog()
	if err != nil {
		return err
	}
	if _, ok := b.Find(id); !ok {
		return storyNotFound(b, id)
	}
	path := s.BacklogPath()
	edited, ok := editStory(raw, id,
		change{"maturity", jsonString(string(level))},
		change{keyStatus, jsonString(string(model.StatusReady))},
		change{keyUpdated, jsonString(model.Timestamp(s.now()))})
	if !ok {
		return sdlcerr.New(sdlcerr.BacklogUnreadable,
			relative(s.root, path)+" could not be edited in place",
			"it was read, but the story "+quote(id)+" could not be found in its bytes; this is a bug")
	}
	return s.replaceBacklog(path, edited)
}
