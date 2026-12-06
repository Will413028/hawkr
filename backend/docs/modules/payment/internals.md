# payment 模組行為規格：發布的讀取介面、鎖順序、已知限制、過渡期介面

模組規格索引：`backend/docs/modules/payment.md`。各節沿用原 `§N` 編號。

## 6. 發布的讀取介面

- `payment.pub_review_items(at)`：後台待辦的 payment 部分（reviewqueue 讀，形狀在 `db/pub.sql`），兩種：`PAYMENT_ACCOUNT_CREATE_FAILED`（`create_failed_at` 有值的帳戶，開始是失敗的時刻）與 `PAYMENT_ACCOUNT_PURGE_STUCK`（`purge_blocked_at` 有值的帳戶，開始是進終局的時刻）。兩種的 item_id 都是店家 ID 的文字，期限 24 小時。只有店家 ID，店名由後台入口（`internal/httpapi/reviewqueue`）經 seller 的店家卡片補上。

## 7. 鎖順序

- 全域順序見單體規則 4 與 `platform/lockorder` 的 `Modules`（payment 在 seller 之前）。payment 自己的寫入只鎖帳戶列（`LockPaymentAccount`）；同步在帳戶列之後發事件，seller 的訂閱者再鎖 seller 的列。擁有者（seller）的 transaction 只對 payment 做 INSERT ON CONFLICT DO NOTHING 與排 job，不等 payment 的既有列；`inbox` schema 是 platform 的，不在模組順序內。
- 付款：鎖付款列（`LockPayment`）只在寫入快照時，寫完同 transaction 發 `PaymentChanged`。轉帳與退款全部遵守「付款列 → 訂單應收列（`payment_orders`，D13）→ 轉帳列 → 退款列 → 撤回列（`refund_reversals`）」，同層多列依 ID 升序（一個 transaction 只鎖要寫的那一張訂單應收；`lockOrder` 先不鎖地讀訂單應收取得付款 ID，再鎖付款列、再鎖訂單應收列；`CreateRefund`、`RequestTransfer` 以 `LockPaymentByOrderNo` 鎖付款列、`LockPaymentOrderByOrderNo` 鎖訂單應收列）（`StartableReversals` 依退款 ID、`WaitingReversals` 依建立順序再依 ID）：`RequestTransfer` 只鎖付款列；轉帳 job 的 claim（`claimTransfer`）鎖付款列 → 轉帳列 → 付款底下 `WAITING` 的退款列（重算金額時整批釋出預留）；轉帳成功的寫結果鎖付款列 → 轉帳列（UPDATE）→ 可開始撤回的退款列；轉帳終局失敗（`failTransfer`）鎖付款列 → 轉帳列 → 退款列（釋出預留）；`CreateRefund` 鎖付款列（`LockPaymentByOrderNo`，FOR UPDATE）→ 訂單應收列 → 轉帳列（`LockTransfer`，只在付款有有效轉帳時）→ 新寫的退款列（INSERT）；退款呼叫與重讀的寫結果、`failRefund` 鎖付款列 → 轉帳列（`lockActiveTransfer`）→ 退款列；撤回的寫結果與人工結案（`lockReversalRows`）鎖付款列 → 轉帳列（目標是原轉帳時）→ 退款列（撤回的擁有者與補差額轉帳的擁有者，`LockRefundsByID` 依 ID 升序）→ 撤回列；撤回的 `ANOMALY` 與終局釋出鎖付款列 → 退款列（不改目標，不鎖轉帳與別的退款）；開始收回（`startReversals`）在付款列 → 轉帳列 → 退款列（依 ID 升序）之後 INSERT 撤回列，只讀成功的補差額轉帳的額度（付款列的鎖已擋住並行的分配）。補差額（D11 補充）同樣遵守：開始補差額（`startTopups`）由退款寫 `FAILED` 的 transaction（`acceptRefund`、`failRefund`、退款異常人工結案）與轉帳成立的 transaction（`acceptTransfer`、轉帳人工結案）在付款列 → 轉帳列之後鎖 `WAITING` 的退款列（依 ID 升序）；`claimTransfer` 與轉帳終局失敗釋出 `WAITING` 的補差額並重寫 `transfer_deducted`；補差額 job 的寫結果與人工結案鎖付款列 → 退款列（不改轉帳列，所以不鎖它）。併發的退款與轉帳送出以付款列與訂單應收列的鎖序列化：同一張訂單應收的累計上限與轉帳金額不會被並行突破；同一筆付款別張訂單應收的退款互不影響，只在付款列排隊（§10、§12）。

## 8. 已知限制

- `PAYMENT_ACCOUNT_CREATE_FAILED` 不再排除已關閉的店家（payment 不讀 seller 的店家狀態）：關閉店家的待辦由管理員「重試建立」清掉，建立 job 會因擁有者不在營運中而略過。觸發：上線前，或後台待辦出現已關閉店家時。
- 本機種子（`dev-seed`）以 fake provider 走正式的建立與同步；店家已有別的 provider 的帳戶時種子不改它，只印出提醒。
- 付款的冪等鍵保存期取 24 小時（`PaymentIdempotencyRetention`，Stripe 文件：至少 24 小時、之後可能移除，3d 核對無需調整）：結果不明的呼叫 23 小時內同鍵重送、之後只查回，見 §11。觸發：3d 核對文件後調整。
- 零元訂單不經 provider（`CreatePayment` 回 FailedPrecondition），怎麼完成由訂單一方決定。觸發：步驟 4。
- 付款事件的 handler 涵蓋付款（PaymentIntent）與退款（`refund.*`，路由鍵是 provider 的退款 ID）；轉帳的事件 `ParseEvent` 回 ErrIgnoredEvent。

## 13. 過渡期給舊服務的介面（計畫 B2 步驟 4）

- 讀取（不驗呼叫者，不回 `client_secret`）：`PaymentByOrderNo`（沒有回 NotFound）、`PaymentsByOrderNos`（兩者回付款群組加被問到的那張訂單應收，`OrderPayment`）、`RefundByRequestKey`（鍵對到多張訂單應收的退款回 FailedPrecondition）、`RefundsByRequestKeys`、`LatestRefundsByOrderNos`（每張訂單建立時間最新的一筆）；批次一次最多 500 筆、鍵不得為空。退款的 `OrderNo` 在建立與這些讀取都帶上。
- 關閉：`CloseOrderPayment(orderNo)` 回是否排入 `payment.charge_close`；job 與狀態規則見 `internal/charge/AGENTS.md`。鎖順序：付款列（`LockPaymentByOrderNo`），之後不再鎖別的列。建立中的付款先等建立收斂（job snooze、不放棄）才取消（D-G）。N>1 時一張訂單取消是否關掉整筆付款由 B8 決定（目前以付款為單位）。
- 舊 gRPC 與 RabbitMQ 的對應、識別、狀態碼與差異見 `CARRYOVER.md` 與 `internal/legacy/paymentserver`、`internal/legacy/paymentrelay` 的套件說明；B8、B9 隨呼叫者搬進單體而刪除。
