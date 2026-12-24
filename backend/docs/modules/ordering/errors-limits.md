# ordering 模組行為規格：錯誤原因、已知限制

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 11. 錯誤原因（草擬）

每個錯誤帶伺服器的 `LocalizedMessage`；跨擁有者回 `not_found`。

| reason | gRPC code | 情境 |
|---|---|---|
| `ORDER_STATUS_INVALID` | `failed_precondition` | 當前狀態不允許此操作（取消已出貨、確認收貨非已出貨、出貨非已付款等；步驟 5a 定稿） |
| `CHECKOUT_PRICE_CHANGED` | `failed_precondition` | 預期商品單價、幣別、運費、運費幣別與現況不符，或所選寄送選項已無可用項目（結帳步驟 3b 定稿） |
| `INSUFFICIENT_STOCK` | `failed_precondition` | 既有共用原因；庫存不足且 > 0，帶 `metadata["availableQuantity"]`（步驟 3b 定稿） |
| `OUT_OF_STOCK` | `failed_precondition` | 既有共用原因；庫存 <= 0（步驟 3b 定稿） |
| `PRODUCT_NOT_PURCHASABLE` | `failed_precondition` | 既有共用原因；商品／SKU 已下架、停用或刪除（步驟 3b 定稿） |
| `DESTINATION_NOT_SERVED` | `failed_precondition` | 既有共用原因；賣家運送設定檔不涵蓋收件地址，帶 `metadata["storeId"]`（步驟 3b、8d 定稿） |
| `SHIPPING_FEE_NOT_CONFIGURED` | `failed_precondition` | 既有共用原因；賣家尚未設定預設運送設定檔，帶 `metadata["storeId"]`（步驟 3b、8d 定稿） |
| `CHECKOUT_VOUCHER_UNAVAILABLE` | `failed_precondition` | 非契約外失敗（例如未達門檻、非本人、與店家不符）導致券無法套用（步驟 3b 定稿） |
| `COUPON_*`（8 個既有契約原因） | `failed_precondition` / `not_found` | `CAMPAIGN_NOT_ACTIVE`、`OUTSIDE_WINDOW`、`NOT_ELIGIBLE`、`STORE_SUSPENDED`、`ISSUE_LIMIT_REACHED`、`QUOTA_EXCEEDED`、`STORE_NOT_FOUND`（`not_found`）、`STORE_NOT_PUBLIC` 原樣透傳（步驟 3b 定稿） |
| `IDEMPOTENCY_KEY_REUSED` | `failed_precondition` | 既有共用原因；同 `(buyer_id, idempotency_key)` 帶不同 `request_hash`（步驟 3b 定稿） |
| `AFTER_SALE_ALREADY_OPEN` | `failed_precondition` | 該訂單已有未結案退貨或未收到 |
| `ORDER_PERSONAL_DATA_CLEARED` | `failed_precondition` | 收件資料已超過保存期限清除，揭露收件人或退貨資料一律拒絕（§2.1） |
| `AFTER_SALE_NOT_ALLOWED` | `failed_precondition` | 未出貨、已完成或應付 0 元的訂單不能申請售後（D5、N5） |
| `AFTER_SALE_EVIDENCE_LIMIT` | `invalid_argument` | 證據超過 3 張（N6） |
| `REFUND_SHORT_REASON_REQUIRED` | `invalid_argument` | 確認收貨退款少於全額未附原因 |
| `AFTER_SALE_STATUS_INVALID` | `failed_precondition` | 子實體狀態不允許此操作 |
| `REFUND_AMOUNT_EXCEEDED` | `invalid_argument` | 退款金額超過可退上限（帶上限） |
| `CANCEL_REASON_REQUIRED` | `invalid_argument` | 賣家取消未帶原因（D13） |
| `QUOTE_ORDER_CANCEL_BY_SELLER_ONLY` | `failed_precondition` | 買家取消已付款的詢價訂單；付款後由賣家取消 |
| `CHECKOUT_CALENDAR_NOT_COVERED` | `failed_precondition` | 營運日曆未涵蓋「現在＋付款期限＋賣家最長處理天數」，拒絕送出結帳（§5，N3，步驟 3b 定稿） |
| `AFTER_SALE_ALREADY_OPEN` | `failed_precondition` | 訂單已有未結案的退貨或未收到；賣家主動退款也受此限 |
| `AFTER_SALE_NOT_ALLOWED` | `failed_precondition` | 訂單狀態、付款金額或先前結果不接受新的售後 |
| `AFTER_SALE_LIMIT_REACHED` | `failed_precondition` | 同一訂單的退貨申請或「未收到」回報已達 2 次（兩者分開計） |
| `AFTER_SALE_STATUS_INVALID` | `failed_precondition` | 售後狀態或期限不允許這個操作 |
| `AFTER_SALE_EVIDENCE_LIMIT` | `invalid_argument` | 一次超過 3 張照片 |
| `AFTER_SALE_EVIDENCE_REQUIRED` | `invalid_argument` | 扣款沒有附照片 |
| `RETURN_REJECTION_NOT_ALLOWED` | `failed_precondition` | 瑕疵、寄錯、與描述不符不能拒絕 |
| `REFUND_AMOUNT_EXCEEDED` | `invalid_argument` | 超過可退金額；`metadata["maxAmountMinor"]`、`["currency"]` |
| `REFUND_AMOUNT_TOO_LOW` | `invalid_argument` | 低於可退金額一半；`metadata["minAmountMinor"]`、`["currency"]` |
| `REFUND_SHORT_REASON_REQUIRED` | `invalid_argument` | 扣款沒有填原因 |
| `NOT_RECEIVED_TOO_EARLY` | `failed_precondition` | 未過最長配送天數；`metadata["reportableAt"]` |

## 12. 已知限制

- 本文為步驟 4 定稿版本（§1–§4、§6.4 `jobs.job_discarded`、§8.1 結帳、§8.2 3a／4 方法與 §11 結帳原因已定稿）；D12 定案前不改寫步驟 8／11 的售後與出貨畫面流程。
- 付款金額或幣別與訂單不符、付款時間早於取消、付款事件卻在取消之後才處理的訂單：原本的自動退款 job 遺失時不會補送，分不出它和「付款時就該人工處理」的差別。
- `ordering.resubmit_payment_commands` 的候選含所有已取消的訂單與所有有退款來源的訂單，沒有時間上限，每一輪的讀取量隨歷史訂單數增加（§6.4）。
- `ordering.resubmit_payment_commands` 與 `ordering.resubmit_transfers` 每一趟分頁走完所有候選，讀取量與一趟的時間隨歷史訂單數增加；一趟超過 10 分鐘時，下一趟等它走完後的下一個週期才開始。
- 售後主線的通知型別、賣家能力名稱，在步驟 5b、8、11 開工時裁決。
- 步驟 5a 沒有實作的消費端：`OrderForReview`（review 的 `OrderItem.OrderItemID` 是 `int64`，ordering 的明細主鍵是 UUID，兩邊不相容；步驟 5a 只發 `OrderCompleted`）、crm 與 coupon MEMBER 對 `OrderCompleted` 的訂閱。
- 訂單完成後 `OrderCompleted` 的訂閱者（review、crm、coupon MEMBER）與賣家工作區訊號、通知列都在 5b 以後。
- B8a 到 B8b 之間本地沒有售後（invoice-retirement D5），賣家首頁售後計數回 0。
