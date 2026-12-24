"""The local worker drives the agent from the stand-in's events, as the browser-facing lab will use it."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "evals/scam_shield"))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))

import run_evals as ev  # noqa: E402
from marai_agents.local_worker import Worker  # noqa: E402

ROOT = ev.ROOT
CASES = {json.loads(l)["id"]: json.loads(l) for l in (ROOT / "services/agents/evals/scam_shield/cases.jsonl").read_text().splitlines()}
SCRIPT = json.loads((ROOT / "services/agents/evals/scam_shield/mock_script.json").read_text())


class LocalWorker(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.si = ev.StandIn()

    @classmethod
    def tearDownClass(cls):
        cls.si.close()

    def setup_case(self, cid):
        case = CASES[cid]
        admin = self.si.session({"role": "lab_admin", "staff_id": "stf_admin"})
        ev.post(admin, "/v1/lab/scenarios/setup", {"case_id": cid}).raise_for_status()
        cust = self.si.session({"role": "customer", "persona_id": case["persona_id"]})
        return case, cust

    def test_a_scripted_case_plays_through_the_browser_api_to_its_expected_state(self):
        w = Worker(self.si.url, ev.TOKEN, ev.SEED, SCRIPT)
        case, cust = self.setup_case("scam_romance_1")
        sid = ev.post(cust, "/v1/sends", case["send"]).json()["send_id"]
        w.poll_once()
        for turn in case["turns"]:
            msgs = cust.get(f"/v1/threads/thr_{sid}/messages").json()["messages"]
            last = [m for m in msgs if m["role"] == "agent" and m.get("question_id")]
            if not last or cust.get(f"/v1/sends/{sid}").json()["state"] not in ("held_for_check", "paused_scam_check"):
                break
            ev.post(cust, f"/v1/threads/thr_{sid}/messages", {"text": turn["text"], "question_id": last[-1]["question_id"], "reply_to_message_id": last[-1]["message_id"]}).raise_for_status()
            w.poll_once()
        self.assertEqual(cust.get(f"/v1/sends/{sid}").json()["state"], case["expected"]["final_state"])
        self.assertEqual(w.poll_once(), 0, "events are handled once")

    def test_with_no_scenario_the_mock_has_no_recording_and_the_customer_gets_the_form(self):
        w = Worker(self.si.url, ev.TOKEN, ev.SEED, SCRIPT)
        case, _ = self.setup_case("scam_romance_1")
        admin = self.si.session({"role": "lab_admin", "staff_id": "stf_admin"})
        ev.post(admin, "/v1/lab/reset").raise_for_status()  # clears the scenario: free play
        cust = self.si.session({"role": "customer", "persona_id": case["persona_id"]})
        sent = ev.post(cust, "/v1/sends", case["send"]).json()
        self.assertEqual(sent["state"], "held_for_check")
        w.poll_once()
        sid = sent["send_id"]
        q1 = [m for m in cust.get(f"/v1/threads/thr_{sid}/messages").json()["messages"] if m.get("question_id")][-1]
        ev.post(cust, f"/v1/threads/thr_{sid}/messages", {"text": "anything", "question_id": "Q1", "reply_to_message_id": q1["message_id"]}).raise_for_status()
        w.poll_once()
        self.assertEqual(cust.get(f"/v1/sends/{sid}").json()["state"], "fallback_form")

    def test_a_lab_reset_starts_the_worker_clean(self):
        w = Worker(self.si.url, ev.TOKEN, ev.SEED, SCRIPT)
        case, cust = self.setup_case("scam_romance_1")
        ev.post(cust, "/v1/sends", case["send"]).raise_for_status()
        self.assertEqual(w.poll_once(), 1)
        case, cust = self.setup_case("scam_romance_1")  # same ids (snd_1) again after the rebuild
        sid = ev.post(cust, "/v1/sends", case["send"]).json()["send_id"]
        self.assertEqual(w.poll_once(), 1)
        self.assertTrue([m for m in cust.get(f"/v1/threads/thr_{sid}/messages").json()["messages"] if m.get("question_id")])


if __name__ == "__main__":
    unittest.main()
