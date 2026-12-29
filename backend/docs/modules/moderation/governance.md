# moderation 模組行為規格：治理（檢舉、案件、主管機關來函、佐證）

模組規格索引：`backend/docs/modules/moderation.md`。本檔由 seller 的規格移入，沿用原 `§N` 編號（`backend/docs/modules/moderation.md` 自己的 §1 起是社群檢舉）。

## 7. 治理：檢舉與案件

檢舉與案件只有一套：買家與店家的送出、類別、嚴重度與期限、補充與次數上限見 `../moderation.md` §2–§4，後台的案件清單、決定、標記、改嚴重度與註記見 §10。一個檢舉對象一個進行中的案件；沒有分案、移動、逐筆結案與補充已讀標記（ADR `docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`、`docs/adr/2026-12-27-unified-moderation-case-rules.md`）。

- 跨模組不用外鍵：治理、處分與比對的資料列上的 `store_id`／`account_id` 由服務層在鎖住店家後檢查。處分、認定與待審的帳號一律取自店家列，呼叫端不能指定；檢舉、處分與比對指到不存在的店回 NotFound；主管機關來函的對象是唯一由呼叫端同時給帳號與店家的入口，對不上回欄位錯誤（`TestStoreOwnershipIsTakenFromTheStore`、`TestCreateAuthorityOrderRejectsBadInput`）。

### 7.1 介面

後台方法在 `hawkr.admin.moderation` 的 `ModerationAdminService`（`internal/httpapi/moderation`），權限逐一檢查；案件方法見 `../moderation.md` §10，案件詢問與主管機關來函見 §8。措施與認定（權限 `moderation.measures.*`、`moderation.measure_notes.*`、`moderation.violations.*`；註記存在 `governance_notes`，掛在措施或案件剛好一個）：

| 方法 | 行為 |
|---|---|
| `CreateMeasure` | 建立措施（violation 依據：新建或引用既有認定；risk 依據：風險類型；`request_id` 冪等；第一則內部註記必填；可帶 `case_id` 連到進行中的案件（要有認定依據）、`source_authority_order_id` 連到來函） |
| `GetMeasure`、`ListMeasures` | 店家與買家措施都列（`review_due` 只有店家；買家措施的 `store_id` 是空字串）；篩選：`account_id`、`store_id`、`buyer_id`、`subject_kind`（`STORE`、`BUYER`，不設是全部；賣家詳情頁用 `account_id` 加 `STORE`，含舊店）、`kind`、`basis`、`state`、`request_state`、`request_kind`、`review_due`、`source_authority_order_id`；`request_state=PENDING` 是申覆與解除請求合一的收件匣 |
| `UpdateMeasure` | `update_mask` 只能列 statement、end_time；etag（`measures.version`）必填；提出申覆後只能縮短 end_time |
| `EndMeasure` | 結束生效中的 RISK 措施 |
| `RevokeMeasure` | 撤銷（`revoke_findings` 連帶撤銷，只在 `can_revoke_findings` 時可設）；店家措施的申覆待裁定時回 `failed_precondition`（買家措施見 `../moderation.md` §3.2） |
| `ScheduleMeasureReview` | 重排 RISK 的複審期限（必填內部註記） |
| `MarkLinkedAccountReviewed` | 把措施詳情上銀行帳號 fingerprint 命中的關聯帳號標為已檢視（權限 `moderation.measures.review_linked_account`；不帶 etag、不改 `measures`；措施或命中不存在回 NOT_FOUND） |
| `DecideAppeal` | 以申覆的 `request_id` 裁定申覆，理由 1 到 2000 字必填（接受 ⇔ 撤銷，`APPEAL_ACCEPTED`）；申覆帶措施 etag，不符（含裁定後重送舊 etag）回 `VERSION_CONFLICT`；買家處分的規則見 `../moderation.md` §3.2 |
| `DecideRemediation` | 裁定解除請求（接受 ⇒ 措施結束，不是撤銷；不帶 `request_id`；權限 `moderation.measures.decide_remediation`） |
| `CreateMeasureNote`、`ListMeasureNotes` | 內部註記，只新增，不帶 etag |
| `GetViolation`、`ListViolations` | 認定，唯讀 |

賣家端（`SellerAppService`）：`ListMyMeasures`（`state` 篩選）、`GetMyMeasure`、`SubmitAppeal`、`RequestRemediation`（etag 是賣家的 `current_revision`，必填；提出請求不改變 etag，重送回 `failed_precondition`）；`GetMyStore.suspended` 是帳號此刻是否停權。檢舉人端（`ModerationAppService`，登入）：`SubmitReport`、`ListMyReports`、`ListMyStoreReports`、`GetMyReport`、`AddReportSupplement`；沒有匿名入口。公開的違規列表不存在；停權的店家依停權事件下架。

佐證讀取：`GET /api/files/admin/moderation/measure_requests/{request_id}/evidence/{position}`、`GET /api/files/admin/moderation/case_inquiries/{inquiry_id}/evidence/{position}` 與檢舉附件（`moderation.md` §10）（權限 `moderation.measure_request_evidence.get`、`moderation.case_inquiry_evidence.get`、`moderation.report_evidence.get`），每次讀取先寫 `evidence_accesses`。管理員停權就是建立 RISK 停權措施，沒有獨立的停權方法，也沒有 SQL 後備流程：直接改表會繞過推導點、事件與稽核，也會讓限制與措施不一致。

## 8. 主管機關來函與案件詢問

- 主管機關來函（ADR `2026-10-18-seller-governance-consolidated`「修訂：主管機關來函、保存期限與措施的來源來函」）：`authority_orders` 是獨立的收件（不是檢舉），對象 `authority_order_targets` 是任何帳號（選填店家與商品；`UNIQUE NULLS NOT DISTINCT`，整個帳號加它的店家是重疊，拒絕），商品 ID 存為 `UUID[]`，可以在整帳號或指定店家的目標中指名商品；catalog 驗證商品存在且屬於目標帳號／店家。保存期限 `hold_until` 預設收文後 4416 小時、只能延長（`authority_order_hold_extensions` 只新增），調取資料完成時延到 `max(目前, 提供時間 + 4416 小時)`（`TestCompletingADataRequestExtendsTheHoldToSixMonthsAfterProvision`）；完成時每個對象必填告知（已告知、暫不告知＋確認日期、由措施告知；`WITHHELD` 之後可以 `RecordAuthorityTargetNotice`，被取代的值留歷史）；`etag` 只給完成、延長與記下告知（`conflictTarget` 是 `authority_order`）；`request_id` 的範圍是（登記的管理員, request_id）。有商品目標時，登記 transaction 直接呼叫 catalog 的 `CaptureOrderEvidence`（帶目標帳號）；延長期限或調取資料完成時若 `hold_until` 變晚，呼叫 `ExtendOrderEvidence`（帶指名商品 ID；catalog 依快照 ID 順序鎖住快照後改期限，回傳找不到快照的商品，`moderation` 記進 `authority_order_missing_evidence`，後台讀來函時帶出 `MissingEvidenceProductIDs`，沒有指名商品不記）；撤銷登記呼叫 `ReleaseOrderEvidence`。
  - `missing_evidence_product_ids`：延長保存期限時，指名商品中證據快照已經清除的商品 ID；沒有缺漏時是空的，後台有值才顯示「部分證據已清除」。
  - catalog 同步凍結商品快照並以 `AUTHORITY_ORDER` holder 保存至期限；未知或不屬於目標帳號／店家的商品使整筆登記回滾。保存只擋刪除（兩段清理）、不影響恢復營業（`TestReopenIgnoresTheAuthorityHold`）；
  - 登記時指名帳號的 `erasable_at` 已有值（個資已放行清除），同一個 transaction 寫 `authority_order_prepurged_accounts`（比照 `authority_order_prepurged_stores`）；`AuthorityOrderTarget.clearing_started_before_registration` 回傳，後台來函詳情在該帳號下顯示保存內容可能不完整。守門：`TestAuthorityOrderRecordsAccountsAlreadyErasableAtRegistration`。
  - 寫入保存的一方先鎖 identity 帳號列、再鎖店家列，清理鎖住候選之後才讀保留列（列的內容與寫入時機見 `lifecycle.md`；固定交錯測試 `TestPurgeRechecksTheAuthorityHoldAfterLockingTheCandidates`、`TestPurgeStageTwoRechecksTheAuthorityHoldAfterLockingTheCandidates`、`TestAuthorityOrderRegisteredAfterThePurgeShowsAlreadyPurged`）。**撤銷登記**（`RevokeAuthorityOrder`，登記錯誤的更正）：只在完成之前（`Availability().Revoke`），必附原因、帶 etag；撤銷時刪掉它寫的店家與帳號保留列；catalog 同 transaction 釋放該來函的商品 snapshot holds。
  - 撤銷不在處理中（`Open()`、清單 `OPEN`、後台待辦的「主管機關來函」都排除）、不能完成、延長或記下告知（原因 `REVOKED`），也不能再當作措施的來源（建立措施先不上鎖檢查一次，在內容擁有者處理完 `ApplyTakedown` 之後再由 `OrdersNamingMeasureTarget` 以 `FOR SHARE` 讀來函列重查；撤銷和建立在同一組帳號店家列上排隊，`TestMeasureCitingAnOrderAndItsRevocationConcurrently`）；紀錄（`revoked_at`、`revoked_by_admin_id`、`revoke_reason`）保留；冪等以管理員為範圍：已由同一位管理員撤銷時回原本的紀錄（`already_revoked`），別人撤銷的回 failed_precondition；權限 `moderation.authority_orders.revoke`（`TestRevokeAuthorityOrderReleasesTheHoldAndKeepsTheRecord`）。記下告知的可用性（`Availability().RecordNotice`，API 的 `can_record_notice`）與每家店的建立措施入口（`AuthorityTargetStore.can_create_measure`／`can_create_termination`，與 `CreateMeasure` 的 `TerminationTarget.AllowsMeasure`／`BlockFor` 同一份規則）由伺服器推導（`TestTargetNoticeAndMeasureEntryAvailabilityAreServerDerived`）。措施的來源來函 `measures.source_authority_order_id` 與認定引用 `finding_authority_orders`：來函必須指名措施的帳號（指名店家時只算那一家），`ListMeasures.source_authority_order_id` = 明確連結 ∪ 認定引用。新資料的保存期沿用「治理資料沒有保存政策」。來函登記時沒有指定期限，收文後預設：限制或移除商品、暫停帳號 48 小時，調取資料與其他 72 小時；期限與保存期限都從收文時間起算。

- 案件的詢問（ADR 2026-10-18-seller-governance-consolidated 文末「修訂：案件的詢問」）：`CreateCaseInquiry`／`RecordCaseInquiryReply`／`WithdrawCaseInquiry`／`CaseInquiries`（`governance/inquiry.go`），對象是主體為店家的統一案件（`moderation.cases`，暫停與期限見 `moderation.md` §10）。每個案件同時最多一筆還沒結束的詢問；發詢問可做才寫（案件進行中、店家個資還沒清除、沒有還沒結束的詢問；**只是關店不擋**），期限預設 72 小時、可指定 24 小時到 14 天、建立後不能改；回覆一則即結束（管理員記下系統外收到的內容，**收到的時間**不早於詢問建立、不晚於現在，附件最多 5 份、機敏、以 `media.Uploader{ID: 管理員, Admin: true}` 確認，`sanction.ConfirmEvidence` 收 `media.Uploader`）。建立、記下回覆、撤回都讓案件的 `version` 前進（`TestInquiryCommandsAdvanceTheCaseVersion`）；指令不帶 etag：建立帶 `request_id`（範圍是（管理員, request_id），重送先於有狀態的驗證，鎖住案件之後再查一次），回覆與撤回重送回原本的結果。案件的「等賣家」（`awaiting_seller`）是進行中而且有還沒結束的詢問（`TestCaseListAwaitingSellerFollowsTheOpenInquiry`）。結案在同一個 transaction 由系統撤回還沒結束的詢問（`CASE_CLOSED`，`TestClosingTheCaseWithdrawsItsOpenInquiry`、`TestDecideAndAConcurrentReplyNeverLeaveAnOpenInquiryOnAClosedCase`）。建立詢問在同一個 transaction 發 `CaseInquiryCreated`（`TestCreateInquiryEventFailureRollsBackTheInquiry`）。回覆附件讀取：`ReadEvidence` 的 `kind` 加 `INQUIRY`（以詢問 ID 定址，`/api/files/admin/moderation/case_inquiries/{inquiry_id}/evidence/{position}`，權限 `moderation.case_inquiry_evidence.get`），讀取紀錄的擁有者加 `inquiry_id`（`TestInquiryEvidenceReadIsRecordedBeforeTheRead`）。詢問不存在的 NotFound 沒有自己的句子：以 `apperr.ForUser` 帶共用目錄的 `common.error.NOT_FOUND` 通用句。詢問的說明、回覆與附件沿用「治理資料目前沒有保存政策」。

## 9. 佐證與 media 引用

- 所有 media 資產（logo 與封面、業者圖片、KYC 證件、治理佐證）的 ID 都是 UUID，資產由 media 擁有（B1，ADR `docs/adr/2026-10-03-media-references-owner-side.md` 的過渡機制已刪）：寫入端在自己的 transaction 內 `Confirm` 新資產（`model.ConfirmAll`，不合格的 token 一次全部回報成欄位錯誤），被換掉或終態的資產在同一個 transaction 內 `MarkDeleted`（實體刪除由 media 的 job 做）；任何一步失敗整筆回滾，新資產仍是暫存、同一個 token 可重送。沒有引用表、同步 job、保底掃描與退場表。

- logo 與封面：店家列同時存 object key 與 asset ID（`stores_image_assets_check` 成對）。換圖在鎖住店家列的同一個版本條件 transaction 內確認新圖（必須是公開圖片）、把被換掉的那一張 `MarkDeleted`，關店不動它們（可逆），個資清理把兩張都 `MarkDeleted`（清理過的店家沒有資產）。`TestImagesAreConfirmedWithTheStoreRowAndUseVersion`、`TestImageFailureAfterConfirmRollsBackTheConfirm`，以及 `internal/closing` 的 `TestCloseKeepsTheImagesAndTheirAssets`、根套件的 `TestCloseKeepsTheImagesUntilThePurgeReleasesThem`。

- 佐證（檢舉附件、申覆與詢問回覆）在寫入的 transaction 內 `Confirm`（`sanction.ConfirmEvidence`），任何步驟失敗都整筆回滾，資產仍是暫存。檢舉附件的鍵是 `submission_evidence` 的 `(report_id, submission_seq, position)`（第幾次送出加次內位置 0 到 4），讀取紀錄（`evidence_accesses`）以它指向那一張；清除規則見 `../moderation.md` §5。`TestEvidenceFailuresPointAtTheFailingToken`、`TestAppealEvidenceIsConfirmedInTheSubmittingTransaction` 驗證。

- 佐證是機敏檔（ADR 2026-10-18-seller-governance-consolidated「決策」的「佐證」）：確認時資產必須是機敏資產，公開上傳的在寫入的 transaction 內回 InvalidInput（`EvidenceTokens`），整筆回滾什麼都不寫（`TestEvidenceMustBeSecureAssets`）。後台以 `ReadEvidence(adminID, kind, refID, position)` 讀（`kind` 是 `REPORT` 以檢舉 ID 加送出序號、`REQUEST` 以申覆請求 ID、`INQUIRY` 以詢問 ID 定址）：授權是後台的權限（`httpapi/adminauth`），模組只要求管理員 ID，沒有理由或限時授權；紀錄不存在、位置沒有佐證、種類與 ID 對不上都是 NotFound，不寫紀錄、不問 media；transaction 內先寫一列 `evidence_accesses`（`(report_id, submission_seq, position)`、`(request_id, position)` 或 `(inquiry_id, position)` 剛好一個，以複合外鍵指向那一張佐證：佐證不可改，所以就是送出的檔；管理員、時間；不含內容），commit 之後才以資產 ID 呼叫 media 的 `ReadSecure` 取內容，紀錄寫不進去就不讀，media 失敗時紀錄仍在；media 讀不到時分成 `ErrFileMissing`（資料庫有這份佐證而 media 說沒有）、`media.ErrNotSecure`。`TestEvidenceReadIsRecordedBeforeTheBytesAreRead`、`TestEvidenceReadFailuresAreDistinguished`。佐證的 asset ID 與 object key 不對外：API 只回位置與檢視網址（`httpapi/seller.AdminEvidence`）。

- 後台看內容快照裡的圖片：`GET /api/files/admin/moderation/evidence_snapshots/{snapshot_id}/images/{asset_id}`（`asset_id` 是機敏副本的 ID），權限 `moderation.evidence_snapshot_images.get`，自己的限流 `evidence-image`（每分鐘的桶子與其他路由分開，訪客鍵 600），圖片請求不佔後台 RPC 的額度（`TestEvidenceImagesUseTheirOwnQuotaAndLeaveTheAdminRPCQuota`、`TestEvidenceImageEndpointAuthorizesAdminsAndMapsErrors`）。拒絕條件都是 NotFound 且不寫紀錄、不問 media：快照沒有被檢舉（`report_submissions`）、措施對象（`measure_contents`）或待審（`match_reviews`）任何一處引用、擁有者的快照已清除、資產不在那份快照的圖片清單裡（原圖 ID、別份快照的圖）（`TestSnapshotImageReadsOutsideTheSnapshotOrModerationAreRefusedWithoutARecord`、`TestASnapshotReferencedOnlyByAMeasureOrAMatchReviewIsReadable`）。圖片清單與快照清除共用同一份列舉（各擁有者的 `SecureImageIDs`；聊天是本則加前後文）。讀取前先在 transaction 內寫一列 `snapshot_image_accesses`（擁有者種類、快照、資產、管理員、時間），寫不進去就不讀（`TestEveryOwnersSnapshotImageIsReadableAndEveryReadIsRecorded`、`TestASnapshotImageIsNotReadWithoutARecordAndIsGoneWithItsSnapshot`）。一列紀錄代表「這張圖被載入過」，不記是哪一個頁面，同一張圖看兩次是兩列。副本還在排程中回 503（`KindUnavailable`），複製失敗或其他找不到是 `ErrFileMissing`（`TestAFailedImageCopyIsAMissingFile`）。`GetMatchReview` 帶兩邊的快照圖片；`ResolveMatchReview` 的回應不帶（判定已提交，不因讀圖資料失敗而回錯），畫面重讀 `GetMatchReview`（`TestResolveMatchReviewDoesNotReadSnapshotsAfterCommitting`）。

- 補充文件與佐證的讀取都經 media 的 `ReadSecure`（以資產 ID 取得明文串流與 media 上傳時記下的型別；端點直接串流回應，不整份讀進記憶體，不在 transaction 內）。確認時要求資產是機敏資產（草稿存檔拒絕非機敏的證件）；讀取時 media 說不是機敏資產是 `media.ErrNotSecure`，與找不到分開；記錄之後、讀檔之前佐證或快照被清除是 NotFound，不當成檔案遺失（`TestAFileClearedBetweenTheRecordAndTheReadIsNotFoundInsteadOfMissing`）。每次讀取都要記錄，所以由擁有者的端點代理；沒有通用的 admin 機敏下載，後台讀補充文件只經 `/api/files/admin/seller/kyc_applications/…`。賣家讀自己申請的補充文件（B1-D19）：`GET /api/files/seller/kyc/{document}`（`{document}` 是文件在申請裡的位置，顧客 session、授權是帳號目前的店家 `CapAccountSelfRead`，不寫後台的讀取紀錄，`Cache-Control: private, no-store`），`KYCDocument.download_uri` 指向它；`TestSellerReadsOwnKYCDocumentsOnly`、`TestOwnDocumentEndpointAuthorizesAccountsAndMapsErrorsWithoutLeaking`。

- 證件與佐證讀取時 media 的失敗（`TestKYCDocumentReadFailuresAreDistinguished`、`TestEvidenceReadFailuresAreDistinguished`）：資料庫有這個檔案而 media 說沒有是擁有模組自己的 `ErrFileMissing`，與 `media.ErrNotSecure` 都是資料不一致，端點回 404 並記 error（要人處理）；其他錯誤依 `apperr` 分類。兩種都已經先寫了讀取紀錄。
