ALTER TABLE idempotency_request RENAME COLUMN account_id TO store_id;

ALTER INDEX idx_idempotency_account_id RENAME TO idx_idempotency_store_id;

COMMENT ON COLUMN idempotency_request.store_id IS
  '賣家 store 代理鍵（account_id 命名債正名，Phase 2 Task 16；值語意本來就是 CreateProduct/UpdateProduct 呼叫端的 store_id，唯一兩個寫入路徑皆為賣家操作)';
