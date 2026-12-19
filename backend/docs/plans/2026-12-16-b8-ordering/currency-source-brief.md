# 決策簡報：商品價格的幣別來源（B8 2b5a1）

## 前提題
- 被改的程式：catalog 商品／SKU 價格、cart 金額、seller stores。都不在排定的重寫或刪除範圍內（2b5b 只刪 seller `shipping_fee_settings`）→ 沒有排程造成的返工。
- 相關既有決定：ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` S4「一單一幣別＝店家結算幣別（現只有 TWD）」與修訂（平台幣別表、TWD 小數位 0）；ADR `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md` D67「Stripe adapter 以 USD 收付，訂單整數金額照搬成 cent；port 與資料模型不帶幣別」（`backend/internal/modules/payment/internal/charge/stripe.go:17` `StripeCurrency = "usd"`）。
- 約束分類：只收台灣賣家（REAL，地址 ADR A2）；系統未上線（REAL，可直接改 schema）；Stripe 只示範機制、台灣上線換金流商（REAL，ADR 2026-11-13 D67 理由）→ 幣別來源不綁特定金流商；Stripe 測試平台是 US（REAL，但與本題無關）；「商品不知道自己的幣別」（SELF-IMPOSED，只是現有 schema 沒欄位）。
- 查到的事實：`seller.stores` 沒有國別欄，店址 `region_code` 可空（schema.sql:22、67–70）；身分審核有 `company_region_code`（schema.sql:834）；cart 不存價格（`cart/db/schema.sql` 無金額欄），所以 cart 不需要幣別副本。

## 業界基準
- Shopify：每店一個 store currency，商品以它計價；2024 起賣家可在售出後自行更換，但商品不自動換價、運費要重設、報表受影響（[Changing your store currency](https://help.shopify.com/en/manual/payments/shopify-payments/store-currency/changing-your-store-currency)、[changelog](https://changelog.shopify.com/posts/merchants-can-now-update-their-store-currency-after-achieving-their-first-sale)）。
- Etsy：shop currency 是店內所有 listing 的共同設定；更換時把現有 listing 價格一次換算，14 天內可還原；listing 幣別與收款帳戶幣別不同時收 2.5% 換匯費（[List items in your preferred currency](https://help.etsy.com/hc/articles/360000336747)、[Currency conversion fees](https://help.etsy.com/hc/en-us/articles/360000344668-Currency-Conversion-Fees)）。
- Stripe Connect：connected account 的 `default_currency` 必須是該國支援的幣別，收款從 presentment currency 換成它（[Create an account](https://docs.stripe.com/api/accounts/create)、[Multi-currency settlement](https://docs.stripe.com/connect/multi-currency-settlement)）。
共同點：幣別是賣家層屬性，店內商品共用；更換是「整店換算」的明確操作，不是逐筆價格各自選；listing 幣別與收款幣別可以不同（差額靠換匯）。

## 選項
| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A（建議） | seller `stores.currency TEXT NOT NULL`（CHECK 在幣別表內）。建店時依「賣家國別」查平台幣別表：現在平台只收台灣賣家，國別是平台常數 TW→TWD；外國賣家進駐時改取身分審核的國別。目前不提供更換（只有 TWD）；之後照 Etsy 做「換幣別＋整店換算商品價格」的明確操作（觸發：幣別表多於一個幣別）。catalog 商品／SKU 各存 `currency` 副本，寫入時必須等於店家幣別（不符 `INVALID_ARGUMENT`）；cart 不存。收款帳戶幣別不必等於店家幣別（Etsy、Stripe 都允許，差額換匯），留給 2b5a3 的付款簡報。對外一律 Money | 與 Shopify／Etsy 同構；幣別單一來源；副本讓 Money 自描述、訂單快照直接複製；更換只經整店換算操作，副本隨之一起改，不會分歧；不綁金流商。代價：seller 多一欄、catalog 寫入要讀 seller 公開 API | 一店要以多種幣別各自定價（那是 price list 層，屬另一題） |
| D | 取自收款帳戶的結算幣別（類 Stripe `default_currency`） | 幣別＝實際入帳幣別 | 店家開通收款前就能建商品，此時無幣別；綁金流商，台灣上線換金流商時重做。勝過 A 的條件：賣家銀行所在國常與店家國別不同 |
| B | catalog 不存 currency，讀取時向 seller 取店家幣別組 Money | 無冗餘；但每次讀價格跨模組查詢，訂單快照仍要自己存幣別 | 只在價格讀取很少、下游沒有快照時才對 |
| C | 從請求的 Money 取，商品內一致即可，不加 seller 欄 | 改動最少 | 違反 ADR S4「店家結算幣別」；同店可混幣別，之後一定要補 → 技術債 |

## 一併定下（實作細節，有合理預設，不另列題）
- 收藏篩選 `price_min`／`price_max`：`currency` 可空，CHECK 與兩欄同時有值綁在一起（沒篩價格就沒有幣別）。
- DB CHECK：字面 `CHECK (currency IN ('TWD'))`，單元測試比對 schema 與 `platform/money` 幣別表一致。
- migration：atlas 產生的 `ADD COLUMN ... NOT NULL` 改成先帶 `DEFAULT 'TWD'` 再 `DROP DEFAULT`，同一個 migration。

## 連帶：D67 修訂
D67「port 與資料模型不帶幣別」與 S4 牴觸，A、D 都要在本次修訂 D67：資料模型帶幣別，指向 S4。只有「Stripe adapter 怎麼換算幣別」（現在把 TWD 整數照搬成 USD cent，NT$100 → US$1.00）留到 2b5a3 另出簡報；業界做法是 PaymentIntent 用訂單幣別當 presentment、由金流商換匯。

## 建議
A。依據：Shopify、Etsy 都都把幣別放在賣家層、對外金額帶幣別碼；符合 ADR S4 字面；不留「之後補店家幣別」的債。

審查：一輪獨立審查，findings 8（blocking 1），修 7、駁回 0、nit 1 不改（migration 預設值做法）。
