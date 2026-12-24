package risk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, _ := os.Getwd()
	for ; dir != "/"; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "config/risk/send_rules.yaml")); err == nil {
			return dir
		}
	}
	t.Fatal("repo root not found")
	return ""
}

func loadRules(t *testing.T) *Rules {
	t.Helper()
	r, err := LoadRules(filepath.Join(repoRoot(t), "config/risk/send_rules.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type vectorFile struct {
	SHA     string `json:"rule_set_sha256"`
	Version int    `json:"rule_set_version"`
	Vectors []struct {
		Name     string          `json:"name"`
		Input    json.RawMessage `json:"input"`
		Expected map[string]any  `json:"expected"`
	} `json:"vectors"`
}

// Every golden vector must produce exactly the expected fields, the same bar the Python reference meets.
func TestGoldenVectors(t *testing.T) {
	rules := loadRules(t)
	body, _ := os.ReadFile(filepath.Join(repoRoot(t), "fixtures/scorer_vectors.json"))
	var vf vectorFile
	if err := json.Unmarshal(body, &vf); err != nil {
		t.Fatal(err)
	}
	if len(vf.Vectors) != 293 {
		t.Fatalf("expected 293 vectors, got %d", len(vf.Vectors))
	}
	if rules.SHA256 != vf.SHA || rules.Version != vf.Version {
		t.Fatalf("rule set hash/version %s v%d differ from the vectors %s v%d", rules.SHA256, rules.Version, vf.SHA, vf.Version)
	}
	for _, v := range vf.Vectors {
		f := NewFeatures()
		if err := json.Unmarshal(v.Input, &f); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		res := rules.Score(f)
		raw, _ := json.Marshal(res)
		var got map[string]any
		_ = json.Unmarshal(raw, &got)
		for k, want := range v.Expected {
			if !reflect.DeepEqual(got[k], want) {
				t.Errorf("%s: %s = %v, want %v", v.Name, k, got[k], want)
			}
		}
	}
}

func TestBandBoundaries(t *testing.T) {
	r := loadRules(t)
	for v, band := range map[int]string{0: "low", 29: "low", 30: "medium", 59: "medium", 60: "high", 100: "high"} {
		if got := r.bandFor(v); got != band {
			t.Errorf("score %d: %s, want %s", v, got, band)
		}
	}
}

func TestReleasePolicy(t *testing.T) {
	r := loadRules(t)
	ok := func(score int) CheckInput {
		return CheckInput{Residual: Result{Score: score}, KYTRisk: "low", Complete: true, ScreeningOK: true}
	}
	cases := []struct {
		name string
		mod  func(*CheckInput)
		want string
	}{
		{"block beats warning", func(c *CheckInput) { c.Blocked, c.AnyFlag = true, true }, "blocked"},
		{"high kyt blocks", func(c *CheckInput) { c.KYTRisk = "high" }, "blocked"},
		{"warning goes to review", func(c *CheckInput) { c.AnyFlag = true }, "awaiting_callback"},
		{"warning survives an outage", func(c *CheckInput) { c.AnyFlag, c.ScreeningOK = true, false }, "awaiting_callback"},
		{"screening unavailable holds", func(c *CheckInput) { c.ScreeningOK = false }, "held_for_check"},
		{"incomplete holds", func(c *CheckInput) { c.Complete = false }, "held_for_check"},
		{"medium kyt never auto-releases", func(c *CheckInput) { c.KYTRisk = "medium" }, "awaiting_callback"},
		{"79 releases", func(c *CheckInput) { c.Residual.Score = 79 }, "queued"},
		{"79 first use cools off", func(c *CheckInput) { c.Residual.Score, c.FirstUse = 79, true }, "cooling_off"},
		{"80 goes to review", func(c *CheckInput) { c.Residual.Score = 80 }, "awaiting_callback"},
	}
	for _, c := range cases {
		in := ok(10)
		c.mod(&in)
		if got, err := r.AfterCheck(in); err != nil || got != c.want {
			t.Errorf("%s: %s %v, want %s", c.name, got, err, c.want)
		}
	}
	in := ok(10)
	in.KYTRisk = "unknown"
	if _, err := r.AfterCheck(in); err == nil {
		t.Error("unknown KYT risk must be an error")
	}
}

func TestStaffReleaseTarget(t *testing.T) {
	cases := []struct {
		first   bool
		signals []string
		cbs     []int64
		want    string
	}{
		{false, []string{"met_online"}, []int64{0}, "queued"},
		{true, []string{"met_online"}, []int64{0}, "cooling_off"},
		{false, []string{"remote_access"}, []int64{0}, "callback_required"},
		{false, []string{"remote_access"}, []int64{0, 599}, "callback_required"},
		{false, []string{"remote_access"}, []int64{0, 600}, "cooling_off"},
		{true, []string{"told_what_to_say"}, []int64{0, 600}, "cooling_off"},
	}
	for _, c := range cases {
		if got := StaffReleaseTarget(c.first, c.signals, c.cbs, 600); got != c.want {
			t.Errorf("%v: %s, want %s", c, got, c.want)
		}
	}
}

func TestExpressionsRejectAnythingOutsideTheLanguage(t *testing.T) {
	for _, src := range []string{"__import__('os')", "account.__class__", "amount + 2", "amount ** 2",
		"[x for x in reason_codes]", "kyt.risk / 2 > 1", "amount == kyt.risk", "amount", "unknown.field == 1", `"a" in amount`} {
		if _, err := Compile(src); err == nil {
			t.Errorf("%q should be rejected", src)
		}
	}
}

func TestDivisionByZeroMakesARuleFalseAndAndShortCircuits(t *testing.T) {
	e, err := Compile(`history.send_count >= 3 and amount / history.median_amount >= 10`)
	if err != nil {
		t.Fatal(err)
	}
	r := loadRules(t)
	f := NewFeatures()
	f.Amount, f.HistoryMedian, f.TotalBalance = "100", "0", "1000"
	f.HistorySendCount = 0
	if e.Truthy(r.env(f)) {
		t.Error("send_count 0 must short-circuit to false")
	}
	f.HistorySendCount = 5
	if e.Truthy(r.env(f)) {
		t.Error("division by zero must make the rule false")
	}
	f.HistoryMedian = "10"
	if !e.Truthy(r.env(f)) {
		t.Error("100 / 10 >= 10 must be true")
	}
}

func TestInvalidRuleSetsAreRejected(t *testing.T) {
	body, _ := os.ReadFile(filepath.Join(repoRoot(t), "config/risk/send_rules.yaml"))
	good := string(body)
	for name, mutated := range map[string]string{
		"negative points":     strings.Replace(good, "points: 20", "points: -1", 1),
		"missing explanation": strings.Replace(good, "  kyt_high:\n", "  kyt_high_x:\n", 1),
		"band gap":            strings.Replace(good, "low:    { min: 0,  max: 29 }", "low:    { min: 0,  max: 30 }", 1),
		"missing route":       strings.Replace(good, "  low_known: queued\n", "", 1),
		"high not held":       strings.Replace(good, "  - band == \"high\"\n", "", 1),
		"no recheck":          strings.Replace(good, "recheck_kyt: true", "recheck_kyt: false", 1),
		"bad expression":      strings.Replace(good, "when: destination.first_use", "when: destination.first_use + 1", 1),
	} {
		if mutated == good {
			t.Errorf("%s: mutation did not change the file", name)
			continue
		}
		if _, err := ParseRules([]byte(mutated)); err == nil {
			t.Errorf("%s: invalid rules were accepted", name)
		}
	}
	if _, err := ParseRules([]byte(good)); err != nil {
		t.Fatalf("the real rules must parse: %v", err)
	}
}

func TestSameInputAndRulesAlwaysGiveTheSameResult(t *testing.T) {
	r := loadRules(t)
	f := NewFeatures()
	f.Amount, f.HistoryMedian, f.TotalBalance, f.FirstUse = "12000", "300", "13000", true
	a, b := r.Score(f), r.Score(f)
	if !reflect.DeepEqual(a, b) || a.RuleSetSHA256 == "" {
		t.Error("score must be deterministic and carry the rule set hash")
	}
}
