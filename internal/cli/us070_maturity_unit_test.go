package cli

// US-070 unit rows for what the commands make of a story's maturity: the
// HARDENING.md they write from the records, the log's line for a decline, the
// done stories status lists below production, and the earlier records trace
// reads. The command rows in us070_test.go walk the happy path through these;
// these hold the rest of each one, a record that cannot be read among them.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/config"
	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/sdlcerr"
	"github.com/bbsnly/sdlc/internal/store"
)

var muAt = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)

func muStore(t *testing.T) *store.Store {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return store.New(&config.Project{Root: root, Config: config.Default()})
}

func muStoryDir(t *testing.T, s *store.Store, id string) string {
	t.Helper()
	dir, err := s.StoryDir(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func muWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// muRecord is a record at maturity with one review at gate by role, listing an
// important finding declined with the reason given, at the path given.
func muRecord(id, maturity string, gate model.Gate, role, path, reason string) *model.Record {
	r := model.NewRecord(id, muAt)
	r.Maturity = maturity
	finding := model.Finding{Importance: model.FindingImportant, Path: path, Text: "a negative total is not refused"}
	if reason != "" {
		finding.Closings = []model.Closing{{At: model.Timestamp(muAt), As: model.ClosedDeclined, Reason: reason}}
	}
	r.AddReview(model.Review{Gate: gate, Role: role, Verdict: model.VerdictBlock, Findings: []model.Finding{finding}}, muAt)
	return r
}

// muKeep writes r where promote keeps the record done at its level.
func muKeep(t *testing.T, dir string, r *model.Record) {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	muWrite(t, filepath.Join(dir, r.Maturity, model.RecordFile), string(raw))
}

func muSave(t *testing.T, s *store.Store, r *model.Record) {
	t.Helper()
	if err := s.SaveRecord(r); err != nil {
		t.Fatal(err)
	}
}

// AC-7 and AC-10: HARDENING.md holds the declines of the records promote kept,
// lowest level first and each under the level it was declined at, then the
// live record's; the file line only where the finding names one; and nothing
// at all where no record declines anything for maturity.
func TestAC7AC10HardeningIsRenderedFromTheKeptRecordsAndThenTheLiveOne(t *testing.T) {
	t.Parallel()
	poc := muRecord("US-001", "poc", model.GateDesignReview, "architect", "internal/billing/invoice.go", "maturity: poc")
	mvp := muRecord("US-001", "mvp", model.GateCodeReview, "code-reviewer", "", "maturity: mvp")
	got := string(renderHardening([]store.KeptRecord{{Level: model.MaturityPoC, Record: poc}}, mvp))
	want := hardeningHeader +
		"\n## poc design_review architect F-1\n\n- reviewer: architect\n- importance: important\n" +
		"- file: internal/billing/invoice.go\n- finding: a negative total is not refused\n- declined: maturity: poc\n" +
		"\n## mvp code_review code-reviewer F-1\n\n- reviewer: code-reviewer\n- importance: important\n" +
		"- finding: a negative total is not refused\n- declined: maturity: mvp\n"
	if got != want {
		t.Errorf("AC-10 HARDENING.md after a promote is\n%s\nwant\n%s", got, want)
	}
	if got := renderHardening(nil, muRecord("US-001", "production", model.GateCodeReview, "code-reviewer", "", "maturity: production")); got != nil {
		t.Errorf("AC-7 a production record renders a HARDENING.md:\n%s", got)
	}
	if got := renderHardening(nil, nil); got != nil {
		t.Errorf("AC-7 no record renders a HARDENING.md:\n%s", got)
	}
}

// AC-7: the file is written again whole from the records at every closing
// below production; at production nothing is; a kept record that cannot be
// read refuses rather than lose its level's entries; and a file whose last
// decline was undone is left with its header alone.
func TestAC7WriteHardeningWritesTheFileFromTheRecordsOrRefusesWhereOneCannotBeRead(t *testing.T) {
	t.Parallel()
	s := muStore(t)
	dir := muStoryDir(t, s, "US-001")
	path := filepath.Join(dir, model.HardeningFile)

	undo, err := writeHardening(s, muRecord("US-001", "production", model.GateCodeReview, "code-reviewer", "", "maturity: production"))
	if err != nil || undo == nil || undo() != nil {
		t.Fatalf("AC-6 at production: %v", err)
	}
	if s.HardeningStored("US-001") {
		t.Error("AC-6 a HARDENING.md was written at production")
	}

	undo, err = writeHardening(s, muRecord("US-001", "poc", model.GateCodeReview, "code-reviewer", "", ""))
	if err != nil || undo() != nil || s.HardeningStored("US-001") {
		t.Errorf("AC-7 a record with no decline wrote a HARDENING.md: %v", err)
	}

	declined := muRecord("US-001", "poc", model.GateCodeReview, "code-reviewer", "", "maturity: poc")
	undo, err = writeHardening(s, declined)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "## poc code_review code-reviewer F-1") {
		t.Errorf("AC-7 the decline is not in HARDENING.md:\n%s", raw)
	}
	if err := undo(); err != nil || s.HardeningStored("US-001") {
		t.Errorf("AC-7 the undo of the first write left a HARDENING.md: %v", err)
	}

	muWrite(t, path, "## an entry since undone\n")
	undo, err = writeHardening(s, muRecord("US-001", "poc", model.GateCodeReview, "code-reviewer", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != hardeningHeader {
		t.Errorf("AC-7 a HARDENING.md whose declines were all undone holds\n%s\nwant its header alone", raw)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "## an entry since undone\n" {
		t.Errorf("AC-7 the undo left %q", raw)
	}

	muWrite(t, filepath.Join(dir, "mvp"), "not a directory")
	var e *sdlcerr.Error
	if _, err := writeHardening(s, declined); !errors.As(err, &e) || e.Code != sdlcerr.StateUnwritable {
		t.Errorf("AC-7 HARDENING.md beside a level's name that is a file gives %v, want %s", err, sdlcerr.StateUnwritable)
	}

	unsafe := muRecord("../US-001", "poc", model.GateCodeReview, "code-reviewer", "", "maturity: poc")
	if _, err := writeHardening(s, unsafe); err == nil {
		t.Error("AC-7 HARDENING.md was written for an id that is not a story's")
	}
}

// AC-7: the log's line for a decline names the gate, the role, the finding, its
// file where it has one, and its text on one line; at code_review it says no
// agent reviewed after it.
func TestAC7TheLogsLineForADeclineNamesTheFindingAndAtCodeReviewThatItIsAPersonsToJudge(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		d    logDecline
		want string
	}{
		{logDecline{Gate: "design_review", Role: "architect", ID: "F-1", Text: "no test for an empty invoice"},
			"for maturity: design_review architect F-1: no test for an empty invoice"},
		{logDecline{Gate: "code_review", Role: "code-reviewer", ID: "F-2", File: "internal/billing/invoice.go", Text: "a negative\ntotal"},
			`for maturity: code_review code-reviewer F-2 internal/billing/invoice.go: a negative\ntotal` +
				" (no agent reviewed after this decline: it is yours to judge)"},
	} {
		if got := describeDecline(c.d); got != c.want {
			t.Errorf("AC-7 the decline reads %q, want %q", got, c.want)
		}
	}
	var out bytes.Buffer
	printLogEntry(&out, logEntry{Story: "US-001", Title: "Invoices", MaturityDeclines: []logDecline{
		{Gate: "design_review", Role: "architect", ID: "F-1", Text: "no test for an empty invoice"},
	}})
	if want := "  declined   for maturity: design_review architect F-1: no test for an empty invoice\n"; !strings.Contains(out.String(), want) {
		t.Errorf("AC-7 the log's entry does not have the line %q:\n%s", want, out.String())
	}
}

// AC-12: status lists each done story whose last record is below production,
// with its HARDENING.md entries; a story whose record or HARDENING.md cannot be
// read is said on stderr and left out, and a kept record left out is said too.
func TestAC12TheDoneStoriesBelowProductionAreListedAndOneThatCannotBeReadIsSaid(t *testing.T) {
	t.Parallel()
	s := muStore(t)
	muSave(t, s, muRecord("A-1", "poc", model.GateCodeReview, "code-reviewer", "", "maturity: poc"))
	muWrite(t, filepath.Join(muStoryDir(t, s, "A-1"), model.HardeningFile), hardeningHeader+"\n## poc code_review code-reviewer F-1\n\n## poc code_review code-reviewer F-2\n")
	muSave(t, s, muRecord("B-2", "production", model.GateCodeReview, "code-reviewer", "", ""))
	muSave(t, s, muRecord("C-3", "poc", model.GateCodeReview, "code-reviewer", "", ""))
	muSave(t, s, muRecord("D-4", "mvp", model.GateCodeReview, "code-reviewer", "", ""))
	if err := os.Mkdir(filepath.Join(muStoryDir(t, s, "D-4"), model.HardeningFile), 0o755); err != nil {
		t.Fatal(err)
	}
	muWrite(t, filepath.Join(muStoryDir(t, s, "E-5"), model.RecordFile), "{ not json")
	f6 := muStoryDir(t, s, "F-6")
	muKeep(t, f6, muRecord("F-6", "poc", model.GateCodeReview, "code-reviewer", "", ""))
	muWrite(t, filepath.Join(f6, "mvp"), "not a directory")
	backlog := &model.Backlog{Stories: []model.Story{
		{ID: "A-1", Status: model.StatusDone}, {ID: "B-2", Status: model.StatusDone},
		{ID: "C-3", Status: model.StatusInProgress}, {ID: "D-4", Status: model.StatusDone},
		{ID: "E-5", Status: model.StatusDone}, {ID: "F-6", Status: model.StatusDone},
		{ID: "G-7", Status: model.StatusDone},
	}}
	var warn bytes.Buffer
	got := belowProductionOf(s, backlog, &warn)
	want := []belowProduction{{Story: "A-1", Maturity: "poc", HardeningEntries: 2}, {Story: "F-6", Maturity: "poc", HardeningEntries: 0}}
	if len(got) != len(want) {
		t.Fatalf("AC-12 listed %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("AC-12 listed %+v, want %+v", got[i], want[i])
		}
	}
	for _, line := range []string{
		"sdlc: D-4 is not listed as below production: ",
		"sdlc: E-5 is not listed as below production: ",
		"sdlc: an earlier record is left out: ",
	} {
		if !strings.Contains(warn.String(), line) {
			t.Errorf("AC-12 stderr does not say %q:\n%s", line, warn.String())
		}
	}
}

// AC-10 and AC-12: trace reads a story promote kept and nobody has started
// again from its kept records; where none can be read it says which were left
// out; and an earlier record whose trace cannot be read is said and given no
// time rather than taking the story's trace with it.
func TestAC10AC12TraceSaysWhatItLeavesOutOfTheEarlierRecords(t *testing.T) {
	t.Parallel()
	s := muStore(t)
	dir := muStoryDir(t, s, "US-001")
	muWrite(t, filepath.Join(dir, "poc"), "not a directory")
	var warn bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&warn)
	latest, kept, err := tracedRecords(cmd, s, "US-001")
	if latest != nil || kept != nil || err != nil {
		t.Errorf("AC-10 a story with no record that reads is traced from %+v, %+v, %v", latest, kept, err)
	}
	if !strings.Contains(warn.String(), "sdlc: an earlier record is left out: .sdlc/stories/US-001/poc could not be written") {
		t.Errorf("AC-12 stderr does not name the entry left out:\n%s", warn.String())
	}

	s = muStore(t)
	dir = muStoryDir(t, s, "US-001")
	muKeep(t, dir, muRecord("US-001", "poc", model.GateCodeReview, "code-reviewer", "", "maturity: poc"))
	if err := os.Mkdir(filepath.Join(dir, "poc", model.TraceFile), 0o755); err != nil {
		t.Fatal(err)
	}
	muSave(t, s, muRecord("US-001", "mvp", model.GateCodeReview, "code-reviewer", "", ""))
	warn.Reset()
	latest, kept, err = tracedRecords(cmd, s, "US-001")
	if err != nil || latest == nil || len(kept) != 1 {
		t.Fatalf("AC-10 traced from %+v with %d kept: %v", latest, len(kept), err)
	}
	earlier := earlierOf(cmd, "US-001", kept, latest)
	if len(earlier) != 1 || earlier[0].Maturity != "poc" || earlier[0].MaturityDeclines != 1 {
		t.Errorf("AC-12 the earlier records are %+v, want poc's with its one decline", earlier)
	}
	if !strings.Contains(warn.String(), "the trace of US-001 could not be read") {
		t.Errorf("AC-12 stderr does not say the earlier trace could not be read:\n%s", warn.String())
	}
}
