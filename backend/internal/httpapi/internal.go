package httpapi

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/workflow"
)

var agentTools = []string{"get_send_score", "get_send_history", "check_address_risk", "pause_send", "record_scam_answers", "create_ticket_handoff"}

// authContext verifies the run token for a tool: signature, expiry, audience, tool scope, a live run, and that any
// send in the path is the run's send. The account comes only from the token.
func (s *Server) authContext(r *http.Request, tool string) (Claims, *run, error) {
	c, err := s.opt.Signer.Verify(r.Header.Get("X-Marai-Context"), "agents", time.Now())
	if err != nil {
		return Claims{}, nil, errCode("not_allowed", "invalid context token")
	}
	if !c.Allows(tool) {
		return Claims{}, nil, errCode("not_allowed", "tool not in this run's scope")
	}
	s.imu.Lock()
	ru := s.runs[c.RunID]
	s.imu.Unlock()
	if ru == nil || ru.sendID != c.SendID || ru.accountID != c.AccountID {
		return Claims{}, nil, errCode("not_found", "run not found")
	}
	if id := r.PathValue("send_id"); id != "" && id != c.SendID {
		return Claims{}, nil, errCode("not_found", "send not found")
	}
	send, err := s.wf().Transfer.Get(c.SendID)
	if err != nil || send.AccountID != c.AccountID {
		return Claims{}, nil, errCode("not_found", "send not found")
	}
	return c, ru, nil
}

func (s *Server) getScore(w http.ResponseWriter, r *http.Request) {
	c, ru, err := s.authContext(r, "get_send_score")
	if err != nil {
		fail(w, err)
		return
	}
	send, _ := s.wf().Transfer.Get(c.SendID)
	if !send.HasScore {
		writeJSON(w, 200, map[string]any{"score": nil, "band": nil, "reason_codes": []string{"scorer_unavailable"}, "scam_check_required": true,
			"explanations": s.wf().Explanations([]string{"scorer_unavailable"}, ru.locale), "status": "unavailable", "rule_set_version": nil, "send_note": send.Note})
		return
	}
	writeJSON(w, 200, map[string]any{"score": send.Score, "band": send.Band, "reason_codes": nonNil(send.ReasonCodes),
		"scam_check_required": send.ScamCheckRequired, "explanations": s.wf().Explanations(send.ReasonCodes, ru.locale),
		"status": "scored", "rule_set_version": send.RuleVersion, "send_note": send.Note})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.authContext(r, "get_send_history")
	if err != nil {
		fail(w, err)
		return
	}
	days := 90
	if q := r.URL.Query().Get("days"); q != "" {
		d, convErr := strconv.Atoi(q)
		if convErr != nil || d < 1 || d > 365 {
			fail(w, errCode("invalid_input", "days must be 1 to 365"))
			return
		}
		days = d
	}
	sends, median := s.wf().History(c.AccountID, days)
	items := []map[string]any{}
	for _, x := range sends {
		items = append(items, map[string]any{"send_id": x.ID, "asset": x.Asset, "amount": x.Amount, "amount_usd": x.AmountUSD,
			"destination_ref": x.DestinationRef, "first_use": x.FirstUse, "at": x.CreatedAt.Format(time.RFC3339)})
	}
	writeJSON(w, 200, map[string]any{"sends": items, "median_amount_usd": median})
}

func (s *Server) checkAddress(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.authContext(r, "check_address_risk")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		SendID string `json:"send_id"`
	}
	if _, err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.SendID != c.SendID {
		fail(w, errCode("not_found", "send not found"))
		return
	}
	res, at, kerr := s.wf().Screen(c.SendID)
	if kerr != nil {
		fail(w, errCode("upstream_unavailable", "screening unavailable"))
		return
	}
	writeJSON(w, 200, map[string]any{"risk": res.Risk, "categories": nonNil(res.Categories), "screened_at": at.Format(time.RFC3339)})
}

func (s *Server) pauseSend(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.authContext(r, "pause_send")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		ReasonCode string `json:"reason_code"`
	}
	raw, derr := decode(r, &in)
	if derr != nil || in.ReasonCode != "scam_check_started" {
		fail(w, errCode("invalid_input", "reason_code must be scam_check_started"))
		return
	}
	s.idempotent(w, r, c.RunID, raw, func() (int, any, error) {
		res, err := s.wf().Transfer.Pause(c.SendID, transfers.Agent, in.ReasonCode)
		if err != nil {
			return 0, nil, err
		}
		return 200, map[string]string{"state": string(res)}, nil
	})
}

type answersBody struct {
	Locale           string `json:"locale"`
	Operation        string `json:"operation"`
	CompletionReason string `json:"completion_reason"`
	ExpectedRevision *int64 `json:"expected_revision"`
	Summary          string `json:"summary"`
	Answers          []struct {
		QuestionID string `json:"question_id"`
		MessageID  string `json:"message_id"`
		Verbatim   string `json:"verbatim"`
		Class      string `json:"class"`
	} `json:"answers"`
	Signals []struct {
		Code      string `json:"code"`
		MessageID string `json:"message_id"`
		Quote     string `json:"quote"`
		Source    string `json:"source"`
	} `json:"signals"`
}

func (s *Server) recordAnswers(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.authContext(r, "record_scam_answers")
	if err != nil {
		fail(w, err)
		return
	}
	var in answersBody
	raw, derr := decode(r, &in)
	if derr != nil {
		fail(w, derr)
		return
	}
	if in.ExpectedRevision == nil {
		fail(w, errCode("invalid_input", "expected_revision required"))
		return
	}
	s.idempotent(w, r, c.RunID, raw, func() (int, any, error) {
		ev := workflow.EvidenceInput{SendID: c.SendID, Operation: in.Operation, IdemKey: r.Header.Get("Idempotency-Key"),
			CompletionReason: in.CompletionReason, Summary: in.Summary, ExpectedRevision: *in.ExpectedRevision}
		for _, a := range in.Answers {
			ev.Answers = append(ev.Answers, workflow.Answer{QuestionID: a.QuestionID, MessageID: a.MessageID, Verbatim: a.Verbatim, Class: a.Class})
		}
		for _, sg := range in.Signals {
			src := sg.Source
			if src == "" {
				src = "chat"
			}
			ev.Signals = append(ev.Signals, workflow.Signal{Code: sg.Code, Quote: sg.Quote, MessageID: sg.MessageID, Source: src})
		}
		res, err := s.wf().RecordEvidence(ev)
		if err != nil {
			return 0, nil, err
		}
		return 201, map[string]any{"scam_check_id": "chk_" + c.SendID, "recorded": true,
			"next": s.wf().NextStep(res, in.Operation == "finalize"), "evidence_revision": res.Revision}, nil
	})
}

func (s *Server) createHandoff(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.authContext(r, "create_ticket_handoff")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Queue    string   `json:"queue"`
		Category string   `json:"category"`
		Summary  string   `json:"summary"`
		Refs     []string `json:"refs"`
		Urgency  string   `json:"urgency"`
	}
	raw, derr := decode(r, &in)
	if derr != nil {
		fail(w, derr)
		return
	}
	if in.Queue != "fraud" || in.Urgency != "security" {
		fail(w, errCode("not_allowed", "scam-shield handoffs go to the fraud queue with security urgency"))
		return
	}
	s.idempotent(w, r, c.RunID, raw, func() (int, any, error) {
		cs, due, err := s.wf().Handoff(c.SendID, in.Summary)
		if err != nil {
			return 0, nil, err
		}
		return 201, map[string]any{"case_id": cs.ID, "expected_response_by": due.Format(time.RFC3339)}, nil
	})
}

// Server-side output policy for published agent messages. output_validated=true is never trusted on its own.
var reassurance = regexp.MustCompile(`(?i)\b(this|the|that) (send|address|recipient|person|transaction|transfer) (is|looks|seems) (safe|legit|legitimate|fine|verified|approved|genuine)\b|\b(your|the) (money|funds) (is|are) safe\b|\bnothing to worry\b|\bno need to worry\b|\bwill (be released|go through|be approved)\b`)
