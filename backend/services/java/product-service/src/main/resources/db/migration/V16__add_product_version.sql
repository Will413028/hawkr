ALTER TABLE product
    ADD COLUMN version BIGINT NOT NULL DEFAULT 0;

ALTER TABLE product
    ADD CONSTRAINT chk_product_version_nonneg CHECK (version >= 0);

COMMENT ON COLUMN product.version IS
    '樂觀鎖版本（設計書 56 §5.4）。每次成功寫入 +1；代行寫入以 expectedVersion 比對，不符即 409。';
