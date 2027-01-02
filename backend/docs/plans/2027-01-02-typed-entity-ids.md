# 各實體的 ID 換成不同的 Go 型別

**Goal：** 把兩種實體的 ID 傳反時編譯失敗；步驟 8 的守門涵蓋全部種類，例外名單每筆有理由。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md` 階段 C 的「各實體的 ID 定義成不同的 Go 型別」。決定與理由：ADR `docs/adr/2027-01-02-entity-ids-are-distinct-go-types.md`。

## 前提（2027-01-02）

- 會改到的既有部署是否在線：不在線，系統從未上線。
- 只改 Go 型別（少數可為 NULL 的參數加明確轉型、LEFT JOIN 帶出的 ID 拆成第二支查詢，ADR D4）：schema、migration、查詢結果、`api/` 與 client 都不變。
- 泛型 `ID[T]` 在 pgx 的預設執行模式下，單值、NULL 指標、陣列、`array_agg`、`CopyFrom`、JSON（含 map key）、slog 都正確；傳反編譯失敗（已確認，本機 PostgreSQL 19 實測）。`exec` 與 `simple protocol` 模式不能編碼陣列；後端沒有使用這兩種模式（搜尋 `QueryExecMode` 無結果）。
- sqlc 1.31.1 的欄位 override 要寫三段（`*.*.buyer_id`），兩段的萬用寫法不生效；同一欄寫兩筆時第一筆生效，所以每欄只寫一筆，可為 NULL 的帶 `pointer: true`，陣列帶 `slice: true`（已確認，購物車模組實測：33 處變成新型別，剩下的都是 `::uuid` 轉型的參數與 `blocker_buyer_id` 這類要自己列的欄名）。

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

依 ID 種類切，不依模組切：一種 ID 一次換完全庫，中間不留暫時的轉換。每一步的共同驗收：本機 lint、vet（含 integration）、單元測試、mutation 清單驗證；CI 的 integration；`schema.sql`、migration 沒有差異；`queries/` 的差異只有 ADR D4 的明確轉型與拆查詢；生成碼的指標與切片形狀和改前相同（以腳本比對）；步驟 1 建立的固定輸出測試不變。

步驟 2–5 每步牽動 17–25 個模組，超過「一步 5 個模組」的派工上限，是刻意的例外：依模組再拆會編譯不過，或要加暫時轉換。每一步由一個實作者完成，同時只進行一步。

- [x] **1. 型別、守門與試做**（被擋於：PR #705、#706 合併）
  - 先 commit 固定輸出測試（改前的行為）：River job 參數、事件、idempotency 摘要、cursor、advisory lock 的鍵。
  - （新）`internal/platform/ids`：`ID[T]`、各實體名稱、`Parse`、從注入的產生器包成型別、切片互轉；pgx、JSON、slog 測試；「型別互轉編譯失敗」與「NULL 掃進非指標回錯誤」的測試。`internal/httpapi/rpc` 的解析函式回傳新型別。`db.NullID` 與切片、比較的 helper 改成泛型。
  - （新）ADR D5 的對照表、產生 override 的腳本（接進 `make sqlc`）、資料庫目錄測試與 arch 守門。對照表標出每種 ID 出現在幾個模組，步驟 6、7 的清單由它產生。`*.*.<欄名>` 不用：`order_id` 在 `moderation` 是主管機關命令，在 `ordering` 是訂單。
  - `SkuID` 全庫換完（catalog、cart、ordering）。
  - 停止條件：`SkuID` 需要在兩個手寫函式之間轉回 `uuid.UUID`；或 store 邊界的轉換超過 `SkuID` 使用處的四分之一。
- [x] **2. `BuyerID`**（被擋於：1）；同時處理 `retention`、`evidence`、`contentaction` 這些平台 helper 的買家參數，以及 `social` 的 go-jet 條件（ADR D3）。
- [x] **3. `AccountID`**（被擋於：2）
- [x] **4. `StoreID`**（被擋於：3）；含 `social` 的 go-jet 條件與 `cmd/new-module` 樣板的 `StatusCounts`。
- [x] **4b. 通知意圖自己記收件人**（被擋於：4；既有缺陷，步驟 3 審查發現）：收件人只能從收件匣連結反查，使用者刪掉收件匣項目後連結跟著消失，依法保留中的意圖滿 180 天仍會被清掉，違反 `backend/docs/modules/notification.md`。改成建立收件匣項目的同一個 transaction 就把收件人寫進意圖（欄位是 `recipient_account_id`、`recipient_store_id`），保全判斷只讀這兩欄，`LockExpiredIntents` 不再需要第二支查詢。一個意圖只有一位收件人，只由第一個寫下收件人的執行處理，其他執行直接結束，不再支援多收件人聯集；略過路徑只清還沒有收件人的意圖。驗收：使用者刪除收件匣項目後，保全中的意圖不被清除、解除後會被清除；刪帳的清除路徑仍會清掉收件人欄位。
- [x] **5. `AdminID`、`AssetID`、`ProductID`、`OrderID`**（被擋於：4）：四種各自一個 commit；`AssetID` 連同 `internal/arch/deptypes.go` 的 `media.Published.Repoint` 例外。
  - `moderation` 的 `match_corrections.sql` 三支查詢以 LEFT JOIN 帶出 `reactivated_by_admin_id`（`r.admin_id`），照 ADR D4 拆成第二支查詢。
- [ ] **6. 其他跨模組的 ID**（被擋於：5）：對照表中出現在兩個以上模組的，例如貼文、留言、處分；依種類逐一換，含 `social` 的 go-jet 條件。售後案件 ID 換型別時，把售後列表借用的 `ordering.OrderCursor` 拆成自己的游標（現在同一個型別有時放訂單 ID、有時放售後案件 ID）。
- [ ] **7. 只在一個模組出現的 ID**（被擋於：6）：依模組平行派工。
  - 證據快照分屬六個模組的六張表（`buyer`、`catalog`、`im`、`review`、`seller`、`social`），各模組一種型別；跨模組只用帶擁有者種類的 `EvidenceSnapshotRef`。
  - `coupon` 的 `read.Cursor` 同時放活動 ID 與優惠券 ID，換活動 ID 時拆成兩種游標。
- [ ] **8. 收尾**（被擋於：7）：已換種類的名單涵蓋全部；刪掉固定輸出測試與 `internal/platform/goldentest`（只為證明這次換型別不改輸出；上線前格式可以自由改）；開發規範與 `cmd/new-module` 樣板的 sqlc 設定改成現行寫法（`NewID func() uuid.UUID` 保留）；獨立設計審查；上層計畫標完成；刪除本計畫。

## 決定

- **D1 換的順序**（已決 2027-01-02）：依 ID 種類。依模組切要在每個模組邊界暫時轉換，轉換處正是會傳反的地方，而且每一步都要拆掉上一步的轉換。

## 進度

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 型別、守門與試做 | 完成 | lint、vet、單元測試、integration 編譯、`make sqlc` 兩次無差異、指標與切片形狀相同、守門與對照表的反例變紅；`SkuID` 的邊界轉換 13/440（3%，上限四分之一）；固定輸出一字未變；CI 含 integration 通過；`/code-review` 1 個發現（blocking 0），已修正 | 無 | PR #707 |
| 2 買家 | 完成 | lint、vet、單元測試、integration 編譯、`make sqlc` 無差異、生成碼形狀相同、golden 未變、反例變紅；轉換 189/3685（5.1%）；多型的值改由 `Buyer()` 檢查種類後轉換，守門例外由 9 筆減為 3 筆；CI 含 integration 通過；`/code-review` 無發現 | 無 | PR #708 |
| 3 帳號 | 完成 | lint、vet、單元測試、integration 編譯、`make sqlc` 兩次無差異、golden 未變、反例變紅；轉換 47/2565（1.8%）；`LockExpiredIntents` 拆成兩支查詢；CI 含 integration 與 mutation（3 個 mutant）通過；`/code-review` 4 個次要或既有的發現：修正 1、記錄 1（步驟 4b）、駁回 2 | 無 | PR #709 |
| 4 店家 | 完成 | lint、vet、單元測試、integration 編譯、`make sqlc` 兩次無差異、生成碼形狀相同、golden 未變、三組反例變紅；轉換 186/5563（3%）；買家或店家的值一律帶種類（`Store()`、im 與 crm 的 party 型別）；CI 含 integration 通過；`/code-review` 2 個次要發現：記錄 1（併入 4b）、駁回 1 | 無 | PR #710 |
| 4b 通知意圖記收件人 | 完成 | lint、vet、單元測試；CI 含 integration 與 8 個 mutant 通過；`/code-review` 兩輪 8 個發現全修正 | 無 | PR #711 |
| 5 管理員、媒體、商品、訂單 | 完成 | lint、vet、單元測試、integration 編譯、`make sqlc` 兩次無差異、生成碼形狀相同（除拆開的 `match_corrections`）、反例變紅；CI 含 integration 與 mutation 通過；`/code-review` 2 個次要發現，記錄 2（併入步驟 6） | 無 | PR #712 |
| 6 其他跨模組 | 程式完成待驗收 | lint、vet、單元測試、integration 編譯、`make sqlc` 兩次無差異、守門與種類檢查的反例變紅；生成碼形狀相同（除 `home_blocks.collection_id` 改為指標）；查詢參數的轉換：審核類 141/733（19%）、交易類 7%；審核類的 CI 含 integration 通過 | 交易類的 integration、`/code-review` | PR #713 |
| 7 單一模組 | 未開始 | | | |
| 8 收尾 | 未開始 | | | |
