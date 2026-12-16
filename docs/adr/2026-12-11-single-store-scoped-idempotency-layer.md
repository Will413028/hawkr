# 寫入的防重送是 API 層單一元件：範圍是被操作的店家＋方法＋request_id，店主與代行共用

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-11） |
| 領域 | contract |
| 日期 | 2026-12-11 |
| 影響範圍 | 新的共用冪等元件（`backend/internal/platform` 或 `httpapi` 層）、`backend/internal/httpapi/catalog`、`backend/internal/modules/catalog`（`products.request_id`、`stock_operations` 的店家鍵、`ErrCreateReplayed`、`ErrStockReplayed`）、`backend/internal/modules/delegation`（`operation_replays`、稽核列的冪等鍵）、之後併入店主 service 的 social、media |
| 相關 | 原 B4 計畫 D79–D81、D86、D101（計畫已刪除，內容併入本 ADR）；ADR `2026-12-10-delegated-access-same-resource-service.md`（D74） |

## 脈絡

D74 讓代行走店主的 `SellerCatalogAppService` 後（B4-6b2a3），同一支 RPC 疊了兩層防重送（讀程式碼得到，未實際執行）：

- catalog：範圍（店家, request_id），只有 `CreateProduct`、`AdjustStock`、`SetStock`；店主重送建立回商品目前的樣子，不是第一次的回應（`catalog/internal/product/product.go:139`），商品已刪回 not_found（`:168`）；內容不同回 `INVALID_ARGUMENT`（`httpapi/catalog/errors.go:160`）。
- delegation 稽核：範圍（session, request_id），存寫入後快照、session 結束即刪；內容不同回 `FAILED_PRECONDITION`／`IDEMPOTENCY_KEY_REUSED`（`delegation_rules.go:182`）。

結果：同一支 RPC 依呼叫者回不同錯誤碼；換 session 重送時稽核層查不到、catalog 層判重，要靠 `ErrCreateReplayed`、`ErrStockReplayed` 特判（6b2a3 的 `/code-review` 抓到的 internal 錯誤即此）；店主的 Update、SetProductStatus、Delete、BatchArchive 的 `request_id` 只驗格式。

約束：

- 稽核要求每次嘗試都記錄（external：OWASP Logging、NIST SP 800-53 AU-2）；不要求以稽核當冪等儲存。
- 系統未上線（external 事實）：錯誤碼與表可直接改，不需相容窗口。
- social、media 尚未併入店主 service：我方計畫的排程（self-imposed），不構成限制；social 的 posts 是同樣的雙層。

前提題：這兩層都沒有排定重寫，改動不會被後續步驟丟棄。草稿簡報（含業界對照）在本機 scratchpad，未進版控；經獨立審查（14 項，2 項 blocking 已補正）後交 Will。

## 選項

- **A（業界基線）：一層 API 層冪等，範圍（被操作的店家, 方法, request_id），與呼叫者無關，存第一次執行的回應並重播。** Stripe 的 Idempotency-Key 以被操作的帳號為範圍、存回應、參數不同回 400、驗證失敗不存；IETF draft-ietf-httpapi-idempotency-key-header 同 key 不同內容 422、處理中 409；AIP-155 重送回原回應。稽核與冪等分開。失敗條件：有法遵要求代行不能重播店主同 key 的結果（目前沒有）。
- **B：保留兩層，統一錯誤碼並補齊店主的去重。** 失敗條件：兩份真相仍在，跨 session 特判留著，每併入一個 service（social、media）重複一次。
- **C：維持現狀，只在規格標不一致。** 失敗條件：違反「不留技術債」，錯誤碼依呼叫者不同。

## 決策

選 A：

- 範圍（被操作的店家, Connect 方法全名, request_id），店主與代行共用；店家寫入的 App 方法一律經它，與模組寫入在同一個 transaction 提交。
- 存第一次執行後的回應（成功與業務錯誤）；請求驗證失敗、內部錯誤不存，可直接重試。同 key 的請求仍在處理中回 `ABORTED`。
- 同 key 不同內容回 `INVALID_ARGUMENT`＋reason `IDEMPOTENCY_KEY_REUSED`（代行原本的 `FAILED_PRECONDITION` 一併改）。
- 保存 24 小時，週期 job 清除。
- delegation 稽核每次嘗試記一列並關聯冪等紀錄，不再存自己的重播快照（`operation_replays` 與稽核列的冪等鍵退場）。
- 刪：`ErrCreateReplayed`、`ErrStockReplayed`、`catalog.products.request_id`／`request_hash`、`stock_operations_store_key`。留：`stock_operations` 流水帳與系統內部扣庫存的鍵（`stock_operations_global_key`）、代行 session 與授權自己的冪等鍵、social 的留言與論壇（範圍是發文者，不是店家）、不經 API 層的跨模組寫入（各自的機制，逐條列在實作步驟）。

## 理由

- 一層、一份真相：重送行為與錯誤碼不再依呼叫者分歧，特判消失；social、media 併入時直接沿用，不重複修。
- 存回應而非回目前狀態：重送拿到的就是第一次的結果，商品被刪後重送也不會變 not_found。
- 代價：要新增共用元件與表，改動跨 catalog、delegation、httpapi；稽核改為「每次嘗試」後，列數可能增加。
- 24 小時涵蓋 client 的自動重試（只在傳輸失敗、`unavailable` 時重試，API 規範 §錯誤）。

## 預期結果

- 店主與代行同 key 重送得到相同結果；不同內容一律 `INVALID_ARGUMENT`。
- catalog 不再有自己的店家範圍冪等欄位與特判錯誤。

## 後續

- 計畫 B4-6b2a3b 實作（共用元件＋catalog 改用＋delegation 稽核改造）；social 併入步驟沿用。

## 修訂（2026-12-12，Will）

D86：重播的稽核列用獨立的結果值 `REPLAYED`，不再記 `SUCCEEDED`。原因：重播沒有執行寫入，記成 `SUCCEEDED` 會讓稽核的成功列數與實際寫入數不符，也分不出哪些列是重送；重播存下的業務錯誤也記 `REPLAYED`，不是 `FAILED`（`FAILED` 只留給實際發生的拒絕與失敗）。`REPLAYED` 列照舊複製同店同 `request_id` 最早一列 `SUCCEEDED` 的資源、名稱、版本與批次品項，第一次是失敗、沒有 `SUCCEEDED` 列時不複製。不選：維持 `SUCCEEDED`（無法區分執行與重播）；重播不記列（稽核要求每次嘗試都記錄）。

## 修訂（2026-12-11 至 2026-12-15，Will）

- D80（2026-12-11）：social 代行貼文寫入也改走這個元件，同步刪除 delegation 的舊重播路徑；social 模組自己的 `request_id` 留到併入店主 service 時處理。不選：舊重播路徑留到 social 併入（新舊兩套並存）。
- D81（2026-12-11）：「同 key 仍在處理中」回 `ABORTED`，附新的 `ErrorReason` `REQUEST_IN_PROGRESS` 與 `RetryInfo`；`@hawkr/api` 的 `connect/retry` 遇到它退避後以同一個 `request_id` 重送（IETF idempotency-key 草案對處理中請求回 409 並稍後重試、Stripe 409 可重試同形）。不選：只加 reason 不重試；不帶 reason。
- D101（2026-12-15）：social 與 media 併入店主 service 後，social 寫入的 `request_id` 必填，模組層的冪等（`request_id`、`request_hash`）移除，只留這個 API 層元件；media 建立上傳 session 維持非冪等（比照 S3 CreateMultipartUpload：每次呼叫得到新的 upload），重複建立留下的未完成 session 由 reclaim job 清理。不選：social 模組層冪等留下（回到兩層，本 ADR 的原問題）。
- 原決策段保留歷史。

## 撤銷條件

- 出現代行與店主必須隔離冪等範圍的法遵或安全要求。
- 回應儲存的量或延遲量到不可接受（屆時比較只存資源快照的做法）。

## 相關

- 原 B4 計畫 D79–D81、D86、D101、B4-6b2a3b、B4-7c（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史）
- ADR：`2026-12-12-error-sentence-belongs-to-reason.md`（重播的業務錯誤依當次語系重組）、`2026-12-10-delegated-access-same-resource-service.md`、`2026-12-08-delegation-module-consolidated.md`（代行 Connect 的冪等與鎖順序段由本 ADR 取代冪等部分）
