ALTER TABLE aftersale_cases RENAME COLUMN buyer_account_id TO buyer_id;

COMMENT ON COLUMN aftersale_cases.buyer_id IS
  '售後案件買家識別（stint-scoped buyer_id，由 gateway resolver 解析 / 承接 order-service 已改名的 buyer_id）；buyer_id 8-service rekey Phase 7 更名，原 buyer_account_id';

ALTER TABLE seller_cancel_requests RENAME COLUMN buyer_account_id TO buyer_id;

COMMENT ON COLUMN seller_cancel_requests.buyer_id IS
  '取消出貨請求買家識別（stint-scoped buyer_id）；buyer_id 8-service rekey Phase 7 更名，原 buyer_account_id';

COMMENT ON COLUMN aftersale_evidence.uploaded_by IS
  '證據上傳者：evidence_type=PHOTO 時為買家 buyer_id，evidence_type=INSPECTION_PHOTO 時為未解析的賣家/admin account_id — 雙身份空間欄位，一個名字無法誠實代表兩者，是否拆欄位/改名待 Will 裁決，buyer_id 8-service rekey Phase 7 不動（分類待決）';

COMMENT ON COLUMN aftersale_appeal_events.actor_id IS
  '申訴事件操作者：actor_type=BUYER/ADMIN/SYSTEM 對應不同身份空間，SYSTEM 時為 NULL；BUYER 時可證明等於該 case 的 buyer_id 但是否視為獨立身份欄位改名待 Will 裁決，buyer_id 8-service rekey Phase 7 不動（分類待決）';

COMMENT ON COLUMN aftersale_audit_logs.actor_account_id IS
  '稽核操作者帳號：audit-trail carve-out，設計上應維持跨買家重新開業穩定不變 — 但已知有缺口尚未修復：對 actor_type=BUYER 的 row，因為 ownership 印記與 audit-trail 印記共用同一個呼叫端 accountId 參數（未分開兩條路徑），此欄位實際上已經偷偷存的是 gateway 解析過的 buyer_id 而非 raw account_id，削弱了原始「audit-trail 撐過重新開業」的假設。是否本次修復或記錄後延後，待 Will 依 Phase 0 買家分岔基準值查詢結果決定，buyer_id 8-service rekey Phase 7 不動（KEEP，但非穩定 carve-out）';
