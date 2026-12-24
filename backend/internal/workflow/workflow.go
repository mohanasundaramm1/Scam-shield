// Package workflow is the only caller that coordinates risk, transfers and cases (SS3.2 to SS3.9). Handlers never
// move a send directly. One mutex serialises every operation, which keeps the lock order trivially safe in this stand-in.
package workflow

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
)

var (
	ErrInvalid       = errors.New("invalid_input")
	ErrConflict      = errors.New("conflict")
	ErrLimit         = errors.New("limit_reached")
	ErrNotAllowed    = errors.New("not_allowed")
	ErrNotReleasable = errors.New("not_releasable")
	ErrVerbatim      = errors.New("verbatim_mismatch")
)

type KYTResult struct {
	Risk       string // low, medium, high, sanctioned
	Categories []string
}

// KYT is the screening port. An error means screening is unavailable, and the workflow fails closed.
type KYT interface {
	Screen(destinationRef string) (KYTResult, error)
}

// Profile is the lab context that features come from (SS2.3 builds these from history in the full backend).
type Profile struct {
	AgeDays                  int
	HistoryMedianUSD         string
	HistorySendCount         int
	NewDestinations24h       int
	HoursSinceSecurityChange int
	FiatDeposit72hUSD        string
	DeviceAgeHours           int
	TotalBalanceUSD          string
	KnownDestinations        map[string]bool
}

type Config struct {
	CoolingOff, MaxHold, SecondCallbackGap time.Duration
	ChecksPerHour                          int
	HMACKey                                []byte
}

type SendInput struct {
	Asset, Network, Amount, Destination string
	Note                                *string
	NewDevice                           bool
}

type Workflow struct {
	mu       sync.Mutex
	cfg      Config
	now      func() time.Time
	Rules    *risk.Rules
	Transfer *transfers.Service
	Cases    *cases.Service
	Ledger   *Ledger
	kyt      KYT
	prices   map[string]*big.Rat
	profiles map[string]Profile
	watch    map[string]bool
	idem     map[string]idemRecord
	checks   map[string][]time.Time // account -> times of sends that needed a check
	scams    map[string]*check      // per send
	threads  map[string][]*Message
	rawDest  map[string]string // send -> raw address (restricted), only to show that it stays out of logs
	seq      int
	codes    map[string]bool
}

type idemRecord struct {
	hash   string
	sendID string
}

func New(cfg Config, now func() time.Time, rules *risk.Rules, tr *transfers.Service, cs *cases.Service,
	ledger *Ledger, kyt KYT, prices map[string]string, signalCodes []string) *Workflow {
	w := &Workflow{cfg: cfg, now: now, Rules: rules, Transfer: tr, Cases: cs, Ledger: ledger, kyt: kyt,
		prices: map[string]*big.Rat{}, profiles: map[string]Profile{}, watch: map[string]bool{}, idem: map[string]idemRecord{},
		checks: map[string][]time.Time{}, scams: map[string]*check{}, threads: map[string][]*Message{}, rawDest: map[string]string{},
		codes: map[string]bool{}}
	for k, v := range prices {
		w.prices[k], _ = new(big.Rat).SetString(v)
	}
	for _, c := range signalCodes {
		w.codes[c] = true
	}
	return w
}

func (w *Workflow) SetProfile(acct string, p Profile) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.profiles[acct] = p
}

func (w *Workflow) Watch(destinationRef string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watch[destinationRef] = true
}

// DestinationRef is "dref_" + the full lowercase HMAC-SHA256 hex of network + NUL + lowercase(address).
func DestinationRef(key []byte, network, address string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(network + "\x00" + strings.ToLower(address)))
	return "dref_" + hex.EncodeToString(m.Sum(nil))
}

var decimals = map[string]int{"BTC": 8, "ETH": 18, "USDC": 6}
var networks = map[string]string{"bitcoin-testnet": "BTC", "ethereum-sepolia": "ETH"}

func validate(in SendInput) (*big.Rat, error) {
	places, ok := decimals[in.Asset]
	if !ok || in.Destination == "" {
		return nil, ErrInvalid
	}
	if want, known := networks[in.Network]; !known && !(in.Asset == "USDC" && in.Network == "ethereum-sepolia") || (known && in.Asset != want && in.Asset != "USDC") {
		return nil, ErrInvalid
	}
	amt, ok := new(big.Rat).SetString(in.Amount)
	if !ok || amt.Sign() <= 0 || strings.ContainsAny(in.Amount, "eE/") {
		return nil, ErrInvalid
	}
	if i := strings.IndexByte(in.Amount, '.'); i >= 0 && len(in.Amount)-i-1 > places {
		return nil, ErrInvalid
	}
	return amt, nil
}

func (w *Workflow) features(acct string, in SendInput, usd *big.Rat, ref string, kyt KYTResult) risk.Features {
	p := w.profiles[acct]
	f := risk.NewFeatures()
	f.Amount = usd.FloatString(2)
	f.KYTRisk, f.KYTCategories = kyt.Risk, kyt.Categories
	f.FirstUse = !p.KnownDestinations[ref]
	f.OnWatchlist = w.watch[ref]
	f.HistorySendCount, f.HistoryMedian = p.HistorySendCount, orZero(p.HistoryMedianUSD)
	f.NewDestinations24h, f.AccountAgeDays = p.NewDestinations24h, p.AgeDays
	f.TotalBalance = orZero(p.TotalBalanceUSD)
	if p.HoursSinceSecurityChange != 0 {
		f.HoursSinceSecurityChange = p.HoursSinceSecurityChange
	}
	f.FiatDeposit72h = orZero(p.FiatDeposit72hUSD)
	if p.DeviceAgeHours != 0 {
		f.DeviceAgeHours = p.DeviceAgeHours
	}
	if in.NewDevice {
		f.DeviceAgeHours = 1
	}
	f.Note = in.Note
	return f
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// CreateSend validates, scores and routes a send. Screening failure fails closed (held_for_check). The sixth send that
// needs a check in an hour is refused before any reservation is made. A repeated idempotency key returns the first send.
func (w *Workflow) CreateSend(acct string, in SendInput, idemKey string) (transfers.Send, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	hash := fmt.Sprintf("%v", in)
	if in.Note != nil {
		hash = fmt.Sprintf("%v|%s", in, *in.Note)
	}
	if rec, ok := w.idem[acct+"|"+idemKey]; ok {
		if rec.hash != hash {
			return transfers.Send{}, ErrConflict
		}
		return w.Transfer.Get(rec.sendID)
	}
	amt, err := validate(in)
	if err != nil {
		return transfers.Send{}, err
	}
	if w.Ledger.Available(acct, in.Asset).Cmp(amt) < 0 {
		return transfers.Send{}, ErrInvalid
	}
	ref := DestinationRef(w.cfg.HMACKey, in.Network, in.Destination)
	usd := new(big.Rat).Mul(amt, w.prices[in.Asset])
	kyt, kerr := w.kyt.Screen(ref)
	var res risk.Result
	unavailable := kerr != nil
	if !unavailable {
		res = w.Rules.Score(w.features(acct, in, usd, ref, kyt))
	}
	needsCheck := unavailable || res.ScamCheckRequired
	if needsCheck && w.recentChecks(acct) >= w.cfg.ChecksPerHour {
		return transfers.Send{}, ErrLimit
	}
	w.seq++
	id := fmt.Sprintf("snd_%d", w.seq)
	if err := w.Ledger.Reserve(id, acct, in.Asset, amt); err != nil {
		return transfers.Send{}, err
	}
	w.Transfer.Insert(transfers.Send{ID: id, AccountID: acct, Asset: in.Asset, Network: in.Network, Amount: in.Amount,
		AmountUSD: usd.FloatString(2), DestinationRef: ref, IdemKey: idemKey, Note: in.Note, FirstUse: !w.profiles[acct].KnownDestinations[ref]})
	w.idem[acct+"|"+idemKey] = idemRecord{hash, id}
	w.rawDest[id] = in.Destination
	if needsCheck {
		w.checks[acct] = append(w.checks[acct], w.now())
	}
	if unavailable {
		w.Transfer.Annotate(id, "", []string{"scorer_unavailable"}, w.Rules.Version)
		return w.must(id, transfers.HeldForCheck, transfers.System, "scorer_unavailable")
	}
	w.Transfer.Annotate(id, res.Band, res.ReasonCodes, res.RuleSetVersion)
	w.Transfer.SetScore(id, res.Score, res.ScamCheckRequired, res.WarningRequired)
	switch res.Route {
	case "blocked":
		w.Ledger.Release(id)
		return w.must(id, transfers.Blocked, transfers.System, strings.Join(res.ReasonCodes, ","))
	case "held_for_check":
		return w.must(id, transfers.HeldForCheck, transfers.System, "scam_check_required")
	case "cooling_off":
		return w.must(id, transfers.CoolingOff, transfers.System, "first_use")
	}
	return w.must(id, transfers.Queued, transfers.System, "low_risk_known")
}

func (w *Workflow) must(id string, to transfers.State, actor transfers.Actor, reason string) (transfers.Send, error) {
	return w.Transfer.Move(id, to, actor, reason, 0)
}

func (w *Workflow) recentChecks(acct string) int {
	cut, n := w.now().Add(-time.Hour), 0
	for _, t := range w.checks[acct] {
		if t.After(cut) {
			n++
		}
	}
	return n
}

// Cancel is the customer cancel: transition once, return the reservation once, close the case.
func (w *Workflow) Cancel(acct, id string) (transfers.Send, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, err := w.Transfer.Cancel(acct, id, transfers.Customer, "customer_cancel")
	if err != nil {
		return s, mapErr(err)
	}
	w.Ledger.Release(id)
	w.Cases.Close(id, "customer_cancelled", "customer")
	return s, nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, transfers.ErrNotAllowed):
		return ErrNotAllowed
	case errors.Is(err, transfers.ErrConflict):
		return ErrConflict
	}
	return err
}
