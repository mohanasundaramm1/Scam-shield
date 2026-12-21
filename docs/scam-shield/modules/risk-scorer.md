# Module spec — Risk scorer (Go)

| Item | Value |
| --- | --- |
| Module | `risk` (scam shield slice) |
| Requirement code | `SSR` |
| Code lives in | `backend/internal/modules/risk/` |
| Rules file | [config/risk/send_rules.yaml](../../../config/risk/send_rules.yaml) |
| Golden vectors | [fixtures/scorer_vectors.json](../../../fixtures/scorer_vectors.json) |
| Main spec | [docs/platform/risk.md](../../platform/risk.md) (REQ-RSK-001, REQ-RSK-002) |

## 1. Purpose

Give every send a score from 0 to 100, a band, reason codes and a decision on whether a scam check is needed, using rules a compliance officer can read and change. Record scam-check answers and decide what happens after them. The scorer never calls a model.

## 2. Package layout

```text
backend/internal/modules/risk/
├── api.go              # exported functions below; the only way other modules call risk
├── scorer.go           # Score(input) -> Score; pure function, no I/O
├── features.go         # builds ScoreInput from transfers, lab accounts and KYT
├── rules/
│   ├── load.go         # parse YAML, validate, compute sha256, store in risk.rule_sets
│   ├── expr.go         # tiny expression evaluator for `when` lines (see 4.2)
│   └── schema.go       # rule-set validation
├── scamcheck.go        # RecordAnswers, EvaluateScamCheck
├── kyt.go              # KYTPort interface + caching in risk.kyt_results
├── kytfake/            # fake vendor reading fixtures/kyt_addresses.json
├── store/              # sqlc queries
└── scorer_test.go      # golden vector tests
```

## 3. Service interface (`api.go`)

Every function takes `ctx context.Context` first (left out below).

| Function | Signature | Does | Rules |
| --- | --- | --- | --- |
| `ScoreSend` | `(tx db.Tx, input ScoreInput, kyt KYTResult) (Score, error)` | Builds features, runs the active rule set, writes `risk.send_scores` and the `risk.send_scored.v1` outbox row in workflow's transaction | KYT is fetched by the caller **before** the transaction |
| `ScreenAddress` | `(network Network, addr string) (KYTResult, error)` | Calls `KYTPort`; caches for 10 minutes in `risk.kyt_results` | Timeout 2 s; release/signing calls bypass cache; error fails closed |
| `GetScore` | `(send SendID) (Score, error)` | Reads the stored score | Backs `get_send_score` |
| `RecordAnswers` | `(send SendID, in ScamAnswers, actor Actor) (ScamCheckID, error)` | Appends verified evidence; workflow coordinates escalation/finalization | Backs `record_scam_answers`; idempotent on key |
| `EvaluateScamCheck` | `(send SendID) (Outcome, error)` | Returns a risk-owned decision; workflow applies it through transfers | Called by workflow only |
| `ActivateRuleSet` | `(body []byte, actor Actor) (RuleSetVersion, error)` | Validates and activates a new rule set | Lab admin or compliance only; previous version kept |
| `AddToWatchlist` | `(network Network, addr string, caseID CaseID) error` | Adds a confirmed scam address | Fraud officer on case close |

## 4. Rules

### 4.1 Evaluation order

1. **Blocks.** If any `blocks` line is true, return band `high`, `blocked=true` and only the block codes. Stop.
2. **Factors.** Add the points for every true `factors` line. Cap at 100.
3. **Band.** Pick the band whose range contains the total.
4. **Scam check.** `scam_check_required` is true if any line in `scam_check_required` is true.
5. **Routing.** If not blocked and no scam check, route by `routing` (first use or known, band).

### 4.2 Expression language

`when` lines use a deliberately small language so rules stay reviewable:

- Fields: `amount`, `kyt.risk`, `kyt.categories`, `destination.first_use`, `destination.on_watchlist`, `history.send_count`, `history.median_amount`, `history.new_destinations_24h`, `account.age_days`, `account.total_balance`, `account.hours_since_security_change`, `account.fiat_deposit_72h`, `session.device_age_hours`, `note.matches_keywords`, `band`, `reason_codes`.
- Operators: `== != < <= > >= and or not in`, `*` and `/` on decimals.
- Quoted numbers are decimals (`"10000"`); bare numbers are integers. Division by zero is false, never an error.
- No function calls, loops or variables. Unknown field is a validation error at load time, not at score time.

Use `shopspring/decimal` through `platform/money`.

### 4.3 Features

| Feature | Source in the lab | Source in production |
| --- | --- | --- |
| `amount` (USD) | Send amount × lab price table | Send amount × `marketdata` mid price at creation |
| `destination.first_use` | Not in `transfers.saved_addresses` for the account; insert only on first confirmed send | Same |
| `destination.on_watchlist` | `risk.address_watchlist` | Same |
| `history.*` | `transfers.crypto_sends` for the account, confirmed sends in [now-90 days, now), excluding current send | Same |
| `account.age_days`, `total_balance`, `fiat_deposit_72h`, `hours_since_security_change` | `lab.accounts`, `lab.account_events` | `customers`, `ledger`, `payments`, `identity` |
| `session.device_age_hours` | Device ID from the lab session | `identity` device registry |
| `note.matches_keywords` | Lowercased note contains any keyword (word match) | Same |
| `kyt.*` | `kytfake` | KYT vendor |

`history.median_amount` uses the median of completed sends; with fewer than 3 sends the ratio rules are skipped and `no_send_history` applies.

### 4.4 Rule-set validation

A rule set is refused if: `version` is not greater than the active one; any `when` fails to parse or names an unknown field; bands overlap or leave a gap in 0–100; any reason code lacks an `en` and `es` explanation; `residual_limit` is outside 0–100.

## 5. Score output

```go
type Score struct {
    SendID            SendID
    Value             *int     // nil if unavailable; otherwise 0..100
    Status            string   // scored | unavailable
    WarningRequired   bool
    Band              Band     // low | medium | high
    ReasonCodes       []string // ordered by points, highest first
    Blocked           bool
    ScamCheckRequired bool
    Route             Route    // blocked | held_for_check | cooling_off | queued
    RuleSetVersion    int
    RuleSetSHA256     string
    ScoredAt          time.Time // from platform/clock
}
```

## 6. After the scam check (`EvaluateScamCheck`)

Use the ordered [workflow release policy](../workflow.md#release-policy). Evaluate fresh residual features under the pinned rules; blocks override every other outcome, warning evidence creates review immediately, medium KYT requires review, and missing/incomplete evaluation cannot release. Staff release uses the same screening constraints. The pure reference `after_check` takes the fresh residual score and explicit screening/completion flags; fixture expectations assume unchanged context and are not live measurements.

`total_balance` is all owned asset quantities at the send's price snapshot, before reserving this send; held amounts are still owned. USD values round half-up to cents after asset precision validation. `send_count` and median use confirmed history only. `new_destinations_24h` counts distinct first-use destinations among confirmed sends in [now-24h, now), excluding this send. Test scenarios freeze the clock and explicitly seed context. No current send can make its own destination known.

Version activation rejects non-increasing versions, duplicate/unknown codes, negative/out-of-range points, invalid expression types, incomplete routing, unsupported syntax, missing block/factor explanations and non-covering bands. Runtime activation also preserves an audit note. The high band always requires a check. A rules outage without a previous valid set produces a nullable score/version and `status=unavailable`.

## 7. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSR-001 | Deterministic scores | Same input and rule set version always give the same score; all golden vectors pass | T-SSR-001 |
| REQ-SSR-002 | Blocks win | Any block code returns `blocked=true` regardless of points | T-SSR-002 |
| REQ-SSR-003 | Fail closed | KYT error or timeout returns route `held_for_check` with code `scorer_unavailable` | T-SSR-003 |
| REQ-SSR-004 | Versioned rules | Each score stores version and sha256; activating an invalid rule set is refused and the old one stays active | T-SSR-004 |
| REQ-SSR-005 | Explanations exist | Every reason code that can be produced has an `en` and `es` explanation | T-SSR-005 |
| REQ-SSR-006 | Release policy | Every step of the [workflow release policy](../workflow.md#release-policy) is tested, including the coached-victim guard | T-SSR-006 |
| REQ-SSR-007 | Answers verbatim | Stored answer text equals the customer's message text byte for byte | T-SSR-007 |
| REQ-SSR-008 | Speed | `ScoreSend` p95 under 50 ms excluding KYT; end to end under 300 ms p95 with the fake | T-SSR-008 |

## 8. Tests

- **Golden vectors:** `fixtures/scorer_vectors.json` holds inputs and expected `{score, band, reason_codes, scam_check_required, route}` produced by the reference implementation in `tools/scamshield/gen_fixtures.py`. The Go test loads every vector; any difference fails. If you change the rules on purpose, regenerate the vectors and review the diff in the PR.
- **Property tests:** score is between 0 and 100; adding a true factor never lowers the score; blocks always win.
- **Expression fuzzing:** random `when` strings never panic; they parse or return a validation error.
