# B8 步驟 8 畫面草稿：買家、賣家、後台訂單

狀態：Will 2026-12-22 同意，Q1–Q9 全部照建議（計畫 D55）。沿用現有元件與 design token；只在契約需要時改版面，每處改動寫「理由」。字面為 zh-TW 草案，website 的 en 同步翻譯，admin 只有 zh-TW。
路徑：`W/` = `website/`，`P/` = `api/hawkr/ordering/v1alpha1/ordering.proto`，`A/` = `api/hawkr/admin/ordering/v1alpha1/ordering.proto`。未標「推測」的現況說法是讀程式所得，沒有執行過。

---

## 0. 已決定的題目（全部照各題的建議）

### Q1 結帳頁內嵌付款怎麼做
已定的部分：B2 付款 ADR Followup（`docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:79`）寫明「結帳頁內嵌付款（Stripe deferred intent，付款頁只留重試入口）」。deferred intent 是指建單前就顯示付款欄位，按下確認才建立扣款物件。
卡點：畫出付款欄位前需要 Stripe 公開金鑰，現在只在建單後的 `StripePaymentSession.publishable_key` 拿得到（payment.proto:65-70）；website 的 `lib`、`features` 沒有 `STRIPE` 環境變數。
- A 照 ADR，`PreviewCheckoutResponse`（P:75）加公開金鑰。按一次完成；金鑰仍只有後端一個來源；要改契約。
- B 照 ADR，website 加 `NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY`。不改契約；金鑰兩處設定，可能不一致。
- C 不照 ADR：按「確認下單」建單後，同一頁才長出付款欄位，再按「付款」。不需金鑰前置；多按一次，要修訂 ADR。
- 建議 A。

### Q2 多店結帳的平台券清單
`ListMyVouchers` 的 `checkout` 只收一家店加一個金額（coupon.proto:157-168），D37 把多店篩選延後到本步。
- A 契約改收「各店金額清單」，回可用與預估折抵。要改 coupon 契約與後端。
- B client 逐店呼叫再合併。平台券門檻是跨店合計，逐店算會誤判。
- C 清單不篩選，選了之後由 `PreviewCheckout` 驗（`CHECKOUT_VOUCHER_UNAVAILABLE`）。最省；買家會點到不能用的券，也看不到各券可折多少。
- 建議 A。

### Q3 列表缺期限欄位
現在兩個列表都顯示期限（付款倒數 `W/features/account/screens/orders/OrdersClient.tsx:300-302`；出貨期限 `W/features/seller-center/orders/SellerOrdersPage.tsx:797-858`）。`BuyerOrderListItem`（P:294）沒有 `payment_due_at`，`SellerOrderListItem`（P:319）沒有 `handling_due_at`。
- A 兩個列表訊息各加一欄（上線前可直接改）。
- B 列表不顯示，進詳情才看得到。賣家無法在列表排出貨順序。
- 建議 A。

### Q4 「這個品項評價過沒」
`BuyerOrder` 與 `OrderLine` 沒有任何評價欄位。現在的「評價商品」按鈕與待評價清單靠舊欄位（`W/lib/orders/types.ts:108-111`、`W/features/account/screens/reviews/PendingReviewsList.tsx:11-13`）。`ListMyReviews(order_item_id)` 查不到不代表沒寫過（被下架的不列，review.proto:61）。
- A `BuyerOrder` 明細（與列表明細）加「可評價／已評價」，由展示層向 review 讀（同商品圖 D35 的組法）。要改契約。
- B client 一律顯示按鈕，送出時處理 `REVIEW_ALREADY_EXISTS`。不改契約；待評價清單做不準。
- 建議 A。
- 連帶：訂單詳情裡的「我的評價」卡（買家）與賣家看到的評價卡沒有對應欄位，建議本步移除，改連到既有評價頁。

### Q5 多店結帳的版面分工
購物車現在只能勾一家店（`W/features/cart/cartSelection.ts:36-66`），草稿結帳資料只有一個 `seller`（`W/lib/checkout/draft.ts:29-40`）。多店已由 D37 決定，要定的是各項在哪裡選。
- A 購物車可跨店勾選；地址、券留在購物車；寄送方式可在購物車與結帳頁改；備註移到結帳頁、每店一欄（契約每店 500 字，P 的 `CheckoutStoreSelectionInput.buyer_note`）。
- B 結帳頁維持全唯讀，寄送方式與每店備註都在購物車。購物車會很長。
- 建議 A。預設勾選維持現狀（只勾一家），其他店由買家自己勾。

### Q6 步驟 8 期間的取消與退貨退款入口
取消是步驟 10、退貨退款是步驟 11；`ordering.proto` 目前沒有對應方法，舊入口指向的訂單資料看不到新訂單。
- A 全部隱藏：買家「取消訂單」、賣家「取消訂單」與原因對話框、「申請退換貨」、買家售後頁入口、賣家「售後處理」分頁。待付款橫幅寫「30 分鐘內未付款會自動取消」。
- B 保留按鈕但停用並寫「暫未開放」。
- 建議 A。系統未上線；程式檔保留給步驟 10、11 改寫。

### Q7 賣家詳情的金額拆解
現在顯示「平台手續費、賣家實收」（`W/features/seller-center/orders/OrderDetailClient.tsx:247-261`），`SellerOrder` 沒有。`SellerAppService.GetMyOrderEarnings` 有淨額、待轉金額、暫緩原因（seller.proto:589-600），沒有手續費，website 目前沒呼叫它。
- A 改成「預計撥入」區塊，讀 `GetMyOrderEarnings`，拿掉手續費列。
- B 整塊拿掉。
- 建議 A。

### Q8 後台「交易管理」改成「訂單管理」
現頁的詳情是 `alert()`（`admin/src/app/admin/transactions/page.tsx:168-182`），三張統計卡與付款方式欄在 `AdminOrderListItem`（A:25）沒有來源。
- A 原路由改名「訂單管理」，拿掉統計卡與付款方式欄，新增詳情頁。
- B 保留名稱「交易管理」，其餘同 A。
- 建議 A。

### Q9 zh-TW 字面
下面各節的字面。其中一條必改：現行確認收貨提示寫「確認收貨後不能再申請退換貨」（`W/features/account/screens/orders/OrderDetailClient.tsx:198`），與 D5（完成前都能申請，確認收貨後 7 天才完成）不符。

---

## 1. 現況盤點

### 1.1 呼叫對照

| 畫面 | 現在用什麼 | 契約方法 |
|---|---|---|
| 購物車送出前檢查 | REST `/app/checkout/validate`（`W/lib/checkout/repo.ts:163`） | 無獨立方法，併入 `PreviewCheckout`／`ConfirmCheckout`（contract.md §8.1） |
| 結帳預覽、送出 | REST `preview`／`confirm`（`repo.ts:185`、`:250`） | `PreviewCheckout`、`ConfirmCheckout` |
| 付款頁、回跳頁 | 已是 Connect（`W/lib/payments/api.ts`） | `CreatePayment`、`GetPayment` |
| 購物車 | 已是 Connect（`W/lib/connect/cart.ts:6`） | 不變 |
| 結帳成功頁 | REST 單張訂單（`CheckoutSuccessClient.tsx:8,23`） | `GetPayment`＋`GetOrder` |
| 買家列表、筆數 | REST `/app/orders`、`/status_counts`（`W/lib/orders/repo.ts:760,905`） | `ListOrders`、`GetOrderStatusCounts` |
| 買家詳情 | REST `/app/orders/{no}` | `GetOrder` |
| 取消（買、賣） | REST（`repo.ts:926,944`） | 步驟 10 |
| 確認收貨 | REST（`repo.ts:956`） | `ConfirmReceipt` |
| 賣家列表、詳情 | 同一條 REST 加 `view=seller` | `ListSellerOrders`、`GetSellerOrder`、`GetSellerOrderStatusCounts` |
| 出貨回填 | 舊訂單頁沒有找到出貨表單（`SellerOrdersPage.tsx`、`OrderDetailClient.tsx` 只有期限顯示） | `ShipOrder` |
| 售後 | REST `/app/after_sales*`（`W/lib/after-sales/buyer-repo.ts:14-89`） | 步驟 11 |
| 後台列表、詳情 | REST `/api/v1/admin/orders*`（`admin/.../transactions/page.tsx:117,132,141,170`） | `SearchOrders`、`GetOrder`、`RevealRecipientContact` |
| 代行訂單 | BFF `/orders/{storeId}`（`W/features/delegated-operations/orders/repo.ts:252`） | 不在本步：A10 步驟 2 刪除，之後共用店主頁（`2026-12-22-a10-delegation.md:70,134`） |

`lib/orders`、`lib/hooks/useOrders`、`lib/checkout/repo` 的其他使用者，刪舊呼叫時要一起改：`components/analytics/PurchaseTracker.tsx`、`components/shared/Link.tsx`、`lib/hooks/{useCustomerDetail,useCheckoutValidation}.ts`、`lib/seller-data/{scope.tsx,delegated-repos.ts}`、`features/account/screens/{overview,reviews,wallet}`、`features/seller-center/{dashboard,wallet,messages,customers}`、`features/after-sales/components/AfterSaleDecisionDrawer.tsx`。

### 1.2 欄位差異

| 契約有、畫面沒有 | 位置 | 處理 |
|---|---|---|
| 多店 `stores[]`、各店寄送選項、處理天數 | P:75 起 | 結帳頁分店顯示 |
| `receiver_phone` 正規化、`PostalAddress` 結構化 | P:115 起 | 草稿現在只存一行字串（`draft.ts` 的 `recipient.line`），要改帶結構化地址 |
| 承運商 enum、追蹤號 | P:158 | 新出貨表單與顯示 |
| `handling_days`、`shipping_option_name`、各時間點 | P:303-340 | 詳情顯示 |
| `OrderSource.QUOTE`、小數數量與單位 | P:303、`OrderLine` | 詢價訂單：無商品連結與商品圖，顯示「數量 單位」 |
| 系統取消原因與角色 | P 的 `OrderCancellation` | 文案目錄目前沒有這兩個 enum，要補 |

| 畫面有、契約沒有 | 位置 | 處理 |
|---|---|---|
| 付款方式、付款狀態字串 | `OrderDetailClient.tsx:383-390` | 只顯示付款時間（`timeline.paid_at`） |
| `preparing`、`delivered`、`refunded`、`after_sale` 等狀態與物流異常 | `W/lib/orders/types.ts:1-11,152` | 收斂成契約五個狀態 |
| 低溫配送 `deliveryTemp` | `draft.ts`、`checkout/repo.ts` | 拿掉（契約沒有） |
| 平台手續費、賣家實收 | 賣家詳情 `:247-261` | Q7 |
| 可評價、評價內容 | 見 Q4 | Q4 |
| 買家頭像 | 賣家頁 | `OrderBuyer` 只有 id、名稱、是否已刪除 |
| 依電話搜尋 | `SellerOrdersPage.tsx:282` | 伺服器 `keyword` 只比訂單號、收件人、商品與規格名（contract.md:65） |
| 頁碼與總筆數 | `repo.ts` 的 `page/total` | 改游標分頁「載入更多」，分頁籤數字讀 counts |
| 後台統計卡、付款方式 | Q8 | Q8 |

### 1.3 狀態文字（一律走 `@hawkr/ui-text`）

| 狀態 | 文字（目錄現值） | 買家分頁 | 賣家分頁 |
|---|---|---|---|
| PENDING_PAYMENT | 待付款 | 待付款 | 不進任何分頁籤計數（contract.md:122） |
| PAID | 待出貨 | 待出貨 | 待出貨 |
| SHIPPED | 已出貨 | 已出貨（原「運送中」改） | 配送中 → 「已出貨」 |
| COMPLETED | 已完成 | 已完成 | 已結束 |
| CANCELLED | 已取消 | 已取消（原「取消/退款」改） | 已結束 |

理由：enum 文字不得在 client 另寫（根 `AGENTS.md` 契約表）。

---

## 2. 買家

### 2.1 購物車（小改）
- 勾選可跨店。理由：D37 一次結帳多店。
- 底部摘要：`已選 3 件（2 家店）`、按鈕 `結帳（3 件）`（原「結帳本店商品」）。
- 備註欄移到結帳頁（Q5=A）。
- 送出前檢查改用購物車自身的不可購買標記，舊 `validate` 拿掉。

### 2.2 結帳頁 `/checkout`

桌面（沿用兩欄 `1fr 380px`、`SectionTitle`、`LockedCard`）：
```
結帳
┌ 1 商品確認 ─────────────────────────┐ ┌ 訂單摘要 ───────────┐
│ [logo] 甲店 · 2 件                  │ │ 商品小計    NT$ 900 │
│  [圖] 商品 規格 x2         NT$ 600  │ │ 運費        NT$ 120 │
│  寄送方式 (•)標準 NT$60 ( )快遞 $150│ │ 優惠折抵   -NT$ 50  │
│  約 2 個工作日出貨 · 運送 1–3 天    │ │ 應付金額    NT$ 970 │
│  給賣家的備註 [______________ 0/500]│ │ 將建立 2 張訂單     │
│ ─────────────────────────────────── │ │ [ 確認下單並付款 ]  │
│ [logo] 乙店 · 1 件  …               │ │ 送出代表你同意…     │
└─────────────────────────────────────┘ └─────────────────────┘
┌ 2 收件資料與優惠 ───────────────────┐
│ 王小明 0912… 地址   │ 優惠券：…     │
└─────────────────────────────────────┘
┌ 3 付款方式 ─────────────────────────┐
│ [Stripe Payment Element]            │
└─────────────────────────────────────┘
```
手機：單欄，順序 商品（分店）→ 收件與優惠 → 付款方式 → 摘要與按鈕。

- 理由：分店區塊、寄送方式、每店備註都是契約的逐店欄位；付款區塊依 ADR。
- 寄送方式樣式同購物車 2b5d（3 個以內單選、多於 3 個下拉）；改了就重跑 `PreviewCheckout`。
- 0 元：付款區塊換成現有「無需付款」卡，按鈕 `確認下單`。0 元與非 0 元混合時只把非 0 元的訂單送付款（ADR 多店 Q3）。

| 狀態 | 顯示 |
|---|---|
| 載入 | `正在讀取結帳資料…`（現有） |
| 草稿過期 | 現有文案與回購物車連結 |
| 試算中 | 金額顯示 `計算中`、按鈕停用 |
| `CHECKOUT_PRICE_CHANGED` | 重新試算，顯示伺服器句子「商品價格、運費或寄送方式已變動，請重新確認結帳內容。」 |
| `DESTINATION_NOT_SERVED`、運費未設定 | 該店區塊內顯示伺服器句子＋`回購物車` |
| 券不可用 | 摘要區顯示伺服器句子＋`移除優惠券` |
| 建單成功、付款被拒 | 不可再送 `ConfirmCheckout`；鎖住上方內容，顯示 `訂單已成立，付款未完成` ＋ `重新付款` |

錯誤一律用 `errorText`，刪掉 `CheckoutClient.tsx` 的數字錯誤碼分支。每次結帳產生一個 `idempotency_key`，重送沿用。

### 2.3 付款頁與結果頁
- `/orders/[orderNo]` 只留重試（ADR）。版面不變，標題下改列 `訂單編號` 多筆與合計金額。
- 必修：`openPayment(orderNo)` 先以單一訂單呼叫 `CreatePayment`。多店付款已存在時，訂單集合不符會回 `failed_precondition`（`backend/internal/modules/payment/internal/charge/service.go:291-304`、`:306-318`）。改為先 `GetPayment(orderNo)`，有付款就用回傳的 `order_nos`，沒有才用單張。
- 回跳頁 `/payment/return?order=` 網址不變（`W/lib/payments/confirm.ts:7-12`）。

結果頁（沿用現有置中卡）：
```
        ✓
     訂單已成立
  共 2 張訂單，合計 NT$ 970
  ┌ 甲店  O7K… [複製]  NT$ 660  查看 ┐
  └ 乙店  O9Q… [複製]  NT$ 310  查看 ┘
   [查看我的訂單]  [繼續購物]
```
手機相同。理由：一次結帳多張訂單。訂單清單由 `GetPayment(...).order_nos` 取得；0 元的訂單不在付款裡，需由建單回應帶到結果頁（存 sessionStorage，現有 `setPendingPurchase` 已帶 `orderNos`）。

### 2.4 訂單列表 `/account/orders`
```
我的訂單
[全部][待付款 1][待出貨][已出貨 2][已完成][已取消]
┌ [logo] 甲店                         待付款 ┐
│ [圖] 商品 規格 x2 …等 3 項                 │
│ 2026/12/22 · O7K…        應付 NT$ 660      │
│ 付款剩餘 24:10                             │
└────────────────────────────────────────────┘
[載入更多]
```
手機：分頁籤橫向捲動，卡片同上。點卡片開現有 `OrderQuickActionDrawer`。
- 抽屜動作：待付款 `前往付款`；已出貨且未確認 `確認收貨`；已完成 `評價商品`（Q4）；一律 `查看詳情`。
- 載入：`載入中…`。空：現有 `EmptyOrders`。錯誤：`errorText`＋`重試`（現在沒有重試鈕）。
- 付款倒數需 Q3。

### 2.5 訂單詳情 `/account/orders/[orderNo]`
```
訂單詳情   O7K… · [待出貨] · 建立於 …          [← 回訂單列表]
(時間軸：下單 → 付款 → 出貨 → 完成)
[狀態橫幅]
┌ 商品（2） 甲店 [進店][聊聊] ───────┐ ┌ 配送資訊 ──────────┐
│ 明細…                              │ │ 收件人／電話／地址 │
│                                    │ │ 寄送方式           │
│ 我的備註：…                        │ │ 黑貓宅急便 1234 [複製]
└────────────────────────────────────┘ ├ 金額 ──────────────┤
                                       │ 小計 運費 折抵 實付│
                                       │ 付款時間           │
                                       └────────────────────┘
```
手機：單欄，橫幅 → 配送 → 商品 → 金額。承運商與追蹤號為新增（理由：`shipments`）。

| 狀態 | 橫幅 | 動作 |
|---|---|---|
| 待付款 | `尚未完成付款。請在 {時間} 前付款，逾時訂單會自動取消。` | `前往付款` |
| 待出貨 | `賣家預計於 {handling_due_at} 前出貨。` | 無 |
| 已出貨、未確認 | `收到商品了嗎？未確認的話，訂單會在 {completion_due_at} 自動完成。` | `確認收貨` |
| 已出貨、已確認 | `已確認收貨（{時間}）。訂單將於 {completion_due_at} 完成。` | 無 |
| 已完成 | 無 | `評價商品` |
| 已取消 | 時間軸顯示 `已取消`＋原因 | 無 |

系統取消原因字面（進共用目錄）：`逾時未付款`、`賣家已停權`、`同次結帳的訂單一併取消`、`賣家逾期未出貨`。

確認收貨對話框：標題 `確認收貨？`；內文 `請確認已收到商品且內容無誤。確認後訂單會在 7 天後完成，完成後款項撥給賣家。`
詳情載入 `載入中…`；`not_found` 顯示現有 `找不到訂單`。待付款橫幅提示多店：無法從 `BuyerOrder` 得知同批訂單，只在付款頁列出。

---

## 3. 賣家

### 3.1 列表 `/seller-center/orders`
```
訂單管理  共 N 筆              [搜尋訂單編號、收件人或商品] [重新整理]
[待出貨 3][已出貨 5][已結束 20]
| 訂單編號 | 顧客 | 商品 | 數量 | 金額 | 訂單狀態      | 操作        |
| O7K…     | 王…  | …    | 2    | 660  | 待出貨·12/24前 | [出貨] [⋯]  |
[載入更多]
```
手機：現有訂單卡，主按鈕 `出貨`。
- 版面沿用。改：拿掉「售後處理」分頁與「取消訂單」（Q6）；新增 `出貨`（只在待出貨）；搜尋改送伺服器 `keyword`（理由：游標分頁不能在 client 篩）。
- 「已結束」送 `statuses=[COMPLETED, CANCELLED]`。待付款訂單只出現在不帶狀態的查詢，列表不顯示（維持現狀）。
- 空：`目前沒有訂單`／搜尋無結果 `找不到符合的訂單`。
- 停權帳號可讀不可出貨（contract.md:55）：`出貨` 停用，沿用現有停權提示。

### 3.2 詳情 `/seller-center/orders/[orderNo]`（含抽屜）
版面沿用現有兩區。右側：收件人（店主看完整，含電話、聯絡按鈕）、寄送方式、買家備註、金額（小計、運費、折抵、實付）、撥款區塊（Q7）。
```
┌ 出貨 ──────────────────────────────┐
│ 請在 12/24 前出貨                  │
│                        [填寫出貨資訊]
└────────────────────────────────────┘
出貨後：黑貓宅急便 · 1234567890 [複製] · 12/23 14:20 出貨
        預計 1/6 完成
```
撥款區塊字面：`預計撥入 NT$ 600`、`尚未轉出 NT$ 600`、暫緩原因（目錄 `EarningsHoldReason`，推測需確認已有字面）。

### 3.3 出貨回填（新；既有 `components/ui/Dialog`，手機全寬）
```
填寫出貨資訊                         [×]
承運商     [請選擇 ▾]   （九家＋其他，目錄 ordering.Carrier.*）
承運商名稱 [________]   （只在「其他」顯示，1–50 字）
追蹤號碼   [________]   （1–128 字）
送出後無法修改，請確認號碼正確。
                         [取消] [確認出貨]
```
- 理由：`ShipOrder`（P:158）；重複送出回 `ORDER_STATUS_INVALID`，沒有修改方法。
- 成功：關閉、toast `已標記出貨`、重抓列表與筆數。
- 失敗：欄位錯誤標在欄位；`ORDER_STATUS_INVALID` 顯示伺服器句子並重抓。
- 店主頁只看能力，不讀代行模式（計畫步驟 8）。

---

## 4. 後台（`admin/`，zh-TW）

前置：步驟 6e（揭露理由與姓名、備註遮罩，D48、D49）尚未完成（計畫 :269 未勾；A:141-146 目前沒有理由欄）。下圖依 D48、D49 畫。

### 4.1 列表 `/admin/transactions`
```
訂單管理                                              [刷新]
[訂單編號（完整）____] 
[全部][待付款][待出貨][已出貨][已完成][已取消]
| 訂單編號 / 時間 | 買家 | 商店 | 來源 | 金額 | 狀態 | 查看 |
[載入更多]
```
手機：表格橫向捲動（沿用現頁）。
- 編號為完全比對；`buyer_id`、`store_id` 篩選由網址參數帶入（自詳情頁或商家頁連入），畫面顯示可移除的篩選標籤。
- 理由：`SearchOrders`（A:112）。來源欄字面 `商品`／`詢價`（目錄要補 `OrderSource`）。
- 載入 `載入中...`、空 `尚無訂單`、錯誤顯示句子＋`重試`。

### 4.2 詳情 `/admin/transactions/[orderNo]`（新頁）
```
← 訂單管理   O7K…  [待出貨]  來源：商品
┌ 買家／商店 ─────────┐ ┌ 收件資料 ─────────────────┐
│ 名稱（已刪除標記）  │ │ 王*明  ***-678            │
│ 商店卡              │ │ 臺北市大安區              │
└─────────────────────┘ │ 買家備註：已隱藏          │
┌ 明細與金額 ─────────┐ │          [查看完整資料]   │
│ …                   │ └───────────────────────────┘
└─────────────────────┘ ┌ 出貨／取消／時間軸 ───────┐
┌ 退款與轉帳（唯讀）──────────────────────────────────┐
│ 類型 | 金額 | 狀態 | 失敗原因 | 時間                │
└─────────────────────────────────────────────────────┘
┌ 售後（唯讀，沒有資料時顯示「沒有售後紀錄」）────────┐
```
手機：單欄。理由：`GetOrderResponse`（A:133）含退款、轉帳、退貨、未收到回報；全部唯讀（N7）。
`not_found`：`找不到訂單`。沒有揭露權限（`ordering.recipient_contacts.reveal`）時不顯示按鈕（推測：admin 有可用的權限判斷方式，需實作時確認）。

### 4.3 揭露對話框（沿用 `components/UI/Dialog`，寫法比照 `anomalies/ResolveAnomalyDialog.tsx`）
```
查看完整收件資料                              [×]
理由 *     [請選擇 ▾] 買家客訴／配送爭議／法律要求／風險調查
案件編號   [________]（選填）
理由與案件編號由管理員自行填寫，系統不驗證；本次查看會記入後台紀錄。
                                    [取消] [查看]
```
成功：收件資料卡換成完整姓名、電話、地址、備註，只留在畫面狀態，離開或重整即遮回。失敗：不顯示任何資料，顯示伺服器句子。

---

## 5. 實作拆法

### 5.0 先做（單一路，做完才能平行）
1. 契約與後端：Q1–Q4 的欄位；`OrderCancellationReason/Role`、`OrderSource`、6e 理由代碼進 `backend/internal/platform/uitext/catalog/`；生成 `packages/hawkr-api-ts`、`packages/hawkr-ui-text-ts`。（6e 本身是步驟 8 的前置）
2. `website/lib/connect/ordering.ts`（新）、訂單 query hooks 與金額／狀態呈現 helper、`features/orders/components/OrderStatusTimeline*`（收斂五狀態）。
3. `features/orders` 明細列、出貨資訊顯示（買賣共用）。

### 5.1 三路

| 路 | 主要檔案 |
|---|---|
| 買家 | `features/cart/{CartClient.tsx,cartSelection.ts}`、`lib/checkout/*`、`features/checkout/screens/*`、`features/payments/screens/*`、`lib/payments/api.ts`、`features/account/screens/{orders,overview,reviews,wallet}`、`components/analytics/PurchaseTracker.tsx`、`components/shared/Link.tsx`、`lib/analytics/{events,items}.ts`、`tests/e2e` mock |
| 賣家 | `features/seller-center/{orders,dashboard,wallet,messages,customers}`、`lib/hooks/useCustomerDetail.ts`、`lib/seller-data/*`、`lib/seller/order-dashboard-counts.ts`、`features/after-sales/components/AfterSaleDecisionDrawer.tsx`（或隨售後入口停用） |
| 後台 | `admin/src/app/admin/transactions/**`、`admin/src/components/Layout/Sidebar.tsx`（:109）、admin 的 Connect client |

重疊處（指定單一路改）：
- `lib/orders/{repo,types}.ts`、`lib/hooks/useOrders.ts`：買賣共用。兩路都改完後由一個收尾步驟刪除。
- `messages/{zh-TW,en}.json`：兩路各用自己的命名空間（`buyerOrders`、`sellerOrders`）。
- `features/orders/components/*`：在 5.0 定稿，三路不再改。
- 後台與 website 無檔案重疊，只共用生成套件。

依「一步超過 5 個模組就再拆」的派工規則，買家路可能要拆「結帳與付款」與「訂單頁」兩步。

---

## 6. 查不到或不確定
- 沒有啟動任何畫面，所有版面現況是讀程式得出的。
- Stripe deferred intent 要求前端的付款方式設定與後端建立的 PaymentIntent 一致；`charge/stripe.go:225-228` 沒有指定付款方式，推測走 Stripe 預設，沒查 `stripe` 包裝層與官方文件。
- 地址簿資料能否直接帶給結帳：地址訊息有 `receiver_name/phone/postal_address`（buyer.proto:225-227）；電話正規化格式是否一定通過 `ConfirmCheckout` 是推測。
- `voucher_id` 對應購物車現在的 `coupon.instanceId` 是推測。
- 6e 是否在別的工作樹進行中：沒查（指示不讀 `.worktrees/`）。
- 錢包、訊息、客戶頁實際用了訂單的哪些欄位沒逐一讀，可能還有契約缺欄。
- `EarningsHoldReason` 的顯示字面、admin 端權限判斷方式沒查。
- glossary 沒有找到訂單、出貨、結帳的用語條目（以關鍵字搜過），本稿字面沿用現有畫面與文案目錄；定稿後是否補進 glossary 一併處理。
