package transfers

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrNotFound   = errors.New("not_found")
	ErrNotAllowed = errors.New("not_allowed")
	ErrConflict   = errors.New("conflict")
	ErrNotQueued  = errors.New("not_releasable")
)

// Send is the transfers view of a send. Band and reason codes arrive as plain data from workflow.
type Send struct {
	ID, AccountID, Asset, Network, Amount, AmountUSD string
	DestinationRef, IdemKey, ThreadID, Band          string
	FirstUse                                         bool
	Note                                             *string
	ReasonCodes                                      []string
	Score                                            int
	HasScore, ScamCheckRequired, WarningRequired     bool
	RuleVersion                                      int
	State                                            State
	Version                                          int64
	EnteredStateAt, CreatedAt                        time.Time
}

// LogRow is one audit row per transition; Event is the matching outbox event (REQ-SSX-007).
type LogRow struct {
	SendID      string
	From, To    State
	Actor       Actor
	Reason      string
	RuleVersion int
	At          time.Time
}

type Event struct {
	Topic, SendID    string
	From, To         State
	Actor            Actor
	Reason           string
	RuleVersion      int
	AggregateVersion int64
	At               time.Time
}

type Service struct {
	mu       sync.Mutex
	model    *Model
	now      func() time.Time
	sends    map[string]*Send
	log      []LogRow
	events   []Event
	refusals map[string]int
	seq      int
}

func New(m *Model, now func() time.Time) *Service {
	return &Service{model: m, now: now, sends: map[string]*Send{}, refusals: map[string]int{}}
}

func (s *Service) Model() *Model { return s.model }

// Insert stores a new send in `scoring` at version 1. Idempotency is handled by workflow before this call.
func (s *Service) Insert(in Send) Send {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	in.State, in.Version, in.CreatedAt, in.EnteredStateAt = Scoring, 1, s.now(), s.now()
	cp := in
	s.sends[in.ID] = &cp
	s.record(&cp, "", Scoring, System, "created")
	return cp
}

func (s *Service) Get(id string) (Send, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sends[id]
	if !ok {
		return Send{}, ErrNotFound
	}
	return *x, nil
}

// List returns an account's sends in no particular order.
func (s *Service) List(account string) []Send {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Send
	for _, x := range s.sends {
		if x.AccountID == account {
			out = append(out, *x)
		}
	}
	return out
}

func (s *Service) record(x *Send, from, to State, actor Actor, reason string) {
	s.log = append(s.log, LogRow{x.ID, from, to, actor, reason, x.RuleVersion, s.now()})
	s.events = append(s.events, Event{"transfers.send_state.v1", x.ID, from, to, actor, reason, x.RuleVersion, x.Version, s.now()})
}

// Move applies one transition. expect is the version the caller read (0 skips the check). It never checks guards
// that need other modules; workflow checks those first.
func (s *Service) Move(id string, to State, actor Actor, reason string, expect int64) (Send, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.move(id, to, actor, reason, expect)
}

func (s *Service) move(id string, to State, actor Actor, reason string, expect int64) (Send, error) {
	x, ok := s.sends[id]
	if !ok {
		return Send{}, ErrNotFound
	}
	if expect != 0 && expect != x.Version {
		return *x, ErrConflict
	}
	t, ok := s.model.Lookup(x.State, to)
	if !ok || !t.Allows(actor) {
		return *x, ErrNotAllowed
	}
	from := x.State
	x.State, x.Version, x.EnteredStateAt = to, x.Version+1, s.now()
	s.record(x, from, to, actor, reason)
	return *x, nil
}

// SetScore stores the numeric score outcome on the send (absent when screening was unavailable).
func (s *Service) SetScore(id string, score int, scamCheck, warning bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x, ok := s.sends[id]; ok {
		x.Score, x.HasScore, x.ScamCheckRequired, x.WarningRequired = score, true, scamCheck, warning
	}
}

// Annotate stores score results on the send (band, reasons, rule version) without changing its state.
func (s *Service) Annotate(id, band string, reasons []string, ruleVersion int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x, ok := s.sends[id]; ok {
		x.Band, x.ReasonCodes, x.RuleVersion = band, reasons, ruleVersion
	}
}

type PauseResult string

const (
	Paused       PauseResult = "paused"
	AlreadyFinal PauseResult = "already_final"
)

// Pause is idempotent. `scoring` is refused (early or duplicate trigger); every state past the check returns
// already_final. Only an agent may pause.
func (s *Service) Pause(id string, actor Actor, reason string) (PauseResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sends[id]
	if !ok {
		return "", ErrNotFound
	}
	if actor != Agent {
		return "", ErrNotAllowed
	}
	switch x.State {
	case HeldForCheck:
		if _, err := s.move(id, PausedScamCheck, Agent, reason, 0); err != nil {
			return "", err
		}
		return Paused, nil
	case PausedScamCheck:
		return Paused, nil
	case Scoring:
		return "", ErrNotAllowed
	}
	return AlreadyFinal, nil
}

// Cancel moves any send that has not started signing to `cancelled`. A repeat cancel returns the same result.
func (s *Service) Cancel(account, id string, actor Actor, reason string) (Send, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sends[id]
	if !ok || (actor == Customer && x.AccountID != account) {
		return Send{}, ErrNotFound
	}
	if x.State == Cancelled {
		return *x, nil
	}
	return s.move(id, Cancelled, actor, reason, 0)
}

// SignRequest is what the signer gets from a successful claim.
type SignRequest struct {
	SendID, Asset, Network, Amount, DestinationRef string
}

// neverQueued are the states that cannot follow `queued`; a signer seeing one means something upstream is wrong.
var neverQueued = map[State]bool{Scoring: true, HeldForCheck: true, PausedScamCheck: true, FallbackForm: true, CoolingOff: true}

// ClaimForSigning is the only way into `signing`. Every refusal is counted by reason (runbook alerts on never_queued).
func (s *Service) ClaimForSigning(id string) (SignRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.sends[id]
	if !ok {
		return SignRequest{}, ErrNotFound
	}
	if x.State != Queued {
		reason := "moved_on"
		if neverQueued[x.State] {
			reason = "never_queued"
		}
		s.refusals[reason]++
		return SignRequest{}, ErrNotQueued
	}
	if _, err := s.move(id, Signing, System, "claimed", 0); err != nil {
		return SignRequest{}, err
	}
	return SignRequest{x.ID, x.Asset, x.Network, x.Amount, x.DestinationRef}, nil
}

func (s *Service) Refusals() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for k, v := range s.refusals {
		out[k] = v
	}
	return out
}

// Due lists sends in a state for at least d, for the timers (cooling-off expiry, hold limit, fallback).
func (s *Service) Due(state State, d time.Duration) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for id, x := range s.sends {
		if x.State == state && !s.now().Before(x.EnteredStateAt.Add(d)) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *Service) Log() []LogRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]LogRow(nil), s.log...)
}

func (s *Service) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}

// StateOf lets custody re-read a send's state through a read-only view.
func (s *Service) StateOf(id string) (string, error) {
	x, err := s.Get(id)
	return string(x.State), err
}
