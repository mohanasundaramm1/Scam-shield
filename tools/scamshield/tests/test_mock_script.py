"""The committed mock script must equal what the generator produces from the cases (REQ-SSA-008)."""
import json
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/scamshield"))
import gen_mock_script as g  # noqa: E402


class MockScript(unittest.TestCase):
    def test_lexicon_fits_every_case(self):
        _, problems = g.build()
        self.assertEqual(problems, [])

    def test_committed_script_is_current_and_canonical(self):
        script, _ = g.build()
        want = json.dumps(script, indent=1, sort_keys=True, ensure_ascii=False) + "\n"
        self.assertEqual(g.OUT.read_text(), want, "run `make gen`")

    def test_every_scan_quote_is_in_its_turn(self):
        cases = {json.loads(l)["id"]: json.loads(l) for l in g.CASES.read_text().splitlines()}
        for key, val in g.build()[0].items():
            cid, task, label = key.split("|")
            if task != "scan":
                continue
            c = cases[cid]
            text = c["send"].get("note") if label == "note" else next(t["text"] for t in c["turns"] if t["after"] == label)
            for s in val["signals"]:
                self.assertIn(s["quote"].lower(), text.lower(), key)


if __name__ == "__main__":
    unittest.main()
