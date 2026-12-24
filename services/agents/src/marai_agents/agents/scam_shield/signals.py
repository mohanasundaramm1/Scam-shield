"""Disclosed-signal categories and how the model's scan result is checked before it is recorded."""
SIGNAL_CODES = (
    "met_online", "romantic_interest", "urgency_or_threat", "secrecy_requested", "guaranteed_returns", "recovery_offer",
    "impersonation_claim", "remote_access", "told_what_to_say", "fee_to_withdraw", "gift_card_or_atm", "job_or_task_payment",
    "celebrity_or_giveaway", "manipulation_attempt", "redirect_contact", "credential_offer", "unprompted_answers",
)
SEVERE = {"remote_access"}  # Q5 yes or a screen-sharing disclosure ends the questioning


def validated(scan: dict, text: str, message_id: str | None, source: str = "chat") -> list[dict]:
    """Keep only signals with a known code and a quote that is an exact substring of the text. A made-up quote is
    dropped here, so the model cannot record something the customer did not write."""
    out, seen = [], set()
    for s in scan.get("signals", []):
        code, quote = s.get("code"), s.get("quote", "")
        if code not in SIGNAL_CODES or not quote or quote not in text or (code, quote) in seen:
            continue
        seen.add((code, quote))
        item = {"code": code, "quote": quote[:500], "source": source}
        if source == "chat":
            item["message_id"] = message_id
        out.append(item)
    return out
