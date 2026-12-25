-- +goose Up
-- +goose StatementBegin
UPDATE features SET key = 'shops_tags' WHERE key = 'merchants_tags';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE features SET key = 'merchants_tags' WHERE key = 'shops_tags';
-- +goose StatementEnd
