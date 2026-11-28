package model

import "slices"

// Maturity is how hard the loop tests and reviews one story (US-070): a proof
// of concept proves the happy path, a minimum viable product also handles the
// failures a user is likely to meet, and production is everything. It is not a
// gate and not the contract's phase.
type Maturity string

// The three maturities, lowest first.
const (
	MaturityPoC        Maturity = "poc"
	MaturityMVP        Maturity = "mvp"
	MaturityProduction Maturity = "production"
)

// Maturities lists every maturity in rank order, lowest first. Promote keeps
// a story's earlier record in a directory named for its level, so these are
// also the only names such a directory has.
var Maturities = []Maturity{MaturityPoC, MaturityMVP, MaturityProduction}

// HardeningFile is a story's list of the findings declined for its maturity,
// written by sdlc alone from the records' closings.
const HardeningFile = "HARDENING.md"

// Valid reports whether m is one of the three.
func (m Maturity) Valid() bool { return slices.Contains(Maturities, m) }

// Above reports whether m ranks higher than o. Both are read as valid ones.
func (m Maturity) Above(o Maturity) bool {
	return slices.Index(Maturities, m) > slices.Index(Maturities, o)
}

// MaturityNames is the three, as a sentence names them.
func MaturityNames() string { return "poc, mvp and production" }

// MaturityReason is the reason a finding is declined with when it asks for
// more than the level calls for.
func MaturityReason(m Maturity) string { return "maturity: " + string(m) }

// MaturityLevel is the maturity the story is worked at. An empty value, from a
// record an older sdlc saved, and any value that is not one of the three, from
// a hand edit or a merge, read as production, the strictest: a value the
// binary cannot rank never lowers the bar (THREATS E-3).
func (r *Record) MaturityLevel() Maturity {
	if m := Maturity(r.Maturity); m.Valid() {
		return m
	}
	return MaturityProduction
}

// DeclinedForMaturity reports whether a finding's latest closing declines it
// for the record's own level, below production, with exactly that reason: one
// that only starts so, or names another level, is an ordinary decline.
func (r *Record) DeclinedForMaturity(f Finding) bool {
	level := r.MaturityLevel()
	if level == MaturityProduction || len(f.Closings) == 0 {
		return false
	}
	last := f.Closings[len(f.Closings)-1]
	return last.As == ClosedDeclined && last.Reason == MaturityReason(level)
}

// LiftableForMaturity reports whether a block could be lifted by declining
// its findings for maturity: at the two gates that hold findings, never the
// verifier's, which is the floor's own check and reviews at neither, and never
// security's on a story the record marks security-sensitive, where its block
// is a bar the project already has (AC-6). The important findings counted are
// those listed, so a block that only counts one has nothing a decline names.
func (r *Record) LiftableForMaturity(rev Review) bool {
	if rev.Verdict != VerdictBlock || !rev.Gate.HoldsFindings() || r.MaturityLevel() == MaturityProduction {
		return false
	}
	if BaseRole(rev.Role) == "security" && r.SecuritySensitive() {
		return false
	}
	return slices.ContainsFunc(rev.Findings, func(f Finding) bool { return f.Importance == FindingImportant })
}

// LiftedForMaturity reports whether a liftable block has every important
// finding it lists declined for the record's level: it then stops nothing, and
// is no round that did not converge (AC-7).
func (r *Record) LiftedForMaturity(rev Review) bool {
	if !r.LiftableForMaturity(rev) {
		return false
	}
	for _, f := range rev.Findings {
		if f.Importance == FindingImportant && !r.DeclinedForMaturity(f) {
			return false
		}
	}
	return true
}

// StoppingBlocksSinceDecision is SinceDecision's count of a role's blocks at a
// gate, less those lifted for maturity and those that converge (US-128 AC-9),
// each taken away once. Each block event is written with its review, so the
// last n block reviews of the role at the gate are the n events.
func (r *Record) StoppingBlocksSinceDecision(g Gate, role string) int {
	n := r.SinceDecision(EventReview, ReviewEvent(g, role, VerdictBlock))
	stopping, seen := n, 0
	for i, rev := range slices.Backward(r.Reviews) {
		if seen == n {
			break
		}
		if rev.Gate != g || rev.Role != role || rev.Verdict != VerdictBlock {
			continue
		}
		seen++
		if converges, _, _ := r.Converges(i); converges || r.LiftedForMaturity(rev) {
			stopping--
		}
	}
	return stopping
}

// DeclineForMaturity is one finding declined for the record's level, with the
// review that listed it.
type DeclineForMaturity struct {
	Gate    Gate
	Role    string
	Finding Finding
}

// MaturityDeclines is every finding of the record's reviews declined for its
// level, in the order the reviews were recorded.
func (r *Record) MaturityDeclines() []DeclineForMaturity {
	var out []DeclineForMaturity
	for _, rev := range r.Reviews {
		for _, f := range rev.Findings {
			if r.DeclinedForMaturity(f) {
				out = append(out, DeclineForMaturity{Gate: rev.Gate, Role: rev.Role, Finding: f})
			}
		}
	}
	return out
}
