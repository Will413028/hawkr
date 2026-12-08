ALTER TABLE aftersale_cases RENAME COLUMN seller_account_id TO store_id;
ALTER INDEX idx_aftersale_cases_seller RENAME TO idx_aftersale_cases_store;

COMMENT ON COLUMN aftersale_cases.store_id IS
  '售後案件所屬賣家的 store 代理鍵（store-stint surrogate，由 gateway resolver 注入）；Plan C Phase 3 更名，原 seller_account_id';

ALTER TABLE seller_cancel_requests RENAME COLUMN seller_account_id TO store_id;
ALTER INDEX idx_seller_cancel_seller RENAME TO idx_seller_cancel_store;

COMMENT ON COLUMN seller_cancel_requests.store_id IS
  '取消出貨請求所屬賣家的 store 代理鍵（store-stint surrogate，由 gateway resolver 注入）；Plan C Phase 3 更名，原 seller_account_id';
