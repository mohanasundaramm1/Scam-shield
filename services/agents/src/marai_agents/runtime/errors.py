class RunEnded(Exception):
    """The run must stop now. `reason` is a failure code from the agentbridge contract or `bad_token`."""

    def __init__(self, reason: str):
        super().__init__(reason)
        self.reason = reason


class ToolRefused(Exception):
    """A tool call was refused before it left the runtime, or the Go side refused it. `code` is the contract error code."""

    def __init__(self, tool: str, code: str, status: int = 0):
        super().__init__(f"{tool}: {code}")
        self.tool, self.code, self.status = tool, code, status


class BudgetExceeded(Exception):
    def __init__(self, limit: str):
        super().__init__(limit)
        self.limit = limit
