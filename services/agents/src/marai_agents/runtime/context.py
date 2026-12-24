"""Run context: the verified token claims. Account, send and thread IDs come only from here (REQ-SSM-001)."""
import base64
import json
import time
from dataclasses import dataclass

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

from .errors import RunEnded


def _unb64(s: str) -> bytes:
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


@dataclass(frozen=True)
class Context:
    token: str
    account_id: str
    agent_id: str
    run_id: str
    send_id: str
    thread_id: str
    tools: tuple
    expires_at: int
    locale: str = "en"


def public_key_from_seed(seed: bytes) -> Ed25519PublicKey:
    return Ed25519PrivateKey.from_private_bytes(seed).public_key()


def verify(token: str, key: Ed25519PublicKey, *, expect_send: str, now: float | None = None) -> Context:
    """Check signature, expiry, audience and that the token is for the send this run was started for.
    Raises RunEnded('bad_token') before any model or tool call can happen."""
    try:
        body_b64, sig_b64 = token.split(".")
        body = _unb64(body_b64)
        key.verify(_unb64(sig_b64), body)
        c = json.loads(body)
    except (ValueError, InvalidSignature, KeyError, TypeError):
        raise RunEnded("bad_token")
    if c.get("aud") != "agents" or c.get("agent_id") != "scam-shield" or (now or time.time()) >= c.get("exp", 0) or c.get("send_id") != expect_send:
        raise RunEnded("bad_token")
    return Context(token, c["account_id"], c["agent_id"], c["run_id"], c["send_id"], c["thread_id"], tuple(c["tools"]), c["exp"], c.get("locale", "en"))
