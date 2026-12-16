<!-- 快照 commit afc5717c8（branch dev）；產生指令：rg -n 'B8|ordering 搬遷|order-service 刪除|Java order|隨 order-service' 於 backend、docs、.github、mutation（命中行依檔去重；行文為該行原文截斷 200 字）-->
# 以 B8／ordering 搬遷／order-service 刪除為觸發的延後項

每列：檔案:行 — 該行原文（不改寫）。分類在標題。命中行是關鍵字命中，未逐條重讀上下文；少數行是標題或背景而非延後項（見 summary 未驗證）。非 md 項目是仍依賴 order-service 存在的設定或守門，一併列為「隨刪除要清」。

## 清單

### backend/internal/modules/catalog/CARRYOVER.md
- backend/internal/modules/catalog/CARRYOVER.md:55 — - 圖片引用：catalog 只釋放自己的媒體引用（編輯移除圖片、店家退場時 `MarkDeleted`）；刪除商品列保留。訂單快照用到的圖片要在結帳時登記訂單自己的媒體引用（ADR `docs/adr/2026-10-03-media-references-owner-side.md`），這是 B8 ordering 的需求，不由 catalog 替訂單保留圖片。
- backend/internal/modules/catalog/CARRYOVER.md:87 — ## 延後到 B8 的殘留
- backend/internal/modules/catalog/CARRYOVER.md:88 — 
- backend/internal/modules/catalog/CARRYOVER.md:89 — \| 項目 \| 現況 \| 擁有者與移除條件 \|
- backend/internal/modules/catalog/CARRYOVER.md:90 — \|---\|---\|---\|
- backend/internal/modules/catalog/CARRYOVER.md:91 — \| `ShippingTemperature`（CodeMeta 與 `api/proto/product/product.proto` 的 `temperature`） \| Java order-service 結帳仍讀（`ProductGrpcClient`、`BatchGetProductForCheckout`），catalog 不存溫層 \| 擁有者 B8（ordering）；移除條

### backend/internal/modules/catalog/AGENTS.md
- backend/internal/modules/catalog/AGENTS.md:45 — - 結帳的扣庫存呼叫與訂單快照保存：ordering（B8）；catalog 只提供 `DeductStock`／`RestoreStock` 與結帳商品快照。

### backend/docs/modules/catalog.md
- backend/docs/modules/catalog.md:22 — \| `sales_orders` \| 銷量累計的去重：`order_no` 主鍵，同一筆訂單只累計一次（B8 之前 Java order 的 MQ 會重送，之後退場） \|
- backend/docs/modules/catalog.md:35 — - 扣減時點是「下單即扣、逾時未付歸還」（D2）；歸還的觸發在 B8。
- backend/docs/modules/catalog.md:97 — - 轉接：`internal/legacy/catalogserver` 以舊的 product gRPC 契約服務 Java order 的 `DeductStock`、`RestoreStock`、`BatchGetProductForCheckout`；`internal/legacy/catalogconsumer` 消費 `order.cancelled`（歸還）與 `order.sal

### backend/internal/modules/cart/CARRYOVER.md
- backend/internal/modules/cart/CARRYOVER.md:43 — \| `CartItemUnavailableReason`（含 `LOOKUP_FAILED`） \| proto enum `CartLineUnavailableReason`（NOT_PURCHASABLE、OUT_OF_STOCK、INSUFFICIENT_STOCK）；`LOOKUP_FAILED` 刪除（D4）。CodeMeta 那段仍被 Java order-service 引用，
- backend/internal/modules/cart/CARRYOVER.md:48 — \| 6005 `CHECKOUT_LOCK_FAILED` \| 刪除；CodeMeta、`bizcode` 與 Java 仍引用，延後到 B8（計畫「延後」） \|
- backend/internal/modules/cart/CARRYOVER.md:55 — ## 給 B8 的預先介面
- backend/internal/modules/cart/CARRYOVER.md:56 — 
- backend/internal/modules/cart/CARRYOVER.md:57 — `RemovePurchased` 目前沒有呼叫方，是為 B8 ordering 建單在同一個 transaction 扣件數預先提供的（D2 修訂）。觸發：B8 開工時依結帳設計確認簽章；B8 決定不用購物車扣件數時刪除。

### backend/internal/modules/coupon/CARRYOVER.md
- backend/internal/modules/coupon/CARRYOVER.md:23 — \| MEMBER 資格：查 Java order 的 `GetBuyerMerchantSummary`，失敗回空集合 \| 在該店有消費紀錄才符合 \| 資格成立；降級不成立：BD28（order 掛掉時 MEMBER 券整批消失） \| 讀取方持有投影，由訂單完成事件餵入（D3） \| 表 `store_buyer_membership`（`(store_id, buyer_id)`，ups
- backend/internal/modules/coupon/CARRYOVER.md:27 — \| `consumeCoupon(instanceId, orderNo)`、`releaseCoupon(instanceId, orderNo)`（Release 也處理 USED→UNUSED，賣家取消已付款訂單） \| 付款後核銷；取消、逾時、賣家取消後還券 \| 成立；以 instance id 為鍵不成立：D3 A 決定以 `order_no` 為鍵（回應遺失時 Java 不知道 i
- backend/internal/modules/coupon/CARRYOVER.md:83 — \| 7003、7004、7008、7023、4011、4013（鎖券與驗券） \| 模組句子（`ReasonVoucherUnavailable`、`ReasonNotApplicableToStore`、`ReasonVoucherLockedByOtherOrder`…），不進 `ErrorReason`：呼叫者是結帳（B8）與 `legacy/couponserver`（B7-4），不是買
- backend/internal/modules/coupon/CARRYOVER.md:105 — \| #2319 `consumeCoupon` 吞掉所有例外 \| 已修：Java `CheckoutCouponGrpcClient.consumeCoupon` 不再吞例外，核銷失敗交 worker 重試（D10，B7-4a）；B8 改成結帳同 transaction 核銷後整段退場 \| 計畫 D10；PR #480 \|

### backend/internal/modules/coupon/AGENTS.md
- backend/internal/modules/coupon/AGENTS.md:41 — - 結帳與訂單狀態：ordering（B8）；B8 前由 `legacy/couponserver` 以自己的 transaction 包 Lock、Redeem、Release。

### backend/internal/modules/payment/carryover/core.md
- backend/internal/modules/payment/carryover/core.md:45 — \| Java 在 transaction 內呼叫 order gRPC（`GetOrderForPayment`） \| 同一個交易內要訂單資料 \| 不成立（規則 5） \| 外部呼叫在 transaction 外 \| 不沿用：訂單 port 在 transaction 外先讀，寫列時帶快照（歸屬、店家、金額）；步驟 4 以 `internal/legacy/grpcclient` 實作，B

### backend/internal/modules/payment/carryover/transport-and-diffs.md
- backend/internal/modules/payment/carryover/transport-and-diffs.md:19 — - 付款粒度（D13，Will 2026-11-24）：Java 的付款是一張訂單一筆付款（舊金流商一筆付款只能對一個商店代號的限制）。沿用盤點：一付款一訂單的鍵（`payments.order_no` 唯一、`transfers_active_payment`、退款以 `payment_id` 為鍵與退款上限）從零設計會怎麼做？一次結帳一個 charge（Stripe SCT 可以把一個 cha
- backend/internal/modules/payment/carryover/transport-and-diffs.md:26 — - 逾期付款的取消（Java 的 `ExpiredTransactionScheduler`）與 `ClosePaymentByOrderNo`：逾期由訂單一方判斷（Java order 的 `PaymentDeadlineScheduler` 本來就在逾期取消訂單時呼叫 `ClosePaymentByOrderNo`），payment 不自己掃逾期，所以沒有逾期 job；步驟 4 的 `Clos
- backend/internal/modules/payment/carryover/transport-and-diffs.md:42 — - 過渡給舊服務的介面（步驟 4，D6、D12）：`internal/legacy/paymentserver`（舊 proto 的 gRPC，Java order、aftersales 與 Go invoice-service 呼叫）與 `internal/legacy/paymentrelay`（RabbitMQ `payment.events`），B8、B9 隨呼叫者搬進單體而刪除。識別對應

### docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:17 — - external：呼叫 payment 的 Java order、aftersales 與 Go invoice-service 活到 B8／B9，過渡期要有 legacy gRPC 與 RabbitMQ relay。
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:31 — \| 付款成功但訂單已不可付（D5） \| **A 自動全額退款，由訂單擁有者判斷並發起，payment 只提供退款並標原因** \| 過渡期判斷在 Java order 的 `AutoRefundWorker`，B8 搬進 ordering \| ✓ \|
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:34 — \| 轉帳時機（D6） \| **A B2 就做轉帳機制，Java `GrantPaymentWorker` 經 legacy gRPC 觸發，B8 改 in-process** \| 多一支過渡 RPC \| ✓ \|
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:49 — - 付款是一次結帳的群組，`payment_orders` 是每張訂單應收；有效轉帳唯一與退款上限都按訂單應收。B2 時 Java 一次只送一張（N=1），legacy gRPC 與事件仍以 `order_no` 為鍵、proto 不改；`CreatePayment` 收多張訂單，B8 多店結帳不改介面。
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:50 — - 平台券跨店時由 ordering 依比例分攤到各店訂單，分攤後金額即訂單應收與退款上限；coupon 改鎖在結帳群組（D14，B8 做）。
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:63 — - 自動退款：saga 的補償由擁有狀態的一方發起，payment 不必知道訂單狀態；代價是過渡期邏輯在 Java，B8 要搬。不通知買家是接受「買家看到扣款後又退」沒有說明，換不為單一事件建通知型別。
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:71 — - B8 開放多店結帳時 payment 的 schema 與 `CreatePayment` 介面不必改。
- docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:79 — - B8：多店一次結帳（拿掉 Java `DIFFERENT_SELLER` 的等價限制，前提 B6、B3）、平台券分攤與 coupon 鎖結帳群組、結帳頁內嵌付款（Stripe deferred intent，付款頁只留重試入口）、`CloseForOrder` 在 N>1 時只關那一張訂單。已列進主計畫 B8。

### backend/docs/modules/payment/refunds.md
- backend/docs/modules/payment/refunds.md:21 — - **建立**（`CreatePaymentRefund(RefundRequest{OrderNo, Amount, RequestKey, Auto})`，步驟 4 的 legacy `CreateRefund` 與 Java order 的 `AutoRefundWorker` 呼叫；payment 不讀訂單狀態，是否自動退款由呼叫方判斷，D5 修訂）：一個 transaction 內依序

### backend/docs/modules/payment/internals.md
- backend/docs/modules/payment/internals.md:25 — - 關閉：`CloseOrderPayment(orderNo)` 回是否排入 `payment.charge_close`；job 與狀態規則見 `internal/charge/AGENTS.md`。鎖順序：付款列（`LockPaymentByOrderNo`），之後不再鎖別的列。建立中的付款先等建立收斂（job snooze、不放棄）才取消（D-G）。N>1 時一張訂單取消是否關掉整筆付款由
- backend/docs/modules/payment/internals.md:26 — - 舊 gRPC 與 RabbitMQ 的對應、識別、狀態碼與差異見 `CARRYOVER.md` 與 `internal/legacy/paymentserver`、`internal/legacy/paymentrelay` 的套件說明；B8、B9 隨呼叫者搬進單體而刪除。

### backend/internal/modules/accountdeletion/CARRYOVER.md
- backend/internal/modules/accountdeletion/CARRYOVER.md:11 — \| order 的未結狀態集合 \| Java ordering 仍在服務 \| 過渡期成立 \| 擁有訂單者提供查詢 API \| Orders port 由 legacy/orderservice 以 CodeMeta 狀態集合實作；未知狀態失敗 \|

### backend/internal/modules/buyer/CARRYOVER.md
- backend/internal/modules/buyer/CARRYOVER.md:26 — \| 結帳的郵遞區號由 client 送出（Java order 依它算運費區域） \| 舊地址存中文名稱、郵遞區號由 client 手抄表查 \| 成立到 B 階段：order 在 Java，結帳的請求由 client 組，單體不在路徑上 \| 伺服器依地址 ID 推導，不信任 client 宣稱的值 \| 8j 起 client 由 `town_code` 經生成的對照表推導（website、
- backend/internal/modules/buyer/CARRYOVER.md:86 — \| 未結訂單的狀態集合 \| ordering 擁有訂單狀態與刪帳阻擋規則 \| 過渡期成立 \| 由 ordering 公開 API 判斷 \| 暫讀 CodeMeta 的 OrderStatus 投影；ordering 搬進單體時重新評估，由其公開 API 提供規則，檢查移入刪帳 transaction \|
- backend/internal/modules/buyer/CARRYOVER.md:87 — \| 會員卡消費排序分頁 \| 訂單仍在舊服務 \| 過渡期成立 \| 由擁有者提供穩定快照或 cursor \| 每次請求讀取快照，依淨消費額降序、store_id 降序分頁；跨頁消費額變動可能造成重複或漏項。店家集合有界且 client 下拉刷新，接受此限制；ordering 搬進單體時重新評估 \|

### backend/internal/modules/seller/carryover/core-4.md
- backend/internal/modules/seller/carryover/core-4.md:8 — \| 自助關店與管理員刪賣家角色的未結訂單檢查位置 \| 店家有未完成訂單不能關（舊 9205） \| 成立 \| 遠端查詢在 transaction 外（單體規則 5），交易內確認前提沒變 \| **階段 3**：`CloseCurrent` 先讀目前的店家、確認能力、查訂單（有未結訂單回 FailedPrecondition、查詢失敗回 Unavailable，都不關店），交易內鎖帳號後確認仍

### backend/internal/modules/seller/carryover/core-5.md
- backend/internal/modules/seller/carryover/core-5.md:21 — \| Java shipping-service 的分級運費表 `shipping_fee_tiers`（配送方式、溫層、區域、尺寸分級，自增 id、`enabled`） \| 平台串多家物流商、按物流商的價目表報價 \| 不成立：物流商全數退場，賣家自寄（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` D2、D4 與 2026-11
- backend/internal/modules/seller/carryover/core-5.md:23 — \| CodeMeta 物流值域（配送方式、物流狀態、物流錯誤碼） \| 舊服務共用代碼表 \| 只剩仍被 Java order／aftersales 與 website 舊訂單呈現引用的值 \| 代碼由擁有資料的模組定義（ADR `2026-09-25-codemeta-retirement.md`） \| **B3 2c 刪除未引用者**；運費未設定改用 `ErrorReason` `SHIP

### backend/internal/modules/seller/carryover/exposure-and-7c.md
- backend/internal/modules/seller/carryover/exposure-and-7c.md:47 — \| 店家未結訂單檢查（`HasOpenStoreOrders`）由 UI 的 RPC 與自己的狀態集合組成 \| 保留（舊服務只做讓它繼續運作所需的修改，不為單體加 RPC）；在 transaction 外問、之後與關店之間有時間窗 \| 步驟 9 的 compose 驗收對真的 order-service 驗證，要在步驟 8 開放自行關店之前；ordering 搬進單體時換成它自己的判斷，同一

### backend/internal/modules/crm/CARRYOVER.md
- backend/internal/modules/crm/CARRYOVER.md:13 — \| ledger＋投影（`crm_customer_ledger` 逐事件加減 `total_spent`、`order_count`） \| 訂單與退款的資料在 Java，crm 拿不到訂單表 \| 成立（ordering 尚未搬進單體，Q7） \| 讀時聚合 ordering 的資料，不複製 \| 沿用（過渡）：資料在 Java 時只能投影；ordering 搬進單體後 `order_net
- backend/internal/modules/crm/CARRYOVER.md:20 — \| 退款在 transaction 外呼叫訂單服務取店家與買家（CD10） \| 事件沒有帶店家與買家 \| 成立 \| 事件自帶，或 in-process 讀 \| 接受：移到 River worker；`orderservice.OrderParties` 失敗時 fail-closed 重試；ordering 搬進單體後 in-process \|
- backend/internal/modules/crm/CARRYOVER.md:29 — \| `first_order_at` 的語意（舊 `created_at`） \| 列表預設排序要有「最早成為客戶」的時間 \| 成立 \| 取事件的完成時間 \| 沿用語意、取處理時間：Java 的 `completed_at` 是未規定格式的字串，且舊資料不搬，所以用投影收到事件的時間（`Now()`）；ordering 搬進單體後改取訂單的完成時間 \|
- backend/internal/modules/crm/CARRYOVER.md:63 — \| 投影端的守門 \| ordering 搬遷時投影退場 \| 過渡程式；退場點與 `step-3-design.md` §0 一致 \|
- backend/internal/modules/crm/CARRYOVER.md:82 — \| #3367：crm 用模糊搜尋解析訂單、找不到就無限重試；改成直接呼叫後重新設計解析方式 \| 已重新設計，單體沒有模糊搜尋：`order.completed` 的 payload 本身帶 `order_no`、`buyer_id`、`store_id`，consumer 驗證後原樣排 job，投影不需要解析訂單；退款事件沒有帶店與買家，worker 以單號直接呼叫舊訂單服務 `OrderP

### backend/internal/modules/crm/AGENTS.md
- backend/internal/modules/crm/AGENTS.md:37 — - 消費統計的資料來源：Java 訂單與售後，ordering 搬進單體後投影退場。

### backend/internal/modules/review/CARRYOVER.md
- backend/internal/modules/review/CARRYOVER.md:20 — \| M11 事件：fat event、無 outbox（`review.created`、`review.hidden` 帶統計與暱稱） \| Java order、product、notification 依賴舊 wire \| 成立（A6-1c 前 Java 仍消費） \| 模組事件只帶領域鍵，relay 在 transaction 外組 wire payload \| 改：模組事件 `Re
- backend/internal/modules/review/CARRYOVER.md:33 — \| 退款後評價仍計分（RD5） \| 退款後的評價要排除 \| 成立 \| 排除全額退款的評價 \| 接受（A6-D7 (a)，Will 2026-11-19）：只放行訂單狀態 50，先評後退的延後到 ordering 搬遷 \|
- backend/internal/modules/review/CARRYOVER.md:59 — `legacy/reviewrelay` 的 `typedWorker`、`baseEvent` 與其他舊 relay 的同名機制刻意重複（relay 是暫時的，隨 A8、catalog、ordering 搬遷刪除，見計畫「延後」），不抽共用。

### backend/internal/modules/review/AGENTS.md
- backend/internal/modules/review/AGENTS.md:20 — - 訂單由 `Orders` port 取（`internal/app/review.go` 以 `legacy/orderservice` 實作，ordering 搬進單體後換）；`Buyers`（查上傳者帳號）與 `Stores`（取 `store_code`）傳 `*buyer.Module`、`*seller.Module`。
- backend/internal/modules/review/AGENTS.md:38 — 買家名稱與頭像（httpapi 以 `buyer.BatchDisplay` 補）；隱藏的決定與審核（moderation，A6-4）；（`legacy/reviewrelay` 已接進 `internal/app`：A6-6e）；退款後評價的排除（接受到 ordering 搬遷，A6-D7）。

### backend/internal/modules/im/CARRYOVER.md
- backend/internal/modules/im/CARRYOVER.md:32 — \| 停權賣家的訂單綁定（`order_no`、`order_binding_verified_at`，client 帶 `order_no`、`NOT IN (0,80)`、綁定永久有效） \| 停權時仍可為進行中的訂單聯絡 \| 成立，但判準太寬（已完成與已退款也算） \| 停權只保留履約必要的溝通 \| 改（W1 (c)、W2 (i)）：G1 與 G3 共用一個「進行中」判定，每次送出時查，

### backend/internal/modules/im/AGENTS.md
- backend/internal/modules/im/AGENTS.md:21 — - 訂單由 `Orders` port 取（`internal/app/im.go` 以 `legacy/orderservice` 實作，ordering 搬進單體後換）；`Buyers`、`Stores` 傳 `*buyer.Module`、`*seller.Module`。

### backend/internal/modules/procurement/carryover/transport-and-diffs.md
- backend/internal/modules/procurement/carryover/transport-and-diffs.md:15 — \| 快取 \| 分類樹讀取成本 \| 成立 \| TTL \| 見 B8 列（`resolver.TreeTTL`） \|
- backend/internal/modules/procurement/carryover/transport-and-diffs.md:95 — \| `acceptance_id` 當 ordering 的冪等鍵（Java `orders.acceptance_id BIGINT`，A9-D45(1)） \| Java 側以 BIGINT 唯一索引去重 \| 成立到 ordering 搬進單體（B8） \| ordering 在單體內就直接用接受單的 UUID \| `buyer_quote_acceptances.order_ref B
- backend/internal/modules/procurement/carryover/transport-and-diffs.md:136 — - 待刪（手寫 TTL 快取）：`resolver` 的手寫快取在 catalog 搬進單體（B8）時刪除，改用模組 API，見 B8 列。

### backend/internal/modules/procurement/carryover/domain.md
- backend/internal/modules/procurement/carryover/domain.md:20 — \| 用 gRPC client 取別的服務資料（M12）：6 個 client \| 資料在別的服務 \| 部分：buyer、seller、media 已在單體；ordering、catalog 還在 Java \| 模組公開 API；未搬的走 `internal/legacy/*` \| buyer、seller、media 換成模組 API；ordering 經 `internal/lega
- backend/internal/modules/procurement/carryover/domain.md:35 — \| 人工同義詞與分類樹的存放（S8）、分類樹的 TTL 快取（B8，原清單漏列） \| 分類樹經遠端讀取，每次解析都讀太慢 \| 成立（分類服務在舊服務，經 `TaxonomyReader` port） \| 單一 in-process TTL 快取，讀取有 timeout；同義詞是變動慢的小資料 \| 同義詞放 `internal/resolver/synonyms.json`（`go:emb

### backend/internal/modules/notification/carryover/core.md
- backend/internal/modules/notification/carryover/core.md:28 — \| §3.1#13 消費 `hawkr.shipping` 的 `#`：5 個出貨模板 \| 出貨狀態要通知買賣家 \| 不成立：Java shipping 已刪除，賣家自行出貨，出貨通知隨出貨紀錄在 B8 重建（ADR 2026-11-15 修訂 2026-11-24） \| 出貨通知在 B8 以出貨紀錄的事件定義新型別；偏好分類 SHIPMENT、SHIPMENT_ANOMALY 一併移除（

### backend/internal/modules/notification/carryover/transport-and-diffs.md
- backend/internal/modules/notification/carryover/transport-and-diffs.md:103 — \| #3511 商品庫存不足、訂單即將逾期未付款兩項預警沒實作 \| 隨發送端搬遷：事件的來源是還沒搬進單體的 Java product、order；A8 只接單體事件（D13），這兩項沒有發送端可訂閱。觸發：B4 catalog、B8 ordering 搬進單體時定義型別 \| A8 計畫「範圍」與 D3、D13 \|
- backend/internal/modules/notification/carryover/transport-and-diffs.md:104 — \| #3486 `order.delivered` 有 producer 沒有消費端，要在事件去向表決定 \| 隨發送端搬遷：order 在 Java，單體沒有這個事件；去向表（`events.csv`）已把 notification 的消費端標成隨發送端搬遷。觸發：B8 ordering 搬進單體 \| A8 計畫 D13；`a8-7-removal.md` §3 \|
- backend/internal/modules/notification/carryover/transport-and-diffs.md:106 — \| #2513 ATM 退款通知沒有綁 MerID、金額與退款身分 \| 隨發送端搬遷：退款通知的發送端是還沒搬進單體的 Java payment、aftersales（A8 只接單體事件，D13）。觸發：aftersales 與 B8 ordering 搬進單體，定義退款型別時參數只放參照、金額與身分在讀取時解析（不變量：參數快照不含第三方個資） \| A8 計畫 D13 與「本階段依賴的不變

### docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:54 — - **D1 修訂**：出貨記錄（0..N 筆，作品集先開放整單一筆）、由它推導的訂單狀態、逾期取消、自動完成、確認收貨與「未收到」回報由 ordering 擁有，在 B8 交付；不建 `fulfillment` 模組，`internal/arch/modules.go` 刪除該模組與指向它的邊。下游（invoice 開票、aftersales、轉帳）由訂單擁有者呼叫或讀訂單，不反向讀出貨狀態。
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:57 — - **過渡期**：B3 刪除 Java shipping 與 Java 端所有依賴它的程式（不留 stub、不寫轉接）；B3 到 B8 之間 Java 訂單停在已付款、結帳運費固定 0，訂單完成、轉帳、crm 的完成事件與賣家關店在這段期間不會被觸發（系統未上線）。
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:58 — - 「後果」段的作品集重點改為：訂單的狀態機（含出貨）在 B8 交付，B3 交付運費設定與舊物流的清理。
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:59 — - 對外契約不帶「配送方式」：每筆訂單都是賣家自寄，`ShippingMethod` 3001／3002／3003 刪除，3005（RFQ 站外出貨）由 procurement 以自己的欄位表達；B6、B8 的契約不帶配送方式（B3 R2，Will 2026-11-24）。
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:65 — - **D2 補充**：配送範圍只限台灣本島。結帳由伺服器依收件地址的鄉鎮代碼（`internal/platform/twaddr`）擋下離島地址，不以本島運費寄離島；在 B8 交付並列入其驗收。要支援離島時，在 seller 加地區費率（本島／離島），報價多帶收件地區，改動限於 seller 與報價呼叫端。
- docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md:66 — - **訂單不帶履約模式**：只有賣家自寄一種模式，`fulfillment_mode` 欄位的必要條件已不存在。B8 的訂單表不建這個欄位，承運商與追蹤號碼放在出貨記錄；Java order-service 的 `chk_orders_fulfillment_mode` 與 V14 回填的 `PLATFORM_LOGISTICS` 不補 migration，隨 Java order-servic

### docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:18 — - inherited，仍成立：B8 之前結帳在 Java order；依賴方向 cart、ordering → seller（`internal/arch/modules.go`）。
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:26 — \| 出貨擁有者（P1、P2） \| **A 訂單（B8 ordering）擁有出貨記錄與狀態機，下游由訂單推，不反向讀出貨** \| 多倉或物流回寫時要在 ordering 內加 FulfillmentOrder 層 \| ✓ \|
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:28 — \| B3–B8 空窗（P3） \| **A 刪掉 Java 端所有依賴 shipping 的程式，訂單停在已付款，結帳運費 0** \| 空窗期無法示範完成與轉帳 \| ✓ \|
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:36 — \| 運費前提的把關層（R6b） \| **A 介面提示＋伺服器擋（B3），結帳收費寫進 B8 驗收** \| 空窗期 Java 結帳仍收 0 \| ✓ \|
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:40 — \| 配送範圍與履約模式（R10） \| **A 只寄本島，B8 結帳擋離島；訂單不建履約模式欄位，不補 Java migration** \| 不能寄離島 \| ✓ \|
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:45 — - **D1（P1、P2）** 出貨記錄、狀態機歸 B8 ordering；`modules.go` 刪 `fulfillment`；invoice 開票由 ordering 呼叫。
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:46 — - **D2（P3）** Java shipping、`payuni-webhook-service`、Uber 與其他服務依賴 shipping 的程式直接刪，不留 stub 或轉接；B3–B8 結帳運費 0。
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:50 — - **D6（R1）** 移除超商、標籤、開通、異常介面；出貨與收貨畫面歸 B8。
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:59 — - **CodeMeta**：只刪未被引用的物流值；仍被 Java 與 website 引用的 `ShippingStatus` 等隨 B8、B9 最後消費者刪。
- docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md:78 — - 已移至主計畫 B3「B3 收尾後的延後項」與 B8、B6 段（承運商清單、退貨買家自寄歸 B9、結帳運費快照、離島擋下、報價 API 簽章、溫層、CodeMeta 殘值、`ActingStore` 測試）。

### docs/adr/2026-12-08-cart-b6-design.md
- docs/adr/2026-12-08-cart-b6-design.md:39 — 1. **D0** B6 不做給 Java order-service 的轉接層，也不和 B8 合併：Java 結帳目前全部被驗證拒絕，呼叫 cart 的 9 處走不到。B4 計畫的 D59 隨之改判，B4-6c 不等 B6。
- docs/adr/2026-12-08-cart-b6-design.md:44 — 6. **D9** 新契約不帶配送溫層；Java 端的溫層隨 B8 刪 Java order-service 消失。
- docs/adr/2026-12-08-cart-b6-design.md:51 — - `cart.proto`（舊 gRPC）、Java 生成碼、`CartItemUnavailableReason` 與 Java order-service 的 cart client 保留到 B8 刪 Java order-service。
- docs/adr/2026-12-08-cart-b6-design.md:59 — - 業界基線：commercetools 從購物車建單時帶購物車版本，不符就拒絕；Shopify、Saleor 從結帳物件建單。這裡用請求帶確認內容，是它們的輕量版；B8 若決定先確認付款再建單，改成伺服器端的結帳紀錄（觸發條件寫在單體計畫 B8）。
- docs/adr/2026-12-08-cart-b6-design.md:72 — - **D13**（Will 2026-12-09）cart 不對 Java cart-service 跑特性測試，B6-3b2 改成對模組規格的 Connect 驗收情境；B6-5 不再等 REST driver。事實：單體沒有掛 `legacy/catalogserver`（`internal/app/app.go` 的 `MountLegacy`），Java cart 讀不到單體的商品；系統

### docs/adr/2026-12-05-coupon-b7-execution-decisions.md
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:17 — - inherited，仍成立：B8／B9 之前結帳與售後還在 Java，必須跨進程呼叫 coupon（主計畫的搬遷順序：payment 先於 ordering）；依賴方向 ordering→coupon（`internal/arch/modules.go`）；backend 單體規則（同 tx 訂閱、`internal/legacy/` 只放轉接）。
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:29 — \| \| C 反查訂單狀態的對帳 job \| 多一個反向依賴與 port，B8 就丟 \| ✗ \|
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:30 — \| Java 結帳送模板 id（D1） \| **A 轉接層對到該買家可用、最早到期的券；沒領過回「未領取」，不當場發券** \| B8 前結帳要先領券 \| ✓ \|
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:54 — 取捨是「B7 期間多一層轉接與人工處理漏送的 Release」換「B8 時結帳直接在同一個 transaction 內呼叫，不留對帳、不留推導式釋放」。轉接層、`couponconsumer` 與 Java 的重試任務都是過渡，刪除觸發寫在主計畫 B8、B9 段。限店依據與展示資料分離，讓讀取路徑不必因展示資料暫時缺少而失敗，代價是契約多一個欄位。
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:58 — - B8：結帳在一個 transaction 內鎖券，`couponserver` 的 order 部分、`couponconsumer` 刪除，MEMBER 投影改同 tx 事件並 backfill，全額退款排除。
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:65 — - B8 開工時結帳仍無法在單一 transaction 內完成：重新評估 D3 的釋放方式。
- docs/adr/2026-12-05-coupon-b7-execution-decisions.md:69 — - 已移至主計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md` B8、B9 段：轉接層、consumer、MEMBER 投影的刪除與改寫。

### docs/adr/2026-11-24-catalog-from-scratch-design.md
- docs/adr/2026-11-24-catalog-from-scratch-design.md:16 — - 繼承：Java cart、order 在 B6、B8 才改寫，B4 期間仍經 gRPC／MQ 呼叫商品；仍成立，因為 B8 的前置含 B4 本身、`cart → catalog`（`internal/arch/modules.go:24`），無法先做。
- docs/adr/2026-11-24-catalog-from-scratch-design.md:25 — \| D1 \| B6／B8 前，Java cart、order 經 `legacy/catalogserver`（5 支 RPC）與 `legacy/catalogconsumer`（`order.cancelled`、`order.sales.accumulated`）呼叫模組 API；冪等只由模組判定；B6、B8 刪除 \| B4＋B6＋B8 合併：一步跨兩萬行以上，且前置 B2、B3 未完
- docs/adr/2026-11-24-catalog-from-scratch-design.md:27 — \| D3 \| 銷量、收藏數、評分反正規化在商品上，由事實擁有者在同 transaction 更新：buyer 收藏經 in-process 事件，事件帶 buyer 重算後的絕對值（計數是快取，真值在擁有者，DDIA 第 11 章的衍生資料做法）；review 呼叫 `SetRating` 傳重算後的絕對值；銷量 B8 前由 `catalogconsumer` 以 `order_no` 冪等 
- docs/adr/2026-11-24-catalog-from-scratch-design.md:54 — - 計數不再有去重表，B8 後全部同 transaction。
- docs/adr/2026-11-24-catalog-from-scratch-design.md:76 — - B6、B8 完成時刪 `catalogserver`、`catalogconsumer`。

### docs/adr/2026-09-25-row-identity-by-data-kind.md
- docs/adr/2026-09-25-row-identity-by-data-kind.md:73 — - ordering（B8）的訂單號要重新設計，不照搬 `OrderNoGenerator`：`"O" + TSID % 10^9` 加上 `UNIQUE(order_no)`，約 3.7 萬筆訂單就有一半機率撞號（生日界）。

### docs/adr/2026-09-18-rfq-acceptance-order-atomicity.md
- docs/adr/2026-09-18-rfq-acceptance-order-atomicity.md:5 — \| 狀態 \| superseded by `2026-09-24-go-modular-monolith.md`（D4：接受與建單同一個 transaction）。遷移計畫 B8 落地前，現行程式仍依本檔運作 \|

### docs/adr/index.md
- docs/adr/index.md:215 — \| 2026-09-18 \| [買家接受與建單的原子性：Outbox ＋ 冪等建單命令](/docs/adr/2026-09-18-rfq-acceptance-order-atomicity.md) \| superseded by `2026-09-24-go-modular-monolith.md`（D4：接受與建單同一個 transaction）。遷移計畫 B8 落地前，現行程式仍依本檔運作 \|

### docs/adr/2026-11-20-ai-service-a9-execution-decisions.md
- docs/adr/2026-11-20-ai-service-a9-execution-decisions.md:29 — \| D11 \| 農產命名在新 proto 一次改掉；relay 維持保留事件的 wire 形狀；ordering、catalog 經 `internal/legacy` client。單體沒有指標匯出，`ai_procurement_llm_*` 與 7 條 AI 告警規則刪除，A9 期間以 `llm.Model.Status()` 與 slog 呈現 \| 等 B8 再搬：A9 被 orde
- docs/adr/2026-11-20-ai-service-a9-execution-decisions.md:45 — \| D45 \| acceptance 加 `order_ref` IDENTITY 當 `CreateRfqOrder` 冪等鍵（ordering 搬入時刪）；Withdraw、Decline 不收 `client_request_id`；賣家寫入擋已婉拒、已有 ACTIVE 接受單、買家已刪、期限已過；發布預覽與 Execute 排除封鎖者與非營業店，回 `VERSION_CONFLICT(
- docs/adr/2026-11-20-ai-service-a9-execution-decisions.md:79 — - ordering 搬進單體：D45 的 `order_ref` 與再呼叫一次改為同 transaction 建單。

### docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md
- docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md:16 — - 繼承：Java ordering、product 仍在舊系統，只消費 review 事件、發布訂單與退款事件；舊服務在 gateway 後面服務到 A6-6e，仍成立，因此模組不能提早取代它的讀寫（並行期單一生效者）。
- docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md:25 — \| D1 \| 有進行中訂單或未結案售後時，封鎖不擋聊天，雙向一致（A6-D1）。「進行中」是雙方間訂單狀態 10–40，以現有 RPC 組出、不改 Java（A6-D14 W1 (c)）；停權賣家的例外用同一定義，不存綁定欄位（W2）。基準：Shopee、eBay 封鎖不中斷進行中交易的溝通，糾紛走客服（`decision-brief.md`） \| 封鎖一律擋所有聊天：履約溝通被切斷。只擋新
- docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md:30 — \| D6 \| 先評價、後全額退款的評價仍計入評分，延後到 ordering 搬遷（A6-D7 (a)）。退款後的訂單本來就不能評（只放行狀態 50） \| review 在本階段消費 `aftersales.refund.completed`，已有評價不計分：約多半個 session，且缺口只剩這一種情況；觸發條件是 ordering 搬遷 \|
- docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md:42 — - 接受：D1 的 (c) 在「較新訂單已結案、較舊訂單還在配送」時多擋，仍可走訂單頁與客服；B8 換成精確的 in-process 查詢。
- docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md:44 — - 重新評估：D9 在 A6-6e 之後不再適用；D6 在 ordering 搬遷；D3 若賣家要在客戶列表看到封鎖標記，才加 crm→seller 依賴；D1 若上線後量到被濫用，改精確判定。

### docs/adr/2026-11-23-review-im-crm-a6-execution-decisions.md
- docs/adr/2026-11-23-review-im-crm-a6-execution-decisions.md:63 — - ordering 搬進單體：CD7 的退款冪等鍵與 CD10 的接受改為同 transaction 讀 ordering。

### docs/adr/2026-11-22-media-cutover-without-legacy-path.md
- docs/adr/2026-11-22-media-cutover-without-legacy-path.md:15 — - external（現況）：四個 Java 服務（商品圖、出貨照片、售後佐證、確認收貨照片，21 條流程）與四個舊 Go 服務（評價圖、聊天傳圖、稅籍證明、發票解鎖佐證、AI 風格縮圖，8 條）。每條呼叫點見計畫附件 `upload-routing.md`。它們要到 B3、B4、B8、B9、B10、A6-6 與 ai-service 搬遷才改寫。
- docs/adr/2026-11-22-media-cutover-without-legacy-path.md:50 — - 各服務改寫（B3、B4、B8、B9、B10、A6-6、ai-service 搬遷）時改用 Go media 的 `Confirm`。

### docs/adr/2026-11-21-media-b1-execution-decisions.md
- docs/adr/2026-11-21-media-b1-execution-decisions.md:77 — - Java 服務的 21 條上傳流程（商品圖、出貨照片、售後佐證、確認收貨照片）與 invoice 的 2 條（稅籍證明、發票解鎖佐證，含其下載）本機失敗，到 B3、B4、B8、B9、B10 各自改寫時改用 `Confirm`；清單在 `upload-routing.md` 第三、四節（取回見上表）與主計畫 B1 段延後項。

### docs/adr/2026-10-05-store-exposure-to-legacy.md
- docs/adr/2026-10-05-store-exposure-to-legacy.md:19 — - 繼承：Java 的 catalog、ordering 到 B4、B8 才改寫，`services/java/` 最後整個刪除（主計畫 B4、B8 與收尾）。仍成立：在 Java 裡做完整的讀取模型，B4 時整份丟掉。
- docs/adr/2026-10-05-store-exposure-to-legacy.md:46 — - 結帳的閘仍在 Java，B8 改成 ordering 呼叫 seller 的公開 API（ADR `2026-09-29-seller-suspension-and-business-identity-in-monolith.md` 後果段）。

### docs/adr/2026-10-03-recommended-sellers-scoring.md
- docs/adr/2026-10-03-recommended-sellers-scoring.md:57 — - **上游**：Java order 新增一支各店統計（不重複買家數、成立訂單數、賣家取消數）的 RPC，以 `store_id` 游標分頁；review-service 新增批次的評分統計 RPC（與 order 同一個理由：重算不逐店呼叫），A6 後改呼叫模組。
- docs/adr/2026-10-03-recommended-sellers-scoring.md:63 — - 營運的置頂與排除、其他探索功能在 A11；ordering 搬進單體後只換 port 的實作。

### docs/adr/2026-09-30-account-deletion-module.md
- docs/adr/2026-09-30-account-deletion-module.md:38 — - 未結訂單由它定義的 port 查詢：ordering 在 Java 期間由 `internal/legacy` 實作，在 transaction 之前查；ordering 搬進單體後改由 ordering 的公開 API 實作，並移進同一個 transaction。

### docs/adr/2026-11-22-deactivated-identity-guard-at-owner.md
- docs/adr/2026-11-22-deactivated-identity-guard-at-owner.md:40 — - 重新評估：第 5 個消費者且形狀與既有相同時重新評估平台框架；某消費者需要資料庫端存旗標時走 social 的形狀；ordering 搬遷時拿掉 crm 投影端的守門。

### docs/adr/2026-11-23-notification-a8-execution-decisions.md
- docs/adr/2026-11-23-notification-a8-execution-decisions.md:77 — - 隨發送端搬遷：order、aftersales 接 `PublishSellerWorkspace`（B8、B9）；各服務的通知型別（主計畫「模組完成的定義」）；食安事件通知（B8）。

### docs/adr/2026-11-22-im-realtime-delivery-connect-streaming.md
- docs/adr/2026-11-22-im-realtime-delivery-connect-streaming.md:46 — \| D8 \| 卡片訊息延後：只出 `TEXT`、`IMAGE`，卡片之後只存伺服器擁有的參照，觸發條件是 ordering 或 catalog 進單體（A6-D14 W6、A6-D23 W3）。基準：商品或訂單卡片是參照，由平台依參照即時組出（Shopee，`step-2a-design.md` W6，【推】依公開產品行為） \| 照舊存 client 帶的自由 JSON：預覽與內容繞過詞典。

### docs/adr/2026-12-06-go-modular-monolith-consolidated.md
- docs/adr/2026-12-06-go-modular-monolith-consolidated.md:56 — \| `invoice` \| 電子發票與（B8 移交後的）發票快照 \| `payment`, `buyer`, `seller`, `media` \|

### docs/adr/2026-09-25-api-error-model.md
- docs/adr/2026-09-25-api-error-model.md:98 — - 買家看到停權賣家的商品（CodeMeta 9241）是資源的狀態、不是呼叫者的權限，不適用本條；由 product 或 ordering 搬遷時依「代碼值與錯誤碼的去向」決定。

### docs/adr/2026-10-04-address-town-code.md
- docs/adr/2026-10-04-address-town-code.md:19 — - 外部：Java order-service（結帳時把地址轉給 shipping 做 Uber 報價）與 Go crm-service 讀 buyer 的 legacy `GetAddress`／`GetAddressList`，期待中文名稱；crm 在 A6 才搬進單體，order 在 B 階段改寫。

### docs/adr/2026-10-05-notification-module.md
- docs/adr/2026-10-05-notification-module.md:67 — 9. **SMS、LINE、Web Push**（部分已被 2026-11-23 修訂取代）：不做，渠道以 adapter 介面預留。例外候選是取貨簡訊：生鮮在超商逾期未取就是損失，以訂單上的收件人電話快照（Java order-service 的 `recipient_phone`，B 階段後是 order 模組的對應欄位；不是會被修改或刪除的買家地址簿）寄取貨通知屬於配送目的；A8 開工時查 

### backend/docs/basic-design/65-fulfillment-platform-basic-design.md
- backend/docs/basic-design/65-fulfillment-platform-basic-design.md:28 — ## 3. 出貨與訂單狀態歸訂單（ordering，B8）
- backend/docs/basic-design/65-fulfillment-platform-basic-design.md:33 — - 詳細狀態與契約在 B8 計畫決定；本書不預先設計。

### backend/docs/plans/2026-09-24-go-modular-monolith.md
- backend/docs/plans/2026-09-24-go-modular-monolith.md:203 — - seller-app 物流標籤期限 `labelExpireAt` 由 Java `LocalDateTime.toString()` 產生、不帶時區，App 一律當臺北時間讀；Java 時區不是臺北時會差 8 小時（11h 審查發現，未查 Java 實際時區）。觸發：B8 ordering 搬遷時契約改用帶時區的時間。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:204 — - 商品與訂單側的停權連動（下架、取消待付款訂單）仍由 Java consumer 處理。觸發：B 階段 catalog、ordering 搬進單體時。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:256 — - [ ] **A5 invoice**：先不接手發票快照，等 B8 的 ordering。刪除 `internal/legacy/bizcalendarrelay` 時，一併刪 `platform/bizcalendar` 的 `CalendarImported` 事件型別與 `worker` 的 invoice client 接線。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:262 — - A6 自己的橋（不是 S3 造成的）：review relay（給 Java order、product 與 notification）、crm 的 `order.completed`／`aftersales.refund.completed` consumer、coupon legacy client、orderservice 補 3 支方法；刪 legacy `reviewservice`
- backend/docs/plans/2026-09-24-go-modular-monolith.md:263 — - A6 延後項（A6-7 收尾搬回，細節與觸發見階段計畫「延後」）：評分聚合改由 review 發布 `pub_*`、刪 Java 全量覆寫副本（觸發：catalog 搬遷）；CRM 投影改讀 ordering 的 `pub_*`、先評後退款不計分、im「進行中訂單」精確查詢（觸發：ordering 搬遷，B8）；notification 消費 review、im 事件並刪 relay（觸發：A
- backend/docs/plans/2026-09-24-go-modular-monolith.md:300 — - 接上 order、aftersales 的賣家工作區發布者（`notification.PublishSellerWorkspace`，D19）；到那時賣家中心沒有即時同步。觸發：order、aftersales 搬進單體（B8、B9）。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:302 — - 食安事件通知近 6 個月購買者。觸發：B8。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:319 — - 採購建單與商品讀取改 in-process（目前經 `internal/legacy` 的 ordering、catalog client）。觸發：B8 ordering、B4 catalog 搬進單體。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:331 — - `Orders`、`Products` 兩個 port 仍由 legacy 接 Java。觸發：B4 catalog、B8 ordering 搬進單體時改接 Go 模組。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:359 — - Java 呼叫端與舊 Go 服務遷出後的 media 殘留清理（Java media-service 本身已在 B1-10 刪除）：四個 Java 呼叫端的 `MediaGrpcClient`、`java-proto` 的 `media.proto`、`api/proto/media`、`internal/legacy/gen/media`、CodeMeta 中仍被引用的 `AssetRefe
- backend/docs/plans/2026-09-24-go-modular-monolith.md:360 — - Java 服務的 21 條上傳流程恢復（取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media/upload-routing.md` 第三節）。觸發：B3、B4、B8、B9 各自改寫時改用 Go media 的 `Confirm`。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:369 — - 訂單的 `consolidated`／`is_consolidated_order` 與 invoice-service 依它判斷開立方的分支：多賣家合併付款不做（B2 範圍），欄位沒有新的寫入來源。觸發：B8 ordering 搬遷時刪欄位與分支，或 A5 invoice 接手發票快照時一起處理。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:370 — - `orders.mer_id` 欄位（物流與售後仍讀，B2 起寫空字串）。觸發：B3 刪 Java shipping、B8 ordering 搬遷後沒有讀者時刪。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:377 — - 範圍（ADR `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 與其 2026-11-24 修訂）：出貨只做賣家自寄；`internal/modules/seller` 擁有賣家的運費設定（固定運費、免運門檻可空、處理天數 1–7、預設 3 個工作日）與純函式報價，經 Connect 對外，賣家設定畫面在本步做；出貨記錄與
- backend/docs/plans/2026-09-24-go-modular-monolith.md:381 — - 直接刪、不改寫、不留 stub 也不寫轉接（Will 2026-11-23、2026-11-24）：Java shipping-service 整個（Tcat、PayUni 建單、`ShipmentLabel*`、`BatchHomeLabelService`、`StoreMapService`、`BuyerStorePickupService`、`OnboardingService`、`Sh
- backend/docs/plans/2026-09-24-go-modular-monolith.md:384 — - 延後出去的項目：出貨記錄、狀態機與收貨畫面見 B8；退貨物流見 B9；配送溫層欄位與 `shipping_ambient.go` 見 B4、B6。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:389 — - B8 ordering：出貨記錄、含出貨的訂單狀態機、承運商清單、client 出貨與收貨畫面、ordering→invoice 開票、結帳運費快照，見 B8 段；另加：`OrderStatus.DELIVERY_FAILED_NO_REFUND`（54）的唯一驅動事件已隨物流退場，保留或退役在 B8 狀態機設計時決定；order-service 的 `chk_orders_fulfillme
- backend/docs/plans/2026-09-24-go-modular-monolith.md:391 — - B6 cart：結帳契約拿掉配送溫層——2026-12-08 改判（B6 計畫 D0、D9）：cart 沒有溫層欄位，Java 結帳的溫層隨 B8 刪 Java order 消失，不擋 B4-6c。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:392 — - CodeMeta 仍被引用而保留的物流值：`ShippingStatus` 整組（website `shippingStatusText` 後備文字、Java `ShippingStatus`）、`ShippingMethod` `TAQBIN`、`ShippingType` `HOME_DELIVERY`、`CollectionModel` `PROVIDER_COLLECTED`。觸發：最
- backend/docs/plans/2026-09-24-go-modular-monolith.md:401 — - B8：ordering 在結帳時登記自己的媒體引用。觸發：B8 開工。已併入 B8 條。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:407 — - ShippingTemperature 與 `product.proto` 的 `temperature`：擁有者 B8，移除條件是 Java order-service 刪除（見 B8 條與 catalog CARRYOVER）。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:412 — - `cart.proto` 與 Java 引用的那組項目，觸發是 B8 刪 Java order-service，列在 B8 段。
- backend/docs/plans/2026-09-24-go-modular-monolith.md:445 — - B7 延後項（B7-6 收尾搬回）：刪除 `internal/legacy/couponserver` 剩下的補償券轉接 `GrantSellerCompensationCoupon`；B8、B9 都完成後整個 `couponserver` 與 `internal/legacy/proto/coupon` 一起刪；售後在自己的 transaction 內呼叫 coupon 的 `IssueCo
- backend/docs/plans/2026-09-24-go-modular-monolith.md:449 — - [x] **B10 finance**：退場（Will 2026-11-23）。賣家撥款在 B2 做（B2 計畫 D1、D6）；ordering 呼叫撥款在 B8 改 in-process；物流財務與責任判定的程式已刪（commit `5883f499e`、`125db5844`、`28a120564`），剩下的物流表隨 Java payment-service 在 B2 退場。平台手續費與對

### .github/workflows/backend-java-tests.yml
- .github/workflows/backend-java-tests.yml:6 — - 'backend/services/java/**'

### .github/workflows/backend-characterization.yml
- .github/workflows/backend-characterization.yml:90 — cache-dependency-path: backend/services/java/**/pom.xml
- .github/workflows/backend-characterization.yml:91 — - name: 建 Java 舊服務的 jar
- .github/workflows/backend-characterization.yml:92 — if: matrix.maven_pl != ''
- .github/workflows/backend-characterization.yml:93 — working-directory: backend/services/java

### .github/workflows/supply-chain.yml
- .github/workflows/supply-chain.yml:183 — 'backend/services/java/pom.xml' 'backend/services/java/**/pom.xml' 'backend/services/java/.mvn/**' \
- .github/workflows/supply-chain.yml:206 — cache-dependency-path: backend/services/java/**/pom.xml
- .github/workflows/supply-chain.yml:207 — - name: 解析 Java 服務的 runtime jar
- .github/workflows/supply-chain.yml:208 — working-directory: backend/services/java

### .github/workflows/backend-proto-generated-diff.yml
- .github/workflows/backend-proto-generated-diff.yml:9 — - 'backend/services/java/shared/java-proto/src/main/proto/**'
- .github/workflows/backend-proto-generated-diff.yml:116 — JAVA_PROTO="services/java/shared/java-proto/src/main/proto"
- .github/workflows/backend-proto-generated-diff.yml:136 — git add services/java/shared/java-proto/src/main/proto && git commit

### backend/docker-compose-local.yml
- backend/docker-compose-local.yml:119 — order-service:

### backend/dev.sh
- backend/dev.sh:11 — JAVA_SERVICES=(order-service aftersales-service)
- backend/dev.sh:394 — cmd+=" gateway order-service"

### backend/monitoring/prometheus/rules/service-alerts.yml
- backend/monitoring/prometheus/rules/service-alerts.yml:18 — or absent(up{job="order-service", env="prod"})

### backend/monitoring/prometheus/rules/business-alerts.yml
- backend/monitoring/prometheus/rules/business-alerts.yml:14 — description: "env={{ $labels.env }}：hawkr_orders_created_total 30 分鐘增量為 0，結帳/庫存/建單鏈路疑異常，請查 order-service 與上游。"

### backend/services/invoice-service/internal/config/config.go
- backend/services/invoice-service/internal/config/config.go:214 — OrderAddr:   pkgconfig.GetEnvOrDefault("ORDER_SERVICE_ADDR", "order-service:9915"),

### backend/pkg/mq/events.go
- backend/pkg/mq/events.go:129 — BaseEvent: NewBaseEvent(EventTypeOrderCompleted, "order-service"),

### mutation/b4-6.json
- mutation/b4-6.json:739 — "why": "legacy listener 不註冊 catalogserver：order-service 扣庫存、歸還、結帳查詢打到 404，單體 legacy 監聽測試要紅。"

### backend/gateway/internal/proxy/reverse_proxy.go
- backend/gateway/internal/proxy/reverse_proxy.go:79 — "order": {

### backend/.env.template
- backend/.env.template:57 — ORDER_SERVICE_HOST=order-service

共 173 條（依檔分組，已去重）。