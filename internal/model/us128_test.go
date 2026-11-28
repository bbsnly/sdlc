package model

// US-128, the model's share: the freeze file keeps each frozen file's blob id
// (AC-3), the record keeps the trunk test files taken as the clean merge
// (AC-1), and a converging block is not a stopping block (AC-9, D-4 to D-6).
// The counting rule is StoppingBlocksSinceDecision's, which every count of a
// role's blocks reads (cli's stoppingBlocks), as the maturity lift is: one
// rule, so the arbiter, the hand-over and the out-of-turn refusal cannot
// disagree (D-5). The rows name no symbol the story has still to write, so the
// new fields are read through their JSON.
//
// Helpers carry a u128 prefix; the maturity rows' builders are us070's.

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
)

// u128Blob is a full git object id, as `git hash-object` prints it.
const u128Blob = "3b18e512dba79e4c8300dd08aeb37f8e728b8dad"

// u128Again is v marshalled, decoded into a fresh T, and marshalled again,
// read back as a JSON object.
func u128Again[T any](t *testing.T, raw string) map[string]any {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	return back
}

// AC-3: a lock that names a blob for each frozen file keeps it when it is read
// and written again, beside the files' hashes.
func TestAC3ALockKeepsTheBlobIdOfEachFrozenFileThroughARoundTrip(t *testing.T) {
	t.Parallel()
	raw := `{"schema":"` + LockSchema + `","story":"US-001","at":"2026-11-27T09:00:00Z",` +
		`"files":{"invoice_test.go":"` + "aa" + `"},"blobs":{"invoice_test.go":"` + u128Blob + `"}}`
	back := u128Again[Lock](t, raw)
	blobs, ok := back["blobs"].(map[string]any)
	if !ok || !maps.Equal(blobs, map[string]any{"invoice_test.go": u128Blob}) {
		t.Errorf("AC-3 the lock read and written again has blobs %v, want invoice_test.go -> %s", back["blobs"], u128Blob)
	}
	if files, _ := back["files"].(map[string]any); files["invoice_test.go"] != "aa" {
		t.Errorf("AC-3 the round trip lost the files' hashes: %v", back["files"])
	}
}

// AC-3: a lock written before the story has no blob ids, and writing it again
// adds none, so it still reads as the lock today's rule judges.
func TestAC3ALockWithNoBlobIdsIsWrittenWithNone(t *testing.T) {
	t.Parallel()
	out, err := json.Marshal(NewLock("US-001", map[string]string{"invoice_test.go": "aa"}, us070At))
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if _, ok := back["blobs"]; ok {
		t.Errorf("AC-3 a lock with no blob ids is written with a blobs field: %s", out)
	}
}

// AC-1: the record's trunk_tests keeps the files taken as the clean merge of
// the frozen copy and trunk's, beside those taken as trunk's and those gone.
func TestAC1TheRecordKeepsTheTrunkTestFilesTakenAsTheCleanMergeThroughARoundTrip(t *testing.T) {
	t.Parallel()
	raw := `{"commit":"` + u128Blob + `","files":["ledger_test.go"],"merged":["shared_test.go"]}`
	back := u128Again[TrunkTests](t, raw)
	merged, _ := back["merged"].([]any)
	if !slices.Equal(merged, []any{"shared_test.go"}) {
		t.Errorf("AC-1 trunk_tests read and written again has merged %v, want [shared_test.go]", back["merged"])
	}
	if files, _ := back["files"].([]any); !slices.Equal(files, []any{"ledger_test.go"}) {
		t.Errorf("AC-1 the round trip lost the files taken as trunk's: %v", back["files"])
	}
	if again := u128Again[TrunkTests](t, `{"commit":"`+u128Blob+`"}`); again["merged"] != nil {
		t.Errorf("AC-1 trunk_tests with nothing merged is written with a merged field: %v", again)
	}
}

// u128Imp is an important finding at path.
func u128Imp(path, text string) Finding {
	return Finding{Importance: FindingImportant, Path: path, Text: text}
}

func u128Nit(text string) Finding { return Finding{Importance: FindingNit, Text: text} }

// AC-9, D-4 and D-6: blocks that each repeat none of the role's earlier
// findings and list fewer important findings than the block before them are
// converging, and only the first of them stops: a 3, 2, 1 chain is one
// stopping block, not three.
func TestAC9AConvergingBlockIsNotAStoppingBlock(t *testing.T) {
	t.Parallel()
	r := us070Record("production", false)
	us070Blocked(r, GateDesignReview, "architect", u128Imp("a.go", "one"), u128Imp("b.go", "two"), u128Imp("c.go", "three"))
	us070Blocked(r, GateDesignReview, "architect", u128Imp("d.go", "four"), u128Imp("e.go", "five"))
	us070Blocked(r, GateDesignReview, "architect", u128Imp("f.go", "six"))
	if got := r.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != 1 {
		t.Errorf("AC-9 a 3, 2, 1 chain of new findings is %d stopping blocks, want 1", got)
	}
}

// AC-9 with D-4 and D-6: what still counts. A block that repeats an earlier
// finding of the role at the gate (same path, the text the same once spacing
// and case are folded), or names it by its F-n, counts; so does one with as
// many important findings as the block before it, nits not counted; and so
// does another role's or another gate's.
func TestAC9ABlockThatRepeatsOrDoesNotNarrowIsAStoppingBlock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		second []Finding
		want   int
	}{
		{"AC-9 repeats an earlier finding, respaced", []Finding{u128Imp("a.go", "the  total is  not checked")}, 2},
		{"AC-9 repeats an earlier finding, in another case", []Finding{u128Imp("a.go", "The total is not checked")}, 2},
		{"AC-9 names an earlier finding by its F-n", []Finding{u128Imp("z.go", "F-1 is still open")}, 2},
		{"AC-9 as many important findings", []Finding{u128Imp("y.go", "new one"), u128Imp("x.go", "new two")}, 2},
		{"AC-9 fewer important findings and more nits", []Finding{u128Imp("y.go", "new one"), u128Nit("n1"), u128Nit("n2"), u128Nit("n3")}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := us070Record("production", false)
			us070Blocked(r, GateCodeReview, "security", u128Imp("a.go", "the total is not checked"), u128Imp("b.go", "the rate is not checked"))
			us070Blocked(r, GateCodeReview, "security", c.second...)
			us070Blocked(r, GateCodeReview, "perf", u128Imp("q.go", "another role's"))
			us070Blocked(r, GateDesignReview, "security", u128Imp("r.go", "another gate's"))
			if got := r.StoppingBlocksSinceDecision(GateCodeReview, "security"); got != c.want {
				t.Errorf("%s: %d stopping blocks, want %d", c.name, got, c.want)
			}
		})
	}
}

// AC-9 with D-6: where a block lists no finding, the reviewer's own count of
// important findings stands in for the list.
func TestAC9ABlockWithNoListedFindingsIsJudgedByItsCount(t *testing.T) {
	t.Parallel()
	count := func(n int) Review {
		rev := us070Block(GateCodeReview, "security")
		rev.Important = &n
		return rev
	}
	r := us070Record("production", false)
	for _, n := range []int{3, 2, 2} {
		r.AddReview(count(n), us070At)
		r.Append(EventReview, ReviewEvent(GateCodeReview, "security", VerdictBlock), us070At)
	}
	if got := r.StoppingBlocksSinceDecision(GateCodeReview, "security"); got != 2 {
		t.Errorf("AC-9 blocks counting 3, 2 and 2 important findings, none listed, are %d stopping blocks, want 2", got)
	}
}

// AC-9 with D-4 (test review F-3): "repeats none of its earlier findings" is
// every earlier block of the role at the gate, not the one just before. In a
// chain of three new, two new and one, the two converge; the one that repeats
// a finding of the first, by its text or by its F-n, counts. So two blocks
// stop, and a check against the previous block alone, which makes it one, is
// refused.
func TestAC9ABlockRepeatingAFindingOfAnyEarlierBlockIsAStoppingBlock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		third Finding
	}{
		{"AC-9 the third repeats the first block's finding by its text", u128Imp("a.go", "One")},
		{"AC-9 the third names the first block's finding by its F-n", u128Imp("z.go", "F-1 is back")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := us070Record("production", false)
			us070Blocked(r, GateDesignReview, "architect", u128Imp("a.go", "one"), u128Imp("b.go", "two"), u128Imp("c.go", "three"))
			us070Blocked(r, GateDesignReview, "architect", u128Imp("d.go", "four"), u128Imp("e.go", "five"))
			us070Blocked(r, GateDesignReview, "architect", c.third)
			if got := r.StoppingBlocksSinceDecision(GateDesignReview, "architect"); got != 2 {
				t.Errorf("%s: %d stopping blocks, want 2: the first, and the third, which repeats it", c.name, got)
			}
		})
	}
}
