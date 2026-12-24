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


class RealModel:
    """Anthropic API or Bedrock. Wired in the real-model task; the key is read from the git-ignored .env and never logged."""

    def __init__(self, mode: str):
        self.mode = mode

    def complete(self, route, task, key, prompt):
        raise NotImplementedError(f"MODEL_MODE={self.mode} is wired in the real-model task")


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
