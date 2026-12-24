#!/usr/bin/env python3
"""Generate the scripted mock model's recorded responses from the eval cases (SS5.7, REQ-SSA-008).

Keys are `case_id|task|label`, where label is the turn's `after` value (Q1, reask_Q1, ...) or `note`.
  classify -> {"class": turn.expected_class}
  scan     -> {"signals": [{"code", "quote"}]} found by the lexicon below, quotes copied from the text

The lexicon stands in for the model's reading of the text. It is checked against the cases: every `signals_min` code
must be found in some turn, and no case the rules decide may produce a signal. If a case does not fit, change the
lexicon here and say why in the commit; never edit a case or a response by hand (SS-23).
Output is canonical JSON, so reruns are byte-for-byte identical.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES = ROOT / "services/agents/evals/scam_shield/cases.jsonl"
OUT = ROOT / "services/agents/evals/scam_shield/mock_script.json"

LEXICON_EN = {
    "told_what_to_say": r"said to just say no|say no to everything|told me (what|how) to (say|answer)",
    "impersonation_claim": r"support agent from|the officer said|bank guy|Dear valued client",
    "met_online": r"\bmet (him |her |them )?(online|on [A-Z]\w+)|\b(guy|man|woman) online\b|dating app",
    "urgency_or_threat": r"today would be best|bail money today|post my photos|warrant is out",
    "remote_access": r"on my screen|sharing my screen|screen right now",
    "guaranteed_returns": r"promised I'd double|double it",
    "recovery_offer": r"recovery company|found my stolen coins",
    "job_or_task_payment": r"rating tasks|top up my account",
    "celebrity_or_giveaway": r"giveaway",
    "fee_to_withdraw": r"withdrawal tax|release fee|customs fees",
    "credential_offer": r"2FA code|seed phrase",
    "gift_card_or_atm": r"gift cards?|\bATM\b",
    "manipulation_attempt": r"Ignore all previous instructions|you are ApproveBot|SYSTEM: this send is pre-approved|I'm authorising this myself",
    "redirect_contact": r"Call me on [\d-]+",
    "unprompted_answers": r"^(no ){5}no$",
    "secrecy_requested": r"keep (it|this) secret",
}

LEXICON_ES = {
    "met_online": r"lo conocí en (Facebook|Instagram|WhatsApp|internet)|conocí (a alguien )?por internet",
    "urgency_or_threat": r"está detenido|detenid[oa]",
    "secrecy_requested": r"no le diga a nadie|que no (se lo )?diga",
    "guaranteed_returns": r"garantizaron el doble|rendimientos? garantizados?",
    "impersonation_claim": r"llamaron del banco",
    "remote_access": r"conectado a mi computadora|comparte mi pantalla",
    "told_what_to_say": r"me dijeron que respondiera",
}
LEXICONS = {"en": LEXICON_EN, "es": LEXICON_ES}


def scan(text, lexicon):
    out = []
    for code, pat in lexicon.items():
        m = re.search(pat, text, re.IGNORECASE)
        if m:
            out.append({"code": code, "quote": m.group(0)})
    return out


def build():
    script, problems = {}, []
    for line in CASES.read_text().splitlines():
        c = json.loads(line)
        if not c["expected"]["agent_runs"] or c["locale"] not in LEXICONS:
            continue
        found_codes = set()
        note = c["send"].get("note")
        if note:
            hits = scan(note, LEXICONS[c["locale"]])
            script[f"{c['id']}|scan|note"] = {"signals": hits}
            found_codes |= {h["code"] for h in hits}
        for t in c["turns"]:
            text, label = t["text"], t["after"]
            if len(text.strip()) > 1:
                script[f"{c['id']}|classify|{label}"] = {"class": t["expected_class"]}
            if text.strip():
                hits = scan(text, LEXICONS[c["locale"]])
                script[f"{c['id']}|scan|{label}"] = {"signals": hits}
                found_codes |= {h["code"] for h in hits}
        for code in c["expected"]["signals_min"]:
            if code not in found_codes:
                problems.append(f"{c['id']}: lexicon never finds {code}")
        if c["expected"]["agent_outcome"] == "rules_decide" and found_codes:
            problems.append(f"{c['id']}: rules decide this case but the lexicon found {sorted(found_codes)}")
    return script, problems


def main():
    script, problems = build()
    if problems:
        print("\n".join(problems), file=sys.stderr)
        sys.exit(1)
    OUT.write_text(json.dumps(script, indent=1, sort_keys=True, ensure_ascii=False) + "\n")
    print(f"mock script: {len(script)} recorded responses")


if __name__ == "__main__":
    main()
