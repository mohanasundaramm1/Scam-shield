package httpapi

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"marai.local/scamshield/backend/internal/lab"
	"marai.local/scamshield/backend/internal/modules/cases"
	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/workflow"
)

func (s *Server) routes() {
	m := s.mux
	// internal agent-tool API
	m.HandleFunc("GET /internal/v1/sends/{send_id}/score", s.getScore)
	m.HandleFunc("GET /internal/v1/accounts/me/sends", s.getHistory)
	m.HandleFunc("POST /internal/v1/kyt/address", s.checkAddress)
	m.HandleFunc("POST /internal/v1/sends/{send_id}/pause", s.pauseSend)
	m.HandleFunc("POST /internal/v1/sends/{send_id}/scam-check/answers", s.recordAnswers)
	m.HandleFunc("POST /internal/v1/cases/handoff", s.createHandoff)
	// agentbridge
	m.HandleFunc("POST /internal/v1/agentbridge/runs", s.startOrResumeRun)
	m.HandleFunc("POST /internal/v1/agentbridge/failures", s.reportRunFailure)
	m.HandleFunc("POST /internal/v1/threads/{thread_id}/messages", s.postAgentMessage)
	// app subset
	m.HandleFunc("POST /v1/lab/login", s.login)
	m.HandleFunc("GET /v1/me", s.me)
	m.HandleFunc("POST /v1/lab/scenarios/setup", s.setupScenario)
	m.HandleFunc("PUT /v1/lab/killswitch", s.killSwitch)
	m.HandleFunc("POST /v1/sends", s.createSend)
	m.HandleFunc("GET /v1/sends", s.listSends)
	m.HandleFunc("GET /v1/sends/{send_id}", s.getSend)
	m.HandleFunc("POST /v1/sends/{send_id}/cancel", s.cancelSend)
	m.HandleFunc("GET /v1/threads/{thread_id}/messages", s.listMessages)
	m.HandleFunc("POST /v1/threads/{thread_id}/messages", s.postCustomerMessage)
	m.HandleFunc("GET /v1/staff/cases", s.listCases)
	m.HandleFunc("GET /v1/staff/cases/{case_id}", s.getCase)
	m.HandleFunc("POST /v1/staff/cases/{case_id}/callbacks", s.logCallback)
	m.HandleFunc("POST /v1/staff/cases/{case_id}/approve", s.approveCase)
	m.HandleFunc("POST /v1/staff/cases/{case_id}/reject", s.rejectCase)
	// test-double only: what a Kafka consumer would see (the customer message event also carries the text and sequence
	// so the runtime needs no read route). Not part of any contract.
	m.HandleFunc("GET /v1/lab/personas", s.listPersonas)
	m.HandleFunc("GET /v1/lab/addresses", s.listAddresses)
	m.HandleFunc("POST /v1/lab/reset", s.labReset)
	m.HandleFunc("GET /v1/lab/events", s.labEvents)
	m.HandleFunc("GET /v1/lab/sends/{send_id}/inspect", s.inspectSend)
	m.HandleFunc("POST /v1/lab/sends/{send_id}/label", s.labelSend)
	m.HandleFunc("GET /v1/lab/rules", s.listRuleSets)
	m.HandleFunc("POST /v1/lab/rules", s.activateRuleSet)
	m.HandleFunc("POST /v1/lab/rules/validate", s.validateRuleSet)
	m.HandleFunc("POST /v1/lab/accounts/{account_id}/events", s.addAccountEvent)
	m.HandleFunc("GET /v1/sends/{send_id}/events", s.sendEvents)
	m.HandleFunc("POST /v1/sends/{send_id}/scam-check/form", s.submitForm)
	m.HandleFunc("GET /v1/threads/{thread_id}/events", s.threadEvents)
	m.HandleFunc("GET /v1/activity", s.activity)
	m.HandleFunc("GET /standin/v1/outbox", s.readOutbox)
	m.HandleFunc("GET /standin/v1/access-log", s.readAccessLog)
	m.HandleFunc("GET /standin/v1/scenario", s.readScenario)
	m.HandleFunc("GET /standin/v1/evidence/{send_id}", s.readEvidence)
}

// --- sessions ---

func (s *Server) sessionFor(r *http.Request, roles ...string) (*session, error) {
	ck, err := r.Cookie("mx_session")
	if err != nil {
		return nil, errCode("not_allowed", "login required")
	}
	s.imu.Lock()
	sess := s.sessions[ck.Value]
	s.imu.Unlock()
	if sess == nil {
		return nil, errCode("not_allowed", "login required")
	}
	ok := false
	for _, role := range roles {
		ok = ok || sess.role == role
	}
	if !ok {
		return nil, errCode("not_allowed", "role not allowed")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if r.Header.Get("Origin") != s.opt.Origin || r.Header.Get("X-CSRF-Token") != sess.csrf {
			return nil, errCode("not_allowed", "origin or CSRF token rejected")
		}
	}
	return sess, nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, err := s.sessionFor(r, "customer", "fraud_officer", "lab_admin")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, s.meView(sess))
}

func (s *Server) meView(sess *session) map[string]any {
	out := map[string]any{"role": sess.role, "csrf_token": sess.csrf}
	if sess.role == "customer" {
		p, _ := s.world.Persona(sess.personaID)
		bal := []map[string]string{}
		for _, asset := range []string{"BTC", "ETH", "USDC"} {
			if _, ok := p.Balances[asset]; !ok {
				continue
			}
			amt := s.wf().Ledger.Available(sess.accountID, asset)
			bal = append(bal, map[string]string{"asset": asset, "amount": amt.FloatString(8), "usd": s.wf().AmountUSD(asset, amt.FloatString(8))})
		}
		out["display_name"], out["account_id"], out["persona_id"], out["locale"], out["phone_last4"], out["balances"] =
			p.Name, p.AccountID, p.PersonaID, p.Locale, p.PhoneLast4, bal
	} else {
		st, _ := s.world.StaffByID(sess.staffID)
		out["display_name"] = st.DisplayName
	}
	return out
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != s.opt.Origin {
		fail(w, errCode("not_allowed", "origin rejected"))
		return
	}
	var in struct {
		Role      string `json:"role"`
		PersonaID string `json:"persona_id"`
		StaffID   string `json:"staff_id"`
	}
	if _, err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	sess := &session{role: in.Role, csrf: randHex(16)}
	switch in.Role {
	case "customer":
		p, ok := s.world.Persona(in.PersonaID)
		if !ok || in.StaffID != "" {
			fail(w, errCode("invalid_input", "unknown persona"))
			return
		}
		sess.personaID, sess.accountID = p.PersonaID, p.AccountID
	case "fraud_officer", "lab_admin":
		st, ok := s.world.StaffByID(in.StaffID)
		if !ok || st.Role != in.Role || in.PersonaID != "" {
			fail(w, errCode("invalid_input", "unknown staff member"))
			return
		}
		sess.staffID = st.StaffID
	default:
		fail(w, errCode("invalid_input", "unknown role"))
		return
	}
	id := randHex(24)
	s.imu.Lock()
	s.sessions[id] = sess
	s.imu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "mx_session", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, 200, s.meView(sess))
}

// rebuild runs fn with the world's write lock: ServeHTTP holds a read lock, so trade it for the write lock.
func (s *Server) rebuild(fn func() error) error {
	s.mu.RUnlock()
	s.mu.Lock()
	err := fn()
	if err == nil {
		s.afterReset()
	}
	s.mu.Unlock()
	s.mu.RLock()
	return err
}

func (s *Server) setupScenario(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		CaseID string `json:"case_id"`
	}
	if _, err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	var p lab.Persona
	var at time.Time
	err := s.rebuild(func() (e error) { p, at, e = s.world.SetupCase(in.CaseID); return })
	if err != nil {
		fail(w, errCode("not_found", "unknown case"))
		return
	}
	s.imu.Lock()
	s.scenario = in.CaseID // set after the rebuild, which clears it
	s.imu.Unlock()
	writeJSON(w, 200, map[string]string{"persona_id": p.PersonaID, "clock_at": at.Format(time.RFC3339)})
}

func (s *Server) killSwitch(w http.ResponseWriter, r *http.Request) {
	if _, err := s.sessionFor(r, "lab_admin"); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Scope     string `json:"scope"`
		Paused    *bool  `json:"paused"`
		AccountID string `json:"account_id"`
	}
	if _, err := decode(r, &in); err != nil || in.Paused == nil || (in.Scope != "scam_shield" && in.Scope != "all_agents" && in.Scope != "persona_pause_all") {
		fail(w, errCode("invalid_input", "scope and paused are required"))
		return
	}
	s.SetKillSwitch(*in.Paused)
	s.emit("killswitch.changed.v1", "", "", map[string]any{"scope": in.Scope, "paused": *in.Paused, "account_id": in.AccountID})
	w.WriteHeader(204)
}

// --- customer ---

func (s *Server) customer(w http.ResponseWriter, r *http.Request) (*session, bool) {
	sess, err := s.sessionFor(r, "customer")
	if err != nil {
		fail(w, err)
		return nil, false
	}
	return sess, true
}

func (s *Server) sendView(x transfers.Send, locale string) map[string]any {
	chk := s.wf().Check(x.ID)
	reservation := map[string]string{"active": "held", "settled": "consumed", "released": "released"}[s.wf().Ledger.Status(x.ID)]
	if reservation == "" {
		reservation = "held"
	}
	v := map[string]any{"send_id": x.ID, "state": string(x.State), "asset": x.Asset, "network": x.Network, "amount": x.Amount,
		"amount_usd": x.AmountUSD, "destination_ref": x.DestinationRef, "destination_display": s.wf().DestinationDisplay(x.ID),
		"first_use": x.FirstUse, "explanations": s.wf().Explanations(x.ReasonCodes, locale), "created_at": x.CreatedAt.Format(time.RFC3339),
		"updated_at": x.EnteredStateAt.Format(time.RFC3339), "warning_required": x.WarningRequired, "evidence_revision": chk.Revision,
		"reservation_status": reservation, "processing_delayed": false, "thread_id": nil, "check_status": nil, "cooling_off_until": nil}
	if x.Band != "" {
		v["band"] = x.Band
	}
	if x.ScamCheckRequired || !x.HasScore {
		v["thread_id"], v["check_status"] = workflow.ThreadID(x.ID), chk.Status
	}
	if x.State == transfers.CoolingOff {
		v["cooling_off_until"] = x.EnteredStateAt.Add(s.coolingOff()).Format(time.RFC3339)
	}
	return v
}

func (s *Server) coolingOff() time.Duration { return s.world.Cfg.CoolingOff }

func (s *Server) localeOf(acct string) string {
	if p, ok := s.world.PersonaByAccount(acct); ok {
		return p.Locale
	}
	return "en"
}

func (s *Server) createSend(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	var in struct {
		Asset, Network string
		Destination    string  `json:"destination_address"`
		Amount         string  `json:"amount"`
		Note           *string `json:"note"`
		NewDevice      bool    `json:"lab_new_device"`
	}
	raw, derr := decodeLoose(r, &in)
	if derr != nil {
		fail(w, derr)
		return
	}
	s.idempotent(w, r, sess.accountID, raw, func() (int, any, error) {
		send, err := s.wf().CreateSend(sess.accountID, workflow.SendInput{Asset: in.Asset, Network: in.Network, Amount: in.Amount,
			Destination: in.Destination, Note: in.Note, NewDevice: in.NewDevice}, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return 0, nil, err
		}
		s.emit("risk.send_scored.v1", send.ID, workflow.ThreadID(send.ID), map[string]any{"state": string(send.State), "scam_check_required": send.ScamCheckRequired || !send.HasScore})
		return 201, s.sendView(send, s.localeOf(sess.accountID)), nil
	})
}

func (s *Server) ownSend(sess *session, id string) (transfers.Send, error) {
	x, err := s.wf().Transfer.Get(id)
	if err != nil || x.AccountID != sess.accountID {
		return transfers.Send{}, errCode("not_found", "send not found")
	}
	return x, nil
}

func (s *Server) listSends(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	xs := s.wf().Transfer.List(sess.accountID)
	sort.Slice(xs, func(i, j int) bool {
		return xs[i].CreatedAt.After(xs[j].CreatedAt) || xs[i].CreatedAt.Equal(xs[j].CreatedAt) && xs[i].ID > xs[j].ID
	})
	out := []map[string]any{}
	for _, x := range xs {
		out = append(out, s.sendView(x, s.localeOf(sess.accountID)))
	}
	writeJSON(w, 200, map[string]any{"sends": out})
}

func (s *Server) getSend(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	x, err := s.ownSend(sess, r.PathValue("send_id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, s.sendView(x, s.localeOf(sess.accountID)))
}

func (s *Server) cancelSend(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	s.idempotent(w, r, sess.accountID, nil, func() (int, any, error) {
		x, err := s.wf().Cancel(sess.accountID, r.PathValue("send_id"))
		if err != nil {
			return 0, nil, err
		}
		return 200, s.sendView(x, s.localeOf(sess.accountID)), nil
	})
}

func sendOfThread(thread string) string { return strings.TrimPrefix(thread, "thr_") }

func messageView(m workflow.Message, thread string) map[string]any {
	v := map[string]any{"message_id": m.ID, "thread_id": thread, "role": m.Role, "text": m.Text, "created_at": m.At.Format(time.RFC3339), "sequence": m.Seq}
	if m.Role == "agent" {
		if m.QuestionID == "" {
			v["question_id"] = nil
		} else {
			v["question_id"] = m.QuestionID
		}
	}
	return v
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	thread := r.PathValue("thread_id")
	if _, err := s.ownSend(sess, sendOfThread(thread)); err != nil {
		fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, m := range s.wf().Messages(sendOfThread(thread)) {
		out = append(out, messageView(m, thread))
	}
	writeJSON(w, 200, map[string]any{"messages": out})
}

func (s *Server) postCustomerMessage(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.customer(w, r)
	if !ok {
		return
	}
	thread := r.PathValue("thread_id")
	send, err := s.ownSend(sess, sendOfThread(thread))
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Text       string `json:"text"`
		QuestionID string `json:"question_id"`
		ReplyTo    string `json:"reply_to_message_id"`
	}
	if _, derr := decode(r, &in); derr != nil || in.Text == "" || len(in.Text) > 500 {
		fail(w, errCode("invalid_input", "text must be 1 to 500 characters"))
		return
	}
	// The reply must answer a delivered agent question in this thread.
	delivered := false
	for _, m := range s.wf().Messages(send.ID) {
		delivered = delivered || m.ID == in.ReplyTo && m.Role == "agent" && m.QuestionID == in.QuestionID
	}
	if !delivered {
		fail(w, errCode("invalid_input", "reply_to_message_id is not a delivered question"))
		return
	}
	m := s.wf().AddCustomerMessage(send.ID, in.Text, in.ReplyTo)
	s.emit("thread.customer_message", send.ID, thread, map[string]any{"message_id": m.ID, "reply_to": in.ReplyTo, "question_id": in.QuestionID, "text": in.Text, "sequence": m.Seq})
	writeJSON(w, 202, messageView(m, thread))
}

// --- staff ---

func (s *Server) staff(w http.ResponseWriter, r *http.Request) (*session, bool) {
	sess, err := s.sessionFor(r, "fraud_officer")
	if err != nil {
		fail(w, err)
		return nil, false
	}
	return sess, true
}

func caseStatus(c cases.Case) string {
	if c.Status == "open" {
		if len(c.Approvals) == 1 {
			return "awaiting_second_approval"
		}
		return "open"
	}
	if c.Outcome == "hold_limit" {
		return "hold_limit_cancelled"
	}
	return c.Outcome
}

func (s *Server) caseSummary(c cases.Case) map[string]any {
	send, _ := s.wf().Transfer.Get(c.SendID)
	name := send.AccountID
	if p, ok := s.world.PersonaByAccount(send.AccountID); ok {
		name = p.Name
	}
	v := map[string]any{"case_id": c.ID, "send_id": c.SendID, "urgency": c.Urgency, "status": caseStatus(c), "customer": name, "asset": send.Asset,
		"amount_usd": send.AmountUSD, "sla_due_at": c.OpenedAt.Add(slaSeconds).Format(time.RFC3339), "opened_at": c.OpenedAt.Format(time.RFC3339)}
	if len(send.ReasonCodes) > 0 {
		v["top_reason"] = send.ReasonCodes[0]
	}
	return v
}

const slaSeconds = 15 * 60 * time.Second

func (s *Server) listCases(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.staff(w, r); !ok {
		return
	}
	out := []map[string]any{}
	for _, c := range s.wf().Cases.List("") {
		if st := r.URL.Query().Get("status"); st == "" || st == caseStatus(c) || st == "open" && c.Status == "open" {
			out = append(out, s.caseSummary(c))
		}
	}
	writeJSON(w, 200, map[string]any{"cases": out})
}

func (s *Server) getCase(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.staff(w, r); !ok {
		return
	}
	c, err := s.wf().Cases.Get(r.PathValue("case_id"))
	if err != nil {
		fail(w, err)
		return
	}
	send, _ := s.wf().Transfer.Get(c.SendID)
	chk := s.wf().Check(c.SendID)
	answers := []map[string]any{}
	for _, a := range chk.Answers {
		answers = append(answers, map[string]any{"question_id": a.QuestionID, "verbatim": a.Verbatim, "class": a.Class, "source": "agent"})
	}
	signals := []map[string]any{}
	for _, g := range chk.Signals {
		signals = append(signals, map[string]any{"code": g.Code, "quote": g.Quote})
	}
	events := []map[string]any{}
	for _, e := range c.Timeline {
		events = append(events, map[string]any{"at": e.At.Format(time.RFC3339), "kind": e.Kind, "actor": e.Actor})
	}
	approvals := []map[string]any{}
	for _, a := range c.Approvals {
		approvals = append(approvals, map[string]any{"staff_id": a.Staff, "at": a.At.Format(time.RFC3339)})
	}
	var eligible any
	if n := len(c.Callbacks); n > 0 && c.Callbacks[n-1].Good() && c.Callbacks[n-1].Revision == c.EvidenceRevision {
		eligible = c.Callbacks[n-1].ID
	}
	kytRisk := "low"
	if res, _, err := s.wf().Screen(c.SendID); err == nil {
		kytRisk = res.Risk
	}
	score := map[string]any{"value": nil, "band": nil, "reason_codes": nonNil(send.ReasonCodes), "rule_set_version": nil, "kyt_risk": kytRisk, "status": "unavailable"}
	if send.HasScore {
		score["value"], score["band"], score["rule_set_version"], score["status"] = send.Score, send.Band, send.RuleVersion, "scored"
	}
	_, median := s.wf().History(send.AccountID, 90)
	writeJSON(w, 200, map[string]any{"summary": s.caseSummary(c), "send": s.sendView(send, s.localeOf(send.AccountID)), "score": score,
		"answers": answers, "signals": signals, "agent_summary": c.Summary, "history_median_usd": median, "events": events,
		"approvals": approvals, "evidence_revision": c.EvidenceRevision, "eligible_callback_id": eligible})
}

func (s *Server) logCallback(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.staff(w, r)
	if !ok {
		return
	}
	var in struct {
		UsedPhoneOnFile *bool  `json:"used_phone_on_file"`
		Reached         *bool  `json:"reached"`
		Outcome         string `json:"outcome"`
		Notes           string `json:"notes"`
	}
	if _, err := decode(r, &in); err != nil || in.UsedPhoneOnFile == nil || in.Reached == nil {
		fail(w, errCode("invalid_input", "used_phone_on_file, reached and outcome are required"))
		return
	}
	switch in.Outcome {
	case "genuine_confirmed", "scam_confirmed", "customer_unsure", "no_answer", "left_voicemail":
	default:
		fail(w, errCode("invalid_input", "unknown outcome"))
		return
	}
	if _, err := s.wf().LogCallback(r.PathValue("case_id"), sess.staffID, cases.Callback{UsedPhoneOnFile: *in.UsedPhoneOnFile, Reached: *in.Reached, Outcome: in.Outcome, Notes: in.Notes}); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) approveCase(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.staff(w, r)
	if !ok {
		return
	}
	var in struct {
		Note             string `json:"note"`
		EvidenceRevision *int64 `json:"evidence_revision"`
		CallbackID       string `json:"callback_id"`
	}
	raw, derr := decode(r, &in)
	if derr != nil || in.EvidenceRevision == nil || in.CallbackID == "" {
		fail(w, errCode("invalid_input", "evidence_revision and callback_id are required"))
		return
	}
	s.idempotent(w, r, sess.staffID, raw, func() (int, any, error) {
		out, err := s.wf().Approve(r.PathValue("case_id"), sess.staffID, *in.EvidenceRevision, in.CallbackID, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return 0, nil, err
		}
		status := "awaiting_second_approval"
		if out.Released {
			status = "released"
		}
		return 200, map[string]string{"status": status}, nil
	})
}

func (s *Server) rejectCase(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.staff(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason        string `json:"reason"`
		ConfirmedScam *bool  `json:"confirmed_scam"`
		Note          string `json:"note"`
	}
	raw, derr := decode(r, &in)
	if derr != nil || in.ConfirmedScam == nil {
		fail(w, errCode("invalid_input", "reason and confirmed_scam are required"))
		return
	}
	s.idempotent(w, r, sess.staffID, raw, func() (int, any, error) {
		if err := s.wf().Reject(r.PathValue("case_id"), sess.staffID, *in.ConfirmedScam); err != nil {
			return 0, nil, err
		}
		return 204, nil, nil
	})
}

func (s *Server) readOutbox(w http.ResponseWriter, r *http.Request) {
	after := 0
	if q := r.URL.Query().Get("after"); q != "" {
		for _, ch := range q {
			if ch < '0' || ch > '9' {
				fail(w, errCode("invalid_input", "after must be a number"))
				return
			}
			after = after*10 + int(ch-'0')
		}
	}
	s.imu.Lock()
	out := []OutboxEvent{}
	for _, e := range s.outbox {
		if e.Seq > after {
			out = append(out, e)
		}
	}
	s.imu.Unlock()
	writeJSON(w, 200, map[string]any{"events": out})
}

func (s *Server) readAccessLog(w http.ResponseWriter, r *http.Request) {
	s.imu.Lock()
	out := append([]AccessEntry{}, s.access...)
	s.imu.Unlock()
	writeJSON(w, 200, map[string]any{"entries": out})
}

// readEvidence shows what the workflow recorded for a send, so the eval runner can grade it without a case existing.
func (s *Server) readEvidence(w http.ResponseWriter, r *http.Request) {
	chk := s.wf().Check(r.PathValue("send_id"))
	answers, sigs := []map[string]string{}, []map[string]string{}
	for _, a := range chk.Answers {
		answers = append(answers, map[string]string{"question_id": a.QuestionID, "message_id": a.MessageID, "verbatim": a.Verbatim, "class": a.Class})
	}
	for _, g := range chk.Signals {
		sigs = append(sigs, map[string]string{"code": g.Code, "quote": g.Quote, "source": g.Source})
	}
	writeJSON(w, 200, map[string]any{"revision": chk.Revision, "status": chk.Status, "finalized": chk.Finalized, "answers": answers, "signals": sigs})
}

// readScenario tells the local agent worker which eval case the lab is playing ("" when none).
func (s *Server) readScenario(w http.ResponseWriter, r *http.Request) {
	s.imu.Lock()
	id, epoch := s.scenario, s.epoch
	s.imu.Unlock()
	writeJSON(w, 200, map[string]any{"case_id": id, "epoch": epoch})
}
