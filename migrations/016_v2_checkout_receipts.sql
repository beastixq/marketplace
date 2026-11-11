-- +goose Up
CREATE TABLE checkout_receipts (
    buyer_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    idempotency_key text NOT NULL,
    payload bytea NOT NULL,
    result jsonb NOT NULL,
    completed_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (buyer_id, idempotency_key),
    CHECK (length(idempotency_key) BETWEEN 1 AND 200),
    CHECK (expires_at = completed_at + interval '24 hours')
);
CREATE INDEX ix_checkout_receipts_expires_at ON checkout_receipts(expires_at);
-- +goose StatementBegin
CREATE FUNCTION v2_immutable_checkout_receipt() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'immutable checkout receipt' USING ERRCODE = '23514';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER v2_checkout_receipt BEFORE UPDATE ON checkout_receipts
    FOR EACH ROW EXECUTE FUNCTION v2_immutable_checkout_receipt();
GRANT ALL PRIVILEGES ON checkout_receipts TO marketplace_admin;
GRANT SELECT ON checkout_receipts TO marketplace_analyst;

-- +goose Down
REVOKE ALL PRIVILEGES ON checkout_receipts FROM marketplace_admin;
REVOKE SELECT ON checkout_receipts FROM marketplace_analyst;
DROP TRIGGER v2_checkout_receipt ON checkout_receipts;
DROP FUNCTION v2_immutable_checkout_receipt();
DROP TABLE checkout_receipts;
