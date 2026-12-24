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

- 現在 `ordering/internal/lifecycle/lifecycle.go` 的 `OnPaymentChanged` 對不符只寫 log 後略過，對找不到的訂單直接略過；錢已收、訂單仍待付款，沒有人會被提醒。
- 正常流程到不了：付款列的金額來自訂單，付款建立後訂單內容變動會被 `sameTerms` 擋下。所以它是防護，不是流程。
- 做法：兩種情況都由 `ordering` 在同一個交易往下叫 `payment` 把付款標成 `ANOMALY`，出現在既有的後台清單。這時付款列已由 `payment` 鎖住，方向是由上往下，不倒退。
- 開工時要確認：已成功的付款能不能轉成 `ANOMALY`，以及人工結案後的出口。

## 停止條件

計畫列的兩個停止條件都沒有觸發：A 不改 `payment` 的資料模型；正常流程到不了金額不符。
