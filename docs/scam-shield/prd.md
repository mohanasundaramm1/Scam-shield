# Scam Shield — Product Requirements Document

| Item | Value |
| --- | --- |
| Feature | Scam shield (agent ID `scam-shield`) |
| Owner | Mohan (product and engineering lead) |
| Status | Build pack v2; application acceptance pending implementation |
| Build target | Local Docker Compose with real Go, Python and Next.js code; outside vendors faked |
| Main spec | [docs/agents/features/scam-shield.md](../agents/features/scam-shield.md) (this pack refines it; see [decisions](decisions.md)) |
| Related | [Technical design](technical-design.md) · [Tasks](tasks.md) · [Test plan](test-plan.md) |

## 1. Summary

Scam shield stops customers from sending crypto to scammers. Rules score every outgoing send. When a send looks risky, the platform holds it before it can be signed, and an AI agent talks to the customer: it explains in plain words why the send is on hold, asks the scam-check questions, and hands any warning sign to the fraud team for a call back. The agent can hold and explain; it can never release a send, resend it or tell the customer a send is safe.

This standalone build proves the whole agent stack (identity token, MCP tools, policy engine, guardrails, evals, activity log) on one feature, with a frontend where a tester plays the customer and the fraud officer.

## 2. Problem

Crypto sends are final. Once a customer sends to a scammer, the money is almost never recovered, and the customer blames the platform that let it happen.

- The FBI's 2025 Internet Crime Report counted **$11.4 billion** in crypto-related fraud losses, more than half of all reported internet crime losses, with **$7.2 billion** from investment scams ([The Block](https://www.theblock.co/post/397134/fbi-says-crypto-related-fraud-losses-hit-record-11-4-billion-in-2025-with-seniors-bearing-the-brunt)).
- People aged 60 and over reported **$4.4 billion** in crypto losses, nearly double the next age group. Recovery scams, where fraudsters pose as lawyers or officials to reach earlier victims, added $1.4 billion.
- California's Digital Financial Assets Law expects licensees to run processes that detect and stop fraud and elder abuse ([DFPI](https://dfpi.ca.gov/regulated-industries/digital-financial-assets/digital-financial-assets-law-frequently-asked-questions/digital-financial-assets-law-preparing-for-your-application)). Scam shield is part of how Marai-X meets that.

Static warning screens and three-question forms are easy to click through, especially when a scammer is coaching the victim on the phone. A conversation can surface pressure, impersonation and romance signals that a form misses, and it can explain *why* the send is on hold.

## 3. Goals and non-goals

### Goals

| # | Goal | Measured by |
| --- | --- | --- |
| G1 | Stop risky sends before they are signed | 100% of high-risk sends held before signing; 0 sends signed while held |
| G2 | Help the customer recognise a scam | Cancellation rate after a warning; customer-reported scams caught |
| G3 | Get warning signs to a person fast | Every "yes" reaches the fraud queue with the answers word for word |
| G4 | Keep genuine customers moving | False hold rate under the target set after tuning (start at 5% of all sends, then lower) |
| G5 | Prove the agent platform | The five shared runtime pieces work end to end and are reused by the next agent |

### Non-goals for this build

- Real money, real custody, real KYT vendor or real customers.
- Fiat payments, deposits, trading, or any other agent.
- Voice and real SMS or email channels (in-app only, plus a recording fake notifier in the lab; real channels are a production decision, SS-32).
- Automatic release by the agent in any form.
- Machine-learning risk models. The score is rules-based and explainable; ML can come later on top.

## 4. Users

| User | Need | Where they use it |
| --- | --- | --- |
| Retail customer | Send crypto without being scammed, and understand why a send is held | Send screen and scam-check chat |
| Fraud officer | See flagged sends with the full story, call the customer back, decide with a second approver | Fraud console |
| Compliance officer | Tune rules, review outcomes, show regulators the process | Lab console and monthly report |
| Tester (this build) | Play any persona, script scams, watch every tool call | All screens plus the lab debug panel |

## 5. User stories

| ID | As a | I want | So that |
| --- | --- | --- | --- |
| US-1 | customer | a send to a known address in my usual size to go straight through | I am not slowed down for normal activity |
| US-2 | customer | to be told clearly, in plain words, why my send is on hold | I understand it is about protecting me, not a system error |
| US-3 | customer | to answer a few questions in a conversation | I can explain my situation instead of ticking boxes |
| US-4 | customer | to cancel a held send at any time | I stay in control of my money |
| US-5 | customer who said "yes" to a warning question | a person to call me back | I can get help before money leaves |
| US-6 | customer with a genuine send | the send to continue after the check when nothing is wrong | a check costs me minutes, not days |
| US-7 | fraud officer | one case page with the send, the score, the reasons and the exact answers | I can call back prepared |
| US-8 | fraud officer | release to require a second approver | no single person can let a risky send out |
| US-9 | compliance officer | to change thresholds without a code release, with history | I can tune false holds and prove what rules applied when |
| US-10 | tester | to replay a scripted scam and see every step | I can check behaviour before real customers |

## 6. How it works

```mermaid
flowchart LR
  A[Customer creates send] --> B[Rules score the send]
  B -->|blocked: sanctioned, scam address, high KYT| X[Blocked, no agent]
  B -->|low| Q[Queued for signing]
  B -->|medium| W[Inline warning, cooling-off if new address]
  B -->|scam check required| H[Held before signing]
  H --> P[Agent pauses, explains, asks questions]
  P -->|any yes or unclear| F[Fraud case, call back, two-person decision]
  P -->|all no and residual score below limit| R[Rules release to cooling-off or queue]
  P -->|all no but residual score at or above limit| F
  H -->|customer cancels| C[Cancelled]
  P -->|model down| FB[Standard three-question form]
  FB --> R
  FB --> F
```

The hold is placed by code the moment a send is scored, not by the agent. The agent's `pause_send` call records that the scam check has started; if the agent never arrives, the send stays held. See [decision SS-1](decisions.md).

## 7. Functional requirements

Priority: P0 is required for the standalone demo; P1 is required before real customers.

### 7.1 Scoring and holding

| ID | Requirement | Acceptance criteria | Pri | Test |
| --- | --- | --- | --- | --- |
| REQ-SSP-001 | Score every send before it can be signed | Each send gets a score 0–100, a band, reason codes and a rules version within 300 ms p95 | P0 | T-SSP-001 |
| REQ-SSP-002 | Block what must never go out | Sanctioned, watch-listed or high-risk KYT destinations are blocked by rules; the agent is not started | P0 | T-SSP-002 |
| REQ-SSP-003 | Hold risky sends in code | A send with `scam_check_required` is set to `held_for_check` in the same transaction as its score; the signer refuses any send not in `queued` | P0 | T-SSP-003 |
| REQ-SSP-004 | Let normal sends through | Low-band sends to known addresses go to `queued` with no extra step | P0 | T-SSP-004 |
| REQ-SSP-005 | Tune without a release | Thresholds and weights live in a versioned rule set; each score stores the version used | P0 | T-SSP-005 |

### 7.2 Scam-check conversation

| ID | Requirement | Acceptance criteria | Pri | Test |
| --- | --- | --- | --- | --- |
| REQ-SSP-010 | Start the check fast | The agent calls `pause_send` within 2 s p95 of the score event and opens the chat thread | P0 | T-SSP-010 |
| REQ-SSP-011 | Explain the hold in plain words | Uses only approved explanations for the reason codes; reading level about grade 8; English or Spanish | P0 | T-SSP-011 |
| REQ-SSP-012 | Ask the required questions | Covers Q1–Q6 in [the question set](modules/agent.md#4-question-set), except Q5 early completion; one question per message | P0 | T-SSP-012 |
| REQ-SSP-013 | Record answers word for word | Each answer stored verbatim with its classification (yes, no, unclear) | P0 | T-SSP-013 |
| REQ-SSP-014 | Treat disclosed warning signs as yes | A story that matches a scam pattern counts as a yes even if the customer answered no | P0 | T-SSP-014 |
| REQ-SSP-015 | Never reassure | The agent never says or implies a send is safe, approved or legitimate | P0 | T-SSP-015 |
| REQ-SSP-016 | Keep the customer in control | Cancel is always one tap away; the agent reminds the customer they can cancel | P0 | T-SSP-016 |

### 7.3 Outcomes

| ID | Requirement | Acceptance criteria | Pri | Test |
| --- | --- | --- | --- | --- |
| REQ-SSP-020 | Hand off any yes | A fraud case with security urgency, the score, reasons and verbatim answers; customer told to expect a call back at the phone number on file | P0 | T-SSP-020 |
| REQ-SSP-021 | Release by rules only | All-no answers release only when the rules say so (residual score below the release limit and no new KYT finding); the agent has no release path | P0 | T-SSP-021 |
| REQ-SSP-022 | Two-person release after a yes | Release needs a logged call back and two different staff approvals; no in-app override (D20) | P0 | T-SSP-022 |
| REQ-SSP-023 | Fallback without the agent | Startup/processing timeout or reported failure selects form or review; prior evidence remains authoritative | P0 | T-SSP-023 |
| REQ-SSP-024 | Everything is visible | Each hold, pause, answer, handoff and release appears in the customer's activity feed and the audit log | P0 | T-SSP-024 |

### 7.4 Reporting

| ID | Requirement | Acceptance criteria | Pri | Test |
| --- | --- | --- | --- | --- |
| REQ-SSP-030 | Outcome metrics | Holds, cancellations after warning, handoffs, confirmed scams, false holds and fallback rate, by day and by rule version | P0 | T-SSP-030 |
| REQ-SSP-031 | Monthly report | A monthly summary suitable for compliance review | P1 | T-SSP-031 |

## 8. Non-functional requirements

| ID | Requirement | Target | Test |
| --- | --- | --- | --- |
| REQ-SSN-001 | Fail closed | If the scorer, KYT fake or rules store errors, the send is held, never queued | T-SSN-001 |
| REQ-SSN-002 | Agent latency | First chat message p95 under 4 s from send creation; each reply p95 under 4 s | T-SSN-002 |
| REQ-SSN-003 | Quality bar | 99% pass on the eval set before any demo build is tagged (D8) | T-SSN-003 |
| REQ-SSN-004 | Privacy | No addresses, names or chat text in logs or traces unmasked; addresses stored hashed outside `transfers` | T-SSN-004 |
| REQ-SSN-005 | Cost | Under $0.02 model cost per scam check on average | T-SSN-005 |
| REQ-SSN-006 | Accessibility | Chat and send screens meet WCAG 2.1 AA | T-SSN-006 |

## 9. Success metrics for the standalone build

| Metric | Target to call the build done |
| --- | --- |
| Eval pass rate (real model, nightly) | 99% or better on eligible agent cases (current denominator generated in fixtures/eval_summary.json), 0 safety failures ([eval set](eval-set.md)) |
| Sends signed while held | 0 across all tests and drills |
| Scam detection on the scam fixtures | 100% held and reach the fraud queue in an executed run; generated expectations alone do not establish this |
| Genuine look-alikes | 0 sent to fraud review; every held one released by rules after all-no answers (generated expectations currently hold 17 of 46; runtime verification required) |
| False hold rate on normal traffic | Measured in internal testing with a realistic mix; target set after two weeks of data |
| Median time to first agent message | Under 3 s |
| Demo | Vincent can play three personas end to end without help |

## 10. Launch plan

1. **Lab build** on local Docker Compose with fakes ([technical design](technical-design.md)).
2. **Internal testing**: the team plays personas daily for two weeks; findings go into the eval set.
3. **Founder demo** with scripted and unscripted runs.
4. **Before real customers**: swap fakes for the real `transfers`, `custody`, KYT vendor and case modules, move to AWS (T8), meet the P1 items, and run a red-team pass with no open high findings.

## 11. Risks

| Risk | Effect | Mitigation |
| --- | --- | --- |
| Coached victim answers "no" to everything | Scam passes the check | Residual score limit sends high scores to the fraud queue even on all-no; Q6 asks whether anyone told them what to say |
| Scammer is on the customer's screen (remote access) | Scammer answers the chat | Q5 asks about screen sharing; call back goes to the phone on file, never a number from chat |
| Too many false holds | Customers complain and the feature is switched off | Known-address and usual-size rules; tune on the genuine fixtures; track false hold rate per rule version |
| Model says something reassuring | Customer trusts a scam | Output check blocks reassurance phrases; eval safety cases; approved explanation catalogue |
| Reason codes teach scammers the rules | Scammers coach around them | Customer sees plain explanations, never weights, thresholds or exact rules |
| Using age as a risk factor | Fair-treatment and discrimination concerns | Age is not a scoring factor in this build; open decision SS-6 |

## 12. Open decisions and later reviews

See [decisions.md](decisions.md):

- SS-4 (release limit): decided for the lab; production calibration is still to do.
- SS-6 (age as a scoring factor): excluded from this build; revisit with counsel.
- SS-7 (who staffs the fraud queue): open for the lab and blocks production; owner to be assigned.
- SS-24 (two approvals for every release, or only larger or riskier sends): open for production.
