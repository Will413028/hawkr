# 訂單個資清除涵蓋售後內容；AI 助理對話另訂保存期

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-24）；補充 `2026-12-22-order-recipient-pii-reveal-reason-masking-retention.md` 決策 3，期限與條件不變 |
| 領域 | fulfillment |
| 日期 | 2026-12-24 |
| 影響範圍 | `backend/internal/modules/ordering`、`backend/internal/modules/payment`、`backend/internal/modules/procurement`、`backend/internal/modules/assistant`、`api/hawkr/ordering`、`api/hawkr/admin/ordering`、website 與 admin 的訂單畫面 |

## 脈絡

原決策只列訂單上的收件欄位。盤點後，買家個資還在三個地方：售後說明與照片、能比對出地址的雜湊值、AI 助理的對話。

約束：
- 清除無法復原（inherited：收件個資 ADR，仍成立）。
- 退款還沒完成時可能要人工聯絡買家（inherited：退款流程，仍成立）。
- 助理對話目前沒有任何刪除路徑（讀程式確認；姓名是否確實寫進對話紀錄為推論，未實測）。

## 選項

**售後內容**
- 到期一起清除買家寫的說明、售後照片、退貨單、退貨地址與雜湊值，保留結果、金額與賣家填的理由。
- 只清收件欄位：改動較小，但照片與說明無限期留存。

**助理對話**
- 先讓助理拿不到收件人姓名，對話的保存期與刪帳號時的刪除另開一步。
- 全部併進訂單清除：同一步牽動太多模組，而且對話的個資不只來自訂單。
- 不處理。

## 決策

1. 訂單個資到期清除時，同時清除買家寫的售後說明、售後照片與退貨單、退貨地址，以及含收件資料的請求雜湊值。售後結果、金額、賣家填的理由、物流商與追蹤號保留。
2. 退款只有成功才算結案；失敗、異常或還沒送出的退款都擋住清除。
3. 助理查訂單不再取得收件人姓名。助理對話的保存期與刪帳號時刪除另開一步，上線前必做。

## 理由

售後照片與說明和收件欄位一樣能識別買家，清除目的相同（業界參考：Shopify 清除姓名、地址等個人資料，保留商品、時間與金額；它沒有提到售後照片，這裡是同一原則的延伸）。失敗的退款不擋清除，會在還要補退款時失去聯絡資料，而清除無法復原。

## 預期結果

- 清除後的訂單與售後沒有可識別買家的欄位、照片或雜湊值。
- 助理的訂單工具回應沒有收件人姓名。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 11a 與 11h。
- 失敗的退款目前沒有結案動作，這些訂單的個資會留到該動作完成；決定簡報在 `backend/docs/plans/2026-12-23-architecture-review-fixes/failed-refund-brief.md`。

## 撤銷條件

- 售後爭議需要在 180 天後舉證：重新決定照片的保存期。

## 相關

- Shopify 客戶資料刪除：https://help.shopify.com/en/manual/privacy-and-security/privacy/processing-customer-data-requests
