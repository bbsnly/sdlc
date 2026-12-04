package model

// US-137: a story's real-run answer, kept on the record as a field and as
// real_run events, so that a binary which drops the field still knows a run is
// owed (AC-4, AC-5). The command-line tests in internal/cli drive these through
// `sdlc gate analysis pass --real-run` and `sdlc approve --ran`; these hold the
// record's own rules where the field and the events disagree.

import (
	"slices"
	"testing"
	"time"
)

var (
	us137At    = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	us137Later = time.Date(2026, 11, 3, 10, 30, 0, 0, time.UTC)
)

// us137Messages is the message of every real_run event on r, in order.
func us137Messages(r *Record) []string {
	var out []string
	for _, e := range r.Events {
		if e.Type == EventRealRun {
			out = append(out, e.Message)
		}
	}
	return out
}

func TestUS137AC4SetRealRunRecordsEachAnswerAsAnEvent(t *testing.T) {
	t.Parallel()
	var r Record
	r.SetRealRun(true, us137At)
	if now, ok := r.RealRunNow(); !ok || !now.Needed {
		t.Errorf("AC-4 after SetRealRun(true): RealRunNow = %+v, %v; want needed", now, ok)
	}
	r.SetRealRun(false, us137Later)
	if now, ok := r.RealRunNow(); !ok || now.Needed {
		t.Errorf("AC-4 after SetRealRun(false): RealRunNow = %+v, %v; want not needed", now, ok)
	}
	if got, want := us137Messages(&r), []string{"needed", "not-needed"}; !slices.Equal(got, want) || len(r.Events) != 2 {
		t.Fatalf("AC-4 real_run events = %q of %d events, want %q and nothing else", got, len(r.Events), want)
	}
	if r.Events[0].At != Timestamp(us137At) {
		t.Errorf("AC-4 the needed event is at %q, want %q", r.Events[0].At, Timestamp(us137At))
	}
	if r.Events[1].At != Timestamp(us137Later) {
		t.Errorf("AC-4 the not-needed event is at %q, want %q", r.Events[1].At, Timestamp(us137Later))
	}
}

func TestUS137AC4ARaiseToNeededKeepsARecordedRunAndAppendsNothing(t *testing.T) {
	t.Parallel()
	r := Record{RealRun: &RealRun{Needed: true, Ran: "ran it in a scratch repository", RanAt: Timestamp(us137At)}}
	r.SetRealRun(true, us137Later)
	if r.RealRun == nil || r.RealRun.Ran != "ran it in a scratch repository" || r.RealRun.RanAt != Timestamp(us137At) {
		t.Errorf("AC-4 SetRealRun(true) on a story already needed and run: RealRun = %+v, want the run kept", r.RealRun)
	}
	if len(r.Events) != 0 {
		t.Errorf("AC-4 SetRealRun(true) on a story already needed appended %v", r.Events)
	}
	if r.OwesRealRun() {
		t.Error("AC-5 a story whose run is recorded still owes one")
	}
}

func TestUS137AC5RecordRealRunRebuildsAFieldAnOlderBinaryDropped(t *testing.T) {
	t.Parallel()
	var r Record
	r.Append(EventRealRun, "needed", us137At)
	if !r.OwesRealRun() {
		t.Fatal("AC-5 a record whose last real_run event is needed does not owe a run")
	}
	r.RecordRealRun("ran it\nand it worked", "ran it / and it worked", us137Later)
	if r.RealRun == nil {
		t.Fatal("AC-5 RecordRealRun left the field nil")
	}
	want := RealRun{Needed: true, Ran: "ran it\nand it worked", RanAt: Timestamp(us137Later)}
	if *r.RealRun != want {
		t.Errorf("AC-5 RealRun = %+v, want %+v", *r.RealRun, want)
	}
	if got, want := us137Messages(&r), []string{"needed", "ran: ran it / and it worked"}; !slices.Equal(got, want) {
		t.Errorf("AC-5 real_run events = %q, want %q", got, want)
	}
	if r.OwesRealRun() {
		t.Error("AC-5 a story whose run is recorded still owes one")
	}
}

func TestUS137AC5RealRunNowRebuildsTheAnswerFromTheLastRealRunEvent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		events []Event
		want   RealRun
		ok     bool
		owes   bool
	}{
		{name: "AC5 no events", ok: false},
		{name: "AC5 only other events", events: []Event{
			{At: Timestamp(us137At), Type: "gate", Message: "needed"},
		}, ok: false},
		{name: "AC5 an unknown real_run message is passed over", events: []Event{
			{At: Timestamp(us137At), Type: EventRealRun, Message: "needed"},
			{At: Timestamp(us137Later), Type: EventRealRun, Message: "maybe"},
		}, want: RealRun{Needed: true}, ok: true, owes: true},
		{name: "AC5 needed, then a later event of another type", events: []Event{
			{At: Timestamp(us137At), Type: EventRealRun, Message: "needed"},
			{At: Timestamp(us137Later), Type: "gate", Message: "not-needed"},
		}, want: RealRun{Needed: true}, ok: true, owes: true},
		{name: "AC5 needed then not-needed", events: []Event{
			{At: Timestamp(us137At), Type: EventRealRun, Message: "needed"},
			{At: Timestamp(us137Later), Type: EventRealRun, Message: "not-needed"},
		}, want: RealRun{}, ok: true, owes: false},
		{name: "AC5 needed then ran", events: []Event{
			{At: Timestamp(us137At), Type: EventRealRun, Message: "needed"},
			{At: Timestamp(us137Later), Type: EventRealRun, Message: "ran: the smoke run passed"},
		}, want: RealRun{Needed: true, Ran: "the smoke run passed", RanAt: Timestamp(us137Later)}, ok: true, owes: false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := Record{Events: c.events}
			got, ok := r.RealRunNow()
			if ok != c.ok || got != c.want {
				t.Errorf("RealRunNow = %+v, %v; want %+v, %v", got, ok, c.want, c.ok)
			}
			if r.OwesRealRun() != c.owes {
				t.Errorf("OwesRealRun = %v, want %v", !c.owes, c.owes)
			}
		})
	}
}

func TestUS137AC5TheFieldWinsOverTheEvents(t *testing.T) {
	t.Parallel()
	r := Record{
		RealRun: &RealRun{Needed: true},
		Events:  []Event{{At: Timestamp(us137At), Type: EventRealRun, Message: "not-needed"}},
	}
	if got, ok := r.RealRunNow(); !ok || got != (RealRun{Needed: true}) {
		t.Errorf("AC-5 RealRunNow = %+v, %v; want the field's needed", got, ok)
	}
	if !r.OwesRealRun() {
		t.Error("AC-5 a needed run with none recorded is not owed")
	}
}
