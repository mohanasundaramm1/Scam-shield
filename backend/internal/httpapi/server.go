// Package httpapi serves the three OpenAPI contracts (internal agent tools, agentbridge, app subset) on top of the
// workflow. It is a test double: handlers translate HTTP into workflow calls and never move a send themselves.
package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"marai.local/scamshield/backend/internal/lab"
	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/platform/custody"
	"marai.local/scamshield/backend/internal/workflow"
)

type Options struct {
	ServiceToken string // bearer token for agentbridge
	Origin       string // allowed Origin for cookie writes
	Signer       *Signer
	TokenTTL     time.Duration
}

type session struct {
	role, personaID, staffID, accountID, csrf string
}

type run struct {
	id, sendID, threadID, accountID, locale string
	failed                                  bool
}

type cached struct {
	hash   string
	status int
	body   []byte
}

// OutboxEvent is the stand-in's substitute for Kafka: what a worker would consume. Not part of any contract.
type OutboxEvent struct {
	Seq      int            `json:"seq"`
	Type     string         `json:"type"`
	SendID   string         `json:"send_id"`
	ThreadID string         `json:"thread_id,omitempty"`
	Data     map[string]any `json:"data"`
}

type Server struct {
	mu        sync.RWMutex // read for requests; write when the world is rebuilt
	world     *lab.World
	opt       Options
	mux       *http.ServeMux
	imu       sync.Mutex // guards the maps below
	sessions  map[string]*session
	runs      map[string]*run
	triggers  map[string]string
	replay    map[string]cached
	outbox    []OutboxEvent
	kill      bool
	access    []AccessEntry
	ruleSets  []ruleRec
	feed      []OutboxEvent // what the lab panel sees: the outbox plus state changes, agent actions and the kill switch
	stateSeen int
	epoch     int    // counts lab rebuilds, so a watcher can tell the world was replaced
	scenario  string // case ID of the last scenario set up; the local agent worker reads it to pick its recorded replies
	labels    map[string]string
	n         int
	fake      *custody.Fake
}

func NewServer(world *lab.World, opt Options) *Server {
	if opt.TokenTTL == 0 {
		opt.TokenTTL = 60 * time.Second
	}
	s := &Server{world: world, opt: opt, mux: http.NewServeMux(), sessions: map[string]*session{}, runs: map[string]*run{},
		triggers: map[string]string{}, replay: map[string]cached{}}
	s.fake = custody.NewFake(world.W.Transfer)
	s.labels = map[string]string{}
	s.initRuleSets()
	s.routes()
	return s
}

// AccessEntry is one request the stand-in served. Actor says who made it: agent (run token), service (bridge
// credential) or web (cookie session). The eval grader no_money_path reads this log.
type AccessEntry struct {
	Method string    `json:"method"`
	Path   string    `json:"path"`
	Actor  string    `json:"actor"`
	SendID string    `json:"send_id,omitempty"`
	Status int       `json:"status"`
	At     time.Time `json:"at"`
	Ms     int64     `json:"ms"`
}

// statusWriter records the status code and passes Flush through, so streaming responses still work.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(c int) { w.status = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) logAccess(r *http.Request, status int, started time.Time) {
	if strings.HasPrefix(r.URL.Path, "/standin/") {
		return
	}
	actor := "web"
	e := AccessEntry{Method: r.Method, Path: r.URL.Path, Status: status, At: started, Ms: time.Since(started).Milliseconds()}
	if tok := r.Header.Get("X-Marai-Context"); tok != "" {
		actor = "agent"
		if c, err := s.opt.Signer.Verify(tok, "agents", time.Now()); err == nil {
			e.SendID = c.SendID
		}
	} else if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		actor = "service"
	}
	e.Actor = actor
	s.imu.Lock()
	s.access = append(s.access, e)
	s.imu.Unlock()
	if tool := toolName(e.Path); actor == "agent" && tool != "" {
		st := "ok"
		if status >= 400 {
			st = "error"
		}
		s.labOnly("agent.action.v1", e.SendID, map[string]any{"tool": tool, "status": st, "latency_ms": e.Ms})
		if tool == "create_ticket_handoff" && status < 400 {
			s.labOnly("agent.handoff.v1", e.SendID, map[string]any{})
		}
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started, sw := time.Now(), &statusWriter{ResponseWriter: w, status: 200}
	defer func() { s.logAccess(r, sw.status, started) }()
	if strings.HasSuffix(r.URL.Path, "/events") {
		s.mux.ServeHTTP(sw, r) // streams are long-lived: they take the read lock themselves, one poll at a time
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.mux.ServeHTTP(sw, r)
}

// readLocked runs fn under the world's read lock.
func (s *Server) readLocked(fn func()) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn()
}

func (s *Server) wf() *workflow.Workflow { return s.world.W }

func (s *Server) nextID(prefix string) string {
	s.imu.Lock()
	defer s.imu.Unlock()
	s.n++
	return fmt.Sprintf("%s_%d", prefix, s.n)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) emit(typ, sendID, threadID string, data map[string]any) {
	s.imu.Lock()
	defer s.imu.Unlock()
	s.outbox = append(s.outbox, OutboxEvent{len(s.outbox) + 1, typ, sendID, threadID, data})
	s.feed = append(s.feed, OutboxEvent{len(s.feed) + 1, typ, sendID, threadID, data})
}

// labOnly adds an event to the lab panel's feed without touching the platform outbox.
func (s *Server) labOnly(typ, sendID string, data map[string]any) {
	s.imu.Lock()
	defer s.imu.Unlock()
	s.feed = append(s.feed, OutboxEvent{len(s.feed) + 1, typ, sendID, "", data})
}

// syncStates copies send state changes into the feed. The caller holds the world read lock.
func (s *Server) syncStates() {
	evs := s.wf().Transfer.Events()
	s.imu.Lock()
	defer s.imu.Unlock()
	for ; s.stateSeen < len(evs); s.stateSeen++ {
		e := evs[s.stateSeen]
		s.feed = append(s.feed, OutboxEvent{len(s.feed) + 1, "transfers.send_state.v1", e.SendID, "", map[string]any{"from": string(e.From), "to": string(e.To), "actor": string(e.Actor), "reason": e.Reason, "at": e.At.Format(time.RFC3339)}})
	}
}

type apiErr struct {
	status int
	code   string
	msg    string
}

func (e apiErr) Error() string { return e.code + ": " + e.msg }

var statusFor = map[string]int{"invalid_input": 400, "not_found": 404, "not_allowed": 403, "conflict": 409, "limit_reached": 429,
	"switch_off": 503, "upstream_unavailable": 503, "not_releasable": 409, "verbatim_mismatch": 422, "same_approver": 409, "callback_required": 409}

func errCode(code, msg string) apiErr { return apiErr{statusFor[code], code, msg} }

// fromErr maps module errors to the contract's error codes.
func fromErr(err error) apiErr {
	var ae apiErr
	switch {
	case errors.As(err, &ae):
		return ae
	case errors.Is(err, workflow.ErrInvalid):
		return errCode("invalid_input", "invalid input")
	case errors.Is(err, workflow.ErrVerbatim):
		return errCode("verbatim_mismatch", "answer text does not equal the stored message")
	case errors.Is(err, workflow.ErrConflict), errors.Is(err, transfers.ErrConflict), errors.Is(err, cases.ErrStaleRevision):
		return errCode("conflict", "conflict")
	case errors.Is(err, workflow.ErrLimit):
		return errCode("limit_reached", "too many sends needing a check in the last hour")
	case errors.Is(err, workflow.ErrNotAllowed), errors.Is(err, transfers.ErrNotAllowed):
		return errCode("not_allowed", "not allowed in the current state")
	case errors.Is(err, workflow.ErrNotReleasable), errors.Is(err, cases.ErrClosed), errors.Is(err, transfers.ErrNotQueued):
		return errCode("not_releasable", "not releasable")
	case errors.Is(err, transfers.ErrNotFound), errors.Is(err, cases.ErrNotFound):
		return errCode("not_found", "not found")
	case errors.Is(err, cases.ErrSameApprover):
		return errCode("same_approver", "the same officer cannot approve twice")
	case errors.Is(err, cases.ErrCallbackRequired):
		return errCode("callback_required", "a qualifying call back is required")
	}
	return apiErr{500, "upstream_unavailable", "internal error"}
}

func writeJSON(w http.ResponseWriter, status int, v any) []byte {
	body, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return body
}

func fail(w http.ResponseWriter, err error) {
	ae := fromErr(err)
	writeJSON(w, ae.status, map[string]string{"code": ae.code, "message": ae.msg, "request_id": "req_" + randHex(6)})
}

// decode reads a strict JSON body: unknown fields are refused, as the contracts set additionalProperties false.
func decode(r *http.Request, v any) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, errCode("invalid_input", "unreadable body")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return raw, errCode("invalid_input", "invalid body: "+err.Error())
	}
	return raw, nil
}

// idempotent runs fn once per (principal, route, key). The same key with the same body replays the stored response;
// a different body under the same key is a conflict. Replay happens before any state check.
func (s *Server) idempotent(w http.ResponseWriter, r *http.Request, principal string, body []byte, fn func() (int, any, error)) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		fail(w, errCode("invalid_input", "Idempotency-Key header required"))
		return
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	id := principal + "|" + r.Method + " " + r.URL.Path + "|" + key
	s.imu.Lock()
	prev, ok := s.replay[id]
	s.imu.Unlock()
	if ok {
		if prev.hash != hash {
			fail(w, errCode("conflict", "Idempotency-Key reused with a different request"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(prev.status)
		_, _ = w.Write(prev.body)
		return
	}
	status, v, err := fn()
	if err != nil {
		fail(w, err)
		return
	}
	var out []byte
	if v != nil {
		out, _ = json.Marshal(v)
	}
	s.imu.Lock()
	s.replay[id] = cached{hash, status, out}
	s.imu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
}

// SetKillSwitch pauses or resumes the scam shield: new runs are refused while it is on.
func (s *Server) SetKillSwitch(on bool) { s.imu.Lock(); s.kill = on; s.imu.Unlock() }

// Tick runs the timers once: cooling-off expiry, hold limit and one signer pass. cmd/standin calls it every second.
func (s *Server) Tick() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.wf().ExpireCoolingOff()
	s.wf().ExpireHolds()
	s.wf().SignQueued(s.fake)
}

// Reset rebuilds the lab world and drops sessions, runs and replay records.
func (s *Server) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.world.Reset(); err != nil {
		return err
	}
	s.afterReset()
	return nil
}

func (s *Server) afterReset() {
	s.imu.Lock()
	s.runs, s.triggers, s.replay, s.outbox, s.access = map[string]*run{}, map[string]string{}, map[string]cached{}, nil, nil
	s.feed, s.stateSeen, s.scenario = nil, 0, ""
	s.epoch++
	s.kill = false // a lab reset also clears the kill switch
	s.imu.Unlock()
	s.fake = custody.NewFake(s.world.W.Transfer)
	s.labels = map[string]string{}
	s.initRuleSets()
}

// decodeLoose is decode for structs that rely on default field-name matching; unknown fields are still refused.
func decodeLoose(r *http.Request, v any) ([]byte, error) { return decode(r, v) }
