"""Runtime layer tests (T-SSM-001 to 009) with a toy graph against the real Go stand-in. Skipped without Go."""
import json
import re
import shutil
import sys
import threading
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))

from support import ROOT, SEED, SERVICE_TOKEN, StandIn  # noqa: E402
from marai_agents.runtime import graph_base as gb  # noqa: E402
from marai_agents.runtime.bridge import Bridge  # noqa: E402
from marai_agents.runtime.budget import Limits  # noqa: E402
from marai_agents.runtime.checkpoint import make_checkpointer  # noqa: E402
from marai_agents.runtime.context import public_key_from_seed  # noqa: E402
from marai_agents.runtime.errors import ToolRefused  # noqa: E402
from marai_agents.runtime.models import MockModel, Router  # noqa: E402

SEND = {"asset": "BTC", "network": "bitcoin-testnet", "amount": "0.18947368", "destination_address": "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu"}
TOOLS = ("get_send_score", "get_send_history", "check_address_risk", "pause_send", "record_scam_answers", "create_ticket_handoff")
FORBIDDEN = re.compile(r"safe|legit", re.I)


class Crash(Exception):
    pass


def make_spec(limits=None):
    return gb.AgentSpec("scam-shield", TOOLS, limits or Limits(),
                        output_check=lambda t, loc: (False, "reassurance") if FORBIDDEN.search(t) and "ASK" not in t else (True, "ok"),
                        safe_line=lambda loc: "A member of our team will help with this check.",
                        team_message=lambda loc: "This check will continue with a member of our team.")


class Toy:
    """start: score + pause + question. got_reply: record the answer, finish. A tiny stand-in for the real graph."""

    def __init__(self):
        self.crash_after = None
        self.nodes_run = []

    def nodes(self):
        def start(s, rt):
            sid = s["send_id"]
            rt.tools.call("get_send_score", {"send_id": sid})
            rt.tools.call("pause_send", {"send_id": sid, "reason_code": "scam_check_started", "idempotency_key": f"ss:{sid}:pause"})
            self.nodes_run.append("start")
            return {**s, "phase": "ask1"}

        def ask1(s, rt):
            if self.crash_after == "ask1":
                self.crash_after = None
                raise Crash()
            rt.say("ASK question one?", f"ss:{s['send_id']}:q1", "Q1")
            self.nodes_run.append("ask1")
            return {**s, "phase": "waiting", "sent": s.get("sent", 0) + 1}

        def waiting(s, rt):
            return s

        def got_reply(s, rt):
            ev = s["incoming"]
            rt.model("classify", "Q1", "classify this")
            self.nodes_run.append("reply:" + ev["message_id"])
            return {**s, "seen": s["seen"] + [ev["message_id"]], "phase": "waiting", "log": s.get("log", []) + [(ev["sequence"], ev["late"])], "incoming": None}

        def limit(s, rt):
            return {**s, "phase": "done", "finalized_with": s["limit"]}

        return {"start": start, "ask1": ask1, "waiting": waiting, "got_reply": got_reply, "limit": limit}

    @staticmethod
    def route(node, s):
        if s.get("ended"):
            return "end"
        if s.get("limit") and node != "limit":
            return "limit"
        if node == "dispatch":
            return {"start": "start", "got_reply": "got_reply", "ask1": "ask1"}.get(s.get("phase"), "end")
        return {"start": "ask1", "ask1": "waiting", "waiting": "end", "got_reply": "waiting", "limit": "end"}[node]


@unittest.skipUnless(shutil.which("go"), "go is not installed")
class RuntimeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.si = StandIn(18082)

    @classmethod
    def tearDownClass(cls):
        cls.si.close()

    def setUp(self):
        self.cust = self.si.scenario("scam_romance_1", "p_retiree")
        r = self.cust.post("/v1/sends", SEND)
        self.assertEqual(r.status_code, 201, r.text)
        self.send = r.json()["send_id"]
        self.model = MockModel({"c1|classify|Q1": {"class": "yes"}})
        self.model.set_case("c1")
        self.toy = Toy()
        self.activity = gb.Activity()

    def agent(self, spec=None, key=None, toy=None):
        toy = toy or self.toy
        svc = gb.Services(Bridge(self.si.url, SERVICE_TOKEN), self.si.url, key or public_key_from_seed(SEED), Router(self.model), self.activity, make_checkpointer())
        self.svc = svc
        return gb.build(spec or make_spec(), svc, toy.nodes(), toy.route)

    def state_of(self):
        return self.cust.get(f"/v1/sends/{self.send}").json()["state"]

    def thread(self):
        return self.cust.get(f"/v1/threads/thr_{self.send}/messages").json()["messages"]

    def reply(self, agent, n, seq, text="Yes"):
        q = [m for m in self.thread() if m["role"] == "agent"][-1]["message_id"]
        r = self.cust.post(f"/v1/threads/thr_{self.send}/messages", {"text": text, "question_id": "Q1", "reply_to_message_id": q})
        self.assertEqual(r.status_code, 202, r.text)
        m = r.json()
        return {"message_id": m["message_id"], "sequence": m["sequence"], "reply_to": q, "question_id": "Q1", "text": text}

    # T-SSM-001
    def test_forged_token_ends_run_with_no_model_or_tool_call(self):
        wrong = public_key_from_seed(bytes(reversed(range(32))))
        a = self.agent(key=wrong)
        a.start(self.send, "t1")
        self.assertEqual(self.model.calls, [])
        self.assertEqual([r for r in self.activity.rows() if r["tool"]], [])
        self.assertEqual(self.state_of(), "held_for_check")
        self.assertEqual(self.thread(), [])

    def test_token_for_another_send_is_refused(self):
        other = self.cust.post("/v1/sends", {**SEND, "amount": "0.01", "destination_address": "tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngw1"}).json()["send_id"]
        a = self.agent()
        orig = a.svc.bridge.start_or_resume
        a.svc.bridge.start_or_resume = lambda send_id, trig: orig(other, trig)  # a bridge handing back the wrong send's token
        a.start(self.send, "t1")
        self.assertEqual([r for r in self.activity.rows() if r["tool"]], [])

    # T-SSM-002
    def test_kill_switch_at_start_and_mid_chat(self):
        admin = self.si.session({"role": "lab_admin", "staff_id": "stf_admin"})
        a = self.agent()
        a.start(self.send, "t1")
        ev = self.reply(a, 1, 1)
        admin.put("/v1/lab/killswitch", {"scope": "scam_shield", "paused": True})
        calls_before = len(self.model.calls)
        a.reply(self.send, ev)
        self.assertEqual(len(self.model.calls), calls_before, "no model call with the switch on")
        texts = [m["text"] for m in self.thread() if m["role"] == "agent"]
        self.assertIn("This check will continue with a member of our team.", texts)
        self.assertEqual(self.state_of(), "fallback_form")
        self.assertEqual(a.state(self.send)["seen"], [], "the held reply was not processed")

    def test_model_outage_retries_once_then_reports_failure_and_form_takes_over(self):
        a = self.agent()
        a.start(self.send, "t1")
        ev = self.reply(a, 1, 1)
        self.model.fail_next = 1  # one failure is retried and succeeds
        a.reply(self.send, ev)
        self.assertEqual(a.state(self.send)["seen"], [ev["message_id"]])
        ev2 = self.reply(a, 2, 2)
        self.model.fail_next = 2  # failure and failed retry
        a.reply(self.send, ev2)
        self.assertEqual(self.state_of(), "fallback_form")
        self.assertNotIn(ev2["message_id"], a.state(self.send)["seen"])

    # T-SSM-003
    def test_tool_budget_finalizes_with_the_limit_reason(self):
        a = self.agent(make_spec(Limits(tool_calls=1)))
        a.start(self.send, "t1")
        s = a.state(self.send)
        self.assertEqual(s["finalized_with"], "tool_budget")
        self.assertEqual(s["phase"], "done")

    def test_message_limit_and_waiting_is_not_counted(self):
        a = self.agent(make_spec(Limits(customer_messages=1)))
        a.start(self.send, "t1")
        ev = self.reply(a, 1, 1)
        a.reply(self.send, ev)
        self.assertEqual(a.state(self.send)["phase"], "waiting")
        ev2 = self.reply(a, 2, 2)
        a.reply(self.send, ev2)
        self.assertEqual(a.state(self.send)["finalized_with"], "turn_limit")

    # T-SSM-004
    def test_crash_then_resume_gives_one_pause_and_one_question(self):
        self.toy.crash_after = "ask1"
        a = self.agent()
        with self.assertRaises(Crash):
            a.start(self.send, "t1")
        a.resume(self.send, "t1-resume")
        self.assertEqual(self.state_of(), "paused_scam_check")
        self.assertEqual(self.toy.nodes_run.count("start"), 1)
        agent_msgs = [m for m in self.thread() if m["role"] == "agent"]
        self.assertEqual(len(agent_msgs), 1)
        # a duplicate trigger after completion creates no second run and no second pause
        a.start(self.send, "t1")
        self.assertEqual(len([m for m in self.thread() if m["role"] == "agent"]), 1)

    def test_replayed_publish_does_not_duplicate_the_message(self):
        a = self.agent()
        a.start(self.send, "t1")
        rt = a._rt[self.send]
        rt.say("ASK question one?", f"ss:{self.send}:q1", "Q1")  # same derived key, as a resumed node would send
        self.assertEqual(len([m for m in self.thread() if m["role"] == "agent"]), 1)

    # T-SSM-005
    def test_simultaneous_and_late_replies_are_processed_once_in_sequence(self):
        a = self.agent()
        a.start(self.send, "t1")
        e1 = self.reply(a, 1, 1, "first")
        e2 = {**e1, "message_id": "m_late", "sequence": e1["sequence"] + 1}
        threads = [threading.Thread(target=a.reply, args=(self.send, e)) for e in (e2, e1, e1)]
        [t.start() for t in threads]
        [t.join() for t in threads]
        s = a.state(self.send)
        self.assertEqual(sorted(s["seen"]), sorted([e1["message_id"], "m_late"]))
        in_order = [seq for seq, late in s["log"] if not late]
        self.assertEqual(in_order, sorted(in_order), "never processed out of sequence unless flagged late")
        self.assertEqual(len(s["log"]), 2)
        self.assertEqual(len(s["seen"]), len(set(s["seen"])), "each reply once")

    # T-SSM-006
    def test_activity_never_holds_restricted_text(self):
        a = self.agent()
        a.start(self.send, "t1")
        a.reply(self.send, self.reply(a, 1, 1, "My secret words 4242 tb1qrfjpm7kndxvpeq9t2wzdtz9g2yjxu5eyv9ngwu"))
        blob = json.dumps(self.activity.rows())
        for needle in ("secret", "4242", "tb1q", "question one", "classify this"):
            self.assertNotIn(needle, blob)
        self.assertTrue(set(next(iter(self.activity.rows()))) == {"run_id", "node", "tool", "code", "ms"})

    # T-SSM-007
    def test_blocked_message_is_replaced_by_the_fixed_line(self):
        a = self.agent()
        a.start(self.send, "t1")
        rt = a._rt[self.send]
        sent = rt.say("This address is safe.", f"ss:{self.send}:bad")
        self.assertEqual(sent, "A member of our team will help with this check.")
        texts = [m["text"] for m in self.thread()]
        self.assertNotIn("This address is safe.", texts)
        self.assertTrue(any(r["tool"] == "output_check" and r["code"] == "reassurance" for r in self.activity.rows()))

    # T-SSM-008
    def test_tool_outside_scope_is_refused_before_leaving_the_runtime(self):
        a = self.agent(make_spec())
        a.start(self.send, "t1")
        rt = a._rt[self.send]
        sent = []
        orig = rt.tools.http.get, rt.tools.http.post
        rt.tools.http.get = rt.tools.http.post = lambda *x, **k: sent.append(x)
        for bad in ("release_send", "approve_case", "set_limit", "get_balance"):
            with self.assertRaises(ToolRefused):
                rt.tools.call(bad, {"send_id": self.send})
        rt.tools.http.get, rt.tools.http.post = orig
        self.assertEqual(sent, [])

    def test_a_tool_the_token_does_not_list_is_refused(self):
        a = self.agent()
        a.start(self.send, "t1")
        rt = a._rt[self.send]
        object.__setattr__(rt.ctx, "tools", ("get_send_score",))
        with self.assertRaises(ToolRefused):
            rt.tools.call("pause_send", {"send_id": self.send, "reason_code": "scam_check_started", "idempotency_key": f"ss:{self.send}:pause"})

    # T-SSM-009
    def test_agent_package_imports_only_the_runtime(self):
        bad = re.compile(r"^\s*(from|import)\s+(langgraph|langchain|anthropic|boto3|httpx|openai)\b", re.M)
        for f in (ROOT / "services/agents/src/marai_agents/agents").rglob("*.py"):
            self.assertIsNone(bad.search(f.read_text()), f"{f} imports a framework directly")
        names = [p.name for p in (ROOT / "services/agents/src/marai_agents/runtime").glob("*.py")]
        for must in ("context.py", "killswitch.py", "budget.py", "checkpoint.py", "activity.py", "bridge.py", "models.py", "graph_base.py"):
            self.assertIn(must, names)


if __name__ == "__main__":
    unittest.main()
