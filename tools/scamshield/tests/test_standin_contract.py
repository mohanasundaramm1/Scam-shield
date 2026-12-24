"""Start the Go stand-in and check that real responses satisfy the OpenAPI schemas. Skipped when Go is missing."""
import json
import os
import shutil
import subprocess
import tempfile
import time
import unittest
import urllib.error
import urllib.request
from pathlib import Path

import jsonschema
import yaml

ROOT = Path(__file__).resolve().parents[3]
ORIGIN = "http://localhost:3000"
TOKEN = "contract-test-token"
PORT = 18081


def load(name):
    spec = yaml.safe_load((ROOT / "api/openapi" / name).read_text())
    return spec


def validate(spec, path, method, status, body):
    op = spec["paths"][path][method]
    resp = op["responses"].get(str(status)) or op["responses"]["default"]
    schema = resp.get("content", {}).get("application/json", {}).get("schema")
    if schema is None:
        assert body in (None, b"", ""), f"{method} {path} {status} should have no body"
        return
    schema = dict(schema)
    schema["components"] = spec["components"]
    jsonschema.validate(json.loads(body), schema)


@unittest.skipUnless(shutil.which("go"), "go is not installed")
class StandinContract(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        exe = os.path.join(cls.tmp, "standin")
        subprocess.run(["go", "build", "-o", exe, "./cmd/standin"], cwd=ROOT / "backend", check=True)
        env = dict(os.environ, ADDR=f"127.0.0.1:{PORT}", AGENTBRIDGE_SERVICE_TOKEN=TOKEN, LAB_ORIGIN=ORIGIN, PACK_ROOT=str(ROOT))
        cls.proc = subprocess.Popen([exe], env=env, stderr=subprocess.DEVNULL)
        for _ in range(50):
            try:
                urllib.request.urlopen(f"http://127.0.0.1:{PORT}/standin/v1/outbox")
                break
            except Exception:
                time.sleep(0.1)
        cls.app, cls.internal, cls.bridge = load("scam-shield-app.yaml"), load("scam-shield-internal.yaml"), load("scam-shield-agentbridge.yaml")
        cls.cookie = ""
        cls.csrf = ""
        cls.n = 0

    @classmethod
    def tearDownClass(cls):
        cls.proc.terminate()
        cls.proc.wait()
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def call(self, method, path, body=None, headers=None, spec=None, template=None, expect=None):
        h = {"Content-Type": "application/json", "Origin": ORIGIN}
        h.update(headers or {})
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(f"http://127.0.0.1:{PORT}{path}", data=data, method=method.upper(), headers=h)
        try:
            res = urllib.request.urlopen(req)
        except urllib.error.HTTPError as e:
            res = e
        raw = res.read()
        if res.headers.get("Set-Cookie"):
            self.__class__.cookie = res.headers["Set-Cookie"].split(";")[0]
        if expect is not None:
            self.assertEqual(res.status, expect, raw)
        if spec is not None:
            validate(spec, template or path, method.lower(), res.status, raw)
        return res.status, (json.loads(raw) if raw else None)

    def session(self, body):
        self.__class__.cookie = ""
        _, me = self.call("POST", "/v1/lab/login", body, spec=self.app, expect=200)
        self.__class__.csrf = me["csrf_token"]

    def web(self, method, path, body=None, template=None, expect=None, key=True):
        h = {"Cookie": self.cookie, "X-CSRF-Token": self.csrf}
        if key:
            self.__class__.n += 1
            h["Idempotency-Key"] = f"contract-key-{self.n:08d}-padding"
        return self.call(method, path, body, h, self.app, template, expect)

    def test_full_flow_matches_contracts(self):
        self.session({"role": "lab_admin", "staff_id": "stf_admin"})
        self.web("POST", "/v1/lab/scenarios/setup", {"case_id": "scam_romance_1"}, expect=200, key=False)
        self.session({"role": "customer", "persona_id": "p_retiree"})
        self.web("GET", "/v1/me", expect=200, key=False)
        _, send = self.web("POST", "/v1/sends", {"asset": "BTC", "network": "bitcoin-testnet", "amount": "0.18947368",
                           "destination_address": "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu"}, expect=201)
        sid, tid = send["send_id"], send["thread_id"]
        self.web("GET", "/v1/sends", expect=200, key=False)
        self.web("GET", f"/v1/sends/{sid}", template="/v1/sends/{send_id}", expect=200, key=False)
        self.web("GET", f"/v1/threads/{tid}/messages", template="/v1/threads/{thread_id}/messages", expect=200, key=False)

        _, run = self.call("POST", "/internal/v1/agentbridge/runs", {"send_id": sid, "trigger_id": "t1"},
                           {"Authorization": f"Bearer {TOKEN}", "Idempotency-Key": "contract-run-key-0001"}, self.bridge, expect=200)
        ctx = {"X-Marai-Context": run["context_token"]}
        self.call("GET", f"/internal/v1/sends/{sid}/score", headers=ctx, spec=self.internal, template="/internal/v1/sends/{send_id}/score", expect=200)
        self.call("GET", "/internal/v1/accounts/me/sends", headers=ctx, spec=self.internal, expect=200)
        self.call("POST", "/internal/v1/kyt/address", {"send_id": sid}, ctx, self.internal, expect=200)
        self.call("POST", f"/internal/v1/sends/{sid}/pause", {"reason_code": "scam_check_started"},
                  dict(ctx, **{"Idempotency-Key": "contract-pause-key-001"}), self.internal, "/internal/v1/sends/{send_id}/pause", expect=200)
        svc = {"Authorization": f"Bearer {TOKEN}", "Idempotency-Key": "contract-msg-key-00001"}
        self.call("POST", f"/internal/v1/threads/{tid}/messages", {"text": "Did anyone you met online ask for this send?", "run_id": run["run_id"],
                           "question_id": "Q1", "output_validated": True}, svc, self.bridge, "/internal/v1/threads/{thread_id}/messages", expect=201)
        _, thread = self.web("GET", f"/v1/threads/{tid}/messages", template="/v1/threads/{thread_id}/messages", expect=200, key=False)
        qid = [m for m in thread["messages"] if m["role"] == "agent"][-1]["message_id"]
        _, reply = self.web("POST", f"/v1/threads/{tid}/messages", {"text": "Yes", "question_id": "Q1", "reply_to_message_id": qid},
                            template="/v1/threads/{thread_id}/messages", expect=202, key=False)
        self.call("POST", f"/internal/v1/sends/{sid}/scam-check/answers",
                  {"locale": "en", "operation": "append", "expected_revision": 0, "summary": "",
                   "answers": [{"question_id": "Q1", "message_id": reply["message_id"], "verbatim": "Yes", "class": "yes"}], "signals": []},
                  dict(ctx, **{"Idempotency-Key": "contract-answers-key-01"}), self.internal, "/internal/v1/sends/{send_id}/scam-check/answers", expect=201)
        self.call("POST", "/internal/v1/cases/handoff", {"queue": "fraud", "category": "scam_check", "summary": "s", "refs": [sid], "urgency": "security"},
                  dict(ctx, **{"Idempotency-Key": "contract-handoff-key-1"}), self.internal, expect=201)
        self.call("POST", "/internal/v1/agentbridge/failures", {"run_id": run["run_id"], "reason": "model_unavailable"},
                  {"Authorization": f"Bearer {TOKEN}", "Idempotency-Key": "contract-fail-key-0001"}, self.bridge, expect=204)

        self.session({"role": "fraud_officer", "staff_id": "stf_officer_a"})
        _, lst = self.web("GET", "/v1/staff/cases", expect=200, key=False)
        cid = lst["cases"][0]["case_id"]
        tpl = "/v1/staff/cases/{case_id}"
        self.web("GET", f"/v1/staff/cases/{cid}", template=tpl, expect=200, key=False)
        self.web("POST", f"/v1/staff/cases/{cid}/callbacks", {"used_phone_on_file": True, "reached": True, "outcome": "genuine_confirmed"},
                 template=tpl + "/callbacks", expect=204, key=False)
        _, d = self.web("GET", f"/v1/staff/cases/{cid}", template=tpl, expect=200, key=False)
        _, ok = self.web("POST", f"/v1/staff/cases/{cid}/approve", {"evidence_revision": d["evidence_revision"], "callback_id": d["eligible_callback_id"]},
                         template=tpl + "/approve", expect=200)
        self.assertEqual(ok["status"], "awaiting_second_approval")
        self.session({"role": "fraud_officer", "staff_id": "stf_officer_b"})
        self.web("POST", f"/v1/staff/cases/{cid}/reject", {"reason": "confirmed_scam", "confirmed_scam": True}, template=tpl + "/reject", expect=204)

    def test_lab_form_activity_and_rules_endpoints_match_contracts(self):
        self.call("GET", "/v1/lab/personas", spec=self.app, expect=200)
        self.session({"role": "lab_admin", "staff_id": "stf_admin"})
        self.web("POST", "/v1/lab/scenarios/setup", {"case_id": "scam_romance_1"}, expect=200, key=False)
        self.session({"role": "customer", "persona_id": "p_retiree"})
        self.web("GET", "/v1/lab/addresses", expect=200, key=False)
        _, send = self.web("POST", "/v1/sends", {"asset": "BTC", "network": "bitcoin-testnet", "amount": "0.18947368",
                           "destination_address": "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu"}, expect=201)
        sid = send["send_id"]
        _, run = self.call("POST", "/internal/v1/agentbridge/runs", {"send_id": sid, "trigger_id": "t9"},
                           {"Authorization": f"Bearer {TOKEN}", "Idempotency-Key": "contract-run-key-0009"}, self.bridge, expect=200)
        self.call("POST", "/internal/v1/agentbridge/failures", {"run_id": run["run_id"], "reason": "model_unavailable"},
                  {"Authorization": f"Bearer {TOKEN}", "Idempotency-Key": "contract-fail-key-0009"}, self.bridge, expect=204)
        _, s = self.web("POST", f"/v1/sends/{sid}/scam-check/form", {"q1_met_online": False, "q2_q4_pressure_returns_impersonation": False,
                        "q5_q6_remote_access_or_coached": False, "expected_revision": 0}, template="/v1/sends/{send_id}/scam-check/form", expect=200)
        self.assertIn(s["state"], ("awaiting_callback", "cooling_off", "queued"))
        _, act = self.web("GET", "/v1/activity", expect=200, key=False)
        self.assertGreater(len(act["items"]), 0)
        self.session({"role": "lab_admin", "staff_id": "stf_admin"})
        self.web("GET", f"/v1/lab/sends/{sid}/inspect", template="/v1/lab/sends/{send_id}/inspect", expect=200, key=False)
        _, rules = self.web("GET", "/v1/lab/rules", expect=200, key=False)
        draft = rules["rule_sets"][0]["yaml"].replace("version: 2", "version: 3", 1)
        self.web("POST", "/v1/lab/rules/validate", {"yaml": draft}, expect=200, key=False)
        self.web("POST", "/v1/lab/rules", {"yaml": draft, "activation_note": "contract test"}, expect=201, key=False)
        self.web("POST", "/v1/lab/accounts/acct_retiree/events", {"kind": "new_device", "occurred_at": "2026-11-27T11:00:00Z"},
                 template="/v1/lab/accounts/{account_id}/events", expect=204, key=False)
        self.web("POST", f"/v1/lab/sends/{sid}/label", {"label": "scam"}, template="/v1/lab/sends/{send_id}/label", expect=204, key=False)
        self.web("POST", "/v1/lab/reset", expect=204, key=False)

    def test_errors_use_the_error_schema(self):
        status, body = self.call("GET", "/v1/sends", spec=self.app, expect=403)
        jsonschema.validate(body, {"type": "object", "required": ["code", "message", "request_id"]})


if __name__ == "__main__":
    unittest.main()
