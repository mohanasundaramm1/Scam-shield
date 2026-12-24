# Scam Shield workflow contract

This is the authoritative contract for release precedence, transaction ownership, evidence, recovery and authorization. Module documents describe their interfaces; they must implement this contract. These are application requirements, not a claim that runtime code exists in this build pack.

## Release policy

Evaluate in this order, with a current local watchlist read and uncached KYT screening:

1. Prohibited destination (sanctioned, high KYT, scam category, watchlist): `blocked`. Close an open case as blocked. Staff cannot override.
2. Recorded warning or unresolved evidence: `awaiting_callback`, with a fraud/security case created in the same transaction. Screening failure never suppresses that case.
3. Screening/rules unavailable: retain protection; never authorize signing. Check states return to `held_for_check`; reviewed/cooling/queued sends retain their state with no valid authorization and a durable retry job. UI shows a safety-check delay.
4. Incomplete check or unprocessed customer messages: no automatic release.
5. Medium KYT or residual score >= 80: fraud review. The lab limit is versioned, not a production calibration claim.
6. Complete all-no evidence, no prior warning, low KYT and residual below limit: eligible for rules release to cooling-off for first use, otherwise queue.

Residual features are rebuilt at evaluation, excluding the current send, under the original valid rule version. No version available means evaluation unavailable, never score zero. A policy suspension invalidates outstanding authorizations; recompute under an explicitly recorded replacement version or retain the hold. Emergency watchlist additions apply to every version.

KYT cache is allowed for informational reads for ten minutes. Evaluation, staff release, cooling-off expiry and signing claim bypass it. A signing authorization expires after 60 seconds in the lab, binds the send version, evidence revision, rule hash and screening result, and is invalidated by new evidence or a local watchlist/policy change. Production freshness is a separate approval gate. The atomic claim rechecks those bindings. Vendor findings that change after a fresh screen remain a documented residual risk.

Staff release requires the latest callback to be reached at the trusted phone on file, outcome `genuine_confirmed`, and two different authorized officers approving the current evidence revision. New evidence or another callback invalidates old approvals. Staff cannot release on medium/unavailable/prohibited screening. First-use cooling-off is preserved; no staff waiver in this slice. A check with a `remote_access` or `told_what_to_say` signal is severe: its scammer may be watching the screen or coaching the answers, so one callback is weaker proof. Release then also needs two successful callbacks (phone on file, reached, `genuine_confirmed`), the second at least `LAB_SECOND_CALLBACK_MIN_GAP_SECONDS` (lab default 600) after the first, with both approvals given after the second callback, and the send always goes through cooling-off, even to a known address. Without the second callback, approval is refused with `callback_required`. A send waiting in `awaiting_callback` is cancelled by `system` after `LAB_MAX_HOLD_SECONDS` (lab default 86400, 24 hours) from entering that state; funds return and the customer is told. A hold is never auto-released. The hold screen and the first callback message carry the "how our call works" notice: the call is only about this held send, goes to the number ending in the last four digits on the account, and never asks for passwords, codes, installing anything or moving money; if unsure, hang up and use the official support number or the app. A customer may create at most `SCAM_CHECKS_PER_HOUR` (default 5) sends that need a check per account per hour; a further one is refused with `limit_reached` before any reservation is made (TM-17). Callback approval ends the active check only after all accepted customer messages have been processed and reviewed.

## Module ownership

`workflow` coordinates `risk`, `transfers`, `cases` and `agentbridge`. These modules do not import one another's concrete types. Risk takes a risk-owned ScoreInput and returns a Decision. Transfers accepts transfer-owned commands; workflow translates decisions into commands. Each module writes only its own tables using the caller's transaction. `workflow` is the only production caller that coordinates release; HTTP/MCP handlers never mutate state directly.

Lock order for existing aggregates: send, scam check, case, balance. Create locks the account/asset balance before creating the new send, which is not visible to competing workflows until commit. External KYT/custody calls happen outside transactions; re-read versions and revalidate guards before committing their results.

## Durable operations

| Operation | Atomic changes | Recovery |
| --- | --- | --- |
| Create send | Validate amount/network/precision; lock available asset balance; reserve amount; insert scoring send, scoring job, idempotency result and outbox | Worker resumes the existing scoring job; duplicate create never reserves twice |
| Apply initial score | Revalidate send version; persist attempt/input snapshot; route through transfers; log/outbox | Lease-expired scoring jobs retry; terminal sends are ignored |
| Record evidence | Verify provenance; append observation; increment evidence revision; invalidate old approvals; persist warning; create/update case and state/outbox when required | Same key/payload returns original response before current-state validation |
| Finalize check | Lock check and send; require no unprocessed accepted messages; apply release policy and record completion | Network failure creates retry job, not a fabricated score |
| Staff approval | Lock send/check/case; append current approval; evaluate distinct identities/latest callback; apply authorized state and events | Concurrent approvers serialize; cancellation cannot be reversed |
| Cancel/reject/block | Transition once; release reservation once; close case/check; log/outbox | Retried operation returns the original result |
| Claim signing | Check queue and fresh authorization; persist operation ID and lease; transition to signing | Reconcile lease-expired attempts with the provider using the same operation ID |
| Settle | Confirm provider outcome; transition; consume or release reservation exactly once | Unknown outcomes retain reservation and recoverable attempt |

Balances: `amount` is owned asset quantity, `held` is reserved quantity, available = amount - held. Reserve atomically when creating a send. On confirmation subtract amount and held; on confirmed final failure/cancel/block subtract held only. Unknown provider outcomes retain the reservation. Fees are zero for fake custody; production requires a fee-aware reservation adapter and acceptance tests.

Idempotency is scoped by authenticated principal, operation and key. Store a canonical payload hash and original response in the business transaction. Different payload under the same key is conflict. Authenticate/authorize before reading stored responses; replay the successful response before checking mutable state. No idempotency record may expire before its business operation is reconciled.

Signing: `signing` with attempt status `unknown` means query the provider, never submit under another ID. Provider-confirmed non-submission may fail the send and release funds. Provider-confirmed submission advances to submitted. A fake must implement identical operation-ID semantics and injectable lost responses/crashes. Only a definitive terminal failure permits releasing a submitted reservation.

## Evidence and channel ownership

One scam check spans chat and form. Persist the customer message before invoking a model. Serialize processing by thread sequence and checkpoint revision; simultaneous browser tabs cannot skip or reorder questions. A pending/unprocessed message prevents release. Runtime timeout or kill switch is reported through the trusted agentbridge failure endpoint; a watchdog covers a dead runtime.

`record_scam_answers` v2 supports `append` and `finalize`. Append actual observations after every classified reply, including re-asks. A first unclear observation is unresolved, blocks automatic release, and creates a review case; a later no does not silently erase it. Earlier yes/signals remain warning evidence. Finalization never fabricates an answer for an unasked question. Q5 yes uses `remote_access` completion and stops further questions; limits/failure use their explicit completion reason.

Evidence validity: customer role; same account, send and thread; answer associated with a delivered question and reply-to message; exact stored text; quote is an exact substring; no duplicate observation for the same question/message. Structured quick replies retain server-recorded values. Classifications are model-derived evidence, not a proof of semantic correctness. An attacker manipulating classification can influence eligibility; this remains a safety eval and production risk gate. Model output can only add review: it can open or keep a review and never clears one. A signal's quote is an exact substring of the cited customer message or, with `source: send_note`, of the stored send note.

Any warning immediately creates the case through Go workflow. The agent's handoff tool enriches that existing case and cannot be required for its existence. The conversation may continue in `awaiting_callback` until completion (except Q5 early stop). Staff cannot approve while accepted messages remain unprocessed. An abandoned incomplete check escalates after 15 minutes in the lab; waiting for a customer is distinct from an in-flight model timeout.

Startup without pause after 30 seconds selects form. Runtime failure, kill switch or 30-second processing deadline selects form immediately when detected, including after pause. A known warning selects review and preserves the case. Form owns completion once selected; a late agent exits without withdrawing it. All-no form answers cannot overwrite earlier warnings or unprocessed chat. The worker resolves outstanding processing failures as unresolved evidence before form finalization. Form submissions and agent writes use revision guards; only one completion commits.

Form questions (approved text, F1–F3):

| ID | English | Spanish |
| --- | --- | --- |
| F1 | Did someone you have only met online or never met in person ask you to make this send? | ¿Alguien que conociste solo por internet o nunca has visto en persona te pidió hacer este envío? |
| F2 | Is anyone pressuring you or asking for secrecy, promising profits or recovery of lost money, or claiming to be from an organization and telling you to move money? | ¿Alguien te presiona o pide secreto, promete ganancias o recuperar dinero perdido, o dice representar a una organización y te pide mover dinero? |
| F3 | Has anyone asked to install an app, share your screen, access your device or account, or told you how to answer us? | ¿Alguien te pidió instalar una aplicación, compartir pantalla, acceder a tu dispositivo o cuenta, o te dijo cómo respondernos? |

Store actual F1–F3 observations as server-created customer messages; do not synthesize six chat answers. All false completes the form coverage only. Any true is a warning. Both languages require native-speaker review before production.

## Identity and output

Run token claims: issuer, audience, expiry (60 seconds), token ID, account ID, agent ID, run ID, send ID, thread ID, locale (`en` or `es`, from the account) and allowed tools. Verify at MCP and Go, including membership of every referenced resource. The trusted worker supplies a trigger ID; agentbridge verifies the event/message exists, derives ownership, atomically creates/reuses the thread/run, and issues or renews a token. A random send ID plus service credential is insufficient authorization.

Agentbridge service credentials and output publication are runtime capabilities, absent from model tool scope. Runtime must buffer, validate and persist complete output before publication; streaming unvalidated tokens is forbidden. The publication endpoint checks run/thread binding and server-side output policy again; `output_validated=true` is not trusted as proof. SSE carries complete messages or typing events, stable IDs and cursors. On expired cursor return conflict and require a snapshot fetch before resuming.

App sessions: HttpOnly, SameSite=Lax cookies; Secure outside localhost. Cookie mutations require a session-bound CSRF token and allowed Origin. Role-picker login is lab-only and Origin-checked. Staff actions require fraud role; lab controls require admin; each customer query filters by account. Go validates monetary precision (BTC 8, ETH 18, USDC 6), network pairing and available funds regardless of browser validation.

## Events and privacy

Outbox delivery is at least once. Stable event IDs survive relay retry. Consumers insert `(consumer,event_id)` into inbox in the same transaction as effects; commit offsets afterward. Preserve aggregate version ordering and ignore already-applied stale versions. A unique thread does not replace message/run deduplication.

Raw addresses stay in restricted transfers columns. Destination reference = `dref_` + full lowercase HMAC-SHA256 hex of UTF-8 `network + NUL + lowercase(address)`. Lab fixtures use `marai-scam-shield-fixtures-v2`; production injects a managed key and must define rotation/reindexing before use. Ethereum testnet use is enforced by chain selection, not address text. See generator test vectors.

Chat, approval notes, callbacks, blocked outputs and model summaries are restricted. No raw content in logs/traces/audit details. Authorized staff views may show it escaped. Lab reset removes all such records, jobs, inbox/idempotency records and reservations after quiescing workers, then restores seeded balances/history. Production retention, access logging, deletion exceptions and key rotation require explicit policy before real data; the lab is synthetic only.

## Canonical state transitions

`config/risk/send_states.json` is authoritative. `tools/scamshield/gen_states.py` generates the table below and the SQL state check. Every guard is implemented in workflow and tested with both permitted and refused cases. Terminal states have no outgoing transitions.

<!-- STATES:START -->
| From | To | Actors | Guard |
| --- | --- | --- | --- |
| `scoring` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `held_for_check` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `paused_scam_check` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `fallback_form` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `awaiting_callback` | `cancelled` | customer, staff, system | `cancel_authorized_or_hold_limit_and_no_signing_claim` |
| `cooling_off` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `queued` | `cancelled` | customer, staff | `cancel_authorized_and_no_signing_claim` |
| `scoring` | `blocked` | system | `initial_decision_and_valid_reservation` |
| `scoring` | `queued` | system | `initial_decision_and_valid_reservation` |
| `scoring` | `cooling_off` | system | `initial_decision_and_valid_reservation` |
| `scoring` | `held_for_check` | system | `initial_decision_and_valid_reservation` |
| `held_for_check` | `paused_scam_check` | agent | `run_bound_to_send_and_agent_channel` |
| `held_for_check` | `fallback_form` | system | `agent_start_deadline_or_unavailable` |
| `paused_scam_check` | `fallback_form` | system | `run_failed_or_processing_deadline_or_kill_switch` |
| `held_for_check` | `blocked` | rules | `current_evidence_and_release_policy` |
| `held_for_check` | `awaiting_callback` | rules | `current_evidence_and_release_policy` |
| `held_for_check` | `cooling_off` | rules | `current_evidence_and_release_policy` |
| `held_for_check` | `queued` | rules | `current_evidence_and_release_policy` |
| `paused_scam_check` | `blocked` | rules | `current_evidence_and_release_policy` |
| `paused_scam_check` | `awaiting_callback` | rules | `current_evidence_and_release_policy` |
| `paused_scam_check` | `cooling_off` | rules | `current_evidence_and_release_policy` |
| `paused_scam_check` | `queued` | rules | `current_evidence_and_release_policy` |
| `fallback_form` | `blocked` | rules | `current_evidence_and_release_policy` |
| `fallback_form` | `awaiting_callback` | rules | `current_evidence_and_release_policy` |
| `fallback_form` | `cooling_off` | rules | `current_evidence_and_release_policy` |
| `fallback_form` | `queued` | rules | `current_evidence_and_release_policy` |
| `paused_scam_check` | `held_for_check` | rules | `screening_unavailable_without_warning` |
| `fallback_form` | `held_for_check` | rules | `screening_unavailable_without_warning` |
| `awaiting_callback` | `blocked` | rules | `current_prohibited_destination` |
| `cooling_off` | `blocked` | rules | `current_prohibited_destination` |
| `queued` | `blocked` | rules | `current_prohibited_destination` |
| `awaiting_callback` | `queued` | staff | `two_current_approvals_callbacks_fresh_low_screening_known_address_no_severe_signal` |
| `awaiting_callback` | `cooling_off` | staff | `two_current_approvals_callbacks_and_fresh_low_screening` |
| `cooling_off` | `queued` | system | `timer_expired_and_fresh_low_screening` |
| `cooling_off` | `awaiting_callback` | rules | `new_warning_or_medium_screening` |
| `queued` | `awaiting_callback` | rules | `new_warning_or_medium_screening` |
| `queued` | `signing` | system | `fresh_low_screening_current_authorization_valid_reservation` |
| `signing` | `submitted` | system | `custody_operation_confirmed_submitted` |
| `signing` | `failed` | system | `provider_confirms_never_submitted` |
| `submitted` | `confirmed` | system | `provider_confirms_final_success` |
| `submitted` | `failed` | system | `provider_confirms_final_failure` |
<!-- STATES:END -->
