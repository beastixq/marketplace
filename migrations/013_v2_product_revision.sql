-- +goose Up
ALTER TABLE products ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0);
-- +goose StatementBegin
CREATE FUNCTION v2_bump_product_revision() RETURNS trigger AS $$
BEGIN
    NEW.revision := OLD.revision + 1;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
-- +goose StatementBegin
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
-- +goose StatementEnd
CREATE TRIGGER v2_product_revision BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION v2_bump_product_revision();
CREATE TRIGGER v2_category_revision AFTER INSERT OR UPDATE OR DELETE ON product_categories
    FOR EACH ROW EXECUTE FUNCTION v2_category_product_revision();

-- +goose Down
DROP TRIGGER v2_category_revision ON product_categories;
DROP TRIGGER v2_product_revision ON products;
DROP FUNCTION v2_category_product_revision();
DROP FUNCTION v2_bump_product_revision();
ALTER TABLE products DROP COLUMN revision;
