package cli

import (
	"maps"
	"slices"

	"github.com/bbsnly/sdlc/internal/model"
)

// A freeze after a person's late unfreeze (US-178): one that came after the
// story's implementation gate was recorded. Tests written before their code
// fail, so a freeze refuses a narrow run that passes. But once the code is
// written, a row added for coverage or to correct a wrong test cannot be seen
// to fail, and that refusal left a person's unfreeze with no way forward. So a
// passing run is frozen where the record shows the story's implementation gate
// recorded, as a pass or a fail, before a person's latest unfreeze, both since
// the cut. Nothing but the record's events opens it: no setting and no
// variable (AC-6), and an unfreeze only a person can write.

// Each outcome of the implementation gate as its event reads.
var (
	implementationPassed  = model.GateEvent(model.GateImplementation, model.GatePass)
	implementationFailed  = model.GateEvent(model.GateImplementation, model.GateFail)
	implementationPending = model.GateEvent(model.GateImplementation, model.GatePending)
)

// lateFreeze reads the record's events backwards from the last, and gives the
// index of the person's unfreeze that the freeze about to be taken follows, or
// -1, and whether a narrow run that passes may then be frozen.
func lateFreeze(record *model.Record) (at int, open bool) {
	at = -1
	for i, e := range slices.Backward(record.Events) {
		switch {
		// A new cut closes the rule wherever it is met, before the person's
		// unfreeze or after it: started afresh after an implementation gate
		// and a person's unfreeze, and frozen again with a test that passes,
		// a story would otherwise have it frozen against a cut that holds none
		// of the code, and is refused with SDLC-E0085 instead (security F-1).
		// So the cut closes it whatever at is. Only pending is held to an
		// unfreeze already met: the implementation gate set back to pending
		// before the unfreeze withdraws the outcome it had, as sdlc status
		// shows it, while one after it changes what status shows and not
		// what the freeze does (D-12, red-team F-9).
		case e.Type == model.EventLoopStart && e.Message == beganAfresh,
			at >= 0 && e.Type == model.EventGate && e.Message == implementationPending:
			return at, false
		case at >= 0:
			if e.Type == model.EventGate && (e.Message == implementationPassed || e.Message == implementationFailed) {
				return at, true
			}
		// A freeze, or the stop's lifting of a finished story's freeze, is
		// the latest: no person's unfreeze stands (D-4).
		case e.Type == freezeEvent || e.Type == unfreezeEvent && e.Message == finishedUnfreeze:
			return -1, false
		case e.Type == unfreezeEvent:
			at = i
		}
	}
	return at, false
}

// changedSinceLifted is the files of before, among since, whose content is not
// what the freeze a person lifted held, a file it did not hold included,
// sorted. Judged by content, a file changed and put back is not among them;
// kept to since, the files touched since the cut, nor is one put back as the
// cut has it (red-team F-3).
func changedSinceLifted(lifted, before map[string]string, since []string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(before)), func(name string) bool {
		held, ok := lifted[name]
		return ok && held == before[name] || !slices.Contains(since, name)
	})
}

// writtenBefore is what the freeze says of the tests it took after a person's
// late unfreeze, on stdout and on the record.
const writtenBefore = "pass against code written before them"

// refuseAHollowRun refuses a narrow run that passed, as tests that test nothing
// yet, unless the record now shows a person's late unfreeze. It is asked in
// the second pass, under the lock taken back, and before a freeze that stands
// is met, so that what happened while the lock was let go is judged too.
func (f *freezer) refuseAHollowRun(id string) error {
	if f.passing == nil {
		return nil
	}
	record, err := f.s.Record(id)
	if err == nil {
		if _, open := lateFreeze(record); !open {
			err = f.narrowPassed(f.ran.Name, *f.passing, f.ranLog)
		}
	}
	return err
}

// lateNote is what the record keeps of a freeze taken over a run that passed,
// with the freeze event that follows the person's unfreeze (US-178 AC-2, D-3):
// the files, and never the command's text, which can hold a token.
func (f *freezer) lateNote() string {
	if f.passing == nil {
		return ""
	}
	return "; " + f.ran.Name + " passed over " + quoteAll(f.passedOver) + ", which " + writtenBefore +
		", after a person's unfreeze"
}
