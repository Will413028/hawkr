# 運費改用賣家自訂的運送設定檔與區域，金額帶幣別

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-17） |
| 領域 | contract |
| 日期 | 2026-12-17 |
| 影響範圍 | seller 運費設定（`seller.shipping_fee_settings`、`SaveMyShippingFee`／`GetMyShippingFee`）、`QuoteStoreShippingFee`；catalog 商品；cart `ShippingFeePreview`；未來的 ordering；procurement 報價金額；所有價格與金額欄位；website 賣家運費設定與購物車 |
| 相關 | 取代 `docs/adr/2026-12-16-international-postal-address-model.md` 的 A5 修訂；延續 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`（賣家自寄、不串物流商）；計畫 `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 2b5 |

## 脈絡

A5（2026-12-16）由平台手寫互斥區 `TW_MAIN`／`TW_ISLANDS`，每店一組處理天數加逐區固定運費。Will 2026-12-17 指出平台目標是國際，不是台灣；A5 每開一國都要平台人工切區、一店只能一組運費、金額沒有幣別。A5 尚無程式，改向只改文件。

約束：
- external：賣家自寄、不串物流商即時運費（fulfillment ADR 2026-11-15）；外國賣家需要各國 KYC 與 Stripe Connect 帳戶國家，本步不做。
- inherited，仍成立：只收台灣賣家（地址 ADR A2），所以現在結算幣別只有 TWD；系統未上線，schema 與契約可直接換。
- inherited，不再成立：「平台只服務台灣」。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **基準：賣家自訂 shipping profile，profile 內的 zone 由國家或行政區組成、同一目的地在一個 profile 只能屬一個 zone、未涵蓋者落到「其他地區」；多個 profile 綁商品；費率型別可擴充**（[Shopify shipping zones](https://help.shopify.com/en/manual/fulfillment/setup/shipping-rates/shipping-zones)：「a country or region can exist in only one shipping zone」；[combined rates](https://help.shopify.com/en/manual/fulfillment/setup/shipping-profiles/combined-shipping-rates)；Etsy shipping profile 的目的地與第一件／每多一件運費） | catalog 商品加 profile 參照；zone 編輯畫面較複雜 | 採用 |
| A5：平台定義互斥區，一店一組設定 | 每開一國平台要切區；同店大小件同價 | 不採用 |
| Amazon MFN 式：平台預切區域，賣家逐區開關定價，profile 綁商品 | 區域仍由平台維護，賣家不能自訂國家群組 | 不採用；平台區域改當可勾選的範本 |

## 決策

- **範圍**：台灣賣家寄全世界買家。外國賣家進駐另案（觸發：第一個外國賣家）。
- **S1 區域**：zone 屬於 profile，成員是 `region_code`，可加 `administrative_area`、`locality` 收窄；同一 profile 內成員不得重疊（存檔驗證），解析取唯一命中，未命中落到「其他地區」zone（有設才寄）。平台提供範本（例：台灣離島＝澎湖、金門、連江三縣與綠島、蘭嶼、琉球三鄉），只是預填資料。
- **S2 設定檔**：一店多個 profile、一個預設；商品指定一個（未指定用預設）。訂單含多個 profile 時各 profile 分別計價後相加。
- **S3 計價**：rate 有型別，現做 `FLAT`（每 profile 一次）與 `PER_ITEM`（第一件＋每多一件）；免運門檻以該 profile 商品小計比較。依重量與物流商運費延後（觸發：串接物流商）。
- **S4 幣別**：所有金額用 `google.type.Money`（含商品價格、運費、門檻、procurement 報價）；一張訂單單一幣別＝店家結算幣別，現在只有 TWD。
- **S5 時效與拒收**：每 zone 有處理天數與運送天數區間；目的地不在任何 zone 時結帳拒絕 `DESTINATION_NOT_SERVED`，購物車預覽 `address_required`／`not_served`。
- **平台抽成不含運費**；跨境關稅由買家到貨自付（DAP），結帳頁明示；運費以含稅金額儲存。
- RFQ（QUOTE 來源）訂單不經運費設定，沿用 A5。

## 理由

賣家自訂 zone 讓開放新國家不需要平台改資料；profile 綁商品解決同店大小件；`PER_ITEM` 不需重量資料就能表達國際件的件數差異；Money 讓幣別在 schema 層就存在，之後收外國賣家不需全面改欄位。代價是 catalog 與上架表單多一欄、賣家設定畫面變複雜（以範本減輕）。

抽成不含運費是 Will 的商業選擇，與 Etsy 不同（[Etsy fees](https://help.etsy.com/hc/en-us/articles/360035902374)：交易費含運費）。

## 預期結果

- 開放新國家只需地址資料（`postaladdr.EnabledRegions`），不需要平台切區。
- 計畫步驟 2b5 拆成：運送設定檔與報價、金額幣別、購物車與畫面。

## 撤銷條件

- 平台改做平台物流或統一運價：回到平台定義區域。
- 外國賣家進駐：重新檢視多幣別訂單與跨幣別免運門檻。

## Followup

- 計畫 `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 2b5 依本 ADR 重寫。

## 修訂：S4 範圍與換算（Will 2026-12-17）

- 範圍：S4 的「所有金額」照字面，指對外契約裡每一個金額欄位（含 payment、coupon、buyer、crm、review、social、admin 的唯讀投影與價格篩選參數），不只計畫原列的四類；做完後契約不留 `int64` 金額。
- 換算：平台維護支援幣別表（`backend/internal/platform/money`），每個幣別定小數位；現在只有 TWD，小數位 0（與 Stripe 對 TWD 撥款的處理一致，不照 ISO 4217 的 2 位；Stripe 對 TWD 收款是兩位小數的表示法，各金流商的小數位表在 payment 的 adapter 內，不引用這張表）。DB 存該幣別最小單位整數加 `currency`；Money 與 DB 互轉依表換算，表外幣別、`nanos` 超出小數位一律拒收（`INVALID_ARGUMENT`）。

## 修訂：幣別來源在店家層（Will 2026-12-17）

- seller `stores.currency` 必填、限平台幣別表內的值，建店時依賣家國別決定（現在只收台灣賣家，為 TWD）。catalog 商品與 SKU 各存幣別副本，寫入時必須等於店家幣別；cart 不存價格，不存副本。
- 換幣別是「整店換算商品價格」的明確操作，幣別表多於一種時才做。收款帳戶幣別可以不同於店家幣別，付款怎麼換算在計畫步驟 2b5a3 另議。
- 業界基準與選項：`backend/docs/plans/2026-12-16-b8-ordering/currency-source-brief.md`。

## 修訂：券活動存一種幣別（Will 2026-12-17）

- `coupon_campaigns.currency` 必填、限平台幣別表內的值。綁店家的活動建立時取店家幣別，請求的金額幣別不符就拒絕；平台券的幣別取自建立請求，折抵、上限、門檻三個金額必須同幣別。試算與鎖券時訂單幣別不等於活動幣別就判為不適用，不換算。
- 業界基準：固定金額折扣帶幣別、金額不換算（Stripe Coupon 的 `amount_off` 必帶 `currency`，docs.stripe.com/api/coupons/object；Shopify 以店家幣別計）。
- 未採：活動不存幣別、套用時當成訂單幣別（同一張「折 100」在不同幣別價值不同）；一張券每種幣別各存一組金額（Stripe `currency_options`；幣別表只有 TWD，必要條件不成立，之後可把三個金額欄搬到子表）。
- 代價：出現第二種幣別時，平台要為每種幣別各開活動。
- 比較：`backend/docs/plans/2026-12-16-b8-ordering/payment-currency-brief.md` P2。
