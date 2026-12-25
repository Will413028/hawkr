# payment 模組行為規格：信用卡爭議

模組規格索引：`backend/docs/modules/payment.md`。決定：ADR `docs/adr/2026-12-24-record-card-disputes-before-pii-purge.md`、`docs/adr/2026-12-24-recover-lost-disputes-from-sellers.md`。

## 14. 爭議

payment 記住每筆 Stripe 爭議的現況，給訂單一方問「這些訂單有沒有未結束的爭議、最後一筆何時結束」，並把爭議實際扣走的錢算進賣家訂單的應得。爭議不改變付款、退款與訂單狀態。

### Stripe 設定

付款的 webhook destination（`POST /webhooks/stripe-payments`，簽章密鑰 `STRIPE_PAYMENT_WEBHOOK_SECRET`）必須訂閱 `charge.dispute.created`、`charge.dispute.updated`、`charge.dispute.closed`、`charge.dispute.funds_withdrawn`、`charge.dispute.funds_reinstated`。

### 收斂

- **事件**：驗簽後寫 inbox，路由鍵是 `dispute/` 加爭議 ID（事件種類由本系統在收件時標明，不從 provider 的 ID 格式推斷；付款與退款的補掃對不到這種路由鍵，不動它）。inbox 只存路由鍵，不存事件本文（本文的舉證與帳單資料含買家個資；付款與退款事件也一樣）。handler 只依路由鍵排以爭議 ID 為唯一鍵的 `payment.dispute_sync`，不讀事件內容、不標記已處理。
- **同步**：job 在 transaction 外向 provider 重讀爭議，再於一個 transaction upsert `payment.disputes`、把讀取開始前收到的事件標為已處理；還有未處理事件時 job snooze 再讀。重送與亂序因此收斂到 provider 的現況。`fetched_at` 是讀取開始時刻，較舊的讀取不覆蓋較新的。守門：`TestAnOlderDisputeReadNeverOverwritesANewerOne`。
- **對回付款**：以爭議的 PaymentIntent ID 經 `payment_attempts` 對回付款（被取代的舊嘗試也對得到）。對不到任何付款時記 error log、不建列、事件標為已處理。寫入成功的同一個 transaction 依序作廢改判的退款結案、寫訂單分配、呼叫 `moneyChanged`（記收入明細、把付款底下已放行的訂單排進對平）；被擋下的過期讀取三件事都不做。守門：`TestADisputeWriteQueuesTheSettlementOfEveryReleasedOrder`、`TestRedeliveredAndStaleDisputeReadsAddNoReversal`。
- **補掃**（`payment.dispute_sweep`，6 小時，啟動時也跑）：未結束、已 `lost` 但還讀不到扣款紀錄、或扣款讀不出來，而且超過 6 小時沒讀過的爭議重排同步；provider 最近 3 年建立的爭議中，狀態或實際扣款不同的排同步（已結束後又重開、狀態不變的部分返還也在內），缺列的只在建立後 30 天內排（對不到付款的爭議不會一直重讀）；inbox 超過 1 分鐘未處理的爭議事件補排同步。掃描週期與閒置門檻都是 6 小時，漏送時同一筆爭議的實際重讀間隔最長約 12 小時。

### 狀態

- 存狀態、時間、爭議金額與幣別（`amount`、`currency`），以及實際扣款（`settlement_debited`、`settlement_currency`）；不存原因與爭議費。爭議的金額與幣別可能與原付款不同（部分爭議、匯率），換算不了時金額留空，紀錄照寫。
- `status` 存 provider 的原字串，CHECK 只限格式與長度。
- 結束：`won`、`lost`、`warning_closed`、`prevented`。
- 未結束：`warning_needs_response`、`warning_under_review`、`needs_response`、`under_review`、`appeal_needs_response`、`appeal_under_review`，以及本程式不認得的狀態（清除個資不可復原，不認得就當未結束，並記 warn log）。守門：`TestAnUnknownDisputeStatusIsStoredAsIsAndCountsAsOpen`。
- `closed_at` 是本系統第一次讀到結束狀態的時刻（provider 沒有結束時間；比實際晚只會延後清除）。之後讀到相同的結束狀態時不變；換成另一種結束狀態時（中間的申訴沒讀到）重新記；回到未結束狀態（例如輸掉後申訴）時清空，再結束時重新記。

### 扣款

- **實際扣款**：爭議的 `balance_transactions` 的 `amount` 合計取負，下限 0，不含 `fee`；開立扣走、返還加回，所以部分返還自然反映。沒有任何紀錄時留空。紀錄的幣別彼此不同、換算不了，或和付款的入帳幣別不同時留空並記 error log。守門：`TestStripeTheDisputeDebitIsTheNetOfTheBalanceTransactionsWithoutTheFees`。
- **分配只決定一次**（`disputes.allocation`：空、`AUTO`、`MANUAL`）：詢問階段或還沒有大於 0 的實際扣款時不決定、不寫 `dispute_orders`。第一次讀到扣款的同一個 transaction 決定：單店付款是 `AUTO`；多店付款的爭議金額（和付款同幣別）大於等於各訂單「應收 − 已實際退出」的合計時是 `AUTO`，依該比例寫每張訂單的權重（付款幣別；全部退完時依應收比例）；其他情況（部分金額、金額不明、幣別不同）是 `MANUAL`、列為待指定，指定前不向任何賣家扣。已實際退出 = 每筆退款金額 × 它狀態為 `SUCCEEDED` 的嘗試數；在途退款可能失敗，不算已退，因此判定不明時落在 `MANUAL`。守門：`TestARefundInFlightIsNotCountedAsReturnedWhenADisputeIsAllocated`。之後的讀取與退款不重新決定，權重不改寫，只依權重用最新扣款重算各訂單的扣款（最大餘數法，合計等於扣款）。守門：`TestAWholeDisputeOfAMultiStorePaymentIsSplitAcrossTheOrders`、`TestAPendingAssignmentIsNotDecidedAgainAfterARefund`、`TestAnInquiryIsAllocatedOnlyWhenMoneyIsTaken`、`TestEverySucceededRefundAttemptCountsAsMoneyAlreadyReturned`。
- **讀不出來**：扣款紀錄無法解析或幣別不符時，保留先前讀到的扣款，另記 `debit_unreadable_since`（第一次讀不出來的時刻）；爭議金額讀不到時也保留先前的值。有標記時（`won` 除外）相關訂單視為事實未到、記 `FACTS_PENDING`、不動錢，進行中的爭議也一樣；相關訂單是分到這筆爭議的訂單，還沒決定分配時是付款底下全部訂單。正常讀到後清除。守門：`TestAnUnreadableDebitKeepsTheMoneyHeld`、`TestAnUnreadableAmountLeavesTheSplitAsDecided`。
- **判斷**（檢視 `payment.dispute_states`，清單、扣項與後台待辦共用）：是否屬於有效付款嘗試、對外狀態、扣款是否未到、是否待指定、是否因扣款讀不出來而停住付款。
- **扣款讀不出來時營運能做的事**：到 Stripe 後台核對爭議實際扣款；系統沒有手動輸入扣款的操作，只能等下一次讀取讀得出來（讀出後自動對平），或在本系統把爭議改由平台承擔（`ABSORB`，停住的款項照對平轉給賣家、不向賣家扣）。`disputes.debit_unreadable_since` 記第一次讀不出來的時刻，重讀仍失敗不覆寫，讀得出來清空。`warning_closed`、`prevented` 而讀不出扣款、也沒有大於 0 的可讀扣款時不能斷定沒有扣款，對外狀態是 `OPEN`（賣家看到平台正在確認金額），所以可以 `ABSORB`。
- **扣項**（檢視 `payment.dispute_deductions`，對平、賣家收入、後台清單與帳戶開通時挑訂單共用）：分到的實際扣款減去以同一筆爭議結案（`RECOVERED_BY_DISPUTE`）的退款入帳金額，下限 0；`AUTO` 只抵同一張訂單的結案，`MANUAL` 抵這筆付款所有訂單的結案，所以先登記或先指定結果相同，同一筆爭議不向兩家收。守門：`TestADisputeAssignedOrRecordedInEitherOrderIsRecoveredOnce`。下列情況是 0：`won`（不看扣款紀錄）、平台承擔、爭議屬於已被取代的付款嘗試。詢問階段沒有扣款紀錄，所以也是 0。
- **對平**（§10）：未結束的爭議只從保守應得扣（扣住還沒轉的，不收回已轉的）；結束的爭議同時從確認應得扣（收回）。只因為進行中的爭議而停在兩者之間時視為平衡、不寫卡住原因，不會進撥款異常清單。`lost` 但沒有扣款紀錄時訂單記 `FACTS_PENDING`、不動錢（相關訂單同上）。扣款超過訂單淨額的部分由平台承擔，不向同一筆付款的其他訂單扣。改判（`lost` 回到未結束、`won`）與部分返還由同一個對平轉回。
- 守門：`TestAnOpenDisputeWithholdsTheUntransferredMoneyAndAWinReleasesIt`、`TestAnOpenDisputeTakesNothingBackUntilItIsLost`、`TestARefundRecoveredByTheSameDisputeIsNotDeductedTwice`、`TestAnOpenDisputeNeverShowsUpAsAStuckPayout`。

### 後台

`PaymentAdminService`。寫入都鎖付款列、呼叫 `moneyChanged`，並在同一個 transaction 寫稽核（`payment_dispute`，理由必填、至多 255 字）。

- **狀態**（`PaymentDisputeStatus`，client 不讀 provider 原字串）：`OPEN`（未結束與不認得的狀態）、`WON`（賣家勝訴）、`LOST`（買家勝訴；`warning_closed`、`prevented` 但實際扣款大於 0 也算，因為錢已被扣走、賣家也被收）、`CLOSED`（`warning_closed`、`prevented`、沒有實際扣款而且扣款讀得出來：後台顯示「已結束」；扣款讀不出來時是 `OPEN`）。狀態、可用操作、待指定、登記「已由爭議取回」與改判時作廢結案都用這一條規則。
- `ListPaymentDisputes`（`payment.disputes.list`）：依訂單編號或「只看待指定」篩選，游標分頁、新的在前。多店與單店的待指定與扣款讀不出來的爭議列在後台待辦（`PAYMENT_DISPUTE_NEEDS_ASSIGNMENT`、`PAYMENT_DISPUTE_DEBIT_UNREADABLE`，期限 24 小時；開始時間分別是決定分攤方式的 `allocation_decided_at` 與 `debit_unreadable_since`，不是爭議開立時間），連結帶 `order_no` 與 `dispute_id`。清單另可依 `dispute_id` 只列一筆。扣款讀不出來的爭議不帶 `debited_amount` 與各訂單 `deduction`（先前讀到的值可能過期）；因此停住款項的（有效的付款嘗試、未平台承擔、未勝訴）帶 `debit_blocked`，後台扣款欄顯示「扣款金額讀不出來，款項暫停」。每筆帶爭議金額（爭議幣別）、實際扣款（入帳幣別）、是否待指定、是否平台承擔、付款底下每張訂單（`allocated`；`deduction` 只在這張訂單目前被扣或被扣住時帶：分到金額、屬於有效的付款嘗試、不是平台承擔、狀態是 `OPEN` 或 `LOST`）與伺服器決定的可用操作。待指定是指：分配為 `MANUAL` 而且還沒指定訂單，屬於有效的付款嘗試、不是平台承擔、不是 `won`，也不是沒有實際扣款的 `warning_closed`、`prevented`。
- **可用操作**：屬於被取代的嘗試、`CLOSED` 或 `WON` 沒有操作（不影響任何人的錢）；已平台承擔只給 `CHARGE_SELLER`（改回向賣家收）；其他給 `ABSORB`（改由平台承擔），分配為 `MANUAL` 的多訂單付款另給 `ASSIGN`。守門：`TestListDisputesOffersOnlyTheActionsTheDisputeAccepts`。
- `AssignPaymentDispute`（`payment.disputes.assign`）：把 `MANUAL` 的爭議指定或改指定給一張訂單。單店付款、還沒決定分配、`AUTO`、屬於被取代的嘗試時拒絕。改指定後原訂單的錢由對平補回。守門：`TestAPartialDisputeOfAMultiStorePaymentWaitsForAnAdministratorToAssignIt`、`TestAnAutomaticallyAllocatedDisputeCannotBeReassigned`。
- `SetPaymentDisputeAbsorbed`（`payment.disputes.set_absorbed`）：把單筆爭議改成平台承擔（扣項變 0，已收回的轉回）或改回向賣家收。守門：`TestAPlatformAbsorbedDisputeReturnsTheRecoveredMoneyAndCanBeChargedAgain`。

### 賣家

`GetMyOrderEarnings` 的 `disputes`（新的在前）只含自己這張訂單，不含理由、provider 的爭議 ID 與管理員。`amount` 是分給這張訂單的爭議金額、扣掉已以同一筆爭議結案的退款（入帳幣別），後台訂單的 `deduction` 是同一個值。它不是實際會扣回的金額：對平最多扣到這張訂單的淨額（§10），畫面只說爭議金額，不預測扣多少。

| 情況 | 回傳 |
|---|---|
| `OPEN`、`LOST`，有分到且金額大於 0 | 狀態與 `amount` |
| `OPEN` 還沒分到、`LOST` 還沒指定或扣款紀錄未到、扣款讀不出來 | 狀態，不帶 `amount`（畫面：平台正在確認金額） |
| `WON` | 狀態 |
| 平台承擔（`WON` 以外） | 狀態與 `platform_absorbed` |
| 指定給別的訂單、分到的金額扣抵後是 0、`LOST` 但沒有扣走任何錢、`CLOSED`、屬於被取代的付款嘗試 | 不回傳 |

守門：`TestSellerDisputeShowsOnlyWhatConcernsTheOrder`、`TestASellerReadsOnlyTheShareOfTheirOwnOrder`。

### 查詢

`DisputesByOrderNos(orderNos)`（一次至多 500 筆，一次 SQL）：每張有爭議的訂單回一列 `HasOpen`（任一爭議未結束）與 `LastClosedAt`（最後一個結束時間，沒有結束過是空值）；沒有爭議的訂單不在結果裡。爭議屬於付款，一筆付款的爭議影響它的每一張訂單（多店一次結帳）。
