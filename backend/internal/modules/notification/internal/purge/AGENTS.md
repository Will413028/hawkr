# notification/internal/purge

保留期清除與個資清除（D2、D15、D16）；兩者都由 job 分批做、每批一個 transaction、可重跑。

## 不變量

- 同步訂閱者（`OnAccountErasable`、`OnBuyerErasable`、`OnStoreRetired`、`PurgeTokensOnSuspended`）在來源 transaction 內只排 job（前三個 `notification.purge_recipient`，停權 `notification.purge_suspended_tokens`），不碰 notification 的表。守門：`TestSynchronousSubscribersOnlyEnqueue`、`TestEnqueueOnlyEnqueuesTheJob`。
- 停權 token 的 job 先共享鎖帳號列：仍停權中刪全部，已解除只刪 `last_registered_at` 不晚於停權時間的，帳號不在了就結束；註冊端的停權檢查在 `internal/app`。守門：`TestSuspendedAccountsLoseEveryTokenEvenOnesStampedAfterTheSuspension`、`TestPurgeRunAfterTheReleaseKeepsTokensRegisteredSince`、`TestRegistrationWaitsForTheSuspendingTransactionAndIsRefused`、`TestSuspensionPurgesOnlyTheTokensRegisteredByThenInAJob`。
- 補掃：每日 `notification.departed_sweep`（啟動即跑）用 `jobs.WorkPages` 分頁存游標：先按帳號 ID 走仍有資料的帳號，身分帳號可清除才排帳號範圍；再按 `seller.pub_retired_stores()` 走退場店家，只查這些店家的收件人。單筆失敗不擋其他。守門：`TestDepartedSweepQueuesPurgesForRecipientsThatStillHoldData`、`TestDepartedSweepResumesFromItsSavedCursorOntoTheNextPage`。
- 保留期 180 天：收件匣以 `updated_at`、投遞紀錄與意圖以 `created_at` 起算。`Sweep`（週期 job `notification.retention_sweep`，每 24 小時、啟動即跑）依序刪過期投遞紀錄、已沒有投遞紀錄的過期意圖、過期收件匣列；投遞紀錄還在保留期內的過期意圖留著。`deliveries.intent_id` 是 `ON DELETE RESTRICT`：投遞紀錄的 `created_at` 晚於意圖，刪過期意圖不能連帶刪掉保留期內的投遞紀錄，漏掉「沒有投遞紀錄」的條件時 job 會因外鍵失敗。守門：`TestRetentionSweepDeletesExpiredRowsOnly`。
- 收件人範圍：`AccountErasable` 是帳號的全部列；`BuyerErasable` 是該帳號的 BUYER 受眾；`StoreRetired` 是該帳號該店（`store_id`）的 STORE 受眾，同帳號的另一間店與另一個受眾不動。偏好沒有店別，同帳號可能已重開另一間店，所以 `StoreRetired` 不刪偏好（帳號範圍刪全部、買家範圍刪 BUYER 偏好）。守門：`TestPurgeAfterEachDeletionEvent`。
- `Recipient` 的順序：先把該收件人的意圖參數換成 `'{}'` 並清掉收件人欄位（意圖經收件人欄位找到），再清投遞紀錄的送出文字與語系（列留著，D16），再刪收件匣列（連結隨列刪除，所以意圖要先處理），最後刪偏好（單店範圍不做）。每一步已處理的列不再符合條件，重跑安全。
- 清除只在身分可清除或店家退場之後做；停用之後才處理的意圖由 intake worker 的收件人檢查擋掉（`TestIntentProcessedAfterBuyerDeletedOrStoreRetiredCreatesNothing`）。`Recipient` 不鎖帳號列，靠清除前讀取與登記互斥（`TestPurgingARecipientWaitsForAHoldBeingPlaced`、`TestPurgingAStoreIntentWaitsForAHoldOnTheStoreBeingPlaced`）。
- 依法保留：`Recipient` 與 `Sweep` 每批先鎖自己的列，再讀依法保留。帳號被保留整批不動，店家被保留跳過該店的列；到期批次以游標往後走。守門：`TestRecipientPurgeKeepsHeldPartiesUntilReleased`、`TestRetentionSweepKeepsHeldPartiesRowsAndStillReachesTheOnesBehindThem`。
- 一個意圖只有一位收件人（公告意圖沒有），清除與到期的保留判斷只看 `intents.recipient_account_id`、`recipient_store_id`。清意圖與刪收件匣列是不同 transaction，中間寫入的意圖或解除的保留會留下還連著未清參數的收件匣列：只清內容不刪，下一次清除再處理。守門：`TestIntentParamsStayWhileTheRecipientIsHeld`、`TestExpiryKeepsADeliveredIntentWhileItsRecipientIsHeld`、`TestPurgingAStoreIntentWaitsForAHoldOnTheStoreBeingPlaced`、`TestPurgeKeepsTheInboxRowOfAnIntentWrittenAfterTheIntentStep`。
