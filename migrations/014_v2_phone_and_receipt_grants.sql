-- +goose Up
ALTER TABLE users ALTER COLUMN phone TYPE varchar(30);
GRANT ALL PRIVILEGES ON checkout_receipts TO marketplace_admin;
GRANT SELECT ON checkout_receipts TO marketplace_analyst;

-- +goose Down
REVOKE ALL PRIVILEGES ON checkout_receipts FROM marketplace_admin;
REVOKE SELECT ON checkout_receipts FROM marketplace_analyst;
ALTER TABLE users ALTER COLUMN phone TYPE varchar(20);
