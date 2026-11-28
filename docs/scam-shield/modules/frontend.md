# Module spec — Scam Shield Lab frontend (Next.js)

| Item | Value |
| --- | --- |
| App | `apps/lab` (Next.js App Router, TypeScript, strict) |
| Requirement code | `SSF` |
| API client | Generated from [scam-shield-app.yaml](../../../api/openapi/scam-shield-app.yaml) with openapi-typescript |
| Moves later to | Customer screens → `apps/web` and Expo; fraud console → `apps/ops` |

## 1. Purpose

Let a tester play a customer making a send and going through the scam check, play two fraud officers handling the case, and watch every step underneath. The customer screens look and read like the real product; the lab panel is test-only.

## 2. Routes

| Route | Who | What |
| --- | --- | --- |
| `/` | Anyone | Pick a role: customer persona, fraud officer A or B, lab admin |
| `/send` | Customer | Balance, recent sends, send form |
| `/send/[sendId]` | Customer | Send status card, scam-check chat, cancel button |
| `/activity` | Customer | Activity feed: holds, agent actions, outcomes |
| `/fraud` | Fraud officer | Queue with SLA timers |
| `/fraud/[caseId]` | Fraud officer | Case detail, call back log, approve or reject |
| `/lab` | Lab admin | Live event stream, tool calls, model route, metrics, reset |
| `/lab/rules` | Lab admin | Active rule set, edit and activate new version, diff, history |
| `/lab/scenarios` | Lab admin | Run an eval case through the real UI (auto-types the customer script) |

## 3. Screens

### 3.1 Role picker (`/`)

Cards for each persona from [fixtures/personas.json](../../../fixtures/personas.json) showing name, one-line story, balance and send habit; plus "Fraud officer A", "Fraud officer B" and "Lab admin". Picking one calls `POST /v1/lab/login` and stores the session cookie. A banner on every page says "Lab environment — no real money".

### 3.2 Send form (`/send`)

| Field | Control | Validation |
| --- | --- | --- |
| Asset | Select: BTC, ETH, USDC (lab assets on test networks) | Required |
| Destination | Text, plus a "pick saved address" menu and a "pick a lab address" menu (clean, scam, mixer, sanctioned, medium) | Network format check |
| Amount | Decimal input with USD estimate | > 0, ≤ balance |
| Note (optional) | Text, 140 characters | Shown back escaped |
| Device | Lab-only toggle: "this device is new" | Feeds `session.device_age_hours` |

Submit calls `POST /v1/sends` with a fresh `Idempotency-Key` and goes to `/send/[sendId]`.

### 3.3 Send status and chat (`/send/[sendId]`)

Top: a status card that follows the send state from the server (SSE `GET /v1/sends/{id}/events`).

| State | Card shows |
| --- | --- |
| `scoring` | Spinner "Running safety checks" |
| `queued`, `signing`, `submitted`, `confirmed` | Progress steps; when `warning_required=true`, a yellow notice with the explanation sentences |
| `cooling_off` | "New address: this send will go out at {time}" and a countdown; Cancel |
| `held_for_check`, `paused_scam_check` | "On hold for a safety check" and the chat below; Cancel always visible |
| `fallback_form` | The three-question form (Q1, Q2–Q4 combined, Q5–Q6 combined) using approved bilingual text and F1–F3 mappings in [workflow](../workflow.md#evidence-and-channel-ownership), with yes/no radios; submit calls `POST /v1/sends/{id}/scam-check/form` |
| `awaiting_callback` | "Our fraud team will call you at the number on your account" with the phone's last 4 digits; Cancel |
| `blocked` | "We can't send to this address" with a support link; no detail on why beyond the explanation catalogue |
| `failed` | “This send failed”; show whether funds are available based on server reservation status |
| `cancelled` | "Cancelled. Your funds are available." |

Chat panel (active checks in held, paused or awaiting-callback state):

- Message list with agent and customer bubbles; complete agent messages arrive only after output validation.
- Text input with send button; Enter sends; 500-character limit.
- Quick replies "Yes" and "No" under each question.
- Typing indicator while the agent works.
- Customer text is always rendered as plain text, never HTML or Markdown.
- If the stream drops, reconnect with backoff and fetch missed messages by thread cursor.

### 3.4 Fraud queue and case (`/fraud`, `/fraud/[caseId]`)

Queue table: urgency, SLA countdown, customer, asset and amount, top reason, case age, status. Sorted by urgency then age.

Case page sections as in [cases slice §4](cases-slice.md#4-case-detail-contents). Actions:

1. **Log call back**: phone on file used (checkbox, required for release), reached (yes or no), outcome (select), notes.
2. **Approve** (disabled until a successful call back is logged); after officer A approves, the page shows "Waiting for a second approver".
3. **Reject** with reason and "confirmed scam" checkbox.

Switching roles to officer B (role picker) shows the second approval button.

### 3.5 Lab panel (`/lab`)

| Panel | Content |
| --- | --- |
| Event stream | Live list of `risk.send_scored`, `transfers.send_state`, `agent.action`, `agent.handoff` events (SSE `GET /v1/lab/events`) |
| Run inspector | For a selected send: score breakdown by factor, KYT result, each tool call (name, input hash, status, latency), model route, tokens, cost |
| Metrics | Holds, cancellations, handoffs, released by rules, fallbacks, false holds (needs the tester to mark a send "genuine" or "scam") |
| Controls | Model mode indicator, kill switch for scam shield, pause-all for the current persona, lab reset |

### 3.6 Rules editor (`/lab/rules`)

YAML editor (Monaco) with the active rule set, "Validate" (calls `POST /v1/lab/rules/validate`), "Activate" (shows a diff first), and a version history. Also "Re-score fixtures" which runs `fixtures/scorer_vectors.json` inputs against the draft and shows how many bands change.

### 3.7 Scenario runner (`/lab/scenarios`)

Pick an eval case (from `cases.jsonl`), and the admin calls `/v1/lab/scenarios/setup` with case ID to reset/freeze/apply funding and context, then logs in as its persona and creates its send, and types each customer turn when the agent asks. The tester watches the real UI. Result shown against the case's expectations.

## 4. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSF-001 | Status follows the server | Every state in the table renders; no client-side state change without a server event | T-SSF-001 |
| REQ-SSF-002 | Cancel always available before signing | Visible and working in every pre-signing state | T-SSF-002 |
| REQ-SSF-003 | Untrusted text never rendered as HTML | Script tags in notes, chat and case answers render as text | T-SSF-003 |
| REQ-SSF-004 | Fallback form works without the agent | With agents stopped, the form appears at 30 s and its answers follow the same release rules | T-SSF-004 |
| REQ-SSF-005 | Two-officer flow | Same user cannot approve twice; release only after B approves | T-SSF-005 |
| REQ-SSF-006 | Accessibility | Axe checks pass; keyboard-only flow works; chat announces new messages to screen readers (aria-live polite) | T-SSF-006 |
| REQ-SSF-007 | Mobile width | Send and chat screens usable at 375 px | T-SSF-007 |

## 5. Tech notes

- State from the server only; React Query for fetches, EventSource for SSE.
- Use the generated API types; no hand-written request or response types.
- Tailwind with design tokens shared with `apps/web` later.
- Playwright tests in `apps/lab/e2e/`, one per test-plan end-to-end scenario.
