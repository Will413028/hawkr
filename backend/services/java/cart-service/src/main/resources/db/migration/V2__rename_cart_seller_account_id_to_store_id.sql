ALTER TABLE cart_items RENAME COLUMN seller_account_id TO store_id;

ALTER INDEX idx_cart_account_seller RENAME TO idx_cart_account_store;

COMMENT ON COLUMN cart_items.store_id IS
  '賣家分組 key（store 代理鍵，非登入 account_id）；由 Product Service 回傳的 store_id 賦值（CartService.addItem），純 rename 非新語意';
