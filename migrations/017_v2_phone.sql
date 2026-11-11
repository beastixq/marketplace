-- +goose Up
ALTER TABLE users ALTER COLUMN phone TYPE varchar(30);

-- +goose Down
ALTER TABLE users ALTER COLUMN phone TYPE varchar(20);
