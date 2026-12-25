# ordering 模組行為規格：模組內部不變量與守門測試

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 13. 模組內部不變量與守門測試

下列各條原先寫在 `backend/internal/modules/ordering/AGENTS.md` 的「不變量」，為控制該檔大小搬到這裡；`AGENTS.md` 保留一行摘要。

- `ConfirmCheckout` 遵循全域 `lockorder`（先 `INSERT checkouts ... ON CONFLICT DO NOTHING`；確認新請求後依序 `buyer.LockActive` → `catalog.DeductStock` → tx 內 `reverifyStoreInTx`（不重檢庫存量、僅檢查上架與價格）→ `cart.RemovePurchased` → `coupon.Lock` → `db.InSavepoint` 寫 `orders`／`order_shipping_profiles`／`order_items` → 同 tx 發 `OrderPlaced`）。
- 同一訂單同時至多一筆未結案退貨（`return_requests_open_order` partial UNIQUE index）與至多一筆未結案未收到回報（`not_received_reports_open_order` partial UNIQUE index）；`after_sale_evidence` 透過 `after_sale_evidence_target_check` 互斥指向退貨或未收到之一；賣家取消必填原因（`cancellations_seller_reason_check`）、賣家拒絕售後必填原因。
- `ordering.calendar_coverage_check`（24 小時週期、`UniqueOpts{ByPeriod: 24 * time.Hour}`）依 `twtime.Day(Now())` 判斷：僅在每年 12 月 1 日起檢查 `bizcalendar.Calendar.Covers(year + 1)`，未涵蓋時寫入含 `ordering.calendar_next_year_missing`、`next_year` 與 `ordering_calendar_next_year_missing: 1` 的 `slog.Error`（`TestCheckCoverageAlertsFromDecemberFirstWhenNextYearMissing`、`TestRiverAcceptsInsertOpts`）。
- `ordering.warn_handling_due`（每分鐘）：對 `paid`、`handling_warned_at` 為空、`handling_due_at` 在未來的訂單，以 `model.HandlingWarningAt` 由儲存的 `handling_due_at` 反推預警時間（期限當天之前最近一個營業日的結束），到時在每張單自己的 tx 內守衛式 UPDATE `handling_warned_at` 並發布 `OrderHandlingDueSoon`；已出貨或已取消的訂單不再是候選。`handling_warned_at` 是只寫一次的標記，重跑不重發。
- 出貨與完成的 tx 內順序遵循 `lockorder`（ordering 排在 catalog、coupon 之後）：完成 tx 先叫 `catalog.RecordSales`、`coupon.Redeem`／`Release`，再鎖訂單列重驗期限、無未結案售後與全額退款判斷，任一不符以哨兵錯誤回滾；逾期未出貨取消先 `RestoreStock`、`coupon.Release`，再條件更新訂單（`TestStep5aCompleteOrderRechecksDeadlineAndOpenAfterSaleUnderLockAndRollsBack`）。
- 完成期限＝出貨＋`max(出貨起算 transit_days_max 個工作日（bizcalendar）+ 7 日曆天, 出貨 + 14 日曆天)`（D39；結帳的日曆涵蓋檢查延伸到這個期限，`model.CompletionCovered`），確認收貨改為確認＋7 天（`model.CompletionDueAfterShipment`、`CompletionDueAfterReceipt`）；`order_shipping_profiles` 的運送天數 CHECK 與 seller 對齊（`transit_days_min >= 1`、`transit_days_max <= 90`）。
- 處理期限 `handling_due_at` 與運送期限都是「第 N 個工作日結束」＝隔天台北時間 00:00（`model.BusinessDayEnd`），寫入與比較只用這個定義。守門：`TestBusinessDayEndIsTheNextTaipeiMidnight`、`TestStep5aCancelOverdueUnshippedBoundaryRestoresStockAndVoucherAndEnqueuesFullRefund`。
- 全額退款判斷用已收貨退貨的 `refund_amount` 加總（`IsOrderFullyRefunded`）；`submit_transfer` 被丟棄後由 `ordering.resubmit_transfers` 補送。守門：`TestStep5aTwoPartialRefundsSummingToPayableCountAsFullyRefunded`、`TestStep5aResubmitSweepRequeuesCompletedUnreleasedTransfersAfterDiscard`。
- `ordering.sync_recipient_visibility`（5 分鐘週期、啟動時執行，同參數唯一）：依結清狀態寫入或清掉停用買家訂單的 `recipient_hidden_at`，見 §2.1。
- `ordering.purge_personal_data`（24 小時週期、啟動時執行，同參數唯一）：條件與清除範圍見 §2.1。清除 tx 先釋放售後資產（media 鎖序在前），再鎖 `checkouts` 列與訂單列；鎖後重驗條件並確認沒有殘留資產。
