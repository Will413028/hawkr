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

**Q2（超過 24 小時讀不到入帳金額）**：維持上一份簡報的方向（寫一次 error log 後繼續低頻重讀、不設終局），但在新模型下多兩件事：轉帳不再靠 job 輪詢等待（入帳事實寫入時直接觸發對平），以及把「卡住」做成訂單列上看得到的狀態，因為 `MoneyAnomaly` 在整個 repo 沒有任何正式訂閱者（第 6 節）。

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
| 金流商呼叫的收斂做法（先記呼叫時間、結果不明時用冪等鍵查回、查不到才換鍵、查回連續失敗進 `ANOMALY`、人工帶證據結案） | 單一幣別時期 | 呼叫結果不明時不重複動錢 | **保留。** 這是業界做法（Stripe 冪等鍵保留至少 24 小時，docs.stripe.com/api/idempotent_requests 原文）。問題只是它被抄了三份（轉帳、補差額、撤回），合成一份。其中「可重試的拒絕就換鍵、不限期重試」那一支不保留，見 3.4 的結果對照表。 |
| 撥款請求在前置條件不成立時同步拒絕、由呼叫端重試（`transfer.go` `transferTerms`：付款未入帳、賣家帳戶未開通、已全額退款回 `FailedPrecondition`） | 單一幣別時期 | 呼叫端馬上知道轉不了 | 請求先記在訂單列（`released_at`），條件成立時自己補。必要條件：跨幣別時入帳事實晚到（量到：F2），請求一定要先記得住。連帶新增一條路：賣家帳戶開通時要重排這家店卡住的訂單。接線：帳戶同步已在寫入的 transaction 內發 `PayoutAccountChanged`（讀程式：`backend/internal/modules/payment/AGENTS.md` 第 34 行），payment 根套件在 `internal/app/payment.go` 訂閱它，同一個 transaction 內把這家店 `settle_blocked_reason = 'account_inactive'` 的訂單排進對平佇列；`internal/account` 與 `internal/charge` 仍互不 import。索引 `payment_orders (store_id) WHERE settle_blocked_reason = 'account_inactive'`。訂單完成時帳戶還沒開通會不會發生沒有證據（賣家上架前是否必須開通沒有查）；帳戶之後被停用是另一種會走到這裡的情況。 |
| River job 加週期掃描兩層：每種搬錢呼叫一種 job（`jobs.UniqueByArgs`）加一段掃描（`jobs.go`） | 單一幣別時期 | job 用完重試被丟棄後有人撿 | 對平改用 repo 已有的 `internal/platform/workqueue`（列上的待辦、租約、處理中被碰到就重排），送出移動才用 River job。理由與規則見 3.4。 |
| `MoneyAnomaly` 事件（`convergence.go` `publishAnomaly`、`publishOrderAnomaly`） | 單一幣別時期 | 通知有錢卡住 | **刪除**（Will 2026-12-18 決定卡住的訂單不再發；其餘發送點依同一個判斷刪，理由見 3.12）。每個原本發事件的地方保留或補上 error 結構化 log（計畫 N11）。 |
| 以付款列的鎖讓同一筆付款的所有訂單排隊（`convergence.go` `lockOrder`） | 單一幣別時期 | 同一筆付款的寫入不交錯 | 保留。必要條件是來源額度整筆付款共用（量到：F3），在 第二步 才成立；第一步 單一幣別時鎖訂單列就夠，但鎖順序先定成終態，第二步 不必改每一個寫入點。 |
| 轉帳列上的收款帳戶快照 `destination_account_id` | 單一幣別時期 | 記下錢實際轉去哪個帳戶 | 保留在 `TRANSFER` 的移動列。帳戶對應之後可以被刪除或換掉（`DeleteAccountMapping`），事後要查得到；撤回以原轉帳的外部 ID 為對象，不需要這一欄。 |

「從零設計」一欄除了標明量到或文件的地方，都是起草者依第 2 節的基線推出來的（推測）。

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

**`payment.payment_orders`** 加三欄：

| 欄 | 意思 | 必要條件（為什麼不能沒有） |
|---|---|---|
| `released_at` | ordering 說「這張訂單可以撥款了」的時間 | 撥款請求要在入帳事實還沒到時就記得住（量到：F2，入帳金額在付款成功當下讀不到）。現在是用一筆 `PENDING` 的轉帳列在記，等於拿「金流商呼叫」的列當「請求」用。 |
| `settle_blocked_reason` | 這張訂單現在為什麼沒有在動錢。只存原因，不存金額 | 短少現在只發一個事件，而事件沒有人收（第 6 節，量到）。要是列上可查的狀態，才列得出卡住的訂單，不必對每張已放行的訂單重算一次。 |

| `settle_blocked_at` | `settle_blocked_reason` 從空的或別的值變成現在這個值的時間 | 後台清單要列「等事實超過 24 小時」的訂單，也要依卡住的先後排序與分頁（3.12）；沒有這個時間就分不出剛開始等的與等很久的。 |

`settle_blocked_reason` 的值與性質：

| 值 | 意思 | 性質 | 哪一步開始有 |
|---|---|---|---|
| `facts_pending` | 在等事實：入帳金額還沒到（3.2 第 3 步），或該收回的部分在等退款被金流商接受（3.2 第 7 步） | 鏡像：每次對平重算後覆寫 | 等退款被接受：第一步；等入帳金額：第二步 |
| `account_inactive` | 賣家收款帳戶未開通 | 鏡像 | 第一步 |
| `source_capacity` | 來源額度不夠，轉不滿 | 鏡像 | 第二步 |
| `provider_refused` | 金流商明確拒絕了上一筆移動 | **黏住**：對平不會自己清掉，只照 3.4 的解除規則清 | 第一步 |

CHECK：值在上表之內；`settle_blocked_reason` 與 `settle_blocked_at` 同時為空或同時有值；有值時 `released_at` 不得為空。索引 `(settle_blocked_at, id) WHERE settle_blocked_reason IS NOT NULL`（後台清單用，3.12）。

為什麼不存金額（審查 F3）：金額是「應得 − 已移動」，由事實算得出來。存成欄位有兩個問題：事實不齊時根本算不出來（原本的 CHECK 卻要求有值）；有進行中的移動時對平直接結束、不會更新它，事實一變它就是舊的。找過非存不可的必要條件，三個用途都不成立：賣家明細的「待補或待收回」在讀取時由同一張訂單的事實算（3.9，一次只讀一張訂單或一頁）；告警去重改用「原因有沒有變」；之後賣家層級抵扣的輸入（3.10）也是讀取時算。要對卡住的金額排序或加總時才需要存，現在沒有這個讀取。

**`payment.settle_queue`**（對平的待辦，`internal/platform/workqueue` 的儲存；取代原稿的 `settle_dirty_at` 欄）：

| 欄 | 說明 |
|---|---|
| `payment_order_id` | 主鍵 |
| `seq` | 每次有事實改變就加 1；`CHECK (seq >= 1)` |
| `due_at` | 最早什麼時候處理 |
| `claimed_until`、`claim_token` | 租約 |
| `attempts`、`last_error`、`failed_at` | 對平本身出錯（資料庫錯誤）時的退避與停止；`CHECK (attempts >= 0)` |

索引 `(due_at) WHERE failed_at IS NULL`。形狀與 `review.rating_recompute_queue`、catalog 的補貨佇列相同（讀程式：`backend/internal/modules/review/db/schema.sql`、`backend/internal/modules/review/db/queries/rating_queue.sql`）。必要條件與規則見 3.4。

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
| `send_count` | 這一列送出過幾次；每次送出前在短 transaction 裡加 1；`CHECK (send_count >= 0)`。必要條件：只有第一次送出收到的拒絕才能當成「沒有執行」（重送收到的拒絕可能蓋掉前一次不明的結果）。現在靠 `firstCall` 比對「呼叫前 `called_at` 是空的」，新模型的 `called_at` 在 insert 當下就寫入，那個判斷不能照用 |

索引：`UNIQUE (payment_order_id) WHERE status IN ('CALLING','ANOMALY')`（同一張訂單同時只有一筆未定的移動，這一條取代預留）、`UNIQUE (kind, external_id)`、給掃描用的 `(updated_at, id) WHERE status = 'CALLING'`。

資料庫表達不了的一條：「撤回合計不超過那筆轉帳」跨列，CHECK 寫不出來。它靠三件事守：在鎖內計算、金流商自己會拒絕（量到：F5）、integration 測試。這句是如實交代，不是另外要加的機制。

不建分錄表（S7 維持）：移動表不是新的表，是把三個地方存的同一種東西合成一張。完整的複式帳本的必要條件（平台收費、多種帳戶、對帳報表）仍不成立。

### 3.2 對平函式（唯一決定動多少錢的地方）

在一個 transaction 裡：

1. 鎖付款列，再鎖訂單列（與現在的 `lockOrder` 同順序）。`released_at` 是空的就結束。
2. 這張訂單有 `CALLING` 或 `ANOMALY` 的移動就結束（它有結果時會再把這張訂單排進佇列）。
3. 金額算不出來才等（Will 2026-12-18，審查 F7）：付款沒有入帳事實，或這筆付款底下有非失敗的退款還沒有入帳金額，就記 `facts_pending` 結束，事實到的時候會再排進佇列。退款的狀態本身不擋：還沒被金流商接受（`PENDING`）或結果不明（`ANOMALY`）的退款，只要金額已知就照第 4 步先扣、其餘照轉。單一幣別下退款的金額在建立時就知道，這一步永遠不會等；跨幣別下退款的入帳金額要金流商接受後才有（量到：F8），沒有入帳金額的才等。
4. 算兩個應得：
   - **保守應得**＝max(分到的入帳毛額 − 這張訂單所有非失敗退款的入帳金額, 0)。非失敗包含 `PENDING`、`REFUNDING`、`SUCCEEDED`、`ANOMALY`。
   - **已確認應得**＝max(分到的入帳毛額 − 這張訂單已被金流商接受的退款（`REFUNDING`、`SUCCEEDED`）的入帳金額, 0)。
   - 已移動＝成功的轉帳合計 − 成功的撤回合計。保守應得一定不大於已確認應得，所以下面兩種情況不會同時成立。
   - 已移動小於保守應得：差額＝保守應得 − 已移動（正的，要轉）。
   - 已移動大於已確認應得：差額＝已確認應得 − 已移動（負的，要撤）。
   - 介於兩者之間：差額為零，但有退款還沒被接受；記 `facts_pending` 結束，等退款被接受或失敗。

   為什麼撤回只看已被接受的退款：ADR `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`「退款先退買家、再向賣家收回」（D69）已定「provider 接受退款時才建立撤回」，理由是不能在買家還沒拿到退款前就向賣家收回。F7 的決定講的是「先扣、其餘照轉」，兩者合起來就是：還沒被接受的退款只會讓這次轉得少，不會觸發撤回。之後退款確定失敗，保守應得變大，對平自動補轉。
5. `settle_blocked_reason` 是 `provider_refused` 時，先照 3.4 的解除規則判斷：不該解除就結束，不發移動。
6. 差額大於零：賣家帳戶未開通就記 `account_inactive` 結束。來源額度＝付款的入帳毛額 − 整筆付款非失敗退款的入帳金額 − 整筆付款的淨移動（別張訂單進行中或待結案的轉帳算已用，進行中的撤回不算已還）。轉 min(差額, 額度)。轉不滿就記 `source_capacity`，原因從別的值變成它時寫一次 error log。
7. 差額小於零（依第 4 步，只會來自已被接受的退款）：挑這張訂單還有剩餘可撤的轉帳（最早的先），撤 min(−差額, 那筆的剩餘)。一次一筆，完成後重算。
8. 差額等於零：清掉 `settle_blocked_reason`。

第 6、7 步在同一個 transaction 裡 insert 移動列（`called_at` 當下寫入）並排一個「送出移動」的 River job，commit 之後才由那個 job 呼叫金流商（單體規則 5）。對平函式本身不呼叫金流商。

佇列那一列什麼時候清掉不在這個函式裡決定，見 3.4。

### 3.3 每種事件怎麼處理

每一列都是「寫事實，同一個 transaction 裡把訂單排進對平佇列（`settle_queue` 的 `seq` 加 1）」，沒有第二種寫法。這張表不發任何事件；需要人看的情況寫 error log，並由後台清單讀列上的狀態（3.12）。

| 事件 | 寫什麼 | 觸發對平的範圍 |
|---|---|---|
| ordering 通知可以撥款 | `released_at` | 這張訂單 |
| 讀到付款的入帳事實 | 付款列與各訂單分到的毛額（現有 `recordPaymentSettlement`） | 這筆付款已放行的訂單 |
| 退款建立（還沒送到金流商，`PENDING`） | 退款列 | 這張訂單（F7：金額已知時保守應得馬上變小，之後的轉帳要少轉） |
| 退款被金流商接受（含 `pending`，量到 F8：這時就有入帳金額） | 退款列 | 這張訂單（這時才可能觸發撤回） |
| 退款結果不明進 `ANOMALY` | 退款列 | 無（金額仍算在保守應得裡；人工結案成失敗時走「退款失敗」那一列） |
| 退款的入帳金額補讀到 | 退款列 | 這張訂單 |
| 退款失敗（含先成功後失敗） | 退款列 `FAILED` | 這張訂單，加上同一筆付款裡因額度短少卡住的訂單（額度回來了，量到 F9） |
| 移動成功 | 移動列 | 這張訂單；是撤回時再加同一筆付款裡額度短少的訂單（量到 F10） |
| 移動被金流商明確拒絕（第一次送出就收到永久性的拒絕；分界見 3.4 的結果對照表） | 移動列 `FAILED`；同一個 transaction 記 `settle_blocked_reason = 'provider_refused'`，寫一次 error log，**不自動重試** | 這張訂單（對平在第 5 步停住，不發移動） |
| 移動被限流（429） | 移動列 `FAILED`（原因 `throttled`），不記卡住 | 這張訂單，`due_at` 往後延（退避） |
| 移動查回證明沒有執行 | 移動列 `FAILED` | 這張訂單（重算後會再發一筆新的） |
| 後台「重新嘗試」 | 清掉 `provider_refused` | 這張訂單 |
| 移動結果不明到查回上限 | 移動列 `ANOMALY`，寫 error log（後台異常監控本來就讀列的狀態） | 無（擋住這張訂單，等人工） |
| 人工結案 | 移動列進 `SUCCEEDED`（帶金流商物件當證據）或 `FAILED` | 這張訂單 |
| 賣家收款帳戶開通 | 無 | 這家店因帳戶未開通卡住的訂單 |

### 3.4 併發、鎖順序、冪等鍵

- 鎖順序：付款列 → 訂單列 → 移動列 → 退款列。付款列的鎖讓同一筆付款的所有訂單排隊，來源額度是整筆付款共用的（量到：F3），一定要排隊。
- 不需要預留的理由：事實寫入與對平之間可以有新事實進來，那筆移動照舊的金額執行，完成後重算會把差額補上或收回。結果只看最後的事實，不看到達順序。
- 冪等鍵：每一筆移動列一把 UUID，一列一把、**不換鍵**。要用新鍵就是新的一列，由對平函式決定發不發。Stripe 的鍵至少保留 24 小時、參數不同會報錯（文件：docs.stripe.com/api/idempotent_requests 原文），所以金額在 insert 當下定死、之後不改。

**金流商每一種結果落到哪裡（審查 F1；R5 的落地）**

現在的分類（讀程式：`internal/charge/stripe.go` `classifyMoney`、`convergence.go` `classifyCall`）把 429 與 `balance_insufficient` 都歸成「可重試的拒絕」，處理是換新鍵、不限期重試。這與 R5 相反，新模型不沿用。移動的呼叫改用自己的分類；退款與建立付款的分類不在這次範圍，照舊。

| 金流商的結果 | 是不是 R5 說的「明確拒絕」 | 移動列 | 鍵 | 對平會不會再發 | 誰在什麼事件解除 |
|---|---|---|---|---|---|
| 成功 | — | `SUCCEEDED` | — | 重算；還有差額就發下一筆 | — |
| 結果不明：逾時、網路錯誤、5xx、401／403（金鑰或權限壞了） | 不是 | 留在 `CALLING` | 同一把鍵重送；過了重送期改用鍵查回 | 不會（這張訂單有未定的移動，3.2 第 2 步） | 查到就接受；查不到滿最短等待就 `FAILED`（原因 `not_found`），對平重發新的一列；查回連續失敗到上限進 `ANOMALY`，等人工結案 |
| 暫時性拒絕：429 限流，而且是這一列第一次送出（`send_count = 1`） | 不是（原因會自己消失，金流商沒有執行） | `FAILED`（原因 `throttled`） | 這一列結束；重發是新的一列新的鍵 | 會，延後再發：佇列的 `due_at` 依這張訂單連續 `throttled` 的列數退避（1 分鐘起、每次加倍、上限 1 小時） | 自動。連續 8 列都是 `throttled` 就改記 `provider_refused` 停手 |
| 永久拒絕：其他 4xx，而且是第一次送出 | 是 | `FAILED`（原因帶金流商的錯誤碼） | 不換鍵、不重送 | 不會：`settle_blocked_reason = 'provider_refused'`，對平在第 5 步停住 | 見下方解除規則 |
| 餘額或額度不足（`balance_insufficient`），轉帳 | 是 | 同上一列 | 同上 | 不會 | 同上。來源額度已先壓過（3.2 第 6 步），但量到（spike F13）收款的款項變成可用之後，帶來源的轉帳還要平台餘額夠；平台吸收手續費又沒有其他收入時會走到這裡，不是程式缺陷。不自動重試：平台餘額不會因為等待而回來，靠後台「重新嘗試」。手續費由誰負擔（跨幣別 ADR S3）已交 Will 決定，結果會改第二步「應得」的基數 |
| 賣家可用餘額不足時的撤回 | — | `SUCCEEDED` | — | 重算 | 不需要。量到（spike F14）：賣家可用餘額是 0 時撤回成功，賣家帳戶變成負餘額；負餘額由金流商照 A6 處理、損失由平台負責。範圍：賣家還有待入帳款項、合計仍是正的；合計也是負的沒有量，那時若被拒，會落到「其他永久拒絕」那一列 |
| 重送（`send_count > 1`）時收到任何拒絕 | 不下結論 | 留在 `CALLING` | 改用鍵查回 | 不會 | 同「結果不明」。理由：前一次送出的結果不明，這次的拒絕不能證明前一次沒有執行 |

「明確拒絕」的分界一句話：**第一次送出就收到、而且原因不會自己消失的拒絕**。429 與結果不明都不算，可以重試；重試的形式不同（結果不明是同一列同一把鍵，429 是新的一列）。

`provider_refused` 的解除規則（只有這三種，對平函式不會因為「又跑了一次」就重發）：

1. **事實讓那一筆不再需要**：對平算出現在的差額後，與這張訂單最近一筆被拒的移動比：方向相反、差額為零、或同方向但需要的金額比被拒的那筆小，就清掉原因照常往下做；同方向而且金額不小於被拒的那筆，維持停手。被拒的移動列一直留著，所以這個比較不需要另外存金額。
2. **後台「重新嘗試」**：一支有稽核的後台寫入 RPC，清掉原因並把訂單排進佇列。它是 R5「等人工」的入口，沒有它就沒有人能解除。與清單一起在第一步做（Will 2026-12-18，審查 F4），契約與畫面見 3.12。
3. **賣家帳戶重新開通**（只對轉帳被拒、錯誤碼屬於收款帳戶狀態的情況）：併進 `PayoutAccountChanged` 的那條路，一起排進佇列。哪些錯誤碼算這一類，第一步 實作時從金流商的錯誤碼列出來；列不出來就不做這一條，只留前兩種。

被拒之後佇列那一列正常清掉（對平成功跑完、結論是「停手」），週期掃描不會再撿到它。

**對平用哪一個佇列（審查 F2）**

用 repo 已有的 `backend/internal/platform/workqueue`，不用 River 的唯一 job，也不自建 `settle_dirty_at`。

- River 唯一 job 不成立的原因（讀程式：`backend/internal/platform/jobs/unique.go` `UnfinishedStates` 含 `running`）：對平 job 執行中進來的新事實，排 job 會被當成重複略過；對平在移動成功後要再觸發同一張訂單，也會被自己擋掉。漏掉的只能等週期掃描。
- `workqueue` 已經有需要的性質（讀程式：`workqueue.go` `settle`、`rearm`；`rating_queue.sql`）：待辦是一列，帶 `seq`；處理前認領並記下當時的 `seq`；處理完的 `Finish` 是「`seq` 與認領時相同才刪掉這一列」，刪不到就 `Rearm`（過 `RerunDelay` 再跑一次）。catalog 的補貨與 review 的評分重算都是這個用法。

設定與清除規則：

| 動作 | 規則 |
|---|---|
| 設定 | 3.3 每一種事件在寫事實的同一個 transaction 裡 upsert `settle_queue`：`seq = seq + 1`、`due_at` 取較早的、`failed_at` 清空、`attempts` 在原本已停止時歸零（與 `RequestRatingRecompute` 同形） |
| 認領 | 週期的 River job 每 30 秒 `Drain` 一次（與 catalog、review 相同的間隔），`FOR UPDATE SKIP LOCKED` 加租約，同一張訂單不會同時被兩個 worker 處理 |
| 處理 | 3.2 的對平函式，連同 `Finish` 在同一個 transaction 裡（`workqueue` 的 `Tx`）；只寫資料庫 |
| 清除 | `Finish`：`DELETE … WHERE seq = 認領時的 seq AND claim_token = 這次的租約`。刪到就結束 |
| 處理中被碰到 | `Finish` 刪到 0 列，`Rearm`，下一輪再跑 |
| 對平本身出錯 | `Fail`：退避後重試，到 `MaxAttempts` 記 `failed_at` 並寫 log；之後任何新事實會把它重新打開 |

「事實在對平執行中到達」不會遺失的理由：新事實的 transaction 一定把 `seq` 加 1。它如果在對平讀取之前 commit，對平讀得到它；如果在之後 commit，`Finish` 的條件 `seq = 認領時的 seq` 不成立，這一列留著重跑。兩種情況都不會出現「事實進來了、待辦卻被清掉」。第一種情況會多跑一次，結果是差額為零、不動錢。這個性質已有測試守著（`TestFinishThatTouchesNoRowRearmsAfterTheRerunDelayKeepingAttempts`），第一步 再加一個 payment 自己的 integration：對平進行到一半時寫入一筆退款，最後差額仍為零。

兩種工作分開：

- **對平**（`workqueue`，鍵是訂單）：只算、只寫資料庫、只 insert 移動列。
- **送出移動**（River job，鍵是移動列的 ID，`UniqueByArgs`）：呼叫金流商、重送、查回、寫結果，寫結果的 transaction 把訂單排回對平佇列。它的觸發只有「移動列建立」與「掃描 `CALLING` 太久的列」，沒有執行中還要再觸發的情況，`running` 算重複在這裡是對的。

代價：事實寫入到開始動錢最長多等一個掃描間隔（30 秒）；一張訂單要連續兩筆移動時每筆之間也是。訂單本來就等了 7 天以上，沒有為了縮短它另外加「寫事實時順便叫醒」的機制（必要條件是 30 秒的延遲有人在意，沒有證據）。

### 3.5 呼叫結果不明與人工結案

沿用現在的收斂做法，只剩一份：重送期內用同一把鍵重送，過了就用鍵查回，查到就接受，查不到滿一段時間就當沒執行，查回連續失敗進 `ANOMALY`。

人工結案只有一種物件（移動）。結案成功要金流商物件 ID 當證據（現有 `verifyEvidence`），結案後對平重算。**`reassignWaitingReversals` 與 `orderShareOf` 整段不存在**，因為沒有預留要重分。

**有人直接在金流商後台撤回過那筆轉帳（審查 F9）：做，歸 第一步。**

- 現在的處理（讀程式：`port.go` `TransferSnapshot.ReversedAmount`；`anomaly.go` `resolveTransfer` 把查到的已撤金額寫進轉帳列）只有一個合計金額。新模型的撤回是一列一筆、成功的列必須有外部 ID（3.1 的 CHECK），合計金額寫不進去。
- 必要條件：有人會在金流商後台直接撤回。沒有發生過的紀錄；舊實作把它當成會發生。不做的後果是具體的：結案成功後「已移動」比金流商上的實際多，對平會少補，或去撤一筆其實已經撤掉的錢而被拒、卡在 `provider_refused`。所以不是「不做也沒事」。
- port 的改動：加 `ListReversals(ctx, externalTransferID) ([]ReversalSnapshot, error)`（Stripe 有列出一筆轉帳所有撤回的 API）。結案成功時 `verifyEvidence` 呼叫它，把本系統沒有紀錄的撤回各補成一筆 `SUCCEEDED` 的 `REVERSAL` 列（帶外部 ID），並核對清單合計等於 `ReversedAmount`，不相等就拒絕結案。
- 範圍：第一步 多動 `backend/internal/platform/stripe`（client 加一支讀取）、Stripe adapter、假金流商。第一步 牽動變成 4 個模組，仍在 5 個以內。5.1 原本寫的「port 不變」因此不成立，已改。
- 沒有做的部分要說清楚：這只在人工結案那一刻對齊。平常有人在後台撤回、而那筆轉帳不在 `ANOMALY`，本系統不會知道；那要靠對帳，B10 已定不做。

### 3.6 S5 的額度短少算不算進不變量

**建議算。** 短少就是「應得 − 已移動」大於零而額度不夠，它是訂單列上的狀態，不是一次性的事件。後果有兩個：

- 額度回來時（同一筆付款別張訂單的退款失敗、或別張訂單撤回成功）自動補給這家店。現在是發事件交後台，而後台在不存錢的前提下沒有任何動作可做。
- 之後這張訂單再退款，撤回的是「應得 − 已移動」，不是整筆退款的入帳金額（例 7：撤 330 而不是 335）。賣家本來就少拿 5，照 335 撤會讓他比應得再少 5。

這與 S5 的文字「差額發 `MoneyAnomaly` 交後台」不同：多了自動補，而且不再發事件，改由後台清單讀列上的狀態（Will 2026-12-18，第 7 節題 2 與 F4）。S5 的文字要跟著修訂。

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
| 待補或待收回（有才顯示） | 不顯示 | 讀取時算的「應得 − 已移動」；事實不齊時只顯示原因 | 還差多少沒動、為什麼（`settle_blocked_reason`） |

列種類的契約名稱與去向見 3.13。畫面用字依用語表：移動的兩種叫「轉帳」與「收回」，不用「撥付」「撥款」（用語表的「撥款」專指金流商把賣家帳戶餘額匯到銀行）。符合 S6（店家幣別為主、兩種幣別各自加總）。每一列都對得到一件賣家認得的事；現在的 `TOP_UP` 列要解釋「之前有一筆退款扣過又失敗了」。這會改 `EarningsEntryType`，是契約與畫面的改動，列為要你決定的題目。website 目前沒有任何地方用到收入明細（讀程式：`rg 'EarningsEntry|EARNINGS_ENTRY' website admin` 只有 admin 的異常頁命中別的 enum），消費端只有 `httpapi/seller/payment.go`。

### 3.10 換成以訂單幣別入帳的金流商後剩下什麼

入帳金額等於訂單金額、匯率是 1；分到的毛額等於訂單金額；來源額度那一步永遠不會壓到。對平函式、移動表、收斂做法、明細都原樣留著，明細的兩組數字變成同一個。

要注意的是另一件事：如果新金流商沒有「撤回」、撥款是平台自己匯款，負的差額就全部動不了，那時第 2.4 節的第 3 層（賣家層級的抵扣）要自己做。訂單層級算出來的「應得 − 已移動」正好是那本帳的輸入。這是加上去，不是重做。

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


F7 決定後的核對（Will 2026-12-18）：七個例子的數字都不用改。例 4「退款 A 進行中就轉 670」正是「金額已知就先扣、其餘照轉」；例子裡觸發撤回的退款都是已被金流商接受的，符合 3.2 第 4 步「撤回只看已被接受的退款」。表裡沒有涵蓋「還沒被接受的退款遇到已轉出的訂單」，那種情況不動錢、等接受，列在第一步的 integration。

### 3.12 後台「待補／待收回的訂單」清單與「重新嘗試」（Will 2026-12-18，審查 F4）

放在後台既有的「異常監控」頁，與付款、退款、移動三個異常清單並列。歸第一步。

**`MoneyAnomaly` 整個刪除，判斷如下**

- Will 已決定：額度短少、金流商拒絕、等事實超過 24 小時這三種不再發事件，只留 error log，由這張清單讀列上的狀態。
- 其餘的發送點是「移動、退款、付款進 `ANOMALY`」與「金流商其實執行了、列卻已經不在等待狀態」。事件的必要條件是有訂閱者要在同一個 transaction 裡做事，或有通知管道要靠它送出。兩者都不成立：整個 repo 沒有正式訂閱者（第 6 節，量到）；後台異常監控本來就是用列表查詢讀 `ANOMALY` 的列（讀程式：`ListPayments`、`ListPaymentTransfers`、`ListPaymentRefunds` 的狀態篩選與 `anomaly_only`）；告警在計畫 N11 定的是先寫 error 結構化 log，機制延後到上線前。所以這些也刪。
- 刪掉之後唯一沒有列狀態可讀的是「金流商其實執行了、列卻已經被記成沒執行」（查回判定查無之後才收到成功，或人工結案成失敗之後才查到成功）。新模型下不留成只有 log 的狀態：金流商的回應與這一列的鍵、金額都對得上時，把這一列改記 `SUCCEEDED`（證據就是金流商的回應）、寫 error log、排進對平。對平若在這期間已經補發過一筆，「已移動」會大於應得，照第 7 步收回，不需要人介入。對不上的（金額或幣別不符）進 `ANOMALY`，與現在相同。
- 連帶要改的：測試裡訂閱 `MoneyAnomaly` 來斷言的地方（`charge_integration_test.go` 等 5 個測試檔）改成斷言列的狀態；`mutation/b2-step3a.json`、`mutation/b2-step3c-prime.json` 裡以它為目標的條目；規格 `backend/docs/modules/payment/` 三份、`backend/docs/modules/ordering.md`、ADR S5 與 R5 的「告警一次」文字（改成 error log）。這些檔不在本設計稿的修改範圍，列在這裡給執行的人。
- 觸發重審：上線前設計告警機制（N11）時，若它需要在 transaction 內拿到這些情況，再依那時的消費端設計事件。

**清單的查詢條件**

```sql
SELECT … FROM payment.payment_orders o
WHERE o.settle_blocked_reason IS NOT NULL
  AND (o.settle_blocked_reason <> 'facts_pending' OR o.settle_blocked_at < now − 24 小時)
  AND (篩選：原因、訂單編號)
  AND (o.settle_blocked_at, o.id) > (分頁游標)
ORDER BY o.settle_blocked_at, o.id
LIMIT …
```

- 索引：3.1 的 `(settle_blocked_at, id) WHERE settle_blocked_reason IS NOT NULL`。卡住的訂單是少數，部分索引很小。
- 金額不存，每一列在讀取時算（3.1）：一頁的訂單各算一次「應得 − 已移動」，用的是同一筆付款底下的退款與移動，沿用對平函式的同一段計算，不另寫一份算式。事實不齊算不出來時金額留空。
- 「最近一次被拒」讀這張訂單最近一筆 `FAILED` 而且原因是金流商拒絕的移動列。
- 第一步會出現的原因只有 `account_inactive`、`provider_refused`、等退款被接受超過 24 小時的 `facts_pending`；`source_capacity` 與等入帳金額在第二步才有。
- `account_inactive` 不在 Will 列舉的三種裡，起草者把它放進清單：它同樣是「差額不是零卻動不了」，不列就沒有地方看得到。不要它的話拿掉一個條件即可。

**RPC 草案（`api/hawkr/admin/payment/v1alpha1/payment.proto`，`PaymentAdminService`）**

| RPC | 種類 | 請求 | 回應 |
|---|---|---|---|
| `ListBlockedSettlements` | 讀取，宣告後台權限（與現有三個清單相同的權限） | `optional SettlementBlockedReason reason`、`string order_no`、`int32 page_size`、`string page_token` | `repeated BlockedSettlement settlements`、`string next_page_token` |
| `RetryOrderSettlement` | 寫入，宣告 `audited`，同一個 transaction 呼叫 `adminaudit.Record`（目標種類 `payment_order`） | `string payment_order_id`、`string note`（必填，1–255 字，與結案備註同規則） | 空 |

`BlockedSettlement` 的欄位：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `payment_order_id` | string | 識別 |
| `order_no`、`store_id`、`payment_id` | string | — |
| `reason` | `SettlementBlockedReason` | 新列舉，放在 `api/hawkr/payment/v1alpha1/payment.proto`：`FACTS_PENDING`、`ACCOUNT_INACTIVE`、`SOURCE_CAPACITY`、`PROVIDER_REFUSED`；顯示文字走共用文案目錄 |
| `blocked_time` | Timestamp | `settle_blocked_at` |
| `outstanding_amount` | optional int64 | 帶正負：正的是待補、負的是待收回；算不出來時不帶。第二步金額契約改成 Money 時跟著改 |
| `last_refused_movement` | optional `PaymentMovement`（3.13） | 最近一次被金流商拒絕的移動；沒有就不帶 |

`RetryOrderSettlement` 的行為：鎖付款列與訂單列；訂單不在清單上（`settle_blocked_reason` 是空的）回 `FailedPrecondition`；原因是 `provider_refused` 就清掉；一律把訂單排進對平佇列。對其他原因按下去只是提早重算一次，不會多動錢。

**畫面每一欄的用字（admin 只有 zh-TW；依 `docs/conventions/user-facing-terminology-glossary.md`：轉帳、收回、異常、結案、收款帳戶、店家）**

| 位置 | 用字 |
|---|---|
| 清單標題 | 待補／待收回的訂單 |
| 清單說明 | 已可轉帳、但應轉給店家的金額與實際轉出的金額不一致，而且系統目前無法自動處理的訂單。 |
| 欄：訂單 | 訂單編號 |
| 欄：店家 | 店家 |
| 欄：原因 | 原因 |
| 原因的值 | `PROVIDER_REFUSED`：金流商拒絕；`SOURCE_CAPACITY`：來源額度不足；`ACCOUNT_INACTIVE`：收款帳戶未開通；`FACTS_PENDING`：等待金流商資料 |
| 欄：金額 | 待補金額（正數時）／待收回金額（負數時，顯示絕對值）；算不出來時顯示「尚未確定」 |
| 欄：最近一次被拒 | 最近一次被拒：種類（轉帳／收回）、金額、金流商錯誤碼、時間 |
| 欄：時間 | 開始時間 |
| 按鈕 | 重新嘗試 |
| 對話框標題 | 重新嘗試這張訂單 |
| 對話框說明 | 系統會重新計算這張訂單，必要時再向金流商送出一次轉帳或收回。請先確認上次被拒的原因已經排除。 |
| 對話框欄位 | 備註（必填） |
| 對話框按鈕 | 確認重新嘗試／取消 |
| 成功訊息 | 已排入處理。 |
| 空清單 | 目前沒有待補或待收回的訂單。 |

用語表要跟著改（不在本設計稿的修改範圍）：刪掉「補差額」那一列；「異常」的定義從「付款、轉帳、退款、收回或補差額」改成「付款、退款、轉帳或收回」；新增「待補」「待收回」兩個詞。畫面用字是草案，實作前依根 `AGENTS.md`「UI 改動」的規則由 Will 確認字面。

### 3.13 舊契約裡新模型表達不了的形狀，各自的去向（Will 2026-12-18，審查 F5：與模型同一步改，不寫暫時對應）

理由：系統未上線；兩步之間沒有消費端要用舊形狀（website 不用，admin 只有異常監控頁）；暫時對應是寫了就丟的轉接層，與 5.4 否決「先落地現有 diff」是同一個理由。

| 舊的形狀（位置） | 為什麼表達不了 | 去向 |
|---|---|---|
| 後台退款上的 `reversal_amount`、`reversal_status`、`topup_status`、`reversals`（`api/hawkr/admin/payment/v1alpha1/payment.proto` 的 `PaymentRefund` 欄位 7、8、9、13） | 撤回與補轉不再屬於某一筆退款 | 刪除。後台的退款只顯示買家那一側 |
| `PaymentReversal` 訊息 | 同上 | 刪除，由 `PaymentMovement` 取代 |
| `PaymentTransfer` 訊息與它的 `reversed_amount` | 一張訂單可以有多筆轉帳；撤回是自己的一列 | 改成 `PaymentMovement`：`id`、`payment_id`、`payment_order_id`、`order_no`、`store_id`、`kind`、`target_movement_id`（收回才有）、`amount`、`status`、`external_id`、`failure_reason`、`create_time`。`reversed_amount` 刪除，要看一筆轉帳被收回多少就看以它為對象的收回列 |
| 後台的 `ListPaymentTransfers` | 回的是 `PaymentTransfer` | 改成 `ListPaymentMovements`：篩選 `status`、`kind`、`order_no`，回 `PaymentMovement`。異常監控頁的「轉帳」清單換成「轉帳與收回」清單 |
| `PaymentTransferStatus`（`PENDING`、`SUCCEEDED`、`FAILED`、`ANOMALY`） | 沒有「請求已記下、還沒呼叫」的列了 | 改成 `PaymentMovementStatus`：`CALLING`、`SUCCEEDED`、`FAILED`、`ANOMALY` |
| `PaymentReversalStatus`、`PaymentTopupStatus`（各 7 個值） | 對應的狀態機不存在 | 刪除 |
| 新增 | — | `PaymentMovementKind`：`TRANSFER`、`REVERSAL` |
| 異常種類 `TRANSFER`、`REVERSAL`、`TOPUP`（`PaymentAnomalyKind`） | 補轉就是轉帳，分不出「哪一筆算補差額」 | 三個值刪除，換成一個 `MOVEMENT`；`ResolvePaymentAnomaly` 以移動列的 ID 結案。種類剩 `PAYMENT`、`REFUND`、`MOVEMENT`（第 7 節題 4） |
| 「一張訂單最多一筆有效轉帳」（後台以訂單查轉帳時預期一筆） | 補轉讓一張訂單有多筆 | 清單本來就是分頁的列表，改成列出全部；admin 的 `payment-lists.ts` 不得再假設一筆 |
| `EARNINGS_ENTRY_TYPE_TRANSFER`、`REVERSAL`、`TOP_UP`（`EarningsEntryType`） | 明細改成事實列加移動列（3.9） | 改成四個值：`ORDER`（訂單收入）、`REFUND`（退款）、`TRANSFER`（轉帳）、`REVERSAL`（收回）；`TOP_UP` 刪除，補轉顯示成一筆轉帳。`EarningsEntry.amount` 的正負：`ORDER`、`TRANSFER` 為正，`REFUND`、`REVERSAL` 為負。單一幣別這一步四種列是同一種金額；第二步之後依 3.9 分成店家幣別與入帳幣別兩組 |
| `EarningsEntryStatus` | 事實列沒有「處理中」 | 值不變。`ORDER`、`REFUND` 一律 `COMPLETED`（失敗的退款不列）；移動列 `CALLING`、`ANOMALY` 對 `PENDING`，`SUCCEEDED` 對 `COMPLETED`，`FAILED` 對 `FAILED` |
| 新增在單張訂單的收入（`OrderEarnings`） | — | `optional int64 outstanding_amount`（帶正負）與 `SettlementBlockedReason blocked_reason`，對應 3.9 的「待補或待收回」 |
| legacy `GrantPayment` 回 `tr.Amount`、`tr.CreatedAt`（`backend/internal/legacy/paymentserver/server.go` `GrantPayment`） | 撥款請求記下時可能還沒有任何移動列 | 模組方法 `RequestPaymentTransfer` 改名 `ReleaseOrderSettlement`，回 `{Amount, ReleasedAt}`：`Amount` 是當下的保守應得（單一幣別下一定算得出來），`ReleasedAt` 是 `released_at`。`GrantPayment` 的 `Amount`、`GrantedAt` 改填這兩個值。重複呼叫回同一個 `ReleasedAt`。legacy server 在步驟 9 整個刪除 |
| `RequestPaymentTransfer` 的同步拒絕 | 請求改成先記下 | 付款未入帳仍同步回 `FailedPrecondition`（沒付款的訂單不能放行）；賣家帳戶未開通不再拒絕，記下並標 `account_inactive`；已全額退款不再拒絕，回 `Amount` 0（與計畫 N5「全額退款仍走到完成、轉帳 0 略過」一致） |
| 模組對外的 `CreatePaymentTransfer`、`ReversePaymentTransfer`、`TopUpPaymentTransfer`、`EnqueueRefundReversal`、`ListPaymentTransfers` | 三種 job 與三種物件不存在 | 前四個刪除，換成一個送出移動的 job 入口；`ListPaymentTransfers` 改成 `ListPaymentMovements` |
| 文案目錄裡 `PaymentReversalStatus`、`PaymentTopupStatus`、`PaymentTransferStatus`、異常種類、`EarningsEntryType` 的鍵 | 列舉變了 | 隨列舉刪除或改名，新增 `PaymentMovementStatus`、`PaymentMovementKind`、`SettlementBlockedReason` 的鍵（`make uitext` 生成，`check-enum-text` 守） |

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

**會改**：`refund.go`（679 行；拿掉 `reservableReversal`、`reversalFor`、`lockActiveTransfer`、`afterRefundFailed`、`wakeTransfer` 與 `acceptRefund` 裡的四個分支，換成一個觸發）、`jobs.go`（544 行；三種 job 與三段掃描換成「對平佇列的週期 job」與「送出移動的 job」各一種）、`earnings.go` 與 `earnings.sql`、`admin.sql`、`payment.go`（對外方法 `RequestPaymentTransfer`、`CreatePaymentTransfer`、`ReversePaymentTransfer`、`TopUpPaymentTransfer`、`EnqueueRefundReversal` 五個合成兩個）、`fake.go`（金流商的假實作）與 `port.go`（加 `ListReversals`，見 3.5；連帶 `backend/internal/platform/stripe` 加一支讀取）。

**測試**

| 檔 | 測試數／行數 | 去向 |
|---|---|---|
| `topup_integration_test.go` | 11／381 | 情境改寫成對平的測試 |
| `reversal_targets_integration_test.go` | 7／254 | 同上 |
| `refund_recovery_integration_test.go` | 14／593 | 同上 |
| `transfer_integration_test.go` | 13／524 | 同上 |
| `refund_integration_test.go`、`converge_integration_test.go`、`converge_round3_integration_test.go`、`charge_integration_test.go`、`earnings_integration_test.go`、`settlement_integration_test.go` | 19／717、15／521、8／251、25／956、4／142、22／501 | 部分改（命中撤回、補差額字樣的行數依序是 3、41、19、22、13、13） |

**mutation 清單**（`file` 落在會被取代的檔的條目數）：`b2-step3b.json` 35 條裡 29、`b2-step3c-prime.json` 58 條裡 56、`b2-step3c.json` 26 條裡 23（多數在 `refund.go`，建立退款那一半留得住）、`b2-d13.json` 18 條裡 8、`b2-step6-d15.json` 5 條（收入查詢）、`b8-2b5a3d1.json` 16 條裡 12。合計約 110 條要重寫或刪除。

**契約與消費端**：`api/hawkr/payment/v1alpha1/payment.proto` 的 `PaymentReversalStatus`、`PaymentTopupStatus`（各 7 個值）、異常種類 `REVERSAL` 與 `TOPUP`、`EarningsEntryType`；`api/hawkr/admin/payment/v1alpha1/payment.proto` 的 `PaymentReversal` 訊息與退款上的三個欄；文案目錄對應約 20 個鍵；`backend/internal/httpapi/payment/admin.go`、`backend/internal/httpapi/seller/payment.go`；admin 的 `anomalies` 三個檔與兩個測試；website 沒有。逐項去向見 3.13。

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
| 第一步：移動模型與契約（計畫 2b5a3d1a；原本分開的模型與契約清理合成一步，Will 2026-12-18，審查 F5） | dev 基礎上，終態的子集（見表後「第一步是終態的哪個子集」）：schema、查詢、對平函式、對平佇列、移動的單一實作與結果分類、退款流程簡化、結案（含 `ListReversals`）、刪除 `MoneyAnomaly`；`api/` 的刪除、異常種類合併、收入明細列種類、後台清單與「重新嘗試」（3.12、3.13）；生成物、文案目錄、`httpapi`、admin 異常監控頁、legacy server、`platform/stripe`。不寫暫時對應層 | payment、`api/`、`packages/hawkr-api-ts`、文案目錄（Go 與 `packages/hawkr-ui-text-ts`）、`httpapi`（payment、seller）、admin、legacy `paymentserver`、`platform/stripe`（8 處）。超過「一步 5 個模組」是已接受的例外，理由是暫時對應層寫了就丟 | 開工前先有 8.1 三項補測的答案。integration：例 1–6 的單一幣別版各一個（例 7 要來源額度，在第二步），加「先成功後失敗的退款自動補回」「同時兩筆退款」「人工結案後自動續做」「對平進行中寫入退款不遺失」「人工結案時補上金流商後台的撤回」「還沒被接受的退款：轉帳先扣掉它、不觸發撤回，被接受後才撤回，失敗後自動補」「退款在 `ANOMALY` 時其餘照轉」「被拒後清單列得出來、重新嘗試後再送一次並留下稽核紀錄」；一個以假金流商跑隨機事件序列的測試，靜止後每張訂單「已移動＝應得」或有 `settle_blocked_reason`；`rg -n 'topup|transfer_deducted|reversal_amount|MoneyAnomaly' backend/internal/modules/payment -g '!db/migrations/*'` 為零；`rg -n 'PaymentTopupStatus|PaymentReversalStatus|TOP_UP|PAYMENT_ANOMALY_KIND_TOPUP' api admin backend/internal -g '!**/migrations/*'` 為零；`buf lint`；admin CI；`check-enum-text`。mutation：拿掉「同時只有一筆」的檢查、差額正負號反過來、退款失敗不排進佇列、永久拒絕後又發了一筆、429 被當成永久拒絕、重送收到的拒絕被當成沒有執行、`Finish` 不比 `seq`、還沒被接受的退款觸發了撤回、`PENDING` 的退款沒有從轉帳扣掉、重新嘗試沒有寫稽核、清單漏掉 `provider_refused`、異常種類對錯、明細列正負號，都要變紅 |
| 第二步：入帳事實層（計畫 2b5a3d1c；2b5a3d1b 這個編號取消） | 從存下來的 patch 接上：adapter、port 幣別、入帳欄、分攤、webhook、同步、`amount_too_small`；對平改用入帳金額，加上來源額度、`source_capacity`、等入帳金額的 `facts_pending`、同一筆付款其他訂單的觸發；移動表加 `currency` 與複合外鍵；Q2 的處理（第 6 節） | payment、`platform/stripe`、`api/`（錯誤原因）、`httpapi` 文字、生成物（5 個） | 第 3.11 節的表每一例一個 integration，數字照表（例 7 在這一步）；「退款沒有入帳金額時整張訂單等、有了之後才動」；`b8-2b5a3d1.json` 留下的條目（小數位、轉帳幣別、分攤合計、額度上限）全部 KILLED；mutation（必要條件在這一步才成立）：拿掉來源額度上限、撤回成功不觸發同一筆付款的其他訂單、退款失敗不觸發同一筆付款的其他訂單、沒有入帳金額的退款被當成 0 扣，都要變紅；Q2：超過 24 小時仍會重讀、入帳事實寫入的 transaction 把訂單排進對平佇列、等超過 24 小時的訂單出現在後台清單 |
| 之後 | 原計畫的 2b5a3d2（金額契約改 Money 與消費端） | 不變 | 不變 |

兩步各自都要在開始時與完成前跑設計審查（全域規則：對既有程式的大改動）。

**第一步是終態的哪個子集（審查 F6）**

第一步 以 dev 現在的單一幣別模型為基礎：金額只有一種，dev 的 schema 沒有任何幣別欄（讀程式：`rg -n currency backend/internal/modules/payment/db/schema.sql` 無結果）。入帳金額等於訂單金額時來源額度永遠壓不到（3.10），所以與它有關的機制在 第一步 沒有合法的情境能觸發，放到必要條件第一次成立的 第二步。

| 項目 | 第一步 做 | 留到 第二步 |
|---|---|---|
| `payment_orders` | `released_at`、`settle_blocked_reason`、`settle_blocked_at` 與清單用的索引；值只有 `account_inactive`、`provider_refused`、`facts_pending`（這一步只有「等退款被接受」一種情況） | `source_capacity` 這個值；`facts_pending` 的「等入帳金額」 |
| `settle_queue` | 全部 | — |
| `movements` | 3.1 的所有欄，**除了** `currency`；外鍵是單欄指向 `payment_orders (id)`；`amount` 是 dev 現在唯一的那種金額 | `currency` 與帶入帳幣別的複合外鍵（複合外鍵是否必要在 第二步 的設計審查再看） |
| `refunds` | 刪掉 dev 上的 12 欄（撤回與預留 4 欄、`transfer_deducted`、補差額 7 欄）與 17 條 CHECK（量到：dev 的 `schema.sql`） | 原稿說的 15 欄裡另外 3 欄是跨幣別 diff 才加的，dev 上不存在，第二步 接 patch 時不要帶進來 |
| 對平第 3 步 | 不做（單一幣別下金額一定已知，沒有要等的事實；Will 2026-12-18，審查 F7） | 整步：付款沒有入帳事實、退款沒有入帳金額時等 |
| 對平第 4 步 | 保守應得＝max(訂單應收 − 所有非失敗退款, 0)；已確認應得＝max(訂單應收 − 已被接受的退款, 0)；兩者之間時記 `facts_pending` | 改用分到的入帳毛額與退款的入帳金額 |
| 契約、後台清單、「重新嘗試」、刪除 `MoneyAnomaly`（3.12、3.13） | 全部 | 清單多出 `source_capacity` 與等入帳金額兩種原因；`outstanding_amount` 隨金額契約改 Money |
| 對平第 5、7、8 步 | 全部 | — |
| 對平第 6 步 | 帳戶未開通的判斷；轉帳金額＝差額 | 來源額度的計算與 min；`source_capacity` 與它的告警 |
| 3.3 的觸發範圍 | 每一列的「這張訂單」 | 「同一筆付款裡因額度短少卡住的訂單」（退款失敗、撤回成功兩列） |
| 3.4 結果對照表、佇列、解除規則 | 全部 | — |
| 鎖順序 | 終態的順序（付款列先） | — |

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
| 重讀 | 滿 24 小時寫一次 error log（不發 `MoneyAnomaly`，3.12），之後改成每小時重讀，不設終局；週期掃描的查詢拿掉 24 小時下限、過期的列用較長的閒置間隔。順便補上「24 小時內同步 job 遺失就永遠沒人管」的洞 |
| 等它的轉帳 | 不再有「等待中的轉帳 job」。入帳事實寫入的那個 transaction 把這筆付款已放行的訂單排進對平佇列（3.3、3.4），最長一個掃描間隔（30 秒）後處理。snooze 會不會耗盡的問題在新模型裡不存在 |
| 看得見 | 等事實的訂單 `settle_blocked_reason` 是 `facts_pending`，超過 24 小時就出現在後台「待補／待收回的訂單」清單（3.12；Will 2026-12-18，審查 F4）。清單在第一步做，等入帳金額這個原因在第二步接上 |
| 不做 | 不把任何東西送進 `ANOMALY`（它問的是「金流商有沒有執行這次呼叫」，這裡根本還沒呼叫）；不加手動輸入入帳金額的入口（必要條件是有一筆成功的收款在 Stripe 永遠沒有入帳紀錄，沒有證據） |

依據：Stripe 對這個事件的承諾是 1 小時、webhook 正式環境重送最長 3 天（文件：docs.stripe.com/webhooks 原文 "for up to three days with an exponential back off in live mode"），現在的 24 小時比 Stripe 自己的重送期短；入帳事實是讀 API 拿的，重讀不依賴 webhook。

什麼條件下是錯的：對賣家有撥款期限的承諾（法規或條款）時要有終局；出現第一筆確認永遠沒有入帳紀錄的收款時要有人工入口。

---

## 7. 題目與決定（現況：沒有待決的題目）

| # | 題目 | 決定 | 寫在哪裡 |
|---|---|---|---|
| 1 | 移動模型換成訂單層級對平（候選 1），刪掉預留、補差額狀態機、撤回分段 | 換（Will 2026-12-18） | 第 3 節；對平 ADR `docs/adr/2026-12-18-payment-order-level-settlement-reconciliation.md` |
| 2 | S5 的額度短少算進不變量：額度回來時自動補、之後的撤回以應得為準 | 算（Will 2026-12-18） | 3.6 |
| 3 | 賣家收入明細改成「訂單收入、退款」兩種事實列加移動列 | 改（Will 2026-12-18） | 3.9、3.13 |
| 4 | 後台的異常種類從五種變成三種（付款、退款、移動），退款列不再顯示撤回與補差額狀態 | 改（Will 2026-12-18） | 3.13 |
| 5 | 步驟順序：先在 dev 上換模型，現有 diff 存成 patch、入帳事實層之後再接；不整包先落地 | 照建議（Will 2026-12-18）；步數由審查 F5 改成兩步 | 5.4、5.5 |
| 6 | 金流商明確拒絕時不自動重試，記成訂單列上的狀態 | 同意（Will 2026-12-18）；「告警一次」依 F4 改成 error log 加後台清單 | 3.4、3.12 |
| F4 | 卡住的訂單後台怎麼看得見；`MoneyAnomaly` 留不留 | 後台異常監控頁加「待補／待收回的訂單」清單與「重新嘗試」，歸第一步；這些情況不再發 `MoneyAnomaly`，只留 error log（Will 2026-12-18）。其餘發送點依「沒有訂閱者、後台本來就讀列的狀態」一併刪除（起草者依 Will 給的判準判斷） | 3.12、1.2 |
| F5 | 契約刪除併進第一步，或寫暫時對應 | 併進第一步，不寫暫時對應；超過 5 個模組是已接受的例外；2b5a3d1b 取消（Will 2026-12-18） | 3.13、5.5 |
| F7 | 退款結果不明或還沒被接受時，整張訂單停住或先扣掉其餘照轉 | 金額已知就先扣、其餘照轉；金額未知才等；之後失敗自動補（Will 2026-12-18）。撤回仍等退款被接受，這一點是套用既有的 D69，不是新決定 | 3.2 第 3、4 步 |
| 實測 | 8.1 三項開工補測 | 已量（2026-12-18，spike F11–F14）：三項都是「設計不變」的那一種結果；另量到 F13（款項可用後轉帳還要平台餘額夠），手續費負擔交 Will 決定 | 8.1、3.4 |

---

## 8. 沒能確認的事

1. 沒有跑任何測試：現有 diff 是否通過它自己的測試、例 1–7 在各做法下的數字（全部手算）、新設計的行為都沒有執行過。
2. 5.2 的新增行數與查詢數是估計。
3. 賣家餘額不足時的撤回：改列為開工補測，見 8.1 第 1 項。
4. 匯率上升時的退款、匯率變動後才失敗的退款退回多少：沒有量到（spike「未量到」、F9 的限制）。
5. 同一張訂單多筆帶來源的轉帳、跨筆依序撤回：改列為開工補測，見 8.1 第 2、3 項。
6. 3.5 的 `ListReversals` 已決定做、歸 第一步；Stripe 列出撤回的 API 的回應形狀與分頁沒有開頁核對，工作量沒有量。
7. 業界基線裡沒核對到的：Amazon、Shopee、Mercari、Mangopay、Airbnb 兩篇。標「摘要」的（Etsy、eBay、Shopify、Stripe Ledger、Square、Modern Treasury、Uber、PayPal、Adyen）是抓頁工具摘出的句子，字面沒有逐字核對。「非同步失敗記成補償」與「對平迴圈」沒有任何一篇原文這樣寫，是推論。
8. ordering 模組還不存在，它實際會在什麼時點呼叫撥款與退款是讀 ADR 與計畫得到的，不是讀程式。
9. River 的 snooze 結論只讀了原始碼，沒有執行。去重把 `running` 算重複是讀 `backend/internal/platform/jobs/unique.go` 得到的；對平已改用 `workqueue`（3.4），去重與 snooze 的交互不再是對平依賴的行為。
10. 起草時另一個 agent 可能同時在改同一份工作目錄；本文引用的函式名在我讀的當下存在，行號可能已移動。
11. 429 的回應會不會被 Stripe 的冪等層存下來（存下來的話同一把鍵重送會一直拿到 429）：沒有開頁核對。3.4 的做法是 429 之後用新的一列新的鍵，不依賴這個答案。
12. `workqueue` 的性質是讀原始碼與測試名稱得到的，沒有執行。

### 8.1 開工補測（第一步 開工前要有答案，結果寫進 `backend/docs/plans/2026-12-16-b8-ordering/stripe-cross-currency-spike.md`，接續編號 F11–F13）

三項都是在 sandbox 跑一次就看得到的事實，設計有一半（負的差額）完全靠撤回，補回去的轉帳又讓「一張訂單多筆轉帳」變成常態，不能留到實作後才知道。

| 項 | 要量什麼 | 怎麼量 | 結果 A 與對設計的影響 | 結果 B 與對設計的影響 | 哪一步之前 |
|---|---|---|---|---|---|
| 1 賣家餘額不足時的撤回 | 賣家帳戶的可用餘額小於撤回金額時，撤回是被拒還是撤成負餘額。Stripe 文件兩頁字面相反（2.1 的 A3 與 A7）。記下 HTTP 狀態、錯誤碼、撤回後賣家帳戶的餘額 | 對一筆已轉帳的款項，先讓賣家帳戶把餘額出金到 0（或確認可用餘額是 0），再撤回。注意 F5、F10 量到的撤回都是轉帳後立刻做的，那時款項還在賣家帳戶裡，不能回答這一題 | **被拒**：錯誤碼填進 3.4 對照表「實測結果是被拒」那一行，歸成永久拒絕；第一步 的 mutant「永久拒絕後又發了一筆」用這個錯誤碼寫。轉帳後的撤回在賣家出金後多數會失敗，計畫「延後」的墊付與催收觸發條件成立，要在上線前做（4.3 第 1 點） | **撤成負餘額**：對照表用「實測結果是撤成負餘額」那一行，`provider_refused` 只剩其他永久拒絕會走到；負餘額由 Stripe 處理、平台負最終責任（A5、A6），墊付與催收照原本的觸發條件延後 | 第一步 開工前（決定結果分類與一個 mutant） |
| 2 同一張訂單超過兩筆帶來源的轉帳 | 同一筆收款、同一個賣家帳戶，連續第 3、4 筆帶來源的轉帳是否成立，合計上限是否仍是來源額度。F9 只量到兩筆（670 與 335） | 一筆收款分 4 筆轉給同一個帳戶，最後一筆剛好轉滿，再多轉 1 分 | **成立，上限照來源額度**：設計不變 | **有筆數或其他限制**：對平不能一個事件發一筆，要改成累積後合併發，3.2 第 6 步與 4.1 候選 1 的失敗條件 (2) 成立，設計要先改再開工 | 第一步 開工前 |
| 3 跨兩筆轉帳依序撤回 | 一張訂單有兩筆轉帳時，先撤第一筆（全額或部分）再撤第二筆是否都成立；每次撤回後來源額度是否照 F10 的算式回來。F5 只量到同一筆轉帳分次撤，F10 只量到一筆全額撤 | 一筆收款轉兩筆（670、335），撤第一筆 670，再撤第二筆 320，每一步後試轉帳探來源額度 | **都成立**：3.2 第 7 步「最早的先、一次一筆」不變 | **第二筆被拒或額度沒有回來**：撤回對象的挑選規則要改（例如只能撤最近一筆），或 3.3「撤回成功觸發同一筆付款其他訂單」的前提不成立；設計要先改 | 第一步 開工前（規則）；額度回來那一半影響的是 第二步 |

結果（2026-12-18，全部量到）：第 1 項撤成負餘額（F14，範圍限制見 3.4 的表）；第 2 項四筆都成立、上限照來源額度（F11）；第 3 項依序撤回都成立、順序不受限、額度逐次回來（F12）。三項都是結果 A 或 B 裡「設計不變」的那一種。補測另外量到 F13：收款的款項變成可用之後，帶來源的轉帳還要平台的可用餘額加待入帳餘額夠；訂單鑑賞期滿才撥款，所以每一筆轉帳都受這個限制，而應得以入帳毛額為基數（跨幣別 ADR S3）時平台湊不滿。這不改變模型，改變的是第二步「應得」的基數，等 Will 對手續費負擔的決定。
