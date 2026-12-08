ALTER TABLE idempotency_request
  ADD CONSTRAINT uq_idempotency_key_store UNIQUE (key, store_id);

COMMENT ON CONSTRAINT uq_idempotency_key_store ON idempotency_request IS
  '冪等鍵的真正唯一性維度（#2306）：同一把 key 在不同賣家之間必須互不干擾。'
  '單欄 key 主鍵將於 V14 移除，屆時本約束成為唯一的衝突判定依據。';
