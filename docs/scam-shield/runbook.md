# Scam Shield — Runbook

For whoever runs the lab today and, later, for on-call. Metric definitions and recovery requirements are below and in [workflow](workflow.md). Runtime targets require the parent application implementation.

## 1. Daily lab routine

1. `make up` then `make seed` (first time) or `make lab-reset` (keep personas).
2. Open `http://localhost:3000`, pick a persona, run one normal send and one risky send.
3. Check `/lab`: event stream moving, model mode shown, no red counters.
4. Mark each tested send genuine or scam in the run inspector (feeds false-hold metrics).
5. Add any surprising conversation to the eval set (see [eval-set.md §6](eval-set.md#6-keeping-the-set-honest)).

## 2. Alerts and what to do

| Alert | Condition | Severity | First steps |
| --- | --- | --- | --- |
| `SendSignedWhileHeld` | `send_signed_while_held_total` > 0, or `signer_refusals_total{reason="never_queued"}` > 0 | Critical | The kill switch does not help here. Stop the signer (`make stop-signer`), find the send in `send_state_log`, file a P0 bug. Workflow timers/outbox continue. Reconcile in-flight signing attempts before restarting go-signer. |
| `ScamPauseSlow` | p95 `scam_pause_latency_seconds` > 2 s for 10 min | High | Check `agents-worker` consumer lag and model latency in the run inspector. Sends are already held by code, so customers are protected; the chat is just late. |
| `ScamFallbackHigh` | Fallback forms > 10% of checks for 15 min | High | Model or agent problem. Check model mode, credentials, `agents-worker` logs. Forms keep customers protected. |
| `ScorerFailClosed` | `scorer_unavailable` reason > 5% of sends | High | KYT fake or rules store. Check `KYT_FAKE_FAIL_RATE`, Postgres, active rule set. |
| `FraudQueueSla` | Security case older than SLA | Medium | Page the officer on duty (lab: whoever is testing). |
| `FalseHoldSpike` | Sends marked genuine that were held > 30% over a day | Medium | Review the last rule-set change; compare with golden-vector band changes. |
| `OutputCheckBlocks` | Output check replaced a message | Medium | Read the blocked message in the run inspector; add an eval case; fix the prompt. |
| `RuleSetActivationFailed` | Validation refused a rule set | Low | Read the validation errors; the old rule set is still active. |

## 3. Procedures

### Pause scam shield (kill switch)

`/lab` → Controls → "Pause scam shield", or `PUT /v1/lab/killswitch {"scope":"scam_shield","paused":true}`. Effect within 5 s: new held sends show the form instead of the chat; open chats end with the team message. Holds stay in place.

### Change thresholds

1. `/lab/rules` → edit the YAML.
2. **Validate**: read errors and the number of golden vectors whose band changes.
3. Regenerate expectations if the change is intended: `python tools/scamshield/gen_fixtures.py`, then `make evals`.
4. **Activate**: review the diff; note the reason in the activation note.
5. Watch `FalseHoldSpike` and the fraud queue for a day.

### Release a send after a yes (fraud officer)

1. Open the case; read the answers and signals.
2. Call the phone number on file (never one from the chat). Log the call.
3. If the customer confirms it is genuine and you see no pressure or coaching, approve with a note.
4. Ask a second officer to review and approve. The send releases on their approval.
5. If it is a scam: reject, tick "confirmed scam", and give the customer the scam-help steps.

### Reset the lab

`make lab-reset` quiesces workers, removes sends/checks/threads/cases/jobs/inbox/idempotency/activity/reservations, restores seeded balances/history, then resumes workers; keeps rule sets and staff. `make seed` rebuilds everything from fixtures.

### Refresh mock model recordings after a prompt change

`MOCKMODEL_RECORD=1 make evals-live`, review the recording diff, commit with the prompt change.

## 4. Useful queries

```sql
-- Where is this send and how did it get there?
SELECT at, from_state, to_state, actor_kind, actor_id, reason, rule_set_version
FROM transfers.send_state_log WHERE send_id = $1 ORDER BY at;

-- Today's outcomes by rule version
SELECT s.rule_set_version, c.outcome, count(*)
FROM risk.scam_checks c JOIN LATERAL (SELECT rule_set_version FROM risk.send_scores WHERE send_id = c.send_id AND kind = 'initial' AND status = 'scored' ORDER BY scored_at DESC LIMIT 1) s ON true
WHERE c.completed_at >= current_date GROUP BY 1, 2 ORDER BY 1, 2;

-- Held sends with no pause after 30 s (should be in fallback_form)
SELECT send_id, held_at FROM transfers.crypto_sends
WHERE state = 'held_for_check' AND held_at < now() - interval '30 seconds';
```

## Provisioning and recovery

Install tooling with `python3 -m venv .venv` and `.venv/bin/pip install -r tools/scamshield/requirements.txt`; use `make check test-pack PYTHON=.venv/bin/python`. `make lab-config` generates local keys and service token without overwriting existing files. After integrating runtime builds, `make up` waits for database migration and service health. The backend image must include `/app/migrate`, `/app/healthcheck` and `/app/worker --role=workflow|signer`; Python servers expose `/healthz`. These are build acceptance requirements, not supplied executables.

Use `COMPOSE_PROFILES=obs` and set OTEL endpoint to enable observability. All commands select `deploy/compose/scam-shield.compose.yml`; no default compose file is assumed. Model credentials go only to the agent runtime. Private signing key goes only to Go API. MCP has no database credentials. Fresh Postgres initialization creates separate roles; existing v1 lab volumes require a reviewed reset or explicit role migration, never an unnoticed volume wipe.

Recovery: stale scoring jobs retry the same send; stale model processing selects fallback/review; abandoned incomplete checks escalate at 15 minutes; unknown custody attempts query the same operation ID and retain reservations. Never manually reset signing to queued. Restart signer only after reconciliation and review of the refusal/invariant counters.

Metrics: `signer_refusals_total{reason}` counts prevented attempts. `never_queued` means the send is in a state that cannot follow `queued` (`scoring`, `held_for_check`, `paused_scam_check`, `fallback_form`, `cooling_off`), so something upstream put it in the signer's list. `moved_on` means it legitimately left `queued` first (cancelled, blocked, `awaiting_callback` after a new warning, or already claimed). `send_signed_while_held_total` counts actual invariant violations only. Violations and `never_queued` refusals alert; `moved_on` refusals are only counted. Add `scoring_job_age_seconds`, `signing_unknown_total`, `scam_processing_stalled_total`, `scam_output_blocks_total`, `rule_activation_failures_total` and `fraud_case_age_seconds`. False hold = labelled genuine sends held / all labelled genuine sends in the interval; overall hold rate uses all sends. Outcome counters deduplicate by business event ID and include rule version. A missing denominator is reported as unavailable, not zero.

Rule edits in the UI must be saved to the repository rules source before regenerating fixtures. Compare outcome changes as well as bands, review independently specified safety cases, then activate with a required note. Fixture regeneration alone cannot approve weaker protection.
