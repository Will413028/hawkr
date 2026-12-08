ALTER TABLE product
    ADD COLUMN IF NOT EXISTS import_job_id  BIGINT,
    ADD COLUMN IF NOT EXISTS import_item_id BIGINT;

CREATE INDEX IF NOT EXISTS idx_product_import_origin
    ON product (import_job_id, import_item_id)
    WHERE import_job_id IS NOT NULL;

COMMENT ON COLUMN product.import_job_id IS 'NULLABLE — 一般賣家上架為 NULL；經 Product Import Service 轉正才寫入（02 §9.4）';
COMMENT ON COLUMN product.import_item_id IS 'NULLABLE — 同上；用於審計「這個正式商品從哪 CSV row 來」';
