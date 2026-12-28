# reviewqueue 模組行為規格

本文是單體 `reviewqueue` 模組行為的唯一來源。後台待辦：所有模組中等待營運處理的事項，依期限由急到緩，keyset 分頁。

## 1. 範圍與公開介面

- 公開介面是 `Module.List(ctx, now, kinds, after, limit)`，與對外型別別名 `Kind`、`Item`、`Cursor`。
- 模組讀各來源發布的 `pub_review_items(at)`：`seller`、`payment`（收款開通 ADR D28）與 `moderation`（進行中的檢舉案件），一支查詢 `UNION ALL`。待辦的成員、開始與期限的規則在擁有者 SQL；這個模組只排序與分頁。唯一例外是 `SHARED_BANK_ACCOUNT`：它要 seller 的命中與 moderation 的措施兩邊的資料，函式不得讀別的模組，所以組合寫在本模組的 `items.sql`，168 小時期限與成員條件寫在 moderation：讀 `seller.pub_bank_account_hits`，每一筆命中交給 `moderation.pub_pending_linked_accounts` 判斷。成員條件只寫在這個函式，`moderation` 的措施詳情（`linked_reviews.sql`）用同一個。payment 的列只有店家 ID（退款與爭議各兩種另帶訂單號 `order_no`，取自訂單應收列；多店付款的爭議沒有單一店家，店家 ID 是空值，`order_no` 取其中最小的一個）：店名由 `internal/httpapi/reviewqueue` 一頁一次經 seller 的店家卡片補上（店名已清理或店家不存在時是空字串）。
- 待辦是各模組的領域狀態推導出來的，不另存：模組沒有 schema、`db/schema.sql` 與 migration，登記在 `internal/app/modules.go` 的 `withoutData`，不在 `modules()`。`db/sqlc.yaml` 只讀 seller、payment 與 moderation 的 `pub.sql`。
- 依賴圖的唯一來源是 `internal/arch/modules.go`：模組依賴 `seller`、`payment` 與 `moderation`（讀它們的 `pub.sql`），不 import 它們的 Go 套件。contentmatch 的待審列由 moderation 發布。
- 加來源的做法：模組來源依賴表加一行、`sqlc.yaml` 加來源 `pub.sql`、`ListItems` 的 `FROM` 加一支 `UNION ALL`、`model.Kinds` 加種類。

## 2. 種類

- `Kind` 是 UPPER_SNAKE，與來源 `kind` 欄、契約的 `ReviewQueueItemKind` 一一對應。本模組組合 1 種（`SHARED_BANK_ACCOUNT`），其餘由來源模組發布。
- seller 發布 1 種：`KYC_APPLICATION`。
- moderation 發布 9 種：`CASE_INQUIRY_OVERDUE`、`AUTHORITY_ORDER`、`AUTHORITY_TARGET_NOTICE`、`MEASURE_APPEAL`、`MEASURE_LIFT_REQUEST`、`MEASURE_REVIEW`，以及：
  - `HIDE_APPEAL`：隱藏內容的申覆，沒有措施；subject 是 `hide_appeal`（`case_id`、`request_id`），讀取權 `moderation.cases.list`。
  - `CONTENT_MATCH`：subject 是 `match_review_id`，讀取與判定權限是 `moderation.match_reviews.get`、`moderation.match_reviews.resolve`。
  - `MODERATION_CASE`：等待決定的檢舉案件，subject 是 `moderation_case_id`，讀取權 `moderation.cases.list`，期限規則見 `moderation.md` §7。
- payment 發布 7 種，期限除另註明都是開始起 24 小時：
  - `PAYMENT_EARNINGS_MISMATCH`：見下一條。
  - `PAYMENT_DISPUTE_NEEDS_ASSIGNMENT`（待指定訂單的銀行爭議）、`PAYMENT_DISPUTE_DEBIT_UNREADABLE`（扣款讀不出來而停住付款的爭議）：開始是爭議開立時間，subject 是 `payment_dispute`（`dispute_id`、`order_no`），讀取權 `payment.disputes.list`。
  - `PAYMENT_REFUND_NEEDS_ACTION`（`NEEDS_ACTION` 的退款）：開始是進入該狀態的時間，subject 是 `payment_refund`（`refund_id`、`order_no`），讀取權 `payment.refunds.list`。
  - `PAYMENT_REFUND_DUPLICATE`（未處理的重複退款）：開始是發現時間，subject 是 `payment_refund_duplicate`（`duplicate_id`、`order_no`），讀取權 `payment.refund_duplicates.list`。兩種退款的後台連結都到異常頁以訂單號篩選的清單。
  - `PAYMENT_ACCOUNT_CREATE_FAILED`、`PAYMENT_ACCOUNT_PURGE_STUCK`：收款帳戶的清理進了終局、無法自動關閉（收款開通 ADR D59、D60）；subject 是 `payment_account`，連到商家詳情的收款帳戶卡，讀取權 `payment.accounts.get`，動作是 `payment.accounts.retry_purge` 與 `payment.accounts.delete_mapping`。
- `PAYMENT_EARNINGS_MISMATCH`：每日核對發現賣家收入明細合計與應得不一致的訂單，開始是發現時間、期限 24 小時，subject 是 `payment_earnings_mismatch`（`order_no`、`recorded_amount`、`expected_amount`），讀取權 `payment.settlements.list`，後台連到訂單詳情；金額由 `internal/httpapi/reviewqueue` 向 payment 讀，列出與讀金額之間已結案的項目不帶金額。
- 查詢以模組認得的 `Kinds` 篩選：來源多出的種類不會出現在結果裡，執行期不報錯。seller、payment 與 moderation 函式發布的 kind 字面值加上 `items.sql` 組合的字面值，集合等於 `Kinds`，由 `TestKindsMatchTheSource` 鎖住。
- 空字串與不在 `Kinds` 裡的值都不是有效的種類。

## 3. 排序與游標

- 全序是 `due_at, start_at, kind COLLATE "C", item_id COLLATE "C"`；`ORDER BY` 與 keyset 的 row-value 比較寫同一組，所以翻頁不漏不重，與資料庫的預設 collation 無關。
- 第一頁沒有游標：四個 `after_*` 都是 NULL，查詢以 `sqlc.narg` 加 `IS NULL OR` 處理。
- 游標是上一頁最後一列的 `(Due, Start, Kind, ID)`。兩個時間有值且精確到 µs、種類有效、ID 非空，才是有效的游標（`Cursor.Valid`）。
- `kind` 的 `COLLATE "C"` 現在沒有測試能抓到拿掉它（現有種類值在預設與 C collation 下順序相同），保留是為了與 `item_id` 一致；新增的 kind 值若與既有值在 collation 下順序不同，ICU 測試要加入跨種類的列。

## 4. 讀取的快照與時間

- `List` 跑在 `db.Conn(ctx)` 上，一個 SQL 語句就是一個快照（READ COMMITTED 下每個語句一個快照），不開 transaction、不用唯讀快照。
- 整個請求一個 `now`，由呼叫端傳入，模組不讀時鐘。

## 5. 權限與輸入

- 模組不知道呼叫者。`internal/httpapi/reviewqueue` 把請求的種類與呼叫者對各來源的讀取權限取交集（種類到權限的表在 handler）；沒有任何種類的讀取權時回空清單。
- page_size 負數、token 與 kinds 不符、kinds 含 UNSPECIFIED 或未知值，是 INVALID_ARGUMENT。token 是 `rpc.TokenFor` 的 keyset，綁請求的 kinds。

## 6. 已知限制

- 翻頁途中被營運自己改過排序鍵的項目（改案件嚴重度、延後複審、暫不告知換成仍已到期的確認日期），可能在後面的頁重複或不出現，重新整理就正確。
- 每次請求都算出全部開著的待辦再排序，沒有索引能幫排序。
