# moderation/internal/retention

檢舉人可清除時的資料清除與檢舉說明保存期。

## 不變量

- `OnBuyerErasable` 只排 `moderation.erase_reporter`（不訂停用事件）；`moderation.erase_reporter_sweep` 每 15 分鐘只讀 `pub_erasable_buyers()` 補排（`TestReporterSweepRequeuesErasableReportersWithDataLeft`）；job 與店家退場訂閱者才鎖 `reports` 與 `reporter_daily_counts`；送出路徑的鎖順序見 `internal/report/AGENTS.md`（`internal/platform/lockorder`）。
- 店家退場的清除（`ClearStoreReporter`，由 `Sanctions.OnStoreRetired` 在內容關閉之後呼叫）在 seller 的退場 transaction 內執行，seller 已先鎖店家列（`RetireDueStores` 的 `FOR UPDATE`），之後才鎖 `reports`、`report_requests`、`reporter_daily_counts`；店家檢舉人的送出（`report.attempt` 的 `lockReporter`）開頭先以 `LockNotRetired`（`FOR KEY SHARE`）鎖店家列，再鎖 moderation 的列，兩者都是店家列先於 moderation，並行時在店家列上序列化：送出先到，退場這一輪被 `SKIP LOCKED` 跳過；退場先到，送出等它提交後看到已退場回 NotFound（`TestRetiredStoreCannotSubmitAsReporter`）。
- 鎖的必要條件：新檢舉在凍結時已因 `CapChatRead` 被擋，鎖擋的是凍結前返回的重送與對進行中案件的補充。
- 買家檢舉人同理以 `Buyer.LockNotClosed` 與 `OnBuyerDeleted` 序列化（`TestClosedBuyerCannotSubmitAsReporter`），買家沒有凍結前的擋，鎖是唯一守門。依賴 `reports_store_reporter_time` 索引找該店的檢舉列。
- 證據快照與其 SECURE 媒體副本不由此套件清除；`platform/preservation` 管理 holder，owner cleanup 在無 active hold 後刪快照並同 transaction 對副本呼叫 `MarkDeleted`。此套件只清 `report_submissions` 的說明與訂單編號（記 `cleared_at`）、冪等紀錄與每日計數列，檢舉列、送出列及 reporter ID 留著。資料清除守門見 `lifecycle_integration_test.go` 的 `TestDescriptionsAreClearedWithTheSnapshots`、`TestStoreRetirementClearsStoreReporterDataButKeepsTheReports`；報告說明到期與冪等清除也由同檔覆蓋。
- `submission_evidence` 走與說明相同的三條清除路徑：列留著、清掉檔案參照，同 transaction 呼叫 media `MarkDeleted`（`TestReportAttachmentsAreClearedByTheThreeRetentionPaths`、`TestARetiredStoreReportersAttachmentsAreCleared`）。結案設到期日涵蓋每一種快照擁有者（`TestClosingAProductOrStoreCaseExpiresItsSnapshotHolds`）。
