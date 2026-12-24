"""Start the Go stand-in once per test class and drive it as a lab admin, customer and officer would."""
import os
import shutil
import subprocess
import tempfile
import time
import base64
from pathlib import Path

import httpx

ROOT = Path(__file__).resolve().parents[3]
ORIGIN = "http://localhost:3000"
SERVICE_TOKEN = "runtime-test-token"
SEED = bytes(range(32))


class StandIn:
    def __init__(self, port: int):
        self.port, self.tmp = port, tempfile.mkdtemp()
        self.url = f"http://127.0.0.1:{port}"
        exe = os.path.join(self.tmp, "standin")
        subprocess.run(["go", "build", "-o", exe, "./cmd/standin"], cwd=ROOT / "backend", check=True)
        env = dict(os.environ, ADDR=f"127.0.0.1:{port}", AGENTBRIDGE_SERVICE_TOKEN=SERVICE_TOKEN, LAB_ORIGIN=ORIGIN, PACK_ROOT=str(ROOT),
                   CONTEXT_TOKEN_SEED=base64.b64encode(SEED).decode())
        self.proc = subprocess.Popen([exe], env=env, stderr=subprocess.DEVNULL)
        for _ in range(50):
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

    def session(self, body: dict) -> "Session":
        c = httpx.Client(base_url=self.url, headers={"Origin": ORIGIN})
        r = c.post("/v1/lab/login", json=body)
        r.raise_for_status()
        c.headers["X-CSRF-Token"] = r.json()["csrf_token"]
        return Session(c)

    def scenario(self, case_id: str, persona: str) -> "Session":
        self.session({"role": "lab_admin", "staff_id": "stf_admin"}).post("/v1/lab/scenarios/setup", {"case_id": case_id})
        return self.session({"role": "customer", "persona_id": persona})

    def outbox(self, after: int = 0) -> list:
        return httpx.get(f"{self.url}/standin/v1/outbox", params={"after": after}).json()["events"]


class Session:
    _n = 0

    def __init__(self, c):
        self.c = c

    def post(self, path, body=None, **kw):
        Session._n += 1
        r = self.c.post(path, json=body, headers={"Idempotency-Key": f"py-key-{Session._n:010d}-xxxx"}, **kw)
        return r

    def get(self, path, **kw):
        return self.c.get(path, **kw)

    def put(self, path, body):
        return self.c.put(path, json=body)
