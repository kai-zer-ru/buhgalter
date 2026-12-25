-- name: EnsureNotificationSettings :exec
INSERT INTO notification_settings (user_id)
VALUES ($1)
ON CONFLICT(user_id) DO NOTHING;

-- name: GetNotificationSettings :one
SELECT
    user_id,
    telegram_enabled,
    telegram_bot_token,
    telegram_chat_id,
    max_enabled,
    max_provider,
    max_token,
    max_user_id,
    max_recipient_id,
    trigger_debt,
    trigger_credit,
    trigger_planned,
    trigger_negative_balance,
    trigger_budget,
    trigger_auto_topup_disabled,
    trigger_user_registration,
    trigger_password_reset,
    trigger_subscription,
    trigger_savings,
    savings_deadline_days_before,
    debt_days_before,
    my_debt_overdue_days_limit,
    owed_debt_overdue_start_after_days,
    owed_debt_overdue_days_limit,
    credit_days_before,
    subscription_days_before,
    notification_time_local,
    keyboard_telegram,
    keyboard_max,
    updated_at
FROM notification_settings
WHERE user_id = $1;

-- name: UpsertNotificationSettings :exec
INSERT INTO notification_settings (
    user_id,
    telegram_enabled,
    telegram_bot_token,
    telegram_chat_id,
    max_enabled,
    max_provider,
    max_token,
    max_user_id,
    max_recipient_id,
    trigger_debt,
    trigger_credit,
    trigger_planned,
    trigger_negative_balance,
    trigger_budget,
    trigger_auto_topup_disabled,
    trigger_user_registration,
    trigger_password_reset,
    trigger_subscription,
    trigger_savings,
    savings_deadline_days_before,
    debt_days_before,
    my_debt_overdue_days_limit,
    owed_debt_overdue_start_after_days,
    owed_debt_overdue_days_limit,
    credit_days_before,
    subscription_days_before,
    notification_time_local,
    keyboard_telegram,
    keyboard_max,
    updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30)
ON CONFLICT(user_id) DO UPDATE SET
    telegram_enabled = excluded.telegram_enabled,
    telegram_bot_token = excluded.telegram_bot_token,
    telegram_chat_id = excluded.telegram_chat_id,
    max_enabled = excluded.max_enabled,
    max_provider = excluded.max_provider,
    max_token = excluded.max_token,
    max_user_id = excluded.max_user_id,
    max_recipient_id = excluded.max_recipient_id,
    trigger_debt = excluded.trigger_debt,
    trigger_credit = excluded.trigger_credit,
    trigger_planned = excluded.trigger_planned,
    trigger_negative_balance = excluded.trigger_negative_balance,
    trigger_budget = excluded.trigger_budget,
    trigger_auto_topup_disabled = excluded.trigger_auto_topup_disabled,
    trigger_user_registration = excluded.trigger_user_registration,
    trigger_password_reset = excluded.trigger_password_reset,
    trigger_subscription = excluded.trigger_subscription,
    trigger_savings = excluded.trigger_savings,
    savings_deadline_days_before = excluded.savings_deadline_days_before,
    debt_days_before = excluded.debt_days_before,
    my_debt_overdue_days_limit = excluded.my_debt_overdue_days_limit,
    owed_debt_overdue_start_after_days = excluded.owed_debt_overdue_start_after_days,
    owed_debt_overdue_days_limit = excluded.owed_debt_overdue_days_limit,
    credit_days_before = excluded.credit_days_before,
    subscription_days_before = excluded.subscription_days_before,
    notification_time_local = excluded.notification_time_local,
    keyboard_telegram = excluded.keyboard_telegram,
    keyboard_max = excluded.keyboard_max,
    updated_at = excluded.updated_at;

-- name: UpsertNotificationTemplate :exec
INSERT INTO notification_templates (user_id, trigger_type, template, keyboard_telegram, keyboard_max, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT(user_id, trigger_type) DO UPDATE SET
    template = excluded.template,
    keyboard_telegram = excluded.keyboard_telegram,
    keyboard_max = excluded.keyboard_max,
    updated_at = excluded.updated_at;

-- name: ListNotificationTemplates :many
SELECT user_id, trigger_type, template, keyboard_telegram, keyboard_max, updated_at
FROM notification_templates
WHERE user_id = $1;

-- name: DeleteNotificationTemplate :execrows
DELETE FROM notification_templates
WHERE user_id = $1 AND trigger_type = $2;

-- name: DeleteNotificationTemplatesByUser :execrows
DELETE FROM notification_templates
WHERE user_id = $1;

-- name: InsertNotificationLog :exec
INSERT INTO notification_log (
    id,
    user_id,
    trigger_type,
    channel,
    entity_id,
    dedup_date,
    status,
    message,
    created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ExistsNotificationDedup :one
SELECT COUNT(*)
FROM notification_log
WHERE user_id = $1
  AND trigger_type = $2
  AND channel = $3
  AND entity_id = $4
  AND dedup_date = $5
  AND status = 'sent';
