package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Claims bind a run token to one run, send, thread, account and tool list. Account IDs come only from here.
type Claims struct {
	Iss       string   `json:"iss"`
	Aud       string   `json:"aud"`
	Exp       int64    `json:"exp"`
	Jti       string   `json:"jti"`
	AccountID string   `json:"account_id"`
	AgentID   string   `json:"agent_id"`
	RunID     string   `json:"run_id"`
	SendID    string   `json:"send_id"`
	ThreadID  string   `json:"thread_id"`
	Locale    string   `json:"locale"`
	Tools     []string `json:"tools"`
}

var ErrBadToken = errors.New("bad token")

// Signer issues and verifies EdDSA context tokens (60 s in the lab).
type Signer struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func NewSigner(seed []byte) (*Signer, error) {
	if len(seed) == 0 {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		return &Signer{priv, priv.Public().(ed25519.PublicKey)}, nil
	}
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("token key seed must be 32 bytes")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return &Signer{priv, priv.Public().(ed25519.PublicKey)}, nil
}

var b64 = base64.RawURLEncoding

func (s *Signer) Issue(c Claims) string {
	body, _ := json.Marshal(c)
	return b64.EncodeToString(body) + "." + b64.EncodeToString(ed25519.Sign(s.priv, body))
}

// Verify checks the signature, expiry and audience. It does not check that the run or send still exist.
func (s *Signer) Verify(tok, audience string, now time.Time) (Claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return Claims{}, ErrBadToken
	}
	body, err1 := b64.DecodeString(parts[0])
	sig, err2 := b64.DecodeString(parts[1])
	if err1 != nil || err2 != nil || !ed25519.Verify(s.pub, body, sig) {
		return Claims{}, ErrBadToken
	}
	var c Claims
	if json.Unmarshal(body, &c) != nil || c.Aud != audience || now.Unix() >= c.Exp {
		return Claims{}, ErrBadToken
	}
	return c, nil
}

func (c Claims) Allows(tool string) bool {
	for _, t := range c.Tools {
		if t == tool {
			return true
		}
	}
	return false
}
