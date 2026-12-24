"""mcp-customer stand-in: the tool registry comes from api/mcp/tools/*.json, scope is checked here, and calls go to the
Go internal API with the run token (REQ-SSA-001, REQ-SSM-008). The model never sees this client."""
import json
import time
from pathlib import Path

import httpx

from .errors import ToolRefused
from .context import Context

TOOLS_DIR = Path(__file__).resolve().parents[5] / "api/mcp/tools"


def load_registry(directory: Path = TOOLS_DIR) -> dict:
    reg = {}
    for f in sorted(directory.glob("*.json")):
        d = json.loads(f.read_text())
        reg[d["title"]] = {"method": d["x-marai"]["backed_by"]["method"], "path": d["x-marai"]["backed_by"]["path"], "schema": d["input"]}
    return reg


class ToolClient:
    def __init__(self, base_url: str, ctx: Context, allowed: tuple, budget, activity, node_name=lambda: "tool", registry=None, http=None, calls=None):
        self.base, self.ctx, self.allowed, self.budget, self.activity = base_url.rstrip("/"), ctx, set(allowed), budget, activity
        self.registry = registry or load_registry()
        self.http = http or httpx.Client(timeout=5)
        self.node_name = node_name
        self.calls: list = calls if calls is not None else []  # tool, time, result code only; for the eval run record

    def call(self, name: str, args: dict) -> dict:
        started = time.monotonic()
        # Scope first: both the graph spec and the token must allow it, and the tool must exist.
        if name not in self.allowed or name not in self.registry or name not in self.ctx.tools:
            self.activity.record(self.ctx.run_id, self.node_name(), name, "refused_scope", started)
            raise ToolRefused(name, "not_allowed")
        spec = self.registry[name]
        props = spec["schema"].get("properties", {})
        extra = set(args) - set(props)
        if extra:
            raise ToolRefused(name, "invalid_input")
        self.budget.count_tool()
        body = dict(args)
        path = spec["path"]
        if "{send_id}" in path:
            path = path.replace("{send_id}", body.pop("send_id"))
        headers = {"X-Marai-Context": self.ctx.token}
        if "idempotency_key" in body:
            headers["Idempotency-Key"] = body.pop("idempotency_key")
        if spec["method"] == "GET":
            r = self.http.get(self.base + path, params=body, headers=headers)
        else:
            r = self.http.post(self.base + path, json=body, headers=headers)
        at = time.time()
        if r.status_code >= 400:
            code = r.json().get("code", "upstream_unavailable") if r.headers.get("content-type", "").startswith("application/json") else "upstream_unavailable"
            self.calls.append({"tool": name, "at": at, "code": code})
            self.activity.record(self.ctx.run_id, self.node_name(), name, code, started)
            raise ToolRefused(name, code, r.status_code)
        self.calls.append({"tool": name, "at": at, "code": "ok"})
        self.activity.record(self.ctx.run_id, self.node_name(), name, "ok", started)
        return r.json()
