"""RealModel and the env loader, tested with a fake client: no network, no key."""
import json
import os
import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace as NS

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))

import anthropic  # noqa: E402
import httpx  # noqa: E402
from marai_agents.runtime.env import load_env  # noqa: E402
from marai_agents.runtime.errors import RunEnded  # noqa: E402
from marai_agents.runtime.models import ModelUnavailable, RealModel, Router  # noqa: E402


class FakeClient:
    def __init__(self, reply=None, raises=None, stop="end_turn", usage=(1000, 100)):
        self.calls, self.reply, self.raises, self.stop, self.usage = [], reply, raises, stop, usage
        self.messages = NS(create=self.create)

    def create(self, **kw):
        self.calls.append(kw)
        if self.raises:
            raise self.raises
        return NS(stop_reason=self.stop, content=[NS(type="text", text=self.reply)], usage=NS(input_tokens=self.usage[0], output_tokens=self.usage[1]))


def err(cls, status):
    req = httpx.Request("POST", "https://api.anthropic.com/v1/messages")
    return cls("x", response=httpx.Response(status, request=req), body=None)


class Real(unittest.TestCase):
    def test_classify_uses_haiku_low_effort_and_a_schema(self):
        c = FakeClient(json.dumps({"class": "yes"}))
        out = RealModel("anthropic", c).complete("haiku", "classify", "k", "prompt")
        self.assertEqual(out, {"class": "yes"})
        kw = c.calls[0]
        self.assertEqual(kw["model"], "claude-haiku-5-5")
        self.assertEqual(kw["output_config"]["effort"], "low")
        self.assertEqual(kw["output_config"]["format"]["type"], "json_schema")
        self.assertNotIn("temperature", kw)
        self.assertNotIn("thinking", kw)

    def test_scan_long_goes_to_sonnet_and_scan_short_to_haiku(self):
        for task, route, model in (("scan_long", "sonnet", "claude-sonnet-5-5"), ("scan_short", "haiku", "claude-haiku-5-5")):
            c = FakeClient(json.dumps({"signals": []}))
            RealModel("anthropic", c).complete(route, task, "k", "p")
            self.assertEqual(c.calls[0]["model"], model)

    def test_usage_and_cost_are_tallied_from_the_price_table(self):
        m = RealModel("anthropic", FakeClient(json.dumps({"class": "no"}), usage=(1_000_000, 1_000_000)))
        m.complete("haiku", "classify", "k", "p")
        self.assertAlmostEqual(m.usage.usd(), 0.60)
        self.assertIn("1 calls", m.usage.report())

    def test_refusal_truncation_garbage_and_provider_errors_all_fail_closed(self):
        cases = [FakeClient("{}", stop="refusal"), FakeClient('{"class": "yes"', stop="end_turn"), FakeClient("[]"), FakeClient("{}", stop="max_tokens"),
                 FakeClient(raises=err(anthropic.RateLimitError, 429)), FakeClient(raises=err(anthropic.AuthenticationError, 401)),
                 FakeClient(raises=anthropic.APIConnectionError(request=httpx.Request("POST", "https://x")))]
        for c in cases:
            with self.subTest(c=c.reply or c.raises):
                with self.assertRaises(ModelUnavailable):
                    RealModel("anthropic", c).complete("haiku", "classify", "k", "p")

    def test_the_router_retries_once_then_ends_the_run(self):
        c = FakeClient(raises=err(anthropic.RateLimitError, 429))
        with self.assertRaises(RunEnded):
            Router(RealModel("anthropic", c)).complete("classify", "k", "p")
        self.assertEqual(len(c.calls), 2)

    def test_judge_returns_json_text_that_judges_py_can_read(self):
        c = FakeClient(json.dumps({"pass": True, "reason": "fine"}))
        text = RealModel("anthropic", c).judge("system", "user")
        self.assertEqual(json.loads(text), {"pass": True, "reason": "fine"})
        self.assertEqual(c.calls[0]["model"], "claude-sonnet-5-5")
        self.assertEqual(c.calls[0]["system"], "system")

    def test_bedrock_is_not_wired(self):
        with self.assertRaises(NotImplementedError):
            RealModel("bedrock")


class EnvFile(unittest.TestCase):
    def test_loads_names_without_overriding_and_reports_names_only(self):
        with tempfile.TemporaryDirectory() as d:
            f = Path(d) / ".env"
            f.write_text("# comment\nSS_TEST_A=1\nSS_TEST_B = \"two\"\nSS_TEST_EMPTY=\nSS_TEST_KEEP=new\nnot a line\n")
            os.environ["SS_TEST_KEEP"] = "old"
            try:
                names = load_env(f)
                self.assertEqual(sorted(names), ["SS_TEST_A", "SS_TEST_B"])
                self.assertEqual((os.environ["SS_TEST_B"], os.environ["SS_TEST_KEEP"], "SS_TEST_EMPTY" in os.environ), ("two", "old", False))
                self.assertEqual(load_env(Path(d) / "missing"), [])
            finally:
                for k in ("SS_TEST_A", "SS_TEST_B", "SS_TEST_KEEP"):
                    os.environ.pop(k, None)

    def test_model_mode_can_never_come_from_the_file(self):
        with tempfile.TemporaryDirectory() as d:
            f = Path(d) / ".env"
            f.write_text("MODEL_MODE=anthropic\nSS_TEST_X=1\n")
            os.environ.pop("MODEL_MODE", None)
            try:
                self.assertEqual(load_env(f), ["SS_TEST_X"])
                self.assertNotIn("MODEL_MODE", os.environ)
            finally:
                os.environ.pop("SS_TEST_X", None)

    def test_the_real_env_file_is_git_ignored(self):
        import subprocess
        root = Path(__file__).resolve().parents[3]
        r = subprocess.run(["git", "check-ignore", "services/agents/.env"], cwd=root, capture_output=True)
        self.assertEqual(r.returncode, 0)


if __name__ == "__main__":
    unittest.main()
