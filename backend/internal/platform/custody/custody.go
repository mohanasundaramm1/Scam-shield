// Package custody is the signer port and its fake (SS1.3). The fake double-checks the send state before signing.
package custody

import (
	"errors"
	"sync"
)

// StateReader is how custody re-reads a send; it deliberately has no way to change one.
type StateReader interface {
	StateOf(sendID string) (string, error)
}

type Port interface {
	Sign(sendID string) (operationID string, err error)
}

var ErrNotSigning = errors.New("not_releasable")

// Fake signs only sends whose state is `signing`; it re-reads the state itself, a second defence behind the claim.
type Fake struct {
	mu     sync.Mutex
	state  StateReader
	Fail   bool
	signed map[string]string
}

func NewFake(r StateReader) *Fake { return &Fake{state: r, signed: map[string]string{}} }

func (f *Fake) Sign(sendID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, err := f.state.StateOf(sendID)
	if err != nil {
		return "", err
	}
	if st != "signing" {
		return "", ErrNotSigning
	}
	if op, ok := f.signed[sendID]; ok { // same operation ID on retry, never a second submission
		return op, nil
	}
	if f.Fail {
		return "", errors.New("custody unavailable")
	}
	op := "op_" + sendID
	f.signed[sendID] = op
	return op, nil
}

// Signed reports how many distinct sends were submitted.
func (f *Fake) Signed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.signed)
}
