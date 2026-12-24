"""Shapes of the state the graph keeps (stored in the checkpoint). Plain dicts at run time; these document them."""
from typing import TypedDict


class Answer(TypedDict):
    question_id: str
    message_id: str
    verbatim: str
    class_: str  # serialised as "class"


class ScamCheckState(TypedDict, total=False):
    send_id: str
    locale: str
    phase: str            # start | got_reply | waiting | done | form
    awaiting: str | None  # question the customer is expected to answer now
    reasked: dict         # question id -> True once its one re-ask was sent
    revision: int         # evidence revision last acknowledged by Go
    explanations: list
    note: str | None
    deferred: list        # signals found but not yet recorded (e.g. in the send note or an off-question message)
    summary_codes: list   # signal codes seen, for the plain summary
    answered: int
    seen: list            # customer message IDs already processed
    last_seq: int
    incoming: dict
    pending: dict         # the exact evidence payload and key, saved before the call so a retry reuses it
    next: str
    lang_ask: bool        # the latest customer message asked to change language
    lang_noted: bool      # the fixed language line was already sent
