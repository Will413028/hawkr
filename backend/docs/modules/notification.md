# notification 模組行為規格

本文是單體 `notification` 模組行為的唯一來源。範圍：通知型別、收件匣、偏好、裝置 token、推播與 email 的投遞、後台公告、串流訊號、保留期與個資清除。決策與演進見 ADR `docs/adr/2026-10-05-notification-module.md`、`docs/adr/2026-11-23-notification-a8-execution-decisions.md`（A8 計畫 D0–D32 的對照）；機制的沿用盤點在 `internal/modules/notification/CARRYOVER.md`，維運（重送、未觸達查詢）在同目錄 `RUNBOOK.md`，不變量在各 `AGENTS.md`。

## 1. 範圍與公開介面

- 資料在 schema `notification`（`db/schema.sql`）：`intents`、`inbox_items`（與連結表 `inbox_item_intents`）、`deliveries`、`device_tokens`、`preference_overrides`、`announcements`、`email_suppressions`。
- 對外 API 是 Connect：`hawkr.notification.v1.NotificationAppService`（收件匣列表、未讀數、已讀、全部已讀、批次刪除、偏好讀寫、裝置 token 註冊與刪除、`WatchNotifications` 串流）與後台 `hawkr.admin.notification.v1.NotificationAdminService`（公告建立與列表、重送投遞、未觸達查詢）。代行者不能呼叫（D9）。
- 模組本體只回報來源事件，不被來源模組 import：依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。賣家工作區訊號由 `ordering` 在自己的 transaction 內發 `SellerOrdersChanged`（`events.PublishRequired`），notification 以名稱 `ordering.SellerOrdersChangedSubscriber` 訂閱並送 `pg_notify`（D19）；它不對應任何通知型別，不在訂閱表裡，serve 與 worker 都要接，漏接時 `ordering` 的動作回錯誤。
- 只接單體模組的事件。

## 2. 通知型別

- 型別定義在程式碼（`internal/registry`）：每個型別宣告 typed 參數、受眾（BUYER 或 STORE，一個型別一個受眾）、偏好分類、呈現分類、渠道、冪等鍵來源、可選的聚合鍵、actor 欄位、zh-TW／en 文案、深連結與可選的推播圖片。型別沒有資料表，文案是編譯期檢查的訊息目錄（`internal/text`，`make uitext` 生成）。
- 註冊表自檢（`internal/registry` 測試）強制：每個型別有冪等鍵來源、分類在偏好分類清單、呈現分類在 D6 清單、聚合鍵只在宣告可聚合的型別、參數不含第三方名稱欄位。每個型別有 zh-TW、en 固定輸出的比對測試（`testdata/rendered.golden.json`；新增或改文字時以 `UPDATE_GOLDEN=1` 重寫）。
- 偏好分類（D4、D18、D29）：交易必要（`ORDER`、`SHIPMENT`、`AFTERSALES`、`PAYOUT`、`ACCOUNT`，店家另有 `SHIPMENT_ANOMALY`）收件匣與 email 不可關；互動（`CHAT`、`REVIEW`、`COMMENT`、`LIKE`、`FOLLOW`、`FOLLOWED_STORE_POST`、`PROCUREMENT`）可關；行銷（`COUPON`、`RESTOCK`）預設開、可關；`ANNOUNCEMENT` 收件匣不可關、推播可關、不寄 email。規則在 `model.Delivers`、`model.Disableable`，與 proto 同步。
- 呈現分類是 10 個 enum（D6），不是每型別一個值；推播與串流訊號另帶狀態重讀提示（`ORDER`、`AFTER_SALE`、`SELLER_STATUS`，可為空）。
- 買家措施型別（分類 `ACCOUNT`，受眾只有 BUYER，收件匣與 email，深連結是該筆處分詳情）：`buyer_measure_issued`（`moderation.BuyerMeasureCreated`，冪等鍵是措施 ID）、`buyer_measure_revised`（`BuyerMeasureRevised`，措施 ID 加版次）、`buyer_measure_ended`（`BuyerMeasureEnded`，原因是撤銷或到期，冪等鍵是措施 ID 加原因；刪帳號造成的結束與申覆成立的撤銷不寫意圖，`TestAccountDeletionEndingAMeasureNotifiesNobody`、`TestAnAcceptedAppealSendsOnlyTheAppealResult`）。每一筆都通知；另有限制或停權仍生效時內文寫明。限制的內文說明不能做的事，以及既有訂單與店家身分不受影響。
- 買家處分通知（上列三型、`enforcement_appeal_decided`、`content_hidden`、`content_hide_lifted`）都連到該筆詳情；成立、修改、到期結束與內容下架在寫入時仍可申覆者寫出申覆期限，撤銷的不寫。內容下架以措施 ID 連到詳情。管理員解除買家內容下架一律送 `content_hide_lifted`，不論內容是否還在或看得到，文字只說隱藏已解除；申覆成立只送 `enforcement_appeal_decided`。每個通知型別都要分類（`TestEveryNotificationIsClassifiedAndEnforcementOnesLinkToTheirDetail`、`TestMeasureNoticesStateTheAppealDeadlineOnlyWhenOneIsGiven`、`TestHiddenNoticeNeedsItsEnforcementAndDeadline`）。
- 店家的警告、下架與終止合作通知寫出申覆期限（`moderation.MeasureCreated` 帶 `AppealDeadline`，`TestStoreMeasureNoticesStateTheAppealDeadline`）；停權措施的通知見下列「停權通知」。
- 停權通知每筆措施各一次，`seller.StoreSuspended`、`seller.StoreUnsuspended` 不產生通知；「仍有其他停權」或「已解除」由 moderation 在發事件的交易內判定並放在事件的 `Suspension`，通知端不查現值：

| 時機 | 事件 | 型別與內容 |
|---|---|---|
| 停權措施建立 | `MeasureCreated`（SUSPENSION） | `store_suspended`，冪等鍵是措施 ID，帶申覆期限，連到措施詳情 |
| 預告終止建立 | `MeasureCreated`（TERMINATION） | `store_measure_issued`，寫出生效日與申覆期限 |
| 預告終止生效（立即終止不發） | `TerminationTookEffect` | `store_suspended`，冪等鍵是措施 ID |
| 到期、admin 結束 | `MeasureEnded`（不帶 `RequestID`） | `store_measure_ended`；附「仍有其他停權」；全部結束時改用「店家已解除停權」 |
| 撤銷 | `MeasureRevoked`（原因不是接受申覆） | `store_measure_revoked`，狀態句同上 |
| 接受申覆或解除請求 | `MeasureRequestDecided` | 只有 `store_measure_request_decided`，內文附狀態句 |

- 停權期間新開的店不另發停權通知。
- 店家關閉相關型別（分類 `ACCOUNT`）：`store_closed`（`seller.StoreClosed`）、`store_resumed`（`seller.StoreResumed`、`seller.StoreReopened`），收件匣、推播、email，冪等鍵是事件 ID。`store_closed` 的收件帳號由事件帶入，所以已關閉的店也收得到，帳號已刪除時不寫任何列，深連結是 `/seller-center/earnings`；`store_resumed` 處理時店家仍在停權就不寄（解除停權由措施的結束、撤銷或裁定通知告知）；`store_deletion_requested`（`offboarding.StoreDeletionPending`，店家已在關閉中時也發，一次申請一則）只寄 email。
- 深連結是 website 相對路徑加語系前綴（D20），沒有路由的目的地不產生連結。格式與路徑表（路由核對日 2026-11-24）：

  - `deep_link` 是 website 相對路徑：以 `/` 開頭、沒有 host、沒有 scheme；可帶 query。推播 data 的 `deep_link` 鍵是同一個值。
  - 語系前綴：收件人語系是 en 時前綴 `/en`，zh-TW 不加前綴。下表的路徑不含前綴。
  - 路徑必須是下表中已存在的 website 路由；伺服器不產生沒有路由的路徑。沒有目的地的型別，`deep_link` 為空字串。
  - App 把路徑對應到自己的畫面（universal link／App Links 接受 `/en/…`）；遇到不認得的路徑開收件匣。
  - `/sellers/{storeCode}` 的路徑段是店家的 store_code，不是 store id；伺服器必須用店家的 store_code 組這些路徑。
  - App 的聊天 banner 抑制從路徑判斷聊天室（D6）：路徑符合下表聊天列時，取最後一段 `{targetId}`。

| 目的地 | 路徑 | 受眾 | 備註 |
|---|---|---|---|
| 買家訂單詳情 | `/account/orders/{orderNo}` | BUYER | 另有 `/orders/{orderNo}` 結帳後頁面，通知用前者 |
| 買家售後詳情 | 用買家訂單詳情 `/account/orders/{orderNo}` | BUYER | 售後通知不連舊路由 `/account/after-sales/{caseNo}` |
| 聊天（買家） | `/account/messages/{targetId}` | BUYER | |
| 聊天（賣家） | `/seller-center/messages/{targetId}` | STORE | `targetId` 是買家 ID（`website/lib/chat/types.ts` 的 `targetUserId` 說明）；買家端是店家 ID |
| 店家論壇串 | `/sellers/{storeCode}/messages/{threadId}` | BUYER、STORE | 公開頁；`threadId` 是論壇串的 ID，不是貼文 ID。論壇項目不發布事件，通知不使用此路由；貼文的留言、回覆、留言讚用下一列的貼文列表 |
| 貼文 | 無獨立路由 | - | 只有店家貼文列表 `/sellers/{storeCode}/posts`；追蹤的店發文、貼文讚、貼文留言、回覆與留言讚都用此列表 |
| 店家頁 | `/sellers/{storeCode}` | BUYER | |
| 商品頁 | `/products/{id}` | BUYER | 補貨通知 |
| 買家優惠券 | `/account/coupons` | BUYER | 券到期提醒（`voucher_expiring`）；頁面是買家券列表，沒有單券路由 |
| 評價 | 買家端：`/sellers/{storeCode}/reviews`；賣家端：無獨立路由 | BUYER、STORE | 賣家中心只有 `preview/reviews`（預覽），不用 |
| 賣家訂單詳情 | `/seller-center/orders/{orderNo}` | STORE | |
| 賣家售後詳情 | 用賣家訂單詳情 `/seller-center/orders/{orderNo}` | STORE | 賣家中心沒有獨立售後頁 |
| 賣家收入 | `/seller-center/earnings` | STORE | 已關閉的店也進得去（`store_closed`、收款帳戶啟用與補件期限、轉入） |
| 賣家店家狀態（停權、關閉、恢復營業） | `/seller-center/suspended` | STORE | |
| 賣家 KYC | `/seller/onboarding` | STORE | |
| 店家措施 | `/seller/measures/{measureId}` | STORE | 申覆 `/appeal`、解除請求 `/remediation` 為其子路徑 |
| 店家案件詢問 | `/seller/inquiries/{inquiryId}` | STORE | |
| 檢舉結果 | `/account/reports/{id}` | BUYER | |
| 採購詢價（RFQ 邀請） | 無賣家端路由 | - | 只有買家採購助理 `/account/messages/assistant/procurement` 與 demo 頁，邀請對象是賣家，不用 |
| 買家處分詳情（警告、限制、停權、隱藏內容） | `/account/enforcements/{id}` | BUYER | `id` 是措施的 ID；停權帳號進得去 |
| 收件匣（含後台公告） | 買家：`/account/notifications`；賣家：`/seller-center/notifications` | BUYER、STORE | 未知路徑與公告的目的地 |

### 2.1 訂單生命週期通知型別目錄

所有型別的偏好分類是 `ORDER`（轉帳是 `PAYOUT`），收件匣與 email 不可關。訂閱者只呼叫 `intake.Accept`，不在事件 transaction 內做其他事。

| 型別 | 觸發事件 | 受眾 | 渠道 | 冪等鍵 | 聚合鍵 | 深連結 |
|---|---|---|---|---|---|---|
| `order_paid_buyer` | `ordering.CheckoutPaid`；沒有結帳群組的 QUOTE 單用 `OrderPaid`、`OrderPlaced`（已付款） | BUYER | 收件匣、推播、email | 型別 + `checkout_id`；QUOTE 單（`checkout_id` 為空）型別 + `order_id` | 無 | 單張訂單 `/account/orders/{orderNo}`，多張 `/account/orders` |
| `order_payment_timeout_buyer` | `OrderCancelled`（原因 `PAYMENT_TIMEOUT`） | BUYER | 收件匣、推播 | 同上（整組一則） | 無 | 同上 |
| `order_store_suspended_buyer` | `OrderCancelled`（原因 `STORE_SUSPENDED`，帶 `SuspensionEventID`） | BUYER | 收件匣、推播、email | 型別 + 停權事件識別（`seller.StoreSuspended.EventID`）+ 買家 | 無 | `/account/orders` |
| `order_store_closed_buyer` | `OrderCancelled`（原因 `STORE_TERMINATED`） | BUYER | 收件匣、推播、email | 型別 + `order_id` | 無 | `/account/orders/{orderNo}` |
| `order_handling_overdue_buyer` | `OrderCancelled`（原因 `HANDLING_OVERDUE`） | BUYER | 收件匣、推播、email | 型別 + `order_id` | 無 | `/account/orders/{orderNo}` |
| `order_cancelled_by_buyer_seller` | `OrderCancelled`（角色 `BUYER` 且訂單已付款） | STORE | 收件匣、推播 | 型別 + `order_id` | 無 | `/seller-center/orders/{orderNo}` |
| `order_cancelled_by_seller_buyer` | `OrderCancelled`（角色 `SELLER`，帶賣家原因） | BUYER | 收件匣、推播、email | 型別 + `order_id` | 無 | `/account/orders/{orderNo}` |
| `order_cancelled_by_delegate_seller` | `OrderCancelled`（帶代行者） | STORE | 收件匣、推播、email | 型別 + `order_id` | 無 | `/seller-center/orders/{orderNo}` |
| `order_shipped_buyer` | `OrderShipped` | BUYER | 收件匣、推播、email | 型別 + `order_id` | 無 | `/account/orders/{orderNo}` |
| `order_new_seller` | `OrderPaid`；0 元成立（不發 `OrderPaid`）用 `OrderPlaced`（已付款） | STORE | 收件匣、推播、email | 型別 + `order_id` | `new_order:<store_id>` | `/seller-center/orders/{orderNo}` |
| `order_handling_due_soon_seller` | `OrderHandlingDueSoon` | STORE | 收件匣、推播 | 型別 + `order_id` | 無 | `/seller-center/orders/{orderNo}` |
| `order_handling_overdue_seller` | `OrderCancelled`（原因 `HANDLING_OVERDUE`） | STORE | 收件匣、推播、email | 型別 + `order_id` | 無 | `/seller-center/orders/{orderNo}` |
| `transfer_succeeded_seller` | `payment.TransferSucceeded` | STORE | 收件匣、推播、email | 型別 + 轉帳 id | `transfer:<store_id>:<台北日期 YYYYMMDD>` | `/seller-center/earnings` |

規則：

- `order_store_closed_buyer` 只用於已付款訂單的終止取消（文案寫會全額退款）。終止不另外取消待付款訂單，那些由停權取消或付款逾時的通知涵蓋。
- 一次結帳包含多家店時，買家只收一則成立通知（`CheckoutPaid` 定義見 ordering 規格 §7）；賣家每張訂單各一筆意圖，未讀的新訂單列以聚合鍵合併，合併後的文案不含數量，只顯示最新一張訂單。
- 不通知：賣家逾時取消（賣家從沒接到這張單）、賣家停權造成的取消（停權本身由 moderation 的措施事件通知）、賣家自己操作的出貨與取消（不通知賣家；平台人員代行取消另發 `order_cancelled_by_delegate_seller` 給店主、代行退款另發 `order_refunded_by_delegate_seller`）、買家自己操作的取消（不通知買家）、買家取消待付款的訂單（不通知賣家）、確認收貨（不通知賣家）、訂單完成。
- 賣家取消通知依 `OrderCancelled.RefundAmount` 選文案：大於 0 才寫會全額退款，0（應付 0 元、沒有退款）不提退款。代行取消給店主的通知依同一規則選文案，大於 0 時帶金額。
- 停權取消通知不含受影響訂單數：取消以結帳群組為單位在各自的 transaction 完成，事件發布時買家的總數未知，冪等鍵又是每次停權每位買家第一則勝出，寫數量會少算。
- 型別尚未實作、列在這裡只是為了不重複裁決：

| 型別（暫名） | 狀態 |
|---|---|
| 已送達、自動完成提醒、付款失敗、待付款即將逾期 | 不做（沒有事件來源或不在範圍） |
| `transfer_failed_seller` | 未做：無法從失敗原因判斷賣家是否需要處理收款資料（見 payment 規格 §5），待 Will 決定分類規則 |

### 2.2 售後通知型別目錄

所有型別的偏好分類是 `AFTERSALES`。冪等鍵是型別＋售後單 id（賣家主動退款是退款 id），沒有聚合鍵；深連結是受眾自己的訂單詳情。

| 型別 | 觸發事件 | 受眾 | 渠道 |
|---|---|---|---|
| `return_requested_seller` | `ordering.ReturnRequestOpened` | STORE | 收件匣、推播、email |
| `not_received_reported_seller` | `ordering.NotReceivedOpened` | STORE | 收件匣、推播、email |
| `after_sale_withdrawn_seller` | `ordering.AfterSaleWithdrawn` | STORE | 收件匣、推播 |
| `return_shipped_seller` | `ordering.ReturnShipped` | STORE | 收件匣、推播 |
| `return_auto_approved_seller` | `ordering.ReturnRequestApproved`（`Auto`） | STORE | 收件匣、推播、email |
| `return_auto_refunded_seller` | `ordering.ReturnReceiptConfirmed`（`Auto`） | STORE | 收件匣、推播、email |
| `return_lapsed_seller` | `ordering.ReturnRequestLapsed` | STORE | 收件匣、推播、email |
| `not_received_auto_approved_seller` | `ordering.NotReceivedReportApproved`（`Auto`） | STORE | 收件匣、推播、email |
| `return_approved_buyer` | `ordering.ReturnRequestApproved` | BUYER | 收件匣、推播、email |
| `return_rejected_buyer` | `ordering.ReturnRequestRejected` | BUYER | 收件匣、推播、email |
| `return_refunded_buyer` | `ordering.ReturnReceiptConfirmed` | BUYER | 收件匣、推播、email |
| `return_lapsed_buyer` | `ordering.ReturnRequestLapsed` | BUYER | 收件匣、推播、email |
| `return_confirmation_delayed_buyer` | `ordering.ReturnConfirmationDelayed` | BUYER | 收件匣、推播 |
| `not_received_approved_buyer` | `ordering.NotReceivedReportApproved` | BUYER | 收件匣、推播、email |
| `not_received_rejected_buyer` | `ordering.NotReceivedReportRejected` | BUYER | 收件匣、推播、email |
| `seller_refund_buyer` | `ordering.SellerRefundIssued` | BUYER | 收件匣、推播、email |
| `order_refunded_by_delegate_seller` | `ordering.SellerRefundIssued`（帶代行者） | STORE | 收件匣、推播、email |

規則：

- 期限到自動處理的（`Auto`）買賣雙方都收到結果，文案寫逾期自動處理，不寫成對方操作；賣家自己同意或確認收貨不通知賣家。
- 撤回只通知賣家；買家確認收貨造成的「未收到」自動撤回（`Auto`）文案寫買家已確認收貨。
- 拒絕與扣款通知帶原因；確認收貨依 `ReturnReceiptConfirmed.ShippedBack` 與是否扣款選文案。同意退貨給買家的文案依 `ReturnRequestApproved.HasReturnLabel` 區分有無退貨單；期限自動同意一律是買家付寄回運費；期限自動免寄回退款的文案不分是原因還是店家缺地址，也不說成賣家按的。
- 金額只支援 TWD（`NT$` 0 位小數），其他幣別是參數錯誤，不建立通知。

## 3. 意圖管線

除代行取消訂單外，逐筆代行寫入不建立通知；session 結束摘要由 B4-6b2f 定義與實作。

- 來源模組的 transaction 內，同步訂閱者只呼叫 `intake.Accept`：插一列 `intents`（冪等鍵 = 型別名稱加事件來源身分，UNIQUE 加 `ON CONFLICT`）並排 `notification.process_intent` job。唯一例外是登記在 `tokenPurgeSubscribers` 的刪帳號 token 清除訂閱者（同 transaction 刪 token，屬停用而不是清資料）。`identity.AccountSuspended` 的 token 清除訂閱者只排 `notification.purge_suspended_tokens` job，與停權同 transaction。
- worker（`Process`）解析收件人 `(account_id, 受眾, store_id)`、不上鎖讀收件人狀態（帳號、買家或店家）、略過已刪除、關閉或退場的收件人（收件帳號由事件帶入的型別只略過已刪除的帳號與已退場的店；檢查通過後才離開的收件人，晚寫入的列與偏好由每日的 `notification.departed_sweep` 清）、略過自己（以帳號比對）與封鎖雙方（買家對買家、買家對店雙向）、套偏好，然後寫收件匣（有聚合鍵時未讀列 upsert 合併）與每渠道投遞紀錄，並為每筆新投遞紀錄在同 transaction 排 `notification.deliver` job。`product_restocked` 訂閱 `catalog.RestockTargeted`（一位訂閱者一個事件）；`post_published` 訂閱 `social.PostVisible`（`social.md` §2）。收件人需要展開的型別（追蹤者、補貨）走 `notification.fanout_intent` 分頁，每位收件人各自的意圖與冪等鍵。
- 收件匣不是渠道：收件匣列本身就是「已進收件匣」的紀錄。投遞紀錄只記推播與 email，是觸達與否的唯一來源。
- 收件匣只存型別、參數快照與聚合鍵，讀取時依請求語系組字；參數只存 ID 與事件事實，不存第三方的名稱、頭像或聯絡方式（例外：`product_restocked` 的商品名稱快照，公開目錄資料，D28）。

## 4. 渠道投遞

- `notification.deliver` 把投遞從 `PENDING` 定案為 `SENT` 或 `FAILED_PERMANENT`（帶 `failure_reason`）。送出前在同 transaction 以同一組不上鎖的讀取確認收件人未刪除未退場，否則記永久失敗、不寫送出文字；送出時依帳號 `preferred_locale` 組字。
- 推播（FCM）：BUYER 受眾只推 buyer App、STORE 只推 seller App；只在 Unregistered、SenderIDMismatch 停用 token，授權錯誤告警，每批最多 500 個 token；可見通知（APNs alert）。行銷類推播在台北 22:00–09:00 延到 09:00 後送出，券在靜音時段結束前就到期時例外（D26）。
- email（Resend）：只寄 `identity.ContactEmail` 的已驗證信箱，不寄停寄名單（`email_suppressions` 只存位址 HMAC-SHA256，永久保留；hard bounce 可由後台解除、complaint 永不解除，D22）；退信與投訴 webhook 先寫 `platform/inbox` 再寫名單。確認信的地址不放在任何 job 參數，投遞時依帳號經 identity 讀。
- adapter 對外只回暫時性或永久性錯誤；暫時性由 River 退避重試，用盡記 `retries_exhausted`。FCM 與 Resend 各有本機替身。
- 裝置 token：以 token 為主鍵、綁一個帳號與一支 App，記 `last_registered_at`，App 每次啟動註冊；登入改綁、登出刪、刪帳號同 transaction 刪，每日 job 刪 60 天未更新的 token。帳號停權由 `notification.purge_suspended_tokens` job 清除：job 在一個交易內先鎖帳號列再讀停權狀態，仍停權中就刪該帳號全部 token，已解除只刪 `last_registered_at` 不晚於停權時間的（不單靠時間比較，停權與註冊時間可能來自不同機器的時鐘），帳號已刪除或不存在視為完成；job 可重跑，執行前仍可能送出推播。註冊在鎖住帳號列之後檢查停權，停權中回 `PERMISSION_DENIED` 與 `ACCOUNT_SUSPENDED`、不寫任何列；登出刪 token 不受停權限制（ADR `docs/adr/2026-12-27-suspension-push-token-purge-in-background.md`）。店家停權不動 token。
- 重送與未觸達查詢見 `RUNBOOK.md`。

## 5. 後台公告

公告是資料，收件匣與推播分開 job，沒有裝置 token 的帳號也收得到收件匣（D17、D18）。單一 `title`／`body`，一律英文，不分語系。公告以註冊的扇出型別 `announcement` 進收件匣，推播與收件匣各自分頁派送；派送中重試可能重建使用者剛刪的公告列（記於 CARRYOVER）。

## 6. 串流

- `WatchNotifications` 是 server streaming，只傳失效訊號（未讀數、新建或聚合更新的收件匣 ID 最多 20 個，超過標 truncated），不傳通知內容；client 收到後重拉列表，重連後先拉一次（D11、D21）。賣家工作區事件與通知共用同一條串流（D19）。
- 訂閱鍵 `(account_id, 受眾)`，每個 serve 行程每帳號最多 8 條（`stream.MaxPerAccount`，不跨副本），超過回 resource_exhausted。
- serve 與 worker 是不同行程：寫入端在自己的 transaction 內 `pg_notify`（payload 只有業務鍵），serve 以一條專用 LISTEN 連線（`Run`，只有 serve 跑）扇出給本行程訂閱者；LISTEN 重連後對所有本地訂閱者發完整重讀訊號。rollback 不送。

## 7. 保留期與個資清除

- 收件匣、投遞紀錄與意圖都是 180 天硬刪（D2、D15）：清除 job 先刪過期投遞，再刪過期且已無投遞的意圖（`deliveries.intent_id` 是 `ON DELETE RESTRICT`）。
- 訂閱 `identity.AccountErasable`、`buyer.BuyerErasable`、`seller.StoreRetired`，各排 job 清除該收件人範圍內的收件匣、偏好、投遞紀錄的送出文字與意圖參數。停用（刪帳）當下只刪裝置 token；停用之後才到的意圖不建收件匣，也不投遞；收件人帳號或店家被依法保留時參數保留，解除後由同一套清除路徑清掉。
- 意圖的收件人：`intents.recipient_account_id`、`recipient_store_id`（BUYER 受眾沒有店家）在確定收件人的同一個 transaction 寫入——寫收件匣或投遞紀錄、偏好關掉全部渠道、略過但因保留而留參數；收件匣項目被使用者刪掉後仍在。一個意圖只有一位收件人，只由第一個寫下收件人的 `process_intent` 處理：欄位已有值、參數已清掉或意圖已刪除就直接結束（重跑或重疊的執行不重建使用者刪掉的項目，也不清參數），略過路徑只清還沒有收件人的意圖。守門：`TestProcessLeavesAnIntentAnotherRunClaimed`、`TestOverlappingRunDoesNotRestoreADeletedInboxItem`、`TestOverlappingRunDoesNotDeliverAScrubbedIntent`、`TestProcessDoesNothingWhenTheIntentExpiredMeanwhile`、`TestRerunAfterTheInboxItemWasDeletedDoesNothing`、`TestASkippingRunDoesNotScrubAnIntentAnotherRunDelivered`、`TestOverlappingRunsOfOneIntentWriteItOnce`。尚未處理、群發的父意圖、公告與參數已清掉的意圖是 NULL；清參數時一併清成 NULL。意圖的到期清除與個資清除依這兩欄找收件人。
- 依法保留：收件人帳號被保留時整個範圍不清；店家被保留時跳過該店的列。帳號查詢只接 `seller.AccountLookup`，保留規則不宣告買家。
- 清意圖參數與刪收件匣列是不同 transaction：兩步之間寫入的意圖或解除的保留，會讓收件匣列還連著未清參數的意圖；這種列只清內容、保留列與連結，下一次清除或補掃清掉參數並刪列。到期清除只刪沒有投遞紀錄且收件人未被保留的意圖。守門：`TestPurgeKeepsTheInboxRowOfAnIntentWrittenAfterTheIntentStep`、`TestIntentParamsStayWhileTheRecipientIsHeld`、`TestExpiryKeepsADeliveredIntentWhileItsRecipientIsHeld`。
- 過期且沒有投遞紀錄的意圖依收件人欄位檢查保留；沒有收件人的查不到屬於誰，不檢查保留，直接刪。
- 每日 `notification.departed_sweep` 補掃（事件觸發的清除 job 重試用完後）：分頁執行並保存游標，中斷後接著跑。對仍有資料而身分帳號已可清除的重排帳號範圍的清除，對已退場店家的收件人重排店家範圍的清除。
- 180 天到期清除同樣看保留：帳號或店家被保留的列不刪，批次以游標往後走。
- 投遞紀錄的「實際送出文字」含送出時的事實，受 180 天上限約束（依法保留者除外），只有收件人的帳號或買家可清除時提前清（D16）。

## 8. 不負責

- 事件的發布與來源流程：各擁有模組（identity、seller、moderation、social、review、im、payment、delegation、procurement、coupon、buyer）。
- 行銷 email、SMS、LINE、Web Push；後台模板編輯、預覽與試發；時間窗摘要；`product.viewed`；收藏通知。
- 延後項與觸發見主計畫 A8 段與 `docs/adr/2026-11-23-notification-a8-execution-decisions.md` 的 Followup。
