package model

// US-132 AC-2(a), the model's share: the freeze keeps a snapshot of the
// story's acceptance criteria in tests.lock (D-3), so that a correction can be
// refused where a criterion moved since. The snapshot is a digest of the
// criteria, id, type and text, byte for byte: a zero-width character or a
// changed type is a change (THREATS T-7), a field of the story outside the
// criteria is not. The rows name no symbol the story has still to write: the
// lock's field is read through its JSON, and the digest through the method
// set, so this package compiles before either is written. The test plan names
// both: the field "criteria", and func (s Story) CriteriaDigest() string.
//
// Helpers carry a u132 prefix.

import (
	"reflect"
	"testing"
)

// u132Digest is s.CriteriaDigest(), asked through the method set.
func u132Digest(t *testing.T, s Story) string {
	t.Helper()
	m := reflect.ValueOf(s).MethodByName("CriteriaDigest")
	if !m.IsValid() {
		t.Fatal("AC-2 Story has no CriteriaDigest method: the freeze snapshots the criteria with " +
			"func (s Story) CriteriaDigest() string")
	}
	f, ok := reflect.TypeAssert[func() string](m)
	if !ok {
		t.Fatalf("AC-2 Story.CriteriaDigest is %s, want func() string", m.Type())
	}
	return f()
}

func u132Story() Story {
	return Story{ID: "US-001", Title: "Story US-001", Status: StatusInProgress, AcceptanceCriteria: []AcceptanceCriterion{
		{ID: "AC-1", Type: "WHEN", Text: "WHEN a total is zero, the invoice shall be refused."},
		{ID: "AC-2", Type: "ubiquitous", Text: "A refund shall return the whole total."},
	}}
}

// AC-2(a): a lock that holds the criteria snapshot keeps it when it is read
// and written again.
func TestAC2ALockKeepsTheCriteriaSnapshotThroughARoundTrip(t *testing.T) {
	t.Parallel()
	const digest = "sha256:5f1d3b6c0a9e4b7d8c2f1e0a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e"
	raw := `{"schema":"` + LockSchema + `","story":"US-001","at":"2026-11-28T09:00:00Z",` +
		`"files":{"invoice_test.go":"aa"},"blobs":{"invoice_test.go":"` + u128Blob + `"},"criteria":"` + digest + `"}`
	back := u128Again[Lock](t, raw)
	if back["criteria"] != digest {
		t.Errorf("AC-2(a) the lock read and written again has criteria %v, want %s", back["criteria"], digest)
	}
}

// AC-2(a) with THREATS T-7: the digest is the same for the same criteria,
// whatever else of the story changes, and differs for any byte of an id, a
// type or a text, and for a criterion added or the order changed.
func TestAC2TheCriteriaDigestChangesWithEveryByteOfACriterionAndNothingElse(t *testing.T) {
	t.Parallel()
	base := u132Digest(t, u132Story())
	if base == "" {
		t.Fatal("AC-2(a) the criteria digest is empty")
	}
	other := u132Story()
	other.Title, other.Status, other.NonGoals = "Another title", StatusReady, []string{"no refunds"}
	if got := u132Digest(t, other); got != base {
		t.Errorf("AC-2(a) the digest changed with the story's title, status and non-goals: %s, want %s", got, base)
	}
	for _, tc := range []struct {
		name   string
		change func(s *Story)
	}{
		{"AC-2a a zero-width space in a text", func(s *Story) { s.AcceptanceCriteria[0].Text += "\u200b" }},
		{"AC-2a a trailing space in a text", func(s *Story) { s.AcceptanceCriteria[0].Text += " " }},
		{"AC-2a a type", func(s *Story) { s.AcceptanceCriteria[1].Type = "WHEN" }},
		{"AC-2a an id", func(s *Story) { s.AcceptanceCriteria[1].ID = "AC-3" }},
		{"AC-2a a criterion added", func(s *Story) {
			s.AcceptanceCriteria = append(s.AcceptanceCriteria, AcceptanceCriterion{ID: "AC-3", Text: "x"})
		}},
		{"AC-2a the order", func(s *Story) {
			c := s.AcceptanceCriteria
			c[0], c[1] = c[1], c[0]
		}},
		{"AC-2a a text moved into the type", func(s *Story) {
			c := &s.AcceptanceCriteria[1]
			c.Type, c.Text = c.Type+"A refund", " shall return the whole total."
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := u132Story()
			s.AcceptanceCriteria = append([]AcceptanceCriterion(nil), s.AcceptanceCriteria...)
			tc.change(&s)
			if got := u132Digest(t, s); got == base {
				t.Errorf("AC-2(a) the digest did not change: %s", got)
			}
		})
	}
}
