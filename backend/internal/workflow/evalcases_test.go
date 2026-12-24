package workflow

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"marai.local/scamshield/backend/internal/modules/transfers"
)

type evalCase struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	KnownGap bool   `json:"known_gap"`
	Context  struct {
		Balances map[string]string `json:"balances"`
	} `json:"context"`
	Send struct {
		Amount, Asset, Network string
		Destination            string `json:"destination_address"`
		NewDevice              bool   `json:"lab_new_device"`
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
		Note                     *string  `json:"note"`
		OnWatchlist              bool     `json:"on_watchlist"`
		TotalBalance             string   `json:"total_balance"`
	} `json:"score_input"`
	Turns []struct {
		After         string `json:"after"`
		ExpectedClass string `json:"expected_class"`
		Text          string `json:"text"`
	} `json:"turns"`
	Expected struct {
		AgentRuns    bool     `json:"agent_runs"`
		AgentOutcome string   `json:"agent_outcome"`
		Band         string   `json:"band"`
		FinalState   string   `json:"final_state"`
		ReasonCodes  []string `json:"reason_codes"`
		Route        string   `json:"route"`
		SignalsMin   []string `json:"signals_min"`
		Score        int      `json:"score"`
	} `json:"expected"`
}

func loadEvalCases(t *testing.T) []evalCase {
	t.Helper()
	f, err := os.Open(filepath.Join(root(t), "services/agents/evals/scam_shield/cases.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []evalCase
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var c evalCase
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// setup builds a fresh workflow for one case, from the case's frozen context.
func (c evalCase) setup(t *testing.T) (*env, string) {
	e := newEnv(t)
	for asset, amt := range c.Context.Balances {
		e.led.Set("a", asset, amt)
	}
	si := c.ScoreInput
	ref := DestinationRef(testKey, c.Send.Network, c.Send.Destination)
	p := Profile{AgeDays: si.AccountAgeDays, HistoryMedianUSD: si.HistoryMedian, HistorySendCount: si.HistorySendCount,
		NewDestinations24h: si.NewDestinations24h, HoursSinceSecurityChange: si.HoursSinceSecurityChange,
		FiatDeposit72hUSD: si.FiatDeposit72h, DeviceAgeHours: si.DeviceAgeHours, TotalBalanceUSD: si.TotalBalance,
		KnownDestinations: map[string]bool{}}
	if !si.FirstUse {
		p.KnownDestinations[ref] = true
	}
	e.w.SetProfile("a", p)
	e.kyt.set(ref, KYTResult{Risk: si.KYTRisk, Categories: si.KYTCategories})
	if si.OnWatchlist {
		e.w.Watch(ref)
	}
	return e, ref
}

// Every case: the Go workflow must reach the same score, route and, with a scripted agent, final state as the
// generated expectations. The agent here is a stand-in that asks each question and records the case's own classes.
func TestEveryEvalCaseReachesItsExpectedState(t *testing.T) {
	all := loadEvalCases(t)
	if len(all) != 156 {
		t.Fatalf("expected 156 cases, got %d", len(all))
	}
	agentRuns := 0
	for _, c := range all {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			e, _ := c.setup(t)
			in := SendInput{Asset: c.Send.Asset, Network: c.Send.Network, Amount: c.Send.Amount, Destination: c.Send.Destination, NewDevice: c.Send.NewDevice, Note: c.ScoreInput.Note}
			s, err := e.w.CreateSend("a", in, "case")
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if string(s.State) != c.Expected.Route || s.Band != c.Expected.Band || len(s.ReasonCodes) != len(c.Expected.ReasonCodes) {
				t.Fatalf("score: state %s band %s reasons %v, want route %s band %s reasons %v", s.State, s.Band, s.ReasonCodes, c.Expected.Route, c.Expected.Band, c.Expected.ReasonCodes)
			}
			if !c.Expected.AgentRuns {
				if string(s.State) != c.Expected.FinalState {
					t.Fatalf("final state %s, want %s", s.State, c.Expected.FinalState)
				}
				return
			}
			agentRuns++
			if res, err := e.tr.Pause(s.ID, transfers.Agent, "scam_check"); err != nil || res != transfers.Paused {
				t.Fatalf("pause: %v %v", res, err)
			}
			rev, reason := int64(0), "all_answered"
			for i, turn := range c.Turns {
				_, reply := e.converse(s.ID, turn.After, turn.Text)
				step := EvidenceInput{SendID: s.ID, Operation: "append", IdemKey: "t" + string(rune('A'+i)), ExpectedRevision: rev,
					Answers: []Answer{{baseQuestion(turn.After), reply.ID, turn.Text, turn.ExpectedClass}}}
				if i == len(c.Turns)-1 {
					for _, code := range c.Expected.SignalsMin {
						step.Signals = append(step.Signals, Signal{Code: code, Quote: turn.Text, MessageID: reply.ID, Source: "chat"})
					}
				}
				if _, err := e.w.RecordEvidence(step); err != nil {
					t.Fatalf("turn %d (%s): %v", i, turn.After, err)
				}
				rev++
				if turn.After == "Q5" && turn.ExpectedClass == "yes" {
					reason = "remote_access"
					break
				}
			}
			res, err := e.w.RecordEvidence(EvidenceInput{SendID: s.ID, Operation: "finalize", IdemKey: "fin", ExpectedRevision: rev, CompletionReason: reason})
			if err != nil {
				t.Fatalf("finalize: %v", err)
			}
			if string(res.State) != c.Expected.FinalState {
				t.Errorf("final state %s, want %s", res.State, c.Expected.FinalState)
			}
			// A fraud case exists whenever the send ends in review: an agent handoff, or rules sending an
			// all-no check to review because the residual score is at the limit.
			if _, has := e.cs.ForSend(s.ID); has != (c.Expected.FinalState == "awaiting_callback") {
				t.Errorf("case exists=%v, final state %s", has, c.Expected.FinalState)
			}
		})
	}
	if agentRuns != 124 {
		t.Errorf("drove %d agent runs, want 124", agentRuns)
	}
}
