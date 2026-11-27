package store

// US-070 unit rows for what the store keeps of a story's maturity: the
// backlog's maturity, the record promote keeps in its level's directory, the
// records read back from there, and HARDENING.md. The cli and e2e rows reach
// these through promote, log, trace and status; these hold each refusal beside
// its code, where a walk through the commands never makes the disk go wrong.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
)

const us070ID = "US-001"

// us070Dir is the story's directory, made.
func us070Dir(t *testing.T, s *Store) string {
	t.Helper()
	dir, err := s.StoryDir(us070ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func us070Write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func us070Read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// us070Live saves the story's live record at the maturity given.
func us070Live(t *testing.T, s *Store, maturity model.Maturity) {
	t.Helper()
	r := model.NewRecord(us070ID, fixedTime)
	r.Maturity = string(maturity)
	if err := s.SaveRecord(r); err != nil {
		t.Fatal(err)
	}
}

// us070Kept writes a record done at level where promote keeps it.
func us070Kept(t *testing.T, dir string, level model.Maturity) {
	t.Helper()
	r := model.NewRecord(us070ID, fixedTime)
	r.Maturity = string(level)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	us070Write(t, filepath.Join(dir, string(level), recordFile), string(raw))
}

// us070Link makes link point at target, or skips where this platform or user
// cannot make a symbolic link.
func us070Link(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("a symbolic link cannot be made here: %v", err)
	}
}

// us070Chmod takes the permissions given away from path for the rest of the
// test, and gives them back before the temporary directory is removed.
func us070Chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	skipIfPermissionsDoNotBind(t)
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

func us070Refusal(t *testing.T, err error) *sdlcerr.Error {
	t.Helper()
	var e *sdlcerr.Error
	if !errors.As(err, &e) {
		t.Fatalf("error is not an *sdlcerr.Error: %v", err)
	}
	return e
}

func us070Names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// ---------------------------------------------------------------- the backlog's maturity

func TestAC1ABacklogStorysMaturityIsReadWhenItIsOneOfTheThreeOrLeftOut(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	writeBacklog(t, s, `{"stories":[
	  {"id":"A-1","title":"One","status":"ready","maturity":"poc"},
	  {"id":"A-2","title":"Two","status":"ready","maturity":"mvp"},
	  {"id":"A-3","title":"Three","status":"ready","maturity":"production"},
	  {"id":"A-4","title":"Four","status":"ready"}]}`)
	b, err := s.Backlog()
	if err != nil {
		t.Fatalf("AC-1 a backlog of the three maturities and one left out is refused: %v", err)
	}
	for id, want := range map[string]model.Maturity{"A-1": "poc", "A-2": "mvp", "A-3": "production", "A-4": ""} {
		story, ok := b.Find(id)
		if !ok {
			t.Fatalf("AC-1 %s is not in the backlog read", id)
		}
		if story.Maturity != want {
			t.Errorf("AC-1 %s has the maturity %q, want %q", id, story.Maturity, want)
		}
	}
}

// AC-1 and D-4: a maturity outside the three is refused, naming the story and
// the value, rather than read as production or as anything else.
func TestAC1ABacklogStoryOfAMaturityOutsideTheThreeIsRefusedNamingTheStoryAndTheValue(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"spike", "POC", "Production", " poc", "mvp ", "prod"} {
		s := newStore(t)
		body, err := json.Marshal(map[string]any{"stories": []map[string]string{
			{"id": "A-1", "title": "One", "status": "ready", "maturity": "poc"},
			{"id": "A-2", "title": "Two", "status": "ready", "maturity": value},
		}})
		if err != nil {
			t.Fatal(err)
		}
		writeBacklog(t, s, string(body))
		_, err = s.Backlog()
		if err == nil {
			t.Errorf("AC-1 the maturity %q is read", value)
			continue
		}
		e := us070Refusal(t, err)
		if e.Code != sdlcerr.BacklogUnreadable {
			t.Errorf("AC-1 the maturity %q is refused as %s, want %s", value, e.Code, sdlcerr.BacklogUnreadable)
		}
		if want := `the story "A-2" has the maturity "` + value + `", which is not one of poc, mvp and production`; e.What != want {
			t.Errorf("AC-1 the refusal of %q says %q, want %q", value, e.What, want)
		}
		if !strings.Contains(e.Why, "backlog.default_maturity") {
			t.Errorf("AC-1 the refusal of %q does not say a maturity may be left out for backlog.default_maturity: %q", value, e.Why)
		}
	}
}

// ---------------------------------------------------------------- PromoteStory

// AC-10: promote sets the story's maturity and makes it ready again, in the
// user's file, editing those keys and its updated time and nothing else.
func TestAC10PromoteStorySetsTheMaturityAndMakesTheStoryReadyAndLeavesTheRestOfTheBacklog(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, story string }{
		{"a story that has a maturity", `{"id":"A-1","title":"One","status":"done","maturity":"poc","x_owner":"ops"}`},
		{"a story worked at the default", `{"id":"A-1","title":"One","status":"done","x_owner":"ops"}`},
	} {
		s := newStore(t)
		other := `{"id":"B-2","title":"Two","status":"done","maturity":"poc"}`
		writeBacklog(t, s, `{"_schema":"x.json","stories":[`+c.story+`,`+other+`]}`+"\n")
		if err := s.PromoteStory("A-1", model.MaturityMVP); err != nil {
			t.Fatalf("AC-10 %s: %v", c.name, err)
		}
		raw := us070Read(t, s.BacklogPath())
		b, err := s.Backlog()
		if err != nil {
			t.Fatalf("AC-10 %s: the promoted backlog cannot be read: %v", c.name, err)
		}
		got, _ := b.Find("A-1")
		if got.Maturity != model.MaturityMVP || got.Status != model.StatusReady || got.Updated != "2026-09-10T08:30:00Z" {
			t.Errorf("AC-10 %s: promoted to maturity %q, status %q, updated %q; want mvp, ready and the store's clock",
				c.name, got.Maturity, got.Status, got.Updated)
		}
		if !strings.Contains(raw, other) || !strings.Contains(raw, `"x_owner":"ops"`) || !strings.Contains(raw, `"_schema":"x.json"`) {
			t.Errorf("AC-10 %s: the promote changed what it does not own:\n%s", c.name, raw)
		}
		if !strings.HasSuffix(raw, "}\n") {
			t.Errorf("AC-10 %s: the file no longer ends as it did:\n%q", c.name, raw)
		}
	}
}

func TestAC11PromoteStoryRefusesAStoryThatIsNotInTheBacklogAndWritesNothing(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	body := `{"stories":[{"id":"A-1","title":"One","status":"done","maturity":"poc"}]}`
	writeBacklog(t, s, body)
	if err := s.PromoteStory("Z-9", model.MaturityMVP); codeOf(t, err) != sdlcerr.StoryNotFound {
		t.Errorf("AC-11 an unknown story is refused as %v, want %s", err, sdlcerr.StoryNotFound)
	}
	if got := us070Read(t, s.BacklogPath()); got != body {
		t.Errorf("AC-11 the refused promote wrote the backlog:\n%s", got)
	}

	missing := newStore(t)
	if err := missing.PromoteStory("A-1", model.MaturityMVP); codeOf(t, err) != sdlcerr.BacklogMissing {
		t.Errorf("AC-11 with no backlog the promote is refused as %v, want %s", err, sdlcerr.BacklogMissing)
	}

	bad := newStore(t)
	writeBacklog(t, bad, `{"stories":[{"id":"A-1","title":"One","status":"done","maturity":"spike"}]}`)
	if err := bad.PromoteStory("A-1", model.MaturityMVP); codeOf(t, err) != sdlcerr.BacklogUnreadable {
		t.Errorf("AC-11 a backlog of a maturity outside the three is promoted from: %v, want %s", err, sdlcerr.BacklogUnreadable)
	}
}

// ---------------------------------------------------------------- KeepRecord

// AC-10: the iteration's documents and its record go into the directory named
// for the level it was done at; HARDENING.md and the directories an earlier
// promote kept stay where they are, and the next iteration starts from an
// empty directory.
func TestAC10KeepRecordMovesTheIterationIntoItsLevelAndLeavesHardeningAndTheEarlierLevels(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Live(t, s, model.MaturityMVP)
	us070Write(t, filepath.Join(dir, "PLAN.md"), "the plan")
	us070Write(t, filepath.Join(dir, "TEST-PLAN.md"), "the tests")
	us070Write(t, filepath.Join(dir, "plans", "1.md"), "the first plan")
	us070Write(t, filepath.Join(dir, model.HardeningFile), "## F-1\n")
	us070Kept(t, dir, model.MaturityPoC)
	pocRecord := us070Read(t, filepath.Join(dir, "poc", recordFile))

	shown, err := s.KeepRecord(us070ID, model.MaturityMVP)
	if err != nil {
		t.Fatalf("AC-10 %v", err)
	}
	if shown != ".sdlc/stories/US-001/mvp/" {
		t.Errorf("AC-10 the record is said to be kept in %q", shown)
	}
	if got, want := us070Names(t, dir), []string{model.HardeningFile, "mvp", "poc"}; !slices.Equal(got, want) {
		t.Errorf("AC-10 the story's directory holds %v after the keep, want %v", got, want)
	}
	if got, want := us070Names(t, filepath.Join(dir, "mvp")), []string{"PLAN.md", "TEST-PLAN.md", recordFile, "plans"}; !slices.Equal(got, want) {
		t.Errorf("AC-10 the kept directory holds %v, want %v", got, want)
	}
	if got := us070Read(t, filepath.Join(dir, "mvp", "plans", "1.md")); got != "the first plan" {
		t.Errorf("AC-10 a directory of the iteration was not moved whole: %q", got)
	}
	if us070Read(t, filepath.Join(dir, "poc", recordFile)) != pocRecord || us070Read(t, filepath.Join(dir, model.HardeningFile)) != "## F-1\n" {
		t.Error("AC-10 the keep changed the earlier level's record or HARDENING.md")
	}
	if s.RecordStored(us070ID) {
		t.Error("AC-10 the story still has a live record after the keep")
	}
}

// AC-10: the record moves last, so a promote stopped part way leaves the story
// done as it was, with its record where it was.
func TestAC10KeepRecordMovesTheRecordAfterEverythingElse(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Live(t, s, model.MaturityPoC)
	us070Write(t, filepath.Join(dir, "A.md"), "before the record by name")
	us070Write(t, filepath.Join(dir, "z.md"), "after it")
	at := filepath.Join(dir, "poc")
	moving, err := s.toKeep(us070ID, dir, at, ".sdlc/stories/US-001/poc")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A.md", "z.md", recordFile}; !slices.Equal(moving, want) {
		t.Errorf("AC-10 the keep moves %v in that order, want %v", moving, want)
	}
}

// AC-10: an entry already moved is not there to move again, so running the
// promote again finishes the move.
func TestAC10KeepRecordRunAgainFinishesAMoveThatStoppedPartWay(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Live(t, s, model.MaturityPoC)
	us070Write(t, filepath.Join(dir, "poc", "PLAN.md"), "moved before the stop")
	us070Write(t, filepath.Join(dir, "TEST-PLAN.md"), "left by the stop")
	if _, err := s.KeepRecord(us070ID, model.MaturityPoC); err != nil {
		t.Fatalf("AC-10 the second run is refused: %v", err)
	}
	if got, want := us070Names(t, filepath.Join(dir, "poc")), []string{"PLAN.md", "TEST-PLAN.md", recordFile}; !slices.Equal(got, want) {
		t.Errorf("AC-10 the kept directory holds %v, want %v", got, want)
	}
	if got := us070Names(t, dir); !slices.Equal(got, []string{"poc"}) {
		t.Errorf("AC-10 the story's directory holds %v after the second run", got)
	}
}

// AC-10: a name that is a level's, or HARDENING.md's, as a filesystem that
// ignores case reads it, is not moved: on macOS and Windows it is that very
// directory or file.
func TestAC10KeepRecordLeavesALevelOrHardeningNamedInAnotherCaseWhereItIs(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Live(t, s, model.MaturityPoC)
	us070Write(t, filepath.Join(dir, "Hardening.md"), "## F-1\n")
	us070Write(t, filepath.Join(dir, "PRODUCTION", "note.md"), "x")
	if _, err := s.KeepRecord(us070ID, model.MaturityPoC); err != nil {
		t.Fatal(err)
	}
	if got, want := us070Names(t, dir), []string{"Hardening.md", "PRODUCTION", "poc"}; !slices.Equal(got, want) {
		t.Errorf("AC-10 the story's directory holds %v, want %v", got, want)
	}
}

// AC-10 and THREATS T-3: what stands at the level's name and is not a plain
// directory is refused before anything moves; a link there sent the record,
// and every later read of it, wherever the link pointed.
func TestAC10KeepRecordRefusesALinkOrAFileAtTheLevelsNameAndMovesNothing(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"a file", "a link"} {
		s := newStore(t)
		dir := us070Dir(t, s)
		us070Live(t, s, model.MaturityPoC)
		us070Write(t, filepath.Join(dir, "PLAN.md"), "the plan")
		elsewhere := t.TempDir()
		if kind == "a file" {
			us070Write(t, filepath.Join(dir, "poc"), "not a directory")
		} else {
			us070Link(t, elsewhere, filepath.Join(dir, "poc"))
		}
		_, err := s.KeepRecord(us070ID, model.MaturityPoC)
		if err == nil {
			t.Fatalf("AC-10 %s at the level's name is kept into", kind)
		}
		e := us070Refusal(t, err)
		if e.Code != sdlcerr.StateUnwritable || e.What != ".sdlc/stories/US-001/poc could not be written" ||
			!strings.Contains(e.Why, "a link or a file") || !strings.Contains(e.Fix, "sdlc promote makes the directory") {
			t.Errorf("AC-10 %s at the level's name is refused as %s %q (%q, fix %q)", kind, e.Code, e.What, e.Why, e.Fix)
		}
		if !s.RecordStored(us070ID) || us070Read(t, filepath.Join(dir, "PLAN.md")) != "the plan" {
			t.Errorf("AC-10 the refusal of %s moved the iteration", kind)
		}
		if got := us070Names(t, elsewhere); len(got) != 0 {
			t.Errorf("AC-10 the keep wrote %v where the link points", got)
		}
	}
}

// AC-10: promote overwrites nothing it kept: a record already in the level's
// directory beside a live one, or any other name already there, is refused
// before anything moves.
func TestAC10KeepRecordRefusesToOverwriteAnythingAlreadyKept(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Live(t, s, model.MaturityPoC)
	us070Write(t, filepath.Join(dir, "PLAN.md"), "this iteration's")
	us070Kept(t, dir, model.MaturityPoC)
	_, err := s.KeepRecord(us070ID, model.MaturityPoC)
	if err == nil {
		t.Fatal("AC-10 a live record is kept over one already kept")
	}
	e := us070Refusal(t, err)
	if want := `the record for "US-001" is both at .sdlc/stories/US-001/gate-record.json and in .sdlc/stories/US-001/poc`; e.Code != sdlcerr.StateUnreadable || e.What != want {
		t.Errorf("AC-10 two records are refused as %s %q, want %s %q", e.Code, e.What, sdlcerr.StateUnreadable, want)
	}
	if !s.RecordStored(us070ID) || us070Read(t, filepath.Join(dir, "PLAN.md")) != "this iteration's" {
		t.Error("AC-10 the refusal of two records moved the iteration")
	}

	s = newStore(t)
	dir = us070Dir(t, s)
	us070Live(t, s, model.MaturityPoC)
	us070Write(t, filepath.Join(dir, "PLAN.md"), "this iteration's")
	us070Write(t, filepath.Join(dir, "poc", "PLAN.md"), "the one kept")
	_, err = s.KeepRecord(us070ID, model.MaturityPoC)
	if err == nil {
		t.Fatal("AC-10 a document is kept over one already kept")
	}
	e = us070Refusal(t, err)
	if e.Code != sdlcerr.StateUnwritable || e.What != ".sdlc/stories/US-001/poc/PLAN.md could not be written" {
		t.Errorf("AC-10 a name already kept is refused as %s %q", e.Code, e.What)
	}
	if us070Read(t, filepath.Join(dir, "PLAN.md")) != "this iteration's" || us070Read(t, filepath.Join(dir, "poc", "PLAN.md")) != "the one kept" ||
		!s.RecordStored(us070ID) {
		t.Error("AC-10 the refusal of a name already kept changed either of the two, or moved the record")
	}
}

// AC-10: where the story's directory cannot be looked in, listed or written,
// or the level's cannot be written, the keep is refused and the record stays.
func TestAC10KeepRecordRefusesWhereTheDiskCannotBeReadOrWritten(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		mode os.FileMode
		kept bool
		code sdlcerr.Code
		what string
	}{
		{"the story's directory cannot be looked in", 0o000, false, sdlcerr.StateUnreadable, ".sdlc/stories/US-001/poc could not be read"},
		{"the story's directory cannot be listed", 0o300, false, sdlcerr.StateUnreadable, ".sdlc/stories/US-001 could not be read"},
		{"the story's directory cannot be written", 0o500, false, sdlcerr.StateUnwritable, ".sdlc/stories/US-001/poc could not be written"},
		{"the level's directory cannot be written", 0o500, true, sdlcerr.StateUnwritable,
			".sdlc/stories/US-001/PLAN.md could not be moved into .sdlc/stories/US-001/poc"},
	} {
		s := newStore(t)
		dir := us070Dir(t, s)
		us070Live(t, s, model.MaturityPoC)
		us070Write(t, filepath.Join(dir, "PLAN.md"), "the plan")
		denied := dir
		if c.kept {
			denied = filepath.Join(dir, "poc")
			if err := os.Mkdir(denied, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		us070Chmod(t, denied, c.mode)
		_, err := s.KeepRecord(us070ID, model.MaturityPoC)
		if err == nil {
			t.Errorf("AC-10 %s, and the keep went ahead", c.name)
			continue
		}
		if e := us070Refusal(t, err); e.Code != c.code || e.What != c.what {
			t.Errorf("AC-10 %s: refused as %s %q, want %s %q", c.name, e.Code, e.What, c.code, c.what)
		}
		if err := os.Chmod(denied, 0o755); err != nil {
			t.Fatal(err)
		}
		if !s.RecordStored(us070ID) || us070Read(t, filepath.Join(dir, "PLAN.md")) != "the plan" {
			t.Errorf("AC-10 %s: the refused keep moved the plan or the record", c.name)
		}
	}
}

// ---------------------------------------------------------------- KeptRecords and LatestRecord

// AC-10: the records promote kept are read back lowest level first, each as
// the story's, whatever its file says; a level with nothing at its name, or a
// directory with no record in it, is not one.
func TestAC10KeptRecordsReadsEveryKeptRecordLowestLevelFirst(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	kept, skipped, err := s.KeptRecords(us070ID)
	if err != nil || kept != nil || skipped != nil {
		t.Fatalf("AC-10 a story that has nothing kept reads %v, %v, %v", kept, skipped, err)
	}
	dir := us070Dir(t, s)
	us070Write(t, filepath.Join(dir, "production", recordFile), `{"story":"someone else's"}`)
	us070Write(t, filepath.Join(dir, "mvp", "PLAN.md"), "a directory with no record in it")
	us070Kept(t, dir, model.MaturityPoC)
	kept, skipped, err = s.KeptRecords(us070ID)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("AC-10 %v, skipped %v", err, skipped)
	}
	if len(kept) != 2 || kept[0].Level != model.MaturityPoC || kept[1].Level != model.MaturityProduction {
		t.Fatalf("AC-10 the kept records read are %+v, want poc and production", kept)
	}
	for _, k := range kept {
		if k.Dir != filepath.Join(dir, string(k.Level)) {
			t.Errorf("AC-10 the record kept at %s is said to be in %s", k.Level, k.Dir)
		}
		if k.Record.Story != us070ID || k.Record.Gates == nil {
			t.Errorf("AC-10 the record kept at %s reads as story %q with gates %v", k.Level, k.Record.Story, k.Record.Gates)
		}
	}
	if kept[0].Record.Maturity != "poc" {
		t.Errorf("AC-10 the poc record reads the maturity %q", kept[0].Record.Maturity)
	}
}

// AC-10, AC-12: one bad entry is named and left out, and the rest are read,
// so that log, trace and status can warn and go on.
func TestAC10KeptRecordsNamesAndLeavesOutALinkAFileOrARecordThatCannotBeRead(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Write(t, filepath.Join(dir, "poc"), "not a directory")
	us070Write(t, filepath.Join(dir, "mvp", recordFile), "{ not json")
	us070Kept(t, dir, model.MaturityProduction)
	kept, skipped, err := s.KeptRecords(us070ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0].Level != model.MaturityProduction {
		t.Errorf("AC-10 the records read are %+v, want production's alone", kept)
	}
	if len(skipped) != 2 {
		t.Fatalf("AC-10 %d entries are named as left out, want 2: %v", len(skipped), skipped)
	}
	if e := us070Refusal(t, skipped[0]); e.Code != sdlcerr.StateUnwritable || e.What != ".sdlc/stories/US-001/poc could not be written" {
		t.Errorf("AC-10 a file at a level's name is named as %s %q", e.Code, e.What)
	}
	if e := us070Refusal(t, skipped[1]); e.Code != sdlcerr.StateUnreadable ||
		e.What != ".sdlc/stories/US-001/mvp/gate-record.json could not be read" || !strings.HasPrefix(e.Why, "it does not parse") {
		t.Errorf("AC-10 a record that does not parse is named as %s %q (%q)", e.Code, e.What, e.Why)
	}

	s = newStore(t)
	dir = us070Dir(t, s)
	us070Kept(t, dir, model.MaturityMVP)
	us070Link(t, filepath.Join(dir, "mvp"), filepath.Join(dir, "poc"))
	us070Write(t, filepath.Join(dir, "production", "elsewhere.json"), "{}")
	us070Link(t, filepath.Join(dir, "production", "elsewhere.json"), filepath.Join(dir, "production", recordFile))
	kept, skipped, err = s.KeptRecords(us070ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0].Level != model.MaturityMVP {
		t.Errorf("AC-10 the records read past two links are %+v, want mvp's alone", kept)
	}
	if len(skipped) != 2 {
		t.Fatalf("AC-10 %d links are named as left out, want 2: %v", len(skipped), skipped)
	}
	if e := us070Refusal(t, skipped[0]); e.Code != sdlcerr.StateUnwritable || e.What != ".sdlc/stories/US-001/poc could not be written" {
		t.Errorf("AC-10 a link at a level's name is named as %s %q", e.Code, e.What)
	}
	if e := us070Refusal(t, skipped[1]); e.Code != sdlcerr.StateUnreadable ||
		e.What != ".sdlc/stories/US-001/production/gate-record.json could not be read" || !strings.HasPrefix(e.Why, "it is not a regular file") {
		t.Errorf("AC-10 a kept record that is a link is named as %s %q (%q)", e.Code, e.What, e.Why)
	}
}

func TestAC10KeptRecordsNamesEveryLevelWhereTheStorysDirectoryCannotBeLookedIn(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	us070Kept(t, dir, model.MaturityPoC)
	us070Chmod(t, dir, 0o000)
	kept, skipped, err := s.KeptRecords(us070ID)
	if err != nil || len(kept) != 0 {
		t.Fatalf("AC-10 read %+v, %v from a directory that cannot be looked in", kept, err)
	}
	if len(skipped) != len(model.Maturities) {
		t.Fatalf("AC-10 %d levels are named as left out, want every one: %v", len(skipped), skipped)
	}
	for i, level := range model.Maturities {
		if e := us070Refusal(t, skipped[i]); e.Code != sdlcerr.StateUnreadable || e.What != ".sdlc/stories/US-001/"+string(level)+" could not be read" {
			t.Errorf("AC-10 %s is named as %s %q", level, e.Code, e.What)
		}
	}
}

// AC-10: the latest record is the live one where there is one, worked at its
// own maturity, else the kept one of the highest level, else none.
func TestAC10LatestRecordIsTheLiveOneElseTheHighestKeptElseNone(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	latest, skipped, err := s.LatestRecord(us070ID)
	if latest != nil || skipped != nil || err != nil {
		t.Errorf("AC-10 a story with no record has the latest %+v, %v, %v", latest, skipped, err)
	}

	dir := us070Dir(t, s)
	us070Kept(t, dir, model.MaturityPoC)
	us070Kept(t, dir, model.MaturityMVP)
	us070Write(t, filepath.Join(dir, "production"), "not a directory")
	latest, skipped, err = s.LatestRecord(us070ID)
	if err != nil || latest == nil {
		t.Fatalf("AC-10 a story whose records are kept has no latest: %v", err)
	}
	if latest.Level != model.MaturityMVP || latest.Dir != filepath.Join(dir, "mvp") {
		t.Errorf("AC-10 the latest kept record is %s in %s, want mvp's", latest.Level, latest.Dir)
	}
	if len(skipped) != 1 {
		t.Errorf("AC-10 the entry left out is not named with the latest: %v", skipped)
	}

	us070Live(t, s, model.MaturityProduction)
	latest, skipped, err = s.LatestRecord(us070ID)
	if err != nil || latest == nil {
		t.Fatalf("AC-10 a story with a live record has no latest: %v", err)
	}
	if latest.Level != model.MaturityProduction || latest.Dir != dir || skipped != nil {
		t.Errorf("AC-10 the latest is %s in %s with %v skipped, want the live record at production", latest.Level, latest.Dir, skipped)
	}

	us070Write(t, filepath.Join(dir, recordFile), "{ not json")
	if _, _, err := s.LatestRecord(us070ID); codeOf(t, err) != sdlcerr.StateUnreadable {
		t.Errorf("AC-10 a live record that does not parse gives %v, want %s", err, sdlcerr.StateUnreadable)
	}
}

// AC-10: every read and write of what promote keeps refuses an id that is not a
// story's, as every other path does.
func TestAC10WhatPromoteKeepsRefusesAnUnsafeStoryID(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	const bad = "../US-001"
	want := codeOf(t, CheckID(bad))
	if _, err := s.KeepRecord(bad, model.MaturityPoC); codeOf(t, err) != want {
		t.Errorf("AC-10 KeepRecord gives %v, want %s", err, want)
	}
	if _, _, err := s.KeptRecords(bad); codeOf(t, err) != want {
		t.Errorf("AC-10 KeptRecords gives %v, want %s", err, want)
	}
	if _, _, err := s.LatestRecord(bad); codeOf(t, err) != want {
		t.Errorf("AC-10 LatestRecord gives %v, want %s", err, want)
	}
	if _, _, err := s.WriteHardening(bad, []byte("## F-1\n")); codeOf(t, err) != want {
		t.Errorf("AC-7 WriteHardening gives %v, want %s", err, want)
	}
	if _, err := s.HardeningEntries(bad); codeOf(t, err) != want {
		t.Errorf("AC-12 HardeningEntries gives %v, want %s", err, want)
	}
	if s.HardeningStored(bad) {
		t.Error("AC-7 an unsafe id is said to have a HARDENING.md")
	}
}

// ---------------------------------------------------------------- HARDENING.md

// AC-7: HARDENING.md is written beside the record, and the undo a closing that
// could not be saved runs puts back what was there, or takes away what was not.
func TestAC7WriteHardeningWritesTheFileAndItsUndoPutsBackWhatWasThere(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	if got := HardeningPath(us070ID); got != ".sdlc/stories/US-001/HARDENING.md" {
		t.Errorf("AC-7 HARDENING.md is said to be at %q", got)
	}
	if s.HardeningStored(us070ID) {
		t.Fatal("AC-7 a story that has none is said to have a HARDENING.md")
	}
	path, undo, err := s.WriteHardening(us070ID, []byte("## F-1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if path != ".sdlc/stories/US-001/HARDENING.md" || us070Read(t, filepath.Join(dir, model.HardeningFile)) != "## F-1\n" {
		t.Errorf("AC-7 HARDENING.md was written at %q as %q", path, us070Read(t, filepath.Join(dir, model.HardeningFile)))
	}
	if !s.HardeningStored(us070ID) {
		t.Error("AC-7 the HARDENING.md written is not said to be stored")
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if s.HardeningStored(us070ID) {
		t.Error("AC-7 undoing the first write left a HARDENING.md behind")
	}

	if _, _, err := s.WriteHardening(us070ID, []byte("## F-1\n")); err != nil {
		t.Fatal(err)
	}
	_, undo, err = s.WriteHardening(us070ID, []byte("## F-1\n## F-2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got := us070Read(t, filepath.Join(dir, model.HardeningFile)); got != "## F-1\n" {
		t.Errorf("AC-7 undoing a second write left %q, want what the first wrote", got)
	}
}

// AC-7: a HARDENING.md that cannot be read cannot be put back, so it is not
// written over; and one whose directory cannot be written is refused.
func TestAC7WriteHardeningRefusesAFileItCouldNotPutBackOrADirectoryItCannotWrite(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	if err := os.Mkdir(filepath.Join(dir, model.HardeningFile), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.WriteHardening(us070ID, []byte("## F-1\n"))
	if err == nil {
		t.Fatal("AC-7 a HARDENING.md that cannot be read is written over")
	}
	if e := us070Refusal(t, err); e.Code != sdlcerr.StateUnreadable || e.What != ".sdlc/stories/US-001/HARDENING.md could not be read" ||
		!strings.Contains(e.Fix, "sdlc finding close") {
		t.Errorf("AC-7 refused as %s %q (fix %q)", e.Code, e.What, e.Fix)
	}

	s = newStore(t)
	dir = us070Dir(t, s)
	us070Chmod(t, dir, 0o500)
	if _, _, err := s.WriteHardening(us070ID, []byte("## F-1\n")); codeOf(t, err) != sdlcerr.StateUnwritable {
		t.Errorf("AC-7 a HARDENING.md whose directory cannot be written gives %v, want %s", err, sdlcerr.StateUnwritable)
	}
}

// AC-12: status counts a story's HARDENING.md entries, one to each heading of
// the second level, and none where there is no file.
func TestAC12HardeningEntriesCountsTheSecondLevelHeadings(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dir := us070Dir(t, s)
	if n, err := s.HardeningEntries(us070ID); n != 0 || err != nil {
		t.Errorf("AC-12 a story with no HARDENING.md has %d entries, %v", n, err)
	}
	us070Write(t, filepath.Join(dir, model.HardeningFile),
		"# Hardening\n\n## F-1 architect, design_review\ntext\n### a note\n##no space\n ## indented\n## F-2 code-reviewer, code_review\n")
	if n, err := s.HardeningEntries(us070ID); n != 2 || err != nil {
		t.Errorf("AC-12 a HARDENING.md of two entries has %d, %v", n, err)
	}

	s = newStore(t)
	dir = us070Dir(t, s)
	if err := os.Mkdir(filepath.Join(dir, model.HardeningFile), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := s.HardeningEntries(us070ID)
	if err == nil {
		t.Fatal("AC-12 a HARDENING.md that is not a file is counted")
	}
	if e := us070Refusal(t, err); e.Code != sdlcerr.StateUnreadable || e.What != ".sdlc/stories/US-001/HARDENING.md could not be read" {
		t.Errorf("AC-12 refused as %s %q", e.Code, e.What)
	}
}
