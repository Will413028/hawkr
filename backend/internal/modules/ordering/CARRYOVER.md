# ordering 模組的沿用盤點

本檔記錄 `order-service` 與 `aftersales-service` 搬進單體 `ordering` 模組時對沿用機制的重新判斷。決定依據：`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`（發票退場、售後併入 ordering）、`docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`（N1–N11）、`docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`（D8）、`docs/adr/2026-12-16-international-postal-address-model.md`（國際地址）、`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`（D15–D19、D33、D34）。規格見 `backend/docs/modules/ordering.md`。

## 沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| TSID 主鍵與 `"O" + TSID % 10^9` 訂單號（`OrderNoGenerator`） | 跨服務需依賴可排序 BIGINT 且對外短碼固定長度 | 不成立：系統未上線（無舊資料）；主鍵採 UUIDv7，取模 10^9 在高量會碰撞且舊碼無重試（defects D-15） | 主鍵用 UUIDv7；對外可見單號用獨立 `UNIQUE` 隨機碼加資料庫衝突重試（D2） | 改：各表主鍵用應用層 UUIDv7（無 DEFAULT）；`order_no` 為 `O`＋12 碼 Crockford Base32（`crypto/rand` 60-bit 熵，總長 13），於交易內以 `db.InSavepoint` 重試 `23505`（D2） |
| 雙階段庫存補償表 `stock_tx_records` 與 `StockCompensationWorker` | 跨微服務無法在單一交易扣庫存 | 不成立：單體內 `ordering` 與 `catalog` 同庫同交易（D1） | 同交易扣庫存與建單，失敗整筆回滾 | 刪除表與補償 worker：在 `ConfirmCheckout` 單一 `DB.InTx` 內呼叫 `catalog.DeductStock`（D1） |
| 結帳預覽寫入 Redis 快照（TTL）與 `CheckoutValidate` | 跨服務快取避免重算 | 不成立：單體可即時讀取 `catalog`、`seller`、`coupon`；Redis 快照有被 `getAndDelete` 誤刪的競態（defects D-14） | 請求帶預期單價、選用選項與 idempotency key，於交易時向權威來源重算與比價（Stripe idempotent requests） | 刪除 Redis 快照與 `CheckoutValidate`：改為 `PreviewCheckout`／`ConfirmCheckout` 即時重算比對，並以 `ordering.checkouts(buyer_id, idempotency_key)`＋`request_hash`（SHA-256 32 bytes）保證冪等（`ordering.md` §4） |
| 政策常數 5 欄（`commerce`、`collection`、`fulfillment_mode`、`invoice_model`、`policy_version`） | 同一套引擎需切換多套商業與開票規則 | 不成立：發票退場、物流商退場且只有一種賣家自管履約，`OrderPolicyResolver` 恆回同一組常數（D7） | 不在核心表存未啟用的死常數欄 | 刪除 5 欄（D7） |
| 訂單舊物流欄（`delivery_temp`、`cvs_*`、`sender_*`、`dimension_sum`、backstop） | 支援超商、溫層與平台向物流商建單 | 不成立：B3 刪除物流商建單與溫層，改由賣家自管出貨（ADR fulfillment-seller-managed-shipping） | 獨立 `shipments` 子表記錄承運商與追蹤號，支援一單多筆（0..N） | 刪除舊物流欄；新增 `ordering.shipments`（D1、計畫範圍） |
| 單欄 `shipping_fee` 無運費規則快照 | 全店只有單一固定運費設定 | 不成立：賣家可建多個運送設定檔、自訂區域與多寄送選項（D15、D34、N4） | 在訂單保留計價當下的選項摘要，並在子表快照各設定檔的區域、版本、費率、處理與運送天數（Shopify ShippingLine） | 保留 `orders.shipping_fee` 並新增選項摘要欄（`shipping_option_handle`、`shipping_option_name`、`shipping_option_combined`、`handling_days`）與子表 `ordering.order_shipping_profiles`（不存 `zone_id`，D34、N4） |
| `order_items.image_object_key` 存快照圖檔 key | 訂單明細需獨立保存商品圖避免商品刪除後破圖 | 不成立：`catalog` 只軟刪不硬刪（`TestCatalogNeverHardDeletesProductsOrSkus`）；存複本還要非同步複製媒體（D35） | 展示層向商品目錄讀取目前商品／SKU 封面圖（Shopify／Amazon；`QUOTE` 單無圖） | 刪除圖片欄位：不複製媒體，由 `httpapi` 展示層向 `catalog` 讀目前封面圖（D35） |
| 獨立服務 `aftersales-service`、MQ 倒數暫停與申訴佔位 | 售後案件需獨立生命週期與平台介入裁決 | 不成立：B9 不做平台介入裁決，售後併入 `ordering`（ADR invoice-retirement D3）；被拒案件仍佔位會擋死買家再申請（N1） | 退貨與未收到為訂單的子實體；未結案以 `EXISTS` 推導並以 partial UNIQUE index 確保同時至多一筆未結案（D3、N1） | 併入 `ordering` 的 `return_requests`、`not_received_reports`、`after_sale_evidence`；廢除倒數暫停、`DELIVERED`、`DELIVERY_FAILED_NO_REFUND` 與申訴（D3、D5、D6、N1、N6、N8、N9） |
| 請求表 `refund_requests`、`grant_payment_tasks`、`auto_refund_tasks`、`financial_logs` | 跨服務非同步追蹤金流指令與重試狀態 | 不成立：`payment` 與 `ordering` 同庫，但 `payment` 命令拒絕在 tx 內呼叫且 `lockorder` 排在 `ordering` 之前（N2） | 交易內寫業務列與 River 交易式 job，commit 後呼叫 `payment`；結果事實向 `payment` 查詢，不複製帳務副本 | 刪除四張表：改用 River job `ordering.submit_refund`、`ordering.submit_transfer`、`ordering.close_payment`，重試耗盡寫 `jobs.job_discarded` error log（N2、N11） |
| 台灣地址欄位與單一新台幣整數欄 | 僅服務台灣國內訂單與新台幣整數 | 不成立：採用國際郵政地址模型（ADR `2026-12-16-international-postal-address-model`）與全契約幣別模型（D16、ADR S6） | 存 `region_code`、`postal_code`、`administrative_area`、`locality`、`address_line1`、`address_line2`，金額帶 `currency`（CHECK 限平台幣別表） | `orders` 採國際地址欄位（TW 加格式 CHECK）與 `currency TEXT NOT NULL CHECK (currency IN ('TWD'))`（2b2、2b5a） |
| 付款逾期掃描 24h／12h（反查 payment）與工作日無覆蓋檢查 | 長付款窗可避免短時回調競爭，且未定義日曆缺失行為 | 不成立：付款窗統一 30 分鐘（N10）；逾期取消前不反查，事後收到付款由 `payment` 自動退款；結帳需先確保營運日曆涵蓋處理天數（N3） | 建單寫入 `payment_due_at`；結帳先驗 `bizcalendar` 涵蓋，並於 12 月起每日告警次年日曆缺失（N3、N10、N11） | 寫死 `payment_due_at`＝建單＋30 分鐘；新增每日 River job `ordering.calendar_coverage_check` 在 12 月 1 日起檢查次年日曆（N3、N10、N11） |
| RFQ 非目錄明細共用同表並建隱藏 SKU | 舊設計預留 `sku_id` 可空或另建臨時商品 | 不成立：D8 明定 `source_kind` 區分 `CATALOG`／`QUOTE` 並在 `order_items` 存數量與單位 | `orders` 帶 `source_kind` 互斥檢查，`order_items` 存整數數量與單位代碼 `unit` | 實作 `source_kind`（`CATALOG`／`QUOTE`）互斥 CHECK 與 整數 `quantity`＋`unit`（D8、D56） |
| 訂單發票快照表 `order_invoice_snapshots` 與發票事件 | 系統需開立台灣電子發票 | 不成立：台灣電子發票已退場（ADR `2026-12-16-invoice-retirement-and-aftersales-in-ordering` D1） | 不建相關表與欄位 | 刪除（D1） |
| `order_outbox` 與 RabbitMQ 消費者／發布者 | `order-service` 與 `aftersales`、`invoice`、`review`、`crm` 靠 MQ 溝通 | 不成立：模組都在單體內同庫同交易，`invoice` 已退場，`aftersales` 已併入 | 模組內用 `platform/events` 同交易事件與 River job（單體規則 4） | 刪除 outbox；步驟 3c 僅於 `legacy/paymentrelay` 以 `OwnsOrder` 分流舊系統事件，B8a 全刪（D32） |
| 舊內部查詢的狀態碼集合（未結 `0,10,20,30,32,35,40`、聯絡放行 `10`–`40`、消費紀錄 `50,60`） | 消費端要知道哪些訂單算未結、成立與消費 | 成立，但代碼與狀態機已換 | 由訂單擁有者依自己的狀態機與子實體定義，回傳布林或已彙總的數字 | 改：消費端不持有狀態集合，口徑寫在規格 §8.2 |
| 舊查詢回傳商品圖鍵、付款方式字串 | 訂單自己存圖與付款方式 | 不成立：D35 不存圖；付款事實屬 `payment` | 不在訂單讀取複製別人的事實 | 刪除：`OrderForReview` 不含圖鍵，assistant 的 `PaymentMethod` 留空 |
| 停權時取消該店待付款訂單（`SellerSuspendedConsumer`，逐筆、單筆失敗繼續） | 停權店家的待付款訂單不能再成交 | 成立 | 同庫事件排交易式 job，逐群組各自一個 transaction | 沿用：`seller.StoreSuspended` 排 `ordering.cancel_store_pending_orders`；單一群組失敗記 log、繼續下一個，整輪錯誤合併後由 job 重試 |
| 付款事件去重表 `payment_event_dedup` 與 `PaymentDedupCleanupJob` | 跨服務訊息至少送達一次，重複事件要靠表擋 | 不成立：付款事件在單體內同庫發布，重複處理由訂單狀態的條件更新擋下 | 狀態轉移用條件更新達成冪等，不另存事件表 | 刪除表與清理排程 |
| 優惠券核銷與釋放任務（含 `TaskCleanupJob` 清任務表） | 跨服務呼叫失敗要有任務列重試 | 不成立：`coupon` 同庫，`Redeem`／`Release` 與訂單轉移同一個 transaction | 同庫的副作用與業務寫入同交易提交 | 刪除任務表；完成與取消的 transaction 內直接呼叫 `coupon` |
| `CartCleanupRetryWorker`（建單後每 30 秒重試清購物車） | 購物車在另一個服務，建單後清除可能失敗 | 不成立：`cart` 同庫 | 同庫的副作用與業務寫入同交易提交 | 刪除 worker：`ConfirmCheckout` 的 transaction 內呼叫 `cart.RemovePurchased` |
| 評價快照（`ReviewEventConsumer` 寫 `is_reviewed`、覆寫 `orders.review`） | 訂單頁不跨服務查詢就要顯示評價狀態 | 不成立：可在讀取時向 `review` 模組查 | 讀取時由傳輸層組裝，不複製另一個模組的事實 | 刪除兩欄與 consumer：`httpapi/ordering` 讀取時查 `review` |
| 逾期付款掃描每 15 秒一輪，取消前反查 `payment` | 庫存與券要在期限後儘快歸還；不能取消已付款的訂單 | 前者成立，15 秒沒有必要（期限本身 30 分鐘）；後者改由晚到付款退款處理 | 週期掃描讀業務列上的期限；晚到的付款自動退款 | 改：`ordering.cancel_expired_payments` 每分鐘；不反查，取消同 tx 排 `ordering.close_payment`，晚到付款自動退款（N10） |
| 新增：補送掃描 `ordering.resubmit_payment_commands`、`ordering.resubmit_transfers`（每 10 分鐘） | 交易式 job 重試用完會被丟棄，已提交的取消、完成仍要走到金流終態 | 成立 | 以業務資料對帳補送（reconciliation sweep） | 新增；依據列記「payment 已接受命令」（transactional outbox：業務列就是命令），掃描只讀未標記的列（ADR `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` 修訂 2；限制見 `backend/docs/modules/ordering/errors-limits.md` §12） |
| 新增：訂單個資結束滿 180 天清除（`ordering.purge_personal_data`） | 蒐集目的消失後不再保留收件個資 | 成立（ADR `2026-12-22-order-recipient-pii-reveal-reason-masking-retention`、`2026-12-24-order-purge-covers-aftersales-content-and-assistant-chats`） | 定期掃描到期資料並清除 | 新增：每日掃描，鎖後重新判斷結清條件 |
| 新增：買家端 `return_requests`、`not_received_reports` 以 `UNIQUE (order_id, request_id)` 自己判重 | 重送不能建第二筆售後 | 成立 | 以資源列上的唯一鍵判重 | 新增於模組層：共用冪等層的範圍是被操作的店家（ADR `2026-12-11-single-store-scoped-idempotency-layer`），買家寫入不在其中，售後列本身長期保存 |

## 傳輸層的沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| gRPC metadata 傳 `account_id` 並當成 `buyer_id` | 假設兩者數值相同或信任上游轉傳 | 不成立：`account_id` 與 `buyer_id`／`store_id` 不可互換 | 入口由 session 解析帳號後向 `buyer`／`seller` 解析業務鍵（`httpapi` 職責） | 刪除：模組方法收業務鍵 `buyer_id`／`store_id`（步驟 3b 起，Connect 在 `httpapi/ordering`） |
| `GrpcResponseCode` 與舊 REST 字串數字欄位 | 舊版 gateway REST 與 gRPC 相容 | 不成立：改用 Connect 與 protobuf JSON 規範（`docs/conventions/api-design-guidelines-connect.md`） | Connect status code＋`apperr` `ErrorReason`＋`google.type.Money` | 改為 Connect `OrderingAppService`／`OrderingAdminService`（步驟 3b–8，本步 3a 不含 Connect） |
| 內部服務 RPC 不檢查呼叫者權限（defects D-11） | 跨服務內網邊界信任 | 不成立：模組間為 Go in-process 呼叫，無網路邊界 | 對外只暴露買家／賣家／後台 Connect，跨模組改為 Go 方法 | 改為 Go 公開方法；舊內部 RPC 隨 B8a 刪除 |
| 訂單列表的 offset 分頁與依狀態回傳的顯示字串 | 畫面要跳頁與總筆數 | 不成立：client 尚未改接，API 規範以 keyset 分頁、顯示文字在 client | AIP-158 keyset；狀態回 enum | 改：`placed_at, id` keyset，不回狀態文字 |
| 代行專用的訂單列表、詳情、收件人聯絡三支 REST 與專用 DTO（遮罩手機、城市與區） | 代行者看到的資料形狀與店主不同 | 成立：代行者仍不得直接看到電話與詳細地址 | 同一支 API 換主體、以欄位遮蔽表達（ADR `2026-12-10-delegated-access-same-resource-service`） | 改：與店主共用 `OrderingAppService`，遮罩在欄位上，揭露是另一支留稽核的方法 |
| 代行訂單 keyword 不比對電話與地址 | 搜尋命中與否會揭露沒有顯示的個資 | 成立 | 搜尋範圍不超過呼叫者看得到的欄位 | 沿用，店主也套同一範圍 |
| 出貨不可代行、`ShipOrder` 沒有 `request_id` | 管理員不能代替店主出貨；重送靠訂單狀態擋 | 不成立（ADR `2026-12-22-delegation-own-admin-identity-and-order-actions` D4） | 店主與代行同一支方法、寫入經共用冪等層（ADR `2026-12-10-delegated-access-same-resource-service`、`2026-12-11-single-store-scoped-idempotency-layer`） | 改：代行要 `ORDERS_FULFILL`，兩種呼叫者都帶 `request_id`；`OrderShipped` 帶代行者供 delegation 同 transaction 寫稽核 |
| 取消不可代行、`CancelSellerOrder` 沒有 `request_id`、重送靠訂單狀態回成功 | 管理員不能代替店主取消；狀態就是冪等鍵 | 不成立（ADR `2026-12-23-delegated-refunds-execute-the-sellers-request` D1） | 與 `ShipOrder` 同一套：共用冪等層回第一次的回應，新的請求看目前狀態 | 改：代行要 `ORDERS_REFUND`，兩種呼叫者都帶 `request_id`，已取消訂單的新請求回 `ORDER_STATUS_INVALID`；`OrderCancelled` 帶代行者供 delegation 寫稽核、notification 通知店主 |
| 主動退款不可代行、`seller_refunds.request_id` 自己判重 | 管理員不能代替店主退款；模組層冪等 | 不成立（ADR `2026-12-23-delegated-refunds-execute-the-sellers-request` D1、`2026-12-11-single-store-scoped-idempotency-layer`） | 與 `CancelSellerOrder` 同一套：只留 API 層共用冪等 | 改：刪除 `request_id` 欄位與唯一約束；代行要 `ORDERS_REFUND`，`SellerRefundIssued` 帶代行者供 delegation 寫稽核、notification 通知店主 |

## 與舊服務的差異

- 系統從未上線，不搬移 `order-service`／`aftersales-service` 資料，建立全新 10 張表的 Atlas baseline schema（`checkouts`、`orders`、`order_shipping_profiles`、`order_items`、`shipments`、`cancellations`、`return_requests`、`not_received_reports`、`after_sale_evidence`、`seller_refunds`）。
- 發票快照與相關流程全面退場；售後主線併入 `ordering`；平台介入裁決、補償券、倒數暫停、`DELIVERED`／`DELIVERY_FAILED_NO_REFUND` 狀態與獨立金流任務表全部刪除。
- `order_no` 改為 `O`＋12 碼 Crockford Base32 隨機碼並於 `db.InSavepoint` 重試碰撞；`orders` 支援 `CATALOG`／`QUOTE` 來源、國際地址模型、平台幣別表與運送設定檔快照；`order_items` 存整數數量、不存圖片欄。
- 新增每日 River periodic job `ordering.calendar_coverage_check` 。

## 步驟 7：會員資格與客戶統計讀訂單

| 照搬的機制 | 從零設計 | 結論 |
|---|---|---|
| 全額退款的判斷在各 query 各寫一份 | 一個定義，讀取者共用 | 改：view `ordering.order_refunds`，期限 job、統計、消費紀錄與 `pub_store_customers` 共用 |
| 收件資料的清除起算用 payment 退款列的 `updated_at` 當退款成功的結案時間 | 退款成功後那一列不再寫入 | 不成立：入帳金額與查回次數的寫入也會改它，清除起算會往後移 | 結案時間是獨立的事實欄 | 不沿用：payment 的 `RefundClosureByOrderNos` 改用 `refunds.status_changed_at`（只在狀態改變時寫）與未作廢結案時間的最大值 |
| `OrderParties`（舊 `GetOrderForAfterSales`） | 沒有呼叫端就不留 | 刪除：唯一呼叫端 `legacy/crmconsumer` 已退場 |

## CodeMeta 訂單、售後值域與錯誤碼的去向

CodeMeta 沒有訂單與售後的值域與錯誤碼。狀態與原因由 `ordering` 的型別與 CHECK、`api/` 的 proto enum 擁有，顯示文字在各 client。

| CodeMeta 值域 | 去向 |
|---|---|
| `OrderItemStatus` | 刪除：明細沒有退款狀態欄，退款由子實體與 `payment` 推導 |
| `OrderCancelReason`、`OrderCancelByRole` | `ordering.cancellations` 的原因與取消方 |
| `SellerCancelStatus` | 刪除：賣家取消只限未出貨，沒有自己的狀態機（D13） |
| `RefundRequestStatus` | 刪除：沒有退款請求表，退款狀態只向 `payment` 讀 |
| `AfterSaleCaseStatus` | `ordering.return_requests`、`not_received_reports` 與 `cancellations` 各自的狀態 |
| `AfterSaleAppealEventType`、`AfterSaleResolutionSource` | 刪除：沒有平台介入裁決（主計畫 B9） |
| `AfterSaleAuditActor`、`AfterSaleAuditAction` | 刪除：操作者記在子實體的欄位，後台操作由 `adminaudit` 記 |
| `OrderEventType`、`AfterSalesEventType` | 模組內的 `platform/events` 型別 |
| `WorkerTaskStatus` | River job 狀態 |
| `FinancialLogType` | `payment` 的帳務事實 |
| `ShippingTemperature` | 刪除：不做溫層 |
| `CartItemUnavailableReason` | `api/` 的 `CartLineUnavailableReason` |
| `OrderStatus` | `ordering` 的訂單狀態與 `api/` 的 proto enum |
| `AfterSaleAppealState`、`AfterSalePlatformDecisionOutcome` | 刪除：沒有平台介入裁決 |
| `RefundReason` | 退貨原因是 `api/` 的 `ReturnReason`、取消原因是 `OrderCancellationReason` |
| `AfterSaleResolutionType` | 刪除：沒有裁決決議類型 |
| `AfterSaleRejectReason` | 刪除：拒絕理由是賣家填的文字（`reject_reason`） |
| `AfterSaleEvidenceType` | `ordering.after_sale_evidence` 的 `role` |
| `ShippingMethod` | 刪除：出貨記承運商與追蹤號，沒有物流方式值域 |
| `ProcurementOrderProvisioningState` | 刪除：沒有消費端 |
| 錯誤碼 4001–4099、9001–9099、6005 | Connect 狀態碼與 `api/` 的 `ErrorReason` |

`RefundSource`、`CommerceModel`、`CollectionModel`、`FulfillmentMode`、`InvoiceModel` 與配送域的值域同時掛在 payment、invoice、shipping 名下（`RefundSource` 等五個也在 `GO_REGISTRY_ENUMS`），不屬於只由訂單、售後使用的值域，留到階段 C 隨 CodeMeta 一起刪。

## 公司時期未完成項的處置

| 項目 | 處置 |
|---|---|
| #2390 建單不重算金額、沒有守門 | 失效：建單只有 `ConfirmCheckout` 與 `CreateFromAcceptance`，金額由伺服器重算或取自接受單，預期價格不符即拒絕 |
| #1802 結帳預覽的 Redis 寫入沒有降級 | 失效：沒有 Redis 快照 |
| #1861 退款鏈的寫入原子性、冪等、worker 復原 | 已處理：業務列與 River job 同 transaction，payment 以 `request_key` 冪等，遺失的 job 由補送掃描重新入列 |
| #1867 `order_outbox` 唯一約束與建單冪等測試 | 失效：沒有 outbox；建單冪等是 `checkouts` 唯一鍵加請求雜湊（`TestCheckoutIntegrationIdempotencyAndConcurrency`） |
| #1869 只增不改的訂單狀態轉移稽核表 | 待決。現況：沒有轉移表；訂單列存各轉移時間，取消與售後有自己的列，後台寫入記 `adminaudit`。建議：等出現「查不出某次轉移是誰、何時做的」的客服或爭議案例再加 |
| #2363 可執行動作由後端回傳 | 待決。現況：訂單回應沒有可執行動作欄位，website 由狀態、售後子實體與期限推導（`website/lib/orders/after-sale.ts`），伺服器在寫入時仍會驗證。建議：第二個 client（iOS 訂單畫面）開工前決定 |
| #3529 狀態 54（配送失敗未退款）下游沒關閉 | 失效：沒有這個狀態（D3） |
| #3532 退款補償券沒有自動發放 | 失效：不做補償券（D13、D14） |
| #3592 付款時間以現在時間後備 | 已處理：成功的付款事件沒有付款時間時回錯誤，不寫入（`OnPaymentChanged`） |
| #3609 付款成功事件處理失敗仍被 ACK | 失效：沒有訊息佇列；`PaymentChanged` 在付款的同一個 transaction 內處理，訂閱者回錯誤整筆回滾、由 job 重試 |
| #3526 多賣家結帳第二階段與四項後續 | 失效：結帳整段重寫，多店一次結帳已有（D37）；四項後續針對舊實作 |
| #3528 異常訂單 API 的狀態值域與後台端點 | 失效：舊金流的異常狀態已隨金流退場；需要人處理的款項在後台待辦與「待補／待收回」清單 |
| buyer #99 「已完成」分頁混入已取消與全額退款 | 失效：買家分頁依訂單狀態區分，已取消有自己的分頁，全額退款的訂單在列上顯示退款結果；buyer-app 已移除 |
| #2504 售後申請與訂單完成的競態 | 已處理：完成的 transaction 鎖訂單列後重驗沒有未結案售後與全額退款 |
| #3293 重開已關閉的申訴窗 | 失效：沒有申訴 |
| #3489 售後與物流履約的接線缺口 | 失效：物流商退場 |
| #3491 逆向物流取消後的案件狀態與退款資格 | 失效：退貨由買家自寄，沒有逆向物流單 |
| #3575 賣家取消原因到不了訂單 | 已處理：`cancellations` 存取消方、原因與說明，買家看得到 |
| #3607 系統取消暫時性失敗靜默丟單 | 失效：沒有跨服務訊息；取消是同庫 transaction，job 失敗會重試 |
| #3514 案件時間軸保存滿 5 年 | 失效：發票退場後沒有折讓的法定保存期；售後列保留，個資結束滿 180 天清除 |
