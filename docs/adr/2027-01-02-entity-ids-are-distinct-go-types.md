# 各實體的 ID 是不同的 Go 型別

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2027-01-02） |
| 領域 | architecture |
| 日期 | 2027-01-02 |
| 影響範圍 | `backend/` 全部手寫 Go 程式與 sqlc 設定；資料庫、`api/`、各 client 不變 |

## 背景

- 實體 ID 都是 `uuid.UUID`（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md`）。2027-01-02 的程式以文字比對統計，499 個函式同時收兩個以上的 ID，392 個是對外的，傳反時照樣編譯。
- 買家端 RPC 的拒絕測試擋得住「拿別人的 ID」，背景工作與模組之間的呼叫不在內。
- 具名系統兩種做法都有：CockroachDB（`roachpb.NodeID`、`StoreID`、`RangeID`）與 Tailscale（`tailcfg.StableNodeID`）各用一種型別；Coder 直接用 `uuid.UUID`。

## 決定

- **D1 型別**：`internal/platform/ids` 定義泛型 `ID[T]`（未匯出的 `uuid.UUID` 欄位），每種實體一個名稱，例如 `type StoreID = ID[store]`。pgx、JSON、log、比較只實作一次。從 `uuid.UUID` 轉入與轉出都是明確的函式呼叫。
- **D2 範圍**：資料庫裡指向單一種實體的欄位，與收它的函式、struct、介面。不含：可能指向多種實體的欄位（檢舉對象、來源、`actor_id` 這類）、不是實體的 uuid（`claim_token`、`client_request_id`、`stream_id`）。這些維持 `uuid.UUID`，列在守門的例外名單並附理由。
- **D3 產生點**：資料庫讀出的值由 sqlc 的逐欄 override 直接給型別；外部輸入在 `internal/httpapi/rpc` 解析時給型別；新 ID 由 `ids.New` 產生。
- **D4 查詢參數的 `::uuid`、`::uuid[]` 轉型**：sqlc 對轉型的參數不套用逐欄設定，生成碼仍是 `uuid.UUID`。呼叫端在填具名欄位時轉換，不改寫生成碼。
- **D5 守門**：`internal/arch` 擋住手寫程式新增 `uuid.UUID` 的參數、回傳值與 struct 欄位，例外逐筆列出。

## 沒有採用

| 選項 | 為什麼 |
|---|---|
| `type StoreID uuid.UUID` | 失去方法：JSON 與 log 變成一串數字（2027-01-02 實測），每種型別都要重寫方法；而且 `StoreID(buyerID)` 這種轉換照樣編譯 |
| 只分跨模組的幾種 | 模組內的處分、案件、申訴 ID 同樣成對傳遞，留下兩套規則 |
| 維持 `uuid.UUID` 加測試 | 測試要逐個呼叫點寫；編譯器一次擋住全部 |
| 後處理 sqlc 的生成碼，依參數名稱改型別 | 名稱推斷會猜錯（`after_id`、`ids` 沒有實體名），並多一個要維護的生成步驟 |
| 帶前綴的對外 ID（例如 Stripe 的 `cus_…`） | 解決的是人眼辨認與貼錯，會改 API 契約；和這個決定互相獨立 |

## 代價

- 手寫程式約 7,600 處、測試約 6,000 處 `uuid.UUID` 要改。
- D4 的參數在模組內部仍可能填錯，靠具名欄位與 integration 測試。

## 應該重新評估的條件

- sqlc 支援替轉型的參數指定 Go 型別：拿掉 D4。
