# B8 步驟 5：訂單生命週期通知 — 業界對照決策簡報（v2，依審查修正）

日期：2026-12-21。唯讀研究，未改 repo。證據等級：【查證】＝本次實際讀到該 URL 原文；【搜尋摘要】＝只讀到搜尋結果摘要、未開原文；【推斷】＝未讀到來源，依常識或程式碼推得；【repo】＝本次 rg／讀檔核對過。

## 建議摘要（一頁）

1. **前提題：切法不對。** 步驟 5 只裁決「出貨與完成」的通知型別，但步驟 3、4 已 commit 的付款成功、各種取消都沒接通知，notification 也沒有任何訂單型別。建議**步驟 5 一次設計整個訂單生命週期的通知目錄**，在步驟 5 實作非售後部分（含回補步驟 4 的成立、付款、取消通知），售後型別依目錄在步驟 11 實作。分段**實作**售後是 REAL（子實體步驟 10、11 才有），分段**設計**是 SELF-IMPOSED。
2. **目錄（第 1 題）：** 每列寫明受眾、渠道（收件匣／推播／email）、深連結、Presentation；不做「已送達」（無資料來源）。多店一次結帳的粒度見第 1b 題：**買家端按結帳群組一則**（Shopify 一次結帳一封確認信），**賣家端按訂單**（每店本來就只看到自己的單）。
3. **賣家通知 vs 工作區同步（第 2 題）：** 兩者並存、職責不同；新訂單一定通知賣家。
4. **接法（第 3 題）：** 現行機制已是 transactional outbox 基線，而且 ordering **已有**同 tx 發佈的 `OrderPlaced`／`OrderPaid`／`OrderCancelled` 事件與取消紀錄 id【repo】；步驟 5 要新增 `OrderShipped`、`OrderReceiptConfirmed`、`OrderCompleted`，以及 payment 的轉帳結果事件。
5. **彙整與節流（第 5 題）：** 新訂單近即時逐筆送，推播以 notification 既有的聚合鍵合併未讀；不做延遲 digest。
6. **生命週期與法規（第 4 題）：** 消保法第 19 條的 7 天自「收受」起算，現行 D5「未確認收貨時出貨＋14 天完成、完成後不得退貨」在送達晚時可能讓退貨期不足 7 天。依業界基線（蝦皮新加坡「保證期不會在送達前到期」【查證】）並只按 REAL 約束（缺送達資料）調整，建議**新規則**：未確認收貨時的完成期限＝出貨＋快照 `transit_days_max`＋7 天，且不早於出貨＋14 天；確認收貨後＝確認＋7 天；「未收到」申報照現行擋住完成。這會改 D5，需要**新 ADR 取代 D5**（Q5）。提醒只是輔助，不算合規手段。

## 前提題：這段程式是否排定被改寫，以及逐步加的重工量

- 被改的程式：`internal/modules/notification`（新增型別、文案、訂閱者）與 `internal/modules/ordering`（新增事件型別與發佈點）。兩者都是我們擁有的單體程式，沒有排定被刪除或搬移。
- 逐步加會重做什麼（推斷，依計畫文字與 notification 結構，未逐檔量測）：
  - 步驟 4 已發佈的 `OrderPlaced`／`OrderPaid`／`OrderCancelled` 目前**沒有 notification 訂閱者**；計畫沒有任何一步承接（步驟 5 只寫出貨與完成，步驟 10 只寫買家／賣家取消）。不併入步驟 5 就一直缺。
  - 共用決定（群組或訂單粒度、聚合鍵、深連結、Presentation、state hint、email、語系、參數快照規則）若逐步決定，步驟 5、10、11 各需一次簡報與拍板；前後不一致時要回改已上線的型別與 golden 測試。
  - 程式碼本身的重工小：型別是附加式 `Definition`。主要成本是**決策重複與遺漏**。

| 約束 | 來源 | 分類 |
|---|---|---|
| 步驟 5 只裁決出貨與完成 | 計畫步驟 5 | SELF-IMPOSED（計畫分段） |
| 售後子實體尚不存在 | 計畫步驟 10、11；D3 | REAL（只對實作：事件來源要到步驟 10、11 才有）；對設計目錄不成立 |
| 轉帳結果事件屬 payment | payment 模組 | SELF-IMPOSED（邊界內程式），步驟 5 建轉帳時一起加 |
| 沒有送達資料 | 賣家自行出貨、物流商退場 | REAL（缺資料） |
| 消保法第 19 條 | 法律 | REAL |

## 第 1 題：每個事件對誰發、走哪個渠道、可否關

### 業界基線

- **Shopify**【查證】https://help.shopify.com/en/manual/fulfillment/setup/notifications/customer-notifications ：「Most customer notifications are sent automatically and can't be deactivated」。Order confirmation 在下單時寄出（不在可停用清單）；Shipping confirmation、Order canceled、Order refund、Shipping update 可在操作時不勾通知；Out for delivery、Delivered 在承運商或出貨 App 送來對應的追蹤事件時寄出，本地配送不適用。
- **eBay**【查證】https://www.ebay.com/help/account/changing-account-settings/push-notifications?id=4203 ：買家「Order updates」、賣家「order updates」，經 App 推播、email、簡訊，使用者在 App 設定裡選；頁面沒說個別訂單通知能否單獨關。社群串【搜尋摘要】說賣家有「售出且已付款」等 email。
- **Etsy**【搜尋摘要】https://help.etsy.com/hc/articles/360001890208 ：email 設定裡有可勾選的「Your Notifications」；第三方 https://alura.io/docs/article/strategic-email-settings-management-on-etsy 說買賣家訂單通知是強制的（未對官方查證，不拿來支撐建議）。
- **Amazon**：Seller Central 通知偏好頁 https://sellercentral.amazon.com/gp/help/external/G871 要登入，讀不到。賣家「Sold, ship now」email 只有【搜尋摘要】（Amazon UK 賣家論壇的旺季指南，提醒不要只依賴這封信）。
- **蝦皮**：台灣官方說明頁 https://help.shopee.tw/portal/article/72914 讀不到內容。新加坡官方【查證】https://help.shopee.sg/4/article/77354-Shopee-Guarantee-Period ：保證期從付款確認日起算，長度＝備貨天數＋預估配送時間；蝦皮支援物流的訂單「保證期不會在送達前到期」，非整合物流則依訂單頁的日期。台灣的天數與撥款【搜尋摘要】：https://supertaste.tvbs.com.tw/hot/354479 （一般賣場收件後 7 天、商城 15 天自動完成，買家按完成訂單即撥款）。
- **Stripe Connect**【查證】https://docs.stripe.com/connect/payouts-connected-accounts ：平台用 `payout.created/paid/failed` 追蹤連結帳戶的撥款，並寫「If a connected account holder isn't seeing expected funds, they need to contact the platform」，也就是由平台負責向賣家說明撥款。Stripe 是否直接寄撥款 email 給 Express／Custom 帳戶：未查到。transfer（平台撥到連結帳戶餘額）與 payout（餘額撥到銀行）是兩段。

### 現行機制為何存在

- 偏好分類 `ORDER`、`AFTERSALES`、`PAYOUT` 屬交易類，收件匣與 email 不可關、推播可關（`internal/model/model.go:66-79`）【repo】；呈現分類 `PresentationOrder/Refund/Payout`，state hint `ORDER/AFTER_SALE`。
- 深連結路徑表（`backend/docs/modules/notification.md:18-45`）【repo】：買家訂單 `/account/orders/{orderNo}`、賣家訂單 `/seller-center/orders/{orderNo}`、賣家錢包 `/seller-center/wallet`；語系前綴 en 加 `/en`。目前沒有「結帳群組」路由，也沒有買家訂單列表以外的群組頁。
- 通知 ADR 決策 8 的 email 初版清單（`docs/adr/2026-10-05-notification-module.md:63-64`）；舊 notification-service 的 7 個訂單模板與 `payout.completed`，舊 migration 把自己操作或無動作的通知設為無聲。

### 1a 建議目錄

渠道縮寫：收＝收件匣、推＝推播、信＝email。Presentation 簡稱 ORDER／REFUND／PAYOUT。深連結不含語系前綴。

| 事件 | 受眾 | 做嗎 | 渠道 | 深連結 | Presentation／state hint | 分類 | 理由 |
|---|---|---|---|---|---|---|---|
| 付款成功（含 0 元成立），買家 | BUYER | ✔（按結帳群組，見 1b） | 收、推、信 | 單筆：`/account/orders/{orderNo}`；多筆：`/account/orders`（需確認有此列表路由） | ORDER／ORDER | ORDER | Shopify order confirmation |
| 付款成功，賣家新訂單 | STORE | ✔（按訂單） | 收、推、信 | `/seller-center/orders/{orderNo}` | ORDER／ORDER | ORDER | eBay 售出通知；ADR 決策 8 |
| 待付款逾時取消（30 分） | BUYER | ✔（按群組） | 收、推 | 同買家付款成功 | ORDER／ORDER | ORDER | 被動取消要告知；沒有金錢結果，不寄信（推斷） |
| 待付款逾時取消 | STORE | ✘ | — | — | — | — | 賣家從未接到這張單，通知是噪音（推斷） |
| 付款失敗 | BUYER | ✘（Q2） | — | — | — | — | 結帳頁當下回應已告知 |
| 待付款即將逾期 | BUYER | ✘（Q2） | — | — | — | — | 30 分鐘太短 |
| 賣家停權造成的取消（待付款群組取消、已付款單取消） | BUYER | ✔（見 1b：每次停權事件一則，依群組合併） | 收、推、信（已付款者有退款） | `/account/orders/{orderNo}` | REFUND（已付款）或 ORDER（待付款）／ORDER | ORDER | 被動取消且有退款 |
| 賣家停權造成的取消 | STORE | ✘ | — | — | — | — | 停權本身由 seller 發處分通知 |
| 逾期未出貨取消 | BUYER | ✔ | 收、推、信 | `/account/orders/{orderNo}` | REFUND／ORDER | ORDER | 有退款 |
| 逾期未出貨取消 | STORE | ✔ | 收、推、信 | `/seller-center/orders/{orderNo}` | ORDER／ORDER | ORDER | 賣家要知道被系統取消 |
| 即將逾期未出貨預警 | STORE | ?（Q4） | 收、推 | `/seller-center/orders/{orderNo}` | ORDER／ORDER | ORDER | ADR 決策 8 列入；無業界查證 |
| 買家取消（步驟 10） | STORE | ✔ | 收、推 | `/seller-center/orders/{orderNo}` | ORDER／ORDER | ORDER | 只通知非操作方 |
| 賣家取消（步驟 10） | BUYER | ✔ | 收、推、信 | `/account/orders/{orderNo}` | REFUND／ORDER | ORDER | Shopify order canceled |
| 已出貨 | BUYER | ✔ | 收、推、信 | `/account/orders/{orderNo}` | ORDER／ORDER | ORDER | Shopify shipping confirmation |
| 已出貨 | STORE | ✘ | — | — | — | — | 賣家自己操作 |
| 已送達 | 雙方 | ✘ | — | — | — | — | 沒有資料來源 |
| 買家確認收貨 | STORE | ?（Q3b） | 收、推 | `/seller-center/orders/{orderNo}` | ORDER／ORDER | ORDER | 無業界依據、純推論（見第 4 題 c） |
| 自動完成即將到期提醒 | BUYER | ?（Q3a） | 收、推 | `/account/orders/{orderNo}` | ORDER／ORDER | ORDER | 無業界依據、純推論 |
| 訂單完成 | 雙方 | ✘ | — | — | — | — | 舊系統設為無聲；賣家端以轉帳通知代替 |
| 轉帳完成（payment 事件） | STORE | ✔ | 收、推、信 | `/seller-center/wallet` | PAYOUT／無 | PAYOUT | Stripe：平台負責說明撥款；ADR 決策 5 關店後以 email 為主 |
| 轉帳失敗 | STORE | 實作時依 payment 失敗原因決定 | 收、信 | `/seller-center/wallet` | PAYOUT／無 | PAYOUT | 要賣家修正收款資料時才有意義 |
| 售後各事件（步驟 11） | 依 `inventory/aftersales/events.csv` 的可見方 | 目錄先列，步驟 11 實作 | 申請與結果：收、推、信；其餘：收、推 | 訂單詳情頁 | REFUND／AFTER_SALE | AFTERSALES | — |

### 1b 多店一次結帳的通知粒度（新增，對應 D37）

- 業界：
  - Shopify【查證】（上方 customer-notifications 頁）：Order confirmation 在「customer places an order」時寄一封；Shopify 的一次結帳就是一張 order，所以是一次結帳一封。拆成多個出貨單（split shipping）仍是同一張 order【查證】https://help.shopify.com/en/manual/checkout-settings/split-shipping （頁面沒寫確認信，但寫了「An order is split into multiple shipments」）。
  - Amazon【搜尋摘要】：第三方工具支援文 https://support.bqool.com/hc/en-us/articles/900000416306 說「One email per order」；UK 賣家論壇提到一次購買出現兩個 Order ID。Amazon 多賣家購物車的官方說明沒查到。
  - 蝦皮：一次結帳多店拆成多張訂單是常識，但通知粒度**沒查到**（推斷）。
- 選項：
  - A 買家按結帳群組一則（成立、逾時取消、停權群組取消），參數放群組 id 與訂單數、總額；賣家按訂單。冪等鍵：買家＝型別＋`checkout_id`（成立）或型別＋觸發事件 id（取消）；賣家＝型別＋`order_id`。失效條件：群組內各單後續狀態不同（一店出貨、一店取消）時群組通知無法代表，所以**只有成立與整組取消**用群組粒度，出貨以後一律按訂單。推翻事實：若 website 沒有「一次看完整組」的頁面，深連結只能到列表。
  - B 一律按訂單。失效：兩店一次結帳就是 N 則推播＋N 封信，買家只做了一個動作（Shopify 基線是一封）。
- 實作要點（推斷，未寫程式驗證）：`OrderPaid` 逐單發佈（步驟 4 Q4 逐單處理），notification 不能直接「一則對 N 個事件」。做法二擇一：(1) ordering 在整組都成立的那個 tx 多發一個群組事件 `CheckoutPaid{CheckoutID, OrderIDs}`；(2) 用 notification 既有的聚合鍵（`registry` 的 `Aggregatable`／`AggregationKey`【repo】）以 `checkout_id` 合併收件匣列，但推播與 email 仍是 N 次。只有 (1) 能做到一封信。建議 (1)。0 元單與待付款單混合時「整組成立」的定義要在 ordering 規格寫清楚。
- 賣家停權群組取消：同一次 `StoreSuspended` 可能取消同一買家多個群組與多張已付款單。買家端冪等鍵＝型別＋停權事件身分＋買家，一則列出受影響訂單數；已付款單的退款結果另由退款通知（步驟 11 的 `RefundFinalized`）按訂單發。
- 建議：A＋(1)（Q7）。

### 選項與取捨（目錄整體）

- A 照目錄（只通知非操作方；email 只寄有金錢結果或需行動的）【建議】。失效：賣家單量大時新訂單 email 過多；推翻事實：Will 要賣家新訂單 email 可關（Q6）。
- B 照舊模板搬。失效：缺逾期未出貨、停權群組取消；舊「付款→賣家新訂單」改綁的歷史（2026-05-31 migration）因 shipping 已刪不再適用。
- 可逆性：加減型別成本低；改 email 可關規則要動 `model.Disableable`，中等。

## 第 2 題：賣家通知 vs `PublishSellerWorkspace`

- 業界：eBay 賣家 App 推播 order updates，售出時有提示音【查證】（上方 eBay 頁）；Faire 有每日待辦摘要，但開了摘要仍寄 New Order email【搜尋摘要】https://www.faire.com/support/articles/360057278792 。後台列表即時刷新沒有查到官方說明（推斷）。
- 現行：`PublishSellerWorkspace` 在呼叫端 tx 內發即時同步訊號（notification AGENTS.md；A8 D19）；inventory 已把 `seller.order.updated` 改成它。
- 建議：兩者並存。每個改變賣家訂單列表的轉移都發 workspace 訊號；需要賣家知道或行動的才另發通知。新訂單**一定**通知賣家。失效：client 同時收到訊號與通知造成重複提示 → client 以 state hint 合併（推斷）。

## 第 3 題：事件到通知的接法

- 業界：
  - Transactional outbox【查證】https://microservices.io/patterns/data/transactional-outbox.html ：訊息和業務資料同 tx 寫入，之後才送出；at-least-once，消費端必須冪等。
  - River【查證】https://riverqueue.com/docs/transactional-enqueueing ：job 與資料在同一個 Postgres tx commit 或 rollback。
  - Stripe【查證】https://docs.stripe.com/webhooks ：不保證順序；以 event ID 去重；出現兩個不同 Event 物件時用 `data.object` ID＋`event.type` 去重。
  - Shopify【搜尋摘要】https://shopify.dev/docs/apps/build/webhooks/ignore-duplicates ：以 `X-Shopify-Webhook-Id` 去重，不保證順序。
- 現行 notification：同步訂閱者只 `intake.Accept`（插意圖列＋排 job），意圖冪等鍵＝型別＋事件來源身分（UNIQUE＋`ON CONFLICT`）。這就是 outbox 基線，而且同 DB、同 tx，不需要 relay。
- ordering 現況【repo】（推翻審查以為「ordering 沒有事件發佈點」的前提；審查 rg 的是 `notification|PublishSellerWorkspace`，不是事件）：
  - `internal/platform/events/bus.go:56` 的 `events.Publish` 開頭檢查 `db.TxFrom(ctx)`，沒有 tx 就回 `ErrNoTransaction`，handler 在同一個 tx 內同步執行。這就是同 tx 的必要條件，由型別系統以外的執行期檢查守住。
  - ordering 已有 `model.OrderPlaced`（checkout.go:129）、`model.OrderPaid`、`model.OrderCancelled`（lifecycle.go:136-147），由 `ordering.go:82-84` 對外匯出；呼叫點都在 `s.repo.InTx` 內。目前單體內只有這幾個 Go 型別，沒有任何模組訂閱（`legacy/catalogconsumer` 訂閱的是 RabbitMQ 的舊 key）。
  - 取消紀錄：`ordering.cancellations`（`id UUID PRIMARY KEY`，`UNIQUE (order_id)`）存在，但 `OrderCancelled` 事件**沒帶** cancellation id，只有 `OrderID`。因每張單至多一筆取消（UNIQUE），型別＋`order_id` 已足以當冪等鍵，不必新增欄位。
- 步驟 5 要新增（必要條件：每個要通知的轉移都要有同 tx 事件，否則 notification 無從訂閱）：`OrderShipped{OrderID, ShipmentID, Carrier, TrackingNo}`、`OrderReceiptConfirmed{OrderID, CompletionDueAt}`、`OrderCompleted{OrderID}`、群組成立事件 `CheckoutPaid`（若 Q7 選 A）、payment 的轉帳結果事件（`TransferSucceeded/Failed`，冪等鍵＝transfer id）；`OrderCancelled` 可加 `CancellationID` 但非必要。自動完成與逾期取消由 River job 執行，job 重試會重跑 tx，冪等鍵不可用 job id 或時間（推斷）。
- 選項：沿用【建議】vs 另做訂單專用 outbox 表（重複機制，無理由）。可逆性高。

## 第 4 題：步驟 5 生命週期本身與通知相關的問題

| # | 問題 | 證據 | 建議 |
|---|---|---|---|
| a | 「已送達」沒有資料來源 | 賣家自行出貨、物流商退場；Shopify 的 Delivered 在承運商追蹤事件到時寄出【查證】 | 不做 `delivered` 型別；#3486 以此結案 |
| b | 消保法 7 天自收受起算，D5 未確認時出貨＋14 天完成，退貨只能在完成前申請 | 【查證】https://law.moj.gov.tw/LawClass/LawSingle.aspx?pcode=J0170001&flno=19 ：「消費者收受商品或接受服務後七日內」；未依第 18 條提供解除權資訊時自提供次日起算、最長 4 個月 | 見 Q5 新規則；需新 ADR 取代 D5 |
| c | 確認收貨不改狀態、只把完成期限改成確認＋7 天 | 計畫步驟 5、D5 | 賣家可能不知道撥款提前；是否通知賣家：**無業界依據、純推論**（Q3b） |
| d | 撥款延遲誰知道 | D5、N2；Stripe transfer 與 payout 是兩段【查證】 | 「轉帳完成」由 payment 轉帳成功事件觸發；文案寫「已轉入帳戶餘額」，不寫「已入銀行」；全額退款轉帳 0 略過時不發 |
| e | 未結案售後擋住完成 | D3、D5 | 若做即將完成提醒，條件與自動完成 job 相同 |
| f | 步驟 4 已發佈的事件沒有通知訂閱者 | 【repo】 | 併入步驟 5 |

## Q5 詳述：退貨期與完成期限（改 D5）

- 業界基線：
  - 法規：期限自收受起算（上方法條）。
  - 蝦皮新加坡【查證】https://help.shopee.sg/4/article/77354-Shopee-Guarantee-Period ：保證期＝備貨天數＋預估配送時間；蝦皮支援物流的訂單保證期「不會在送達前到期」；非整合物流依訂單頁日期。也就是：有送達資料時從送達保底，沒有時用預估配送天數推算。
  - 蝦皮「延長保證期」：官方新加坡說明【搜尋摘要】說買家「若尚未收到已出貨的訂單」可延長一次 3 天（https://help.shopee.sg/portal/4/article/76739 ），但 BigSeller【搜尋摘要】https://www.bigseller.com/blog/articleDetails/2352/null.htm 說 2024-10-30 起兩個站點停用延長功能。現況未能確認，不作為主要依據。
  - 蝦皮馬來西亞【搜尋摘要】https://www.bigseller.com/blog/articleDetails/4200/shopee-guarantee-period.htm ：改為送達後 15 天。
  - Amazon 退貨期自送達起算：官方頁回 503，未查證。
- REAL 約束：沒有送達資料（賣家自行出貨，沒有承運商追蹤整合）。可用替代資料【repo】：訂單快照 `ordering.order_shipping_profiles.transit_days_max`（每個運送設定檔的最長配送天數，結帳時快照）。
- 新規則（建議）：
  - 未確認收貨：完成期限＝max(出貨＋`transit_days_max`＋7 天, 出貨＋14 天)。N＝快照的最長配送天數（多個設定檔取最大，與 D34 處理天數取最大一致）。`transit_days_max` 是日曆天或工作日要與 seller 的定義一致（未核對，實作時查）。
  - 確認收貨：完成期限＝確認＋7 天（不變）。
  - 晚到保護：已出貨未確認時，買家可申報「未收到」，照現行計畫開售後單並擋住完成（步驟 11），這相當於蝦皮「送達前不到期」在沒有送達資料時的替代：買家主動告知未送達。
  - 提醒（Q3a）只是輔助，不算合規手段。
- 選項：
  - A 上面的新規則【建議】。失效：賣家把 `transit_days_max` 設得很小（例如 0）時退回 14 天下限，若實際送達晚於第 7 天且買家沒申報未收到，仍可能不足 7 天 → 由「未收到」申報承接；推翻事實：若日後接上承運商追蹤（有送達時間），改為「送達＋7 天」。
  - B 買家可延長一次（如蝦皮 3 天）。失效：延長功能蝦皮本身似已部分停用；買家要主動操作；實作多一個命令與期限欄位。
  - C 維持 D5。不合規風險未處理；只有 Will 明確接受法遵風險才可選。
- 可逆性：期限是寫進訂單列的時間（D6），改公式只影響之後出貨的單；系統未上線，成本低。需要**新 ADR 取代 D5**（ADR 規則：不改舊的）。

## 第 5 題：通知彙整與節流（新增）

- 業界：
  - 通知平台文件【搜尋摘要】https://docs.suprsend.com/docs/best-practises-for-batching-digest 、https://www.courier.com/blog/notification-throttling-product-transactional-marketing ：batch 以靜默時間、數量上限、最長等待時間收斂；節流以每人每渠道上限丟棄或延後；低急迫訊號才彙整。
  - Faire【搜尋摘要】：有每日待辦摘要，同時仍寄每筆 New Order email。
  - Amazon【搜尋摘要】：提醒賣家不要只靠「Sold, ship now」email，要回後台看單。
  - 沒有查到 Shopify、eBay 賣家 App 對新訂單做彙整的官方說明（審查提到的「都有彙整或摘要選項」未能查證）。
- 現行：收件匣未讀聚合鍵（`registry.Aggregatable`、`AggregationKey`，含 store_id）【repo】已能把同類未讀合成一列；推播逐筆送；沒有 digest。
- 建議：
  - 新訂單：近即時逐筆推播（漏單成本高），收件匣以聚合鍵（例如「新訂單」以 store_id 為鍵）合併未讀列；不做延遲 digest。
  - 批次 job（自動完成、轉帳、逾期取消）：每筆是各自的事件，賣家端轉帳通知以聚合鍵（store_id＋日期）合併收件匣；推播是否在同一批次內合併為一則：**推斷**，建議先不做，等有量測（每店每日轉帳筆數）再決定。
  - 失效條件：單一店家短時間大量下單（例如促銷）時推播洪水 → 觸發條件是量測到單店每分鐘新訂單推播超過門檻，再加每店每分鐘節流。

## 第 6 題：語系（新增）

- 來源：ADR `docs/adr/2026-12-06-multi-locale-architecture-consolidated.md` 第 29 行【repo】：`identity.accounts.preferred_locale` 記最後一次有效的 UI 語系，供**非同步通知**與伺服器連結加前綴；`admin` 固定 zh-TW。notification 規格【repo】（`backend/docs/modules/notification.md:58,62`）：收件匣讀取時依**請求語系**組字；推播與 email 在送出時依帳號 `preferred_locale` 組字；深連結 en 加 `/en`。
- 建議：訂單通知沿用，不用下單當時的語系（下單語系不是使用者偏好的持久來源，且會讓同一帳號的通知語系不一致）。目前已發佈語系只有 zh-TW，en 文案仍要依目錄規則同時寫（`make uitext`）。

## 第 7 題：email 法遵（新增）

- 交易信免退訂：
  - Gmail／Yahoo 大量寄件者規範的一鍵退訂只適用行銷信，交易信仍要符合 SPF／DKIM／DMARC【搜尋摘要】https://www.twilio.com/en-us/blog/insights/gmail-yahoo-updates-faq ；寄件者自己判定何為交易信、把行銷包裝成交易信不豁免【搜尋摘要】https://help.close.com/docs/requirements-for-bulk-email-senders 。Google 官方頁未讀。
  - 台灣：通知 ADR 引用個資法第 20 條（行銷利用個資時當事人拒絕即停止）【repo，ADR:30】；交易通知不屬行銷利用（推斷，未讀法條原文）。CAN-SPAM 交易信豁免：未查證。
  - 結論：訂單通知信只能放交易內容，不夾帶促銷，否則失去豁免依據。
- 已驗證地址與 suppression：ADR 決策 8【repo】：寄件地址是帳號的已驗證主要 email；退信與投訴 webhook 寫入 suppression list（`email_suppressions` 只存位址 HMAC）；沒有 email 的帳號只收站內通知。訂單 email 沿用，不新增機制。這是「交易 email 不可關」的前提：不可關的是偏好，被 suppression 的地址仍不寄。

## 約束帳本（總表）

| 約束 | 推離基線的方向 | 分類 | 來源 |
|---|---|---|---|
| 步驟 5 只裁決出貨與完成 | 分段設計 | SELF-IMPOSED | 計畫步驟 5 |
| 售後子實體尚不存在 | 售後型別延到步驟 11 實作 | REAL（實作） | 計畫步驟 10、11 |
| 沒有送達資料 | 不做已送達；完成期限用快照配送天數推算 | REAL（缺資料） | 物流商退場 |
| 消保法第 19 條 | 改 D5 | REAL（法律） | 法條 |
| D5 現行公式 | 維持出貨＋14 | SELF-IMPOSED（我們的決定） | 計畫 D5 |
| 交易分類 email 不可關 | 賣家新訂單 email 不可關 | SELF-IMPOSED（ADR D4，可改） | `model.go:66-79` |
| 沒有結帳群組頁路由 | 群組通知深連結到列表 | SELF-IMPOSED（website 邊界內） | notification 規格路徑表 |
| 和舊模板一致 | 照搬 7 模板 | SELF-IMPOSED | 舊 notification-service |

## 查不到或未查證的來源

- 蝦皮台灣官方說明讀不到；延長保證期現況矛盾（官方新加坡頁的摘要 vs BigSeller 停用報導）；蝦皮多店結帳通知粒度沒查到。
- Amazon 通知偏好頁要登入、退貨政策頁回 503；多賣家結帳只有第三方摘要。
- Etsy 官方通知清單、Shopify 與 eBay 賣家端的新訂單彙整選項、Google 官方寄件者規範、CAN-SPAM：未讀原文。
- Stripe 是否直接寄撥款 email 給連結帳戶：未查到。momo：未查。

## 需要 Will 拍板的題目

- **Q1 切法**：(A) 步驟 5 設計完整目錄、實作非售後部分並回補步驟 4 的成立／付款／取消通知，售後在步驟 11 依目錄實作【建議】；(B) 只做出貨與完成，付款與取消另開一步；(C) 照計畫，其他各步自決。
- **Q2 付款失敗、待付款即將逾期**：(A) 都不做【建議：結帳頁當下回應、30 分鐘期限太短】；(B) 做付款失敗通知。推翻事實：改成非同步付款方式（ATM 等）、期限變長。
- **Q3a 買家「自動完成即將到期」提醒**：(A) 做，完成前 1 天，收件匣＋推播；(B) 不做【建議：無業界依據、純推論；Q5 新規則已處理合規】。
- **Q3b 確認收貨通知賣家（帶預計完成日）**：(A) 做，收件匣＋推播；(B) 不做，只發 workspace 訊號【建議：無業界依據、純推論，資訊在訂單頁即可看到】。
- **Q4 賣家即將逾期未出貨預警**：(A) 做，期限前 1 個工作日，收件匣＋推播（ADR 決策 8 已列入，無業界查證）【建議】；(B) 不做，只發逾期取消通知。成本：一個依期限排程的 River job。
- **Q5 退貨期與完成期限（改 D5，需新 ADR）**：(A) 未確認收貨時完成期限＝max(出貨＋`transit_days_max`＋7, 出貨＋14)，確認收貨＝確認＋7，「未收到」擋完成【建議】；(B) 買家可延長一次；(C) 維持 D5（需 Will 明確接受法遵風險）。
- **Q6 賣家新訂單 email 是否可關**：(A) 維持交易分類 email 不可關【建議；依據是 Shopify 買家端「多數通知自動寄出且不可停用」【查證】；賣家端沒有查證到業界做法】；(B) 新增例外讓賣家可關。
- **Q7 多店一次結帳的粒度**：(A) 買家的成立、逾時取消、停權群組取消按結帳群組一則（ordering 新增 `CheckoutPaid` 群組事件，冪等鍵型別＋`checkout_id`），出貨以後與賣家端一律按訂單（型別＋`order_id`）【建議，Shopify 一次結帳一封確認信】；(B) 一律按訂單；(C) 按訂單發，但收件匣以 `checkout_id` 聚合（推播與信仍是 N 次）。

## 審查 findings 累積表

| # | finding | 怎麼修 | 改了哪一段 |
|---|---|---|---|
| 1（blocking） | Q5 錨定 D5、以提醒當合規手段 | 查證蝦皮新加坡保證期規則（送達前不到期、備貨＋預估配送）；寫出新規則 max(出貨＋`transit_days_max`＋7, 出貨＋14)，N 取自快照欄位【repo】；列延長選項並標其現況矛盾；寫明需新 ADR 取代 D5；提醒標為輔助 | 摘要 6、第 4 題 b、新增「Q5 詳述」、拍板 Q5、約束帳本 |
| 2（blocking） | 缺多店結帳通知粒度 | 新增 1b：Shopify 一次結帳一封【查證】、Amazon 一單一信【搜尋摘要】、蝦皮查不到；兩種實作（群組事件 vs 聚合鍵）與冪等鍵；停權群組取消的處理 | 摘要 2、第 1 題 1b、目錄相關列、第 3 題新增事件、拍板 Q7 |
| 3 | Q6 依據用未查證的 Etsy | 改用已查證的 Shopify，並註明賣家端沒有查證 | 拍板 Q6、Etsy 條目註明不拿來支撐 |
| 4 | 即將完成提醒與通知賣家確認收貨沒有依據 | 查不到具名系統來源，明寫「無業界依據、純推論」，建議改為不做 | 目錄兩列、第 4 題 c、拍板 Q3a／Q3b |
| 5 | 缺彙整與節流 | 新增第 5 題，附通知平台與 Faire、Amazon 的搜尋摘要，標出 Shopify、eBay 未查證；建議與失效條件 | 摘要 5、第 5 題 |
| 6 | 缺語系 | 新增第 6 題，引用多語系 ADR 第 29 行與 notification 規格 | 第 6 題 |
| 7 | 缺 email 法遵 | 新增第 7 題：交易信免一鍵退訂（搜尋摘要）、個資法第 20 條、ADR 決策 8 的已驗證地址與 suppression | 第 7 題 |
| 8 | 第 3 題未核對 ordering 事件機制與取消紀錄 | rg 核對：`events.Publish` 要求 tx；ordering 已有三個同 tx 事件；`cancellations` 有 id 但事件沒帶，UNIQUE (order_id) 讓 order_id 足以當冪等鍵；列出要新增的事件與必要條件；並指出審查「ordering 沒有事件發佈點」的前提不成立 | 摘要 4、第 3 題 |
| 9 | Shopify 條目的「只」字 | 改成「在承運商或出貨 App 送來對應的追蹤事件時寄出」 | 第 1 題業界基線、第 4 題 a |
| 10 | 目錄缺渠道、深連結、Presentation | 目錄改為每列含受眾、渠道、深連結、Presentation／state hint、分類 | 第 1 題 1a |

## 第 2 輪審查（未修，Will 2026-12-21 照建議拍板後於 ADR 與派工處理）

- DEFECT | Q5 新規則／選項 A | 消保法第 19 條：7 天期限自實際收受起算，這是不可縮短的權利。在下限 14 天的公式裡，只要實際送達晚於 出貨+transit_days_max（賣家可以把估計值設得很低），送達後剩下的期間仍可能少於 7 天；只有買家主動申報「未收到」才擋得住，但在第 8-13 天才收到貨、且確實已收到的買家不會申報。所以 A 仍然不能保證合規，只是降低機率。業界的基線（蝦皮）在非整合物流時同樣「可能在送達前到期」（見 c），不能拿來當合規依據。應列出真正保證合規的選項：完成後仍可在「確認收貨或買家宣稱的收貨日+7 天」內提出解約退貨（撥款前保留款項，或撥款後再追回），或撥款延到出貨+上限 90 天+7 天；並說明 A 接受了什麼殘餘風險 | blocking
- DEFECT | Q5 規則細節 | 已核對 transit_days_max 確實存在於 ordering 快照（ordering/db/schema.sql:98、backend/docs/modules/ordering.md:25），這點成立。但 ordering 的 CHECK 允許 transit_days_max >= 0（schema.sql:103），seller 的 CHECK 是 1-90（seller/db/schema.sql:1298），兩邊不一致，下限情境要寫清楚。另外：「日曆天或工作日未核對」放在建議的公式裡，屬沒有標示的【推斷】；這個欄位在 seller 規格可以查到，應在簡報階段就查 | should
- DEFECT | 1b／Q7 冪等鍵 | OrderPlaced/OrderPaid/OrderCancelled 的 CheckoutID 是 *uuid.UUID；QUOTE 來源的訂單 checkout_id 為 NULL（ordering/db/schema.sql:73-74）。「型別+checkout_id」在報價單會變成 NULL 鍵，簡報沒有寫報價單要退回按訂單（型別+order_id），而目錄與 Q7 也都沒提到 QUOTE 單 | should
- DEFECT | 1b 實作要點 (1) | 「在整組都成立的那個 tx 發 CheckoutPaid」：付款成功是逐單處理（lifecycle.go:257-266，逐單 MarkOrderPaid），整組可能由一次 webhook 的 tx 完成，也可能跨多個 tx，也可能部分訂單在付款前就因停權被取消。要判斷「最後一張」，需要一個條件（例如在同一個 tx 內重新數群組裡未付款的訂單，並對 checkouts 列加鎖），否則兩個並行 tx 可能都發，或都不發。簡報只寫了「定義要寫清楚」，沒有說出這個並行的必要條件，也沒有評估成本 | should
- DEFECT | 第 3 題 | pgRepo.PublishOrder* 在 r.events == nil 時直接回 nil（lifecycle.go:136-147）。訂閱要成立，前提是 internal/app/ordering.go 有把 bus 傳進去，簡報沒有核對；如果沒有接上，事件會無聲遺失 | nit
- DEFECT | 1b 停權群組取消的冪等鍵 | 「型別+停權事件身分+買家」：StoreSuspended 事件有沒有穩定的 id，沒有核對，屬沒有標示的【推斷】 | nit
- DEFECT | Q5 蝦皮新加坡 | 原文說「starting from your payment confirmation date」（從付款確認日起算），不是從出貨起算；非整合物流「can fall before delivery」（可能在送達前到期）。hawkr 屬非整合物流，所以這個基線剛好不支持「送達前不到期」，簡報的轉述有選擇性 | should
- DEFECT | River 網址 | 原文支持「job 與資料在同一個 tx 內入列並一起 commit」，但沒有明文說 rollback 時 job 會怎樣；簡報寫「commit 或 rollback」是輕微過度引申 | nit

findings 9 (blocking 1)：blocking 為 Q5 規則仍不保證合規，Will 2026-12-21 照建議採 A 並接受殘餘風險。
