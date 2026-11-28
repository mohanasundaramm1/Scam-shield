# Scam Shield — Decisions

Decisions made for this build, and changes this pack makes to the main spec pack. Main-pack decisions (D8, D10, D20, T1–T14) still apply; see [docs/decisions.md](../decisions.md).

| ID | Decision | Status | Why |
| --- | --- | --- | --- |
| SS-1 | **Code holds, the agent pauses.** A send with `scam_check_required` is set to `held_for_check` in the same transaction as its score. The agent's `pause_send` records that the conversation has started; it is not the safety mechanism. | Decided | The main spec had the agent pause within 2 s. If the agent is slow or down, a send could reach signing first. Holding in code removes that race (AGENTS.md §8: choose the safest option). REQ-AGT-SCM-001 is met more strongly. |
| SS-2 | **Versioned tool `record_scam_answers`** added to the agent's scope | Decided | The main spec required answers recorded verbatim (REQ-RSK-002) but gave the agent no tool to do it. Contract in `api/mcp/tools/record_scam_answers.json`. Main-pack `scam-shield.md` and E24.10 need the tool added. |
| SS-3 | **Budget raised**: 24 tool calls per scam check; 6,000 input tokens per turn | Decided | Incremental evidence needs up to 16 appends, plus reads, pause, finalize, enrichment and read retries. Update main-pack `scam-shield.md`. |
| SS-4 | **Release limit**: residual score 80 or more goes to fraud review even when every answer is no | Decided for lab | Guards against coached victims. Tune with lab data; lower means more reviews, higher means more coached scams released. |
| SS-5 | **Cooling-off in the lab**: 120 seconds instead of 24 hours (`LAB_COOLING_OFF_SECONDS`) | Decided for lab | Lets testers see the whole flow. Production keeps 24 h (REQ-XFR-001). |
| SS-6 | **Age is not a scoring factor** | Excluded from this build | Seniors lose the most, but age-based treatment raises fair-treatment concerns. Ask counsel; the rule engine can add it later as a factor if approved. |
| SS-7 | **Who staffs the fraud queue in testing** | Open | Lab: the tester plays both officers. Before real customers: named fraud staff and hours (support-hours decision: business hours, money cases same day). |
| SS-8 | **Six questions** (adds Q5 remote access and Q6 coaching to the main spec's four) | Decided | Remote access and coaching are the two ways scammers defeat a check. |
| SS-9 | **Disclosed signals override answers** | Decided | Victims often answer no and then describe the scam. |
| SS-10 | **Fallback after 30 s** without pause or active-processing progress, or immediately on reported failure | Decided | The customer always gets a path; protection never depends on the model. |
| SS-11 | **Platform slice written in Go** (scorer, transfers, cases), not as Python fakes | Decided | It becomes the real code. Swap to Python fakes only if speed matters more than reuse. |
| SS-12 | **`get_send_history` path** uses `/internal/v1/accounts/me/sends` (account from the token) | Decided | Keeps the rule that customer tools never take an account ID. Update the main-pack `transfers.md` endpoint. |
| SS-13 | **`get_send_score` returns `explanations`** (catalogue sentences in the run's locale) | Decided | The agent must explain only from approved text; returning it from Go keeps the catalogue in one place. |
| SS-14 | **Rule set v1 tuning**: medium-band first-use sends are checked when the amount is $1,000 or more, or at least 3× the usual size | Decided | First draft (≥ $2,000) missed small scams against low-activity customers (retiree $1,400, student $700). With this change, all 72 scam fixtures are held. |

## Changes to apply to the main spec pack

| File | Change |
| --- | --- |
| `docs/agents/features/scam-shield.md` | Graph per SS-1; tool scope adds `record_scam_answers` (SS-2); budget per SS-3; incremental evidence v2; questions per SS-8 |
| `docs/tasks/E24.md` | E24.10 tool list adds `record_scam_answers`; E24.11 eval set size 156 cases |
| `docs/platform/transfers.md` | `get_send_history` endpoint per SS-12; add `held_for_check`, `fallback_form` states |
| `docs/platform/risk.md` | `record_scam_answers` endpoint; release table; rule-set versioning |
| `api/mcp/tools/` | Replace `pause_send.json`, `get_send_score.json`, `get_send_history.json`; add `record_scam_answers.json` |

## Repair decisions (lab v2)

- SS-15: `workflow.md` owns release precedence and transaction/recovery contracts; medium KYT requires review and staff release requires fresh low screening.
- SS-16: Preserve first-use cooling-off after staff approval; no waiver in this slice.
- SS-17: Append evidence per reply; Go creates review cases atomically. Q5 early completion records only observed answers.
- SS-18: Fallback owns completion once selected. A late initial agent exits.
- SS-19: Queue warnings are an attribute of queued; canonical transitions live in `config/risk/send_states.json`.
- SS-20: API and evidence tools are v2; regenerate clients together. Seeded lab reset is required for v1 fixture/reference migration. Main-pack consumers must update incompatible tool versions explicitly.
- SS-21: Lab signing freshness is 60 s with cache bypass; production policy requires separate validation. Model-derived classifications remain a safety risk despite no direct release tool.
