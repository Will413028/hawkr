# payment 模組行為規格：發布的讀取介面、鎖順序、已知限制、過渡期介面

模組規格索引：`backend/docs/modules/payment.md`。各節沿用原 `§N` 編號。

## 6. 發布的讀取介面

- `payment.pub_review_items(at)`：後台待辦的 payment 部分（reviewqueue 讀，形狀在 `db/pub.sql`），七種：`PAYMENT_ACCOUNT_CREATE_FAILED`（`create_failed_at` 有值的帳戶，開始是失敗的時刻）與 `PAYMENT_ACCOUNT_PURGE_STUCK`（`purge_blocked_at` 有值的帳戶，開始是進終局的時刻）。兩種的 item_id 都是店家 ID 的文字，期限 24 小時。另兩種是 `PAYMENT_REFUND_NEEDS_ACTION`（`NEEDS_ACTION` 的退款，item_id 是退款 ID，開始是 `status_changed_at`）與 `PAYMENT_REFUND_DUPLICATE`（未處理的重複退款，item_id 是該列 ID，開始是 `found_at`），期限都是 24 小時，另帶 `order_no`。最後兩種是 `PAYMENT_DISPUTE_NEEDS_ASSIGNMENT`（檢視 `payment.dispute_states` 的 `needs_assignment`）與 `PAYMENT_DISPUTE_DEBIT_UNREADABLE`（同檢視的 `debit_blocked`：扣款讀不出來、屬於有效付款嘗試、不是 `won`、不是平台承擔），item_id 是爭議 ID，開始是 `opened_at`，期限 24 小時；`order_no` 是付款底下最小的訂單編號，店家 ID 只在付款只有一個店家時帶。只有店家 ID，店名由後台入口（`internal/httpapi/reviewqueue`）經 seller 的店家卡片補上。第七種是 `PAYMENT_EARNINGS_MISMATCH`（`earnings_mismatches` 的列，見 `charges.md`「每日核對」），item_id 是訂單應收 ID，開始是 `found_at`，期限 24 小時，帶 `order_no` 與該訂單的店家 ID；金額不在這個函式裡，後台入口以 `EarningsMismatchAmounts` 補上。

## 7. 鎖順序

- 全域順序見單體規則 4 與 `platform/lockorder` 的 `Modules`（payment 在 seller 之前）。payment 自己的寫入只鎖帳戶列（`LockPaymentAccount`）；同步在帳戶列之後發事件，seller 的訂閱者再鎖 seller 的列。擁有者（seller）的 transaction 只對 payment 做 INSERT ON CONFLICT DO NOTHING 與排 job，不等 payment 的既有列；`inbox` schema 是 platform 的，不在模組順序內。
- 付款：鎖付款列（`LockPayment`）只在寫入快照時，寫完同 transaction 發 `PaymentChanged`。移動、對平與退款全部遵守「付款列 → 訂單應收列（`payment_orders`，D13）→ 退款列 → 移動列」，同層多列依 ID 升序（一個 transaction 只鎖要寫的那一張訂單應收；`lockOrder` 先不鎖地讀訂單應收取得付款 ID，再鎖付款列、再鎖訂單應收列；`CreateRefund`、`ReleaseOrderSettlement` 以 `LockPaymentByOrderNo` 鎖付款列、`LockPaymentOrderByOrderNo` 鎖訂單應收列）。對平（`Reconcile`）與重新嘗試鎖付款列 → 訂單應收列 → 讀退款與移動；送出一列（`SendMovement`）的寫結果與人工結案鎖付款列 → 訂單應收列 → 移動列（人工結案補收回列時一併 INSERT）；退款呼叫與重讀的寫結果、`failRefund`、結果不明（`anomalyRefund`）鎖付款列 → 訂單應收列 → 退款列。改金額事實的 transaction 最後呼叫 `moneyChanged`（新增收入明細；`settle_queue` 的 `seq` 加 1 是單列 upsert，不另鎖）。對平的領取與完成只動 `settle_queue` 列，不持有付款列與訂單應收列的鎖跨越 provider 呼叫。併發的退款與移動送出以付款列與訂單應收列的鎖序列化：同一張訂單應收的累計上限與移動金額不會被並行突破；同一筆付款別張訂單應收的退款互不影響，只在付款列排隊（§10、§12）。

## 8. 已知限制

- `PAYMENT_ACCOUNT_CREATE_FAILED` 不再排除已關閉的店家（payment 不讀 seller 的店家狀態）：關閉店家的待辦由管理員「重試建立」清掉，建立 job 會因擁有者不在營運中而略過。觸發：上線前，或後台待辦出現已關閉店家時。
- 本機種子（`dev-seed`）以 fake provider 走正式的建立與同步；店家已有別的 provider 的帳戶時種子不改它，只印出提醒。
- 付款的冪等鍵保存期取 24 小時（`PaymentIdempotencyRetention`，Stripe 文件：至少 24 小時、之後可能移除，3d 核對無需調整）：結果不明的呼叫 23 小時內同鍵重送、之後只查回，見 §11。觸發：3d 核對文件後調整。
- 零元訂單不經 provider（`CreatePayment` 回 FailedPrecondition），怎麼完成由訂單一方決定。觸發：步驟 4。
- 付款事件的 handler 涵蓋付款（PaymentIntent）、退款（`refund.*`，路由鍵是 provider 的退款 ID）與爭議（`charge.dispute.*`，路由鍵是 `dispute/` 加爭議 ID，§14）；轉帳的事件 `ParseEvent` 回 ErrIgnoredEvent。

## 13. 過渡期給舊服務的介面（計畫 B2 步驟 4）

- 讀取（不驗呼叫者，不回 `client_secret`）：`PaymentByOrderNo`（沒有回 NotFound）、`PaymentsByOrderNos`（兩者回付款群組加被問到的那張訂單應收，`OrderPayment`）、`RefundByRequestKey`（鍵對到多張訂單應收的退款回 FailedPrecondition）、`RefundsByRequestKeys`、`LatestRefundsByOrderNos`（每張訂單建立時間最新的一筆）；批次一次最多 500 筆、鍵不得為空。退款的 `OrderNo` 在建立與這些讀取都帶上。
- 關閉：`CloseOrderPayment(orderNo)` 回是否排入 `payment.charge_close`；job 與狀態規則見 `internal/charge/AGENTS.md`。鎖順序：付款列（`LockPaymentByOrderNo`），之後不再鎖別的列。建立中的付款先等建立收斂（job snooze、不放棄）才取消（D-G）。關閉以整筆付款為單位；`ordering` 取消待付款訂單時以整個結帳群組為單位（`backend/docs/modules/ordering/aftersales.md` §6.1）。
