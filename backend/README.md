# Scam Shield Go stand-in

A test double for the Go backend, held in memory (no Postgres, no outbox relay yet), built task by task from `docs/scam-shield/tasks.md`. It follows the pack's contracts
and is replaced by the real backend later (SS-22). Run its tests with `make test-go` (Go 1.27).

| Task | Package | State |
| --- | --- | --- |
| SS2.1 to SS2.5, SS2.6 policy | `internal/modules/risk` | Done: expression parser, rule loader and validator, `Score`, `AfterCheck`, `StaffReleaseTarget`. All 293 golden vectors match. |
| SS3.1 to SS3.4 transfers | `internal/modules/transfers`, `internal/platform/custody` | Done: one transition table loaded from `send_states.json`, pause, cancel, signing guard with `never_queued` / `moved_on` counts, audit log and events, fake custody |
| SS3.5, SS3.6 cases | `internal/modules/cases` | Done: one case per send, callbacks, two distinct officers, revision rules, reject |
| SS3.7 to SS3.9 workflow | `internal/workflow` | Done in memory: create and route, fail closed, rate limit, evidence provenance, release policy, staff release with the severe-signal rule, cooling-off and hold-limit timers, fallback form, signer pass. All 156 eval cases reach their expected state. |
| SS4.x HTTP API | | Not started |

Money is `math/big.Rat` (exact), never a float. Rule expressions are parsed by hand and never run through a general interpreter.
