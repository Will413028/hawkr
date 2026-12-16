# 內部技術碼

前端不需要知道的後端內部技術值。僅用於後端微服務間通訊或內部流程控制。

---

## IdempotencyRequestStatus

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: product
- **DB 儲存欄位**: idempotency_requests.status（存 Value）
- **說明**: 冪等性請求處理狀態

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| IN_PROGRESS | IN_PROGRESS | 8001 | IN_PROGRESS | 請求處理中 |
| SUCCEEDED | SUCCEEDED | 8002 | SUCCEEDED | 請求成功 |
| FAILED | FAILED | 8003 | FAILED | 請求失敗 |

---

## StockTxPhase

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: product, order
- **DB 儲存欄位**: stock_transaction.operation / stock_tx_records.phase（存 Value）
- **說明**: 庫存交易操作階段

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| DEDUCT | DEDUCT | DEDUCT | 扣減 | 庫存扣減 |
| RESTORE | RESTORE | RESTORE | 回補 | 庫存回補 |

---

## StockTxStatus

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: product, order
- **DB 儲存欄位**: stock_tx_records.status（存 Value）
- **說明**: 庫存交易執行狀態

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| INIT | INIT | 8911 | 初始化 | 交易已建立 |
| SUCCESS | SUCCESS | 8912 | 成功 | 交易執行成功 |
| FAILED | FAILED | 8913 | 失敗 | 交易執行失敗 |
| MANUAL_INTERVENTION | MANUAL_INTERVENTION | 8914 | 需人工介入 | 異常需人工處理 |
| COMPENSATED | COMPENSATED | 8915 | 已補償 | DEDUCT 已回滾並補償完成（終態，不再被補償 Worker 重撈） |

> **2026-04-08 變更**：value 從 code 字面（"INIT"/"SUCCESS"/...）改為數字（8911-8914），對齊 8000 段內部技術碼數字化原則。`stock_transaction.status` / `stock_tx_records.status` DB 欄位需要 backfill 既有資料（舊 23 筆 'SUCCESS' → '8912' 等）。

---

## StockOperationStatus

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: product, order
- **DB 儲存欄位**: 無（gRPC 回應契約值）
- **說明**: Product Service 庫存操作結果狀態，供 Order Service / Worker 依值分支判斷

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SUCCESS | SUCCESS | SUCCESS | 成功 | 庫存操作成功 |
| INSUFFICIENT_STOCK | INSUFFICIENT_STOCK | INSUFFICIENT_STOCK | 庫存不足 | SKU 庫存不足，附帶不足明細 |
| ALREADY_APPLIED | ALREADY_APPLIED | ALREADY_APPLIED | 已重複套用 | 相同 stock_tx_id 已處理，視為冪等成功 |
| NOOP_NOT_FOUND | NOOP_NOT_FOUND | NOOP_NOT_FOUND | 無需處理 | 找不到對應 stock_tx_id，視為補償成功 |
| SYSTEM_ERROR | SYSTEM_ERROR | SYSTEM_ERROR | 系統錯誤 | 非業務錯誤，需重試或人工介入 |

---

## PaymentEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: payment, order
- **DB 儲存欄位**: 無（MQ routing key）
- **說明**: 支付事件 MQ 類型（Value 同時作為 routing key）
- **特殊方法**: 無（routing key 直接用 enum.value()，依[踩坑與變遷紀錄.md](./pitfalls-and-change-history.md) 教訓 2）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PAYMENT_SUCCESS | PAYMENT_SUCCESS | payment.success | 付款成功 | 交易付款成功 |
| PAYMENT_FAILED | PAYMENT_FAILED | payment.failed | 付款失敗 | 交易付款失敗 |
| PAYMENT_EXPIRED | PAYMENT_EXPIRED | payment.expired | 付款逾期 | 交易逾期未付款 |
| PAYMENT_CLOSED | PAYMENT_CLOSED | payment.closed | 交易關閉 | 交易主動關閉 |
| PAYMENT_CONFLICT | PAYMENT_CONFLICT | payment.conflict | 狀態衝突 | 同步與 Webhook 結果不一致 |
| REFUND_SUCCEEDED | REFUND_SUCCEEDED | refund.succeeded | 退款成功 | 退款處理成功 |
| REFUND_FAILED | REFUND_FAILED | refund.failed | 退款失敗 | 退款處理失敗 |

---

## OutboxEventStatus

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: payment, order
- **DB 儲存欄位**: payment outbox 與 order_outbox 的 status（皆存 Value）
- **說明**: Outbox pattern 投遞狀態，由 payment 與 order 共用。
- **歷史背景**: 2026-04-08 從 plain Java enum (`OutboxStatus`，原為 `int code`) 升級為 CodeMeta String value；同日由 `WebhookOutboxStatus` 重命名為 `OutboxEventStatus` 以涵蓋 payment-service §2A.6 重複付款 outbox 使用情境。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PENDING | PENDING | 8221 | 待投遞 | 待 MQ 投遞 |
| SENT | SENT | 8222 | 已投遞 | 已成功投遞至 MQ |
| FAILED | FAILED | 8223 | 投遞失敗 | 投遞失敗，可重試 |
| DEAD | DEAD | 8224 | 已死信 | 重試上限後進入死信 |

---

## WebhookProvider

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: payment
- **DB 儲存欄位**: payment_webhooks.webhook_type（存 Value）
- **說明**: 付款 webhook 的服務商分類，回答「這筆 webhook 來自哪個服務商」。
- **歷史背景**: 2026-04-08 從 `payment-service/adapter/webhook/WebhookType` plain Java enum 升級為 CodeMeta。預留未來支援其他金流商時新增 enum 值。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PAYUNI | PAYUNI | 8241 | 統一金流 | PayUni（統一金流）所有 webhook |

> ⚠️ 本 enum 的 provider value 與 MQ 事件 envelope 的 `provider` 欄是不同值域，兩者不得互相填值。

---

## MembershipEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: buyer, seller, ai
- **DB 儲存欄位**: MQ event envelope `event_type`（存 Value）
- **說明**: Buyer／seller Membership 的 canonical event type。Value 使用 UPPER_SNAKE_CASE；domain routing key 由 `pkg/mq`／服務 topology 管理，不放進 enum。
- **歷史背景**: 2026-09 新建，配合 62 共通 MembershipEventEnvelope；禁止各服務另立 buyer/seller envelope 或硬編 event type。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| MEMBERSHIP_ENTITLEMENTS_CHANGED | MEMBERSHIP_ENTITLEMENTS_CHANGED | MEMBERSHIP_ENTITLEMENTS_CHANGED | 會員權益變更 | current membership period 或 immediate feature overlay 改變 |
| MEMBERSHIP_ENTITLEMENT_REVISION_PUBLISHED | MEMBERSHIP_ENTITLEMENT_REVISION_PUBLISHED | MEMBERSHIP_ENTITLEMENT_REVISION_PUBLISHED | 權益版本發布 | plan 的 immutable entitlement revision 發布 |
| MEMBERSHIP_PERIOD_STARTED | MEMBERSHIP_PERIOD_STARTED | MEMBERSHIP_PERIOD_STARTED | 會員週期開始 | 新的 canonical membership period 建立 |
| MEMBERSHIP_CHANGE_REQUESTED | MEMBERSHIP_CHANGE_REQUESTED | MEMBERSHIP_CHANGE_REQUESTED | 會員變更申請 | NEXT_PERIOD 或待付款 membership change 建立 |
| MEMBERSHIP_CANCELED | MEMBERSHIP_CANCELED | MEMBERSHIP_CANCELED | 會員取消 | membership 或 provider 取消完成 |

---

---

## AfterSaleAuditActor

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_audit_logs.actor_type（存 Value）
- **說明**: 售後稽核日誌操作者類型。獨立於 AccountType（前者表「稽核行為的觸發者」，後者表「使用者帳號類型」）。
- **歷史背景**: 2026-04-07 從 AfterSalesConstants.ACTOR_* 抽出。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| BUYER | BUYER | 8401 | 買家 | 買家行為觸發 |
| SELLER | SELLER | 8402 | 賣家 | 賣家行為觸發 |
| SYSTEM | SYSTEM | 8403 | 系統 | 排程/Worker 觸發 |
| ADMIN | ADMIN | 8404 | 管理員 | 平台管理員/ops 行為觸發（含 retry API、申訴裁決等） |

---

## AfterSaleAuditAction

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_audit_logs.action（存 Value）
- **說明**: 售後稽核日誌動作類型。
- **歷史背景**: 2026-04-07 從 AfterSalesConstants.ACTION_* 抽出。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| CREATE_CASE | CREATE_CASE | 8501 | 建立案件 | 買家申請售後 |
| SUPPLEMENT_EVIDENCE | SUPPLEMENT_EVIDENCE | 8502 | 補充證據 | 補上傳證據照片 |
| CANCEL_CASE | CANCEL_CASE | 8503 | 取消案件 | 買家撤銷申請 |
| RESOLVE_RETURN_REFUND | RESOLVE_RETURN_REFUND | 8505 | 同意退貨退款 | 賣家決策 |
| RESOLVE_PARTIAL_REFUND | RESOLVE_PARTIAL_REFUND | 8506 | 部分退款 | 賣家決策 |
| RESOLVE_FULL_REFUND_NO_RETURN | RESOLVE_FULL_REFUND_NO_RETURN | 8507 | 全額退款（免退貨） | 賣家決策 |
| RESOLVE_COUPON_COMPENSATION | RESOLVE_COUPON_COMPENSATION | 8508 | 補償優惠券 | 賣家決策 |
| RESOLVE_REJECT | RESOLVE_REJECT | 8509 | 拒絕售後 | 賣家決策 |
| CONFIRM_RETURN_RECEIPT | CONFIRM_RETURN_RECEIPT | 8510 | 確認收退貨 | 賣家確認 |
| CANCEL_SHIPMENT | CANCEL_SHIPMENT | 8511 | 取消出貨 | 賣家取消 |
| REFUND_SUCCEEDED | REFUND_SUCCEEDED | 8513 | 退款成功 | 系統 |
| REFUND_FAILED | REFUND_FAILED | 8514 | 退款失敗 | 系統 |
| REFUND_MANUAL_INTERVENTION | REFUND_MANUAL_INTERVENTION | 8515 | 退款需人工 | 系統 |
| CANCEL_REFUND_SUCCEEDED | CANCEL_REFUND_SUCCEEDED | 8516 | 取消退款成功 | 系統 |
| RETURN_IN_TRANSIT | RETURN_IN_TRANSIT | 8517 | 退貨運送中 | 系統 |
| RETURN_DELIVERED | RETURN_DELIVERED | 8518 | 退貨已送達 | 系統 |
| RETURN_ABNORMAL | RETURN_ABNORMAL | 8519 | 退貨異常 | 系統 |
| RETURN_TIMEOUT_ESCALATED | RETURN_TIMEOUT_ESCALATED | 8520 | 退貨逾時升級 | 系統（**Deprecated 2026-06-15**：原 30 天逾時只寫 audit log 流程；新流程於 status=20 自動關案改寫 RETURN_TIMEOUT_AUTO_CLOSED(8528)。enum 保留作歷史相容，新寫入不再使用） |
| AUTO_CANCEL_PROCESSING_TIMEOUT | AUTO_CANCEL_PROCESSING_TIMEOUT | 8521 | 逾期自動取消 | 系統排程：賣家逾期未處理訂單，自動取消出貨 |
| AUTO_CONFIRM_RECEIPT | AUTO_CONFIRM_RECEIPT | 8526 | 自動確認收貨 | 系統排程：賣家未於 auto_confirm_at 期限內確認收貨，scheduler 自動確認並啟動退款 |
| FORCE_CONFIRM_RECEIPT | FORCE_CONFIRM_RECEIPT | 8527 | Admin 強制確認收貨 | Admin 介入：PayUni 漏發送達 / 物流失敗 / 賣家失聯，強制推進 status→30 並啟動退款（extra 含 reason、priorStatus）|
| RETURN_TIMEOUT_AUTO_CLOSED | RETURN_TIMEOUT_AUTO_CLOSED | 8528 | 退貨待寄回逾時自動關案 | 系統（ReturnTimeoutWorker）：buyer 進入 RETURN_PENDING(20) 後逾 ship_back_deadline_at 未寄回，CAS 自動推進至 AUTO_COMPLETED_RETURN_PENDING_TIMEOUT(33)，退款資格解除；extra 含 shipBackDeadlineAt、returnPendingAt（= deadline - timeoutDays） |
| CANCELLED_BY_CONFIRM_RECEIPT | CANCELLED_BY_CONFIRM_RECEIPT | 8529 | 確認收貨自動取消 | 系統（order-service confirmReceipt 同步觸發 #1225）：買家於售後待處理階段（PENDING(0)）主動確認收貨，aftersales CAS 自動推進至 CANCELLED_BY_CONFIRM_RECEIPT(71)；actor=buyer；extra 含 orderNo、priorStatus。與買家手動撤銷 CANCEL_CASE(8503) 區分（前者由確認收貨副作用觸發） |

---

## AfterSaleEvidenceType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: Yes —— Gateway `evidence[].evidenceType` 直接把 Value 送到前端（`gateway/internal/handler/aftersales.go:152`），前端必須解讀 8601/8602
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_evidence.evidence_type（存 Value）
- **說明**: 售後證據類型。
- **歷史背景**: 2026-04-07 從 AfterSalesConstants.EVIDENCE_TYPE_* 抽出。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PHOTO | PHOTO | 8601 | 照片 | 證據照片（買家申請/補件時上傳） |
| INSPECTION_PHOTO | INSPECTION_PHOTO | 8602 | 驗貨照片 | 賣家確認收貨時上傳的驗貨照片（支持驗貨扣款） |

---

## OrderEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: order, shipping, aftersales, im, seller, product
- **DB 儲存欄位**: 無（MQ event_type metadata）
- **說明**: 訂單事件 MQ 類型，由 `OrderEventPublisher` 發布到 `hawkr.order` exchange。🔴 **本 enum 的 `Value` 欄是點分式 routing key**（`order.paid`），`Code` 才是 UPPER_SNAKE（`ORDER_PAID`）——`OrderCompletionTxHandler` 傳給 publisher 的正是 `.value()`，也就是點分式。⚠️ **repo 內兩種 `Value` 慣例並存**：本 enum（Java 領域）的 `Value` 是 routing key；Go 領域的 `InvoiceEventType`／`BuyerEventType`／`SocialEventType` 的 `Value` 是 UPPER_SNAKE 的 event_type，routing key 另寫在 `pkg/mq/exchanges.go`。新增列一律跟**該 enum 自己的**慣例，不要跨領域套用。
- **歷史背景**: 2026-04-07 新建。原本 6 個 event_type 散布為 `MqConstants.EVENT_TYPE_ORDER_*` 字面字串常數，違反 §15.2「跨服務語意必須在 common-core/utils/code/」，且未在 CodeMeta markdown 登記。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| ORDER_PAID | ORDER_PAID | order.paid | 訂單已付款 | 付款成功，觸發 Shipping Service 自動建單 |
| ORDER_COMPLETED | ORDER_COMPLETED | order.completed | 訂單已完成 | 訂單流程結束，觸發下游撥款 |
| PAYOUT_COMPLETED | PAYOUT_COMPLETED | payout.completed | 撥款完成 | 平台撥款指示成功後通知賣家款項已入帳（GrantPaymentWorker emit，#1286）|
| ORDER_CANCELLED | ORDER_CANCELLED | order.cancelled | 訂單取消 | 觸發 Product Service 非同步庫存歸還 |
| ORDER_DELIVERED | ORDER_DELIVERED | order.delivered | 訂單已送達 | 物流送達，通知前端/推播 |
| ORDER_RECEIPT_CONFIRMED | ORDER_RECEIPT_CONFIRMED | order.receipt.confirmed | 確認收貨 | 通知 Shipping Service 標記 receipt_confirmed |
| ORDER_SALES_ACCUMULATED | ORDER_SALES_ACCUMULATED | order.sales.accumulated | 訂單銷量累計 | 付款成功時發出，product-service 依 productId 累計 sales_count（見 [35 設計書](../detailed-design/35-product-sort-and-sales-count-detailed-design.md)） |
| ORDER_REFUND_FINALIZED | ORDER_REFUND_FINALIZED | order.refund.finalized | 訂單退款落定 | 訂單層唯一權威退款事件，三個發布點皆在 order-service 交易內落 order_outbox；invoice-service 據此判定作廢／折讓（58 §6.3.2.3） |

---

---

## AfterSalesEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: aftersales, order
- **DB 儲存欄位**: 無（MQ routing key）
- **說明**: 售後事件 MQ 類型（Value 同時作為 routing key），由 `AfterSalesEventPublisherImpl` 發布到 `aftersales.events` exchange。Order Service `AfterSalesCountdownConsumer` 依不同 routing key 暫停或恢復訂單 60h 自動完成倒數。
- **歷史背景**: 2026-05-20 新建。原 17 個 routing key 散落於 `MqConstants.ROUTING_KEY_AFTERSALES_*`，違反 enum 集中規範。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| REFUND_COMPLETED | REFUND_COMPLETED | aftersales.refund.completed | 退款完成 | 售後退款任務完成 |
| CANCEL_COMPLETED | CANCEL_COMPLETED | aftersales.cancel.completed | 取消出貨完成 | 賣家取消出貨流程完成 |
| APPEAL_SUBMITTED | APPEAL_SUBMITTED | aftersales.appeal.submitted | 申訴提交 | 買家提交平台申訴 |
| PLATFORM_DECISION_MADE | PLATFORM_DECISION_MADE | aftersales.platform_decision.made | 平台仲裁決策 | 平台仲裁決策做出 |
| CASE_AUTO_REJECTED | CASE_AUTO_REJECTED | aftersales.case.auto_rejected | 自動拒絕 | §5.10 賣家處理逾期自動代為拒絕 |
| CASE_AUTO_ESCALATED | CASE_AUTO_ESCALATED | aftersales.case.auto_escalated | 自動升級 | §5.10 賣家處理逾期自動升級至平台 |
| CASE_APPLIED | CASE_APPLIED | aftersales.case.applied | 案件已申請 | 買家提出售後申請 |
| CASE_RETURN_APPROVED | CASE_RETURN_APPROVED | aftersales.case.return_approved | 退貨已核准 | 賣家核准退貨 |
| CASE_REFUND_APPROVED | CASE_REFUND_APPROVED | aftersales.case.refund_approved | 退款已核准 | 賣家核准退款 |
| CASE_COUPON_COMPENSATED | CASE_COUPON_COMPENSATED | aftersales.case.coupon_compensated | 優惠券補償 | 賣家以優惠券補償 |
| CASE_REJECTED | CASE_REJECTED | aftersales.case.rejected | 案件已拒絕 | 賣家主動拒絕 |
| CASE_CANCELLED_BY_BUYER | CASE_CANCELLED_BY_BUYER | aftersales.case.cancelled_by_buyer | 買家取消案件 | 買家主動取消售後申請 |
| CASE_CANCELLED_BY_CONFIRM_RECEIPT | CASE_CANCELLED_BY_CONFIRM_RECEIPT | aftersales.case.cancelled_by_confirm_receipt | 確認收貨取消案件 | 買家於售後待處理階段（PENDING(0)）主動「確認收貨」，aftersales 同步 CAS 終結案件至 CANCELLED_BY_CONFIRM_RECEIPT(71)（#1225）；經 publishCaseTransitionWithContext 自動補發 seller.after_sale.updated realtime + 通知賣家。訂單隨後完成，故 order-service 不需據此恢復倒數（倒數已隨案件終結而與已完成訂單無關） |
| CASE_RETURN_RECEIVED | CASE_RETURN_RECEIVED | aftersales.case.return_received | 退貨已收件 | 賣家收到退貨包裹 |
| CASE_RETURN_AT_STORE_24H | CASE_RETURN_AT_STORE_24H | aftersales.case.return_at_store_24h | 超商待取剩 24h | 超商待取剩餘 24 小時未取貨預警 |
| CASE_RETURN_DELIVERED_24H | CASE_RETURN_DELIVERED_24H | aftersales.case.return_delivered_24h | 確認收貨剩 24h | 賣家確認收貨剩餘 24 小時未操作預警 |
| CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT | CASE_AUTO_COMPLETED_STORE_PICKUP_TIMEOUT | aftersales.case.auto_completed_store_pickup_timeout | 超商待取逾時自動完成 | 賣家逾 72h 未從超商取回退貨包裹，系統自動確認收貨並退款 |
| CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT | CASE_AUTO_COMPLETED_CONFIRM_RECEIPT_TIMEOUT | aftersales.case.auto_completed_confirm_receipt_timeout | 確認收貨逾時自動完成 | 賣家逾 48h 未確認收貨，系統自動確認收貨並退款 |
| CASE_RETURN_PENDING_24H | CASE_RETURN_PENDING_24H | aftersales.case.return_pending_24h | 待寄回剩 24h | 買家於 RETURN_PENDING(20) 距 ship_back_deadline_at 剩 24h 仍未寄出，ReturnTwentyFourHourWarnScheduler D-1 預警 FCM（推目標 = 買家）；冪等靠 notification 端 notifications_inbox_dedup_idx（reference_id = case_return_pending_24h_#{case_no}）；warned_ship_back_24h_at 為事後記錄非閘門，見 issue #2294 §1-3 |
| CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT | CASE_AUTO_COMPLETED_RETURN_PENDING_TIMEOUT | aftersales.case.auto_completed_return_pending_timeout | 待寄回逾時自動關案 | 買家逾 ship_back_deadline_at（預設 7 天）未寄回，ReturnTimeoutWorker CAS 自動推進 20→33，退款資格解除；通知買賣雙方（買家 visible：「逾時未寄回，退款資格已解除」；賣家 visible：「售後案件已關閉，款項照常撥付」）；同時通知 order-service 嘗試恢復倒數 |

---

## BuyerEventType

> 擁有者：buyer（A3a）；單體與新契約用模組的型別與 proto，本段只服務還沒搬進單體的舊契約。

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: buyer, product
- **DB 儲存欄位**: `product.favorite_count_event_dedup.event_type`（product-service 消費端寫入 UPPER_SNAKE_CASE value；見 [02 §3.5.1](../detailed-design/02-product-service-detailed-design.md)）
- **說明**: 買家領域 MQ 事件類型。Code 與 Value 一致（UPPER_SNAKE_CASE），與 routing key 不同 — routing key 為點分式 `buyer.favorite.added` / `buyer.favorite.removed`，寫於 `pkg/mq/exchanges.go`；event_type 僅作 metadata 與 dedup 表索引欄位。對齊 [OrderEventType](#OrderEventType) 設計。
- **歷史背景**: 2026-06 新建，取代既有孤兒 routing key `product.favorited`（exchange `hawkr.content`）；同時補上 `RemoveFavorite` 缺漏的 publish 邏輯。命名對齊 `{publisher_service}.{domain}.{action}` SSOT 規則，主體 / publisher 一致。
- **特殊方法**: 無
- **相關設計書**: [02 §5.14](../detailed-design/02-product-service-detailed-design.md) / [36 §3.6a](../detailed-design/36-mq-and-event-catalog.md) / `backend/docs/modules/buyer.md`

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| BUYER_FAVORITE_ADDED | BUYER_FAVORITE_ADDED | BUYER_FAVORITE_ADDED | 買家新增收藏 | Routing key `buyer.favorite.added`；product-service consume 後 `product.favorite_count += 1` |
| BUYER_FAVORITE_REMOVED | BUYER_FAVORITE_REMOVED | BUYER_FAVORITE_REMOVED | 買家取消收藏 | Routing key `buyer.favorite.removed`；product-service consume 後 `product.favorite_count -= 1`（DB CHECK 防負值） |

---

## SellerEventType

> 擁有者：seller（A3b）；單體與新契約用模組的型別與 proto，本段只服務還沒搬進單體的舊契約。

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: seller, product, order, notification, im
- **DB 儲存欄位**: 無（僅 MQ payload metadata；product 端消費靠 ACTIVE-scoped 更新天然冪等，不寫 dedup 表；`SELLER_SUSPENDED`/`SELLER_UNSUSPENDED` 各下游 consumer 冪等機制見對應服務設計書，46 §8.4）
- **說明**: 賣家領域 MQ 事件類型。Code 與 Value 一致（UPPER_SNAKE_CASE），與 routing key 不同 — routing key 為點分式 `seller.deleted` / `seller.suspended` / `seller.unsuspended`，寫於 `pkg/mq/exchanges.go`；event_type 僅作 metadata。對齊 [BuyerEventType](#BuyerEventType) / [OrderEventType](#OrderEventType) 設計。
- **歷史背景**: 2026-06 新建，配合賣家自助刪除時批次下架名下商品（product-service 消費 `seller.deleted` → ACTIVE 商品改 INACTIVE）。2026-07 加入 `SELLER_PROFILE_CHANGED`（#1426 方案 A，evict cart-service 的 `seller:meta` 快取），2026-12 隨 cart-service 刪除（B6-5）移除。同月加入 `SELLER_SUSPENDED` / `SELLER_UNSUSPENDED`（46 號設計書賣家停權連動 saga）。
- **特殊方法**: 無
- **相關設計書**: [02 §4.3](../detailed-design/02-product-service-detailed-design.md) / [36 §3.6f](../detailed-design/36-mq-and-event-catalog.md) / [46 §5](../detailed-design/46-seller-capability-authorization-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SELLER_SUSPENDED | SELLER_SUSPENDED | SELLER_SUSPENDED | 賣家帳號停權 | Routing key `seller.suspended`；product/order/notification/im consume 後分別下架 ACTIVE 商品（可逆快照）/ 批次取消未付款訂單（`OrderCancelReason.SELLER_SUSPENDED`）/ 通知賣買雙方 / 斷 WS（46 §5） |
| SELLER_UNSUSPENDED | SELLER_UNSUSPENDED | SELLER_UNSUSPENDED | 賣家帳號解除停權 | Routing key `seller.unsuspended`；下游 consumer 依可逆快照精準還原停權前狀態（46 §5） |

---

## SellerWorkspaceEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: order-service / aftersales-service（producer）；gateway（consumer，SSE event routing 用途，Go 端不 import Java enum）
- **DB 儲存欄位**: 無（僅 MQ payload metadata）
- **說明**: 賣家工作區 realtime invalidation 事件 MQ 類型。Code 與 Value 一致（UPPER_SNAKE_CASE），與 routing key 不同 — routing key 為點分式 `seller.order.updated` / `seller.after_sale.updated`，寫於 `MqConstants` / `pkg/mq/exchanges.go`；event_type 僅作 metadata。對齊 [BuyerEventType](#BuyerEventType) / [SellerEventType](#SellerEventType) 設計。發布到 `hawkr.seller_workspace` exchange，唯一 consumer 為 gateway SSE（推賣家 web 訂單管理頁，[B-207] #1181）。
- **特殊方法**: 無
- **歷史背景**: 2026-06-29 新建（[B-207] #1181）。賣家網站訂單管理頁需即時同步後端 webhook / 排程 / 售後造成的 order / after-sale 狀態變更；沿 [41 號設計書](../detailed-design/41-realtime-sse-push-platform-detailed-design.md) 新增第 3 個 SSE channel。
- **相關設計書**: [41 §四之二](../detailed-design/41-realtime-sse-push-platform-detailed-design.md) / [36 §3.6i](../detailed-design/36-mq-and-event-catalog.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SELLER_ORDER_UPDATED | SELLER_ORDER_UPDATED | SELLER_ORDER_UPDATED | 賣家訂單狀態更新 | Routing key `seller.order.updated`；order-service 所有 order 狀態 commit 後發布，gateway SSE 推賣家訂單管理頁刷新 |
| SELLER_AFTER_SALE_UPDATED | SELLER_AFTER_SALE_UPDATED | SELLER_AFTER_SALE_UPDATED | 賣家售後狀態更新 | Routing key `seller.after_sale.updated`；aftersales-service case 狀態流轉後發布，gateway SSE 推賣家售後列表刷新 |

---

## SocialEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: social, notification, gateway
- **DB 儲存欄位**: 無（MQ payload metadata 與 gateway SSE event name 來源）
- **說明**: 社群領域 MQ 事件類型，由 social-service `publisher.go` 發布到 `hawkr.content` exchange。Code 與 Value 一致（UPPER_SNAKE_CASE），與 routing key 不同 — routing key 為點分式 `comment.created` / `post.liked` 等，寫於 `pkg/mq/exchanges.go`；event_type 僅作 metadata。對齊 OrderEventType / BuyerEventType 設計。
- **歷史背景**: 2026-06 新建。原 social-service 既有 6 個事件（PostCreated / CommentCreated / PostLiked / CommentReplied / CommentLiked / PostHiddenByPlatform）以字面值散落於 publisher 程式碼，違反[MQ 與事件管理規範](../dev-guidelines/mq-and-event-management-guidelines.md)的集中管理要求；本期建立 SSOT 並補充 3 個新事件（CommentUpdated / CommentDeleted / CommentLikeChanged）支援 [41 號設計書](../detailed-design/41-realtime-sse-push-platform-detailed-design.md) 留言 realtime 同步。
- **特殊方法**: 無
- **相關設計書**: [36 §3.6d](../detailed-design/36-mq-and-event-catalog.md) / [41](../detailed-design/41-realtime-sse-push-platform-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| POST_CREATED | POST_CREATED | POST_CREATED | 貼文已建立 | Routing key `post.created`；notification-service 對追蹤者推播 |
| POST_LIKED | POST_LIKED | POST_LIKED | 貼文已按讚 | Routing key `post.liked`；notification-service 對作者推播 |
| POST_HIDDEN_BY_PLATFORM | POST_HIDDEN_BY_PLATFORM | POST_HIDDEN_BY_PLATFORM | 貼文已被平台隱藏 | Routing key `post.hidden_by_platform`（既有 `pkg/mq/exchanges.go::RoutingKeyPostHiddenByPlatform`）；admin 隱藏審核違規內容 |
| COMMENT_CREATED | COMMENT_CREATED | COMMENT_CREATED | 留言已建立（top-level） | Routing key `comment.created`；notification 對貼文作者推播 + gateway SSE 推到所有訂閱該 post 的 client；payload 含 nested CommentDTO（fat event） |
| COMMENT_REPLIED | COMMENT_REPLIED | COMMENT_REPLIED | 留言已回覆 | Routing key `comment.replied`；notification 對被回覆者推播 + gateway SSE；payload 同 fat |
| COMMENT_UPDATED | COMMENT_UPDATED | COMMENT_UPDATED | 留言已編輯 | Routing key `comment.updated`；gateway SSE 推到該 post 訂閱者；無 notification consumer |
| COMMENT_DELETED | COMMENT_DELETED | COMMENT_DELETED | 留言已刪除 | Routing key `comment.deleted`；gateway SSE 推到該 post 訂閱者；無 notification consumer |
| COMMENT_LIKE_CHANGED | COMMENT_LIKE_CHANGED | COMMENT_LIKE_CHANGED | 留言按讚數變化（含 LIKE / UNLIKE） | Routing key `comment.like_changed`；**取代 COMMENT_LIKED**（2026-06 直接刪除舊 enum 無過渡期）；gateway SSE 推 likeCount + action；notification 改訂閱本 routing key 過濾 action=LIKE 才推播 |
| COUNTER_DELTA | COUNTER_DELTA | COUNTER_DELTA | 非同步 counter 維護（post/comment 的 comment_count / like_count / reply_count +1/-1） | Routing key `counter.delta`（2026-07-31 新增）；social-service 自身消費（queue `social.counter.delta`），取代原本同步 Incr/Decr 呼叫；**非冪等**，10 分鐘 reconciler 兜底 |

---

## ProductEventType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: product, buyer, notification
- **DB 儲存欄位**: 無（MQ payload metadata）;`restock_event_dedup.event_type` 可選審計欄位（未必落表，由 dedup PK = event_id 即可保冪等）
- **說明**: 商品領域 MQ 事件類型，全部由 product-service 的 `ProductEventPublisher` 發布到 `hawkr.product` exchange。Code 與 Value 一致（UPPER_SNAKE_CASE），與 routing key 不同 — routing key 為點分式（`product.restock` / `product.restock.target` / `product.certification.*`），Java 側寫於 `MqConstants`、Go 側寫於 `pkg/mq/exchanges.go`。對齊 OrderEventType / BuyerEventType / SocialEventType / NotificationEventType 設計。⚠️ `PRODUCT_CERTIFICATION_VERIFY_REQUESTED` 是本 exchange 上**第一個「自己 publish、自己 consume」**的事件（product-service 現有 8 條 queue 全部消費別人的 exchange），它的 queue `product.certification.verify` **必須在同一個 PR 內登記進 `infra/mq/topology/topology.yaml`**——服務端已 passive declare，漏登記＝訂閱靜默失效（不 crash、不進 DLQ、無告警），而 queue 登記與 `topology.yaml` 是否一致**沒有任何 CI gate**（Go 與 Java 都一樣），只能靠 review。
- **歷史背景**: 2026-06 新建。product-service 既往無 MQ producer（02 §4.3.2 前版本明寫「目前 Product Service 尚未發布 MQ 事件」），本期首次成為 producer 為支援 #942「售完商品到貨通知」feature。2026-08 隨 #2755（商品認證申請與審核）新增四個 `PRODUCT_CERTIFICATION_*` 事件，同時讓 product-service 首次成為自己 exchange 的 consumer。
- **特殊方法**: 無
- **相關設計書**: [02 §4.3.2 / §5.13b](../detailed-design/02-product-service-detailed-design.md) / `backend/docs/modules/buyer.md` / [36 §3.6h](../detailed-design/36-mq-and-event-catalog.md) / [19 §12](../detailed-design/19-certification-verification-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PRODUCT_RESTOCK | PRODUCT_RESTOCK | PRODUCT_RESTOCK | 商品補貨 | Routing key `product.restock`；product-service `StockService.cascadeProductStock` 偵測 stock 0→>0 transition 或 `UpdateSellerProductStatus` 4003→4004 + stock>0 時，spring afterCommit publish；單體 buyer 模組的 legacy consumer（`internal/legacy/buyerconsumer`）接後 fan-out |
| PRODUCT_RESTOCK_TARGET | PRODUCT_RESTOCK_TARGET | PRODUCT_RESTOCK_TARGET | 補貨通知目標（per-subscriber） | Routing key `product.restock.target`；單體 buyer 模組（`internal/legacy/buyerrelay`）對每個 ACTIVE 訂閱者發一條；notification-service template-driven consumer 自動寫 inbox + 推 FCM；reference_id_template=`restock_#{subscriptionId}` 保 inbox 端冪等（fan-out retry 安全）|
| PRODUCT_CERTIFICATION_VERIFY_REQUESTED | PRODUCT_CERTIFICATION_VERIFY_REQUESTED | PRODUCT_CERTIFICATION_VERIFY_REQUESTED | 認證背景查驗請求 | Routing key `product.certification.verify.requested`；認證申請列建立後 afterCommit publish，**由 product-service 自己**消費（queue `product.certification.verify`，Java manual-ack ⇒ topology 走 `dlq:` 不走 `retry:`）去打政府 API 並寫回 `gov_verify_state`。🔴 **不得**為了救事件遺失而新增掃 `gov_verify_state='PENDING'` 的排程 job（同時踩「禁 reconciliation job」與「多副本排程搶佔」兩條規範），可靠性靠 MQ retry/DLQ、人工補救靠 ADM 的「重新查驗」端點 |
| PRODUCT_CERTIFICATION_APPROVED | PRODUCT_CERTIFICATION_APPROVED | PRODUCT_CERTIFICATION_APPROVED | 認證已核准 | Routing key `product.certification.approved`；notification-service（既有 `notification.product` queue，binding key `#` 全收）通知賣家。⚠️ **同步快取命中即刻核准的情境不發**（賣家當下畫面就看到標章）；背景補課核准與人工核准才發，否則賣家畫面會永遠停在「審核中」 |
| PRODUCT_CERTIFICATION_REJECTED | PRODUCT_CERTIFICATION_REJECTED | PRODUCT_CERTIFICATION_REJECTED | 認證已駁回 | Routing key `product.certification.rejected`；notification-service 通知賣家，payload 帶 `reasonCode` 與 `publicReason`。🔴 **`internalNote` 絕不進 payload**（僅 ADM 可見） |
| PRODUCT_CERTIFICATION_REVOKED | PRODUCT_CERTIFICATION_REVOKED | PRODUCT_CERTIFICATION_REVOKED | 認證已撤銷 | Routing key `product.certification.revoked`；notification-service 通知賣家。標章已從公開投影移除，必須告知 |

---

## PayUniAuditDirection

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: payment, shipping
- **DB 儲存欄位**: `payuni_audit_logs.direction`（payment 與 shipping 同構表，存 Value）
- **說明**: PayUni 互動稽核紀錄的方向判別。`OUTBOUND` = 我方 → PayUni（API 呼叫）；`INBOUND` = PayUni → 我方（webhook / return 導回解密後）。Code 與 Value 一致（UPPER_SNAKE_CASE，直接存讀可辨識文字），對齊 EventType 系列字串式 value 設計；寫入前以 `CodeMetaValidator.validate(PayUniAuditDirection.class, ...)` 驗證。
- **歷史背景**: 2026-07 新建。配合 PayUni 交互證據長期落庫（payment 05 §11（已刪除） / shipping [06 §10](../detailed-design/06-shipping-service-detailed-design.md)）廢除 payment_logs PAYUNI_* 稽核、改用專表 `payuni_audit_logs`；payuni-java-client 稽核 hook 見 [11 §5.5](../detailed-design/11-payuni-java-client-detailed-design.md)。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| OUTBOUND | OUTBOUND | OUTBOUND | 出向 | 我方 → PayUni 的 API 呼叫（含成功與各類失敗；由 payuni-java-client `onExchange` hook 或 ShipmentLabelService 手動補寫落庫） |
| INBOUND | INBOUND | INBOUND | 入向 | PayUni → 我方（webhook / return 導回）解密後的稽核紀錄 |

---

## ModerationActionType

- **類別**: 內部技術碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: social, gateway
- **DB 儲存欄位**: `moderation_actions.action`（VARCHAR(30)，存 Value）
- **說明**: 內容審核稽核 log（`moderation_actions`，append-only）的動作類型。本表記錄「發生過什麼」，含沒有檢舉單的系統自動處置與把單子打回申訴的動作，因此值域是 `ReportResolveAction`（業務類型碼，四個終態裁決）的**嚴格超集**。兩者刻意分開：`reports.resolved_action` 只能是終態裁決，若共用同一個 enum，`AUTO_REJECT`／`REOPEN` 就有機會被寫進那一欄，而它們不對應任何 `ReportStatus` 終態。
- **歷史背景**: 2026-08 隨 #2551 登記。`moderation_actions.action` 至今**沒有 DB CHECK 約束**（只有 schema 註解），本 enum 是目前唯一的機械值域來源。
- **`AUTO_REJECT` 本期無 emitter**（登記理由同 `error-codes.md` 的 9281：登記本身即「這個值已被佔用」的機械保證，避免日後有人拿同一個字面值去表達別的事）。它對應的路徑 D（系統自動下架，無檢舉單）在 [31 號設計書](../detailed-design/31-content-reporting-and-block-detailed-design.md) 列為 P2、尚未實作，全 repo 查無寫入點。**消費端不得為它寫分支**——那會是一條永遠不執行的死碼；路徑 D 上線時本 enum 不需要改動。
- **特殊方法**: 無
- **編碼選擇**: Value 採 UPPER_SNAKE 字串（同 `DelegationAuditAction` 慣例），直接存讀可辨識文字。
- **相關設計書**: [31 內容檢舉與封鎖](../detailed-design/31-content-reporting-and-block-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| AUTO_REJECT | AUTO_REJECT | AUTO_REJECT | 系統自動下架 | 沒有檢舉單的系統處置（路徑 D），`report_id` 為 NULL。**本期無 emitter**，見上方說明 |
| HIDE_TARGET | HIDE_TARGET | HIDE_TARGET | 隱藏內容 | 對應 `ReportResolveAction.HIDE_TARGET` |
| WARN_USER | WARN_USER | WARN_USER | 警告使用者 | 對應 `ReportResolveAction.WARN_USER` |
| BAN_USER | BAN_USER | BAN_USER | 停權使用者 | 對應 `ReportResolveAction.BAN_USER` |
| DISMISS | DISMISS | DISMISS | 駁回檢舉 | 對應 `ReportResolveAction.DISMISS` |
| REOPEN | REOPEN | REOPEN | 重開申訴 | 被處置者申訴後由管理員重開，檢舉單轉 `APPEALED`；不是終態裁決，故不存在於 `ReportResolveAction` |

---

