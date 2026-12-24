package workflow

import (
	"math/big"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/platform/custody"
)

type ApproveOutcome struct {
	Released bool
	State    transfers.State
}

// Approve records one officer's approval and, on the second distinct officer, releases the send. Severe signals need
// the second callback first; screening is fresh; a send is never released to queued when a severe signal is on the case.
func (w *Workflow) Approve(caseID, officer string, revision int64, callbackID, idemKey string) (ApproveOutcome, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cs, err := w.Cases.Get(caseID)
	if err != nil {
		return ApproveOutcome{}, err
	}
	send, err := w.Transfer.Get(cs.SendID)
	if err != nil {
		return ApproveOutcome{}, err
	}
	if cs.Status != "open" || send.State != transfers.AwaitingCallback {
		return ApproveOutcome{}, ErrNotReleasable
	}
	if w.unprocessed(send.ID) {
		return ApproveOutcome{}, ErrNotReleasable // accepted customer messages are still unprocessed
	}
	target := risk.StaffReleaseTarget(send.FirstUse, cs.Signals, cs.GoodCallbackTimes(), int64(w.cfg.SecondCallbackGap.Seconds()))
	if target == "callback_required" {
		return ApproveOutcome{State: send.State}, cases.ErrCallbackRequired
	}
	res, err := w.Cases.Approve(caseID, officer, revision, callbackID, idemKey)
	if err != nil {
		return ApproveOutcome{}, err
	}
	if !res.Eligible {
		return ApproveOutcome{State: send.State}, nil
	}
	kyt, err := w.kyt.Screen(send.DestinationRef)
	if err != nil {
		return ApproveOutcome{State: send.State}, ErrNotReleasable // screening unavailable: keep the hold, retry later
	}
	if kyt.Risk == "high" || kyt.Risk == "sanctioned" || w.watch[send.DestinationRef] {
		_ = w.applyRulesTarget(send, transfers.Blocked, nil)
		return ApproveOutcome{State: transfers.Blocked}, ErrNotReleasable
	}
	if kyt.Risk != "low" {
		return ApproveOutcome{State: send.State}, ErrNotReleasable
	}
	moved, err := w.Transfer.Move(send.ID, transfers.State(target), transfers.Staff, "two_approvals", 0)
	if err != nil {
		return ApproveOutcome{}, mapErr(err)
	}
	w.Cases.Close(send.ID, "released", officer)
	return ApproveOutcome{true, moved.State}, nil
}

// Reject cancels the send, returns the funds, and adds the address to the watchlist when the officer confirms a scam.
func (w *Workflow) Reject(caseID, officer string, confirmedScam bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	cs, confirmed, err := w.Cases.Reject(caseID, officer, confirmedScam)
	if err != nil {
		return err
	}
	send, _ := w.Transfer.Get(cs.SendID)
	if _, err := w.Transfer.Cancel(send.AccountID, send.ID, transfers.Staff, "rejected"); err != nil {
		return mapErr(err)
	}
	w.Ledger.Release(send.ID)
	if confirmed {
		w.watch[send.DestinationRef] = true
	}
	return nil
}

// ExpireCoolingOff moves sends whose cooling-off ended to queued, after a fresh screening. A medium result sends the
// send back to review, a prohibited one blocks it, an unavailable one leaves it for the next pass.
func (w *Workflow) ExpireCoolingOff() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	queued := 0
	for _, id := range w.Transfer.Due(transfers.CoolingOff, w.cfg.CoolingOff) {
		send, _ := w.Transfer.Get(id)
		kyt, err := w.kyt.Screen(send.DestinationRef)
		switch {
		case err != nil:
			continue
		case kyt.Risk == "high" || kyt.Risk == "sanctioned" || w.watch[send.DestinationRef]:
			_ = w.applyRulesTarget(send, transfers.Blocked, nil)
		case kyt.Risk == "medium":
			_ = w.applyRulesTarget(send, transfers.AwaitingCallback, nil)
		case kyt.Risk == "low":
			if _, err := w.Transfer.Move(id, transfers.Queued, transfers.System, "cooling_off_ended", 0); err == nil {
				queued++
			}
		}
	}
	return queued
}

// ExpireHolds cancels sends that waited in awaiting_callback past the hold limit. They are never released.
func (w *Workflow) ExpireHolds() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, id := range w.Transfer.Due(transfers.AwaitingCallback, w.cfg.MaxHold) {
		send, _ := w.Transfer.Get(id)
		if _, err := w.Transfer.Cancel(send.AccountID, id, transfers.System, "hold_limit"); err == nil {
			w.Ledger.Release(id)
			w.Cases.Close(id, "hold_limit", "system")
			n++
		}
	}
	return n
}

// ShowFallbackForm hands a held check to the form. A recorded warning selects review instead and keeps the case.
func (w *Workflow) ShowFallbackForm(sendID string) (transfers.State, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(sendID)
	if err != nil {
		return "", err
	}
	if c := w.scams[sendID]; c != nil && c.warning() {
		_ = w.applyRulesTarget(send, transfers.AwaitingCallback, c.signalCodes())
	} else if _, err := w.Transfer.Move(sendID, transfers.FallbackForm, transfers.System, "form_selected", 0); err != nil {
		return send.State, mapErr(err)
	}
	after, _ := w.Transfer.Get(sendID)
	return after.State, nil
}

// SignQueued is one pass of the fake signer: claim each queued send, sign it with custody, then settle.
func (w *Workflow) SignQueued(port custody.Port) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	signed := 0
	for _, id := range w.queuedIDs() {
		if _, err := w.Transfer.ClaimForSigning(id); err != nil {
			continue
		}
		if _, err := port.Sign(id); err != nil {
			if _, err := w.Transfer.Move(id, transfers.Failed, transfers.System, "provider_never_submitted", 0); err == nil {
				w.Ledger.Release(id)
			}
			continue
		}
		_, _ = w.Transfer.Move(id, transfers.Submitted, transfers.System, "submitted", 0)
		if send, err := w.Transfer.Move(id, transfers.Confirmed, transfers.System, "confirmed", 0); err == nil {
			w.Ledger.Settle(id)
			p := w.profiles[send.AccountID]
			if p.KnownDestinations == nil {
				p.KnownDestinations = map[string]bool{}
			}
			p.KnownDestinations[send.DestinationRef] = true
			w.profiles[send.AccountID] = p
			signed++
		}
	}
	return signed
}

func (w *Workflow) queuedIDs() []string {
	return w.Transfer.Due(transfers.Queued, 0)
}

// AmountUSD is a helper for tests and the API: the USD value of an amount at the lab price.
func (w *Workflow) AmountUSD(asset, amount string) string {
	a, _ := new(big.Rat).SetString(amount)
	return new(big.Rat).Mul(a, w.prices[asset]).FloatString(2)
}
