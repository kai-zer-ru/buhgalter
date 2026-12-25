-- +goose Up
-- +goose StatementBegin
ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_type_check;
ALTER TABLE wallets ADD CONSTRAINT wallets_type_check CHECK (type IN ('cash', 'bank', 'credit_card', 'deposit'));

CREATE TABLE deposits (
    wallet_id            TEXT PRIMARY KEY REFERENCES wallets(id) ON DELETE CASCADE,
    opened_on            TEXT NOT NULL,
    target_amount        BIGINT,
    target_date          TEXT,
    interest_rate        DOUBLE PRECISION,
    interest_period      TEXT CHECK (interest_period IS NULL OR interest_period IN ('day', 'work_day', 'week', 'month', 'year')),
    interest_anchor      TEXT CHECK (interest_anchor IS NULL OR interest_anchor IN ('opened_on', 'calendar')),
    interest_time_local  TEXT,
    alert_at_percent     BIGINT,
    goal_notified_mask   BIGINT NOT NULL DEFAULT 0,
    created_at           TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at           TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE deposit_rate_history (
    id                TEXT PRIMARY KEY,
    wallet_id         TEXT NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    interest_rate     DOUBLE PRECISION NOT NULL,
    interest_period   TEXT NOT NULL,
    interest_anchor   TEXT,
    effective_from    TEXT NOT NULL,
    created_at        TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_deposit_rate_history_wallet ON deposit_rate_history(wallet_id, effective_from);

CREATE TABLE deposit_interest_accruals (
    id                  TEXT PRIMARY KEY,
    wallet_id           TEXT NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    transaction_id      TEXT REFERENCES transactions(id) ON DELETE SET NULL,
    period_from         TEXT NOT NULL,
    period_to           TEXT NOT NULL,
    calculated_amount   BIGINT NOT NULL,
    posted_amount       BIGINT NOT NULL,
    skipped             BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_deposit_interest_wallet ON deposit_interest_accruals(wallet_id, period_from, period_to);

ALTER TABLE notification_settings ADD COLUMN trigger_savings BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE notification_settings ADD COLUMN savings_deadline_days_before BIGINT NOT NULL DEFAULT 7;

INSERT INTO features (key, enabled) VALUES ('savings_goals', TRUE)
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM features WHERE key = 'savings_goals';
ALTER TABLE notification_settings DROP COLUMN IF EXISTS savings_deadline_days_before;
ALTER TABLE notification_settings DROP COLUMN IF EXISTS trigger_savings;
DROP TABLE IF EXISTS deposit_interest_accruals;
DROP TABLE IF EXISTS deposit_rate_history;
DROP TABLE IF EXISTS deposits;
ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_type_check;
ALTER TABLE wallets ADD CONSTRAINT wallets_type_check CHECK (type IN ('cash', 'bank', 'credit_card'));
-- +goose StatementEnd
