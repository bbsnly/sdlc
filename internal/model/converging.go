package model

import "strings"

// Converges reports whether the block at r.Reviews[i] is the rework
// converging (US-128 AC-9): it repeats none of its role's earlier findings at
// its gate, and names fewer important findings than the role's previous block
// there. Such a block still stops the gate, but is no round that failed to
// converge, so it does not count towards the review limit. now and before are
// the two counts it compared, given where it converges.
//
// Every earlier review of the role at the gate is compared, on the whole
// record: with only the block before it compared, a block repeating the first
// block's finding after a converging second one went uncounted (test review
// F-3). The role is matched exactly, so an arbiter's blocks are judged against
// its own (D-5). Where it is unsure -- no previous block, or a count nobody
// gave -- the block counts, which is today's answer.
//
// AC-9's "earlier findings on the story" is read as the role's at this gate
// (D-4): findings are numbered F-n by gate and role, and the limit a
// converging block does not count towards is the role's at the gate, so a
// finding the role raised at another gate is another review's, and repeating
// it here is not this rework going round again (verifier F-2).
func (r *Record) Converges(i int) (converges bool, now, before int) {
	if i < 0 || i >= len(r.Reviews) {
		return false, 0, 0
	}
	rev := r.Reviews[i]
	if rev.Verdict != VerdictBlock {
		return false, 0, 0
	}
	var earlier []Finding
	previous := -1
	for j, v := range r.Reviews[:i] {
		if v.Gate != rev.Gate || v.Role != rev.Role {
			continue
		}
		earlier = append(earlier, v.Findings...)
		if v.Verdict == VerdictBlock {
			previous = j
		}
	}
	if previous < 0 {
		return false, 0, 0
	}
	for _, f := range rev.Findings {
		if repeatsAny(f, earlier) {
			return false, 0, 0
		}
	}
	now, known := importantCount(rev)
	before, knownBefore := importantCount(r.Reviews[previous])
	if !known || !knownBefore || now >= before {
		return false, 0, 0
	}
	return true, now, before
}

// RoundTally is one round of one reviewer's important findings at a gate, as
// US-135 AC-7 sorts them. A nit is not counted.
type RoundTally struct {
	Round       int `json:"round"`
	New         int `json:"new"`
	Repeated    int `json:"repeated"`
	PreExisting int `json:"pre_existing"`
	// NotListed is the reviewer's own count where it listed no finding.
	NotListed int `json:"not_listed"`
}

// ReviewerTally is one reviewer name at one gate: how many rounds it took,
// whether its latest review is not a block, and each round's figures.
type ReviewerTally struct {
	Gate     Gate         `json:"gate"`
	Role     string       `json:"role"`
	Rounds   int          `json:"rounds"`
	Approved bool         `json:"approved"`
	ByRound  []RoundTally `json:"by_round"`
}

// ReviewerRounds is US-135 AC-7's figures, an entry for each reviewer name at
// each gate in the order the name first reviewed it, worked out as the record
// is read and written nowhere. A finding is repeated by the rule Converges
// uses (D-4), so the figure and the review limit never disagree about what a
// repeat is; an arbiter is a name of its own, as there. The latest review
// decides whether the name approved, and a note is not a block (D-5).
func (r *Record) ReviewerRounds() []ReviewerTally {
	out := []ReviewerTally{}
	at := map[string]int{}
	earlier := map[string][]Finding{}
	for _, rev := range r.Reviews {
		key := string(rev.Gate) + " " + rev.Role
		i, seen := at[key]
		if !seen {
			i = len(out)
			at[key] = i
			out = append(out, ReviewerTally{Gate: rev.Gate, Role: rev.Role})
		}
		t := &out[i]
		round := roundTally(rev, earlier[key])
		t.Rounds++
		round.Round = t.Rounds
		t.ByRound = append(t.ByRound, round)
		t.Approved = rev.Verdict != VerdictBlock
		earlier[key] = append(earlier[key], rev.Findings...)
	}
	return out
}

// roundTally sorts a review's important findings against the same name's
// earlier ones at the gate: repeated first, since a defect raised again is a
// round that did not fix it whether or not it is marked, then pre-existing,
// then new.
func roundTally(rev Review, earlier []Finding) RoundTally {
	var t RoundTally
	listed := 0
	for _, f := range rev.Findings {
		if f.Importance != FindingImportant {
			continue
		}
		listed++
		switch {
		case repeatsAny(f, earlier):
			t.Repeated++
		case f.PreExisting:
			t.PreExisting++
		default:
			t.New++
		}
	}
	n, _ := importantCount(rev)
	t.NotListed = n - listed
	return t
}

// importantCount is how many important findings a review names: those it
// lists, or, where it lists none at all, the reviewer's own count (D-6). A
// listed finding cannot be inflated with a bare number; the count stands in
// only where nothing is listed. false where neither was given.
func importantCount(rev Review) (int, bool) {
	if len(rev.Findings) == 0 {
		if rev.Important == nil {
			return 0, false
		}
		return *rev.Important, true
	}
	n := 0
	for _, f := range rev.Findings {
		if f.Importance == FindingImportant {
			n++
		}
	}
	return n, true
}

// repeatsAny reports whether f is one of earlier again: on the same path with
// the same text once its spacing and case are folded, or naming one of them by
// its id (D-4). The binary checks it without trusting the reviewer to say so.
func repeatsAny(f Finding, earlier []Finding) bool {
	text := foldedText(f.Text)
	named := namedFindings(f.Text)
	for _, e := range earlier {
		if e.Path == f.Path && foldedText(e.Text) == text {
			return true
		}
		if e.ID != "" && named[e.ID] {
			return true
		}
	}
	return false
}

func foldedText(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// namedFindings is every finding id text names as a whole word: F-, then
// digits, with no letter, digit or underscore either side.
func namedFindings(text string) map[string]bool {
	named := map[string]bool{}
	for i := 0; i+2 < len(text); i++ {
		if text[i] != 'F' || text[i+1] != '-' || (i > 0 && isWordByte(text[i-1])) {
			continue
		}
		j := i + 2
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j > i+2 && (j == len(text) || !isWordByte(text[j])) {
			named[text[i:j]] = true
		}
	}
	return named
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
