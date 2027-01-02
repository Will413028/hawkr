# notification/internal/intake

意圖管線：來源 transaction 內只排意圖，worker 展開。規格：`backend/docs/modules/notification.md` §3。

## 不變量

- 同步訂閱者（`subscribers.go`、`subscribers_content.go`）只呼叫 `Accept`：插 `intents` 列並排 `notification.process_intent`；token 清除訂閱者是白名單。`Accept` 不接受 `Spawned` 型別（它沒有自己的冪等鍵）。守門：`TestSynchronousSubscribersOnlyAccept`、`TestAcceptOnlyInsertsTheIntentAndEnqueues`。
- `Process` 在 transaction 外讀意圖並解析收件人（`Entry.Expand`：參數裡有帳號的型別等同 `Resolve`；只帶 `store_id`、`buyer_id` 的型別經 `registry.Resolver` 讀 buyer、seller）。沒有存活收件人、actor 帳號就是收件人時略過。再開 transaction：不上鎖檢查帳號、買家或店家（`CheckRecipient`），然後 `Blocked` 檢查收件人與 actor 之間的封鎖。略過時同 transaction 把意圖參數換成 `'{}'`（D16）；收件人已離開時讀依法保留（清除前讀取，不鎖帳號列），有保留就留著參數（`TestSkippingADepartedRecipientWaitsForAHoldBeingPlaced`）；意圖一位收件人：送達的 transaction 先寫 `intents.recipient_*`（只在欄位為空且參數還在時寫），沒寫到就不送達、直接結束；略過時只清欄位為空的意圖。
- 守門：`TestStoreEventResolvesToTheOwnerAccountAndStore`、`TestSelfNotificationIsSkipped`、`TestRetryAfterABlockDoesNotScrubAnAlreadyDeliveredIntent`、`TestRerunAfterTheInboxItemWasDeletedDoesNothing`、`TestProcessLeavesAnIntentAnotherRunClaimed`、`TestOverlappingRunDoesNotRestoreADeletedInboxItem`、`TestOverlappingRunDoesNotDeliverAScrubbedIntent`、`TestProcessDoesNothingWhenTheIntentExpiredMeanwhile`、`TestASkippingRunDoesNotScrubAnIntentAnotherRunDelivered`。
- 參數裡的 ID 小於等於 0 或依賴模組回 InvalidInput 是永久錯誤（`ErrBadParams`，取消 job）：`TestProcessCancelsAnIntentWithAnInvalidBuyerID`。
- 封鎖略過：買家與買家（任一方向）、買家與店（買家封鎖店，或店封鎖買家）；店與店沒有；讀不到封鎖時回錯誤讓 job 重試，不當作沒封鎖。守門：`TestBlockedPairsAreSkippedInBothDirections`、`TestBlockedCoversEveryPairAndDirection`、`TestBlockedReturnsReadErrorsInsteadOfDelivering`。
- fan-out：母意圖型別宣告 `Broadcast`，`Process` 遇到只排 `notification.fanout_intent`；`Fanout` 每頁呼叫 `Targets`（收 `PageRequest`：游標、頁大小夾到 `registry.MaxFollowerPage`、母意圖事件時間；只通知事件發生時已追蹤的人），回傳的游標與是否結束由底層分頁決定、不由收件人數推得（型別濾掉整頁照樣往下一頁），每位收件人一個子意圖（子型別宣告 `Spawned`，冪等鍵 `registry.SpawnedKey`＝母意圖鍵加收件人 ID）與一個 `process_intent` job，下一頁的 job 同一個 transaction。
- 排頁 job 的唯一鍵不含 Completed、含 Running，只省工；正確性靠子意圖冪等鍵，重跑任何一頁都不重複。
- 守門：`TestFanoutPagesFollowersAndRerunningCreatesNoDuplicates`、`TestFanoutPageJobStatesFollowRiverRulesAndExcludeCompleted`、`TestRiverAcceptsTheFanoutInsertOpts`、`TestFanoutContinuesPastAPageThatTheTypeFilteredEmpty`、`TestFanoutSkipsLateFollowersAndClampsAnOversizedChunk`。
- `Resolver` 由根套件的 `newResolver(buyer, seller, reporters)` 組成（店家讀 seller 的 `Store`，不用 legacy 的 `ResolvePrincipals`）；只有宣告 `Expand` 或 `Broadcast` 的型別用到。守門：`TestNewResolverReadsStoresAndStoreBlocksFromTheRealSeller`。
- 治理與交易側的同步訂閱者在 `subscribers_governance.go`（根套件 `subscriptions.go` 登記，每個事件一個）：每個函式語法上剛好一處 `Accept`，只准加上 `governance_intents.go` 的純函式（由事件決定型別與參數，沒有 I/O）。措施請求的裁定（接受與駁回）都登記 `store_measure_request_decided`，接受申覆的撤銷（`RevokeAppealAccepted`）與接受解除請求的結束（帶 `RequestID`）不另登記（D3，同一次處置一則）；作者通知由買家措施的事件觸發，只給買家作者。
- 治理訂閱者的守門：`TestGovernanceSubscribersOnlyAccept`、`TestGovernanceIntentHelpersArePure`、`TestRequestDecidedIntentRegistersEveryDecisionAsRequestDecided`、`TestMeasureRevokedAndEndedSkipTheAcceptedRequestDisposition`、`TestBuyerContentTakedownsNotifyTheAuthorAsHiddenAndLifted`。
- `Resolver.CaseReporters`（根套件的實作從游標接著讀 moderation 那一邊的檢舉人，游標是檢舉人號碼）給結案的檢舉人 fan-out；worker 組 `moderation.CaseReader`，serve 組完整 `moderation.Module`。
- 行銷類推播的靜音時段（台北 22:00 含到 09:00 不含，D26）在送出當下判斷：`deliver` 每次執行（含重試）落在靜音時段就 `river.JobSnooze` 到 `QuietHoursEnd`（不佔重試次數），收件匣列不延後；型別宣告 `NotAfter` 且在靜音結束前失效（券到期）時立即送出。`voucher_expiring` 每券一則、冪等鍵取 `voucher_id`（D27），送出前以 `Entry.StillValid` 重查，不成立標 `no_longer_valid`。守門：`TestARetryInsideQuietHoursIsDeferredNotSent`、`TestVoucherExpiringBeforeQuietHoursEndIsSentImmediately`、`TestQuietWait`、`TestVoucherNoLongerAvailableAtSendTimeSendsNoPush`。
