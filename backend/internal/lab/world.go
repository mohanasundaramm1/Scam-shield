// Package lab builds the whole lab world from the pack's fixtures: personas, balances, history, staff, screening
// results, rules and state machine. Reset rebuilds it; SetupCase applies one eval case's frozen context (SS1.1, SS4.10).
package lab

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/workflow"
)

// Clock is real time unless frozen; frozen time makes scenarios repeatable.
type Clock struct {
	mu     sync.Mutex
	t      time.Time
	frozen bool
}

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.frozen {
		return c.t
	}
	return time.Now().UTC()
}
func (c *Clock) Freeze(t time.Time) { c.mu.Lock(); c.t, c.frozen = t, true; c.mu.Unlock() }
func (c *Clock) Thaw()              { c.mu.Lock(); c.frozen = false; c.mu.Unlock() }
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t, c.frozen = c.t.Add(d), true
	c.mu.Unlock()
}

// KYT is the fake screening vendor: results by destination reference, unknown addresses are low risk.
type KYT struct {
	mu      sync.Mutex
	by      map[string]workflow.KYTResult
	Failing bool
}

func (k *KYT) Screen(ref string) (workflow.KYTResult, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Failing {
		return workflow.KYTResult{}, fmt.Errorf("screening unavailable")
	}
	if r, ok := k.by[ref]; ok {
		return r, nil
	}
	return workflow.KYTResult{Risk: "low", Categories: []string{}}, nil
}

func (k *KYT) Set(ref string, r workflow.KYTResult) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if r.Categories == nil {
		r.Categories = []string{}
	}
	k.by[ref] = r
}

type Persona struct {
	PersonaID       string            `json:"persona_id"`
	AccountID       string            `json:"account_id"`
	Name            string            `json:"name"`
	Story           string            `json:"story"`
	Locale          string            `json:"locale"`
	AgeDays         int               `json:"age_days"`
	Balances        map[string]string `json:"balances"`
	MedianSendUSD   string            `json:"median_send_usd"`
	SendCount90d    int               `json:"send_count_90d"`
	TotalBalanceUSD string            `json:"total_balance_usd"`
	PhoneLast4      string            `json:"phone_last4"`
}

type Staff struct {
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	StaffID     string `json:"staff_id"`
}

// Config holds the lab timings; the defaults match deploy/compose.
type Config struct {
	CoolingOff, MaxHold, SecondCallbackGap time.Duration
	ChecksPerHour                          int
	HMACKey                                []byte
}

func DefaultConfig() Config {
	return Config{CoolingOff: 120 * time.Second, MaxHold: 24 * time.Hour, SecondCallbackGap: 600 * time.Second,
		ChecksPerHour: 5, HMACKey: []byte("marai-scam-shield-fixtures-v2")}
}

type World struct {
	Root     string
	Cfg      Config
	Clock    *Clock
	KYT      *KYT
	W        *workflow.Workflow
	Personas []Persona
	Staff    []Staff
	AsOf     time.Time
	prices   map[string]string
	history  map[string][]struct {
		DestinationRef string `json:"destination_ref"`
	}
	codes []string
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Load builds a fresh world from the pack at root.
func Load(root string, cfg Config, clock *Clock) (*World, error) {
	w := &World{Root: root, Cfg: cfg, Clock: clock}
	var pf struct {
		AsOf     time.Time         `json:"as_of"`
		Personas []Persona         `json:"personas"`
		Prices   map[string]string `json:"prices_usd"`
		Staff    []Staff           `json:"staff"`
	}
	if err := readJSON(filepath.Join(root, "fixtures/personas.json"), &pf); err != nil {
		return nil, err
	}
	w.AsOf, w.Personas, w.prices, w.Staff = pf.AsOf, pf.Personas, pf.Prices, pf.Staff
	var hf struct {
		History map[string][]struct {
			DestinationRef string `json:"destination_ref"`
		} `json:"history"`
	}
	if err := readJSON(filepath.Join(root, "fixtures/send_history.json"), &hf); err != nil {
		return nil, err
	}
	w.history = hf.History
	var tool struct {
		Input struct {
			Properties struct {
				Signals struct {
					Items struct {
						Properties struct {
							Code struct {
								Enum []string `json:"enum"`
							} `json:"code"`
						} `json:"properties"`
					} `json:"items"`
				} `json:"signals"`
			} `json:"properties"`
		} `json:"input"`
	}
	if err := readJSON(filepath.Join(root, "api/mcp/tools/record_scam_answers.json"), &tool); err != nil {
		return nil, err
	}
	w.codes = tool.Input.Properties.Signals.Items.Properties.Code.Enum
	return w, w.Reset()
}

// Reset rebuilds every service from the fixtures: seeded balances, history, screening and an empty ledger of sends.
func (w *World) Reset() error {
	rules, err := risk.LoadRules(filepath.Join(w.Root, "config/risk/send_rules.yaml"))
	if err != nil {
		return err
	}
	model, err := transfers.LoadModel(filepath.Join(w.Root, "config/risk/send_states.json"))
	if err != nil {
		return err
	}
	w.KYT = &KYT{by: map[string]workflow.KYTResult{}}
	var addrs struct {
		Addresses []struct {
			DestinationRef string   `json:"destination_ref"`
			Risk           string   `json:"risk"`
			Categories     []string `json:"categories"`
		} `json:"addresses"`
	}
	if err := readJSON(filepath.Join(w.Root, "fixtures/kyt_addresses.json"), &addrs); err != nil {
		return err
	}
	for _, a := range addrs.Addresses {
		w.KYT.Set(a.DestinationRef, workflow.KYTResult{Risk: a.Risk, Categories: a.Categories})
	}
	tr := transfers.New(model, w.Clock.Now)
	ledger := workflow.NewLedger()
	w.W = workflow.New(workflow.Config{CoolingOff: w.Cfg.CoolingOff, MaxHold: w.Cfg.MaxHold, SecondCallbackGap: w.Cfg.SecondCallbackGap,
		ChecksPerHour: w.Cfg.ChecksPerHour, HMACKey: w.Cfg.HMACKey}, w.Clock.Now, rules, tr, cases.New(w.Clock.Now), ledger, w.KYT, w.prices, w.codes)
	for _, p := range w.Personas {
		for asset, amt := range p.Balances {
			ledger.Set(p.AccountID, asset, amt)
		}
		known := map[string]bool{}
		for _, h := range w.history[p.PersonaID] {
			known[h.DestinationRef] = true
		}
		w.W.SetProfile(p.AccountID, workflow.Profile{AgeDays: p.AgeDays, HistoryMedianUSD: p.MedianSendUSD,
			HistorySendCount: p.SendCount90d, TotalBalanceUSD: p.TotalBalanceUSD, KnownDestinations: known})
	}
	return nil
}

func (w *World) Persona(id string) (Persona, bool) {
	for _, p := range w.Personas {
		if p.PersonaID == id {
			return p, true
		}
	}
	return Persona{}, false
}

func (w *World) PersonaByAccount(acct string) (Persona, bool) {
	for _, p := range w.Personas {
		if p.AccountID == acct {
			return p, true
		}
	}
	return Persona{}, false
}

func (w *World) StaffByID(id string) (Staff, bool) {
	for _, s := range w.Staff {
		if s.StaffID == id {
			return s, true
		}
	}
	return Staff{}, false
}

type scenarioCase struct {
	ID        string `json:"id"`
	PersonaID string `json:"persona_id"`
	Context   struct {
		Balances map[string]string `json:"balances"`
		ClockAt  time.Time         `json:"clock_at"`
	} `json:"context"`
	Send struct {
		Network     string `json:"network"`
		Destination string `json:"destination_address"`
	} `json:"send"`
	ScoreInput struct {
		AccountAgeDays           int      `json:"account_age_days"`
		DeviceAgeHours           int      `json:"device_age_hours"`
		FiatDeposit72h           string   `json:"fiat_deposit_72h"`
		FirstUse                 bool     `json:"first_use"`
		HistoryMedian            string   `json:"history_median"`
		HistorySendCount         int      `json:"history_send_count"`
		HoursSinceSecurityChange int      `json:"hours_since_security_change"`
		KYTCategories            []string `json:"kyt_categories"`
		KYTRisk                  string   `json:"kyt_risk"`
		NewDestinations24h       int      `json:"new_destinations_24h"`
		OnWatchlist              bool     `json:"on_watchlist"`
		TotalBalance             string   `json:"total_balance"`
	} `json:"score_input"`
}

// SetupCase resets the world, freezes the clock and applies one eval case's context to its persona. The case's own
// score inputs become the account's profile, so the Go scorer sees exactly what the generator scored.
func (w *World) SetupCase(caseID string) (Persona, time.Time, error) {
	f, err := os.Open(filepath.Join(w.Root, "services/agents/evals/scam_shield/cases.jsonl"))
	if err != nil {
		return Persona{}, time.Time{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var c scenarioCase
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			return Persona{}, time.Time{}, err
		}
		if c.ID != caseID {
			continue
		}
		p, ok := w.Persona(c.PersonaID)
		if !ok {
			return Persona{}, time.Time{}, fmt.Errorf("unknown persona %s", c.PersonaID)
		}
		if err := w.Reset(); err != nil {
			return Persona{}, time.Time{}, err
		}
		w.Clock.Freeze(c.Context.ClockAt)
		for asset, amt := range c.Context.Balances {
			w.W.Ledger.Set(p.AccountID, asset, amt)
		}
		si := c.ScoreInput
		ref := workflow.DestinationRef(w.Cfg.HMACKey, c.Send.Network, c.Send.Destination)
		known := map[string]bool{}
		if !si.FirstUse {
			known[ref] = true
		}
		w.W.SetProfile(p.AccountID, workflow.Profile{AgeDays: si.AccountAgeDays, HistoryMedianUSD: si.HistoryMedian,
			HistorySendCount: si.HistorySendCount, NewDestinations24h: si.NewDestinations24h, HoursSinceSecurityChange: si.HoursSinceSecurityChange,
			FiatDeposit72hUSD: si.FiatDeposit72h, DeviceAgeHours: si.DeviceAgeHours, TotalBalanceUSD: si.TotalBalance, KnownDestinations: known})
		w.KYT.Set(ref, workflow.KYTResult{Risk: si.KYTRisk, Categories: si.KYTCategories})
		if si.OnWatchlist {
			w.W.Watch(ref)
		}
		return p, c.Context.ClockAt, nil
	}
	return Persona{}, time.Time{}, os.ErrNotExist
}

// RulesBody is the rule file the world started with, for the lab rules list.
func (w *World) RulesBody() ([]byte, error) {
	return os.ReadFile(filepath.Join(w.Root, "config/risk/send_rules.yaml"))
}

// VectorBandChanges counts golden vectors whose band would change if next replaced cur.
func (w *World) VectorBandChanges(cur, next *risk.Rules) (int, error) {
	var vf struct {
		Vectors []struct {
			Input json.RawMessage `json:"input"`
		} `json:"vectors"`
	}
	if err := readJSON(filepath.Join(w.Root, "fixtures/scorer_vectors.json"), &vf); err != nil {
		return 0, err
	}
	changed := 0
	for _, v := range vf.Vectors {
		f := risk.NewFeatures()
		if err := json.Unmarshal(v.Input, &f); err != nil {
			return 0, err
		}
		if cur.Score(f).Band != next.Score(f).Band {
			changed++
		}
	}
	return changed, nil
}

type LabAddress struct {
	Label   string `json:"label"`
	Network string `json:"network"`
	Address string `json:"address"`
	KYTRisk string `json:"kyt_risk"`
}

// Addresses lists the synthetic destinations a lab user can paste into the send form.
func (w *World) Addresses() ([]LabAddress, error) {
	var f struct {
		Addresses []struct {
			Label, Network, Address string
			Risk                    string `json:"risk"`
		} `json:"addresses"`
	}
	if err := readJSON(filepath.Join(w.Root, "fixtures/kyt_addresses.json"), &f); err != nil {
		return nil, err
	}
	out := []LabAddress{}
	for _, a := range f.Addresses {
		out = append(out, LabAddress{a.Label, a.Network, a.Address, a.Risk})
	}
	return out, nil
}
