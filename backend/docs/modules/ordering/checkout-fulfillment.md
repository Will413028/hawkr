# ordering 模組行為規格：結帳、完成與撥款

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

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

- 完成期限 `completion_due_at`（D5、D6，D38 修訂）：出貨時＝出貨＋`max(出貨起算 transit_days_max 個工作日後再加 7 日曆天, 出貨 + 14 日曆天)`（D39：`transit_days_max` 一律是工作日，與處理天數相同，用 `platform/bizcalendar`；其後的 7 天是消保法的日曆天解除權，不是工作日）；結帳的日曆涵蓋檢查延伸到「付款截止 + 處理天數 + 運送天數 + 7 天」，涵蓋不足時結帳回 `CHECKOUT_CALENDAR_NOT_COVERED`，出貨時才發現不足是程式錯誤（記 error、出貨失敗）；買家確認收貨時改成確認＋7 天；售後結案時改成 `max(原期限, 結案時間 + 3 天)`（買家撤回、賣家拒絕、逾期視為撤回都適用；「未收到」被拒絕時改為拒絕起算 7 天，D6）。三種事件都只寫時間點，job 只比對。
- 自動完成 job：以 `completion_due_at <= now()` 且沒有未結案售後取候選（keyset 分批），逐筆完成。D3 寫「先鎖訂單列」，但全域 `lockorder` 規定 catalog、coupon 排在 ordering 之前，鎖了訂單列再叫它們會違反；所以 tx 內先叫 `RecordSales`、`Redeem`／`Release`，再鎖訂單列重驗期限與無未結案售後（鎖順序的依據：ADR `docs/adr/2026-12-06-go-modular-monolith-consolidated.md` 沿用的 `platform/lockorder` 不變量）（鎖住之後的判斷與 D3 等價，因為建立售後也要先鎖訂單列）；重驗失敗回傳內部哨兵錯誤使整個 tx 回滾，該單留待下一輪。單筆失敗不擋同一輪其他訂單，錯誤合併回傳讓 River 重試。測試注入 clock，以期限的前一刻不動、後一刻完成且只轉帳一次驗證（仿 coupon 測試的模組 clock 注入，`backend/internal/modules/coupon/coupon_integration_test.go:122`）。
- 完成時：同 tx 以 River 交易式入列 `ordering.submit_transfer`（args：`order_no`），commit 後 job 呼叫 `ReleaseOrderSettlement(orderNo)`（`payment.go:447`），重試與耗盡處理見 §6.4；job 耗盡被丟棄時沒有 payment 以外的人會重送，所以有補送 sweep `ordering.resubmit_transfers`（每 10 分鐘）：取已完成、應付 > 0、完成超過 2 小時（避開還在重試的 job）、非全額退款（沒有時間上限，否則被丟棄超過上限的轉帳賣家永遠收不到款；查詢走 partial index `orders_status_completed_at`）的訂單，以 payment 的 `PaymentsByOrderNos` 讀 `payment_orders.released_at`，尚未放行的以同一個 `submit_transfer` args 重新入列（`UniqueByArgs`，不會重複）；payment 的讀取模型 `PaymentOrder` 為此多帶 `ReleasedAt`，沒有改資料表；payment 端的異常由 payment 處理（寫 error log，後台異常監控讀列上的狀態；沒有 `MoneyAnomaly`）。coupon `Redeem(orderNo)`（`coupon.go:229`）與 catalog `RecordSales(orderNo, [(product_id, 件數)])`（`catalog.go:461`，add-only）在完成 tx 內（D4：完成才計銷量，取消與全額退款不計；已全額退款的訂單改 `Release`，N5）。
- 工作日期限（N3）：用 `platform/bizcalendar.AddBusinessDays(from, n)`（`backend/internal/platform/bizcalendar/calendar.go:93`，年度未涵蓋時回 `ok=false`）。為免付款後才算不出，送出結帳時先檢查：以本次結帳各店 `handling_days` 的最大值 n，呼叫 `AddBusinessDays(now＋付款期限 30 分鐘, n)`；付款時間不會晚於建單後 30 分鐘，所以這與轉 `paid` 時的計算是同一個判斷，回 `ok=false` 即不涵蓋；不涵蓋就拒絕結帳，回 `failed_precondition`、reason `CHECKOUT_CALENDAR_NOT_COVERED`，此時尚未扣庫存與付款，拒絕沒有代價。因此轉 `paid` 時 `AddBusinessDays` 不應回 `ok=false`；萬一仍回 `ok=false`，視為程式錯誤，記 error 並讓這次處理失敗，不退回週一至週五近似，也不把期限欄存 NULL（D6：期限寫進列）；它不是預期的恢復路徑。
- 日曆匯入告警：新增每日 periodic job `ordering.calendar_coverage_check`，每天檢查 `Calendar.Coverage()`（`calendar.go:57`）是否涵蓋次年；從每年 12 月 1 日起，次年仍未涵蓋就每天以 error 等級告警（指標 `ordering_calendar_next_year_missing = 1`，N11：寫 error 等級結構化 log `ordering.calendar_next_year_missing`，告警機制延後到上線前）直到匯入。
