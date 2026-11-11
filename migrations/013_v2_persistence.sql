-- +goose Up
ALTER TABLE products ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0);
ALTER TABLE orders ALTER COLUMN total_amount TYPE numeric;
ALTER TABLE orders ADD CONSTRAINT orders_total_amount_finite_scale CHECK (
    total_amount NOT IN ('NaN'::numeric, 'Infinity'::numeric, '-Infinity'::numeric)
    AND total_amount >= 0 AND total_amount = trunc(total_amount, 2)
);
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
CREATE FUNCTION v2_bump_product_revision() RETURNS trigger AS $$
BEGIN
    NEW.revision := OLD.revision + 1;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE FUNCTION v2_category_product_revision() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.product_id <> NEW.product_id THEN
        UPDATE products SET revision = revision WHERE id IN (OLD.product_id, NEW.product_id);
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE products SET revision = revision WHERE id = OLD.product_id;
    ELSE
        UPDATE products SET revision = revision WHERE id = NEW.product_id;
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;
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
CREATE FUNCTION v2_immutable_checkout_receipt() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'immutable checkout receipt' USING ERRCODE = '23514';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER v2_product_revision BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION v2_bump_product_revision();
CREATE TRIGGER v2_category_revision AFTER INSERT OR UPDATE OR DELETE ON product_categories
    FOR EACH ROW EXECUTE FUNCTION v2_category_product_revision();
CREATE TRIGGER v2_order_snapshot BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION v2_immutable_order_snapshot();
CREATE TRIGGER v2_checkout_receipt BEFORE UPDATE ON checkout_receipts
    FOR EACH ROW EXECUTE FUNCTION v2_immutable_checkout_receipt();

-- +goose Down
DROP TRIGGER v2_checkout_receipt ON checkout_receipts;
DROP TRIGGER v2_order_snapshot ON orders;
DROP TRIGGER v2_category_revision ON product_categories;
DROP TRIGGER v2_product_revision ON products;
DROP FUNCTION v2_immutable_checkout_receipt();
DROP FUNCTION v2_immutable_order_snapshot();
DROP FUNCTION v2_category_product_revision();
DROP FUNCTION v2_bump_product_revision();
DROP TABLE checkout_receipts;
DROP INDEX ix_orders_v2_pending_expiry;
DROP INDEX ix_orders_address_id;
DROP INDEX ix_orders_seller_id;
ALTER TABLE orders DROP CONSTRAINT orders_v2_snapshot,
    DROP CONSTRAINT orders_total_amount_finite_scale,
    DROP COLUMN payment_policy, DROP COLUMN checked_out_at, DROP COLUMN payment_expires_at,
    DROP COLUMN snapshot_address_id, DROP COLUMN snapshot_city, DROP COLUMN snapshot_street,
    DROP COLUMN snapshot_house, DROP COLUMN snapshot_zip_code, DROP COLUMN snapshot_is_default;
ALTER TABLE orders ALTER COLUMN total_amount TYPE numeric(12,2);
ALTER TABLE products DROP COLUMN revision;
