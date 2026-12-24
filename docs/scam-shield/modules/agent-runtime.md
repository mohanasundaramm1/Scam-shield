# Module spec — Agent runtime layer (Python, test double)

| Item | Value |
| --- | --- |
| Module | `marai_agents.runtime` (scam shield slice) |
| Requirement code | `SSM` |
| Code lives in | `services/agents/src/marai_agents/runtime/` |
| Replaces | The parent platform's `runtime.md`, which is not in this pack (SS-22). The parent's runtime replaces this layer later. |
| Used by | [agent.md](agent.md) (`graph.py` calls `runtime.graph_base.build(SPEC)`) |

## 1. Purpose

Give the scam-shield graph everything around it that is not agent logic: check who is calling, stop when the kill switch is on, count the budget, save and resume progress, record activity, and call the Go side. This layer is a test double. It follows the contracts in this pack and keeps the same module names as the parent platform, so the graph does not change when the real runtime arrives.

It is built on LangGraph (named in [technical design](../technical-design.md#1-scope)); LangGraph is used only through `graph_base`, so nothing else in the agent imports it.

## 2. Package layout

```text
services/agents/src/marai_agents/runtime/
├── context.py     # verify the run token, expose account/send/thread/run IDs
├── killswitch.py  # read the pause flag from Go via agentbridge
├── budget.py      # tool-call, token and turn counters
├── checkpoint.py  # LangGraph checkpointer in Postgres schema `agents`
├── activity.py    # activity records (code and hash only, never restricted text)
├── bridge.py      # trusted agentbridge client: trigger, start, resume, failure, output
├── models.py      # model router: mock, bedrock, anthropic; Haiku and Sonnet routes
└── graph_base.py  # build(SPEC): wires the pieces above around the graph's nodes
```

## 3. What each part does

| Part | Rule |
| --- | --- |
| Context | The token (EdDSA, 60 s, claims in [workflow](../workflow.md#identity-and-output)) is verified before anything else. `account_id`, `send_id` and `thread_id` come only from the token. A bad, expired or mismatched token ends the run with no model call and no tool call. |
| Kill switch | Read once per run and again before each customer turn. When on, the run ends with the fixed team message ([agent §9](agent.md#9-failure-modes)); no model call is made. |
| Budget | Counts tool calls (24), input tokens per turn (6,000) and customer messages (16) from [agent §6](agent.md#6-model-and-budget). Exceeding any limit finalizes stored observations with the limit reason; nothing is invented. Waiting for the customer is not counted and has no timeout. |
| Checkpoint | After each node, LangGraph saves state keyed by `thread_id` in Postgres. A restarted worker resumes at the next node. Resume reuses the same derived idempotency keys ([agent §5](agent.md#5-tools)), so no second pause, answer record or case. Replies are processed in thread sequence; a second tab or a late reply cannot skip or repeat a step. |
| Activity | One record per node and tool call: node, tool name, result code, duration, run ID. Customer text, addresses and model output are never written; only a code or hash ([REQ-SSN-004](../prd.md)). |
| Bridge | Starts or reuses the thread, asks for a scoped token, reports model failure or kill switch, and publishes output after the output check. Uses a service credential, has no model-callable tools, and cannot reach any release route. |
| Model router | `MODEL_MODE` picks `mock` (default), `bedrock` or `anthropic`. Haiku for explanation, questions and classification; Sonnet for the signal scan. Three seconds per call with one retry, then the failure path in [agent §9](agent.md#9-failure-modes). |
| `graph_base.build(SPEC)` | Runs context, kill switch, budget and checkpoint around every node; sends every outgoing message through `output_check` before the bridge publishes it; refuses any tool outside `SPEC.tools`. |

## 4. Local runs

The scripted mock model replays recorded responses by case ID and turn; an unknown prompt fails loudly instead of guessing ([fakes §2](fakes-and-test-data.md#2-fakes)). A real model needs `MODEL_MODE=anthropic` and a key in the git-ignored `.env`; the runtime reads it and nothing else does, and it is never logged.

The Go side is the stand-in server that follows `scam-shield-internal.yaml` and the [workflow](../workflow.md) rules (task SS-22). The runtime talks to it only through the contracts, so pointing it at the real Go backend later needs no code change.

## 5. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSM-001 | Token checked first | A forged, expired or wrong-send token ends the run with zero model and zero tool calls | T-SSM-001 |
| REQ-SSM-002 | Kill switch | With the switch on, the next turn ends with the fixed team message and no model call; prior evidence is preserved | T-SSM-002 |
| REQ-SSM-003 | Budget limits | Exceeding tool-call, token or message limits finalizes only observed answers with the limit reason | T-SSM-003 |
| REQ-SSM-004 | Checkpoint and resume | Killing the worker after any node and restarting yields one pause, one answer record per message and one case | T-SSM-004 |
| REQ-SSM-005 | Thread order | Two simultaneous replies, or a late reply, are processed once each in thread sequence | T-SSM-005 |
| REQ-SSM-006 | No restricted data in activity | A scan of activity records and logs after the eval set finds no customer text, address or model output | T-SSM-006 |
| REQ-SSM-007 | Output check on every message | Every published message passed `output_check`; a blocked message is replaced by the fixed safe line | T-SSM-007 |
| REQ-SSM-008 | Tool scope in the graph | A tool call outside the six is refused before it leaves the runtime | T-SSM-008 |
| REQ-SSM-009 | Replaceable | The graph imports only `graph_base` and `runtime` interfaces, never LangGraph or a model SDK directly | T-SSM-009 |
