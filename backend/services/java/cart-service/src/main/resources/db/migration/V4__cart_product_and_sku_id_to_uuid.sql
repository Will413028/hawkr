DELETE FROM cart_items;

ALTER TABLE cart_items DROP COLUMN sku_id;
ALTER TABLE cart_items DROP COLUMN product_id;
ALTER TABLE cart_items ADD COLUMN sku_id UUID NOT NULL;
ALTER TABLE cart_items ADD COLUMN product_id UUID NOT NULL;

COMMENT ON COLUMN cart_items.sku_id IS '商品 SKU ID（catalog 的 UUID）';
COMMENT ON COLUMN cart_items.product_id IS '商品 ID（catalog 的 UUID；AddItem 時從 ProductSimpleInfo 取得）';

CREATE UNIQUE INDEX uk_cart_buyer_sku ON cart_items (buyer_id, sku_id) WHERE buyer_id IS NOT NULL;
CREATE UNIQUE INDEX uk_cart_guest_sku ON cart_items (guest_id, sku_id) WHERE guest_id IS NOT NULL;
