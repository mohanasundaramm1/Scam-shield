package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"marai.local/scamshield/backend/internal/modules/risk"
	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/workflow"
)

type ruleRec struct {
	Version     int       `json:"version"`
	SHA256      string    `json:"sha256"`
	YAML        string    `json:"yaml"`
	Active      bool      `json:"active"`
	ActivatedAt time.Time `json:"-"`
	ActivatedBy string    `json:"-"`
}

// initRuleSets lists the rule file the world started with as version one of the lab history.
func (s *Server) initRuleSets() {
	body, err := s.world.RulesBody()
	if err != nil {
		return
	}
	r := s.wf().ActiveRules()
	s.imu.Lock()
	s.ruleSets = []ruleRec{{Version: r.Version, SHA256: r.SHA256, YAML: string(body), Active: true, ActivatedAt: s.world.Clock.Now(), ActivatedBy: "lab"}}
	s.imu.Unlock()
}

func (s *Server) listPersonas(w http.ResponseWriter, r *http.Request) {
	out := []map[string]string{}
	for _, p := range s.world.Personas {
		out = append(out, map[string]string{"persona_id": p.PersonaID, "name": p.Name, "story": p.Story, "locale": p.Locale, "total_balance_usd": p.TotalBalanceUSD})
	}
	writeJSON(w, 200, map[string]any{"personas": out})
}

func (s *Server) listAddresses(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "customer", "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	addrs, err := s.world.Addresses()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"addresses": addrs})
}

func (s *Server) labReset(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	if err := s.rebuild(s.world.Reset); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

var toolOfPath = map[string]string{"/score": "get_send_score", "/accounts/me/sends": "get_send_history", "/kyt/address": "check_address_risk",
	"/pause": "pause_send", "/scam-check/answers": "record_scam_answers", "/cases/handoff": "create_ticket_handoff"}

func toolName(path string) string {
	for suffix, name := range toolOfPath {
		if strings.HasSuffix(path, suffix) {
			return name
		}
	}
	return ""
}

func (s *Server) inspectSend(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	id := r.PathValue("send_id")
	x, err := s.wf().Transfer.Get(id)
	if err != nil {
		fail(w, errCode("not_found", "send not found"))
		return
	}
	points := map[string]int{}
	for _, f := range s.wf().ActiveRules().Factors {
		points[f.Code] = f.Points
	}
	factors := []map[string]any{}
	for _, c := range x.ReasonCodes {
		if p, ok := points[c]; ok {
			factors = append(factors, map[string]any{"code": c, "points": p})
		}
	}
	calls := []map[string]any{}
	s.imu.Lock()
	for _, e := range s.access {
		if e.Actor != "agent" || e.SendID != id || toolName(e.Path) == "" {
			continue
		}
		status := "ok"
		if e.Status >= 400 {
			status = "error"
		}
		calls = append(calls, map[string]any{"tool": toolName(e.Path), "status": status, "latency_ms": e.Ms, "at": e.At.UTC().Format(time.RFC3339)})
	}
	s.imu.Unlock()
	kyt := map[string]any{"risk": "low", "categories": []string{}, "screened_at": s.world.Clock.Now().Format(time.RFC3339)}
	if res, at, kerr := s.wf().Screen(id); kerr == nil {
		kyt = map[string]any{"risk": res.Risk, "categories": nonNil(res.Categories), "screened_at": at.Format(time.RFC3339)}
	}
	writeJSON(w, 200, map[string]any{"send": s.sendView(x, s.localeOf(x.AccountID)), "factors": factors, "tool_calls": calls,
		"model_route": "mock", "tokens_in": 0, "tokens_out": 0, "cost_usd": "0.00", "kyt_result": kyt,
		"evidence_revision": s.wf().Check(id).Revision, "blocked_output": nil})
}

func (s *Server) labelSend(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Label string `json:"label"`
	}
	if _, err := decode(r, &in); err != nil || (in.Label != "genuine" && in.Label != "scam") {
		fail(w, errCode("invalid_input", "label must be genuine or scam"))
		return
	}
	id := r.PathValue("send_id")
	if _, err := s.wf().Transfer.Get(id); err != nil {
		fail(w, errCode("not_found", "send not found"))
		return
	}
	s.imu.Lock()
	s.labels[id] = in.Label
	s.imu.Unlock()
	w.WriteHeader(204)
}

func (s *Server) listRuleSets(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	s.imu.Lock()
	out := []map[string]any{}
	for i := len(s.ruleSets) - 1; i >= 0; i-- {
		rs := s.ruleSets[i]
		v := map[string]any{"version": rs.Version, "sha256": rs.SHA256, "yaml": rs.YAML, "active": rs.Active}
		if !rs.ActivatedAt.IsZero() {
			v["activated_at"], v["activated_by"] = rs.ActivatedAt.Format(time.RFC3339), rs.ActivatedBy
		}
		out = append(out, v)
	}
	s.imu.Unlock()
	writeJSON(w, 200, map[string]any{"rule_sets": out})
}

type ruleDraft struct {
	YAML           string `json:"yaml"`
	ActivationNote string `json:"activation_note"`
}

func (s *Server) validateRuleSet(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	var in ruleDraft
	if _, err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	next, err := risk.ParseRules([]byte(in.YAML))
	if err != nil {
		writeJSON(w, 200, map[string]any{"valid": false, "errors": []string{err.Error()}})
		return
	}
	errs := []string{}
	cur := s.wf().ActiveRules()
	if next.Version <= cur.Version {
		errs = append(errs, fmt.Sprintf("version must be greater than the active version %d", cur.Version))
	}
	changes, verr := s.world.VectorBandChanges(cur, next)
	if verr != nil {
		fail(w, verr)
		return
	}
	writeJSON(w, 200, map[string]any{"valid": len(errs) == 0, "errors": errs, "vector_band_changes": changes})
}

func (s *Server) activateRuleSet(w http.ResponseWriter, r *http.Request) {
	sess, err := s.sessionFor(r, "lab_admin")
	if err != nil {
		fail(w, err)
		return
	}
	var in ruleDraft
	if _, err := decode(r, &in); err != nil || strings.TrimSpace(in.ActivationNote) == "" || len(in.ActivationNote) > 500 {
		fail(w, errCode("invalid_input", "yaml and activation_note are required"))
		return
	}
	next, perr := risk.ParseRules([]byte(in.YAML))
	if perr != nil || next.Version <= s.wf().ActiveRules().Version {
		fail(w, errCode("invalid_input", "rule set is invalid or its version is not newer"))
		return
	}
	s.wf().SetRules(next)
	now := s.world.Clock.Now()
	s.imu.Lock()
	for i := range s.ruleSets {
		s.ruleSets[i].Active = false
	}
	s.ruleSets = append(s.ruleSets, ruleRec{Version: next.Version, SHA256: next.SHA256, YAML: in.YAML, Active: true, ActivatedAt: now, ActivatedBy: sess.staffID})
	s.imu.Unlock()
	s.emit("rules.activated.v1", "", "", map[string]any{"version": next.Version, "sha256": next.SHA256, "by": sess.staffID})
	writeJSON(w, 201, map[string]any{"version": next.Version, "sha256": next.SHA256, "yaml": in.YAML, "active": true,
		"activated_at": now.Format(time.RFC3339), "activated_by": sess.staffID})
}

func (s *Server) addAccountEvent(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Kind       string    `json:"kind"`
		AmountUSD  string    `json:"amount_usd"`
		OccurredAt time.Time `json:"occurred_at"`
		DeviceID   string    `json:"device_id"`
	}
	if _, err := decode(r, &in); err != nil || in.OccurredAt.IsZero() {
		fail(w, errCode("invalid_input", "kind and occurred_at are required"))
		return
	}
	if err := s.wf().AccountEvent(r.PathValue("account_id"), in.Kind, in.AmountUSD, in.OccurredAt, in.DeviceID); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) submitForm(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	var in struct {
		Q1               *bool  `json:"q1_met_online"`
		Q2               *bool  `json:"q2_q4_pressure_returns_impersonation"`
		Q5               *bool  `json:"q5_q6_remote_access_or_coached"`
		ExpectedRevision *int64 `json:"expected_revision"`
	}
	raw, derr := decode(r, &in)
	if derr != nil || in.Q1 == nil || in.Q2 == nil || in.Q5 == nil || in.ExpectedRevision == nil {
		fail(w, errCode("invalid_input", "all three answers and expected_revision are required"))
		return
	}
	s.idempotent(w, r, sess.accountID, raw, func() (int, any, error) {
		send, err := s.wf().SubmitForm(sess.accountID, r.PathValue("send_id"), s.localeOf(sess.accountID),
			workflow.Form{F1: *in.Q1, F2: *in.Q2, F3: *in.Q5, ExpectedRevision: *in.ExpectedRevision})
		if err != nil {
			return 0, nil, err
		}
		return 200, s.sendView(send, s.localeOf(sess.accountID)), nil
	})
}

var activityText = map[string]map[transfers.State]string{
	"en": {
		transfers.HeldForCheck: "Your send was put on hold for a quick safety check.", transfers.PausedScamCheck: "The safety check started.",
		transfers.FallbackForm: "The safety check moved to a short form.", transfers.AwaitingCallback: "Our fraud team will call you at the number on your account.",
		transfers.CoolingOff: "A short waiting period started before your send continues.", transfers.Queued: "Your send is ready to be signed.",
		transfers.Signing: "Your send is being signed.", transfers.Submitted: "Your send was submitted.", transfers.Confirmed: "Your send was confirmed.",
		transfers.Cancelled: "Your send was cancelled and the funds were returned.", transfers.Blocked: "Your send was stopped by our checks.", transfers.Failed: "Your send could not be completed. The funds were returned.",
	},
	"es": {
		transfers.HeldForCheck: "Tu envío quedó en espera para una revisión de seguridad rápida.", transfers.PausedScamCheck: "Comenzó la revisión de seguridad.",
		transfers.FallbackForm: "La revisión pasó a un formulario corto.", transfers.AwaitingCallback: "Nuestro equipo de fraude te llamará al número de tu cuenta.",
		transfers.CoolingOff: "Comenzó una breve espera antes de que continúe tu envío.", transfers.Queued: "Tu envío está listo para firmarse.",
		transfers.Signing: "Tu envío se está firmando.", transfers.Submitted: "Tu envío fue enviado.", transfers.Confirmed: "Tu envío fue confirmado.",
		transfers.Cancelled: "Tu envío fue cancelado y los fondos fueron devueltos.", transfers.Blocked: "Nuestras revisiones detuvieron tu envío.", transfers.Failed: "Tu envío no se pudo completar. Los fondos fueron devueltos.",
	},
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	loc := s.localeOf(sess.accountID)
	mine := map[string]bool{}
	for _, x := range s.wf().Transfer.List(sess.accountID) {
		mine[x.ID] = true
	}
	type item struct {
		at   time.Time
		body map[string]any
	}
	var items []item
	for _, e := range s.wf().Transfer.Events() {
		text, known := activityText[loc][e.To]
		if !mine[e.SendID] || !known {
			continue
		}
		items = append(items, item{e.At, map[string]any{"at": e.At.Format(time.RFC3339), "kind": "send_state", "text": text, "send_id": e.SendID, "actor": string(e.Actor)}})
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 { // newest first; events at the same time keep later-first order
		items[i], items[j] = items[j], items[i]
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	out := []map[string]any{}
	for _, it := range items {
		out = append(out, it.body)
	}
	writeJSON(w, 200, map[string]any{"items": out})
}
