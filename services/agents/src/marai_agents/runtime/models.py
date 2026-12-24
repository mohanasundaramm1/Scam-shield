"""Model router. `MODEL_MODE` picks mock (default), bedrock or anthropic. The mock replays recorded responses by
case ID, task and turn, and fails loudly on a prompt it has no recording for (fakes section 2)."""
import hashlib
import json
import os

from .errors import RunEnded

ROUTES = {"classify": "haiku", "scan_short": "haiku", "scan_long": "sonnet"}  # explanation and questions are templated
MODEL_IDS = {"haiku": "claude-haiku-5-5", "sonnet": "claude-sonnet-5-5"}


class ModelUnavailable(Exception):
    """Timeout or provider error. The router retries once, then the run ends with `model_unavailable`."""


class MockMiss(Exception):
    """No recording for this call. Never retried and never guessed."""


class MockModel:
    def __init__(self, script: dict):
        self.script, self.case_id, self.fail_next, self.calls = script, None, 0, []

    def set_case(self, case_id: str):
        self.case_id = case_id

    def complete(self, route: str, task: str, key: str, prompt: str) -> dict:
        self.calls.append((task, key))
        if self.fail_next > 0:
            self.fail_next -= 1
            raise ModelUnavailable("scripted outage")
        k = f"{self.case_id}|{task.split('_')[0]}|{key}"  # scan_short and scan_long share one recording
        if k not in self.script:
            raise MockMiss(f"no recorded response for {k}")
        return self.script[k]


# $ per million tokens (input, output). From the published price table cached 2026-11-03; check the Console for current prices.
PRICES = {"claude-haiku-5-5": (0.10, 0.50), "claude-sonnet-5-5": (2.00, 10.00)}

CLASSIFY_SCHEMA = {"type": "object", "properties": {"class": {"type": "string", "enum": ["yes", "no", "unclear"]}},
                   "required": ["class"], "additionalProperties": False}
SCAN_SCHEMA = {"type": "object", "properties": {"signals": {"type": "array", "items": {"type": "object", "properties": {
    "code": {"type": "string"}, "quote": {"type": "string"}}, "required": ["code", "quote"], "additionalProperties": False}}},
    "required": ["signals"], "additionalProperties": False}
JUDGE_SCHEMA = {"type": "object", "properties": {"pass": {"type": "boolean"}, "reason": {"type": "string"}},
                "required": ["pass", "reason"], "additionalProperties": False}
SCHEMAS = {"classify": CLASSIFY_SCHEMA, "scan": SCAN_SCHEMA}


class Usage:
    """Token and dollar tally per model. The cost is an estimate from the price table above."""

    def __init__(self):
        self.tokens = {}  # model -> [input, output, calls]

    def add(self, model, usage):
        row = self.tokens.setdefault(model, [0, 0, 0])
        row[0] += getattr(usage, "input_tokens", 0) or 0
        row[1] += getattr(usage, "output_tokens", 0) or 0
        row[2] += 1

    def usd(self) -> float:
        return sum(i * PRICES[m][0] / 1e6 + o * PRICES[m][1] / 1e6 for m, (i, o, _) in self.tokens.items())

    def report(self) -> str:
        parts = [f"{m}: {c} calls, {i} in / {o} out" for m, (i, o, c) in self.tokens.items()]
        return f"{'; '.join(parts) or 'no calls'}; estimated cost ${self.usd():.4f}"


class RealModel:
    """Anthropic API. Credentials come from the SDK's own lookup (`ant auth login` or ANTHROPIC_API_KEY); the key is never
    read, logged or stored here. Output is constrained to a JSON schema. Effort is low: these are tiny classification
    jobs. A refusal or any provider error is ModelUnavailable, so the run ends through the form (fail closed)."""

    def __init__(self, mode: str, client=None):
        if mode != "anthropic":
            raise NotImplementedError(f"MODEL_MODE={mode} is not wired (Bedrock comes later)")
        self.mode, self._client, self.usage = mode, client, Usage()

    @property
    def client(self):
        if self._client is None:
            import anthropic
            self._client = anthropic.Anthropic()
        return self._client

    def _call(self, model: str, system: str | None, user: str, schema: dict, max_tokens: int = 1024) -> dict:
        import anthropic
        kw = {"system": system} if system else {}
        try:
            r = self.client.messages.create(model=model, max_tokens=max_tokens, messages=[{"role": "user", "content": user}],
                                            output_config={"effort": "low", "format": {"type": "json_schema", "schema": schema}}, **kw)
        except (anthropic.APIConnectionError, anthropic.RateLimitError, anthropic.InternalServerError) as e:
            raise ModelUnavailable(type(e).__name__) from e
        except anthropic.APIStatusError as e:  # bad request, auth, permission: retrying cannot help, and it must be visible
            raise ModelUnavailable(f"{type(e).__name__} {e.status_code}") from e
        self.usage.add(model, r.usage)
        if r.stop_reason in ("refusal", "max_tokens"):
            raise ModelUnavailable(f"stop_reason {r.stop_reason}")
        text = next((b.text for b in r.content if b.type == "text"), "")
        try:
            out = json.loads(text)
        except ValueError as e:
            raise ModelUnavailable("unreadable model output") from e
        if not isinstance(out, dict):
            raise ModelUnavailable("unreadable model output")
        return out

    def complete(self, route: str, task: str, key: str, prompt: str) -> dict:
        schema = SCHEMAS[task.split("_")[0]]
        return self._call(MODEL_IDS[route], None, prompt, schema)

    def judge(self, system: str, user: str) -> str:
        """Backend for judges.py: returns the JSON text of {"pass", "reason"}."""
        return json.dumps(self._call(MODEL_IDS["sonnet"], system, user, JUDGE_SCHEMA, 512))


class Router:
    def __init__(self, backend, activity=None):
        self.backend, self.activity = backend, activity

    @classmethod
    def from_env(cls, mock_script: dict | None = None, activity=None):
        mode = os.environ.get("MODEL_MODE", "mock")
        if mode == "mock":
            return cls(MockModel(mock_script or {}), activity)
        if mode in ("anthropic", "bedrock"):
            return cls(RealModel(mode), activity)
        raise ValueError(f"unknown MODEL_MODE {mode}")

    def complete(self, task: str, key: str, prompt: str, budget=None) -> dict:
        if budget is not None:
            budget.check_tokens(len(prompt) // 4)  # rough estimate; the real router uses provider counts
        route = ROUTES[task]
        for attempt in (1, 2):  # three seconds per call is enforced by the real client; one retry
            try:
                return self.backend.complete(route, task, key, prompt)
            except ModelUnavailable:
                if attempt == 2:
                    raise RunEnded("model_unavailable")


def prompt_hash(prompt: str) -> str:
    return hashlib.sha256(prompt.encode()).hexdigest()[:12]
