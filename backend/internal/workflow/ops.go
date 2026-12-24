package workflow

import (
	"math/big"
	"sort"
	"time"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/transfers"
)

// ThreadID is the chat thread of a send; one thread per send.
func ThreadID(sendID string) string { return "thr_" + sendID }

const slaSeconds = 15 * 60 // lab SLA for security urgency

// Handoff backs create_ticket_handoff. It enriches the case Go already opened for a warning. If none exists yet
// (runtime failure, or an agent that could not record), it opens one and moves the held check to review.
func (w *Workflow) Handoff(sendID, summary string) (cases.Case, time.Time, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(sendID)
	if err != nil {
		return cases.Case{}, time.Time{}, err
	}
	if _, exists := w.Cases.ForSend(sendID); !exists {
		switch send.State {
		case transfers.HeldForCheck, transfers.PausedScamCheck, transfers.FallbackForm:
			w.Cases.OpenFromOutcome(sendID, summary, nil)
			if _, err := w.Transfer.Move(sendID, transfers.AwaitingCallback, transfers.Rules, "handoff", 0); err != nil {
				return cases.Case{}, time.Time{}, mapErr(err)
			}
		case transfers.AwaitingCallback:
			w.Cases.OpenFromOutcome(sendID, summary, nil)
		default:
			return cases.Case{}, time.Time{}, ErrNotAllowed
		}
	}
	cs := w.Cases.OpenFromOutcome(sendID, summary, nil)
	return cs, cs.OpenedAt.Add(slaSeconds * time.Second), nil
}

// Screen returns a fresh screening for a send's destination (backs check_address_risk).
func (w *Workflow) Screen(sendID string) (KYTResult, time.Time, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(sendID)
	if err != nil {
		return KYTResult{}, time.Time{}, err
	}
	r, err := w.kyt.Screen(send.DestinationRef)
	return r, w.now(), err
}

// Messages returns a copy of a send's thread in order.
func (w *Workflow) Messages(sendID string) []Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]Message, 0, len(w.threads[sendID]))
	for _, m := range w.threads[sendID] {
		out = append(out, *m)
	}
	return out
}

// Explanations returns the approved customer sentences for reason codes in a locale, in code order.
func (w *Workflow) Explanations(codes []string, locale string) []string {
	out := []string{}
	for _, c := range codes {
		if s := w.Rules.Explanations[c][locale]; s != "" {
			out = append(out, s)
		}
	}
	return out
}

// CheckView is what the app and the agent need to know about a send's scam check.
type CheckView struct {
	Status    string // active | completed | escalated | cancelled
	Revision  int64
	Answers   []Answer
	Signals   []Signal
	Finalized bool
}

func (w *Workflow) Check(sendID string) CheckView {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(sendID)
	if err != nil {
		return CheckView{}
	}
	c := w.scams[sendID]
	v := CheckView{Status: "active"}
	if c != nil {
		v.Revision, v.Answers, v.Signals, v.Finalized = c.Revision, append([]Answer(nil), c.Answers...), append([]Signal(nil), c.Signals...), c.Finalized
	}
	switch {
	case send.State == transfers.Cancelled:
		v.Status = "cancelled"
	case send.State == transfers.AwaitingCallback:
		v.Status = "escalated"
	case v.Finalized, send.State == transfers.Queued, send.State == transfers.CoolingOff, send.State == transfers.Signing,
		send.State == transfers.Submitted, send.State == transfers.Confirmed:
		v.Status = "completed"
	}
	return v
}

// NextStep is the routing hint returned by record_scam_answers; it grants the agent no permission over money.
func (w *Workflow) NextStep(res EvidenceResult, finalized bool) string {
	switch {
	case res.State == transfers.AwaitingCallback:
		return "fraud_review"
	case finalized && (res.State == transfers.CoolingOff || res.State == transfers.Queued):
		return "rules_decide"
	}
	return "continue_check"
}

// History returns an account's sends newest first, for get_send_history, with the median USD amount.
func (w *Workflow) History(acct string, days int) ([]transfers.Send, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cut := w.now().Add(-time.Duration(days) * 24 * time.Hour)
	var out []transfers.Send
	for _, s := range w.Transfer.List(acct) {
		if !s.CreatedAt.Before(cut) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt) || out[i].CreatedAt.Equal(out[j].CreatedAt) && out[i].ID > out[j].ID
	})
	return out, median(out)
}

// median is the exact median of USD amounts as a two-place decimal string ("0.00" when there are none).
func median(sends []transfers.Send) string {
	if len(sends) == 0 {
		return "0.00"
	}
	vals := make([]*big.Rat, len(sends))
	for i, s := range sends {
		vals[i] = rat(s.AmountUSD)
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i].Cmp(vals[j]) < 0 })
	n := len(vals)
	if n%2 == 1 {
		return vals[n/2].FloatString(2)
	}
	mid := new(big.Rat).Add(vals[n/2-1], vals[n/2])
	return mid.Quo(mid, big.NewRat(2, 1)).FloatString(2)
}

func (w *Workflow) Now() time.Time { return w.now() }

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		r = new(big.Rat)
	}
	return r
}

// DestinationDisplay is the first six and last four characters of the destination, for screens (restricted otherwise).
func (w *Workflow) DestinationDisplay(sendID string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	a := w.rawDest[sendID]
	if len(a) <= 10 {
		return a
	}
	return a[:6] + "…" + a[len(a)-4:]
}

// LogCallback records a call back on a case under the workflow lock, so approvals are dropped atomically.
func (w *Workflow) LogCallback(caseID, staff string, cb cases.Callback) (cases.Callback, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Cases.LogCallback(caseID, staff, cb)
}
