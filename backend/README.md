# Scam Shield Go stand-in

A test double for the Go backend, built task by task from `docs/scam-shield/tasks.md`. It follows the pack's contracts
and is replaced by the real backend later (SS-22). Run its tests with `make test-go` (Go 1.27).

| Task | Package | State |
| --- | --- | --- |
| SS2.1 to SS2.5, SS2.6 policy | `internal/modules/risk` | Done: expression parser, rule loader and validator, `Score`, `AfterCheck`, `StaffReleaseTarget`. All 293 golden vectors match. |
| SS3.x transfers, cases, workflow | | Not started |
| SS4.x HTTP API | | Not started |

Money is `math/big.Rat` (exact), never a float. Rule expressions are parsed by hand and never run through a general interpreter.
