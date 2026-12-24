package workflow

import (
	"errors"
	"math/big"
	"sync"
)

var ErrInsufficient = errors.New("invalid_input")

// Ledger is the fake customer balance: amount owned, amount held. Available = amount - held, exact decimals.
type Ledger struct {
	mu     sync.Mutex
	amount map[string]*big.Rat // account|asset
	held   map[string]*big.Rat
	res    map[string]string // send -> active | released | settled
	resAmt map[string]resKey
}

type resKey struct {
	key string
	amt *big.Rat
}

func NewLedger() *Ledger {
	return &Ledger{amount: map[string]*big.Rat{}, held: map[string]*big.Rat{}, res: map[string]string{}, resAmt: map[string]resKey{}}
}

func lk(acct, asset string) string { return acct + "|" + asset }

func get(m map[string]*big.Rat, k string) *big.Rat {
	if m[k] == nil {
		m[k] = new(big.Rat)
	}
	return m[k]
}

func (l *Ledger) Set(acct, asset, amount string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, _ := new(big.Rat).SetString(amount)
	l.amount[lk(acct, asset)] = r
}

func (l *Ledger) Available(acct, asset string) *big.Rat {
	l.mu.Lock()
	defer l.mu.Unlock()
	return new(big.Rat).Sub(get(l.amount, lk(acct, asset)), get(l.held, lk(acct, asset)))
}

func (l *Ledger) Held(acct, asset string) *big.Rat {
	l.mu.Lock()
	defer l.mu.Unlock()
	return new(big.Rat).Set(get(l.held, lk(acct, asset)))
}

func (l *Ledger) Amount(acct, asset string) *big.Rat {
	l.mu.Lock()
	defer l.mu.Unlock()
	return new(big.Rat).Set(get(l.amount, lk(acct, asset)))
}

// Reserve holds an amount for a send, once. A second call for the same send changes nothing.
func (l *Ledger) Reserve(send, acct, asset string, amt *big.Rat) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.res[send] != "" {
		return nil
	}
	k := lk(acct, asset)
	if new(big.Rat).Sub(get(l.amount, k), get(l.held, k)).Cmp(amt) < 0 {
		return ErrInsufficient
	}
	get(l.held, k).Add(get(l.held, k), amt)
	l.res[send], l.resAmt[send] = "active", resKey{k, new(big.Rat).Set(amt)}
	return nil
}

// Release returns a held amount to the customer exactly once (cancel, block, failed).
func (l *Ledger) Release(send string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.res[send] != "active" {
		return
	}
	r := l.resAmt[send]
	get(l.held, r.key).Sub(get(l.held, r.key), r.amt)
	l.res[send] = "released"
}

// Settle consumes a reservation on confirmation: subtract from both amount and held, exactly once.
func (l *Ledger) Settle(send string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.res[send] != "active" {
		return
	}
	r := l.resAmt[send]
	get(l.held, r.key).Sub(get(l.held, r.key), r.amt)
	get(l.amount, r.key).Sub(get(l.amount, r.key), r.amt)
	l.res[send] = "settled"
}

func (l *Ledger) Status(send string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.res[send]
}
