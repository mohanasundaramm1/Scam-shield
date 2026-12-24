// Package cases is the fraud queue: one case per send, call-back log, and the two-officer approval rules (SS3.5, SS3.6).
// It decides who has approved what; workflow decides whether the send may move (screening, severe-signal timing).
package cases

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrNotFound         = errors.New("not_found")
	ErrNotAllowed       = errors.New("not_allowed")
	ErrSameApprover     = errors.New("same_approver")
	ErrCallbackRequired = errors.New("callback_required")
	ErrStaleRevision    = errors.New("conflict")
	ErrClosed           = errors.New("not_releasable")
)

type Callback struct {
	ID              string
	At              time.Time
	Staff           string
	UsedPhoneOnFile bool
	Reached         bool
	Outcome         string // genuine_confirmed, scam_suspected, no_answer, ...
	Notes           string // restricted
	Revision        int64  // evidence revision when it was logged
}

// Good reports whether this call back can support a release: right phone, reached, customer confirmed.
func (c Callback) Good() bool {
	return c.UsedPhoneOnFile && c.Reached && c.Outcome == "genuine_confirmed"
}

type Approval struct {
	ID, Staff, CallbackID string
	Revision              int64
	IdemKey               string
	At                    time.Time
}

type TimelineEntry struct {
	At          time.Time
	Kind, Actor string
}

type Case struct {
	ID, SendID, Queue, Urgency string
	Status                     string // open | closed
	Outcome                    string // released, rejected, blocked, customer_cancelled, hold_limit
	Summary                    string // restricted, untrusted
	Signals                    []string
	EvidenceRevision           int64
	Callbacks                  []Callback
	Approvals                  []Approval
	Timeline                   []TimelineEntry
	OpenedAt                   time.Time
}

type Service struct {
	mu     sync.Mutex
	now    func() time.Time
	byID   map[string]*Case
	bySend map[string]string
	n      int
}

func New(now func() time.Time) *Service {
	return &Service{now: now, byID: map[string]*Case{}, bySend: map[string]string{}}
}

func (s *Service) note(c *Case, kind, actor string) {
	c.Timeline = append(c.Timeline, TimelineEntry{s.now(), kind, actor})
}

// OpenFromOutcome opens the fraud/security case for a send or updates the open one (REQ-SSC-001). A second call
// returns the existing case. Signals are only ever added.
func (s *Service) OpenFromOutcome(sendID, summary string, signals []string) Case {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.bySend[sendID]; ok {
		c := s.byID[id]
		if c.Status == "open" {
			c.Signals = union(c.Signals, signals)
			if summary != "" {
				c.Summary = summary
			}
			return *c
		}
		return *c
	}
	s.n++
	c := &Case{ID: fmt.Sprintf("case_%d", s.n), SendID: sendID, Queue: "fraud", Urgency: "security", Status: "open",
		Summary: summary, Signals: union(nil, signals), OpenedAt: s.now()}
	s.byID[c.ID], s.bySend[sendID] = c, c.ID
	s.note(c, "opened", "system")
	return *c
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range append(append([]string{}, a...), b...) {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Service) ForSend(sendID string) (Case, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.bySend[sendID]
	if !ok {
		return Case{}, false
	}
	return *s.byID[id], true
}

func (s *Service) Get(id string) (Case, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.byID[id]
	if !ok {
		return Case{}, ErrNotFound
	}
	return *c, nil
}

// List returns cases for the queue, most urgent then oldest first.
func (s *Service) List(status string) []Case {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Case
	for _, c := range s.byID {
		if status == "" || c.Status == status {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].OpenedAt.Before(out[j].OpenedAt) || out[i].OpenedAt.Equal(out[j].OpenedAt) && out[i].ID < out[j].ID
	})
	return out
}

// NewEvidence raises the evidence revision and drops every approval (REQ-SSC rule 3).
func (s *Service) NewEvidence(sendID string, signals []string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.openCase(sendID)
	if !ok {
		return 0, ErrNotFound
	}
	c.EvidenceRevision++
	c.Approvals = nil
	c.Signals = union(c.Signals, signals)
	s.note(c, "new_evidence", "agent")
	return c.EvidenceRevision, nil
}

func (s *Service) openCase(sendID string) (*Case, bool) {
	id, ok := s.bySend[sendID]
	if !ok || s.byID[id].Status != "open" {
		return nil, false
	}
	return s.byID[id], true
}

// LogCallback records a call attempt. Another callback invalidates all approvals.
func (s *Service) LogCallback(caseID, staff string, in Callback) (Callback, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.byID[caseID]
	if !ok {
		return Callback{}, ErrNotFound
	}
	if c.Status != "open" {
		return Callback{}, ErrClosed
	}
	in.ID, in.At, in.Staff, in.Revision = fmt.Sprintf("%s_cb%d", c.ID, len(c.Callbacks)+1), s.now(), staff, c.EvidenceRevision
	c.Callbacks = append(c.Callbacks, in)
	c.Approvals = nil
	s.note(c, "callback", staff)
	return in, nil
}

// GoodCallbackTimes are the successful call backs at the current evidence revision, oldest first, as seconds.
func (c Case) GoodCallbackTimes() []int64 {
	var out []int64
	for _, cb := range c.Callbacks {
		if cb.Good() && cb.Revision == c.EvidenceRevision {
			out = append(out, cb.At.Unix())
		}
	}
	return out
}

type ApproveResult struct {
	Eligible bool // the second distinct approver has approved; workflow may now release
	Case     Case
}

// Approve records one approval. It needs the current revision, the latest call back to be good and current, and a
// second approver to be a different person. A repeated request with the same idempotency key returns the original result.
func (s *Service) Approve(caseID, staff string, revision int64, callbackID, idemKey string) (ApproveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.byID[caseID]
	if !ok {
		return ApproveResult{}, ErrNotFound
	}
	for _, a := range c.Approvals {
		if a.IdemKey != "" && a.IdemKey == idemKey && a.Staff == staff {
			return ApproveResult{len(c.Approvals) >= 2, *c}, nil
		}
	}
	if c.Status != "open" {
		return ApproveResult{}, ErrClosed
	}
	if revision != c.EvidenceRevision {
		return ApproveResult{}, ErrStaleRevision
	}
	if len(c.Callbacks) == 0 {
		return ApproveResult{}, ErrCallbackRequired
	}
	latest := c.Callbacks[len(c.Callbacks)-1]
	if latest.ID != callbackID || !latest.Good() || latest.Revision != c.EvidenceRevision {
		return ApproveResult{}, ErrCallbackRequired
	}
	for _, a := range c.Approvals {
		if a.Staff == staff {
			if len(c.Approvals) >= 2 { // both officers already approved: this is a retry of a release that did not finish
				return ApproveResult{true, *c}, nil
			}
			return ApproveResult{}, ErrSameApprover
		}
	}
	c.Approvals = append(c.Approvals, Approval{ID: fmt.Sprintf("%s_ap%d", c.ID, len(c.Approvals)+1), Staff: staff, CallbackID: callbackID, Revision: revision, IdemKey: idemKey, At: s.now()})
	s.note(c, "approval", staff)
	return ApproveResult{len(c.Approvals) >= 2, *c}, nil
}

// Close ends a case with an outcome. Closing twice keeps the first outcome.
func (s *Service) Close(sendID, outcome, actor string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.openCase(sendID); ok {
		c.Status, c.Outcome = "closed", outcome
		s.note(c, "closed:"+outcome, actor)
	}
}

// Reject records a rejection by one officer, with the confirmed-scam flag for the watchlist.
func (s *Service) Reject(caseID, staff string, confirmedScam bool) (Case, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.byID[caseID]
	if !ok {
		return Case{}, false, ErrNotFound
	}
	if c.Status != "open" {
		return *c, false, ErrClosed
	}
	c.Status, c.Outcome = "closed", "rejected"
	s.note(c, "rejected", staff)
	return *c, confirmedScam, nil
}
