# Module spec — Cases slice: fraud queue and two-person release (Go)

| Item | Value |
| --- | --- |
| Module | `ops-admin` cases (scam shield slice) |
| Requirement code | `SSC` |
| Code lives in | `backend/internal/modules/opsadmin/cases/` |
| Main spec | [docs/platform/ops-admin.md](../../platform/ops-admin.md) |
| Decision | D20 (no in-app override; two-person release after a call back) |

## 1. Purpose

Give fraud officers one place to see every send that needs a person, record the call back, and make a release decision that needs two different people; one officer may reject.

## 2. Service interface

| Function | Signature | Does | Who may call |
| --- | --- | --- | --- |
| `OpenHandoff` | `(in HandoffInput, actor Actor, idem IdemKey) (CaseID, SLA, error)` | Opens a case (backs `create_ticket_handoff`); one open fraud case per send | Internal API |
| `OpenFromOutcome` | `(tx db.Tx, send SendID, outcome CaseOutcome) (CaseID, error)` | Opens/updates a case atomically for every review outcome, including incremental agent evidence | Go workflow |
| `List` | `(queue Queue, status Status, page Page) ([]CaseSummary, error)` | Queue view sorted by urgency then age | Staff |
| `Get` | `(id CaseID) (CaseDetail, error)` | Send, score, reasons, answers verbatim, agent summary, history, events | Staff |
| `LogCallback` | `(id CaseID, in Callback, staff StaffID) error` | Records call attempt: phone on file used (yes or no), reached, outcome, notes | Staff |
| `Approve` | `(tx db.Tx, id CaseID, staff StaffID, revision int64, callback CallbackID, note string) (ApprovalID, error)` | Records an approval; on the second distinct approver with a logged successful call back, returns approval eligibility to Go workflow | Staff |
| `Reject` | `(id CaseID, staff StaffID, reason RejectReason, confirmedScam bool) error` | Records rejection; workflow cancels send and updates watchlist atomically | Staff |

## 3. Rules

1. The two approvers must be different staff users. The same user approving the same evidence revision and callback twice is refused (successful idempotent retries return the original result).
2. Release needs the latest call back with `used_phone_on_file=true`, `reached=true`, `outcome=genuine_confirmed` and the current evidence revision. A call to a number given in chat does not count.
3. New evidence or another callback invalidates approvals; serialize both officers using send/check/case locks. Fresh low KYT, valid reservation and no unprocessed messages are mandatory; preserve first-use cooling-off.
4. A customer cancel closes the case automatically with outcome `customer_cancelled`.
5. SLA in the lab: security urgency 15 minutes; shown on the queue with a timer. Production target follows the support hours decision (business hours, money cases same day).
6. The agent summary on the case is shown as untrusted text (it came from a model that read customer text) and is never rendered as HTML.
7. Severe signals: when `remote_access` or `told_what_to_say` is recorded, release needs two successful callbacks at least `LAB_SECOND_CALLBACK_MIN_GAP_SECONDS` apart (lab default 600; production value is a compliance decision), and both approvals must come after the second callback. Without it, `Approve` is refused with `callback_required`. The send then goes to `cooling_off` even for a known address. Reference: `staff_release_target` in `tools/scamshield/scorer_ref.py`.

## 4. Case detail contents

| Section | Content |
| --- | --- |
| Header | Case ID, urgency, SLA timer, state, persona or customer name; a "second callback required" notice with the earliest time it can be logged, when a severe signal is recorded |
| Send | Asset, amount, USD value, destination ref, first use, note (escaped) |
| Score | Score, band, reason codes, rule set version, KYT result |
| Scam check | Each question, the verbatim answer, classification, any disclosed signal with the quote that triggered it |
| Agent summary | Structured summary from `create_ticket_handoff` |
| History | Last 90 days of sends with median |
| Timeline | Every state change, call back and approval |
| Actions | Log call back, Approve, Reject (with "confirmed scam" tick box) |

## 5. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSC-001 | One case per send | A second handoff for the same send returns the existing case | T-SSC-001 |
| REQ-SSC-002 | Two distinct approvers | Same user twice refused; release happens only on the second distinct approval | T-SSC-002 |
| REQ-SSC-003 | Call back required | Release refused without a successful call back to the phone on file | T-SSC-003 |
| REQ-SSC-004 | Confirmed scam feeds the watchlist | Reject with `confirmedScam` adds the address; a new send to it is blocked | T-SSC-004 |
| REQ-SSC-005 | Answers shown verbatim and escaped | Case page shows the exact text; HTML in answers renders as text | T-SSC-005 |
| REQ-SSC-006 | Severe signals need a second callback | With `remote_access` or `told_what_to_say` recorded, approval is refused with `callback_required` until a second successful callback at least the configured gap after the first; the send then goes to `cooling_off` even for a known address | T-SSC-006 |
