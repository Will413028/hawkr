ALTER TABLE product
    ADD COLUMN first_published_at TIMESTAMPTZ;

UPDATE product
SET first_published_at = COALESCE(updated_at, created_at, NOW())
WHERE status = '4004';

CREATE OR REPLACE FUNCTION preserve_product_first_published_at()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.first_published_at IS NOT NULL THEN
        NEW.first_published_at = OLD.first_published_at;
    ELSIF NEW.status = '4004' THEN
        NEW.first_published_at = COALESCE(NEW.first_published_at, NOW());
    ELSE
        NEW.first_published_at = NULL;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER set_product_first_published_at
    BEFORE INSERT OR UPDATE ON product
    FOR EACH ROW
    EXECUTE FUNCTION preserve_product_first_published_at();

COMMENT ON COLUMN product.first_published_at IS
    '首次公開時間（不可變）；NULL 表示無法證明曾公開，publication state 由此欄位、status、deleted_at、seller_deleted_at 推導';
