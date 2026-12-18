# payment/internal/charge

付款與退款：provider 中立的 port、付款列與嘗試歷程、建立、同步與補掃、inbox handler。規格：`backend/docs/modules/payment/charges.md`、`backend/docs/modules/payment/refunds.md`、`backend/docs/modules/payment/internals.md`。計畫：B2 步驟 3。

## 不變量

- 外部呼叫（provider、訂單 port）不在 transaction 內：先讀訂單，再一個 transaction 寫「建立中」的列、嘗試與補做 job，提交後在請求內帶列上的冪等鍵建立 PaymentIntent。守門：fake 的 `Violations`、`TestCreatePaymentCreatesTheIntentAfterCommitOutsideTheTransactionWithTheStoredKey`。
- 失敗或逾時回 pending（`CREATING`），補做 job 與掃描以同一把鍵重送；呼叫前先記 `create_called_at`（獨立提交）；補做 job 延到請求內上限之後。守門：`TestCreatePaymentWhenTheProviderFailsReturnsPendingAndTheJobRetriesWithTheSameKey`。
- 搬錢呼叫的結果三分，查回才收斂（D68）：`ErrPermanent` 終局；`ErrRetryableRefusal` 只在這把鍵的第一次呼叫被拒絕才換新冪等鍵、不計期限；其餘不明，`ResendWindow`（23 小時）內同鍵重送，之後新舊鍵都不重送、只以 `Find*` 查回：帶 `created` 下限（第一次呼叫前記下的時刻減 `ListClockSkew`）、翻到列表結束，查回失敗不算證明不存在（D16）；401／403 仍是不明，另記 error log（`AuthRejectedError`）。守門：`TestAfterTheResendWindowAnUnknownCreateIsNeverReplayedWithoutProvenAbsence`。
- 查回找到收下，查無滿 `NotFoundAfter`才 FAILED；連續查回失敗、與 provider 不符進 `ANOMALY`：佔住唯一索引與退款額度、補掃跳過、寫 error log（不發事件），由 `ResolveAnomaly` 人工結案（核對證據；原因代碼與備註必填，同 transaction 寫 adminaudit）。守門：`TestAnUnknownMovementNotFoundIsFailedOnlyAfterTheWaitAndThenSentAsANewRow`。
- 一筆付款對 N 張訂單應收（`payment_orders`，`order_no` 唯一；過渡期 N=1，D13）、同時只有一個有效 PaymentIntent（D8）；`transfer_group` 是付款 ID。`payment_attempts` 每次嘗試一列，`superseded_at` 為空的是有效的，付款列的外部 ID、冪等鍵、呼叫時刻是它的鏡像。`CREATE_FAILED` 或 `CANCELED` 且訂單仍可付時，同一列換新鍵重設，新嘗試另寫一列。守門：`TestASecondCreatePaymentForTheSameOrderProducesNoSecondIntent`。
- 事件與同步依外部 ID 經歷程表對回付款列；快照寫進它所屬的嘗試，只有有效嘗試的快照寫付款列。舊 PaymentIntent 晚到成功：列未入帳就記成功並發事件、原有效的排取消；列已入帳則標 `excess_paid_at`（不自動退款）；未結案則排取消。守門：`TestALateSuccessOfTheOldIntentAfterARepayIsRecordedAndTheNewIntentIsCanceled`。
- 改綁 provider：建立中、沒有外部 ID 的列只在舊 provider 從沒呼叫過時才改成目前的，呼叫過的進 `ANOMALY`。守門：`TestACreatingRowOfAnotherProviderThatWasCalledGoesToAnomalyInsteadOfBeingRebound`。
- 狀態只由快照推導（`Next`）：入帳是終局；取消後入帳由成功勝出；不認得的狀態、金額不符不寫入。守門：`TestNextFollowsTheDecisionTable`。
- handler 只排同步 job（付款 ID 唯一鍵）、不標記已處理、不讀事件內容；同步重讀後同 transaction 發 `PaymentChanged`（帶全部訂單應收）並標記讀取開始前收到的事件。守門：`TestTheEventHandlerNeverTrustsTheEventContent`。
- 付款說明存在列上（至多 200 字，沒有商品名用訂單編號）；client_secret 不存，`GetPayment` 等待付款時向 provider 讀。守門：`TestGetPaymentReturnsTheSecretOnlyWhileAwaitingAndOnlyToTheOwner`。
- provider 名稱 `stripe_payments` 與收款帳戶不同。Stripe adapter 的錯誤三分依 HTTP 狀態，查回用強一致列表、不用 Search。守門：`TestStripeMoneyErrorsAreClassifiedIntoThreeWays`。
- 補掃：閒置的建立中列、久未讀的未結案付款、被取代又未結案的舊嘗試、有舊的未處理事件的付款。守門：`TestSweepQueuesIdleCreatesStaleReadsAndOldUnprocessedEvents`。
- 賣家款項：轉帳與收回是同一張 `movements`，一列一次 provider 呼叫；一張訂單同時只有一筆 `CALLING` 或 `ANOMALY`（`movements_unsettled`）。金額由對平函式（`Reconcile`）依「應得 − 已移動」算定：保守應得扣掉 `PENDING`、`REFUNDING`、`SUCCEEDED`、`ANOMALY` 的退款，確認應得只扣 `REFUNDING`、`SUCCEEDED`；兩者之間不動錢（`FACTS_PENDING`）。暫時性拒絕延後重送、不設次數上限；永久拒絕停手到後台重新嘗試。守門：`TestReleaseTransfersTheWholeEntitlementOnceAndIsIdempotent`、`TestRandomEventSequencesSettleEveryOrderOrLeaveItBlockedWithAReason`。
- 退款：鎖付款列、訂單應收列後以 `(訂單應收, request_key)` 冪等、加總這張訂單的非失敗退款（含 ANOMALY）守累計上限（訂單應收金額，不看移動、不看同付款別張訂單）；`REFUNDING` 由事件或掃描排的同步重讀到終局，發 `RefundChanged`。退款不記收回，建立、被接受、失敗各在同一個 transaction 排對平佇列（`requestSettle`），收回由對平決定。守門：`TestTwoOrderReceivablesUnderOnePaymentGetIndependentRefundCaps`、`TestARefundAfterTheFullTransferIsOnlyReversedOnceTheProviderAcceptsIt`。鎖順序見規格 §7。
- schema 守移動與退款的不變量：`TestTheSchemaGuardsTheMovementAndRefundInvariants`；狀態型別與 CHECK 相同：`TestStatusTypesMatchTheSchemaChecks`。
- 關閉：`CloseForOrder` 排 `payment.charge_close`，`Close` 在 transaction 外取消；建立中先等建立收斂（job snooze、不放棄）才取消，不留孤兒 PaymentIntent。
- 不負責：訂單狀態、逾期與自動退款的判斷（訂單一方，D5 修訂）。
