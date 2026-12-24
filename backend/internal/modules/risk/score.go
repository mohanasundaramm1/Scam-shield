package risk

import (
	"math/big"
	"regexp"
	"sort"
	"strings"
)

// Features is the scorer's input, as the rules see it. Money is a decimal string, never a float.
type Features struct {
	Amount                   string   `json:"amount"`
	KYTRisk                  string   `json:"kyt_risk"`
	KYTCategories            []string `json:"kyt_categories"`
	FirstUse                 bool     `json:"first_use"`
	OnWatchlist              bool     `json:"on_watchlist"`
	HistorySendCount         int      `json:"history_send_count"`
	HistoryMedian            string   `json:"history_median"`
	NewDestinations24h       int      `json:"new_destinations_24h"`
	AccountAgeDays           int      `json:"account_age_days"`
	TotalBalance             string   `json:"total_balance"`
	HoursSinceSecurityChange int      `json:"hours_since_security_change"`
	FiatDeposit72h           string   `json:"fiat_deposit_72h"`
	DeviceAgeHours           int      `json:"device_age_hours"`
	Note                     *string  `json:"note"`
}

// NewFeatures returns features with the reference defaults for optional inputs.
func NewFeatures() Features {
	return Features{HoursSinceSecurityChange: 1000000, DeviceAgeHours: 1000000, FiatDeposit72h: "0"}
}

type Factor struct {
	Code   string `json:"code"`
	Points int    `json:"points"`
}

type Result struct {
	Score             int      `json:"score"`
	Band              string   `json:"band"`
	ReasonCodes       []string `json:"reason_codes"`
	Factors           []Factor `json:"factors"`
	Blocked           bool     `json:"blocked"`
	ScamCheckRequired bool     `json:"scam_check_required"`
	Route             string   `json:"route"`
	WarningRequired   bool     `json:"warning_required"`
	RuleSetVersion    int      `json:"rule_set_version"`
	RuleSetSHA256     string   `json:"rule_set_sha256"`
}

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		r = new(big.Rat)
	}
	return r
}

var nonWord = regexp.MustCompile(`[^a-z0-9 ]`)

func noteMatches(note *string, keywords []string) bool {
	if note == nil || *note == "" {
		return false
	}
	text := " " + nonWord.ReplaceAllString(strings.ToLower(*note), " ") + " "
	for _, k := range keywords {
		if strings.Contains(text, " "+k+" ") {
			return true
		}
	}
	return false
}

func (r *Rules) env(f Features) Env {
	var kw []string
	for _, x := range r.Factors {
		if x.Code == "note_keywords" {
			kw = x.Keywords
		}
	}
	cats := f.KYTCategories
	if cats == nil {
		cats = []string{}
	}
	n := func(v int) *big.Rat { return big.NewRat(int64(v), 1) }
	return Env{
		"amount": rat(f.Amount), "kyt.risk": f.KYTRisk, "kyt.categories": cats,
		"destination.first_use": f.FirstUse, "destination.on_watchlist": f.OnWatchlist,
		"history.send_count": n(f.HistorySendCount), "history.median_amount": rat(f.HistoryMedian),
		"history.new_destinations_24h": n(f.NewDestinations24h), "account.age_days": n(f.AccountAgeDays),
		"account.total_balance": rat(f.TotalBalance), "account.hours_since_security_change": n(f.HoursSinceSecurityChange),
		"account.fiat_deposit_72h": rat(f.FiatDeposit72h), "session.device_age_hours": n(f.DeviceAgeHours),
		"note.matches_keywords": noteMatches(f.Note, kw),
	}
}

// Score is a pure function of the rules and the features.
func (r *Rules) Score(f Features) Result {
	env := r.env(f)
	res := Result{RuleSetVersion: r.Version, RuleSetSHA256: r.SHA256, ReasonCodes: []string{}, Factors: []Factor{}}
	for _, b := range r.Blocks {
		if b.expr.Truthy(env) {
			res.ReasonCodes = append(res.ReasonCodes, b.Code)
		}
	}
	if len(res.ReasonCodes) > 0 {
		res.Score, res.Band, res.Blocked, res.Route = 100, "high", true, "blocked"
		return res
	}
	var hits []Factor
	for _, x := range r.Factors {
		if x.expr.Truthy(env) {
			hits = append(hits, Factor{x.Code, x.Points})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Points != hits[j].Points {
			return hits[i].Points > hits[j].Points
		}
		return hits[i].Code < hits[j].Code
	})
	total := 0
	for _, h := range hits {
		total += h.Points
		res.ReasonCodes = append(res.ReasonCodes, h.Code)
	}
	if total > 100 {
		total = 100
	}
	res.Score, res.Band = total, r.bandFor(total)
	if hits != nil {
		res.Factors = hits
	}
	env["band"], env["reason_codes"] = res.Band, res.ReasonCodes
	for _, e := range r.scamExprs {
		res.ScamCheckRequired = res.ScamCheckRequired || e.Truthy(env)
	}
	if res.ScamCheckRequired {
		res.Route = "held_for_check"
	} else {
		band := res.Band
		if band == "high" {
			band = "medium"
		}
		use := "known"
		if f.FirstUse {
			use = "first_use"
		}
		res.Route = r.Routing[band+"_"+use]
	}
	res.WarningRequired = res.Band == "medium" && !f.FirstUse && !res.ScamCheckRequired
	return res
}
