# B8 步驟 3（3a／3b／3c）開工前業界對照與設計審查

日期：2026-12-21  
範圍：`backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 3a、3b、3c 與 `backend/docs/modules/ordering.md` 草稿

---

## 一、派工前業界對照（3a／3b 核心機制）

### 1. 訂單號格式（`order_no`）

| 系統 | 做法與格式 | 來源 |
|---|---|---|
| **Amazon** | 固定 17 碼 `XXX-YYYYYYY-YYYYYYY`（3 碼區域／批號＋7 碼路由／帳號＋7 碼流水序號） | [Amazon Seller Central / SellerSnap](https://sellersnap.io/amazon-order-id/) |
| **Shopify** | 面向買賣家的 `order.name` 採每店獨立遞增序號 `#1001`（可加前綴／後綴），底層 API 另有全域唯一整數 `id` | [Shopify Help Center](https://help.shopify.com/en/manual/orders/manage-orders) / [Shopify Admin GraphQL Order](https://shopify.dev/docs/api/admin-graphql/latest/objects/Order) |
| **hawkr 現行設計（D2）** | 主鍵為 `UUIDv7`，面向使用者與跨模組（payment／review）另設 `order_no`：獨立 `UNIQUE` 隨機碼、碰撞重試 | `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D2、`backend/docs/modules/ordering.md` §2 |

**與現行設計的差異：**
- 與 Shopify 每店遞增序號不同：hawkr 採平台級單一隨機碼（避免暴露平台訂單總量、也不受每店序號鎖競爭）。此差異已由 D2 拍板，但 `ordering.md` §2 與步驟 3a 尚未定出隨機碼長度／字元集（須 `<= 64` 以符合 `review.reviews.order_no` 約束）及「在單一 transaction 內使用 `db.InSavepoint` 碰撞重試」的機制（否則違反 `backend/AGENTS.md` 規則 3）。

### 2. 訂單、明細與運費快照的資料模型

| 系統 | 做法與結構 | 來源 |
|---|---|---|
| **Shopify Admin GraphQL (`Order` / `OrderInput`)** | `Order` 下掛一對多 `lineItems`（品名、數量、variant ID、單價與幣別 `MoneyBag`）與 `shippingLines`（獨立子集合，每筆含標題、金額與幣別）；訂單成立時寫入不可變快照 | [Shopify Admin GraphQL `orderCreate`](https://shopify.dev/docs/api/admin-graphql/latest/mutations/orderCreate) |
| **Medusa v2** | `Order` 擁有 `items`（`OrderLineItem`）與一對多 `shipping_methods`（`OrderShippingMethod` 子表，保存所選選項名稱、金額、計算資料與快照），不直接依賴設定檔現值 | [Medusa Order Module](https://docs.medusajs.com/resources/commerce-modules/order) |
| **hawkr 現行設計** | `orders`＋`order_items`＋`shipments`，但 `ordering.md` §2 的 `orders` 仍寫標量「運費規則快照（版本與免運門檻）、`handling_days` 快照」，尚未反映 D34（`OptionQuote.Profiles` 為 1..N 個設定檔），且未列 `currency` 欄；`order_items` 圖片快照同時寫著 `media asset id` 與步驟 3b「登記媒體引用」 | `backend/docs/modules/ordering.md` §2、`backend/internal/modules/seller/internal/model/shipping_profile.go:83-112` |

**與現行設計的差異（需拍板／修正）：**
1. **多設定檔運費快照未結構化**：依業界（Shopify `shippingLines`／Medusa `shipping_methods`）及 hawkr 2b5d（D34）實作，一筆店訂單可涵蓋多個 `ShippingProfile`，需以獨立子表（例如 `order_shipping_profiles`）或定形結構記錄每個設定檔的 `profile_id`、`profile_version`、`zone_name`、`is_rest_of_world`、`option_id`、`option_name`、`rate_kind`、`fee`、`free_shipping_applied`、`handling_days`、`transit_days_min`、`transit_days_max`、`currency`，`orders` 留該店實收 `shipping_fee`、`shipping_option_handle`、`shipping_option_name`、`handling_days`（各設定檔最大值）。
2. **`order_items` 圖片快照與「媒體引用」過時**：`media` 模組已依 ADR `2026-10-03-media-references-owner-side.md` 廢除引用登記。業界（及本 repo `review.reviews.item_image_key`）常見輕量不可變 `image_object_key` 文字快照；若需賣家刪圖後訂單仍保有獨立檔案，才需在 tx 外呼叫 `media.CopyPublic` 並在 tx 內 `media.Confirm`（並擴充 `catalog.SkuSnapshot` 帶 `CoverAssetID`）。需由 Will 決定採哪一種。
3. **缺少 `currency` 欄**：與 Shopify `MoneyBag`／本 repo 2b5a ADR S6 不符，須補 `currency TEXT NOT NULL` 與 CHECK，並同步更新 `backend/internal/arch/currency_check_test.go`。
4. **跨模組主鍵型別斷裂**：`order_items.id` 採 `UUIDv7`，但 `review.reviews.order_item_id` 仍是 `BIGINT`（步驟 6 需一併遷移為 `UUID`）。

### 3. 結帳預覽與送出的 API 形狀

| 系統 | 做法與邊界 | 來源 |
|---|---|---|
| **Shopify Storefront API** | 伺服器端維護狀態化 `Cart`（`cartCreate`、`cartDeliveryAddressesAdd`、`cartSelectedDeliveryOptionsUpdate`），透過 `deliveryGroups` 回傳每個群組可用的寄送選項與運費，最後由 Shopify Checkout 完成扣庫與建單 | [Shopify Storefront API `cartCreate` / `deliveryGroups`](https://shopify.dev/docs/api/storefront/latest/objects/CartDeliveryGroup) |
| **Medusa v2** | 以 `Cart` 為狀態容器，經地址設定、列出並選擇 `shipping_options` 試算總額後，呼叫 `cart.complete` 原子轉為 `Order` 並扣庫存 | [Medusa Storefront Checkout Flow](https://docs.medusajs.com/resources/storefront-development/checkout) |
| **hawkr 現行設計** | 無狀態結帳 API：`PreviewCheckout` 與 `ConfirmCheckout` 請求顯式帶入 `(sku_id, 件數, 預期單價)`、收件地址、券與寄送方式 handle（支持不經購物車直接結帳，不建立伺服器端 checkout 草稿狀態）；送出時重算並比對價格 | `backend/docs/modules/ordering.md` §4、步驟 3b |

**與現行設計的差異（需修正）：**
- 無狀態「重算＋樂觀價格比對」可避免舊版 Redis 快照（TTL 過期、跨服務漂移），本身合理；但對照 Shopify／Medusa 的運費選項確認流程，步驟 3b 的 `ConfirmCheckout` **僅比對商品預期單價**，未帶入 `expected_shipping_fee`（或預覽總運費）。若賣家在預覽後調整同一 `option_id` 的費率或免運門檻，買家會靜默以新運費成交。應補入預期運費比對（並維持 `option_id` 失效時明確拒絕）。
- 直接結帳繞過購物車時，遺漏既有的**自買防護**（`seller.StoreIDsByAccount`）與 **`buyer.LockActive`**（防止與帳號刪除併發）。

### 4. 冪等鍵機制

| 系統 | 做法與生命週期 | 來源 |
|---|---|---|
| **Stripe API v1** | `Idempotency-Key`（僅限 `POST`），24 小時後清除；驗證階段（參數格式／限流）失敗不快取；進入執行後快取 status＋body；同鍵不同參數回 `400` 拒絕 | [Stripe API Docs: Idempotent requests](https://docs.stripe.com/api/idempotent-requests) |
| **Shopify Admin GraphQL** | 高風險異動使用 `@idempotent(key: "...")`；`orderCreate` 等無內建指令者以內部表＋唯一索引記錄外部來源鍵防重複建單，參數不符回錯 | [Shopify GraphQL `@idempotent`](https://shopify.dev/docs/api/admin-graphql/latest/directives/idempotent) |
| **hawkr 現行設計** | `checkouts` 表以 `UNIQUE(buyer_id, idempotency_key)` 永久存檔並作為 `orders.checkout_id` 外鍵；衝突時比對 `request_hash`，相同回傳原訂單、不同回 `CHECKOUT_IDEMPOTENCY_KEY_REUSED` | `backend/docs/modules/ordering.md` §2、§4 |

**與現行設計的差異（需修正）：**
- 保留永久 `checkouts` 表（不用 24 小時清除的 `platform/idempotency.Store`）符合訂單需要 `checkout_id` 父鍵的要求；但 `request_hash` 寫法仍殘留已被 2b 廢除的 `twaddr` 8 碼代碼、未用 repo 既有的長度前綴 `idempotency.Hash`（有串接碰撞風險）、且漏列步驟 3b 新增的 `shipping_option_handle`（以及應帶入的 `expected_shipping_fee`）。

---

## 二、開工前設計審查（獨立唯讀 subagent 輸出）

審查者角色：獨立唯讀 `research` subagent（未參與計畫拆分撰寫）。  
核對狀況：以下每項 blocking 發現已由主 session 實地核對 `backend/internal/arch/storedcodes_test.go`、`backend/internal/arch/currency_check_test.go`、`backend/internal/modules/review/db/schema.sql`、`backend/internal/modules/catalog/internal/model/counters.go` 屬實。

### 先重述

- **這次改動做了什麼**：B8 步驟 3（3a、3b、3c）在 Go 單體建立 `ordering` 模組骨架與 Atlas schema（訂單、明細、收件地址、運費快照、`checkouts` 冪等表、出貨與售後子實體表）、每日營運日曆涵蓋告警 `ordering.calendar_coverage_check`，並建立單店結帳 Connect 端點（`PreviewCheckout` 與 `ConfirmCheckout`），在單一 transaction 內依 `lockorder` 順序扣 `catalog` 庫存、移除 `cart` 已購項目、鎖定 `coupon` 券並寫入訂單。步驟 3 同時取消舊的 Redis 結帳快照、跨服務補償表與 4 碼狀態，改以隨機 `order_no` 碰撞重試、`checkouts` 冪等鍵、`seller.QuoteStoreShippingFee` 報價快照與結帳前日曆檢查取代；並在 `internal/legacy/paymentrelay` 加入依訂單歸屬分流（步驟 3c），讓新流程訂單的付款與退款事件不轉送給即將刪除的 Java 服務。
- **改動前的系統怎麼運作**：舊實作由 Java `order-service` 與 `aftersales-service` 分別擁有獨立資料庫，以 TSID 取模產生 `"O"+9 碼` 訂單號（`OrderNoGenerator.java:13-16`，碰撞時直接 500 失敗且無重試）並用 Flyway 管理 12 張表（含政策常數 5 欄、恆為 0 的 `shipping_fee`、舊物流欄位與 `refund_requests` 死表）。結帳先在 `CheckoutService.preview` 把總額與政策寫進 Redis（TTL 30 分鐘），`confirm` 時先 `getAndDelete` 取回快照、同步呼叫 `product` 扣庫存（記進 `stock_tx_records`）、寫出訂單與發票快照後再呼叫 `coupon` 鎖券，失敗時依補償函式或背景 worker（`StockCompensationWorker`、`CartCleanupRetryWorker`、`CouponConsumptionWorker`）與 RabbitMQ outbox 補償。目前本地環境中 `cart` 與 `media` gRPC 目標已不存在（`defects.md` D-2），Java 結帳已無法執行，僅作為程式碼盤點對照；單體內則由 `internal/legacy/paymentrelay` 把 `payment` 模組事件轉發到 RabbitMQ 給舊服務消費。

### 發現清單（共 10 項：blocking 5、should 4、nit 1）

1. **[A][blocking]** `backend/docs/modules/ordering.md` §2（`orders`、`cancellations`、`return_requests`、`not_received_reports`、`after_sale_evidence` 表摘要）
   - 沿用或將就的是什麼：狀態與角色 `CHECK` 約束列舉值使用小寫 snake_case（`'pending_payment'`、`'paid'` 等）。
   - 必要條件，以及今天是否成立：不成立。`backend/internal/arch/storedcodes_test.go:16-48`（`TestStoredCodesInChecksAreUpperSnake`）強制所有模組 `db/schema.sql` 儲存代碼必須為 `UPPER_SNAKE_CASE`。
   - 從零設計的做法：`payment/db/schema.sql:35`、`catalog/db/schema.sql:56`、`procurement/db/schema.sql:12` 一律用 `'PENDING_PAYMENT'` 等大寫列舉常數。
   - 建議：改。

2. **[A][blocking]** `backend/docs/modules/ordering.md` §2、§4 與 `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 3a
   - 沿用或將就的是什麼：未列 `currency TEXT NOT NULL`（及 `CHECK (currency IN ('TWD'))`）、漏列同步更新 `backend/internal/arch/currency_check_test.go:53`（硬編碼 `found != 13`）、§4 `coupon.Lock` 範例漏傳 `OrderCurrency`（`coupon/internal/voucher/voucher.go:410`）、未接 `internal/platform/money` 與 `google.type.Money`。
   - 必要條件，以及今天是否成立：不成立。ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` S4、S6、S7 與 2b5a 已要求全系統顯式帶幣別。
   - 從零設計的做法：DB 存最小單位整數與受檢查的 `currency` 欄、契約採 `google.type.Money`。
   - 建議：改。

3. **[B][blocking]** `backend/docs/modules/ordering.md` §2（`order_items.id` UUIDv7）、§8.2（`OrderForReview`）與 `backend/internal/modules/review/db/schema.sql:9`
   - 沿用或將就的是什麼：`order_items.id` 在 3a 採 UUIDv7，但 `review.reviews.order_item_id` 仍為 `BIGINT NOT NULL`（`CHECK (order_item_id > 0)`），且步驟 6 未列入 `review` 遷為 UUID。
   - 必要條件，以及今天是否成立：`review` 保留 `BIGINT` 僅因當時 `order_items` 仍在 Java（`review/CARRYOVER.md:13`）；ADR `2026-09-25-row-identity-by-data-kind.md` D1 規定最後一個 Java 服務改寫後以 migration 換成 `uuid`。
   - 從零設計的做法：`order_items.id` 維持 UUIDv7，並在計畫步驟 6 明列 `review` 的 `order_item_id` UUID 遷移（schema、Go model、proto／契約、測試）。
   - 建議：改。

4. **[A][blocking]** `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 3b、`backend/docs/modules/ordering.md` §2（`order_items`）與 `inventory/tables.csv` 第 3 列
   - 沿用或將就的是什麼：3b 仍寫「訂單快照圖片登記媒體引用」與假設新增 media API，且 `order_items` 缺 `object_key`、`catalog.SkuSnapshot`（`counters.go:42`）只有 `CoverKey` 無 `CoverAssetID`。
   - 必要條件，以及今天是否成立：不成立。ADR `2026-10-03-media-references-owner-side.md` 與 `media.md` §1、§5 已刪除「媒體引用」登記機制。
   - 從零設計的做法：二選一：(a) 只存 `image_object_key` 當不可變文字快照（同 `review.reviews.item_image_key`），拿掉 media 依賴；或 (b) 擴充 `SkuSnapshot.CoverAssetID`，tx 外 `media.CopyPublic`、tx 內 `Confirm` 並存 `image_asset_id`＋`image_object_key`。
   - 建議：交給使用者（Will）決定。

5. **[A][blocking]** `backend/docs/modules/ordering.md` §4（`request_hash` 正規化）
   - 沿用或將就的是什麼：仍寫 `twaddr` 8 碼代碼、自訂字串直接串接而非 `idempotency.Hash`、漏列 `shipping_option_handle`。
   - 必要條件，以及今天是否成立：不成立。`twaddr` 已由 `postaladdr.Address` 取代；無長度前綴串接有碰撞風險；漏 `shipping_option_handle` 會導致換選運費卻重放舊單。
   - 從零設計的做法：經 `postaladdr.Normalize(..., postaladdr.ForShipping(), ...)` 正規化，改用 `platform/idempotency.Hash(...)` 產出 32-byte `BYTEA` `request_hash`，並納入 `shipping_option_handle`（與 `expected_shipping_fee`）。
   - 建議：改。

6. **[B][should]** `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 3b、151 行不變量與 `backend/docs/modules/ordering.md` §2、§4
   - 沿用或將就的是什麼：(1) `ordering.md` §2 未更新為 2b5d（D34）1..N 多設定檔運費快照結構；(2) `ConfirmCheckout` 未帶 `expected_shipping_fee`（僅比對商品單價，運費漲價或免運變動會靜默成交）；(3) `READ COMMITTED` 下於 `DeductStock` 鎖定前先讀 `CheckoutSnapshot` 存在 TOCTOU 風險。
   - 建議：改（補多設定檔運費快照結構、帶 `expected_shipping_fee` 比對、在取得 `product_skus` 列鎖後於同 tx 內重讀比對價格）。

7. **[A][should]** `backend/docs/modules/ordering.md` §4、§11 與步驟 3b（身分與狀態守門缺漏）
   - 沿用或將就的是什麼：直接結帳可繞過購物車，但漏了自買防護（`seller.StoreIDsByAccount`）與 `buyer.LockActive`（`lockorder` 排在 `catalog` 之前，防止與帳號刪除併發）。
   - 建議：改。

8. **[A][should]** `backend/docs/modules/ordering.md` §2（`order_no` 生成與重試）與步驟 3a、3b
   - 沿用或將就的是什麼：未定義隨機碼長、字元集與熵值，亦未說明如何在 `ConfirmCheckout` 單一 tx 內以 `db.InSavepoint` 碰撞重試而不觸發 Postgres `25P02` 與單體規則 3。
   - 建議：改。

9. **[C][should]** `backend/docs/plans/2026-12-16-b8-ordering/inventory/`（`tables.csv`、`rpc.csv`、`rest.csv`、`schedulers.csv`、`defects.md`）與 `ordering.md` §8.1–§8.2
   - 沿用或將就的是什麼：盤點檔多處殘留已推翻前提（`twaddr`、退款請求表、`BIGINT`、舊付款方法名）或未結「待決」（`CheckoutValidate`、D-3、D-6）；`ordering.md` §8.2 漏列既有消費端所需方法（`HasOpenStoreOrders`、`SellerOrderStatusCounts`）與 3c 歸屬查詢（`OwnsOrder`／`HasOrder`）。
   - 建議：記進盤點表（於 3a 建 `CARRYOVER.md` 時同步重編與清理）。

10. **[C][nit]** `backend/docs/modules/ordering.md` §12 與步驟 3b 驗收措辭
    - 沿用或將就的是什麼：§12 仍寫「D12 定案前步驟 3 不得定稿」，與計畫衝突且 3b 只會定稿結帳與骨架段。
    - 建議：改。

### 檢查過的機制（覆蓋範圍）

- 主鍵與實體識別（`UUIDv7` 不設 `DEFAULT`）— `order_items.id` 與 `review` 衝突需於步驟 6 處理。
- 使用者可見訂單號（`order_no`）— 棄用 TSID 取模改隨機碼合理，缺碼長／字元集與 `InSavepoint` 重試規格。
- 訂單主狀態機與售後子實體推導（D3、D5、D6）— 合理，惟 CHECK 值須改大寫。
- 跨服務舊協調表與任務表 — 全刪改由同 tx ＋ River 取代，合理。
- 結帳冪等機制（`checkouts` 表）— 保留永久表合理，需修 `request_hash`（`postaladdr`＋`idempotency.Hash`＋`shipping_option_handle`＋`BYTEA`）。
- 結帳交易與 `lockorder` 順序 — 補 `buyer.LockActive`、自買防護與鎖後比對價格。
- 多設定檔運費報價與快照（`seller.QuoteStoreShippingFee`）— `ProfileQuote` 欄位足敷需求，需補多設定檔快照結構與 `expected_shipping_fee` 比對。
- 訂單明細商品圖快照 — 阻塞：需由 Will 決策 `image_object_key` 文字快照 vs `media.CopyPublic`。
- 國際地址模型 — 步驟 3a 已對齊 2b2，需清 `ordering.md` §4 與 `tables.csv` 殘留。
- 金額與幣別模型 — 阻塞：需補 `currency` 欄、CHECK、`arch/currency_check_test.go`、`OrderCurrency` 與 `platform/money`。
- 營運日曆檢查與次年未匯入告警（N3、N11）— 合理。
- `paymentrelay` 事件分流（3c，D32）— 合理（plain `SELECT` 守 `lockorder`，`app` 注入查詢函式）。
- 對外 Connect 與模組公開介面（§8.1–§8.2）— 需補 `CheckoutValidate` 理由、`HasOpenStoreOrders`、`SellerOrderStatusCounts`、3c 歸屬查詢。
- 文件定稿條款與盤點一致性 — 需修 §12 與清理過時盤點列。

---

## 三、第 1 輪審查分流紀錄

計數：findings 10（blocking 5），修 9、記 0、交給使用者拍板 1（D35）、駁回 0。

| 編號 | 嚴重度 | 處置 | 對應修改／決定 |
|---|---|---|---|
| 1 | blocking | 修 | `ordering.md` §2 與計畫 3a 全面改用 `UPPER_SNAKE_CASE`（符合 `TestStoredCodesInChecksAreUpperSnake`） |
| 2 | blocking | 修 | `ordering.md` §2／§4 與計畫 3a／3b 補 `currency TEXT NOT NULL`＋CHECK、同步更新 `arch/currency_check_test.go`、`OrderCurrency` 與 `platform/money` 轉換 |
| 3 | blocking | 修 | 計畫步驟 6 補列 `review.reviews.order_item_id` 遷為 `UUID` 並改讀訂單副本 |
| 4 | blocking | 交 Will 拍板（已決 **D35**） | Will 2026-12-21 最終拍板採 **Shopify／Amazon 做法**：訂單明細不存圖片欄，由展示層（`httpapi`）讀 `catalog` 目前商品圖（`catalog` 只軟刪不硬刪）；移除 `CopyPublic` job 與「登記媒體引用」；步驟 6 同步移除 `review.reviews.item_image_key` 改讀 `catalog` 目前商品圖 |
| 5 | blocking | 修 | `ordering.md` §4 與計畫 3a／3b 改採 `postaladdr.Normalize`＋`platform/idempotency.Hash`（32-byte `BYTEA`），並納入 `shipping_option_handle` 與 `expected_shipping_fee` |
| 6 | should | 修 | 補 `order_shipping_profiles` 多設定檔快照子表、`ConfirmCheckout` 帶 `expected_shipping_fee` 比對，與 `DeductStock` 鎖後同 tx 重讀 `CheckoutSnapshot` |
| 7 | should | 修 | 補 `seller.StoreIDsByAccount` 自買防護與 `buyer.LockActive`（`lockorder` 首位） |
| 8 | should | 修 | 定明 `order_no` 為 `O`＋12 碼 Crockford Base32（`crypto/rand`），碰撞重試包在 `db.InSavepoint` 內 |
| 9 | should | 納入 3a／修 §8.1–§8.2 | `ordering.md` §8.1 補 `CheckoutValidate` 退場說明、§8.2 補 `HasOpenStoreOrders`、`SellerOrderStatusCounts`、`OwnsOrder`；過時 `inventory/` 欄位清理排入步驟 3a 實作與 `CARRYOVER.md` |
| 10 | nit | 修 | `ordering.md` §12 改為步驟 3b 分段定稿骨架與結帳段，移除與步驟 3 衝突的 D12 阻塞句 |

---

## 四、第 2 輪設計審查與收斂（只審 `a135c72aa..2f9ba0b1f`）

計數：findings 2（blocking 0、should 1、nit 1），修 2、記 0、交給使用者拍板 0、駁回 0。

1. **[B][should]** `ConfirmCheckout` 應先依 `(buyer_id, idempotency_key)` 判定冪等重放或雜湊衝突，確認為新請求才執行自買防護、運費變動比對與 `buyer.LockActive`（否則重試會被後續調價或帳號刪除鎖誤拒）→ 已修訂 `ordering.md` §4 與計畫步驟 3b。
2. **[B][nit]** 計畫步驟 3a 誤將 `source_kind（CATALOG／QUOTE）與 CHECK（D8）` 寫在 `order_items` 欄目下 → 已移回 `orders` 欄目，與 D8 ADR 及 `ordering.md` §2 一致。


