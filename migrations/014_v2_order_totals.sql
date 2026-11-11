-- +goose Up
ALTER TABLE orders ALTER COLUMN total_amount TYPE numeric;
ALTER TABLE orders ADD CONSTRAINT orders_total_amount_finite_scale CHECK (
    total_amount NOT IN ('NaN'::numeric, 'Infinity'::numeric, '-Infinity'::numeric)
    AND total_amount >= 0 AND total_amount = trunc(total_amount, 2)
);

-- +goose Down
ALTER TABLE orders DROP CONSTRAINT orders_total_amount_finite_scale;
ALTER TABLE orders ALTER COLUMN total_amount TYPE numeric(12,2);
