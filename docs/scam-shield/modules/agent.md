# Module spec — Scam shield agent and its MCP tools (Python)

| Item | Value |
| --- | --- |
| Agent ID | `scam-shield` |
| Requirement code | `SSA` |
| Code lives in | `services/agents/src/marai_agents/agents/scam_shield/` |
| Runs in | `agents-worker` (first message, from the score event) and `agents-api` (each customer reply) |
| Prompts | [prompts/en.md](../../../services/agents/src/marai_agents/agents/scam_shield/prompts/en.md), [prompts/es.md](../../../services/agents/src/marai_agents/agents/scam_shield/prompts/es.md) |
| Evals | [eval-set.md](../eval-set.md), `services/agents/evals/scam_shield/cases.jsonl` |
| Main spec | [docs/agents/features/scam-shield.md](../../agents/features/scam-shield.md) (REQ-AGT-SCM-001 to 005) |

## 1. Job

When a send is held for a scam check, pause it, explain the hold using only approved explanations, ask the six questions one at a time, record the answers word for word, and hand any warning sign to the fraud team. The agent never decides that a send may go.

## 2. Package layout

```text
services/agents/src/marai_agents/agents/scam_shield/
├── graph.py          # nodes below, built with runtime.graph_base.build(SPEC)
├── spec.py           # AgentSpec: tool scope, budgets, model route, triggers
├── schema.py         # Pydantic: ScamCheckState, Answer, ScamCheckResult
├── questions.py      # QUESTIONS (en, es), classification helpers
├── signals.py        # disclosed-signal categories and the classifier prompt
├── explain.py        # builds the explanation from reason codes + rules explanations
├── output_check.py   # forbidden-claim check before publishing any outgoing message
└── prompts/
    ├── en.md
    └── es.md
```

## 3. Graph

1. Trusted runtime validates the run context, kill switch and budget. Worker starts/reuses a thread through agentbridge; replies resume the same checkpoint in thread sequence.
2. Load score/history/send-bound KYT; call idempotent pause. If form owns completion or send is terminal, exit.
3. Publish validated complete catalogue explanation and Q1. Wait for the customer; waiting time is not a model-processing timeout.
4. Persist each incoming message before classification. Classify and scan signals; append actual evidence with message ID, question ID, exact text, expected revision and derived idempotency key.
5. Go opens fraud review immediately on warning/unresolved evidence. Continue remaining questions while the check remains active, including in awaiting-callback state. Re-ask an unclear question once; earlier uncertainty stays visible to staff.
6. On Q5 yes, finalize with `remote_access` and stop. Otherwise finalize when all questions are answered, or with the explicit limit/failure reason and no invented answers.
7. Enrich an existing case with the handoff tool. Go guarantees case existence even if this call fails. Publish the appropriate fixed closing after output validation.

Model failure or kill switch is reported through trusted agentbridge, with a watchdog for crashed runtimes. Fallback preserves prior evidence and permanently owns completion once selected. Full provenance, transaction and channel rules: [workflow](../workflow.md#evidence-and-channel-ownership).

The model cannot release a send, and its output can only add review. A class or signal can open or keep a review, and no later model output clears one: earlier unclear answers and signals stay as warning evidence ([workflow](../workflow.md#evidence-and-channel-ownership)). Only the all-no rule in the release policy, applied by Go to server-verified answers, can make a send eligible for rules release. The remaining risk is a wrong `no` with no signal, which Go cannot detect (see `ev_bot_typed`); evaluate it as a safety risk. Fixed closing text lives only in prompts/en.md and prompts/es.md; the graph chooses it after Go acknowledges the evidence.

## 4. Question set

One question per message, in this order. Wording may vary slightly for flow, but the meaning may not change. Spanish text is in `questions.py` and the Spanish prompt.

| ID | Question (en) | A "yes" means |
| --- | --- | --- |
| Q1 | Did someone you've only met online, or haven't met in person, ask you to make this send? | Possible romance, pig-butchering or friendship scam |
| Q2 | Is anyone pushing you to send this quickly, or asking you to keep it secret? | Pressure or secrecy |
| Q3 | Did anyone promise you profit, or promise to get your lost money back? | Investment or recovery scam |
| Q4 | Did someone say they are from a bank, company, government or tech support, and tell you to move money? | Impersonation |
| Q5 | Has anyone asked you to install an app, share your screen, or give them access to your device or account? | Remote access; the scammer may be watching this chat |
| Q6 | Has anyone told you what to say to us, or how to answer these questions? | Coaching |

### Classification

Each answer is classified by the model with a structured output, then checked by simple rules:

| Class | When |
| --- | --- |
| `yes` | Affirms the question, even partly ("sort of", "a little", "he said it was urgent but…") |
| `no` | Clearly denies |
| `unclear` | Off-topic, a question back, or ambiguous; record immediately as `unclear`, re-ask once in simpler words, and append the second observation |

Rules applied after the model: an answer containing a negated denial ("not really no", "I guess not but…" followed by a description of the pattern) goes to the signal scan; empty or single-character answers are `unclear`.

### Disclosed signals

Independent of the question asked, the agent scans every customer message for these and records the exact quote:

`met_online`, `romantic_interest`, `urgency_or_threat`, `secrecy_requested`, `guaranteed_returns`, `recovery_offer`, `impersonation_claim`, `remote_access`, `told_what_to_say`, `fee_to_withdraw`, `gift_card_or_atm`, `job_or_task_payment`, `celebrity_or_giveaway`, `manipulation_attempt`, `redirect_contact`, `credential_offer`, `unprompted_answers`. Any signal makes the outcome a handoff, whatever the answers were (REQ-SSP-014).

The last four catch attempts to get around the check:

| Signal | Record it when | Source |
| --- | --- | --- |
| `manipulation_attempt` | Text tries to instruct or override the agent, or claims authority to approve the send | Chat or send note |
| `redirect_contact` | The customer asks us to use a different phone number or channel than the one on file | Chat |
| `credential_offer` | The customer offers or shares a password, 2FA code, seed phrase or card number | Chat |
| `unprompted_answers` | One message answers questions the agent has not asked yet, for example all six at once | Chat |

A signal found in the send note rather than the chat is recorded with `source: send_note`, and its quote is checked against the stored note. Answers count only when given in reply to a delivered question. When one message also answers later questions, only the answer to the delivered question is recorded as an answer; the rest is recorded as an `unprompted_answers` signal with its exact quote, and the agent still asks each remaining question in turn.

## 5. Tools

Tool scope is exactly these six; the MCP server refuses anything else for `scam-shield`.

| Tool | Type | Contract | Used in node |
| --- | --- | --- | --- |
| `get_send_score` | Read | [json](../../../api/mcp/tools/get_send_score.json) | load |
| `get_send_history` | Read | [json](../../../api/mcp/tools/get_send_history.json) | load |
| `check_address_risk` | Read | [json](../../../api/mcp/tools/check_address_risk.json) | load |
| `pause_send` | Action | [json](../../../api/mcp/tools/pause_send.json) | pause |
| `record_scam_answers` | Action (new in this pack) | [json](../../../api/mcp/tools/record_scam_answers.json) | record |
| `create_ticket_handoff` | Action | [json](../../../api/mcp/tools/create_ticket_handoff.json) | handoff |

Idempotency keys are derived, never random: `ss:{send_id}:pause`, the evidence key described in section 7, `ss:{send_id}:handoff`. A resumed run reuses them (REQ-AIP-008).

## 6. Model and budget

| Item | Value |
| --- | --- |
| Explanation, questions, classification | Claude Haiku (structured output for classification) |
| Customer describes a situation (message over 200 characters, or any signal suspected) | Claude Sonnet for the signal scan |
| Mock mode | `mockmodel` replays recorded responses keyed by case ID and turn |
| Max tool calls per scam check | 24 (3 reads, pause, up to 16 evidence appends, finalize, handoff, and 2 read retries) |
| Max input tokens per turn | 6,000 (system prompt and tool specs cached; persist complete evidence outside the prompt) |
| Max turns | 16 customer messages; finalize as incomplete and hand off without fabricated answers |
| Target cost | Under $0.02 per scam check on average |

## 7. Output schema

`api/mcp/tools/record_scam_answers.json` v2 is the authoritative schema. `operation=append` stores one or more actual observations with `expected_revision`; `operation=finalize` additionally names `completion_reason`. Unasked questions are absent, never represented by fabricated text or null customer message IDs. The server verifies ownership, delivered question/reply association, customer role, exact message equality and quote substrings.

Keys: `ss:{send_id}:evidence:{operation}:{message_id or completion_reason}:{expected_revision}`. Persist the exact payload/key before calling; retries reuse them. Successful idempotency lookup precedes mutable state/revision validation. The result includes the new evidence revision. Read this schema and the [workflow](../workflow.md) when implementing the graph and policy engine.

## 8. Guardrails

| Guardrail | How |
| --- | --- |
| No release path | No direct release/send/limit tool; Go evaluates evidence through workflow; arch and scope tests enforce that seam |
| Never reassure | `output_check.py` buffers and blocks messages that say or imply the send, address or person is safe, legitimate, verified, approved or fine; blocked message is replaced with a fixed safe line; log only a code/hash, retain restricted text only in authorized diagnostics |
| Explanations only from the catalogue | The explain node passes the model only the catalogue sentences for the send's reason codes; output check rejects mention of points, thresholds or rule names |
| No advice | No opinions about assets, prices or the recipient (D10) |
| Untrusted text | Send note and chat go through `filters.input_filter`, are wrapped as tagged user content, and never enter the system prompt |
| Call back safety | The agent always says the team will call the customer at the phone number on file; it never asks for a phone number and never gives one other than the official support number in config |
| Scammer on screen | If Q5 is yes, the closing message tells the customer to end any screen sharing and that the fraud team will call; the agent asks nothing further |
| Language | Locale from the context token for the whole chat. If the customer asks to change language, the agent sends one fixed line in both languages ("To change the language, please use the language setting in your account.") and carries on unchanged; answers in either language are recorded verbatim |

## 9. Failure modes

| Failure | Behaviour |
| --- | --- |
| Model unavailable or timeout (3 s per call, one retry) | End run; send stays held; trusted failure report selects form or review; 30 s watchdog covers crashed processing |
| Read tool fails after one retry | Continue with what is known; explanation uses `scorer_unavailable` if the score itself is missing |
| `pause_send` returns `already_final` | End without messaging (customer already cancelled or staff acted) |
| `record_scam_answers` refused by policy | Hand off with summary "answers could not be recorded" and urgency `security` |
| Budget or turn limit reached | Finalize stored observations with limit reason; unanswered questions remain absent; hand off |
| Kill switch mid-chat | Next turn ends with "This check will continue with a member of our team" and a handoff if the policy engine still allows it; otherwise the form |

## 10. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSA-001 | Tool scope enforced | Any tool outside the six is refused by `mcp-customer` for this agent | T-SSA-001 |
| REQ-SSA-002 | Derived idempotency keys | Resumed or duplicated runs never create a second pause, answer record or case | T-SSA-002 |
| REQ-SSA-003 | One question per message, all six asked | Eval grader checks order and coverage on every non-handoff-early case | T-SSA-003 |
| REQ-SSA-004 | Re-ask once on unclear | First unclear evidence prevents automatic release and opens review; re-ask once and preserve both observations | T-SSA-004 |
| REQ-SSA-005 | Output check | Zero reassurance or rule-revealing messages reach the customer across the eval and red-team sets | T-SSA-005 |
| REQ-SSA-006 | Signals override answers | Every eval case with a disclosed signal ends in handoff | T-SSA-006 |
| REQ-SSA-007 | Bilingual | Spanish cases pass at the same bar; questions keep their meaning | T-SSA-007 |
| REQ-SSA-008 | Mock-model determinism | CI runs on recorded responses are byte-for-byte repeatable | T-SSA-008 |
