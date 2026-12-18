# 設計決策簡報：payment 的轉帳、撤回、補差額要不要整個換模型（2b5a3d1 治本版）

起草者沒有參與這項工作。程式讀的是步驟 2b5a3d1 當時未提交的跨幣別實作（文中的「現有 diff」；只存在本機）；文中的「上一份簡報」是同一步驟較早的小修版簡報（未進版控），它的例 1–7 已收在第 3.11 節；Will 2026-12-18 對第 7 節的六題回覆「都照建議」，決定記在 `docs/adr/2026-12-18-payment-order-level-settlement-reconciliation.md`；沒有跑任何測試、沒有呼叫金流 API。每個說法標：**量到**（spike 編號）、**讀程式**（檔案與函式，未執行）、**文件**（網址；「原文」是我方直接讀到原始頁面，「摘要」是抓頁工具摘出的句子，引用進 ADR 前要再核對字面）、**推測**。

用語（第一次出現時的白話解釋）：

- **訂單幣別**：買家付的幣別（TWD）。**入帳幣別**：Stripe 記進平台餘額的幣別（usd）。**入帳金額**：某筆收款或退款在平台餘額上實際增減的 usd。
- **分到的入帳毛額**：一筆付款的入帳毛額依訂單金額比例分給各訂單的那一份。**分到的入帳淨額**：付款的入帳淨額（入帳毛額 − 金流商手續費，含換匯費）以同樣的方法分給各訂單的那一份。
- **撤回**：把已轉給賣家的錢收回平台。**補差額**：退款已從轉帳扣掉、後來退款失敗時補轉給賣家的那一筆。**預留**：建立退款時先記下「這筆退款要從轉帳收回多少」。
- **來源額度**：以某筆收款為來源還能轉出的金額（Stripe 的限制）。
- **對平**：算出「應該在賣家手上的錢」與「實際已移動的錢」的差，差多少就動多少。
- **移動**：一次對金流商的轉帳或撤回呼叫。

---

## 建議（先講結論）

**換成「以訂單為單位的對平」（候選 1），不採「等退款終局才轉帳」當成機制（候選 2），也不現在自建賣家層級的帳（候選 3）。** 具體是三件事：

1. 退款列只記「買家這一側發生了什麼」（金額、狀態、入帳金額），不再帶任何賣家那一側的欄位。刪掉補差額的 8 個欄、撤回與預留的 6 個欄、`transfer_deducted` 1 個欄（共 15 欄、20 條 CHECK，量到：`schema.sql` 第 200–268 行）。
2. 轉帳表與撤回表合成一張「移動」表，一列等於一次金流商呼叫，只記入帳幣別的金額。轉帳、補差額、撤回是同一種東西，差別只有方向。
3. 每張訂單一個不變量：**賣家在這張訂單的應得＝max(分到的入帳淨額 − 非失敗退款的入帳金額, 0)**（Will 2026-12-18：手續費由賣家負擔，基數從毛額改成淨額，修訂跨幣別 ADR S3；起草時與第 0、2、4 節的比較用的是毛額，那些段落不回頭改）。任何事實改變（退款被接受、退款失敗、移動完成、入帳事實到了、人工結案）都觸發同一個函式重算「應得 − 已移動」，正的就轉、負的就撤、零就結束。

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
| 金流商呼叫的收斂做法（先記呼叫時間、結果不明時用冪等鍵查回、查不到才換鍵、查回連續失敗進 `ANOMALY`、人工帶證據結案） | 單一幣別時期 | 呼叫結果不明時不重複動錢 | **保留。** 這是業界做法（Stripe 冪等鍵保留至少 24 小時，docs.stripe.com/api/idempotent_requests 原文）。問題只是它被抄了三份（轉帳、補差額、撤回），合成一份。其中「可重試的拒絕就換鍵、不限期重試」那一支對移動不沿用：暫時性的拒絕改成新的一列、延後重送，永久的拒絕停手，見 3.4（修訂 D68 的那一句）。 |
| 撥款請求在前置條件不成立時同步拒絕、由呼叫端重試（`transfer.go` `transferTerms`：付款未入帳、賣家帳戶未開通、已全額退款回 `FailedPrecondition`） | 單一幣別時期 | 呼叫端馬上知道轉不了 | 請求先記在訂單列（`released_at`），條件成立時自己補。必要條件：跨幣別時入帳事實晚到（量到：F2），請求一定要先記得住。連帶新增一條路：賣家帳戶開通時要重排這家店卡住的訂單。接線（審查第 2 輪 N7）：發出變更的與要反應的是同一個模組，不經事件。payment 根套件把一個函式注入 `internal/account`，帳戶同步在寫快照的同一個 transaction 裡、發 `PayoutAccountChanged` 之前呼叫它，把這家店可能還差一筆轉帳的訂單排進對平佇列（由事實挑，不看原因欄；查詢條件見 3.4「帳戶開通後重排哪些訂單」）；`internal/account` 與 `internal/charge` 仍互不 import。順序要求：payment 自己的列一定要在 seller 的訂閱者動手之前寫，因為全域鎖順序是 payment 先於 seller（讀程式：`backend/internal/platform/lockorder/lockorder.go` `Modules`），而訂閱者照登記順序執行（讀程式：`backend/internal/platform/events/bus.go` `Publish`）、seller 的訂閱者會寫 seller 的列（`backend/internal/app/payment.go` `subscribeSellerPayout`）。放在發事件之前，順序由程式結構保證，不靠登記順序。守門：經完整接線跑一次「帳戶重新開通」的 integration，順序反了 `lockorder` 檢查器會失敗（檢查器會擋是讀程式推得，沒有執行）。索引 `payment_orders (store_id) WHERE released_at IS NOT NULL`。訂單完成時帳戶還沒開通會不會發生沒有證據（賣家上架前是否必須開通沒有查）；帳戶之後被停用是另一種會走到這裡的情況。 |
| River job 加週期掃描兩層：每種搬錢呼叫一種 job（`jobs.UniqueByArgs`）加一段掃描（`jobs.go`） | 單一幣別時期 | job 用完重試被丟棄後有人撿 | 對平改用 repo 已有的 `internal/platform/workqueue`（列上的待辦、租約、處理中被碰到就重排），送出移動才用 River job。理由與規則見 3.4。 |
| `MoneyAnomaly` 事件（`convergence.go` `publishAnomaly`、`publishOrderAnomaly`） | 單一幣別時期 | 通知有錢卡住 | **刪除**（Will 2026-12-18 決定卡住的訂單不再發；其餘發送點依同一個判斷刪，理由見 3.12）。每個原本發事件的地方保留或補上 error 結構化 log（計畫 N11）。 |
| 以付款列的鎖讓同一筆付款的所有訂單排隊（`convergence.go` `lockOrder`） | 單一幣別時期 | 同一筆付款的寫入不交錯 | 保留。必要條件是來源額度整筆付款共用（量到：F3），在 第二步 才成立；第一步 單一幣別時鎖訂單列就夠，但鎖順序先定成終態，第二步 不必改每一個寫入點。 |
| 轉帳列上的收款帳戶快照 `destination_account_id` | 單一幣別時期 | 記下錢實際轉去哪個帳戶 | 保留在 `TRANSFER` 的移動列。帳戶對應之後可以被刪除或換掉（`DeleteAccountMapping`），事後要查得到；撤回以原轉帳的外部 ID 為對象，不需要這一欄。 |
| 以「呼叫前 `called_at` 是空的、呼叫後與現在相差 2 微秒內」判斷是不是第一次送出（`convergence.go` `firstCall`） | 單一幣別時期 | 只有第一次送出收到的拒絕才能當成沒有執行 | 改成計數：移動列的 `send_count`，每次送出前加 1，等於 1 就是第一次。`called_at` 照現在的做法在第一次送出時寫，不提前到 insert（理由見 3.1）。 |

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

**`payment.payment_orders`** 加四欄：

| 欄 | 意思 | 必要條件（為什麼不能沒有） |
|---|---|---|
| `released_at` | ordering 說「這張訂單可以撥款了」的時間 | 撥款請求要在入帳事實還沒到時就記得住（量到：F2，入帳金額在付款成功當下讀不到）。現在是用一筆 `PENDING` 的轉帳列在記，等於拿「金流商呼叫」的列當「請求」用。 |
| `settle_blocked_reason` | 這張訂單現在為什麼沒有在動錢。只存原因，不存金額。只給後台清單與賣家明細讀，對平不拿它做任何決定 | 短少現在只發一個事件，而事件沒有人收（第 6 節，量到）。要是列上可查的狀態，才列得出卡住的訂單，不必對每張已放行的訂單重算一次。 |
| `settle_blocked_at` | `settle_blocked_reason` 從空的或別的值變成現在這個值的時間 | 剩三個用途（審查第 3 輪 T1）：等事實（`facts_pending`）滿 24 小時的判斷、後台清單的排序與分頁、清單上非暫時性原因的「開始時間」。原因換成別的值再換回來時會重新起算，所以**不拿它判斷暫時性拒絕持續了多久**，那個由移動列算（3.4「延後重送」）。找過能不能刪：等事實的起點要從付款或退款的時間另外推，清單的排序鍵也要換，沒有比較簡單，留著。 |
| `settle_retry_at` | 金流商暫時性拒絕之後，最早什麼時候再送一次 | 等重送的訂單在對平佇列裡沒有列（那一輪對平已經跑完），而平台餘額回來或限流解除不會在本系統產生任何事實，沒有這個時間就沒有東西叫醒它。它只是鬧鐘：退避的次數與起算時間由移動列算（3.4「延後重送」），新事實不會讓退避歸零。只有對平停在第 7 步時有值，其餘每一種結束都清掉（3.2 的表）。 |

`settle_blocked_reason` 的值（審查第 2 輪 N2：全部是鏡像，每次對平重算後覆寫）：

| 值 | 意思 | 哪一步開始有 |
|---|---|---|
| `facts_pending` | 在等事實：入帳金額還沒到（3.2 第 3 步），或該收回的部分在等退款被金流商接受（3.2 第 4 步） | 等退款被接受：第一步；等入帳金額：第二步 |
| `account_inactive` | 賣家收款帳戶未開通 | 第一步 |
| `source_capacity` | 來源額度不夠，轉不滿 | 第二步 |
| `provider_refused` | 金流商永久拒絕了最近一筆移動，對平依 3.4 的停手條件不再送 | 第一步 |
| `platform_balance` | 轉帳因平台餘額不足被拒，已排定延後重送 | 第一步 |
| `provider_throttled` | 移動被金流商限流，已排定延後重送 | 第一步 |
| `reconcile_error` | 對平本身反覆出錯，佇列已停止重試（修正輪 1，S1）；佇列項目進終局時寫入，「重新嘗試」重排 | 第一步 |

上一版把 `provider_refused` 定成「黏住」、用這一欄決定要不要停手，結果它會被 `facts_pending` 覆寫或在差額為零時清掉，事實反轉後同一筆被拒的移動會自動再送。現在停手與延後都由移動列導出（3.4），這一欄怎麼被覆寫都不影響動不動錢。

CHECK：值在上表之內；`settle_blocked_reason` 與 `settle_blocked_at` 同時為空或同時有值；有值時 `released_at` 不得為空；`settle_retry_at` 有值時原因必須是 `platform_balance` 或 `provider_throttled`。索引 `(settle_blocked_at, id) WHERE settle_blocked_reason IS NOT NULL`（後台清單用，3.12）、`(settle_retry_at) WHERE settle_retry_at IS NOT NULL`（叫醒用）、`(store_id) WHERE released_at IS NOT NULL`（帳戶開通後重排用，3.4）。`movements` 另有 `(payment_order_id, created_at)`，對平、清單與重排都靠它讀一張訂單最新的幾列。

為什麼不存金額（審查 F3）：金額是「應得 − 已移動」，由事實算得出來。存成欄位有兩個問題：事實不齊時根本算不出來（原本的 CHECK 卻要求有值）；有進行中的移動時對平直接結束、不會更新它，事實一變它就是舊的。找過非存不可的必要條件，三個用途都不成立：賣家明細的「待補或待收回」在讀取時由同一張訂單的事實算（3.9，一次只讀一張訂單或一頁）；告警去重改用「原因有沒有變」；之後賣家層級抵扣的輸入（3.10）也是讀取時算。要對卡住的金額排序或加總時才需要存，現在沒有這個讀取。

**`payment.settle_queue`**（對平的待辦，`internal/platform/workqueue` 的儲存；取代原稿的 `settle_dirty_at` 欄）：

| 欄 | 說明 |
|---|---|
| `payment_order_id` | 主鍵 |
| `seq` | 每次有事實改變就加 1；`CHECK (seq >= 1)` |
| `due_at` | 最早什麼時候處理 |
| `claimed_until`、`claim_token` | 租約 |
| `attempts`、`last_error`、`failed_at` | 對平本身出錯（資料庫錯誤）時的退避與停止；`CHECK (attempts >= 0)` |

索引 `(due_at) WHERE failed_at IS NULL`。形狀與 `review.rating_recompute_queue`、catalog 的補貨佇列相同（讀程式：`backend/internal/modules/review/db/schema.sql`、`backend/internal/modules/review/db/queries/rating_queue.sql`）。必要條件與規則見 3.4。設定值照 review 的評分重算佇列（讀程式：`backend/internal/modules/review/internal/rating/rating.go`）：掃描間隔 30 秒、`MaxAttempts` 5、退避 1 分鐘到 1 小時、`RerunDelay` 0（處理中被碰到的列在下一次掃描就重跑；catalog 補貨用 5 分鐘是它自己的取捨，這裡沒有理由多等）。`MaxAttempts` 只管對平本身出錯（資料庫錯誤），與金流商拒絕的重送無關。

**`payment.movements`**（取代 `transfers` 與 `refund_reversals`，連同退款列上的補差額欄）：

| 欄 | 說明 |
|---|---|
| `id`、`payment_order_id` | 複合外鍵帶入帳幣別指向 `payment_orders`（沿用現在的做法） |
| `kind` | `TRANSFER` 或 `REVERSAL` |
| `target_movement_id` | 撤回的對象（哪一筆轉帳）；`CHECK ((kind = 'REVERSAL') = (target_movement_id IS NOT NULL))` |
| `amount`、`currency` | 只有入帳幣別；`CHECK (amount > 0)` |
| `destination_account_id` | 轉帳才有 |
| `status` | `CALLING`、`SUCCEEDED`、`FAILED`、`ANOMALY` |
| `failure_reason` | 列舉。`FAILED` 的六種：`NOT_FOUND`（查回證明沒有執行）、`THROTTLED`（限流）、`PLATFORM_BALANCE`（平台餘額不足）、`PROVIDER_REFUSED`（永久拒絕）、`RESOLVED_FAILED`（人工結案成失敗）、`EXCEEDS_REMAINING`（收回金額超過轉帳的剩餘額度，送出前就發現，沒有呼叫金流商；只會發生在晚到的成功把已失敗的收回改記成功之後，下一輪對平照新的剩餘額度重算）；`ANOMALY` 只剩兩種：`REPLY_MISMATCH`（金流商回的金額或 ID 對不上）、`LOOKUP_FAILED`（查回連續失敗到上限）。值一律大寫：`TestStoredCodesInChecksAreUpperSnake` 要求 CHECK 裡儲存的代碼是大寫底線（ADR codemeta-retirement D3），所以本節與下文出現的 `not_found`、`throttled`、`platform_balance`、`provider_refused`、`resolved_failed`、`facts_pending`、`account_inactive`、`provider_throttled` 等小寫值，實作時都是同名大寫。`CHECK ((status IN ('FAILED','ANOMALY')) = (failure_reason IS NOT NULL))`，值在列舉內。必要條件：停手與延後都要精確比對「這一列是哪一種拒絕」（3.4），不能從自由文字猜 |
| `provider_error_code` | 金流商回的錯誤碼原文，被拒的列才有。留著並放進後台契約的 `PaymentMovement`（3.13；審查第 3 輪 T5）：後台按「重新嘗試」之前要確認上次被拒的原因已排除，沒有錯誤碼就無從確認 |
| `retry_approved_at` | 後台對這一筆永久拒絕按下「重新嘗試」的時間；`CHECK (retry_approved_at IS NULL OR (status = 'FAILED' AND failure_reason IN ('PROVIDER_REFUSED', 'THROTTLED', 'PLATFORM_BALANCE')))`（永久拒絕被放行後可再送；暫時性拒絕被放行後不必等鬧鐘，見 3.12）。必要條件：停手由被拒的列導出，「人工放行過這一筆」也要記在同一列，否則放行之後分不出來（3.4「停手條件」） |
| `external_id`、`lookup_failures` | 與現在三處各有一份的欄相同；`CHECK ((status = 'SUCCEEDED') = (external_id IS NOT NULL))`。不另存 `idempotency_key`（修正輪 1，N1）：舊模型要獨立的鍵欄是因為同一列會換鍵，新模型一列一把、不換鍵，鍵與列永遠一對一，所以鍵就是列 ID 的字串，查回用的嘗試 ID 也是它 |
| `send_count`、`called_at` | `send_count` 是這一列送出過幾次，每次送出前在短 transaction 裡加 1；`called_at` 在第一次送出的那個短 transaction 裡寫入，之後不改。`CHECK (send_count >= 0)`、`CHECK ((send_count = 0) = (called_at IS NULL))`。`send_count` 的必要條件：只有第一次送出收到的拒絕才能當成「沒有執行」（重送收到的拒絕可能蓋掉前一次不明的結果）；現在靠 `firstCall` 比對時間差，改成計數。`called_at` 不提前到 insert 時寫（審查第 2 輪 N6，上一版寫 insert 當下、沒有理由）：重送期與「查不到滿最短等待就當沒執行」都從它起算，送出的 job 可能比 insert 晚很多才跑，從 insert 起算會在金流商剛收到請求時就判成沒執行、再發一筆 |

索引：`UNIQUE (payment_order_id) WHERE status IN ('CALLING','ANOMALY')`（同一張訂單同時只有一筆未定的移動，這一條取代預留）、`UNIQUE (kind, external_id)`、給掃描用的 `(updated_at, id) WHERE status = 'CALLING'`。

資料庫表達不了的一條：「撤回合計不超過那筆轉帳」跨列，CHECK 寫不出來。它靠三件事守：在鎖內計算、金流商自己會拒絕（量到：F5）、integration 測試。這句是如實交代，不是另外要加的機制。

不建分錄表（S7 維持）：移動表不是新的表，是把三個地方存的同一種東西合成一張。完整的複式帳本的必要條件（平台收費、多種帳戶、對帳報表）仍不成立。

### 3.2 對平函式（唯一決定動多少錢的地方）

在一個 transaction 裡：

1. 鎖付款列，再鎖訂單列（與現在的 `lockOrder` 同順序）。`released_at` 是空的就結束。
2. 這張訂單有 `CALLING` 或 `ANOMALY` 的移動就結束（它有結果時會再把這張訂單排進佇列）。
3. 金額算不出來才等（Will 2026-12-18，審查 F7）：付款沒有入帳事實，或這筆付款底下有非失敗的退款還沒有入帳金額，就記 `facts_pending` 結束，事實到的時候會再排進佇列。退款的狀態本身不擋：還沒被金流商接受（`PENDING`）或結果不明（`ANOMALY`）的退款，只要金額已知就照第 4 步先扣、其餘照轉。單一幣別下退款的金額在建立時就知道，這一步永遠不會等；跨幣別下退款的入帳金額要金流商接受後才有（量到：F8），沒有入帳金額的才等。
4. 算兩個應得：
   - **保守應得**＝max(分到的入帳淨額 − 這張訂單所有非失敗退款的入帳金額, 0)。非失敗包含 `PENDING`、`REFUNDING`、`SUCCEEDED`、`ANOMALY`。分到的入帳淨額是付款的入帳淨額（入帳毛額 − 金流商手續費，含換匯費；量到 F2 的 `net`）以最大餘數法分給各訂單的那一份，合計等於淨額，讀到入帳事實時算一次、之後不重算（Will 2026-12-18，修訂跨幣別 ADR S3；第二步才有，第一步單一幣別用訂單應收）。
   - **已確認應得**＝max(分到的入帳淨額 − 這張訂單已被金流商接受的退款（`REFUNDING`、`SUCCEEDED`）的入帳金額, 0)。
   - 已移動＝成功的轉帳合計 − 成功的撤回合計。保守應得一定不大於已確認應得，所以下面兩種情況不會同時成立。
   - 已移動小於保守應得：差額＝保守應得 − 已移動（正的，要轉）。
   - 已移動大於已確認應得：差額＝已確認應得 − 已移動（負的，要撤）。
   - 介於兩者之間：差額為零，但有退款還沒被接受；記 `facts_pending` 結束，等退款被接受或失敗。
   - 都不是（差額為零、沒有在等的退款）：清掉 `settle_blocked_reason` 與 `settle_retry_at`，結束。

   為什麼撤回只看已被接受的退款：ADR `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`「退款先退買家、再向賣家收回」（D69）已定「provider 接受退款時才建立撤回」，理由是不能在買家還沒拿到退款前就向賣家收回。F7 的決定講的是「先扣、其餘照轉」，兩者合起來就是：還沒被接受的退款只會讓這次轉得少，不會觸發撤回。之後退款確定失敗，保守應得變大，對平自動補轉。
5. 決定這次要送的移動（種類與金額）：
   - 差額大於零：賣家帳戶未開通就記 `account_inactive` 結束。來源額度＝付款的入帳毛額 − 整筆付款非失敗退款的入帳金額 − 整筆付款的淨移動（別張訂單進行中或待結案的轉帳算已用，進行中的撤回不算已還）；來源額度是金流商以毛額計的上限，不因為應得改用淨額而變。金額＝min(差額, 額度)；額度是零就記 `source_capacity` 結束。
   - 差額小於零（依第 4 步，只會來自已被接受的退款）：挑這張訂單還有剩餘可撤的轉帳（最早的先），金額＝min(−差額, 那筆的剩餘)。一次一筆，完成後重算。
6. 停手（金流商永久拒絕過）：照 3.4 的「停手條件」由移動列判斷；成立就記 `provider_refused` 結束，不發移動。
7. 延後（金流商暫時性拒絕過）：照 3.4 的「延後重送」由移動列算出最早重送時間；還沒到就把它寫進 `settle_retry_at`、原因記 `platform_balance` 或 `provider_throttled`，結束。例外：那一串最新的被拒列上有 `retry_approved_at`（後台按過「重新嘗試」）時不延後，直接進第 8 步送出新的一列；送出之後的下一次拒絕照常退避（往回數的 n 不歸零）。
8. insert 移動列並排一個「送出移動」的 River job，清掉 `settle_retry_at`。原因：這一筆是延後重送（3.4 往回數的 n 不是零）就維持 `platform_balance` 或 `provider_throttled`，等它成功後的那一輪才清，清單不會在每次重送時閃掉；否則轉帳金額小於差額時記 `source_capacity`（從別的值變成它時寫一次 error log）；都不是就清掉。

第 6、7 步只讀移動列，不讀 `settle_blocked_reason`；第 3、4 步把原因覆寫成什麼都不影響它們（審查第 2 輪 N2）。

每一種結束對訂單列三個欄做什麼（審查第 3 輪 T2）。規則一句話：**`settle_retry_at` 只有停在第 7 步時有值，其餘每一種結束都清掉**；清掉沒有損失，下次跑到第 7 步會由移動列重算出同一個時間。

| 在哪裡結束 | `settle_blocked_reason` | `settle_blocked_at` | `settle_retry_at` |
|---|---|---|---|
| 第 1 步：還沒放行 | 不動（一定是空的） | 不動 | 不動（一定是空的） |
| 第 2 步：有未定的移動 | 不動 | 不動 | 不動（一定是空的：建立那筆移動的第 8 步已清掉，之後只有第 7 步會寫，而走得到第 7 步表示沒有未定的移動） |
| 第 3 步：金額算不出來 | `facts_pending` | 原因有變才寫現在 | 清掉 |
| 第 4 步：介於兩者之間 | `facts_pending` | 同上 | 清掉 |
| 第 4 步：差額為零 | 清掉 | 清掉 | 清掉 |
| 第 5 步：帳戶未開通 | `account_inactive` | 原因有變才寫現在 | 清掉 |
| 第 5 步：來源額度是零 | `source_capacity` | 同上 | 清掉 |
| 第 6 步：停手 | `provider_refused` | 同上 | 清掉 |
| 第 7 步：還沒到重送時間 | `platform_balance` 或 `provider_throttled` | 同上 | 寫入算出來的時間（一定在未來） |
| 第 8 步：送出 | 延後重送時維持；轉不滿記 `source_capacity`；否則清掉 | 原因有變才寫現在，清掉原因時一起清 | 清掉 |
| 對平本身出錯到佇列終局（不在函式內，由佇列的 `Fail` 寫，3.4） | `reconcile_error` | 原因有變才寫現在 | 清掉 |

3.1 的 CHECK「`settle_retry_at` 有值時原因必須是 `platform_balance` 或 `provider_throttled`」與每一列相容：只有第 7 步那一列讓它有值。`reconcile_error` 之後，下一次對平（新事實或後台重新嘗試重排）照上表各步覆寫原因：它只在對平跑不起來時才留著；原因是它時第 2 步「不動」代表它會留到那筆未定的移動有結果為止。不會每 30 秒重排：叫醒的查詢只撈 `settle_retry_at` 已到的訂單，被叫醒的那一輪不是在第 8 步送出並清掉，就是在別的步驟結束並清掉；停在第 7 步時寫的一定是未來的時間。

第 8 步的 insert 與排 job 在同一個 transaction 裡，commit 之後才由那個 job 呼叫金流商（單體規則 5）；`called_at` 由那個 job 在第一次送出時寫（3.1）。對平函式本身不呼叫金流商。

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
| 移動被金流商永久拒絕（第一次送出就收到；分界見 3.4 的結果對照表） | 移動列 `FAILED`（原因 `provider_refused`、帶錯誤碼），寫一次 error log，**不自動重試** | 這張訂單（對平在第 6 步依停手條件停住，原因記成 `provider_refused`，不發移動） |
| 移動被暫時性拒絕（429 限流，或轉帳因平台餘額不足被拒；第一次送出） | 移動列 `FAILED`（原因 `throttled` 或 `platform_balance`） | 這張訂單（對平在第 7 步算出最早重送時間，寫進 `settle_retry_at`） |
| 延後重送的時間到了 | 無 | 週期 job 把 `settle_retry_at` 已到的訂單排進佇列 |
| 移動查回證明沒有執行 | 移動列 `FAILED`（原因 `not_found`） | 這張訂單（重算後會再發一筆新的） |
| 後台「重新嘗試」 | 最近一筆被拒的移動列（永久拒絕，或延後重送中最新的暫時性拒絕）寫 `retry_approved_at`；清掉 `settle_retry_at` | 這張訂單 |
| 移動結果不明到查回上限 | 移動列 `ANOMALY`，寫 error log（後台異常監控本來就讀列的狀態） | 無（擋住這張訂單，等人工） |
| 人工結案 | 移動列進 `SUCCEEDED`（帶金流商物件當證據）或 `FAILED` | 這張訂單 |
| 賣家收款帳戶從未開通變成開通 | 無 | 這家店可能還差一筆轉帳的訂單，由事實挑（3.4「帳戶開通後重排哪些訂單」）；帳戶同步在同一個 transaction 裡、發事件之前排進佇列（1.2） |

### 3.4 併發、鎖順序、冪等鍵

- 鎖順序：付款列 → 訂單列 → 移動列 → 退款列。付款列的鎖讓同一筆付款的所有訂單排隊，來源額度是整筆付款共用的（量到：F3），一定要排隊。
- 不需要預留的理由：事實寫入與對平之間可以有新事實進來，那筆移動照舊的金額執行，完成後重算會把差額補上或收回。結果只看最後的事實，不看到達順序。
- 冪等鍵：每一筆移動列一把 UUID，一列一把、**不換鍵**。要用新鍵就是新的一列，由對平函式決定發不發。Stripe 的鍵至少保留 24 小時、參數不同會報錯（文件：docs.stripe.com/api/idempotent_requests 原文），所以金額在 insert 當下定死、之後不改。

**金流商每一種結果落到哪裡（審查 F1；R5 的落地）**

現在的分類（讀程式：`internal/charge/stripe.go` `classifyMoney`、`convergence.go` `classifyCall`）把 429 與 `balance_insufficient` 都歸成「可重試的拒絕」，處理是換新鍵、不限期重試、沒有間隔。新模型保留「這兩種會自己好」的判斷，改掉的是重試的形式（新的一列、有退避、超過 24 小時看得見）。移動的呼叫用下面的分類；退款與建立付款的分類不在這次範圍，照舊。

| 金流商的結果 | 是不是 R5 說的「明確拒絕」 | 移動列 | 鍵 | 對平會不會再發 | 誰在什麼事件解除 |
|---|---|---|---|---|---|
| 成功 | — | `SUCCEEDED` | — | 重算；還有差額就發下一筆 | — |
| 結果不明：逾時、網路錯誤、5xx、401／403（金鑰或權限壞了）、408、不是 `idempotency_error` 的 409 | 不是 | 留在 `CALLING` | 同一把鍵重送；過了重送期改用鍵查回 | 不會（這張訂單有未定的移動，3.2 第 2 步） | 查到就接受；查不到滿最短等待就 `FAILED`（原因 `not_found`），對平重發新的一列；查回連續失敗到上限進 `ANOMALY`，等人工結案 |
| 暫時性拒絕：429 限流；轉帳收到 `balance_insufficient`（平台餘額不足）。而且是這一列第一次送出（`send_count = 1`） | 不是（原因會自己消失，金流商沒有執行） | `FAILED`（原因 `throttled` 或 `platform_balance`） | 這一列結束；重發是新的一列新的鍵 | 會，延後再發，不設次數上限（見下方「延後重送」） | 自動。連續被拒超過 24 小時就出現在後台清單（3.12） |
| 永久拒絕：其餘的 4xx，而且是第一次送出。「其餘」照現有的判斷（讀程式：`backend/internal/platform/stripe/client.go` `Permanent`）：4xx 扣掉 401、403、408、429 與不是 `idempotency_error` 的 409，再扣掉上一列的兩種 | 是 | `FAILED`（原因 `provider_refused`，錯誤碼記在 `provider_error_code`） | 不換鍵、不重送 | 不會：符合下方「停手條件」，對平在第 6 步停住 | 見「停手條件」 |
| 賣家可用餘額不足時的撤回 | — | `SUCCEEDED` | — | 重算 | 不需要。量到（spike F14）：賣家可用餘額是 0 時撤回成功，賣家帳戶變成負餘額；負餘額由金流商照 A6 處理、損失由平台負責。範圍：賣家還有待入帳款項、合計仍是正的；合計也是負的沒有量，那時若被拒，會落到「其他永久拒絕」那一列 |
| 重送（`send_count > 1`）時收到任何拒絕 | 不下結論 | 留在 `CALLING` | 改用鍵查回 | 不會 | 同「結果不明」。理由：前一次送出的結果不明，這次的拒絕不能證明前一次沒有執行 |

「明確拒絕」的分界一句話：**第一次送出就收到、而且原因不會自己消失的拒絕**。結果不明、限流、平台餘額不足都不算，會再送；形式不同（結果不明是同一列同一把鍵，另外兩種是新的一列）。

**延後重送（暫時性拒絕；Will 2026-12-18，審查第 2 輪 N1、N3）**

- 平台餘額不足算暫時性的依據：D69 選「先退買家、後收回」時已寫明代價由它接住（文件：`docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`「平台餘額在『接受退款到撤回落地』之間暫時變低，別的賣家的轉帳以可重試拒絕延後」）；量到 F13：款項可用之後轉帳的門檻是平台的可用餘額加待入帳餘額，每一筆新收款、每一筆撤回落地都會讓它變動。上一版把它改成永久拒絕，與 D69 相反，已改回。
- 限流與平台餘額不足用同一套機制，差別只有移動列與訂單列上的原因。
- 間隔怎麼算：只看與這次要送的移動同一種的列（審查第 3 輪 T7：轉帳被暫時拒絕不該延後收回，反過來也是）。從這張訂單同種類最新的移動列往回數，連續是 `throttled` 或 `platform_balance` 的有 n 列（遇到同種類的別種結果就停），這一串叫「連續被拒的一串」。間隔＝min(1 分鐘 × 2^(n−1), 1 小時)；最早重送時間＝最後那一列被拒的時間 ＋ 間隔。到了上限之後維持每小時一次，**沒有次數上限、不會轉成停手**。
- 記在哪裡：次數與起算時間都由移動列算，不另外存；算出來的時間寫在訂單列的 `settle_retry_at` 當鬧鐘（3.1）。新事實只會讓對平提早跑一次，跑到第 7 步重算出同一個時間、發現還沒到就結束，**不會讓退避歸零**。上一版把退避放在佇列的 `due_at`，而佇列的規則是 `due_at` 取較早的，任何新事實都會把它歸零。
- 誰叫醒：對平佇列的週期 job 每一輪多跑一支查詢，把 `settle_retry_at` 已到的訂單排進佇列。叫醒用不提前 `due_at` 的 upsert：佇列裡已有 `attempts > 0` 的列（對平出錯、正在退避，或正在被處理）就不動它，否則對平出錯回滾後 `settle_retry_at` 一直到期，每 30 秒的叫醒會把退避拉成立刻重試，五次重試約 2.5 分鐘用完進 `reconcile_error`（修正輪 3，CR2）。寫事實時排對平的路徑仍是立刻。
- 為什麼不設上限（上一版是連續 8 列就停手）：限流是整個金流商帳號層級的，不是某張訂單的問題；一次超過 3 小時的限流會把當時所有在動的訂單都推成停手，之後要後台逐張放行。停手的必要條件是「繼續每小時送一次有害」，沒有證據：代價是每張等待的訂單每小時一次呼叫。
- 多久算太久：連續被拒超過 **24 小時**就出現在後台清單。起算時間是「連續被拒的一串」裡最早那一列的建立時間，與退避的 n 同一個來源，由移動列算（審查第 3 輪 T1）。不用 `settle_blocked_at`：原因欄會被別的步驟覆寫再寫回，它會重新起算。走一遍：轉帳在 t 第一次因平台餘額不足被拒（列 A），之後 1、2、4…分鐘各重送一次，到上限後每小時一次，每一筆都被拒；t ＋ 25 小時那一刻，這張訂單同種類最新的列是 `platform_balance`，往回連續的一串最早是 A，A 的建立時間早於 24 小時前，原因欄是 `platform_balance`（第 7 步寫的；重送當下第 8 步也維持），所以出現在清單。中間有一筆成功，那一串就斷了，重新起算。依據：D69 說的缺口是「接受退款到撤回落地」，正常是幾秒到幾分鐘（依本設計推得：撤回在退款被接受後由下一輪對平送出；沒有量）；超過一天還沒過，就不是那個缺口，是平台餘額結構性不足（例如全額退款時金流商不退手續費，累積起來；Will 已接受這個代價），要有人把錢補進平台餘額，後台看得到才有人做。用 24 小時也讓清單只有一條時間規則（與等事實、R7 相同）。24 這個數字本身沒有量測依據（推測），上線後看實際分布調整。
- 平台餘額結構性不足時，所有放行的訂單都會在這裡等，每張每小時送一次。量大到自己造成限流時，改成先讀平台餘額再決定送不送（觸發重審；現在不做，必要條件沒有成立）。
- 不做：不拆成較小的金額先轉一部分。量到 F13 小金額會過，但要先知道平台餘額才知道拆多少，是另一支讀取與另一種部分轉帳的狀態；必要條件是「先拿到一部分對賣家有價值」有人提出，沒有。
- 範圍：只有轉帳。撤回收到 `balance_insufficient` 沒有量到（F14 的範圍限制），落在永久拒絕那一列。
- 錯誤碼是推測（審查第 3 輪 T5）：F13 只記下拒絕的訊息文字，沒有記錯誤碼；本文凡是寫「平台餘額不足的轉帳會收到 `balance_insufficient`」的地方都是依現有程式的分類推測（讀程式：`internal/charge/stripe.go` 把這個錯誤碼歸成可重試），第二步開工時補量。第一步不受影響：分類寫在 port 這一層（「平台餘額不足」是 port 的一種結果），假金流商直接回這種結果；Stripe 的哪個錯誤碼對到它是 adapter 的事。量到的錯誤碼不同時只改 adapter 的對照。

**停手條件（永久拒絕；審查第 2 輪 N2）**

停手不存成狀態，每次對平在第 6 步由移動列算。取這張訂單「最近一筆有確定答案的移動」L：狀態是 `SUCCEEDED`，或 `FAILED` 而且原因是 `provider_refused`。`not_found`、`throttled`、`platform_balance`、`resolved_failed` 的列跳過，它們不是金流商對這種移動的確定答案。下面四項都成立才停手：

1. L 存在，而且是 `provider_refused`。
2. L 的 `retry_approved_at` 是空的（沒有人放行過這一筆）。
3. 這次要送的移動與 L 同一種（都是轉帳，或都是撤回）。
4. 這次要送的金額不小於 L 的金額。

解除不需要清任何欄，都是上面某一項變成不成立：

- **事實讓那一筆不再需要**：方向相反、差額為零、或要送的金額比被拒的小，第 3 或第 4 項不成立，照常往下做。事實之後又反轉回來，四項重新成立，照樣停手，因為 L 一直在。
- **後台「重新嘗試」**：在 L 上寫 `retry_approved_at`（第 2 項不成立）並把訂單排進佇列。再送一次又被永久拒絕，是新的一列、新的 L，重新停手。它是 R5「等人工」的入口，與清單一起在第一步做（Will 2026-12-18，審查 F4），契約與畫面見 3.12。
- **之後有一筆移動成功**：L 不再是最近一筆有確定答案的移動（第 1 項不成立）。金流商收下了後來的移動，先前的拒絕不再代表現況。

上一版的第 3 種解除（賣家帳戶重新開通時自動解除「錯誤碼屬於收款帳戶狀態」的拒絕）**不做**（審查第 2 輪 N7，在設計階段定案）：現有的分類沒有任何一個錯誤碼被歸成帳戶狀態（讀程式：`internal/charge/stripe.go` 只點名 `balance_insufficient` 一個錯誤碼，其餘只看 HTTP 狀態），列不出清單。會走到的情況是本機的帳戶快照還寫著已開通、金流商那邊已經停用的那一小段時間；這種訂單停在 `provider_refused`、出現在後台清單，由後台放行。觸發重審：清單上出現成批、同一個帳戶狀態錯誤碼的訂單。帳戶開通時重排 `account_inactive` 的訂單是另一件事，照做（1.2、3.3）。

走一遍審查舉的例子：轉 670 被永久拒絕（L＝轉帳 670，原因記 `provider_refused`）→ 買家申請全額退款（`PENDING`）：保守應得 0、已確認應得 670、已移動 0，介於兩者之間，第 4 步把原因覆寫成 `facts_pending` 結束 → 退款失敗：保守應得 670，差額 ＋670，第 5 步要送轉帳 670；第 6 步：L 是 `provider_refused`、沒有放行過、同是轉帳、670 不小於 670，四項都成立，停手，原因記回 `provider_refused`。**不重發**。原因欄中間被覆寫過不影響結果。

被拒之後佇列那一列正常清掉（對平成功跑完、結論是「停手」或「延後」），不會被反覆撿到。

**帳戶開通後重排哪些訂單（審查第 3 輪 T4）**

不用 `settle_blocked_reason = 'account_inactive'` 挑：那一欄只供呈現，而且對平在第 5 步讀到「未開通」、還沒 commit 時帳戶同步剛好查完，這張訂單之後才寫上原因，就沒有人會再叫醒它。改成由事實挑，帳戶同步只在快照把轉帳能力從未開通變成開通時呼叫：

```sql
SELECT o.id FROM payment.payment_orders o
WHERE o.store_id = 這家店 AND o.released_at IS NOT NULL
  AND o.amount - (這張訂單非 FAILED 的退款合計) > (這張訂單 SUCCEEDED 的移動淨額：轉帳減收回)
```

- 為什麼是這個條件（修正輪 1，D1）：帳戶未開通只會擋住正的差額（收回不看帳戶有沒有開通），而保守應得大於已移動，就是 3.2 第 4 步會算出正的差額的充分必要條件，不看原因欄、不看時間先後。上一版用「從來沒有轉成功過，或有退款失敗得晚於最新一筆成功的移動」兩個分支推測，隨機事件序列測試（序列加入帳戶停用與開通）在固定種子 2 找到漏洞：退款失敗與最新一筆成功的移動同時間時第二個分支不成立，這張訂單停在未開通、開通後沒有人叫醒它。改成事實條件之後，挑多了沒有害處（對平算出差額為零就結束）。
- 守這個條件的測試：5.5 的隨機事件序列（60 個種子跑過）；另有決定性測試覆蓋「已轉過一部分、退款失敗、帳戶停用再開通」。
- 索引：3.1 的 `payment_orders (store_id) WHERE released_at IS NOT NULL` 與 `movements (payment_order_id, created_at)`。
- 不排除「已經在佇列裡」的訂單，一律 upsert（`seq` 加 1），這是與對平交錯時不會漏的關鍵。對平讀到未開通、還沒 commit 時：帳戶同步的 upsert 若先碰到佇列那一列，對平的 `Finish`（`seq` 與認領時相同才刪）要等帳戶同步 commit，之後條件不成立、刪不到，這一列留著重跑，重跑時讀到已開通；對平的 `Finish` 若先刪，帳戶同步的 upsert 要等對平 commit，之後插入新的一列，這一列在帳戶同步 commit 後才看得到，那時再跑也讀到已開通。對平先 commit 完的，訂單符合上面的事實條件，會被挑到。這段是依 `workqueue` 與 Postgres 列鎖的行為推演（推測，沒有執行），第一步加一個 integration：對平停在第 5 步時讓帳戶開通，最後這張訂單有轉帳。

**對平用哪一個佇列（審查 F2）**

用 repo 已有的 `backend/internal/platform/workqueue`，不用 River 的唯一 job，也不自建 `settle_dirty_at`。

- River 唯一 job 不成立的原因（讀程式：`backend/internal/platform/jobs/unique.go` `UnfinishedStates` 含 `running`）：對平 job 執行中進來的新事實，排 job 會被當成重複略過；對平在移動成功後要再觸發同一張訂單，也會被自己擋掉。漏掉的只能等週期掃描。
- `workqueue` 已經有需要的性質（讀程式：`workqueue.go` `settle`、`rearm`；`rating_queue.sql`）：待辦是一列，帶 `seq`；處理前認領並記下當時的 `seq`；處理完的 `Finish` 是「`seq` 與認領時相同才刪掉這一列」，刪不到就 `Rearm`（過 `RerunDelay` 再跑一次）。catalog 的補貨與 review 的評分重算都是這個用法。

設定與清除規則：

| 動作 | 規則 |
|---|---|
| 設定 | 3.3 每一種事件在寫事實的同一個 transaction 裡 upsert `settle_queue`：`seq = seq + 1`、`due_at` 取較早的（金流商拒絕之後的退避不放在這裡，見「延後重送」）、`failed_at` 清空、`attempts` 在原本已停止時歸零（與 `RequestRatingRecompute` 同形） |
| 認領 | 週期的 River job 每 30 秒 `Drain` 一次（與 catalog、review 相同的間隔），`FOR UPDATE SKIP LOCKED` 加租約，同一張訂單不會同時被兩個 worker 處理 |
| 處理 | 3.2 的對平函式，連同 `Finish` 在同一個 transaction 裡（`workqueue` 的 `Tx`）；只寫資料庫 |
| 清除 | `Finish`：`DELETE … WHERE seq = 認領時的 seq AND claim_token = 這次的租約`。刪到就結束 |
| 處理中被碰到 | `Finish` 刪到 0 列，`Rearm`（`RerunDelay` 是 0），下一次掃描再跑 |
| 對平本身出錯 | `Fail`：退避後重試，到 `MaxAttempts` 記 `failed_at` 並寫 log，同一個 transaction 在訂單列寫 `settle_blocked_reason = 'RECONCILE_ERROR'`（修正輪 1，S1），進後台清單，「重新嘗試」可以重新打開（重排佇列）；任何新事實也會把它重新打開 |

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
- 必要條件：有人會在金流商後台直接撤回。沒有發生過的紀錄；舊實作把它當成會發生。不做的後果是具體的：結案成功後「已移動」比金流商上的實際多，對平會少補，或去撤一筆其實已經撤掉的錢而被拒、依停手條件停住。所以不是「不做也沒事」。
- port 的改動：加 `ListReversals(ctx, externalTransferID) ([]ReversalSnapshot, error)`（Stripe 有列出一筆轉帳所有撤回的 API）。結案成功時 `verifyEvidence` 呼叫它，把本系統沒有紀錄的撤回各補成一筆 `SUCCEEDED` 的 `REVERSAL` 列（帶外部 ID），並核對清單合計等於 `ReversedAmount`，不相等就拒絕結案。
- 範圍：第一步 多動 `backend/internal/platform/stripe`（client 加一支讀取）、Stripe adapter、假金流商。它算在第一步牽動的 8 處裡（5.5）。5.1 原本寫的「port 不變」因此不成立，已改。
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

移動列沒有訂單幣別的金額之後，明細改成兩種列：事實列（訂單收入、手續費、退款）與移動列（轉帳、收回）。

**2026-12-18 追加的決定（Will，四題都照建議；儲存與寫入點在 3.14）**：

1. 明細的每一列都是一件已經成立的錢的事實。被金流商拒絕、送出中、結果不明的呼叫不是明細列；等待中的金額只由「待補或待收回」表達。列不再有狀態，`EarningsEntryStatus` 與 `EarningsEntry.status` 從契約刪掉。對平 ADR R6 的「每筆移動一列」指的是每筆成功的移動。
2. 明細存成實體、只增不改的分錄表（只新增，不修改、不刪除；出錯就再記一筆反向的），不再由運作表即時 UNION。自成一步 2b5a3d1b，排在 2b5a3d1c 之前。對平照舊從事實表算，不讀分錄。
3. 退款在金流商接受之後才列（狀態 `REFUNDING` 或 `SUCCEEDED`，與 `RefundTotals` 的 `accepted` 同一個定義）。已經列出的退款之後失敗，多記一筆正數的「退款失敗退回」，原本那一列不刪不改。這一點修訂本節原本的「失敗的退款不列」：從沒被接受過的退款仍然不列，被接受過又失敗的會留下一負一正兩列。
4. 清單頁的全店「尚未轉入」合計這一步不做。去向：做賣家端收入頁面的那一步（website 目前沒有任何地方用到收入明細，計畫裡還沒有這一頁的步驟）。觸發：那一步開工時加一個回全店合計的欄位，從事實表算（與 `outstanding_amount` 同一個算式逐張加總），不從分錄算。

依據（業界基線，讀文件）：Stripe 的餘額異動紀錄「We create them for every type of transaction that comes into, or flows out of, your Stripe account's balance」，列的狀態只有 `available`、`pending`，錢動了之後才失敗是另記一筆反向的列（`transfer_failure`、`payout_failure`、`refund_failure`）（docs.stripe.com/reports/balance-transaction-types、docs.stripe.com/api/balance_transactions/object 原文）；平台轉帳被拒是「fails with an error」，要平台自己重送（docs.stripe.com/connect/separate-charges-and-transfers 原文）。Adyen、Shopify、Etsy 的賣家明細也只列銷售、費用、退款與實際的撥付，撥付失敗是一個帶狀態的撥款物件或一筆退回的入帳，不是每次重試一列（摘要，字面沒有逐字核對）。

改動前的根因（讀程式，2b5a3d1a 落地後的 dev）：`SellerListEarnings` 是 `payment_orders`、`refunds`、`movements` 三支 UNION；移動那一支沒有篩狀態，而移動表的一列是一次帶冪等鍵的呼叫，所以平台餘額不足時賣家每小時多看到一列失敗的轉帳；退款那一支的條件是 `status <> 'FAILED'`，還沒送到金流商（`PENDING`）與結果不明（`ANOMALY`）的退款也列成已完成，之後失敗整列消失。

明細的列：

| 列 | 店家幣別（主要） | 入帳幣別（附帶） | 一句話 |
|---|---|---|---|
| 訂單收入 | ＋訂單金額 | ＋分到的入帳毛額 | 這張訂單賣了多少 |
| 金流手續費 | 不顯示（手續費只有入帳幣別，量到：F2） | −分到的手續費（分到的毛額 − 分到的淨額） | 金流商收走的處理費與換匯費（Will 2026-12-18：由賣家負擔） |
| 退款 | −退款金額 | −這筆退款實際扣的入帳金額 | 退了多少；金流商接受之後才列 |
| 退款失敗退回 | ＋退款金額 | ＋那筆退款原本扣的入帳金額 | 之前列出的一筆退款後來失敗，錢沒有退給買家；與原本那一列一負一正 |
| 小計 | 訂單金額 − 退款 | 應得＝max(毛額 − 手續費 − 退款, 0) | 退款超過淨額時應得是 0，不會是負的：金流商不退的手續費由平台負擔（Will 已接受的代價），不向賣家收 |
| 轉帳與收回（每筆成功的移動一列） | 不顯示 | ＋轉帳或 −收回 | 錢實際什麼時候動的；沒有成功的呼叫不列 |
| 待補或待收回（有才顯示） | 不顯示 | 讀取時算的「應得 − 已移動」；事實不齊時只顯示原因 | 還差多少沒動、為什麼 |

「金流手續費」列在第二步才有（第一步單一幣別沒有入帳事實，手續費無從得知）；`EarningsEntryType` 在第二步加 `FEE`，金額為負。店家幣別那一側沒有手續費的數字，所以店家幣別的小計不含手續費、入帳幣別的小計含，兩組數字不再成比例；要不要另外顯示換算成店家幣別的手續費，留給原計畫 2b5a3d2（金額契約與消費端）決定。

賣家端看得到的原因（Will 2026-12-18 照建議，第 7 節 N5-2；用字仍是草案，實作前要 Will 確認字面）。賣家端不給內部原因，只分「賣家要做事」與「不用做事」兩種：平台餘額不足、金流商拒絕、來源額度這些是平台內部的狀況，賣家不能處理，也不該看到。

| 位置 | zh-TW | en |
|---|---|---|
| 列：訂單收入 | 訂單收入 | Order revenue |
| 列：金流手續費 | 金流手續費 | Payment processing fee |
| 列：退款 | 退款 | Refund |
| 列：轉帳 | 轉帳 | Transfer |
| 列：收回 | 收回 | Reversal |
| 列：退款失敗退回（2b5a3d1b 新增；草案，實作前要 Will 確認字面） | 退款失敗退回 | Refund failed |
| 待補（正數） | 尚未轉入 | Not yet transferred |
| 待收回（負數） | 待收回 | To be recovered |
| 金額算不出來 | 金額計算中 | Calculating |
| 原因 `PAYOUT_ACCOUNT_INACTIVE`（對應內部的 `account_inactive`） | 收款帳戶尚未開通，開通後會自動轉入。 | Your payout account isn't active yet. We'll transfer this once it's active. |
| 原因 `PROCESSING`（其餘五種內部原因） | 處理中，你不需要做任何事。 | Processing. No action needed on your side. |

用語表目前沒有賣家收入明細的詞（讀文件：`docs/conventions/user-facing-terminology-glossary.md` 的「轉帳」「收回」只標 admin 異常監控），上表的英文沒有對過用語表的既有英文詞，實作前要對。

列種類的契約名稱與去向見 3.13。畫面用字依用語表：移動的兩種叫「轉帳」與「收回」，不用「撥付」「撥款」（用語表的「撥款」專指金流商把賣家帳戶餘額匯到銀行）。符合 S6（店家幣別為主、兩種幣別各自加總）。每一列都對得到一件賣家認得的事；現在的 `TOP_UP` 列要解釋「之前有一筆退款扣過又失敗了」。這會改 `EarningsEntryType`，是契約與畫面的改動，列為要你決定的題目。website 目前沒有任何地方用到收入明細（讀程式：`rg 'EarningsEntry|EARNINGS_ENTRY' website admin` 只有 admin 的異常頁命中別的 enum），消費端只有 `httpapi/seller/payment.go`。

### 3.10 換成以訂單幣別入帳的金流商後剩下什麼

入帳金額等於訂單金額、匯率是 1；分到的毛額等於訂單金額；來源額度那一步永遠不會壓到。金流商照樣收手續費，所以淨額基數與「金流手續費」列原樣留著。對平函式、移動表、收斂做法、明細都原樣留著，明細的兩組數字變成同一種幣別。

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

**手續費由賣家負擔之後候選 1 的數字（Will 2026-12-18；全部手算，沒有執行）**

上面那張表是選候選時的比較，基數是毛額 1005（原 S3），保留當紀錄。決定改成淨額基數後，候選 1 那一欄重算如下。設定：訂單 333 TWD，入帳毛額 1005、手續費 69、淨額 936（量到 F2 的同一筆收款），一筆付款只有這一張訂單，所以分到的淨額是 936。退款扣的入帳金額沿用上表。

| 例 | 情境 | 移動 | 最後留在賣家手上（＝應得） | 落在平台的 |
|---|---|---|---|---|
| 1 | 轉 936 後退 111（扣 335） | 轉 936、撤 335 | 601 | 0 |
| 2 | 轉 936 後分三次退完（扣 335、335、336） | 轉 936、撤 335、撤 335、撤 266 | 0 | 70（退款共扣 1006，收回 936；手續費 69 加捨入 1） |
| 3 | 轉帳前退 111（扣 335）→ 轉 601 → 再退 222（扣 668） | 轉 601、撤 601 | 0 | 67（退款共扣 1003，淨額 936） |
| 4 | 退款 A 111 進行中 → 轉 601 → A 失敗、補轉 335 還在送 → 全額退款 B（扣 990） | 轉 601、轉 335，等它有結果後撤 601、撤 335 | 0 | 54（990 − 936） |
| 5 | 轉帳前全額退（扣 990）→ 應得 0、不轉 → 退款失敗、轉 936 → 再全額退（扣 1000） | 轉 936、撤 936 | 0 | 64 |
| 6 | 同例 4，但補轉的 335 被金流商永久拒絕 | 轉 601；335 被拒後停手；B 被接受後差額是負的（方向相反，不受停手影響），撤 601 | 0 | 54 |
| 7 | 應轉 601，來源額度只剩 596（同一筆付款有別張訂單時才會發生，這裡是假設）→ 轉 596 → 再退 111（扣 335） | 轉 596（待補 5）、撤 330 | 266 | 0 |

讀法：

- 全額退款的訂單賣家最後是 0，平台賠掉金流商不退的手續費與匯差，就是 Will 接受的那一筆代價（例 2–6）。部分退款時手續費全數留在賣家那一側（例 1）。「金流商不退手續費」是 Will 給的前提，部分退款時退不退沒有量（第 8 節）。
- 例 7 在淨額基數下比原來少見：轉給賣家的合計不超過淨額，來源額度以毛額計，中間隔著整筆付款的手續費；要別張訂單的退款因匯率上升多扣的金額超過這個差距才會壓到（推測，手算）。`source_capacity` 與 S5 仍要留，只是更少走到。
- 上一張表「候選 1 每一例最後都等於應得」的結論不變。

### 3.12 後台「待補／待收回的訂單」清單與「重新嘗試」（Will 2026-12-18，審查 F4）

放在後台既有的「異常監控」頁，與付款、退款、移動三個異常清單並列。歸第一步。

**`MoneyAnomaly` 整個刪除，判斷如下**

- Will 已決定：額度短少、金流商拒絕、等事實超過 24 小時這三種不再發事件，只留 error log，由這張清單讀列上的狀態。
- 其餘的發送點是「移動、退款、付款進 `ANOMALY`」與「金流商其實執行了、列卻已經不在等待狀態」。事件的必要條件是有訂閱者要在同一個 transaction 裡做事，或有通知管道要靠它送出。兩者都不成立：整個 repo 沒有正式訂閱者（第 6 節，量到）；後台異常監控本來就是用列表查詢讀 `ANOMALY` 的列（讀程式：`ListPayments`、`ListPaymentTransfers`、`ListPaymentRefunds` 的狀態篩選與 `anomaly_only`）；告警在計畫 N11 定的是先寫 error 結構化 log，機制延後到上線前。所以這些也刪。
- 刪掉之後唯一沒有列狀態可讀的是「金流商其實執行了、列卻已經被記成沒執行」（查回判定查無之後才收到成功，或人工結案成失敗之後才查到成功）。新模型下不留成只有 log 的狀態：金流商的回應與這一列的鍵、金額都對得上時，把這一列改記 `SUCCEEDED`（證據就是金流商的回應）、寫 error log、排進對平。對平若在這期間已經補發過一筆，「已移動」會大於應得，照第 5 步挑一筆收回，不需要人介入。對不上的（金額或幣別不符）進 `ANOMALY`，與現在相同。
- 連帶要改的：測試裡訂閱 `MoneyAnomaly` 來斷言的地方（`charge_integration_test.go` 等 5 個測試檔）改成斷言列的狀態；`mutation/b2-step3a.json`、`mutation/b2-step3c-prime.json` 裡以它為目標的條目；規格 `backend/docs/modules/payment/` 三份、`backend/docs/modules/ordering.md`、ADR S5 與 R5 的「告警一次」文字（改成 error log）。這些檔不在本設計稿的修改範圍，列在這裡給執行的人。
- 觸發重審：上線前設計告警機制（N11）時，若它需要在 transaction 內拿到這些情況，再依那時的消費端設計事件。

**清單的查詢條件**

```sql
SELECT … FROM payment.payment_orders o
WHERE o.settle_blocked_reason IS NOT NULL
  AND (
    o.settle_blocked_reason NOT IN ('facts_pending', 'platform_balance', 'provider_throttled')
    OR (o.settle_blocked_reason = 'facts_pending' AND o.settle_blocked_at < now − 24 小時)
    OR (o.settle_blocked_reason IN ('platform_balance', 'provider_throttled')
        AND (這張訂單連續被拒的一串裡最早一列的 created_at) < now − 24 小時)
  )
  AND (篩選：原因、訂單編號)
  AND (o.settle_blocked_at, o.id) > (分頁游標)
ORDER BY o.settle_blocked_at, o.id
LIMIT …
```

- 索引：3.1 的 `(settle_blocked_at, id) WHERE settle_blocked_reason IS NOT NULL`。卡住的訂單是少數，部分索引很小。
- 金額不存，每一列在讀取時算（3.1）：一頁的訂單各算一次「應得 − 已移動」，用的是同一筆付款底下的退款與移動，沿用對平函式的同一段計算，不另寫一份算式。事實不齊算不出來時金額留空。
- 「最近一次被拒」讀這張訂單最近一筆 `FAILED` 而且原因是 `provider_refused`、`throttled` 或 `platform_balance` 的移動列。`not_found`（查回證明沒有執行）與 `resolved_failed`（人工結案）不算，那不是金流商的拒絕。
- 三種「在等」的原因（等事實、平台餘額不足、限流）滿 24 小時才列出來，依據見 3.4「延後重送」；其餘原因一發生就列。等事實用 `settle_blocked_at` 算；平台餘額不足與限流用移動列算（審查第 3 輪 T1）：取這張訂單最新一筆移動的種類，在同種類的列裡從最新往回、連續是 `throttled` 或 `platform_balance` 的那一串，取最早一列的 `created_at`。只對原因是這兩種的訂單算（先用部分索引縮到卡住的少數訂單，再用 `movements (payment_order_id, created_at)` 讀每張的最新幾列），不需要新的索引。這兩種原因的「開始時間」欄也顯示這個時間。
- 排序與分頁仍用 `(settle_blocked_at, id)`。原因被覆寫再寫回的訂單 `settle_blocked_at` 會變新、排到後面，只影響順序，不影響列不列。
- 第一步會出現的原因是 `account_inactive`、`provider_refused`、`platform_balance`、`provider_throttled`、等退款被接受的 `facts_pending`；`source_capacity` 與等入帳金額在第二步才有。
- `account_inactive` 不進清單（Will 2026-12-18 照建議，第 7 節 N5-1）：改在既有的收款帳戶頁顯示這家店有幾張訂單在等帳戶開通，清單的查詢條件多一個 `<> 'account_inactive'`。起草時的考量如下。它不在 Will 列舉的三種裡，是起草者放進來的：同樣是「差額不是零卻動不了」。不利的事實（審查第 2 輪）：一家店的收款帳戶被停用時，它每一張已放行的訂單都會進清單；後台對這個原因沒有動作可做（「重新嘗試」只是提早重算）；後台已有收款帳戶頁。建議不進清單：改成在既有的收款帳戶頁顯示「這家店有幾張訂單在等帳戶開通」，查詢條件多一個 `<> 'account_inactive'`。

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
| `reason` | `SettlementBlockedReason` | 新列舉，放在 `api/hawkr/payment/v1alpha1/payment.proto`：`FACTS_PENDING`、`ACCOUNT_INACTIVE`、`SOURCE_CAPACITY`、`PROVIDER_REFUSED`、`PLATFORM_BALANCE`、`PROVIDER_THROTTLED`、`RECONCILE_ERROR`；顯示文字走共用文案目錄。只給後台用，賣家端用另一個較小的列舉（3.9、3.13） |
| `blocked_time` | Timestamp | `settle_blocked_at`；原因是平台餘額不足或限流時是連續被拒的一串裡最早一列的時間 |
| `outstanding_amount` | optional int64 | 帶正負：正的是待補、負的是待收回；算不出來時不帶。第二步金額契約改成 Money 時跟著改 |
| `last_refused_movement` | optional `PaymentMovement`（3.13） | 最近一次被金流商拒絕的移動（定義見上方查詢條件）；沒有就不帶 |

`RetryOrderSettlement` 的行為：鎖付款列與訂單列；`settle_blocked_reason` 是空的回 `FailedPrecondition`；3.4 的停手條件現在成立時，或正在延後重送時，在那一筆被拒的移動列寫 `retry_approved_at`（延後重送中的那一筆寫了之後，3.2 第 7 步不再延後，立刻送出，這才是「等重送的不必等到鬧鐘」）；清掉 `settle_retry_at`；原因是 `RECONCILE_ERROR` 時不重算、只重排佇列；一律把訂單排進對平佇列。對其他原因按下去只是提早重算一次，不會多動錢。

**畫面每一欄的用字（admin 只有 zh-TW；依 `docs/conventions/user-facing-terminology-glossary.md`：轉帳、收回、異常、結案、收款帳戶、店家）**

| 位置 | 用字 |
|---|---|
| 清單標題 | 待補／待收回的訂單 |
| 清單說明 | 已可轉帳、但應轉給店家的金額與實際轉出的金額不一致，而且系統目前無法自動處理的訂單。 |
| 欄：訂單 | 訂單編號 |
| 欄：店家 | 店家 |
| 欄：原因 | 原因 |
| 原因的值 | `RECONCILE_ERROR`：系統處理失敗（對平反覆出錯、已停止自動重試，用字暫定）；`PROVIDER_REFUSED`：金流商拒絕；`PLATFORM_BALANCE`：平台餘額不足（自動重試中）；`PROVIDER_THROTTLED`：金流商限流（自動重試中）；`SOURCE_CAPACITY`：來源額度不足；`ACCOUNT_INACTIVE`：收款帳戶未開通；`FACTS_PENDING`：等待金流商資料 |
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
| `PaymentTransfer` 訊息與它的 `reversed_amount` | 一張訂單可以有多筆轉帳；撤回是自己的一列 | 改成 `PaymentMovement`：`id`、`payment_id`、`payment_order_id`、`order_no`、`store_id`、`kind`、`target_movement_id`（收回才有）、`amount`、`status`、`external_id`、`failure_reason`、`provider_error_code`（被金流商拒絕的列才有）、`create_time`。`reversed_amount` 刪除，要看一筆轉帳被收回多少就看以它為對象的收回列 |
| 後台的 `ListPaymentTransfers` | 回的是 `PaymentTransfer` | 改成 `ListPaymentMovements`：篩選 `status`、`kind`、`order_no`，回 `PaymentMovement`。異常監控頁的「轉帳」清單換成「轉帳與收回」清單 |
| `PaymentTransferStatus`（`PENDING`、`SUCCEEDED`、`FAILED`、`ANOMALY`） | 沒有「請求已記下、還沒呼叫」的列了 | 改成 `PaymentMovementStatus`：`CALLING`、`SUCCEEDED`、`FAILED`、`ANOMALY` |
| `PaymentReversalStatus`、`PaymentTopupStatus`（各 7 個值） | 對應的狀態機不存在 | 刪除 |
| 新增 | — | `PaymentMovementKind`：`TRANSFER`、`REVERSAL` |
| 異常種類 `TRANSFER`、`REVERSAL`、`TOPUP`（`PaymentAnomalyKind`） | 補轉就是轉帳，分不出「哪一筆算補差額」 | 三個值刪除，換成一個 `MOVEMENT`；`ResolvePaymentAnomaly` 以移動列的 ID 結案。種類剩 `PAYMENT`、`REFUND`、`MOVEMENT`（第 7 節題 4） |
| 「一張訂單最多一筆有效轉帳」（後台以訂單查轉帳時預期一筆） | 補轉讓一張訂單有多筆 | 清單本來就是分頁的列表，改成列出全部；admin 的 `payment-lists.ts` 不得再假設一筆 |
| `EARNINGS_ENTRY_TYPE_TRANSFER`、`REVERSAL`、`TOP_UP`（`EarningsEntryType`） | 明細改成事實列加移動列（3.9） | 改成四個值：`ORDER`（訂單收入）、`REFUND`（退款）、`TRANSFER`（轉帳）、`REVERSAL`（收回）；`TOP_UP` 刪除，補轉顯示成一筆轉帳。第二步再加 `FEE`（金流手續費，金額為負；3.9）。`EarningsEntry.amount` 的正負：`ORDER`、`TRANSFER` 為正，`REFUND`、`REVERSAL` 為負。單一幣別這一步四種列是同一種金額；第二步之後依 3.9 分成店家幣別與入帳幣別兩組 |
| `EarningsEntryStatus` | 事實列沒有「處理中」 | 2b5a3d1a 落地時值不變（`ORDER`、`REFUND` 一律 `COMPLETED`；移動列 `CALLING`、`ANOMALY` 對 `PENDING`，`SUCCEEDED` 對 `COMPLETED`，`FAILED` 對 `FAILED`）。**2b5a3d1b 刪除**（Will 2026-12-18）：明細只列已成立的事實，這個欄位永遠是 `COMPLETED`，見下方「2b5a3d1b 的契約破壞」 |
| 新增在單張訂單的收入（`OrderEarnings`） | — | `optional int64 outstanding_amount`（帶正負）與原因，對應 3.9 的「待補或待收回」。原因的形狀（Will 2026-12-18 照建議，第 7 節 N5-2）：不把後台的 `SettlementBlockedReason` 給賣家，另設賣家端的 `EarningsHoldReason`，只有 `PAYOUT_ACCOUNT_INACTIVE`（賣家要去開通收款帳戶）與 `PROCESSING`（其餘五種內部原因，賣家不用做事）兩個值；用字草案在 3.9。另外兩個選項：只給金額不給原因（賣家看不出是不是自己要處理）；六種內部原因都給（把平台餘額不足、金流商拒絕這些內部狀況給到賣家端） |
| legacy `GrantPayment` 回 `tr.Amount`、`tr.CreatedAt`（`backend/internal/legacy/paymentserver/server.go` `GrantPayment`） | 撥款請求記下時可能還沒有任何移動列 | 模組方法 `RequestPaymentTransfer` 改名 `ReleaseOrderSettlement`，回 `{Amount, ReleasedAt}`：`Amount` 是當下的保守應得（單一幣別下一定算得出來），`ReleasedAt` 是 `released_at`。`GrantPayment` 的 `Amount`、`GrantedAt` 改填這兩個值。重複呼叫回同一個 `ReleasedAt`。legacy server 在步驟 9 整個刪除 |
| `RequestPaymentTransfer` 的同步拒絕 | 請求改成先記下 | 付款未入帳仍同步回 `FailedPrecondition`（沒付款的訂單不能放行）；賣家帳戶未開通不再拒絕，記下並標 `account_inactive`；已全額退款不再拒絕，回 `Amount` 0（與計畫 N5「全額退款仍走到完成、轉帳 0 略過」一致） |
| 模組對外的 `CreatePaymentTransfer`、`ReversePaymentTransfer`、`TopUpPaymentTransfer`、`EnqueueRefundReversal`、`ListPaymentTransfers` | 三種 job 與三種物件不存在 | 前四個刪除，換成一個送出移動的 job 入口；`ListPaymentTransfers` 改成 `ListPaymentMovements` |
| 文案目錄裡 `PaymentReversalStatus`、`PaymentTopupStatus`、`PaymentTransferStatus`、異常種類、`EarningsEntryType` 的鍵 | 列舉變了 | 隨列舉刪除或改名，新增 `PaymentMovementStatus`、`PaymentMovementKind`、`SettlementBlockedReason` 的鍵（`make uitext` 生成，`check-enum-text` 守） |

**2b5a3d1b 的契約破壞（逐項；`api/buf.yaml` 設了 `ignore_unstable_packages`，`buf breaking` 不檢查 `v1alpha1` 套件，所以這裡是唯一的清單）**

| 位置 | 改動 | 消費端 |
|---|---|---|
| `api/hawkr/payment/v1alpha1/payment.proto` 的 `enum EarningsEntryStatus`（4 個值） | 整個刪除 | `backend/internal/httpapi/seller/payment.go` 的對照（1 處）與測試（6 處）；文案目錄 zh-TW、en 各 3 個鍵；生成物 |
| 同檔 `message EarningsEntry` 的 `status`（欄位 5） | 刪除，欄位號碼不重用（`reserved 5`） | 同上 |
| 同檔 `enum EarningsEntryType` | 加一個值 `EARNINGS_ENTRY_TYPE_REFUND_FAILED = 5`（退款失敗退回，金額為正）。2b5a3d1c 再加 `FEE` | `httpapi/seller/payment.go` 的種類對照；文案目錄加 1 個鍵（`check-enum-text` 會要求） |
| `ListMyEarnings`、`GetMyOrderEarnings` 的語意（`api/hawkr/seller/v1alpha1/seller.proto`，訊息形狀不變） | 不再回失敗、送出中、結果不明的移動；退款在被接受後才出現；`create_time` 是這一列記下的時間（訂單收入那一列不再是付款時間，見 3.14「ID、排序、分頁」）；`net_amount` 的定義不變（轉帳與收回列的合計），但不必再篩狀態 | 模組規格 `backend/docs/modules/payment/charges.md` 的收入明細一段要改 |
| admin、website | 沒有消費端（量到：`rg -c -i earnings admin website` 零命中） | 無 |

---

### 3.14 賣家收入分錄（計畫 2b5a3d1b；Will 2026-12-18）

**一句話**：明細的來源從「讀的時候把三張運作表 UNION 起來」換成「事實成立的當下，在同一個 transaction 裡多寫一列分錄」。分錄只有 INSERT，沒有 UPDATE 與 DELETE。對平（3.2）完全不動，照舊從付款、退款、移動三張事實表算。

**必要條件（為什麼要多一張表）**：明細要列出「運作表上沒有自己一列」或「運作表的列之後會變」的事。現在就成立的有一件：已列出的退款之後失敗，要留下原列並多一筆反向列，UNION 做不到（退款列只有一個會被改掉的狀態）。2b5a3d1c 再多一件：金流手續費沒有自己的事實列，在 UNION 裡只能借用訂單應收列的 ID，會和訂單收入那一列同 ID，現在以單一 ID 為游標的分頁在頁尾會漏列（推論：讀 `SellerListEarnings` 的 `e.id < after_id` 得出）。

**它不是什麼**：不是賣家餘額的正本（錢在 Stripe 的賣家帳戶，2.4 第 3 層），不是對平的輸入。它是「我們對每張訂單已經確定的錢的事實」的紀錄，給賣家看。

#### 資料表

名稱 `payment.earnings_entries`（與契約的 `EarningsEntry` 同名）。這一步是單一幣別（與 5.5「第一步是終態的哪個子集」同一個基礎），金額只有一欄。

| 欄 | 型別 | 說明 |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | 寫入時由模組的 `NewID` 產生（UUIDv7，讀程式：`internal/charge/service.go` 第 86 行）。契約的 `EarningsEntry.id` 就是它 |
| `store_id` | `BIGINT NOT NULL` | 清單以店家查，所以放在分錄上；與訂單應收列的一致性由下面的複合外鍵守 |
| `payment_order_id` | `UUID NOT NULL` | 這一列屬於哪張訂單應收 |
| `kind` | `TEXT NOT NULL` | `ORDER`、`REFUND`、`REFUND_FAILED`、`TRANSFER`、`REVERSAL`（2b5a3d1c 加 `FEE`） |
| `amount` | `BIGINT NOT NULL` | 帶正負：`ORDER`、`REFUND_FAILED`、`TRANSFER` 為正，`REFUND`、`REVERSAL` 為負 |
| `source_id` | `UUID NOT NULL` | 這一列是哪一件事實寫出來的：`ORDER` 是訂單應收列的 ID，`REFUND`、`REFUND_FAILED` 是退款列的 ID，`TRANSFER`、`REVERSAL` 是移動列的 ID。三張表各自的 ID，沒有外鍵（指向哪張表由 `kind` 決定），一致性由不變量測試守 |
| `reverses_id` | `UUID REFERENCES payment.earnings_entries (id)` | 只有 `REFUND_FAILED` 有：它沖掉的那一筆 `REFUND` 分錄 |
| `created_at` | `TIMESTAMPTZ NOT NULL` | 這一列記下的時間（寫入當下的 `Now`） |

約束與索引：

| 名稱 | 內容 | 守什麼 |
|---|---|---|
| `earnings_entries_order_fk` | `FOREIGN KEY (payment_order_id, store_id) REFERENCES payment.payment_orders (id, store_id)`；為此在 `payment_orders` 加 `UNIQUE (id, store_id)` | 分錄上的店家一定是那張訂單的店家；有了分錄之後訂單應收列的店家改不動（`UpdatePaymentOrderTerms` 只在付款重建時改店家，那時還沒有分錄，讀程式：`internal/charge/service.go` 第 228–239 行） |
| `earnings_entries_kind_check` | `kind IN (...)` 上面五個值 | 值域 |
| `earnings_entries_sign_check` | 正負與種類相符 | 正負號寫反（現有 mutant `earnings-reversal-sign-dropped`、`earnings-refund-sign-dropped` 守的同一件事，多一層） |
| `earnings_entries_reverses_check` | `(kind = 'REFUND_FAILED') = (reverses_id IS NOT NULL)` | 反向列一定指得出它沖掉哪一列 |
| `earnings_entries_once`（唯一） | `(source_id, kind) WHERE kind IN ('ORDER', 'TRANSFER', 'REVERSAL')` | 一張訂單一筆訂單收入、一筆移動一筆分錄；重複寫入直接違反唯一索引，transaction 失敗 |
| `earnings_entries_reversed_once`（唯一） | `(reverses_id) WHERE reverses_id IS NOT NULL` | 一筆退款分錄最多被沖一次 |
| `earnings_entries_store` | `(store_id, id)` | 清單與分頁 |
| `earnings_entries_order` | `(payment_order_id, id)` | 單張訂單的明細 |
| `earnings_entries_source` | `(source_id, id)` | 退款寫入點讀「這筆退款現在有沒有列出」 |

退款的兩種分錄不能用 `(source_id, kind)` 唯一：同一筆退款可以先被接受、變成結果不明、人工結案成失敗、之後金流商又回成功（讀程式：`AnomalyRefund` 的來源狀態含 `REFUNDING`，`ReviveRefund` 接受原因是 `admin_resolved` 的失敗列；第 8 節第 22 項），那時會有第二筆 `REFUND`。退款分錄的重複寫入由三件事擋：寫入點以「現在有沒有列出」決定寫不寫（見下）、所有退款寫入點都先鎖訂單（讀程式：`lockOrder`）、`earnings_entries_reversed_once`。

只增不改怎麼守：這張表的查詢檔只有 INSERT 與 SELECT；在 `internal/charge/schema_test.go` 加一條測試，讀 `db/queries/` 下所有檔，對 `payment.earnings_entries` 出現 `UPDATE` 或 `DELETE` 就紅。

#### ID、排序、分頁

- 排序與游標照現有清單的做法：`ORDER BY id DESC`、`id < after_id`，`model.RecordCursor` 與 `pageWindow` 不改。單表、單一 ID，沒有跨來源同 ID 的問題。
- 時間篩選用 `created_at`。排序的 ID 與 `created_at` 是同一次寫入產生的，兩者同序；現在的 UNION 裡訂單收入那一列用建立結帳時的 ID 排序、用付款時間篩選，兩者不同序（讀程式）。
- 訂單收入那一列顯示的時間因此從「付款時間」變成「我們記下付款成功的時間」（通常是 webhook 到的那幾秒之後）。這是起草者的取捨：明細只有一條時間軸，排序、篩選、顯示一致；付款時間仍在訂單上。若賣家端頁面要顯示付款時間，那一步加一個事實時間欄，不改排序。
- 兩個 transaction 幾乎同時寫入時，ID 較小的那一列可能較晚 commit。由新到舊翻頁時它會出現在游標之後，不會被跳過；已經翻過那個位置的讀者要重新整理才看得到。現有每一個以 UUIDv7 為游標的清單都是這樣（推論）。

#### 寫入點

三個函式放在 `backend/internal/modules/payment/internal/charge/` 的一個新檔，所有寫入點都只呼叫它們，不各自寫 INSERT：

- **訂單收入**：付款列變成 `SUCCEEDED` 時，對這筆付款的每一張訂單應收各寫一筆 `ORDER`，金額是訂單應收金額。
- **移動**：移動列變成 `SUCCEEDED` 時寫一筆，轉帳是 `TRANSFER` 正數、收回是 `REVERSAL` 負數。
- **退款**（依現況決定，不依「從哪個狀態來」）：先讀這筆退款最新的一筆分錄，最新的是 `REFUND` 就叫「已列出」。退款列現在是 `REFUNDING` 或 `SUCCEEDED` 而且沒有列出 → 寫 `REFUND` 負數；現在是 `FAILED` 而且已列出 → 寫 `REFUND_FAILED` 正數，`reverses_id` 指向那筆 `REFUND`；其餘（`PENDING`、`ANOMALY`，或狀態與列出與否已經相符）不寫。用現況而不是狀態轉移來判斷，是因為結果不明的退款看不出之前有沒有被接受過。

逐一核對（讀程式，HEAD `45e4692ae`；W 是本節的編號）：

| # | 事實 | 位置 | transaction 與鎖 | 寫什麼 |
|---|---|---|---|---|
| W1 | 付款成功（含取消後才付成、被取代的那次付款後來付成） | `internal/charge/create.go` `writeRow`，`ApplyPaymentIntentSnapshot` 之後（第 358 行）；`next` 是 `SUCCEEDED` 而且與原狀態不同的那個分支，那裡已經讀了 `PaymentOrdersOfPayment`。被取代的付款後來付成走 `internal/charge/attempt.go` 第 107 行，也是呼叫 `writeRow` | 與付款列的更新、`PaymentChanged` 事件同一個 transaction，付款列已鎖（推論，第 8 節第 20 項） | 每張訂單應收一筆 `ORDER` |
| W2 | 移動成功（送出後成功，或用鍵查回查到） | `internal/charge/movement.go` `acceptMovement`，`SucceedMovement`（第 222 行） | `InTx`，先 `lockOrder` | `TRANSFER` 或 `REVERSAL` |
| W3 | 移動晚到的成功（列已記成失敗或結果不明，金流商其實執行了） | 同一個函式，`SucceedLateMovement`（第 232 行） | 同上 | 同上 |
| W4 | 人工結案把結果不明的移動記成成功 | `internal/charge/anomaly.go`，`ResolveMovementSucceeded`（第 358 行） | 結案的 transaction，先 `lockOrder`、`LockMovement` | 同上 |
| W5 | 人工結案時補上金流商後台已有的收回 | `internal/charge/anomaly.go` `adoptReversals`，每一筆 `InsertAdoptedReversal`（第 392 行） | 與 W4 同一個 transaction | 每筆一筆 `REVERSAL` |
| W6 | 退款收到金流商的結果：被接受、成功、失敗 | `internal/charge/refund.go` `acceptRefund`，`ApplyRefundSnapshot`（第 267 行）寫入之後 | `InTx`，先 `lockOrder`、`LockRefund` | 退款函式：第一次被接受寫 `REFUND`；`REFUNDING` 變 `FAILED` 寫 `REFUND_FAILED`；`PENDING` 直接變 `FAILED`、`REFUNDING` 變 `SUCCEEDED` 不寫 |
| W7 | 退款晚到的成功（列已記成失敗，金流商其實建立了退款） | 同一個函式，`ReviveRefund`（第 278 行）寫入之後 | 同上 | 退款函式：寫 `REFUND` |
| W8 | 人工結案把結果不明的退款記成已接受 | `internal/charge/anomaly.go` `resolveRefund`，`ResolveRefundRefunding`（第 243 行） | 結案的 transaction，先 `lockOrder`、`LockRefund` | 退款函式：之前沒列出才寫 `REFUND` |
| W9 | 人工結案把結果不明的退款記成失敗 | 同一個函式，`ResolveRefundCallFailed`（第 235 行） | 同上 | 退款函式：之前已列出才寫 `REFUND_FAILED` |

不是寫入點（核對過）：`FailRefundCall`（`refund.go` 第 466 行，`PENDING` 變 `FAILED`，從沒被接受過）、`AnomalyRefund` 與 `AnomalyMovement`（變成結果不明，不改列出與否）、`FailMovement` 與 `ResolveMovementFailed`（沒有成功的移動）、`InsertMovement`（還沒呼叫）、`ResolvePaymentLinked`（付款回到等待付款，不是成功）。起草簡報時估的是 8 個寫入點，逐一核對後是 9 個（付款 1、移動 4、退款 4）。

成功的移動列與成功的付款列之後沒有再改狀態的路徑（讀程式：`movements.sql` 的 UPDATE 都以 `CALLING`、`FAILED`、`ANOMALY` 為前提；付款的 `SUCCEEDED` 不被覆蓋，`internal/charge/status_test.go`；第 8 節第 21 項），所以 `ORDER`、`TRANSFER`、`REVERSAL` 不需要反向分錄。

#### 讀取

| 讀什麼 | 從哪裡 | 理由 |
|---|---|---|
| `ListMyEarnings` 的列 | 分錄表，join `payment_orders` 取訂單編號；篩選店家、訂單編號、`created_at` 範圍 | 明細就是分錄 |
| `GetMyOrderEarnings` 的列 | 同一個查詢，以訂單編號篩 | 同上 |
| `net_amount` | 這張訂單 `TRANSFER` 與 `REVERSAL` 分錄的合計 | 同一個畫面上的合計必須等於畫面上那些列的加總；兩者同一個來源就不會對不起來 |
| `outstanding_amount`、`hold_reason` | 事實表，現有的 `withOutstanding` 不改（`SellerOrderSettlement`、`RefundTotals`、`MovedTotals`、`entitlementOf`） | 它回答的是「對平接下來還會動多少」，必須和對平用同一個算式與同一批事實。從分錄算等於寫第二份應得的定義 |
| 之後的全店「尚未轉入」合計 | 事實表（3.9 追加的決定第 4 點） | 同上 |

`net_amount` 來自分錄、`outstanding_amount` 來自事實，兩者一致靠下面的不變量 I2。還沒被接受的退款已經從保守應得扣掉（3.2 第 4 步）但還沒列出，所以那段時間「訂單收入 − 已列出的退款 − `net_amount`」不等於 `outstanding_amount`；這是決定 E3 已知的結果，通常只有送出到被接受之間的幾秒，退款結果不明時會持續到人工結案。

`earningsStatus` 函式（`internal/charge/earnings.go`，17 行）與 `model.EarningsStatus` 整個刪除。

#### 不變量與測試

每一個 commit 之後都成立（不只在靜止時），因為分錄與事實在同一個 transaction 寫：

- **I1 訂單收入**：付款是 `SUCCEEDED` 的每張訂單應收恰有一筆 `ORDER`，金額等於訂單應收金額；其餘沒有。
- **I2 移動**：`TRANSFER`、`REVERSAL` 分錄與 `SUCCEEDED` 的移動列一對一（`source_id` 等於移動列 ID），金額相同、正負照種類。因此每張訂單這兩種分錄的合計等於 `MovedTotals` 算出來的已移動。
- **I3 退款**：每一筆退款的分錄合計，狀態是 `REFUNDING` 或 `SUCCEEDED` 時等於負的退款金額，`PENDING` 或 `FAILED` 時是 0，`ANOMALY` 時是這兩個值之一。因此每張訂單退款分錄的合計等於負的 `RefundTotals.accepted`（沒有結果不明的退款時）。
- **I4**：每一筆分錄的 `source_id` 在 `kind` 對應的表裡找得到，而且屬於同一張訂單應收。

寫成 `settle_helpers_integration_test.go` 裡的一個檢查函式（直接查資料庫比對兩邊），用在兩處：

1. 隨機事件序列測試 `TestRandomEventSequencesSettleEveryOrderOrLeaveItBlockedWithAReason`：加進每一步之後都會跑的 `w.invariants`（讀程式：`settle_random_integration_test.go` 第 306–307 行，每步之後呼叫一次）。
2. 下列每一個指名測試的結尾。隨機測試有沒有涵蓋結果不明、人工結案、晚到的成功沒有確認（第 8 節第 23 項），所以這些寫入點不能只靠它。

新增或擴充的 integration（都走真的流程，不直接 INSERT 分錄）：

| 測試要證明的事 | 對應寫入點 |
|---|---|
| 一筆付款含兩家店的兩張訂單，付款成功後各有一筆訂單收入，兩家店各自只看得到自己的 | W1 |
| 取消之後才付成的付款有訂單收入 | W1 |
| 轉帳被平台餘額不足拒絕三次後成功：明細只有一筆轉帳；成功之前 `outstanding_amount` 等於應得、`net_amount` 是 0 | W2；決定 E1 |
| 用鍵查回才知道成功的移動有分錄 | W2 |
| 已記成失敗的移動晚到的成功，補上分錄，只有一筆 | W3 |
| 人工結案把結果不明的轉帳記成成功，有分錄；同時補上的收回各有一筆 | W4、W5 |
| 退款建立後、金流商接受之前，明細沒有退款列；接受之後有一筆 | W6；決定 E3 |
| 退款被接受後失敗：明細有一負一正兩列，原列的 ID、金額、時間都沒變；之後自動補回的轉帳是另一筆 | W6 |
| 退款沒被接受過就失敗：明細沒有任何退款列 | W6（不寫的那一支） |
| 退款晚到的成功有退款列 | W7 |
| 人工結案把結果不明的退款記成已接受有退款列；之前已經列出過的不會多一筆 | W8 |
| 被接受過、變成結果不明、人工結案成失敗：有退款失敗退回 | W9 |
| 分頁：三筆分錄每頁一筆翻三頁，不重複不遺漏，新到舊 | 讀取 |

既有 5 個明細 integration（`earnings_integration_test.go`）都是走真的流程建資料（讀程式：`f.ready`、`f.settle`、`f.acceptedRefund`、`f.finishRefund`），不用改建資料的方式：

| 測試 | 怎麼改 |
|---|---|
| `TestTheEarningsLedgerListsOrderRefundTransferAndReversalWithSigns` | 拿掉對 `e.Status` 的斷言（欄位沒了）；其餘斷言不變；結尾加不變量檢查 |
| `TestTheOrderEarningsNetIsWhatWasMovedAndAnOutstandingAmountWaitsForTheAccount` | 不變（`net_amount` 改由分錄加總，數字相同） |
| `TestTheOrderEarningsOfAnotherStoreIsNotFound` | 不變 |
| `TestTheEarningsLedgerPagesNewestFirstAndFiltersByTime` | 斷言不變；時間篩選現在比的是分錄的 `created_at`，測試用的是「未來時間篩不到任何列」，仍成立 |
| `TestEachStoreSeesOnlyItsOwnOrderRefundTransferAndReversalRows` | 不變 |

單元測試 `internal/charge/earnings_test.go` 的 `TestEarningsStatusCoversEverySourceStatus` 隨函式刪除；`TestListEarningsRejectsBadInputBeforeReadingAnything` 不變。`internal/charge/schema_test.go` 的 `TestStatusTypesMatchTheSchemaChecks` 若涵蓋列種類，加上分錄的 `kind`。

#### mutation

新清單一份（照 `mutation/` 的命名，b8-2b5a3d1b），每條都要變紅：

| mutant | 預期變紅的測試 |
|---|---|
| W1 到 W9 各一條：拿掉那一處對分錄函式的呼叫（9 條） | 上表對應的指名測試；W1、W2、W6 另外也會被隨機測試的不變量抓到 |
| 退款函式：把「已被接受」的條件放寬成「不是失敗」（`PENDING` 也列） | 接受之前沒有退款列 |
| 退款函式：`FAILED` 且已列出時不寫反向列 | 被接受後失敗有一負一正 |
| 退款函式：不看「已列出」直接寫 `REFUND` | 之前已經列出過的不會多一筆 |
| 移動函式：收回的金額不取負 | `TestTheEarningsLedgerListsOrderRefundTransferAndReversalWithSigns` |
| 退款函式：退款的金額不取負 | 同上 |
| 明細查詢：拿掉店家條件 | `TestEachStoreSeesOnlyItsOwnOrderRefundTransferAndReversalRows` |
| 明細查詢：`net_amount` 把訂單收入也加進去 | `TestTheOrderEarningsNetIsWhatWasMovedAndAnOutstandingAmountWaitsForTheAccount` |

會過期、要一起改的既有條目（量到）：`mutation/b2-step6-d15.json` 的 5 條（`earnings-reversal-wrong-sign`、`earnings-other-store-transfers`、`earnings-order-lookup-ignores-store`、`earnings-other-store-orders`、`earnings-other-store-refunds`）與 `mutation/b8-2b5a3d1a.json` 的 2 條（`earnings-reversal-sign-dropped`、`earnings-refund-sign-dropped`）都指向 UNION 查詢生成的 `internal/store/earnings.sql.go` 裡的字串，查詢改寫後找不到。處理：與上表重複的刪掉並在新清單保留同一個意圖，`earnings-order-lookup-ignores-store` 指向的 `SellerHasOrderPayment` 沒有改、留著。派工驗收要跑 `--validate mutation/*.json` 全部清單。

#### 動到的檔（量到的是現有檔；新檔與行數是估計）

| 模組 | 檔 | 改什麼 |
|---|---|---|
| payment | `db/schema.sql`、一份新的 migration（`atlas migrate diff` 生成） | 新表、`payment_orders` 的 `UNIQUE (id, store_id)` |
| payment | `db/queries/earnings.sql`（34 行）、生成的 `internal/store/` | `SellerListEarnings` 的 24 行 UNION 換成單表查詢；加寫入與「這筆退款最新的分錄」兩個查詢；`SellerHasOrderPayment`、`SellerOrderSettlement` 不動 |
| payment | `internal/charge/` 新檔一個 | 三個分錄函式（估計 60 到 100 行） |
| payment | `internal/charge/create.go`、`movement.go`、`anomaly.go`、`refund.go` | 9 個寫入點各加一次呼叫 |
| payment | `internal/charge/earnings.go`（127 行）、`internal/model/records.go`、`payment.go` | 刪 `earningsStatus` 與狀態型別（3＋7＋4 處），`OrderEarnings` 的淨額加總不再篩狀態 |
| payment | `earnings_integration_test.go`（134 行）、`internal/charge/earnings_test.go`（71 行）、`settle_helpers_integration_test.go`、`settle_random_integration_test.go`、`refund_integration_test.go`、`settle_integration_test.go`、`internal/charge/schema_test.go` | 見「不變量與測試」 |
| payment | `backend/docs/modules/payment/charges.md`、模組的沿用盤點表 | 收入明細的對外行為；UNION 明細不沿用的結論 |
| `api/` | `api/hawkr/payment/v1alpha1/payment.proto` | 3.13「2b5a3d1b 的契約破壞」前三列 |
| `httpapi` | `backend/internal/httpapi/seller/payment.go`（198 行，1 處狀態對照）、`payment_test.go`（356 行，6 處） | 拿掉狀態對照、加一個種類對照；生成的 `payment.pb.go` |
| 文案目錄 | `backend/internal/platform/uitext/catalog/zh-TW.json`、`en.json` | 刪 `EarningsEntryStatus` 各 3 個鍵，加 `EARNINGS_ENTRY_TYPE_REFUND_FAILED` 各 1 個鍵；`make uitext` 重生 Go 與 `packages/hawkr-ui-text-ts` 的生成物 |
| 生成物 | `packages/hawkr-api-ts/src/gen/hawkr/payment/v1alpha1/payment_pb.ts` | `pnpm --filter @hawkr/api gen:api` |
| 清單與文件 | `mutation/`（新增一份、改兩份）、`docs/conventions/user-facing-terminology-glossary.md`（加「退款失敗退回」，字面待確認）、本檔、對平 ADR、計畫 | — |

手改的模組是 payment、`api/`、`httpapi`、文案目錄 4 個，沒有超過 5 個。admin、website 不動（量到：沒有消費端）。

#### 留給 2b5a3d1c 的部分（這一步的值域與欄位要容得下）

- `kind` 加 `FEE`（負數）。寫入點是入帳事實寫入的那個 transaction（那一步才有手續費的數字），`source_id` 用訂單應收列的 ID，所以 `earnings_entries_once` 的種類清單加上 `FEE`；它與 `ORDER` 的 `source_id` 相同、`kind` 不同，不衝突，各有自己的分錄 ID。
- 金額分成店家幣別與入帳幣別兩欄：`amount` 留給店家幣別並改成可為空（轉帳、收回、手續費沒有店家幣別的數字，3.9），另加入帳幣別金額與幣別欄；正負號的 CHECK 改成對有值的那一欄各自成立。系統未上線，這是改 schema，不是資料搬遷。
- 單一幣別這一步 `ORDER` 的金額是訂單應收金額；那一步起訂單收入的入帳幣別金額在入帳事實到了之後才知道。兩個做法留給那一步的設計審查：`ORDER` 等入帳事實到了才寫，或先寫店家幣別、入帳金額另成一筆分錄。不能回頭改已寫的列。

#### 什麼時候這個設計是錯的

- 有寫入點漏掉分錄，而且測試沒抓到：明細會無聲地少一列。守法是不變量檢查加每個寫入點一條 mutant；之後新增任何會讓付款、退款、移動進入成功或已接受狀態的路徑，都要同時加寫入點、指名測試與 mutant。
- 分錄函式失敗會讓整個 transaction 失敗，也就是「記下移動成功」這件事會跟著失敗、由既有的重送與查回再做一次。這是刻意的：寧可事實晚一點記下，也不要事實記了而分錄沒有。
- 若之後決定對平也改讀分錄，那是另一個決定：應得由事實即時算出是 2.4 的原則，這一步不動它。

### 3.15 限流（429）之後要不要改成同一列、同一把鍵重送（不改）

**結論：起草者建議不改，維持 3.4 的做法（429 與平台餘額不足都是這一列記 `FAILED`、重發是新的一列新的鍵），只更正理由。** 讀程式後的判斷是：改成同一列重送會讓現在「一套機制處理兩種暫時性拒絕」變成兩套，而它要解決的問題在 3.14 之後已經不存在。

**文件怎麼說（讀文件，原文）** docs.stripe.com/error-low-level：

> For a `POST` operation using an idempotency key, Stripe caches the result after the API method begins execution, including errors. Retrying a cached `400` response with the same key returns the same error. Errors that occur before execution begins, such as invalid parameters, an invalid API key, or rate limiting, don't cache a result. Retry these requests after resolving the error.

所以限流之後同一把鍵**可以**重送（回答第 8 節第 11 項）。文件沒有說**必須**用同一把鍵：限流代表端點沒有開始執行，換一把新鍵重送同樣不會重複動錢。3.4 的做法在這個答案下仍然正確。平台餘額不足是執行開始之後的錯誤，會被存下來，那一種必須換鍵（推論，第 8 節第 25 項）。

**現在的機制（讀程式）**：兩種暫時性拒絕走同一條路。

1. `sendMovement` 把這一列記成 `FAILED`，原因 `THROTTLED` 或 `PLATFORM_BALANCE`（`internal/charge/movement.go` 第 132–137 行）。
2. 對平的 `evaluate` 用 `RefusalStreak` 往回數這張訂單連續幾列是這兩種原因，得到次數 n、最後一次的時間與原因；重送時間是最後一次加 `retryDelay(n)`（1 分鐘到 1 小時），還沒到就寫訂單列的原因（`PLATFORM_BALANCE` 或 `PROVIDER_THROTTLED`）與 `settle_retry_at`（`internal/charge/settle.go` 第 267–278、320–321 行）。
3. 週期掃描用 `RetryDueOrderIDs` 找到期的訂單、叫醒對平，對平重算差額後 insert 新的一列。
4. 後台清單的「連續超過 24 小時」用同一串 `FAILED` 列最早一列的時間（`db/queries/admin.sql` 的 `AdminListBlockedSettlements`）；後台「重新嘗試」是在最後一列失敗列上記 `retry_approved_at`（`ApproveMovementRetry`）。

**改成同一列重送要動什麼**

| 問題 | 現在 | 改了之後 |
|---|---|---|
| 被限流的列是什麼狀態 | `FAILED`，原因 `THROTTLED` | 留在 `CALLING`。送出前記下的 `send_count`、`called_at` 要退回去（新查詢），否則下一次送出會落到「重送時收到拒絕不下結論、改用鍵查回」那一支（`movement.go` 第 121–127 行），永久拒絕會被當成結果不明 |
| 連續幾次、從什麼時候開始被限流記在哪 | 不用記，數 `FAILED` 列 | 沒有列可數，移動表要加欄：被限流的次數與第一次被限流的時間（至少 2 欄，加對應的 CHECK） |
| 退避怎麼算 | `RefusalStreak` 的 n | 限流用新欄的次數，平台餘額不足照舊數列：兩個來源。兩種交錯發生時次數不再合併計算 |
| 誰在到期時重送 | 對平重算後 insert 新的一列 | 訂單有 `CALLING` 的列時對平在第 2 步就停（`stepUnsettled`，`settle.go` 第 309–310 行直接返回）。要加一支：停在這裡而且那一列是被限流的，就寫訂單列的原因與 `settle_retry_at`，到期叫醒時改成重新排「送出移動」的 job，而不是 insert |
| 等待期間事實變了 | 下一列用重算後的金額（一列一把鍵，金額在 insert 當下定死） | 金額定死在被限流的那一列：等待期間來了退款，仍會先照舊金額轉出去，再多一筆收回。3.4「延後重送」的性質「中間寫入新事實，下一次送的是新金額」對限流不再成立 |
| 同一張訂單的另一個方向 | 轉帳被暫時拒絕時收回照常送出（5.5 的 integration） | `movements_unsettled` 限制一張訂單同時只有一列未定的移動，被限流的轉帳會擋住收回，直到限流解除 |
| 連續 24 小時進後台清單 | 一個查詢，兩種原因共用 | 限流改讀新欄的時間，平台餘額不足照舊：`AdminListBlockedSettlements` 的 lateral 多一支 |
| 後台原因「金流商限流（自動重試中）」 | `evaluate` 從最後一列的原因導出 `PROVIDER_THROTTLED` | 由上面新加的那一支寫入；訂單列的值 `PROVIDER_THROTTLED` 留著 |
| 後台「重新嘗試」 | 在失敗列上記核可 | 沒有失敗列可記，改成清掉重送時間並重新排 job：第二條路徑 |
| `FAILED` 的原因值 `THROTTLED` | 在用 | 刪除：`movements_failed_reason_check`、`movements_error_code_check`、`movements_retry_approved_check` 三條 CHECK，`RefusalStreak`、`ApproveMovementRetry`、`LastRefusedMovements`、`admin.sql` 的清單查詢四個查詢，Go 的常數與 `refusalReason`。被限流時的錯誤碼不再有地方存（`provider_error_code` 只允許在 `FAILED` 列上） |
| 金流商 port 的結果分類 | 已經分出來了：`ErrThrottled` 與 `ErrPlatformBalance` 是不同的錯誤（`internal/charge/port.go` 第 165–167 行，`stripe.go` 第 60–63 行） | 不用改 port |
| 測試與 mutant | 5.5 第一步列的「連續被限流超過 8 次仍繼續重送」「暫時性拒絕連續被拒滿 24 小時」「被暫時拒絕時收回照常送出」等 | 這幾個要重寫或拆成限流版與餘額版；`mutation/b8-2b5a3d1a.json` 裡指向上述查詢與 `movement.go` 的條目會過期 |

**得到什麼**：被限流時後台的移動清單不會多出失敗列；語意上更精確。3.14 之後賣家本來就看不到失敗的列，所以這不再是賣家端的問題。

**有一個支持改的理由，照實列出**：如果某一次 429 其實執行了（與文件相反），同一把鍵重送會拿回那次的結果，不會重複動錢；新的一列新的鍵則會多轉一筆。這是對文件不信任時的安全邊際。它的範圍有限：轉帳帶來源，合計超過來源額度會被金流商拒絕（量到：spike F11），而現有程式對「記成失敗的列其實成功了」已有 `SucceedLateMovement` 這條更正路徑（但要有人查回才會走到）。Stripe 另有因物件鎖等待逾時而回的 429，它是不是也算「執行開始之前」沒有核對（第 8 節第 26 項）。

**什麼事實會推翻「不改」**：實測或文件顯示有任何一種 429 是在端點開始執行之後回的；或限流在正式環境是常態，後台清單被失敗列淹沒。前者成立時應該改，而且那時「結果不明」那一條既有的路（留在 `CALLING`、同鍵重送、過了重送期用鍵查回）就是正確的歸類，不需要上表的新欄：把 429 歸成結果不明即可，代價是失去「限流」這個後台原因與 1 分鐘到 1 小時的退避（改由送出 job 的重試與週期掃描決定節奏）。

**若之後決定要改**：照上表逐列做，歸在 2b5a3d1b 之後獨立的一步（它動的是對平內核與後台清單，與分錄無關），開工前先補一個 sandbox 實測：對同一把鍵先打到 429、再重送，確認第二次不是重播。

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
| 第一步：移動模型與契約（計畫 2b5a3d1a；原本分開的模型與契約清理合成一步，Will 2026-12-18，審查 F5） | dev 基礎上，終態的子集（見表後「第一步是終態的哪個子集」）：schema、查詢、對平函式、對平佇列、移動的單一實作與結果分類、退款流程簡化、結案（含 `ListReversals`）、刪除 `MoneyAnomaly`；`api/` 的刪除、異常種類合併、收入明細列種類、後台清單與「重新嘗試」（3.12、3.13）；生成物、文案目錄、`httpapi`、admin 異常監控頁、legacy server、`platform/stripe`。不寫暫時對應層 | payment、`api/`、`packages/hawkr-api-ts`、文案目錄（Go 與 `packages/hawkr-ui-text-ts`）、`httpapi`（payment、seller）、admin、legacy `paymentserver`、`platform/stripe`（8 處）。超過「一步 5 個模組」是已接受的例外，理由是暫時對應層寫了就丟 | 開工前先有 8.1 三項補測的答案。integration：例 1–6 的單一幣別版各一個（例 7 要來源額度，在第二步），加「先成功後失敗的退款自動補回」「同時兩筆退款」「人工結案後自動續做」「對平進行中寫入退款不遺失」「人工結案時補上金流商後台的撤回」「還沒被接受的退款：轉帳先扣掉它、不觸發撤回，被接受後才撤回，失敗後自動補」「退款在 `ANOMALY` 時其餘照轉」「被拒後清單列得出來、重新嘗試後再送一次並留下稽核紀錄」「轉帳因平台餘額不足被拒後自動延後重送、餘額夠了就成功，中間寫入新事實不會提早送」「連續被限流超過 8 次仍繼續重送、不會轉成停手」「暫時性拒絕連續被拒滿 24 小時（中間每小時重送、原因欄被覆寫過）會出現在清單，中間成功過一次就重新起算」「轉帳被暫時拒絕時收回照常送出」「對平停在第 5 步時帳戶開通，訂單最後有轉帳」「轉帳被永久拒絕 → 全額退款建立 → 退款失敗，不重發」「永久拒絕之後有一筆較小的移動成功，之後不再受那一筆拒絕影響」「帳戶重新開通經完整接線把訂單排進佇列，`lockorder` 檢查通過」；一個以假金流商跑隨機事件序列的測試，靜止後每張訂單「已移動＝應得」或有 `settle_blocked_reason`；`rg -n 'topup|transfer_deducted|reversal_amount|MoneyAnomaly' backend/internal/modules/payment -g '!db/migrations/*'` 為零；`rg -n 'PaymentTopupStatus|PaymentReversalStatus|TOP_UP|PAYMENT_ANOMALY_KIND_TOPUP' api admin backend/internal -g '!**/migrations/*'` 為零；`buf lint`；admin CI；`check-enum-text`。mutation：拿掉「同時只有一筆」的檢查、差額正負號反過來、退款失敗不排進佇列、永久拒絕後又發了一筆（停手條件四項各拿掉一項）、429 被當成永久拒絕、平台餘額不足的轉帳被當成永久拒絕、延後重送有次數上限、新事實讓延後重送提早、退避不分移動種類、清單的 24 小時改用 `settle_blocked_at` 算、提早結束的分支沒有清 `settle_retry_at`、帳戶開通後的重排改用原因欄挑、重新嘗試沒有寫在被拒的那一列、重送收到的拒絕被當成沒有執行、`Finish` 不比 `seq`、還沒被接受的退款觸發了撤回、`PENDING` 的退款沒有從轉帳扣掉、重新嘗試沒有寫稽核、清單漏掉 `provider_refused`、異常種類對錯、明細列正負號，都要變紅 |
| 賣家收入分錄（計畫 2b5a3d1b；Will 2026-12-18。這個編號原本給契約清理、後來併進第一步而取消，現在給這一步重新使用） | 3.14 的全部：分錄表與它的查詢、9 個寫入點、明細查詢改讀分錄、`EarningsEntryStatus` 與 `EarningsEntry.status` 刪除、`EarningsEntryType` 加 `REFUND_FAILED`、文案目錄、模組規格。不做：手續費列與入帳幣別金額（2b5a3d1c）、全店「尚未轉入」合計（賣家端頁面那一步）、對平的任何改動 | payment、`api/`、`httpapi`（seller）、文案目錄（Go 與 `packages/hawkr-ui-text-ts`），加 `packages/hawkr-api-ts` 的生成物：4 個手改的模組，沒有超過 5 個（清單在 3.14） | integration 與 mutation 見 3.14「測試」與「mutation」；`buf lint`；`check-enum-text`；`make sqlc`、`make connect`、`make uitext` 後生成物沒有 drift；`rg -n 'EarningsEntryStatus|EARNINGS_ENTRY_STATUS|EarningsStatus|EarningsPending|EarningsFailed' api backend packages -g '!**/db/migrations/*'` 為零；`rg -n 'payment\.(refunds|movements)' backend/internal/modules/payment/db/queries/earnings.sql` 為零（明細不再讀運作表） |
| 第二步：入帳事實層（計畫 2b5a3d1c） | 從存下來的 patch 接上：adapter、port 幣別、入帳欄、分攤、webhook、同步、`amount_too_small`；對平改用入帳金額，應得以分到的入帳淨額為基數（Will 2026-12-18，修訂跨幣別 ADR S3；訂單列多存分到的淨額，最大餘數法），明細加「金流手續費」列（`EarningsEntryType` 加 `FEE`；寫成一種分錄，寫入點與欄位見 3.14「留給 2b5a3d1c 的部分」）；加上來源額度（仍以毛額計）、`source_capacity`、等入帳金額的 `facts_pending`、同一筆付款其他訂單的觸發；移動表加 `currency` 與複合外鍵；Q2 的處理（第 6 節） | payment、`platform/stripe`、`api/`（錯誤原因）、`httpapi` 文字、生成物（5 個） | 第 3.11 節「手續費由賣家負擔之後」那張表每一例一個 integration，數字照表（例 7 在這一步）；「退款沒有入帳金額時整張訂單等、有了之後才動」；`b8-2b5a3d1.json` 留下的條目（小數位、轉帳幣別、分攤合計、額度上限）全部 KILLED；mutation（必要條件在這一步才成立）：應得用毛額而不是淨額、淨額分攤合計不等於入帳淨額、來源額度用淨額而不是毛額算、手續費列正負號、拿掉來源額度上限、撤回成功不觸發同一筆付款的其他訂單、退款失敗不觸發同一筆付款的其他訂單、沒有入帳金額的退款被當成 0 扣，都要變紅；Q2：超過 24 小時仍會重讀、入帳事實寫入的 transaction 把訂單排進對平佇列、等超過 24 小時的訂單出現在後台清單 |
| 之後 | 原計畫的 2b5a3d2（金額契約改 Money 與消費端） | 不變 | 不變 |

兩步各自都要在開始時與完成前跑設計審查（全域規則：對既有程式的大改動）。

**第一步是終態的哪個子集（審查 F6）**

第一步 以 dev 現在的單一幣別模型為基礎：金額只有一種，dev 的 schema 沒有任何幣別欄（讀程式：`rg -n currency backend/internal/modules/payment/db/schema.sql` 無結果）。入帳金額等於訂單金額時來源額度永遠壓不到（3.10），所以與它有關的機制在 第一步 沒有合法的情境能觸發，放到必要條件第一次成立的 第二步。

| 項目 | 第一步 做 | 留到 第二步 |
|---|---|---|
| `payment_orders` | `released_at`、`settle_blocked_reason`、`settle_blocked_at`、`settle_retry_at` 與兩個索引；值有 `account_inactive`、`provider_refused`、`platform_balance`、`provider_throttled`、`facts_pending`（這一步只有「等退款被接受」一種情況） | `source_capacity` 這個值；`facts_pending` 的「等入帳金額」；分到的入帳毛額與淨額兩欄 |
| `settle_queue` | 全部 | — |
| `movements` | 3.1 的所有欄，**除了** `currency`；外鍵是單欄指向 `payment_orders (id)`；`amount` 是 dev 現在唯一的那種金額 | `currency` 與帶入帳幣別的複合外鍵（複合外鍵是否必要在 第二步 的設計審查再看） |
| `refunds` | 刪掉 dev 上的 12 欄（撤回與預留 4 欄、`transfer_deducted`、補差額 7 欄）與 17 條 CHECK（量到：dev 的 `schema.sql`） | 原稿說的 15 欄裡另外 3 欄是跨幣別 diff 才加的，dev 上不存在，第二步 接 patch 時不要帶進來 |
| 對平第 3 步 | 不做（單一幣別下金額一定已知，沒有要等的事實；Will 2026-12-18，審查 F7） | 整步：付款沒有入帳事實、退款沒有入帳金額時等 |
| 對平第 4 步 | 保守應得＝max(訂單應收 − 所有非失敗退款, 0)；已確認應得＝max(訂單應收 − 已被接受的退款, 0)；兩者之間時記 `facts_pending` | 改用分到的入帳淨額與退款的入帳金額 |
| 契約、後台清單、「重新嘗試」、刪除 `MoneyAnomaly`（3.12、3.13） | 全部 | 清單多出 `source_capacity` 與等入帳金額兩種原因；`outstanding_amount` 隨金額契約改 Money |
| 對平第 5 步 | 帳戶未開通的判斷；轉帳金額＝差額；撤回對象的挑選 | 來源額度的計算與 min；`source_capacity` 與它的 error log |
| 對平第 6、7、8 步 | 全部（第 8 步記 `source_capacity` 的部分除外） | — |
| 3.3 的觸發範圍 | 每一列的「這張訂單」；延後重送到期的叫醒 | 「同一筆付款裡因額度短少卡住的訂單」（退款失敗、撤回成功兩列） |
| 3.4 結果對照表、佇列、延後重送、停手條件 | 全部 | — |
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

## 7. 題目與決定（現況：沒有待決的題目；畫面用字待 Will 確認字面）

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
| 實測 | 8.1 三項開工補測 | 已量（2026-12-18，spike F11–F14）：三項都是「設計不變」的那一種結果；另量到 F13（款項可用後轉帳還要平台餘額夠），手續費負擔已決定，見下一列 | 8.1、3.4 |
| 手續費 | 金流商手續費（含換匯費）由誰負擔 | 賣家負擔：應得以入帳淨額為基數，淨額以最大餘數法分給各訂單；收入明細多一列「金流手續費」；來源額度仍以毛額計；全額退款時金流商不退的手續費落在平台，是已接受的代價（Will 2026-12-18；修訂跨幣別 ADR S3）。只影響第二步 | 3.2 第 4 步、3.9、3.11、5.5 |
| N1 | 轉帳因平台餘額不足被拒算永久還是暫時 | 暫時：自動延後重送、不設次數上限，連續超過 24 小時列進後台清單；與 D69 一致（Will 2026-12-18）。24 小時是起草者提的門檻，依據在 3.4 | 3.4「延後重送」 |
| N5-1 | `account_inactive`（等收款帳戶開通）進不進後台清單 | 已決定（Will 2026-12-18）：不進清單，改在既有的收款帳戶頁顯示這家店有幾張訂單在等 | 3.12 |
| N5-2 | 賣家收入契約給不給「為什麼還沒動」的原因、給到多細；賣家端的 zh-TW／en 用字 | 已決定（Will 2026-12-18）：另設只有兩個值的賣家端列舉（要開通收款帳戶／處理中）；用字待確認字面 | 3.9、3.13 |
| E1 | 賣家明細列不列失敗、送出中、結果不明的移動 | 不列；`EarningsEntryStatus` 與 `EarningsEntry.status` 刪除（Will 2026-12-18）。修訂第 3 題落地時的「移動列帶狀態」 | 3.9、3.13 |
| E2 | 明細是不是列出後就不變（實體、只增不改的分錄表），還是維持即時 UNION | 做分錄表，自成一步 2b5a3d1b，排在 2b5a3d1c 之前；不做「先在 UNION 加條件」的中間狀態；對平不讀分錄（Will 2026-12-18） | 3.14、5.5 |
| E3 | 退款什麼時候出現在明細；列出後失敗怎麼辦 | 金流商接受後才列；之後失敗多記一筆「退款失敗退回」，不刪不改原列（Will 2026-12-18）。修訂 3.9 原本的「失敗的退款不列」 | 3.9、3.14 |
| E4 | 清單頁的全店「尚未轉入」合計 | 要做，但放到做賣家端收入頁面那一步（Will 2026-12-18） | 3.9 |
| 限流 | 限流（429）之後同一列、同一把鍵重送，不再寫新的一列 | 不改（2026-12-18）。這是執行中提出的想法，不是 Will 的決定；讀程式後的評估是它讓一套機制變兩套，而分錄表落地後賣家看不到失敗列，動機已消失。只更正 3.4 的理由（Stripe 文件：限流不會被冪等層存下來，換鍵不是必要而是與另一種暫時性拒絕共用一條路）。重新評估的條件：sandbox 量到某次 429 其實執行了，這時改法是把 429 歸成結果不明 | 3.15 |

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
11. 429 的回應會不會被 Stripe 的冪等層存下來：已開頁核對，不會（docs.stripe.com/error-low-level 原文，引文在 3.15）。3.4 的做法是 429 之後用新的一列新的鍵，不依賴這個答案；要不要改成同一列重送見 3.15。沒有實測。
12. `workqueue` 的性質是讀原始碼與測試名稱得到的，沒有執行。
13. 「全額退款時金流商不退手續費」是 Will 給的前提；部分退款時手續費退不退、退多少沒有量，3.11 淨額那張表假設都不退。
14. 撤回收到 `balance_insufficient`（賣家帳戶連待入帳款項都是負的）沒有量到（F14 的範圍限制）；設計把它歸永久拒絕。平台餘額不足的轉帳收到的錯誤碼是不是 `balance_insufficient` 也沒有量到（F13 只記了訊息），第二步開工時補量（3.4）。
18. 帳戶開通後重排的兩個事實條件涵蓋所有被帳戶擋住的訂單、以及它與對平交錯時不會漏，都是推演，沒有執行（3.4）。
15. 平台餘額不足的門檻「可用餘額加待入帳餘額」只由 F13 的一組數字推得，而且是用讓款項立即可用的測試卡量的。
16. 延後重送的 24 小時門檻、退避 1 分鐘到 1 小時都沒有量測依據。`lockorder` 檢查器會擋下「先寫 seller 再寫 payment」是讀程式推得，沒有執行。
17. 3.9 賣家端的英文用字沒有對過用語表的既有英文詞。
19. 3.14、3.15 沒有跑任何測試、沒有寫任何程式；寫入點的檔名與行號是 HEAD `45e4692ae` 讀到的，之後可能移動。
20. 「付款成功那一段在同一個 transaction 裡、而且已經鎖住付款列」是從 `writeRow` 收到的參數（已鎖的付款列、同一個查詢物件）與它在同一段發事件推的，沒有往上追到開 transaction 的那一層（3.14 寫入點 W1）。
21. 「成功的移動列、成功的付款列之後不會再被改」只讀了 `movements.sql`、`payments.sql` 裡 UPDATE 的前提條件與 `status.go` 的測試表，沒有窮舉 Go 裡所有寫入路徑。分錄的只增不改不依賴這一點（分錄表自己沒有 UPDATE），但 3.14 的不變量 I1、I2 依賴。
22. 退款「被接受 → 結果不明 → 人工結案成失敗 → 晚到的成功」這條路徑是讀 `AnomalyRefund`、`ResolveRefundCallFailed`、`ReviveRefund` 的前提條件拼出來的，沒有找到走過它的測試，也不知道它是不是有意允許的。3.14 的設計容得下它（同一筆退款可以有第二組分錄）；若它其實不該存在，退款分錄可以改用更嚴的唯一索引。
23. 隨機事件序列測試的事件種類有沒有包含結果不明、人工結案、晚到的成功，沒有讀；3.14 因此要求這幾個寫入點各有一個指名的 integration 測試，不只靠隨機測試。
24. 分錄表各寫入點的新程式量（3.14 的估計）沒有寫出來量。
25. 平台餘額不足的回應會被冪等層存下來，是從文件通則「端點開始執行後的錯誤會被存下來」推的，文件沒有點名 `balance_insufficient`，沒有實測。3.4 對它的做法（新的一列新的鍵）在兩種答案下都成立。
26. 429 一定代表「沒有執行」，依據只有 3.15 引的那一句文件；Stripe 另有因為物件鎖等待逾時而回的 429，它算不算「執行開始之前」沒有核對。
27. 業界基線裡 Adyen、Shopify、Etsy、eBay 的賣家明細是抓頁工具轉述的句子；PayPal、Amazon Seller Central 的賣家明細沒有查；各市集內部是不是用分錄表存沒有公開資料。

### 8.1 開工補測（第一步 開工前要有答案，結果寫進 `backend/docs/plans/2026-12-16-b8-ordering/stripe-cross-currency-spike.md`，接續編號 F11–F14）

三項都是在 sandbox 跑一次就看得到的事實，設計有一半（負的差額）完全靠撤回，補回去的轉帳又讓「一張訂單多筆轉帳」變成常態，不能留到實作後才知道。

| 項 | 要量什麼 | 怎麼量 | 結果 A 與對設計的影響 | 結果 B 與對設計的影響 | 哪一步之前 |
|---|---|---|---|---|---|
| 1 賣家餘額不足時的撤回 | 賣家帳戶的可用餘額小於撤回金額時，撤回是被拒還是撤成負餘額。Stripe 文件兩頁字面相反（2.1 的 A3 與 A7）。記下 HTTP 狀態、錯誤碼、撤回後賣家帳戶的餘額 | 對一筆已轉帳的款項，先讓賣家帳戶把餘額出金到 0（或確認可用餘額是 0），再撤回。注意 F5、F10 量到的撤回都是轉帳後立刻做的，那時款項還在賣家帳戶裡，不能回答這一題 | **被拒**：錯誤碼歸進 3.4 對照表「永久拒絕」那一列；第一步 的 mutant「永久拒絕後又發了一筆」用這個錯誤碼寫。轉帳後的撤回在賣家出金後多數會失敗，計畫「延後」的墊付與催收觸發條件成立，要在上線前做（4.3 第 1 點） | **撤成負餘額**：對照表用「賣家可用餘額不足時的撤回」那一列（撤回成功），停手只剩其他永久拒絕會走到；負餘額由 Stripe 處理、平台負最終責任（A5、A6），墊付與催收照原本的觸發條件延後 | 第一步 開工前（決定結果分類與一個 mutant） |
| 2 同一張訂單超過兩筆帶來源的轉帳 | 同一筆收款、同一個賣家帳戶，連續第 3、4 筆帶來源的轉帳是否成立，合計上限是否仍是來源額度。F9 只量到兩筆（670 與 335） | 一筆收款分 4 筆轉給同一個帳戶，最後一筆剛好轉滿，再多轉 1 分 | **成立，上限照來源額度**：設計不變 | **有筆數或其他限制**：對平不能一個事件發一筆，要改成累積後合併發，3.2 第 5 步與 4.1 候選 1 的失敗條件 (2) 成立，設計要先改再開工 | 第一步 開工前 |
| 3 跨兩筆轉帳依序撤回 | 一張訂單有兩筆轉帳時，先撤第一筆（全額或部分）再撤第二筆是否都成立；每次撤回後來源額度是否照 F10 的算式回來。F5 只量到同一筆轉帳分次撤，F10 只量到一筆全額撤 | 一筆收款轉兩筆（670、335），撤第一筆 670，再撤第二筆 320，每一步後試轉帳探來源額度 | **都成立**：3.2 第 5 步「最早的先、一次一筆」不變 | **第二筆被拒或額度沒有回來**：撤回對象的挑選規則要改（例如只能撤最近一筆），或 3.3「撤回成功觸發同一筆付款其他訂單」的前提不成立；設計要先改 | 第一步 開工前（規則）；額度回來那一半影響的是 第二步 |

結果（2026-12-18，全部量到）：第 1 項撤成負餘額（F14，範圍限制見 3.4 的表）；第 2 項四筆都成立、上限照來源額度（F11）；第 3 項依序撤回都成立、順序不受限、額度逐次回來（F12）。三項都是結果 A 或 B 裡「設計不變」的那一種。補測另外量到 F13：收款的款項變成可用之後，帶來源的轉帳還要平台的可用餘額加待入帳餘額夠；訂單鑑賞期滿才撥款，所以每一筆轉帳都受這個限制，而應得以入帳毛額為基數（跨幣別 ADR S3）時平台湊不滿。這不改變模型，改變的是第二步「應得」的基數，Will 2026-12-18 已決定由賣家負擔（第 7 節「手續費」一列），F13 剩下的影響見 3.4「延後重送」。
