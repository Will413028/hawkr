# ordering 模組

## 職責

掌管結帳、訂單、訂單明細、運費快照、出貨記錄、取消、退貨、未收到回報與售後證據，以及對應的期限檢查與金流命令排程（經 River job 送往 `payment`）。行為規格的唯一來源是 `backend/docs/modules/ordering.md`。

## 擁有的資料

schema `ordering`（`db/schema.sql`）：`checkouts`、`orders`、`order_shipping_profiles`、`order_items`、`shipments`、`cancellations`、`return_requests`、`not_received_reports`、`after_sale_evidence`。讀取模型：無。

## 發布的讀取介面

無（目前跨模組唯讀查詢透過 Go 公開方法 `OwnsOrder` 提供）。

## 模組內部結構

- 根套件只保留 `Module`、`New`、`Migrations`、公開轉呼叫方法、worker 與 periodic job 註冊（`PreviewCheckout`、`ConfirmCheckout`、`OwnsOrder`、`CheckCalendarCoverage`）。
- `internal/checkout`：單店結帳預覽與送出服務（步驟 3b），經 unexported `repo` port 與 `platform/db`、`orderno` 互動。
- `internal/model`：結帳領域型別、事件（`OrderPlaced`）、狀態、來源、費率種類、取消角色與售後枚舉常數。
- `internal/orderno`：`O`＋12 碼 Crockford Base32 隨機訂單號產生器與 `db.InSavepoint` 碰撞重試 helper。
- `internal/calendar`：每日營運日曆涵蓋檢查 River periodic job（`ordering.calendar_coverage_check`）。
- `internal/read`：`OwnsOrder` 等唯讀查詢服務。
- `internal/store`：sqlc 生成之資料庫查詢套件（不得手改）。
- `internal/text`：由 `zh-TW.json`／`en.json` 生成之文案目錄（`text_gen.go`、`limits_gen.go` 不得手改）。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies["ordering"]`。

## 不變量

- 所有列主鍵為應用層產生之 UUIDv7（無資料庫 `DEFAULT`）；所有儲存代碼（`status`、`source_kind`、`rate_kind`、`role`、`reason_code`）一律採 `UPPER_SNAKE_CASE`（`TestStoredCodesInChecksAreUpperSnake`）。
- `orders.currency` 受 `orders_currency_check` 限制為平台幣別表成員（`TestCurrencyChecksListExactlyThePlatformCurrencyTable`）；`order_shipping_profiles` 透過 `order_id` 外鍵沿用所屬訂單幣別，不重複存 `currency`、不存 `zone_id`。
- `orders.receiver_name`、`orders.receiver_phone`、`orders.buyer_note` 使用 `trimtext.Check` 並登記於 `trimmedColumns`（`TestTrimmedTextChecksUseTheCanonicalPattern`）。
- `orders.source_kind`（`CATALOG`／`QUOTE`）以 `orders_source_check` 嚴格互斥：`CATALOG` 必填 `checkout_id` 與運送選項摘要、`QUOTE` 必填 `quote_acceptance_id`（`UNIQUE`）且運送選項摘要為空；`order_items.sku_name` 允許空字串（單一規格商品）、`order_items.unit` 在 `CATALOG` 為 NULL（D36），且 `order_items` 不存圖片欄位（D35，由 `httpapi/ordering` 讀 live `CoverKey`）。
- `ConfirmCheckout` 遵循全域 `lockorder`（先 `INSERT checkouts ... ON CONFLICT DO NOTHING`；確認新請求後依序 `buyer.LockActive` → `catalog.DeductStock` → tx 內 `reverifyStoreInTx`（不重檢庫存量、僅檢查上架與價格）→ `cart.RemovePurchased` → `coupon.Lock` → `db.InSavepoint` 寫 `orders`／`order_shipping_profiles`／`order_items` → 同 tx 發 `OrderPlaced`）。
- 應付 0 元訂單於結帳 tx 內直接成立為 `PAID`（寫 `paid_at` 與 `handling_due_at`，D10）。
- `order_no` 插入撞 `orders_order_no_key`（`23505`）時，必須包在 `db.InSavepoint` 內重試，不得在已中止的 outer transaction 繼續下 SQL（`TestInsertWithOrderNoRetriesCollisionInSavepoint`）。
- 同一訂單同時至多一筆未結案退貨（`return_requests_open_order` partial UNIQUE index）與至多一筆未結案未收到回報（`not_received_reports_open_order` partial UNIQUE index）；`after_sale_evidence` 透過 `after_sale_evidence_target_check` 互斥指向退貨或未收到之一；賣家取消必填原因（`cancellations_seller_reason_check`）、賣家拒絕售後必填原因。
- `ordering.calendar_coverage_check`（24 小時週期、`UniqueOpts{ByPeriod: 24 * time.Hour}`）依 `twtime.Day(Now())` 判斷：僅在每年 12 月 1 日起檢查 `bizcalendar.Calendar.Covers(year + 1)`，未涵蓋時寫入含 `ordering.calendar_next_year_missing`、`next_year` 與 `ordering_calendar_next_year_missing: 1` 的 `slog.Error`（`TestCheckCoverageAlertsFromDecemberFirstWhenNextYearMissing`、`TestRiverAcceptsInsertOpts`）。
- `OwnsOrder` 為純 `SELECT EXISTS` 查詢，不使用 `db.InReadSnapshot`，可安全融入呼叫端交易（`backend/AGENTS.md` 規則 3）。

## 不負責

- 付款、退款與撥款金流狀態與帳務事實：`payment`（ordering 不存金流副本與請求表）。
- 商品與規格主檔、庫存與累計銷量：`catalog`（含 `order_items` 顯示時讀取目前商品封面圖，D35）。
- 折價券資格與核銷：`coupon`；購物車：`cart`；運送設定檔與報價：`seller`。
- 買家與收件地址簿：`buyer`；對外 Connect 傳輸與畫面組裝：`internal/httpapi/ordering`。

## 決策紀錄

從 `order-service` 與 `aftersales-service` 沿用的每個機制、當時的決定與理由，以及差異紀錄於同目錄的 `CARRYOVER.md`。相關 ADR：`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`、`docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`、`docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`、`docs/adr/2026-12-16-international-postal-address-model.md`、`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`。
