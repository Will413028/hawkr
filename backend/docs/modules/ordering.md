# ordering 模組行為規格（步驟 4 定稿）

本文是單體 `ordering` 模組行為的唯一來源（步驟 3a–4 已定稿骨架、多店一次結帳、付款與付款前取消群組生命週期、§1–§4、§6.4 `ordering.job_discarded`、§8.1 結帳、§8.2 3a／4 方法、§11 結帳原因；售後與後續步驟條文將於對應步驟完成定稿）。設計決定見 ADR `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`、`docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`（D35）、`docs/adr/2026-12-21-ordering-multi-store-checkout-coupon-payment.md`（D37）與計畫決策紀錄（D36）。舊系統盤點見 `backend/docs/plans/2026-12-16-b8-ordering/inventory/`（快照 commit 698fc36f3）；對照關係由同目錄 `check_inventory.py` 檢查。

標記說明：「未決（D12）」是留給 Will 的一題，仍待決定；D8 已定案（§9.1）。盤點時發現 SSOT 沒寫的九個取捨（N1–N9）已由 Will 於 2026-12-16 定案，內容併入各節，定案紀錄見 §10。

## 1. 範圍與公開介面

- 擁有：結帳（預覽與送出）、訂單、訂單明細、出貨記錄、取消、退貨、「未收到」、退款與轉帳的呼叫意圖（以 River job 承載，不存請求表，§6.4）。沒有 `aftersales` 模組，也沒有 `invoice` 模組（發票退場，ADR invoice-retirement D1）。
- 不擁有：付款與退款的金流（payment）、庫存與銷量（catalog）、折價券（coupon）、購物車（cart）、運費規則（seller）、媒體（media）。
- 一位買家在一次結帳可有多筆訂單，一店一單；付款以訂單號群組送 payment（`CreatePayment(ctx, buyerID, orderNos)`，`backend/internal/modules/payment/payment.go:388`）。
- 讀寫由 Connect 服務與模組公開方法（§8）兩條路徑；handler 在 `internal/httpapi/ordering`，只做身分、ID 解析與畫面組裝，規則都在模組。
- 事件：發布與訂閱見 §7。背景 job（River）：付款逾時取消、逾期未出貨取消、自動完成、賣家逾期未回應視為同意、買家逾期未寄回視為撤回、退款、轉帳與關閉付款的送出（`ordering.submit_refund`、`ordering.submit_transfer`、`ordering.close_payment`，§6.4）、營運日曆涵蓋檢查（§5）。
- 依賴（`internal/arch/modules.go:18` 的 ordering 一列，要移除 `invoice`，並把 `aftersales`、`finance` 兩列在 B8a 刪掉）：cart、coupon、catalog、payment、buyer、seller、identity、media。

## 2. 資料與識別

- 所有列的主鍵是 UUIDv7，由應用程式產生，欄位不設 DEFAULT（ADR 2026-09-25 row-identity-by-data-kind）。訂單另有使用者可見的 `order_no`：獨立的 UNIQUE 隨機碼（格式為 `O`＋12 碼 Crockford Base32，`crypto/rand` 60-bit 熵，總長 13 <= 64，符合 `review.reviews.order_no` 上限），在 `ConfirmCheckout` 單一 transaction 內以 `db.InSavepoint` 包住 `INSERT orders` 做碰撞重試（守 `backend/AGENTS.md` 單體規則 3，ordering-b8 D2）；不用 TSID 取模（盤點 defects：舊訂單編號與售後案件編號的取模撞號）。子實體（取消、退貨、未收到、退款請求）只用 UUID，不另產使用者可見編號。
- 金額存該幣別最小單位的整數（對外契約用 `google.type.Money` 並經 `internal/platform/money` 轉換，ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` S6）；狀態、角色與原因欄位用 `TEXT` 加 `CHECK`（所有儲存代碼一律採 `UPPER_SNAKE_CASE`，符合 `arch/storedcodes_test.go` `TestStoredCodesInChecksAreUpperSnake`）；時間用 `timestamptz`。
- 草擬 schema（步驟 3a 的 Atlas 定稿，以此為輸入）：

| 表 | 欄位（摘要） | 約束與說明 |
|---|---|---|
| `orders` | `id`、`source_kind`（`CATALOG`／`QUOTE`）、`checkout_id`（外鍵 `checkouts(id)`，`CATALOG` 必填、`QUOTE` 為空）、`quote_acceptance_id`（`QUOTE` 必填、`UNIQUE`）、`order_no`、`buyer_id`、`store_id`、`status`、`currency`、`items_subtotal`、`shipping_fee`、`discount_amount`、`payable_amount`、`voucher_id`（可空）、收件人姓名、電話、收件地址（國際地址模型，ADR `docs/adr/2026-12-16-international-postal-address-model.md`：`region_code`、`postal_code`、`administrative_area`、`locality`、`address_line1`、`address_line2`）、`buyer_note`、`shipping_option_handle`、`shipping_option_name`、`shipping_option_combined`、`handling_days` 快照（`CATALOG` 取自各設定檔處理天數最大值，`QUOTE` 取自報價的處理天數）、`placed_at`、`payment_due_at`、`paid_at`、`handling_due_at`、`shipped_at`、`receipt_confirmed_at`、`completion_due_at`、`completed_at`、`cancelled_at` | `status` CHECK：`PENDING_PAYMENT`、`PAID`、`SHIPPED`、`COMPLETED`、`CANCELLED`（D3）。`currency TEXT NOT NULL` 帶 `CONSTRAINT orders_currency_check CHECK (currency IN ('TWD'))`（同步更新 `arch/currency_check_test.go`）。`UNIQUE(order_no)`。沒有履約模式、物流投影、付款副本、政策常數欄（commerce、collection、invoice_model、policy_version、fulfillment_mode 刪除，D7）。期限欄只存「事件時間加期限」算出的時間點，job 只比對時間（D6） |
| `order_shipping_profiles` | `id`、`order_id`（外鍵 `orders(id)`）、`profile_id`、`profile_version`、`zone_name`、`is_rest_of_world`、`option_id`、`option_name`、`rate_kind`（`FLAT`／`PER_ITEM`）、`fee`、`free_shipping_applied`、`handling_days`、`transit_days_min`、`transit_days_max` | 一筆 `CATALOG` 訂單對應 1..N 個運送設定檔（D34、N4、`OptionQuote.Profiles`）；不存 `zone_id`（存檔重建區域後它不再指到任何東西）。`rate_kind` CHECK：`FLAT`、`PER_ITEM`；金額幣別經 `order_id` FK 沿用所屬 `orders.currency`，不重複存幣別欄 |
| `order_items` | `id`、`order_id`、`sku_id`、`product_id`、`product_title`、`sku_name`、`unit_price`、`quantity`、`unit`、`line_total` | 下單當下的快照，不回頭讀 catalog 補文字／價格。`sku_id` 與 `product_id` 在 `CATALOG` 單必填、`QUOTE` 單為空；`sku_name` 允許空字串（單一規格商品，D36）；`unit` 在 `CATALOG` 單為 NULL、`QUOTE` 單必填（1–32 字元，D8、D36），數量可為小數（`QUOTE`）或整數 1–99（`CATALOG`）。不存商品圖欄位，顯示時由展示層（`httpapi`）直接向 `catalog` 讀目前商品／SKU 封面圖（D35，ADR `docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`） |
| `shipments` | `id`、`order_id`、`carrier_code`、`tracking_no`、`shipped_at` | 0..N 筆；schema 從一開始支援 N 筆，第一版 UI 只回填一筆（計畫範圍）。訂單的「已出貨」由此推導，不另存冗餘旗標以外的來源 |
| `cancellations` | `id`、`order_id`、`role`（`BUYER`／`SELLER`／`SYSTEM`）、`reason_code`、`remark`、`created_at` | `UNIQUE(order_id)`；賣家取消必填原因（D13）。沒有中間狀態：取消與訂單轉移、還庫存、還券在同一個 tx |
| `return_requests` | `id`、`order_id`、`status`、`reason_code`、`description`、`requested_at`、`respond_due_at`、`responded_at`、`reject_reason`、`ship_back_due_at`、`return_carrier_code`、`return_tracking_no`、`shipped_back_at`、`confirm_due_at`、`received_at`、`refund_amount`、`short_refund_reason`、`closed_at` | `status` CHECK：`REQUESTED`、`APPROVED`、`SHIPPED_BACK`、`RECEIVED`、`REJECTED`、`WITHDRAWN`、`LAPSED`。同一筆訂單同時只有一筆未結案：`UNIQUE(order_id) WHERE status IN ('REQUESTED','APPROVED','SHIPPED_BACK')`；結案後（被拒、撤回、逾期視為撤回）且訂單未完成時買家可再申請，累計次數不設上限（N1） |
| `not_received_reports` | `id`、`order_id`、`status`、`reason_code`、`description`、`reported_at`、`respond_due_at`、`responded_at`、`reject_reason`、`closed_at` | `status` CHECK：`REPORTED`、`APPROVED`、`REJECTED`、`WITHDRAWN`。同一筆訂單同時只有一筆未結案（partial UNIQUE，同上寫法） |
| `after_sale_evidence` | `id`、`return_request_id` 或 `not_received_report_id`（二擇一，CHECK）、`asset_id`、`role`（`BUYER_CLAIM`／`SELLER_INSPECTION`） | 只存 media asset id，不存 object key；上傳在 tx 外經 media `Confirm`（`backend/internal/modules/media/module.go:222`）。申請時一次附上，每筆申請最多 3 張，不補件（N6） |
| `checkouts` | `id`、`buyer_id`、`idempotency_key`、`request_hash`、`created_at` | `UNIQUE(buyer_id, idempotency_key)`。一次結帳一列，底下一店一單；結帳送出的冪等以它為準（§4）。`request_hash` 是 `BYTEA NOT NULL`（`CHECK (octet_length(request_hash) = 32)`），以 `platform/idempotency.Hash` 對正規化後請求內容產出 SHA-256（正規化範圍見 §4） |

- 「進行中售後」不存欄位，由 `EXISTS (退貨或未收到的未結案列)` 推導，並在判斷前鎖訂單列（D3）。
- 不存的東西：付款與退款的狀態、金額副本（一律讀 payment，ordering 沒有退款或轉帳的請求表；意圖由 River job 承載，§6.4）、資金流水（`financial_logs` 退場，後台讀 payment）、發票快照（退場）、撥款任務表（轉帳由 payment 的 job 負責，ordering 只呼叫 `ReleaseOrderSettlement`，`payment.go:447`）。

## 3. 訂單狀態機

狀態：`pending_payment → paid → shipped → completed`，加 `cancelled`（D3）。DELIVERED、DELIVERY_FAILED_NO_REFUND、FULLY_REFUNDED、PARTIALLY_REFUNDED 退役。

| 轉移 | 觸發與操作者 | 條件 | 同 tx 的副作用 | 期限（D5、D6） |
|---|---|---|---|---|
| 建單 → `pending_payment` | 買家送出結帳 | 見 §4 | 寫 `checkouts`、扣庫存、鎖券、建訂單與明細、移除購物車已購列 | `payment_due_at`＝建單時間＋30 分鐘（N10），寫進訂單列；逾時由 job 取消 |
| `pending_payment → paid` | payment 的 `PaymentChanged`（成功） | 訂單仍是 `pending_payment` | 寫 `paid_at`，算 `handling_due_at`＝付款時間起算賣家處理天數（工作日，`platform/bizcalendar`） | 見下方取消 |
| 0 元訂單 → `paid` | 建單同 tx（D10） | 應付 0 | 不建 payment 記錄 | 同上 |
| `pending_payment → cancelled` | 買家、逾時、停權、系統 | 仍是 `pending_payment` | 依 `lockorder` 升序做群組原子取消（D37 Q2）：tx 外讀同 `checkout_id` `PENDING_PAYMENT` 子單與明細 → tx 內依 `store_id ASC` `RestoreStock` → `coupon.Release` → 條件更新候選單（並發改動則回滾重試）→ 寫 `cancellations`（連帶兄弟單 `CHECKOUT_GROUP_CANCELLED`）、發 `OrderCancelled`、同 tx 入列 `ordering.close_payment` 呼叫 `CloseOrderPayment`（N2）。混合 0 元 `PAID`（D10）不動且不退券 | 無退款；若之後入帳由 `OnPaymentChanged` 自動退款（N10） |
| `paid → cancelled` | 買家取消（已付款未出貨可取消，不需原因，N6）、賣家取消（D13）、逾期未出貨 job、賣家停權等系統取消 | 未出貨 | 還庫存、還券、寫 `cancellations`、同 tx 入列 `ordering.submit_refund`（全額，N2，§6.4）；不計銷量（D4） | 逾期未出貨：`handling_due_at` 屆滿，工作日（D6） |
| `paid → shipped` | 賣家回填出貨 | 無未結案取消；至少一筆 `shipments` | 寫 `shipped_at` 與 `completion_due_at`＝出貨＋14 天（D5） | 14 天 |
| `shipped`（確認收貨） | 買家確認收貨 | 狀態是 `shipped` | 只寫 `receipt_confirmed_at`，`completion_due_at`＝確認＋7 天；不直接完成（D5）。有未結案「未收到」時照常記錄，不自動撤回未收到單，完成仍被 `EXISTS` 擋（N8） | 7 天 |
| `shipped → completed` | 自動完成 job | `completion_due_at` 已過且 `NOT EXISTS` 未結案售後 | 鎖訂單列後判斷；同 tx 入列 `ordering.submit_transfer`（args：`order_no`；commit 後 job 呼叫 `ReleaseOrderSettlement`，N2；已全額退款的訂單不入列，N5）、coupon `Redeem`、catalog `RecordSales`（D4）、發 `OrderCompleted`（review 可評價、crm 投影） | 見 §5 |

- `completed` 與 `cancelled` 是終態。退貨與「未收到」只能在 `completed` 之前申請（D5）；完成後沒有售後入口。
- 全額退款（退貨確認收貨全額、未收到同意）後，訂單主狀態維持 `shipped` 到完成期限，不轉 `cancelled`，也不新增狀態（N5）。「已全額退款」由 ordering 自己的子實體列判斷：存在 `return_requests.status = 'received'` 且 `refund_amount = payable_amount`，或存在 `not_received_reports.status = 'approved'`，不讀 payment（子實體就是這個事實的擁有者）。完成時：不入列 `ordering.submit_transfer`（轉帳金額為 0）、coupon 呼叫 `Release(orderNo)` 而非 `Redeem`、不計銷量。部分退款（確認收貨時指定較小金額）完成時照常入列 `ordering.submit_transfer`、`Redeem`、計銷量；可轉金額由 payment 計算。應付 0 元的訂單（D10）不開售後（退貨與未收到申請回 `AFTER_SALE_NOT_ALLOWED`），買家取消與賣家取消不受影響。
- 取消與逾期未出貨的退款一律全額：退款金額＝訂單 `payable_amount`；上限由 payment 最終把關（`refund ≤ order.Amount − 非失敗退款累計`，`payment/internal/charge/refund.go:117-123`）。

## 4. 結帳

- `PreviewCheckout`：請求帶 `(sku_id, 件數, 預期單價)`、`PostalAddress` 目的地、各店寄送偏好（多店於步驟 4 開放，同幣別依 `store_id ASC` 分組，D37）與可選券（`google.type.Money`）。以 `seller.StoreIDsByAccount` 擋全體買家自買；依 `catalog.CheckoutSnapshot` 與 `seller.QuoteStoreShippingFee`（`postaladdr.ForShipping()`；無涵蓋回 `DESTINATION_NOT_SERVED`）逐店重算，未選選最便宜；券用 `coupon.Quote`（平台券依小計最大餘數法按 `store_id ASC` 分攤，店家券只折抵該店）。單價不符或選項失效回 `CHECKOUT_PRICE_CHANGED`。
- `ConfirmCheckout`：另帶各店 `shipping_option_handle` 與 `expected_shipping_fee`（須涵蓋全部商品店家）。先查 `checkouts(buyer_id, idempotency_key)` 判定重放（同 `request_hash` 回原訂單、不同回 `IDEMPOTENCY_KEY_REUSED`）；新請求於 tx 外擋自買、讀 `CheckoutSnapshot`、驗運費（不符回 `CHECKOUT_PRICE_CHANGED`），檢查日曆涵蓋 `now + 30m + max(handling_days)`（N3）。進入單一 tx：
  0. `INSERT checkouts ... ON CONFLICT DO NOTHING`；撞鍵讀回比對 `request_hash`。新插入依 `lockorder`（buyer→catalog→cart→coupon→ordering）叫 `buyer.LockActive`。
  1. 依 `store_id ASC` 叫 `catalog.DeductStock`（鍵 `checkout:<checkout_id>:store:<store_id>`），同 tx 重驗價格、有效狀態（不重檢 `stock_qty`）、店家與幣別、運費及日曆。
  2. `cart.RemovePurchased`（彙總各店品項，不在購物車略過）。
  3. 單一 `db.InSavepoint` 產生 N 筆 `order_no` 並以 `LockKey: "checkout:" + checkout_id` 叫 `coupon.Lock` 寫 N 筆 `orders`（`voucher_id` 只寫有進 `Allocated` 的店；`orders_order_no_key` 碰撞整組重試）；逐店算應付並於 0 元同 tx 轉 `PAID`（寫 `paid_at`／`handling_due_at`，D10），寫 `order_shipping_profiles`／`order_items` 並發 `OrderPlaced`。
- 付款、逾時與停權取消（D37、N10）：
  - `OrderForPayment` 回單張應付與可付性（僅 `PENDING_PAYMENT && now < payment_due_at && payable_amount > 0`；無單回 `NotFound` 由 `app/payment_legacy.go` 退回舊系統）；建單 tx 不呼叫 payment。
  - `OnPaymentChanged(SUCCEEDED)` 同 tx 逐單鎖表（無單略過）：`PENDING_PAYMENT` 驗金額與幣別（D-3，不符不轉 `PAID` 並記 `ordering.payment_amount_mismatch` error），相符轉 `PAID` 算 `handling_due_at` 發 `OrderPaid`；`PAID`/`SHIPPED`/`COMPLETED` 冪等不退款（D-4）；`CANCELLED` 入列 `ordering.submit_refund`（`Auto: true`，鍵 `late_pay:<payment_id>:<order_no>`，N10）。
  - 付款期限 30 分鐘：週期 job `ordering.cancel_expired_payments`（每分鐘）與停權（`seller.StoreSuspended` 入列 `ordering.cancel_store_pending_orders`）走群組原子取消（見 §3），到期兄弟單記 `PAYMENT_TIMEOUT`、連帶兄弟單記 `CHECKOUT_GROUP_CANCELLED`，並入列 `ordering.close_payment`。
- 冪等：`request_hash` 使用 `platform/idempotency.Hash`（32-byte `BYTEA`），依序納入：依 `sku_id` 排序的品項（`sku_id`、件數、預期單價、幣別）、券 id（空為 `""`）、收件人（去空白姓名、`phone.NormalizeToLocal` 電話、`postaladdr.Normalize` 地址）、依 `store_id` 排序的各店選擇（`shipping_option_handle`、`expected_shipping_fee` 與幣別、去空白備註）；不含 `idempotency_key` 與時間。
- RFQ 接受報價建單：模組 API `CreateFromAcceptance`（§8），與 procurement 的接受報價同 tx，冪等鍵是接受單 UUID。明細與地址見 §9.1（D8）。

## 5. 完成與撥款

- 完成期限 `completion_due_at`（D5、D6）：出貨時＝出貨＋14 天；買家確認收貨時改成確認＋7 天；售後結案時改成 `max(原期限, 結案時間 + 3 天)`（買家撤回、賣家拒絕、逾期視為撤回都適用；「未收到」被拒絕時改為拒絕起算 7 天，D6）。三種事件都只寫時間點，job 只比對。
- 自動完成 job：以 `completion_due_at <= now()` 取候選，逐筆在 tx 內鎖訂單列、確認 `NOT EXISTS` 未結案售後後完成。測試注入 clock，以期限的前一刻不動、後一刻完成且只轉帳一次驗證（仿 coupon 測試的模組 clock 注入，`backend/internal/modules/coupon/coupon_integration_test.go:122`）。
- 完成時：同 tx 以 River 交易式入列 `ordering.submit_transfer`（args：`order_no`），commit 後 job 呼叫 `ReleaseOrderSettlement(orderNo)`（`payment.go:447`），重試與耗盡處理見 §6.4；payment 端的異常由 payment 處理（寫 error log，後台異常監控讀列上的狀態；沒有 `MoneyAnomaly`）。coupon `Redeem(orderNo)`（`coupon.go:229`）與 catalog `RecordSales(orderNo, [(product_id, 件數)])`（`catalog.go:461`，add-only）在完成 tx 內（D4：完成才計銷量，取消與全額退款不計；已全額退款的訂單改 `Release`，N5）。
- 工作日期限（N3）：用 `platform/bizcalendar.AddBusinessDays(from, n)`（`backend/internal/platform/bizcalendar/calendar.go:93`，年度未涵蓋時回 `ok=false`）。為免付款後才算不出，送出結帳時先檢查：以本次結帳各店 `handling_days` 的最大值 n，呼叫 `AddBusinessDays(now＋付款期限 30 分鐘, n)`；付款時間不會晚於建單後 30 分鐘，所以這與轉 `paid` 時的計算是同一個判斷，回 `ok=false` 即不涵蓋；不涵蓋就拒絕結帳，回 `failed_precondition`、reason `CHECKOUT_CALENDAR_NOT_COVERED`，此時尚未扣庫存與付款，拒絕沒有代價。因此轉 `paid` 時 `AddBusinessDays` 不應回 `ok=false`；萬一仍回 `ok=false`，視為程式錯誤，記 error 並讓這次處理失敗，不退回週一至週五近似，也不把期限欄存 NULL（D6：期限寫進列）；它不是預期的恢復路徑。
- 日曆匯入告警：新增每日 periodic job `ordering.calendar_coverage_check`，每天檢查 `Calendar.Coverage()`（`calendar.go:57`）是否涵蓋次年；從每年 12 月 1 日起，次年仍未涵蓋就每天以 error 等級告警（指標 `ordering_calendar_next_year_missing = 1`，N11：寫 error 等級結構化 log `ordering.calendar_next_year_missing`，告警機制延後到上線前）直到匯入。

## 6. 售後（取消、退貨、退款、未收到）

### 6.1 買家取消與賣家取消

- 買家：`pending_payment` 與未出貨的 `paid`，不需原因（N6）；賣家：只限未出貨，必填原因，全額退款，沒有補償券（D13、D14）。兩者都寫一筆 `cancellations`，同 tx 完成訂單轉移、還庫存、還券，已付款的同 tx 入列 `ordering.submit_refund`（§6.4）。
- 賣家停權、帳號刪除等系統取消走模組 API `CancelBySystem`（§8），`role = system`。

### 6.2 退貨（`return_requests`）

| 轉移 | 操作者 | 前置條件 | 期限（D6） |
|---|---|---|---|
| 申請 → `requested` | 買家 | 訂單 `shipped`、無未結案退貨或未收到、未完成（D5）、應付不為 0（N5）；先前的退貨已結案（被拒、撤回、逾期視為撤回）時可再申請（N1） | `respond_due_at`＝申請＋3 天 |
| `requested → approved` | 賣家同意，或 `respond_due_at` 屆滿視為同意（job） | — | `ship_back_due_at`＝同意＋7 天 |
| `requested → rejected` | 賣家，必填原因 | — | 結案：完成期限＝`max(原期限, 結案+3 天)` |
| `requested → withdrawn` | 買家撤回 | 賣家尚未回應 | 同上 |
| `approved → shipped_back` | 買家回填承運商與追蹤號 | `ship_back_due_at` 未過 | `confirm_due_at`＝回填起 7 天（N9） |
| `approved → lapsed` | job：`ship_back_due_at` 屆滿未寄回，視為撤回 | — | 同上 |
| `shipped_back → received` | 賣家確認收貨，指定退款金額 | 金額 ≤ 可退上限；少於全額必填原因（沿用舊系統規則，`ReturnReceiptService.java:326-330`） | 同 tx 入列 `ordering.submit_refund`，金額寫在 `return_requests.refund_amount` |
| `shipped_back → received` | job：`confirm_due_at` 屆滿賣家未確認，視為收到並全額退款（N9） | 賣家尚未確認 | `confirm_due_at`＝買家回填寄回起 7 天；同 tx 入列全額 `ordering.submit_refund`；完成期限＝`max(原期限, 結案+3 天)` |

- 退貨申請的輸入（N6）：原因碼 5 值（`DEFECTIVE`、`WRONG_ITEM`、`NOT_AS_DESCRIBED`、`CHANGE_OF_MIND`、`OTHER`）、整單退（不選品項）、證據在申請時一次附上最多 3 張且不補件、說明文字選填；賣家拒絕必填原因；買家取消與撤回不需原因。再申請規則見 §2 `return_requests`（N1）。
- Java 的退貨流程已走不通（盤點 aftersales defects A-1），不是規格來源。

### 6.3 未收到（`not_received_reports`）

- 申請：買家，訂單 `shipped` 且未完成、無未結案退貨或未收到。賣家 3 天未回應視為同意並全額退款（D6）；賣家拒絕時完成期限從拒絕起算 7 天（D6）；買家可在賣家回應前撤回。同意即全額退款，同 tx 入列 `ordering.submit_refund`（§6.4）；賣家回應期限與逾期視為同意都由 job 比對 `respond_due_at`。有未結案「未收到」時買家仍可確認收貨，只記時間，不撤回未收到單（N8）。

### 6.4 退款、轉帳與 payment

- payment 的命令（`CreatePaymentRefund`，`payment.go:492`；`ReleaseOrderSettlement`，`payment.go:447`；`CloseOrderPayment`，`payment.go:524`）都拒絕在 transaction 內呼叫（`errInTransaction`），且 payment 在 `lockorder` 排在 ordering 之前（`lockorder.go:3-33`）。所以 ordering 在售後、取消、完成的轉移 tx 內只入列 River job，commit 後由 job 呼叫 payment（N2）。ordering 沒有退款或轉帳的請求表，也不存狀態副本：
  1. 入列：`jobs.Client.Enqueue(ctx, args, opts)`（`backend/internal/platform/jobs/jobs.go:64`）在 ctx 帶 tx 時走 river 的 `InsertTx`（`jobs.go:72-74`），所以 job 與業務列同生共死；去重用 `jobs.UniqueByArgs(maxAttempts)`（`backend/internal/platform/jobs/unique.go:17`）。
  2. job 與 args：`ordering.submit_refund`：`order_no`、`amount`、`request_key`；`ordering.submit_transfer`：`order_no`；`ordering.close_payment`：`order_no`。
  3. `request_key` 取自觸發的子實體 id 加前綴：`cancel:<cancellations.id>`、`return:<return_requests.id>`、`notreceived:<not_received_reports.id>`。一個子實體最多一筆退款，所以鍵天然唯一。
  4. job 呼叫 `CreatePaymentRefund(ctx, RefundRequest{OrderNo, Amount, RequestKey, Auto: false})`；同鍵重送 payment 回既有那筆，同鍵不同金額被拒（`payment/internal/charge/refund.go:106`）；放行以訂單號冪等（重複呼叫回同一個 `ReleasedAt`，`payment/internal/charge/settle.go`）；退款金額上限由 payment 最終把關（`refund.go:117-123`）。
- 重試與錯誤：全由 River 記錄與退避（嘗試次數、錯誤、下次執行時間在 river job 列）；ordering 不另存。重試上限與退避曲線在步驟 10 沿 payment 送出移動 job 的 `finalAttempt` 寫法定稿。ordering 的三個 job 只呼叫 payment 的本地命令（payment 的 `CreatePaymentRefund`、`ReleaseOrderSettlement` 只寫列並排進佇列，不碰 Stripe；`payment/internal/charge/settle.go`），所以重試耗盡（River 標 discarded）只可能是程式或資料錯誤（例如訂單號找不到、金額超過可退上限），處理規則：discarded 時寫 error 等級結構化 log `ordering.job_discarded`（N11，告警機制延後到上線前），人工修正程式或資料後，以相同 args 重新入列（`request_key` 與訂單號冪等，重新入列不會重複退款或轉帳）。Stripe 端的失敗由 payment 自己的失敗列表與重試處理（ordering-b8 ADR D11），不經 ordering。discarded 告警：repo 現有程式只在 procurement 讀取 `JobStateDiscarded` 做對帳（`backend/internal/modules/procurement/internal/run/reconcile.go:50`），沒有通用的 River discarded 告警；步驟 4 建立共用的 discarded 寫 log（N11），之後每個 job 種類各驗一次 discarded 會寫出 `ordering.job_discarded`。
- 退款結果與「退款處理中」（UI 讀哪裡）：結果只向 payment 讀：以子實體 id 組出 `request_key` 後呼叫 `RefundsByRequestKeys`（`payment.go:516`，單筆用 `RefundByRequestKey`，`payment.go:512`），訂單層級的最新狀態用 `LatestRefundsByOrderNos`（`payment.go:520`）；狀態值是 `PaymentRefundStatus`：`RefundPending`、`RefundRefunding`、`RefundSucceeded`、`RefundFailed`、`RefundAnomaly`（`payment.go:447-455`）。訂單詳情與售後詳情的顯示由兩個來源推導：子實體處於會產生退款的結局（`cancellations` 且訂單已付款、`return_requests.status = 'received'`、`not_received_reports.status = 'approved'`）時，payment 查不到該 `request_key`（job 尚未執行或正在重試），或查到 `RefundPending`／`RefundRefunding`，顯示「退款處理中」；`RefundSucceeded` 顯示已退款與金額；`RefundFailed`／`RefundAnomaly` 顯示「退款失敗，已通知客服處理」。文字走 uitext 目錄，不在 client 寫死。
- `RefundChanged`（`payment/events.go:11`，帶 `RequestKey`，`payment/internal/model/charge.go:248`）：ordering 訂閱後不寫入任何表，只在終態（成功、失敗）時依 `RequestKey` 前綴還原來源，發布 `RefundFinalized` 給 crm 與 coupon MEMBER 投影（B7 D17）；沒有 `request_key` 前綴的退款（例如 `AutoRefundCompleted` 那種）略過。
- 讀取：付款側讀取 `PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台；退款結果的讀取見上方；`PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台。
- `AutoRefundCompleted`（`payment/events.go:13`）是「已取消訂單收到付款」的自動全額退款，ordering 只記錄，不重複入列退款 job。

## 7. 事件與訂閱

| 事件 | 方向 | 說明 |
|---|---|---|
| `OrderPlaced`、`OrderPaid`、`OrderShipped`、`OrderCompleted`、`OrderCancelled` | 發布（in-tx，`platform/events`） | 下游：notification、crm 投影、review（`OrderCompleted`）、coupon MEMBER 累計（`OrderCompleted`；全額退款排除沿用 B7 D17） |
| `ReturnRequested`、`ReturnApproved`、`ReturnRejected`、`ReturnShipped`、`ReturnReceiptConfirmed`（賣家確認或逾期視為收到，以 `auto` 欄區分，N9）、`ReturnLapsed`、`NotReceivedReported`、`NotReceivedApproved`、`NotReceivedRejected`、`AfterSaleWithdrawn` | 發布（in-tx） | 通知型別在步驟 11 開工時逐一裁決，建議：賣家可見的（申請、撤回、買家寄回）與買家可見的（同意、拒絕、確認收貨、逾期）都做 |
| `RefundFinalized` | 發布（在 `RefundChanged` handler 的 tx 內，無持久化） | 退款終態後，由 `request_key` 前綴還原來源（§6.4） |
| `payment.PaymentChanged`、`payment.RefundChanged`、`payment.AutoRefundCompleted` | 訂閱 | `PaymentChanged` 成功時轉 `paid`；`RefundChanged` 只用來發 `RefundFinalized`，不寫表 |
| 賣家停權、帳號刪除事件（`accountsuspension`、`accountdeletion`） | 訂閱 | 觸發系統取消（確切事件名在步驟 8 對照 `modules.go` 與各模組 CARRYOVER 後定） |
| 賣家工作區同步 | 發布 | 經 `notification.PublishSellerWorkspace`；B8a 到 B8b 之間不發售後轉移（invoice-retirement D5） |

## 8. 對外契約

### 8.1 Connect 服務

- 買家與賣家共用的資源用 `hawkr.ordering.v1alpha1.OrderingAppService`；後台用 `hawkr.admin.ordering.v1alpha1.OrderingAdminService`（`docs/conventions/api-design-guidelines-connect.md`）。身分由帳號解析，不收 client 傳的買家或店家；跨擁有者存取一律回 `not_found`；列表一律 keyset（`page_size`、`page_token`、`next_page_token`）。ID 是不透明字串。
- 方法表的「對應 inventory」欄列出對應的舊系統列（`檔:鍵`，鍵是 `rpc.csv` 的 method 或 `rest.csv` 的「METHOD path」，`aftersales/` 前綴表示 `inventory/aftersales/`）；沒有對應時在「新增理由」寫為什麼是新方法。這兩欄由 `check_inventory.py` 檢查。

| 服務 | 方法 | 呼叫者 | 對應 inventory | 新增理由 |
|---|---|---|---|---|
| `OrderingAppService` | `PreviewCheckout` | 買家 | `rpc.csv:CheckoutPreview`；`rest.csv:POST /api/v1/app/checkout/preview` | — |
| `OrderingAppService` | `ConfirmCheckout` | 買家 | `rpc.csv:CheckoutConfirm`；`rest.csv:POST /api/v1/app/checkout/confirm` | 改名：方法名動詞在前（API 規範），行為見 §4 |
| `OrderingAppService` | `ListOrders` | 買家 | `rpc.csv:GetMyOrders`；`rest.csv:GET /api/v1/app/orders` | — |
| `OrderingAppService` | `GetOrder` | 買家 | `rpc.csv:GetOrder`；`rest.csv:GET /api/v1/app/orders/{order_no}` | — |
| `OrderingAppService` | `GetOrderStatusCounts` | 買家 | `rpc.csv:GetMyOrderStatusCounts`；`rest.csv:GET /api/v1/app/orders/status_counts` | — |
| `OrderingAppService` | `CancelOrder` | 買家 | `rpc.csv:CancelOrder`；`rest.csv:POST /api/v1/app/orders/{order_no}/cancellations` | — |
| `OrderingAppService` | `ConfirmReceipt` | 買家 | `rpc.csv:ConfirmReceipt`；`rest.csv:POST /api/v1/app/orders/{order_no}/confirm_receipt` | — |
| `OrderingAppService` | `CreateReturnRequest` | 買家 | `aftersales/rpc.csv:CreateAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/after_sales` | — |
| `OrderingAppService` | `ReportNotReceived` | 買家 | `aftersales/rpc.csv:CreateAfterSaleCase` | Java 沒有「未收到」流程；D3、D6 新增 |
| `OrderingAppService` | `WithdrawAfterSale` | 買家 | `aftersales/rpc.csv:CancelAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/after_sales/{case_no}/cancel` | — |
| `OrderingAppService` | `ShipReturn` | 買家 | — | 買家自寄退貨後回填承運商與追蹤號：Java 的退貨物流由平台建單（已走不通，A-1、物流商退場），D6 的「7 天內寄回」需要這個動作 |
| `OrderingAppService` | `ListAfterSales` | 買家 | `aftersales/rpc.csv:GetMyAfterSaleCases`；`aftersales/rest.csv:GET /api/v1/app/after_sales` | — |
| `OrderingAppService` | `GetAfterSale` | 買家 | `aftersales/rpc.csv:GetAfterSaleCaseDetail`；`aftersales/rest.csv:GET /api/v1/app/after_sales/{case_no}` | — |
| `OrderingAppService` | `ListSellerOrders` | 賣家 | `rpc.csv:GetSellerOrders` | 買家與賣家分兩支方法，不再一條路徑兩種身分（`rest.csv:GET /api/v1/app/orders` 同列） |
| `OrderingAppService` | `GetSellerOrder` | 賣家 | `rpc.csv:GetSellerOrderDetail` | — |
| `OrderingAppService` | `GetSellerOrderStatusCounts` | 賣家 | `rpc.csv:GetSellerOrderStatusCounts` | — |
| `OrderingAppService` | `ShipOrder` | 賣家 | — | 出貨記錄由 ordering 擁有（計畫範圍、ADR 2026-11-15 fulfillment-seller-managed-shipping D1）；舊 Java 的出貨路徑隨 shipping-service 在 B3 刪除，沒有可對應的現存列 |
| `OrderingAppService` | `CancelSellerOrder` | 賣家 | `aftersales/rpc.csv:CancelShipment`；`rest.csv:POST /api/v1/app/orders/{order_no}/seller_cancellations` | — |
| `OrderingAppService` | `ListSellerAfterSales` | 賣家 | `aftersales/rpc.csv:GetSellerAfterSaleCases`；`aftersales/rest.csv:GET /api/v1/app/seller/after_sales` | — |
| `OrderingAppService` | `GetSellerAfterSale` | 賣家 | `aftersales/rpc.csv:GetSellerAfterSaleCaseDetail`；`aftersales/rest.csv:GET /api/v1/app/seller/after_sales/{case_no}` | — |
| `OrderingAppService` | `ApproveReturnRequest` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/seller/after_sales/{case_no}/resolve` | — |
| `OrderingAppService` | `RejectReturnRequest` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | — |
| `OrderingAppService` | `ConfirmReturnReceipt` | 賣家 | `aftersales/rpc.csv:ConfirmReturnReceipt`；`aftersales/rest.csv:POST /api/v1/app/seller/after_sales/{case_no}/confirm_receipt` | — |
| `OrderingAppService` | `ApproveNotReceivedReport` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | 「未收到」是新流程（D3、D6），Java 無對應 |
| `OrderingAppService` | `RejectNotReceivedReport` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | 同上 |
| `OrderingAdminService` | `SearchOrders` | 後台 | `rpc.csv:SearchOrders`；`rest.csv:GET /api/v1/admin/orders` | — |
| `OrderingAdminService` | `GetOrder` | 後台 | `rpc.csv:GetAdminOrderDetail`；`rest.csv:GET /api/v1/admin/orders/{order_no}` | 內含售後子實體與退款結果（讀 payment）的唯讀資料（N7） |

- 步驟 3b 結帳契約（`hawkr.ordering.v1alpha1.OrderingAppService`，`api/hawkr/ordering/v1alpha1/ordering.proto`）：handler 在 `internal/httpapi/ordering`，只做帳號與買家解析、UUID／Money／PostalAddress 欄位轉換、`StoreCards` 與 `CoverKey` 圖片組裝（D35）及 `rpc.WithFieldPaths` 欄位錯誤對映。

| 方法 | 冪等性 | 停權帳號 | 請求上限與契約重點 |
|---|---|---|---|
| `PreviewCheckout` | 不標（`IDEMPOTENCY_UNKNOWN`；沿用 POST 試算） | 可讀（`EffectRead`） | `items` 1–100（不可重複 SKU）、`quantity` 1–99、`destination` 必填、`store_selections` 0–100（`shipping_option_handle` 可空或 `"combined"`／正整數 `option_id`）、`voucher_id` 選填。支援多店，依 `store_id ASC` 回傳；`CheckoutItemPreview.image` 讀 live `CoverKey`（D35） |
| `ConfirmCheckout` | `IDEMPOTENT`（`checkouts` 冪等鍵＋`request_hash`） | 拒絕（`EffectWrite`） | `idempotency_key` 1–128 runes（不允許前後空白）、`items` 1–100、`quantity` 1–99、`receiver_name` 1–100 runes、`receiver_phone` 必填正規化台灣電話、`destination` 必填、`store_selections` 1–100（須涵蓋商品所屬全部店家，必填 `shipping_option_handle` 與 `expected_shipping_fee`；`buyer_note` <= 500 runes）、`voucher_id` 選填 |

- 其餘尚未實作的方法的冪等性、停權帳號可否呼叫、請求上限於對應步驟定稿。舊 `rpc.csv:19` 與 `rest.csv:10` 的 `CheckoutValidate` 由 `PreviewCheckout` 與 `ConfirmCheckout` 內建重算與價格比對取代，不另設獨立 RPC。
- 賣家方法需要的 seller 能力沿用舊 gateway 的 `CapOrderFulfill`（出貨、售後回應）與 `CapOrderContract`（取消）對應的 seller 模組能力宣告，步驟 8 對照。
- 後台沒有任何售後寫入方法（平台介入裁決不做，B9），也沒有獨立的售後列表與卡住單覆寫；後台訂單詳情內含售後子實體與退款、轉帳請求的唯讀資料（N7）。卡住的單由期限 job 推進（D6、N9）。

### 8.2 模組公開方法（Go，給其他模組）

| 服務 | 方法 | 呼叫者 | 對應 inventory | 新增理由 |
|---|---|---|---|---|
| `Module` | `PreviewCheckout` | httpapi（結帳預覽，步驟 3b–4 定稿） | `rpc.csv:CheckoutPreview` | — |
| `Module` | `ConfirmCheckout` | httpapi（送出結帳，步驟 3b–4 定稿） | `rpc.csv:CheckoutConfirm` | — |
| `Module` | `OrderForPayment` | payment（`PaymentOrders` port，`internal/app/payment_legacy.go` 雙軌優先讀 ordering，步驟 4 定稿） | `rpc.csv:GetOrderForPayment` | — |
| `Module` | `OnPaymentChanged` | `events.Bus`（`payment.PaymentChanged`，步驟 4 定稿） | — | 處理付款入帳轉 `PAID`、金額核對（D-3）、已付款冪等（D-4）與逾期取消後晚到付款自動退款（N10） |
| `Module` | `OnStoreSuspended` | `events.Bus`（`seller.StoreSuspended`，步驟 4 定稿） | `rpc.csv:CancelOrderInternal` | 入列 `ordering.cancel_store_pending_orders` 執行停權商店待付款群組原子取消 |
| `Module` | `CreateFromAcceptance` | procurement（接受報價同 tx） | `rpc.csv:CreateRfqOrder` | — |
| `Module` | `CancelBySystem` | seller 停權、accountdeletion、付款逾時 | `rpc.csv:CancelOrderInternal` | — |
| `Module` | `OrderParties` | crm、procurement | `rpc.csv:GetOrderForAfterSales` | 舊名帶 AfterSales，語意是「訂單雙方與狀態」；售後併入後只剩 in-process 讀取 |
| `Module` | `OrderForReview` | review | `rpc.csv:GetOrderForReview` | — |
| `Module` | `BuyerMerchantSummary` | coupon（MEMBER 資格） | `rpc.csv:GetBuyerMerchantSummary` | — |
| `Module` | `BuyerOrdersForSeller` | buyer（消費紀錄） | `rpc.csv:GetBuyerOrdersForSeller` | — |
| `Module` | `HasOrderBetween` | im | `rpc.csv:HasOrderBetween` | — |
| `Module` | `HasOpenOrders` | accountdeletion、accountsuspension | `rpc.csv:GetMyOrderStatusCounts` | 以「有無未結訂單」布林取代整組計數 |
| `Module` | `HasOpenStoreOrders` | seller（`seller.Orders` port） | `rpc.csv:GetSellerOrderStatusCounts` | 以「店家有無未結訂單」布林供賣家關店檢查 |
| `Module` | `SellerOrderStatusCounts` | internal/app（`seller_dashboard.go`） | `rpc.csv:GetSellerOrderStatusCounts` | 供賣家儀表板讀取各狀態計數 |
| `Module` | `OwnsOrder` | internal/legacy/paymentrelay（D32） | — | 步驟 3a／3c 判斷訂單是否屬新 ordering，使新流程付款／退款事件不轉送 Java（已於步驟 3a 定稿） |
| `Module` | `StoreOrderStats` | discovery | `rpc.csv:ListStoreOrderStats` | — |
| `Module` | `StorePeriodOrderStats` | seller 儀表板 | `rpc.csv:GetStorePeriodOrderStats` | — |
| `Module` | `SellerOrdersForDelegation` | delegation（代行營運唯讀） | `rpc.csv:GetSellerOrders`；`rpc.csv:GetSellerOrderDetail` | — |

- 這張表只列步驟 2 能由盤點確定的方法；簽章在步驟 3 起隨實作定稿。

## 9. D8 與未決題

### 9.1 D8：RFQ 成交訂單（已決，Will 2026-12-16）

ADR `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`。訂單帶 `source_kind`，`CHECK` 決定 `sku_id`、`checkout_id`、`quote_acceptance_id` 誰必填；明細存快照，`QUOTE` 明細存報價原數量（小數）、單位與整筆貨款含稅。扣庫存、還庫存與 `RecordSales` 只送 `CATALOG` 明細。`CreateFromAcceptance` 帶詢價修訂的收件地址快照、報價運費與處理天數；出貨期限 = 付款時間 + 處理天數（工作日，D6）。

### 9.2 D12：client 畫面流程

- 需要 Will 逐頁確認的是結帳送出後的付款頁、買家訂單詳情的售後入口、賣家訂單與售後的處理畫面。草擬原則：API 先以 §8 的方法面為準，畫面流程確認前不改 UI；確認結果可能改變的只有「買家取消入口是否包含已付款未出貨」與「賣家售後回應畫面的欄位」，不改模組規則。

## 10. 已定案的取捨（N1–N10）

N1–N10 全數定案並併入上文與計畫檔（`backend/docs/plans/2026-12-16-b8-ordering.md`）：N1 再申請（§2、§6.2）、N2 River 交易式入列金流（§2–§6.4）、N3 日曆檢查與告警（§5、§11）、N4 運送設定檔與處理天數（§2、§4）、N5 全額退款維持 `shipped`／0 元不開售後（§3）、N6 退貨輸入規則（§2、§6.2）、N7 後台唯讀（§8.1）、N8 未收到與確認收貨並行（§3、§6.3）、N9 逾期視為收到（§2、§6.2）、N10 付款 30 分鐘逾時與自動退款（§3–§4）。

## 11. 錯誤原因（草擬）

每個錯誤帶伺服器的 `LocalizedMessage`；跨擁有者回 `not_found`。

| reason | gRPC code | 情境 |
|---|---|---|
| `ORDER_STATUS_INVALID` | `failed_precondition` | 當前狀態不允許此操作（取消已出貨、確認收貨非已出貨等） |
| `CHECKOUT_PRICE_CHANGED` | `failed_precondition` | 預期商品單價、幣別、運費、運費幣別與現況不符，或所選寄送選項已無可用項目（結帳步驟 3b 定稿） |
| `INSUFFICIENT_STOCK` | `failed_precondition` | 既有共用原因；庫存不足且 > 0，帶 `metadata["availableQuantity"]`（步驟 3b 定稿） |
| `OUT_OF_STOCK` | `failed_precondition` | 既有共用原因；庫存 <= 0（步驟 3b 定稿） |
| `PRODUCT_NOT_PURCHASABLE` | `failed_precondition` | 既有共用原因；商品／SKU 已下架、停用或刪除（步驟 3b 定稿） |
| `DESTINATION_NOT_SERVED` | `failed_precondition` | 既有共用原因；賣家運送設定檔不涵蓋收件地址（步驟 3b 定稿） |
| `SHIPPING_FEE_NOT_CONFIGURED` | `failed_precondition` | 既有共用原因；賣家尚未設定預設運送設定檔（步驟 3b 定稿） |
| `CHECKOUT_VOUCHER_UNAVAILABLE` | `failed_precondition` | 非契約外失敗（例如未達門檻、非本人、與店家不符）導致券無法套用（步驟 3b 定稿） |
| `COUPON_*`（8 個既有契約原因） | `failed_precondition` / `not_found` | `CAMPAIGN_NOT_ACTIVE`、`OUTSIDE_WINDOW`、`NOT_ELIGIBLE`、`STORE_SUSPENDED`、`ISSUE_LIMIT_REACHED`、`QUOTA_EXCEEDED`、`STORE_NOT_FOUND`（`not_found`）、`STORE_NOT_PUBLIC` 原樣透傳（步驟 3b 定稿） |
| `IDEMPOTENCY_KEY_REUSED` | `failed_precondition` | 既有共用原因；同 `(buyer_id, idempotency_key)` 帶不同 `request_hash`（步驟 3b 定稿） |
| `AFTER_SALE_ALREADY_OPEN` | `failed_precondition` | 該訂單已有未結案退貨或未收到 |
| `AFTER_SALE_NOT_ALLOWED` | `failed_precondition` | 未出貨、已完成或應付 0 元的訂單不能申請售後（D5、N5） |
| `AFTER_SALE_EVIDENCE_LIMIT` | `invalid_argument` | 證據超過 3 張（N6） |
| `REFUND_SHORT_REASON_REQUIRED` | `invalid_argument` | 確認收貨退款少於全額未附原因 |
| `AFTER_SALE_STATUS_INVALID` | `failed_precondition` | 子實體狀態不允許此操作 |
| `REFUND_AMOUNT_EXCEEDED` | `invalid_argument` | 退款金額超過可退上限（帶上限） |
| `CANCEL_REASON_REQUIRED` | `invalid_argument` | 賣家取消未帶原因（D13） |
| `CHECKOUT_CALENDAR_NOT_COVERED` | `failed_precondition` | 營運日曆未涵蓋「現在＋付款期限＋賣家最長處理天數」，拒絕送出結帳（§5，N3，步驟 3b 定稿） |

## 12. 已知限制

- 本文為步驟 4 定稿版本（§1–§4、§6.4 `ordering.job_discarded`、§8.1 結帳、§8.2 3a／4 方法與 §11 結帳原因已定稿）；D12 定案前不改寫步驟 8／11 的售後與出貨畫面流程。
- 售後主線的通知型別、`ShipReturn` 的承運商清單、賣家能力名稱，在步驟 5、8、11 開工時裁決。
- B8a 到 B8b 之間本地沒有售後（invoice-retirement D5），賣家首頁售後計數回 0。
