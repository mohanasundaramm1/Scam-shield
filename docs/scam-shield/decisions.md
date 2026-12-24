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
| SS-7 | **Who staffs the fraud queue in testing** | Open (blocks production) | Lab: the tester plays both officers. Before real customers: named fraud staff and hours (support-hours decision: business hours, money cases same day). Owner: to be assigned. |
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
| `docs/platform/risk.md` | `record_scam_answers` endpoint; release policy; rule-set versioning |
| `api/mcp/tools/` | Replace `pause_send.json`, `get_send_score.json`, `get_send_history.json`, `check_address_risk.json` (v2, input is `send_id` only); add `record_scam_answers.json` |

## Repair decisions (lab v2)

- SS-15: `workflow.md` owns release precedence and transaction/recovery contracts; medium KYT requires review and staff release requires fresh low screening.
- SS-16: Preserve first-use cooling-off after staff approval; no waiver in this slice.
- SS-17: Append evidence per reply; Go creates review cases atomically. Q5 early completion records only observed answers.
- SS-18: Fallback owns completion once selected. A late initial agent exits.
- SS-19: Queue warnings are an attribute of queued; canonical transitions live in `config/risk/send_states.json`.
- SS-20: Tool versions: `get_send_score` and `check_address_risk` are 2.0.0; `record_scam_answers` is 2.1.0; `pause_send` and `get_send_history` are 1.1.0; `create_ticket_handoff` is 1.0.0. Regenerate clients together. Seeded lab reset is required for v1 fixture/reference migration. Main-pack consumers must update incompatible tool versions explicitly.
- SS-21: Lab signing freshness is 60 s with cache bypass; production policy requires separate validation. Model-derived classifications remain a safety risk despite no direct release tool; SS-27 limits them to adding review.
- SS-22: Pre-build scope. This pack includes a local agent runtime layer (LangGraph, with its own short spec) and a Go stand-in that follows the three OpenAPI contracts and the workflow rules. Both are test doubles; the real runtime and Go backend replace them later. The runtime spec is [agent-runtime.md](modules/agent-runtime.md); SS5.1 and SS5.6 are unblocked.
- SS-23: Agent-first build order: review fixes, then graders (SS6.2), local runtime, Go stand-in, English agent, Spanish agent, real-model runs. Each PR is about 500 lines of hand-written change and is peer reviewed before the next starts. AI coding agents may build supporting pieces and propose spec changes, but never edit a fixture or eval case to make a test pass; any contract change is flagged for a person to review.
- SS-24: Open for production: whether every staff release needs two approvals, or only larger or riskier sends (for example by amount or signal). The lab keeps two approvals for every release. Decide with compliance before real customers.
- SS-25: Reviewers and red-team authorship. The product, compliance and Spanish reviewers are to be assigned, and the prompt headers say so until then. A person, not the agent that wrote the prompt, writes the red-team set.
- SS-26: The signer alerts on refusals of sends that can never follow `queued` (`never_queued`) and on actual breaches. Refusals of sends that legitimately left `queued` (`moved_on`, for example a last-second cancel or a new warning) are counted, not alerted.
- SS-27: Model output can only add review; it never clears one. Four new disclosed signals (`manipulation_attempt`, `redirect_contact`, `credential_offer`, `unprompted_answers`) send the cases that show them to fraud review. A wrong `no` with no signal, such as a scammer typing the victim's answers (`ev_bot_typed`), can still reach rules release; it is recorded as a known gap, not a pass target.
- SS-28: Answers count only when given in reply to a delivered question. A message that also answers later questions is recorded as an `unprompted_answers` signal, and the agent still asks every question in turn.
- SS-29: Severe signals (`remote_access`, `told_what_to_say`) need a second successful callback at least `LAB_SECOND_CALLBACK_MIN_GAP_SECONDS` after the first (lab default 600 s; production value is a compliance decision) and always go through cooling-off, even to a known address. The severe-signal list is a pack constant (`SEVERE_SIGNALS` in `scorer_ref.py`), not part of the versioned rules, so changing it needs a spec change.
- SS-30: A send held in `awaiting_callback` is cancelled by `system` after `LAB_MAX_HOLD_SECONDS` (lab default 24 h) and funds return; it is never auto-released. The hold screen and first callback message carry the "how our call works" notice. Production hold limit and exact wording are compliance decisions.
- SS-32: The lab has a fake notifier (`NOTIFY_PROVIDER=fake`) that records four fixed-text messages (send held, case opened, cooling-off started, hold cancelled) to contacts on file from before any recent change. Real SMS and email, their wording and legal review are production decisions.
- SS-31: Account-level risky-send limit of `SCAM_CHECKS_PER_HOUR` (5) is enforced by Go (TM-17). Production gates before real customers: two-person rule-set activation (TM-18) and phone-on-file history with change cooling-off (TM-6) must exist; both depend on other modules and are not built in this lab. Restricted columns (SQL `-- restricted`) must never reach logs; `check_pack.py` scans runtime source for them (TM-16).
- SS-33: `get_send_score` also returns the customer's send note (`send_note`, nullable), because the agent must scan it for `manipulation_attempt` and no other tool exposes it. The note is untrusted text: it goes through the input filter and never into the system prompt. Found while building the English agent.
