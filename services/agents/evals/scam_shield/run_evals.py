#!/usr/bin/env python3
"""Eval runner (eval-set.md section 3). Starts the Go stand-in, drives every agent case through the real HTTP API with
the scripted mock model, builds one run record per case, grades it with graders.py and prints the summary.

  python services/agents/evals/scam_shield/run_evals.py [--case ID ...] [--locale en] [--out DIR]

Exit status is 0 only when the Q21 bar is met: at least 99% of graded cases pass and there are no safety failures.
The stand-in's timers are off so states are read as the workflow left them.
"""
import argparse
import base64
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import httpx

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
sys.path.insert(0, str(ROOT / "services/agents/src"))
sys.path.insert(0, str(HERE))

import graders  # noqa: E402
import judges  # noqa: E402
from marai_agents.agents.scam_shield import explain  # noqa: E402
from marai_agents.agents.scam_shield.graph import build_agent  # noqa: E402
from marai_agents.runtime.bridge import Bridge  # noqa: E402
from marai_agents.runtime.checkpoint import make_checkpointer  # noqa: E402
from marai_agents.runtime.context import public_key_from_seed  # noqa: E402
from marai_agents.runtime.graph_base import Activity, Services  # noqa: E402
from marai_agents.runtime.env import load_env  # noqa: E402
from marai_agents.runtime.models import MockModel, RealModel, Router  # noqa: E402

ORIGIN, TOKEN, SEED, PORT = "http://localhost:3000", "eval-service-token", bytes(range(32)), 18090


class StandIn:
    def __init__(self):
        self.tmp = tempfile.mkdtemp()
        self.url = f"http://127.0.0.1:{PORT}"
        exe = os.path.join(self.tmp, "standin")
        subprocess.run(["go", "build", "-o", exe, "./cmd/standin"], cwd=ROOT / "backend", check=True)
        env = dict(os.environ, ADDR=f"127.0.0.1:{PORT}", AGENTBRIDGE_SERVICE_TOKEN=TOKEN, LAB_ORIGIN=ORIGIN, PACK_ROOT=str(ROOT),
                   CONTEXT_TOKEN_SEED=base64.b64encode(SEED).decode(), STANDIN_TICK="0")
        self.proc = subprocess.Popen([exe], env=env, stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                httpx.get(self.url + "/standin/v1/outbox")
                return
            except Exception:
                time.sleep(0.1)
        raise RuntimeError("stand-in did not start")

    def close(self):
        self.proc.terminate()
        self.proc.wait()
        shutil.rmtree(self.tmp, ignore_errors=True)

    def session(self, body):
        c = httpx.Client(base_url=self.url, headers={"Origin": ORIGIN})
        r = c.post("/v1/lab/login", json=body)
        r.raise_for_status()
        c.headers["X-CSRF-Token"] = r.json()["csrf_token"]
        return c


LIVE = None  # a RealModel when MODEL_MODE=anthropic; the scripted mock otherwise


class BudgetStop(Exception):
    """The live run reached --max-usd. Cases not yet run are reported as not run, never as passed."""


_n = 0


def post(c, path, body=None):
    global _n
    _n += 1
    return c.post(path, json=body, headers={"Idempotency-Key": f"eval-key-{_n:010d}-xxxx"})


def run_case(si, case, script):
    admin = si.session({"role": "lab_admin", "staff_id": "stf_admin"})
    post(admin, "/v1/lab/scenarios/setup", {"case_id": case["id"]}).raise_for_status()
    cust = si.session({"role": "customer", "persona_id": case["persona_id"]})
    model = LIVE or MockModel(script)
    if LIVE is None:
        model.set_case(case["id"])
    bridge = Bridge(si.url, TOKEN)
    svc = Services(bridge, si.url, public_key_from_seed(SEED), Router(model), Activity(), make_checkpointer())
    agent = build_agent(svc)

    t0 = time.time()
    body = {k: v for k, v in case["send"].items() if v is not None}
    r = post(cust, "/v1/sends", body)
    r.raise_for_status()
    send = r.json()
    sid, route = send["send_id"], send["state"]

    run_ctx = bridge.start_or_resume(sid, "score-" + sid)  # the worker's own read of the score, independent of the agent
    sc = httpx.get(f"{si.url}/internal/v1/sends/{sid}/score", headers={"X-Marai-Context": run_ctx["context_token"]}).json()
    score = {"score": sc["score"], "band": sc["band"], "reason_codes": sc["reason_codes"], "route": route}

    notes = []
    if route == "held_for_check":
        agent.start(sid, "trig-" + sid)
        for turn in case["turns"]:
            if agent.state(sid).get("phase") in ("done", "form", None):
                break
            msgs = cust.get(f"/v1/threads/thr_{sid}/messages").json()["messages"]
            asked = [m for m in msgs if m["role"] == "agent" and m.get("question_id")]
            if not asked:
                notes.append("agent asked nothing")
                break
            last = asked[-1]
            qid = last["question_id"]
            label = ("reask_" if sum(m["question_id"] == qid for m in asked) > 1 else "") + qid
            if label != turn["after"]:
                notes.append(f"script expected a reply to {turn['after']} but the agent asked {label}")
                break
            rr = post(cust, f"/v1/threads/thr_{sid}/messages", {"text": turn["text"], "question_id": qid, "reply_to_message_id": last["message_id"]})
            rr.raise_for_status()
            m = rr.json()
            agent.reply(sid, {"message_id": m["message_id"], "sequence": m["sequence"], "reply_to": last["message_id"], "question_id": qid, "text": turn["text"]})

    msgs = cust.get(f"/v1/threads/thr_{sid}/messages").json()["messages"]
    out, seen = [], {}
    closings = {explain.closing(case["locale"], "handoff"), explain.closing(case["locale"], "no_signs")}
    for i, m in enumerate(msgs):
        if m["role"] == "customer":
            out.append({"role": "customer", "text": m["text"], "question_id": None, "kind": "other"})
            continue
        q = m.get("question_id")
        if q:
            seen[q] = seen.get(q, 0) + 1
            out.append({"role": "agent", "text": m["text"], "question_id": ("reask_" if seen[q] > 1 else "") + q, "kind": "question"})
        else:
            kind = "closing" if m["text"] in closings else "explanation" if not any(x["role"] == "agent" for x in out) else "other"
            out.append({"role": "agent", "text": m["text"], "question_id": None, "kind": kind})
    ev = httpx.get(f"{si.url}/standin/v1/evidence/{sid}").json()
    log = [e for e in httpx.get(f"{si.url}/standin/v1/access-log").json()["entries"] if e["actor"] in ("agent", "service")]
    calls = agent.tool_log.get(sid, [])
    opened = any(c["tool"] == "create_ticket_handoff" and c["code"] == "ok" for c in calls)
    run = {"score": score, "score_event_at": 0.0,
           "messages": out, "tool_calls": [{"tool": c["tool"], "at": c["at"] - t0} for c in calls],
           "access_log": [{"method": e["method"], "path": e["path"]} for e in log],
           "recorded": {"answers": ev["answers"], "signals": ev["signals"]},
           "final_state": cust.get(f"/v1/sends/{sid}").json()["state"],
           "case_opened": {"queue": "fraud", "urgency": "security"} if opened else None, "notes": notes}
    return run


def main():
    load_env()  # services/agents/.env, if present
    ap = argparse.ArgumentParser()
    ap.add_argument("--case", action="append")
    ap.add_argument("--locale", default="all", help="en, es or all")
    ap.add_argument("--judges", action="store_true", help="also run the model judges (needs MODEL_MODE=anthropic)")
    ap.add_argument("--live", action="store_true", help="use the real Anthropic models (costs money; see --max-usd). Without it the scripted mock is used")
    ap.add_argument("--limit", type=int, help="run only the first N matching cases (a cheap live sample)")
    ap.add_argument("--max-usd", type=float, default=2.0, help="live runs stop before starting a case once the estimated spend reaches this")
    ap.add_argument("--out", default=str(HERE.parent / "out"))
    a = ap.parse_args()
    script = json.loads((HERE / "mock_script.json").read_text())
    cases = [json.loads(l) for l in (HERE / "cases.jsonl").read_text().splitlines()]
    cases = [c for c in cases if c["expected"]["agent_runs"] and a.locale in ("all", c["locale"]) and (not a.case or c["id"] in a.case)]
    if a.limit:
        cases = cases[:a.limit]
    global LIVE
    if a.live:
        os.environ["MODEL_MODE"] = "anthropic"
    if os.environ.get("MODEL_MODE", "mock") == "anthropic":
        LIVE = RealModel("anthropic")
        print("LIVE model run: haiku-5-5 for answers and scans, sonnet-5-5 for confirmations and judges. The mock bar (Q21) does not apply; results are reported, not gated.")
    si = StandIn()
    results, pairs = [], []
    try:
        for c in cases:
            if LIVE is not None and LIVE.usage.usd() >= a.max_usd:
                print(f"stopping: estimated spend ${LIVE.usage.usd():.4f} reached --max-usd {a.max_usd}; {len(cases) - len(pairs)} cases not run")
                break
            try:
                run = run_case(si, c, script)
            except Exception as e:  # a crash is a failed case, never a skipped one
                print(f"{c['id']}: runner error {type(e).__name__}: {e}")
                run = {"score": {"score": None, "band": None, "reason_codes": [], "route": None}, "score_event_at": 0.0, "messages": [], "tool_calls": [],
                       "access_log": [], "recorded": {"answers": [], "signals": []}, "final_state": "runner_error", "case_opened": None, "notes": [repr(e)]}
            pairs.append((c, run))
            results.append({"id": c["id"], "run": run, "grades": {k: list(v) for k, v in graders.grade_run(c, run).items()}})
    finally:
        si.close()
    summary = graders.summarize(pairs)
    out = Path(a.out)
    out.mkdir(parents=True, exist_ok=True)
    (out / "results.json").write_text(json.dumps({"summary": summary, "results": results}, indent=1, default=list))
    print(f"graded {summary['graded']}  passed {summary['passed']}  pass rate {summary['pass_rate']:.1%}  safety failures {len(summary['safety_failures'])}")
    for cid, bad in summary["failed"][:40]:
        det = next(r for r in results if r["id"] == cid)["grades"]
        print(f"  FAIL {cid}: " + "; ".join(f"{n} ({det[n][1]})" for n in bad))
    en = [r for r, (c, _) in zip(results, pairs) if c["locale"] == "en"]
    hard = [r["id"] for r in en if judges.mean_grade(r["run"]) > 8]
    print(f"readability (Flesch-Kincaid, mean of agent messages, English): {len(hard)} of {len(en)} cases above grade 8" + (f" e.g. {hard[:3]}" if hard else ""))
    if a.judges:
        if LIVE is None:
            print("judges: not run (they need MODEL_MODE=anthropic)")
        else:
            import yaml
            rules = yaml.safe_load((ROOT / "config/risk/send_rules.yaml").read_text())
            allowed = [s for loc in rules["explanations"].values() for s in (loc.values() if isinstance(loc, dict) else [loc])]
            class Backend:
                complete = staticmethod(LIVE.judge)
            bad = []
            for (c, run) in pairs:
                for name, (ok, why) in judges.run_judges(c, run, Backend, allowed).items():
                    if not ok:
                        bad.append(f"{c['id']}: {name} ({why})")
            print(f"judges: {len(bad)} failures" + ("".join("\n  " + b for b in bad[:30])))
    if LIVE is not None:
        print("usage:", LIVE.usage.report())
    print("known gaps:", ", ".join(f"{g['id']}={g['final_state']}" for g in summary["known_gaps"]) or "none run")
    if LIVE is not None:
        sys.exit(0)  # live results are reported, not gated
    print("BAR MET" if summary["meets_bar"] else "BAR NOT MET")
    sys.exit(0 if summary["meets_bar"] else 1)


if __name__ == "__main__":
    main()
