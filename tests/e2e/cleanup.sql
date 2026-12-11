-- psql quotes the JSON variable as a SQL literal. No user strings are interpolated into SQL syntax.
\set QUIET on
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '15s';
CREATE TEMP TABLE run_manifest AS SELECT :'manifest'::jsonb AS value;
CREATE TEMP TABLE run_emails AS
SELECT e.key AS role, e.value AS email, (m.value->'ids'->>(e.key || '_id'))::bigint AS id
FROM run_manifest m CROSS JOIN LATERAL jsonb_each_text(m.value->'emails') e;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM run_manifest m
               WHERE m.value->>'run_id' IS NULL OR (m.value->>'run_id') !~ '^[a-z0-9][a-z0-9_-]{0,80}$'
                  OR m.value->>'marker' IS NULL)
       OR (SELECT count(*) FROM run_emails) NOT IN (1, 2)
       OR NOT EXISTS (SELECT 1 FROM run_emails WHERE role = 'buyer')
       OR EXISTS (SELECT 1 FROM run_emails e, run_manifest m
                  WHERE e.role NOT IN ('buyer', 'seller')
                     OR m.value->>'marker' !~ ('^e2e-' || (m.value->>'run_id') || '-[0-9a-f]{8}$')
                     OR e.email IS DISTINCT FROM (m.value->>'marker') || '-' || e.role || '@example.test') THEN
        RAISE EXCEPTION 'cleanup refused: invalid fixture email marker';
    END IF;
END $$;
CREATE TEMP TABLE run_users AS
SELECT u.id, e.role FROM users u JOIN run_emails e ON e.email = u.email
WHERE u.role = e.role AND u.full_name = CASE e.role WHEN 'buyer' THEN 'u1' ELSE 's1' END
AND (e.id IS NULL OR e.id = u.id);
SELECT id FROM users WHERE id IN (SELECT id FROM run_users) ORDER BY id FOR UPDATE;
CREATE TEMP TABLE run_sellers AS
SELECT s.id FROM sellers s, run_manifest m
WHERE s.user_id IN (SELECT id FROM run_users WHERE role = 'seller') AND s.company_name = 's1'
AND (m.value->'ids'->>'seller_profile_id' IS NULL OR s.id = (m.value->'ids'->>'seller_profile_id')::bigint);
SELECT id FROM sellers WHERE id IN (SELECT id FROM run_sellers) ORDER BY id FOR UPDATE;
CREATE TEMP TABLE run_products AS
SELECT p.id FROM products p, run_manifest m WHERE p.seller_id IN (SELECT id FROM run_sellers) AND p.name = 'p1'
AND (m.value->'ids'->>'product_id' IS NULL OR p.id = (m.value->'ids'->>'product_id')::bigint);
SELECT id FROM products WHERE id IN (SELECT id FROM run_products) ORDER BY id FOR UPDATE;
CREATE TEMP TABLE run_addresses AS SELECT id FROM addresses WHERE user_id IN (SELECT id FROM run_users);
SELECT id FROM addresses WHERE id IN (SELECT id FROM run_addresses) ORDER BY id FOR UPDATE;
CREATE TEMP TABLE run_orders AS SELECT id FROM orders WHERE user_id IN (SELECT id FROM run_users);
SELECT id FROM orders WHERE id IN (SELECT id FROM run_orders) ORDER BY id FOR UPDATE;
CREATE TEMP TABLE run_receipts AS
SELECT r.buyer_id, r.idempotency_key FROM checkout_receipts r, run_manifest m
WHERE r.buyer_id IN (SELECT id FROM run_users WHERE role = 'buyer')
AND r.idempotency_key = (m.value->>'checkout_key')::uuid::text;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users u JOIN run_emails e ON u.email = e.email
               WHERE u.id NOT IN (SELECT id FROM run_users)) THEN
        RAISE EXCEPTION 'cleanup refused: email exists without run ownership marker';
    END IF;
    IF EXISTS (SELECT 1 FROM sellers WHERE user_id IN (SELECT id FROM run_users) AND id NOT IN (SELECT id FROM run_sellers))
       OR EXISTS (SELECT 1 FROM products WHERE seller_id IN (SELECT id FROM run_sellers) AND id NOT IN (SELECT id FROM run_products))
       OR EXISTS (SELECT 1 FROM orders WHERE user_id NOT IN (SELECT id FROM run_users)
                  AND (seller_id IN (SELECT id FROM run_sellers) OR address_id IN (SELECT id FROM run_addresses)))
       OR EXISTS (SELECT 1 FROM order_items WHERE product_id IN (SELECT id FROM run_products) AND order_id NOT IN (SELECT id FROM run_orders))
       OR EXISTS (SELECT 1 FROM order_items WHERE order_id IN (SELECT id FROM run_orders) AND product_id NOT IN (SELECT id FROM run_products))
       OR EXISTS (SELECT 1 FROM reviews WHERE product_id IN (SELECT id FROM run_products) AND user_id NOT IN (SELECT id FROM run_users))
       OR EXISTS (SELECT 1 FROM reviews WHERE user_id IN (SELECT id FROM run_users) AND product_id NOT IN (SELECT id FROM run_products))
       OR EXISTS (SELECT 1 FROM checkout_receipts WHERE buyer_id IN (SELECT id FROM run_users)
                  AND (buyer_id, idempotency_key) NOT IN (SELECT buyer_id, idempotency_key FROM run_receipts)) THEN
        RAISE EXCEPTION 'cleanup refused: foreign references to run data';
    END IF;
END $$;
\pset format unaligned
\pset tuples_only on
SELECT 'CACHE_PRODUCT=' || id || ':' || revision FROM products WHERE id IN (SELECT id FROM run_products) ORDER BY id;
SELECT 'CACHE_RECEIPT=' || buyer_id || ':' || idempotency_key FROM run_receipts ORDER BY buyer_id, idempotency_key;
DELETE FROM checkout_receipts WHERE (buyer_id, idempotency_key) IN (SELECT buyer_id, idempotency_key FROM run_receipts);
DELETE FROM orders WHERE id IN (SELECT id FROM run_orders);
DELETE FROM reviews WHERE user_id IN (SELECT id FROM run_users);
DELETE FROM products WHERE id IN (SELECT id FROM run_products);
DELETE FROM sellers WHERE id IN (SELECT id FROM run_sellers);
DELETE FROM users WHERE id IN (SELECT id FROM run_users);
COMMIT;
