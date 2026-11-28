-- Scam shield slice schema. Split into goose migrations under backend/migrations/ (one file per schema).
-- Money: NUMERIC(38,18). Columns marked -- restricted must never reach logs or traces.
-- Each module's tables are written only by that module (AGENTS.md code rule 2).

CREATE SCHEMA IF NOT EXISTS lab;
CREATE SCHEMA IF NOT EXISTS transfers;
CREATE SCHEMA IF NOT EXISTS risk;
CREATE SCHEMA IF NOT EXISTS cases;
CREATE SCHEMA IF NOT EXISTS platform;

-- ---------------------------------------------------------------- lab (fake customers; replaced by customers/ledger/identity)
CREATE TABLE lab.accounts (
  account_id           TEXT PRIMARY KEY,
  persona_id           TEXT NOT NULL UNIQUE,
  display_name         TEXT NOT NULL,
  locale               TEXT NOT NULL CHECK (locale IN ('en','es')),
  phone_last4          CHAR(4) NOT NULL,
  opened_at            TIMESTAMPTZ NOT NULL,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE lab.balances (
  account_id           TEXT NOT NULL REFERENCES lab.accounts(account_id),
  asset                TEXT NOT NULL CHECK (asset IN ('BTC','ETH','USDC')),
  amount               NUMERIC(38,18) NOT NULL CHECK (amount >= 0),
  held                 NUMERIC(38,18) NOT NULL DEFAULT 0 CHECK (held >= 0 AND held <= amount),
  PRIMARY KEY (account_id, asset)
);

CREATE TABLE lab.account_events (
  event_id             TEXT PRIMARY KEY,
  account_id           TEXT NOT NULL REFERENCES lab.accounts(account_id),
  kind                 TEXT NOT NULL CHECK (kind IN ('security_change','fiat_deposit','new_device')),
  amount_usd           NUMERIC(38,18),
  device_id            TEXT,
  occurred_at          TIMESTAMPTZ NOT NULL
);
CREATE INDEX ON lab.account_events (account_id, kind, occurred_at DESC);

CREATE TABLE lab.prices (
  asset                TEXT PRIMARY KEY,
  usd                  NUMERIC(38,18) NOT NULL CHECK (usd > 0)
);

CREATE TABLE lab.staff (
  staff_id             TEXT PRIMARY KEY,
  display_name         TEXT NOT NULL,
  role                 TEXT NOT NULL CHECK (role IN ('fraud_officer','lab_admin'))
);

CREATE TABLE lab.send_labels (                      -- tester marks for false-hold metrics
  send_id              TEXT PRIMARY KEY,
  label                TEXT NOT NULL CHECK (label IN ('genuine','scam')),
  labelled_by          TEXT NOT NULL,
  labelled_at          TIMESTAMPTZ NOT NULL
);

-- ---------------------------------------------------------------- transfers
CREATE TABLE transfers.saved_addresses (
  account_id           TEXT NOT NULL,
  network              TEXT NOT NULL,
  destination_ref      TEXT NOT NULL,               -- HMAC(network|address)
  first_used_at        TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (account_id, network, destination_ref)
);

CREATE TABLE transfers.crypto_sends (
  send_id              TEXT PRIMARY KEY,
  account_id           TEXT NOT NULL,
  asset                TEXT NOT NULL CHECK (asset IN ('BTC','ETH','USDC')),
  network              TEXT NOT NULL CHECK (network IN ('bitcoin-testnet','ethereum-sepolia')),
  amount               NUMERIC(38,18) NOT NULL CHECK (amount > 0),
  amount_usd           NUMERIC(38,18) NOT NULL CHECK (amount_usd > 0),
  destination_address  TEXT NOT NULL,               -- restricted
  destination_ref      TEXT NOT NULL,
  first_use            BOOLEAN NOT NULL,
  note                 TEXT, -- restricted
  state                TEXT NOT NULL CHECK (state IN ('scoring','held_for_check','paused_scam_check','fallback_form','awaiting_callback','cooling_off','queued','signing','submitted','blocked','cancelled','confirmed','failed')),
  warning_required     BOOLEAN NOT NULL DEFAULT false,
  authorization_revision BIGINT NOT NULL DEFAULT 0,
  price_usd            NUMERIC(38,18) NOT NULL CHECK (price_usd > 0),
  version              BIGINT NOT NULL DEFAULT 1,
  idempotency_key      TEXT NOT NULL,
  device_id            TEXT,
  thread_id            TEXT,
  cooling_off_until    TIMESTAMPTZ,
  held_at              TIMESTAMPTZ,
  created_at           TIMESTAMPTZ NOT NULL,
  updated_at           TIMESTAMPTZ NOT NULL,
  CHECK ((asset = 'BTC' AND network = 'bitcoin-testnet') OR (asset IN ('ETH','USDC') AND network = 'ethereum-sepolia')),
  CHECK (amount = trunc(amount, CASE asset WHEN 'BTC' THEN 8 WHEN 'USDC' THEN 6 ELSE 18 END)),
  UNIQUE (account_id, idempotency_key)
);
CREATE INDEX ON transfers.crypto_sends (account_id, created_at DESC);
CREATE INDEX ON transfers.crypto_sends (state) WHERE state IN ('held_for_check','cooling_off','queued');

CREATE TABLE transfers.send_state_log (
  id                   BIGSERIAL PRIMARY KEY,
  send_id              TEXT NOT NULL REFERENCES transfers.crypto_sends(send_id),
  from_state           TEXT NOT NULL,
  to_state             TEXT NOT NULL,
  actor_kind           TEXT NOT NULL CHECK (actor_kind IN ('customer','agent','rules','staff','system')),
  actor_id             TEXT NOT NULL,
  reason               TEXT NOT NULL,
  rule_set_version     INT,
  at                   TIMESTAMPTZ NOT NULL
);
CREATE INDEX ON transfers.send_state_log (send_id, at);

-- ---------------------------------------------------------------- risk
CREATE TABLE risk.rule_sets (
  version              INT PRIMARY KEY,
  sha256               TEXT NOT NULL UNIQUE,
  body_yaml            TEXT NOT NULL,
  active               BOOLEAN NOT NULL DEFAULT false,
  activation_note      TEXT,
  activated_by         TEXT,
  activated_at         TIMESTAMPTZ,
  created_at           TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX one_active_rule_set ON risk.rule_sets (active) WHERE active;

CREATE TABLE risk.kyt_results (
  network              TEXT NOT NULL,
  destination_ref      TEXT NOT NULL,
  risk                 TEXT NOT NULL CHECK (risk IN ('low','medium','high','sanctioned')),
  categories           TEXT[] NOT NULL DEFAULT '{}',
  provider             TEXT NOT NULL,               -- 'fake' in the lab
  screened_at          TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (network, destination_ref, screened_at)
);

CREATE TABLE risk.address_watchlist (
  network              TEXT NOT NULL,
  destination_ref      TEXT NOT NULL,
  case_id              TEXT NOT NULL,
  added_by             TEXT NOT NULL,
  added_at             TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (network, destination_ref)
);

CREATE TABLE risk.send_scores (
  send_id              TEXT NOT NULL,
  attempt_id           TEXT PRIMARY KEY,
  kind                 TEXT NOT NULL CHECK (kind IN ('initial','residual','release','signing')),
  status               TEXT NOT NULL CHECK (status IN ('scored','unavailable')),
  input_snapshot       JSONB NOT NULL, -- codes, refs and decimals only; no raw address or note
  evidence_revision    BIGINT NOT NULL DEFAULT 0,
  score                INT CHECK (score BETWEEN 0 AND 100),
  band                 TEXT CHECK (band IN ('low','medium','high')),
  reason_codes         TEXT[] NOT NULL,
  factors              JSONB NOT NULL,              -- [{code, points}]
  blocked              BOOLEAN NOT NULL,
  scam_check_required  BOOLEAN NOT NULL,
  route                TEXT NOT NULL,
  rule_set_version     INT REFERENCES risk.rule_sets(version),
  rule_set_sha256      TEXT,
  scored_at            TIMESTAMPTZ NOT NULL,
  CHECK ((status = 'scored' AND score IS NOT NULL AND band IS NOT NULL AND rule_set_version IS NOT NULL AND rule_set_sha256 IS NOT NULL) OR
         (status = 'unavailable' AND score IS NULL AND band IS NULL AND route = 'held_for_check'))
);

CREATE TABLE risk.scam_checks (
  scam_check_id        TEXT PRIMARY KEY,
  send_id              TEXT NOT NULL UNIQUE,
  source               TEXT NOT NULL CHECK (source IN ('agent','form')),
  status               TEXT NOT NULL CHECK (status IN ('active','completed','escalated','cancelled')),
  evidence_revision    BIGINT NOT NULL DEFAULT 0,
  warning_seen         BOOLEAN NOT NULL DEFAULT false,
  completion_reason    TEXT CHECK (completion_reason IN ('all_answered','remote_access','turn_limit','budget_limit','model_unavailable','customer_abandoned','staff_review','customer_cancelled','blocked')),
  processing_started_at TIMESTAMPTZ,
  started_at           TIMESTAMPTZ NOT NULL,
  locale               TEXT NOT NULL,
  summary              TEXT,                        -- restricted (model output about the customer)
  outcome              TEXT CHECK (outcome IN ('fraud_review','released_by_rules','blocked')),
  residual_score       INT,
  idempotency_key      TEXT NOT NULL UNIQUE,
  completed_at         TIMESTAMPTZ,
  CHECK (status <> 'completed' OR (completed_at IS NOT NULL AND outcome IS NOT NULL))
);

CREATE TABLE risk.scam_check_answers (
  observation_id       TEXT PRIMARY KEY,
  revision             BIGINT NOT NULL,
  classifier_version   TEXT NOT NULL,
  observed_at          TIMESTAMPTZ NOT NULL,
  scam_check_id        TEXT NOT NULL REFERENCES risk.scam_checks(scam_check_id),
  question_id          TEXT NOT NULL CHECK (question_id IN ('Q1','Q2','Q3','Q4','Q5','Q6','F1','F2','F3')),
  message_id           TEXT,
  verbatim             TEXT NOT NULL,               -- restricted
  class                TEXT NOT NULL CHECK (class IN ('yes','no','unclear')),
  UNIQUE (scam_check_id, question_id, message_id),
  CHECK (message_id IS NOT NULL)
);

CREATE TABLE risk.scam_check_signals (
  scam_check_id        TEXT NOT NULL REFERENCES risk.scam_checks(scam_check_id),
  code                 TEXT NOT NULL,
  message_id           TEXT NOT NULL,
  quote                TEXT NOT NULL,               -- restricted
  PRIMARY KEY (scam_check_id, code, message_id)
);

-- ---------------------------------------------------------------- threads (agentbridge slice; customer-visible chat)
CREATE TABLE platform.threads (
  thread_id            TEXT PRIMARY KEY,
  account_id           TEXT NOT NULL,
  send_id              TEXT NOT NULL UNIQUE,
  agent_id             TEXT NOT NULL,
  next_sequence        BIGINT NOT NULL DEFAULT 1,
  version              BIGINT NOT NULL DEFAULT 1,
  created_at           TIMESTAMPTZ NOT NULL
);

CREATE TABLE platform.thread_messages (
  message_id           TEXT PRIMARY KEY,
  thread_id            TEXT NOT NULL REFERENCES platform.threads(thread_id),
  role                 TEXT NOT NULL CHECK (role IN ('agent','customer','system')),
  sequence             BIGINT NOT NULL,
  question_id          TEXT CHECK (question_id IN ('Q1','Q2','Q3','Q4','Q5','Q6','F1','F2','F3')),
  reply_to_message_id  TEXT,
  processed_at         TIMESTAMPTZ,
  text                 TEXT NOT NULL,               -- restricted
  idempotency_key      TEXT NOT NULL,
  created_at           TIMESTAMPTZ NOT NULL,
  UNIQUE (thread_id, sequence),
  UNIQUE (thread_id, idempotency_key)
);
CREATE INDEX ON platform.thread_messages (thread_id, created_at);

CREATE TABLE platform.activity (
  activity_id          TEXT PRIMARY KEY,
  account_id           TEXT NOT NULL,
  send_id              TEXT,
  actor                TEXT NOT NULL CHECK (actor IN ('customer','agent','rules','staff')),
  kind                 TEXT NOT NULL,
  text                 TEXT NOT NULL,
  at                   TIMESTAMPTZ NOT NULL
);
CREATE INDEX ON platform.activity (account_id, at DESC);

CREATE TABLE platform.audit_log (
  id                   BIGSERIAL PRIMARY KEY,
  actor_kind           TEXT NOT NULL,
  actor_id             TEXT NOT NULL,
  action               TEXT NOT NULL,
  target               TEXT NOT NULL,
  detail               JSONB NOT NULL,              -- no restricted fields
  at                   TIMESTAMPTZ NOT NULL
);

-- ---------------------------------------------------------------- cases
CREATE TABLE cases.cases (
  case_id              TEXT PRIMARY KEY,
  send_id              TEXT NOT NULL,
  account_id           TEXT NOT NULL,
  queue                TEXT NOT NULL CHECK (queue IN ('support','fraud','compliance','payments','institutional')),
  category             TEXT NOT NULL,
  urgency              TEXT NOT NULL CHECK (urgency IN ('normal','money','security')),
  status               TEXT NOT NULL CHECK (status IN ('open','awaiting_second_approval','released','rejected','customer_cancelled','blocked')),
  version              BIGINT NOT NULL DEFAULT 1,
  evidence_revision    BIGINT NOT NULL DEFAULT 0,
  opened_by            TEXT NOT NULL,               -- agent ID, 'rules', or staff ID
  agent_summary        TEXT,                        -- restricted, untrusted
  sla_due_at           TIMESTAMPTZ NOT NULL,
  idempotency_key      TEXT NOT NULL UNIQUE,
  opened_at            TIMESTAMPTZ NOT NULL,
  closed_at            TIMESTAMPTZ
);
CREATE UNIQUE INDEX one_fraud_case_per_send ON cases.cases (send_id) WHERE queue = 'fraud';

CREATE TABLE cases.callbacks (
  callback_id          TEXT PRIMARY KEY,
  case_id              TEXT NOT NULL REFERENCES cases.cases(case_id),
  staff_id             TEXT NOT NULL,
  used_phone_on_file   BOOLEAN NOT NULL,
  reached              BOOLEAN NOT NULL,
  evidence_revision    BIGINT NOT NULL,
  outcome              TEXT NOT NULL CHECK (outcome IN ('genuine_confirmed','scam_confirmed','customer_unsure','no_answer','left_voicemail')),
  notes                TEXT,                        -- restricted
  at                   TIMESTAMPTZ NOT NULL
);

CREATE TABLE cases.approvals (
  approval_id          TEXT PRIMARY KEY,
  case_id              TEXT NOT NULL REFERENCES cases.cases(case_id),
  staff_id             TEXT NOT NULL,
  evidence_revision    BIGINT NOT NULL,
  callback_id          TEXT NOT NULL REFERENCES cases.callbacks(callback_id),
  note                 TEXT, -- restricted
  at                   TIMESTAMPTZ NOT NULL,
  UNIQUE (case_id, staff_id, evidence_revision, callback_id)                        -- same officer cannot approve twice
);

CREATE TABLE cases.case_events (
  id                   BIGSERIAL PRIMARY KEY,
  case_id              TEXT NOT NULL REFERENCES cases.cases(case_id),
  kind                 TEXT NOT NULL,
  actor                TEXT NOT NULL,
  detail               TEXT, -- restricted
  at                   TIMESTAMPTZ NOT NULL
);

-- ---------------------------------------------------------------- outbox
CREATE TABLE platform.outbox (
  event_id             TEXT NOT NULL UNIQUE,
  id                   BIGSERIAL PRIMARY KEY,
  topic                TEXT NOT NULL,
  key                  TEXT NOT NULL,
  payload              BYTEA NOT NULL,              -- Protobuf
  headers              JSONB NOT NULL DEFAULT '{}',
  created_at           TIMESTAMPTZ NOT NULL,
  published_at         TIMESTAMPTZ
);
CREATE INDEX outbox_unpublished ON platform.outbox (id) WHERE published_at IS NULL;

-- Atomic workflow operations lock send, check, case, then balance in that order.
-- External provider calls occur outside transactions; compare versions before applying results.
CREATE TABLE transfers.reservations (
  send_id TEXT PRIMARY KEY REFERENCES transfers.crypto_sends(send_id),
  account_id TEXT NOT NULL,
  asset TEXT NOT NULL,
  amount NUMERIC(38,18) NOT NULL CHECK (amount > 0),
  status TEXT NOT NULL CHECK (status IN ('held','consumed','released')),
  created_at TIMESTAMPTZ NOT NULL,
  settled_at TIMESTAMPTZ,
  FOREIGN KEY (account_id, asset) REFERENCES lab.balances(account_id, asset),
  CHECK ((status = 'held') = (settled_at IS NULL))
);
CREATE TABLE transfers.signing_attempts (
  send_id TEXT PRIMARY KEY REFERENCES transfers.crypto_sends(send_id),
  operation_id TEXT NOT NULL UNIQUE,
  status TEXT NOT NULL CHECK (status IN ('claimed','unknown','submitted','confirmed','failed')),
  provider_ref TEXT,
  authorization_revision BIGINT NOT NULL,
  lease_owner TEXT,
  lease_until TIMESTAMPTZ,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE platform.jobs (
  job_id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('score','screen','reconcile_signing','process_message')),
  target_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pending','running','completed')),
  attempts INT NOT NULL DEFAULT 0,
  lease_until TIMESTAMPTZ,
  available_at TIMESTAMPTZ NOT NULL,
  UNIQUE (kind, target_id)
);
CREATE TABLE platform.idempotency (
  principal_id TEXT NOT NULL,
  operation TEXT NOT NULL,
  key TEXT NOT NULL,
  payload_sha256 TEXT NOT NULL,
  response JSONB NOT NULL, -- restricted; original authorized response, never logged
  created_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (principal_id, operation, key)
);
CREATE TABLE platform.inbox (
  consumer TEXT NOT NULL,
  event_id TEXT NOT NULL,
  processed_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (consumer, event_id)
);
CREATE TABLE platform.agent_runs (
  run_id TEXT PRIMARY KEY,
  send_id TEXT NOT NULL REFERENCES transfers.crypto_sends(send_id),
  thread_id TEXT NOT NULL REFERENCES platform.threads(thread_id),
  trigger_id TEXT NOT NULL UNIQUE,
  status TEXT NOT NULL CHECK (status IN ('running','waiting','completed','failed')),
  processing_started_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ NOT NULL
);
ALTER TABLE risk.scam_check_answers ADD FOREIGN KEY (message_id) REFERENCES platform.thread_messages(message_id);
ALTER TABLE risk.scam_check_signals ADD FOREIGN KEY (message_id) REFERENCES platform.thread_messages(message_id);
ALTER TABLE platform.thread_messages ADD FOREIGN KEY (reply_to_message_id) REFERENCES platform.thread_messages(message_id);
CREATE INDEX ON risk.send_scores (send_id, scored_at DESC);
CREATE INDEX ON platform.jobs (available_at) WHERE status <> 'completed';

CREATE TABLE transfers.authorizations (
  send_id TEXT PRIMARY KEY REFERENCES transfers.crypto_sends(send_id),
  send_version BIGINT NOT NULL,
  evidence_revision BIGINT NOT NULL,
  rule_set_version INT NOT NULL REFERENCES risk.rule_sets(version),
  rule_set_sha256 TEXT NOT NULL,
  screening_attempt_id TEXT NOT NULL REFERENCES risk.send_scores(attempt_id),
  expires_at TIMESTAMPTZ NOT NULL,
  invalidated_at TIMESTAMPTZ
);
