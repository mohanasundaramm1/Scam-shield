// Package risk is the Go scorer for the scam-shield stand-in (SS2.x). It must match
// tools/scamshield/scorer_ref.py on every vector in fixtures/scorer_vectors.json.
package risk

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Rule expressions are a small language: and/or/not, chained comparisons, in/not in, * and /, fields,
// quoted numbers ("50000"), integers, strings and booleans. They are parsed here, never evaluated by a general interpreter.

type kind int

const (
	kNumber kind = iota
	kBool
	kString
	kStrings
)

var numericFields = map[string]bool{"amount": true, "history.send_count": true, "history.median_amount": true,
	"history.new_destinations_24h": true, "account.age_days": true, "account.total_balance": true,
	"account.hours_since_security_change": true, "account.fiat_deposit_72h": true, "session.device_age_hours": true}
var boolFields = map[string]bool{"destination.first_use": true, "destination.on_watchlist": true, "note.matches_keywords": true}
var stringFields = map[string]bool{"kyt.risk": true, "band": true}
var stringsFields = map[string]bool{"kyt.categories": true, "reason_codes": true}

func fieldKind(name string) (kind, bool) {
	switch {
	case numericFields[name]:
		return kNumber, true
	case boolFields[name]:
		return kBool, true
	case stringFields[name]:
		return kString, true
	case stringsFields[name]:
		return kStrings, true
	}
	return 0, false
}

type node interface{}
type lit struct {
	k   kind
	val interface{} // *big.Rat, string or bool
}
type field struct{ name string }
type binop struct {
	op   byte // '*' or '/'
	l, r node
}
type notop struct{ x node }
type boolop struct {
	and bool
	xs  []node
}
type cmp struct {
	first node
	ops   []string
	rest  []node
}

var numberRE = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Expr is a parsed, type-checked boolean expression.
type Expr struct{ root node }

type parser struct {
	toks []string
	pos  int
}

func tokenize(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c == '"' || c == '\'':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				return nil, fmt.Errorf("unterminated string")
			}
			out = append(out, "S"+s[i+1:i+1+j])
			i += j + 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			out = append(out, "N"+s[i:j])
			i = j
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			for j < len(s) && (s[j] == '_' || s[j] == '.' || s[j] >= '0' && s[j] <= '9' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z') {
				j++
			}
			out = append(out, "I"+s[i:j])
			i = j
		case strings.HasPrefix(s[i:], "==") || strings.HasPrefix(s[i:], "!=") || strings.HasPrefix(s[i:], "<=") || strings.HasPrefix(s[i:], ">="):
			out = append(out, "O"+s[i:i+2])
			i += 2
		case strings.ContainsRune("<>()*/", rune(c)):
			out = append(out, "O"+string(c))
			i++
		default:
			return nil, fmt.Errorf("unsupported character %q", c)
		}
	}
	return out, nil
}

func (p *parser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}
func (p *parser) next() string       { t := p.peek(); p.pos++; return t }
func (p *parser) isKw(k string) bool { return p.peek() == "I"+k }

func (p *parser) parseOr() (node, error) {
	first, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	xs := []node{first}
	for p.isKw("or") {
		p.next()
		x, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		xs = append(xs, x)
	}
	if len(xs) == 1 {
		return first, nil
	}
	return boolop{false, xs}, nil
}

func (p *parser) parseAnd() (node, error) {
	first, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	xs := []node{first}
	for p.isKw("and") {
		p.next()
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		xs = append(xs, x)
	}
	if len(xs) == 1 {
		return first, nil
	}
	return boolop{true, xs}, nil
}

func (p *parser) parseNot() (node, error) {
	if p.isKw("not") {
		p.next()
		x, err := p.parseNot()
		return notop{x}, err
	}
	return p.parseCmp()
}

func (p *parser) parseCmp() (node, error) {
	first, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	c := cmp{first: first}
	for {
		var op string
		switch t := p.peek(); {
		case strings.HasPrefix(t, "O") && strings.Contains("== != < <= > >=", t[1:]) && t != "O(" && t != "O)" && t != "O*" && t != "O/":
			op = p.next()[1:]
		case p.isKw("in"):
			p.next()
			op = "in"
		case p.isKw("not") && p.pos+1 < len(p.toks) && p.toks[p.pos+1] == "Iin":
			p.pos += 2
			op = "not in"
		}
		if op == "" {
			break
		}
		x, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		c.ops, c.rest = append(c.ops, op), append(c.rest, x)
	}
	if len(c.ops) == 0 {
		return first, nil
	}
	return c, nil
}

func (p *parser) parseTerm() (node, error) {
	l, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for p.peek() == "O*" || p.peek() == "O/" {
		op := p.next()[1]
		r, err := p.parseAtom()
		if err != nil {
			return nil, err
		}
		l = binop{op, l, r}
	}
	return l, nil
}

func (p *parser) parseAtom() (node, error) {
	t := p.next()
	switch {
	case t == "O(":
		x, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.next() != "O)" {
			return nil, fmt.Errorf("missing )")
		}
		return x, nil
	case strings.HasPrefix(t, "N"):
		r, _ := new(big.Rat).SetString(t[1:])
		return lit{kNumber, r}, nil
	case strings.HasPrefix(t, "S"):
		if numberRE.MatchString(t[1:]) {
			r, _ := new(big.Rat).SetString(t[1:])
			return lit{kNumber, r}, nil
		}
		return lit{kString, t[1:]}, nil
	case t == "ITrue" || t == "Itrue":
		return lit{kBool, true}, nil
	case t == "IFalse" || t == "Ifalse":
		return lit{kBool, false}, nil
	case strings.HasPrefix(t, "I"):
		if _, ok := fieldKind(t[1:]); !ok {
			return nil, fmt.Errorf("unknown field %s", t[1:])
		}
		return field{t[1:]}, nil
	}
	return nil, fmt.Errorf("unsupported expression near %q", t)
}

func kindOf(n node) (kind, error) {
	switch x := n.(type) {
	case lit:
		return x.k, nil
	case field:
		k, _ := fieldKind(x.name)
		return k, nil
	case binop:
		l, err := kindOf(x.l)
		if err != nil {
			return 0, err
		}
		r, err := kindOf(x.r)
		if err != nil {
			return 0, err
		}
		if l != kNumber || r != kNumber {
			return 0, fmt.Errorf("arithmetic requires decimals")
		}
		return kNumber, nil
	case boolop:
		for _, y := range x.xs {
			if k, err := kindOf(y); err != nil || k != kBool {
				return 0, fmt.Errorf("boolean expression required")
			}
		}
		return kBool, nil
	case notop:
		if k, err := kindOf(x.x); err != nil || k != kBool {
			return 0, fmt.Errorf("not requires boolean")
		}
		return kBool, nil
	case cmp:
		left, err := kindOf(x.first)
		if err != nil {
			return 0, err
		}
		for i, op := range x.ops {
			right, err := kindOf(x.rest[i])
			if err != nil {
				return 0, err
			}
			switch {
			case op == "in" || op == "not in":
				if left != kString || right != kStrings {
					return 0, fmt.Errorf("membership requires string and string list")
				}
			case left != right || (strings.HasPrefix(op, "<") || strings.HasPrefix(op, ">")) && left != kNumber:
				return 0, fmt.Errorf("incompatible comparison")
			}
			left = right
		}
		return kBool, nil
	}
	return 0, fmt.Errorf("unsupported expression")
}

// Compile parses and type-checks one rule expression. It must be boolean.
func Compile(src string) (*Expr, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	n, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.pos != len(toks) {
		return nil, fmt.Errorf("unexpected %q", toks[p.pos])
	}
	if k, err := kindOf(n); err != nil {
		return nil, err
	} else if k != kBool {
		return nil, fmt.Errorf("rule must return boolean")
	}
	return &Expr{n}, nil
}

// Env holds the values a rule can read, by field name.
type Env map[string]interface{}

var errDivZero = fmt.Errorf("division by zero")

func eval(n node, env Env) (interface{}, error) {
	switch x := n.(type) {
	case lit:
		return x.val, nil
	case field:
		return env[x.name], nil
	case notop:
		v, err := eval(x.x, env)
		return !v.(bool), err
	case boolop:
		for _, y := range x.xs { // short-circuits like the reference, so a skipped division never runs
			v, err := eval(y, env)
			if err != nil {
				return nil, err
			}
			if v.(bool) != x.and {
				return !x.and, nil
			}
		}
		return x.and, nil
	case binop:
		a, err := eval(x.l, env)
		if err != nil {
			return nil, err
		}
		b, err := eval(x.r, env)
		if err != nil {
			return nil, err
		}
		l, r := a.(*big.Rat), b.(*big.Rat)
		if x.op == '*' {
			return new(big.Rat).Mul(l, r), nil
		}
		if r.Sign() == 0 {
			return nil, errDivZero
		}
		return new(big.Rat).Quo(l, r), nil
	case cmp:
		a, err := eval(x.first, env)
		if err != nil {
			return nil, err
		}
		for i, op := range x.ops {
			b, err := eval(x.rest[i], env)
			if err != nil {
				return nil, err
			}
			if !compare(op, a, b) {
				return false, nil
			}
			a = b
		}
		return true, nil
	}
	return nil, fmt.Errorf("unsupported expression")
}

func compare(op string, a, b interface{}) bool {
	if op == "in" || op == "not in" {
		found := false
		for _, s := range b.([]string) {
			found = found || s == a.(string)
		}
		return found == (op == "in")
	}
	switch av := a.(type) {
	case *big.Rat:
		c := av.Cmp(b.(*big.Rat))
		return map[string]bool{"==": c == 0, "!=": c != 0, "<": c < 0, "<=": c <= 0, ">": c > 0, ">=": c >= 0}[op]
	case string:
		return (av == b.(string)) == (op == "==")
	case bool:
		return (av == b.(bool)) == (op == "==")
	}
	return false
}

// Truthy evaluates the rule; an arithmetic error such as dividing by zero makes it false, as in the reference.
func (e *Expr) Truthy(env Env) bool {
	v, err := eval(e.root, env)
	if err != nil {
		return false
	}
	b, _ := v.(bool)
	return b
}
