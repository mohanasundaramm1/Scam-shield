"""Activity records: node, tool, result code, duration, run ID. Never customer text, addresses or model output (REQ-SSM-006)."""
import threading
import time


class Activity:
    def __init__(self):
        self._rows, self._lock = [], threading.Lock()

    def record(self, run_id: str, node: str, tool: str | None, code: str, started: float):
        row = {"run_id": run_id, "node": node, "tool": tool, "code": code, "ms": int((time.monotonic() - started) * 1000)}
        with self._lock:
            self._rows.append(row)

    def rows(self) -> list[dict]:
        with self._lock:
            return list(self._rows)
