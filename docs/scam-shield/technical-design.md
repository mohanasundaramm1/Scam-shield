# Scam Shield — Technical Design

| Item | Value |
| --- | --- |
| Feature | Scam shield standalone slice |
| Requirements | [PRD](prd.md) |
| Stack rules | [AGENTS.md](../../AGENTS.md) (money, agent and code rules apply unchanged) |
| Environment | Local Docker Compose (T8); no AWS account needed |

## 1. Scope

The target application contains the following modules. Their runtime implementations are build tasks; this pack supplies the contracts and reference tooling:

| Part | Language | Real or fake | Becomes |
| --- | --- | --- | --- |
| `risk` slice: send scorer, rule sets, scam-check records, KYT port | Go | Real | `backend/internal/modules/risk/` |
| `transfers` slice: send state machine, hold, pause, release, cancel | Go | Real | `backend/internal/modules/transfers/` |
| `cases` slice: fraud queue, call back log, two-person approvals | Go | Real (minimal) | `backend/internal/modules/opsadmin/cases` |
| `api` app endpoints for the frontend | Go | Real | `backend/cmd/api` |
| Outbox relay | Go | Real | `backend/internal/platform/outbox` |
| Custody signer | Go | **Fake** behind `custody.Port` (T7) | Real provider later (D1) |
| KYT vendor | Go | **Fake** behind `risk.KYTPort` | Real vendor later |
| Customer accounts and history | Go + SQL seed | **Fake** (lab personas) | Real `customers` and `ledger` |
| Agent service: scam shield graph, runtime pieces it needs | Python | Real | `services/agents/` |
| Customer MCP server with the six tools | Python | Real | `services/agents/src/marai_mcp/customer/` |
| Policy engine (rules for `pause_send`, `record_scam_answers`, `create_ticket_handoff`) | Python | Real | `marai_policy` |
| Model | — | Mock model server in CI; Claude via Bedrock or Anthropic API for nightly and demos | Same |
| Frontend: Scam Shield Lab | TypeScript, Next.js | Real | Pieces move into `apps/web` and `apps/ops` |

## 2. Architecture

```mermaid
flowchart TB
  subgraph Browser
    WEB[Next.js lab app<br/>send, chat, fraud console, lab panel]
  end
  subgraph Go[Go backend]
    API[api app<br/>/v1 endpoints, context tokens, SSE proxy]
    WF[workflow<br/>atomic orchestration]
    BR[agentbridge<br/>trusted runtime operations]
    XFR[transfers<br/>send state machine]
    RSK[risk<br/>scorer, rule sets, scam checks]
    CASES[cases<br/>fraud queue, approvals]
    CUS[custody.Port<br/>fake signer]
    KYT[risk.KYTPort<br/>fake KYT]
    INT[internal API<br/>/internal/v1 for MCP]
    OBX[outbox relay]
  end
  subgraph Py[Python agent service]
    AW[agents-worker<br/>Kafka consumer]
    AA[agents-api<br/>chat turns]
    MCP[mcp-customer<br/>tool scope + policy engine]
  end
  PG[(Postgres 16)]
  RP[(Redpanda / Kafka)]
  RD[(Redis)]
  MM[mock model server]
  LLM[Claude: Bedrock or Anthropic API]

  WEB -->|HTTPS + session cookie| API
  API --> WF
  WF --> XFR & RSK & CASES
  RSK --> KYT
  XFR --> CUS
  API --> BR
  XFR & RSK & CASES --> PG
  OBX --> RP
  RP -->|risk.send_scored.v1| AW
  API -->|POST /v1/runs + context token| AA
  AW & AA --> MCP
  MCP -->|mTLS in prod, plain in lab| INT
  INT --> WF
  AW & AA -->|service credential| BR
  BR --> WF
  AW & AA --> MM
  AW & AA -.nightly, demo.-> LLM
  AA & AW --> RD
  AA & AW -->|schema agents| PG
```

Rules that hold in this diagram:

- Model-callable operations go through MCP to the tool API. Trusted runtime setup/failure/output operations use the separate agentbridge service contract; neither path calls modules directly.
- No arrow leads from the agent side to `custody` or to any release endpoint.
- The browser never talks to the agent service directly; the Go `api` forwards chat turns with a context token it signs.

## 3. Main flows

### 3.1 Create and score a send

Go workflow validates and atomically reserves the asset balance, creates a scoring send and durable scoring job, and records idempotency/outbox. It screens outside the transaction, then revalidates the send version and persists score plus state atomically. Crashes resume the same job. Missing screening/rules produce an unavailable score and held send, never zero risk. Full transaction and reservation rules: [workflow](workflow.md#durable-operations).

### 3.2 Scam check

The worker consumes the score event with inbox deduplication, then uses the trusted agentbridge contract to resolve the trigger, open/reuse the thread and obtain a scoped token. The model has only the six MCP tools. The runtime loads context, pauses, publishes validated complete explanation/Q1, and checkpoints. Each reply is persisted and processed in thread order. Append evidence on every turn; warnings create a case immediately in Go. Finalize only after all accepted messages are processed. Q5 yes completes early without fabricated answers. [Evidence contract](workflow.md#evidence-and-channel-ownership).

### 3.3 Release decision (rules, never direct agent authority)

The ordered [release policy](workflow.md#release-policy) is authoritative: block wins; warning opens review; unavailable screening prevents release; incomplete checks cannot auto-release; medium KYT or high residual needs review; only complete all-no, low KYT and low residual are automatically eligible. Model classifications influence eligibility and require safety evaluation despite the absence of a direct release tool.

### 3.4 Two-person release after a yes

Workflow serializes approvals against the current evidence revision and latest successful `genuine_confirmed` callback. It requires two distinct officers, fresh low screening and a valid reservation. First-use cooling-off is preserved. A check with a `remote_access` or `told_what_to_say` signal also needs a second successful callback after the configured gap and always goes through cooling-off. New evidence/callback invalidates old approvals. Case and transfer events commit together. Cancellation cannot be reversed. [Workflow operations](workflow.md#durable-operations).

## 4. Send state machine

The authoritative states, actors and guards are in `config/risk/send_states.json`; the generated [transition table](workflow.md#canonical-state-transitions) replaces duplicated diagrams. `queued` plus `warning_required` represents an inline warning. Terminal states never transition. Every mutation uses optimistic version checking plus workflow locks and writes the log/outbox in the same transaction.

Fallback owns completion once selected; late agents exit. Processing failure after pause selects fallback, while existing warnings retain fraud review. Signing failures reconcile by stable custody operation ID before any reservation is released.

## 5. Components

| Component | Spec | Key files |
| --- | --- | --- |
| Risk scorer and rule sets | [modules/risk-scorer.md](modules/risk-scorer.md) | `config/risk/send_rules.yaml`, `fixtures/scorer_vectors.json` |
| Transfers slice | [modules/transfers-slice.md](modules/transfers-slice.md) | state machine table |
| Cases slice | [modules/cases-slice.md](modules/cases-slice.md) | approvals |
| Scam shield agent and MCP tools | [modules/agent.md](modules/agent.md) | `api/mcp/tools/*.json`, prompts |
| Fakes and test data | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | `fixtures/*.json` |
| Frontend | [modules/frontend.md](modules/frontend.md) | screens and copy |

## 6. Contracts

Generate code from these; never hand-write the types (AGENTS.md code rule 1).

| Contract | File | Generates |
| --- | --- | --- |
| App API (browser to Go `api`) | [api/openapi/scam-shield-app.yaml](../../api/openapi/scam-shield-app.yaml) | Go server stubs (oapi-codegen), TypeScript client (openapi-typescript) |
| Internal API (MCP server to Go) | [api/openapi/scam-shield-internal.yaml](../../api/openapi/scam-shield-internal.yaml) | Go server stubs, Python client (datamodel-codegen + httpx) |
| MCP tools | [api/mcp/tools/](../../api/mcp/tools/) (six files) | Tool registry and Pydantic models |
| Agentbridge | [trusted runtime API](../../api/openapi/scam-shield-agentbridge.yaml) | Go/Python clients; separate service authentication |
| Events | [api/proto/marai/events/v1/scam_shield.proto](../../api/proto/marai/events/v1/scam_shield.proto) | Go and Python Protobuf classes (buf) |
| Database | [api/sql/scam_shield.sql](../../api/sql/scam_shield.sql) | goose migrations, sqlc queries |
| Rules | [config/risk/send_rules.yaml](../../config/risk/send_rules.yaml) | Loaded and validated at start and on change |

## 7. Data

Tables by owning module (full DDL in [scam_shield.sql](../../api/sql/scam_shield.sql)):

| Schema | Table | Holds |
| --- | --- | --- |
| `transfers` | `crypto_sends` | One row per send, current state |
| `transfers` | `send_state_log` | Every transition with actor and reason |
| `transfers` | `saved_addresses` | Known destinations per account (first-use detection) |
| `risk` | `rule_sets` | Versioned scoring rules (YAML body, hash, active flag) |
| `risk` | `send_scores` | Append-only scoring attempts, status, input snapshot and rule version |
| `risk` | `kyt_results` | Fake or real KYT result per address check |
| `risk` | `address_watchlist` | Addresses confirmed as scams |
| `risk` | `scam_checks` | One per held send: channel, status, outcome |
| `risk` | `scam_check_answers` | Each question, verbatim answer, classification |
| `cases` | `cases`, `case_events`, `approvals` | Fraud queue, call back log, approvals |
| `lab` | `accounts`, `account_events` | Personas: balance, account age, security changes, devices |
| `transfers` | `reservations`, `signing_attempts`, `authorizations` | Money lifecycle and recoverable signing |
| `platform` | `jobs`, `idempotency`, `inbox`, `agent_runs` | Recovery, replay, ordered processing |
| `platform` | `threads`, `thread_messages` | Chat threads and the customer and agent messages in each |
| `platform` | `outbox` | Transactional outbox rows with stable event IDs |
| `agents` | LangGraph checkpoints | Owned by the agent service, separate DB user |

Money amounts are `NUMERIC(38,18)` in SQL, `money.Amount` in Go and decimal strings in JSON. Addresses are stored in full only in `transfers.crypto_sends.destination_address` (column tagged `restricted`); everywhere else, including every tool output, uses `destination_ref` (canonical HMAC-SHA256 defined in workflow.md).

## 8. Identity and permissions

| Actor | How identified | Can do |
| --- | --- | --- |
| Customer (persona) | Lab login sets a session cookie; Go `api` resolves `account_id` | Create, view, cancel own sends; chat |
| Agent run | Context token signed by Go `api` (EdDSA, 60 s), verified by `agents-api` and `mcp-customer` | Six tools in scope; `account_id` only from the token |
| Event-triggered agent run | `agents-worker` asks Go `agentbridge` for a context token for the send's account (service credential, audience `agents`) | Same scope as above |
| Fraud officer | Lab staff login (two staff users seeded) | Case views, call back log, approve, reject |
| Lab admin | Lab admin login | Rules editor, resets, debug panel |

Policy and authorization are enforced at MCP and Go; [workflow identity](workflow.md#identity-and-output) is authoritative.

| Tool | Rule |
| --- | --- |
| `pause_send` | Authorized run/send; held agent channel only; paused retry succeeds; fallback or terminal returns `already_final` |
| `record_scam_answers` | Current revision, agent channel, authorized thread; append in paused or awaiting-callback state; verify exact message/quote provenance; replay successful idempotency before current-state checks |
| `create_ticket_handoff` | Authorized send only; fraud/security; enrich the Go-created case; creates a review case for runtime failure if none exists, with a guarded held-to-review transition |
| Read tools | Token account/send scope and ownership; KYT resolves destination from send_id |

Trusted agentbridge has separate service credentials and no model-callable tools. Tokens bind run, send, thread, scopes and expiry; renewal verifies the persisted trigger/run.

## 9. Local environment

`make up` with [deploy/compose/scam-shield.compose.yml](../../deploy/compose/scam-shield.compose.yml):

| Service | Image or build | Port |
| --- | --- | --- |
| `postgres` | postgres:16 (with pgvector) | internal 5432 |
| `redpanda` | redpanda | internal 9092 |
| `redis` | redis:7 | internal 6379 |
| `go-api` | `backend/cmd/api` | 8080 |
| `go-worker` | `backend/cmd/worker` (outbox relay, cooling-off timer, fallback timer) | — |
| `go-signer` | `backend/cmd/worker --role=signer` | — |
| `agents-api` | `services/agents` | internal 8100 |
| `agents-worker` | `services/agents` | — |
| `mcp-customer` | `services/agents` | internal 8200 |
| `mockmodel` | `services/agents/tests/mockmodel` | internal 8300 |
| `web` | `apps/lab` (Next.js) | 3000 |

Model mode by environment variable `MODEL_MODE`: `mock` (default, CI), `bedrock`, or `anthropic`. Keys go in `.env` (never committed); see [.env.example](../../deploy/compose/.env.example).

Integrated application targets (only pack/config/start-stop targets are supplied here; the remaining targets are SS0–SS8 implementation work):

```bash
make up              # start everything with the mock model
make seed            # load personas, histories, KYT fixtures, rule set v2
MODEL_MODE=anthropic make up   # real model for demos
make test            # Go and Python unit tests
make itest           # integration tests against compose
make evals           # scam shield eval set on the mock model
make evals-live      # eval set on the real model (nightly)
make e2e             # Playwright browser tests
make lab-reset       # wipe sends, cases and threads; keep personas
```

## 10. Observability

| Signal | Where | Notes |
| --- | --- | --- |
| Traces | OpenTelemetry to local Grafana (Tempo) | One trace from `POST /v1/sends` through scoring, event, agent run and tool calls |
| Agent traces | LangSmith (masked) or local file exporter | Toggle with `LANGSMITH_ENABLED` |
| Metrics | Prometheus | `scam_holds_total`, `scam_pause_latency_seconds`, `scam_fallback_total`, `scam_handoffs_total`, `scam_false_holds_total`, `scam_released_by_rules_total`, `send_signed_while_held_total` (must stay 0) |
| Logs | JSON, PII-free | `restricted` fields fail the build if logged |
| Lab panel | Web `/lab` | Live event stream, tool calls, model route, scores |

## 11. Failure handling

| Failure | Behaviour | Requirement |
| --- | --- | --- |
| KYT fake times out | Send held with `scorer_unavailable`; retry KYT on scam check | REQ-SSN-001 |
| Rule set invalid on load | Keep last valid rule set; alert; refuse to activate | REQ-SSP-005 |
| Kafka down | Outbox keeps rows; fallback timer shows the form after 30 s | REQ-SSP-023 |
| Model unavailable or budget exceeded | Trusted failure report/watchdog recovers even after pause; prior warnings remain in review | REQ-SSP-023 |
| `pause_send` called twice | Second call returns `paused`; one log entry | REQ-SSP-010 |
| Agent crash mid-chat | Resume from checkpoint; idempotency keys reused | REQ-AIP-008 |
| Signer receives a held send | Refused with `not_releasable`; metric `send_signed_while_held_total` stays 0; alert | REQ-SSP-003 |

## 12. Security

See [threat-model.md](threat-model.md). The three controls that matter most:

1. **Hold in code.** The model has no direct money tool, but classifications influence release eligibility; provenance, complete processing and adversarial outcome tests are required.
2. **Untrusted text stays out of system instructions.** The send note, chat messages and any pasted text pass the input filter and enter the model only as tagged user content.
3. **Two people and a call back** for any release after a warning sign.

## 13. Moving from lab to production

| Lab piece | Production replacement | Change to scam shield code |
| --- | --- | --- |
| Fake custody signer | Real `custody` adapter (D1) | Same interface; fee reservation and real-provider reconciliation acceptance required |
| Fake KYT | KYT vendor adapter | Same interface; screening freshness and vendor failure drills required |
| Lab personas | `customers`, `ledger`, `identity` | `get_send_history` backed by real data; same contract |
| Lab staff login | Staff SSO and roles in `ops-admin` | None for the agent |
| Plain HTTP between MCP and Go | mTLS (T10) | Transport configuration plus service-identity authorization tests |
| Docker Compose | AWS EKS (T8) | Deployment plus identity, secrets, recovery and operational acceptance |

Runtime bootstrap commands, service role flags, key mounts and database isolation follow [runbook provisioning](runbook.md#provisioning-and-recovery) and the supplied Compose template. `make up` is an integrated-application target.
