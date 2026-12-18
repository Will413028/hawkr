# 設計決策簡報：payment 的轉帳、撤回、補差額要不要整個換模型（2b5a3d1 治本版）

起草者沒有參與這項工作。程式讀的是步驟 2b5a3d1 當時未提交的跨幣別實作（文中的「現有 diff」；只存在本機）；文中的「上一份簡報」是同一步驟較早的小修版簡報（未進版控），它的例 1–7 已收在第 3.11 節；Will 2026-12-18 對第 7 節的六題回覆「都照建議」，決定記在 `docs/adr/2026-12-18-payment-order-level-settlement-reconciliation.md`；沒有跑任何測試、沒有呼叫金流 API。每個說法標：**量到**（spike 編號）、**讀程式**（檔案與函式，未執行）、**文件**（網址；「原文」是我方直接讀到原始頁面，「摘要」是抓頁工具摘出的句子，引用進 ADR 前要再核對字面）、**推測**。

用語（第一次出現時的白話解釋）：

- **訂單幣別**：買家付的幣別（TWD）。**入帳幣別**：Stripe 記進平台餘額的幣別（usd）。**入帳金額**：某筆收款或退款在平台餘額上實際增減的 usd。
- **分到的入帳毛額**：一筆付款的入帳毛額依訂單金額比例分給各訂單的那一份。
- **撤回**：把已轉給賣家的錢收回平台。**補差額**：退款已從轉帳扣掉、後來退款失敗時補轉給賣家的那一筆。**預留**：建立退款時先記下「這筆退款要從轉帳收回多少」。
- **來源額度**：以某筆收款為來源還能轉出的金額（Stripe 的限制）。
- **對平**：算出「應該在賣家手上的錢」與「實際已移動的錢」的差，差多少就動多少。
- **移動**：一次對金流商的轉帳或撤回呼叫。

---

## 建議（先講結論）

**換成「以訂單為單位的對平」（候選 1），不採「等退款終局才轉帳」當成機制（候選 2），也不現在自建賣家層級的帳（候選 3）。** 具體是三件事：

1. 退款列只記「買家這一側發生了什麼」（金額、狀態、入帳金額），不再帶任何賣家那一側的欄位。刪掉補差額的 8 個欄、撤回與預留的 6 個欄、`transfer_deducted` 1 個欄（共 15 欄、20 條 CHECK，量到：`schema.sql` 第 200–268 行）。
2. 轉帳表與撤回表合成一張「移動」表，一列等於一次金流商呼叫，只記入帳幣別的金額。轉帳、補差額、撤回是同一種東西，差別只有方向。
3. 每張訂單一個不變量：**賣家在這張訂單的應得＝max(分到的入帳毛額 − 非失敗退款的入帳金額, 0)**。任何事實改變（退款被接受、退款失敗、移動完成、入帳事實到了、人工結案）都觸發同一個函式重算「應得 − 已移動」，正的就轉、負的就撤、零就結束。

D5 的「完成才撥款、進行中售後擋住完成」本來就是候選 2 想要的延後，它留在 ordering 那一層，payment 不再另外做一套等待。

**現有 diff 不要整包先落地。** 把它拆成「入帳事實層」（留，約七成）與「移動層的修補」（丟），先在 dev 的基礎上換移動模型，再把入帳事實層接上去。理由與量到的數字在第 5 節。

**Q2（超過 24 小時讀不到入帳金額）**：維持上一份簡報的方向（發一次告警後繼續低頻重讀、不設終局），但在新模型下多兩件事：轉帳不再靠 job 輪詢等待（入帳事實寫入時直接觸發對平），以及把「卡住」做成訂單列上看得到的狀態，因為 `MoneyAnomaly` 在整個 repo 沒有任何正式訂閱者（第 6 節）。

---

## 0. 起草時收到的假設哪裡對、哪裡不對

| 假設 | 檢驗結果 |
|---|---|
| 根因是「每筆退款向每筆轉帳預留額度」 | **部分對。** 預留是症狀。更上一層的根因是「賣家那一側的錢被存成退款列的屬性」：撤回掛在退款底下、補差額是退款列的欄位，所以每多一種會改變賣家應得的事件，就多一組狀態機與一條路。預留、`transfer_deducted`、兩條退款路、人工結案的重新分配，都是從這裡長出來的（讀程式：`refund.go` `reservableReversal`、`transfer.go` `claimTransfer` 的 `MarkRefundsDeducted`、`anomaly.go` `reassignWaitingReversals`）。 |
| 沒點到的第二個根因 | **移動列同時記兩種幣別。** 轉帳列與撤回列各有訂單幣別與入帳幣別兩組金額，撤回要先走一次 TWD 的分配再走一次 usd 的分配（讀程式：`reversal.go` `startReversals` 的 `free` 與 `sfree`）。上一份簡報的例 5 就是兩本帳各走各的造成的。金流商只認入帳幣別（量到：F3、F5），訂單幣別那一側在移動列上沒有對應的事實。 |
| 例 4 在單一幣別時就會少收 | **對**（讀程式：`reservableReversal` 只把 `DoneTopupCapacity` 算進額度，還在送的補差額不算；`topup.go` `acceptTopup` 只記完成，沒有回頭處理）。這個洞今天就在 dev 上，與跨幣別無關。 |
| 候選 2 可以讓「已扣進轉帳的退款後來失敗」不存在 | **不對。** Stripe 的退款會先成功再失敗：量到 F9（`succeeded` 約 2 分鐘後轉 `failed`）；文件說這種失敗最長可以在入帳日後 30 天才發生（docs.stripe.com/refunds，原文："This process can take up to 30 days from the post date."）。「等到終局」等不到這個，補回去的路一定要留。候選 2 只能消掉「退款還在 `REFUNDING` 時就轉帳」這一種。 |
| 候選 2 是新的選擇 | **大部分已經有了。** D5 讓進行中售後擋住完成，售後結案後完成期限至少再延 3 天（文件：`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D5、D6）。payment 再做一層等待，覆蓋的只剩「售後結案 3 天後退款還沒終局」。 |
| 轉帳後的退款很少，可以當例外處理 | **次數少，但路一定存在**：同一份 ADR 的 Followup 明寫「完成後才發生的退款（晚確認、運送超過 7 天、chargeback）走退款加撤回」。而且撤回在正式環境可能常常失敗，見第 2 節 A3。 |

---

## 1. 前提題

### 1.1 被改的程式有沒有排定重寫、搬走或刪除

- `backend/internal/modules/payment/internal/charge` 沒有排定重寫（文件：`cross-currency-settlement-design.md`「前提題」）。
- Stripe adapter 在台灣上線時換掉（REAL：Stripe 不在台灣提供服務，ADR `2026-12-18-cross-currency-settlement.md` 脈絡段）。這次建議改的是 adapter 之上的那一層，換金流商時留著。
- legacy `paymentserver` 是目前唯一呼叫轉帳與退款的地方（讀程式：`rg 'RequestPaymentTransfer|CreatePaymentRefund' backend/internal`，模組外只有 `internal/legacy/paymentserver/server.go`），步驟 9 刪除。ordering 模組還不存在，新的對外方法沒有第二個消費端要一起改。
- 上一份簡報把「跨幣別只是示範路徑」當成不大改的主要理由。這個理由不成立：例 4 的洞、兩條退款路、人工結案的重新分配都與幣別無關，換成以訂單幣別入帳的金流商後照樣在。

### 1.2 現有機制各自是不是沿用，從零設計會怎麼做

| 機制（在哪裡） | 怎麼來的 | 當初解決什麼 | 從零設計 |
|---|---|---|---|
| 預留：建立退款時算 `reversal_amount`（`refund.go` `reservableReversal`、查詢 `PendingReversalTotal`、`DoneTopupCapacity`） | 單一幣別時期（ADR 2026-11-23） | 同時進來的多筆退款合計不能撤超過轉帳 | 不預留。撤多少在動手那一刻、鎖住付款列之後，用「應得 − 已移動」算；同一張訂單同時只有一筆移動在進行，超收不可能發生。 |
| `transfer_deducted` 旗標（`topups.sql` `MarkRefundsDeducted`、`ClearRefundsDeducted`） | 同上 | 記住「這筆退款已經從轉帳金額扣掉」，之後失敗才知道要補 | 不需要。退款失敗後應得變大，對平自己會補，不必記得當初扣過誰。 |
| 補差額是退款列上的 8 個欄與一套狀態機（`topup.go` 301 行、`topups.sql` 14 支查詢） | 同上 | 退款失敗後把少轉的補回 | 就是一筆轉帳。Stripe 上它本來就是一筆帶來源的轉帳（量到：F9）。 |
| 撤回分段：一筆退款的撤回拆到「原轉帳、各筆補差額」（`reversal.go` `reversalTargets`、`startReversals`，表 `refund_reversals` 的 `seq`、`target_refund_id`） | 補差額加進來之後的延伸 | 一筆轉帳不夠撤時去撤補差額 | 撤回的對象是「這張訂單的某一筆轉帳」，與哪筆退款無關。一次撤一筆，撤完重算，還差就撤下一筆。 |
| 轉帳前、轉帳後的退款走兩條路（`transfer.go` `claimTransfer` 扣掉；`refund.go` `acceptRefund` 之後 `startReversals`） | 結構造成 | — | 一條路：應得的算式不看退款發生在轉帳前還後。 |
| 每張訂單最多一筆有效轉帳（`transfers_active_order` 唯一索引） | 單一幣別時期 | 防止重複撥款 | 防重複靠「同時只有一筆進行中的移動」加「差額為零就不動」。一張訂單可以有多筆轉帳（補回去的那筆就是）。 |
| 全額退款時轉帳列進 `FAILED`（`failedFullyRefunded`）、等進行中退款的特例（`refundsInFlightError`） | 因為轉帳列同時當「撥款請求」與「金流商呼叫」 | — | 撥款請求是訂單列上的一個時間欄；應得為零就沒有移動，不需要一筆失敗的轉帳來表示。 |
| 人工結案轉帳時重新分配等待中的撤回、把 usd 反算回 TWD（`anomaly.go` `reassignWaitingReversals`、`orderShareOf`） | 預留的後果 | 轉帳結果確定後，預留額要重算 | 不存在。結案只是讓那一筆移動有了結果，對平照常重算。 |
| `refund_failed_after_reversal` 交人工（`refund.go` `afterRefundFailed`、`reversal.go` `settleReversal`） | 補差額只處理「轉帳前扣掉」那一種 | — | 與「轉帳前扣掉後失敗」是同一件事：退款失敗，應得變大，補一筆轉帳。來源額度會恢復（量到：F9）。 |
| 轉帳列記應轉與實轉、短少發事件（`settlement_due`、`transferCappedBySource`，本次 diff 新增） | D26 | 來源額度不夠時不讓金流商拒絕 | 短少是「應得 − 已移動」大於零卻動不了，記成訂單列上的狀態；額度回來時自動補。見第 3.6 節。 |
| 轉帳與撤回列上的訂單幣別金額（`transfers.amount`、`reversed_amount`、`refund_reversals.amount`） | 單一幣別時期只有一種金額 | — | 移動列只記入帳幣別。賣家看到的訂單幣別數字由訂單金額與退款金額算，不由移動列算。 |
| 金流商呼叫的收斂做法（先記呼叫時間、結果不明時用冪等鍵查回、查不到才換鍵、查回連續失敗進 `ANOMALY`、人工帶證據結案） | 單一幣別時期 | 呼叫結果不明時不重複動錢 | **保留。** 這是業界做法（Stripe 冪等鍵保留至少 24 小時，docs.stripe.com/api/idempotent_requests 原文）。問題只是它被抄了三份（轉帳、補差額、撤回），合成一份。 |

---

## 2. 業界基線

### 2.1 Stripe 對這個模式（separate charges and transfers）的說法

| 編號 | 內容 | 來源 |
|---|---|---|
| A1 | 退款不影響轉帳；平台自己「減少之後的轉帳」或「撤回轉帳」來對平。兩種並列，沒有排優先 | docs.stripe.com/connect/separate-charges-and-transfers（原文："refunding a charge has no impact on any associated transfers. It's up to your platform to reconcile any amount owed back to it by reducing subsequent transfer amounts or by reversing transfers."） |
| A2 | 撤回可以全額或部分，可以多次，直到撤完 | 同頁；docs.stripe.com/api/transfer_reversals/create（原文） |
| A3 | **撤回要賣家帳戶的可用餘額大於撤回金額，或啟用 connected reserves** | 同頁（原文："It's only possible to reverse a transfer if the connected account's available balance is greater than the reversal amount or has connected reserves enabled."） |
| A4 | Stripe 只在平台願意承擔賣家負餘額時才建議用這個模式 | 同頁（原文） |
| A5 | 退款與爭議款一律從平台餘額扣；平台對 chargeback 負最終責任；要抗辯時等結果出來再撤回 | docs.stripe.com/connect/marketplace/tasks/refunds-disputes（原文） |
| A6 | 賣家帳戶負餘額：Stripe 先從之後的款項抵、在部分國家扣銀行帳戶，並在平台餘額上保留準備金；超過 180 天由平台的準備金補平 | docs.stripe.com/connect/account-balances（原文） |
| A7 | 餘額不夠時「可以撤回而造成負餘額」 | docs.stripe.com/connect/risk-management/best-practices（原文）。**與 A3 字面相反**，哪一個適用於我們的帳戶型態沒有實測，見「沒能確認的事」 |
| A8 | 平台可以為了明確的條件保留款項再轉出，不建議無理由地扣住 | docs.stripe.com/connect/account-balances（原文） |

### 2.2 具名市集：撥款後的退款怎麼處理

| 市集 | 做法 | 來源 |
|---|---|---|
| Etsy | 退款從賣家的 Payment account 餘額扣，不夠就扣賣家留的信用卡 | help.etsy.com/hc/en-us/articles/360002089188（摘要） |
| eBay | 退款從賣家的 Available 與 Processing 款項合計扣，不夠就扣留存的付款方式 | ebay.com/help/selling/getting-paid/handling-payment-disputes?id=4799（摘要；這頁講的是付款爭議，不是一般退款） |
| Shopify Payments | 退款從下一次撥款扣，不夠就從之後的撥款繼續扣到補滿 | help.shopify.com/en/manual/payments/shopify-payments/payouts/refunds（摘要；Shopify 是單一商家的金流，不是多賣家市集） |
| Amazon、Shopee、Mercari | 未核對（Amazon 的賣家說明頁打開後沒有相關內容） | — |

三個核對到的都是「賣家層級的一本餘額，退款是扣項，從之後的撥款抵」。沒有任何一個是「找出當初那一筆撥款去收回」。

### 2.3 具名的帳本與對平設計

| 來源 | 講什麼 | 網址 |
|---|---|---|
| Stripe Ledger | 只增不改的事件紀錄；過渡帳戶在穩定狀態要歸零，沒歸零就是有錢卡在半路 | stripe.dev/blog/ledger-stripe-system-for-tracking-and-validating-money-movement（摘要） |
| Square Books | 只有 insert 沒有 update；寫錯了就再寫一筆更正 | developer.squareup.com/blog/books-an-immutable-double-entry-accounting-database-service/（摘要；它另外存一個隨每次操作更新的現值） |
| Modern Treasury | 存不可變的交易，餘額由交易算；常見錯誤是直接改餘額 | moderntreasury.com/journal/accounting-for-developers-part-i（摘要） |
| Uber LedgerStore | 只增不改；更正的與原本的都留著 | uber.com/us/en/blog/dynamodb-to-docstore-migration/（摘要） |
| Airbnb 兩篇 | 未核對（Medium 回 403） | — |

誠實的邊界：沒有任何一篇原文寫「非同步失敗要記成補償分錄」或「期望狀態對實際狀態的對平迴圈」，這兩句是從上面的原則推出來的（推測）。

### 2.4 基線是哪一種模型

分三層，三層是疊在一起的，不是三選一：

1. **事實不可變、金額由事實算出來**（2.3）。對應到我們：退款列、移動列各自只記自己發生的事，「賣家應得多少」不存在任何列上，每次用事實算。
2. **延後撥款到某個明確條件成立**（A8；D5 已經做了）。
3. **漏網的用賣家層級的餘額抵**（2.2、A6）。在 Stripe Connect 上，這本賣家餘額就是 Stripe 的賣家帳戶餘額，負餘額由 Stripe 抵之後的款項、平台負最終責任（A5、A6）。我們這一層要做對的是「每張訂單該有多少錢在那本餘額裡」。

「逐筆退款去撤回某一筆轉帳」是 Stripe 提供的**動作**，不是任何一家的**記帳模型**。現在的程式把動作當成了模型。候選 1 是第 1 層在訂單這個粒度上的實作；候選 3（自己建賣家層級的帳）是第 3 層，現在由 Stripe 代管。

---

## 3. 建議的終態設計

### 3.1 資料模型

**`payment.refunds`**：留下 `amount`、`currency`、入帳三欄、`status`、冪等與呼叫欄。刪掉第 0 節說的 15 欄與 20 條 CHECK、2 個索引。

**`payment.payment_orders`** 加四欄：

| 欄 | 意思 | 必要條件（為什麼不能沒有） |
|---|---|---|
| `released_at` | ordering 說「這張訂單可以撥款了」的時間 | 撥款請求要在入帳事實還沒到時就記得住（量到：F2，入帳金額在付款成功當下讀不到）。現在是用一筆 `PENDING` 的轉帳列在記，等於拿「金流商呼叫」的列當「請求」用。 |
| `settle_dirty_at` | 有事實變了、還沒對平完 | River 的 job 用完重試次數會被丟棄（讀程式：`maxAttempts = 8`），要有東西讓週期掃描找得到。現在的對應物是 `transfers_pending` 索引加 `PendingTransferIDs`。 |
| `settle_blocked_reason`、`settle_blocked_amount` | 差額不是零卻動不了的原因與金額（正的是該補、負的是該收） | 短少現在只發一個事件，而事件沒有人收（第 6 節，量到）。要是列上的狀態，後台才列得出來。 |

CHECK：`settle_blocked_reason` 與 `settle_blocked_amount` 同時為空或同時有值；三個新欄有值時 `released_at` 不得為空。

**`payment.movements`**（取代 `transfers` 與 `refund_reversals`，連同退款列上的補差額欄）：

| 欄 | 說明 |
|---|---|
| `id`、`payment_order_id` | 複合外鍵帶入帳幣別指向 `payment_orders`（沿用現在的做法） |
| `kind` | `TRANSFER` 或 `REVERSAL` |
| `target_movement_id` | 撤回的對象（哪一筆轉帳）；`CHECK ((kind = 'REVERSAL') = (target_movement_id IS NOT NULL))` |
| `amount`、`currency` | 只有入帳幣別；`CHECK (amount > 0)` |
| `destination_account_id` | 轉帳才有 |
| `status` | `CALLING`、`SUCCEEDED`、`FAILED`、`ANOMALY` |
| `failure_reason` | `CHECK ((status IN ('FAILED','ANOMALY')) = (failure_reason IS NOT NULL))` |
| `idempotency_key`、`called_at`、`external_id`、`lookup_failures` | 與現在三處各有一份的欄相同；`CHECK ((status = 'SUCCEEDED') = (external_id IS NOT NULL))` |

索引：`UNIQUE (payment_order_id) WHERE status IN ('CALLING','ANOMALY')`（同一張訂單同時只有一筆未定的移動，這一條取代預留）、`UNIQUE (kind, external_id)`、給掃描用的 `(updated_at, id) WHERE status = 'CALLING'`。

資料庫表達不了的一條：「撤回合計不超過那筆轉帳」跨列，CHECK 寫不出來。它靠三件事守：在鎖內計算、金流商自己會拒絕（量到：F5）、integration 測試。這句是如實交代，不是另外要加的機制。

不建分錄表（S7 維持）：移動表不是新的表，是把三個地方存的同一種東西合成一張。完整的複式帳本的必要條件（平台收費、多種帳戶、對帳報表）仍不成立。

### 3.2 對平函式（唯一決定動多少錢的地方）

在一個 transaction 裡：

1. 鎖付款列，再鎖訂單列（與現在的 `lockOrder` 同順序）。`released_at` 是空的就清掉 `settle_dirty_at` 結束。
2. 這張訂單有 `CALLING` 或 `ANOMALY` 的移動就結束（它有結果時會再觸發一次）。
3. 需要的事實不齊就結束、記 `settle_blocked_reason`：付款沒有入帳事實；這筆付款底下有非失敗的退款還沒有入帳金額；這張訂單有退款在 `PENDING`（還沒被金流商接受）或 `ANOMALY`。這些事實到的時候會再觸發。
4. 應得＝max(分到的入帳毛額 − 這張訂單非失敗退款的入帳金額, 0)。已移動＝成功的轉帳合計 − 成功的撤回合計。差額＝應得 − 已移動。
5. 差額大於零：來源額度＝付款的入帳毛額 − 整筆付款非失敗退款的入帳金額 − 整筆付款的淨移動（別張訂單進行中或待結案的轉帳算已用，進行中的撤回不算已還）。轉 min(差額, 額度)。轉不滿的部分記進 `settle_blocked_*`（原因 `source_capacity`），金額有變才發一次 `MoneyAnomaly`。
6. 差額小於零：挑這張訂單還有剩餘可撤的轉帳（最早的先），撤 min(−差額, 那筆的剩餘)。一次一筆，完成後重算。
7. 差額等於零：清掉 `settle_blocked_*` 與 `settle_dirty_at`。

第 5、6 步在同一個 transaction 裡 insert 移動列（`called_at` 當下寫入），commit 之後才呼叫金流商。

### 3.3 每種事件怎麼處理

每一列都是「寫事實，同一個 transaction 裡排一個對平 job」，沒有第二種寫法。

| 事件 | 寫什麼 | 觸發對平的範圍 |
|---|---|---|
| ordering 通知可以撥款 | `released_at` | 這張訂單 |
| 讀到付款的入帳事實 | 付款列與各訂單分到的毛額（現有 `recordPaymentSettlement`） | 這筆付款已放行的訂單 |
| 退款被金流商接受（含 `pending`，量到 F8：這時就有入帳金額） | 退款列 | 這張訂單 |
| 退款的入帳金額補讀到 | 退款列 | 這張訂單 |
| 退款失敗（含先成功後失敗） | 退款列 `FAILED` | 這張訂單，加上同一筆付款裡因額度短少卡住的訂單（額度回來了，量到 F9） |
| 移動成功 | 移動列 | 這張訂單；是撤回時再加同一筆付款裡額度短少的訂單（量到 F10） |
| 移動被金流商明確拒絕 | 移動列 `FAILED`；記 `settle_blocked_*`（原因是金流商的拒絕），發一次 `MoneyAnomaly`，**不自動重試** | 無（等人工或下一個事實） |
| 移動查回證明沒有執行 | 移動列 `FAILED` | 這張訂單（重算後會再發一筆新的） |
| 移動結果不明到查回上限 | 移動列 `ANOMALY`，發 `MoneyAnomaly` | 無（擋住這張訂單，等人工） |
| 人工結案 | 移動列進 `SUCCEEDED`（帶金流商物件當證據）或 `FAILED` | 這張訂單 |
| 賣家收款帳戶開通 | 無 | 這家店因帳戶未開通卡住的訂單 |

### 3.4 併發、鎖順序、冪等鍵

- 鎖順序：付款列 → 訂單列 → 移動列 → 退款列。付款列的鎖讓同一筆付款的所有訂單排隊，來源額度是整筆付款共用的（量到：F3），一定要排隊。
- 不需要預留的理由：事實寫入與對平之間可以有新事實進來，那筆移動照舊的金額執行，完成後重算會把差額補上或收回。結果只看最後的事實，不看到達順序。
- 冪等鍵：每一筆移動列一把 UUID，與現在相同；只有「這把鍵的第一次呼叫被明確拒絕、沒有執行」才換鍵。Stripe 的鍵至少保留 24 小時、參數不同會報錯（文件：docs.stripe.com/api/idempotent_requests 原文），所以金額在 insert 當下定死、之後不改。
- 對平 job 以訂單為鍵去重（River 的 unique），同一張訂單不會同時跑兩個。

### 3.5 呼叫結果不明與人工結案

沿用現在的收斂做法，只剩一份：重送期內用同一把鍵重送，過了就用鍵查回，查到就接受，查不到滿一段時間就當沒執行，查回連續失敗進 `ANOMALY`。

人工結案只有一種物件（移動）。結案成功要金流商物件 ID 當證據（現有 `verifyEvidence`），結案後對平重算。**`reassignWaitingReversals` 與 `orderShareOf` 整段不存在**，因為沒有預留要重分。

一個要交代的細節：有人直接在 Stripe 後台撤回過那筆轉帳時，現在的程式在結案時把查到的已撤金額寫進轉帳列。新模型下的對應做法是結案時把查到的撤回各補成一筆 `SUCCEEDED` 的撤回列（帶 Stripe 的撤回 ID）。這需要 adapter 的查回多回傳撤回清單，工作量沒有量。

### 3.6 S5 的額度短少算不算進不變量

**建議算。** 短少就是「應得 − 已移動」大於零而額度不夠，它是訂單列上的狀態，不是一次性的事件。後果有兩個：

- 額度回來時（同一筆付款別張訂單的退款失敗、或別張訂單撤回成功）自動補給這家店。現在是發事件交後台，而後台在不存錢的前提下沒有任何動作可做。
- 之後這張訂單再退款，撤回的是「應得 − 已移動」，不是整筆退款的入帳金額（例 7：撤 330 而不是 335）。賣家本來就少拿 5，照 335 撤會讓他比應得再少 5。

這與 S5 的文字「差額發 `MoneyAnomaly` 交後台」不完全一樣（多了自動補），所以列為要你決定的題目。

### 3.7 退款成功後才失敗

與「轉帳前扣掉、後來失敗」是同一條路：退款列變 `FAILED`，應得變大，對平補一筆轉帳。`refund_failed_after_reversal` 這個交人工的原因刪掉。

沒量到的部分：匯率變動之後才失敗的退款，Stripe 退回的金額是否等於當初扣的（F9 的限制）。不相等時來源額度會差幾分，走 3.6 的短少狀態，不會出錯，只是有一張訂單掛著幾分錢的待補。

### 3.8 爭議款以後怎麼加

加一張事實表（爭議款是付款層級的，金額依比例分給訂單），應得的算式多減一項，webhook 多收一種事件，觸發對平。**不加任何新的移動機制。** 要決定的只有「抗辯中算不算」（Stripe 建議抗辯時等結果再撤回，A5）。在現在的模型裡，爭議款會是第三組掛在別的列底下的撤回狀態機。

### 3.9 賣家收入明細每一列怎麼解釋

移動列沒有訂單幣別的金額之後，明細改成兩種列：

| 列 | 店家幣別（主要） | 入帳幣別（附帶） | 一句話 |
|---|---|---|---|
| 訂單收入 | ＋訂單金額 | ＋分到的入帳毛額 | 這張訂單賣了多少 |
| 退款 | −退款金額 | −這筆退款實際扣的入帳金額 | 退了多少；失敗的退款不列 |
| 小計 | 訂單金額 − 退款 | 應得 | — |
| 實際撥付（每筆移動一列） | 不顯示 | ＋轉帳或 −撤回，加狀態 | 錢實際什麼時候動的 |
| 待補或待收回（有才顯示） | 不顯示 | `settle_blocked_amount` | 還差多少沒動、為什麼 |

符合 S6（店家幣別為主、兩種幣別各自加總）。每一列都對得到一件賣家認得的事；現在的 `TOP_UP` 列要解釋「之前有一筆退款扣過又失敗了」。這會改 `EarningsEntryType`，是契約與畫面的改動，列為要你決定的題目。website 目前沒有任何地方用到收入明細（讀程式：`rg 'EarningsEntry|EARNINGS_ENTRY' website admin` 只有 admin 的異常頁命中別的 enum），消費端只有 `httpapi/seller/payment.go`。

### 3.10 換成以訂單幣別入帳的金流商後剩下什麼

入帳金額等於訂單金額、匯率是 1；分到的毛額等於訂單金額；來源額度那一步永遠不會壓到。對平函式、移動表、收斂做法、明細都原樣留著，明細的兩組數字變成同一個。

要注意的是另一件事：如果新金流商沒有「撤回」、撥款是平台自己匯款，負的差額就全部動不了，那時第 2.4 節的第 3 層（賣家層級的抵扣）要自己做。訂單層級算出來的 `settle_blocked_amount` 正好是那本帳的輸入。這是加上去，不是重做。

### 3.11 上一份簡報的例 1–7 在各做法下的結果

共同設定：訂單 333 TWD，分到的入帳毛額 1005。數字是撤回的入帳金額，括號是賣家最後留在手上的與應得的。例 1–3 的量級取自 F3、F4、F6，其餘匯率是假設；全部是手算，沒有執行。

| 例 | 情境 | 現狀 (a) | 上一份建議的小修 (b＋等待規則) | 候選 1 對平 | 候選 2 等終局（撤回用 b 的規則，保留補差額） |
|---|---|---|---|---|---|
| 1 | 轉 1005 後退 111（扣 335） | 335 | 335 | 335 | 335 |
| 2 | 轉帳後分三次退完（扣 335、335、336） | 335×3 | 335×3 | 335×3（第三次應得為 0，只剩 335 可撤；多的 1 落在平台，S4 已接受） | 335×3 |
| 3 | 轉帳前退 111（扣 335）→ 轉 670 → 再退 222（扣 668；匯率升時 680） | 668（670） | 668（670） | 668（670） | 668（670） |
| 4 | 退款 A 111 進行中 → 轉 670 → A 失敗、補 335 還在送 → 全額退款 B（扣 990） | 660（留 345，應得 15） | 等補差額完成後撤 990（留 15） | 等那筆轉帳有結果後撤 670＋320（留 15） | 轉帳會等 A：A 失敗後轉 1005，B 來撤 990（留 15）。**但 A 若是先成功後失敗（F9 的型態），等不到，退回成 (b) 的行為，仍要等待規則** |
| 5 | 轉帳前全額退（扣 990）→ 轉 15 → 退款失敗、補 990 → 再全額退（扣 1000） | 990（留 15，應得 5） | 1000 | 15＋985＝1000 | 1000 |
| 6 | 同例 4，但補的那筆被金流商拒絕 | 660（留 10，應得 15） | 670（留 0，應得 15；已發告警） | 655（留 15） | 670（留 0，應得 15） |
| 7 | 轉帳被來源額度壓低（應轉 670、實轉 665）→ 退 111（扣 335） | 335（留 330，應得 335） | 335（留 330，應得 335） | 330（留 335） | 335（留 330，應得 335） |

讀法：例 1–3 四種做法一樣。差別全在「同時有兩件事在進行」與「之前有一筆沒成功」的情境：候選 1 每一例最後都等於應得；(b) 靠多加一條等待規則補上例 4，例 6、7 仍與應得不同、交人工；候選 2 只解掉例 4 的其中一種型態。

---

## 4. 各選項什麼時候是錯的、什麼事實會推翻建議、能否反悔、約束帳

### 4.1 選項

| 選項 | 做法 | 什麼條件下是錯的 |
|---|---|---|
| (a) 現狀 | 預留加比例換算 | 與 ADR S4 相反；例 4、5、6、7 都與應得不同 |
| (b) 上一份簡報 | 額度只在入帳幣別算，加「補差額在送時撤回先等」 | 每多一種會改變應得的事件（爭議款、人工在金流商後台動過）就多一條路與一條互等規則；兩條退款路、補差額狀態機、人工結案的重新分配都留著；補差額進 `ANOMALY` 時還要定義「不等」否則卡死 |
| **候選 1（建議）** | 訂單層級對平 | (1) 法規或條款要求每筆撤回對得到某一筆退款時（對策：移動列加一個只供說明的原因欄，不參與計算）；(2) 金流商對每筆移動收費或限次數時，一個事件一筆移動會變貴（要改成批次）；(3) 金流商沒有撤回時，負的差額全部卡住，要加賣家層級的抵扣 |
| 候選 2 | 等這張訂單的退款都到終局才轉帳 | Stripe 的退款可以成功後 30 天內才失敗（文件，見第 0 節），補回去的路刪不掉；賣家在退款 `REFUNDING` 期間拿不到其餘的錢；D5 已經提供了延後 |
| 候選 3 | 自己建賣家層級的帳，定期結算撥款 | 現在就是錯的：這本帳 Stripe 已經在管（A6）；跨訂單合併撥款要用不帶來源的轉帳，那需要平台有可用餘額（量到：F3），而平台不收手續費又不存錢（S3、S5） |

可以組合的：候選 1 加 D5 的延後（已存在），之後再加候選 3 當第二階段。候選 1 加候選 2 沒有必要：對平不在乎退款到達的順序，再等一層只會多一條規則。

### 4.2 約束帳

| 約束 | 類別 | 來源 |
|---|---|---|
| 轉帳要帶來源，額度是整筆付款共用；不帶來源要可用餘額 | REAL | 量到 F3 |
| 撤回以入帳幣別計，上限是該筆轉帳剩餘 | REAL | 量到 F5 |
| 退款的入帳金額由金流商決定，接受時才知道；會先成功後失敗 | REAL | 量到 F8、F9；Stripe 文件 |
| 撤回要賣家帳戶有餘額（或 connected reserves） | REAL（適用範圍未實測） | Stripe 文件 A3、A7 |
| 入帳金額非同步，承諾 1 小時 | REAL | Stripe 文件（docs.stripe.com/payments/payment-intents/asynchronous-capture 原文） |
| 平台不收手續費、不為金流商餘額存錢 | 擁有者已定，可改 | ADR S3、S5 |
| Stripe 只是示範，上線換金流商 | REAL | ADR 脈絡段；但它不是保留現有結構的理由（1.1） |
| 2b5a3d1 已經寫好的 diff（70 個檔，＋2600／−644，另 7 個新檔 1196 行） | SELF-IMPOSED | 量到：`git diff --numstat` |
| 計畫把 2b5a3d1 定成「結算內核」一步、契約留給 2b5a3d2 | SELF-IMPOSED | 計畫第 114–122 行 |
| 與現有欄位、CHECK、五種異常種類一致 | SELF-IMPOSED | 既有程式 |
| 現有 mutation 清單與規格文字 | SELF-IMPOSED | `mutation/b2-*.json` |
| 每步不超過 5 個模組、註解不寫、契約先於實作 | repo 規則 | 根目錄 `AGENTS.md`、本機規則 |

推開基線的 REAL 約束只有一條的效果：Stripe 代管賣家餘額，所以第 3 層不自己做。其餘偏向 (a)、(b) 的理由全是 SELF-IMPOSED。

### 4.3 什麼事實會推翻建議

1. 沙盒實測顯示撤回在賣家餘額不足時一律被拒（A3 適用），而且賣家帳戶是每日自動出金：那麼轉帳後的撤回多數會失敗，賣家層級的抵扣（候選 3 的第二階段）要提前到上線前，計畫「延後」那一條的觸發就成立了。候選 1 仍是它的前置。
2. 選定的台灣金流商不提供「平台轉給賣家再撤回」而是平台自己出金：移動表變成出金指示，對平函式不變，負差額走抵扣。
3. 你其實要賣家明細維持「一筆退款對一筆撤回」的形狀：候選 1 仍可做，但 3.9 要改成在移動列上記原因，明細較難寫。
4. 有我沒讀到的地方依賴「每張訂單只有一筆轉帳」。讀到的消費端只有 legacy `paymentserver`、admin 異常頁、seller 收入。

### 4.4 能否反悔

能。系統未上線，沒有資料要搬。候選 1 改回現狀等於從 git 還原。候選 1 之後加候選 3 是往上加。現在選 (b)、之後才改候選 1，會把 (b) 的修補與它的測試、mutation 再丟一次。

---

## 5. 改動量（量到的與估計的分開）

### 5.1 量到的（`wc -l`、`rg -c`、`git diff --numstat`，起草當時的工作目錄）

**會整檔刪除或被取代**

| 檔 | 行數 | 去向 |
|---|---|---|
| `internal/charge/topup.go` | 301 | 刪 |
| `internal/charge/reversal.go` | 511 | 被移動的單一實作取代 |
| `internal/charge/transfer.go` | 514 | 被移動的單一實作加對平函式取代 |
| `internal/charge/anomaly.go` 的 `resolveTransfer`、`reassignWaitingReversals`、`resolveTopup`、`resolveReversal`、`orderShareOf`、`targetRemaining` | 約 207（第 280–362、417–540 行） | 被一個結案函式取代 |
| `db/queries/topups.sql` | 101 行、14 支查詢 | 刪 |
| `db/queries/reversals.sql` | 165 行、22 支查詢 | 刪 |
| `db/queries/transfers.sql` 裡轉帳與預留相關 | 56 支裡約 26 支 | 刪或改寫 |
| `schema.sql` 的 `transfers`、`refund_reversals` 兩張表 | 第 155–198、276–311 行 | 換成一張 |
| `schema.sql` `refunds` 的撤回與補差額欄 | 15 欄、20 條 CHECK、2 個索引 | 刪 |
| 生成的 `internal/store/{transfers,reversals,topups}.sql.go` | 2300＋817＋607 | 重新生成 |

**會改**：`refund.go`（679 行；拿掉 `reservableReversal`、`reversalFor`、`lockActiveTransfer`、`afterRefundFailed`、`wakeTransfer` 與 `acceptRefund` 裡的四個分支，換成一個觸發）、`jobs.go`（544 行；三種 job 與三段掃描合成一種）、`earnings.go` 與 `earnings.sql`、`admin.sql`、`payment.go`（對外方法 `RequestPaymentTransfer`、`CreatePaymentTransfer`、`ReversePaymentTransfer`、`TopUpPaymentTransfer`、`EnqueueRefundReversal` 五個合成兩個）、`fake.go`（金流商的假實作，port 不變所以改動小）。

**測試**

| 檔 | 測試數／行數 | 去向 |
|---|---|---|
| `topup_integration_test.go` | 11／381 | 情境改寫成對平的測試 |
| `reversal_targets_integration_test.go` | 7／254 | 同上 |
| `refund_recovery_integration_test.go` | 14／593 | 同上 |
| `transfer_integration_test.go` | 13／524 | 同上 |
| `refund_integration_test.go`、`converge_integration_test.go`、`converge_round3_integration_test.go`、`charge_integration_test.go`、`earnings_integration_test.go`、`settlement_integration_test.go` | 19／717、15／521、8／251、25／956、4／142、22／501 | 部分改（命中撤回、補差額字樣的行數依序是 3、41、19、22、13、13） |

**mutation 清單**（`file` 落在會被取代的檔的條目數）：`b2-step3b.json` 35 條裡 29、`b2-step3c-prime.json` 58 條裡 56、`b2-step3c.json` 26 條裡 23（多數在 `refund.go`，建立退款那一半留得住）、`b2-d13.json` 18 條裡 8、`b2-step6-d15.json` 5 條（收入查詢）、`b8-2b5a3d1.json` 16 條裡 12。合計約 110 條要重寫或刪除。

**契約與消費端**：`api/hawkr/payment/v1alpha1/payment.proto` 的 `PaymentReversalStatus`、`PaymentTopupStatus`（各 7 個值）、異常種類 `REVERSAL` 與 `TOPUP`、`EarningsEntryType`；`api/hawkr/admin/payment/v1alpha1/payment.proto` 的 `PaymentReversal` 訊息與退款上的三個欄；文案目錄對應約 20 個鍵；`backend/internal/httpapi/payment/admin.go`、`backend/internal/httpapi/seller/payment.go`；admin 的 `anomalies` 三個檔與兩個測試；website 沒有。

**規格文件**：`backend/docs/modules/payment/charges.md`（38 行）、`refunds.md`（28 行）、兩份 `carryover`、兩份 `AGENTS.md`、ADR S5 與 2026-11-23 的預留決定要修訂。

### 5.2 估計的（沒有寫出來的程式量不到）

新增：移動的單一實作加對平函式約 500–650 行（現在三份合計 1326 行）；新查詢約 18–22 支（現在相關的約 62 支）。這兩個數字是估計，依據是現有三份實作的重複程度。

### 5.3 現有 diff 哪些留得下來

| 部分 | 量到的大小 | 留或丟 |
|---|---|---|
| Stripe adapter 與平台 client：`stripe.go` ＋172、`platform/stripe/payment.go` ＋82、`webhook_payment.go` ＋12、`stripe_settlement_test.go` 242（新）、`stripe_test.go` | — | 留 |
| port 帶幣別、假金流商：`port.go` ＋29、`fake.go` ＋185 | — | 留（假實作裡補差額相關的小部分要看） |
| 入帳事實的讀取與分攤：`settlement.go` 143（新）、`allocate.go` 43 與測試 114（新）、`create.go` ＋20、`payments.sql` ＋28、`sync` 與掃描 | — | 留 |
| schema 裡付款、訂單、退款的入帳欄 | `schema.sql` ＋62 的一部分 | 留 |
| `amount_too_small` 的錯誤原因與文字（`api/`、文字檔、生成物共 9 個檔） | — | 留 |
| 轉帳金額的算式 `planTransfer`、`settlementTermsOf`（`transfer.go` ＋97 的核心） | — | 算式留，搬進對平函式 |
| `settlement_integration_test.go` 501 行、22 個測試 | — | 入帳事實的部分留，轉帳與撤回的斷言要改 |
| 撤回的比例換算與分段（`reversal.go` ＋79）、補差額用入帳金額（`topup.go` ＋5）、結案的反算（`anomaly.go` ＋28）、`refund.go` ＋106 裡與預留有關的部分、`transfers.sql`／`reversals.sql` 為撤回與補差額加的入帳欄、退款列的 3 個入帳撤回欄 | — | 丟 |
| 為配合上面而改的既有 mutation 清單（`b2-step3b` ＋10／−19、`b2-step3c-prime` ＋35／−35 等） | — | 丟 |

### 5.4 先落地再重構，還是直接改成終態

**建議：不整包先落地。** 理由：

1. 要讓現有 diff 過審查，得先把撤回的比例換算改成符合 ADR S4（上一份簡報的 (b)），再補等待規則。這些是寫在馬上要刪的檔案上的程式、測試與約 110 條 mutation，是純粹的丟棄工作。
2. 例 4 的洞今天就在 dev 上，與跨幣別無關。先換模型可以在單一幣別下獨立驗證它修好了，不必同時面對匯率。
3. 換完模型後，入帳事實層只有一個地方要接（對平函式的算式與移動的金額），diff 裡有爭議的那幾段根本不用寫。

代價（不利於這個建議的事實）：現有 diff 要先存成 patch 放一邊，之後入帳事實層有幾個檔（`refund.go`、`schema.sql`、`payments.sql`、`jobs.go`）要手動重新套；重構那一步先以 dev 現在的幣別模型寫，接上入帳事實時對平算式的輸入與測試裡的金額要再改一次。另一條路是直接在現有 diff 上改成終態、不拆步，丟棄工作最少，但單一步會牽動 payment、`platform/stripe`、`api/`、`httpapi`、文字與生成物、admin、legacy 共 7 處，超過每步 5 個模組的規則，也較難審查。

### 5.5 步驟切法

| 步 | 內容 | 牽動 | 可執行的驗收 |
|---|---|---|---|
| R1 移動模型 | dev 基礎上：schema（移動表、訂單列四欄、退款列刪 15 欄）、查詢、對平函式、移動的單一實作、退款流程簡化、結案、job 與掃描；模組對外方法改名；legacy server 與 `httpapi` 的對應 | payment、`httpapi`（payment、seller）、legacy `paymentserver`（3 個） | integration：例 1–7 的單一幣別版各一個，加「先成功後失敗的退款自動補回」「同時兩筆退款」「人工結案後自動續做」；一個以假金流商跑隨機事件序列的測試，靜止後每張訂單「已移動＝應得」或有 `settle_blocked_*`；`rg -n 'topup|transfer_deducted|reversal_amount' backend/internal/modules/payment -g '!db/migrations/*'` 為零；mutation：拿掉「同時只有一筆」的檢查、差額正負號反過來、拿掉來源額度上限、退款失敗不觸發、撤回成功不觸發同付款的其他訂單，都要變紅 |
| R2 契約清理 | proto 刪 `PaymentTopupStatus`、退款上的撤回與補差額欄，異常種類合併，收入明細的列種類（依你對 3.9 的決定）；生成物、文案目錄、admin 異常頁 | `api/`、`packages/hawkr-api-ts`、文案目錄、`httpapi`、admin（5 個） | `buf lint`；admin CI；`check-enum-text`；mutation：異常種類對錯、明細列正負號 |
| R3 入帳事實層 | 從存下來的 patch 接上：adapter、port 幣別、入帳欄、分攤、webhook、同步、`amount_too_small`；對平改用入帳金額；Q2 的處理（第 6 節） | payment、`platform/stripe`、`api/`（錯誤原因）、`httpapi` 文字、生成物（5 個） | 第 3.11 節的表每一例一個 integration，數字照表；`b8-2b5a3d1.json` 留下的條目（小數位、轉帳幣別、分攤合計、額度上限與告警）全部 KILLED；Q2：超過 24 小時仍會重讀、入帳事實寫入後不經輪詢就轉帳 |
| 之後 | 原計畫的 2b5a3d2（金額契約改 Money 與消費端） | 不變 | 不變 |

R1、R2、R3 各自都要在開始時與完成前跑設計審查（全域規則：對既有程式的大改動）。

---

## 6. Q2：超過 24 小時讀不到入帳金額

### 現況（讀程式）

- 付款成功但入帳欄是空的：同步 job 每分鐘延後重排，滿 24 小時發 `MoneyAnomaly` 後停止（`settlement.go` `SettlementWait`）。週期掃描的查詢只撈 24 小時內的列（`payments.sql` `SettlementMissingPaymentIDs` 的 `paid_at > paid_after`），所以過期之後沒有任何東西會再讀它。
- 等它的轉帳：job 每分鐘 snooze（延後重排），沒有期限（`jobs.go` `transferJobResult`）。

### 兩個要確認的事實

- **River 的 snooze 不消耗重試次數**（讀原始碼：`backend/go.mod` 釘 `github.com/riverqueue/river v0.51.2`；module cache 裡 `error.go` 第 30–33 行的說明 "This will not increment the job's Attempt count, meaning that jobs can be repeatedly snoozed without ever being discarded"；`internal/jobexecutor/job_executor.go` 第 453、455 行把 `jobRow.Attempt-1` 寫回；`retry_policy.go` 第 37 行 "Snoozes do not count as attempts"）。所以等待中的轉帳 job 不會因為 snooze 被丟棄。沒有執行驗證，只讀了原始碼。
- **`MoneyAnomaly` 沒有正式的訂閱者**（量到：`rg 'MoneyAnomaly' --hidden` 搜整個 repo，命中 24 個檔，全部是 payment 模組自己、文件與 mutation 清單；`rg 'events\.Subscribe\('` 的非測試結果裡沒有它；唯一的訂閱在測試 `charge_integration_test.go` 第 94 行）。目前看得到的訊號只有同時寫的 error log（`SettlementWait` 的 `Logger.ErrorContext`；ordering 的 N11 也是「告警先寫 error log，機制延後到上線前」）。

### 終態下的處理

| 項目 | 做法 |
|---|---|
| 重讀 | 滿 24 小時發一次告警，之後改成每小時重讀，不設終局；週期掃描的查詢拿掉 24 小時下限、過期的列用較長的閒置間隔。順便補上「24 小時內同步 job 遺失就永遠沒人管」的洞 |
| 等它的轉帳 | 不再有「等待中的轉帳 job」。入帳事實寫入的那個 transaction 直接觸發這筆付款已放行訂單的對平（3.3）。snooze 會不會耗盡的問題在新模型裡不存在 |
| 看得見 | 等事實的訂單 `settle_blocked_reason` 是「入帳事實未到」，後台可以用這個欄列出卡住的訂單，不靠沒有人收的事件 |
| 不做 | 不把任何東西送進 `ANOMALY`（它問的是「金流商有沒有執行這次呼叫」，這裡根本還沒呼叫）；不加手動輸入入帳金額的入口（必要條件是有一筆成功的收款在 Stripe 永遠沒有入帳紀錄，沒有證據） |

依據：Stripe 對這個事件的承諾是 1 小時、webhook 正式環境重送最長 3 天（文件：docs.stripe.com/webhooks 原文 "for up to three days with an exponential back off in live mode"），現在的 24 小時比 Stripe 自己的重送期短；入帳事實是讀 API 拿的，重讀不依賴 webhook。

什麼條件下是錯的：對賣家有撥款期限的承諾（法規或條款）時要有終局；出現第一筆確認永遠沒有入帳紀錄的收款時要有人工入口。

---

## 7. 需要你決定的題目

| # | 題目 | 我的建議 | 會改什麼 |
|---|---|---|---|
| 1 | 移動模型換成訂單層級對平（候選 1），刪掉預留、補差額狀態機、撤回分段 | 換 | 資料模型、payment 的規格、2026-11-23 ADR 的預留決定與本次 ADR 的 S4 文字（「撤回＝該筆退款的入帳金額」改成「撤回＝應得與已移動的差」，一般情境數字相同） |
| 2 | S5 的額度短少算進不變量：額度回來時自動補、之後的撤回以應得為準（例 7 撤 330 而不是 335） | 算 | ADR S5 的文字；短少從「發事件交後台」變成「訂單列上的狀態加自動補」 |
| 3 | 賣家收入明細改成「訂單收入、退款」兩種事實列加「實際撥付」列（3.9），取代現在的 `TRANSFER`／`REVERSAL`／`TOP_UP` | 改 | `EarningsEntryType` 契約與賣家畫面（畫面改動依規則要你同意） |
| 4 | 後台的異常種類從五種（付款、轉帳、退款、撤回、補差額）變成三種（付款、退款、移動），退款列不再顯示撤回與補差額狀態 | 改（題 1 的直接後果，但它動到後台畫面） | admin 契約與異常頁 |
| 5 | 步驟順序：先在 dev 上換模型（R1、R2），現有 diff 存成 patch、入帳事實層之後再接（R3）；不整包先落地 | 照 5.5 | 排程；2b5a3d1 從一步變三步，2b5a3d2 往後 |
| 6 | 撤回被金流商明確拒絕時不自動重試，記成訂單列上的「待收回」並發一次告警 | 同意（自動重試的必要條件是拒絕原因會自己消失，沒有證據） | 行為；與計畫「延後」的墊付與催收流程接在同一個欄位上 |

題 1 不選的話，2、3、4、6 都不成立，回到上一份簡報的 (b)。

---

## 8. 沒能確認的事

1. 沒有跑任何測試：現有 diff 是否通過它自己的測試、例 1–7 在各做法下的數字（全部手算）、新設計的行為都沒有執行過。
2. 5.2 的新增行數與查詢數是估計。
3. Stripe 文件 A3（撤回要賣家帳戶有足夠餘額）與 A7（可以撤成負餘額）字面相反，哪一個適用於沙盒裡這兩個賣家帳戶的型態沒有實測。這決定「轉帳後的撤回在賣家已出金之後會不會常被拒」，也就是 4.3 第 1 點。
4. 匯率上升時的退款、匯率變動後才失敗的退款退回多少：沒有量到（spike「未量到」、F9 的限制）。
5. 一張訂單對同一個賣家帳戶連續發多筆帶來源的轉帳：F9 量到兩筆（670 與 335）成立，更多筆沒有量。跨兩筆轉帳依序撤回：F5 量到同一筆轉帳分次撤，跨筆沒有量。
6. 3.5 的「人工在金流商後台撤回過」要 adapter 查回時多回傳撤回清單，工作量沒有量。
7. 業界基線裡沒核對到的：Amazon、Shopee、Mercari、Mangopay、Airbnb 兩篇。標「摘要」的（Etsy、eBay、Shopify、Stripe Ledger、Square、Modern Treasury、Uber、PayPal、Adyen）是抓頁工具摘出的句子，字面沒有逐字核對。「非同步失敗記成補償」與「對平迴圈」沒有任何一篇原文這樣寫，是推論。
8. ordering 模組還不存在，它實際會在什麼時點呼叫撥款與退款是讀 ADR 與計畫得到的，不是讀程式。
9. River 的結論只讀了原始碼，沒有執行；去重（unique）與 snooze 同時使用時的行為沒有查。
10. 起草時另一個 agent 可能同時在改同一份工作目錄；本文引用的函式名在我讀的當下存在，行號可能已移動。
