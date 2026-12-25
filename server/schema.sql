-- Snapshot for sqlc (source of truth: internal/db/migrations/*.sql via goose).
-- After each migration, update this file before `make sqlc`.

CREATE OR REPLACE FUNCTION utc_now_text() RETURNS text
LANGUAGE sql
STABLE
AS $$
    SELECT to_char((CURRENT_TIMESTAMP AT TIME ZONE 'UTC'), 'YYYY-MM-DD HH24:MI:SS')
$$;

CREATE OR REPLACE FUNCTION utc_yesterday_text() RETURNS text
LANGUAGE sql
STABLE
AS $$
    SELECT to_char(((CURRENT_TIMESTAMP AT TIME ZONE 'UTC') - interval '1 day'), 'YYYY-MM-DD HH24:MI:SS')
$$;

CREATE TABLE system_settings (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    is_configured   BOOLEAN NOT NULL DEFAULT FALSE,
    external_url    TEXT,
    notification_secret_key TEXT NOT NULL DEFAULT '',
    receipt_api_token_encrypted TEXT NOT NULL DEFAULT '',
    app_version     TEXT NOT NULL DEFAULT '',
    previous_app_version TEXT,
    backup_enabled  BOOLEAN NOT NULL DEFAULT FALSE,
    backup_time     TEXT DEFAULT '03:00',
    backup_retention BIGINT NOT NULL DEFAULT 7,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE features (
    key         TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL,
    updated_at  TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE users (
    id              TEXT PRIMARY KEY,
    login           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    display_name    TEXT,
    is_admin        BOOLEAN NOT NULL DEFAULT FALSE,
    language        TEXT NOT NULL DEFAULT 'ru',
    currency        TEXT NOT NULL DEFAULT 'RUB',
    timezone        TEXT NOT NULL DEFAULT 'Europe/Moscow',
    theme           TEXT NOT NULL DEFAULT 'system',
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'pending', 'banned')),
    kind            TEXT NOT NULL DEFAULT 'person' CHECK (kind IN ('person', 'family')),
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE family (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    kind              TEXT NOT NULL DEFAULT 'family' CHECK (kind IN ('family', 'team')),
    owner_user_id     TEXT NOT NULL REFERENCES users(id),
    principal_user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    created_at        TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at        TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE family_members (
    family_id TEXT NOT NULL REFERENCES family(id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    role         TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    joined_at    TEXT NOT NULL DEFAULT (utc_now_text()),
    PRIMARY KEY (family_id, user_id)
);
CREATE UNIQUE INDEX idx_family_one_owner ON family_members(family_id) WHERE role = 'owner';

CREATE TABLE family_invites (
    id            TEXT PRIMARY KEY,
    family_id  TEXT NOT NULL REFERENCES family(id) ON DELETE CASCADE,
    code          TEXT NOT NULL UNIQUE,
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'used', 'revoked')),
    created_by    TEXT NOT NULL REFERENCES users(id),
    created_at    TEXT NOT NULL DEFAULT (utc_now_text()),
    expires_at    TEXT NOT NULL,
    used_by       TEXT REFERENCES users(id) ON DELETE SET NULL,
    used_at       TEXT
);

CREATE TABLE sessions (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      TEXT NOT NULL UNIQUE,
    last_activity   TEXT NOT NULL DEFAULT (utc_now_text()),
    expires_at      TEXT NOT NULL,
    ip_address      TEXT,
    user_agent      TEXT,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_token ON sessions(token_hash);

CREATE TABLE api_tokens (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    token_hash      TEXT NOT NULL UNIQUE,
    token_prefix    TEXT NOT NULL,
    expires_at      TEXT,
    last_used_at    TEXT,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_api_tokens_user ON api_tokens(user_id);

CREATE TABLE banks (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    bic             TEXT,
    icon_path       TEXT NOT NULL,
    sort_order      BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE wallets (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    type                TEXT NOT NULL CHECK (type IN ('cash', 'bank', 'credit_card', 'deposit')),
    bank_id             TEXT REFERENCES banks(id),
    initial_balance     BIGINT NOT NULL DEFAULT 0,
    current_balance     BIGINT NOT NULL DEFAULT 0,
    credit_limit        BIGINT,
    payment_wallet_id  TEXT REFERENCES wallets(id),
    auto_topup_enabled  BOOLEAN NOT NULL DEFAULT FALSE,
    auto_topup_threshold BIGINT,
    auto_topup_target   BIGINT,
    auto_topup_source_wallet_id TEXT REFERENCES wallets(id),
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived', 'deleted')),
    is_primary          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at          TEXT NOT NULL DEFAULT (utc_now_text()),
    currency            TEXT NOT NULL DEFAULT 'RUB',
    original_owner_user_id TEXT REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_wallets_user ON wallets(user_id);

CREATE TABLE categories (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    type            TEXT NOT NULL CHECK (type IN ('income', 'expense')),
    icon            TEXT NOT NULL DEFAULT 'default',
    sort_order      BIGINT NOT NULL DEFAULT 0,
    is_primary      BOOLEAN NOT NULL DEFAULT FALSE,
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_categories_user ON categories(user_id);

CREATE TABLE subcategories (
    id              TEXT PRIMARY KEY,
    category_id     TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    icon            TEXT NOT NULL DEFAULT 'default',
    sort_order      BIGINT NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    UNIQUE(category_id, name)
);
CREATE INDEX idx_subcategories_category ON subcategories(category_id);

CREATE TABLE stores (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    name_normalized TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    UNIQUE(user_id, name_normalized)
);
CREATE INDEX idx_stores_user ON stores(user_id);

CREATE TABLE receipt_imports (
    id                      TEXT PRIMARY KEY,
    user_id                 TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fiscal_drive_number     TEXT NOT NULL,
    fiscal_document_number  TEXT NOT NULL,
    fiscal_sign             TEXT NOT NULL,
    total_sum               BIGINT NOT NULL,
    store_id                TEXT REFERENCES stores(id),
    transaction_date        TEXT NOT NULL,
    payload_json            TEXT NOT NULL,
    check_url               TEXT NOT NULL,
    created_at              TEXT NOT NULL DEFAULT (utc_now_text()),
    UNIQUE(user_id, fiscal_drive_number, fiscal_document_number, fiscal_sign)
);
CREATE INDEX idx_receipt_imports_user ON receipt_imports(user_id);

CREATE TABLE receipt_import_item_categories (
    receipt_import_id   TEXT NOT NULL REFERENCES receipt_imports(id) ON DELETE CASCADE,
    item_index          BIGINT NOT NULL,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id         TEXT NOT NULL,
    subcategory_id      TEXT,
    PRIMARY KEY (receipt_import_id, item_index)
);
CREATE INDEX idx_receipt_item_cat_user ON receipt_import_item_categories(user_id, receipt_import_id);

CREATE TABLE receipt_fiscal_previews (
    user_id                 TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fiscal_drive_number     TEXT NOT NULL,
    fiscal_document_number  TEXT NOT NULL,
    fiscal_sign             TEXT NOT NULL,
    result_json             TEXT NOT NULL,
    fetched_at              TEXT NOT NULL,
    PRIMARY KEY (user_id, fiscal_drive_number, fiscal_document_number, fiscal_sign)
);
CREATE INDEX idx_receipt_fiscal_previews_user_fetched ON receipt_fiscal_previews(user_id, fetched_at DESC);

CREATE TABLE subscriptions (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    description     TEXT,
    icon            TEXT,
    website_url     TEXT,
    amount          BIGINT NOT NULL CHECK (amount > 0),
    wallet_id      TEXT NOT NULL REFERENCES wallets(id),
    subcategory_id  TEXT REFERENCES subcategories(id),
    period          TEXT NOT NULL CHECK (period IN ('week', 'two_weeks', 'month', 'quarter', 'half_year', 'year')),
    weekday         BIGINT CHECK (weekday BETWEEN 1 AND 7),
    day_of_month    BIGINT CHECK (day_of_month BETWEEN 1 AND 31),
    start_date      TEXT NOT NULL,
    time_local      TEXT NOT NULL DEFAULT '00:00',
    next_run_at     TEXT NOT NULL,
    upcoming_run_ats TEXT NOT NULL DEFAULT '[]',
    last_run_at     TEXT,
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_subscriptions_user ON subscriptions(user_id);
CREATE INDEX idx_subscriptions_due ON subscriptions(user_id, active, next_run_at);
CREATE INDEX idx_subscriptions_subcategory ON subscriptions(subcategory_id);

CREATE TABLE shops (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    icon            TEXT NOT NULL DEFAULT 'default',
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE shop_aliases (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    shop_id TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    created_at  TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_shop_aliases_shop ON shop_aliases(shop_id);

CREATE TABLE tags (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE transactions (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    wallet_id          TEXT NOT NULL REFERENCES wallets(id),
    type                TEXT NOT NULL CHECK (type IN ('income', 'expense', 'transfer')),
    kind                TEXT NOT NULL DEFAULT 'manual' CHECK (kind IN ('manual', 'future')),
    amount              BIGINT NOT NULL CHECK (amount > 0),
    description         TEXT,
    category_id         TEXT REFERENCES categories(id),
    subcategory_id      TEXT REFERENCES subcategories(id),
    transfer_group_id   TEXT,
    transfer_wallet_id TEXT REFERENCES wallets(id),
    store_id            TEXT REFERENCES stores(id),
    receipt_import_id   TEXT REFERENCES receipt_imports(id),
    receipt_item_index  BIGINT,
    transaction_date    TEXT NOT NULL,
    affects_balance     BOOLEAN NOT NULL DEFAULT TRUE,
    subscription_id     TEXT REFERENCES subscriptions(id) ON DELETE SET NULL,
    shop_id         TEXT REFERENCES shops(id) ON DELETE SET NULL,
    created_by_user_id  TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at          TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_tx_user ON transactions(user_id);
CREATE INDEX idx_tx_wallet ON transactions(wallet_id);
CREATE INDEX idx_tx_date ON transactions(transaction_date);
CREATE INDEX idx_tx_transfer_group ON transactions(transfer_group_id);
CREATE INDEX idx_tx_kind ON transactions(kind);
CREATE INDEX idx_tx_subscription ON transactions(subscription_id);
CREATE INDEX idx_tx_shop ON transactions(shop_id);

CREATE TABLE user_change_events (
    id           BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type  TEXT NOT NULL CHECK (entity_type IN ('transaction')),
    entity_id    TEXT NOT NULL,
    action       TEXT NOT NULL CHECK (action IN ('created', 'updated', 'deleted')),
    occurred_at  TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_user_change_events_user_id ON user_change_events(user_id, id);
CREATE INDEX idx_tx_user_wallet_balance ON transactions(user_id, wallet_id, kind, type, transaction_date);
CREATE INDEX idx_tx_store ON transactions(user_id, store_id);
CREATE INDEX idx_tx_receipt_import ON transactions(receipt_import_id);

CREATE TABLE transaction_tags (
    transaction_id  TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    tag_id          TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);
CREATE INDEX idx_transaction_tags_tag ON transaction_tags(tag_id);

CREATE TABLE transaction_templates (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    type            TEXT NOT NULL CHECK (type IN ('income', 'expense', 'transfer')),
    wallet_id      TEXT REFERENCES wallets(id) ON DELETE SET NULL,
    to_wallet_id   TEXT REFERENCES wallets(id) ON DELETE SET NULL,
    category_id     TEXT REFERENCES categories(id) ON DELETE SET NULL,
    subcategory_id  TEXT REFERENCES subcategories(id) ON DELETE SET NULL,
    amount          BIGINT CHECK (amount IS NULL OR amount > 0),
    description     TEXT,
    shop_id     TEXT REFERENCES shops(id) ON DELETE SET NULL,
    icon            TEXT,
    sort_order      BIGINT NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_transaction_templates_user ON transaction_templates(user_id, sort_order, name);

CREATE TABLE transaction_template_tags (
    template_id  TEXT NOT NULL REFERENCES transaction_templates(id) ON DELETE CASCADE,
    tag_id       TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, tag_id)
);
CREATE INDEX idx_transaction_template_tags_tag ON transaction_template_tags(tag_id);

CREATE TABLE category_rules (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind                TEXT NOT NULL CHECK (kind IN ('category_wallet', 'text_category')),
    pattern             TEXT,
    category_id         TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    subcategory_id      TEXT REFERENCES subcategories(id) ON DELETE SET NULL,
    default_wallet_id  TEXT REFERENCES wallets(id) ON DELETE SET NULL,
    priority            BIGINT NOT NULL DEFAULT 0,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at          TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_category_rules_user_kind ON category_rules(user_id, kind, priority, id);

CREATE TABLE recurring_operations (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type            TEXT NOT NULL CHECK (type IN ('income', 'expense')),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    description     TEXT,
    wallet_id      TEXT NOT NULL REFERENCES wallets(id),
    category_id     TEXT NOT NULL REFERENCES categories(id),
    subcategory_id  TEXT REFERENCES subcategories(id),
    period          TEXT NOT NULL CHECK (period IN ('week', 'two_weeks', 'month', 'year')),
    weekday         BIGINT CHECK (weekday BETWEEN 1 AND 7),
    day_of_month    BIGINT CHECK (day_of_month BETWEEN 1 AND 31),
    start_date      TEXT NOT NULL,
    time_local      TEXT NOT NULL DEFAULT '00:00',
    next_run_at     TEXT NOT NULL,
    last_run_at     TEXT,
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_recurring_ops_user ON recurring_operations(user_id);
CREATE INDEX idx_recurring_ops_due ON recurring_operations(user_id, active, next_run_at);

CREATE TABLE debtors (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE debts (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    debtor_id       TEXT NOT NULL REFERENCES debtors(id),
    direction       TEXT NOT NULL CHECK (direction IN ('lent', 'borrowed')),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    affects_balance BOOLEAN NOT NULL DEFAULT TRUE,
    debt_date       TEXT NOT NULL,
    due_date        TEXT NOT NULL,
    description     TEXT,
    transaction_id  TEXT REFERENCES transactions(id),
    is_settled      BOOLEAN NOT NULL DEFAULT FALSE,
    settled_at      TEXT,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    currency        TEXT NOT NULL DEFAULT 'RUB'
);
CREATE INDEX idx_debts_user ON debts(user_id);
CREATE INDEX idx_debts_debtor ON debts(debtor_id);
CREATE INDEX idx_debts_due ON debts(due_date);

CREATE TABLE debt_transactions (
    debt_id         TEXT NOT NULL REFERENCES debts(id) ON DELETE CASCADE,
    transaction_id  TEXT NOT NULL REFERENCES transactions(id),
    role            TEXT NOT NULL CHECK (role IN ('open', 'settle')),
    PRIMARY KEY (debt_id, transaction_id)
);
CREATE UNIQUE INDEX idx_debt_transactions_tx ON debt_transactions(transaction_id);

CREATE TABLE credits (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                TEXT,
    credit_kind         TEXT NOT NULL DEFAULT 'consumer'
                        CHECK (credit_kind IN ('consumer', 'mortgage')),
    principal_amount    BIGINT NOT NULL,
    property_price      BIGINT,
    down_payment        BIGINT NOT NULL DEFAULT 0,
    down_payment_affects_balance BOOLEAN NOT NULL DEFAULT FALSE,
    down_payment_transaction_id TEXT REFERENCES transactions(id),
    principal_affects_balance BOOLEAN NOT NULL DEFAULT FALSE,
    principal_transaction_id TEXT REFERENCES transactions(id),
    issue_date          TEXT NOT NULL,
    term_months         BIGINT NOT NULL,
    interest_rate       DOUBLE PRECISION NOT NULL DEFAULT 0,
    payment_interval    TEXT NOT NULL DEFAULT 'month'
                        CHECK (payment_interval IN ('month', 'week', 'two_weeks', 'manual')),
    paid_amount         BIGINT NOT NULL DEFAULT 0,
    monthly_payment     BIGINT NOT NULL,
    debit_wallet_id    TEXT NOT NULL REFERENCES wallets(id),
    debit_time_local    TEXT,
    bank_id             TEXT REFERENCES banks(id),
    bank_id_locked      BOOLEAN NOT NULL DEFAULT FALSE,
    added_retroactively BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at         TEXT NOT NULL DEFAULT (utc_now_text()),
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    closed_at           TEXT,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at          TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE credit_payments (
    id                  TEXT PRIMARY KEY,
    credit_id           TEXT NOT NULL REFERENCES credits(id) ON DELETE CASCADE,
    transaction_id      TEXT REFERENCES transactions(id),
    amount              BIGINT NOT NULL,
    payment_date        TEXT NOT NULL,
    kind                TEXT NOT NULL DEFAULT 'scheduled'
                        CHECK (kind IN ('scheduled', 'early', 'auto', 'retroactive')),
    is_applied          BOOLEAN NOT NULL DEFAULT FALSE,
    exclude_from_stats  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_credits_user ON credits(user_id);
CREATE INDEX idx_credits_status ON credits(user_id, status);
CREATE INDEX idx_credit_payments_credit ON credit_payments(credit_id);
CREATE INDEX idx_credit_payments_date ON credit_payments(payment_date);
CREATE INDEX idx_credit_payments_applied ON credit_payments(credit_id, is_applied);

CREATE TABLE import_keys (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    response_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX idx_import_keys_user_key ON import_keys (user_id, idempotency_key);

CREATE TABLE password_reset_requests (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    dismissed_at TEXT
);
CREATE INDEX idx_password_reset_requests_pending ON password_reset_requests(user_id)
WHERE dismissed_at IS NULL;

CREATE TABLE import_jobs (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    error_message TEXT,
    report_json TEXT,
    created_at TEXT NOT NULL,
    started_at TEXT,
    finished_at TEXT,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_import_jobs_user_created ON import_jobs (user_id, created_at DESC);

CREATE TABLE notification_settings (
    user_id             TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    telegram_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    telegram_bot_token  TEXT,
    telegram_chat_id    TEXT,
    max_enabled         BOOLEAN NOT NULL DEFAULT FALSE,
    max_provider        TEXT CHECK (max_provider IN ('a161', 'official')),
    max_token           TEXT,
    max_user_id         BIGINT,
    max_recipient_id    BIGINT,
    trigger_debt        BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_credit      BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_planned     BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_negative_balance BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_budget BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_auto_topup_disabled BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_user_registration BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_password_reset BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_subscription BOOLEAN NOT NULL DEFAULT TRUE,
    trigger_savings     BOOLEAN NOT NULL DEFAULT TRUE,
    savings_deadline_days_before BIGINT NOT NULL DEFAULT 7,
    debt_days_before    BIGINT NOT NULL DEFAULT 1,
    my_debt_overdue_days_limit BIGINT NOT NULL DEFAULT 7,
    owed_debt_overdue_start_after_days BIGINT NOT NULL DEFAULT 0,
    owed_debt_overdue_days_limit BIGINT NOT NULL DEFAULT 7,
    credit_days_before  BIGINT NOT NULL DEFAULT 1,
    subscription_days_before BIGINT NOT NULL DEFAULT 1,
    notification_time_local TEXT NOT NULL DEFAULT '00:00',
    keyboard_telegram   TEXT NOT NULL DEFAULT '{"rows":[]}',
    keyboard_max        TEXT NOT NULL DEFAULT '{"rows":[]}',
    updated_at          TEXT NOT NULL DEFAULT (utc_now_text())
);

CREATE TABLE notification_log (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    trigger_type    TEXT NOT NULL,
    channel         TEXT NOT NULL,
    entity_id       TEXT,
    dedup_date      TEXT,
    status          TEXT NOT NULL,
    message         TEXT,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text())
);
CREATE INDEX idx_notification_log_dedup
    ON notification_log (user_id, trigger_type, channel, entity_id, dedup_date);

CREATE TABLE notification_templates (
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    trigger_type    TEXT NOT NULL CHECK (trigger_type IN (
                        'debt_overdue', 'debt_due_soon', 'credit_payment', 'planned_operation',
                        'balance_shortfall', 'budget_threshold', 'auto_topup_disabled',
                        'user_registration', 'password_reset', 'test'
                    )),
    template        TEXT NOT NULL,
    keyboard_telegram TEXT NOT NULL DEFAULT '{"rows":[]}',
    keyboard_max      TEXT NOT NULL DEFAULT '{"rows":[]}',
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    PRIMARY KEY (user_id, trigger_type)
);

CREATE TABLE notification_intercept_bank_bindings (
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    wallet_id    TEXT NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    bank_id       TEXT NOT NULL REFERENCES banks(id),
    package_name  TEXT NOT NULL,
    PRIMARY KEY (user_id, wallet_id)
);

CREATE TABLE notification_intercept_card_bindings (
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    bank_id     TEXT NOT NULL REFERENCES banks(id),
    last4       TEXT NOT NULL CHECK (length(last4) = 4 AND last4 ~ '^[0-9]{4}$'),
    wallet_id  TEXT NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, bank_id, last4)
);
CREATE INDEX idx_notification_intercept_card_bindings_user
    ON notification_intercept_card_bindings (user_id);

CREATE TABLE budgets (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    scope           TEXT NOT NULL CHECK (scope IN ('category', 'subcategory', 'all_expense', 'all_income')),
    category_id     TEXT REFERENCES categories(id),
    subcategory_id  TEXT REFERENCES subcategories(id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    period          TEXT NOT NULL DEFAULT 'month' CHECK (period = 'month'),
    wallet_id      TEXT REFERENCES wallets(id),
    month           TEXT NOT NULL DEFAULT '',
    copy_forward    BOOLEAN NOT NULL DEFAULT FALSE,
    rollover        BOOLEAN NOT NULL DEFAULT FALSE,
    alert_at_percent BIGINT NOT NULL DEFAULT 90,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    currency        TEXT NOT NULL DEFAULT 'RUB'
);
CREATE INDEX idx_budgets_user ON budgets(user_id);
CREATE UNIQUE INDEX idx_budgets_active_unique ON budgets(
    user_id,
    scope,
    COALESCE(category_id, ''),
    COALESCE(subcategory_id, ''),
    month,
    currency
) WHERE is_active = TRUE;

CREATE TABLE budget_periods (
    id              TEXT PRIMARY KEY,
    budget_id       TEXT NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    period_start    TEXT NOT NULL,
    planned_amount  BIGINT NOT NULL CHECK (planned_amount > 0),
    rollover_amount BIGINT NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    updated_at      TEXT NOT NULL DEFAULT (utc_now_text()),
    UNIQUE (budget_id, period_start)
);
CREATE INDEX idx_budget_periods_budget ON budget_periods(budget_id);

CREATE TABLE budget_alerts (
    budget_id           TEXT NOT NULL REFERENCES budgets(id) ON DELETE CASCADE,
    period_start        TEXT NOT NULL,
    threshold_percent   BIGINT NOT NULL,
    sent_at             TEXT NOT NULL DEFAULT (utc_now_text()),
    PRIMARY KEY (budget_id, period_start, threshold_percent)
);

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

CREATE UNIQUE INDEX idx_shops_user_name_lower ON shops (user_id, lower(name));
CREATE UNIQUE INDEX idx_shop_aliases_user_name_lower ON shop_aliases (user_id, lower(name));
CREATE UNIQUE INDEX idx_tags_user_name_lower ON tags (user_id, lower(name));
CREATE UNIQUE INDEX idx_debtors_user_name_lower ON debtors (user_id, lower(name));
