package planning

import (
	"context"
	"errors"
	"net/http"

	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// A refusal is how the web tier answers a request a planning rule refuses with `err`:
// 422, `reason` on its span, and `msg` saying why, on the form's `field` if not "", else
// above the page.
type refusal struct {
	err    error
	reason httpx.Refusal
	msg    web.Message
	field  string
}

// cycleRefusals are the refusals of opening, planning, deciding on and dropping a Cycle,
// and of marking its Delivery ordered.
var cycleRefusals = []refusal{
	{err: ErrUpcoming, reason: "a Cycle is already upcoming", msg: msgUpcoming},
	{err: ErrNoTargets, reason: "the Targets aren't set", msg: msgNoTargets},
	{err: ErrBusy, reason: "another planning Run is going or a Plan Proposal is pending", msg: msgBusy},
	{err: ErrPlanned, reason: "the Cycle already has a Plan", msg: msgPlanned},
	{err: ErrNothingLeft, reason: "no Slot of the Cycle is left to plan", msg: msgNothingLeft},
	{err: ErrNoNote, reason: "asking for changes needs a Planning Note", msg: msgNoNote, field: "note"},
	{err: ErrOrdered, reason: "the Delivery is marked ordered", msg: msgUndoOrderedFirst},
	{err: ErrNoPlan, reason: "the Cycle has no Plan", msg: msgOrderedNoPlan},
	{err: ErrProposalPending, reason: "a Plan Proposal of the Cycle is pending", msg: msgOrderedPending},
	{err: ErrBeingPlanned, reason: "a planning Run of the Cycle is going", msg: msgOrderedGoing},
	{err: ErrArrived, reason: "the Delivery has arrived", msg: msgOrderedArrived},
}

// deviationRefusals are the refusals of logging or removing a Slot's Deviation.
var deviationRefusals = []refusal{
	{err: ErrSwapAhead, reason: "a swap is logged only once its Slot has passed", msg: msgSwapAhead},
	{err: ErrSlotTooOld, reason: "the Slot is too old", msg: msgSlotTooOld},
	{err: ErrLoggedAhead, reason: "the Deviation was logged ahead, and its Slot has passed", msg: msgLoggedAhead},
	{err: ErrChangedSince, reason: "the Deviation was changed or removed since", msg: msgChangedSince},
	{err: ErrOutsideOpenCycle, reason: "the Slot is in no open Cycle", msg: msgOutsideOpenCycle},
}

// notPreparedRefusals are the refusals of logging or removing a Prep Session
// not prepared.
var notPreparedRefusals = []refusal{
	{err: ErrSlotTooOld, reason: "the Prep Session is too old", msg: msgNotPreparedTooOld},
	{err: ErrSwapAtePortion, reason: "a swap ate one of its Portions", msg: msgNotPreparedSwapAte},
	{err: ErrChangedSince, reason: "not prepared was removed since", msg: msgNotPreparedRemovedAlready},
}

// discardRefusals are the refusals of removing a discard.
var discardRefusals = []refusal{
	{err: ErrDiscardTooOld, reason: "the discard is too old", msg: msgDiscardTooOld},
	{err: ErrChangedSince, reason: "the discard was removed", msg: msgDiscardRemovedAlready},
}

// refusalIn is the refusal of `refusals` that `err` is, `ok` false when it is none.
func refusalIn(refusals []refusal, err error) (_ refusal, ok bool) {
	for _, rf := range refusals {
		if errors.Is(err, rf.err) {
			return rf, true
		}
	}
	return refusal{}, false
}

// refusalOf is the refusal of `refusals` that `err` is. When `err` is none of them, it
// answers `r` with a server error, doing `what`, and `ok` is false.
func (h Handlers) refusalOf(w http.ResponseWriter, r *http.Request, refusals []refusal, err error, what string) (_ refusal, ok bool) {
	rf, ok := refusalIn(refusals, err)
	if !ok {
		httpx.ServerError(w, r, h.Log, what, err)
	}
	return rf, ok
}

// fieldErrs is `rf`'s Message on its field, or nil when it has none.
func (rf refusal) fieldErrs(ctx context.Context) map[string]string {
	if rf.field == "" {
		return nil
	}
	return map[string]string{rf.field: web.T(ctx, rf.msg)}
}

// alertOf is the Message saying above the page why `err` refused, `ok` false when no
// refusal of `refusals` is `err` or it says why on a field.
func alertOf(refusals []refusal, err error) (msg web.Message, ok bool) {
	rf, ok := refusalIn(refusals, err)
	return rf.msg, ok && rf.field == ""
}
