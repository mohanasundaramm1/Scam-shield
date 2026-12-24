package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (r *rig) heldSend(cust *user) string {
	return cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
}

func (r *rig) toForm(send string) {
	res := r.plain("POST", "/internal/v1/agentbridge/failures", `{"run_id":"`+r.runFor(send)+`","reason":"model_unavailable"}`,
		map[string]string{"Authorization": "Bearer " + svcToken, "Idempotency-Key": "fail-key-" + send + "-0123456"})
	if res.status != 204 {
		r.t.Fatalf("failure report: %d %s", res.status, res.body)
	}
}

func (r *rig) runFor(send string) string { id, _, _ := r.startRun(send, "form-"+send); return id }

func TestFallbackFormAllNoReleasesByRulesAndAnyYesGoesToReview(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := r.heldSend(cust)
	r.toForm(send)
	if st := cust.do("GET", "/v1/sends/"+send, "", nil).json()["state"]; st != "fallback_form" {
		t.Fatalf("state %v", st)
	}
	stale := cust.do("POST", "/v1/sends/"+send+"/scam-check/form", `{"q1_met_online":false,"q2_q4_pressure_returns_impersonation":false,"q5_q6_remote_access_or_coached":false,"expected_revision":7}`, r.key())
	if stale.status != 409 {
		t.Errorf("stale revision: %d %s", stale.status, stale.body)
	}
	bad := cust.do("POST", "/v1/sends/"+send+"/scam-check/form", `{"q1_met_online":false}`, r.key())
	if bad.status != 400 {
		t.Errorf("missing answers: %d", bad.status)
	}
	body := `{"q1_met_online":true,"q2_q4_pressure_returns_impersonation":false,"q5_q6_remote_access_or_coached":false,"expected_revision":0}`
	key := r.key()
	res := cust.do("POST", "/v1/sends/"+send+"/scam-check/form", body, key)
	if res.status != 200 || res.json()["state"] != "awaiting_callback" {
		t.Fatalf("any yes is a warning: %d %s", res.status, res.body)
	}
	if again := cust.do("POST", "/v1/sends/"+send+"/scam-check/form", body, key); again.body != res.body {
		t.Errorf("a replay must return the first response")
	}
	other := cust.do("POST", "/v1/sends/"+send+"/scam-check/form", strings.Replace(body, "true", "false", 1), r.key())
	if other.status != 403 {
		t.Errorf("the form completes once: %d", other.status)
	}
	// the three answers are stored as customer messages F1 to F3
	msgs := cust.do("GET", "/v1/threads/thr_"+send+"/messages", "", nil).json()["messages"].([]any)
	if len(msgs) != 3 || msgs[0].(map[string]any)["text"] != "Yes" {
		t.Errorf("form messages: %v", msgs)
	}

	// all no, on a fresh scenario: the rules decide
	cust2 := r.scenario("scam_romance_1", "p_retiree")
	send2 := r.heldSend(cust2)
	r.toForm(send2)
	ok := cust2.do("POST", "/v1/sends/"+send2+"/scam-check/form", strings.ReplaceAll(body, "true", "false"), r.key())
	if ok.status != 200 {
		t.Fatalf("all no: %d %s", ok.status, ok.body)
	}
	if st := ok.json()["state"]; st != "awaiting_callback" && st != "cooling_off" {
		t.Errorf("all-no goes through the release policy, got %v", st)
	}
}

func TestPersonasAddressesAndRoleChecks(t *testing.T) {
	r := newRig(t)
	if res := r.plain("GET", "/v1/lab/personas", "", nil); res.status != 200 || len(res.json()["personas"].([]any)) != 8 {
		t.Errorf("personas: %d %s", res.status, res.body)
	}
	cust := r.scenario("scam_romance_1", "p_retiree")
	if res := cust.do("GET", "/v1/lab/addresses", "", nil); res.status != 200 || len(res.json()["addresses"].([]any)) == 0 {
		t.Errorf("addresses: %d", res.status)
	}
	for _, c := range [][2]string{{"POST", "/v1/lab/reset"}, {"GET", "/v1/lab/rules"}, {"POST", "/v1/lab/rules/validate"}, {"GET", "/v1/lab/sends/x/inspect"}, {"POST", "/v1/lab/accounts/acct_retiree/events"}} {
		if res := cust.do(c[0], c[1], "{}", r.key()); res.status != 403 {
			t.Errorf("%s %s as a customer: %d", c[0], c[1], res.status)
		}
	}
	if res := r.plain("GET", "/v1/activity", "", nil); res.status != 403 {
		t.Errorf("activity without a session: %d", res.status)
	}
}

func TestRuleSetsValidateActivateAndOldSendsKeepTheirVersion(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	admin := r.login(`{"role":"lab_admin","staff_id":"stf_admin"}`)
	list := admin.do("GET", "/v1/lab/rules", "", nil).json()["rule_sets"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["active"] != true {
		t.Fatalf("initial list %v", list)
	}
	body, _ := os.ReadFile(filepath.Join(packRoot(t), "config/risk/send_rules.yaml"))
	v2, _ := json.Marshal(map[string]any{"yaml": strings.Replace(string(body), "version: 2", "version: 3", 1), "activation_note": "lab test"})
	same, _ := json.Marshal(map[string]any{"yaml": string(body)})
	if res := admin.do("POST", "/v1/lab/rules/validate", string(same), nil); res.json()["valid"] != false {
		t.Errorf("same version must be invalid: %s", res.body)
	}
	if res := admin.do("POST", "/v1/lab/rules/validate", `{"yaml":"not: [valid"}`, nil); res.status != 200 || res.json()["valid"] != false {
		t.Errorf("garbage: %d %s", res.status, res.body)
	}
	val := admin.do("POST", "/v1/lab/rules/validate", string(v2), nil).json()
	if val["valid"] != true || val["vector_band_changes"] != float64(0) {
		t.Errorf("a re-versioned copy changes no bands: %v", val)
	}
	send := r.heldSend(cust)
	if res := admin.do("POST", "/v1/lab/rules", `{"yaml":"x"}`, nil); res.status != 400 {
		t.Errorf("activation needs a note and valid yaml: %d", res.status)
	}
	if res := admin.do("POST", "/v1/lab/rules", string(v2), nil); res.status != 201 || res.json()["version"] != float64(3) {
		t.Fatalf("activate: %d %s", res.status, res.body)
	}
	if res := admin.do("POST", "/v1/lab/rules", string(v2), nil); res.status != 400 {
		t.Errorf("the same version cannot be activated twice: %d", res.status)
	}
	rs := admin.do("GET", "/v1/lab/rules", "", nil).json()["rule_sets"].([]any)
	if rs[0].(map[string]any)["version"] != float64(3) || rs[0].(map[string]any)["active"] != true || rs[1].(map[string]any)["active"] != false {
		t.Errorf("history %v", rs)
	}
	_, _, tok := r.startRun(send, "t-rules")
	if sc := r.plain("GET", "/internal/v1/sends/"+send+"/score", "", tool(tok, nil)).json(); sc["rule_set_version"] != float64(2) {
		t.Errorf("a send keeps the version it was scored with: %v", sc["rule_set_version"])
	}
	send2 := cust.do("POST", "/v1/sends", strings.Replace(romanceSend, "ngwu", "ngwz", 1), r.key()).json()["send_id"].(string)
	_, _, tok2 := r.startRun(send2, "t-rules-2")
	if sc := r.plain("GET", "/internal/v1/sends/"+send2+"/score", "", tool(tok2, nil)).json(); sc["rule_set_version"] != float64(3) {
		t.Errorf("a new send uses the active version: %v", sc["rule_set_version"])
	}
}

func TestAccountEventsInspectLabelAndReset(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	admin := r.login(`{"role":"lab_admin","staff_id":"stf_admin"}`)
	now := time.Now().UTC().Format(time.RFC3339)
	if res := admin.do("POST", "/v1/lab/accounts/acct_retiree/events", `{"kind":"new_device","occurred_at":"`+now+`"}`, nil); res.status != 204 {
		t.Errorf("event: %d %s", res.status, res.body)
	}
	if res := admin.do("POST", "/v1/lab/accounts/acct_nobody/events", `{"kind":"new_device","occurred_at":"`+now+`"}`, nil); res.status != 404 {
		t.Errorf("unknown account: %d", res.status)
	}
	if res := admin.do("POST", "/v1/lab/accounts/acct_retiree/events", `{"kind":"mystery","occurred_at":"`+now+`"}`, nil); res.status != 400 {
		t.Errorf("unknown kind: %d", res.status)
	}
	send := r.heldSend(cust)
	_, _, tok := r.startRun(send, "t1")
	r.plain("GET", "/internal/v1/sends/"+send+"/score", "", tool(tok, nil))
	in := admin.do("GET", "/v1/lab/sends/"+send+"/inspect", "", nil).json()
	calls := in["tool_calls"].([]any)
	if len(calls) != 1 || calls[0].(map[string]any)["tool"] != "get_send_score" || len(in["factors"].([]any)) == 0 {
		t.Errorf("inspect: %v", in)
	}
	if res := admin.do("POST", "/v1/lab/sends/"+send+"/label", `{"label":"scam"}`, nil); res.status != 204 {
		t.Errorf("label: %d", res.status)
	}
	if res := admin.do("POST", "/v1/lab/sends/"+send+"/label", `{"label":"maybe"}`, nil); res.status != 400 {
		t.Errorf("bad label: %d", res.status)
	}
	if res := admin.do("POST", "/v1/lab/reset", "", nil); res.status != 204 {
		t.Fatalf("reset: %d", res.status)
	}
	if res := admin.do("GET", "/v1/lab/sends/"+send+"/inspect", "", nil); res.status != 404 {
		t.Errorf("reset drops sends: %d", res.status)
	}
}

func TestActivityIsOwnSendsNewestFirstInTheCustomersLanguage(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := r.heldSend(cust)
	cust.do("POST", "/v1/sends/"+send+"/cancel", "", r.key())
	items := cust.do("GET", "/v1/activity", "", nil).json()["items"].([]any)
	if len(items) < 2 || !strings.Contains(items[0].(map[string]any)["text"].(string), "cancelled") {
		t.Fatalf("items %v", items)
	}
	other := r.login(`{"role":"customer","persona_id":"p_newbie"}`)
	if got := other.do("GET", "/v1/activity", "", nil).json()["items"].([]any); len(got) != 0 {
		t.Errorf("another customer sees %v", got)
	}
}

// readEvents opens an SSE stream and returns the events received before the deadline.
func readEvents(u *user, path string, lastID string, wait time.Duration) []map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", u.r.ts.URL+path, nil)
	req.Header.Set("Origin", origin)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	res, err := u.c.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var out []map[string]string
	cur := map[string]string{}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if len(cur) > 0 {
				out = append(out, cur)
				cur = map[string]string{}
			}
		case strings.HasPrefix(line, "id: "):
			cur["id"] = line[4:]
		case strings.HasPrefix(line, "event: "):
			cur["event"] = line[7:]
		case strings.HasPrefix(line, "data: "):
			cur["data"] = line[6:]
		}
	}
	return out
}

func TestSendAndThreadStreamsResumeFromLastEventID(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := r.heldSend(cust)
	evs := readEvents(cust, "/v1/sends/"+send+"/events", "", 400*time.Millisecond)
	if len(evs) != 1 || evs[0]["event"] != "state" || !strings.Contains(evs[0]["data"], `"held_for_check"`) {
		t.Fatalf("first events %v", evs)
	}
	if again := readEvents(cust, "/v1/sends/"+send+"/events", evs[0]["id"], 400*time.Millisecond); len(again) != 0 {
		t.Errorf("resume at the last id must replay nothing: %v", again)
	}
	_, thread, _ := r.startRun(send, "t1")
	svc := map[string]string{"Authorization": "Bearer " + svcToken}
	r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"First?","run_id":"run_1","question_id":"Q1","output_validated":true}`, withKey(svc, "sse-key-0123456789abc1"))
	r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"Second?","run_id":"run_1","question_id":"Q2","output_validated":true}`, withKey(svc, "sse-key-0123456789abc2"))
	all := readEvents(cust, "/v1/threads/"+thread+"/events", "", 400*time.Millisecond)
	if len(all) != 2 || all[0]["event"] != "message" || !strings.Contains(all[0]["data"], "First?") || !strings.Contains(all[1]["data"], "Second?") {
		t.Fatalf("thread events %v", all)
	}
	after := readEvents(cust, "/v1/threads/"+thread+"/events", all[0]["id"], 400*time.Millisecond)
	if len(after) != 1 || !strings.Contains(after[0]["data"], "Second?") {
		t.Errorf("resume: %v", after)
	}
	other := r.login(`{"role":"customer","persona_id":"p_newbie"}`)
	if res := other.do("GET", "/v1/sends/"+send+"/events", "", nil); res.status != 404 {
		t.Errorf("another customer's stream: %d", res.status)
	}
}

func TestLabEventsStreamCarriesPlatformEvents(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	admin := r.login(`{"role":"lab_admin","staff_id":"stf_admin"}`)
	r.heldSend(cust)
	evs := readEvents(admin, "/v1/lab/events", "", 400*time.Millisecond)
	var kinds []string
	for _, e := range evs {
		for _, k := range []string{"risk.send_scored.v1", "transfers.send_state.v1"} {
			if e["event"] == "platform" && strings.Contains(e["data"], k) {
				kinds = append(kinds, k)
			}
		}
	}
	if len(kinds) < 2 || kinds[0] != "risk.send_scored.v1" || kinds[1] != "transfers.send_state.v1" {
		t.Errorf("lab events carry the score and the state changes: %v", evs)
	}
	second := r.heldSend(cust)
	_, _, tok := r.startRun(second, "t-lab-feed")
	if res := r.plain("GET", "/internal/v1/sends/"+second+"/score", "", tool(tok, nil)); res.status != 200 {
		t.Fatalf("score: %d", res.status)
	}
	admin.do("PUT", "/v1/lab/killswitch", `{"scope":"scam_shield","paused":true}`, nil)
	more := readEvents(admin, "/v1/lab/events", "", 400*time.Millisecond)
	var all string
	for _, e := range more {
		all += e["data"]
	}
	for _, want := range []string{"agent.action.v1", "get_send_score", "killswitch.changed.v1"} {
		if !strings.Contains(all, want) {
			t.Errorf("lab feed is missing %s", want)
		}
	}
	if res := cust.do("GET", "/v1/lab/events", "", nil); res.status != 403 {
		t.Errorf("a customer cannot watch the lab stream: %d", res.status)
	}
}
