# 各實體的 ID 換成不同的 Go 型別

**Goal：** 把兩種實體的 ID 傳反時編譯失敗；步驟 7 的守門測試通過，例外名單每筆有理由。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md` 階段 C 的「各實體的 ID 定義成不同的 Go 型別」。決定與理由：ADR `docs/adr/2027-01-02-entity-ids-are-distinct-go-types.md`。

## 前提（2027-01-02）

- 會改到的既有部署是否在線：不在線，系統從未上線。
- 只改 Go 型別：schema、migration、SQL 語意、`api/` 與 client 都不變（已確認）。
- 泛型 `ID[T]` 在 pgx 的預設執行模式下，單值、NULL 指標、陣列、`array_agg`、`CopyFrom`、JSON（含 map key）、slog 都正確；傳反編譯失敗（已確認，本機 PostgreSQL 19 實測）。`exec` 與 `simple protocol` 模式不能編碼陣列；後端沒有使用這兩種模式（搜尋 `QueryExecMode` 無結果）。
- sqlc 1.31.1 的欄位 override 要寫三段（`*.*.buyer_id`），兩段的萬用寫法不生效；可為 NULL 的欄位要另寫一筆帶 `pointer: true`（已確認，購物車模組實測：33 處變成新型別，剩下的都是 `::uuid` 轉型的參數與 `blocker_buyer_id` 這類要自己列的欄名）。

**驗收基線：** PR #705、#706 合併後的 `dev`。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 同一筆資料的 ID 值不變 | 稽核、River job 參數與事件的 JSON、idempotency 的摘要、cursor、advisory lock 的鍵 |
| 全零的 ID 視為沒有 | `db.NullID`、`rpc.ParseID`、各表的 `_ids_present` |

## 範圍

- 做：ADR D2 範圍內的所有 ID。
- 不做：對外 ID 的格式、資料庫、client。

## 步驟

依 ID 種類切，不依模組切：一種 ID 一次換完全庫，中間不留暫時的轉換。每一步的共同驗收：本機 lint、vet（含 integration）、單元測試、mutation 清單驗證；CI 的 integration；`make sqlc` 之後 `schema.sql`、`queries/`、migration 沒有差異；對 River job 參數、事件與摘要，改前改後的 JSON 相同（步驟 1 建立比對測試）。

- [ ] **1. 型別與試做**（被擋於：PR #705、#706 合併）
  - 範圍：（新）`internal/platform/ids`：`ID[T]`、各實體名稱、`New`、`Parse`、切片互轉，與 pgx、JSON、slog 的測試；（新）既有 job 參數、事件、idempotency 摘要的 JSON 固定輸出測試；`rpc` 的解析函式；`SkuID` 全庫換完（跨 catalog、cart、ordering，量小）。
  - 停止條件：`SkuID` 換完後，仍有非例外的呼叫點需要在兩個手寫函式之間轉回 `uuid.UUID`。
- [ ] **2. `BuyerID`、`AccountID`**（被擋於：1）。最容易混淆的一對，同一步換。
- [ ] **3. `StoreID`**（被擋於：2）。數量最多，單獨一步。
- [ ] **4. `AdminID`、`AssetID`、`ProductID`、`OrderID`**（被擋於：3）
- [ ] **5. 治理類**（被擋於：4）：處分、案件、檢舉、申訴、快照、保留。
- [ ] **6. 其餘模組自己的 ID**（被擋於：5）：貼文、留言、討論串、對話、訊息、付款、退款、退貨、優惠券、採購、運送、通知等；可依模組平行派工。
- [ ] **7. 守門與收尾**（被擋於：6）：ADR D5 的 arch 測試；開發規範與 `cmd/new-module` 樣板改用新型別；獨立設計審查；上層計畫標完成；刪除本計畫。

## 決定

- **D1 換的順序**（已決 2027-01-02）：依 ID 種類。依模組切要在每個模組邊界暫時轉換，轉換處正是會傳反的地方，而且每一步都要拆掉上一步的轉換。

## 進度

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 型別與試做 | 未開始 | | | |
| 2 買家與帳號 | 未開始 | | | |
| 3 店家 | 未開始 | | | |
| 4 管理員、媒體、商品、訂單 | 未開始 | | | |
| 5 治理類 | 未開始 | | | |
| 6 其餘 | 未開始 | | | |
| 7 守門與收尾 | 未開始 | | | |
