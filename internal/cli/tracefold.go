package cli

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/shellpolicy"
	"github.com/bbsnly/sdlc/internal/trace"
)

// traceFold is what `sdlc trace` takes from a story's trace, folded in one
// pass as the trace is read: every record kept as a map, and then again as a
// measured line, was 77 MB for a 4 MiB trace (US-127 AC-8, D-7). Each figure
// is the one the report printed from the whole list of lines.
type traceFold struct {
	rp *replay
	// skipped are the lines Read skips and the records measured will not
	// take; truncated and truncatedAt are the Reading's.
	skipped     int
	truncated   bool
	truncatedAt string

	types     []agentTypeRow
	typeIndex map[string]int
	byGate    map[model.Gate]map[string]trace.Tokens
	shell     []shellRow
	shellTime map[string]int64
	tests     testRuns
	testTime  int64
	refusals  []refusalRow
	diff      *diffFigures
	ran       map[string]bool
	// uncountedRuns and uncountedTurns are the runs and turns recorded
	// without their counts; tokens and peak are --all's columns.
	uncountedRuns, uncountedTurns int
	tokens, peak                  int64

	// line is the measured line each record is read into, kept from one
	// record to the next.
	line measured
}

func newTraceFold(rp *replay) *traceFold {
	return &traceFold{rp: rp, types: []agentTypeRow{}, typeIndex: map[string]int{},
		byGate: map[model.Gate]map[string]trace.Tokens{}, shell: []shellRow{}, shellTime: map[string]int64{},
		refusals: []refusalRow{}, ran: map[string]bool{}}
}

// foldTrace folds the trace in dir with rp. The error is the trace's own.
func foldTrace(dir string, rp *replay) (*traceFold, error) {
	f := newTraceFold(rp)
	reading, err := trace.Each(dir, func(line []byte) {
		if l, ok := f.measure(line); ok {
			f.add(l)
		} else {
			f.skipped++
		}
	})
	if err != nil {
		return nil, err
	}
	f.skipped += reading.Skipped
	f.truncated, f.truncatedAt = reading.Truncated, reading.TruncatedAt
	return f, nil
}

// measure is a record's line in measured's shape, as the map Read decodes it
// into gives it: straight into the kept line where nothing could read
// otherwise, and through the map for any other line.
func (f *traceFold) measure(line []byte) (*measured, bool) {
	if plainLine(line) {
		models, tools := f.line.Models, f.line.Tools
		clear(models)
		clear(tools)
		f.line = measured{Models: models, Tools: tools}
		if json.Unmarshal(line, &f.line) != nil {
			return nil, false
		}
		return &f.line, true
	}
	// trace.Each gives only lines the map takes, so decoding the line and
	// encoding the map do not fail; decoding into measured fails where a
	// value has another type than its field.
	var rec trace.Record
	decoded := json.Unmarshal(line, &rec)
	raw, encoded := json.Marshal(rec)
	m := new(measured)
	if decoded != nil || encoded != nil || json.Unmarshal(raw, m) != nil {
		return nil, false
	}
	return m, true
}

// plainLine reports whether a line reads the same decoded straight into
// measured as through the map: no key with a capital or an escape, which a
// struct matches in any case and the map sorts first, and no number with a
// point or more digits than a float64 holds exactly, which the map's float64
// rounds or makes whole.
func plainLine(line []byte) bool {
	digits := 0
	for i := 0; i < len(line); i++ {
		// Outside a string, a line trace.Each gives holds no backslash.
		switch c := line[i]; {
		case c == '"':
			end, plain := plainString(line, i)
			if !plain {
				return false
			}
			i, digits = end, 0
		case c >= '0' && c <= '9':
			if digits++; digits > 15 {
				return false
			}
		case digits > 0 && (c == '.' || c == 'e' || c == 'E'):
			return false
		default:
			digits = 0
		}
	}
	return true
}

// plainString is the index of the quote that ends the string whose opening
// quote is at start, and whether the string is plain: a value always is, and
// a key where it has no capital and no escape, which could spell one.
func plainString(line []byte, start int) (end int, plain bool) {
	escaped := false
	end = start + 1
	for end < len(line) && line[end] != '"' {
		if line[end] == '\\' {
			// The escaped byte is the string's, even where it is a quote.
			escaped = true
			end++
		}
		end++
	}
	next := end + 1
	for next < len(line) && (line[next] == ' ' || line[next] == '\t') {
		next++
	}
	if next >= len(line) || line[next] != ':' {
		return end, true
	}
	if escaped {
		return end, false
	}
	for _, k := range line[start+1 : min(end, len(line))] {
		if k >= 'A' && k <= 'Z' {
			return end, false
		}
	}
	return end, true
}

// add folds one measured line into every figure.
func (f *traceFold) add(l *measured) {
	switch l.Kind {
	case trace.KindAgentRun:
		f.addRun(l)
		f.addTokens(l)
	case trace.KindTurn:
		if at, err := time.Parse(time.RFC3339Nano, l.At); err == nil {
			g := f.rp.gateAt(at)
			if f.byGate[g] == nil {
				f.byGate[g] = map[string]trace.Tokens{}
			}
			addTokens(f.byGate[g], l.Models)
		}
		if l.Responses == nil {
			f.uncountedTurns++
		}
		f.addTokens(l)
	case "shell":
		f.addShell(l)
	case "refusal":
		key := refusalRow{Rule: l.Rule, AgentType: l.AgentType, Code: l.Code}
		i := slices.IndexFunc(f.refusals, func(r refusalRow) bool {
			return r.Rule == key.Rule && r.AgentType == key.AgentType && r.Code == key.Code
		})
		if i < 0 {
			i = len(f.refusals)
			f.refusals = append(f.refusals, key)
		}
		f.refusals[i].Count++
	case "diff":
		d := l.diffFigures
		f.diff = &d
	}
}

// addRun is one agent run, for its agent type's row and the runs measured.
func (f *traceFold) addRun(l *measured) {
	f.ran[l.AgentID] = true
	if l.Responses == nil {
		f.uncountedRuns++
	}
	i, ok := f.typeIndex[l.AgentType]
	if !ok {
		i = len(f.types)
		f.typeIndex[l.AgentType] = i
		f.types = append(f.types, agentTypeRow{
			AgentType: l.AgentType, Models: map[string]trace.Tokens{}, Tools: map[string]int64{},
			Asked: []askedPair{}, ObservedModels: []string{}, ObservedEfforts: []string{},
		})
	}
	f.types[i].add(*l, f.rp)
}

// addTokens is a run's or a turn's tokens and context, for --all.
func (f *traceFold) addTokens(l *measured) {
	for _, t := range l.Models {
		f.tokens += t.Input + t.CacheRead + t.CacheWritten + t.Output
	}
	f.peak = max(f.peak, l.PeakContext)
}

// addShell is one shell command, by its class, and among the test runs.
func (f *traceFold) addShell(l *measured) {
	i := slices.IndexFunc(f.shell, func(r shellRow) bool { return r.Class == l.Class })
	if i < 0 {
		i = len(f.shell)
		f.shell = append(f.shell, shellRow{Class: l.Class})
	}
	f.shell[i].Count++
	if l.DurationMS != nil {
		f.shellTime[l.Class] += *l.DurationMS
		f.shell[i].Longest = max(f.shell[i].Longest, float64(*l.DurationMS)/1000)
	}
	if l.Class != shellpolicy.ClassTest {
		return
	}
	f.tests.Count++
	if l.DurationMS != nil {
		f.testTime += *l.DurationMS
	}
	switch l.Outcome {
	case "pass":
		f.tests.Passes++
	case "fail":
		f.tests.Failures++
	}
}

// agentTypeRows is the cost of each kind of agent, from its runs.
func (f *traceFold) agentTypeRows() []agentTypeRow {
	rows := f.types
	for i := range rows {
		rows[i].finish()
	}
	slices.SortFunc(rows, func(a, b agentTypeRow) int { return cmp.Compare(a.AgentType, b.AgentType) })
	return rows
}

// mainRows is the main conversation's tokens, by the gate in force when each
// turn ended.
func (f *traceFold) mainRows() []mainRow {
	rows := []mainRow{}
	for _, g := range append(slices.Clone(model.Gates), "") {
		if models, ok := f.byGate[g]; ok {
			rows = append(rows, mainRow{Gate: string(g), Models: models})
		}
	}
	return rows
}

// shellRows is the shell commands by class, and the test runs among them.
func (f *traceFold) shellRows() ([]shellRow, *testRuns) {
	rows := f.shell
	for i := range rows {
		rows[i].Total = float64(f.shellTime[rows[i].Class]) / 1000
	}
	tests := f.tests
	tests.Time = float64(f.testTime) / 1000
	slices.SortFunc(rows, func(a, b shellRow) int { return cmp.Compare(a.Class, b.Class) })
	return rows, &tests
}

// refusalRows counts the refusals by rule, agent type and code.
func (f *traceFold) refusalRows() []refusalRow {
	rows := f.refusals
	slices.SortFunc(rows, func(a, b refusalRow) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.AgentType, b.AgentType), cmp.Compare(a.Code, b.Code))
	})
	return rows
}

// unmeasured counts the subagent runs that ended with no agent_run.
func (f *traceFold) unmeasured() int {
	n := 0
	for id := range f.rp.endedIDs {
		if !f.ran[id] {
			n++
		}
	}
	return n
}
