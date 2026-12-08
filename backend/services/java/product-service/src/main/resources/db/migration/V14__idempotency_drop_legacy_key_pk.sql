ALTER TABLE idempotency_request DROP CONSTRAINT idempotency_request_pkey;

ALTER TABLE idempotency_request DROP CONSTRAINT uq_idempotency_key_store;

ALTER TABLE idempotency_request ADD PRIMARY KEY (key, store_id);

COMMENT ON TABLE idempotency_request IS
  '商品寫入的冪等記錄。主鍵 (key, store_id)：key 由前端提供、不保證跨賣家唯一，'
  '因此唯一性必須帶上賣家維度（#2306）。記錄壽命上限 24-48 小時，由 '
  'IdempotencyCleanupJob 每日 02:00 清理。';
