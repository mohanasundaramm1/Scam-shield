# Scam Shield build pack

A build pack for the Scam Shield slice in Marai-X. Contracts, fixtures and reference tooling run here; Go services, Python runtime and Next.js app are implementation tasks in the parent repository. Main-pack dependencies are declared in `integration-dependencies.json`.

## What gets built

A customer creates a crypto send in a lab web app. Go rules score it. A risky send is held in code before it can be signed. The Python scam shield agent explains the hold, asks six questions in a chat, records the answers word for word, and hands any warning sign to the fraud team. Fraud officers call back and release only with two approvals. Outside vendors (custody, KYT) and customer accounts are faked behind the real interfaces. The target application runs on local Docker Compose after those build tasks are implemented.

## Read in this order

| # | Document | What it answers |
| --- | --- | --- |
| 1 | [prd.md](prd.md) | What and why: problem, users, stories, requirements, success metrics |
| 2 | [technical-design.md](technical-design.md) | How: architecture, flows, state machine, contracts, data, environment |
| 3 | [decisions.md](decisions.md) | What was decided, what is open, and changes to the main spec pack |
| 4 | [modules/risk-scorer.md](modules/risk-scorer.md) | Go scorer, rules language, release table |
| 5 | [modules/transfers-slice.md](modules/transfers-slice.md) | Go send state machine, hold, pause, signing guard |
| 6 | [modules/cases-slice.md](modules/cases-slice.md) | Go fraud queue, call back, two-person release |
| 7 | [modules/agent.md](modules/agent.md) | Python agent graph, questions, tools, guardrails |
| 7b | [modules/agent-runtime.md](modules/agent-runtime.md) | Python runtime layer around the graph (test double, SS-22) |
| 8 | [modules/frontend.md](modules/frontend.md) | Next.js lab: customer, fraud officer and lab screens |
| 9 | [modules/fakes-and-test-data.md](modules/fakes-and-test-data.md) | Fakes, personas, synthetic addresses |
| 10 | [eval-set.md](eval-set.md) | 156 generated cases and their graders |
| 11 | [test-plan.md](test-plan.md) | Test levels, end-to-end scenarios, drills, traceability |
| 12 | [threat-model.md](threat-model.md) | Threats and controls |
| 13 | [runbook.md](runbook.md) | Running the lab, alerts, procedures |
| 14 | [tasks.md](tasks.md) | Ordered build tasks, each with "done when" |

Read [workflow.md](workflow.md) before implementing any state, evidence, release, authorization or recovery logic. It is the authoritative cross-module contract.

## Contracts and data in this pack

| Path | What |
| --- | --- |
| `api/openapi/scam-shield-app.yaml` | Browser to Go API (customer, chat, staff, lab) |
| `api/openapi/scam-shield-agentbridge.yaml` | Trusted runtime setup/failure/output; separate service credentials |
| `api/openapi/scam-shield-internal.yaml` | MCP server to Go internal API |
| `api/mcp/tools/*.json` | The six agent tools (one new: `record_scam_answers`) |
| `api/proto/marai/events/v1/scam_shield.proto` | Events |
| `api/sql/scam_shield.sql` | Tables for lab, transfers, risk, cases, threads, outbox |
| `config/risk/send_rules.yaml` | Scoring rules v2 with English and Spanish explanations |
| `services/agents/src/marai_agents/agents/scam_shield/prompts/` | System prompts (en, es) |
| `services/agents/evals/scam_shield/cases.jsonl` | Eval set |
| `fixtures/` | Personas, histories, synthetic KYT addresses, 293 golden scorer vectors |
| `deploy/compose/` | Compose file and `.env.example` |
| `tools/scamshield/` | Fixture and OpenAPI generators, reference scorer, pack checker |

## For coding agents

After integration, start each task with the parent repository’s `AGENTS.md`, then [tasks.md](tasks.md), then the one spec the task links, then the contracts it names. Do not load the whole pack. Never change a fixture or eval case to make a test pass; change the generator and explain why in the PR.
