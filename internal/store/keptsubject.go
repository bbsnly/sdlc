package store

import (
	"encoding/json"
	"path/filepath"
)

// SubjectsDir holds what a review of the story or of its tests read, each
// named by the SHA-256 of its bytes, which is that review's subject: the story
// less its bookkeeping, or one line for each test file by name and hash. What
// changed since a stale one is told from it (US-128 AC-7), as a stale design
// review's diff is told from the plan's kept revision. Kept beside the record
// and not in it, which the hook reads on every tool call.
const SubjectsDir = "subjects"

// KeepSubject keeps content under its hash, as a plan's revision is kept.
func (s *Store) KeepSubject(story string, content []byte) error {
	dir, err := s.StoryDir(story)
	if err != nil {
		return err
	}
	return s.keepByHash(filepath.Join(dir, SubjectsDir), "", "what a review read is kept", "record the review again", content)
}

// StorySubjectContent is the bytes StorySubject is the hash of: the story less
// its status and updated time.
func (s *Store) StorySubjectContent(id string) ([]byte, error) {
	story, _, err := s.Story(id)
	if err != nil {
		return nil, err
	}
	subject := *story
	subject.Status, subject.Updated = "", ""
	return json.Marshal(subject)
}
