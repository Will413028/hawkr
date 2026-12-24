# ordering 模組行為規格：對外契約、D8 與未決題、已定案的取捨

模組規格索引：`backend/docs/modules/ordering.md`。各節沿用原 `§N` 編號。

## 8. 對外契約

### 8.1 Connect 服務

- 買家與賣家共用的資源用 `hawkr.ordering.v1alpha1.OrderingAppService`；後台用 `hawkr.admin.ordering.v1alpha1.OrderingAdminService`（`docs/conventions/api-design-guidelines-connect.md`）。身分由帳號解析，不收 client 傳的買家或店家；跨擁有者存取一律回 `not_found`；列表一律 keyset（`page_size`、`page_token`、`next_page_token`）。ID 是不透明字串。
- 方法表的「對應 inventory」欄列出對應的舊系統列（`檔:鍵`，鍵是 `rpc.csv` 的 method 或 `rest.csv` 的「METHOD path」，`aftersales/` 前綴表示 `inventory/aftersales/`）；沒有對應時在「新增理由」寫為什麼是新方法。這兩欄由 `check_inventory.py` 檢查。

| 服務 | 方法 | 呼叫者 | 對應 inventory | 新增理由 |
|---|---|---|---|---|
| `OrderingAppService` | `PreviewCheckout` | 買家 | `rpc.csv:CheckoutPreview`；`rest.csv:POST /api/v1/app/checkout/preview` | — |
| `OrderingAppService` | `ConfirmCheckout` | 買家 | `rpc.csv:CheckoutConfirm`；`rest.csv:POST /api/v1/app/checkout/confirm` | 改名：方法名動詞在前（API 規範），行為見 §4 |
| `OrderingAppService` | `ListOrders` | 買家 | `rpc.csv:GetMyOrders`；`rest.csv:GET /api/v1/app/orders` | — |
| `OrderingAppService` | `GetOrder` | 買家 | `rpc.csv:GetOrder`；`rest.csv:GET /api/v1/app/orders/{order_no}` | — |
| `OrderingAppService` | `GetOrderStatusCounts` | 買家 | `rpc.csv:GetMyOrderStatusCounts`；`rest.csv:GET /api/v1/app/orders/status_counts` | — |
| `OrderingAppService` | `CancelOrder` | 買家 | `rpc.csv:CancelOrder`；`rest.csv:POST /api/v1/app/orders/{order_no}/cancellations` | — |
| `OrderingAppService` | `ConfirmReceipt` | 買家 | `rpc.csv:ConfirmReceipt`；`rest.csv:POST /api/v1/app/orders/{order_no}/confirm_receipt` | — |
| `OrderingAppService` | `CreateReturnRequest` | 買家 | `aftersales/rpc.csv:CreateAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/after_sales` | — |
| `OrderingAppService` | `ReportNotReceived` | 買家 | `aftersales/rpc.csv:CreateAfterSaleCase` | Java 沒有「未收到」流程；D3、D6 新增 |
| `OrderingAppService` | `WithdrawAfterSale` | 買家 | `aftersales/rpc.csv:CancelAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/after_sales/{case_no}/cancel` | — |
| `OrderingAppService` | `ShipReturn` | 買家 | — | 買家自寄退貨後回填承運商與追蹤號：Java 的退貨物流由平台建單（已走不通，A-1、物流商退場），D6 的「7 天內寄回」需要這個動作 |
| `OrderingAppService` | `ListAfterSales` | 買家 | `aftersales/rpc.csv:GetMyAfterSaleCases`；`aftersales/rest.csv:GET /api/v1/app/after_sales` | — |
| `OrderingAppService` | `GetAfterSale` | 買家 | `aftersales/rpc.csv:GetAfterSaleCaseDetail`；`aftersales/rest.csv:GET /api/v1/app/after_sales/{case_no}` | — |
| `OrderingAppService` | `ListSellerOrders` | 賣家 | `rpc.csv:GetSellerOrders` | 買家與賣家分兩支方法，不再一條路徑兩種身分（`rest.csv:GET /api/v1/app/orders` 同列） |
| `OrderingAppService` | `GetSellerOrder` | 賣家 | `rpc.csv:GetSellerOrderDetail` | — |
| `OrderingAppService` | `GetSellerOrderStatusCounts` | 賣家 | `rpc.csv:GetSellerOrderStatusCounts` | — |
| `OrderingAppService` | `RevealRecipientContact` | 代行 | `rest.csv:GET /api/v1/app/orders/{order_no}` | 代行者在列表與詳情看到的收件姓名、電話與詳細地址是遮罩值、詳情不帶買家備註，取得完整值與備註是一個留稽核的動作（ADR `2026-09-18-adm-delegation-suspension-and-notification`、`2026-12-22-order-recipient-pii-reveal-reason-masking-retention`） |
| `OrderingAppService` | `ShipOrder` | 賣家 | — | 出貨記錄由 ordering 擁有（計畫範圍、ADR 2026-11-15 fulfillment-seller-managed-shipping D1）；舊 Java 的出貨路徑隨 shipping-service 在 B3 刪除，沒有可對應的現存列 |
| `OrderingAppService` | `CancelSellerOrder` | 賣家 | `aftersales/rpc.csv:CancelShipment`；`rest.csv:POST /api/v1/app/orders/{order_no}/seller_cancellations` | — |
| `OrderingAppService` | `ListSellerAfterSales` | 賣家 | `aftersales/rpc.csv:GetSellerAfterSaleCases`；`aftersales/rest.csv:GET /api/v1/app/seller/after_sales` | — |
| `OrderingAppService` | `GetSellerAfterSale` | 賣家 | `aftersales/rpc.csv:GetSellerAfterSaleCaseDetail`；`aftersales/rest.csv:GET /api/v1/app/seller/after_sales/{case_no}` | — |
| `OrderingAppService` | `ApproveReturnRequest` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase`；`aftersales/rest.csv:POST /api/v1/app/seller/after_sales/{case_no}/resolve` | — |
| `OrderingAppService` | `RejectReturnRequest` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | — |
| `OrderingAppService` | `RefundReturnWithoutShipping` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | 免寄回直接退款（D62） |
| `OrderingAppService` | `ExtendReturnConfirmation` | 賣家 | — | 跨國包裹未到時把確認期限延長一次（D62），Java 沒有確認期限 |
| `OrderingAppService` | `RefundSellerOrder` | 賣家、代行 | — | 出貨後賣家主動退款（D62），Java 沒有對應 |
| `OrderingAppService` | `ConfirmReturnReceipt` | 賣家 | `aftersales/rpc.csv:ConfirmReturnReceipt`；`aftersales/rest.csv:POST /api/v1/app/seller/after_sales/{case_no}/confirm_receipt` | — |
| `OrderingAppService` | `ApproveNotReceivedReport` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | 「未收到」是新流程（D3、D6），Java 無對應 |
| `OrderingAppService` | `RejectNotReceivedReport` | 賣家 | `aftersales/rpc.csv:ResolveAfterSaleCase` | 同上 |
| `OrderingAdminService` | `SearchOrders` | 後台 | `rpc.csv:SearchOrders`；`rest.csv:GET /api/v1/admin/orders` | — |
| `OrderingAdminService` | `GetOrder` | 後台 | `rpc.csv:GetAdminOrderDetail`；`rest.csv:GET /api/v1/admin/orders/{order_no}` | 內含售後子實體與退款結果（讀 payment）的唯讀資料（N7） |
| `OrderingAdminService` | `RevealRecipientContact` | 後台 | `rpc.csv:GetAdminOrderDetail`；`rest.csv:GET /api/v1/admin/orders/{order_no}` | 後台詳情的收件姓名、電話與詳細地址是遮罩值、不帶買家備註，取得完整值與備註是一個留後台紀錄的動作；否則代行揭露的稽核可由後台詳情繞過（ADR `2026-09-18-adm-delegation-suspension-and-notification` §3） |
| `OrderingAdminService` | `RevealReturnDetails` | 後台 | — | 退貨地址、證據照片與退貨單檔案預設不給，揭露是一個留後台紀錄的動作 |

- 步驟 3b 結帳契約（`hawkr.ordering.v1alpha1.OrderingAppService`，`api/hawkr/ordering/v1alpha1/ordering.proto`）：handler 在 `internal/httpapi/ordering`，只做帳號與買家解析、UUID／Money／PostalAddress 欄位轉換、`StoreCards` 與 `CoverKey` 圖片組裝（D35）及 `rpc.WithFieldPaths` 欄位錯誤對映。

| 方法 | 冪等性 | 停權帳號 | 請求上限與契約重點 |
|---|---|---|---|
| `PreviewCheckout` | 不標（`IDEMPOTENCY_UNKNOWN`；沿用 POST 試算） | 可讀（`EffectRead`） | `items` 1–100（不可重複 SKU）、`quantity` 1–99、`destination` 必填、`store_selections` 0–100（`shipping_option_handle` 可空或 `"combined"`／正整數 `option_id`）、`voucher_id` 選填。支援多店，依 `store_id ASC` 回傳；`CheckoutItemPreview.image` 讀 live `CoverKey`（D35）；`payment_publishable_key` 是畫內嵌付款欄位用的 Stripe 公開金鑰，部署沒設定時是空字串（與 `PreviewQuoteCheckout` 同一個來源與行為） |
| `ConfirmCheckout` | `IDEMPOTENT`（`checkouts` 冪等鍵＋`request_hash`） | 拒絕（`EffectWrite`） | `idempotency_key` 1–128 runes（不允許前後空白）、`items` 1–100、`quantity` 1–99、`receiver_name` 1–100 runes、`receiver_phone` 必填正規化台灣電話、`destination` 必填、`store_selections` 1–100（須涵蓋商品所屬全部店家，必填 `shipping_option_handle` 與 `expected_shipping_fee`；`buyer_note` <= 500 runes）、`voucher_id` 選填 |

- 步驟 5a 出貨與收貨契約（同一個服務，handler 在 `internal/httpapi/ordering`）：

| 方法 | 冪等性 | 停權帳號 | 請求上限與契約重點 |
|---|---|---|---|
| `ShipOrder` | 不標（`IDEMPOTENCY_UNKNOWN`；`request_id` 必填（UUIDv4），經店家範圍的共用冪等層：同一個 `request_id` 回第一次的回應、只出貨一次；換新的 `request_id` 再送已出貨的訂單回 `ORDER_STATUS_INVALID`） | 拒絕（`EffectWrite`） | 賣家方法，店家由 `ActingStore(CapOrderFulfill)` 解析（代行時店家來自工作階段）；`order_no` 1–64 runes、`carrier`（`Carrier` enum，必填，不可 `UNSPECIFIED`）、`carrier_name`（只有 `CARRIER_OTHER` 時必填，1–50 runes，其他承運商不可填）、`tracking_no` 1–128 runes（去頭尾空白後驗證）；不提供追蹤連結；顯示文字走 uitext 目錄 `ordering.Carrier.*`；`ShipReturn`（步驟 8）之後共用同一份 `Carrier` 清單；代行要能力 `ORDERS_FULFILL`、稽核動作 `ORDER_SHIP`（守門：`TestOnlyTheSellerOrderReadsShippingCancellationAndRefundAreDelegable`）；重複出貨回 `ORDER_STATUS_INVALID`；`ConfirmReceipt` 重複送出冪等（成功、不改期限）；應付 0 元的訂單完成時不入列轉帳；review 的「可評價」依 D35 屬步驟 6（review 的 `order_item_id` 改 UUID），本步完成時只發 `OrderCompleted`；回傳訂單號、狀態、`shipped_at`、`completion_due_at` |
| `CancelOrder` | `IDEMPOTENT`（買家重送回第一次的結果） | 拒絕（`EffectWrite`） | 買家方法；`order_no` 1–64 runes；規則見規格 §6.1；回傳訂單號、狀態、`cancelled_order_nos`（這次一併取消的訂單號，含自己）、`cancelled_at`；不可代行 |
| `CancelSellerOrder` | `IDEMPOTENT`（同一個 `request_id` 重送回第一次的回應；已取消的訂單用新的 `request_id` 回 `ORDER_STATUS_INVALID`） | 拒絕（`EffectWrite`） | 賣家方法，店家由 `ActingStore(CapOrderContract)` 解析；`order_no` 1–64 runes、`remark` 必填，去頭尾空白後 1–500 runes（空白回 `CANCEL_REASON_REQUIRED`）、`request_id` 必填（UUIDv4）；回傳訂單號、狀態、`cancelled_at`；可代行（能力 `ORDERS_REFUND`，見 `backend/docs/modules/delegation.md`） |
| `ConfirmReceipt` | `IDEMPOTENT`（重複確認回第一次的結果） | 拒絕（`EffectWrite`） | 買家方法；`order_no` 1–64 runes；回傳訂單號、狀態（仍是 `SHIPPED`）、`receipt_confirmed_at`、`completion_due_at` |

- 步驟 11-1 售後契約（同一個服務）。寫入全部 `IDEMPOTENT`、停權帳號拒絕（`EffectWrite`）、除 `RefundSellerOrder` 外不可代行；讀取停權可讀（`EffectRead`）、不可代行。買家方法以帳號解析買家；賣家寫入用 `ActingStore(CapOrderContract)`、讀取用 `ActingStore(CapOrderFulfill)`。跨買家、跨店回 `not_found`。

| 方法 | 冪等性 | 停權帳號 | 請求上限與契約重點 |
|---|---|---|---|
| `CreateReturnRequest` | `request_id`（UUIDv4） | 拒絕 | `order_no`、`reason` 必填、`description` <= 2000、`evidence_staged_tokens` <= 3 |
| `ReportNotReceived` | `request_id` | 拒絕 | `order_no` 必填、`description` <= 2000 |
| `WithdrawAfterSale` | 依狀態 | 拒絕 | `after_sale_id`（退貨或未收到） |
| `ShipReturn` | 依狀態 | 拒絕 | 沒有退貨單：`carrier` 必填、`carrier_name`（只有 `OTHER`，<= 50）、`tracking_no` 1–128；有退貨單：三者都不收 |
| `ListAfterSales`／`ListSellerAfterSales` | 讀取 | 可讀 | `open_only`、keyset（建立時間、id），每頁預設 20、上限 50 |
| `GetAfterSale`／`GetSellerAfterSale` | 讀取 | 可讀 | `after_sale_id` |
| `ApproveReturnRequest` | 依狀態 | 拒絕 | `return_address`（收件人、電話、`PostalAddress`，正規化規則同收件資料）、`shipping_payer`（`CHANGE_OF_MIND`、`OTHER` 必填）、`return_label`（賣家負擔運費時必填、買家負擔時不收：`staged_token`、`carrier`、`carrier_name` 只有 `OTHER`，<= 50、`tracking_no` 1–128） |
| `RejectReturnRequest`／`RejectNotReceivedReport` | 依狀態 | 拒絕 | `reason` 1–500 |
| `RefundReturnWithoutShipping`／`ExtendReturnConfirmation`／`ApproveNotReceivedReport` | 依狀態 | 拒絕 | 只帶 id |
| `ConfirmReturnReceipt` | 依狀態 | 拒絕 | `refund_amount`、`short_refund_reason` <= 500、`evidence_staged_tokens` <= 3 |
| `RefundSellerOrder` | `request_id`（UUIDv4），經店家範圍的共用冪等層：重送回第一次的回應，同一個 `request_id` 換內容回 `IDEMPOTENCY_KEY_REUSED` | 拒絕 | `order_no`、`amount`、`reason` 1–500；可代行（能力 `ORDERS_REFUND`，見 `backend/docs/modules/delegation.md`） |

- 訂單列表帶 `after_sale` 摘要（未結案那一筆，沒有則最後一筆：類型、狀態、下一步期限）；詳情帶 `after_sales` 全部欄位與 `seller_refunds`。摘要（`AfterSaleSummary`）與單筆（`AfterSale`）的 `refund_revoked`（只輸出）在退款依據已撤銷時為 true；為 true 時 client 不顯示原本的申請狀態，改顯示 `OrderRefundState` 的「已撤銷」文字。

- 步驟 6c 查詢契約（`OrderingAppService` 的查詢在 `internal/httpapi/ordering`；後台是 `hawkr.admin.ordering.v1alpha1.OrderingAdminService`）：

| 方法 | 冪等性 | 停權帳號 | 代行 | 請求上限與契約重點 |
|---|---|---|---|---|
| `ListOrders` | `NO_SIDE_EFFECTS` | 可讀（`EffectRead`） | 不可 | `statuses` 選填、至多 5 個（空的是全部）；分頁見下 |
| `GetOrder` | `NO_SIDE_EFFECTS` | 可讀 | 不可 | `order_no` 1–64 個字元；不是自己的訂單與不存在都回 `NOT_FOUND` |
| `GetOrderStatusCounts` | `NO_SIDE_EFFECTS` | 可讀 | 不可 | 每個訂單狀態的筆數，沒有訂單的狀態是 0；不看售後 |
| `ListSellerOrders` | 不標（代行讀取寫稽核） | 可讀 | `ORDERS_READ`／`ORDER_READ` | 篩選 `statuses`、`buyer_id`、`placed_from`（含）與 `placed_to`（不含，必須晚於 `placed_from`）、`keyword`（去頭尾空白後至多 100 個字元，不分大小寫的部分比對，`%`、`_` 照字面；只比對訂單號、收件人姓名、商品與規格名稱，不比對電話與地址；代行時也不比對收件人姓名，否則遮罩後的姓名可以逐字猜出） |
| `GetSellerOrder` | 不標 | 可讀 | `ORDERS_READ`／`ORDER_READ` | 店主看到完整收件資料 |
| `GetSellerOrderStatusCounts` | 不標 | 可讀 | `ORDERS_READ`／`ORDER_READ` | 四個計數，口徑同 §8.2 的 `SellerOrderStatusCounts` |
| `RevealRecipientContact` | 不標（每次呼叫都寫一列稽核） | 可讀 | 只限代行：`ORDERS_READ`／`ORDER_PII_REVEAL` | 回完整收件人姓名、電話、地址與 `buyer_note`；不帶理由欄位（代行理由記在 session）；店主呼叫回 `PERMISSION_DENIED`；稽核寫不進去就不回資料 |
| `OrderingAdminService.SearchOrders` | `NO_SIDE_EFFECTS` | — | — | 權限 `ordering.orders.list`；篩選 `order_no`（完全相同）、`buyer_id`、`store_id`、`statuses` |
| `OrderingAdminService.GetOrder` | `NO_SIDE_EFFECTS` | — | — | 權限 `ordering.orders.get`；收件資料用與代行者相同的遮罩、含退貨（地址遮罩、照片只給張數、退貨單只給有無）、未收到回報、賣家主動退款與各自的退款結果、payment 的退款與轉帳（含沖回）紀錄，全部唯讀 |
| `OrderingAdminService.RevealRecipientContact` | 不標（每次呼叫都寫一筆後台紀錄） | — | — | 權限 `ordering.recipient_contacts.reveal`；`order_no` 1–64 個字元；`reason` 必填（買家客訴、配送爭議、法律要求、風險調查，由管理員自行填寫），`case_reference` 選填：空字串視為沒填，有填則 4–200 個字元、至少一個數字、首尾不得有空白、不得含控制字元（與代行的 `case_reference` 同一個驗證）；`reason` 未填或不認得、`case_reference` 不合回 `INVALID_ARGUMENT`，不讀收件資料、不寫紀錄。回完整收件人姓名、電話、地址與 `buyer_note`；同一個 transaction 讀資料並寫 `adminaudit` 紀錄（管理員、程序名、訂單號；`detail` 是理由代碼 `reason`（`BUYER_COMPLAINT`、`DELIVERY_DISPUTE`、`LEGAL_REQUEST`、`RISK_INVESTIGATION`）與有填才有的 `case_reference`，不含姓名、電話、地址與備註），寫不進去就不回資料；訂單不存在回 `NOT_FOUND`、不寫紀錄（ADR `2026-09-18-adm-delegation-suspension-and-notification` §3、`2026-12-22-order-recipient-pii-reveal-reason-masking-retention`） |
| `OrderingAdminService.RevealReturnDetails` | 不標（每次呼叫都寫一筆後台紀錄） | — | — | 權限 `ordering.return_details.reveal`；`return_request_id`、`reason` 必填，`case_reference` 規則同上一列。回未遮罩的退貨地址、照片清單與退貨單連結（後台檔案路徑）；同一個 transaction 寫 `adminaudit` 紀錄（目標 `return_request`），寫不進去就不回資料；退貨不存在回 `NOT_FOUND`、不寫紀錄 |
| `OrderingAdminService.WaiveOrderRefund` | 不標 | — | — | 權限 `ordering.refunds.waive`，audited；`refund_id`、`reason`（必填，最多 255 個字元）。只接受 `NEEDS_ACTION` 的退款；取消訂單與取消後到帳的退款、依據已變動回 `FailedPrecondition` |

- 分頁（三支列表相同）：keyset，排序 `placed_at` 新到舊、同時間依訂單 ID 大到小；`page_size` 0 是 20、超過 50 以 50 計、負數回 `INVALID_ARGUMENT`；`page_token` 帶篩選條件與擁有者的指紋。
- 賣家能力：`ListSellerOrders`、`GetSellerOrder`、`GetSellerOrderStatusCounts`、`ShipOrder` 要 seller 的 `CapOrderFulfill`（只要求店沒有關閉；店家停權與刪帳等待中仍可履約）。`ConfirmReceipt` 是買家方法，不需 seller 能力。`CancelSellerOrder` 要 `CapOrderContract`（seller 能力表的「取消出貨與退款受理」，見 `backend/docs/modules/seller/lifecycle.md` §10.1）。
- 列表期限：買家列表的 `payment_due_at` 每張訂單都有值；賣家列表的 `handling_due_at` 在還沒有出貨期限（未付款、付款前取消）時不帶。兩者與詳情 `timeline` 的同名欄位相同。
- 明細評價狀態 `OrderLine.review_state`：只有買家的 `ListOrders`、`GetOrder` 填，賣家與後台是 `UNSPECIFIED`。`REVIEWED`：這個訂單項目已有評價（被下架的也算）；`REVIEWABLE`：`CreateReview` 此刻會接受（規則見 `backend/docs/modules/review.md` §2）；其餘是 `NOT_REVIEWABLE`。展示層一次向 review 讀整頁，讀不到時整個請求失敗。
- 遮罩（代行者與後台詳情，欄位遮蔽、訊息不另開）：電話超過 8 個字元時只露最後 3 個（固定形式 `***-678`，不透露長度），8 個字元以下整個是 `***`；地址清空 `address_lines` 與 `postal_code`，保留 `region_code`、`administrative_area`、`locality`。收件人姓名以 rune 計：3 個以上是首字＋`***`＋尾字，2 個是首字＋`***`，1 個是 `***`（不透露長度），空字串照回空字串；詳情的 `buyer_note` 回空值，列表本來就不帶備註。兩支 `RevealRecipientContact` 回完整值與備註。店主本人與買家看到的內容不遮。
- 金額是 `google.type.Money`；`quantity` 是整數；`unit` 只有詢價訂單有值（`hawkr.common.v1alpha1.Unit`）。商品圖是 catalog 目前的商品封面（D35），下架商品照樣顯示，已刪除的商品沒有圖。
- 取消原因 `OrderCancellationReason` 是系統的四種、賣家取消（`SELLER_CANCELLED`，另帶 `remark`）與買家取消（`BUYER_REQUESTED`）。
- 退款結果 `refund`：買家與賣家的列表與詳情都帶，推導見規格 §6.4；後台沿用自己的 `PaymentRefundStatus` 原始值。
- 其餘尚未實作的方法的冪等性、停權帳號可否呼叫、請求上限於對應步驟定稿。舊 `rpc.csv:19` 與 `rest.csv:10` 的 `CheckoutValidate` 由 `PreviewCheckout` 與 `ConfirmCheckout` 內建重算與價格比對取代，不另設獨立 RPC。
- 之後的售後回應沿用 `CapOrderFulfill`、取消用 `CapOrderContract`，隨各自步驟定稿。
- 後台唯一的售後寫入是 `WaiveOrderRefund`（撤銷退款依據，見 `aftersales.md`），不做平台介入裁決（B9），也沒有獨立的售後列表與卡住單覆寫；後台訂單詳情內含售後子實體與退款、轉帳請求的唯讀資料（N7）。卡住的單由期限 job 推進（D6、N9）。

### 8.2 模組公開方法（Go，給其他模組）

| 服務 | 方法 | 呼叫者 | 對應 inventory | 新增理由 |
|---|---|---|---|---|
| `Module` | `PreviewCheckout` | httpapi（結帳預覽，步驟 3b–4 定稿） | `rpc.csv:CheckoutPreview` | — |
| `Module` | `ConfirmCheckout` | httpapi（送出結帳，步驟 3b–4 定稿） | `rpc.csv:CheckoutConfirm` | — |
| `Module` | `CreatePayment` | httpapi（`PaymentAppService.CreatePayment`） | `rpc.csv:GetOrderForPayment` | 由訂單擁有者核對歸屬與可付性後把訂單內容往下交給 `payment`，`payment` 不往上讀訂單 |
| `Module` | `OnPaymentChanged` | `events.Bus`（`payment.PaymentChanged`，步驟 4 定稿） | — | 處理付款入帳轉 `PAID`、金額核對（D-3）、已付款冪等（D-4）與逾期取消後晚到付款自動退款（N10） |
| `Module` | `OnStoreSuspended` | `events.Bus`（`seller.StoreSuspended`，步驟 4 定稿） | `rpc.csv:CancelOrderInternal` | 入列 `ordering.cancel_store_pending_orders` 執行停權商店待付款群組原子取消 |
| `Module` | `CreateFromAcceptance` | procurement（接受報價同 tx） | `rpc.csv:CreateRfqOrder` | — |
| `Module` | `OrderForReview` | review | `rpc.csv:GetOrderForReview` | — |
| `Module` | `BuyerMerchantSummary` | buyer（`httpapi/buyer` 的消費摘要） | `rpc.csv:GetBuyerMerchantSummary` | — |
| `Module` | `BuyerOrdersForSeller` | buyer（消費紀錄） | `rpc.csv:GetBuyerOrdersForSeller` | — |
| `Module` | `HasStoreSpending` | coupon（MEMBER 資格，經 `internal/app` 接 coupon 的 port） | — | 買家在店家有沒有實際消費；只回布林，不取整組摘要 |
| `Module` | `HasOrderBetween` | im（`Orders.OpenOrderBetween`） | `rpc.csv:HasOrderBetween` | — |
| `Module` | `HasOpenOrders` | accountdeletion、accountsuspension | `rpc.csv:GetMyOrderStatusCounts` | 以「有無未結訂單」布林取代整組計數 |
| `Module` | `HasOpenStoreOrders` | seller（`seller.Orders` port） | `rpc.csv:GetSellerOrderStatusCounts` | 以「店家有無未結訂單」布林供賣家關店檢查 |
| `Module` | `SellerOrderStatusCounts` | internal/app（`seller_dashboard.go`） | `rpc.csv:GetSellerOrderStatusCounts` | 供賣家儀表板讀取各狀態計數 |
| `Module` | `StoreOrderStats` | discovery | `rpc.csv:ListStoreOrderStats` | — |
| `Module` | `StorePeriodOrderStats` | seller 儀表板 | `rpc.csv:GetStorePeriodOrderStats` | — |
| `Module` | `ListOrders` | assistant | `rpc.csv:GetMyOrders` | — |
| `Module` | `BuyerOrderView` | assistant | `rpc.csv:GetOrder` | — |
| `Module` | `OrderShipments` | assistant | — | 清單要帶出貨資料時一次取回，不逐筆查詳情 |
| `Module` | `OrderAfterSales` | assistant | — | 同上，帶退貨與「未收到」申請 |

- 這張表只列步驟 2 能由盤點確定的方法；簽章在步驟 3 起隨實作定稿。
- 代行營運唯讀沒有專用的模組方法：代行與店主共用 §8.1 的 `OrderingAppService`（ADR `docs/adr/2026-12-10-delegated-access-same-resource-service.md`）。

步驟 6b 定稿的唯讀方法（`*ordering.Reader`，`*ordering.Module` 內嵌它；不需要其他依賴的呼叫端用 `ordering.NewReader(db, now)`）。都是不鎖列、不開 snapshot 的單純查詢；查無訂單回 `ordering.ErrOrderNotFound`：

| 簽章（省略 `ctx` 與 `error`） | 口徑 |
|---|---|
| `OrderForReview(orderNo) ReviewOrder` | 明細鍵是 `order_items.id`（UUID），不含商品圖（D35）；review 在步驟 6d 改接 |
| `BuyerMerchantSummary(buyerID) []MerchantSummary` | 只計有實際消費的訂單（下方定義）；`Spent` 是應付加總、`Refunded` 是退貨、未收到與賣家主動退款的加總；依最近下單時間新到舊 |
| `BuyerOrdersForSeller(buyerID, storeID, after, size) SpendingPage` | 同上的訂單集合，依下單時間新到舊（同時間依訂單 ID 降序），keyset 分頁：`after` 是上一頁的 `Next`，沒有下一頁時 `Next` 為空；`size` 1–1000 |
| `HasStoreSpending(buyerID, storeID) bool` | 這個買家在這家店至少有一張有實際消費的訂單 |
| `HasOrderBetween(buyerID, storeID) bool` | 雙方之間有 `PAID`、`SHIPPED` 或有未結案售後的訂單；待付款不算（停權後只保留履約必要的溝通） |
| `HasOpenOrders(buyerID) bool`、`HasOpenStoreOrders(storeID) bool` | `PENDING_PAYMENT`、`PAID`、`SHIPPED` 或有未結案售後（D3） |
| `SellerOrderStatusCounts(storeID) SellerOrderStatusCounts` | 有未結案售後的訂單只計入 `Aftersales`（訂單數，同一張訂單只算一次）；其餘 `PAID` 為待出貨、`SHIPPED` 為進行中、`COMPLETED` 與 `CANCELLED` 為已結；`SHIPPED` 但有已結案售後（退貨 `RECEIVED`、`LAPSED`，或「未收到」`APPROVED`）的也算已結 |
| `StoreOrderStats(days) []StoreOrderStats` | 成立訂單是已付款、未取消、未全額退款，時間窗看 `paid_at`；賣家取消看 `cancelled_at` |
| `StorePeriodOrderStats(storeID, []StatsWindow) []PeriodOrderStats` | 成立訂單同上，`paid_at` 落在 `[Start, End)`；營收是應付扣已收貨退款 |
| `ListOrders(buyerID, OrderFilter, after, size) OrderPage` | 狀態清單為空表示全部；`PlacedFrom` 含當下，零值不限；`Keyword` 比對商品名稱、規格與訂單編號；依下單時間新到舊，`Next` 為空表示沒有更多 |
| `BuyerOrderView(buyerID, orderNo) OrderDetail` | 不是這個買家的訂單回查無 |
| `OrderShipments([]orderID) map[orderID][]OrderShipment` | 沒有出貨的訂單不在結果裡；不檢查訂單屬於誰，呼叫端傳自己已經授權過的訂單 |
| `OrderAfterSales([]orderID) map[orderID]AfterSales` | 退貨與「未收到」申請各依申請時間舊到新；沒有申請過的訂單不在結果裡；同樣不檢查訂單屬於誰 |

訂單的退款口徑只定義在 `ordering.order_refunds`（`db/objects.sql`），上表的查詢、期限 job 與下列發布函式都讀它；退款依據已撤銷（`refund_revoked_at` 有值）的列不計入：

- 全額退款：已收貨退貨的 `refund_amount` 加總大於等於應付，或有 `APPROVED` 的「未收到」回報。
- 有實際消費：`COMPLETED` 且未全額退款。
- 淨額：應付扣已收貨退款，下限 0；「未收到」已同意者為 0。

跨模組唯讀函式（`db/pub.sql`，讀取者用 SQL 呼叫）：

| 函式 | 讀取者 | 口徑 |
|---|---|---|
| `ordering.pub_store_customers(store_id)` | crm | 這家店至少有一張 `COMPLETED` 訂單的買家，一人一列：`net_spent`（各完成訂單淨額加總）、`order_count`（完成訂單數，退款不扣）、`first_completed_at`（最早完成時間）、`currency`。全額退款的訂單計入訂單數與客戶、淨額 0 |

## 9. D8 與未決題

### 9.1 D8：RFQ 成交訂單（已決，Will 2026-12-16）

ADR `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`。訂單帶 `source_kind`，`CHECK` 決定 `sku_id`、`checkout_id`、`quote_acceptance_id` 誰必填；明細存快照，`QUOTE` 明細存報價數量（整數）、需求的單位與整筆貨款。扣庫存、還庫存與 `RecordSales` 只送 `CATALOG` 明細。`CreateFromAcceptance` 帶接受請求裡的收件資料（`ordering.ShippingRecipient`，經 `ordering.NormalizeRecipient`，與 `ConfirmCheckout` 同一份欄位與驗證）、報價運費與處理天數（ADR `docs/adr/2026-12-23-rfq-general-goods-and-accept-through-checkout.md`）；出貨期限 = 付款時間 + 處理天數（工作日，D6）。

`CreateFromAcceptance` 逐欄來源（步驟 6a3 定稿；「接受單」「回價版本」「發布修訂」都由 procurement 在同一個 transaction 內讀出後傳入，ordering 不讀 procurement 的表）：

| 欄位 | 來源 |
|---|---|
| `orders.source_kind`、`quote_acceptance_id` | `QUOTE`、接受單 UUID（`UNIQUE`；重送由 procurement 的冪等鍵先擋，這裡撞鍵就是錯誤，不另做回放） |
| `orders.checkout_id`、`voucher_id`、`shipping_option_*`、`order_shipping_profiles` | 無 |
| `orders.buyer_id`、`store_id`、`currency` | 接受單 |
| `orders.items_subtotal` | 回價版本的 `goods_amount` |
| `orders.shipping_fee` | 回價版本的 `shipping_amount` |
| `orders.discount_amount` | 0 |
| `orders.payable_amount` | `items_subtotal + shipping_fee`，必須等於接受單的成交價，不等就回內部錯誤並回滾 |
| `orders.receiver_*`、地址欄 | 接受請求的收件資料；procurement 已確認國別、縣市、行政區與發布修訂相同，不存收件原文 |
| `orders.buyer_note` | 空字串（詢價備註留在詢價） |
| `orders.handling_days` | 回價版本的 `handling_days` |
| `orders.placed_at`、`payment_due_at` | 接受時間、接受時間＋30 分鐘（與 `CATALOG` 同一個常數，D46） |
| `orders.status`、`paid_at`、`handling_due_at` | 應付大於 0 是 `PENDING_PAYMENT`；應付 0 直接 `PAID` 並寫兩個時間（D10） |
| `order_items.product_title` | 發布修訂的 `item`（買家的品項，不用分類名稱） |
| `order_items.sku_id`、`product_id`、`sku_name` | 無、無、空字串 |
| `order_items.quantity`、`unit` | 回價版本的 `offered_quantity`、發布修訂的 `unit` |
| `order_items.line_total` | 同 `items_subtotal` |
| `order_items.unit_price` | 無（NULL，契約的 `unit_price` 不設）：整筆貨款不一定能被數量整除，不編造最小單位的整數單價；`CHECK` 守 `sku_id` 與 `unit_price` 同有同無 |

接受報價的 transaction 順序：冪等回放 → 讀回價取得店家（不鎖）→ 鎖買家並檢查可下單 → 鎖店家並檢查營業中 → 鎖回價列 → 鎖現行修訂並比對 → 鎖對話列（`FOR SHARE`） → 看進行中的成交 → 日曆涵蓋檢查與建單 → 寫接受單。ordering 在這裡只 `INSERT`，不等別人的列鎖，所以建單排在 procurement 的鎖之後不違反全域順序。店家的鎖要與停權的更新互斥：停權先提交就拒絕接受，接受先提交時停權排入的取消 job 一定看得到這張訂單。

### 9.2 D12：client 畫面流程

- 需要 Will 逐頁確認的是結帳送出後的付款頁、買家訂單詳情的售後入口、賣家訂單與售後的處理畫面。草擬原則：API 先以 §8 的方法面為準，畫面流程確認前不改 UI；確認結果可能改變的只有「買家取消入口是否包含已付款未出貨」與「賣家售後回應畫面的欄位」，不改模組規則。

## 10. 已定案的取捨（N1–N10）

N1–N10 全數定案並併入上文與計畫檔（`backend/docs/plans/2026-12-16-b8-ordering.md`）：N1 再申請（§2、§6.2）、N2 River 交易式入列金流（§2–§6.4）、N3 日曆檢查與告警（§5、§11）、N4 運送設定檔與處理天數（§2、§4）、N5 全額退款維持 `shipped`／0 元不開售後（§3）、N6 退貨輸入規則（§2、§6.2）、N7 後台唯讀（§8.1）、N8 未收到與確認收貨並行（§3、§6.3）、N9 逾期視為收到（§2、§6.2）、N10 付款 30 分鐘逾時與自動退款（§3–§4）。其中 N1（再申請次數）、N8（確認收貨與未收到）、N9（確認期限）由 ADR `docs/adr/2026-12-23-aftersales-limits-without-platform-ruling.md` 修訂，現行規則以 §6.2、§6.3 為準。
