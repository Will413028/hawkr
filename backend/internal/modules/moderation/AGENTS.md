# moderation 模組

## 職責

社群內容（貼文、留言、討論區留言）、評價、聊天訊息、買家、商品與店家（後兩者對外未開）的檢舉：送出、案件與處置。報告證據由內容擁有模組凍結與保全，moderation 保存擁有者種類和證據 ID。管理員對案件下決定，處置經擁有處分的模組建立：買家寫的內容隱藏在 social（評價在 review、聊天訊息在 im）；買家警告、限制、停權是本模組措施（`buyermeasure`），生效列在 buyer、identity。也擁有店家的措施、停權與終止合作、治理（通報、案件、認定、申覆、來函、詢問）、重刊比對與待審；限制與停權推導屬 seller。行為規格的唯一來源是 `backend/docs/modules/moderation.md`；店家寫的內容（含聊天訊息與評價回覆）下架是本模組的措施。

## 擁有的資料

schema `moderation`（表在 `db/schema.sql`，發布的函式與複合型別在 `db/objects.sql`）：社群的 `cases`、`reports`（不存結果）、`report_submissions`、`submission_evidence`、`reporter_daily_counts`、`case_measures`；店家 `store_cases`、`store_reports`、`measures`、`violations`、`match_reviews`、`authority_orders` 與其附屬表。讀取模型：無。

## 發布的讀取介面

`moderation.pub_review_items(at)`：後台待辦的部分（reviewqueue 讀，契約在 `db/pub.sql`）。期限只寫在 `objects.sql` 的 `review_<種類>(at)`（銀行帳號命中在 reviewqueue `items.sql`），規格見 `backend/docs/modules/moderation.md` §7，讀取介面見 `backend/docs/modules/moderation/internals.md`。

## 模組內部結構

- 根套件只保留 `Module`、`New`、轉呼叫方法、對外型別別名與 River 登記。
- `internal/model` 型別與值域；`report` 送出；`handle` 處理與結案；`retention` 檢舉說明與冪等紀錄的保存、買家刪除與店家退場訂閱者；`text` 伺服器句子（`make uitext`）；`view` 讀取與轉換；`store` 是 sqlc；`sanction` 型別；`ledger` 只寫列；`measure`、`governance` 見其 `AGENTS.md`。`buyermeasure` 買家處分與申覆。`repost` 重刊比對的排程與處置（`RepostQueue`、`Repost`，不變量見其 `AGENTS.md`）。`Retention`（`NewRetention`）是 worker 與事件組裝用的子集，不需要 social、seller。
- 依賴圖的唯一來源是 `internal/arch/modules.go`；依賴 catalog、social、review、im、seller、identity、media、payment、buyer、ordering、`internal/platform/preservation`；不依賴 notification。

## 不變量

- 一個對象至多一個進行中案件：partial UNIQUE `cases_one_open_content`、`cases_one_open_buyer`、`cases_one_open_store`；開案用 `INSERT … ON CONFLICT DO NOTHING` 再讀（`TestThirtyReportsShareOneOpenCaseAndOutcomesFollowTheDecision`）。
- 一人一案一檢舉（`UNIQUE (case_id, reporter_buyer_id)`）：進行中再送是補充（不吃額度、推進案件版本、至多 10 次），結案後可再檢舉（`TestSupplementSkipsTheQuotaAndMakesAStaleDecisionConflict`）。
- 冪等：`request_id` 必填，`report_requests` 以 (檢舉人, `request_id`) 記下檢舉、送出序號與 `request_hash`；重送回第一次結果，先於額度與案件狀態；內容不同是 InvalidInput。對外不露案件 ID。
- 每日上限（`model.DailyReportLimit`）是單一 upsert（`BumpDailyCount`），只算新檢舉（`TestConcurrentSubmitsAreCappedAtTheDailyLimit`、`TestAtTheLimitAResendSucceedsButANewTargetIsRefused`）。
- 每次送出同 transaction 由目標 owner 凍結證據並放 `REPORT_CASE` hold；`report_submissions` 只存 owner kind 和 snapshot ID。結案更新 case hold，案件措施另加 `MEASURE` hold，待決申覆時不定期（`TestALateAppealKeepsTheSnapshotsUntilItIsDecided`）；期限由 `internal/platform/preservation` 管，清理由 owner 執行。
- `moderation.purge_expired_reports` 依保存理由表清過期檢舉說明與冪等紀錄（`TestDescriptionsAreClearedWithTheSnapshots`、`TestReportRequestsArePurgedWithTheDescriptions`），案件與檢舉列留著。
- 對象必須存在而且公開可讀（補充例外：讀不到時只收文字），不能檢舉自己（含同帳號其他身分）；類別只能是 `policy.ReporterSelectableFor(種類)`。
- `OpenReportCounts` 只算進行中案件（`closed_at IS NULL`）的檢舉，已結案案件的檢舉不算，沒有進行中檢舉的貼文不在結果裡（`TestOpenReportCountsCountsOnlyReportsInOpenCases`）；`SocialAdminService.ListPosts` 在 `httpapi/social` 組合它與 social 的 `ListAdminPosts`，moderation 不依賴 social 的後台讀取。
- `Cases` 列案件新到舊（keyset `(opened_at, id)`），狀態與對象種類空值是不篩、不合法的值回 InvalidInput（`TestCasesFilterByStateAndTargetKind`、`TestCasesKeysetPagingHasNoDuplicatesOrGaps`）。
- 案件處理（`internal/handle`）的不變量：結案終態與版本轉移、處置與結案同一個 transaction 與鎖順序、停權前的店家檢查、內容下架的店家核對、後台決定的稽核紀錄，見 `internal/handle/AGENTS.md`；送出路徑 quota 預檢、owner freeze 先於 case lock 的順序見 `internal/report/AGENTS.md`；清除訂閱者與檢舉資料清除見 `internal/retention/AGENTS.md`；措施與比對待審見 `internal/measure/AGENTS.md`，來函見 `internal/governance/AGENTS.md`。

## 不負責

- 隱藏紀錄：social、review、im；限制與停權的生效列：buyer、identity。
- 限制的儲存與停權推導、店家狀態：seller。
- 後台的待辦與逾期（A7-1e）、Connect handler（`internal/httpapi/moderation`，App 與 Admin 兩個 service）、通知（A8）、聊天與評價對象（A6）。

## 決策紀錄

沿用的機制與差異在 `CARRYOVER.md`；案件粒度、決定與結果推導、快照與保留期在 ADR `docs/adr/2026-10-29-account-suspension-and-moderation.md`。
