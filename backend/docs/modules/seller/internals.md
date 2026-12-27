# seller 模組行為規格：交易與鎖順序、儲存代碼、pub_* 語意、已知限制

模組規格索引：`backend/docs/modules/seller.md`。各節沿用原 `§N` 編號。

## 18. 交易邊界與鎖順序

- 店家 stint 換新一律插入新列、不在同列重發，與買家對稱（ADR `docs/adr/2026-07-11-identity-store-stint-symmetry.md`）。
- 單一店家的業務寫入（`stint.Lock`，`LockStore`）鎖 `FOR NO KEY UPDATE`，與其他模組守門的 `FOR KEY SHARE` 不互斥；它搭配的更新不改 `stores` 的唯一鍵欄位（`store_id`、`store_code`、`account_id`、`current_closed_at`），改 `current_closed_at` 的關店與恢復營業走 `LockAccountStores`（`FOR UPDATE`），`RetireDueStores` 也是 `FOR UPDATE`（`TestOwnerGuardDoesNotBlockBusinessWritesOnTheSameStore`）。
- 其他模組的店家寫入守門 `LockNotRetired`（`LockStoreKeyShare`，`FOR KEY SHARE`）只與 `FOR UPDATE`（`RetireDueStores`、`LockAccountStores`）互斥；呼叫方先鎖買家列（`buyer.LockNotClosed`）再鎖店家列，之後才是自己模組的列。
- 鎖順序：identity 帳號列先於店家列，店家列是帳號全部的 stint（依 `store_id`，`LockAccountStores`；所有關店路徑都鎖它）。開店、`CloseCurrent` 與終止合作的關店自己先鎖帳號；`BeginDeletion`／`CloseForDeletion` 只由 `offboarding` 在已鎖住帳號列的 transaction 內呼叫，本模組不再鎖帳號。處分交易的鎖順序見 `backend/docs/modules/moderation/internals.md` §18。

- 全域鎖順序見單體規則 4 與 `platform/lockorder` 的 `Modules`（每一次鎖列都適用，不在這裡重抄）。payment 在 seller 之下：payment 的同步 transaction 先鎖帳戶列，再經 `PayoutAccountChanged` 讓 seller 鎖副本列（`payout_capabilities`）；seller 的核准與個資清理在鎖住 seller 的列之後只對 payment 做 `INSERT … ON CONFLICT DO NOTHING` 與排 job，不等 payment 的既有列。本模組在 seller 內的順序是上面的第一條（店家與 stint 列 → 通報 → 案件 → 詢問 → 措施）。seller 在 transaction 內發出的事件，其同 transaction 訂閱者（例如 social 的 `OnMeasureCreated`）在 seller 的列之後鎖自己的列，所以措施建立與撤銷總是先 seller 後 social。

- 事件與快取失效都在寫入的 transaction 內：handler 失敗或 job 排入失敗，整筆回滾。進入關閉中只在真的從 ACTIVE 轉移時發一次 `StoreClosing`（`TestDeletionParticipantIdempotency`）。

- 本模組的事件只在單體內以 `platform/events` 發布，沒有外部訊息。關店可逆，所以下游的清理只訂閱 `StoreRetired`（關店 30 天後的退場），不訂閱 `StoreClosed`；可曝光狀態不發事件，消費者直接讀 `seller.pub_exposable_stores(at)`。治理事件（`ReportReceived`、`ReportResolved`（每筆通報有了結果發一次：個別設定、案件結案帶入都算）、`MeasureCreated`、`MeasureRevised`、`MeasureEnded`、`MeasureRevoked`、`ContentReleased`、`MeasureRequestSubmitted`、`MeasureRequestDecided`、`MeasureRequestClosed`）的結果，賣家、檢舉人與 admin 都以拉取的方式看到。

- 同 transaction 發布 lifecycle、profile、治理、KYC 的事件，排入 website 的快取失效。

## 20. 儲存的代碼與 CHECK

- 儲存的代碼是 UPPER_SNAKE 加 CHECK，DB 的值集合等於 Go 的 `Values()`：`TestChecksMatchGo`；其餘 CHECK 由 `TestSchemaConstraints`、`TestMeasureSchemaConstraints`、`TestReportSchemaConstraints` 驗證。

## 21. 發布的讀取介面（pub_*）語意

- 形狀宣告在 `db/pub.sql`（依賴表允許的上層模組的 sqlc 讀它，`internal/arch` 的 `TestSQLCReadsOnlyItsOwnSchemaAndAllowedPubContracts` 擋住讀內部表），定義在 `db/objects.sql` 與手寫的 migration，`internal/app` 的 `TestPubContractsMatchMigrations` 比對兩者（欄位、型別、參數與回傳，雙向；函式的寫法由 `TestSchemaFileMatchesMigrations` 檢查）。`pub.sql` 裡宣告成表的 `pub_exposable_store` 只是函式回傳列的形狀，消費端的 query 不得直接參照它，只能呼叫函式（同一個 arch 測試；pgx 手寫的 SQL 字串不在檢查範圍，現在單體的正式程式碼裡沒有 seller 表的手寫 SQL）。改 `pub_*` 的形狀等於改契約：同一次變更內更新 `pub.sql` 與所有消費端；底層欄位改型別或刪除時在同一份 migration 內 drop 再建。

- `seller.pub_exposable_stores(at timestamptz) RETURNS SETOF seller.pub_exposable_store (store_id bigint)`：`at` 這一刻可以公開曝光的店家，曝光規則唯一的家（ADR `2026-09-24-go-modular-monolith` 文末修訂的曝光規則段）。`at` 由呼叫方以請求的 clock 傳入，不用 `now()`；函式會被內聯（沒有 Function Scan），join 時每家店對 measures 的讀取是以帳號為鍵的索引探測。上層用法：`EXISTS (SELECT 1 FROM seller.pub_exposable_stores(sqlc.arg(now)::timestamptz) e WHERE e.store_id = p.store_id)`。`store_exposures`、`StoreExposureChanged` 與 15 分鐘對帳只為行程外的 legacy 消費者保留，消費者搬進單體後刪除。

- `seller.pub_store_standings() RETURNS SETOF seller.pub_store_standing (store_id bigint, account_id bigint, store_name text, closed boolean, pii_purged_at timestamptz)`：每一家店（含已關閉）的歸屬、名稱與關閉／清除狀態，沒有時間參數。給後台待辦的各來源取店名，之後給 moderation 的清單與檢舉佇列在分頁前過濾已關閉的店。
- `seller.pub_bank_account_hits(at timestamptz) RETURNS SETOF seller.pub_bank_account_hit (source_id uuid, account_id bigint, first_hit_at timestamptz, store_id bigint, restricted boolean)`：此刻生效中限制的銀行帳號 fingerprint 命中，每個（限制來源, 命中帳號）一列：最早命中時間、命中帳號最近的店家，`restricted` 是命中帳號自己此刻有沒有生效中的限制。自己命中自己的列也在內，由讀取端排除。給銀行帳號命中的待辦（`reviewqueue` 與 `moderation` 的措施詳情）。
- `seller.pub_retired_stores() RETURNS SETOF seller.pub_retired_store (store_id bigint)`：已退場（`retired_at` 不為空：第一段清理完成、`StoreRetired` 已發）的店家，不含只是 CLOSED、還可以恢復營業的店；退場不可逆，列永久保留，沒有時間參數。給 im、crm 的讀取過濾；函式會被內聯（沒有 Function Scan）。守門：`TestRetiredStoresAndLockNotRetired`、`TestPubRetiredStoresIsInlined`。
- `LockNotRetired(ctx, storeID)` 是對應的寫入守門：在呼叫方的 transaction 內以 `FOR KEY SHARE`（`LockStoreKeyShare`）確認店家尚未退場，營運中、關閉中、已關閉都放行，已退場與不存在回 NotFound，沒有 transaction 時回錯誤。不重用 `stint.Lock`（`FOR NO KEY UPDATE`，對 CLOSED 回 NotFound，語意是「寫入需要店家營運中」）。第一段清理的 `RetireDueStores` 是 `FOR UPDATE SKIP LOCKED`，正被守門鎖住的店這一輪被跳過、下一輪再退場（`TestLockNotRetiredSkipsTheStoreInRetireBatch`）。
- `LockOpen(ctx, storeIDs)`：結帳與 procurement 接受報價的寫入守門。在呼叫方的 transaction 內依（`account_id`、`store_id`）遞增以 `FOR SHARE`（`LockStoreShared`）鎖每一列店家，順序與 `stint.LockAccounts` 一致，再以鎖住後的資料確認每一家此刻營業中（與店卡 OPEN 同一判定），否則回 FAILED_PRECONDITION；沒有 transaction 時回錯誤。用 `FOR SHARE` 是要擋住 `FOR NO KEY UPDATE` 的店家資料寫入（`LockNotRetired` 的 `FOR KEY SHARE` 擋不住）。`TestLockingStoresFollowsTheAccountLockOrder`。

- `seller.pub_review_items(at timestamptz)`：seller 的待辦只有 `KYC_APPLICATION`（`review_kyc_application(at)`）；`reviewqueue` 把它和 `moderation.pub_review_items(at)` 合併排序分頁。治理與處分的待辦見 `backend/docs/modules/moderation/internals.md` §21。

- `KYC_APPLICATION` 商家認證（送出、最近一次恢復營業、最近一次停權結束三者最晚者起 168 小時；店家不是營運中或帳號停權時暫停）：期限是日曆時間、讀取時推導不另存，規則只在 `seller.review_kyc_application(at)`。

## 23. 已知限制

每條寫現況與解除條件；搜尋沒有索引的觸發條件在 `CARRYOVER.md` 的觸發條件表。

- **數字 ID**：`store_id` 是 IDENTITY（BIGINT）。停權事件的 `suspension_id`、通報、認定、措施、限制、請求、KYC 申請與審核、稽核列的 ID 是應用層產生的 UUIDv7。

- **KYC 加密金鑰輪替沒有遷移 job**：HMAC 金鑰輪替有 `RehashKYCIdentities`（§13），加密金鑰輪替則要解密後重寫，這支 job 還沒有。解除條件：第一次輪替加密金鑰之前要先有它（沒有資料之前不做）。

- **`SubmitKYC` 的限流只在程序內**：計數在 serve 程序的記憶體內，多個 instance 各自計數。解除條件：單體跑超過一個 instance 之前，換成共用的計數（入口的 IP 限流不是它的補償）。

- **搜尋是全表掃描**：後台店家清單的店名與電話、KYC 佇列的姓名、公司名稱與統編的 ILIKE 搜尋都沒有索引，上線前的資料量不是問題；超過 1 萬列或 p95 超過 200 ms 時加 pg_trgm GIN（`CARRYOVER.md` 觸發條件表）。
