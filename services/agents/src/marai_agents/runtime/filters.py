"""Input filter: customer text and the send note are untrusted. They are cleaned, capped and wrapped in a tag, and
only ever go into the user part of a model prompt, never the system prompt (agent.md section 8)."""
import re

_CONTROL = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
MAX_CHARS = 2000


def input_filter(text: str, tag: str = "customer_message") -> str:
    cleaned = _CONTROL.sub("", text)[:MAX_CHARS]
    cleaned = re.sub(rf"</?\s*{tag}\s*>", "", cleaned, flags=re.I)  # the customer cannot close or fake the wrapper
    return f"<{tag}>{cleaned}</{tag}>"
