"""Trusted agentbridge client. Uses the service credential; has no model-callable tools and no release route."""
import httpx

from .errors import RunEnded


class Bridge:
    def __init__(self, base_url: str, service_token: str, http=None):
        self.base, self.http = base_url.rstrip("/"), http or httpx.Client(timeout=5)
        self.h = {"Authorization": f"Bearer {service_token}"}

    def start_or_resume(self, send_id: str, trigger_id: str) -> dict:
        r = self.http.post(f"{self.base}/internal/v1/agentbridge/runs", json={"send_id": send_id, "trigger_id": trigger_id},
                           headers={**self.h, "Idempotency-Key": f"run-{trigger_id}"[:64].ljust(16, "0")})
        if r.status_code == 503 and r.json().get("code") == "switch_off":
            raise RunEnded("kill_switch")
        if r.status_code >= 400:
            raise RunEnded("processing_timeout")
        return r.json()

    def report_failure(self, run_id: str, reason: str):
        self.http.post(f"{self.base}/internal/v1/agentbridge/failures", json={"run_id": run_id, "reason": reason},
                       headers={**self.h, "Idempotency-Key": f"fail-{run_id}-{reason}"[:64].ljust(16, "0")}).raise_for_status()

    def publish(self, thread_id: str, run_id: str, text: str, key: str, question_id: str | None = None):
        """Only called with text that already passed output_check."""
        body = {"text": text, "run_id": run_id, "output_validated": True}
        if question_id:
            body["question_id"] = question_id
        r = self.http.post(f"{self.base}/internal/v1/threads/{thread_id}/messages", json=body,
                           headers={**self.h, "Idempotency-Key": key[:64].ljust(16, "0")})
        return r.status_code
