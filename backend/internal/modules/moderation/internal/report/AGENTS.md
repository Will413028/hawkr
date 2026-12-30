# moderation/internal/report

檢舉的送出與檢舉人自己的清單。

## 不變量

- 每次送出在呼叫方 transaction 凍結 owner 證據並放 `REPORT_CASE` hold；`report_submissions` 只保存 owner kind 與快照 ID。新檢舉順序是無鎖 quota 預檢 → owner row lock 與 freeze → moderation case lock／insert → quota recheck 與 bump；超額時整筆回滾。補充（`supplement`）同樣先 owner 後 case，不動額度。`request_id` 重送先於任何額度、限流與上限：case lock 之後用 `replayFirst` 重查再檢查；短時限流先問 `CountsTowardReportLimit`。跨模組鎖依 backend 的全域底層到上層順序，owner snapshot 與 hold 原子提交。
- 檢舉人守門（`checkReporter`）與目標 owner row locks 都在 moderation case lock 前，已退場或關閉回檢舉人專屬 NotFound。店家用 `Seller.LockNotRetired`（`FOR KEY SHARE`）：店家退場時只清一次檢舉人的冪等紀錄與每日計數，之後才寫入的沒有人清。買家用不上鎖的 `Buyer.RequireNotClosed`：晚寫入的列由 `moderation.erase_reporter_sweep` 補清（見 `internal/retention/AGENTS.md`）。被檢舉的買家不另外鎖，證據凍結讀不到已關閉的買家。
- 每日額度、去重與冪等的規則見模組 `AGENTS.md`。
- 檢舉人是買家或店家（`SubmitInput.ReporterBuyerID`、`ReporterStoreID` 恰好一個為正）：店家只能檢舉 CHAT_MESSAGE，`MessageForReport` 以 `im.Party` 的店家核對對話方；本人核對（`notSelf`）以帳號比，店家取 `seller.Store` 的 `AccountID`；額度走 `BumpStoreDailyCount`。REVIEW_REPLY 由買家檢舉，經 `ReviewForReport` 讀回覆，沒有回覆或已被下架是 NotFound（`TestReviewReplyTakedownHidesOnlyTheReply`）。
- 評價與聊天訊息的檢舉經 review 的 `ReviewForReport`、im 的 `MessageForReport`（唯讀、不鎖列、加入 `SubmitReport` 的 transaction）；聊天證據包含被檢舉訊息與前後各 `ChatContextWindow` 則，前後文已隱藏或已抹除的是墓碑（`TestChatReportFreezesContextWindow`）；非對話方與已隱藏的訊息是 NotFound（`TestReportAuthorizationForChatAndReview`）。
- 送出事件（D24）：新檢舉與每次補充在同 transaction 發 `ReportReceived`（補充帶 `SubmissionSeq`，通知以它區分）；同一個 `request_id` 的重送直接返回，不發。`CaseReporters` 分頁讀案件一邊的檢舉人（買家或店家，`ReporterSide`），以檢舉人號碼由小到大的 keyset（一案一位檢舉人一筆的 UNIQUE 讓號碼可當游標），給結案通知 fan-out（實作在 `view.Reader`，root 的 `CaseReader` 讓 worker 不必組完整 Module 就能讀）。守門：`TestSubmitPublishesReportReceivedForEachSubmissionButNotForResends`、`TestCaseReportersPagesEveryReporterOnce`。
- 商品與店家：只有買家能檢舉，證據經 catalog、seller 的 `LockReportEvidenceTarget`／`FreezeReportEvidence`（`TestProductAndStoreReportsFreezeTheOwnersEvidence`、`TestOwnAndNeverPublicTargetsCannotBeReported`）；`order_no` 由 `ordering.ReportableOrder` 核對（`TestReportOrderNumberMustBeTheReportersOwnOrderOfThatStore`）。
- 商品與店家檢舉的名稱在第一次送出時讀一次、存在 `reports`，清單不回頭查（`TestMyReportsKeepTheNamesFrozenAtSubmissionAndHideTheNoteUntilDecided`）；補充清除 `INSUFFICIENT` 標記。
- 附件在檢舉人守門與鎖目標之前確認（media 的鎖序在前）；確認失敗時若同一 `request_id` 已記下就重跑成重送。累計上限在鎖住檢舉列之後計算（`TestReportAttachmentsAreFivePerSubmissionAndTwentyPerReport`、`TestResendingAReportWithAttachmentsReturnsTheFirstResult`）。
