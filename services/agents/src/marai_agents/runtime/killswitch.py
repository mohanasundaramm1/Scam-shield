"""Kill switch: the Go side owns the flag; the runtime reads it by asking agentbridge for the run, which refuses with
`switch_off` while it is on. Called at run start and before each customer turn."""
from .errors import RunEnded


def ensure_off(bridge, send_id: str, trigger_id: str) -> dict:
    return bridge.start_or_resume(send_id, trigger_id)  # raises RunEnded("kill_switch")
