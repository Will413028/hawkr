# moderation/internal/handle

案件的處理：管理員對進行中的案件下決定並結案，處置與結案同一個 transaction。

## 不變量

- 案件結案是終態，不重開、不改判；結案 UPDATE 以 `(id, version, closed_at IS NULL)` 轉移，0 列回 `VersionConflict` 並回滾處置（`TestDecideRollsBackTheActionWhenCloseLosesTheRace`）；新檢舉掛進既有案件讓 `version` 加一，管理員讀到之後才掛進來的檢舉讓結案衝突（`TestAReportAttachedAfterTheAdminReadMakesTheCloseConflict`）。決定只存在案件，檢舉的結果由案件的決定與檢舉的標記推導，不存逐筆 outcome。
- 標記、改嚴重度鎖案件列並核對版本，寫入後版本前進並記稽核；同一標記重送不寫（`TestMarkReportIsAuditedVersionedAndClearable`、`TestChangeCaseSeverityWritesANoteAndOnlyWhileOpen`）。結案撤回未回覆的詢問（`TestClosingTheCaseWithdrawsItsOpenInquiry`）。
- 內容已被刪除時：警告、限制、停權用快照裡凍結的作者；買家內容下架回 FailedPrecondition、什麼都不寫（`TestTakedownOfDeletedBuyerContentIsRefused`、`TestTakedownOfAPurgedReviewIsRefusedAndAWarningStillWorks`），店家內容下架用快照凍結的店家驗證並建立措施（`TestTakedownOfDeletedStoreContentVerifiesAgainstTheSnapshotAndStillCreatesTheMeasure`、`TestWarnAndBanUseTheFrozenAuthorWhenTheContentIsGone`）。
- 評價與聊天訊息：作者一律取快照凍結的作者（不回頭問 review、im）；下架與解除不取擁有者的守門（`TestTakedownWorksWhileTheAuthorIsDeactivated`）；店家寄的聊天訊息不能做買家措施（只能下架）。
- 店家寄的聊天訊息（CHAT_MESSAGE）與店家的評價回覆（REVIEW_REPLY，`content_id` 是評價 ID）只能 TAKEDOWN：措施以案件快照參照存證，措施交易直接呼叫 im、review 的 `ApplyTakedown` 鎖內容列並核歸屬，之後鎖案件列（鎖序 seller → im／review → moderation，`TestTakedownRacesWithEraseAndSendWithoutDeadlock`、`TestReplyTakedownRacesWithReviewHideWithoutDeadlock`）；回覆的 WARN、BAN 是 InvalidInput（`AllowedOn`）。
- 決定指明 `ActionBuyerTakedown` 或 `ActionTakedown`，作者不符在任何寫入前拒絕（後者靠 `CheckTakedownStore`）。買家寫的內容下架經 `buyermeasure`（`BuyerID` 有值的 `ApplyTakedown`），沒有另一條隱藏或撤銷路徑；同一內容已下架回 `DECIDE_ALREADY_HIDDEN`（`TestTakedownOfAlreadyHiddenContentIsRefused`）。
- 後台決定留稽核：`DecideCase` 在結案後同 transaction 呼叫 `adminaudit.Record`（`Actor.Action` 必填，是後台 RPC 的 procedure 名稱，缺漏是接線錯誤、回未分類的 internal error），版本衝突回滾時紀錄跟著消失（`TestDecideWritesTheAdminAuditRecordInTheSameTransaction`）。
- 處置與結案在同一個 transaction：擁有效果的模組（social、review、im、identity、buyer、seller）的列排在 moderation 之前，先呼叫它們；寫自己的認定、措施之前鎖案件列並核對版本，結案 UPDATE 最後寫。模組內的表順序見 `internal/platform/lockorder` 的 `Tables`（`TestDecideAndADirectMeasureOnTheSameStoreKeepTheLockOrder`，`internal/app` 的 `TestBuyerDecisionAndADirectMeasureKeepTheLockOrder`）。
- 店家寫的內容只能走內容下架，店家取自案件的內容快照（措施只存案件快照的證據參照），內容還在時 social 現在的作者與歸屬必須是同一家店（`CheckTakedownStore`）；內容已有生效中的下架措施時不建新措施、不另產生認定，案件記 `REUSED`；買家措施不能指向店家，店家不能被停權。
- 結案事件（D24）：`Decide` 在結案 UPDATE 之後、稽核之前同 transaction 發 `CaseClosedEvent`（案件 ID、對象種類、結果類別、政策分類清單；不帶處置種類與檢舉人清單）；版本衝突回滾，事件不發。守門：`TestCaseClosedEventFailureRollsBackTheDecisionAndTheTakedown`、`TestStaleDecidePublishesNoCaseClosed`。
- 買家措施經 `buyermeasure.CreateInTx` 建立：它先鎖帳號與買家列，停權讀 `seller.CurrentStore`（不鎖店家列），有店回 `ACCOUNT_HAS_STORE`；停權與開店都先鎖帳號列（`TestBanRefusesAnAccountThatOwnsAStore`，`internal/app` 的 `TestSuspendWaitsForAnOpeningStoreAndThenSeesIt`、`TestOpeningWaitsForASuspensionAndThenIsRefused`、`TestBanAndStoreOpeningKeepTheLockOrder`）。
- 結案條件在處置之後核對：`VIOLATION` 要有生效認定或仍生效的 `REUSED`、`CREATED` 處分，`NO_VIOLATION` 只被仍生效的 `CREATED` 處分擋下（`TestConclusionsAreCheckedAgainstTheCaseRecords`、`TestACaseWithTwoMeasuresStaysAViolationAfterOneIsRevoked`、`TestADirectBuyerMeasureIsLinkedToTheOpenBuyerCaseWithoutBlockingNoViolation`）。
- 商品下架依指定的送出（`Submission`）取快照，送出要屬於本案（`TestProductTakedownUsesTheChosenSubmissionOfItsOwnCase`）；商品與店家的主體取案件的 `subject_store_id`；店家案件只能做店家層級處分（`TestStoreCasesTakeOnlyStoreLevelMeasures`）。
