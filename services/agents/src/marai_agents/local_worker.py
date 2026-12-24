"""Local agent worker for the lab (test double for `agents-worker` and `agents-api`).

The real platform starts the agent from the score event and resumes it on each customer reply. This process does the same
against the Go stand-in: it polls the stand-in's event outbox, starts the scam-shield agent for each send that needs a
check, and feeds it every customer reply. It uses the scripted mock model, so it only knows the replies recorded for the
eval case the lab last set up, and it answers by question, not by the words typed: the recorded classification for
Q3 is used whatever the customer writes there (the text itself is still stored verbatim). With no scenario set up it has no
recording at all, fails closed, and the customer gets the form.

  AGENTBRIDGE_SERVICE_TOKEN=... CONTEXT_TOKEN_SEED=... STANDIN_URL=http://127.0.0.1:8081 python -m marai_agents.local_worker
"""
import base64
import json
import logging
import os
import time
from pathlib import Path

import httpx

from marai_agents.agents.scam_shield.graph import build_agent
from marai_agents.runtime.bridge import Bridge
from marai_agents.runtime.checkpoint import make_checkpointer
from marai_agents.runtime.context import public_key_from_seed
from marai_agents.runtime.graph_base import Activity, Services
from marai_agents.runtime.env import load_env
from marai_agents.runtime.models import MockModel, RealModel, Router

log = logging.getLogger("local_worker")
DEFAULT_SCRIPT = Path(__file__).resolve().parents[2] / "evals/scam_shield/mock_script.json"


class Worker:
    def __init__(self, url: str, token: str, seed: bytes, script: dict):
        self.url, self.token, self.seed, self.script = url.rstrip("/"), token, seed, script
        self.http = httpx.Client(timeout=10)
        self._fresh(None, None)

    def _fresh(self, case_id, epoch):
        """New agent, new checkpoints: after a lab reset or a different scenario, old thread state must not leak in."""
        self.case_id, self.epoch, self.after, self.processed = case_id, epoch, 0, set()
        if os.environ.get("MODEL_MODE", "mock") == "anthropic":
            self.model = self.model if isinstance(getattr(self, "model", None), RealModel) else RealModel("anthropic")  # keep the usage tally across resets
        else:
            self.model = MockModel(self.script)
            self.model.set_case(case_id)
        self.bridge = Bridge(self.url, self.token)
        svc = Services(self.bridge, self.url, public_key_from_seed(self.seed), Router(self.model), Activity(), make_checkpointer())
        self.agent = build_agent(svc)

    def _events(self):
        return self.http.get(f"{self.url}/standin/v1/outbox", params={"after": self.after}).json()["events"]

    def poll_once(self) -> int:
        """Handle every new event once. Returns how many were handled."""
        sc = self.http.get(f"{self.url}/standin/v1/scenario").json()
        case_id, epoch = sc["case_id"] or None, sc["epoch"]
        if case_id != self.case_id or epoch != self.epoch:  # a new scenario, or the lab world was rebuilt
            self._fresh(case_id, epoch)
        n = 0
        for e in self._events():
            self.after = max(self.after, e["seq"])
            try:
                n += self._handle(e)
            except Exception:  # one bad event must not stop the worker
                log.exception("event %s %s failed", e["seq"], e["type"])
                self._fail_closed(e)
        return n

    def _handle(self, e) -> int:
        sid, d = e["send_id"], e["data"]
        if e["type"] == "risk.send_scored.v1" and d.get("state") == "held_for_check" and ("start", sid) not in self.processed:
            self.processed.add(("start", sid))
            self.agent.start(sid, "trig-" + sid)
            return 1
        if e["type"] == "thread.customer_message":
            self.agent.reply(sid, {"message_id": d["message_id"], "sequence": d["sequence"], "reply_to": d["reply_to"],
                                   "question_id": d["question_id"], "text": d["text"]})
            return 1
        return 0

    def _fail_closed(self, e):
        """The mock has no recording for this input (or something broke): report a model failure so Go offers the form."""
        sid = e["send_id"]
        rt = self.agent._rt.get(sid)
        if rt is not None:
            try:
                self.agent._ended(sid, rt, "model_unavailable")
            except Exception:
                log.exception("could not report the failure for %s", sid)


def main():
    load_env()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s")
    logging.getLogger("httpx").setLevel(logging.WARNING)  # one line per poll is noise
    w = Worker(os.environ.get("STANDIN_URL", "http://127.0.0.1:8081"), os.environ["AGENTBRIDGE_SERVICE_TOKEN"],
               base64.b64decode(os.environ["CONTEXT_TOKEN_SEED"]), json.loads(Path(os.environ.get("MOCK_SCRIPT", DEFAULT_SCRIPT)).read_text()))
    log.info("local agent worker polling %s (%s)", w.url, "LIVE Anthropic models" if os.environ.get("MODEL_MODE") == "anthropic" else "mock model, scripted replies only")
    while True:
        try:
            if w.poll_once() and isinstance(w.model, RealModel):
                log.info("model usage so far: %s", w.model.usage.report())
        except httpx.HTTPError as e:
            log.warning("stand-in not reachable: %s", e)
        time.sleep(0.3)


if __name__ == "__main__":
    main()
