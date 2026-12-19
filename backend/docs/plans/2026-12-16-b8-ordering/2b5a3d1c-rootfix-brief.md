# 設計決策簡報：2b5a3d1c 審查的 7 個症狀，根因與治本終態（v2，依審查 `2b5a3d1c-rootfix-critique.md` 修訂）

工作目錄 `wt-2b5a3d1c`（base dev `0eac55c8d`，未提交）。證據標記：〔量〕附指令、〔讀〕附檔案:行或 URL、〔推〕推論。

## 建議（先講結論）

7 個症狀歸成 4 個決定，問題都出在決定本身，不是實作的 bug：

1. **賣家收入明細（症狀 1、2、4）**：現行做法偏離基線，有兩處：手續費另外成一列，以及一個 Amount 欄裝兩種幣別。Stripe 的收款 balance transaction 是同一列帶 `amount`、`fee`、`fee_details`、`net`、`currency`。**建議 A3：現在刪掉逐筆清單**（`ListMyEarnings`，以及 `GetMyOrderEarnings` 的 entries），保留訂單層級的「尚未轉入／待收回」。這個金額是從事實表算的，終態不會重寫它（見第 2 節）。
   - 終態 A4：只增不改的分錄表，每列有自己的 ID 和幣別，收款列帶手續費欄。觸發條件是「賣家收入頁排進計畫」。這個觸發是 **SELF-IMPOSED**；不受它限制的話，A4 就現在做，估計約 +500 行、4 個模組。
   - 仍建議延後的理由：現在沒有任何讀者，連對平和 admin 異常頁都不讀分錄〔量〕；A3 保留的部分到時也不會被丟棄。
2. **金額精度（症狀 3）**：分三個概念處理：ISO 4217 小數位、平台記帳小數位（TWD 是 0，平台自己的選擇）、Stripe 表示法小數位。訂單幣別的回音（我們自己送出的金額）照舊嚴格檢查。入帳幣別的金額依它在 Stripe 的表示法換成平台記帳單位，不在讀入時拒絕。
   - 平台帳戶不可能以 TWD 入帳（〔讀〕docs.stripe.com/payouts），所以原本的 S1、S2 與「全平台 TWD 改 2 位」都刪掉。
3. **小數位表與收單清單分開（症狀 7）**：`money` 提供 `BookingExponent`（平台記帳小數位；TWD 0，其餘照 ISO）和 `Accepted`（收單清單）。Stripe adapter 只保留「Stripe 表示法與 ISO 不同」的例外：ISK、UGX 是 ISO 0 位、Stripe 2 位。TWD 換算時差的 100 倍，來自「平台記帳 0 位 vs Stripe／ISO 2 位」，由 `BookingExponent` 與 Stripe 小數位之差算出，不是 Stripe 的例外。
4. **幣別來源與告警（症狀 6、5）**：legacy 路徑改成依店家取幣別，從 2b5a3d2 提前。退款扣額讀不到時，告警比照 R7。

**重切**：2b5a3d1c 保留入帳事實層的主體（約 1800 行）。要重做的有：`fromStripeMinor` 分流、`money` 拆兩個概念、刪清單、legacy 幣別、退款告警。2b5a3d2 縮成「payment 對外金額改 Money ＋ 消費端」。

---

## 1. 前提題：被改的程式有沒有排定重寫、搬走或刪除

| 被改的程式 | 排定的後續步驟 | 返工量 | 分類 |
|---|---|---|---|
| `db/queries/earnings.sql` 的 `SellerListEarnings`、`charge/earnings.go` 的列組裝、seller 的 entries | 對平設計 3.14：分錄表會取代 UNION；2b5a3d2 會改金額形狀 | 3.14 落地時，UNION（`earnings.sql` 的 1–30 行）和列組裝會整段丟掉。這次 diff 裡 earnings 相關的手寫碼約 +59／−26 行，加上 ui-text 生成的約 +40 行〔量：`git -C wt diff 0eac55c8d --numstat -- …earnings… packages/hawkr-ui-text-ts backend/internal/platform/uitext`〕 | **SELF-IMPOSED**：程式是我們的，延後是 R6a 的排程。R6a 延後的理由之一是「欄位在加手續費與兩種幣別時還要改」〔讀：ADR 2026-12-18-payment-order-level-settlement-reconciliation.md:53〕，而 2b5a3d1c 正好就是加這兩樣的那一步，這個理由已經失效 |
| `app/payment_legacy.go:15` 寫死 `TWD` | 步驟 6 改接 ordering〔讀：plan :171〕；2b5a3d2 補店家幣別〔讀：plan :140〕 | 一個常數加一次查詢 | **SELF-IMPOSED**：店家幣別 2b5a1 已經落地〔讀：plan :103〕 |
| payment 對外金額欄位 | 2b5a3d2 改成 Money | 若在明細裡加列，2b5a3d2 要再改一次 | **SELF-IMPOSED**（plan :135 的「不能動」） |
| 入帳事實層（schema、port、adapter、settle、jobs）與 `SellerOrderSettlement` | 沒有排定重寫 | 0 | 不適用 |

結論：症狀 1、2、4 都是在一條自己訂的限制下，對一段即將被取代的 UNION 打的補丁。

## 2. 決定 A：賣家收入明細的模型（症狀 1、2、4）

**業界基線（Stripe）**〔讀：docs.stripe.com/api/balance_transactions/object，2026-12-19 抓取〕
- 每列有 `id`（「Unique identifier for the object」），一個 `currency`，以及 `amount`（「Gross amount of this transaction」）、`fee`（「Fees … paid for this transaction」）、`fee_details`（「Detailed breakdown of fees」）、`net`（「You can calculate the net impact … by `amount` - `fee`」）、`created`、`type`、`source`。
- 收款的處理費和換匯費都在收款那一列的 `fee_details` 裡。spike 量到：`fee_details` = `Stripe processing fees` 39 ＋ `Stripe currency conversion fee` 3〔讀：stripe-cross-currency-spike.md:36〕。
- `type` 另有獨立成列的 `stripe_fee`、`stripe_fx_fee`、`application_fee`、`tax_fee`（同一頁 enum）。這些是帳戶層級的費用，不屬於單筆收款〔推：依 enum 名稱與 balance-transaction-types 頁，未逐條讀〕。所以完整的說法是：收款的費用放在收款那一列，帳戶層級的費用另外成列。
- 失敗是另一筆反向列（`refund_failure`、`transfer_failure`，同一頁 enum）。
- Modern Treasury、Square 的部分已刪：這次沒有抓原文，Stripe 一家就足以支撐這個決定。

**換匯費怎麼處理（A4 的設計要點）**：分攤到訂單的手續費，取收款列的 `fee`（已含 `fee_details` 裡的換匯費），所以換匯費算進賣家負擔（Will 2026-12-18 已決：手續費由賣家負擔〔讀：design 3.9〕）。帳戶層級、獨立成列的 `stripe_fx_fee`、`stripe_fee` 等，對不到單筆收款，也就對不到訂單，不寫進賣家分錄，由平台負擔。現有程式也不讀這些列〔推：adapter 只讀收款與退款的 balance transaction，讀 wt `platform/stripe/payment.go`〕。

**現有機制為什麼存在**：R6a 選即時 UNION，是因為沒有消費端、欄位還會變〔讀：ADR :53〕。FEE 獨立成列，來自對平設計 3.9 的列表〔讀：design 3.9〕。`(id, kind)` 游標是為了補共用 ID 的問題〔讀：plan :134〕。

**A3 保留下來的部分會不會又被重寫**：不會。「尚未轉入／待收回」由 `withOutstanding` 算〔讀：wt `internal/charge/earnings.go:100–134`〕，讀的是 `SellerOrderSettlement`、`OrderPaymentHasUnsettledRefund`、`RefundTotals`、`MovedTotals`，再經 `entitlementOf(...).difference()`。這和對平用的是同一組事實表與算式，不經 UNION。3.14 寫明分錄「不是對平的輸入」，3.9 第 4 點寫明全店合計「從事實表算，不從分錄算」〔讀：design 3.14 開頭、3.9 第 4 點〕。所以 A4 落地時這段不必改。

**分錄表有沒有現成的讀者**：沒有。對平只讀事實表（同上）。`rg -l "earnings|Earnings"` 在 `charge/settle.go`、`charge/anomaly.go`、`db/queries/settle.sql`、`admin/src` 都沒有命中〔量〕。website、admin、packages 只有生成檔命中〔量：`rg -l "EarningsEntry|ListEarnings" website admin packages/*/src --glob '!**/gen/**'` 只命中 ui-text 的 `*.gen.*`；審查者重跑後結論相同〕。

**成本**

| 選項 | 改動量 |
|---|---|
| A3 刪清單 | 刪：`earnings.sql` 的 `SellerListEarnings`（約 30 行）與生成碼；`earnings.go` 的列組裝（135 行中約 90 行，保留 `withOutstanding`）；`earnings_integration_test.go`（318 行中的清單部分）；`httpapi/seller/payment.go` 的兩個 handler 片段；proto 的 `ListMyEarnings`、`EarningsEntry`、`EarningsEntryType`、`GetMyOrderEarningsResponse.entries`；ui-text 的 `EarningsEntryType` 鍵；mutation 裡指向清單的 mutant。〔量：`wc -l`；刪除比例是估計〕 約 5 個目錄、以刪除為主 |
| A4 現在建表 | 依 3.14 的「動到的檔」〔讀：design 3.14〕：新表與 migration、`earnings.sql` 改單表加 2 個查詢、新檔 60–100 行、`create.go`、`movement.go`、`anomaly.go`、`refund.go` 共 9 個寫入點，另加 `settle.go`、入帳事實寫入點（ORDER 列要帶 gross/fee/net）、測試約 300 行、proto、httpapi、ui-text。手改 4 個模組，合計約 +500 行〔推：依 3.14 的估計加上入帳欄〕；3.14 審查的 2 個 blocking 也要先處理〔讀：design :610〕 |

**選項**

| 選項 | 失敗條件 | 可逆性 |
|---|---|---|
| A1 照現況 | 任何讀者加總 `amount` 都會把 TWD 和 USD 加在一起；FEE 列的時間戳沒有定義。現在就成立 | 之後整段丟掉 |
| A2 UNION，每列帶雙幣別，不開 FEE 列 | 退款先成功後失敗時那一列會消失；UNION 繼續累積補丁 | 之後仍要換 |
| **A3（建議）刪清單，保留訂單層級的待補或待收回** | 在 A4 落地前就有讀者需要逐筆明細（賣家頁、admin 排查、客服） | 可逆：未上線、沒有資料。日後建 A4 不需要回補，因為事實表保有全部事實 |
| A4 現在建表 | 沒有讀者時，欄位的正確性只能靠 integration 測試驗證，沒有實際使用來驗證；約 +500 行要維護，但沒有人在用。欄位本身由入帳事實決定（id、currency、amount、fee、net、created、type、source），不靠猜頁面需求 | 可逆；成本如上表 |

**約束帳**

| 約束 | 分類 | 不受這條限制時會怎麼做 |
|---|---|---|
| 2b5a3d1c 不能改契約形狀（plan :135） | SELF-IMPOSED | 照 A3 刪 RPC |
| A4 的觸發是「賣家收入頁排進計畫」（R6a） | SELF-IMPOSED（我們的排程） | 現在建 A4，成本如上 |
| 沒有讀者（量到） | REAL（事實） | 不受「不建」限制時就是 A4；這條事實是讓 A3 勝出的唯一理由 |
| 未上線、沒有資料 | REAL | 延後不需要回補 |

**建議與推翻條件**：建議 A3，終態 A4，觸發條件同 R6a（SELF-IMPOSED：最晚上線前）。下列任一成立就改成現在做 A4：
- Will 要求在 B8 內做賣家收入頁或客服用的逐筆明細；
- admin 異常排查需要逐筆的歷史（現在異常頁讀的是事實表〔量〕）。

## 3. 決定 B：金額表示與精度（症狀 3）

**三個概念**

| 概念 | TWD | USD | ISK、UGX | 來源 |
|---|---|---|---|---|
| ISO 4217 小數位 | 2 | 2 | 0 | ISO 4217〔推：未抓原文；ISK、UGX 的 0 位與 Stripe 的「transitioned to a zero-decimal currency」一致〕 |
| 平台記帳小數位（所有表裡的整數代表什麼） | **0**（`money.go:23–25`；平台自己的選擇，定價只用整數 TWD） | 2（若加入） | 0 | 〔讀〕wt `platform/money/money.go:23–25` |
| Stripe 表示法小數位（API `amount` 的單位） | 2 | 2 | **2**（小數一定是 00） | 〔讀〕docs.stripe.com/currencies「Special cases」 |

Stripe 的「Special cases」原文〔讀，2026-12-19 抓取〕：
- ISK、UGX：「transitioned to a zero-decimal currency, but backward compatibility requires you to represent it as a two-decimal value, where the decimal amount is always `00`」。也就是 Stripe 的表示法與 ISO 不同。
- TWD、HUF：「Stripe treats TWD as a zero-decimal currency for payouts, even though you can charge two-decimal amounts. When you create a manual payout in TWD, you must provide integer amounts that are evenly divisible by 100」。也就是收款時與 ISO 相同（2 位），只有 payout 限定整數。

**事實**
- 平台帳戶不可能以 TWD 入帳。docs.stripe.com/payouts 寫「Taiwan is only available for Connect cross-border payouts accounts」，台灣只出現在跨境撥款的收款國，不在帳戶國家清單或 settlement 表裡（〔讀〕審查者 WebFetch；只讀到頁面前 100k 字元，結論限於讀到的部分）。
- sandbox 的入帳幣別是 USD〔讀：spike :41〕。
- `fromStripeMinor` 對所有金額做 `amount % 10^(stripe−平台) != 0` 就回錯〔讀：wt `charge/stripe.go:58–68`〕。

**根因**：同一個函式處理兩種來源。
- 訂單幣別回音（收款、退款的 TWD 金額）是我們用「平台記帳 0 位 → Stripe 2 位」×100 送出去的值。除不盡就代表不變量被破壞，拒絕是對的。
- 入帳幣別金額（gross、fee、net、退款扣額）是外部事實，不該在讀入時拒絕。入帳幣別只可能是平台帳戶國家的 settlement 幣別（上一點），而且只要平台記帳小數位 ≥ ISO 小數位，換算就是整除或乘法，不會有餘數。所以「拒絕」的分支實際上走不到；但它不該存在，因為一旦觸發，賣家就收不到錢。

**選項**

| 選項 | 失敗條件 | 成本 |
|---|---|---|
| **B1（建議）分流**：回音照舊嚴格檢查；入帳金額以「Stripe 小數位 → `BookingExponent`」換算。入帳幣別的 `BookingExponent` 必須 ≥ ISO 小數位（ISK、UGX 也是：Stripe 2 → 平台 0，小數一定是 00，整除）。若 `BookingExponent` < Stripe 小數位且出現餘數，代表幣別表設定錯：寫 error log 並列入 R7 的同一張清單，不默默捨去 | 平台把某個入帳幣別的記帳小數位設得比 ISO 小（例如把 USD 設成 0）。這是設定錯誤，由 `money` 的單元測試守：入帳幣別的 `BookingExponent` ≥ ISO | 小，只動 adapter 與 money |
| B3 照現況 | 入帳金額出現餘數時，賣家就收不到錢；而且錯誤訊息看不出是設定錯 | 0，但留下一條沒有出口的路徑 |

原本的 B2（全平台 TWD 改 2 位）已刪：它只在 TWD 能當入帳幣別時才有必要，而文件已經排除這種情況。

**補充的問題：台灣賣家的連結帳戶以 TWD 撥款，會不會限制轉帳金額**：不會。
- 平台的轉帳和撤回以入帳幣別（USD）計〔讀：ADR cross-currency S1〕。TWD 的整數限制只在「create a manual payout」時適用〔讀：docs.stripe.com/currencies，上引〕。
- 我們不建立 payout：程式裡沒有建立 payout 的呼叫〔量：`rg -n "Payouts?\.|/v1/payouts|PayoutParams" backend/internal` 只命中讀帳戶狀態的 `client.go:475` 與測試〕。連結帳戶的撥款排程由 Stripe 處理，換匯和零頭留在連結帳戶的餘額裡〔推：依 Stripe 文件對自動撥款的描述，沒有逐字讀 cross-border payouts 頁〕。
- 推翻條件：若之後改成手動撥款（平台代為建立 payout），那一步要把 TWD 撥款金額取整到 100 的倍數。

## 4. 決定 C：小數位表與收單清單分開（症狀 7）

**現有機制**：`money.decimals` 只有 `TWD:0`，`Supported()` 被 catalog `collection.go:241`、procurement `sellerside/input.go:96`、coupon `campaign.go:85` 拿來當收單清單〔量：`rg -n money.Supported`，審查者核對過〕。所以加 USD 就會讓這三處開始接受 USD，adapter 只好自己留一張表〔讀：stripe.go:30–33〕。`Codes`、`Decimals` 沒有非測試的外部呼叫；`CurrencyForRegion` 有 3 處，不受影響〔量，審查者核對〕。

**基線**：「這個幣別記幾位」和「平台收不收這個幣別」是兩件事。Stripe 自己就把「支援的收款幣別」和「Special cases」分開列〔讀：docs.stripe.com/currencies〕。

**建議**：
- `money.BookingExponent(c)`：平台記帳小數位。TWD 0（平台的選擇，寫明理由），其餘照 ISO。範圍是所有可能出現在帳上的幣別，包含入帳幣別 USD。
- `money.Accepted(c)`：收單清單，目前只有 TWD。三個呼叫點改呼叫它。
- Stripe adapter：`stripeExponent(c)` = ISO 小數位，例外只有 ISK、UGX（2）〔讀：Special cases〕。TWD 不是例外，它在 Stripe 是 2 位、和 ISO 一致，換算時的 ×100 來自平台記帳的 0 位。adapter 刪掉自有的整張表。
- 換算一律是 `10^(stripeExponent − BookingExponent)`。TWD 是 10^(2−0) = 100，和現在的 `stripe.go:31`（`isoDecimals: 0, stripeDecimals: 2`）結果相同。差別只在把欄位名從 `isoDecimals` 改成真正的意思，所以 catalog、coupon 等任何 TWD 金額都不會差 100 倍。

**失敗條件**：有模組把 `BookingExponent` 誤當成 ISO 小數位（例如拿去格式化 Money 的 nanos）。守法是 `money` 的單元測試固定 `BookingExponent("TWD") == 0`，並讓 `Money` 的轉換只透過 `money` 套件。可逆、成本小：money 套件加 3 個呼叫點加 adapter〔推〕。「改 money 會碰到其他模組」是 SELF-IMPOSED（改動範圍）。

## 5. 決定 D：幣別的唯一來源與退款逾時告警（症狀 6、5）

- **症狀 6**：唯一來源是店家幣別。legacy 路徑改成依訂單的店家查幣別，就是 2b5a3d2 已排的那件事〔讀：plan :140〕，提前做即可。返工只有一次查詢，步驟 6 刪檔時一起刪。
- **症狀 5**：退款扣額也是入帳事實，R7 的規則〔讀：ADR :58〕照樣適用。同一個 job 加一個條件，以退款被接受的時間起算，不需要新機制。spike F4 量到退款回應時 `bt` 已經在了〔讀：spike :70〕，但 F9 量到退款會轉成失敗〔讀：spike :166〕，所以讀不到的情況仍可能發生，告警要保留。

## 6. 需要 Stripe sandbox 量的事

- 原本的 S1、S2 已刪：docs.stripe.com/payouts 已經回答（第 3 節）。
- **S3**：收款成功後，`balance_transaction` 是否可能仍是 null。量法：在 `charge.succeeded` 事件到達時立刻 retrieve charge，expand `balance_transaction`，連做 10 筆，記下 null 的次數。這決定 R7 告警會不會有實際觸發的情況；不影響其他建議。

## 7. 2b5a3d1c／2b5a3d2 怎麼重切，worktree 怎麼處理

**2b5a3d1c 保留（不用重做）**：`schema.sql` 的入帳欄與 migration、`port.go`、`platform/stripe/payment.go`、`webhook_payment.go`、`charge/settle.go`、`jobs.go`、`service.go`、`create.go`、`attempt.go`、`movement.go`、`refund.go`、`fake.go`、`amount_too_small` 的 ErrorReason 與文字、對平與 R7 的測試、`earnings.go` 的 `withOutstanding` 與 `SellerOrderSettlement`。約占 diff（+1889／−365）中的 1800 行〔量：`git diff 0eac55c8d --shortstat`；扣掉 earnings 相關的部分〕。

**2b5a3d1c 重做**：
1. `charge/stripe.go`：`fromStripeMinor` 分成「回音（嚴格檢查）」與「入帳（依 B1 換算，不拒絕）」；自有表改成 `stripeExponent`（只有 ISK、UGX 例外）加 `money.BookingExponent`。
2. `platform/money`：加 `BookingExponent`、`Accepted`；catalog、coupon、procurement 改呼叫 `Accepted`。
3. 收入明細 A3：刪 `SellerListEarnings`、FEE 分支、`(id, kind)` 游標、`ListMyEarnings`、`EarningsEntry`、`EarningsEntryType`、`GetMyOrderEarningsResponse.entries`；刪 FEE 和 `EarningsEntryType` 的 ui-text 鍵。
4. `payment_legacy.go`：依店家取幣別。
5. R7 告警涵蓋退款扣額。

**刪 RPC 的驗收項（照 2b5a3d1b 的格式，plan :131）**：
- `buf lint`；`buf breaking` 不檢查這個套件〔讀：plan :131〕，所以要逐項列出預期的破壞（刪 RPC `ListMyEarnings`、刪 message `EarningsEntry`、刪 enum `EarningsEntryType`、刪欄位 `GetMyOrderEarningsResponse.entries` 並 `reserved` 欄號與名稱），在 PR 說明裡逐條對照；
- `make connect`、`pnpm --filter @hawkr/api gen:api`、`make uitext` 重新生成後 diff 為空；
- ui-text 的 `check-enum-text`，以及 TS 套件 CI（`ts-packages.yml`、`ui-text-generated-diff.yml`）；
- `rg -n 'EarningsEntry|ListMyEarnings|EARNINGS_ENTRY_TYPE|SellerListEarnings' backend api packages website admin -g '!**/gen/**'` 為零；
- mutation：刪掉「手續費列在分頁邊界被漏掉」，並更新其他清單裡指向 `earnings.sql` 清單查詢的 mutant（`python3 scripts/mutation/run.py --validate mutation/*.json` 全部通過）。新增的 mutant：「入帳換算遇到餘數就拒絕」「TWD 換算用 ISO 2 位而不是平台記帳 0 位」「outstanding 不以事實表計算」都要變紅；
- 模組規格 `backend/docs/modules/payment/charges.md` 刪掉明細段落；計畫的 plan :135「不能動」修訂（要 Will 同意）。

**2b5a3d2**：只剩 payment 對外金額改 Money、seller `net_amount` 與 outstanding 帶幣別、admin、website 結帳。「賣家收入只回一種幣別」這個 mutant 改成「outstanding 丟掉幣別」。

**文件**：R6a 加一條修訂（清單刪除；終態 A4 的要點：每列自己的 ID 與幣別，收款列帶 gross/fee/net，帳戶層級的費用列不進賣家分錄，觸發條件標為 SELF-IMPOSED）；對平設計 3.9 的 FEE 列改成「收款列上的欄位」；3.14 補同樣的內容；跨幣別 ADR S1 把「自有 Stripe 小數位表」改成三個概念的寫法。

## 8. 沒能確認的事

- ISO 4217 的原表沒有抓（ISK、UGX 的 0 位是從 Stripe 文件的措辭推得）。
- docs.stripe.com/payouts 的結論來自審查者的 WebFetch，只讀到頁面前 100k 字元。
- 帳戶層級的 `stripe_fee`、`stripe_fx_fee` 列在什麼時候出現，沒有逐條讀 balance-transaction-types 頁。
- A4 的 +500 行是估計，不是量的。

## 附：審查 7 項的處理

| # | 發現 | 處理 |
|---|---|---|
| 1 | blocking：Exponent 用 ISO 會讓 TWD 差 100 倍 | 拆成三個概念（ISO、平台記帳、Stripe），`BookingExponent("TWD")=0`，換算式寫明（第 3、4 節） |
| 2 | Stripe 例外清單錯 | 照 Special cases 原文改正：ISK、UGX 是表示法不同；TWD、HUF 只有 payout 限定整數（第 3 節） |
| 3 | S1 查文件就能答；漏了 TW 撥款的問題 | 刪 S1、S2、B2，改引 docs.stripe.com/payouts；補「TWD 撥款不限制轉帳」的分析與推翻條件（第 3、6 節） |
| 4 | 手續費另有獨立成列的型別 | 基線改寫，引 enum；寫明收款列的 `fee` 含換匯費，帳戶層級的費用列不進賣家分錄（第 2 節） |
| 5 | A3 vs A4 有錨定 | 量了 outstanding 的來源（事實表，A4 不會重寫它）與讀者（對平、異常頁都不讀）；兩案的成本表；改正 A4 的失敗條件；觸發條件標 SELF-IMPOSED 並寫出不受限制時的做法。重新判斷後仍建議 A3，理由只剩「沒有讀者」這條 REAL 事實（第 2 節） |
| 6 | Modern Treasury、Square 沒有原文 | 刪掉，只留 Stripe 的原文引用（第 2 節） |
| 7 | 刪 RPC 沒有驗收項 | 列出 buf、生成、check-enum-text、rg、mutation 的驗收（第 7 節） |
