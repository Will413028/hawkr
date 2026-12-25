# ordering 模組行為規格：售後、事件與訂閱

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 6. 售後（取消、退貨、退款、未收到）

### 6.1 買家取消與賣家取消

- 買家（`CancelOrder`）：`pending_payment` 與未出貨的 `paid`，不需原因（N6），原因碼 `BUYER_REQUESTED`。待付款時同一 `checkout_id` 的待付款單一起取消，回應列出這次取消的訂單號；已付款時只取消該單。已付款的詢價訂單（`source = QUOTE`）拒絕，回 `QUOTE_ORDER_CANCEL_BY_SELLER_ONLY`；已出貨與已完成回 `ORDER_STATUS_INVALID`；別人的訂單回 `not_found`。
- 賣家（`CancelSellerOrder`）：只限自己店的未出貨 `paid`（含詢價訂單），原因碼 `SELLER_CANCELLED`；原因文字必填，去頭尾空白後 1–500 字，存 `cancellations.remark` 並顯示給買家。全額退款，沒有補償券（D13、D14）。待付款的訂單不在賣家清單內，回 `ORDER_STATUS_INVALID`。
- 兩者每張訂單寫一筆 `cancellations`，同 tx 完成訂單轉移、還庫存、還券、發 `OrderCancelled`，已付款且應付大於 0 的同 tx 入列 `ordering.submit_refund`（§6.4）。鎖序與逾期未出貨取消相同，三者共用同一段程式；與出貨、逾期取消、付款成功並行時只有一方成功。
- 重送：同一角色已取消的訂單回第一次的結果，不產生第二筆取消、退款或事件；被別的角色或系統取消的回 `ORDER_STATUS_INVALID`。
- 系統取消（`role = system`）只有賣家停權（取消該店待付款的結帳群組）、付款逾時、逾期未出貨與終止處分取消未出貨，都由 job 執行。終止取消（`CancelTerminatedStoreOrder`，原因 `STORE_TERMINATED`，買家看到「賣家已停權」）由 offboarding 推進關閉中的店家時逐筆呼叫，只取消已付款未出貨的訂單並排入全額退款。終止不另外取消待付款訂單，由停權取消，沿用舊的停權事件時由付款逾時兜底。帳號刪除本身不取消訂單：`offboarding` 等訂單了結才完成。

### 6.2 退貨（`return_requests`）

規則來源：ADR `docs/adr/2026-12-23-aftersales-limits-without-platform-ruling.md` 與 `docs/adr/2026-12-23-seller-paid-return-label.md`。申請前置條件：訂單 `shipped`（未完成）、應付大於 0、尚未全額退款、沒有未結案的退貨或「未收到」、沒有已收貨結案（`RECEIVED`）的退貨、同一訂單累計退貨申請少於 2 次。整單退。原因碼 5 值（`DEFECTIVE`、`WRONG_ITEM`、`NOT_AS_DESCRIBED`、`CHANGE_OF_MIND`、`OTHER`），說明選填（2000 字內），照片 0–3 張、申請時一次附上。

| 轉移 | 操作者 | 前置條件 | 期限與效果 |
|---|---|---|---|
| 申請 → `REQUESTED` | 買家 | 見上 | `respond_due_at`＝申請＋3 個日曆天 |
| `REQUESTED → APPROVED` | 賣家同意 | `respond_due_at` 之前 | 必填退貨地址（收件人、電話、`PostalAddress`，存快照）；瑕疵、寄錯、與描述不符一律賣家付寄回運費，其餘兩種原因由賣家指定；賣家負擔時必附退貨單（`return_label`：私有資產的 staged token、承運商、`OTHER` 時的名稱、追蹤號），買家負擔時帶了退貨單回欄位錯誤；`ship_back_due_at`＝同意＋7 個日曆天 |
| `REQUESTED → RECEIVED` | job：`respond_due_at` 屆滿 | 原因是瑕疵、寄錯、與描述不符 | 免寄回，全額退款 |
| `REQUESTED → APPROVED` | job：同上，視為同意 | 原因是 `CHANGE_OF_MIND`、`OTHER`，且店家有至少一行地址行 | 地址取店家資料（收件人取聯絡人、沒有就取店名；電話取手機、沒有就取市話、都沒有就空白）；寄回運費記為買家負擔 |
| `REQUESTED → RECEIVED` | job：同上 | 原因是 `CHANGE_OF_MIND`、`OTHER`，且店家沒有地址行 | 免寄回，全額退款 |
| `REQUESTED → RECEIVED` | 賣家免寄回直接退款 | `respond_due_at` 之前 | 全額退款 |
| `REQUESTED → REJECTED` | 賣家，必填原因（1–500 字） | 只限 `CHANGE_OF_MIND`、`OTHER`；其他原因回 `RETURN_REJECTION_NOT_ALLOWED` | 結案 |
| `REQUESTED → WITHDRAWN` | 買家 | `respond_due_at` 之前 | 結案 |
| `APPROVED → SHIPPED_BACK` | 買家回填承運商與追蹤號；有退貨單時只確認寄出，物流取退貨單的資料，帶了物流欄位回欄位錯誤 | `ship_back_due_at` 之前 | `confirm_due_at`＝寄回當下起該訂單最長 `transit_days_max` 個工作日結束，再加 7 個日曆天 |
| `APPROVED → LAPSED` | job：`ship_back_due_at` 屆滿 | — | 結案 |
| `SHIPPED_BACK`（延長） | 賣家「還沒收到」 | `confirm_due_at` 之前，只能一次 | `confirm_due_at` 再加 14 個日曆天 |
| `SHIPPED_BACK → RECEIVED` | 賣家確認收貨並指定退款額 | `confirm_due_at` 之前 | 退款額介於下限與可退金額之間；下限是可退金額的一半、奇數最小單位往上取（`refundable - refundable/2`）。少於可退金額必填原因（1–500 字）且至少一張照片（最多 3 張）；全額時不收原因與照片 |
| `SHIPPED_BACK → RECEIVED` | job：`confirm_due_at` 屆滿 | — | 視為收到，全額退款 |

- 期限邊界：人工操作要求 `now < 期限`，job 處理 `期限 <= now`；兩者都先鎖訂單列再鎖售後列，並行時只有一方成功，另一方回 `AFTER_SALE_STATUS_INVALID`（job 端直接略過）。
- 營運日曆還沒涵蓋到配送期限時，以每個工作日算 2 個日曆天估計並寫 error log，不擋買家回填寄回資料或回報未收到。
- 重送：`CreateReturnRequest` 以 `request_id`（UUIDv4，每張訂單唯一）回第一次的結果；其他轉移以目前狀態判斷，同一操作者已做過的同一轉移回目前結果，不產生第二筆退款 job 或事件；job 代為完成的轉移，賣家之後再按回 `AFTER_SALE_STATUS_INVALID`。
- 結案（拒絕、撤回、逾期未寄回、收貨退款）後完成期限＝`max(原期限, 結案＋3 天)`。

### 6.3 未收到（`not_received_reports`）

- 申請前置條件：訂單 `shipped`、未確認收貨、應付大於 0、尚未全額退款、沒有未結案售後、沒有已收貨結案的退貨、同一訂單累計回報少於 2 次（含已撤回與被拒絕的），且現在已過「出貨日起最長 `transit_days_max` 個工作日結束」（沒有設定檔快照的詢價訂單以 0 天計，即出貨當天結束後）。太早回 `NOT_RECEIVED_TOO_EARLY`（`metadata["reportableAt"]`）。以 `request_id` 重送回第一次的結果。
- `REPORTED → APPROVED`：賣家同意，或 3 個日曆天未回應（job）；退可退金額全額，金額存 `refund_amount`，同 tx 入列 `ordering.submit_refund`。
- `REPORTED → REJECTED`：賣家拒絕並附理由；完成期限＝`max(原期限, 拒絕＋7 天)`。次數未滿時仍可再報。
- `REPORTED → WITHDRAWN`：買家在回覆期限前撤回；買家確認收貨（`ConfirmReceipt`）時同一個 tx 自動撤回並發 `AfterSaleWithdrawn`。撤回與同意的結案都用 `max(原期限, 結案＋3 天)`，確認收貨撤回時則用確認＋7 天。

### 6.3.1 賣家主動退款（`seller_refunds`）

- `RefundSellerOrder`：自己店、訂單 `shipped`（未完成）、沒有未結案售後（有則回 `AFTER_SALE_ALREADY_OPEN`），全額或部分，原因必填（1–500 字），不需寄回。金額累計不得超過可退金額（超過回 `REFUND_AMOUNT_EXCEEDED`）。以 `request_id` 經店家範圍的共用冪等層重送回第一次的回應。不改完成期限。代行（能力 `ORDERS_REFUND`）適用相同規則。

### 6.3.2 證據照片、退貨單與退貨地址

- 照片是 `SECURE` 私有資產（media `Confirm`，上傳者是操作的帳號），登記在 `after_sale_evidence`（`BUYER_CLAIM` 或 `SELLER_INSPECTION`），下載走 `GET /api/files/app/after_sale_evidence/{id}`：該訂單的買家與該店成員看得到兩種角色的照片，其他帳號回 404，代行工作階段拿不到。不是圖片的檔案（PDF）以附件下載（`Content-Disposition: attachment`），不在站內網域當網頁開啟。
- 退貨單是同一張表的 `RETURN_LABEL` 角色，每筆退貨最多一份（partial UNIQUE）；圖片或 PDF；不算證據照片，不出現在照片清單與張數裡。讀取權限與下載路由同照片；回應以 `return_label_url` 帶連結，承運商與追蹤號存在退貨的寄回物流欄位（同意時寫入）。代行工作階段的回應沒有連結。
- 釋放：`ReleaseOrderEvidence(orderID)` 在同一 tx 刪掉該訂單的證據列（含退貨單）並 `MarkDeleted`；目前沒有呼叫端，訂單個資清除流程實作時呼叫它。
- 退貨地址與電話的完整值只出現在該訂單買家與賣家的回應；代行者看到與收件資料相同的遮罩，且看不到售後說明與照片。
- 後台訂單詳情的退貨地址與電話用同一種遮罩，照片只給買家與賣家各幾張，退貨單只給有無（`has_return_label`），承運商與追蹤號照實顯示。`RevealReturnDetails` 必填理由、同一個 transaction 寫 `adminaudit` 紀錄後才回完整地址、照片清單與退貨單連結；照片下載走 `GET /api/files/admin/ordering/after_sale_evidence/{id}`，需要權限 `ordering.return_details.reveal`。
- 已全額退款（view `ordering.order_refunds` 的 `fully_refunded`，含「未收到」同意）的訂單不可評價，`OrderForReview` 帶出這個事實。
- 「未結案售後」的定義是 view `ordering.after_sale_cases` 的 `is_open`；賣家首頁的售後計數是有未結案售後的訂單數，與賣家售後列表的 `openOnly` 同一份定義。

### 6.4 退款、轉帳與 payment

- payment 的命令（`CreatePaymentRefund`，`payment.go:492`；`ReleaseOrderSettlement`，`payment.go:447`；`CloseOrderPayment`，`payment.go:524`）都拒絕在 transaction 內呼叫（`errInTransaction`），且 payment 在 `lockorder` 排在 ordering 之前（`lockorder.go:3-33`）。所以 ordering 在售後、取消、完成的轉移 tx 內只入列 River job，commit 後由 job 呼叫 payment（N2）。ordering 沒有退款或轉帳的請求表，也不存狀態副本：
  1. 入列：`jobs.Client.Enqueue(ctx, args, opts)`（`backend/internal/platform/jobs/jobs.go:64`）在 ctx 帶 tx 時走 river 的 `InsertTx`（`jobs.go:72-74`），所以 job 與業務列同生共死；去重用 `jobs.UniqueByArgs(maxAttempts)`（`backend/internal/platform/jobs/unique.go:17`）。
  2. job 與 args：`ordering.submit_refund`：`order_no`、`amount`、`request_key`、`auto`；`ordering.submit_transfer`：`order_no`（`UniqueByArgs`，重複入列同一單只留一筆；job 呼叫 `ReleaseOrderSettlement`，payment 端以訂單號冪等）；`ordering.close_payment`：`order_no`。
  3. `request_key` 取自觸發的子實體 id 加前綴：`cancel:<cancellations.id>`、`return:<return_requests.id>`、`notreceived:<not_received_reports.id>`、`sellerrefund:<seller_refunds.id>`。一個子實體最多一筆退款，所以鍵天然唯一。
  4. job 呼叫 `CreatePaymentRefund(ctx, RefundRequest{OrderNo, Amount, RequestKey, Auto: false})`；同鍵重送 payment 回既有那筆，同鍵不同金額被拒（`payment/internal/charge/refund.go:106`）；放行以訂單號冪等（重複呼叫回同一個 `ReleasedAt`，`payment/internal/charge/settle.go`）；退款金額上限由 payment 最終把關：超過可退金額、或付款不能退款時，payment 不寫退款列、回 `FailedPrecondition`，job 回錯誤並重試，耗盡後寫 `jobs.job_discarded`，由補送再入列直到原因排除；這段期間退款狀態是處理中。
- 重試與錯誤：全由 River 記錄與退避（嘗試次數、錯誤、下次執行時間在 river job 列）；ordering 不另存。三個 job 的重試上限都是 7 次，退避用 River 預設。ordering 的三個 job 只呼叫 payment 的本地命令（payment 的 `CreatePaymentRefund`、`ReleaseOrderSettlement` 只寫列並排進佇列，不碰 Stripe；`payment/internal/charge/settle.go`），所以重試耗盡（River 標 discarded）是程式、資料或設定錯誤、付款尚未入帳，或 payment 擋下這筆退款，處理規則：discarded 時由平台寫 error 等級結構化 log `jobs.job_discarded`（告警機制延後到上線前），人工修正程式或資料後，以相同 args 重新入列（`request_key` 與訂單號冪等，重新入列不會重複退款或轉帳）。Stripe 端的失敗由 payment 自己的失敗列表與重試處理（ordering-b8 ADR D11），不經 ordering。discarded 告警：這筆 log 由 `internal/platform/jobs` 的 worker client（River `ErrorHandler`）對所有模組的 job 統一寫出，最後一次嘗試回錯誤或 panic 時寫一筆，欄位 `job_kind`、`job_id`、`attempt`、`max_attempts`、`error`（panic 時是 panic 值）；各 job 不另寫。
- 補送（`ordering.resubmit_payment_commands`，每 10 分鐘；ADR `docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`）：`submit_refund` 與 `close_payment` 的 job 遺失或被丟棄時，由已提交的列重新入列，只入列、不呼叫 payment、不讀 river 的 job 列。依據列自己就是待送的命令：`cancellations`、`return_requests`、`not_received_reports`、`seller_refunds` 的 `refund_accepted_at` 空表示 payment 還沒接受，掃描只讀這些列（各有 partial index）。標記只記命令送達，不記退款成敗（讀取仍向 payment）。標記的時機：`submit_refund` job 呼叫 `CreatePaymentRefund` 成功後；掃描發現 payment 已有同 `request_key` 的退款列時。沒有付款（`paid_at` 空）的取消單：應付 0 的在寫取消紀錄時直接標記；其餘在付款已取消、建立失敗或從沒建立過（鎖住訂單列後重讀），或晚到付款的 `late_pay` 退款已在 payment 建列時標記。已取消的訂單收到付款成功事件（CANCELED 的付款仍可能因舊 PaymentIntent 入帳或重開而成功）時，在同一個 transaction 清掉取消紀錄的標記並入列退款。一趟的最後一頁做完後，提交超過 24 小時仍未標記的依據記一筆 error log `ordering.refund_command_overdue`（筆數與最舊的提交時間）。寬限時間與轉帳補送相同（`TransferResubmitGrace`，2 小時），以訂單 ID 分批、由新到舊。一趟掃描是一列 job（`internal/platform/jobs` 的 `WorkPages`）：每次執行處理一頁（100 筆），這一頁滿了就把游標存進同一列並立刻讓出 worker，下次執行從游標接續。同一種掃描同時只有一趟未結束的（`OneAtATime`），前一趟還沒走完時週期排程不另起一趟。滿頁中有訂單入列失敗時寫 error log `jobs.page_failed` 並繼續下一頁，由下一趟補；讀不到候選、或最後一頁失敗時重試同一頁，一趟最多 3 次，用完寫 `jobs.job_discarded`，下一個週期從頭起一趟。`resubmit_transfers` 的做法相同。
  - 退款：五種來源（付款後取消、退貨收貨、「未收到」同意、賣家主動退款、取消後付款才到帳）中已提交超過寬限時間、payment 沒有該 `request_key` 退款列（任何狀態，含 `NEEDS_ACTION`）的，以和原入列相同的 `order_no`、`amount`、`request_key`、`auto` 入列。取消後到帳的，寬限從取消與付款兩者較晚的時刻起算；付款不是成功狀態的不入列；金額幣別與訂單不符的一律照入列（和原入列相同，金額是付款列上這張訂單的金額）。查無訂單的退款沒有訂單列可推導，不在完成程序內，只靠原 job 的重試。
  - 關閉付款：取消超過寬限時間的未付款訂單，payment 的付款仍是 `CREATING` 或 `AWAITING_PAYMENT` 的入列 `close_payment`。
- 退款結果與「退款處理中」（UI 讀哪裡）：結果只向 payment 讀：以子實體 id 組出 `request_key` 後呼叫 `RefundsByRequestKeys`（`payment.go:516`，單筆用 `RefundByRequestKey`，`payment.go:512`），訂單層級的最新狀態用 `LatestRefundsByOrderNos`（`payment.go:520`）；狀態值是 `PaymentRefundStatus`：`RefundPending`、`RefundRefunding`、`RefundSucceeded`、`RefundNeedsAction`、`RefundAnomaly`、`RefundRefundedExternally`、`RefundRecoveredByDispute`、`RefundWaived`（`payment.go:447-455`）。訂單詳情與售後詳情的顯示由兩個來源推導：子實體處於會產生退款的結局（`cancellations` 且訂單已付款、`return_requests.status = 'RECEIVED'`、`not_received_reports.status = 'APPROVED'`、`seller_refunds` 的每一列）時，payment 查不到該 `request_key`（job 尚未執行或正在重試），或查到 `RefundPending`／`RefundRefunding`，顯示「退款處理中」；`RefundSucceeded`／`RefundRefundedExternally`／`RefundRecoveredByDispute` 顯示已退款與金額；`RefundNeedsAction`／`RefundAnomaly` 顯示「退款未完成，請聯絡客服」；`RefundWaived` 帶狀態「已撤銷」（`OrderRefundState` 的 `REVOKED`）與金額。文字走 uitext 目錄，不在 client 寫死。這個推導只在 ordering 的 `OrderRefunds` 一處：買家與賣家的訂單列表與詳情回應帶 `refunds`（每筆是狀態 `OrderRefundState` 與金額，一張訂單可以多筆），售後詳情與賣家退款各自帶自己那一筆；沒有會產生退款的結局（含應付 0 元）就是空的。
  - 付款後取消（`paid_at` 有值）：鍵是 `cancel:<cancellations.id>`。
  - 取消後付款才到帳（`paid_at` 是空的）：用 `PaymentsByOrderNos` 批次讀付款；有成功付款時鍵是 `late_pay:<payment_id>:<order_no>`，退款還查不到是「處理中」，金額取這張單在該付款的金額。付款已不是成功狀態時，只有查得到該鍵的退款才帶 `refund`。沒有付款的取消單不帶 `refund`。付款金額或幣別與訂單不符時，入帳當下就入列只退這一張的自動全額退款（記 `ordering.payment_amount_mismatch` 錯誤）；這張單取消後，退款成功前顯示「處理中」、成功後顯示「已退」，金額是付款列上這張訂單的金額。
  - 查得到退款時金額一律取退款記錄的金額。退貨、未收到與賣家主動退款用同一套推導，只提供自己的鍵與金額。
- 撤銷退款依據（「確定不退」，`ordering.WaiveRefund`）：同一個 transaction 內不上鎖讀依據 → `payment.WaiveRefund`（鎖付款列、訂單應收列、退款列）→ 條件式更新自己的依據列，寫 `refund_revoked_at`；依據的訂單、金額或狀態對不上就整筆回滾（`FailedPrecondition`）。鎖順序固定 payment 在 ordering 之前。只適用退貨收貨、「未收到」同意、賣家主動退款；取消訂單與取消後到帳的退款回 `FailedPrecondition`。依據由退款的 `request_key` 對回。撤銷的列不計入 `ordering.order_refunds`（已退金額、全額退款、消費統計）、不再補送退款命令；同一個 transaction 清掉訂單的 `transfer_accepted_at`，因全額退款而沒放行的撥款由撥款補送放行。售後的次數上限仍計入該筆申請。 訂單完成後才撤銷，或撤銷之後又作廢，都不回頭調整優惠券與銷量：以訂單完成當下為準。
- 撤銷後那筆退款晚到成功：payment 發 `RefundWaiverVoided`，ordering 在同一個 transaction 清掉 `refund_revoked_at`；重複送達結果相同。
- `RefundChanged`（`payment/events.go:11`，帶 `RequestKey`，`payment/internal/model/charge.go:248`）：ordering 訂閱後不寫入任何表，只在終態（成功、失敗）時依 `RequestKey` 前綴還原來源，發布 `RefundFinalized` 給 crm 與 coupon MEMBER 投影（B7 D17）；沒有 `request_key` 前綴的退款（例如 `AutoRefundCompleted` 那種）略過。
- 讀取：付款側讀取 `PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台；退款結果的讀取見上方；`PaymentByOrderNo`／`PaymentsByOrderNos`（`payment.go:504,508`）給後台。
- `AutoRefundCompleted`（`payment/events.go:13`）是「已取消訂單收到付款」的自動全額退款，ordering 只記錄，不重複入列退款 job。

## 7. 事件與訂閱

| 事件 | 方向 | 說明 |
|---|---|---|
| `OrderPlaced`、`OrderPaid`、`OrderShipped`、`OrderReceiptConfirmed`、`OrderCompleted`、`OrderCancelled` | 發布（in-tx，`platform/events`） | 下游：notification、crm 投影、review（`OrderCompleted`）、coupon MEMBER 累計（`OrderCompleted`；全額退款排除沿用 B7 D17） |
| `CheckoutPaid{CheckoutID, BuyerID, Currency, OrderIDs, OrderNos, PayableTotal, PaidAt}` | 發布（in-tx） | 一次結帳群組「整組成立」時發布一次，供 notification 發買家一則成立通知。成立的定義：同一 `checkout_id` 下沒有任何 `pending_payment` 的訂單，且至少有一張未取消的訂單；已取消的子單不計入、也不出現在 `OrderIDs`；整組都取消則不發。發布時機是訂單轉 `paid`（含 0 元成立）或群組內待付款單被取消（逾時、停權、群組取消）的同一個 tx：先鎖 `checkouts` 列，再重新計算群組，所以最後兩張單同時付款時只會有一個 tx 看到整組成立。QUOTE 單沒有 `checkout_id`，不發。群組中一張單先因 0 元成立、其餘待付款單之後被取消時，取消的 tx 內重算後整組成立，照常發布一次 |
| `OrderHandlingDueSoon{OrderID, OrderNo, StoreID, HandlingDueAt, WarnAt}` | 發布（in-tx） | 出貨期限前一個營業日結束時（`model.HandlingWarningAt`：由儲存的 `handling_due_at` 反推，取期限當天之前最近一個營業日的結束，必晚於 `paid_at` 且早於 `handling_due_at`；付款後才新增的假日不會讓預警被跳過）仍未出貨的 `paid` 訂單，每分鐘的 `ordering.warn_handling_due` 掃描發布一次。冪等靠 `orders.handling_warned_at`：tx 內守衛式 UPDATE 影響一列才發布，與 job 觸發時間無關 |
| `OrderPersonalDataCleared{OrderID, OrderNo, QuoteAcceptanceID, OccurredAt}` | 發布（in-tx） | 清除收件資料的同一 tx（§2.1）；`QuoteAcceptanceID` 可空；不帶個資；procurement 訂閱（`procurement.md`） |
| `buyer.BuyerDeleted` | 訂閱（in-tx） | 記下買家停用時間，只用來對外隱藏（§2.1） |
| `buyer.BuyerErasable` | 訂閱（in-tx） | 排入清除 job（§2.1） |
| `OrderCancelled` 新增欄位 | 發布 | `GroupOrderNos`（同一結帳群組的所有訂單編號，排序，無群組時只有自己）與 `SuspensionEventID`（停權取消時為 `seller.StoreSuspended.EventID`，`CancelStorePendingOrdersArgs.suspension_event_id` 帶入） |
| 賣家工作區 | 埠 | 訂單進入或離開賣家訂單清單的轉移（0 元成立、付款成立、出貨、確認收貨、逾期取消、完成）在同 tx 呼叫 `model.SellerWorkspace.SellerOrdersChanged(storeID)`，由 `internal/app` 的 `sellerWorkspace` 轉為 `notification.PublishSellerWorkspace(SellerOrderChanged)`；ordering 不 import notification。待付款的建立與取消不在賣家清單內，不呼叫 |
| `ReturnRequestOpened`、`ReturnRequestApproved`、`ReturnRequestRejected`、`ReturnShipped`、`ReturnConfirmationDelayed`、`ReturnReceiptConfirmed`、`ReturnRequestLapsed`、`NotReceivedOpened`、`NotReceivedReportApproved`、`NotReceivedReportRejected`、`AfterSaleWithdrawn`、`SellerRefundIssued` | 發布（in-tx） | 每個轉移一個事件，共同欄位 `AfterSaleID`、`OrderID`、`OrderNo`、`BuyerID`、`StoreID`、`Currency`、`Amount`（退款事件是退款額，其餘是當下可退金額）、`Reason`（退貨原因碼，或拒絕／扣款／退款理由）、`DueAt`、`At`、`Auto`（期限或系統造成）。`ReturnReceiptConfirmed` 另帶 `ShippedBack`（買家是否已回填寄回）。notification 訂閱並建立通知（`notification.md` §2.2） |
| `RefundFinalized` | 發布（在 `RefundChanged` handler 的 tx 內，無持久化） | 退款終態後，由 `request_key` 前綴還原來源（§6.4） |
| `payment.PaymentChanged`、`payment.RefundChanged`、`payment.AutoRefundCompleted` | 訂閱 | `PaymentChanged` 成功時轉 `paid`；`RefundChanged` 只用來發 `RefundFinalized`，不寫表 |
| `seller.StoreSuspended` | 訂閱 | 入列 `ordering.cancel_store_pending_orders`，原子取消該店待付款的結帳群組 |
| 賣家工作區同步 | 發布 | 每個售後轉移在同 tx 經 `SellerWorkspace.SellerOrdersChanged` 發 `PublishSellerWorkspace` |
