ALTER TABLE product RENAME COLUMN seller_account_id TO store_id;

ALTER INDEX idx_product_seller_account_id RENAME TO idx_product_store_id;
ALTER INDEX idx_product_status_seller_account_id RENAME TO idx_product_status_store_id;

COMMENT ON COLUMN product.store_id IS
  '商品擁有權 key（store 代理鍵，非登入 account_id）；建立當下由請求 accountId snapshot（resolver 上線後為 current surrogate），永不改寫（entity updateStrategy=NEVER）';
