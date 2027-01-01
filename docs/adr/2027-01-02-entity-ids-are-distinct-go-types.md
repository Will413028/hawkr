# 各實體的 ID 是不同的 Go 型別

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2027-01-02） |
| 領域 | architecture |
| 日期 | 2027-01-02 |
| 影響範圍 | `backend/` 全部手寫 Go 程式、sqlc 設定與 `queries/` 的參數轉型；資料庫、`api/`、各 client 不變 |
| 取代 | ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md` D4 的「不另包一層」，以及「Go 型別與 sqlc override 只要一套」這個理由；UUIDv7、標準庫 `uuid` 與應用層產生不變 |

## 背景

- 實體 ID 都是 `uuid.UUID`（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md`）。2027-01-02 的程式以文字比對統計，499 個函式同時收兩個以上的 ID，392 個是對外的，傳反時照樣編譯。
- 沒有已知的傳反事故，這個決定依暴露面做。買家端 RPC 的拒絕測試擋得住「拿別人的 ID」，背景工作與模組之間的呼叫不在內。
- 具名系統兩種做法都有：CockroachDB（`roachpb.NodeID`、`StoreID`、`RangeID`）與 Tailscale（`tailcfg.StableNodeID`）各用一種型別；Coder 直接用 `uuid.UUID`。

## 決定

- **D1 型別**：`internal/platform/ids` 定義泛型 `ID[T]`：未匯出的 `uuid.UUID` 欄位，加零長度的 `_ [0]*T`（沒有它，底層型別相同，`BuyerID(storeID)` 照樣編譯；標準庫 `atomic.Pointer` 同樣用它擋轉換）。每種實體一個名稱，例如 `type StoreID = ID[store]`。pgx、JSON、log、比較只實作一次。從 `uuid.UUID` 轉入與轉出都是明確的函式呼叫。
- **D2 範圍**：資料庫裡指向單一種實體的欄位，與收它的函式、struct、介面。不含：可能指向多種實體的欄位（檢舉對象、來源、`actor_id` 這類）、不是實體的 uuid（`claim_token`、`client_request_id`、`stream_id`）。這些維持 `uuid.UUID`，列在守門的例外名單並附理由。
- **D3 產生點**：資料庫讀出的值由 sqlc 的逐欄 override 直接給型別；外部輸入在 `internal/httpapi/rpc` 解析時給型別；字串一律用 `ids.Parse`。模組保留注入的 `NewID func() uuid.UUID`（測試要固定 ID，一個模組用它產生多種實體），在產生點包成型別。go-jet 的條件用收具名型別的小函式，因為 `jet.UUID` 收任何 `fmt.Stringer`。
- **D4 sqlc 推斷不到的地方**：參數直接和欄位比較時，拿掉多餘的 `::uuid`、`::uuid[]` 轉型，讓 sqlc 依欄位給型別；拿掉後 sqlc 分析失敗或型別推斷錯誤的查詢保留轉型。剩下的參數與運算式結果（例如 `COALESCE(…)::uuid`）在 store 邊界用具名欄位轉換，不改寫生成碼。
- **D5 對照表與守門**：一份「資料表欄位 → 實體」對照表是唯一來源，各 `sqlc.yaml` 的 override 由它產生。測試讀資料庫目錄，每個 uuid 欄位都要在表內或例外名單。`internal/arch` 擋住手寫程式新增 `uuid.UUID` 的參數、回傳值與 struct 欄位。兩者在第一步就裝，還沒換的種類列為暫時名單，每一步縮短。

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
- D4 的殘留仍可能填錯，靠具名欄位與 integration 測試。全模組試做（設計審查，近似上限）：不改查詢時 1,945 個參數欄位中 562 個、查詢結果 82 個仍是 `uuid.UUID`；拿掉能推斷的轉型後約少四成。

## 應該重新評估的條件

- sqlc 支援替轉型的參數指定 Go 型別：拿掉 D4。
