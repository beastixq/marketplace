-- +goose Up
ALTER TABLE orders
    ADD COLUMN payment_policy text NOT NULL DEFAULT 'legacy' CHECK (payment_policy IN ('legacy', 'v2')),
    ADD COLUMN checked_out_at timestamptz,
    ADD COLUMN payment_expires_at timestamptz,
    ADD COLUMN snapshot_address_id bigint,
    ADD COLUMN snapshot_city varchar(100),
    ADD COLUMN snapshot_street varchar(255),
    ADD COLUMN snapshot_house varchar(20),
    ADD COLUMN snapshot_zip_code varchar(20),
    ADD COLUMN snapshot_is_default boolean,
    ADD CONSTRAINT orders_v2_snapshot CHECK (payment_policy <> 'v2' OR (
        status <> 'draft' AND seller_id IS NOT NULL AND address_id IS NOT NULL
        AND checked_out_at IS NOT NULL AND payment_expires_at IS NOT NULL
        AND payment_expires_at > checked_out_at
        AND snapshot_address_id IS NOT NULL AND snapshot_city IS NOT NULL
        AND snapshot_street IS NOT NULL AND snapshot_house IS NOT NULL
        AND snapshot_zip_code IS NOT NULL AND snapshot_is_default IS NOT NULL
    ));
CREATE INDEX ix_orders_v2_pending_expiry ON orders(payment_expires_at, id)
    WHERE payment_policy = 'v2' AND status = 'pending';
CREATE INDEX ix_orders_address_id ON orders(address_id);
CREATE INDEX ix_orders_seller_id ON orders(seller_id, id);
-- +goose StatementBegin
CREATE FUNCTION v2_immutable_order_snapshot() RETURNS trigger AS $$
BEGIN
    IF OLD.payment_policy = 'v2' AND (
        NEW.payment_policy IS DISTINCT FROM OLD.payment_policy OR
        ROW(NEW.checked_out_at, NEW.payment_expires_at, NEW.snapshot_address_id,
            NEW.snapshot_city, NEW.snapshot_street, NEW.snapshot_house,
            NEW.snapshot_zip_code, NEW.snapshot_is_default)
        IS DISTINCT FROM
        ROW(OLD.checked_out_at, OLD.payment_expires_at, OLD.snapshot_address_id,
            OLD.snapshot_city, OLD.snapshot_street, OLD.snapshot_house,
            OLD.snapshot_zip_code, OLD.snapshot_is_default)
    ) THEN
        RAISE EXCEPTION 'immutable checkout snapshot' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER v2_order_snapshot BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION v2_immutable_order_snapshot();

-- +goose Down
DROP TRIGGER v2_order_snapshot ON orders;
DROP FUNCTION v2_immutable_order_snapshot();
DROP INDEX ix_orders_v2_pending_expiry;
DROP INDEX ix_orders_address_id;
DROP INDEX ix_orders_seller_id;
ALTER TABLE orders DROP CONSTRAINT orders_v2_snapshot,
    DROP COLUMN payment_policy, DROP COLUMN checked_out_at, DROP COLUMN payment_expires_at,
    DROP COLUMN snapshot_address_id, DROP COLUMN snapshot_city, DROP COLUMN snapshot_street,
    DROP COLUMN snapshot_house, DROP COLUMN snapshot_zip_code, DROP COLUMN snapshot_is_default;
