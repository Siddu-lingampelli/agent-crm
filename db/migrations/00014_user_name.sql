-- goose dialect: sqlite3
-- +goose Up

ALTER TABLE users ADD COLUMN display_name TEXT DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN display_name;