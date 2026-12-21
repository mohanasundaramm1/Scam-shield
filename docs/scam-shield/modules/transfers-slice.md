# Module spec — Transfers slice (Go)

| Item | Value |
| --- | --- |
| Module | `transfers` (scam shield slice) |
| Requirement code | `SSX` |
| Code lives in | `backend/internal/modules/transfers/` |
| Main spec | [docs/platform/transfers.md](../../platform/transfers.md) (REQ-XFR-001 to 004) |

## 1. Purpose

Own the life of an outgoing crypto send: create it, get it scored, hold it, record the scam-check pause, release it only through rules or two staff, let the customer cancel, and hand it to the signer only when it is `queued`.

## 2. Service interface (`api.go`)

| Function | Signature | Does | Who may call |
| --- | --- | --- | --- |
| `CreateSend` | `(tx db.Tx, acct AccountID, in SendInput, idem IdemKey) (SendView, error)` | Inserts scoring send and reservation inside workflow transaction; workflow coordinates screening/routing | Go workflow for customer create only. |
| `GetSend` | `(acct AccountID, send SendID) (SendView, error)` | Current state, band, reasons, thread ID | Go `api`; internal API |
| `ListSends` | `(acct AccountID, days int) ([]SendSummary, Median, error)` | History for `get_send_history` | Internal API |
| `Pause` | `(send SendID, reason ReasonCode, actor Actor, idem IdemKey) (PauseResult, error)` | `held_for_check` → `paused_scam_check` | Internal API for `pause_send`; actor must be an agent |
| `MoveAfterCheck` | `(tx db.Tx, send SendID, decision DecisionCommand) error` | Applies the risk outcome | Go workflow only |
| `ShowFallbackForm` | `(send SendID) error` | Protected check → fallback; prior warnings retain review | Workflow invoked by recovery/timer worker |
| `Release` | `(tx db.Tx, send SendID, authorization ReleaseAuthorization) error` | `awaiting_callback` → `cooling_off` or `queued` | Go workflow after current approvals and screening |
| `Cancel` | `(acct AccountID, send SendID) error` | Any state before `signing` → `cancelled` | Workflow for customer cancel |
| `ExpireCoolingOff` | `(now time.Time) (int, error)` | `cooling_off` → `queued` when the timer ends | Workflow invoked by timer worker |
| `ClaimForSigning` | `(send SendID) (SignRequest, error)` | `queued` → `signing`; refuses any other state | Workflow invoked by signer loop only |

MCP cannot call direct send/release/signing handlers. Evidence submission may cause Go workflow to apply release policy. Architecture tests assert handlers delegate to the authorized workflow, with no direct mutation path. Transfers and risk do not import each other.

## 3. State machine

States and guards are in [workflow](../workflow.md#canonical-state-transitions). Reservations, signing leases and unknown provider outcomes follow its durable-operations contract. Implementation rules:

1. Transitions live in one table: `map[State][]Transition{To, AllowedActors, Guard}`. No other code sets `state`.
2. Each transition runs `UPDATE crypto_sends SET state=$new, version=version+1 WHERE send_id=$id AND state=$old AND version=$v`. Zero rows updated means someone else moved it; return `ErrConflict` and re-read.
3. The same transaction inserts `send_state_log` and an outbox row for `transfers.send_state.v1`.
4. Terminal states: `blocked`, `cancelled`, `confirmed`, `failed`. Nothing leaves them.

### Pause semantics

| Current state | `Pause` result |
| --- | --- |
| `held_for_check` | Moves to `paused_scam_check`; returns `paused` |
| `paused_scam_check` (same idempotency key or not) | No change; returns `paused` |
| `scoring` | No change; refused with `not_allowed`. The agent starts only after the score event, so this is an early or duplicate trigger and the caller retries later |
| `fallback_form` | No change; returns `already_final`; the form owns completion |
| Any terminal state, `awaiting_callback`, `cooling_off`, `queued`, `signing`, `submitted` | No change; returns `already_final` |

### Signing guard

`ClaimForSigning` is the only way into `signing`. The fake signer polls `queued` sends every second, calls `ClaimForSigning`, then signs with the fake custody port. A second defence: the fake custody port itself re-reads the send state through `transfers.GetSend` and refuses anything that is not `signing`. Every refusal increments `signer_refusals_total{reason}`: `never_queued` for a send in a state that cannot follow `queued` (`scoring`, `held_for_check`, `paused_scam_check`, `fallback_form`, `cooling_off`), `moved_on` for a send that legitimately left `queued` first (cancelled, blocked, `awaiting_callback` after a new warning, or already claimed). A `never_queued` refusal raises the alert, because something upstream offered the signer a send it should never have seen. An actual invariant breach increments `send_signed_while_held_total` and also raises the alert.

## 4. Data

`transfers.crypto_sends` key columns: `send_id`, `account_id`, `asset`, `network`, `amount` (NUMERIC), `amount_usd` (NUMERIC), `destination_address` (restricted), `destination_ref`, `first_use`, `note` (restricted), `state`, `version`, `idempotency_key` (unique per account), `thread_id`, `created_at`, `updated_at`. Full DDL in [scam_shield.sql](../../../api/sql/scam_shield.sql).

## 5. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSX-001 | Idempotent create | Same account/key/payload return the first send; resume pending scoring, never create another send/reservation | T-SSX-001 |
| REQ-SSX-002 | Only allowed transitions | Every pair not in the table is refused; tested exhaustively | T-SSX-002 |
| REQ-SSX-003 | Nothing signs unless queued | `ClaimForSigning` refuses every other state; fake custody double-checks | T-SSX-003 |
| REQ-SSX-004 | No agent route to money | Architecture test proves the internal router has no direct money mutation; evidence is evaluated by Go workflow | T-SSX-004 |
| REQ-SSX-005 | Cancel until signing | Cancel works from every non-terminal state before `signing` and releases the hold | T-SSX-005 |
| REQ-SSX-006 | Concurrency safe | 100 parallel `Pause` and `Cancel` calls on one send end in exactly one consistent state | T-SSX-006 |
| REQ-SSX-007 | Audit trail | Every transition has a log row and an event with actor, reason and rule version | T-SSX-007 |
| REQ-SSX-008 | Fallback timer | Startup deadline or processing failure selects form; warnings remain in review | T-SSX-008 |
| REQ-SSX-009 | Hold limit | A send in `awaiting_callback` is cancelled by `system` after `LAB_MAX_HOLD_SECONDS` and its funds return; it is never released; a claim already in progress wins | T-SSX-009 |
| REQ-SSX-010 | Risky-send rate limit | The sixth send needing a check for one account within an hour is refused with `limit_reached` and creates no reservation | T-SSX-010 |
