// Package transfers owns the life of one outgoing send: its state, the only table of allowed moves, the audit
// trail, and the guard that lets only a `queued` send reach the signer (SS3.1 to SS3.4).
// It does not import risk. Guards that need other modules are checked by workflow before it calls Move.
package transfers

import (
	"encoding/json"
	"fmt"
	"os"
)

type State string
type Actor string

const (
	Scoring          State = "scoring"
	HeldForCheck     State = "held_for_check"
	PausedScamCheck  State = "paused_scam_check"
	FallbackForm     State = "fallback_form"
	AwaitingCallback State = "awaiting_callback"
	CoolingOff       State = "cooling_off"
	Queued           State = "queued"
	Signing          State = "signing"
	Submitted        State = "submitted"
	Blocked          State = "blocked"
	Cancelled        State = "cancelled"
	Confirmed        State = "confirmed"
	Failed           State = "failed"
)

const (
	Customer Actor = "customer"
	Staff    Actor = "staff"
	System   Actor = "system"
	Agent    Actor = "agent"
	Rules    Actor = "rules"
)

type Transition struct {
	From, To State
	Actors   []Actor
	Guard    string
}

// Model is the single transition table, loaded from config/risk/send_states.json. No other code sets a state.
type Model struct {
	States   []State
	Terminal map[State]bool
	table    map[[2]State]Transition
}

func LoadModel(path string) (*Model, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw struct {
		States      []State `json:"states"`
		Terminal    []State `json:"terminal_states"`
		Transitions []struct {
			Source, Target State
			Actors         []Actor
			Guard          string
		} `json:"transitions"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	m := &Model{States: raw.States, Terminal: map[State]bool{}, table: map[[2]State]Transition{}}
	for _, t := range raw.Terminal {
		m.Terminal[t] = true
	}
	for _, t := range raw.Transitions {
		key := [2]State{t.Source, t.Target}
		if _, dup := m.table[key]; dup {
			return nil, fmt.Errorf("duplicate transition %v", key)
		}
		if m.Terminal[t.Source] {
			return nil, fmt.Errorf("transition leaves terminal state %s", t.Source)
		}
		m.table[key] = Transition{t.Source, t.Target, t.Actors, t.Guard}
	}
	return m, nil
}

// Lookup returns the transition for a pair, if the table has one.
func (m *Model) Lookup(from, to State) (Transition, bool) {
	t, ok := m.table[[2]State{from, to}]
	return t, ok
}

func (t Transition) Allows(a Actor) bool {
	for _, x := range t.Actors {
		if x == a {
			return true
		}
	}
	return false
}

// CanCancel reports whether a send in this state can still be cancelled by the customer.
func (m *Model) CanCancel(s State) bool {
	t, ok := m.Lookup(s, Cancelled)
	return ok && t.Allows(Customer)
}
