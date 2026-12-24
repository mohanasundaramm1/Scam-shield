"""Generates the two scam shield OpenAPI files. Edit here, run `python tools/scamshield/gen_openapi.py`, commit both."""
import yaml, os, sys, json, copy
from pathlib import Path
ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
DEC = {"type": "string", "pattern": r"^-?[0-9]+(\.[0-9]+)?$", "description": "Decimal as a string; never a float"}
ID = {"type": "string", "pattern": "^[A-Za-z0-9_-]{1,64}$"}
TS = {"type": "string", "format": "date-time"}
def ref(n): return {"$ref": f"#/components/schemas/{n}"}
def obj(props, req=None, desc=None):
    o = {"type": "object", "additionalProperties": False, "properties": props}
    if req: o["required"] = req
    if desc: o["description"] = desc
    return o
def j(schema): return {"content": {"application/json": {"schema": schema}}}
def resp(code, schema=None, desc="OK"):
    r = {"description": desc}
    if schema: r.update(j(schema))
    return {str(code): r}
ERR = {"default": {"description": "Error", **j(ref("Error"))}}
def op(opid, summary, tags, body=None, ok=None, params=None, extra=None, code=200, idem=False, sse=False):
    o = {"operationId": opid, "summary": summary, "tags": tags}
    ps = list(params or [])
    if idem: ps.append(ref_param("IdempotencyKey"))
    if ps: o["parameters"] = ps
    if body: o["requestBody"] = {"required": True, **j(body)}
    if sse:
        o["responses"] = {"200": {"description": "Server-sent events", "content": {"text/event-stream": {"schema": {"type": "string"}}}}, **ERR}
    else:
        o["responses"] = {**resp(code, ok), **ERR}
    if extra: o.update(extra)
    return o
def ref_param(n): return {"$ref": f"#/components/parameters/{n}"}
def path_param(name, desc): return {"name": name, "in": "path", "required": True, "schema": ID, "description": desc}

STATES = json.loads(Path(ROOT, "config/risk/send_states.json").read_text())["states"]

common_schemas = {
  "Error": obj({"code": {"type": "string", "enum": ["invalid_input","not_found","not_allowed","conflict","limit_reached","switch_off","upstream_unavailable","not_releasable","verbatim_mismatch","same_approver","callback_required"]}, "message": {"type": "string"}, "request_id": {"type": "string"}}, ["code","message","request_id"]),
  "SendState": {"type": "string", "enum": STATES},
  "Band": {"type": "string", "enum": ["low","medium","high"]},
  "Asset": {"type": "string", "enum": ["BTC","ETH","USDC"]},
  "Network": {"type": "string", "enum": ["bitcoin-testnet","ethereum-sepolia"]},
}

app = {
 "openapi": "3.1.0",
 "info": {"title": "Marai-X Scam Shield Lab — app API", "version": "1.0.0", "description": "Browser to Go `api`. Session cookie auth. Lab endpoints exist only when LAB_MODE=true."},
 "servers": [{"url": "http://localhost:8080"}],
 "tags": [{"name": n} for n in ["lab","customer","chat","staff"]],
 "components": {
  "securitySchemes": {"session": {"type": "apiKey", "in": "cookie", "name": "mx_session"}},
  "parameters": {"IdempotencyKey": {"name": "Idempotency-Key", "in": "header", "required": True, "schema": {"type": "string", "minLength": 16, "maxLength": 64}}},
  "schemas": {**common_schemas,
   "LoginRequest": obj({"role": {"type": "string", "enum": ["customer","fraud_officer","lab_admin"]}, "persona_id": ID, "staff_id": ID}, ["role"]),
   "Me": obj({"role": {"type": "string"}, "display_name": {"type": "string"}, "account_id": ID, "persona_id": ID, "locale": {"type": "string", "enum": ["en","es"]}, "phone_last4": {"type": "string", "pattern": "^[0-9]{4}$"}, "balances": {"type": "array", "items": obj({"asset": ref("Asset"), "amount": DEC, "usd": DEC}, ["asset","amount","usd"])}}, ["role","display_name"]),
   "Persona": obj({"persona_id": ID, "name": {"type": "string"}, "story": {"type": "string"}, "locale": {"type": "string"}, "total_balance_usd": DEC}, ["persona_id","name","story","locale","total_balance_usd"]),
   "LabAddress": obj({"label": {"type": "string"}, "network": ref("Network"), "address": {"type": "string"}, "kyt_risk": {"type": "string"}}, ["label","network","address","kyt_risk"]),
   "CreateSendRequest": obj({"asset": ref("Asset"), "network": ref("Network"), "destination_address": {"type": "string", "minLength": 20, "maxLength": 100}, "amount": DEC, "note": {"type": "string", "maxLength": 140}, "lab_new_device": {"type": "boolean"}}, ["asset","network","destination_address","amount"]),
   "Send": obj({"send_id": ID, "state": ref("SendState"), "asset": ref("Asset"), "network": ref("Network"), "amount": DEC, "amount_usd": DEC, "destination_ref": {"type": "string"}, "destination_display": {"type": "string", "description": "First 6 and last 4 characters"}, "first_use": {"type": "boolean"}, "band": ref("Band"), "explanations": {"type": "array", "items": {"type": "string"}}, "thread_id": {**ID, "type": ["string","null"]}, "cooling_off_until": {**TS, "type": ["string","null"]}, "created_at": TS, "updated_at": TS}, ["send_id","state","asset","network","amount","amount_usd","destination_display","first_use","created_at","updated_at"]),
   "SendList": obj({"sends": {"type": "array", "items": ref("Send")}}, ["sends"]),
   "FallbackForm": obj({"q1_met_online": {"type": "boolean"}, "q2_q4_pressure_returns_impersonation": {"type": "boolean"}, "q5_q6_remote_access_or_coached": {"type": "boolean"}}, ["q1_met_online","q2_q4_pressure_returns_impersonation","q5_q6_remote_access_or_coached"]),
   "Message": obj({"message_id": ID, "thread_id": ID, "role": {"type": "string", "enum": ["agent","customer","system"]}, "text": {"type": "string", "maxLength": 2000}, "quick_replies": {"type": "array", "items": {"type": "string"}}, "created_at": TS}, ["message_id","thread_id","role","text","created_at"]),
   "MessageList": obj({"messages": {"type": "array", "items": ref("Message")}, "cursor": {"type": "string"}}, ["messages"]),
   "PostMessage": obj({"text": {"type": "string", "minLength": 1, "maxLength": 500}}, ["text"]),
   "ActivityItem": obj({"at": TS, "kind": {"type": "string"}, "text": {"type": "string"}, "send_id": ID, "actor": {"type": "string", "enum": ["customer","agent","rules","staff","system"]}}, ["at","kind","text","actor"]),
   "Activity": obj({"items": {"type": "array", "items": ref("ActivityItem")}}, ["items"]),
   "CaseSummary": obj({"case_id": ID, "send_id": ID, "urgency": {"type": "string", "enum": ["normal","money","security"]}, "status": {"type": "string", "enum": ["open","awaiting_second_approval","released","rejected","customer_cancelled"]}, "customer": {"type": "string"}, "asset": ref("Asset"), "amount_usd": DEC, "top_reason": {"type": "string"}, "sla_due_at": TS, "opened_at": TS}, ["case_id","send_id","urgency","status","customer","amount_usd","sla_due_at","opened_at"]),
   "CaseList": obj({"cases": {"type": "array", "items": ref("CaseSummary")}}, ["cases"]),
   "Answer": obj({"question_id": {"type": "string"}, "question_text": {"type": "string"}, "verbatim": {"type": "string"}, "class": {"type": "string", "enum": ["yes","no","unclear"]}, "source": {"type": "string", "enum": ["agent","form"]}}, ["question_id","verbatim","class","source"]),
   "Signal": obj({"code": {"type": "string"}, "quote": {"type": "string"}}, ["code","quote"]),
   "CaseEvent": obj({"at": TS, "kind": {"type": "string"}, "actor": {"type": "string"}, "detail": {"type": "string"}}, ["at","kind","actor"]),
   "CaseDetail": obj({"summary": ref("CaseSummary"), "send": ref("Send"), "score": obj({"value": {"type": "integer"}, "band": ref("Band"), "reason_codes": {"type": "array", "items": {"type": "string"}}, "rule_set_version": {"type": "integer"}, "kyt_risk": {"type": "string"}}, ["value","band","reason_codes","rule_set_version"]), "answers": {"type": "array", "items": ref("Answer")}, "signals": {"type": "array", "items": ref("Signal")}, "agent_summary": {"type": "string", "description": "Untrusted model output; render as text"}, "history_median_usd": DEC, "events": {"type": "array", "items": ref("CaseEvent")}, "approvals": {"type": "array", "items": obj({"staff_id": ID, "at": TS, "note": {"type": "string"}}, ["staff_id","at"])}}, ["summary","send","score","answers","signals","events","approvals"]),
   "Callback": obj({"used_phone_on_file": {"type": "boolean"}, "reached": {"type": "boolean"}, "outcome": {"type": "string", "enum": ["genuine_confirmed","scam_confirmed","customer_unsure","no_answer","left_voicemail"]}, "notes": {"type": "string", "maxLength": 2000}}, ["used_phone_on_file","reached","outcome"]),
   "Approve": obj({"note": {"type": "string", "maxLength": 500}}),
   "ApproveResult": obj({"status": {"type": "string", "enum": ["awaiting_second_approval","released"]}}, ["status"]),
   "Reject": obj({"reason": {"type": "string", "enum": ["scam_confirmed","customer_request","could_not_verify","other"]}, "confirmed_scam": {"type": "boolean"}, "note": {"type": "string", "maxLength": 500}}, ["reason","confirmed_scam"]),
   "RuleSet": obj({"version": {"type": "integer"}, "sha256": {"type": "string"}, "yaml": {"type": "string"}, "active": {"type": "boolean"}, "activated_at": TS, "activated_by": {"type": "string"}}, ["version","sha256","yaml","active"]),
   "RuleSetList": obj({"rule_sets": {"type": "array", "items": ref("RuleSet")}}, ["rule_sets"]),
   "RuleDraft": obj({"yaml": {"type": "string", "maxLength": 100000}}, ["yaml"]),
   "ValidateResult": obj({"valid": {"type": "boolean"}, "errors": {"type": "array", "items": {"type": "string"}}, "vector_band_changes": {"type": "integer", "description": "Golden vectors whose band would change"}}, ["valid","errors"]),
   "AccountEvent": obj({"kind": {"type": "string", "enum": ["security_change","fiat_deposit","new_device"]}, "amount_usd": DEC}, ["kind"]),
   "Inspect": obj({"send": ref("Send"), "factors": {"type": "array", "items": obj({"code": {"type": "string"}, "points": {"type": "integer"}}, ["code","points"])}, "tool_calls": {"type": "array", "items": obj({"tool": {"type": "string"}, "status": {"type": "string"}, "latency_ms": {"type": "integer"}, "at": TS}, ["tool","status","latency_ms","at"])}, "model_route": {"type": "string"}, "tokens_in": {"type": "integer"}, "tokens_out": {"type": "integer"}, "cost_usd": DEC}, ["send","factors","tool_calls"]),
   "Label": obj({"label": {"type": "string", "enum": ["genuine","scam"]}}, ["label"]),
   "KillSwitch": obj({"scope": {"type": "string", "enum": ["scam_shield","all_agents","persona_pause_all"]}, "paused": {"type": "boolean"}}, ["scope","paused"]),
  }},
 "security": [{"session": []}],
 "paths": {
  "/v1/lab/login": {"post": op("labLogin", "Log in as a persona, officer or admin (sets cookie)", ["lab"], ref("LoginRequest"), ref("Me"), extra={"security": []})},
  "/v1/lab/personas": {"get": op("listPersonas", "Personas for the role picker", ["lab"], ok=obj({"personas": {"type": "array", "items": ref("Persona")}}, ["personas"]), extra={"security": []})},
  "/v1/lab/addresses": {"get": op("listLabAddresses", "Synthetic lab addresses by label", ["lab"], ok=obj({"addresses": {"type": "array", "items": ref("LabAddress")}}, ["addresses"]))},
  "/v1/lab/reset": {"post": op("labReset", "Wipe sends, cases and threads; keep personas and rules", ["lab"], code=204)},
  "/v1/lab/events": {"get": op("labEvents", "Live platform and agent events", ["lab"], sse=True)},
  "/v1/lab/sends/{send_id}/inspect": {"get": op("inspectSend", "Score breakdown, tool calls, model route and cost", ["lab"], ok=ref("Inspect"), params=[path_param("send_id", "Send")])},
  "/v1/lab/sends/{send_id}/label": {"post": op("labelSend", "Tester marks a send genuine or scam (for false-hold metrics)", ["lab"], ref("Label"), code=204, params=[path_param("send_id", "Send")])},
  "/v1/lab/rules": {"get": op("listRuleSets", "Rule set history", ["lab"], ok=ref("RuleSetList")), "post": op("activateRuleSet", "Validate and activate a new rule set", ["lab"], ref("RuleDraft"), ref("RuleSet"), code=201)},
  "/v1/lab/rules/validate": {"post": op("validateRuleSet", "Validate a draft and count golden-vector band changes", ["lab"], ref("RuleDraft"), ref("ValidateResult"))},
  "/v1/lab/accounts/{account_id}/events": {"post": op("addAccountEvent", "Inject a security change, fiat deposit or new device", ["lab"], ref("AccountEvent"), code=204, params=[path_param("account_id", "Account")])},
  "/v1/lab/killswitch": {"put": op("setKillSwitch", "Pause scam shield, all agents, or the persona's agents", ["lab"], ref("KillSwitch"), code=204)},
  "/v1/me": {"get": op("getMe", "Current user, balances and phone last 4", ["customer"], ok=ref("Me"))},
  "/v1/sends": {"get": op("listSends", "Customer's sends, newest first", ["customer"], ok=ref("SendList")),
                "post": op("createSend", "Create a send; it is scored and routed before this returns", ["customer"], ref("CreateSendRequest"), ref("Send"), code=201, idem=True)},
  "/v1/sends/{send_id}": {"get": op("getSend", "Send status", ["customer"], ok=ref("Send"), params=[path_param("send_id", "Send")])},
  "/v1/sends/{send_id}/events": {"get": op("sendEvents", "Send state changes as server-sent events", ["customer"], sse=True, params=[path_param("send_id", "Send")])},
  "/v1/sends/{send_id}/cancel": {"post": op("cancelSend", "Cancel before signing", ["customer"], ok=ref("Send"), idem=True, params=[path_param("send_id", "Send")])},
  "/v1/sends/{send_id}/scam-check/form": {"post": op("submitFallbackForm", "Answers from the fallback form (when the agent is unavailable)", ["customer"], ref("FallbackForm"), ref("Send"), idem=True, params=[path_param("send_id", "Send")])},
  "/v1/threads/{thread_id}/messages": {"get": op("listMessages", "Messages after a cursor", ["chat"], ok=ref("MessageList"), params=[path_param("thread_id", "Thread"), {"name": "after", "in": "query", "required": False, "schema": {"type": "string"}}]),
                                       "post": op("postMessage", "Customer reply; Go api forwards to agents-api with a context token", ["chat"], ref("PostMessage"), ref("Message"), code=202, idem=True, params=[path_param("thread_id", "Thread")])},
  "/v1/threads/{thread_id}/events": {"get": op("threadEvents", "Validated complete agent messages and typing state as server-sent events", ["chat"], sse=True, params=[path_param("thread_id", "Thread")])},
  "/v1/activity": {"get": op("getActivity", "Customer activity feed", ["customer"], ok=ref("Activity"))},
  "/v1/staff/cases": {"get": op("listCases", "Fraud queue", ["staff"], ok=ref("CaseList"), params=[{"name": "status", "in": "query", "required": False, "schema": {"type": "string"}}])},
  "/v1/staff/cases/{case_id}": {"get": op("getCase", "Case detail", ["staff"], ok=ref("CaseDetail"), params=[path_param("case_id", "Case")])},
  "/v1/staff/cases/{case_id}/callbacks": {"post": op("logCallback", "Record a call back attempt", ["staff"], ref("Callback"), code=204, idem=True, params=[path_param("case_id", "Case")])},
  "/v1/staff/cases/{case_id}/approve": {"post": op("approveCase", "Approve release; the second distinct approver releases the send", ["staff"], ref("Approve"), ref("ApproveResult"), idem=True, params=[path_param("case_id", "Case")])},
  "/v1/staff/cases/{case_id}/reject": {"post": op("rejectCase", "Reject and cancel the send; optionally watch-list the address", ["staff"], ref("Reject"), code=204, idem=True, params=[path_param("case_id", "Case")])},
 }}

internal = {
 "openapi": "3.1.0",
 "info": {"title": "Marai-X Scam Shield — internal agent-tool API", "version": "1.0.0", "description": "Called only by mcp-customer. Every request carries the run's context token in `X-Marai-Context`; account_id comes from the token, never from the body. mTLS in production (T10)."},
 "servers": [{"url": "http://go-api:8081"}],
 "components": {
  "securitySchemes": {"context": {"type": "apiKey", "in": "header", "name": "X-Marai-Context"}},
  "parameters": {"IdempotencyKey": {"name": "Idempotency-Key", "in": "header", "required": True, "schema": {"type": "string"}}},
  "schemas": {**common_schemas,
   "Score": obj({"score": {"type": "integer", "minimum": 0, "maximum": 100}, "band": ref("Band"), "reason_codes": {"type": "array", "items": {"type": "string"}}, "scam_check_required": {"type": "boolean"}, "explanations": {"type": "array", "items": {"type": "string"}}}, ["score","band","reason_codes","scam_check_required","explanations"]),
   "SendHistory": obj({"sends": {"type": "array", "items": obj({"send_id": ID, "asset": ref("Asset"), "amount": DEC, "amount_usd": DEC, "destination_ref": {"type": "string"}, "first_use": {"type": "boolean"}, "at": TS}, ["send_id","asset","amount","amount_usd","destination_ref","first_use","at"])}, "median_amount_usd": DEC}, ["sends","median_amount_usd"]),
   "KytRequest": obj({"network": {"type": "string"}, "address_hash": {"type": "string"}}, ["network","address_hash"]),
   "KytResult": obj({"risk": {"type": "string", "enum": ["low","medium","high","sanctioned"]}, "categories": {"type": "array", "items": {"type": "string"}}, "screened_at": TS}, ["risk","categories","screened_at"]),
   "PauseRequest": obj({"reason_code": {"type": "string", "enum": ["scam_check_started"]}}, ["reason_code"]),
   "PauseResult": obj({"state": {"type": "string", "enum": ["paused","already_final"]}}, ["state"]),
   "AnswersRequest": {"description": "Same shape as the record_scam_answers tool input minus send_id and idempotency_key", "type": "object"},
   "AnswersResult": obj({"scam_check_id": ID, "recorded": {"type": "boolean"}, "next": {"type": "string", "enum": ["fraud_review","rules_decide"]}}, ["scam_check_id","recorded","next"]),
   "HandoffRequest": obj({"queue": {"type": "string", "enum": ["support","fraud","compliance","payments","institutional"]}, "category": {"type": "string"}, "summary": {"type": "string"}, "refs": {"type": "array", "items": {"type": "string"}}, "urgency": {"type": "string", "enum": ["normal","money","security"]}}, ["queue","category","summary","refs","urgency"]),
   "HandoffResult": obj({"case_id": ID, "expected_response_by": TS}, ["case_id","expected_response_by"]),
   "ThreadMessage": obj({"text": {"type": "string", "maxLength": 2000}, "quick_replies": {"type": "array", "items": {"type": "string"}}}, ["text"]),
  }},
 "security": [{"context": []}],
 "paths": {
  "/internal/v1/sends/{send_id}/score": {"get": op("getSendScore", "Backs get_send_score", ["risk"], ok=ref("Score"), params=[path_param("send_id", "Send")])},
  "/internal/v1/accounts/me/sends": {"get": op("getSendHistory", "Backs get_send_history; account from context token", ["transfers"], ok=ref("SendHistory"), params=[{"name": "days", "in": "query", "required": False, "schema": {"type": "integer", "minimum": 1, "maximum": 365}}])},
  "/internal/v1/kyt/address": {"post": op("checkAddressRisk", "Backs check_address_risk", ["risk"], ref("KytRequest"), ref("KytResult"))},
  "/internal/v1/sends/{send_id}/pause": {"post": op("pauseSend", "Backs pause_send", ["transfers"], ref("PauseRequest"), ref("PauseResult"), idem=True, params=[path_param("send_id", "Send")])},
  "/internal/v1/sends/{send_id}/scam-check/answers": {"post": op("recordScamAnswers", "Backs record_scam_answers; checks verbatim against stored messages", ["risk"], ref("AnswersRequest"), ref("AnswersResult"), code=201, idem=True, params=[path_param("send_id", "Send")])},
  "/internal/v1/cases/handoff": {"post": op("createHandoff", "Backs create_ticket_handoff", ["cases"], ref("HandoffRequest"), ref("HandoffResult"), code=201, idem=True)},
  "/internal/v1/threads/{thread_id}/messages": {"post": op("postAgentMessage", "Agent service writes an agent message to the customer thread (agentbridge)", ["agentbridge"], ref("ThreadMessage"), code=201, idem=True, params=[path_param("thread_id", "Thread")])},
 }}

# One schema source for tool payloads and the internal transport.
for tool, request, response, strip in [
    ("record_scam_answers", "AnswersRequest", "AnswersResult", ["send_id", "idempotency_key"]),
    ("check_address_risk", "KytRequest", "KytResult", []),
    ("get_send_score", None, "Score", []),
]:
    contract = json.loads(Path(ROOT, "api/mcp/tools", tool+".json").read_text())
    if request:
        schema = copy.deepcopy(contract["input"])
        for field in strip:
            schema["properties"].pop(field); schema["required"].remove(field)
        internal["components"]["schemas"][request] = schema
    internal["components"]["schemas"][response] = copy.deepcopy(contract["output"])
S = app["components"]["schemas"]
S["Send"]["properties"]["warning_required"] = {"type":"boolean"}
S["Send"]["required"].append("warning_required")
S["PostMessage"]["properties"]["question_id"] = {"type":"string", "enum":["Q1","Q2","Q3","Q4","Q5","Q6"]}
S["PostMessage"]["required"].append("question_id")
S["PostMessage"]["properties"]["reply_to_message_id"] = ID
S["PostMessage"]["required"].append("reply_to_message_id")
S["Message"]["properties"]["question_id"] = {"type":["string","null"],"enum":["Q1","Q2","Q3","Q4","Q5","Q6","F1","F2","F3",None]}  # F1-F3: server-created fallback-form messages
S["Message"]["properties"]["sequence"] = {"type":"integer","minimum":1}
S["Message"]["required"].append("sequence")
S["FallbackForm"]["properties"]["expected_revision"] = {"type":"integer","minimum":0}
S["FallbackForm"]["required"].append("expected_revision")
S["Approve"]["properties"]["evidence_revision"] = {"type":"integer","minimum":0}
S["Approve"]["required"] = ["evidence_revision"]
S["RuleDraft"]["properties"]["activation_note"] = {"type":"string","minLength":1,"maxLength":500}
S["AccountEvent"]["properties"].update(occurred_at=TS,device_id=ID)
S["AccountEvent"]["required"].append("occurred_at")
S["KillSwitch"]["properties"]["account_id"] = ID
S["KillSwitch"]["allOf"] = [{"if":{"properties":{"scope":{"const":"persona_pause_all"}}},"then":{"required":["account_id"]}}]
S["ScenarioSetup"] = obj({"case_id":ID},["case_id"],"Admin-only: reset isolated lab, freeze fixture clock, apply case.context balances and features, then return customer identity. Never available outside LAB_MODE.")
S["ScenarioReady"] = obj({"persona_id":ID,"clock_at":TS},["persona_id","clock_at"])
app["paths"]["/v1/lab/scenarios/setup"] = {"post":op("setupScenario","Apply a versioned fixture scenario atomically",["lab"],ref("ScenarioSetup"),ref("ScenarioReady"),idem=True)}
S["Inspect"]["properties"].update(kyt_result=copy.deepcopy(internal["components"]["schemas"]["KytResult"]),
    evidence_revision={"type":"integer","minimum":0},blocked_output={"type":["string","null"],"description":"Restricted; lab admin only; never logs/traces"})
S["Inspect"]["properties"]["tool_calls"]["items"]["properties"]["input_hash"]={"type":"string"}
# SSE schemas specify event payloads even though the transport is text/event-stream.
S["StreamEvent"] = obj({"event_id":ID,"sequence":{"type":"integer","minimum":1},
    "kind":{"type":"string","enum":["send_state","message","typing","case_state","agent_action"]},
    "data":{"type":"object"}},["event_id","sequence","kind","data"])
for path, methods in app["paths"].items():
    for method, operation in methods.items():
        if path.endswith('/events') and method=='get':
            operation["x-event-schema"]=ref("StreamEvent")
            operation.setdefault("parameters",[]).append({"name":"Last-Event-ID","in":"header","schema":{"type":"string"}})
        operation["x-allowed-roles"] = (["anonymous"] if path in ("/v1/lab/login","/v1/lab/personas") else
            ["fraud_officer"] if path.startswith('/v1/staff/') else
            ["customer","fraud_officer","lab_admin"] if path=='/v1/me' else
            ["customer","lab_admin"] if path=='/v1/lab/addresses' else
            ["lab_admin"] if path.startswith('/v1/lab/') else ["customer"])
        if method in ('post','put','delete','patch'):
            operation["x-csrf"]="Validate Origin against the configured lab origin; authenticated cookie writes also require a session-bound X-CSRF-Token."

# Concrete SSE payload variants: unknown payload shapes are not generated client contracts.
S["StreamEvent"] = {"oneOf": [obj({"event_id": ID, "sequence": {"type":"integer","minimum":1},
    "kind":{"const":kind}, "data":payload},["event_id","sequence","kind","data"])
    for kind,payload in [
        ("send_state",ref("Send")), ("message",ref("Message")),
        ("typing",obj({"thread_id":ID,"active":{"type":"boolean"}},["thread_id","active"])),
        ("case_state",ref("CaseSummary")),
        ("agent_action",obj({"run_id":ID,"tool":{"type":"string"},"status":{"type":"string"}},["run_id","tool","status"]))]]}
S["Me"]["properties"]["csrf_token"]={"type":"string","description":"Session-bound token required on cookie-authenticated writes"}
S["Me"]["required"].append("csrf_token")
S["CaseSummary"]["properties"]["status"]["enum"].append("blocked")
S["CaseSummary"]["properties"]["status"]["enum"].append("hold_limit_cancelled")  # system cancel at LAB_MAX_HOLD_SECONDS (SS-30)
S["CaseDetail"]["properties"]["evidence_revision"]={"type":"integer","minimum":0}
S["CaseDetail"]["required"].append("evidence_revision")
S["Send"]["properties"].update(check_status={"type":["string","null"],"enum":["active","completed","escalated","cancelled",None]},
    evidence_revision={"type":"integer","minimum":0},
    reservation_status={"type":"string","enum":["held","consumed","released"]},
    processing_delayed={"type":"boolean"})
S["Send"]["required"] += ["check_status","evidence_revision","reservation_status","processing_delayed"]
S["CreateSendRequest"]["properties"]["amount"]={"type":"string","pattern":r"^(?:0|[1-9][0-9]*)(?:\.[0-9]{1,18})?$","description":"Positive and within asset precision; enforced again on server"}
S["CreateSendRequest"]["allOf"]=[
 {"not":{"properties":{"amount":{"pattern":r"^0(?:\.0+)?$"}},"required":["amount"]}},
 {"if":{"properties":{"asset":{"const":"BTC"}}},"then":{"properties":{"network":{"const":"bitcoin-testnet"},"amount":{"pattern":r"^[0-9]+(?:\.[0-9]{1,8})?$"}}},"else":{"properties":{"network":{"const":"ethereum-sepolia"}}}},
 {"if":{"properties":{"asset":{"const":"USDC"}}},"then":{"properties":{"amount":{"pattern":r"^[0-9]+(?:\.[0-9]{1,6})?$"}}}}]
S["Approve"]["properties"]["callback_id"] = ID
S["Approve"]["required"].append("callback_id")
S["CaseDetail"]["properties"]["eligible_callback_id"] = {**ID,"type":["string","null"]}
S["CaseDetail"]["required"].append("eligible_callback_id")
S["CaseDetail"]["properties"]["note"] = {"type":["string","null"],"description":"Restricted send note; staff only; render as text"}
S["CaseDetail"]["properties"]["history"] = copy.deepcopy(internal["components"]["schemas"]["SendHistory"])
S["CaseDetail"]["properties"]["score"]["properties"]["value"]["type"] = ["integer","null"]
S["CaseDetail"]["properties"]["score"]["properties"]["band"] = {"type":["string","null"],"enum":["low","medium","high",None]}
S["CaseDetail"]["properties"]["score"]["properties"]["rule_set_version"]["type"] = ["integer","null"]
S["CaseDetail"]["properties"]["score"]["properties"]["status"] = {"type":"string","enum":["scored","unavailable"]}
S["CaseDetail"]["properties"]["score"]["required"].append("status")
app["paths"]["/v1/lab/rules"]["post"]["requestBody"]={"required":True,**j({"allOf":[ref("RuleDraft"),{"required":["activation_note"]}]})}
S["LoginRequest"]["allOf"]=[{"if":{"properties":{"role":{"const":"customer"}}},"then":{"required":["persona_id"],"not":{"required":["staff_id"]}},"else":{"required":["staff_id"],"not":{"required":["persona_id"]}}}]
# Trusted runtime operations use service credentials, never model-callable MCP scope.
bridge={"openapi":"3.1.0","info":{"title":"Scam Shield agentbridge","version":"2.0.0"},
 "servers":[{"url":"http://go-api:8081"}],"security":[{"service":[]}],
 "components":{"securitySchemes":{"service":{"type":"http","scheme":"bearer"}},
 "parameters":copy.deepcopy(internal["components"]["parameters"]),
 "schemas":{"Error":copy.deepcopy(common_schemas["Error"]),
 "RunRequest":obj({"send_id":ID,"trigger_id":ID},["send_id","trigger_id"]),
 "RunContext":obj({"run_id":ID,"send_id":ID,"thread_id":ID,"context_token":{"type":"string"},"expires_at":TS},["run_id","send_id","thread_id","context_token","expires_at"]),
 "Failure":obj({"run_id":ID,"reason":{"type":"string","enum":["model_unavailable","budget_limit","kill_switch","processing_timeout"]}},["run_id","reason"]),
 "ThreadMessage":copy.deepcopy(internal["components"]["schemas"]["ThreadMessage"])}},"paths":{}}
bridge["components"]["schemas"]["ThreadMessage"]["properties"].update(run_id=ID,question_id={"type":["string","null"],"enum":["Q1","Q2","Q3","Q4","Q5","Q6","F1","F2","F3",None]},output_validated={"const":True})
bridge["components"]["schemas"]["ThreadMessage"]["required"] += ["run_id","output_validated"]
bridge["paths"]["/internal/v1/agentbridge/runs"]={"post":op("startOrResumeRun","Resolve authorized send, atomically create/reuse thread and issue scoped run token",["agentbridge"],ref("RunRequest"),ref("RunContext"),idem=True)}
bridge["paths"]["/internal/v1/agentbridge/failures"]={"post":op("reportRunFailure","Persist run failure and recover the check channel",["agentbridge"],ref("Failure"),code=204,idem=True)}
bridge["paths"]["/internal/v1/threads/{thread_id}/messages"]={"post":op("postAgentMessage","Publish validated complete output",["agentbridge"],ref("ThreadMessage"),code=201,idem=True,params=[path_param("thread_id","Thread")])}
internal["paths"].pop("/internal/v1/threads/{thread_id}/messages")
internal["components"]["schemas"].pop("ThreadMessage")
for doc in (app,internal): doc['info']['version']='2.0.0'
for name, doc in [("scam-shield-app.yaml", app), ("scam-shield-internal.yaml", internal), ("scam-shield-agentbridge.yaml", bridge)]:
    p = os.path.join(ROOT, "api", "openapi", name); os.makedirs(os.path.dirname(p), exist_ok=True)
    text = "# GENERATED by tools/scamshield/gen_openapi.py — edit the generator, not this file.\n" + yaml.safe_dump(doc, sort_keys=False, width=120, allow_unicode=True)
    if "--check" in sys.argv:
        if not Path(p).exists() or Path(p).read_text() != text:
            raise SystemExit("would change: " + name)
    else:
        Path(p).write_text(text)
print("openapi current" if "--check" in sys.argv else "openapi generated")
