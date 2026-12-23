# ordering 模組行為規格：售後、事件與訂閱

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 6. 售後（取消、退貨、退款、未收到）

### 6.1 買家取消與賣家取消

- 買家（`CancelOrder`）：`pending_payment` 與未出貨的 `paid`，不需原因（N6），原因碼 `BUYER_REQUESTED`。待付款時同一 `checkout_id` 的待付款單一起取消，回應列出這次取消的訂單號；已付款時只取消該單。已付款的詢價訂單（`source = QUOTE`）拒絕，回 `QUOTE_ORDER_CANCEL_BY_SELLER_ONLY`；已出貨與已完成回 `ORDER_STATUS_INVALID`；別人的訂單回 `not_found`。
- 賣家（`CancelSellerOrder`）：只限自己店的未出貨 `paid`（含詢價訂單），原因碼 `SELLER_CANCELLED`；原因文字必填，去頭尾空白後 1–500 字，存 `cancellations.remark` 並顯示給買家。全額退款，沒有補償券（D13、D14）。待付款的訂單不在賣家清單內，回 `ORDER_STATUS_INVALID`。
- 兩者每張訂單寫一筆 `cancellations`，同 tx 完成訂單轉移、還庫存、還券、發 `OrderCancelled`，已付款且應付大於 0 的同 tx 入列 `ordering.submit_refund`（§6.4）。鎖序與逾期未出貨取消相同，三者共用同一段程式；與出貨、逾期取消、付款成功並行時只有一方成功。
- 重送：同一角色已取消的訂單回第一次的結果，不產生第二筆取消、退款或事件；被別的角色或系統取消的回 `ORDER_STATUS_INVALID`。
- 系統取消（`role = system`）只有賣家停權（取消該店待付款的結帳群組）、付款逾時與逾期未出貨，都由 job 執行。帳號刪除不取消訂單：`accountdeletion` 等未結訂單結束才完成。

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
  2. job 與 args：`ordering.submit_refund`：`order_no`、`amount`、`request_key`；`ordering.submit_transfer`：`order_no`（`UniqueByArgs`，重複入列同一單只留一筆；job 呼叫 `ReleaseOrderSettlement`，payment 端以訂單號冪等）；`ordering.close_payment`：`order_no`。
  3. `request_key` 取自觸發的子實體 id 加前綴：`cancel:<cancellations.id>`、`return:<return_requests.id>`、`notreceived:<not_received_reports.id>`。一個子實體最多一筆退款，所以鍵天然唯一。
  4. job 呼叫 `CreatePaymentRefund(ctx, RefundRequest{OrderNo, Amount, RequestKey, Auto: false})`；同鍵重送 payment 回既有那筆，同鍵不同金額被拒（`payment/internal/charge/refund.go:106`）；放行以訂單號冪等（重複呼叫回同一個 `ReleasedAt`，`payment/internal/charge/settle.go`）；退款金額上限由 payment 最終把關（`refund.go:117-123`）。
- 重試與錯誤：全由 River 記錄與退避（嘗試次數、錯誤、下次執行時間在 river job 列）；ordering 不另存。重試上限與退避曲線在步驟 10 沿 payment 送出移動 job 的 `finalAttempt` 寫法定稿。ordering 的三個 job 只呼叫 payment 的本地命令（payment 的 `CreatePaymentRefund`、`ReleaseOrderSettlement` 只寫列並排進佇列，不碰 Stripe；`payment/internal/charge/settle.go`），所以重試耗盡（River 標 discarded）只可能是程式或資料錯誤（例如訂單號找不到、金額超過可退上限），處理規則：discarded 時寫 error 等級結構化 log `ordering.job_discarded`（N11，告警機制延後到上線前），人工修正程式或資料後，以相同 args 重新入列（`request_key` 與訂單號冪等，重新入列不會重複退款或轉帳）。Stripe 端的失敗由 payment 自己的失敗列表與重試處理（ordering-b8 ADR D11），不經 ordering。discarded 告警：repo 現有程式只在 procurement 讀取 `JobStateDiscarded` 做對帳（`backend/internal/modules/procurement/internal/run/reconcile.go:50`），沒有通用的 River discarded 告警；步驟 4 建立共用的 discarded 寫 log（N11），之後每個 job 種類各驗一次 discarded 會寫出 `ordering.job_discarded`。
- 退款結果與「退款處理中」（UI 讀哪裡）：結果只向 payment 讀：以子實體 id 組出 `request_key` 後呼叫 `RefundsByRequestKeys`（`payment.go:516`，單筆用 `RefundByRequestKey`，`payment.go:512`），訂單層級的最新狀態用 `LatestRefundsByOrderNos`（`payment.go:520`）；狀態值是 `PaymentRefundStatus`：`RefundPending`、`RefundRefunding`、`RefundSucceeded`、`RefundFailed`、`RefundAnomaly`（`payment.go:447-455`）。訂單詳情與售後詳情的顯示由兩個來源推導：子實體處於會產生退款的結局（`cancellations` 且訂單已付款、`return_requests.status = 'received'`、`not_received_reports.status = 'approved'`）時，payment 查不到該 `request_key`（job 尚未執行或正在重試），或查到 `RefundPending`／`RefundRefunding`，顯示「退款處理中」；`RefundSucceeded` 顯示已退款與金額；`RefundFailed`／`RefundAnomaly` 顯示「退款未完成，請聯絡客服」。文字走 uitext 目錄，不在 client 寫死。這個推導只在 ordering 的 `OrderRefunds` 一處：買家與賣家的訂單列表與詳情回應帶 `refund`（狀態 `OrderRefundState` 與金額），一頁訂單只呼叫一次 `RefundsByRequestKeys`；沒有會產生退款的結局（含應付 0 元）就不帶 `refund`。
  - 付款後取消（`paid_at` 有值）：鍵是 `cancel:<cancellations.id>`。
  - 取消後付款才到帳（`paid_at` 是空的）：用 `PaymentsByOrderNos` 批次讀付款；有成功付款時鍵是 `late_pay:<payment_id>:<order_no>`，退款還查不到是「處理中」，金額取這張單在該付款的金額。付款已不是成功狀態時，只有查得到該鍵的退款才帶 `refund`。沒有付款的取消單不帶 `refund`。付款金額與訂單不符時不會自動退款（記 `ordering.payment_amount_mismatch` 錯誤，由人工處理），這張單取消後顯示「處理中」，直到人工處理完。
  - 查得到退款時金額一律取退款記錄的金額。步驟 11 的退貨與未收到用同一套推導，只提供自己的鍵與金額。
- `RefundChanged`（`payment/events.go:11`，帶 `RequestKey`，`payment/internal/model/charge.go:248`）：ordering 訂閱後不寫入任何表，只在終態（成功、失敗）時依 `RequestKey` 前綴還原來源，發布 `RefundFinalized` 給 crm 與 coupon MEMBER 投影（B7 D17）；沒有 `request_key` 前綴的退款（例如 `AutoRefundCompleted` 那種）略過。
- 讀取：付款側讀取 `PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台；退款結果的讀取見上方；`PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台。
- `AutoRefundCompleted`（`payment/events.go:13`）是「已取消訂單收到付款」的自動全額退款，ordering 只記錄，不重複入列退款 job。

## 7. 事件與訂閱

| 事件 | 方向 | 說明 |
|---|---|---|
| `OrderPlaced`、`OrderPaid`、`OrderShipped`、`OrderReceiptConfirmed`、`OrderCompleted`、`OrderCancelled` | 發布（in-tx，`platform/events`） | 下游：notification、crm 投影、review（`OrderCompleted`）、coupon MEMBER 累計（`OrderCompleted`；全額退款排除沿用 B7 D17） |
| `CheckoutPaid{CheckoutID, BuyerID, Currency, OrderIDs, OrderNos, PayableTotal, PaidAt}` | 發布（in-tx） | 一次結帳群組「整組成立」時發布一次，供 notification 發買家一則成立通知。成立的定義：同一 `checkout_id` 下沒有任何 `pending_payment` 的訂單，且至少有一張未取消的訂單；已取消的子單不計入、也不出現在 `OrderIDs`；整組都取消則不發。發布時機是訂單轉 `paid`（含 0 元成立）或群組內待付款單被取消（逾時、停權、群組取消）的同一個 tx：先鎖 `checkouts` 列，再重新計算群組，所以最後兩張單同時付款時只會有一個 tx 看到整組成立。QUOTE 單沒有 `checkout_id`，不發。群組中一張單先因 0 元成立、其餘待付款單之後被取消時，取消的 tx 內重算後整組成立，照常發布一次 |
| `OrderHandlingDueSoon{OrderID, OrderNo, StoreID, HandlingDueAt, WarnAt}` | 發布（in-tx） | 出貨期限前一個營業日結束時（`model.HandlingWarningAt`：由儲存的 `handling_due_at` 反推，取期限當天之前最近一個營業日的結束，必晚於 `paid_at` 且早於 `handling_due_at`；付款後才新增的假日不會讓預警被跳過）仍未出貨的 `paid` 訂單，每分鐘的 `ordering.warn_handling_due` 掃描發布一次。冪等靠 `orders.handling_warned_at`：tx 內守衛式 UPDATE 影響一列才發布，與 job 觸發時間無關 |
| `OrderCancelled` 新增欄位 | 發布 | `GroupOrderNos`（同一結帳群組的所有訂單編號，排序，無群組時只有自己）與 `SuspensionEventID`（停權取消時為 `seller.StoreSuspended.EventID`，`CancelStorePendingOrdersArgs.suspension_event_id` 帶入） |
| 賣家工作區 | 埠 | 訂單進入或離開賣家訂單清單的轉移（0 元成立、付款成立、出貨、確認收貨、逾期取消、完成）在同 tx 呼叫 `model.SellerWorkspace.SellerOrdersChanged(storeID)`，由 `internal/app` 的 `sellerWorkspace` 轉為 `notification.PublishSellerWorkspace(SellerOrderChanged)`；ordering 不 import notification。待付款的建立與取消不在賣家清單內，不呼叫 |
| `ReturnRequested`、`ReturnApproved`、`ReturnRejected`、`ReturnShipped`、`ReturnReceiptConfirmed`（賣家確認或逾期視為收到，以 `auto` 欄區分，N9）、`ReturnLapsed`、`NotReceivedReported`、`NotReceivedApproved`、`NotReceivedRejected`、`AfterSaleWithdrawn` | 發布（in-tx） | 通知型別在步驟 11 開工時逐一裁決，建議：賣家可見的（申請、撤回、買家寄回）與買家可見的（同意、拒絕、確認收貨、逾期）都做 |
| `RefundFinalized` | 發布（在 `RefundChanged` handler 的 tx 內，無持久化） | 退款終態後，由 `request_key` 前綴還原來源（§6.4） |
| `payment.PaymentChanged`、`payment.RefundChanged`、`payment.AutoRefundCompleted` | 訂閱 | `PaymentChanged` 成功時轉 `paid`；`RefundChanged` 只用來發 `RefundFinalized`，不寫表 |
| `seller.StoreSuspended` | 訂閱 | 入列 `ordering.cancel_store_pending_orders`，原子取消該店待付款的結帳群組 |
| 賣家工作區同步 | 發布 | 經 `notification.PublishSellerWorkspace`；B8a 到 B8b 之間不發售後轉移（invoice-retirement D5） |
