# 賣家庫存頁只做查看與調整，庫存比對失敗回 VERSION_CONFLICT 並附目前數量

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-13） |
| 領域 | frontend |
| 日期 | 2026-12-13 |
| 影響範圍 | `website/features/seller-center/inventory/`、`backend/internal/httpapi/catalog/errors.go`、`backend/internal/modules/catalog`（`SuggestedSafetyStock`、`internal/text`）、`backend/docs/modules/catalog.md` |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D96、B4-6b3；ADR `2026-09-25-optimistic-concurrency-etag.md`、`2026-12-06-multi-locale-architecture-consolidated.md` |

## 脈絡

B4-6b3 把庫存頁改走 catalog 契約。舊頁有銷量走勢、預估售完日、前端算的建議安全庫存、庫存總值與「正常」篩選，資料來自舊訂單、以數字商品 ID 對應，對不上 catalog 的 UUID。單體目前沒有 orders 模組，沒有逐 SKU 的週銷量；catalog 只有累計銷量（`RecordSales`）。`catalog.SuggestedSafetyStock(weeklySales)` 是 B4-3a 寫好的純規則，沒有任何呼叫端。

`SetStock` 比對預期值失敗時，httpapi 回 `failed_precondition` 加一句寫死的中文（含目前數量），沒有 `ErrorReason`、沒有結構化欄位，client 只能重讀商品；同檔另有 3 句寫死的庫存與主圖錯誤句。

約束帳：
- external：無（未上線）。
- REAL（模組邊界）：週銷量屬於訂單資料，orders 尚未搬進單體。
- inherited：舊頁有這些分析——與舊程式一致，不成立。
- inherited：寫死中文句由句子 ratchet 列為既有債，不是約束。

## 選項

1. **業界基準**：庫存頁只做操作（逐規格的可用量、設定與增減、依門檻的低庫存），售罄天數、庫存價值等分析放在由訂單資料支撐的報表（Shopify Inventory 與 Analytics 的庫存報表分開：help.shopify.com/en/manual/reports-and-analytics/shopify-reports/report-types/default-reports/inventory-reports；Amazon 的 Manage Inventory 與 Restock Inventory 分開）。錯誤以機器可讀的原因與欄位表達，client 不解析訊息（Google AIP-193）。
2. **現在補齊分析**：新增 orders 週銷量 RPC、公開安全庫存與庫存總值；orders 不在單體，要跨模組先搬遷。
3. **錯誤維持現狀**：client 重讀商品取得現值；多一次往返，值可能又變，寫死中文留在多語系 API。
4. **錯誤另立 `STOCK_MISMATCH`**：`VERSION_CONFLICT` 已定義為樂觀並行的值過時並以 `conflictTarget` 區分對象，`SetStock` 的預期值比對正是這個語意，新 enum 是重複。

## 決定

- 庫存頁只做查看與調整（D95 的就地 `SetStock`／`AdjustStock`）；分析延後，觸發條件：orders 搬進單體並提供逐 SKU 週銷量。`SuggestedSafetyStock` 從 catalog 刪除，規則隨延後項移到擁有銷量的地方。
- `SetStock` 預期值不符回 `aborted`＋`VERSION_CONFLICT`，`ErrorInfo.metadata` 帶 `conflictTarget=stock` 與 `currentQuantity`；比對失敗的訊息是英文開發者訊息（帶 reason 的錯誤，使用者句子屬於 client，`apperr` 守門），client 以 `currentQuantity` 組句、不重讀；其餘 3 句寫死句（主圖必填、庫存低於 0、庫存數量不合法）改到模組 `internal/text`（zh-TW、en）。

## 理由

選 1：庫存頁的資料全部來自 catalog 契約，不依賴還沒搬遷的模組；錯誤沿用既有的版本衝突語意與 client 處理。代價：賣家在 orders 搬遷前看不到售罄預估與安全庫存建議；`SuggestedSafetyStock` 的測試與 B4-3a 的一項驗收隨之刪除。選 2 被 orders 未搬遷擋住；選 3 留下往返與語系債；選 4 重複既有語意。

## 撤銷條件

- orders 搬進單體並提供逐 SKU 週銷量：另立庫存分析步驟（報表或庫存頁的唯讀欄）。
- 有需求來源要求上線前就有售罄預估。

## 追蹤

- 計畫 B4-6b3 與 B4-3a 的對應驗收已依本決定加註。
