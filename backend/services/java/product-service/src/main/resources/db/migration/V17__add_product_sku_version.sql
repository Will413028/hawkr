ALTER TABLE product_sku
    ADD COLUMN version BIGINT NOT NULL DEFAULT 0;

ALTER TABLE product_sku
    ADD CONSTRAINT chk_product_sku_version_nonneg CHECK (version >= 0);

COMMENT ON COLUMN product_sku.version IS
    'SKU 樂觀鎖版本（設計書 56 §5.4 / #2545）。每次成功寫入 +1（含扣庫存／歸還庫存）；'
    '賣家與代行寫回 SKU 時以每筆 SKU 的 expectedVersion 比對，不符即 409。';
