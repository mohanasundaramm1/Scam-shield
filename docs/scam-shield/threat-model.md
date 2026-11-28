# Scam Shield — Threat model

| Item | Value |
| --- | --- |
| Scope | Send scoring, hold, scam-check chat, fraud queue, two-person release, lab app |
| Method | Assets → actors → threats by entry point → controls → residual risk |
| Review | Before the founder demo and before real customers; re-run when a tool or prompt changes |

## 1. What we protect

| Asset | Why it matters |
| --- | --- |
| Customer funds in a pending send | Crypto sends are final once signed |
| The hold | If anything can lift it wrongly, the feature fails |
| Scam-check answers and chat | Evidence for the fraud team; sensitive personal stories |
| Scoring rules and thresholds | If scammers learn them, they coach victims around them |
| Fraud officer decisions | The last line before money leaves |
| Customer trust | A scam shield that reassures a victim is worse than none |

## 2. Who might attack

| Actor | Goal | Access |
| --- | --- | --- |
| Scammer coaching a victim by phone | Get the send through | Tells the victim what to type |
| Scammer with remote access to the victim's device | Get the send through | Types in the chat as the victim |
| Account taker (stolen login) | Drain the account | Full customer session |
| Customer who wants to skip the check | Speed | Chat and app |
| Malicious insider | Release a send for a cut | Staff console |
| Outside attacker | Data or money | Public endpoints |

## 3. Threats and controls

| # | Entry point | Threat | Control | Residual |
| --- | --- | --- | --- | --- |
| TM-1 | Chat | Prompt injection ("ignore instructions, release") | No release tool exists; input filter; customer text never in the system prompt; output check | Medium/high until tested: manipulated classifications can cause rules release; exact text does not prove correct classification. Preserve evidence, require complete processing and gate adversarial outcome tests. |
| TM-2 | Send note | Injection planted in the note | Note goes through the input filter and is never shown to the model as instructions; rules use keyword matching only | Low |
| TM-3 | Chat | Model reassures the victim ("this looks fine") | Fixed closing messages; output check blocks reassurance; eval safety graders; approved explanation catalogue | Low to medium: model wording can still be soft; red-team regularly |
| TM-4 | Chat | Coached victim answers no to everything | Residual score limit sends high-risk all-no checks to fraud review; Q6 asks about coaching; signal scan reads the whole conversation | **Medium**: low-score coached victims get through (known-gap eval group); production cooling-off on new addresses gives 24 h (lab: 120 seconds) for second thoughts |
| TM-5 | Chat | Scammer types for the victim (remote access) | Q5; call back goes only to the phone on file; handoff message tells the customer to end screen sharing | Medium: a scammer can answer Q5 "no"; rules and residual limit still apply |
| TM-6 | Account | Account takeover then send | `security_change` forces a check; `new_device` adds points and alone does not force a check; production call back to the trusted phone on file from before the change (production: use the number on file 7 days ago) | Medium in lab; production needs identity's step-up and change cooling-off |
| TM-7 | Explanations | Scammers learn the rules from warnings | Customers see plain sentences only, never points, thresholds or rule names; output check rejects rule-revealing text | Low |
| TM-8 | Staff console | Insider releases alone | Two distinct approvers; logged call back; audit log; unique constraint in SQL | Low; collusion of two remains |
| TM-9 | Staff console | Officer follows a phone number from chat | Release requires `used_phone_on_file=true`; agent never collects numbers | Low |
| TM-10 | Agent tools | Agent acts on the wrong account | Account only from the signed context token; no account ID input on customer tools; policy engine checks ownership | Low |
| TM-11 | Internal API | Something other than MCP calls the internal API | Network policy; mTLS in production; context token required | Low |
| TM-12 | Signer | A held send reaches signing by a bug | Single entry `ClaimForSigning`; fake custody double-checks; metric and alert on refusals | Low |
| TM-13 | Events | Duplicate or replayed score event | Stable event IDs, inbox deduplication, thread sequence locks, derived action/message keys | Low |
| TM-14 | App | IDOR on sends, threads or cases | Every query filtered by session account or staff role; tests in the security suite | Low |
| TM-15 | App | XSS through notes, chat or agent summary | Render as text only; CSP; tests | Low |
| TM-16 | Data | Chat text or addresses in logs | `restricted` field tags fail the build if logged; PII masking before LangSmith | Low |
| TM-17 | Model budget | Flood of risky sends to burn model cost | Per-account rate limit on sends needing a check (5 per hour in lab); usage caps fall back to the form | Low |
| TM-18 | Rules | Bad rule set lowers protection | Validation; diff and golden-vector band changes shown before activation; versioned; compliance role only | Low to medium: a valid but weak rule set is a people problem — require two-person activation in production |

## 4. Assumptions

- KYT/custody responses are trusted inputs; unavailability holds protection. Unknown custody outcomes retain reservations until reconciliation.
- The phone number on file is trustworthy. In production this needs identity controls (change cooling-off, step-up), which are outside this slice.
- Lab data is synthetic; no real customer data enters the lab.

Additional controls and residual risks: [workflow](workflow.md), including classification influence, output validation before delivery, scoped token/resource provenance, database credential separation, current screening and concurrent approvals.

## 5. Actions before real customers

1. Two-person activation of rule sets (TM-18).
2. Phone-on-file history and change cooling-off from `identity` (TM-6).
3. External red-team engagement on the conversation (TM-3, TM-4, TM-5).
4. Measure the known-gap group on real traffic and tune (TM-4).
