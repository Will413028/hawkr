# payment 模組的沿用盤點 — 傳輸層與差異

## 傳輸層的沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 後台的 3 支收款帳戶 RPC 在 `SellerAdminService` | 帳戶在 seller | 不成立 | 資源的 API 在擁有者的 service | 搬到 `hawkr.admin.payment.v1alpha1.PaymentAdminService`，權限改成 `payment.accounts.*`（D30） |
| 賣家端的 `GetMyPaymentAccount`、`CreatePaymentOnboardingSession` 在 `SellerAppService` | 要先確認呼叫者是店家擁有者 | 成立：payment 是葉節點，不能向上讀 seller 驗證擁有者 | 擁有者驗證留在上層的入口 | 沿用；seller 的 handler 以請求的 `store_id` 確認擁有權後呼叫 payment（D30；ADR `2026-12-25-seller-earnings-single-posting-function` E11，收入讀取同此） |
| 網站頁面的路徑由伺服器持有（`rpc/web_origin.go`） | 回跳網址在向金流商建立連結時就要給定，origin 是部署設定（`PUBLIC_WEB_ORIGIN`） | 成立 | 伺服器依部署設定組絕對回跳網址 | 路徑與語系前綴只在這一處，client 不傳網址（D49-2）；`TestOnboardingReturnPagesExistInTheWebsiteRoutes` 守門路徑在 website 的路由存在 |
| 回跳目的地（`OnboardingReturnDestination`） | 網站認證頁與 App 的回跳頁不同（App 的頁面免登入、沒有語系前綴） | 成立 | client 傳目的地的 enum，不傳網址 | 請求帶 enum，沒有網址也沒有 `locale`（語系走 `Accept-Language`，D58）；未指定回 `INVALID_ARGUMENT` |
| 內嵌能力宣告（`embedded_runtimes`） | 只有呼叫端知道自己能不能承載內嵌元件，決定表要用它 | 成立 | 呼叫端宣告能力，伺服器據以回不同形狀的資源（Stripe 的內嵌元件不能放 App 的 web view） | `repeated` enum，空表示不能內嵌，不認得的值與 `UNSPECIFIED` 忽略；形狀只由 `account.ChooseSession`（帳戶列的 provider、收件方式加宣告）決定，website 宣告 `STRIPE_CONNECT_JS`，seller-app 送空清單（D58） |
| 自動重讀的觸發點（進入認證頁、從開通頁回來、App 回前景） | 賣家沒有手動重新整理的按鈕，狀態靠 webhook 加重讀更新 | 成立 | 動作只在一個設定頁，狀態由 webhook 與自動重讀更新 | client 在這三個時點呼叫 `RefreshMyPaymentAccount`，任務已完成或鎖住時不呼叫，失敗不顯示；伺服器端 10 秒間隔（D33） |
| webhook 入口 `POST /webhooks/stripe` 在身分與 CSRF 中介層之外 | 簽章就是驗證 | 成立 | 同 | 沿用；handler 搬到 `internal/httpapi/payment`，寫 inbox 後才回 2xx |

## 與 舊服務的差異

- 系統未上線，資料沒有搬移：seller 的 `payment_accounts` 與 `payment_provider_events` 刪除，`payment.accounts` 與 `inbox.events` 是新的 baseline。
- 後台 RPC 的 service 與權限名稱改變（見上表）；admin 同一次更新。
- 付款粒度（D13，Will 2026-11-24）：Java 的付款是一張訂單一筆付款（舊金流商一筆付款只能對一個商店代號的限制）。沿用盤點：一付款一訂單的鍵（`payments.order_no` 唯一、`transfers_active_payment`、退款以 `payment_id` 為鍵與退款上限）從零設計會怎麼做？一次結帳一個 charge（Stripe SCT 可以把一個 charge 拆成 N 筆轉帳），轉帳、退款、撤回以訂單為單位，所以付款是群組、訂單應收是 `payment_orders`，`transfers`、`refunds`、`refund_reversals` 改以 `payment_order_id` 為鍵、有效轉帳唯一與退款上限都按訂單應收，`transfer_group` 是付款 ID。Java 過渡期一次只送一張訂單（N=1），legacy gRPC 與事件仍以 `order_no` 為鍵（舊事件 relay 依 `PaymentChanged.Orders` 一張訂單一則）、proto 不改；`CreatePayment` 收 `[]string`，B8 的多店結帳（前提 B6 cart、B3 運費）不必改介面。這次不做的：多店結帳、平台券分攤、`CloseForOrder` 在 N>1 時只關那一張訂單（目前以付款為單位）。失敗條件：產品永遠不做多店結帳，`payment_orders` 永遠只有一列，成本是一張表。B2 的 migration 都已併入 `dev`，所以以新的往前 migration（`payment_orders`，帶 backfill）改，沒有壓平。
- 結果不明的查回（D16，簡報 D-E、D-F、D-G）：超過 `ResendWindow` 之後新舊鍵都不重送，查回帶 `created` 下限並看完整份列表，移除 50 頁的由新到舊掃描；401／403 維持「不明」同鍵重送（D60），只加 error 等級告警 log（`AuthRejectedError`，不改判，改判要 sandbox 證明）；`GrantPayment` 重複呼叫在已有有效轉帳時一律回成功（原本帳戶事後停用會回 FailedPrecondition）；關閉建立中的付款改成等建立收斂再取消（job snooze，不再在最後一次嘗試放棄）。
- 人工結案的原因與備註（Will 2026-11-24）：`ResolveAnomaly` 多必填 `reason`（`PROVIDER_EXECUTED_NOT_RECORDED`、`PROVIDER_NOT_EXECUTED`、`DUPLICATE`、`OTHER`；前兩個只搭配對應的結果）與 `note`（去頭尾空白後 1 到 255 個字元），寫進同一個 transaction 的後台紀錄；Java 沒有對應物。
- 付款（3a，B2）：Java 在 transaction 內呼叫 order gRPC、舊金流商與寫列同一個 transaction；改成 transaction 外讀訂單、寫列與補做 job 一個 transaction、提交後在請求內建立 PaymentIntent（D7 修訂）。
- 付款一張訂單一列、同時只有一個有效的 PaymentIntent（D8 與補充；`CANCELED` 且訂單仍可付時同一列換新鍵重設，舊嘗試留在 `payment_attempts`，舊 PaymentIntent 晚到的成功仍對得到列，兩個都成功記重複入帳、不自動退款）：Java 的嘗試序號、換付款方式與復活舊列都不存在；`CreatePayment` 重送回既有的列。
- 零元訂單：Java 直接記 PAID；3a 回 FailedPrecondition（Stripe 不能收零元），由訂單一方在步驟 4 決定怎麼完成零元訂單。卡片金額上下限（1–199,999）是舊金流商的限制，不搬；provider 對金額的拒絕是永久失敗，進 CREATE_FAILED。
- 付款失敗：Java 的 FAILED 是終局；Stripe 的失敗嘗試讓 PaymentIntent 回到等待付款，列只記 `last_error`，買家在同一個 PaymentIntent 上重試。重複付款、過期列的 CONFLICT 與 rescue 退款不存在（D5 修訂：訂單一方判斷並發起自動退款）。
- 逾期付款的取消（Java 的 `ExpiredTransactionScheduler`）與 `ClosePaymentByOrderNo`：逾期由訂單一方判斷（Java order 的 `PaymentDeadlineScheduler` 本來就在逾期取消訂單時呼叫 `ClosePaymentByOrderNo`），payment 不自己掃逾期，所以沒有逾期 job；步驟 4 的 `CloseOrderPayment` 取代 `ClosePaymentByOrderNo`：transaction 內鎖付款列、只對建立中與等待付款的付款排 `payment.charge_close`（付款 ID 唯一鍵），job 在 transaction 外向 provider 取消有效嘗試並照一般路徑寫快照（取消與入帳競態時入帳勝出，由訂單一方的自動退款處理）；處理中（provider 不能取消）、已入帳與終局回「無需關閉」。建立中的付款還沒有 PaymentIntent，job 重試到建好為止，最後一次放棄。`payment.expired` 事件不存在：模組只有 CANCELED，Java order 的消費端對 expired 與 closed 都只記 log。
- 付款成功事件給訂單：`PaymentChanged`（狀態改變才發，含 `Previous`），取代 Java 的 outbox `payment.success`／`payment.failed`；relay 與路由鍵在步驟 4。
- 轉帳與撤回（3b，已被訂單層級對平取代）：`ReleaseOrderSettlement`（訂單完成後入口，步驟 4 的 `GrantPayment` 呼叫）在 transaction 內只記放行時刻並排對平佇列；移動由 `Reconcile` 決定、`SendMovement` 送出（`payment.movement_send`），不發轉帳事件（沒有消費者）。取代的是 3b／3c′ 的轉帳 job、撤回 job、補差額 job 與退款列上的收回彙總；理由與模型見 ADR `docs/adr/2026-12-18-payment-order-level-settlement-reconciliation.md`。
- 結果不明的收斂（3a′，D10）：3a、3b 審查的清單全數處理——不明不再讓出唯一索引（L1、L2）、對不上的回覆（金額或 ID）與查回連續失敗進 `ANOMALY`（L4、L5；送出前的前置條件由結構保證，已不再有異常值）、孤兒的撤回結果記 error log（L6；告警事件已刪除）、掃描有 partial index（L7）、`transferTerms` 的 DB 錯誤立刻返回（L8）、`Transfer`、`Reverse`、`Create` 拒絕在 transaction 內呼叫（L9）、註解不寫步驟與 spike 編號（L10、L11）。人工結案的語意（`ResolveAnomaly`）：付款的成功是連上證據的 PaymentIntent、暫記 `AWAITING_PAYMENT` 並排同步，真正的狀態由重讀推導；移動（轉帳與收回）的 `ANOMALY` 以 `AnomalyMovement` 結案：成功＝向 provider 核對證據相符，轉帳另核對撤回列表合計並補上後台做的撤回列（`ListReversals`），失敗＝記 `RESOLVED_FAILED`，兩者都在同一個 transaction 排對平；退款呼叫的 `ANOMALY` 由 `AnomalyRefund` 結案，成功也排對平。第三輪審查補強：重送被可重試拒絕不換鍵（只有第一次呼叫被拒絕才換，R1）；改綁 provider 只限從沒呼叫過的列，呼叫過的進 `ANOMALY`（D1，同時只設定一個 provider、舊的無法查回）；移動寫結果時列已不在 `CALLING` 記 error log（R2；告警事件已刪除）；人工結案成功前先向 provider 核對證據（R3）；`ANOMALY` 付款收到帶外部 ID 的快照記 error log（R4）；`failure_reason` 只存原因碼（R6）；`Sync`、`CancelAttempt`、`Sweep`、`ResolveAnomaly` 拒絕在 transaction 內呼叫（D3）；同一張訂單同時只有一筆未定的移動，由部分唯一索引 `movements_unsettled` 守（D2 的後繼）。
- 對平佇列的設定（沿用盤點）：`payment.settle_queue` 接 `internal/platform/workqueue`，認領 5 分鐘、單輪 4 分鐘、單筆 30 秒、`MaxAttempts` 5、退避 1 分鐘到 1 小時，形狀與 `review.rating_recompute_queue` 相同。評分重算「到上限就停」搬到錢上少了一半（停住的列沒有人看得到），所以佇列項目進終局時在同一個 transaction 把訂單列記成 `RECONCILE_ERROR`，進後台清單，「重新嘗試」重排佇列（修正輪 1，S1）。
- 送出移動的兩層（沿用盤點）：River job `payment.movement_send`（唯一、`MaxAttempts` 用完後留給掃描）加週期掃描 `CALLING` 的列（`Sweep`）。只靠 job 的話，job 用完重試後這一列永遠停在 `CALLING`；只靠掃描則每次呼叫都要等掃描間隔。
- 送出前的檢查：轉帳要付款已入帳（`payments_paid_check` 保證 `SUCCEEDED` 一定有 charge ID）、收回的目標轉帳要是 `SUCCEEDED`（沒有任何 UPDATE 把成功改成別的）都由結構保證，不另設異常值；只有收回金額超過轉帳剩餘額度可能發生（晚到的成功把已失敗的收回改記成功之後），記 `FAILED`（`EXCEEDS_REMAINING`）、沒有呼叫 provider，對平照新的剩餘額度重算。
- 移動的冪等鍵不另存欄位：一列一把、不換鍵，鍵就是列 ID 的字串（修正輪 1，N1），查回用的嘗試 ID 也是它。轉帳目的帳戶在建立列時快照（`destination_account_id`），之後帳戶換了也照原樣重送。
- 訂單列新欄：`released_at`（放行時刻）、`settle_blocked_reason`、`settle_blocked_at`、`settle_retry_at`；移動列的 `retry_approved_at` 記後台放行。原因欄只供呈現，停手與延後由移動列導出；鎖順序先付款列再訂單列。
- 退款（3c）：`CreatePaymentRefund`（步驟 4 的 legacy `CreateRefund` 與 `AutoRefundWorker` 呼叫）取代 Java 的退款建立：Java 的 `REFUND_ALREADY_PROCESSING` 不保留（D4，可並行、只守累計上限）；以 `request_key`（`(payment_id, request_key)` 唯一）冪等，同鍵不同內容回 FailedPrecondition；退款額不再是舊金流商同步定案，而是 `PENDING` → `REFUNDING` → `SUCCEEDED`／`FAILED`（向賣家收回由訂單層級對平決定，見上表），結果不明照 D10 查回收斂；自動退款只是 `Auto` 標記，是否退款由訂單一方判斷（D5 修訂），完成時發 `AutoRefundCompleted`（A8 的 notification 訂閱前沒有這則通知）、終局發 `RefundChanged`（取代 `refund.succeeded`／`refund.failed`，relay 與路由鍵在步驟 4）。任何時候都可以建立退款（3c′，D11 的後繼）：沒有預留；退款被接受或失敗都排訂單層級對平，由差額決定收回或補轉，移動在途時對平只等（規格 §11、§12）。3c 的修正（上限溢位、同步重跑、可退款前置、provider 過濾、結案核對 parent）保留。退款在轉帳送出時已扣掉、之後失敗，由對平補轉（規格 §8、§11）。
- Stripe adapter（3d）：port 的全部方法由 `charge.Stripe` 經 `internal/platform/stripe` 的遮罩 client 實作（USD、訂單整數金額照搬 cent，ADR D67；每個呼叫都在 client 的總 deadline 內）。Java 沒有對應物，`GrantPayment` 等舊金流商呼叫與回應碼處理隨 Java 刪除。
- `FindPayment` 的成本：PaymentIntent 的列表沒有 metadata 或 transfer_group 篩選，查回要在 `created[gte]` 下限之後逐頁比對 `attempt_id`（port 的 `FindPayment(attemptID, createdAfter)`，下限是第一次呼叫前記下的時刻減 `ListClockSkew`，D16）。只在不明的建立超過 `ResendWindow` 之後才呼叫；沒有頁數上限，沒看完整份列表（某頁失敗、deadline 到了）就回錯誤，累計 `LookupFailureLimit` 後進 `ANOMALY` 人工核對，不會誤判「不存在」而重複建立。成本只隨下限之後建立的 PaymentIntent 數量增加。
- 冪等鍵保存期：Stripe 文件（2026-11-24 以 Context7 查 docs.stripe.com/api/idempotent_requests 與 error-low-level）寫「至少 24 小時、之後可能移除」，與 `IdempotencyRetention` 24 小時、`ResendWindow` 23 小時一致，不調整；文件也建議超過 24 小時後不再用舊鍵或新鍵重送，改查回與對帳，與 D10 一致。
- 付款事件（snapshot event destination）的物件種類只收 PaymentIntent 與退款；轉帳、撤回、charge 的事件驗過簽章後回 `ErrIgnoredEvent`（2xx、不寫 inbox）。事件內容只取 id、型別與物件 id，不讀狀態。
- 取消 PaymentIntent 的錯誤碼 `payment_intent_unexpected_state` 與 `FindTransfer` 的 `transfer_group` 篩選都是文件事實、sandbox 未實測（樣本只有 `payment_intent_confirmed` 等建立與讀取的回應）；`payment_intent_confirmed_expanded` 是以 `payment_intent_confirmed` 把 `latest_charge` 換成展開的物件（依 API 參考）導出的樣本，不是錄製。
- 過渡給舊服務的介面（步驟 4，D6、D12）：`internal/legacy/paymentserver`（舊 proto 的 gRPC，Java order、aftersales 呼叫）與 `internal/legacy/paymentrelay`（RabbitMQ `payment.events`），B8 步驟 9 已隨呼叫者刪除。當時的識別對應：舊的 `trade_no` 與 `order_id` 都是訂單編號（一張訂單一筆付款，D8，所以不再有 `訂單編號＋序號` 的交易編號）；舊的 `refund_no` 是呼叫端建立退款時給的冪等鍵（售後的案件編號、order 的 `AUTO:{訂單}:{交易}`），讀退款與 `refund.*` 事件的 `refundNo` 都以它為準；`AUTO:` 前綴的鍵標成自動退款（Java order 的 `AutoRefundWorker` 原本不帶鍵，步驟 4 改帶 `AUTO:{訂單}:{交易}`，與 `PaymentEventHandler` 的預建同一慣例）。`CreateRefund` 在 provider 接受之前就回成功（狀態 REQUESTED），退款的終局由 `refund.succeeded`、`refund.failed` 帶：Java 的同步定案（舊金流商當場回成功或失敗）不存在，aftersales 把受理當成功的行為不變，退款之後才失敗時 aftersales 只補寫 snapshot（既有行為，B9 重新設計）。`GrantPayment` 條件未成立（付款未入帳、賣家收款帳戶未開通、沒有可轉金額）回 gRPC FailedPrecondition 讓 order 的撥款 worker 重試，不是業務碼 428（那會轉人工介入）；`PROVIDER_TOOK_OVER` 不存在。`GetActivePaymentStatusByOrderNo` 對 ANOMALY 付款回 gRPC 錯誤（order 逾期取消前的守門 fail-safe，不當成未付）。`payment_type`、`provider_trade_no`、ATM 欄位一律空字串：付款沒有付款方式欄位，order 端 `PaymentEventHandler` 對空的 `payment_type` 沿用訂單上的付款方式。`GetOrderForPayment` 以 `internal/legacy/orderservice` 的 `OrderForPayment` 實作訂單 port（`internal/app/payment_legacy.go`）；`SnapshotPaymentInfo`（payment→order）不實作，付款方式不再回寫訂單。刪除的 RPC（`GetRefundPageUrl`、`DecryptPayUniResult`、`AckAtmRefundAccepted`）在舊 proto 仍存在，單體回 Unimplemented，aftersales 的 ATM 退款頁呼叫端隨 Java payment 一起在步驟 6 刪除。
- `AutoRefundCompleted` 沒有訂閱者，自動退款完成時買家沒有通知：原本 `payment.rescue.refund_completed` 的推播與站內信隨 rescue 刪除，不承接（Will 2026-11-25，計畫 D18）。

## A8-3c：補件期限與第一次啟用（D23）

同步另存 `requirements_deadline`（Stripe v2 帳戶 `requirements.summary.minimum_deadline.time`，v2 沒有 v1 的 `current_deadline`；沒有待補條件或沒有期限是 NULL，每次覆寫）與 `first_activated_at`（轉帳能力第一次啟用的同步時間，只寫一次，之後停用再啟用不重設）；`PayoutAccountChanged` 加 `FirstActivation`（只在寫入 `first_activated_at` 的那次同步為真）與 `RequirementsDeadline`。守門：`TestSyncStoresTheDeadlineAndFirstActivationAndPublishesThem`、`TestSyncRollbackKeepsTheFirstActivationForTheRetry`。

每小時掃描 `payment.deadline_scan`（`ScanPayoutDeadlines`，啟動即執行、每小時；每日掃描會讓 24 小時的 `ONE_DAY` 檔位在期限前幾分鐘才發或整個跳過）對 `requirements_deadline` 落在未來 7 天內、已完成建立且沒有等待清理的帳戶，各在同一個 transaction 內發布 `PayoutDeadlineApproaching{StoreID, Deadline, Tier}`：期限前超過一天是 `SEVEN_DAYS`，一天以內是 `ONE_DAY`（`TierFor`）。同一個期限每次掃描都會再發布，去重在消費者（notification 的 `payout_account_deadline` 冪等鍵＝店家＋期限＋檔位），所以每個檔位只通知一次，期限被 Stripe 改掉就是新的提醒；事件不帶待補條件內容。守門：`TestScanPayoutDeadlinesPublishesTheTierForAccountsInsideTheWindow`、`TestTierForSplitsTheWindowAtTheLastDay`、`TestDeadlineScanReachesEveryDeadlineInTheLastDayTierEarly`。

## B2 D15：賣家入帳帳本（B8 2b5a3d1c 後縮成單張訂單的收入）

逐筆分錄表是 `earnings_entries`（ADR `docs/adr/2026-12-25-seller-earnings-single-posting-function.md`，規格 §10）：由 `moneyChanged` 依事實記差額，每列自己的 ID 與入帳幣別，收款列帶毛額、手續費、淨額，帳戶層級的費用列不進賣家分錄。沿用的機制：主鍵沿用模組的 UUIDv7；金額規則沿用 `refund_deductions`、`dispute_deductions` 兩個檢視；「只增不改」沿用 repo 以 trigger 擋改寫的做法（`social.posts_published_at_once`）；每日核對沿用模組的 River 定期工作。保留的 `OrderEarnings`（`GetMyOrderEarnings`）只回單張訂單的淨額（成功的轉帳減成功的收回）、`outstanding_amount` 與 `hold_reason`；店家以 `payment_orders.store_id` 判定，別家店的訂單回 `NotFound`（與沒有付款的訂單不分）；淨額與 `outstanding_amount` 在同一個 `db.InReadSnapshot` 內讀。`api/` 刪掉的 `GetMyOrderEarningsResponse.entries` 欄號與名稱 `reserved`。撥款到銀行由金流商處理，以唯讀內嵌元件呈現（規格 `accounts.md`）。

## 收入明細不一致進後台待辦（2026-12-25）

| 機制 | 必要條件 | 今天是否成立 | 決定 |
|---|---|---|---|
| 待辦是對擁有者事實的查詢，不另存（ADR `2026-10-20-admin-review-queue`） | 事實能在讀取時便宜地算出 | 不成立：核對要加總全部訂單的明細與扣項 | 每日核對把結果存成 `earnings_mismatches`，`pub_review_items` 讀它；下次核對一致時刪列 |
| 核對一次至多回 100 張 | 只限制 log 量 | 只對 log 成立：用它決定哪些已解決會把超出的部分誤結案 | 同一個語句對全部不一致寫入與結案，只有回傳給 log 的列限 100 |

## 收入明細、餘額與轉入紀錄的沿用（2026-12-25）

| 機制 | 必要條件 | 今天是否成立（依據） | 決定 |
|---|---|---|---|
| 明細主鍵沿用 UUIDv7 | 游標以時間加 ID 排序要穩定 | 成立：`StoreEarningsEntries` 依 `(created_at, id)`，索引 `earnings_entries_store` | 沿用 |
| 明細複製 `store_id` | 依店家分頁與加總要有店家鍵的索引；複製值要恆等於訂單的店家 | 成立：`store_id` 只有 `UpdatePaymentOrderTerms` 會改，只在付款重開（`CREATE_FAILED`、`CANCELED`）時，當時沒有入帳事實、沒有明細。沒有 DB 約束 | 沿用；訂單改店家的路徑放寬時要先擋有明細的訂單 |
| `movements.updated_at` 當轉帳成功時間 | 成功後的列不再被更新，否則移動換月份 | 成立：`movements.sql` 每個 `UPDATE` 的 `WHERE` 都限定 `CALLING`、`ANOMALY`、`FAILED`。沒有測試或約束守 | 沿用；新增會改成功列的查詢前改成專屬的 `succeeded_at` 欄 |
| 扣項金額沿用 `refund_deductions`、`dispute_deductions`；已確定狀態、事實未到與保守應得在檢視定義一次 | 金額規則只有一份 | 成立：`accepted`、`estimated_amount` 在 `refund_deductions`，`facts_known`、`conservative`、`confirmed` 在 `order_entitlements` | 沿用。每日核對讀同一組檢視，檢視算錯不在核對範圍 |
| 只增不改用 trigger 擋 | 明細改寫要在任何寫入路徑都失敗 | 成立：`TestEarningsEntriesCannotBeChangedOrDeleted` | 沿用 |
| 每日核對沿用模組的 River 定期工作 | 一天一次的延遲可接受；一次跑得完（worker 逾時 5 分鐘） | 成立（資料量為零）；成長見下段 | 沿用 |
| 餘額讀取時計算，不存餘額表 | 單一店家的成功訂單數小到開頁時算得動 | 推定成立（沒有量測；系統未上線） | 沿用，觸發條件見下段 |
| 撥款唯讀元件的 session 沿用開通的內嵌 session 做法 | 呼叫端能內嵌、帳戶已建立；session 每次新建、不存 | 成立：前置條件與開通相同（規格 `accounts.md`），只開唯讀元件（`TestThePayoutViewSessionNeverEnablesPayoutActions`） | 沿用；能力宣告的 enum 改名 `EmbeddedRuntime`，兩個方法共用 |

### 讀取成本與改設計的觸發條件

餘額、轉入紀錄與每日核對的工作量隨歷史訂單數成長，沒有上限：餘額每次對該店全部成功訂單各算一次；轉入紀錄先合併排序該店全部移動再取一頁；每日核對掃全部訂單。以下門檻都是估計，沒有量測：

| 量測 | 觸發值（估計） | 觸發後 |
|---|---|---|
| 單一店家的成功付款訂單數：`payment_orders` 連 `payments.status = 'SUCCEEDED'` 依 `store_id` 計數 | 5,000 | 以接近的資料量跑 `EXPLAIN ANALYZE`，餘額查詢超過 200 ms 就改成快照（已了結訂單的合計存起來、只重算未了結的訂單） |
| 同上的查詢，實際耗時 | 200 ms | 同上 |
| 每日核對的耗時：`river_job` 中 `payment.earnings_check` 的 `finalized_at - attempted_at` | 60 秒（逾時的五分之一） | 改成只核對上次之後有變動的訂單，另排低頻的全量核對 |

