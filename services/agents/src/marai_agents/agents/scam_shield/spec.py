from marai_agents.runtime.budget import Limits
from marai_agents.runtime.graph_base import AgentSpec

from . import explain, output_check

TOOLS = ("get_send_score", "get_send_history", "check_address_risk", "pause_send", "record_scam_answers", "create_ticket_handoff")

SPEC = AgentSpec(
    agent_id="scam-shield",
    tools=TOOLS,
    limits=Limits(tool_calls=24, input_tokens_per_turn=6000, customer_messages=16),
    output_check=output_check.check,
    safe_line=lambda loc: explain.SAFE_LINE.get(loc, explain.SAFE_LINE["en"]),
    team_message=lambda loc: explain.TEAM_MESSAGE.get(loc, explain.TEAM_MESSAGE["en"]),
)
