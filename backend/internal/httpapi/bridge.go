package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"marai.local/scamshield/backend/internal/modules/transfers"
	"marai.local/scamshield/backend/internal/workflow"
)

func (s *Server) serviceAuth(r *http.Request) error {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if s.opt.ServiceToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.opt.ServiceToken)) != 1 {
		return errCode("not_allowed", "service credential required")
	}
	return nil
}

func (s *Server) startOrResumeRun(w http.ResponseWriter, r *http.Request) {
	if err := s.serviceAuth(r); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		SendID    string `json:"send_id"`
		TriggerID string `json:"trigger_id"`
	}
	if _, err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if r.Header.Get("Idempotency-Key") == "" || in.SendID == "" || in.TriggerID == "" {
		fail(w, errCode("invalid_input", "send_id, trigger_id and Idempotency-Key are required"))
		return
	}
	s.imu.Lock()
	kill := s.kill
	s.imu.Unlock()
	if kill {
		fail(w, errCode("switch_off", "the scam shield is paused"))
		return
	}
	send, err := s.wf().Transfer.Get(in.SendID)
	if err != nil {
		fail(w, errCode("not_found", "send not found"))
		return
	}
	// The stand-in trusts any trigger the worker names for an existing send; the real bridge verifies the event exists.
	s.imu.Lock()
	id, ok := s.triggers[in.TriggerID]
	var ru *run
	if ok {
		ru = s.runs[id]
	}
	if ru == nil {
		locale := "en"
		if p, found := s.world.PersonaByAccount(send.AccountID); found {
			locale = p.Locale
		}
		s.n++
		ru = &run{id: "run_" + strconv.Itoa(s.n), sendID: send.ID, threadID: threadID(send.ID), accountID: send.AccountID, locale: locale}
		s.runs[ru.id], s.triggers[in.TriggerID] = ru, ru.id
	}
	s.imu.Unlock()
	exp := time.Now().UTC().Add(s.opt.TokenTTL) // token lifetime is real time: the lab clock only moves scenario time
	tok := s.opt.Signer.Issue(Claims{Iss: "agentbridge", Aud: "agents", Exp: exp.Unix(), Jti: randHex(8), AccountID: send.AccountID,
		AgentID: "scam-shield", RunID: ru.id, SendID: send.ID, ThreadID: ru.threadID, Locale: ru.locale, Tools: agentTools})
	writeJSON(w, 200, map[string]string{"run_id": ru.id, "send_id": send.ID, "thread_id": ru.threadID, "context_token": tok, "expires_at": exp.Format(time.RFC3339)})
}

// reportRunFailure records a failed run and recovers the check: the form takes over, or review if a warning exists.
func (s *Server) reportRunFailure(w http.ResponseWriter, r *http.Request) {
	if err := s.serviceAuth(r); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		RunID  string `json:"run_id"`
		Reason string `json:"reason"`
	}
	raw, derr := decode(r, &in)
	if derr != nil {
		fail(w, derr)
		return
	}
	switch in.Reason {
	case "model_unavailable", "budget_limit", "kill_switch", "processing_timeout":
	default:
		fail(w, errCode("invalid_input", "unknown failure reason"))
		return
	}
	s.idempotent(w, r, "service", raw, func() (int, any, error) {
		s.imu.Lock()
		ru := s.runs[in.RunID]
		if ru != nil {
			ru.failed = true
		}
		s.imu.Unlock()
		if ru == nil {
			return 0, nil, errCode("not_found", "run not found")
		}
		send, _ := s.wf().Transfer.Get(ru.sendID)
		if send.State == transfers.HeldForCheck || send.State == transfers.PausedScamCheck {
			if _, err := s.wf().ShowFallbackForm(ru.sendID); err != nil {
				return 0, nil, err
			}
		}
		return 204, nil, nil
	})
}

func (s *Server) postAgentMessage(w http.ResponseWriter, r *http.Request) {
	if err := s.serviceAuth(r); err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Text            string   `json:"text"`
		QuickReplies    []string `json:"quick_replies"`
		RunID           string   `json:"run_id"`
		QuestionID      *string  `json:"question_id"`
		OutputValidated bool     `json:"output_validated"`
	}
	raw, derr := decode(r, &in)
	if derr != nil {
		fail(w, derr)
		return
	}
	if !in.OutputValidated || in.Text == "" || len(in.Text) > 2000 {
		fail(w, errCode("invalid_input", "output_validated must be true and text 1 to 2000 characters"))
		return
	}
	s.idempotent(w, r, "service", raw, func() (int, any, error) {
		s.imu.Lock()
		ru := s.runs[in.RunID]
		s.imu.Unlock()
		if ru == nil || ru.threadID != r.PathValue("thread_id") {
			return 0, nil, errCode("not_found", "run or thread not found")
		}
		if reassurance.MatchString(in.Text) {
			return 0, nil, errCode("not_allowed", "message refused by the server output policy")
		}
		send, err := s.wf().Transfer.Get(ru.sendID)
		if err != nil {
			return 0, nil, err
		}
		active := send.State == transfers.HeldForCheck || send.State == transfers.PausedScamCheck || send.State == transfers.AwaitingCallback
		// The fixed closing is published after Go acknowledges the final evidence, which may already have moved the
		// send on (for example into cooling-off). A finished check may still close; a finished send may not.
		closing := s.wf().Check(ru.sendID).Finalized && send.State != transfers.Cancelled && send.State != transfers.Confirmed && send.State != transfers.Failed
		if !active && !closing {
			return 0, nil, errCode("not_allowed", "this check is no longer owned by the agent")
		}
		q := ""
		if in.QuestionID != nil {
			q = *in.QuestionID
		}
		s.wf().AddAgentMessage(ru.sendID, in.Text, q)
		return 201, nil, nil
	})
}

func threadID(sendID string) string { return workflow.ThreadID(sendID) }
