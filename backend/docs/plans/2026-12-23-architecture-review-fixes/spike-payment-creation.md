# 步驟 8 調查：付款建立為什麼回頭問 ordering

2026-12-24，程式 `a90828743`。全部是讀程式推得，未執行。路徑省略 `backend/`。

## 事實

- `payment` 呼叫上層的 `OrderForPayment` 只有一處：`internal/modules/payment/internal/charge/service.go` 的 `CreatePayment`，用來取買家、店家、金額、幣別、能不能付款與說明文字。呼叫在交易外。
- 原因是入口的形狀：`internal/httpapi/payment/app.go` 只把訂單編號交給 `payment`，`payment` 沒有訂單資料，只能往上問。
- `CreatePayment` 的正式呼叫者只有這個入口。`ordering` 本來就依賴 `payment`（退款、關閉付款、放行撥款）。
- 建單（結帳、接受報價）時不建立付款；付款列在買家按付款時才建立，金額那時已固定在訂單上。
- `payment_orders.payment_id` 是 NOT NULL 外鍵，應收列不能先於付款列存在。下面的 A 不需要它先存在。

## 做法

| 選項 | 改動 | 取捨 |
|---|---|---|
| A 入口改叫 `ordering`，由它核對自己的訂單，再把金額交給 `payment`（建議） | `ordering` 新增一個方法；`payment.CreatePayment` 改收訂單內容；刪掉 port 與 `internal/app/payment_orders.go` | 不改資料表、不改對外 API；呼叫方向變成由上往下 |
| B 建單的交易裡就寫應收列 | `payment_orders.payment_id` 改成可空，兩個建單入口都往下寫 | 每張沒付款的訂單都留下付款資料，還要處理多店合併付款的重新分組；沒有換到 A 沒有的好處 |
| C 由 `internal/httpapi` 讀訂單再交給 `payment` | 不增加模組方法 | 「能不能付款」的業務判斷落在傳輸層 |

A 的依據：Stripe 的付款物件由呼叫端帶金額建立，付款服務不回頭查訂單（<https://docs.stripe.com/api/payment_intents/create>）。

## 金額或幣別不符

決定（Will 2026-12-24）：付款成功但某張訂單的金額或幣別與訂單不符，或找不到訂單時，只對那一張自動全額退款（退付款列上這張訂單的金額），同一筆付款的其他訂單照常成立。

- `OnPaymentChanged` 入列和「取消後才到帳」相同的 `ordering.submit_refund`（同一把 `late_pay:<payment_id>:<order_no>` 鍵、`Auto: true`），並記 `ordering.payment_amount_mismatch` 或 `ordering.payment_order_missing` 錯誤。
- 不符的訂單不在同一個 transaction 取消（還庫存要鎖 catalog，違反鎖順序），由付款逾時 job 取消；完成程序遇到遺失的退款 job 一律補送。查無訂單沒有訂單列可推導，不在完成程序內。
- 正常流程到不了：付款列的金額來自訂單，付款建立後訂單內容變動會被 `sameTerms` 擋下。所以它是防護，不是流程。
- 原做法「把付款標成 `ANOMALY` 進後台清單」不採用：`ANOMALY` 是整筆付款的狀態，一筆付款含多家店時會連累其他訂單；而且已有外部編號的付款不能人工結案。

## 停止條件

計畫列的兩個停止條件都沒有觸發：A 不改 `payment` 的資料模型；正常流程到不了金額不符。
