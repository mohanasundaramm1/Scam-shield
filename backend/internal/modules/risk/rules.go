package risk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

type Rule struct {
	Code     string   `yaml:"code"`
	Points   int      `yaml:"points"`
	When     string   `yaml:"when"`
	Keywords []string `yaml:"keywords"`
	expr     *Expr
}

type Band struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

// Rules is one validated rule set. SHA256 is the hash of the exact file body and is stored with every score.
type Rules struct {
	Version   int               `yaml:"version"`
	Name      string            `yaml:"name"`
	Blocks    []Rule            `yaml:"blocks"`
	Factors   []Rule            `yaml:"factors"`
	Bands     map[string]Band   `yaml:"bands"`
	ScamCheck []string          `yaml:"scam_check_required"`
	Routing   map[string]string `yaml:"routing"`
	Release   struct {
		ResidualLimit int  `yaml:"residual_limit"`
		RecheckKYT    bool `yaml:"recheck_kyt"`
	} `yaml:"release"`
	CoolingOffHours int                          `yaml:"cooling_off_hours"`
	Explanations    map[string]map[string]string `yaml:"explanations"`
	SHA256          string
	scamExprs       []*Expr
}

// LoadRules reads, validates and hashes a rule file. An invalid file is rejected as a whole.
func LoadRules(path string) (*Rules, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRules(body)
}

func ParseRules(body []byte) (*Rules, error) {
	var r Rules
	if err := yaml.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	r.SHA256 = hex.EncodeToString(sum[:])
	if err := r.validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *Rules) validate() error {
	if r.Version < 1 {
		return fmt.Errorf("invalid version")
	}
	seen := map[string]bool{}
	var codes []string
	for _, list := range []([]Rule){r.Blocks, r.Factors} {
		for i := range list {
			e, err := Compile(list[i].When)
			if err != nil {
				return fmt.Errorf("rule %s: %w", list[i].Code, err)
			}
			list[i].expr = e
			if seen[list[i].Code] {
				return fmt.Errorf("duplicate reason code")
			}
			seen[list[i].Code] = true
			codes = append(codes, list[i].Code)
		}
	}
	for _, f := range r.Factors {
		if f.Points < 0 || f.Points > 100 {
			return fmt.Errorf("invalid points")
		}
	}
	for _, line := range r.ScamCheck {
		e, err := Compile(line)
		if err != nil {
			return err
		}
		r.scamExprs = append(r.scamExprs, e)
	}
	if len(r.Bands) != 3 {
		return fmt.Errorf("invalid bands")
	}
	cover := make([]int, 101)
	for _, name := range []string{"low", "medium", "high"} {
		b, ok := r.Bands[name]
		if !ok || b.Min < 0 || b.Min > b.Max || b.Max > 100 {
			return fmt.Errorf("invalid band")
		}
		for v := b.Min; v <= b.Max; v++ {
			cover[v]++
		}
	}
	for _, n := range cover {
		if n != 1 {
			return fmt.Errorf("bands overlap or have gaps")
		}
	}
	for _, c := range append(codes, "scorer_unavailable") {
		if r.Explanations[c]["en"] == "" || r.Explanations[c]["es"] == "" {
			return fmt.Errorf("missing explanation: %s", c)
		}
	}
	if r.Release.ResidualLimit < 0 || r.Release.ResidualLimit > 100 {
		return fmt.Errorf("invalid release limit")
	}
	var keys []string
	for k, v := range r.Routing {
		keys = append(keys, k)
		if v != "queued" && v != "cooling_off" {
			return fmt.Errorf("invalid routing")
		}
	}
	sort.Strings(keys)
	if fmt.Sprint(keys) != "[low_first_use low_known medium_first_use medium_known]" {
		return fmt.Errorf("invalid routing")
	}
	if !r.Release.RecheckKYT {
		return fmt.Errorf("release screening is mandatory")
	}
	held := false
	for _, line := range r.ScamCheck {
		held = held || line == `band == "high"`
	}
	if !held {
		return fmt.Errorf("high band must be held")
	}
	return nil
}

func (r *Rules) bandFor(v int) string {
	for _, name := range []string{"low", "medium", "high"} {
		if b := r.Bands[name]; b.Min <= v && v <= b.Max {
			return name
		}
	}
	return ""
}
