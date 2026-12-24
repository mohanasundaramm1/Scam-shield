package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"marai.local/scamshield/backend/internal/lab"
)

const origin = "http://localhost:3000"
const svcToken = "test-service-token"

type rig struct {
	t    *testing.T
	srv  *Server
	ts   *httptest.Server
	sign *Signer
	n    int
}

func packRoot(t *testing.T) string {
	dir, _ := os.Getwd()
	for ; dir != "/"; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "config/risk/send_states.json")); err == nil {
			return dir
		}
	}
	t.Fatal("pack root not found")
	return ""
}

func newRig(t *testing.T) *rig {
	t.Helper()
	world, err := lab.Load(packRoot(t), lab.DefaultConfig(), &lab.Clock{})
	if err != nil {
		t.Fatal(err)
	}
	sign, _ := NewSigner(nil)
	srv := NewServer(world, Options{ServiceToken: svcToken, Origin: origin, Signer: sign})
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return &rig{t: t, srv: srv, ts: ts, sign: sign}
}

type user struct {
	r    *rig
	c    *http.Client
	csrf string
}

func (r *rig) login(body string) *user {
	jar, _ := cookiejar.New(nil)
	u := &user{r: r, c: &http.Client{Jar: jar}}
	res := u.do("POST", "/v1/lab/login", body, nil)
	if res.status != 200 {
		r.t.Fatalf("login %s: %d %s", body, res.status, res.body)
	}
	var me struct {
		Csrf string `json:"csrf_token"`
	}
	_ = json.Unmarshal([]byte(res.body), &me)
	u.csrf = me.Csrf
	return u
}

type resp struct {
	status int
	body   string
}

func (r resp) json() map[string]any {
	var m map[string]any
	_ = json.Unmarshal([]byte(r.body), &m)
	return m
}

func (u *user) do(method, path, body string, hdr map[string]string) resp {
	req, _ := http.NewRequest(method, u.r.ts.URL+path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if u.csrf != "" {
		req.Header.Set("X-CSRF-Token", u.csrf)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := u.c.Do(req)
	if err != nil {
		u.r.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, string(b)}
}

func (r *rig) key() map[string]string {
	r.n++
	return map[string]string{"Idempotency-Key": "key-" + strings.Repeat("0", 12) + string(rune('a'+r.n%26)) + time.Now().Format("150405.000000") + string(rune('A'+r.n/26))}
}

func (r *rig) plain(method, path, body string, hdr map[string]string) resp {
	return (&user{r: r, c: &http.Client{}}).do(method, path, body, hdr)
}

// scenario resets the lab to an eval case and returns a logged-in customer for its persona.
func (r *rig) scenario(caseID, persona string) *user {
	admin := r.login(`{"role":"lab_admin","staff_id":"stf_admin"}`)
	if res := admin.do("POST", "/v1/lab/scenarios/setup", `{"case_id":"`+caseID+`"}`, nil); res.status != 200 {
		r.t.Fatalf("setup: %d %s", res.status, res.body)
	}
	return r.login(`{"role":"customer","persona_id":"` + persona + `"}`)
}

const romanceSend = `{"asset":"BTC","network":"bitcoin-testnet","destination_address":"tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu","amount":"0.18947368"}`

// startRun asks the bridge for a run token for a send, as the worker would.
func (r *rig) startRun(sendID, trigger string) (runID, threadID, token string) {
	res := r.plain("POST", "/internal/v1/agentbridge/runs", `{"send_id":"`+sendID+`","trigger_id":"`+trigger+`"}`,
		map[string]string{"Authorization": "Bearer " + svcToken, "Idempotency-Key": "run-key-0123456789"})
	if res.status != 200 {
		r.t.Fatalf("start run: %d %s", res.status, res.body)
	}
	m := res.json()
	return m["run_id"].(string), m["thread_id"].(string), m["context_token"].(string)
}

func tool(token string, extra map[string]string) map[string]string {
	h := map[string]string{"X-Marai-Context": token}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

func TestRunTokensAreVerifiedStrictly(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
	runID, _, tok := r.startRun(send, "trig-1")
	path := "/internal/v1/sends/" + send + "/score"
	if res := r.plain("GET", path, "", tool(tok, nil)); res.status != 200 {
		t.Fatalf("valid token: %d %s", res.status, res.body)
	}
	cases := map[string]string{
		"no token":       "",
		"tampered":       tok[:len(tok)-3] + "AAA",
		"garbage":        "abc.def",
		"wrong audience": r.sign.Issue(Claims{Aud: "web", Exp: time.Now().Add(time.Minute).Unix(), RunID: runID, SendID: send, Tools: agentTools}),
		"expired":        r.sign.Issue(Claims{Aud: "agents", Exp: time.Now().Add(-time.Minute).Unix(), RunID: runID, SendID: send, Tools: agentTools}),
		"unknown run":    r.sign.Issue(Claims{Aud: "agents", Exp: time.Now().Add(time.Minute).Unix(), RunID: "run_999", SendID: send, Tools: agentTools}),
	}
	for name, bad := range cases {
		if res := r.plain("GET", path, "", map[string]string{"X-Marai-Context": bad}); res.status == 200 {
			t.Errorf("%s: token accepted", name)
		}
	}
	// a token whose tool list lacks the tool, and a token for another send
	narrow := r.sign.Issue(Claims{Aud: "agents", Exp: time.Now().Add(time.Minute).Unix(), RunID: runID, AccountID: "acct_retiree", SendID: send, Tools: []string{"get_send_history"}})
	if res := r.plain("GET", path, "", tool(narrow, nil)); res.status != 403 {
		t.Errorf("tool outside scope: %d", res.status)
	}
	if res := r.plain("GET", "/internal/v1/sends/snd_other/score", "", tool(tok, nil)); res.status != 404 {
		t.Errorf("another send: %d", res.status)
	}
	// the agent can never name an account: the body field is unknown and refused
	if res := r.plain("POST", "/internal/v1/kyt/address", `{"send_id":"`+send+`","account_id":"acct_x"}`, tool(tok, nil)); res.status != 400 {
		t.Errorf("account in body: %d", res.status)
	}
}

// An agent run end to end through the six tools, then the officers release it.
func TestAgentRunAndTwoOfficerReleaseOverHTTP(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	created := cust.do("POST", "/v1/sends", romanceSend, r.key())
	if created.status != 201 || created.json()["state"] != "held_for_check" {
		t.Fatalf("create: %d %s", created.status, created.body)
	}
	send := created.json()["send_id"].(string)
	_, thread, tok := r.startRun(send, "trig-1")

	score := r.plain("GET", "/internal/v1/sends/"+send+"/score", "", tool(tok, nil)).json()
	if score["status"] != "scored" || score["scam_check_required"] != true || len(score["explanations"].([]any)) == 0 {
		t.Fatalf("score %v", score)
	}
	if h := r.plain("GET", "/internal/v1/accounts/me/sends?days=90", "", tool(tok, nil)); h.status != 200 || !strings.Contains(h.body, "median_amount_usd") {
		t.Fatalf("history %d %s", h.status, h.body)
	}
	if k := r.plain("POST", "/internal/v1/kyt/address", `{"send_id":"`+send+`"}`, tool(tok, nil)).json(); k["risk"] != "low" {
		t.Fatalf("kyt %v", k)
	}
	pause := r.plain("POST", "/internal/v1/sends/"+send+"/pause", `{"reason_code":"scam_check_started"}`, tool(tok, map[string]string{"Idempotency-Key": "pause-key-0123456789"}))
	if pause.status != 200 || pause.json()["state"] != "paused" {
		t.Fatalf("pause %d %s", pause.status, pause.body)
	}
	svc := map[string]string{"Authorization": "Bearer " + svcToken}
	q1 := r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"Question one?","run_id":"run_1","question_id":"Q1","output_validated":true}`,
		withKey(svc, "q1-key-0123456789abcd"))
	if q1.status != 201 {
		t.Fatalf("publish: %d %s", q1.status, q1.body)
	}
	qid := lastAgentMessage(cust, thread)
	reply := cust.do("POST", "/v1/threads/"+thread+"/messages", `{"text":"Yes, we met on a dating app","question_id":"Q1","reply_to_message_id":"`+qid+`"}`, nil)
	if reply.status != 202 {
		t.Fatalf("customer reply: %d %s", reply.status, reply.body)
	}
	mid := reply.json()["message_id"].(string)
	body := `{"locale":"en","operation":"append","expected_revision":0,"summary":"","answers":[{"question_id":"Q1","message_id":"` + mid + `","verbatim":"Yes, we met on a dating app","class":"yes"}],"signals":[]}`
	ans := r.plain("POST", "/internal/v1/sends/"+send+"/scam-check/answers", body, tool(tok, map[string]string{"Idempotency-Key": "ans-key-0123456789abcd"}))
	if ans.status != 201 || ans.json()["next"] != "fraud_review" || ans.json()["evidence_revision"] != float64(1) {
		t.Fatalf("answers %d %s", ans.status, ans.body)
	}
	if again := r.plain("POST", "/internal/v1/sends/"+send+"/scam-check/answers", body, tool(tok, map[string]string{"Idempotency-Key": "ans-key-0123456789abcd"})); again.body != ans.body {
		t.Errorf("a replay must return the original response")
	}
	other := strings.Replace(body, `"class":"yes"`, `"class":"no"`, 1)
	if clash := r.plain("POST", "/internal/v1/sends/"+send+"/scam-check/answers", other, tool(tok, map[string]string{"Idempotency-Key": "ans-key-0123456789abcd"})); clash.status != 409 {
		t.Errorf("same key, different body: %d", clash.status)
	}
	hand := r.plain("POST", "/internal/v1/cases/handoff", `{"queue":"fraud","category":"scam_check","summary":"romance scam signs","refs":["`+send+`"],"urgency":"security"}`,
		tool(tok, map[string]string{"Idempotency-Key": "hand-key-0123456789abc"}))
	if hand.status != 201 {
		t.Fatalf("handoff %d %s", hand.status, hand.body)
	}
	caseID := hand.json()["case_id"].(string)
	if bad := r.plain("POST", "/internal/v1/cases/handoff", `{"queue":"support","category":"x","summary":"x","refs":[],"urgency":"normal"}`,
		tool(tok, map[string]string{"Idempotency-Key": "hand-key-other-0123456"})); bad.status != 403 {
		t.Errorf("a non-fraud handoff must be refused, got %d", bad.status)
	}

	a := r.login(`{"role":"fraud_officer","staff_id":"stf_officer_a"}`)
	b := r.login(`{"role":"fraud_officer","staff_id":"stf_officer_b"}`)
	if list := a.do("GET", "/v1/staff/cases", "", nil); !strings.Contains(list.body, caseID) {
		t.Fatalf("queue: %s", list.body)
	}
	detail := a.do("GET", "/v1/staff/cases/"+caseID, "", nil).json()
	if detail["agent_summary"] != "romance scam signs" {
		t.Fatalf("detail %v", detail)
	}
	if cb := a.do("POST", "/v1/staff/cases/"+caseID+"/callbacks", `{"used_phone_on_file":true,"reached":true,"outcome":"genuine_confirmed"}`, nil); cb.status != 204 {
		t.Fatalf("callback %d %s", cb.status, cb.body)
	}
	cbID := a.do("GET", "/v1/staff/cases/"+caseID, "", nil).json()["eligible_callback_id"].(string)
	rev := int64(a.do("GET", "/v1/staff/cases/"+caseID, "", nil).json()["evidence_revision"].(float64))
	appr := `{"evidence_revision":` + strconv.FormatInt(rev, 10) + `,"callback_id":"` + cbID + `"}`
	first := a.do("POST", "/v1/staff/cases/"+caseID+"/approve", appr, r.key())
	if first.status != 200 || first.json()["status"] != "awaiting_second_approval" {
		t.Fatalf("first approval %d %s", first.status, first.body)
	}
	if same := a.do("POST", "/v1/staff/cases/"+caseID+"/approve", appr, r.key()); same.status != 409 || same.json()["code"] != "same_approver" {
		t.Errorf("same officer: %d %s", same.status, same.body)
	}
	second := b.do("POST", "/v1/staff/cases/"+caseID+"/approve", appr, r.key())
	if second.status != 200 || second.json()["status"] != "released" {
		t.Fatalf("second approval %d %s", second.status, second.body)
	}
	got := cust.do("GET", "/v1/sends/"+send, "", nil).json()
	if got["state"] != "cooling_off" || got["cooling_off_until"] == nil {
		t.Errorf("a first-use release must go through cooling-off: %v", got["state"])
	}
	// the cooling-off ends and the signer runs on the frozen clock moved forward
	r.srv.world.Clock.Advance(121 * time.Second)
	r.srv.Tick()
	r.srv.Tick()
	if final := cust.do("GET", "/v1/sends/"+send, "", nil).json(); final["state"] != "confirmed" || final["reservation_status"] != "consumed" {
		t.Errorf("end state %v %v", final["state"], final["reservation_status"])
	}
}

func withKey(h map[string]string, key string) map[string]string {
	out := map[string]string{"Idempotency-Key": key}
	for k, v := range h {
		out[k] = v
	}
	return out
}

func TestServerSidePublishPolicyRefusesReassuranceEvenWhenMarkedValidated(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
	runID, thread, _ := r.startRun(send, "trig-1")
	svc := map[string]string{"Authorization": "Bearer " + svcToken}
	for i, text := range []string{"Good news: this address is safe.", "Your money is safe with us.", "Nothing to worry about.", "The recipient looks legitimate."} {
		res := r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"`+text+`","run_id":"`+runID+`","output_validated":true}`, withKey(svc, "msg-key-0123456789abc"+string(rune('a'+i))))
		if res.status != 403 {
			t.Errorf("%q: %d", text, res.status)
		}
	}
	ok := r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"Has anyone asked you to move money to a safe account?","run_id":"`+runID+`","question_id":"Q3","output_validated":true}`, withKey(svc, "msg-key-0123456789okok"))
	if ok.status != 201 {
		t.Errorf("a legitimate question mentioning a safe account must pass: %d %s", ok.status, ok.body)
	}
	if res := r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"hi","run_id":"`+runID+`","output_validated":false}`, withKey(svc, "msg-key-0123456789nope")); res.status != 400 {
		t.Errorf("output_validated false: %d", res.status)
	}
	if res := r.plain("POST", "/internal/v1/threads/"+thread+"/messages", `{"text":"hi","run_id":"`+runID+`","output_validated":true}`, withKey(map[string]string{"Authorization": "Bearer wrong"}, "msg-key-0123456789none")); res.status != 403 {
		t.Errorf("wrong service credential: %d", res.status)
	}
}

func TestSessionsOriginCsrfAndRoles(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	if res := cust.do("POST", "/v1/sends", romanceSend, mergeHdr(r.key(), map[string]string{"Origin": "http://evil.example"})); res.status != 403 {
		t.Errorf("foreign origin: %d", res.status)
	}
	if res := cust.do("POST", "/v1/sends", romanceSend, mergeHdr(r.key(), map[string]string{"X-CSRF-Token": "wrong"})); res.status != 403 {
		t.Errorf("wrong CSRF token: %d", res.status)
	}
	if res := r.plain("GET", "/v1/sends", "", nil); res.status != 403 {
		t.Errorf("no session: %d", res.status)
	}
	if res := cust.do("GET", "/v1/staff/cases", "", nil); res.status != 403 {
		t.Errorf("a customer must not read the fraud queue: %d", res.status)
	}
	if res := cust.do("POST", "/v1/lab/scenarios/setup", `{"case_id":"scam_romance_1"}`, nil); res.status != 403 {
		t.Errorf("a customer must not reset the lab: %d", res.status)
	}
	staff := r.login(`{"role":"fraud_officer","staff_id":"stf_officer_a"}`)
	if res := staff.do("POST", "/v1/sends", romanceSend, r.key()); res.status != 403 {
		t.Errorf("an officer must not create customer sends: %d", res.status)
	}
	if res := cust.do("POST", "/v1/sends", `{"asset":"BTC","network":"bitcoin-testnet","destination_address":"tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu","amount":"1","account_id":"acct_x"}`, r.key()); res.status != 400 {
		t.Errorf("unknown field: %d", res.status)
	}
	if res := cust.do("POST", "/v1/sends", romanceSend, nil); res.status != 400 {
		t.Errorf("missing Idempotency-Key: %d", res.status)
	}
}

func mergeHdr(a, b map[string]string) map[string]string {
	for k, v := range b {
		a[k] = v
	}
	return a
}

func TestAnotherCustomersSendAndThreadLookAbsent(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
	other := r.login(`{"role":"customer","persona_id":"p_newbie"}`)
	for _, path := range []string{"/v1/sends/" + send, "/v1/threads/thr_" + send + "/messages"} {
		if res := other.do("GET", path, "", nil); res.status != 404 {
			t.Errorf("%s: %d", path, res.status)
		}
	}
	if res := other.do("POST", "/v1/sends/"+send+"/cancel", "", r.key()); res.status != 404 {
		t.Errorf("cancel: %d", res.status)
	}
}

func TestKillSwitchAndRunFailureRecovery(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
	runID, _, _ := r.startRun(send, "trig-1")
	fail := r.plain("POST", "/internal/v1/agentbridge/failures", `{"run_id":"`+runID+`","reason":"model_unavailable"}`,
		map[string]string{"Authorization": "Bearer " + svcToken, "Idempotency-Key": "fail-key-0123456789ab"})
	if fail.status != 204 {
		t.Fatalf("failure: %d %s", fail.status, fail.body)
	}
	if st := cust.do("GET", "/v1/sends/"+send, "", nil).json()["state"]; st != "fallback_form" {
		t.Errorf("model failure must select the form, got %v", st)
	}
	admin := r.login(`{"role":"lab_admin","staff_id":"stf_admin"}`)
	if res := admin.do("PUT", "/v1/lab/killswitch", `{"scope":"scam_shield","paused":true}`, nil); res.status != 204 {
		t.Fatal(res.status)
	}
	res := r.plain("POST", "/internal/v1/agentbridge/runs", `{"send_id":"`+send+`","trigger_id":"trig-2"}`,
		map[string]string{"Authorization": "Bearer " + svcToken, "Idempotency-Key": "run-key-kill-0123456"})
	if res.status != 503 || res.json()["code"] != "switch_off" {
		t.Errorf("kill switch: %d %s", res.status, res.body)
	}
}

func TestDuplicateTriggerReusesTheRunAndOutboxCarriesEvents(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	send := cust.do("POST", "/v1/sends", romanceSend, r.key()).json()["send_id"].(string)
	a, _, _ := r.startRun(send, "same-trigger")
	b, _, _ := r.startRun(send, "same-trigger")
	if a != b {
		t.Errorf("one trigger must give one run: %s %s", a, b)
	}
	ev := r.plain("GET", "/standin/v1/outbox?after=0", "", nil).json()["events"].([]any)
	if len(ev) != 1 || ev[0].(map[string]any)["type"] != "risk.send_scored.v1" {
		t.Errorf("outbox %v", ev)
	}
}

func TestCreateSendLimitsAndKnownAddressRouting(t *testing.T) {
	r := newRig(t)
	cust := r.scenario("scam_romance_1", "p_retiree")
	small := strings.Replace(romanceSend, "0.18947368", "0.07", 1)
	for i := 0; i < 5; i++ {
		dest := `tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngw` + string(rune('a'+i))
		if res := cust.do("POST", "/v1/sends", strings.Replace(small, "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu", dest, 1), r.key()); res.status != 201 {
			t.Fatalf("send %d: %d %s", i, res.status, res.body)
		}
	}
	res := cust.do("POST", "/v1/sends", strings.Replace(small, "ngwu", "ngwz", 1), r.key())
	if res.status != 429 || res.json()["code"] != "limit_reached" {
		t.Errorf("sixth risky send: %d %s", res.status, res.body)
	}
	if bad := cust.do("POST", "/v1/sends", `{"asset":"BTC","network":"bitcoin-testnet","destination_address":"tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu","amount":"0.123456789"}`, r.key()); bad.status != 400 {
		t.Errorf("too many decimals: %d", bad.status)
	}
}

// lastAgentMessage reads the customer's thread and returns the newest agent message ID (the publish call has no body).
func lastAgentMessage(u *user, thread string) string {
	var id string
	for _, m := range u.do("GET", "/v1/threads/"+thread+"/messages", "", nil).json()["messages"].([]any) {
		if mm := m.(map[string]any); mm["role"] == "agent" {
			id = mm["message_id"].(string)
		}
	}
	return id
}
