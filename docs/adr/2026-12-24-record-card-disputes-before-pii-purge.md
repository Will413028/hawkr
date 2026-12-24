# 先記錄信用卡爭議狀態，再做訂單個資到期清除

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-24）；補充 `2026-12-22-order-recipient-pii-reveal-reason-masking-retention.md` 決策 3，180 天不變 |
| 領域 | fulfillment |
| 日期 | 2026-12-24 |
| 影響範圍 | `backend/internal/modules/payment`、`backend/internal/platform/stripe`、`backend/internal/modules/ordering` |

## 脈絡

訂單個資在結束 180 天後清除，條件之一是沒有未結案的付款爭議。後端只處理 Stripe 的 payment_intent、refund 與 charge 事件，沒有記錄爭議，這個條件沒有資料可查。

約束：
- 清除無法復原（inherited：收件個資 ADR，仍成立）。
- Stripe 把收件地址列為實體商品爭議的建議證據（external：Stripe 文件）。
- 爭議一般在 120 天內提出，例外最長約為原始交易日起 540 天（external：Stripe 文章；未核對卡組織規則原文）。

## 選項

- 先記錄爭議狀態，再做清除：多一個步驟，爭議期間自動暫停清除，之後處理爭議也要用這份資料。
- 清除先不看爭議：比較快，但爭議進行中可能清掉舉證要用的地址。
- 個資改留到付款後 540 天：涵蓋例外上限，但所有買家的個資約多留一年，也仍看不到進行中的爭議。

## 決策

1. payment 模組接收 Stripe 的爭議事件並保存狀態，ordering 清除前向它查詢；未結束的爭議擋住清除，爭議結束時間計入 180 天的起算點。
2. 保存期限維持 180 天。接受超過 180 天才提出的爭議無法再提供收件地址；物流商與追蹤號保留。

## 理由

不可復原的動作要有真實資料支持它的條件。一般期限的爭議落在 180 天內，為少數例外延長所有人的保存期不符合減少持有個資的目的。

## 預期結果

- 有未結束爭議的訂單不會被清除個資。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 11f 與 11a。

## 撤銷條件

- 核對卡組織規則後，一般實體商品的爭議期長於 180 天：重新決定期限。

## 相關

- Stripe 爭議流程：https://docs.stripe.com/disputes/how-disputes-work
- Stripe 舉證項目：https://docs.stripe.com/disputes/categories
- Stripe 爭議期限說明：https://stripe.com/en-ca/resources/more/chargeback-time-limits-in-the-uk
