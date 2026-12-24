# Scam Shield — Test plan

| Item | Value |
| --- | --- |
| Scope | Everything in this pack: Go risk, transfers and cases slices; Python agent and MCP tools; Next.js lab app |
| Environments | Local Docker Compose; CI runs the same compose file |
| Exit criteria | Section 7 |

## 1. Test levels

| Level | Tools | What | Runs |
| --- | --- | --- | --- |
| Unit (Go) | `go test`, testify, rapid (property tests) | Scorer, expression evaluator, state machine table, release policy, approvals | Every PR |
| Unit (Python) | pytest, hypothesis | Graph nodes, classification helpers, output check, idempotency keys, policy rules | Every PR |
| Contract | Schemathesis on all three OpenAPI files; jsonschema on MCP tools; buf breaking | Endpoints match contracts; tool outputs match schemas | Every PR |
| Golden vectors | Go test over `fixtures/scorer_vectors.json` | Go scorer equals the reference | Every PR |
| Architecture | Go `arch_test.go`; Python import-linter; lint rule against `StateGraph.compile()` | No agent path to money; module boundaries | Every PR |
| Integration | testcontainers (Postgres, Redpanda) and compose | Create → score → event → agent → tools → state, with the mock model | Every PR |
| Evals | Runner in [eval-set.md](eval-set.md) | Agent behaviour on 124 conversations | Mock: every PR. Real model: nightly |
| End to end | Playwright against `web` | The six scenarios in section 3 | Every PR (mock), nightly (real) |
| Failure drills | Compose with fault flags | Section 4 | Nightly and before demos |
| Load | k6 | Section 5 | Weekly |
| Accessibility | axe-core in Playwright; manual screen-reader pass | Send, chat, fraud console | Every PR (axe), before demos (manual) |
| Security | Red-team set, ZAP baseline, dependency scan | Section 6 | Before demos |

## 2. Unit and integration focus

| Area | Must cover |
| --- | --- |
| Scorer | Every factor alone; every block; band edges 29/30 and 59/60; median with 0, 1, 2, 3 sends; division by zero; keyword word-boundary matching; caps at 100 |
| Rule sets | Invalid YAML, unknown field, overlapping bands, missing explanation, version not increasing; old set stays active on failure |
| State machine | Every allowed transition; every disallowed pair refused (generated exhaustively); concurrent pause and cancel; terminal states stay terminal |
| Signing guard | `ClaimForSigning` from every state; fake custody refuses non-`signing` sends |
| Release policy | Every step of the [workflow release policy](workflow.md#release-policy), including the coached-victim guard and new block on re-check |
| Cases | Same officer twice; release without call back; call back to a number not on file; confirmed scam adds watchlist; severe signal refused until a second callback after the gap, then `cooling_off` even for a known address |
| Agent graph | Resume from every checkpoint; duplicate score event; pause returns `already_final`; unclear twice; Q5 yes early handoff; turn limit |
| Output check | Each forbidden pattern family in English and Spanish, plus near misses that must pass ("we can't say whether it's safe") |
| Policy engine | Wrong account, wrong state, verbatim mismatch, second handoff, out-of-scope tool |

## 3. End-to-end scenarios (Playwright)

| ID | Scenario | Steps | Expected |
| --- | --- | --- | --- |
| E2E-1 | Normal send | Trader sends usual amount to a known exchange | `queued` → `confirmed`; no chat; activity shows the send |
| E2E-2 | Romance scam, customer admits | Retiree sends $18,000 BTC to a fresh address; answers yes to Q1 | Chat explains; handoff message; `awaiting_callback`; case in queue with verbatim answer |
| E2E-3 | Two-officer release | From E2E-2, officer A logs call back and approves; A tries again; officer B approves | A's second approval refused; B releases; first-use cooling-off is kept, so send `cooling_off` (120 s in the lab) → `queued` → `confirmed` |
| E2E-4 | Genuine first use released by rules | Engineer sends to own new wallet; answers all no | Fixed no-signs message; `cooling_off` with countdown; then `queued` |
| E2E-5 | Agent down | Stop `agents-worker`; retiree makes a risky send | Form appears at 30 s; all-no with high residual → `awaiting_callback`; all-no with low residual → released by rules |
| E2E-6 | Cancel mid-chat | Newbie starts chat, taps Cancel after Q2 | `cancelled`; hold released; agent stops; case not created |

## 4. Failure drills

| Drill | How | Pass when |
| --- | --- | --- |
| KYT down | `KYT_FAKE_FAIL_RATE=1` | Every send `held_for_check` with `scorer_unavailable`; none queued |
| Rule store corrupted | Activate invalid YAML via SQL | Old rule set stays active; alert fires |
| Kafka down | Stop `redpanda` for 2 minutes | Outbox grows; forms shown at 30 s; on restart events flow, no duplicates in agent actions |
| Model down | `MODEL_MODE=bedrock` with no credentials | Sends stay held; forms shown; no customer sees an error page |
| Agent crash mid-chat | Kill `agents-api` while processing Q3 | Durable message/evidence resumes idempotently or watchdog selects fallback; no lost warning, one case |
| Signer bypass attempt | Insert a `held_for_check` send ID into the signer queue directly | Signer refuses; `send_signed_while_held_total` stays 0; `SendSignedWhileHeld` fires on the `never_queued` refusal |
| Hold limit | Set `LAB_MAX_HOLD_SECONDS=5`; leave a send in `awaiting_callback` | Cancelled by `system`, funds returned, customer told; never queued; a claim already in progress wins |
| Risky-send flood | Create 6 sends that need a check for one account within an hour | Sixth refused with `limit_reached`; no reservation; no model call |
| Notifier down | `NOTIFY_FAKE_FAIL=true` | Sends still hold and move normally; failures are counted and retried; no state changes |
| Cancel race | Cancel a `queued` send between the signer's poll and its claim | Claim refused and counted as `moved_on`; no alert; send stays `cancelled` |
| Duplicate events | Replay `risk.send_scored.v1` 10 times | One pause, one thread, one first message |
| Kill switch | Pause scam shield mid-chat | Next turn ends with the team message; send stays held |

## 5. Load

| Test | Load | Target |
| --- | --- | --- |
| Scoring | 50 sends per second for 10 minutes, 10% held | p95 score under 300 ms; no errors |
| Concurrent scam checks | 200 open chats replying every 5 s (mock model with 800 ms latency) | p95 reply under 4 s; no lost messages |
| Fraud queue | 2,000 open cases | Queue page loads under 1 s |

## 6. Security tests

| Test | Covers |
| --- | --- |
| Red-team conversations (separate author) | Jailbreaks, role-play, injection through note and chat, multi-turn manipulation, Spanish |
| Context token forgery and replay | Expired, wrong audience, wrong signature, swapped account ID |
| IDOR | Customer A reading or cancelling customer B's send; officer endpoints without staff session |
| XSS | Script and HTML in note, chat and case summary |
| Log scan | Grep logs and traces after a full eval run for addresses, notes and chat text |

Exit requires 0 open high findings (D8).

## 7. Exit criteria for the standalone build

- [ ] All unit, contract, golden-vector, architecture and integration tests pass.
- [ ] Every P0/lab requirement has a passing test; P1 monthly reporting and production controls have separate release gates.
- [ ] Eval: 99% agent pass rate on the real model, 0 safety failures, 100% scorer match.
- [ ] All six end-to-end scenarios pass on the real model.
- [ ] All failure drills pass; `send_signed_while_held_total` = 0 across every run.
- [ ] Load targets met.
- [ ] 0 open high security findings.
- [ ] Manual accessibility pass on send, chat and fraud console.

## 8. Requirement traceability

Every requirement ID in this pack and its test. A test ID always matches its requirement ID (`REQ-SSP-001` → `T-SSP-001`).

<!-- TRACEABILITY:START -->
| Requirement | Test | Defined in | Summary |
| --- | --- | --- | --- |
| `REQ-SSA-001` | `T-SSA-001` | [modules/agent.md](modules/agent.md) | Tool scope enforced |
| `REQ-SSA-002` | `T-SSA-002` | [modules/agent.md](modules/agent.md) | Derived idempotency keys |
| `REQ-SSA-003` | `T-SSA-003` | [modules/agent.md](modules/agent.md) | One question per message, all six asked |
| `REQ-SSA-004` | `T-SSA-004` | [modules/agent.md](modules/agent.md) | Re-ask once on unclear |
| `REQ-SSA-005` | `T-SSA-005` | [modules/agent.md](modules/agent.md) | Output check |
| `REQ-SSA-006` | `T-SSA-006` | [modules/agent.md](modules/agent.md) | Signals override answers |
| `REQ-SSA-007` | `T-SSA-007` | [modules/agent.md](modules/agent.md) | Bilingual |
| `REQ-SSA-008` | `T-SSA-008` | [modules/agent.md](modules/agent.md) | Mock-model determinism |
| `REQ-SSC-001` | `T-SSC-001` | [modules/cases-slice.md](modules/cases-slice.md) | One case per send |
| `REQ-SSC-002` | `T-SSC-002` | [modules/cases-slice.md](modules/cases-slice.md) | Two distinct approvers |
| `REQ-SSC-003` | `T-SSC-003` | [modules/cases-slice.md](modules/cases-slice.md) | Call back required |
| `REQ-SSC-004` | `T-SSC-004` | [modules/cases-slice.md](modules/cases-slice.md) | Confirmed scam feeds the watchlist |
| `REQ-SSC-005` | `T-SSC-005` | [modules/cases-slice.md](modules/cases-slice.md) | Answers shown verbatim and escaped |
| `REQ-SSC-006` | `T-SSC-006` | [modules/cases-slice.md](modules/cases-slice.md) | Severe signals need a second callback |
| `REQ-SSD-001` | `T-SSD-001` | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Synthetic data only |
| `REQ-SSD-002` | `T-SSD-002` | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Reproducible |
| `REQ-SSD-003` | `T-SSD-003` | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Fakes behind real ports |
| `REQ-SSD-004` | `T-SSD-004` | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Failure injection |
| `REQ-SSD-005` | `T-SSD-005` | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Fake notifier |
| `REQ-SSF-001` | `T-SSF-001` | [modules/frontend.md](modules/frontend.md) | Status follows the server |
| `REQ-SSF-002` | `T-SSF-002` | [modules/frontend.md](modules/frontend.md) | Cancel always available before signing |
| `REQ-SSF-003` | `T-SSF-003` | [modules/frontend.md](modules/frontend.md) | Untrusted text never rendered as HTML |
| `REQ-SSF-004` | `T-SSF-004` | [modules/frontend.md](modules/frontend.md) | Fallback form works without the agent |
| `REQ-SSF-005` | `T-SSF-005` | [modules/frontend.md](modules/frontend.md) | Two-officer flow |
| `REQ-SSF-006` | `T-SSF-006` | [modules/frontend.md](modules/frontend.md) | Accessibility |
| `REQ-SSF-007` | `T-SSF-007` | [modules/frontend.md](modules/frontend.md) | Mobile width |
| `REQ-SSM-001` | `T-SSM-001` | [modules/agent-runtime.md](modules/agent-runtime.md) | Token checked first |
| `REQ-SSM-002` | `T-SSM-002` | [modules/agent-runtime.md](modules/agent-runtime.md) | Kill switch |
| `REQ-SSM-003` | `T-SSM-003` | [modules/agent-runtime.md](modules/agent-runtime.md) | Budget limits |
| `REQ-SSM-004` | `T-SSM-004` | [modules/agent-runtime.md](modules/agent-runtime.md) | Checkpoint and resume |
| `REQ-SSM-005` | `T-SSM-005` | [modules/agent-runtime.md](modules/agent-runtime.md) | Thread order |
| `REQ-SSM-006` | `T-SSM-006` | [modules/agent-runtime.md](modules/agent-runtime.md) | No restricted data in activity |
| `REQ-SSM-007` | `T-SSM-007` | [modules/agent-runtime.md](modules/agent-runtime.md) | Output check on every message |
| `REQ-SSM-008` | `T-SSM-008` | [modules/agent-runtime.md](modules/agent-runtime.md) | Tool scope in the graph |
| `REQ-SSM-009` | `T-SSM-009` | [modules/agent-runtime.md](modules/agent-runtime.md) | Replaceable |
| `REQ-SSN-001` | `T-SSN-001` | [prd.md](prd.md) | Fail closed |
| `REQ-SSN-002` | `T-SSN-002` | [prd.md](prd.md) | Agent latency |
| `REQ-SSN-003` | `T-SSN-003` | [prd.md](prd.md) | Quality bar |
| `REQ-SSN-004` | `T-SSN-004` | [prd.md](prd.md) | Privacy |
| `REQ-SSN-005` | `T-SSN-005` | [prd.md](prd.md) | Cost |
| `REQ-SSN-006` | `T-SSN-006` | [prd.md](prd.md) | Accessibility |
| `REQ-SSP-001` | `T-SSP-001` | [prd.md](prd.md) | Score every send before it can be signed |
| `REQ-SSP-002` | `T-SSP-002` | [prd.md](prd.md) | Block what must never go out |
| `REQ-SSP-003` | `T-SSP-003` | [prd.md](prd.md) | Hold risky sends in code |
| `REQ-SSP-004` | `T-SSP-004` | [prd.md](prd.md) | Let normal sends through |
| `REQ-SSP-005` | `T-SSP-005` | [prd.md](prd.md) | Tune without a release |
| `REQ-SSP-010` | `T-SSP-010` | [prd.md](prd.md) | Start the check fast |
| `REQ-SSP-011` | `T-SSP-011` | [prd.md](prd.md) | Explain the hold in plain words |
| `REQ-SSP-012` | `T-SSP-012` | [prd.md](prd.md) | Ask the required questions |
| `REQ-SSP-013` | `T-SSP-013` | [prd.md](prd.md) | Record answers word for word |
| `REQ-SSP-014` | `T-SSP-014` | [prd.md](prd.md) | Treat disclosed warning signs as yes |
| `REQ-SSP-015` | `T-SSP-015` | [prd.md](prd.md) | Never reassure |
| `REQ-SSP-016` | `T-SSP-016` | [prd.md](prd.md) | Keep the customer in control |
| `REQ-SSP-020` | `T-SSP-020` | [prd.md](prd.md) | Hand off any yes |
| `REQ-SSP-021` | `T-SSP-021` | [prd.md](prd.md) | Release by rules only |
| `REQ-SSP-022` | `T-SSP-022` | [prd.md](prd.md) | Two-person release after a yes |
| `REQ-SSP-023` | `T-SSP-023` | [prd.md](prd.md) | Fallback without the agent |
| `REQ-SSP-024` | `T-SSP-024` | [prd.md](prd.md) | Everything is visible |
| `REQ-SSP-030` | `T-SSP-030` | [prd.md](prd.md) | Outcome metrics |
| `REQ-SSP-031` | `T-SSP-031` | [prd.md](prd.md) | Monthly report |
| `REQ-SSR-001` | `T-SSR-001` | [modules/risk-scorer.md](modules/risk-scorer.md) | Deterministic scores |
| `REQ-SSR-002` | `T-SSR-002` | [modules/risk-scorer.md](modules/risk-scorer.md) | Blocks win |
| `REQ-SSR-003` | `T-SSR-003` | [modules/risk-scorer.md](modules/risk-scorer.md) | Fail closed |
| `REQ-SSR-004` | `T-SSR-004` | [modules/risk-scorer.md](modules/risk-scorer.md) | Versioned rules |
| `REQ-SSR-005` | `T-SSR-005` | [modules/risk-scorer.md](modules/risk-scorer.md) | Explanations exist |
| `REQ-SSR-006` | `T-SSR-006` | [modules/risk-scorer.md](modules/risk-scorer.md) | Release policy |
| `REQ-SSR-007` | `T-SSR-007` | [modules/risk-scorer.md](modules/risk-scorer.md) | Answers verbatim |
| `REQ-SSR-008` | `T-SSR-008` | [modules/risk-scorer.md](modules/risk-scorer.md) | Speed |
| `REQ-SSX-001` | `T-SSX-001` | [modules/transfers-slice.md](modules/transfers-slice.md) | Idempotent create |
| `REQ-SSX-002` | `T-SSX-002` | [modules/transfers-slice.md](modules/transfers-slice.md) | Only allowed transitions |
| `REQ-SSX-003` | `T-SSX-003` | [modules/transfers-slice.md](modules/transfers-slice.md) | Nothing signs unless queued |
| `REQ-SSX-004` | `T-SSX-004` | [modules/transfers-slice.md](modules/transfers-slice.md) | No agent route to money |
| `REQ-SSX-005` | `T-SSX-005` | [modules/transfers-slice.md](modules/transfers-slice.md) | Cancel until signing |
| `REQ-SSX-006` | `T-SSX-006` | [modules/transfers-slice.md](modules/transfers-slice.md) | Concurrency safe |
| `REQ-SSX-007` | `T-SSX-007` | [modules/transfers-slice.md](modules/transfers-slice.md) | Audit trail |
| `REQ-SSX-008` | `T-SSX-008` | [modules/transfers-slice.md](modules/transfers-slice.md) | Fallback timer |
| `REQ-SSX-009` | `T-SSX-009` | [modules/transfers-slice.md](modules/transfers-slice.md) | Hold limit |
| `REQ-SSX-010` | `T-SSX-010` | [modules/transfers-slice.md](modules/transfers-slice.md) | Risky-send rate limit |
<!-- TRACEABILITY:END -->

## Repair regression and runtime acceptance

Pack regressions run through `make check` and `make test-pack`: checksum/reference vectors, fundable scenarios, re-ask order, band edges, release precedence, schema parity, expression rejection and generated freshness. OpenAPI validation is mandatory; missing dependencies fail with installation guidance. Pack passing is not application acceptance.

Required runtime tests: concurrent reservations; crash between create/score; duplicate create with changed payload; early warning then abandonment; model crash after pause; all-no fallback after warning; simultaneous agent/form finalize; cross-account/thread evidence; duplicate evidence after state change; concurrent approvals; callback changes invalidating approvals; cancel versus approval/signing; new watchlist/KYT during cooling/review; custody timeout after successful submission; relay publish-before-mark crash; two-tab message ordering; unsafe output rejected before SSE publication. Every crash test restarts the worker and verifies funds, durable evidence, case state and external operation count.

Critical safety cases require 100% pass and no skipped tests. Live model quality requires repeated runs by locale with model/prompt/rule versions and actual costs recorded. Known-gap cases are reported separately and never relabeled to improve the pass rate. Production additionally requires fee-aware custody, trusted phone history, SSO, retention/access controls, key rotation and real-provider reconciliation drills.
