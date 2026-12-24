package workflow

import (
	"fmt"
	"math/big"
	"sort"
	"time"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/risk"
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

// Form is the three-question fallback form (F1 to F3). Booleans: true means the customer answered yes.
type Form struct {
	F1, F2, F3       bool
	ExpectedRevision int64
}

var formText = map[string][2]string{"en": {"No", "Yes"}, "es": {"No", "Sí"}}

// SubmitForm records the form as three server-created customer messages and applies the release policy. All false
// completes the form's coverage only; any true is a warning and the send goes to review. Only one completion commits.
func (w *Workflow) SubmitForm(acct, sendID, locale string, f Form) (transfers.Send, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(sendID)
	if err != nil || send.AccountID != acct {
		return transfers.Send{}, transfers.ErrNotFound
	}
	if send.State != transfers.FallbackForm {
		return transfers.Send{}, ErrNotAllowed
	}
	c := w.checkFor(sendID)
	if f.ExpectedRevision != c.Revision {
		return transfers.Send{}, ErrConflict
	}
	words, ok := formText[locale]
	if !ok {
		words = formText["en"]
	}
	for i, yes := range []bool{f.F1, f.F2, f.F3} {
		qid, class, txt := fmt.Sprintf("F%d", i+1), "no", words[0]
		if yes {
			class, txt = "yes", words[1]
		}
		m := w.add(&Message{SendID: sendID, Role: "customer", Text: txt, QuestionID: qid, Processed: true})
		c.Answers = append(c.Answers, Answer{qid, m.ID, txt, class})
	}
	c.Revision++
	c.Finalized, c.Completion = true, "all_answered"
	if err := w.evaluate(sendID); err != nil {
		return transfers.Send{}, err
	}
	return w.Transfer.Get(sendID)
}

// SetRules swaps the active rule set. Sends already scored keep the version they were scored with.
func (w *Workflow) SetRules(r *risk.Rules) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Rules = r
}

// ActiveRules returns the rule set now in force.
func (w *Workflow) ActiveRules() *risk.Rules {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Rules
}

// AccountEvent adjusts an account's profile for lab scenarios: a security change, a fiat deposit or a new device.
func (w *Workflow) AccountEvent(acct, kind, amountUSD string, occurred time.Time, deviceID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	p, ok := w.profiles[acct]
	if !ok {
		return transfers.ErrNotFound
	}
	hours := int(w.now().Sub(occurred).Hours())
	if hours < 0 {
		hours = 0
	}
	switch kind {
	case "security_change":
		p.HoursSinceSecurityChange = hours
	case "new_device":
		p.DeviceAgeHours = hours
	case "fiat_deposit":
		amt, ok := new(big.Rat).SetString(amountUSD)
		if !ok || amt.Sign() < 0 {
			return ErrInvalid
		}
		if hours <= 72 {
			cur, _ := new(big.Rat).SetString(p.FiatDeposit72hUSD)
			if cur == nil {
				cur = new(big.Rat)
			}
			p.FiatDeposit72hUSD = new(big.Rat).Add(cur, amt).FloatString(2)
		}
	default:
		return ErrInvalid
	}
	w.profiles[acct] = p
	return nil
}
