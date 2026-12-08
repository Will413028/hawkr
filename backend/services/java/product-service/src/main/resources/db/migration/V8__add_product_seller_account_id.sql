ALTER TABLE product ADD COLUMN IF NOT EXISTS seller_account_id BIGINT;

UPDATE product SET seller_account_id = created_by WHERE seller_account_id IS NULL;

ALTER TABLE product ALTER COLUMN seller_account_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_product_seller_account_id ON product(seller_account_id);
CREATE INDEX IF NOT EXISTS idx_product_status_seller_account_id ON product(status, seller_account_id);

COMMENT ON COLUMN product.seller_account_id IS
  '商品擁有權 key（store 代理鍵，非登入 account_id）；建立當下由請求 accountId snapshot（resolver 上線後為 current surrogate），永不改寫（entity updateStrategy=NEVER）';
