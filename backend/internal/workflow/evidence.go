package workflow

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
)

// Message is one stored chat message. Customer messages are unprocessed until the agent has recorded or dismissed them.
type Message struct {
	ID, SendID, Role, Text, QuestionID, ReplyTo string
	Seq                                         int
	Processed                                   bool
	At                                          time.Time
}

type Answer struct{ QuestionID, MessageID, Verbatim, Class string }
type Signal struct{ Code, Quote, MessageID, Source string }

type check struct {
	Revision   int64
	Answers    []Answer
	Signals    []Signal
	Completion string
	Finalized  bool
	replay     map[string]EvidenceResult
}

type EvidenceInput struct {
	SendID, Operation, IdemKey, CompletionReason, Summary string
	ExpectedRevision                                      int64
	Answers                                               []Answer
	Signals                                               []Signal
}

type EvidenceResult struct {
	Revision int64
	State    transfers.State
	CaseID   string
}

var completionReasons = map[string]bool{"all_answered": true, "remote_access": true, "turn_limit": true, "budget_limit": true,
	"model_unavailable": true, "customer_abandoned": true}

func (w *Workflow) thread(sendID string) []*Message { return w.threads[sendID] }

func (w *Workflow) find(sendID, id string) *Message {
	for _, m := range w.threads[sendID] {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// AddAgentMessage stores a delivered agent message; questionID is Q1..Q6 or reask_Qn for a question.
func (w *Workflow) AddAgentMessage(sendID, text, questionID string) Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.add(&Message{SendID: sendID, Role: "agent", Text: text, QuestionID: questionID, Processed: true})
}

// AddCustomerMessage stores a customer reply before any model sees it. replyTo is the agent message it answers.
func (w *Workflow) AddCustomerMessage(sendID, text, replyTo string) Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.add(&Message{SendID: sendID, Role: "customer", Text: text, ReplyTo: replyTo})
}

func (w *Workflow) add(m *Message) Message {
	w.seq++
	m.Seq, m.ID, m.At = w.seq, fmt.Sprintf("msg_%d", w.seq), w.now()
	w.threads[m.SendID] = append(w.threads[m.SendID], m)
	return *m
}

// MarkProcessed is for messages the agent handled without recording evidence.
func (w *Workflow) MarkProcessed(sendID, messageID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if m := w.find(sendID, messageID); m != nil {
		m.Processed = true
	}
}

func (w *Workflow) unprocessed(sendID string) bool {
	for _, m := range w.threads[sendID] {
		if m.Role == "customer" && !m.Processed {
			return true
		}
	}
	return false
}

func baseQuestion(q string) string { return strings.TrimPrefix(q, "reask_") }

func (w *Workflow) checkFor(sendID string) *check {
	if w.scams[sendID] == nil {
		w.scams[sendID] = &check{replay: map[string]EvidenceResult{}}
	}
	return w.scams[sendID]
}

// validateAnswer enforces provenance: a customer message in this thread, in reply to a delivered question, exact text.
func (w *Workflow) validateAnswer(c *check, in EvidenceInput, a Answer) error {
	m := w.find(in.SendID, a.MessageID)
	if m == nil || m.Role != "customer" {
		return ErrInvalid
	}
	if a.Verbatim != m.Text {
		return ErrVerbatim
	}
	q := w.find(in.SendID, m.ReplyTo)
	if q == nil || q.Role != "agent" || baseQuestion(q.QuestionID) != a.QuestionID || q.Seq > m.Seq {
		return ErrInvalid // the question was never delivered, or this message is not a reply to it
	}
	if a.Class != "yes" && a.Class != "no" && a.Class != "unclear" {
		return ErrInvalid
	}
	for _, old := range c.Answers {
		if old.QuestionID == a.QuestionID && old.MessageID == a.MessageID {
			return ErrConflict
		}
	}
	return nil
}

func (w *Workflow) validateSignal(sendID string, s Signal) error {
	if !w.codes[s.Code] || s.Quote == "" {
		return ErrInvalid
	}
	if s.Source == "send_note" {
		send, err := w.Transfer.Get(sendID)
		if err != nil || send.Note == nil || !strings.Contains(*send.Note, s.Quote) || s.MessageID != "" {
			return ErrInvalid
		}
		return nil
	}
	m := w.find(sendID, s.MessageID)
	if m == nil || m.Role != "customer" || !strings.Contains(m.Text, s.Quote) {
		return ErrInvalid
	}
	return nil
}

// RecordEvidence is record_scam_answers v2: append or finalize. Replays of an earlier key return the original result
// before any state check. A warning opens the fraud case in the same step, whatever the agent does afterwards.
func (w *Workflow) RecordEvidence(in EvidenceInput) (EvidenceResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	send, err := w.Transfer.Get(in.SendID)
	if err != nil {
		return EvidenceResult{}, err
	}
	c := w.checkFor(in.SendID)
	if r, ok := c.replay[in.IdemKey]; ok {
		return r, nil
	}
	if send.State != transfers.PausedScamCheck && send.State != transfers.AwaitingCallback {
		return EvidenceResult{}, ErrNotAllowed
	}
	if in.Operation != "append" && in.Operation != "finalize" {
		return EvidenceResult{}, ErrInvalid
	}
	if in.ExpectedRevision != c.Revision {
		return EvidenceResult{}, ErrConflict
	}
	if in.Operation == "finalize" && !completionReasons[in.CompletionReason] {
		return EvidenceResult{}, ErrInvalid
	}
	for _, a := range in.Answers {
		if err := w.validateAnswer(c, in, a); err != nil {
			return EvidenceResult{}, err
		}
	}
	for _, s := range in.Signals {
		if err := w.validateSignal(in.SendID, s); err != nil {
			return EvidenceResult{}, err
		}
	}
	if in.Operation == "finalize" {
		pending := w.unprocessed(in.SendID)
		for _, a := range in.Answers {
			if m := w.find(in.SendID, a.MessageID); m != nil && !m.Processed {
				pending = false // checked below, after this call marks them
			}
		}
		if pending {
			return EvidenceResult{}, ErrNotReleasable
		}
	}
	hadWarning := c.warning()
	for _, a := range in.Answers {
		c.Answers = append(c.Answers, a)
		w.find(in.SendID, a.MessageID).Processed = true
	}
	for _, s := range in.Signals {
		c.Signals = append(c.Signals, s)
		if m := w.find(in.SendID, s.MessageID); m != nil {
			m.Processed = true
		}
	}
	if len(in.Answers)+len(in.Signals) > 0 || in.Operation == "finalize" {
		c.Revision++
	}
	if in.Operation == "finalize" {
		c.Finalized, c.Completion = true, in.CompletionReason
		if in.CompletionReason == "remote_access" {
			c.Signals = append(c.Signals, Signal{Code: "remote_access", Source: "chat"})
		}
	}
	res := EvidenceResult{Revision: c.Revision}
	if c.warning() {
		codes := c.signalCodes()
		if _, exists := w.Cases.ForSend(in.SendID); exists && (len(in.Answers)+len(in.Signals) > 0 || hadWarning) {
			_, _ = w.Cases.NewEvidence(in.SendID, codes)
		}
		cs := w.Cases.OpenFromOutcome(in.SendID, in.Summary, codes)
		res.CaseID = cs.ID
		if send.State == transfers.PausedScamCheck {
			if _, err := w.Transfer.Move(in.SendID, transfers.AwaitingCallback, transfers.Rules, "warning_recorded", 0); err != nil {
				return EvidenceResult{}, err
			}
		}
	}
	if in.Operation == "finalize" {
		if err := w.evaluate(in.SendID); err != nil {
			return EvidenceResult{}, err
		}
	}
	after, _ := w.Transfer.Get(in.SendID)
	res.State = after.State
	c.replay[in.IdemKey] = res
	return res, nil
}

func (c *check) warning() bool {
	if len(c.Signals) > 0 {
		return true
	}
	for _, a := range c.Answers {
		if a.Class != "no" {
			return true
		}
	}
	return false
}

func (c *check) signalCodes() []string {
	var out []string
	for _, s := range c.Signals {
		out = append(out, s.Code)
	}
	return out
}

// evaluate applies the ordered release policy to a finished check with a fresh screening and a fresh residual score.
func (w *Workflow) evaluate(sendID string) error {
	send, _ := w.Transfer.Get(sendID)
	c := w.checkFor(sendID)
	in := risk.CheckInput{AnyFlag: c.warning(), FirstUse: send.FirstUse, Complete: c.Completion == "all_answered", ScreeningOK: true}
	kyt, err := w.kyt.Screen(send.DestinationRef)
	if err != nil {
		in.ScreeningOK, in.KYTRisk = false, "low"
	} else {
		in.KYTRisk = kyt.Risk
		usd, _ := new(big.Rat).SetString(send.AmountUSD)
		f := w.features(send.AccountID, SendInput{Note: send.Note}, usd, send.DestinationRef, kyt)
		in.Residual = w.Rules.Score(f)
		in.Blocked = w.watch[send.DestinationRef]
	}
	target, err := w.Rules.AfterCheck(in)
	if err != nil {
		return err
	}
	return w.applyRulesTarget(send, transfers.State(target), c.signalCodes())
}

func (w *Workflow) applyRulesTarget(send transfers.Send, target transfers.State, codes []string) error {
	if send.State == target {
		return nil
	}
	if tr, ok := w.Transfer.Model().Lookup(send.State, target); !ok || !tr.Allows(transfers.Rules) {
		return nil // rules cannot make this move (for example, out of awaiting_callback); a person must
	}
	if target == transfers.AwaitingCallback {
		w.Cases.OpenFromOutcome(send.ID, "", codes)
	}
	if _, err := w.Transfer.Move(send.ID, target, transfers.Rules, "release_policy", 0); err != nil {
		return err
	}
	if target == transfers.Blocked {
		w.Ledger.Release(send.ID)
		w.Cases.Close(send.ID, "blocked", "rules")
	}
	return nil
}
