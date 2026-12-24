"""graph_base.build(SPEC): the only place LangGraph is imported (REQ-SSM-009). It wraps every node with context,
budget, activity and checkpoint, sends every outgoing message through the spec's output check, and refuses tools
outside SPEC.tools. Agent logic lives in nodes; nothing else here knows about scam checks."""
import heapq
import threading
import time
from dataclasses import dataclass, field
from typing import Callable, TypedDict

from langgraph.graph import END, StateGraph

from .activity import Activity
from .budget import Budget, Limits
from .context import verify
from .errors import BudgetExceeded, RunEnded
from .tools import ToolClient

END_NODE = END


@dataclass(frozen=True)
class AgentSpec:
    agent_id: str
    tools: tuple
    limits: Limits
    output_check: Callable[[str, str], tuple]   # (text, locale) -> (ok, code)
    safe_line: Callable[[str], str]             # locale -> fixed replacement
    team_message: Callable[[str], str]          # locale -> fixed kill-switch message
    entry: str = "dispatch"  # a built-in no-op node: the graph's route decides where a run or a reply goes next


class _State(TypedDict, total=False):
    s: dict


@dataclass
class Services:
    bridge: object
    tools_url: str
    public_key: object
    models: object
    activity: Activity = field(default_factory=Activity)
    checkpointer: object = None


class Runtime:
    """What a node sees. No model-callable surface; nodes decide what to call."""

    def __init__(self, spec, svc, ctx, budget, locale, calls=None):
        self.spec, self.svc, self.ctx, self.budget, self.locale = spec, svc, ctx, budget, locale
        self.node = "init"
        self.tools = ToolClient(svc.tools_url, ctx, spec.tools, budget, svc.activity, lambda: self.node, calls=calls)
        self.published: list[dict] = []

    def model(self, task: str, key: str, prompt: str) -> dict:
        t = time.monotonic()
        out = self.svc.models.complete(task, key, prompt, self.budget)
        self.svc.activity.record(self.ctx.run_id, self.node, f"model:{task}", "ok", t)
        return out

    def say(self, text: str, key: str, question_id: str | None = None) -> str:
        """Check, then publish. A blocked message is replaced by the fixed safe line. Returns the text sent."""
        t = time.monotonic()
        ok, code = self.spec.output_check(text, self.locale)
        if not ok:
            self.svc.activity.record(self.ctx.run_id, self.node, "output_check", code, t)
            text = self.spec.safe_line(self.locale)
        self.svc.bridge.publish(self.ctx.thread_id, self.ctx.run_id, text, key, question_id)
        self.published.append({"text": text, "blocked": not ok, "question_id": question_id})
        return text


class Agent:
    def __init__(self, spec: AgentSpec, svc: Services, nodes: dict, route: Callable[[str, dict], str]):
        self.spec, self.svc = spec, svc
        self._rt: dict[str, Runtime] = {}
        self.tool_log: dict[str, list] = {}  # per send: every tool call (name, time, result code), kept for eval run records
        self._locks: dict[str, threading.Lock] = {}
        self._pending: dict[str, list] = {}
        g = StateGraph(_State)
        nodes = {spec.entry: lambda s, rt: s, **nodes}
        for name, fn in nodes.items():
            g.add_node(name, self._wrap(name, fn))
        g.set_entry_point(spec.entry)
        for name in nodes:
            g.add_conditional_edges(name, lambda st, n=name: route(n, st["s"]) if route(n, st["s"]) != "end" else END)
        self.graph = g.compile(checkpointer=svc.checkpointer)

    def _wrap(self, name, fn):
        def node(state):
            s = dict(state["s"])
            rt = self._rt[s["send_id"]]
            rt.node = name
            t = time.monotonic()
            out = fn(s, rt)
            out["budget"], out["run_id"] = rt.budget.snapshot(), rt.ctx.run_id
            self.svc.activity.record(rt.ctx.run_id, name, None, "ok", t)
            return {"s": out}
        return node

    def _lock(self, send_id):
        return self._locks.setdefault(send_id, threading.Lock())

    def _config(self, send_id):
        return {"configurable": {"thread_id": "thr_" + send_id}}

    def state(self, send_id: str) -> dict:
        return dict(self.graph.get_state(self._config(send_id)).values.get("s", {}))

    def _enter(self, send_id, trigger_id, locale_hint="en"):
        run = self.svc.bridge.start_or_resume(send_id, trigger_id)  # kill switch is read here
        ctx = verify(run["context_token"], self.svc.public_key, expect_send=send_id)
        prior = self.state(send_id)
        budget = Budget.restore(self.spec.limits, prior.get("budget", {}))
        rt = Runtime(self.spec, self.svc, ctx, budget, ctx.locale or locale_hint, self.tool_log.setdefault(send_id, []))  # locale comes from the token
        self._rt[send_id] = rt
        return rt, prior

    def _drive(self, send_id, rt, payload):
        cfg = self._config(send_id)
        try:
            self.graph.invoke(payload, cfg)
        except BudgetExceeded as e:
            self._limit(send_id, rt, e.limit)
        return rt

    def _limit(self, send_id, rt, limit):
        """Finalize stored observations with the limit reason: the graph's route sends a state with `limit` set to its
        `limit` node, which finalizes only what was observed."""
        s = self.state(send_id)
        s["limit"] = limit
        rt.budget.allow_closing()  # the closing calls (finalize, handoff) must still fit after a limit is hit
        self.graph.invoke({"s": s}, self._config(send_id))

    def start(self, send_id: str, trigger_id: str, locale: str = "en") -> Runtime:
        with self._lock(send_id):
            try:
                rt, prior = self._enter(send_id, trigger_id, locale)
            except RunEnded as e:
                return self._ended(send_id, None, e.reason)
            if prior.get("phase"):  # duplicate trigger: the run already exists
                return rt
            try:
                return self._drive(send_id, rt, {"s": {"send_id": send_id, "locale": rt.locale, "phase": "start", "seen": []}})
            except RunEnded as e:
                return self._ended(send_id, rt, e.reason)

    def resume(self, send_id: str, trigger_id: str) -> Runtime:
        """Continue after a crash at the next node of the saved checkpoint."""
        with self._lock(send_id):
            rt, _ = self._enter(send_id, trigger_id)
            try:
                return self._drive(send_id, rt, None)
            except RunEnded as e:
                return self._ended(send_id, rt, e.reason)

    def reply(self, send_id: str, event: dict) -> Runtime | None:
        """event: {message_id, sequence, reply_to, question_id, text}. Replies are processed once each, in sequence."""
        with self._lock(send_id):
            q = self._pending.setdefault(send_id, [])
            heapq.heappush(q, (event["sequence"], event["message_id"], event))
            last = None
            while q:
                _, mid, ev = heapq.heappop(q)
                prior = self.state(send_id)
                if mid in prior.get("seen", []) or prior.get("phase") in (None, "done", "form"):
                    continue
                try:
                    rt, prior = self._enter(send_id, "reply-" + mid)
                except RunEnded as e:
                    self._ended(send_id, None, e.reason)
                    break
                try:
                    rt.budget.count_customer_message()
                    late = ev["sequence"] < prior.get("last_seq", 0)  # arrived after a later reply was handled: kept, but flagged
                    ev = {**ev, "late": late}
                    last = self._drive(send_id, rt, {"s": {**prior, "incoming": ev, "phase": "got_reply",
                                                          "last_seq": max(prior.get("last_seq", 0), ev["sequence"])}})
                except BudgetExceeded as e:
                    self._limit(send_id, rt, e.limit)
                except RunEnded as e:
                    self._ended(send_id, rt, e.reason)
                    break
            return last

    def _ended(self, send_id, rt, reason):
        """Kill switch, bad token or model failure: tell the customer once where it applies, report to Go, stop."""
        s = self.state(send_id)
        if reason == "bad_token":
            return rt
        run_id = (rt.ctx.run_id if rt else s.get("run_id"))
        if reason == "kill_switch" and run_id and s.get("send_id"):
            try:
                self.svc.bridge.publish("thr_" + send_id, run_id, self.spec.team_message(s.get("locale", "en")), f"ss:{send_id}:killswitch")
            except Exception:
                pass
        if run_id:
            self.svc.bridge.report_failure(run_id, reason)
        if s:
            s["phase"], s["ended"] = "form", reason  # the graph's route ends any state with `ended` set
            self.graph.update_state(self._config(send_id), {"s": s}, as_node=self.spec.entry)
        return rt


def build(spec: AgentSpec, svc: Services, nodes: dict, route: Callable[[str, dict], str]) -> Agent:
    return Agent(spec, svc, nodes, route)
