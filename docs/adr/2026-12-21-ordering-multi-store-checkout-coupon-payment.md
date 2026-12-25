# 多店一次結帳：優惠券群組鎖、未付款整組取消、多單付款契約與重複付款邊界

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-21） |
| 領域 | fulfillment |
| 日期 | 2026-12-21 |
| 影響範圍 | `backend/internal/modules/{ordering,coupon,payment}`、`api/hawkr/{payment,admin/coupon}`、`backend/internal/httpapi/{ordering,payment,coupon}`、`backend/internal/app`、`website/lib/payments`、`admin/src/app/admin/coupons` |
| 相關 | `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）；`docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`（N10、N11）；修訂 `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md` D14 與 Followup；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md`（D37、步驟 4） |

## 脈絡

B8 步驟 4 開工盤點觸發計畫兩項停止條件：`coupon` 群組鎖需擴充資料表、`payment` 的 `CloseOrderPayment` 在 N>1 時與現有模型衝突。同時對現有程式做前提與重工盤點：
- 系統未上線，`api/` 的 `v1alpha1` 無舊契約相容約束。
- `payment` 訂單查詢雙軌接線（`internal/app/payment_legacy.go` 與 `app.go` 延後綁定，3 檔約 45 行）與 `internal/legacy/couponserver`（2 檔約 30 行）屬在步驟 9 隨 Java 退場收回或刪除的過渡程式：受制於尚未完成的前置步驟 5–7 與未獲核准的 D12（client 畫面流程），步驟 9 前不能刪 Java `order-service`（REAL）。
- website 結帳頁內嵌 Stripe deferred intent 畫面因 D12 未決留待步驟 8（REAL）；步驟 4 僅更新既有 `PaymentAppService` 呼叫端，不改 UI 版面。
- external：Stripe 單一 `PaymentIntent` 只有一個總額，無法在金流端只取消 N 家店中的 1 家並沿用原 PaymentIntent 付剩餘 N-1 店。

業界基準：多店合併結帳由券模組擁有群組鎖與子單關聯表，平台券以最大餘數法按小計比例分攤至各店、任一子單完成即核銷（全部釋放才退券）；未付款合併支付單在任一店失效時整體作廢並關閉 PaymentIntent；前端以兩段式 deferred intent 先建單再建多單付款。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| Q1 跨店優惠券鎖定與分攤 | **A `coupon` 新增 `voucher_orders` 子表與 `lock_key`，由 `coupon` 統一計算資格、比例分攤（`store_id ASC`）與子單 `Redeem`/`Release` 狀態機** | 多一次 `coupon` migration／sqlc 與 `AdminVoucher.order_nos` 同步 | ✓ |
| | B 不改 `coupon` 表，將 `checkout:<uuid>` 塞進 `order_no`，由 `ordering` 跨店鎖兄弟單推導 | `order_no` 語意失真且把內部鍵外洩到後台；鎖競爭擴大 | ✗ |
| Q2 未付款 1/N 取消 | **A 付款前結帳群組原子取消：取消同 `checkout_id` 全部 `PENDING_PAYMENT` 子單並關閉整筆 `PaymentIntent`；混合 0 元 `PAID`（D10）不動** | 30 分鐘窗口內若其中一店遭停權，買家需回購物車重結其餘店 | ✓ |
| | B 保留剩餘 N-1 張待付款，改 `payment.payment_orders` 1:1 唯一約束 | 打破 `payment` 全模組不變量；平台券門檻與分攤失真 | ✗ |
| Q3 多店付款契約 | **A 維持兩段式，`PaymentAppService` 改收 `repeated order_nos`（上限 100）並回傳 `repeated order_nos`** | 多一次 client→server RTT；0 元與非 0 元混合時由 client 過濾 | ✓ |
| | B `ConfirmCheckout` commit 後直接建 PaymentIntent | 建單冪等與外部 I/O 逾時糾纏，且重試仍需多單 `CreatePayment` | ✗ |

## 決定

- **Q1（選 A）**：
  - `coupon.coupon_vouchers.order_no` 改為 `lock_key TEXT`（`UNIQUE WHERE lock_key IS NOT NULL`），新增 `coupon.voucher_orders (lock_key, voucher_id, order_no, store_id, discount_amount, status)`（`PRIMARY KEY (lock_key, order_no)`、`UNIQUE (order_no) WHERE status IN ('LOCKED','REDEEMED')`）。
  - 平台券以全部參與店小計總和檢核門檻並依小計比例以最大餘數法分攤（同餘數依 `store_id ASC`），所有參與店（含四捨五入為 0 元者）皆寫入 `voucher_orders`；店家券只寫入該店訂單。
  - `Redeem(orderNo)`／`Release(orderNo)` 先鎖 `coupon_vouchers` 且限定作用於 `vo.lock_key = v.lock_key`（忽略已 `RELEASED` 或舊 `lock_key`）：任一子單 `REDEEMED` 即核銷券，全部子單皆 `RELEASED` 才退券。`VoidVoucher` 作廢 `LOCKED` 券時清除 `lock_key` 並把該 `lock_key` 的 `LOCKED` 子列標為 `RELEASED`。
  - `AdminVoucher.order_no` 改為 `repeated string order_nos`；`ListMyVouchers.Checkout` 多店篩選延後至步驟 8。修訂 Payment ADR D14 的「由 ordering 分攤」改為 `coupon` 擁有。
- **Q2（選 A）**：付款逾時、賣家停權（`seller.StoreSuspended` 入列 `ordering.cancel_store_pending_orders`）或買家未付款取消時，對同 `checkout_id` 全部 `PENDING_PAYMENT` 子單原子取消（先於 tx 外讀候選與明細，tx 內嚴格依 `lockorder` 升序 `catalog.RestoreStock` → `coupon.Release` → 條件更新 `orders` → 寫 `cancellations` 並入列 `ordering.close_payment`），連帶兄弟單原因碼記 `CHECKOUT_GROUP_CANCELLED`。混合 0 元 `PAID` 單（D10）維持 `PAID` 且券不退還。`payment` schema 與 `CloseForOrder` 不改；修訂 Payment ADR Followup 的「`CloseForOrder` 在 N>1 時只關一張」。
- **Q3（選 A）**：`api/hawkr/payment/v1alpha1/payment.proto` 的 `CreatePaymentRequest` 與 `Payment` 改 `repeated string order_nos = 1`（上限 100，`charge.normalizeOrderNos` 同步守門）；更新既有 `website/lib/payments` 與 `httpapi/payment`，內嵌結帳 UI 留步驟 8。
- **Q4（D-3／D-4 確認）**：`OnPaymentChanged(SUCCEEDED)` 同 tx 逐張處理 `evt.Orders`：`PENDING_PAYMENT` 比對 `po.Amount == order.PayableAmount && po.Currency == order.Currency`（D-3，不符不轉 `PAID` 並記 error log）；`PAID`/`SHIPPED`/`COMPLETED` 冪等略過不退款（D-4 跨付款重複由 `payment_orders_order` 唯一索引與 `payment` `excess_paid_at` 保護）；`CANCELLED`（N10）同 tx 入列 `ordering.submit_refund`（`Auto: true`，`Amount: po.Amount`）退回實付金額。

## 理由

- Q1：券模組自己持有子單關聯表與 `lock_key`，才能在單張訂單各自完成／取消／作廢與券退還後重鎖的並發／重放情境下守住狀態機，避免 `ordering` 跨店鎖全組兄弟單。
- Q2：Stripe 單一 PaymentIntent 無法部分作廢，強行拆單會破壞 `payment` 1:1 不變量且無法重算跨店平台券門檻；付款前原子作廢使付款前群組保持一致、付款後各店完全獨立。
- Q3：不讓外部 Stripe I/O 混入結帳建單交易，並讓結帳、重試付款與付款頁共用單一多單契約。

## 預期結果

- 兩店結帳的平台券分攤加總等於總折扣；混合 0 元單與待付款單時只取消待付款單且券不退還；賣家停權與逾時取消通過 `lockorder` 檢查。
- 步驟 8 將依此契約接上 website 多店結帳內嵌 Payment Element 與多店 `ListMyVouchers.Checkout`。

## 撤銷條件

- 產品決定多店結帳禁用優惠券：可收回 `coupon.voucher_orders`。
- 產品明確要求未付款多店單必須允許只取消其中一家且其餘店保留原折扣繼續付款：重開 Q2 選項 B 改造 `payment`。
- 若實測行動端結帳多一次 RTT 顯著損耗轉換率：於 `v1` 凍結前評估組合入口。

## Followup

- 步驟 8（D12 確認後）：website 結帳頁實作多店內嵌 Stripe deferred intent 與擴充 `ListMyVouchers.Checkout`。
- 步驟 9：隨 Java 退場刪除 `internal/legacy/couponserver` 與 `internal/app/payment_legacy.go` 的舊服務分支。
