package model

// US-070 unit rows for the maturity and the rules that read it. The cli and
// e2e rows drive these through the commands; these hold each rule beside its
// code, edge by edge, where a command reaches only the cases a walk makes.

import (
	"testing"
	"time"
)

var us070At = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)

// us070Record is a record at the maturity given, Gate 2 having found it
// security-sensitive or not.
func us070Record(maturity string, sensitive bool) *Record {
	r := NewRecord("US-001", us070At)
	r.Maturity = maturity
	r.SetSecuritySensitive(sensitive)
	return r
}

// us070Declined is a closing that declines a finding with the reason given.
func us070Declined(reason string) Closing {
	return Closing{At: Timestamp(us070At), As: ClosedDeclined, Reason: reason}
}

// us070Block is a block at gate by role listing the findings given.
func us070Block(gate Gate, role string, findings ...Finding) Review {
	return Review{Gate: gate, Role: role, Verdict: VerdictBlock, Findings: findings}
}

func us070Important(text string, closings ...Closing) Finding {
	return Finding{Importance: FindingImportant, Text: text, Closings: closings}
}

func TestAC1TheThreeMaturitiesAreTheOnlyValidOnesAndRankLowestFirst(t *testing.T) {
	t.Parallel()
	for _, m := range []Maturity{MaturityPoC, MaturityMVP, MaturityProduction} {
		if !m.Valid() {
			t.Errorf("AC-1 %q is not valid", m)
		}
	}
	for _, m := range []Maturity{"", "spike", "POC", "Production", " poc", "poc ", "prod"} {
		if m.Valid() {
			t.Errorf("AC-1 %q is valid, and only poc, mvp and production are", m)
		}
	}
	for _, c := range []struct {
		m, o  Maturity
		above bool
	}{
		{MaturityMVP, MaturityPoC, true},
		{MaturityProduction, MaturityMVP, true},
		{MaturityProduction, MaturityPoC, true},
		{MaturityPoC, MaturityMVP, false},
		{MaturityMVP, MaturityProduction, false},
		{MaturityPoC, MaturityPoC, false},
		{MaturityProduction, MaturityProduction, false},
	} {
		if got := c.m.Above(c.o); got != c.above {
			t.Errorf("AC-11 %s above %s = %v, want %v", c.m, c.o, got, c.above)
		}
	}
	if got := MaturityNames(); got != "poc, mvp and production" {
		t.Errorf("AC-1 MaturityNames() = %q", got)
	}
	if got := MaturityReason(MaturityMVP); got != "maturity: mvp" {
		t.Errorf("AC-7 MaturityReason(mvp) = %q, want the reason a decline for mvp gives", got)
	}
}

// AC-2, security F-4 and THREATS E-3: the record's own maturity where it is one
// of the three, and production, the strictest, for an empty one or any other.
func TestAC2ARecordIsWorkedAtItsOwnMaturityAndAtProductionForAnyOtherValue(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		value string
		want  Maturity
	}{
		{"poc", MaturityPoC}, {"mvp", MaturityMVP}, {"production", MaturityProduction},
		{"", MaturityProduction}, {"spike", MaturityProduction}, {"POC", MaturityProduction}, {" mvp", MaturityProduction},
	} {
		if got := us070Record(c.value, false).MaturityLevel(); got != c.want {
			t.Errorf("AC-2 a record of maturity %q is worked at %s, want %s", c.value, got, c.want)
		}
	}
}

// AC-7: a finding is declined for maturity by its latest closing alone, as
// declined, with exactly `maturity: <the record's level>`, and only below
// production.
func TestAC7AFindingIsDeclinedForMaturityOnlyByItsLatestClosingWithExactlyTheRecordsLevel(t *testing.T) {
	t.Parallel()
	fixed := Closing{At: Timestamp(us070At), As: ClosedFixed}
	for _, c := range []struct {
		name     string
		maturity string
		closings []Closing
		want     bool
	}{
		{"never closed", "poc", nil, false},
		{"declined as maturity: poc at poc", "poc", []Closing{us070Declined("maturity: poc")}, true},
		{"declined as maturity: mvp at mvp", "mvp", []Closing{us070Declined("maturity: mvp")}, true},
		{"declined so, then fixed", "poc", []Closing{us070Declined("maturity: poc"), fixed}, false},
		{"declined otherwise, then so", "poc", []Closing{us070Declined("another story's"), us070Declined("maturity: poc")}, true},
		{"declined so, then otherwise", "poc", []Closing{us070Declined("maturity: poc"), us070Declined("another story's")}, false},
		{"referred with the reason", "poc", []Closing{{As: ClosedReferred, Reason: "maturity: poc"}}, false},
		{"declined for another level", "poc", []Closing{us070Declined("maturity: mvp")}, false},
		{"a reason that only starts so", "poc", []Closing{us070Declined("maturity: poc and more")}, false},
		{"the level spelt otherwise", "poc", []Closing{us070Declined("maturity: POC")}, false},
		{"at production", "production", []Closing{us070Declined("maturity: production")}, false},
		{"a record of no maturity", "", []Closing{us070Declined("maturity: production")}, false},
		{"a record of a maturity outside the three", "spike", []Closing{us070Declined("maturity: spike")}, false},
	} {
		r := us070Record(c.maturity, false)
		if got := r.DeclinedForMaturity(us070Important("a negative total is not refused", c.closings...)); got != c.want {
			t.Errorf("AC-7 %s: declined for maturity = %v, want %v", c.name, got, c.want)
		}
	}
}

// AC-6, security F-1 and F-2, red-team F-3: a block can be lifted only at
// design_review and code_review, below production, when it lists an important
// finding, and never where it is security's on a security-sensitive story.
func TestAC6ABlockIsLiftableOnlyAtTheGatesThatHoldFindingsAndNeverForTheFloor(t *testing.T) {
	t.Parallel()
	open := us070Important("a negative total is not refused")
	nit := Finding{Importance: FindingNit, Text: "a stale comment"}
	for _, c := range []struct {
		name      string
		maturity  string
		sensitive bool
		rev       Review
		want      bool
	}{
		{"the architect's block at design_review", "poc", false, us070Block(GateDesignReview, "architect", open), true},
		{"the code reviewer's block at code_review, at mvp", "mvp", false, us070Block(GateCodeReview, "code-reviewer", open), true},
		{"the verifier's block", "poc", false, us070Block(GateVerifierReview, "verifier", open), false},
		{"the test reviewer's block", "poc", false, us070Block(GateTestsFrozen, "test-reviewer", open), false},
		{"an approve", "poc", false, Review{Gate: GateDesignReview, Role: "architect", Verdict: VerdictApprove, Findings: []Finding{open}}, false},
		{"a block at production", "production", false, us070Block(GateDesignReview, "architect", open), false},
		{"a block on a record of no maturity", "", false, us070Block(GateDesignReview, "architect", open), false},
		{"security's block on a sensitive story", "poc", true, us070Block(GateDesignReview, "security", open), false},
		{"an instance of security on a sensitive story", "poc", true, us070Block(GateCodeReview, "security-2", open), false},
		{"security's arbiter on a sensitive story", "poc", true, us070Block(GateDesignReview, "security-arbiter", open), false},
		{"security's block on a story that is not sensitive", "poc", false, us070Block(GateDesignReview, "security", open), true},
		{"the architect's block on a sensitive story", "poc", true, us070Block(GateDesignReview, "architect", open), true},
		{"a block that lists only a nit", "poc", false, us070Block(GateDesignReview, "architect", nit), false},
		{"a block that lists nothing", "poc", false, us070Block(GateDesignReview, "architect"), false},
	} {
		r := us070Record(c.maturity, c.sensitive)
		if got := r.LiftableForMaturity(c.rev); got != c.want {
			t.Errorf("AC-6 %s: liftable = %v, want %v", c.name, got, c.want)
		}
	}
}

// AC-7: a liftable block is lifted once every important finding it lists is
// declined for the record's level; its nits do not matter, and a block that
// cannot be lifted is not, whatever its findings say.
func TestAC7ABlockIsLiftedOnlyWhenEveryImportantFindingItListsIsDeclinedForTheRecordsLevel(t *testing.T) {
	t.Parallel()
	r := us070Record("poc", false)
	declined := us070Important("a negative total is not refused", us070Declined("maturity: poc"))
	open := us070Important("a refund is never checked")
	nit := Finding{Importance: FindingNit, Text: "a stale comment"}
	for _, c := range []struct {
		name string
		rev  Review
		want bool
	}{
		{"one of two important findings declined", us070Block(GateDesignReview, "architect", declined, open), false},
		{"both declined", us070Block(GateDesignReview, "architect", declined, declined), true},
		{"the important one declined and a nit open", us070Block(GateCodeReview, "code-reviewer", declined, nit), true},
		{"the verifier's, declined", us070Block(GateVerifierReview, "verifier", declined), false},
		{"declined for another level", us070Block(GateDesignReview, "architect",
			us070Important("x", us070Declined("maturity: mvp"))), false},
	} {
		if got := r.LiftedForMaturity(c.rev); got != c.want {
			t.Errorf("AC-7 %s: lifted = %v, want %v", c.name, got, c.want)
		}
	}
}

// us070Blocked adds a block by role at gate to r, with its event, as a review
// is saved, and returns its index among the reviews.
func us070Blocked(r *Record, gate Gate, role string, findings ...Finding) int {
	r.AddReview(us070Block(gate, role, findings...), us070At)
	r.Append(EventReview, ReviewEvent(gate, role, VerdictBlock), us070At)
	return len(r.Reviews) - 1
}

// us070Decline declines every important finding of the review at i.
func us070Decline(r *Record, i int, reason string) {
	for j := range r.Reviews[i].Findings {
		r.Reviews[i].Findings[j].Closings = append(r.Reviews[i].Findings[j].Closings, us070Declined(reason))
	}
}

// AC-7: the blocks that count towards the arbiter and the hand-over are the
// role's blocks at the gate since a person last answered, less those lifted for
// maturity; another role's, another gate's and those before the answer are not
// counted, and at production every block counts.
func TestAC7BlocksLiftedForMaturityAreNotCountedAmongTheStoppingOnes(t *testing.T) {
	t.Parallel()
	r := us070Record("poc", false)
	first := us070Blocked(r, GateDesignReview, "architect", us070Important("round 1"))
	us070Decline(r, first, "maturity: poc")
	r.Append(EventApproval, "a person answered", us070At)
	second := us070Blocked(r, GateDesignReview, "architect", us070Important("round 2"))
	third := us070Blocked(r, GateDesignReview, "architect", us070Important("round 3"))
	us070Blocked(r, GateDesignReview, "red-team", us070Important("not the architect's"))
	us070Blocked(r, GateCodeReview, "architect", us070Important("not this gate's"))
	if got := r.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != 2 {
		t.Errorf("AC-7 two blocks since the answer, neither declined: %d stopping, want 2", got)
	}
	us070Decline(r, third, "maturity: poc")
	if got := r.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != 1 {
		t.Errorf("AC-7 one of two declined for maturity: %d stopping, want 1", got)
	}
	us070Decline(r, second, "another story's")
	if got := r.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != 1 {
		t.Errorf("AC-7 the other declined for another reason: %d stopping, want 1", got)
	}
	if got := r.StoppingBlocksSinceDecision(GateCodeReview, "architect"); got != 1 {
		t.Errorf("AC-7 the code review's one block: %d stopping, want 1", got)
	}

	p := us070Record("production", false)
	for i := range 2 {
		us070Decline(p, us070Blocked(p, GateDesignReview, "architect", us070Important("round")), "maturity: production")
		if got := p.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != i+1 {
			t.Errorf("AC-6 at production, block %d declined as maturity: production: %d stopping, want %d", i+1, got, i+1)
		}
	}
}

// AC-7 and AC-12: the declines HARDENING.md, status and trace give are every
// finding of every review declined for the record's level, in review order,
// with the gate and role of its review, a nit among them; and none at
// production.
func TestAC7AC12TheDeclinesForMaturityAreEveryFindingSoDeclinedInReviewOrder(t *testing.T) {
	t.Parallel()
	build := func(maturity string) *Record {
		r := us070Record(maturity, false)
		r.AddReview(Review{Gate: GateDesignReview, Role: "architect", Verdict: VerdictApprove, Findings: []Finding{
			{Importance: FindingNit, Text: "no test for an empty invoice", Closings: []Closing{us070Declined("maturity: " + maturity)}},
			{Importance: FindingNit, Text: "a stale comment", Closings: []Closing{us070Declined("another story's")}},
		}}, us070At)
		r.AddReview(us070Block(GateCodeReview, "code-reviewer",
			us070Important("a negative total is not refused", us070Declined("maturity: "+maturity)),
			us070Important("a refund is never checked")), us070At)
		return r
	}
	got := build("poc").MaturityDeclines()
	want := []struct {
		gate       Gate
		role, text string
	}{
		{GateDesignReview, "architect", "no test for an empty invoice"},
		{GateCodeReview, "code-reviewer", "a negative total is not refused"},
	}
	if len(got) != len(want) {
		t.Fatalf("AC-7 %d declines for maturity, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Gate != w.gate || got[i].Role != w.role || got[i].Finding.Text != w.text {
			t.Errorf("AC-7 decline %d is %s %s %q, want %s %s %q", i+1, got[i].Gate, got[i].Role, got[i].Finding.Text, w.gate, w.role, w.text)
		}
	}
	if got[0].Finding.ID != "F-1" || got[1].Finding.ID != "F-1" {
		t.Errorf("AC-7 the declines keep their findings' ids: %q and %q", got[0].Finding.ID, got[1].Finding.ID)
	}
	if got := build("production").MaturityDeclines(); len(got) != 0 {
		t.Errorf("AC-6 at production there are declines for maturity: %+v", got)
	}
}
