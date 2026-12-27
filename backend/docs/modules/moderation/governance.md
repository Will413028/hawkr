# moderation 模組行為規格：治理（通報、案件、主管機關來函、佐證）

模組規格索引：`backend/docs/modules/moderation.md`。本檔由 seller 的規格移入，沿用原 `§N` 編號（`backend/docs/modules/moderation.md` 自己的 §1 起是社群檢舉）。

## 7. 治理：通報與案件

本節的通報寫入入口已移除：買家檢舉店家與商品走 `SubmitReport`（`backend/docs/modules/moderation.md` §2）。下列寫入端規則只剩模組程式與後台讀取，隨舊通報一起刪除。

- 通報的對象只能是曾經公開過的店（`SubmitReport` 先問 `StoreCards`，與店家卡片同一個規則，已關閉的也算）：從沒公開過的與不存在的是同一個 NotFound，不能拿來探測從沒公開過的店家 ID。

- 類別是平台共用的政策分類 `platform/policy`（契約 `api/hawkr/common/v1alpha1/policy_category.proto`）。店家治理各入口只接受自己的子集，伺服器逐入口驗證：檢舉人可選 12 個（沒有 `PLATFORM_ABUSE`），平台判定類別與認定可用 12 個（沒有 `OTHER`：認定的理由要指到條款，不能是「無法歸類」，分案時要改判成有依據的類別或直接設結果）；社群類別 `SPAM`、`HARASSMENT`、`HATE` 兩個子集都不接受。DB 的 CHECK 與 Go 的 `Values()` 一致由 `TestChecksMatchGo` 守。`FOOD_SAFETY` 是檢舉人可選的類別之一，由登入的 `CreateReport` 送出，分案期限 4 小時（其他類別 72 小時）。

- 通報人一定是登入的買家（`reporter_buyer_id` NOT NULL、`reports_reporter_check` 要求大於零，呼叫方給的業務鍵）；沒有匿名入口，也不存檢舉人的電話、email 或姓名（總範圍縮減 ADR `2026-10-27-general-ecommerce-scope-cut` D3，Will 2026-11-21 決定 G2；治理 ADR 2026-11-21 修訂）。檢舉人不能檢舉自己的店（`SubmitReportInput.AccountID` 與店家的帳號比對）。嚴重度不由檢舉人填，也不在通報上：它是案件的欄位，開案時由 admin 決定。`TestSubmitReportValidatesTheInput`、`TestAReporterCannotReportTheirOwnStore`、`TestReportSchemaConstraints`（NULL 檢舉人被 NOT NULL 擋下）驗證。 輸入格式：說明 1 到 2000 字；`product_id`、`order_no` 各 1 到 64 字、不透明、不驗證存在。

- 治理與內容檢舉分表（ADR `docs/adr/2026-09-18-seller-governance-schema-and-enforcement.md` 決策一，與下一點的決策五仍有效）。
- 去重是 partial UNIQUE，只比對還沒有結果的通報（`outcome IS NULL`），日以台北時間為界：同買家、同店家、同類別一個台北日一筆。去重期間內同一位檢舉人再次送出的不是失敗也不是新通報，而是**補充**：併成原通報的 `report_supplements` 一列（內容與佐證，只新增），原通報的版本前進，不鎖也不改案件（案件只顯示 `unseen_supplement_report_count`，不擋結案）。補充編號 `report_supplements.seq`（1 到 10，每筆通報內唯一，由 DB 保證）。「有新的補充」記在通報上：`reports.supplements_seen_seq` 是管理員最後一次分案、移動或明確已讀（`MarkReportSupplementsSeen`，不讓 etag 前進）這筆通報時看到的最新補充的編號（0 = 沒看過；比編號不比時間，不依賴任何時鐘；三個動作都帶讀到的 etag，etag 含當時全部補充，所以做了就等於看過；`GetReport` 讀取不記、設定結果、結案帶入的預設結果、改嚴重度都不記），`Report.HasUnseenSupplements` = 還沒有結果而且存在編號大於它的補充，案件的 `unseen_supplement_report_count` 是有成員沒看過的筆數（對成員 A 設定結果不會把成員 B 的補充標成看過；`TestSupplementsAreSeenOnlyWhenTheAdminActsOnThatReport`）。一筆通報最多 10 則補充，超過時回 `failed_precondition`；原通報已經有結果時不再去重，這次是新的檢舉。補充回原通報與一句說明（`Notice`；去重的鍵含買家，所以一定是呼叫者自己的）。每次送出都在同一個 transaction 發 `ReportReceived`（新的、補充）。`TestDuplicateSubmissionReturnsTheCallersOwnReport`、`TestReportDedupUsesTheTaipeiDay`、`TestAReportWithAnOutcomeIsNoLongerDeduplicated`、`TestSupplementsAttachToTheOriginalReport`、`TestSupplementLimitIsTen`、`TestASupplementNeverInvalidatesTheCaseVersion`、`TestEventFailuresRollBackTheWholeCommand` 驗證。

- 通報沒有狀態欄，處理狀態由事實推導（`Report.State`）：沒有案件也沒有結果是待分案，在案件裡而沒有結果是在案件中，有結果是已有結果；案件的狀態由 `closed_at` 推導（進行中、已結案）。結果只有五種（已採取措施、未違規、內容不足、重複、濫報），設定後不能改。分案（`TriageReport`）把待分案的通報放進請求指定的去處（`CaseTarget`：加入這家店這個平台判定類別進行中的案件並帶讀到的案件 id 與 etag，或開新案件並帶嚴重度，嚴重度以案件為準；鎖內驗證意圖仍然成立，案件已關閉或版本前進、或這個類別已經有了進行中的案件，都回案件版本衝突，不悄悄改成另一個去處）；每個類別此刻的去處由伺服器隨 `GetReport` 的 `triage_targets` 給，client 不另讀案件清單推導；移動（`MoveReport`）把還沒有結果的通報移到另一個類別的案件，通報都移走的案件以 `NO_REPORTS` 自動關閉（不算決定、不發事件），所以案件有導出的措施時，最後一筆通報不能移走（案件上的措施不會留在空案件上）；設定結果（`ResolveReport`）：「已採取措施」只能設在案件裡的通報，而且案件要已有可以說「採取措施」的作為（有導出的措施，不論狀態，或已有成員的結果是已採取措施）；決定（`DecideCase`）即結案：採取措施把還沒有結果的成員帶入「已採取措施」、不採取措施帶入「未違規」，說明一併帶入。通報與案件各有 `version`（API 的 etag），分案、設定結果、移動、決定與改嚴重度都要帶讀到的版本，過期回版本衝突；補充讓通報的版本前進，不讓案件的前進。什麼動作此刻做得到，只由 `sanction.ReportFacts.Availability` 與 `sanction.CaseFacts.Availability` 回答：API 的 `can_*`、`available_outcomes`、`decision_options` 與指令的前置檢查（第一個原因的句子成為 `failed_precondition` 的訊息）看同一份結果，新增或改動條件時只改它們。
  - 案件導出的措施（`source_case_id` 指向它，或措施依據的認定以它的成員為來源）在 SQL 有四處寫法：`CaseMeasureCounts`，與措施清單三支查詢（`AdminMeasures`、`AdminMeasuresPendingRequests`、`AdminMeasuresReviewDue`）的 `source_case_id` 篩選（`source_report_id` 的篩選在三支清單查詢也各一份）；改定義時四處一起改，由資料集測試逐一鎖住。`TestTriageOpensTheCaseForTheStoreAndCategoryAndLaterReportsJoinIt`、`TestResolveRulesFollowTheCaseAndItsMeasures`、`TestMoveReportsBetweenCasesKeepsARecordAndClosesAnEmptiedCase`、`TestMoveIsBlockedByTheReportsStateItsFindingsAndTheCasesMeasures`、`TestDecideClosesTheCaseAndCarriesTheDefaultOutcomeIntoUnresolvedReports`、`TestDecideFollowsTheDerivedMeasuresAndNeverLeavesACaseWithoutAChoice`、`TestConcurrentResolutionsTransitionOnce` 驗證；資料集測試鎖住「清單的成員＝狀態判定式」（`TestListMembershipEqualsTheStatePredicates`）、「可用性＝指令接受什麼」（`TestReportAvailabilityIsExactlyWhatTheCommandsAccept`、`TestCaseAvailabilityIsExactlyWhatTheCommandsAccept`）、「四處導出措施的定義一致」（`TestDerivedMeasuresHaveOneDefinitionInAllFourQueries`），確定性的隨機指令序列守住不變量（`TestRandomCommandSequencesKeepTheInvariantsAndAvailabilityHonest`：每個進行中的案件至少有一個可以選的決定、已結案的案件的成員都有結果）。

- 移動（`MoveReport`）的前置條件：通報在進行中的案件裡、還沒有結果、不是任何認定的來源通報；去處的規則同分案（加入該店該類別進行中的案件，或開新案件）；移動不改 `triaged_at`、`triaged_by_admin_id`（保留第一次分案），並把管理員已看過的補充編號設為當時最新。`resolution_note` 與案件的 `decision_note` 是給檢舉人的結果說明，各 1 到 2000 字，選填。

- 案件的 `version` 與 `updated_at` 在成員進出、成員有了結果、改嚴重度、結案、詢問的建立、記下回覆與撤回時前進；補充、純註記與措施不會。結案欄位只有三種組合：進行中、`DECIDED`（決定 `ACTION_TAKEN` 或 `NO_ACTION`，說明選填）、`NO_REPORTS`（通報都移走，系統自動關閉，無決定、無說明）。

- 案件的嚴重度在開案時由 admin 決定，之後只經 `ChangeCaseSeverity` 修改：必須附原因，寫成案件的一則內部註記（`governance_notes.severity_from`／`severity_to` 記改前改後），與嚴重度同一個 transaction；案件的純註記（`CreateCaseNote`／`ListCaseNotes`）只新增，不改案件的版本與 `updated_at`（`TestChangeCaseSeverityWritesANoteAndOnlyWhileOpen`、`TestCaseNotesAreAppendOnlyAndDoNotBumpTheCase`）。不提供要求賣家配合的操作。

- admin 的通報清單與案件清單各是一張表一個 keyset：通報依 `created_at`、`id`（待分案與某個案件的成員舊到新，其他新到舊），案件依 `opened_at`、`id` 新到舊；翻頁不漏不重：`TestAdminInboxKeysetHasNoGapsOrDuplicates`。


- 跨模組不用外鍵：治理、處分與比對的資料列上的 `store_id`／`account_id` 由服務層在鎖住店家後檢查。處分、認定與待審的帳號一律取自店家列，呼叫端不能指定；檢舉、處分與比對指到不存在的店回 NotFound；主管機關來函的對象是唯一由呼叫端同時給帳號與店家的入口，對不上回欄位錯誤（`TestStoreOwnershipIsTakenFromTheStore`、`TestCreateAuthorityOrderRejectsBadInput`）。

### 7.1 介面

權限名稱是 `seller.<資源>.<動作>`（後台方法逐一檢查）。通報與案件（`SellerGovernanceAdminService`，每個通報與案件都帶推導出的 `can_*` 與 etag）：

| 方法 | 行為 |
|---|---|
| `ListReports`、`GetReport` | 通報；清單不帶佐證，`GetReport` 帶補充與佐證；可依狀態、類別、店家、案件篩選 |
| `MarkReportSupplementsSeen` | 標記補充已看過 |
| `TriageReport` | 分案：判定平台判定類別，放進這家店、這個類別的進行中案件，沒有時開新案件（開新案件要給嚴重度）；etag 必填 |
| `ResolveReport` | 直接設定結果（已採取措施只能設在案件裡的通報，而且案件要已有作為）；etag 必填 |
| `MoveReport` | 移到另一個類別的案件；通報都移走的案件以 `NO_REPORTS` 關閉；etag 必填 |
| `ListCases`、`GetCase` | 案件（帶 `decision_options`、成員數、導出的措施數與 `unseen_supplement_report_count`） |
| `DecideCase` | 決定即結案：採取措施或不採取措施，還沒有結果的成員帶入結果；etag 必填 |
| `ChangeCaseSeverity` | 改嚴重度：必須附原因，寫成案件的註記；etag 必填 |
| `CreateCaseNote`、`ListCaseNotes` | 案件的內部註記，只新增，不帶 etag |

案件詢問與主管機關來函的方法見 §8。措施、認定、待審比對與主管機關來函在 `hawkr.admin.moderation` 的 `ModerationAdminService`（`internal/httpapi/moderation`），通報、案件與詢問仍在 `SellerGovernanceAdminService`。措施與認定（權限 `moderation.measures.*`、`seller.measure_notes.*`、`moderation.violations.*`；註記存在 `governance_notes`，掛在措施或案件剛好一個）：

| 方法 | 行為 |
|---|---|
| `CreateMeasure` | 建立措施（violation 依據：新建或引用既有認定；risk 依據：風險類型；`request_id` 冪等；第一則內部註記必填；可帶 `source_case_id` 連到案件、`source_authority_order_id` 連到來函） |
| `GetMeasure`、`ListMeasures` | 篩選：`account_id`、`store_id`、`kind`、`basis`、`state`、`request_state`、`request_kind`、`review_due`、`source_case_id`、`source_report_id`、`source_authority_order_id`；`request_state=PENDING` 是申訴與補正合一的收件匣 |
| `UpdateMeasure` | `update_mask` 只能列 statement、end_time；etag（`measures.version`）必填；提出申訴後只能縮短 end_time |
| `EndMeasure` | 結束生效中的 RISK 措施 |
| `RevokeMeasure` | 撤銷（`revoke_findings` 連帶撤銷，只在 `can_revoke_findings` 時可設）；店家措施的申訴待裁定時回 `failed_precondition`（買家措施見 `../moderation.md` §3.2） |
| `ScheduleMeasureReview` | 重排 RISK 的複審期限（必填內部註記） |
| `MarkLinkedAccountReviewed` | 把措施詳情上銀行帳號 fingerprint 命中的關聯帳號標為已檢視（權限 `moderation.measures.review_linked_account`；不帶 etag、不改 `measures`；措施或命中不存在回 NOT_FOUND） |
| `DecideAppeal` | 以申覆的 `request_id` 裁定申訴，理由 1 到 2000 字必填（接受 ⇔ 撤銷，`APPEAL_ACCEPTED`）；措施的申覆帶 etag，不符（含裁定後重送舊 etag）回 `VERSION_CONFLICT`；隱藏與買家處分的規則見 `../moderation.md` §3.2 |
| `DecideRemediation` | 裁定補正（接受 ⇒ 措施結束，不是撤銷；不帶 `request_id`；權限 `moderation.measures.decide_remediation`） |
| `CreateMeasureNote`、`ListMeasureNotes` | 內部註記，只新增，不帶 etag |
| `GetViolation`、`ListViolations` | 認定，唯讀 |

賣家端（`SellerAppService`）：`ListMyMeasures`（`state` 篩選）、`GetMyMeasure`、`SubmitAppeal`、`RequestRemediation`（etag 是賣家的 `current_revision`，必填；提出請求不改變 etag，重送回 `failed_precondition`）；`GetMyStore.suspended` 是帳號此刻是否停權。檢舉人端（`SellerReportAppService`，登入）：`CreateReport`、`GetMyReport`、`AddReportSupplement`；沒有匿名入口。公開的違規列表不存在；停權的店家依停權事件下架。

佐證讀取：`GET /api/files/admin/seller/reports/{report_id}/evidence/{position}`、`GET /api/files/admin/moderation/measure_requests/{request_id}/evidence/{position}`、`GET /api/files/admin/seller/case_inquiries/{inquiry_id}/evidence/{position}`（權限 `moderation.report_evidence.get`、`moderation.measure_request_evidence.get`、`seller.case_inquiry_evidence.get`），每次讀取先寫 `evidence_accesses`。管理員停權就是建立 RISK 停權措施，沒有獨立的停權方法，也沒有 SQL 後備流程：直接改表會繞過推導點、事件與稽核，也會讓限制與措施不一致。

## 8. 主管機關來函與案件詢問

- 主管機關來函（ADR `2026-10-18-seller-governance-consolidated`「修訂：主管機關來函、保存期限與措施的來源來函」）：`authority_orders` 是獨立的收件（不是通報），對象 `authority_order_targets` 是任何帳號（選填店家與商品；`UNIQUE NULLS NOT DISTINCT`，整個帳號加它的店家是重疊，拒絕），商品 ID 存為 `UUID[]`，可以在整帳號或指定店家的目標中指名商品；catalog 驗證商品存在且屬於目標帳號／店家。保存期限 `hold_until` 預設收文後 4416 小時、只能延長（`authority_order_hold_extensions` 只新增），調取資料完成時延到 `max(目前, 提供時間 + 4416 小時)`（`TestCompletingADataRequestExtendsTheHoldToSixMonthsAfterProvision`）；完成時每個對象必填告知（已告知、暫不告知＋確認日期、由措施告知；`WITHHELD` 之後可以 `RecordAuthorityTargetNotice`，被取代的值留歷史）；`etag` 只給完成、延長與記下告知（`conflictTarget` 是 `authority_order`）；`request_id` 的範圍是（登記的管理員, request_id）。有商品目標時，登記 transaction 以 `PublishRequired` 發 `AuthorityOrderTargetsRecorded`，事件的 `account_id` 是目標帳號；延長期限或調取資料完成時若 `hold_until` 變晚，發 `AuthorityOrderHoldExtended`（帶指名商品 ID；catalog 依快照 ID 順序鎖住快照後改期限，找不到快照的商品記進 `authority_order_missing_evidence`，後台讀來函時帶出 `MissingEvidenceProductIDs`，沒有指名商品不記；目前後台 API 與畫面沒有欄位顯示）；撤銷登記發 `AuthorityOrderRevoked`。
  - `missing_evidence_product_ids`：延長保存期限時，指名商品中證據快照已經清除的商品 ID；沒有缺漏時是空的，後台有值才顯示「部分證據已清除」。
  - catalog 同步凍結商品快照並以 `AUTHORITY_ORDER` holder 保存至期限；未知或不屬於目標帳號／店家的商品使整筆登記回滾。保存只擋刪除（兩段清理）、不影響恢復營業（`TestReopenIgnoresTheAuthorityHold`）；
  - 登記時指名帳號的 `erasable_at` 已有值（個資已放行清除），同一個 transaction 寫 `authority_order_prepurged_accounts`（比照 `authority_order_prepurged_stores`）；`AuthorityOrderTarget.clearing_started_before_registration` 回傳，後台來函詳情在該帳號下顯示保存內容可能不完整。守門：`TestAuthorityOrderRecordsAccountsAlreadyErasableAtRegistration`。
  - 寫入保存的一方先鎖 identity 帳號列、再鎖店家列，清理鎖住候選之後才讀保留列（列的內容與寫入時機見 `lifecycle.md`；固定交錯測試 `TestPurgeRechecksTheAuthorityHoldAfterLockingTheCandidates`、`TestPurgeStageTwoRechecksTheAuthorityHoldAfterLockingTheCandidates`、`TestAuthorityOrderRegisteredAfterThePurgeShowsAlreadyPurged`）。**撤銷登記**（`RevokeAuthorityOrder`，登記錯誤的更正）：只在完成之前（`Availability().Revoke`），必附原因、帶 etag；撤銷時刪掉它寫的店家與帳號保留列；catalog 同 transaction 釋放該來函的商品 snapshot holds。
  - 撤銷不在處理中（`Open()`、清單 `OPEN`、後台待辦的「主管機關來函」都排除）、不能完成、延長或記下告知（原因 `REVOKED`），也不能再當作措施的來源（建立措施先不上鎖檢查一次，在內容擁有者處理完 `MeasureCreated` 之後再由 `OrdersNamingMeasureTarget` 以 `FOR SHARE` 讀來函列重查；撤銷和建立在同一組帳號店家列上排隊，`TestMeasureCitingAnOrderAndItsRevocationConcurrently`）；紀錄（`revoked_at`、`revoked_by_admin_id`、`revoke_reason`）保留；冪等以管理員為範圍：已由同一位管理員撤銷時回原本的紀錄（`already_revoked`），別人撤銷的回 failed_precondition；權限 `moderation.authority_orders.revoke`（`TestRevokeAuthorityOrderReleasesTheHoldAndKeepsTheRecord`）。記下告知的可用性（`Availability().RecordNotice`，API 的 `can_record_notice`）與每家店的建立措施入口（`AuthorityTargetStore.can_create_measure`／`can_create_termination`，與 `CreateMeasure` 的 `TerminationTarget.AllowsMeasure`／`BlockFor` 同一份規則）由伺服器推導（`TestTargetNoticeAndMeasureEntryAvailabilityAreServerDerived`）。措施的來源來函 `measures.source_authority_order_id` 與認定引用 `finding_authority_orders`：來函必須指名措施的帳號（指名店家時只算那一家），`ListMeasures.source_authority_order_id` = 明確連結 ∪ 認定引用。新資料的保存期沿用「治理資料沒有保存政策」。來函登記時沒有指定期限，收文後預設：限制或移除商品、暫停帳號 48 小時，調取資料與其他 72 小時；期限與保存期限都從收文時間起算。

- 案件的詢問（ADR 2026-10-18-seller-governance-consolidated 文末「修訂：案件的詢問」）：`CreateCaseInquiry`／`RecordCaseInquiryReply`／`WithdrawCaseInquiry`／`CaseInquiries`（`governance/inquiry.go`）。每個案件同時最多一筆還沒結束的詢問；發詢問在 `CaseFacts.Availability().CreateInquiry` 裡可做才寫（案件進行中、店家個資還沒清除、沒有還沒結束的詢問；**只是關店不擋**），期限預設 72 小時、可指定 24 小時到 14 天、建立後不能改；回覆一則即結束（管理員記下系統外收到的內容，**收到的時間**不早於詢問建立、不晚於現在，附件最多 5 份、機敏、以 `media.Uploader{ID: 管理員, Admin: true}` 確認，`sanction.ConfirmEvidence` 收 `media.Uploader`）。建立、記下回覆、撤回都讓案件的 `version` 與 `updated_at` 前進（`TestInquiryCommandsAdvanceTheCaseVersion`）；指令不帶 etag：建立帶 `request_id`（範圍是（管理員, request_id），重送先於有狀態的驗證，鎖住案件之後再查一次），回覆與撤回重送回原本的結果。案件的「等賣家」（`Case.AwaitingSeller`：進行中而且有還沒結束的詢問）與「待決定」（進行中而且不在等賣家，沒有獨立的 Go 判定式）在進行中時剛好一個成立，待決定的開始時間只在 `moderation.review_case_decision`（`max(開案, 最後一筆詢問的收到時間或管理員撤回時間)`，輸出為 `Case.DecideDeadline.Start`；測試由 fixture 的事實比對，`TestCaseListAwaitingSellerAgreesWithTheGoPredicates`）；清單的 `awaiting_seller` 與 `OpenCaseInquiries` 同一個定義。結案（決定，或移動造成的 `NO_REPORTS`）在同一個 transaction 由系統撤回還沒結束的詢問（`CASE_CLOSED`，`TestClosingTheCaseWithdrawsItsOpenInquiry`、`TestDecideAndAConcurrentReplyNeverLeaveAnOpenInquiryOnAClosedCase`）。詢問不發事件（沒有消費者）。回覆附件讀取：`ReadEvidence` 的 `kind` 加 `INQUIRY`（以詢問 ID 定址，`/api/files/admin/seller/case_inquiries/{inquiry_id}/evidence/{position}`，權限 `seller.case_inquiry_evidence.get`），讀取紀錄的擁有者加 `inquiry_id`（`TestInquiryEvidenceReadIsRecordedBeforeTheRead`）。詢問不存在的 NotFound 沒有自己的句子：以 `apperr.ForUser` 帶共用目錄的 `common.error.NOT_FOUND` 通用句。詢問的說明、回覆與附件沿用「治理資料目前沒有保存政策」。

## 9. 佐證與 media 引用

- 所有 media 資產（logo 與封面、業者圖片、KYC 證件、治理佐證）的 ID 都是 UUID，資產由 media 擁有（B1，ADR `docs/adr/2026-10-03-media-references-owner-side.md` 的過渡機制已刪）：寫入端在自己的 transaction 內 `Confirm` 新資產（`model.ConfirmAll`，不合格的 token 一次全部回報成欄位錯誤），被換掉或終態的資產在同一個 transaction 內 `MarkDeleted`（實體刪除由 media 的 job 做）；任何一步失敗整筆回滾，新資產仍是暫存、同一個 token 可重送。沒有引用表、同步 job、保底掃描與退場表。

- logo 與封面：店家列同時存 object key 與 asset ID（`stores_image_assets_check` 成對）。換圖在鎖住店家列的同一個版本條件 transaction 內確認新圖（必須是公開圖片）、把被換掉的那一張 `MarkDeleted`，關店不動它們（可逆），個資清理把兩張都 `MarkDeleted`（清理過的店家沒有資產）。`TestImagesAreConfirmedWithTheStoreRowAndUseVersion`、`TestImageFailureAfterConfirmRollsBackTheConfirm`，以及 `internal/closing` 的 `TestCloseKeepsTheImagesAndTheirAssets`、根套件的 `TestCloseKeepsTheImagesUntilThePurgeReleasesThem`。

- 佐證（通報、申訴與詢問回覆）在寫入的 transaction 內 `Confirm`（`sanction.ConfirmEvidence`），只確認、從不 `MarkDeleted`（沒有保存期限政策，也沒有刪除路徑）；撞到重複併入補充、供應上限被擋或任何步驟失敗都整筆回滾，資產仍是暫存。佐證的鍵是 `(report_id, submission_seq, position)`：第幾次送出（0 是原通報、1 到 10 是補充）加次內位置 0 到 4，所以「每次送出最多 5 張」由 DB 保證（`supplement_id` 與 `submission_seq` 一致由 CHECK 與複合外鍵保證）；API 的「第 n 張」與 `/evidence/{n}` 是依送出的順序與次內位置編的序號，讀取時算、不存，讀取紀錄（`evidence_accesses`）以真正的鍵指向那一張。`TestReportEvidenceIsConfirmedInTheSubmittingTransaction`、`TestAppealEvidenceIsConfirmedInTheSubmittingTransaction` 驗證。

- 佐證是機敏檔（ADR 2026-10-18-seller-governance-consolidated「決策」的「佐證」）：確認時資產必須是機敏資產，公開上傳的在寫入的 transaction 內回 InvalidInput（`EvidenceTokens`），整筆回滾什麼都不寫（`TestEvidenceMustBeSecureAssets`）。後台以 `ReadEvidence(adminID, kind, refID, position)` 讀（`kind` 是 `REPORT` 以通報 ID、`REQUEST` 以申訴請求 ID、`INQUIRY` 以詢問 ID 定址）：授權是後台的權限（`httpapi/adminauth`），模組只要求管理員 ID，沒有理由或限時授權；紀錄不存在、位置沒有佐證、種類與 ID 對不上都是 NotFound，不寫紀錄、不問 media；transaction 內先寫一列 `evidence_accesses`（`(report_id, position)` 或 `(request_id, position)` 剛好一個，以複合外鍵指向那一張佐證：佐證不可改，所以就是送出的檔；管理員、時間；不含內容），commit 之後才經 `model.ReadSecure`（與 KYC 證件共用，以資產 ID 呼叫 media 的 `ReadSecure`）取內容，紀錄寫不進去就不讀，media 失敗時紀錄仍在；media 讀不到時分成 `ErrFileMissing`（資料庫有這份佐證而 media 說沒有）、`media.ErrNotSecure`。`TestEvidenceReadIsRecordedBeforeTheBytesAreRead`、`TestEvidenceReadFailuresAreDistinguished`。佐證的 asset ID 與 object key 不對外：API 只回位置與檢視網址（`httpapi/seller.AdminEvidence`）。

- 補充文件與佐證的讀取（`model.ReadSecure`）經 media 的 `ReadSecure`（以資產 ID 取得明文串流與 media 上傳時記下的型別；端點直接串流回應，不整份讀進記憶體，不在 transaction 內）。確認時要求資產是機敏資產（草稿存檔拒絕非機敏的證件）；讀取時 media 說不是機敏資產是 `media.ErrNotSecure`，與找不到分開。每次讀取都要記錄，所以由擁有者的端點代理；沒有通用的 admin 機敏下載，後台讀補充文件只經 `/api/files/admin/seller/kyc_applications/…`。賣家讀自己申請的補充文件（B1-D19）：`GET /api/files/seller/kyc/{document}`（`{document}` 是文件在申請裡的位置，顧客 session、授權是帳號目前的店家 `CapAccountSelfRead`，不寫後台的讀取紀錄，`Cache-Control: private, no-store`），`KYCDocument.download_uri` 指向它；`TestSellerReadsOwnKYCDocumentsOnly`、`TestOwnDocumentEndpointAuthorizesAccountsAndMapsErrorsWithoutLeaking`。

- 證件與佐證讀取時 media 的失敗（`model.ReadSecure`，兩者共用；`TestKYCDocumentReadFailuresAreDistinguished`）：資料庫有這張證件而 media 說沒有是 `ErrFileMissing`，與 `media.ErrNotSecure` 都是資料不一致，端點回 404 並記 error（要人處理）；其他錯誤依 `apperr` 分類。兩種都已經先寫了讀取紀錄。
