# 決策簡報：付款與券的幣別（B8 2b5a3）

三題：P1「Stripe 轉接處怎麼處理訂單幣別」、P2「平台券（不綁店家）的金額幣別」、P3「一筆付款含多張訂單時的幣別」。

## 前提題

- 被改的程式：payment 模組（契約 9 個金額欄位、DB 5 張表的 9 個金額欄、`internal/charge` 的 port 與 Stripe adapter）、coupon 模組（契約 7 個金額欄位、`coupon_campaigns` 3 個金額欄）。計畫內沒有排定重寫或刪除這兩個模組；步驟 7 只改 coupon 的 MEMBER 投影來源，不動金額欄。
- 會被改到、而且排定刪除的是 legacy 轉接層：`backend/internal/legacy/paymentserver`、`backend/internal/legacy/couponserver` 從還沒搬進單體的 Java order／aftersales 收不帶幣別的字串金額（`paymentserver/server.go:159`、`couponserver/server.go:78-226`），步驟 9 整個刪除。這個排程是 SELF-IMPOSED（我們自己的程式與分段）。返工量：這兩個檔在呼叫模組公開 API 前補上幣別（依訂單的店家，經 seller 公開 API 讀 `stores.currency`），步驟 9 連同整個目錄丟掉；不為它改 Java 或 legacy proto。提前到現在就刪不可行：它的呼叫端（Java 結帳、售後）要到步驟 3–8 才有取代品。
- 唯一與「之後會換掉」有關的是 Stripe adapter：ADR `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`「付款與轉帳的幣別」寫明 Stripe 只示範機制、台灣上線換金流商。這個排程是 REAL（Stripe 不在台灣提供服務，是我們改不了的第三方），但只影響 adapter 一個檔（`backend/internal/modules/payment/internal/charge/stripe.go`）；port、資料模型、契約在換金流商後都留著。所以「幣別進 port 與資料模型」沒有返工；「在 Stripe adapter 裡做跨幣別換算」的部分，換金流商後若新金流商以 TWD 入帳就用不到。
- 既有決定：D16（契約所有金額改 Money、依平台幣別表換算）、D17（幣別在店家層，收款帳戶幣別可不同）、D67（Stripe adapter 以 USD 收付、訂單整數金額照搬成 cent、port 與資料模型不帶幣別）的資料模型部分已失效，Stripe 換算留本題。
- 約束分類：
  - Stripe 測試平台是 US、以 USD 入帳，TWD 收款後轉帳必須是 USD，TWD 轉帳被拒（REAL；ADR 同段，2026-11-23 sandbox 實測）。
  - 平台幣別表只有 TWD（SELF-IMPOSED：D16 自己定的現況，可加幣別）。
  - 「本階段只收台灣賣家」（SELF-IMPOSED：地址 ADR A2 自己的範圍決定；開放外國賣家要另一套 KYC 與 Stripe 帳戶國家，A2 寫明另案）。
  - 系統未上線（REAL，可直接改 schema，不搬資料）。
- 查到的事實：
  - `stripe.go:17` `StripeCurrency = "usd"`，`CreatePayment`（`:93`）與 `CreateTransfer`（`:183`）把訂單整數金額原樣送出：NT$100 在 Stripe 是 US$1.00。
  - Stripe 文件（docs.stripe.com/currencies 的 special cases，2026-12-17 讀取，未在 sandbox 重測）：TWD 只有在撥款（payout）時當零小數位幣別，收款金額是兩位小數的表示法。所以以 TWD 收 NT$100 要送 `amount=10000`，與平台幣別表的「TWD 小數位 0」不同；幣別 ADR 修訂裡「與 Stripe 對 TWD 的處理一致」這句只對撥款成立。
  - Stripe 文件（separate charges and transfers）：轉帳的幣別必須等於該筆收款的 balance transaction 幣別（也就是平台入帳幣別）。
  - 轉帳金額現在等於訂單金額（`payment_orders.amount`），賣家收入 `NetAmount` 由轉帳加總（`charge/earnings.go:103`）；模組內沒有平台抽成，也沒有讀 balance transaction。
  - coupon 的活動 `store_id` 可空：`target_type` 為 `ALL`、`DESIGNATED` 的活動可以不綁店家（平台券）；`MEMBER`、`COMPENSATION` 一定綁店家（`coupon/db/schema.sql:37-39`）。

## P1：Stripe 轉接處怎麼處理訂單幣別

### 業界基準

- 金流商 API 一律是「金額＋幣別」成對，金額的最小單位由金流商自己的表決定（Stripe、Adyen 都各有一張，彼此與 ISO 4217 都有出入）。整合方的做法是在 adapter 內維護「對這家金流商的小數位表」，不拿內部的表直接用。
- 跨幣別市集（買家付的幣別不等於平台入帳幣別）在 Stripe 上的標準做法：以買家幣別收款（presentment），Stripe 換匯入帳；平台讀該筆收款的 balance transaction 拿到入帳幣別的金額與匯率，轉帳以入帳幣別發出；退款以收款幣別退，匯差由平台吸收。帳上同時記兩種幣別的金額。
- 單一幣別市集（買家、平台、賣家同幣別）：不換匯，帳只有一種幣別。台灣本地金流商屬這種。

### 選項

| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A | 照跨幣別市集的標準做法：port 帶幣別；adapter 以訂單幣別收款與退款（用 adapter 自己的 Stripe 小數位表，TWD 是 2）；收款成功後讀 balance transaction，付款列記下入帳幣別與金額；轉帳、撤回、補款以入帳幣別計，多張訂單依金額比例分攤並定捨入規則；賣家收入以入帳幣別呈現或另外換回 | 畫面與 Stripe 一致；是真的多幣別機制。代價：payment 的轉帳、撤回、補款、收入四條路徑與 admin payment 都要有第二種幣別；退款的匯差要有歸屬規則；估計是本步其他工作的 2 倍以上，要再拆兩到三個子步驟 | 上線的金流商以店家幣別入帳時，這套換算從不會在正式環境執行 |
| B（建議） | port 與資料模型帶幣別（payment 6 張表各存 `currency`，受幣別表 CHECK；契約改 Money）。每個 adapter 宣告自己能處理的「訂單幣別→送給金流商的幣別與小數位」對照表，表外幣別回永久錯誤。Stripe adapter 的表只有一列：TWD→`usd`、面額照搬（NT$100→US$100.00，由兩邊小數位換算 ×100）；帳上只有一種幣別（訂單幣別），不讀 balance transaction、不記匯率。ADR 寫明這是 sandbox 的幣別替身 | 契約、資料模型、port 都是最終形狀；換金流商時只換 adapter 與它的對照表。adapter 讀回的金額（收款、退款、轉帳、撤回的快照）用同一張表反向換回訂單單位，除不盡視為金流商資料錯誤。Stripe 端幣別符號與畫面不同（NT$100 對 US$100.00），但面額數字相同，比現在的 US$1.00 好對帳。代價：Stripe 端不是真的 TWD | Stripe 要成為正式環境的金流商（任何真實幣別）時：這時必須做 A |
| C | 同 B，但 Stripe adapter 只接受訂單幣別等於入帳幣別（USD）；幣別表加 USD，示範 Stripe 的店家用 USD；TWD 店家在本機用 fake 金流 | 沒有替身、沒有換匯，兩邊完全一致，是單一幣別市集的業界做法。代價：店家幣別依賣家國別決定（D17），要有 USD 店家就得先開放美國賣家（地址 ADR A2 另案：另一套 KYC 與帳戶國家），範圍遠大於本步；現有 TWD 店家的 Stripe 示範與測試全部改走 fake | 示範要「台灣店家用 Stripe 結帳」時 |
| D | 維持現狀（usd、最小單位照搬，NT$100→US$1.00），只把幣別加到資料模型 | 改動最少 | 幣別表之後加兩位小數的幣別時金額會錯 100 倍；計畫的 mutation「換算忽略小數位要變紅」無法成立 |

### 推翻建議的事實

- Stripe 會在正式環境使用（例如先上線非台灣市場）→ 選 A。
- 作品集要展示的重點是跨幣別結算機制本身 → 選 A。

### 可否反悔

B 之後改 A：只加欄位（付款列的入帳幣別與金額、轉帳列的幣別）與 adapter 邏輯，契約的 Money 形狀不變；上線前改沒有資料搬移。A 改回 B 是刪程式。

### 建議

B。業界基準是 A（跨幣別）或 C（單一幣別）；把 TWD 標成 usd 的替身沒有具名系統這樣做，B 是因 REAL 約束做的調整：Stripe 測試平台在 US、沒有 TWD 入帳，而 Stripe 不在台灣提供服務。B 做到的業界部分是「金額＋幣別」的 port 與 adapter 自有小數位表；沒做的是 A 的跨幣別分攤，它只在入帳幣別不等於訂單幣別時需要，上線的台灣金流商沒有這個情況。C 沒有替身，但要先開放外國賣家。

## P2：平台券的金額幣別

### 業界基準

Stripe Coupon 的 `amount_off` 必帶 `currency`，另有 `currency_options` 讓一張券為每種幣別各存一組金額（docs.stripe.com/api/coupons/object）；Shopify 的固定金額折扣以店家幣別計。共同點：固定金額折扣帶幣別，金額不換算；要跨幣別通用就每種幣別各定金額（選項 C）。百分比折扣不帶幣別，但「折抵上限」與「門檻」是金額，仍帶幣別。

### 選項

| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A（建議） | `coupon_campaigns.currency` 必填、受幣別表 CHECK。綁店家的活動：建立時取店家幣別（經 seller 公開 API），請求的 Money 幣別不符就拒絕。平台券：幣別取自建立請求的 Money（後台填，現在只有 TWD），折抵、上限、門檻三個金額必須同幣別。試算與鎖券時訂單幣別不等於活動幣別就判為不適用，不換算（與 D19 同一原則） | 與 Stripe 的單幣別券、Shopify 同構；一張券只有一種幣別。代價：之後有第二種幣別時，平台要為每種幣別各開活動 | 平台要一張券跨幣別通用時（那要定每種幣別各自的金額，屬另一題） |
| B | 活動不存幣別，套用時當成訂單幣別 | 不加欄位 | 第二種幣別出現時，同一張「折 100」在不同幣別價值不同；違反 D16（金額必帶幣別） |
| C | 平台券每種幣別各存一組金額（一張券多幣別） | 一張券通用，Stripe `currency_options` 的做法 | 現在只有一種幣別，多出來的表沒有使用者；必要條件（第二種幣別）還不成立 |

### 可否反悔

A 之後改 C：把三個金額欄搬到子表，上線前沒有資料搬移。

### 建議

A。依據：C 也是業界做法，但它的必要條件（幣別表有第二種幣別）還不成立；A 之後可以無痛改成 C。

## P3：一筆付款含多張訂單時的幣別

幣別 ADR S4 只定了「一張訂單單一幣別＝店家幣別」。跨店結帳是一筆付款多張訂單（每店一張），店家幣別不同時怎麼辦沒有定。業界基準：Stripe 的 PaymentIntent、Adyen 的 payment 都是一筆付款一種幣別；Etsy 跨店結帳把各店金額換成買家幣別後一次收款（要有換匯）；Shopify 沒有跨店結帳。

| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A（建議） | 一筆付款只有一種幣別；`CreatePayment` 遇到訂單幣別不一致就拒絕。買家端的呈現（不同幣別的店分開結帳）留到幣別表有第二種幣別時設計 | 與金流商的模型一致，與 D19「不跨幣別」同一原則；現在只有 TWD，買家看不到差別 | 第二種幣別上線後還要「一次付款跨幣別」時（要換匯，屬另一題） |
| B | 現在就設計換成買家幣別一次收款 | 買家體驗完整 | 必要條件（第二種幣別）不成立，換匯機制沒有使用者 |

可否反悔：A 之後加換匯是新增，不改既有資料。建議 A。

## P4：金流商手續費與換匯費由誰負擔

事實（`stripe-cross-currency-spike.md`）：轉帳上限是入帳毛額；處理費與換匯費以入帳幣別計、退款時不退。現行轉帳金額是訂單金額減退款（`backend/internal/modules/payment/internal/charge/transfer.go:104`）。業界基準：向賣家或商家收換匯費（Etsy 2.5%、Shopify）。既有決定：平台手續費與對帳報表不做（主計畫 B10）。

| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A（建議） | 平台吸收：轉帳＝賣家應得 × 該筆收款匯率，以入帳毛額為基數 | 與 B10 一致，賣家收入不受手續費影響。偏離業界基準 | 決定收平台手續費時（在轉帳金額計算加費率） |
| B | 轉嫁賣家：以入帳淨額為基數 | 與 Etsy、Shopify 同向 | 沒有費率決定與費用明細，賣家看不懂少掉的錢 |

可否反悔：A 改 B 是加費率與明細，不改既有資料。

## P5：賣家收入用哪種幣別呈現

業界基準：每一列存兩組金額（Shopify `MoneyBag` 的 `shopMoney`、`presentmentMoney`）。

| 選項 | 做法 | 何時是錯的 |
|---|---|---|
| A（建議） | 以店家幣別為主，另外顯示實際轉出的入帳幣別金額 | 無（入帳幣別等於店家幣別時兩者相同） |
| B | 只顯示入帳幣別 | 賣家的定價與訂單都是店家幣別，對不起來 |

## 一併定下（實作細節，有合理預設，不另列題）

- DB CHECK 沿用 2b5a1 的寫法：字面 `CHECK (currency IN ('TWD'))`，測試比對 schema 與 `platform/money` 幣別表一致。
- payment 有金額的 5 張表（`payments`、`payment_orders`、`transfers`、`refunds`、轉帳撤回）各存 `currency`，子表寫入時必須等於付款列的幣別。
- legacy `paymentserver`、`couponserver` 依訂單的店家補幣別（見前提題），步驟 9 刪除。
- 採 P1 的 B 時，計畫 2b5a3 的「Stripe 轉接處以幣別表的小數位換算」改寫成「以 adapter 自己的對照表換算」。
- seller 的 `net_amount`（賣家收入）改 Money，幣別取自 payment。
- 幣別 ADR 修訂裡「TWD 小數位 0（與 Stripe 對 TWD 的處理一致）」改成只指撥款，並註明各金流商的小數位表在 adapter 內。
- 步驟拆成兩個可各自驗收的子步驟：2b5a3a coupon（含 admin coupon、`httpapi/coupon`、legacy `couponserver`、website 的選券與賣家券表單）、2b5a3b payment（含 seller `net_amount`、admin payment、legacy `paymentserver`、website 的結帳與賣家訂單淨額）；各子步驟開工時用計畫 2b5a 的消費端搜尋收窄後列清單。

## 決定

- P1：A（Will 2026-12-17），計畫 D20。建議原為 B。
- P2：A（Will 2026-12-17），計畫 D21。
- P3：A（Will 2026-12-17），計畫 D22。
- P4：A、P5：A（Will 2026-12-17），計畫 D23。入帳事實跟著付款、退款、轉帳各列存，不另建分錄表。
- 未決：退款匯差的歸屬，等 2b5a3c 開工時的隔日退款實測。

審查：一輪獨立審查，findings 8（blocking 2），修 7、交 Will 1（P3 改列決定題）、駁回 0。

P4、P5 與「不建分錄表」：一輪獨立審查，findings 11（blocking 4），採納 11（2 項轉成 P4、P5），駁回 0。
