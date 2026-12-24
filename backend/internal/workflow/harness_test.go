package workflow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
)

type fakeKYT struct {
	mu      sync.Mutex
	byRef   map[string]KYTResult
	failing bool
}

func (k *fakeKYT) Screen(ref string) (KYTResult, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failing {
		return KYTResult{}, os.ErrDeadlineExceeded
	}
	if r, ok := k.byRef[ref]; ok {
		return r, nil
	}
	return KYTResult{Risk: "low"}, nil
}

func (k *fakeKYT) set(ref string, r KYTResult) { k.mu.Lock(); k.byRef[ref] = r; k.mu.Unlock() }

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

type env struct {
	w   *Workflow
	clk *clock
	kyt *fakeKYT
	tr  *transfers.Service
	cs  *cases.Service
	led *Ledger
}

func root(t *testing.T) string {
	t.Helper()
	dir, _ := os.Getwd()
	for ; dir != "/"; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "config/risk/send_states.json")); err == nil {
			return dir
		}
	}
	t.Fatal("repo root not found")
	return ""
}

func signalCodes(t *testing.T) []string {
	t.Helper()
	body, _ := os.ReadFile(filepath.Join(root(t), "api/mcp/tools/record_scam_answers.json"))
	var d struct {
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
	if err := json.Unmarshal(body, &d); err != nil || len(d.Input.Properties.Signals.Items.Properties.Code.Enum) != 17 {
		t.Fatalf("signal codes: %v", err)
	}
	return d.Input.Properties.Signals.Items.Properties.Code.Enum
}

var testKey = []byte("marai-scam-shield-fixtures-v2")

func newEnv(t *testing.T) *env {
	t.Helper()
	r := root(t)
	rules, err := risk.LoadRules(filepath.Join(r, "config/risk/send_rules.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := transfers.LoadModel(filepath.Join(r, "config/risk/send_states.json"))
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	tr := transfers.New(model, clk.now)
	cs := cases.New(clk.now)
	led := NewLedger()
	kyt := &fakeKYT{byRef: map[string]KYTResult{}}
	cfg := Config{CoolingOff: 120 * time.Second, MaxHold: 24 * time.Hour, SecondCallbackGap: 600 * time.Second, ChecksPerHour: 5, HMACKey: testKey}
	w := New(cfg, clk.now, rules, tr, cs, led, kyt, map[string]string{"BTC": "95000", "ETH": "3400", "USDC": "1"}, signalCodes(t))
	return &env{w, clk, kyt, tr, cs, led}
}

// A retiree-like account: ordinary history, plenty of funds.
func (e *env) account(acct string) {
	e.led.Set(acct, "BTC", "5")
	e.led.Set(acct, "USDC", "100000")
	e.w.SetProfile(acct, Profile{AgeDays: 900, HistoryMedianUSD: "359.00", HistorySendCount: 5, TotalBalanceUSD: "575000.00", KnownDestinations: map[string]bool{}})
}

const addr = "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu"

func (e *env) ref(address string) string { return DestinationRef(testKey, "bitcoin-testnet", address) }

func (e *env) know(acct, address string) {
	p := e.w.profiles[acct]
	p.KnownDestinations[e.ref(address)] = true
	e.w.profiles[acct] = p
}

func btc(amount, dest string) SendInput {
	return SendInput{Asset: "BTC", Network: "bitcoin-testnet", Amount: amount, Destination: dest}
}

func (e *env) state(t *testing.T, id string) transfers.State {
	t.Helper()
	s, err := e.tr.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return s.State
}

// converse runs a delivered question and its customer reply, returning the ids needed to record the answer.
func (e *env) converse(sendID, qid, reply string) (agentMsg, customerMsg Message) {
	agentMsg = e.w.AddAgentMessage(sendID, "Question "+qid, qid)
	customerMsg = e.w.AddCustomerMessage(sendID, reply, agentMsg.ID)
	return
}

// A security change in the last 72 hours forces a scam check even to a known address.
func (e *env) recentSecurityChange(acct string) {
	p := e.w.profiles[acct]
	p.HoursSinceSecurityChange = 5
	e.w.profiles[acct] = p
}
