# 決策簡報：client 送出金額時的幣別從哪裡來（v3，已處理兩輪獨立審查）

## 給 Will 的摘要

- 推薦：刪掉 client 共用常數 `DEFAULT_CURRENCY`。賣家和營運者輸入的金額，幣別取自擁有它的店家、活動或合輯；買家輸入的金額（價格篩選、採購區間）不帶幣別，由伺服器補，做法同 Shopify。送給 GA4 和搜尋引擎的幣別取自金額本身。
- Q1 買家幣別取自哪裡：(1) 買家或送貨地國別、(2) 顯示偏好。建議 (1)；還不知道國別（未登入、沒有地址）時，用平台層唯一的預設國別常數 TW。
- Q2 第二幣別出現後，跨店價格篩選是：(a) 只比同幣別商品、(b) 換算後跨幣別比。建議 (a)，今天的 SQL 已經是這個形狀。
- Q3 ADR S4「對外金額一律 Money」要不要對「幣別由伺服器決定的買家輸入參數」開例外：B2 開例外（業界做法；採購的 `budget_per_unit` 已是先例）、B1 不開例外，client 把伺服器給的幣別原樣送回。建議 B2。
- Q4 admin 合輯與平台券表單加一個唯讀幣別標籤（只有一個幣別時自動選好），這是版面變動。建議同意。
- 規模（`rg -l` 實測，見 §5）：分 3 步，每步最多 5 個模組；步 1a（catalog 篩選與合輯）、1b（採購）可以平行做。

證據等級：【量】＝本次讀程式或跑指令看到；【證】＝審查已開官方頁核對（附 URL）；【推】＝推論；【查無】＝找不到官方來源，不當作業界事實。

## 0. 名詞

- **送出點**：client 組請求或送資料給外部系統時，自己填幣別的地方。
- **展示幣別（presentment currency）**：買家看到、輸入金額時用的幣別。
- **結算幣別**：訂單計價與收款的幣別；ADR S4 定為店家幣別。
- **context（情境）**：伺服器依買家國別或 session 決定的一組設定，client 只讀不猜。

## 1. 前提題：被改的程式有沒有排定要重寫、搬移或刪除

【量】`rg -n 'DEFAULT_CURRENCY|"TWD"' website admin packages`（排除測試、node_modules、gen），另跑 `rg -n 'minorToMoney\('`：

| # | 檔案:行 | 用途 | 類別 | 後端驗證或資料去向【量】 |
|---|---|---|---|---|
| 1 | `website/lib/catalog/public.ts:92-95` | 跨店價格篩選 | 買家輸入 | `httpapi/catalog/input.go:138-150`；`product/read.go:581`；SQL 用 `p.currency = price_currency` 過濾 |
| 2 | `website/features/procurement-assistant/useProcurementSession.ts:1688-1747` | 採購預期單價區間 | 買家輸入 | `procurement/internal/rfq/price.go:53-56` |
| 3 | `website/features/procurement-rfq-demo/load.ts:93-97` | 同上（demo） | 買家輸入 | 同上 |
| 4 | `admin/src/app/admin/coupons/coupon-management.ts:65-84` | 平台券 | 平台營運 | `coupon/internal/campaign/campaign.go:85` |
| 5 | `admin/src/app/admin/collections/CollectionEditor.tsx:644-649` | 合輯的價格條件 | 平台營運 | 解析同 #1；DB `CHECK (currency = 'TWD')` |
| 6 | `website/features/seller-center/profile/shipping/shippingProfileModel.ts:264` | 運費 | 賣家定價 | `seller/internal/shipprofile/shipprofile.go:269` `Validate(ctx, locked.Currency, in)` |
| 7 | `.../shipping/ShippingProfileEditorClient.tsx:154` | 運費預覽（寫死 `"TWD"`） | 賣家定價 | 不經過後端 |
| 8 | `website/lib/analytics/types.ts:1`、`events.ts`（9 處） | GA4 事件 | 轉送第三方 | Google Analytics |
| 9 | `website/lib/seo/jsonld.ts:114,122` | 結構化資料 | 轉送第三方 | 搜尋引擎 |
| 10 | `website/lib/money/minor-units.ts:10-12` | 顯示守門 | 讀取顯示 | 計畫延後項第 44 行已排定 |
| 11 | `packages/hawkr-api-ts/src/proto/money.ts:8`、`tests/money.test.ts:112` | 常數定義與測試 | — | — |

已經做對的對照組【量】：`website/features/product-editor/model.ts:318-330`、`website/lib/seller/repo.ts:331-333` 取 `GetMyStore` 的 `Store.currency_code`。

**結論**：這些檔都不在排定的重寫或刪除範圍內（【量】在 `docs/`、`backend/docs/` 搜 `rfq-demo` 沒有結果；2b5b 只刪 `shipping_fee_settings`）。延後項第 44、52 行屬顯示端，跟送出點不重疊。所以重工量是 0；「等出現第二幣別再改」是 SELF-IMPOSED。

## 2. 質疑需求：買家的幣別到底是什麼

ADR S4 規定一張訂單一種幣別，等於店家幣別，所以平台**沒有展示幣別**。買家輸入金額時的幣別只能是下面三者之一，目前沒有任何文件定義：(1) 送貨地或買家國別，經平台幣別表查出（D19 在採購已經這樣做，計畫:242）；(2) 顯示偏好（Etsy 的做法，只用在顯示層換算【證】https://help.etsy.com/hc/articles/115015520608 ；平台目前沒有這個功能）；(3) 被比較的對象的幣別。

國別從哪裡來（Q1 的一部分）：已登入且有預設地址時，用地址的國別；未登入或沒有地址時，用平台層唯一的預設國別常數（今天是 TW）。Shopify 沒帶 context 時回店家幣別，是同一類「預設」【證】https://shopify.dev/docs/storefronts/headless/building-with-the-storefront-api/markets/international-pricing 。

再往上問：多幣別時，跨店價格篩選該不該拿一個數字去比所有幣別的商品（Q2）。匯率天天變，換算後再比，篩選結果會跟結帳金額（店家幣別）對不上【推】。業界的避法是一個市場一種幣別（Shopify Markets【證】，同上頁；Amazon 各站一種幣別【查無】）。建議只比同幣別的商品。

## 3. 共通判斷：client 端的「預設幣別」常數

業界基準【證】：Stripe 固定金額的 Coupon 帶 `amount_off` 時 `currency` 必填（https://docs.stripe.com/api/coupons/create ）；Shopify 的幣別由伺服器依 `@inContext(country)` 決定，client 不選（上述 international-pricing 頁）。結論：幣別來自擁有金額的實體或伺服器的 context，client 端不該有全域預設。出現第二幣別時，這個常數會讓請求靜默送錯幣別【推】。

## 4. 逐項決定

### 決定 A：賣家定價（#6、#7）

- 業界基準：運費以店家幣別計（Shopify 單店模型【證】，同上頁）。
- 為什麼會有現在的寫法：2b5b 漏改；商品編輯器、賣家券已經讀店家幣別。
- A1（建議）：讀 `GetMyStore.currency_code`，缺值就丟 `MoneyError`；#7 用同一個值。失敗條件：一間店要用多種幣別定價（price list 層，ADR 已列為另一題）。A2 維持常數：店家幣別不是 TWD 時，後端 `locked.Currency` 會拒絕所有運費。
- 推翻建議的事實：沒有（後端已經用店家幣別驗證）。改回來的代價：極小。
- 約束帳：只收台灣賣家，REAL（ADR `2026-12-16-international-postal-address-model.md` A2，Will 已決）。

### 決定 B：買家輸入（#1、#2、#3）

- **業界基準**【證】：Shopify 價格篩選 `price:{min, max}` 沒有幣別欄位，幣別由 context 決定（https://shopify.dev/docs/storefronts/headless/building-with-the-storefront-api/products-collections/filter-products ；「依 context 幣別解讀」是從範例推出來的，頁面沒有明寫）。
- **為什麼會有現在的寫法**：ADR S4 修訂要求對外每個金額都用 `google.type.Money`（`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md:34,61`），client 只好自己猜一個幣別。**內部已有先例**【量】：採購的 `budget_per_unit` 不由 client 以 Money 送入，伺服器補上送貨地幣別（`backend/docs/modules/procurement.md:97`、`slots/slots.go:156`，存進 `request_revisions.currency`），所以 S4 字面上已經有例外。D19 也明寫「不由 client 自帶」（計畫:242）。
- **選項**：
  - **B2（建議，即業界基準）**：S4 的範圍改為「幣別由伺服器 context 決定的買家輸入參數不用 Money」；請求帶該幣別最小單位的整數，伺服器補幣別。
    - **回應怎麼告訴 client 幣別（現在就做）**：`ListProductsResponse`、`SearchProductsResponse` 加 OUTPUT_ONLY 的 `price_filter_currency_code`（伺服器用來解讀篩選的幣別，不論有沒有篩選都回）；採購的需求讀取回應加 OUTPUT_ONLY 的 `buyer_currency_code`（取 `model.BuyerCurrency()`，與 `request_revisions.currency` 同一個來源），區間輸入框在第一次預覽之前就能用。輸入框的小數位依這個幣別查 `currencyDecimals`。
    - 失敗條件：買家需要在同一個請求裡指定跟 context 不同的幣別（業界沒看到這種需求）。
  - **B1**：維持 Money，client 把伺服器給的幣別（同樣是上述兩個欄位）原樣送回，伺服器比對。失敗條件：多一個比對步驟只為了驗伺服器自己給的值，client 拿到舊值就會被拒；它偏離業界的唯一理由是 S4。
  - B3：維持常數。失敗條件：出現第二幣別時靜默送錯。
- **國別的單一來源**：catalog 和 procurement 共用平台層的 `money.DefaultBuyerRegion = "TW"`（取代 `procurement/internal/model/currency.go:5` 的 `DeliveryRegion`），不讓兩邊各寫一個常數。採購不做送貨國別欄位【量】：`delivery_city` 是 AI 對話收集的自由文字（`procurement/db/schema.sql:32`），補國別欄約要 15–20 檔。這是 SELF-IMPOSED 的分期，觸發條件寫在 §5；B2 讓這件事對 client 不可見，到時只改伺服器。
- 推翻建議的事實：Will 維持 S4 的字面，就改走 B1（回應欄位一樣要加）；Q2 選「換算後跨幣別比」，就要另出換算索引的簡報。
- 改回來的代價：上線前不受相容性約束；從 B2 改回 B1 只要把欄位型別改回 Money。
- **約束帳**：
  - ADR S4「一律 Money」：SELF-IMPOSED（我們自己的 ADR，`budget_per_unit` 已經是例外）。
  - 只收台灣賣家：REAL（ADR A2）。
  - 事實，不算約束：幣別表只有 TWD（`platform/money/money.go:33-39`）；採購沒有國別資料（`schema.sql:32`）。

### 決定 C：平台營運（#4、#5）

- 業界基準【證】：Stripe Coupon 由建立者明確指定 `currency`（coupons/create 頁）。
- 為什麼會有現在的寫法：ADR 修訂規定平台券的幣別取自建立請求，後端也照做；但表單沒有幣別欄，就用常數填。
- **C1（建議）**：伺服器提供可用幣別清單（`money.Accepted`）。合輯和平台券表單加一個幣別欄，只有一個值時自動選好、顯示成唯讀標籤。
  - 合輯是營運者擁有的金額，不是買家 context：建議合輯的價格條件改成獨立的 message，帶 Money，不再跟買家的 `ProductFilter` 共用型別（B2 之後兩者語意不同）。
  - 失敗條件：一張券要支援多種幣別（Stripe 的 `currency_options`，ADR 已列為不採）。
- C3：平台記帳幣別，由伺服器回 `platform_currency_code`，不讓營運者選。失敗條件：要只針對某個市場的訂單發券；而且要修訂 ADR。
- C2：維持常數。失敗條件：出現第二幣別時，營運者建不了非 TWD 的活動。
- 約束帳：「平台券的幣別取自建立請求」，REAL（Will 已決）。合輯 `CHECK (currency = 'TWD')`，SELF-IMPOSED。
- 注意：加幣別標籤屬於版面變動，需要 Will 同意（Q4）。

### 決定 D：轉送第三方的幣別（#8、#9）

- 基準【推】：GA4 的 `currency` 和 schema.org 的 `priceCurrency` 都應該等於金額本身的幣別。
- D1（建議）：JSON-LD 從商品的 Money 取幣別；GA4 事件的 item 帶幣別；刪掉 `CURRENCY`。失敗條件：一個事件裡有多種幣別（跨店購物車）。到時按幣別拆成多個事件。
- 約束帳：沒有 REAL 約束；目前寫死屬於 SELF-IMPOSED。

## 5. 規模、拆步與觸發

**可重跑的指令與命中數**【量，2026-12-20 dev】（含測試檔；不含生成檔）：

| 範圍 | 指令 | 命中 |
|---|---|---|
| B2 catalog 後端 | `rg -l 'GetPriceMin\|GetPriceMax\|PriceCurrency\|priceCurrency\(' backend/internal --glob '!**/gen/**'` | 10（含 `products.sql.go` 生成檔 1、測試 4） |
| B2 catalog 前端 | `rg -l 'priceMin:\|priceMax:' website admin --glob '!node_modules' --glob '!**/gen/**'` | 11（website 10、admin 1；其中測試 6） |
| B2 採購後端 | `rg -l 'GetBuyerRequestedRange\|checkRange\|BuyerCurrency\(\)' backend/internal --glob '!**/gen/**'` | 11（測試 4） |
| B2 採購前端 | `rg -l 'buyerRequestedRange' website/features website/lib --glob '!node_modules' \| rg -v test` | 6 |
| 模組規格與 ADR | `rg -l -i 'price_min\|BuyerRequestedRange' backend/docs/modules docs/adr` | 3（`catalog.md`、`procurement.md`、`2026-09-18-rfq-snapshot-hash-preimage.md`；hash 原像存的是 DB 整數，【推】不受影響，要核對）＋ADR S4 修訂 1 |
| mutation 清單 | `rg -l -i 'price_min\|PriceMin\|BuyerCurrency\|checkRange\|DEFAULT_CURRENCY' mutation` | 3（`b8-2b5a1.json`、`b8-2b5a2.json`：要改寫 B2 後會過期的 mutant；`b8-2b5a3a.json:286-304`：有 3 個 mutant 寫死 `DEFAULT_CURRENCY` 字串，C1 會讓它們過期）＋新清單 3（每步 1 份） |
| A、D、常數 | `rg -l 'DEFAULT_CURRENCY\|"TWD"' website/features/seller-center/profile/shipping packages/hawkr-api-ts/src packages/hawkr-api-ts/tests website/lib/money`；`rg -l '\bCURRENCY\b\|priceCurrency' website/lib website/features website/app --glob '!node_modules'` | 7；4（含 `ProductPurchaseBox.tsx`） |
| C admin | `rg -l 'DEFAULT_CURRENCY\|thresholdAmount' admin/src` | 4 |

**拆步**（逐步列模組，上限 5）：

- **步 1a：catalog 篩選與合輯**。模組：api（`catalog`、`admin/catalog` proto）、catalog、httpapi/catalog、website（market 篩選）、admin（合輯）＝5。內容：B2 篩選參數與 `price_filter_currency_code`、合輯價格條件獨立成帶 Money 的 message、合輯幣別標籤、`money.DefaultBuyerRegion`、規格 `catalog.md`、ADR S4 修訂、mutation 清單。檔數約 25–30（上表 catalog 兩列加 proto、規格、ADR、mutation）。相依：Q1、Q2、Q3、Q4（合輯的幣別標籤）。
- **步 1b：採購區間**（目錄跟 1a 不重疊，可平行；`money.DefaultBuyerRegion` 由 1a 新增，誰先 commit 就由誰加）。模組：api（procurement proto）、procurement、httpapi/buyerprocurement、website（procurement）＝4。內容：B2 區間、`buyer_currency_code`、刪 `DeliveryRegion`、規格 `procurement.md`、改寫 `b8-2b5a2.json`。檔數約 20（上表採購兩列加 proto、規格、mutation）。相依：Q3。
- **步 2：擁有者幣別與第三方**。模組：api（admin coupon 加可用幣別讀取）、httpapi/admin coupon（後端讀 `money.Accepted`，**有後端改動**，更正 v2 說的「coupon 不動」）、admin（券表單）、website（運費、GA4、JSON-LD）、`@hawkr/api`（刪常數）＝5。檔數約 18（A 7＋D 4＋C 4＋proto、handler、mutation）。相依：1a、1b 都 commit（刪常數前，#1–#3、#5 不能再引用它）；Q4（券的幣別標籤）。

**觸發**（每項都是 SELF-IMPOSED 的分期，附觸發條件）：

- `money.DefaultBuyerRegion`（catalog 和採購共用）改成讀買家地址或送貨國別：Q1 的來源能拿到非台灣的值時，也就是平台開放非台灣送貨地或非台灣買家帳號時。
- 採購送貨國別欄位：採購開放非台灣送貨地時。
- 跨店篩選換算索引：Q2 選 (b)，而且有店家採用第二幣別時。
- `minor-units.ts` 顯示守門：延後項第 44 行。

## 審查處理

| 輪 | # | 等級 | 處理 | 說明 |
|---|---|---|---|---|
| 1 | F1 | should | 修 | Shopify 篩選標【證】；B2 改為建議；S4 標 SELF-IMPOSED；引用 D19 |
| 1 | F2 | blocking | 修 | 盤點採購國別缺口，改由伺服器保留常數並寫觸發；拆步 |
| 1 | F3 | should | 修 | 補列 #8、#9 與決定 D |
| 1 | F4 | nit | 修 | 改成【量】`shipprofile.go:269` |
| 1 | F5 | should | 修 | 證據等級改為【證】或【查無】，附審查給的 URL |
| 1 | F6 | should | 修 | 新增 §2 的 Q1、Q2 |
| 1 | F7 | nit | 修 | 增列 C3；UI 同意改放在注意事項 |
| 1 | F8 | nit | 修 | 「幣別表只有 TWD」改為事實 |
| 2 | N1 | should | 修 | 約束帳每條只有一個分類；採購沒有國別改列為事實；分期的分類只寫在 B 的「國別的單一來源」段 |
| 2 | N2 | should | 修 | catalog 與採購共用 `money.DefaultBuyerRegion`（取代 `currency.go:5`），列入觸發 |
| 2 | N3 | should | 修 | 明定 B2 的回應欄位：篩選回應的 `price_filter_currency_code`、採購讀取的 `buyer_currency_code`，現在就做 |
| 2 | N4 | nit | 修 | 引用 `budget_per_unit` 先例（`procurement.md:97`、`slots.go:156`） |
| 2 | N5 | should | 修 | §5 附 8 組可重跑的 `rg -l` 指令與命中數，含規格、ADR、mutation 清單 |
| 2 | N6 | should | 修 | 拆成 1a（5 個模組）、1b（4 個）、2（5 個），逐步列出模組；更正 coupon 有後端改動；UI 同意的對象改成合輯標籤（1a）與券標籤（2） |
| 2 | N7 | nit | 修 | Q1 補「未登入或沒有地址時」的預設國別來源 |
