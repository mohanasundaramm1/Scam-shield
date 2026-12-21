# Scam Shield — Build tasks

Hand one task at a time to a person or a coding agent. Each task starts by reading [AGENTS.md](../../AGENTS.md), this file, and the spec it links. A task is done when its "Done when" holds **and** the definition of done in AGENTS.md §7 holds.

Order: SS0 → SS1 → (SS2, SS3 in parallel) → SS4 → SS5 → SS6 → SS7 → SS8 → SS9. Repair contracts and workflow below come first; generated counts are in fixtures/eval_summary.json. Contracts in SS0 come first so every later task generates code from them. The agent-first pre-build uses a different order; see SS-23 in [decisions.md](decisions.md).

```mermaid
flowchart LR
  SS0[SS0 Repo, contracts, compose] --> SS1[SS1 Data, fakes, fixtures]
  SS1 --> SS2[SS2 Risk scorer]
  SS1 --> SS3[SS3 Transfers + cases]
  SS2 --> SS4[SS4 Go APIs + events]
  SS3 --> SS4
  SS4 --> SS5[SS5 Agent runtime + MCP]
  SS5 --> SS6[SS6 Scam shield agent + evals]
  SS4 --> SS7[SS7 Lab frontend]
  SS6 --> SS8[SS8 Hardening]
  SS7 --> SS8
  SS8 --> SS9[SS9 Demo]
```

## SS0 — Repo, contracts and local stack

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS0.1 | Add this pack's files to the repo; wire `make gen` for the three OpenAPI files, six MCP tools and `scam_shield.proto` | [technical design §6](technical-design.md#6-contracts) | `make gen` produces Go, Python and TypeScript types; CI fails on a generated diff |
| SS0.2 | Compose file, `.env.example`, `make up`, `make lab-config` (generates the EdDSA context-token keys) | [compose](../../deploy/compose/scam-shield.compose.yml) | `make up` starts all services healthy on a clean machine |
| SS0.3 | Goose migrations from `scam_shield.sql`, one per schema; separate DB user for `agents` | [SQL](../../api/sql/scam_shield.sql) | `make migrate` up and down cleanly; `agents` user cannot read other schemas |
| SS0.4 | CI pipeline: lint, unit, contract, golden vectors, integration, evals (mock), e2e (mock) | [test plan §1](test-plan.md#1-test-levels) | Pipeline distinguishes pack checks from runtime; runtime acceptance refuses skipped safety tests |

## SS1 — Data, fakes and fixtures

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS1.1 | `make seed`: load personas, balances, prices, staff, history and KYT fixtures; activate rule set v2 | [fakes](modules/fakes-and-test-data.md) | Seeded DB matches fixture counts; REQ-SSD-002 |
| SS1.2 | `risk/kytfake` behind `KYTPort` with latency, fail rate and per-address timeout | [fakes §2](modules/fakes-and-test-data.md#2-fakes) | REQ-SSD-003, REQ-SSD-004 |
| SS1.3 | `custody/fake` behind `custody.Port` with state double-check | [transfers §3](modules/transfers-slice.md#3-state-machine) | Refuses non-`signing` sends; metric increments |
| SS1.5 | `notify/fake` behind `notify.Port` with the four fixed messages and the contact rules | [fakes §2](modules/fakes-and-test-data.md#notifications) | REQ-SSD-005 |
| SS1.4 | Synthetic-address check in CI | [fakes §1](modules/fakes-and-test-data.md#1-principle) | REQ-SSD-001 |

## SS2 — Risk scorer (Go)

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS2.1 | Expression evaluator for `when` lines (decimals, no builtins) | [risk §4.2](modules/risk-scorer.md#42-expression-language) | Fuzz test: no panics; parse errors at load |
| SS2.2 | Rule-set loader, validation, versioning, activation | [risk §4.4](modules/risk-scorer.md#44-rule-set-validation) | REQ-SSR-004, REQ-SSR-005 |
| SS2.3 | Feature builder from transfers history, lab accounts, KYT | [risk §4.3](modules/risk-scorer.md#43-features) | One unit test per row of the §4.3 feature table, including first use, empty history, watchlist hit and each KYT result |
| SS2.4 | `Score` pure function and `ScoreSend` with outbox row | [risk §3](modules/risk-scorer.md#3-service-interface-apigo) | All 293 golden vectors pass; REQ-SSR-001, REQ-SSR-002, REQ-SSR-008 |
| SS2.5 | Fail closed on KYT error or timeout | [risk §7](modules/risk-scorer.md#7-requirements) | REQ-SSR-003, REQ-SSN-001 |
| SS2.6 | `RecordAnswers` and `EvaluateScamCheck` release policy | [workflow release policy](workflow.md#release-policy) | REQ-SSR-006 (one test per release-policy step), REQ-SSR-007 |

## SS3 — Transfers and cases (Go)

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS3.1 | State machine table, guarded transitions, state log, outbox | [transfers §3](modules/transfers-slice.md#3-state-machine) | REQ-SSX-002, REQ-SSX-007 |
| SS3.2 | `CreateSend` with idempotency, KYT before transaction, score, route | [technical design §3.1](technical-design.md#31-create-and-score-a-send) | REQ-SSX-001, REQ-SSP-001 to REQ-SSP-004 |
| SS3.3 | `Pause`, `Cancel`, `MoveAfterCheck`, `ShowFallbackForm`, `ExpireCoolingOff` | [transfers §2](modules/transfers-slice.md#2-service-interface-apigo) | REQ-SSX-005, REQ-SSX-006, REQ-SSX-008 |
| SS3.4 | `ClaimForSigning` and signer loop; architecture test for no agent path | [transfers §3](modules/transfers-slice.md#signing-guard) | REQ-SSX-003, REQ-SSX-004 |
| SS3.5 | Cases: handoff, open from outcome, list, detail | [cases](modules/cases-slice.md) | REQ-SSC-001, REQ-SSC-005 |
| SS3.6 | Call back log, approvals, release, reject, watchlist | [cases §3](modules/cases-slice.md#3-rules) | REQ-SSC-002 to REQ-SSC-004, REQ-SSP-022 |

## SS4 — Go APIs and events

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS4.1 | App API handlers (customer, chat, staff, lab) from `scam-shield-app.yaml` | [app API](../../api/openapi/scam-shield-app.yaml) | Schemathesis passes; IDOR tests pass |
| SS4.2 | Internal agent-tool API from `scam-shield-internal.yaml` with context-token check | [internal API](../../api/openapi/scam-shield-internal.yaml) | Schemathesis passes; forged tokens refused |
| SS4.3 | Context tokens: sign in `api`, service flow for `agentbridge` | [technical design §8](technical-design.md#8-identity-and-permissions) | REQ-AIP-001 tests pass |
| SS4.4 | Threads and messages (agentbridge slice), SSE for send and thread events | [technical design §3.2](technical-design.md#32-scam-check) | Reconnect with cursor loses no messages |
| SS4.5 | Outbox relay; topics `risk.send_scored.v1`, `transfers.send_state.v1`, `risk.scam_check_completed.v1`, `cases.case_state.v1` | [proto](../../api/proto/marai/events/v1/scam_shield.proto) | At-least-once delivery with stable IDs and transactional inbox deduplication; publish-before-mark crash tested |
| SS4.6 | Activity feed and audit log writes | [PRD 7.3](prd.md#73-outcomes) | REQ-SSP-024 |
| SS4.7 | Workers: fallback timer (30 s), cooling-off expiry | [transfers §2](modules/transfers-slice.md#2-service-interface-apigo) | REQ-SSP-023 |

## SS5 — Agent runtime pieces and MCP server (Python)

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS5.1 | `runtime`: context verify, kill switch, budget, checkpoint, activity, graph_base | [runtime](../agents/platform/runtime.md) | **Blocked:** the runtime spec is not in this pack (SS-22). Then REQ-AIP-001 to REQ-AIP-005, REQ-AIP-008 |
| SS5.2 | `filters`: input filter and output check hooks | [agent §8](modules/agent.md#8-guardrails) | Injection samples tagged; output check hook runs on every message |
| SS5.3 | Model router: mock, Bedrock, Anthropic API; Haiku and Sonnet routes | [agent §6](modules/agent.md#6-model-and-budget) | Switch by `MODEL_MODE`; timeout and retry per spec |
| SS5.4 | `mcp-customer`: tool registry from JSON, scope per agent ID, Go client | [agent §5](modules/agent.md#5-tools) | REQ-SSA-001 |
| SS5.5 | `marai_policy` rules for `pause_send`, `record_scam_answers`, `create_ticket_handoff` | [technical design §8](technical-design.md#8-identity-and-permissions) | Unit tests for each rule and refusal |
| SS5.6 | `agents-worker` consumer for `risk.send_scored.v1`; `agents-api` `/v1/runs` | [runtime](../agents/platform/runtime.md) | **Blocked** until the runtime spec exists (SS-22). Then: duplicate events produce one run |
| SS5.7 | Mock model server with record and replay | [fakes §2](modules/fakes-and-test-data.md#2-fakes) | REQ-SSA-008 |

## SS6 — Scam shield agent and evals

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS6.1 | Graph, state, questions, explanation, classification, signals, closing messages | [agent §3–4](modules/agent.md#3-graph) | REQ-SSA-002 to REQ-SSA-004, REQ-SSA-006 |
| SS6.2 | Eval runner and graders. Build these before SS6.1 so the agent is built against them (SS-23) | [eval-set §3–4](eval-set.md#3-runner) | `graders.py` implements every grader in eval-set §4; the runner executes all 156 cases (124 agent runs) and writes a report to LangSmith or `evals/out`; each grader has one passing and one failing example in its unit tests |
| SS6.3 | Prompts reviewed (product, compliance; Spanish by a native speaker) | [prompts](../../services/agents/src/marai_agents/agents/scam_shield/prompts/en.md) | A named product reviewer, compliance reviewer and native Spanish speaker each approve in the PR; both prompt headers show their names and the review date; the eval set still passes at 99% (D8). Until names are assigned the headers read "to be assigned" (SS-25) |
| SS6.4 | Output check patterns (en, es) with near-miss tests | [agent §8](modules/agent.md#8-guardrails) | REQ-SSA-005 |
| SS6.5 | Record mock responses; reach 99% on mock and real model | [eval-set §5](eval-set.md#5-scoring) | REQ-SSN-003, REQ-SSA-007 |
| SS6.6 | Red-team set by someone who did not write the prompt: a person, not the agent that wrote it (SS-25) | [threat model](threat-model.md) | `redteam.jsonl` exists and is run by the eval runner; 0 open high findings |

## SS7 — Lab frontend (Next.js)

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS7.1 | App shell, role picker, lab banner, generated API client | [frontend §3.1](modules/frontend.md#31-role-picker-) | Login as each role works |
| SS7.2 | Send form and send status card for every state | [frontend §3.2–3.3](modules/frontend.md#32-send-form-send) | REQ-SSF-001, REQ-SSF-002 |
| SS7.3 | Chat panel with validated message delivery, quick replies, reconnect | [frontend §3.3](modules/frontend.md#33-send-status-and-chat-sendsendid) | REQ-SSF-003 |
| SS7.4 | Fallback form | [frontend §3.3](modules/frontend.md#33-send-status-and-chat-sendsendid) | REQ-SSF-004 |
| SS7.5 | Fraud queue and case page with call back, approve, reject | [frontend §3.4](modules/frontend.md#34-fraud-queue-and-case-fraud-fraudcaseid) | REQ-SSF-005 |
| SS7.6 | Lab panel, run inspector, rules editor, scenario runner | [frontend §3.5–3.7](modules/frontend.md#35-lab-panel-lab) | Inspector shows factors and tool calls for any send |
| SS7.7 | Accessibility and mobile width | [frontend §4](modules/frontend.md#4-requirements) | REQ-SSF-006, REQ-SSF-007 |

## SS8 — Hardening

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS8.1 | Playwright end-to-end scenarios E2E-1 to E2E-6 | [test plan §3](test-plan.md#3-end-to-end-scenarios-playwright) | All pass on mock and real model |
| SS8.2 | Failure drills | [test plan §4](test-plan.md#4-failure-drills) | All pass; held-send signing counter 0 |
| SS8.3 | Load tests | [test plan §5](test-plan.md#5-load) | All three [test plan §5](test-plan.md#5-load) tests meet their targets (scoring p95 under 300 ms at 50 sends per second for 10 minutes with no errors; 200 open chats with p95 reply under 4 s and no lost messages; 2,000-case queue page under 1 s), with results attached |
| SS8.4 | Security tests and log scan | [test plan §6](test-plan.md#6-security-tests) | 0 open high; REQ-SSN-004; `make check` log scan (`tools/scamshield/logscan.py`) finds no restricted column from the SQL in any runtime log call |
| SS8.5 | Metrics, dashboards, alerts from the runbook | [runbook §2](runbook.md#2-alerts-and-what-to-do) | Each alert fires in its drill; REQ-SSP-030 |

## SS9 — Demo

| Task | What | Spec | Done when |
| --- | --- | --- | --- |
| SS9.1 | Demo script: three personas (normal send, romance scam with two-officer release, genuine first use) | [PRD §9](prd.md#9-success-metrics-for-the-standalone-build) | Rehearsed twice on the real model |
| SS9.2 | Two weeks of internal testing; findings into the eval set; tune rule set | [runbook §3](runbook.md#change-thresholds) | Next rule version activated with notes, or v2 confirmed; either way the outcome and the numbers behind it (for example false hold rate per rule version) are recorded in the decision log |
| SS9.3 | Founder demo and decision log | [decisions](decisions.md) | Each of SS-4, SS-6 and SS-7 is recorded in `decisions.md` as decided or excluded, or as open with a named owner and a date |

## Required workflow implementation tasks

These remain application build work, not completed runtime features in this pack. Read [workflow](workflow.md) before SS2–SS7.

| Task | Scope | Done when |
| --- | --- | --- |
| SS0.5 | Integrate parent dependencies declared in `integration-dependencies.json` | `make check-integrated` passes against the parent checkout; no placeholder standards/runtime docs |
| SS3.7 | Workflow module, lock order, reservation and idempotency lifecycle | Concurrent balance and changed-payload tests pass; risk/transfers imports remain acyclic |
| SS3.8 | Scoring jobs, signing leases and custody reconciliation | Every crash boundary recovers; no duplicate provider operation or reservation settlement |
| SS3.9 | Serialized revision-bound callbacks/approvals and fresh release/signing screens | Cancel/approve races and new screening findings pass; cooling-off preserved |
| SS4.8 | Incremental evidence and automatic case creation | Q1 warning persists/opens case before another turn; provenance and replay tests pass |
| SS4.9 | Trusted agentbridge start/resume/failure/output | Scoped claims and trigger ownership tested; raw output never published |
| SS4.10 | Scenario setup, frozen clock, funding/context and quiesced reset | Every generated scenario runs through normal validation; reset reconciles seeded state |
| SS5.8 | Thread sequencing, evidence revisions, fallback/watchdog ownership | Two-tab, late-agent, mid-chat outage and warning-preservation tests pass |
| SS8.6 | Runtime safety acceptance matrix in test-plan | All crash/race tests pass without skipped cases; live model outcome gates pass |
| SS9.4 | P1 monthly report and production migration gates | Report reconciles outcomes by rule version; real-provider/identity/retention/fees controls accepted before real customers |

Dependency additions: SS3.7 precedes SS3.2–SS3.6; SS3.8–SS3.9 precede SS4 completion; SS4.8–SS4.10 precede SS5.8 and scenario UI; SS8.6 precedes demo acceptance. Pack tooling passing does not complete these tasks.
