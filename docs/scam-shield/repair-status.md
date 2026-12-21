# Scam Shield repair status

The v2 pack repairs specifications, schemas, generated fixtures and reference tooling. It does not include the Go application, Python agent runtime or Next.js frontend. Application requirements below remain acceptance work in the parent repository, even when their contracts are now complete.

| Review area | Pack repair | Runtime acceptance task |
| --- | --- | --- |
| Release precedence, stale screening, medium KYT, staff cooling-off | Authoritative workflow and reference policy | SS3.9 |
| Model influence on release | Threat model corrected; safety outcome gates | SS6.5, SS8.6 |
| State mismatch, queue warning, late fallback | Canonical JSON and generated table/SQL; warning attribute | SS3.1, SS5.8 |
| Balance reservation and stranded scoring | Reservation/job schema and atomic workflow | SS3.7, SS3.8 |
| Signing crashes and duplicate external operation | Attempt/lease schema and reconciliation contract | SS3.8 |
| Concurrent approval/cancel, callback eligibility | Revision-bound schema and lock/guard contract | SS3.9 |
| Early handoff, abandoned warnings, fallback evidence loss | Incremental MCP v2, durable observation schema | SS4.8, SS5.8 |
| Circular module dependency and direct state writes | Workflow-owned orchestration; module-owned types | SS3.7 |
| Missing answer/request/startup/context contracts | Shared schema generation and trusted agentbridge | SS4.1–SS4.3, SS4.9 |
| Provenance, idempotency, cross-account references | Required server guards and explicit retry ordering | SS4.8, SS4.9 |
| SSE output safety and two-tab races | Complete validated output, sequence/reply fields | SS4.4, SS5.8, SS7.3 |
| Outbox exactly-once claim and missing envelope | At-least-once/inbox design, envelope and provenance fields | SS4.5 |
| Invalid Bitcoin addresses, wrong HMAC | Canonical generation and independent regressions | SS1.1, SS1.4 |
| Unfunded scenarios, re-asks, clock/context, rounded USD | Explicit setup snapshots, runnable scripts, generated summaries | SS4.10, SS6.2 |
| Weak benchmark and boundary coverage | Independent policy tests; measured/generated distinction | SS6.2, SS8.6 |
| Missing block explanations and unsafe expression evaluation | Bilingual block catalogue and allowlisted interpreter | SS2.1, SS2.2 |
| Checker skips validation/generated drift | Required validators, three generators, regression suite | Pack validation |
| Shared DB credentials, keys, exposed lab ports, readiness | Explicit service environments, bootstrap roles, loopback ports, mounts | SS0.2, SS0.3 |
| Runbook signer command, reset, diagnostics, metrics | Separate signer, explicit commands, reservation-safe reset | SS8.2, SS8.5 |
| Missing parent specs and ambiguous readiness | Dependency manifest and separate pack/integrated checks | SS0.5 |
| Cancellation/callback copy, failed state, bilingual form | UI/prompt/workflow alignment | SS6.3, SS7.2, SS7.4 |
| P1 report, fees, retention, trusted phone, real adapters | Separate production gates and tasks | SS9.4 |

## Validation boundaries

`make check` requires PyYAML, jsonschema and openapi-spec-validator and never treats a missing validator as success. `make test-pack` exercises the supplied reference code and artifacts. Runtime integration/e2e/live-model/drill results must be produced separately before claiming lab acceptance. This pack supplies no fake passing results for unimplemented runtime work.

### Local verification — 2026-11-28

- Regenerated all three OpenAPI documents, canonical state artifacts, 293 score vectors and 156 scenarios.
- All 26 pack regression tests passed, including scenario reconstruction and inline-warning output parity.
- Docker Compose configuration validation passed with a placeholder service token; no services were started.
- The pack checker reported one blocker: `openapi-spec-validator` was unavailable. Dependency installation was blocked by network access. Resolved in the 2026-12-09 run below.
- PostgreSQL execution and application integration tests remain pending; configuration validation does not establish runtime readiness.

### Local verification — 2026-12-09

- Ran `make gen check test-pack` on a copy of the pack with the declared validators installed (PyYAML 6.0.3, jsonschema 4.25.1, openapi-spec-validator 0.7.2).
- Regeneration produced no change to any committed file: 293 score vectors and 156 cases (124 agent runs).
- `make check` reported 0 findings (65 requirements, 6 tools, 3 OpenAPI documents, 13 states). All three OpenAPI documents validate.
- All 26 pack regression tests passed.
- `make check-integrated` fails with 17 findings, as expected: it needs the parent repository's files (10 broken links and 7 missing dependencies), which are not part of this pack.
- Runtime integration, end-to-end, live-model and drill results are still pending.
