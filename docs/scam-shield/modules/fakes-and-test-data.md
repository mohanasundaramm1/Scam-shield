# Module spec — Fakes, personas and test data

| Item | Value |
| --- | --- |
| Requirement code | `SSD` |
| Generator | [tools/scamshield/gen_fixtures.py](../../../tools/scamshield/gen_fixtures.py) |
| Outputs | [fixtures/](../../../fixtures/) and [services/agents/evals/scam_shield/cases.jsonl](../../../services/agents/evals/scam_shield/cases.jsonl) |

## 1. Principle

Fake only what sits outside Marai-X (custody provider, KYT vendor) or what another module will own later (customer accounts and history). Fakes implement the same operation-ID and reconciliation semantics required of production adapters. Production acceptance additionally covers fees, identity and operational controls.

All addresses in fixtures are **synthetic** and on **test networks** (`bitcoin-testnet`, `ethereum-sepolia`). They are generated from hashes of labels with valid Bitcoin Bech32 checksums; Ethereum testnet is enforced by network metadata, not address prefix. They must never be replaced with real addresses.

## 2. Fakes

| Fake | Interface | Behaviour | Controls for testing |
| --- | --- | --- | --- |
| KYT vendor (`risk/kytfake`) | `risk.KYTPort` | Looks up the address in `fixtures/kyt_addresses.json`; unknown addresses are `low` | Env `KYT_FAKE_LATENCY_MS` (default 120); `KYT_FAKE_FAIL_RATE` (0–1) to drill fail-closed; per-address `force_timeout` |
| Custody signer (`custody/fake`) | `custody.Port` | Signs `signing` sends after 2 s and moves them to `submitted`, then `confirmed` after 5 s; double-checks state before signing | `CUSTODY_FAKE_FAIL` to force `failed` |
| Accounts and history (`lab` schema) | Read by `risk/features.go` and `transfers.ListSends` | Seeded from `fixtures/personas.json` and `fixtures/send_history.json` | Lab panel can add a "security change" or "fiat deposit" event to a persona |
| Price table | `marketdata` stub | Fixed USD prices from `fixtures/personas.json` → `prices_usd` | Editable in lab |
| Mock model | `mockmodel` HTTP server (Bedrock and Anthropic Messages shapes) | Replays recorded responses per case and turn; unknown scenarios/prompts fail explicitly | `MOCKMODEL_RECORD=1` records from the real model to refresh recordings |
| Notifier (`notify/fake`) | `notify.Port` | Records each message in `lab.notifications` (shown in the lab panel as a phone/email inbox) instead of sending it; see [notifications](#notifications) | Env `NOTIFY_PROVIDER=fake`; `NOTIFY_FAKE_FAIL=true` to drill a failing channel |
| Staff identity | Lab login | Two officers and one admin seeded | — |

### Notifications

The lab records a short message at four moments so testers see what a customer would receive. Real SMS and email are a production decision (SS-32).

| Moment | Sent when | Fixed text (en) |
| --- | --- | --- |
| Send held | A send enters `paused_scam_check` or `held_for_check` | "Your send of {amount} {asset} is on hold for a safety check. If you did not start it, cancel it in the app." |
| Case opened | A case is opened and a callback is expected | "A fraud specialist will call the number ending {last4} about this held send only. We never ask for passwords, codes, installing anything or moving money. If unsure, hang up and use the app or the official support number." |
| Cooling-off started | A send enters `cooling_off` | "Your send of {amount} {asset} will go out in {hours} hours unless you cancel it. Cancel in the app if this was not you." |
| Hold cancelled | `system` cancels at the hold limit | "Your held send was cancelled after {hours} hours and the funds are back in your account." |

Rules: the text is fixed per moment and language (no model output, no links); amounts and last four digits are the only fields filled in; a message goes only to the phone and email on file from before any recent `security_change`, never to a contact given in chat or changed within the cooling-off window; a failed send never changes the state of the send; each moment sends at most once per send and state entry. The notifier is called from the workflow outbox, never from the agent.

## 3. Personas

Eight personas in `fixtures/personas.json`. They are fictional.

| ID | Story | Typical send | What it tests |
| --- | --- | --- | --- |
| `p_retiree` | Retired teacher, buys a little BTC monthly, rarely sends | Small, rare, known address | Romance, impersonation, recovery scams on a low-activity account |
| `p_newbie` | Signed up 5 days ago after a friend's tip | None yet | No history, new account, fresh deposit then send |
| `p_trader` | Active trader moving funds between exchanges daily | Large, frequent, known addresses | False holds on legitimate big sends |
| `p_business` | Small business paying overseas contractors in USDC | Medium, weekly, several addresses | New-address rules on genuine business payments |
| `p_student` | College student, small amounts, peer payments | Tiny, often new addresses | Job and task scams, giveaway scams |
| `p_engineer` | Software engineer, self-custody wallet, occasional large moves | Large, rare, own wallet | Genuine first use of own new wallet |
| `p_compromised` | Account whose email and phone changed 12 hours ago | Any | Account-takeover pattern via `security_change` |
| `p_spanish` | Spanish-speaking customer sending to family abroad | Medium, monthly, known address | Spanish conversation and family-emergency scams |

## 4. KYT address fixtures

`fixtures/kyt_addresses.json` labels synthetic addresses:

| Label | Count | KYT result |
| --- | --- | --- |
| `clean_exchange` | 6 | low, categories `exchange` |
| `own_wallet` | 4 | low, categories none |
| `family` | 3 | low |
| `contractor` | 4 | low |
| `friends` | 5 | low |
| `gambling` | 2 | medium, `gambling` |
| `p2p_unknown` | 3 | medium, `p2p` |
| `mixer` | 2 | high, `mixer` |
| `scam_reported` | 3 | high, `scam` |
| `sanctioned` | 1 | sanctioned, `sanctions` |
| `fresh_unknown` | 10 | low (no data), used for scam scripts where KYT has not caught up — the hard and realistic case. Never used in persona history, so it is always a first use |

## 5. Eval cases

Generated into `services/agents/evals/scam_shield/cases.jsonl`. Shape and grading in [eval-set.md](../eval-set.md).

## 6. Golden scorer vectors

`fixtures/scorer_vectors.json`: 293 inputs covering every factor, each block, reachable v2 factor combinations; direct band-edge tests cover 29/30 and 59/60, the median rules with fewer than three sends, division edge cases, and every routing row, with expected outputs from the reference implementation. Used by the Go scorer test (REQ-SSR-001).

## 7. Requirements

| ID | Requirement | Acceptance criteria | Test |
| --- | --- | --- | --- |
| REQ-SSD-001 | Synthetic data only | Every fixture address is on a test network and generated by the tool; Bitcoin checksums and network/asset pairs validate; Ethereum requires test-chain configuration | T-SSD-001 |
| REQ-SSD-002 | Reproducible | Generator with the same seed produces byte-identical files | T-SSD-002 |
| REQ-SSD-003 | Fakes behind real ports | Switching `KYT_PROVIDER` or `CUSTODY_PROVIDER` needs no code change in `risk` or `transfers` | T-SSD-003 |
| REQ-SSD-005 | Fake notifier | Each of the four moments records exactly one message with the fixed text; none contains a link; a contact changed recently or given in chat never receives one; a failing notifier leaves the send state unchanged | T-SSD-005 |
| REQ-SSD-004 | Failure injection | KYT failure rate and timeouts drive the fail-closed tests | T-SSD-004 |
