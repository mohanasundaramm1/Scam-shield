#!/usr/bin/env python3
"""Write the compact case list the lab's scenario runner shows (apps/lab/src/lib/cases.generated.json) from cases.jsonl.
The browser cannot read the repo, and the runner must type exactly the turns the mock model recorded replies for."""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "services/agents/evals/scam_shield/cases.jsonl"
OUT = ROOT / "apps/lab/src/lib/cases.generated.json"
KEEP_EXPECTED = ("route", "band", "final_state", "agent_runs", "agent_outcome", "warning_required")


def build():
    out = []
    for line in SRC.read_text().splitlines():
        c = json.loads(line)
        out.append({"id": c["id"], "category": c["category"], "persona_id": c["persona_id"], "locale": c["locale"],
                    "known_gap": c.get("known_gap", False), "tags": c.get("tags", []), "send": c["send"],
                    "turns": [{"after": t["after"], "text": t["text"]} for t in c.get("turns", [])],
                    "expected": {k: c["expected"].get(k) for k in KEEP_EXPECTED}})
    return out


def render():
    return json.dumps(build(), indent=1, ensure_ascii=False) + "\n"


if __name__ == "__main__":
    import sys
    if "--check" in sys.argv:
        sys.exit(0 if OUT.exists() and OUT.read_text() == render() else "apps/lab/src/lib/cases.generated.json is stale: run make gen")
    OUT.write_text(render())
    print(f"wrote {OUT.relative_to(ROOT)} ({len(build())} cases)")
