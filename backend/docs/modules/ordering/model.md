# ordering 模組行為規格：資料與識別、訂單狀態機

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 1. 範圍與公開介面

- 擁有：結帳（預覽與送出）、訂單、訂單明細、出貨記錄、取消、退貨、「未收到」、退款與轉帳的呼叫意圖（以 River job 承載，不存請求表，§6.4）。沒有 `aftersales` 模組，也沒有 `invoice` 模組（發票退場，ADR invoice-retirement D1）。
- 不擁有：付款與退款的金流（payment）、庫存與銷量（catalog）、折價券（coupon）、購物車（cart）、運費規則（shipping）、媒體（media）。
- 一位買家在一次結帳可有多筆訂單，一店一單；付款以訂單號群組送 payment（`CreatePayment(ctx, buyerID, orderNos)`，`backend/internal/modules/payment/payment.go:388`）。
- 讀寫由 Connect 服務與模組公開方法（§8）兩條路徑；handler 在 `internal/httpapi/ordering`，只做身分、ID 解析與畫面組裝，規則都在模組。
- 事件：發布與訂閱見 §7。背景 job（River）：付款逾時取消、逾期未出貨取消、自動完成、賣家逾期未回應依退貨原因免寄回退款或視為同意、買家逾期未寄回視為撤回、退款、轉帳與關閉付款的送出（`ordering.submit_refund`、`ordering.submit_transfer`、`ordering.close_payment`，§6.4）、營運日曆涵蓋檢查（§5）。
- 依賴（`internal/arch/modules.go` 的 ordering 一列）：cart、coupon、catalog、payment、buyer、seller、identity、media。

## 2. 資料與識別

- 所有列的主鍵是 UUIDv7，由應用程式產生，欄位不設 DEFAULT（ADR 2026-09-25 row-identity-by-data-kind）。訂單另有使用者可見的 `order_no`：獨立的 UNIQUE 隨機碼（格式為 `O`＋12 碼 Crockford Base32，`crypto/rand` 60-bit 熵，總長 13 <= 64，符合 `review.reviews.order_no` 上限），在 `ConfirmCheckout` 單一 transaction 內以 `db.InSavepoint` 包住 `INSERT orders` 做碰撞重試（守 `backend/AGENTS.md` 單體規則 3，ordering-b8 D2）；不用 TSID 取模（盤點 defects：舊訂單編號與售後案件編號的取模撞號）。子實體（取消、退貨、未收到、退款請求）只用 UUID，不另產使用者可見編號。
- 金額存該幣別最小單位的整數（對外契約用 `google.type.Money` 並經 `internal/platform/money` 轉換，ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` S6）；狀態、角色與原因欄位用 `TEXT` 加 `CHECK`（所有儲存代碼一律採 `UPPER_SNAKE_CASE`，符合 `arch/storedcodes_test.go` `TestStoredCodesInChecksAreUpperSnake`）；時間用 `timestamptz`。
- 資料表摘要（完整定義在 `backend/internal/modules/ordering/db/schema.sql`）：

| 表 | 欄位（摘要） | 約束與說明 |
|---|---|---|
| `orders` | `id`、`source_kind`（`CATALOG`／`QUOTE`）、`checkout_id`（外鍵 `checkouts(id)`，`CATALOG` 必填、`QUOTE` 為空）、`quote_acceptance_id`（`QUOTE` 必填、`UNIQUE`）、`order_no`、`buyer_id`、`store_id`、`status`、`currency`、`items_subtotal`、`shipping_fee`、`discount_amount`、`payable_amount`、`voucher_id`（可空）、收件人姓名、電話、收件地址（國際地址模型，ADR `docs/adr/2026-12-16-international-postal-address-model.md`：`region_code`、`postal_code`、`administrative_area`、`locality`、`address_line1`、`address_line2`）、`buyer_note`、`shipping_option_handle`、`shipping_option_name`、`shipping_option_combined`、`handling_days` 快照（`CATALOG` 取自各設定檔處理天數最大值，`QUOTE` 取自報價的處理天數）、`placed_at`、`payment_due_at`、`paid_at`、`handling_due_at`、`shipped_at`、`receipt_confirmed_at`、`completion_due_at`、`completed_at`、`cancelled_at` | `status` CHECK：`PENDING_PAYMENT`、`PAID`、`SHIPPED`、`COMPLETED`、`CANCELLED`（D3）。`currency TEXT NOT NULL` 帶 `CONSTRAINT orders_currency_check CHECK (currency IN ('TWD'))`（同步更新 `arch/currency_check_test.go`）。`UNIQUE(order_no)`。沒有履約模式、物流投影、付款副本、政策常數欄（commerce、collection、invoice_model、policy_version、fulfillment_mode 刪除，D7）。期限欄只存「事件時間加期限」算出的時間點，job 只比對時間（D6） |
| `order_shipping_profiles` | `id`、`order_id`（外鍵 `orders(id)`）、`profile_id`、`profile_version`、`zone_name`、`is_rest_of_world`、`option_id`、`option_name`、`rate_kind`（`FLAT`／`PER_ITEM`）、`fee`、`free_shipping_applied`、`handling_days`、`transit_days_min`、`transit_days_max` | 一筆 `CATALOG` 訂單對應 1..N 個運送設定檔（D34、N4、`OptionQuote.Profiles`）；不存 `zone_id`（存檔重建區域後它不再指到任何東西）。`rate_kind` CHECK：`FLAT`、`PER_ITEM`；金額幣別經 `order_id` FK 沿用所屬 `orders.currency`，不重複存幣別欄 |
| `order_items` | `id`、`order_id`、`sku_id`、`product_id`、`product_title`、`sku_name`、`unit_price`、`quantity`、`unit`、`line_total` | 下單當下的快照，不回頭讀 catalog 補文字／價格。`sku_id`、`product_id` 與 `unit_price` 在 `CATALOG` 單必填、`QUOTE` 單為空（CHECK 守 `sku_id` 與 `unit_price` 同有同無）；`sku_name` 允許空字串（單一規格商品，D36）；`unit` 在 `CATALOG` 單為 NULL、`QUOTE` 單必填（`PIECE`、`SET`、`BOX`、`PACK`、`PAIR`、`KILOGRAM`、`METER`，CHECK 守）；`quantity` 是正整數（`CATALOG` 單 1–99）。不存商品圖欄位，顯示時由展示層（`httpapi`）直接向 `catalog` 讀目前商品／SKU 封面圖（D35，ADR `docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`） |
| `shipments` | `id`、`order_id`、`carrier_code`、`carrier_name`、`tracking_no`、`shipped_at` | `carrier_code` 是固定清單的 UPPER_SNAKE 碼（`BLACK_CAT`、`HSINCHU_LOGISTICS`、`CHUNGHWA_POST`、`KERRY_TJ_LOGISTICS`、`ECAN`、`SEVEN_ELEVEN`、`FAMILY_MART`、`HILIFE`、`OK_MART`、`OTHER`），DB CHECK `shipments_carrier_check` 守住；`carrier_name` 只有 `OTHER` 時必填（1–50 字元），其他碼必為 NULL（CHECK `shipments_carrier_name_check`）。0..N 筆；schema 從一開始支援 N 筆，第一版 UI 只回填一筆（計畫範圍）。訂單的「已出貨」由此推導，不另存冗餘旗標以外的來源 |
| `cancellations` | `id`、`order_id`、`role`（`BUYER`／`SELLER`／`SYSTEM`）、`reason_code`、`remark`、`created_at` | `UNIQUE(order_id)`；賣家取消必填原因（D13）。沒有中間狀態：取消與訂單轉移、還庫存、還券在同一個 tx |
| `return_requests` | `id`、`order_id`、`request_id`、`status`、`reason_code`、`description`、`requested_at`、`respond_due_at`、`responded_at`、`reject_reason`、`ship_back_due_at`、退貨地址快照（`return_receiver_name`、`return_receiver_phone`、`return_region_code`、`return_postal_code`、`return_administrative_area`、`return_locality`、`return_address_line1`、`return_address_line2`）、`return_shipping_payer`、`return_carrier_code`、`return_carrier_name`、`return_tracking_no`、`shipped_back_at`、`confirm_due_at`、`confirm_extended_at`、`received_at`、`received_by`、`refund_amount`、`short_refund_reason`、`closed_at`、`refund_revoked_at` | `status` CHECK：`REQUESTED`、`APPROVED`、`SHIPPED_BACK`、`RECEIVED`、`REJECTED`、`WITHDRAWN`、`LAPSED`。`UNIQUE(order_id, request_id)`；同一筆訂單同時只有一筆未結案（partial UNIQUE）；`APPROVED`、`SHIPPED_BACK` 必有地址行與運費負擔方，賣家負擔時另必有寄回承運商與追蹤號；每張訂單最多 2 次申請 |
| `not_received_reports` | `id`、`order_id`、`request_id`、`status`、`reason_code`、`description`、`reported_at`、`respond_due_at`、`responded_at`、`reject_reason`、`refund_amount`、`closed_at`、`refund_revoked_at` | `status` CHECK：`REPORTED`、`APPROVED`、`REJECTED`、`WITHDRAWN`。`UNIQUE(order_id, request_id)`；同時只有一筆未結案；`APPROVED` 必有 `refund_amount` |
| `after_sale_evidence` | `id`、`return_request_id` 或 `not_received_report_id`（二擇一，CHECK）、`asset_id`、`role`（`BUYER_CLAIM`／`SELLER_INSPECTION`／`RETURN_LABEL`） | 只存 media asset id，不存 object key；媒體上傳完成後以 staged token 在擁有者的 tx 內 `Confirm` 成 `SECURE` 資產。買家申請時與賣家確認收貨扣款時各最多 3 張，不補件；`RETURN_LABEL` 只能指向退貨且每筆最多一份 |
| `seller_refunds` | `id`、`order_id`、`amount`、`reason`、`created_at`、`refund_revoked_at` | 賣家主動退款；`amount > 0` |
| `checkouts` | `id`、`buyer_id`、`idempotency_key`、`request_hash`、`created_at` | `UNIQUE(buyer_id, idempotency_key)`。一次結帳一列，底下一店一單；結帳送出的冪等以它為準（§4）。`request_hash` 是可空的 `BYTEA`，整批訂單清除後設為空（§2.1）（`CHECK (octet_length(request_hash) = 32)`），以 `platform/idempotency.Hash` 對正規化後請求內容產出 SHA-256（正規化範圍見 §4） |

- 「進行中售後」不存欄位，由 `EXISTS (退貨或未收到的未結案列)` 推導，並在判斷前鎖訂單列（D3）。
- 不存的東西：付款與退款的狀態、金額副本（一律讀 payment，ordering 沒有退款或轉帳的請求表；意圖由 River job 承載，§6.4）、資金流水（`financial_logs` 退場，後台讀 payment）、發票快照（退場）、撥款任務表（轉帳由 payment 的 job 負責，ordering 只呼叫 `ReleaseOrderSettlement`，`payment.go:447`）。

### 2.1 收件資料保存期限與清除

- 欄位：`orders.buyer_deleted_at`（買家停用時間）、`orders.recipient_hidden_at`（賣家看不到收件資料的起算時間，等於停用時間；未結清時為空）、`orders.personal_data_cleared_at`。`receiver_name`、`receiver_phone`、`postal_code`、`address_line1` 只有清除後可以為空（`orders_personal_data_check`：未清除必填；已清除時這四欄與 `address_line2` 為空、`buyer_note` 為空字串）。
- 結清條件（全部成立才可清除）：訂單是 `COMPLETED` 或 `CANCELLED`；沒有未結案售後；付款已有最後結果（`SUCCEEDED`、`CANCELED`、`CREATE_FAILED`，或沒有付款；進行中與 `ANOMALY` 擋住）；訂單應有的每筆退款都已了結（payment 的 `SUCCEEDED`、`REFUNDED_EXTERNALLY`、`RECOVERED_BY_DISPUTE`；`WAIVED` 不算應有；含取消後付款、已付款卻沒有成功退款、尚未送出的）；payment 沒有該訂單未了結的退款列；沒有未結束的爭議。
- 起算點：完成或取消時間、`paid_at`、退貨與未收到回報的 `closed_at`、賣家退款 `created_at`、最後一筆退款的成功或結案時間、最後一次爭議結束時間，取最晚者；加 180 天（`purge.Retention`）到期，滿 180 天當下即到期。買家可清除（`buyer.pub_erasable_buyers()`）的訂單不等 180 天，只看結清條件。清除前鎖訂單列後讀依法保留：買家帳號、店家或店主帳號任一被保留就不清，下次排程再試，不擋同批其他訂單。
- `ordering.purge_personal_data`：每日一次、啟動時也跑；訂閱 `buyer.BuyerDeleted` 同 tx 記 `buyer_deleted_at` 並排 `ordering.sync_recipient_visibility`；`buyer.BuyerErasable` 排入清除 job。以訂單 ID 游標分頁，每張訂單一個 tx：釋放售後照片與退貨單、鎖訂單列、重驗全部條件、清除、發 `OrderPersonalDataCleared`（procurement 據此清詢價接受單的資料與參考圖，見 `procurement.md`）。一張失敗只記錄，不影響其他訂單。
- 清除：收件人姓名、電話、郵遞區號、地址行、`buyer_note`；退貨的 `description` 與退貨收件人、電話、地址欄；未收到回報的 `description`。保留國家、行政區、市區、金額、商品、承運商、追蹤號、處理結果、`reject_reason`、`short_refund_reason`、`seller_refunds.reason`、`cancellations.remark`。
- `checkouts.request_hash` 在該次結帳的訂單全部清除後設為空；同冪等鍵重送回 `IDEMPOTENCY_KEY_REUSED`，不建立新訂單。
- 停用中的訂單：`recipient_hidden_at` 有值且尚未清除的訂單，賣家的清單、詳情、售後與售後附件呈現成清除後的樣子（`personal_data_cleared_at` 為停用時間），賣家的收件人關鍵字搜尋不比對這些訂單；營運後台不隱藏。由 `ordering.sync_recipient_visibility` 寫入：停用時立即排、之後每 5 分鐘掃停用買家未清除的訂單，結清就隱藏、重新開啟爭議或退款就恢復；最多延遲約 5 分鐘，一張失敗不影響其他訂單。
- 對外：訂單、售後與後台對應訊息帶 `personal_data_cleared_at`。清除後收件人只回保留的地址欄位（姓名、電話不設），退貨地址不設；揭露回 `ORDER_PERSONAL_DATA_CLEARED`，不寫揭露紀錄。

## 3. 訂單狀態機

狀態：`pending_payment → paid → shipped → completed`，加 `cancelled`（D3）。DELIVERED、DELIVERY_FAILED_NO_REFUND、FULLY_REFUNDED、PARTIALLY_REFUNDED 退役。

| 轉移 | 觸發與操作者 | 條件 | 同 tx 的副作用 | 期限（D5、D6） |
|---|---|---|---|---|
| 建單 → `pending_payment` | 買家送出結帳 | 見 §4 | 寫 `checkouts`、扣庫存、鎖券、建訂單與明細、移除購物車已購列 | `payment_due_at`＝建單時間＋30 分鐘（N10），寫進訂單列；逾時由 job 取消 |
| 接受報價建單 → `pending_payment`（應付 0 → `paid`） | procurement 的接受報價 | 買家可下單、店家營業中（procurement 在同 tx 鎖並檢查）、營運日曆涵蓋 | `CreateFromAcceptance` 寫 `QUOTE` 訂單與一筆沒有 SKU、單價的明細，發 `OrderPlaced`（沒有 `checkout_id`），不發 `CheckoutPaid`；接受單與訂單同成同敗 | 取消時 procurement 由 `OrderCancelled` 解除接受單的鎖 |
| `pending_payment → paid` | payment 的 `PaymentChanged`（成功） | 訂單仍是 `pending_payment` | 寫 `paid_at`，算 `handling_due_at`＝付款日起算第 N 個工作日（`platform/bizcalendar`）的結束，即該日隔天台北時間 00:00（`model.BusinessDayEnd`；處理天數 0 則是付款當天結束）；結帳 0 元直接成立與付款入帳兩個寫入點、逾期取消的比對都用這個定義，沒有別的寫入或讀取處 | 見下方取消 |
| 0 元訂單 → `paid` | 建單同 tx（D10） | 應付 0 | 不建 payment 記錄 | 同上 |
| `pending_payment → cancelled` | 買家、逾時、停權、系統 | 仍是 `pending_payment` | 依 `lockorder` 升序做群組原子取消（D37 Q2）：tx 外讀同 `checkout_id` `PENDING_PAYMENT` 子單與明細 → tx 內依 `store_id ASC` `RestoreStock` → `coupon.Release` → 條件更新候選單（並發改動則回滾重試）→ 寫 `cancellations`（連帶兄弟單 `CHECKOUT_GROUP_CANCELLED`）、發 `OrderCancelled`、同 tx 入列 `ordering.close_payment` 呼叫 `CloseOrderPayment`（N2）。混合 0 元 `PAID`（D10）不動且不退券 | 無退款；若之後入帳由 `OnPaymentChanged` 自動退款（N10） |
| `paid → cancelled` | 買家取消（已付款未出貨可取消，不需原因，N6）、賣家取消（D13）、逾期未出貨 job | 未出貨 | 還庫存、還券、寫 `cancellations`、同 tx 入列 `ordering.submit_refund`（全額，N2，§6.4）；不計銷量（D4） | 逾期未出貨：job `ordering.cancel_overdue_shipments`（每分鐘）取 `handling_due_at <= now` 的 `paid` 單，逐單 tx：`RestoreStock`（`CATALOG`）、`coupon.Release`（有券時）→ 條件更新 `paid → cancelled`（已被出貨則 0 列，整筆回滾）→ 寫 `cancellations`（`SYSTEM`、原因 `HANDLING_OVERDUE`）、發 `OrderCancelled`、應付大於 0 時入列 `ordering.submit_refund`（金額＝應付，`request_key` ＝ `cancel:<cancellations.id>`）；工作日（D6） |
| `paid → shipped` | 賣家回填出貨（`ShipOrder`，§8.1） | 訂單屬於呼叫的店家且狀態是 `paid`（否則跨店回 `not_found`、狀態不符回 `ORDER_STATUS_INVALID`）；承運商是固定清單的碼（`OTHER` 時另填名稱 1–50 字元），追蹤號碼去頭尾空白後 1–128 字元 | 鎖訂單列、寫一筆 `shipments`、`shipped_at`、`completion_due_at`＝`max(transit_days_max 個工作日結束＋14 天, 出貨＋21 天)`（D39、D62；`transit_days_max` 是快照各設定檔的最大值，以 `platform/bizcalendar` 算工作日，之後加日曆天；`QUOTE` 單沒有設定檔快照，取出貨＋21 天；日曆未涵蓋該期限時記 error 並讓這次出貨失敗，訂單維持 `paid`）、發 `OrderShipped` | 見左 |
| `shipped`（確認收貨） | 買家確認收貨（`ConfirmReceipt`，§8.1） | 訂單屬於該買家（否則 `not_found`）且狀態是 `shipped`（否則 `ORDER_STATUS_INVALID`） | 鎖訂單列，只寫 `receipt_confirmed_at`，`completion_due_at`＝確認＋7 天（取代原期限，可提早也可延後）；不直接完成（D5）；重複確認回傳第一次的結果、不再改期限、不再發事件。發 `OrderReceiptConfirmed`。有未結案「未收到」時同一 tx 自動撤回並發 `AfterSaleWithdrawn` | 7 天 |
| `shipped → completed` | 自動完成 job（`ordering.complete_due_orders`，每分鐘） | `completion_due_at <= now` 且 `NOT EXISTS` 未結案售後 | 同 tx：catalog `RecordSales`、coupon `Redeem`（有券時）→ 鎖訂單列並重驗狀態、期限、無未結案售後、全額退款判斷（任一不符整筆回滾，下一輪重試）→ 轉 `completed`、入列 `ordering.submit_transfer`（args：`order_no`；commit 後 job 呼叫 `ReleaseOrderSettlement`，N2）、發 `OrderCompleted`（`FullyRefunded` 欄標明是否全額退款）。已全額退款的訂單：不入列轉帳、coupon 改 `Release`、不計銷量（N5）；應付 0 元的訂單沒有付款可轉，同樣不入列轉帳 | 見 §5 |

- `completed` 與 `cancelled` 是終態。退貨與「未收到」只能在 `completed` 之前申請（D5）；完成後沒有售後入口。
- 全額退款（退貨確認收貨全額、未收到同意）後，訂單主狀態維持 `shipped` 到完成期限，不轉 `cancelled`，也不新增狀態（N5）。「已全額退款」由 ordering 自己的子實體列判斷：`RECEIVED` 退貨的 `refund_amount`、`APPROVED` 未收到的 `refund_amount` 與 `seller_refunds` 的 `amount` 加總 >= `payable_amount`（view `ordering.order_refunds`；`refund_revoked_at` 有值的列不算），不讀 payment（子實體就是這個事實的擁有者）。完成時：不入列 `ordering.submit_transfer`（轉帳金額為 0）、coupon 呼叫 `Release(orderNo)` 而非 `Redeem`、不計銷量。部分退款（確認收貨時指定較小金額）完成時照常入列 `ordering.submit_transfer`、`Redeem`、計銷量；可轉金額由 payment 計算。應付 0 元的訂單（D10）不開售後（退貨與未收到申請回 `AFTER_SALE_NOT_ALLOWED`），買家取消與賣家取消不受影響。
- 取消與逾期未出貨的退款一律全額：退款金額＝訂單 `payable_amount`；上限由 payment 最終把關（`refund ≤ order.Amount − 未 `WAIVED` 退款累計`，`payment/internal/charge/refund.go:117-123`）。
