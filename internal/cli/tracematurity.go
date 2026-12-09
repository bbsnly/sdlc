package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// maturityFigures is what trace says of one record's maturity (US-070 AC-12,
// D-6): the level, the test files new or changed at the first freeze, null where
// no freeze recorded them, and the findings declined for that level.
type maturityFigures struct {
	Maturity         string `json:"maturity"`
	FrozenTestRows   *int   `json:"frozen_test_rows"`
	MaturityDeclines int    `json:"maturity_declines"`
}

// earlierRecord is one record sdlc promote kept, with the time and the cost of
// the iteration it records.
type earlierRecord struct {
	maturityFigures
	Total    spanFigures `json:"total"`
	SpentUSD float64     `json:"spent_usd"`
}

func maturityOf(record *model.Record) maturityFigures {
	return maturityFigures{
		Maturity: string(record.MaturityLevel()), FrozenTestRows: record.FrozenTestRows,
		MaturityDeclines: len(record.MaturityDeclines()),
	}
}

// tracedRecords is the record a story is traced from and the records promote
// kept for it. A kept record that cannot be read is said on stderr and left
// out, so one bad entry does not take the story's trace with it (red-team F-12).
func tracedRecords(cmd *cobra.Command, s *store.Store, id string) (*store.KeptRecord, []store.KeptRecord, error) {
	latest, skipped, err := s.LatestRecord(id)
	if err != nil || latest == nil {
		warnSkipped(cmd.ErrOrStderr(), skipped)
		return latest, nil, err
	}
	kept, skipped, err := s.KeptRecords(id)
	if err != nil {
		return nil, nil, err
	}
	warnSkipped(cmd.ErrOrStderr(), skipped)
	return latest, kept, nil
}

// earlierOf is the kept records other than the one traced, each with the time
// its own trace gives. A trace that cannot be read leaves its time unrecorded.
func earlierOf(cmd *cobra.Command, id string, kept []store.KeptRecord, latest *store.KeptRecord) []earlierRecord {
	var out []earlierRecord
	for _, k := range kept {
		if k.Dir == latest.Dir {
			continue
		}
		e := earlierRecord{maturityFigures: maturityOf(k.Record), SpentUSD: k.Record.SpentUSD()}
		e.Maturity = string(k.Level)
		// Only the time the replay gives is shown, so the trace is only
		// opened, not read (D-7).
		traced, err := readTrace(k.Dir, id)
		if err != nil {
			// The record is still shown, with its figures and cost: only the
			// time its trace gives is missing, and the warning says no more.
			fmt.Fprintf(cmd.ErrOrStderr(), "sdlc: the trace of the earlier iteration at %s could not be read, "+
				"so its time is not shown: %s\n", k.Level, oneLine(err.Error()))
			traced = false
		}
		rp := replayOf(k.Record, traced)
		e.Total = storyReport(id, rp, k.Record, newTraceFold(rp), traced).Total
		out = append(out, e)
	}
	return out
}

// writeMaturity is the text of the maturity figures: the record traced, then a
// block for each kept one, headed by the level it was done at.
func writeMaturity(p *printer, st storyTrace) {
	p.linef("")
	writeMaturityLines(p, st.maturityFigures)
	for _, e := range st.Earlier {
		p.linef("")
		p.linef("earlier, at %s", e.Maturity)
		writeMaturityLines(p, e.maturityFigures)
		p.linef("  time  %s in all; spent $%.2f", shown(e.Total.Wall), e.SpentUSD)
	}
}

func writeMaturityLines(p *printer, m maturityFigures) {
	rows := unrecorded
	if m.FrozenTestRows != nil {
		rows = strconv.Itoa(*m.FrozenTestRows)
	}
	p.linef("  maturity  %s", m.Maturity)
	// The number before what it counts, so that it is read first (human-advocate F-10).
	p.linef("  frozen test rows  %s  (test files new or changed at the first freeze)", rows)
	p.linef("  findings declined for maturity  %d", m.MaturityDeclines)
}
