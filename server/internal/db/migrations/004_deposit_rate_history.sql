-- +goose Up
-- +goose StatementBegin
DELETE FROM deposit_rate_history AS later
USING deposit_rate_history AS earlier
WHERE later.wallet_id = earlier.wallet_id
  AND later.interest_rate = earlier.interest_rate
  AND later.interest_period = earlier.interest_period
  AND later.effective_from = earlier.effective_from
  AND COALESCE(NULLIF(later.interest_anchor, ''), 'opened_on')
    = COALESCE(NULLIF(earlier.interest_anchor, ''), 'opened_on')
  AND (
    later.created_at > earlier.created_at
    OR (later.created_at = earlier.created_at AND later.id > earlier.id)
  );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
