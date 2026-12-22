# ordering 模組

## 職責

掌管結帳、訂單、訂單明細、運費快照、出貨記錄、取消、退貨、未收到回報與售後證據，以及對應的期限檢查與金流命令排程（經 River job 送往 `payment`）。行為規格的唯一來源是 `backend/docs/modules/ordering.md`（索引，各節在 `backend/docs/modules/ordering/*.md`）。

## 擁有的資料

schema `ordering`（`db/schema.sql`）：`checkouts`、`orders`、`order_shipping_profiles`、`order_items`、`shipments`、`cancellations`、`return_requests`、`not_received_reports`、`after_sale_evidence`。讀取模型：無。

## 發布的讀取介面

`ordering.pub_store_customers`（crm 用）；其餘是 `*Reader` 的 Go 方法，見規格 §8.2。

## 模組內部結構

- 根套件只保留 `Module`、`New`、`Migrations`、公開轉呼叫方法、worker 與 periodic job 註冊；`NewReader` 供只讀的呼叫端使用。
- `internal/checkout`：單店結帳預覽與送出服務（步驟 3b），經 unexported `repo` port 與 `platform/db`、`orderno` 互動。
- `internal/model`：結帳領域型別、事件（`OrderPlaced`）、狀態、來源、費率種類、取消角色與售後枚舉常數。
- `internal/orderno`：`O`＋12 碼 Crockford Base32 隨機訂單號產生器與 `db.InSavepoint` 碰撞重試 helper。
- `internal/calendar`：每日營運日曆涵蓋檢查 River periodic job（`ordering.calendar_coverage_check`）。
- `internal/fulfillment`：出貨（`ShipOrder`）、確認收貨（`ConfirmReceipt`）、逾期未出貨取消（`ordering.cancel_overdue_shipments`）、完成期限屆滿自動完成（`ordering.complete_due_orders`）與轉帳送出（`ordering.submit_transfer`，步驟 5a）；退款 job 的 args 沿用 `internal/lifecycle`。
- `internal/read`：`Reader` 的唯讀查詢（跨模組讀取與買家、賣家、後台畫面的列表與詳情；keyset 分頁）。
- `internal/store`：sqlc 生成之資料庫查詢套件（不得手改）。
- `internal/text`：由 `zh-TW.json`／`en.json` 生成之文案目錄（`text_gen.go`、`limits_gen.go` 不得手改）。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies["ordering"]`。

## 不變量

- 所有列主鍵為應用層產生之 UUIDv7（無資料庫 `DEFAULT`）；所有儲存代碼（`status`、`source_kind`、`rate_kind`、`role`、`reason_code`）一律採 `UPPER_SNAKE_CASE`（`TestStoredCodesInChecksAreUpperSnake`）。
- `orders.currency` 受 `orders_currency_check` 限制為平台幣別表成員（`TestCurrencyChecksListExactlyThePlatformCurrencyTable`）；`order_shipping_profiles` 透過 `order_id` 外鍵沿用所屬訂單幣別，不重複存 `currency`、不存 `zone_id`。
- `orders.receiver_name`、`orders.receiver_phone`、`orders.buyer_note` 使用 `trimtext.Check` 並登記於 `trimmedColumns`（`TestTrimmedTextChecksUseTheCanonicalPattern`）。
- `orders.source_kind`（`CATALOG`／`QUOTE`）以 `orders_source_check` 嚴格互斥：`CATALOG` 必填 `checkout_id` 與運送選項摘要、`QUOTE` 必填 `quote_acceptance_id`（`UNIQUE`）且運送選項摘要為空；`order_items.sku_name` 允許空字串（單一規格商品）、`order_items.unit` 在 `CATALOG` 為 NULL（D36），且 `order_items` 不存圖片欄位（D35，由 `httpapi/ordering` 讀 live `CoverKey`）。
- `ConfirmCheckout` 遵循全域 `lockorder`，順序與 `OrderPlaced` 的發布時機見規格 §13。
- 應付 0 元訂單於結帳 tx 內直接成立為 `PAID`（寫 `paid_at` 與 `handling_due_at`，D10）。
- `order_no` 插入撞 `orders_order_no_key`（`23505`）時，必須包在 `db.InSavepoint` 內重試，不得在已中止的 outer transaction 繼續下 SQL（`TestInsertWithOrderNoRetriesCollisionInSavepoint`）。
- 同一訂單至多一筆未結案退貨與一筆未結案未收到回報（partial UNIQUE index），證據互斥指向其一；細節見規格 §13。
- `ordering.calendar_coverage_check`：每年 12 月 1 日起檢查次年日曆涵蓋，未涵蓋寫 `slog.Error`；細節見規格 §13。
- 出貨與完成的 tx 內順序遵循 `lockorder`（先 catalog、coupon，再鎖訂單列重驗，不符回滾）；細節見規格 §13。
- 完成期限用工作日算運送天數再加 7 日曆天，下限出貨加 14 天（`model.CompletionDueAfterShipment`）；細節見規格 §13。
- `handling_due_at` 與運送期限是「第 N 個工作日結束」＝隔天台北 00:00（`model.BusinessDayEnd`）；細節見規格 §13。
- `submit_transfer` 被丟棄後由 `ordering.resubmit_transfers` 補送；細節見規格 §13。
- 全額退款、有實際消費與淨額只定義在 view `ordering.order_refunds`，query 不另寫（`TestStoreSpendingExcludesFullyRefundedAndNotReceivedOrders`）。
- `OwnsOrder` 為純 `SELECT EXISTS` 查詢，不使用 `db.InReadSnapshot`，可安全融入呼叫端交易（`backend/AGENTS.md` 規則 3）。

## 不負責

- 付款、退款與撥款金流狀態與帳務事實：`payment`（ordering 不存金流副本與請求表）。
- 商品與規格主檔、庫存與累計銷量：`catalog`（含 `order_items` 顯示時讀取目前商品封面圖，D35）。
- 折價券資格與核銷：`coupon`；購物車：`cart`；運送設定檔與報價：`seller`。
- 買家與收件地址簿：`buyer`；對外 Connect 傳輸與畫面組裝：`internal/httpapi/ordering`。

## 決策紀錄

從 `order-service` 與 `aftersales-service` 沿用的每個機制、當時的決定與理由，以及差異紀錄於同目錄的 `CARRYOVER.md`。相關 ADR：`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`、`docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`、`docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`、`docs/adr/2026-12-16-international-postal-address-model.md`、`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`。
