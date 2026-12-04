package store

// US-137 AC-2: the verification gate reads VERIFICATION.md through
// Store.ReadArtifact to find its "## Run" section, so what it reads, and how it
// fails, is the store's.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

func us137Verification(t *testing.T) model.Artifact {
	t.Helper()
	a, ok := model.FindArtifact("verification")
	if !ok {
		t.Fatal("the loop has no verification artefact")
	}
	return a
}

func TestUS137AC2ReadArtifactReturnsAStoredDocumentAsItIs(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	a := us137Verification(t)
	dir, err := s.StoryDir("A-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const body = "# Verification\n\n## Run\n\nAC-1: ran it, and it did what it says.\n"
	if err := os.WriteFile(filepath.Join(dir, a.File), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadArtifact("A-1", a)
	if err != nil {
		t.Fatalf("AC-2 ReadArtifact: %v", err)
	}
	if string(got) != body {
		t.Errorf("AC-2 ReadArtifact = %q, want %q", got, body)
	}
}

func TestUS137AC2ReadArtifactOfADocumentNotThereSaysWhichCouldNotBeRead(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	a := us137Verification(t)
	_, err := s.ReadArtifact("A-1", a)
	if err == nil {
		t.Fatal("AC-2 a document that is not there was read")
	}
	var e *sdlcerr.Error
	if !errors.As(err, &e) {
		t.Fatalf("AC-2 %v carries no sdlc error", err)
	}
	if e.Code != sdlcerr.StateUnreadable {
		t.Errorf("AC-2 code = %s, want %s", e.Code, sdlcerr.StateUnreadable)
	}
	// The literal, not ArtifactPath, which builds the message too.
	if want := "stories/A-1/VERIFICATION.md"; !strings.Contains(e.What, want) || !strings.Contains(e.What, "could not be read") {
		t.Errorf("AC-2 what = %q, want it to name %s and say it could not be read", e.What, want)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("AC-2 the refusal does not carry the open failure as its cause: %v", err)
	}
}

func TestUS137AC2ReadArtifactRefusesAStoryIDAsStoryDirDoes(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	const bad = "../A-1"
	_, want := s.StoryDir(bad)
	if want == nil {
		t.Fatalf("StoryDir(%q) took an id that climbs out of the stories directory", bad)
	}
	got, err := s.ReadArtifact(bad, us137Verification(t))
	if err == nil {
		t.Fatalf("AC-2 ReadArtifact(%q) read %q", bad, got)
	}
	if codeOf(t, err) != codeOf(t, want) || err.Error() != want.Error() {
		t.Errorf("AC-2 ReadArtifact(%q) = %v, want StoryDir's own refusal %v", bad, err, want)
	}
}
