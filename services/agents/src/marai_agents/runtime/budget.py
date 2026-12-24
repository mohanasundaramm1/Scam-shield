"""Per-check counters (agent.md section 6). Waiting for the customer is not counted."""
from dataclasses import dataclass, field

from .errors import BudgetExceeded


@dataclass
class Limits:
    tool_calls: int = 24
    input_tokens_per_turn: int = 6000
    customer_messages: int = 16


@dataclass
class Budget:
    limits: Limits = field(default_factory=Limits)
    tool_calls: int = 0
    customer_messages: int = 0

    def count_tool(self):
        if self.tool_calls >= self.limits.tool_calls:
            raise BudgetExceeded("tool_budget")
        self.tool_calls += 1

    def count_customer_message(self):
        if self.customer_messages >= self.limits.customer_messages:
            raise BudgetExceeded("turn_limit")
        self.customer_messages += 1

    def allow_closing(self):
        """After a limit is hit, leave room for finalize and handoff only."""
        self.limits = Limits(max(self.limits.tool_calls, self.tool_calls + 3), self.limits.input_tokens_per_turn, self.limits.customer_messages)
        self.customer_messages = min(self.customer_messages, self.limits.customer_messages)

    def check_tokens(self, n: int):
        if n > self.limits.input_tokens_per_turn:
            raise BudgetExceeded("token_budget")

    def snapshot(self) -> dict:
        return {"tool_calls": self.tool_calls, "customer_messages": self.customer_messages}

    @classmethod
    def restore(cls, limits: Limits, snap: dict) -> "Budget":
        return cls(limits, snap.get("tool_calls", 0), snap.get("customer_messages", 0))
