package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// hardeningHeader opens every HARDENING.md. The entries of an earlier level are
// kept after a promote, and the next Gate 2 may already have made criteria of
// them, which the researcher is told rather than left to guess (red-team F-9).
const hardeningHeader = "# Hardening\n\n" +
	"sdlc writes this file from the story's gate records, whole, every time a finding is closed: " +
	"each entry is a finding declined for the maturity the story was worked at, which a person may " +
	"raise with sdlc promote. An entry carries the level it was declined at, and one from an earlier " +
	"level may already be a criterion of the story.\n"

// renderHardening is a story's HARDENING.md, built from its kept records, lowest
// level first, and then its live one, or nil where none of them holds a decline
// for maturity. Each heading is made of the tool's own values only, and the
// reviewer's text follows a fixed label on its own line, so a finding can never
// add a heading of its own (security F-6).
func renderHardening(kept []store.KeptRecord, live *model.Record) []byte {
	var b strings.Builder
	entries := 0
	write := func(level model.Maturity, r *model.Record) {
		for _, d := range r.MaturityDeclines() {
			entries++
			last := d.Finding.Closings[len(d.Finding.Closings)-1]
			fmt.Fprintf(&b, "\n## %s %s %s %s\n\n", level, d.Gate, d.Role, d.Finding.ID)
			fmt.Fprintf(&b, "- reviewer: %s\n- importance: %s\n", d.Role, d.Finding.Importance)
			if d.Finding.Path != "" {
				fmt.Fprintf(&b, "- file: %s\n", oneLine(d.Finding.Path))
			}
			fmt.Fprintf(&b, "- finding: %s\n- declined: %s\n", oneLine(d.Finding.Text), oneLine(last.Reason))
		}
	}
	for _, k := range kept {
		write(k.Level, k.Record)
	}
	if live != nil {
		write(live.MaturityLevel(), live)
	}
	if entries == 0 {
		return nil
	}
	return []byte(hardeningHeader + b.String())
}

// writeHardening writes the story's HARDENING.md again from its records, where
// its live record is below production and the file has an entry or is already
// there, and returns the undo that puts it back. At production nothing is
// written: no decline there is one for maturity (AC-6).
func writeHardening(s *store.Store, record *model.Record) (func() error, error) {
	nothing := func() error { return nil }
	if record.MaturityLevel() == model.MaturityProduction {
		return nothing, nil
	}
	kept, skipped, err := s.KeptRecords(record.Story)
	if err != nil {
		return nil, err
	}
	if len(skipped) > 0 {
		// Written without the kept record it could not read, the file would lose
		// that level's entries.
		return nil, skipped[0]
	}
	content := renderHardening(kept, record)
	if content == nil && !s.HardeningStored(record.Story) {
		return nothing, nil
	}
	if content == nil {
		content = []byte(hardeningHeader)
	}
	_, undo, err := s.WriteHardening(record.Story, content)
	return undo, err
}

// warnSkipped says on stderr which kept records a read had to leave out, so
// that log, trace and status go on with the rest (red-team F-12).
func warnSkipped(w io.Writer, skipped []error) {
	for _, err := range skipped {
		fmt.Fprintf(w, "sdlc: an earlier record is left out: %s\n", oneLine(err.Error()))
	}
}

// belowProduction is one done story whose last record is below production.
type belowProduction struct {
	Story            string `json:"story"`
	Maturity         string `json:"maturity"`
	HardeningEntries int    `json:"hardening_entries"`
}

// line is status's text for it, naming what a person runs to raise it.
func (b belowProduction) line() string {
	next := model.MaturityProduction
	if model.Maturity(b.Maturity) == model.MaturityPoC {
		next = model.MaturityMVP
	}
	return fmt.Sprintf("%s  %s  %d %s in %s; a person raises it with sdlc promote %s %s",
		b.Story, b.Maturity, b.HardeningEntries, plural(b.HardeningEntries, "entry", "entries"),
		model.HardeningFile, b.Story, next)
}

// belowProductionOf lists the done stories of the backlog whose last record is
// below production. A record or HARDENING.md that cannot be read is said on
// warn and the story left out, as countUnreadDecisions leaves one out.
func belowProductionOf(s *store.Store, backlog *model.Backlog, warn io.Writer) []belowProduction {
	var out []belowProduction
	for i := range backlog.Stories {
		id := backlog.Stories[i].ID
		if backlog.Stories[i].Status != model.StatusDone {
			continue
		}
		latest, skipped, err := s.LatestRecord(id)
		warnSkipped(warn, skipped)
		if err != nil {
			fmt.Fprintf(warn, "sdlc: %s is not listed as below production: %s\n", id, oneLine(err.Error()))
			continue
		}
		if latest == nil || latest.Level == model.MaturityProduction {
			continue
		}
		n, err := s.HardeningEntries(id)
		if err != nil {
			fmt.Fprintf(warn, "sdlc: %s is not listed as below production: %s\n", id, oneLine(err.Error()))
			continue
		}
		out = append(out, belowProduction{Story: id, Maturity: string(latest.Level), HardeningEntries: n})
	}
	return out
}
