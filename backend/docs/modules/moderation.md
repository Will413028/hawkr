# moderation 模組行為規格

本文是單體 `moderation` 模組行為的唯一來源。社群內容、評價、聊天訊息、買家、商品與店家的檢舉：送出、案件與處置；證據由目標擁有模組保存。決策見 ADR `docs/adr/2026-12-28-moderation-owns-review-and-enforcement-consolidated.md`（它列出各題目的原始 ADR）。

本模組也擁有店家的處分（措施、停權、終止合作）、治理（檢舉、案件、認定、申覆、來函、詢問）、重刊比對的待審與它們的待辦，規格在子檔（沿用移入時的 `§N` 編號，和本檔的編號各自獨立）：

| 子檔案 | 涵蓋主題 |
|---|---|
| `backend/docs/modules/moderation/measures.md` | §5 措施與停權、§6 終止合作、§17 後台店家清單 |
| `backend/docs/modules/moderation/governance.md` | §7 檢舉與案件、§8 來函與詢問、§9 佐證與 media 引用 |
| `backend/docs/modules/moderation/internals.md` | §18 鎖順序與事件、§21 待辦、§23 已知限制 |

限制（`seller.restrictions`）與停權推導屬 `seller`（`backend/docs/modules/seller/restrictions.md`）。內容的下架、解除、待審開啟與結束、來函的證據，由本模組直接呼叫 catalog、review、im、social 的公開方法，順序固定 catalog → review → im → social。

## 1. 範圍與公開介面

- 根套件公開 `Module`：`SubmitReport`、`MyReports`、`DecideCase`、`Enforcements`／`Enforcement`／`SubmitEnforcementAppeal`／`DecideAppeal`（買家的處分與申覆，§3.2）、`CreateMeasure`／`CreateBuyerMeasure`（可帶案件，§3.3）、`Case`、`OpenReportCounts`（貼文在進行中案件裡的檢舉數，只算進行中案件，後台貼文列表 A7-2f-5 用）、`Cases`（後台列案件，§10）、`MarkReport`、`ChangeCaseSeverity`、案件的內部註記與詢問（§10）、`PurgeExpiredReports`、`AddWorkers`、`PeriodicJobs`，以及只靠 DB、buyer 與 job 佇列的 `Retention`（只處理檢舉說明、冪等紀錄與買家刪除事件；owner 證據清理由各擁有模組負責）。對外 API 是 `httpapi/moderation`：`ModerationAppService`（買家）與 `ModerationAdminService`（案件的方法與權限見 §10）（同一個 service 另有措施、申覆決定、認定、待審比對與主管機關來函的方法，見 `moderation/governance.md` §7.1）；`GetCase` 透過 owner API 讀取被檢舉版本；`DecideCase` 在結案的同一個 transaction 寫後台動作紀錄（`platform/adminaudit`，對象 `moderation_case`，detail 只放決定、處置、類別、對象種類與版本，不放理由與說明文字）。後台待辦見 §7。
- 依賴方向的唯一來源是 `internal/arch/modules.go`（`ordering` 只用 `ReportableOrder`）；圖片複製、保全與清理由 owner 模組透過 media 完成。
- 擁有的資料：`moderation.cases`、`reports`、`report_submissions`、`submission_evidence`（每次送出的附件）、`report_requests`、`reporter_daily_counts`。`reports` 一位檢舉人一案一列，記誰、何時、標記（值、時間、管理員），以及商品與店家檢舉在第一次送出時的 `product_name`、`store_name`；每次送出（含補充）是一列 `report_submissions`（序號 0 起），類別、說明、訂單編號與證據擁有者種類、snapshot ID 都在這裡，不存證據內容；主鍵 UUIDv7，不建跨 schema FK。案件記主體（買家或店家恰好一個）、嚴重度、`due_at` 與 `paused_at`。
- 回傳案件的 RPC 以案件主體設定 `store_id` 或 `buyer_id`（恰好一個）。案件的 snapshot 是案件裡最近一次有附證據的送出（`TestCaseReferencesTheEvidenceOfTheLatestSubmission`）；`GetCase` 每筆檢舉列出每一次送出（`submissions`）與它指到的 snapshot ID。
- 對象：貼文、留言、討論區留言、評價、聊天訊息（`content_id`）與買家（`buyer_id`）。另有店家對評價的回覆（`REVIEW_REPLY`，`content_id` 是評價 ID）。檢舉人是買家或店家（`reporter_buyer_id`、`reporter_store_id` 恰好一欄）：店家只能檢舉聊天訊息；評價、評價回覆與其他對象只有買家檢舉。
- 商品（`PRODUCT`，`content_id` 是商品 ID）與店家（`STORE`，`subject_store_id`）：檢舉人只能是買家；曾公開過的店與曾上架過的商品才能檢舉（其他回與不存在相同的 NotFound）；不能檢舉自己的店與自己店的商品（帳號比對）；說明每次送出必填。
- 發布：`moderation.pub_review_items(at)`（後台待辦，見 §7）；`db/objects.sql` 放函式與複合型別，`db/pub.sql` 是消費端 sqlc 讀的形狀。

## 2. 送出檢舉（SubmitReport）

- 輸入：檢舉人、對象、原因類別、選填說明（去頭尾空白，最多 2000 字）與必填的 `request_id`。可選類別是 `policy.ReporterSelectableFor(對象種類)`（§2.1），由適用表推導，server 與各 client 都不另外手寫清單。
- 對象必須存在而且公開可讀（social、review、im 與 buyer 各自的公開讀取方法；歸屬只查一次），否則 NotFound（被隱藏的內容也回 NotFound，不洩漏）。商品與店家的條件是曾公開且資料未清除（見 §1），下架或已刪除的商品仍可檢舉。
- 不能檢舉自己：買家作者與買家對象比對帳號（同一帳號的歷史身分也算自己），店家作者比對店家所屬帳號；回 InvalidInput。
- 附件（任何對象）：選填的 `evidence_tokens`，secure 上傳，一次最多 5 個、同一筆檢舉累計最多 20 個（超過是 FailedPrecondition，整筆回滾、附件不確認）。附件在鎖檢舉人與目標之前確認；冪等重送先不上鎖讀，命中就回第一次的結果，不確認附件、不扣額度。補充時對象已讀不到只收文字，帶附件回 FailedPrecondition。
- 訂單編號（`order_no`，只有商品與店家檢舉可帶，最多 64 字）：`ordering.ReportableOrder` 核對是檢舉人本人在該店的訂單（檢舉商品時訂單要含該商品），不符回同一個 NotFound；每次送出（含補充）都核對。
- 順序：先驗輸入，再查 (檢舉人, `request_id`)，既有請求回第一次結果（內容不同回 InvalidInput）。重送先於每日額度、短時限流、補充上限與案件狀態，並行時也一樣：拿到案件鎖之後、任何一項額度或上限檢查之前重查一次（`TestConcurrentResendsOfTheTenthSupplementBothSucceed`、`TestConcurrentResendsOfTheLastDailyReportBothSucceed`）。進行中案件已有該檢舉人時是補充（下一點）。新檢舉先做不鎖列的每日額度預檢，再讀對象與作者並由 owner 凍結證據（owner 列鎖在 moderation 案件列之前），建立 snapshot 與第一個 `REPORT_CASE` preservation hold，然後才鎖或插入案件列並重新檢查、增加額度。超額時整個 transaction 回滾，包括 snapshot、SECURE 副本與 preservation hold。掛入既有案件時 `version` 加一；已結案就重試，自己開的案件版本從 1 起。並行撞到唯一鍵時整筆回滾後重試。
- 補充：同一人對同一對象、案件仍進行中時的再次送出，掛在原檢舉下，回應 `supplemented` 為 true、`create_time` 是原檢舉的收件時間。不吃每日額度，走帳號的短時限流（下一點）；最多 10 次，第 11 次是 FailedPrecondition；案件版本加一，管理員手上的舊版本結案會衝突。內容沒變時重用快照；對象已讀不到、或被檢舉的買家已關閉帳號時只收文字（圖片不可用仍回錯誤；檢舉人自己已關閉仍拒絕，`TestSupplementOfAClosedBuyerTargetKeepsOnlyTheText`）。
- 短時限流（帳號 10 分鐘 5 次、1 小時 10 次，`SubmitReport` 與 `AddReportSupplement` 同一帳號共用同一份額度，`TestSubmitReportAndAddReportSupplementShareOneQuota`）：`httpapi/moderation` 送出前問 `CountsTowardReportLimit`，補充與第一次檢舉商品、店家才扣；`request_id` 記過的重送、超過補充上限、結案後以 `report_id` 補充不扣。第一次還沒寫入時的並行重送會各扣一次（`TestOnlyNewSupplementsCountAgainstTheRateLimit`、`TestFirstProductAndStoreReportsCountAgainstTheRateLimit`）。
- 期限：每次送出以該類別計算（`model.Clock`），案件取最早者；嚴重度取較重者，管理員改過就以管理員的為準；補充解除暫停並把暫停時間加回期限（`TestClockFollowsTheDeadlineRules`、`TestSupplementRaisesSeverityAndNeverDelaysTheDeadline`）。
- 每日上限：每位檢舉人（買家與店家各自計數，上限相同）每個台北日（`platform/twtime.Day`）最多新增 20 筆，單一 upsert 原子地換日重算、未達上限才加一；到上限且是新檢舉回 ResourceExhausted，重試時間是到下一個台北午夜。
- 案件：`INSERT … ON CONFLICT DO NOTHING` 之後讀進行中的案件；一個對象至多一個進行中案件（內容、買家、店家三個 partial UNIQUE），檢舉掛進它。結案後新檢舉開新案件。
- 證據：social（POST、COMMENT、FORUM_ENTRY）、im（CHAT_MESSAGE）、review（REVIEW、REVIEW_REPLY）、buyer（BUYER）、catalog（PRODUCT）與 seller（STORE）在檢舉 transaction 內凍結版本，owner snapshot 以案件 ID 作 `capture_id` 並與首個 `REPORT_CASE` hold 原子提交；重報同案件、同版本重用快照。`reports` 只存 owner 種類與 snapshot ID。REVIEW 保存評分、本文、圖片與店家回覆；BUYER 保存顯示名稱與頭像；圖片由 owner 複製至 SECURE。im 凍結目標訊息與 seq 前後各 5 則，隱藏或抹除的前後文是墓碑，且檢舉人必須是對話一方。owner freeze 的 typed NotFound 由 moderation 映射為 `ReportContentNotFound` 或 `ReportBuyerNotFound`；不可用圖片也映射為 `ReportContentNotFound`。下架措施沿用案件指向的 snapshot，另加 `MEASURE` preservation hold。

### 2.1 合併後的類別、嚴重度與期限（`platform/policy`）

- 適用表的對象是內容種類六種加評價、買家、店家（`contentkind.Subjects()`，proto `common.v1alpha1.SubjectKind`，檢舉對象與內容種類共用這一個 enum）。下架內容的種類仍是六種（`contentkind.Values()`）。評價與買家的適用類別同其他社群內容；店家是全部可認定的類別（`policy.Assessable()`，含色情、仇恨、騷擾、垃圾訊息）。
- `ReporterSelectableFor(kind)` 是適用類別去掉平台濫用、加上其他；未知對象回空清單。食安只在商品與店家。
- `Category.DefaultSeverity`：食安 CRITICAL；禁售、無照販售、偽造認證、詐騙、個資、色情、騷擾、仇恨 HIGH；侵權、仿冒、冒充、誤導 MEDIUM；場外交易、垃圾訊息、其他 LOW。平台濫用不能被檢舉，沒有預設值。
- `Severity.ResponseLimit`：CRITICAL 24、HIGH 72、MEDIUM 168、LOW 336 小時；`Category.ResponseLimit` 除食安是 4 小時外取預設嚴重度的時限。規則見 ADR `docs/adr/2026-12-27-unified-moderation-case-rules.md`「期限」。

## 3. 處理案件（DecideCase）

- 輸入：案件、管理員看到的版本、決定、選填的結案說明 `note`（最多 2000 字，存 `cases.decision_note`）、至多一個處置。`NO_VIOLATION` 不帶處置；`VIOLATION` 可帶一個處置，也可不帶（案件已有認定或沿用的處分時）。
- 處置是一筆處分（理由，加買家措施或內容下架）或不新增。買家措施是警告、限制買家功能、停權三種之一，限制與停權要在到期時間與「直到解除」之間剛好選一個；警告沒有期限。買家措施與內容下架都要填嚴重度。理由必填、最多 2000 字（與措施的理由同一上限）。
- 處置種類與對象：買家措施對留言、討論區留言、評價、聊天訊息與買家（作者必須是買家）；內容下架分兩種：店家內容下架對商品、貼文、留言、討論區留言、聊天訊息與評價回覆，買家內容下架對留言、討論區留言、聊天訊息與評價本文（評價作者永遠是買家，店家下架不收評價本文；聊天訊息的寄件方取自快照）。決定要指明是哪一種：`buyer_content_takedown`（隱藏內容，§3.1）只收買家寫的內容，`content_takedown` 只收店家寫的內容，對象作者不符回 FailedPrecondition、什麼都不寫（`TestABuyerContentTakedownIsRefusedOnStoreContent`、`TestAStoreTakedownIsRefusedOnBuyerContent`）；後台只列出符合案件 `buyer_id`／`store_id` 的那一個。聊天訊息與評價回覆的店家作者分別取自快照與評價所屬店家。聊天訊息與評價回覆的下架措施建立時，措施交易直接呼叫 im、review 的 `ApplyTakedown`，由它們鎖內容列並核對歸屬（不符回 `TakedownContentError`、措施回滾），同一交易寫入各自的 `content_takedowns`，可見性由讀取述詞讀它；下架的訊息是墓碑，回覆下架只遮回覆（店家自己的視圖也遮）、評價照常。買家分支的類別限於 `CommunityAssessable()`，店家下架分支限於 `Assessable()`，買家內容下架限於 `CommunityAssessable()`。
- 商品案件的下架要指定依據哪一次送出（`Submission`：檢舉 ID 與送出序號），該送出要屬於本案且有商品快照，否則回 FailedPrecondition；其他對象與其他處置不收指定，仍依最近一次的快照。商品案件也可做店家層級處分，店家案件只能做店家層級處分：經帶 `case_id` 的 `CreateMeasure`（§3.3）。
- 內容已被刪除時：下架用快照凍結的店家驗證歸屬並建立措施；買家措施針對作者，作者取自案件快照裡凍結的作者，不因作者刪掉內容而躲過。評價與聊天訊息的作者一律取快照凍結的作者，不回頭問擁有者。
- 內容下架與解除不取擁有者的守門（`LockActive`、`LockNotClosed`、`LockNotRetired`）：守門擋的是停用身分產生新資料，處分不產生；取了反而讓已停用作者的處分失敗。
- 同一內容已有生效中的下架措施時不建新措施、不另產生認定，案件以 `REUSED` 記下既有措施。
- 店家下架分支：店家取自案件快照，必須與 social 回報的作者店家與所屬店家一致，才以本模組的 `CreateInTx` 建立內容下架措施（認定記下 `case_id`，檢舉來源由案件推導；備註寫真正的檢舉數）。
- 結案條件在處置套用之後、同一交易內核對：`VIOLATION` 要至少有一筆本案的生效認定，或一筆仍生效的沿用或本案建立的處分（引用既有認定時本案沒有新認定，類別取處分的主要認定；`TestACaseBoundStoreMeasureCitingAnExistingFindingConcludesAsViolation`）；`NO_VIOLATION` 只被本案建立（`CREATED`）且仍生效的處分擋下，沿用（`REUSED`）與直接處分連上（`LINKED`）的不擋。撤銷、到期結束的不算生效。
- 全部在一個 transaction：處置之後最後才寫案件的決定；結案 UPDATE 以 `(id, version, closed_at IS NULL)` 轉移，0 列回 VersionConflict 並回滾處置；管理員讀到版本之後有新檢舉、補充或直接處分連上，版本已加一，結案就衝突，所以處置（含內容下架的來源檢舉）一定基於管理員看過的內容。案件已結案、不存在、內容已不存在各有明確的錯誤。
- 案件結案是終態：不重開、不改判；更正在措施上做。

### 3.1 買家內容下架

- 買家寫的留言、討論區留言、聊天訊息與評價本文「隱藏」就是一筆 `CONTENT_TAKEDOWN` 措施：主體 `buyer_id`、依據認定、沒有期限，走買家措施的建立、撤銷與申覆同一條流程（ADR `docs/adr/2026-12-28-buyer-content-hides-are-content-takedowns.md`）。只能由案件決定建立，直接建立措施與店家下架的路徑都不收。
- 建立在同一個 transaction 呼叫擁有者的 `ApplyTakedown`（核對作者是該買家），寫認定、措施、`measure_contents`（附案件證據參照）與 `case_measures`。內容已被刪除或清除回 FailedPrecondition；同一內容已有生效中的下架回 `DECIDE_ALREADY_HIDDEN`。兩者都什麼都不寫。
- 不登記內容比對、不衍生轉貼下架、不另加 `MEASURE` 保存 hold。
- 撤銷與申覆成立：擁有者 `ReleaseTakedown`（內容已清除時視為成功）、撤銷認定與措施、關閉待決申覆，同一個 transaction。管理員解除一律通知當事人（`content_hide_lifted`），不論內容是否還在或看得到，文字只說隱藏已解除；申覆成立只送申覆裁定通知（`TestLiftingABuyerTakedownEndsItOnceWhetherOrNotTheContentExists`、`TestAcceptedAppealsAreNotAlsoReportedAsEndedOrRestored`）。
- 事件是 `BuyerMeasureCreated`／`BuyerMeasureEnded`（`Kind` 為 `CONTENT_TAKEDOWN`，帶 `ContentKind`），通知端送 `content_hidden`／`content_hide_lifted`。
- 守門：`TestABuyerContentTakedownRegistersNoContentMatch`、`TestADeletedTakenDownCommentCanStillBeAppealedAndRestored`、`TestBuyerTakedownEventsNameTheMeasureAndTheContentKind`。

### 3.2 買家措施

模組方法 `CreateBuyerMeasure`（後台經 `CreateMeasure` 與 `DecideCase`）、`UpdateBuyerMeasure`、`RevokeBuyerMeasure`（後台經 `GetMeasure`、`UpdateMeasure`、`RevokeMeasure`，依措施主體分派；`ListMeasures` 也列買家措施）。決策見 ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md`。

- 一筆措施是一個 `measures` 列（主體 `buyer_id`，種類 `WARNING`、`BUYER_RESTRICTION`、`ACCOUNT_SUSPENSION`，依據是認定）加它自己的認定；限制與停權另在 buyer、identity 各寫一列生效列（措施 ID、`ends_at`、`released_at`）。
- 建立：限制與停權要在到期時間與「直到解除」之間剛好選一個，到期時間必須晚於現在；警告沒有期限。停權另查帳號目前沒有店，有店回 `ACCOUNT_HAS_STORE`、什麼都不寫；限制與警告不擋。已刪除的帳號不能限制與停權（已無帳號可限制），警告照常寫認定與措施、不發事件（收件人已不存在），買家列以已關閉也能鎖的 `LockAnyStint` 鎖；否則帳號與內容都已刪的案件無法以違規結案（`TestADeletedAuthorCanStillBeWarnedButNotBanned`）。`OtherActive` 只算未到期的限制與停權，不算警告（`TestAWarningDoesNotCountAsAnotherActiveMeasure`）。`request_id` 冪等與店家措施相同（`TestBuyerMeasureRequestIDReplaysTheSameMeasure`）。
- 取鎖：identity 帳號列 → 買家列 → （停權）讀店家 → 生效列 → 案件列 → 認定 → 措施 → `case_measures`。守門：`TestBanAndRevocationOnTheSameBuyerKeepTheLockOrder`、`TestBanAndStoreOpeningKeepTheLockOrder`。
- 改期：只改限制與停權的期限，同一交易改生效列並寫一個版次；可在「直到解除」與有期限之間切換，不能改成過去時間，已到期或已撤銷的不能改；理由不能改。
- 撤銷：解除生效列、撤銷措施自己建立的認定、關閉待決申覆；到期後仍可撤銷（`TestRevokingABuyerMeasureRevokesItsFindingAndClosesPendingRequests`）。
- 事件 `BuyerMeasureCreated`、`BuyerMeasureRevised`、`BuyerMeasureEnded`（原因 `REVOKED`、`EXPIRED`、`ACCOUNT_DELETED`），都帶 `OtherActive`：同一買家另有生效中的限制或停權。`ACCOUNT_DELETED` 不發通知。守門：`TestEveryBuyerMeasurePublishesWhetherAnotherIsStillActive`、`TestAFailingSubscriberRollsBackTheBuyerMeasure`。
- 類別限社群可認定的類別，直接處分與案件決定同一來源（`TestBuyerMeasuresRefuseCategoriesThatDoNotApplyToBuyers`）。

#### 到期通知

停權措施（`SUSPENSION`）與買家措施共用 `end_notified_at`、到期工作與補排。

- 到期不改任何限制表，檢查時比對時間就失效；工作只發通知。建立與改期在同一交易排 `moderation.notify_measure_end`（`measure_id`、`ends_at`），排在到期時刻。
- 工作鎖帳號與買家後重讀：措施不是 `ENFORCED`、到期時間和參數不同、或已通知過就結束；否則寫 `end_notified_at` 並發 `BuyerMeasureEnded`（`EXPIRED`）。帳號已刪除只寫 `end_notified_at`。停權措施改鎖帳號的店家後重讀，發帶 `Suspension` 的 `MeasureEnded`；admin 提前結束時直接記 `end_notified_at`（`TestAnExpiredSuspensionIsAnnouncedOnceWithTheStateOfTheStore`、`TestASuspensionEndedEarlyIsNotAnnouncedAgainAtItsOldEndTime`）。還沒到期就執行的工作延後到到期時刻（`TestTheEndNoticeFollowsTheCurrentEndTime`、`TestTheEndNoticeSaysAnotherRestrictionIsStillActive`）。
- `moderation.notify_measure_end_sweep` 每 15 分鐘替到期而未通知的措施補排（`TestTheEndNoticeSweepSchedulesOnlyDueMeasuresNotYetNotified`）。

#### 刪帳號

- 具名訂閱 `moderation.account_deleted` 只排冪等工作 `moderation.close_deleted_account`，不在刪除交易裡寫本模組。
- 工作依帳號、買家、案件、認定、措施的順序：生效中的限制與停權以系統版本（`ACCOUNT_DELETED`）結束，待決申覆關閉為 `CLOSED`（`ENDED`）；警告沒有期間，只關閉申覆。這種結束不寄通知（`TestAccountDeletionEndsBuyerMeasuresAndClosesTheirAppeals`）。

#### 買家的處分與申覆

- App：`ListMyEnforcements`（`page_size` 預設 20、上限 50，新到舊）、`GetMyEnforcement`、`SubmitEnforcementAppeal`。一筆處分是一筆買家措施，`id` 就是措施的 ID；不是自己的回 not_found。停權與受限中的帳號都能用。
- `state`：`REVOKED`（撤銷）、`ENDED`（期限已過）、其餘 `ACTIVE`。`category` 取認定；`statement` 是措施理由；內容下架的 `kind` 是隱藏內容，`hidden_content` 帶種類、內容 ID、本文（已刪除時空字串）與貼文或店家 ID。
- 申覆只收文字（1 到 2000 字）；每筆措施一次，期限是處分成立起未滿 184 天（`appeal_deadline`、`can_appeal`）；已撤銷的不能申覆（`TestAnAppealIsAllowedOncePerEnforcementWithin184Days`）。
- `request_id` 必填：同一買家同一 `request_id` 重送回第一次的結果，先於次數與期限；換了對象或理由是 invalid_argument。
- 裁定走 `DecideAppeal`（以申覆的 ID 定位）：成立等於撤銷（原因 `APPEAL_ACCEPTED`；內容下架由擁有者解除下架），駁回處分不變；發 `EnforcementAppealDecided`，通知 `enforcement_appeal_decided`。成立時只寄這一則：`BuyerMeasureEnded` 帶撤銷原因，通知端遇 `APPEAL_ACCEPTED` 不另寄（`TestAnAcceptedAppealSendsOnlyTheAppealResult`）。裁定要帶措施 etag。買家措施不能設 `revoke_findings`（撤銷一律連認定）。帳號已刪除的不能裁定。
- 撤銷處分同時關閉它的待決申覆；後台在措施詳情看申覆與裁定。
- 申覆的取鎖順序：identity 帳號列 → 買家列 → 案件列 → 措施 → `measure_requests` → preservation（提交前）。
- 守門：`TestAnAcceptedAppealRevokesEachKindAndARejectedOneChangesNothing`、`TestATakedownAppealRestoresTheContentOnlyWhenAccepted`、`TestRevokingABuyerTakedownClosesItsPendingAppeal`、`TestConcurrentResendsOfOneAppealRecordItOnce`、`TestAnAppealAndAccountDeletionRunTogether`、`TestATakedownRulingAndAccountDeletionRunTogether`、`TestATakedownRulingAndARevocationOfTheTakedownRunTogether`。
- `UpdateMeasure` 對買家措施只收 `end_time`（不設是直到解除），改 `statement` 是 invalid_argument（`BUYER_STATEMENT_FIXED`）；`RevokeMeasure` 的原因與店家手動撤銷相同，認定一律一併撤銷，帶 `revoke_findings` 是 invalid_argument。`EndMeasure`、`ScheduleMeasureReview` 與 `DecideRemediation` 對買家措施回 NotFound，內部註記可寫可讀（`TestAWrongCaseBoundBuyerRestrictionCanBeRevokedAndTheCaseConcluded`、`TestABuyerRestrictionCanBeRescheduledThroughUpdateMeasure`）。
- 買家措施不因申覆凍結：申覆待決或已裁定時仍可改到期日與撤銷（撤銷關閉待決申覆），`can_*` 與伺服器用同一組判斷（`TestBuyerMeasureActionsMatchWhatTheServerAccepts`）。帳號刪除到收尾工作完成之間，改到期日與裁定仍會被拒。刪帳號結束的版本作者是系統原因 `ACCOUNT_DELETED`。
- 賣家的措施清單與詳情只看店家主體。

### 3.3 案件與處分

- `case_measures` 記案件與措施的關係，主鍵 `(case_id, measure_id)`，一筆措施至多被一個案件建立。關係：`CREATED`（本案建立）、`REUSED`（沿用既有）、`LINKED`（直接處分連上）。
- `CreateMeasure` 的主體是店家或買家（`oneof`），帶 `case_id` 的店家措施要以違規認定為依據（新認定或引用既有認定；`TestACaseBoundStoreMeasureNeedsAViolationBasis`），案件要進行中、主體要與案件對象一致（買家案件是那位買家，內容案件是作者；下架的店家是內容的店家），寫 `CREATED`、案件版本加一、稽核帶案件 ID；同一案件可建多筆，之後再結案。
- 帶 `case_id` 的內容下架與 `DecideCase` 用同一套對象規則：商品與店家案件不接受（店家案件沒有下架；商品下架要指定依據的送出，只走 `DecideCase`），回 InvalidInput、什麼都不寫；這兩種案件的店家層級處分照常。其他對象的案件不變。
- 不帶 `case_id` 的管理員直接處分店家（內容下架除外）連上該店進行中的 `STORE` 案件：寫 `LINKED`、案件版本加一、不寫認定的 `case_id`；不連該店商品、貼文等內容案件。系統建立的措施不連。
- 直接處分（不帶 `case_id`）的買家措施：該買家有進行中的 BUYER 案件時，先鎖它、版本加一，寫 `LINKED`，稽核帶 `linked_case_id`。作者的貼文或留言案件不會被連上。
- `GetCase` 回傳本案的認定與全部措施（含關係、種類、狀態、到期時間、主體）。

## 4. 檢舉結果的推導

檢舉不存結果：`Case` 回傳的每筆檢舉的結果由所屬案件的決定推導：案件進行中不設值（契約的 `outcome` 是 optional），`VIOLATION` 與 `NO_VIOLATION` 照案件。不存逐筆 outcome。

## 5. 快照保留期與檢舉資料清除

一件案件的資料可不可以清，只有一個判斷：`internal/retain.ClearableAt`。起算點是「結案時間」與「該案件各處分（含已撤銷者）的申覆期限」中較晚者，加保存理由表的 `APPEAL`（184 天）；案件未結案、有待決申覆、或任何一方（檢舉人、被檢舉方、其帳號）有法律保存時不可清。申覆期限是措施建立時間加 184 天，終止合作從生效時間起算（`sanction.AppealDeadline`）。守門：`TestCaseDataIsClearableOnlyAfterEveryConditionHasPassed`、`TestCaseDataClearsAtTheLaterOfClosingAndTheAppealDeadline`、`TestAnyPartysLegalHoldKeepsTheCaseData`。

`preservation` 模組擁有跨模組的 holder holds。開案時的 `REPORT_CASE` hold 在結案 transaction 設為上述可清時間；買家或賣家提出申覆的同一交易把相關案件（申覆的處分與由它衍生的處分所屬的案件，查詢 `AppealCaseLinks`，送出、裁定、撤銷與可清判斷共用；`TestAnAppealOnTheSourceMeasureCoversTheCasesOfDerivedMeasures`）的 hold 改成不定期，裁定、撤銷或刪帳號關閉後、沒有其他待決申覆時重設回可清時間，不從裁定時間起算（`TestALateAppealKeepsTheSnapshotsUntilItIsDecided`）。措施引用同一快照時另有 `MEASURE` hold，撤銷或店家退場只更新該措施的 hold。處分的 `StoreRetired` 路徑不能縮短仍開啟案件的 hold。

`moderation.purge_expired_reports` 每日清除可清案件的說明、訂單編號、附件與冪等紀錄，案件列、檢舉列、送出列與讀取紀錄（`evidence_accesses`）保留。SQL 只挑候選（已結案滿 184 天且還有資料），鎖住案件列與檢舉列後用同一個函式重新判斷（`TestPurgeCandidatesAreASupersetOfWhatTheRuleClears`、`TestPurgeConcurrentWithAppealsDoesNotDeadlock`、`TestPurgeConcurrentWithAttachmentReadsDoesNotDeadlock`）。

owner cleanup 在一個 transaction 以 `FOR UPDATE SKIP LOCKED` 刪除沒有 active preservation hold 的 snapshot 與它的 hold 列，並對其 SECURE 副本呼叫 `MarkDeleted`。沒有 grace：最後一個 preservation hold 到期或釋放後，快照立即可刪。快照內容所屬的一方（作者、快照的店家、評價與聊天的買家）帳號或店家被依法保留時也不刪。作者刪除、買家 PII 清除與社群／聊天店家退場 purge 也跳過 active-held 快照；social 與 im 的 `StoreRetired` 訂閱仍用來排內容 purge，與 evidence hold lifecycle 分開。

檢舉人帳號刪除不提前清說明與附件。`BuyerErasable` 排 `moderation.erase_reporter`，只刪他的 `report_requests`（含請求內容雜湊）與 `reporter_daily_counts`（含同一帳號的歷史身分）；檢舉列與 `reporter_buyer_id`（假名鍵）留著（A7-D21）。店家退場同樣只刪該店的這兩種列。`moderation.erase_reporter_sweep`（每 15 分鐘）重排可清除買家中還有冪等紀錄或每日計數的人。

鎖順序：送出先做不鎖的 quota 預檢，再取得 owner 列鎖與凍結快照，最後才鎖 moderation case 並重查、增加 quota；超額回滾整筆交易。跨模組列依 backend 全域底層到上層的順序取得，並列出 FK 隱含鎖的影響（backend/AGENTS.md 規則 4）。結案在擁有者寫完、認定與措施寫入之前鎖案件列並核對版本，之後關閉案件列、發布結案與稽核事件，`SetUntil` 最後更新 preservation holder。清除 job 在自己的 transaction 依序鎖 `cases`、`reports`；申覆送出與裁定也先鎖案件列。

## 6. 終態與觸發

| 現在的做法 | 終態 | 觸發 |
|---|---|---|
| 一次處理只有一種處置 | 同一案件組合多種處置 | 產品要求同時下架與警告 |
| 濫用檢舉人不逐筆標記 | 依 `NO_VIOLATION` 比例或「明顯無根據」的決定值限制檢舉人 | 營運回報濫用檢舉 |

## 7. 後台待辦（pub_review_items）

- `moderation.pub_review_items(at)` 一列是一個進行中且沒有暫停的案件（`closed_at IS NULL AND paused_at IS NULL`；部分索引 `cases_due` 是 `(due_at, id) WHERE closed_at IS NULL`，暫停是過濾條件；一案一列）。沒有排序，reviewqueue 排序與分頁。
- 欄位：`kind` 固定 `MODERATION_CASE`；`item_id` 與 `case_id` 是案件 ID（`item_id` 是它的文字）；`start_at`、`due_at`。
- 期限：`due_at` 取自 `cases.due_at`（送出時寫入，規則見 §2），開始（轉黃）是期限前 24 小時；`at` 由呼叫方傳入，不用 `now()`，期限與 `at` 無關。暫停的案件不列，恢復後帶新期限回來（`TestPausedCasesAreNotTodoItems`、`TestAPausedCaseLeavesTheReviewQueueUntilItResumes`）。
- 守門：`reviewqueue` 的 `TestModerationCasesAreInTheQueueExactlyWhenOpen`（每種領域狀態進不進待辦）、`TestCrossSourceKeysetPagingWithModeration`；`internal/app` 的 `TestPubContractsMatchMigrations` 比對 `pub.sql`。

## 8. 我的檢舉（`internal/httpapi/moderation`）

- `ListMyReports`、`ListMyStoreReports` 只讀 moderation 的檢舉，所有對象同一個形狀（`MyReportItem`：`id`、`category`、`description`、`create_time`、`resolve_time`、`target`、`outcome`、`product_name`、`store_name`、`decision_note`）。新到舊，keyset `(created_at, id)`，`page_size` 預設 20、上限 50；token 綁 procedure 與檢舉人。案件進行中時 `resolve_time` 不設，`outcome` 只在該檢舉被標為內容不足時設為 `INSUFFICIENT`（§10）。守門：`TestListMyReportsPagesOnlyTheCallersReports`、`TestListMyReportsMapsItemsAndPages`。
- 名稱與說明：對象是商品時 `product_name` 是商品名稱、`store_name` 是店家名稱；對象是店家時只有 `store_name`；其他對象兩者都不設。兩個名稱是檢舉第一次送出時讀到、存在 `reports` 列上的值，之後改名、下架或刪除不變，清單一次查齊；沒有值時不設，由 client 顯示對象種類。`decision_note` 是案件給檢舉人的說明，只在結案後且非空時設；內部註記與給被處分者的說明不出現（`TestMyReportsKeepTheNamesFrozenAtSubmissionAndHideTheNoteUntilDecided`）。
- `GetMyReport` 只給買家檢舉人，別人的與不存在的同一個 NotFound；`submissions` 依序號列每次送出（類別、說明、訂單編號、時間、附件數），`can_supplement` 是案件進行中且未達 10 則。停權帳號可讀。
- `AddReportSupplement` 以 `report_id` 補充：對象取自原檢舉，走與 `SubmitReport` 補充相同的路徑（`request_id` 必填、附件、凍結、期限）。案件已結案是 FailedPrecondition，不開新檢舉、不扣額度；重送仍回第一次結果（`TestSupplementByReportIDAddsToThatReportOnlyWhileItsCaseIsOpen`）。受限中的買家可用，停權中的不可。

## 9. 重刊比對的排程與處置

- 重刊比對有兩種 job，商品與貼文共用：`moderation.screen_content`（args：內容種類、內容 ID、回掃時的措施 ID）與 `moderation.backfill_repost`（args：措施 ID、翻頁位置）。儲存路徑的 `screen_content` 只由內容變更事件 `ProductContentChanged`、`PostContentChanged`（具名訂閱 `moderation.product_content`、`moderation.post_content`）在發生端的交易內排入，不鎖任何列。結案與撤銷下架要不要重比由內容擁有者在該交易內判斷（`catalog.md`、`social.md`）。儲存時高信心命中的內容已由擁有者扣住（`match_holds`），這個 job 是扣住的接手者。
- 沒有唯一鍵：job 執行時才讀現行內容，任何以內容 ID 或識別組成的鍵都可能讓需要的 job 被執行中、已讀到舊內容的 job 去重（A→B→A）。重複的 job 無害：店家列鎖序列化它們，後到的 `AssessRepostInTx` 回 `AssessActionNone`；`ReleaseHold` 核對內容識別，舊 job 解不掉新內容的扣住。
- 執行（沒有措施 ID）：交易外呼叫擁有者的 `MatchContent`；沒有命中就 `ReleaseHold`（帶比對時的內容識別）。命中後開一個交易：`LockRepostParties`（經 `seller.LockAccountStores`，重刊者、根來源、命中來源三個帳號的全部店家，帳號升序），鎖後重讀根來源與命中來源，已失效就重新比對取下一個來源，連續三次失效回錯誤讓 River 重試（不解除扣住）→ 擁有者的 `FreezeMatched`（核對內容識別並凍結，識別已變就什麼都不做）→ `AssessRepostInTx` → 同一交易 `ReleaseHold`。高信心自動下架並開待審；低信心只開待審，內容照常公開。內容已有沒掛措施的 `OPEN` 待審而這次是高信心時，舊待審以系統原因 `CONTENT_MATCH` 作廢並釋放它的 `MATCH_REVIEW` 保全，再下架、開新待審，作廢不觸發重比；已掛措施就不動。處置結果是 `AssessActionNone` 時整個交易回滾、不留快照與 SECURE 副本列，回滾後解除扣住。開待審時同一交易直接呼叫擁有者的 `OpenMatchReview`，由它掛 `MATCH_REVIEW` 保全，沒有 grace。輸入、找不到、前提或權限類錯誤先解除扣住再取消 job，其餘交給 River 重試；重試用盡後記錯誤並改為每小時再試，不丟棄。
- 回掃：後台建立的內容下架（直接建立與案件裁定）與管理員確認待審，在同一交易排 `backfill_repost`（該措施有登記樣本才排；自動下架不排；買家內容不比對）。job 依樣本帳號與適用種類分頁（每頁至多 200）列出既有內容，只與這個措施的樣本做唯讀比對，命中的排帶措施 ID 的 `screen_content`，下一頁的 job 在同一交易排入；措施撤銷後樣本已刪，job 結束。帶措施 ID 的 `screen_content` 不論信心只開待審：不下架、不扣住、不解除別人的扣住，已有待審或已下架就略過。
- 人工放行待審時在同一交易寫放行紀錄（`contentmatch.md`），同一份內容對比對當時已存在的所有來源不再命中，待審期間新增的來源在同一交易各排一個帶措施 ID 的 `screen_content`；作廢、申覆與一般撤銷不寫。
- 鎖序：`seller` 店家列 → 內容列 → 處分列 → `contentmatch` → `preservation`。守門：`internal/app` 的 `TestProductionLifecycleEventsRespectLockOrder`。

## 10. 後台案件操作（`httpapi/moderation` 的 `ModerationAdminService`）

| 方法 | 權限 | 行為 |
|---|---|---|
| `ListCases` | `moderation.cases.list` | 篩選 `state`、`target_kinds`、`store_id`、`buyer_id`、`awaiting_seller`（有未回覆詢問的進行中案件）；`order` 是開案時間新到舊（預設）或期限早到晚（暫停的案件照凍結的 `due_at` 排；只接受 `state` 為進行中，其他值或未設回 invalid_argument 指 `order`，`TestCasesRejectsInvalidFilterAndPageSize`、`TestOpenCasesByDueTimeUsesTheDueIndex`），keyset 加 id 分頁，預設 20、上限 50；`categories`、`severities` 與每列欄位見下 |
| `ListReports` | `moderation.reports.list` | 單筆檢舉清單，見下 |
| `ListEnforcedBuyers` | `moderation.enforced_buyers.list` | 受限中與停權中的買家，見下 |
| `GetCase` | `moderation.cases.get` | 案件、各次送出指到的快照（不重複，依指到它的最新一次送出新到舊）、認定與措施；檢舉、詢問與註記另外分頁讀 |
| `ListCaseReports` | `moderation.case_reports.list` | 一個案件的檢舉，含每次送出與附件檢視網址，見下 |
| `DecideCase` | `moderation.cases.decide` | §3；下架以 `submission`（檢舉 ID 與送出序號）指定證據 |
| `MarkReport` | `moderation.reports.mark` | 對一筆檢舉設定或清除一個標記 `INSUFFICIENT`、`DUPLICATE`、`ABUSIVE` |
| `ChangeCaseSeverity` | `moderation.cases.change_severity` | 改嚴重度，必須附原因，寫成案件的內部註記並以現在時間重算期限 |
| `CreateCaseNote`、`ListCaseNotes` | `moderation.case_notes.create`、`list` | 內部註記，只新增，不改案件版本，已結案也可寫 |
| `CreateCaseInquiry`、`ListCaseInquiries`、`RecordCaseInquiryReply`、`WithdrawCaseInquiry` | `moderation.case_inquiries.create`、`list`、`record_reply`、`withdraw` | 只有主體是店家的案件可發（外鍵 `(case_id, store_id)`）；欄位與重送規則見 `moderation/governance.md` §8 |

- 版本：`MarkReport`、`ChangeCaseSeverity`、決定帶案件的 etag，過期或已結案是版本衝突。標記、改嚴重度、詢問的建立、回覆與撤回讓版本前進並在同一個 transaction 寫後台動作紀錄（`TestMarkReportIsAuditedVersionedAndClearable`）。
- 標記：同一個標記重送不寫入。`INSUFFICIENT` 立即出現在檢舉人的 `outcome`，檢舉人補充後清除；`DUPLICATE`、`ABUSIVE` 結案後才出現在 `outcome`，補充不清除。新標為 `INSUFFICIENT` 在同一 transaction 發 `ReportMarkedInsufficient`（`TestOnlyANewInsufficientMarkPublishesAtOnce`）。全部檢舉都被標記也不自動結案（`TestInsufficientShowsImmediatelyAndASupplementClearsIt`、`TestMarkingEveryReportDoesNotCloseTheCase`）。
- 期限與詢問：發詢問讓案件暫停（`paused_at`），有 `FOOD_SAFETY` 送出的案件不暫停；回覆、撤回或新的送出解除暫停並把暫停時間加回期限，以記錄當下的時間計算（`TestInquiryPausesTheDeadlineAndReplyOrWithdrawalResumesIt`、`TestFoodSafetyCaseIsNotPausedByAnInquiry`、`TestANewSubmissionResumesAPausedCase`）。結案撤回未回覆的詢問。
- 聊天訊息案件的 `inquiry_warning` 由伺服器給句子：向賣家發詢問可能讓賣家知道檢舉人是誰。
- 附件：`GET /api/files/admin/moderation/reports/{report_id}/submissions/{seq}/evidence/{position}`（`moderation.report_evidence.get`），每次讀取先寫 `evidence_accesses`，寫不進去就不讀；已清除的附件是 NotFound（`TestReadingAReportAttachmentLeavesARecordAndClearedOnesAreNotFound`）。
- 快照圖片：`GET /api/files/admin/moderation/evidence_snapshots/{snapshot_id}/images/{asset_id}`（`moderation.evidence_snapshot_images.get`，限流 `evidence-image` 600），每次讀取先寫 `snapshot_image_accesses`，拒絕條件與副本狀態見 `moderation/governance.md` §9。`GetCase`、`GetMeasure`（含商品下架對象）與 `GetMatchReview`（`content_snapshot`、`entry_snapshot`）回每張圖的 `view_uri`（`TestGetCaseGivesEveryReportedImageItsViewURI`、`TestAProductTakedownShowsItsNameAndImagesAndIsClearedWithoutASnapshot`、`TestGetMatchReviewCarriesTheContentAndEntrySnapshotsSeparately`）；賣家與買家的 API 不回圖片網址與機敏 ID。

### 10.1 案件列、單筆檢舉與受限停權中的買家

- `ListCases` 的 `categories`、`severities` 可多選，同一欄是或、不同欄是且；類別比對案件任一筆檢舉的任一次送出（`TestCasesFilterByEveryReportsCategoryAndBySeverity`）。換篩選要丟掉 `page_token`。
- 期限排序的 keyset 排的是可變欄位：換頁途中案件的期限因新送出或改嚴重度而移到游標之前，之後的頁不再列它。
- `ListCases` 與 `GetCase` 的每個案件帶 `categories`（所有送出的類別，不重複）、`report_count`、`supplement_count`（第一次之後的送出次數）與 `target_summary`；寫入方法（`DecideCase`、`MarkReport`、`ChangeCaseSeverity`）只回案件，且不帶 `target_summary`。
- `target_summary` 取自案件最新一次送出的凍結快照：貼文、留言、討論串、回覆、評價與聊天訊息是內文，買家是顯示名稱，商品是標題，店家是店名；去頭尾空白後最多 100 字，超過加「…」。對象改動或刪除後不變（`TestTargetSummariesStayFrozenAfterTheContentChangesOrIsDeleted`）；快照已清除時是空字串且 `target_snapshot_cleared` 為真；原本就沒有文字（只有圖片的訊息、只有星數的評價、沒有內文的貼文）是空字串且為假。`ListReports` 的每列同樣帶這兩個欄位（`TestAClearedSnapshotIsToldApartFromContentWithoutText`）。每個內容擁有者一次查齊。
- `GetCase` 回應的 `can_create_measure`、`creatable_measure_kinds`（只有這個回應帶）：已結案是否。買家案件是警告、限制（帳號未刪除）、停權（帳號目前沒有店）；店家案件是警告、停權，內容可下架時加下架，有任一可用的終止依據時加終止合作（`TestCreatableMeasureKindsFollowTheCaseSubject`）。最終檢查仍在 `CreateMeasure`。`IdentityAdminService.GetAccount` 的 `creatable_measure_kinds` 用同一個買家判斷；已在停權或受限中不影響可用種類（可以再建一筆）（`TestGetAccountOffersTheMeasureKindsThatCreateMeasureAccepts`）。
- `GetCase` 的 `account_id`：買家對象的帳號 ID，用來連到買家詳情頁；案件沒有買家對象、對不到帳號或帳號已刪除（`GetAccount` 會是 `not_found`）時是空字串；`ListCases` 與寫入方法不帶（`TestGetCaseCarriesTheAccountOfABuyerSubjectOnly`、`TestTheCaseSubjectAccountIsGivenOnlyWhileTheAccountLives`）。
- `ListCaseReports` 依檢舉建立時間舊到新（keyset 加檢舉 ID），預設 20、上限 100；token 綁 procedure 與案件；案件不存在是 NotFound。每筆檢舉帶全部送出（首次加最多 10 則補充）。
- `GetCase` 的每個快照帶 `latest_submission`：指到它的最新一次送出（檢舉 ID、送出序號、檢舉人、時間）；下架用它指定證據，一個快照一個選項。
- `ListReports` 依檢舉建立時間新到舊（keyset 加檢舉 ID），預設 20、上限 50；篩選 `target_kinds`、`categories`、`marks`、`case_state`。類別是該檢舉所有送出的類別；`mark`、`outcome` 沒有就不設；不回檢舉人任何資料（`TestReportListEntriesCarryNoReporter`、`TestReportEntriesFilterAndPageByReport`）。
- `ListEnforcedBuyers` 列有生效中限制或停權的買家，依 `buyer_id` 大到小，預設 20、上限 100，`total_size` 是符合篩選的人數。`kinds` 只收限制與停權，決定哪些買家出現；每列帶他全部生效中的限制與停權。到期時刻起不再列（`TestEnforcedBuyersListOnlyActiveRestrictionsAndSuspensions`）。帳號顯示欄位（`account_id`、遮罩的 `email`、`roles`、`suspended`、`create_time`）取自 identity，查不到時不設。
- 買家的處分歷史是 `ListMeasures(buyer_id)`，相關案件是 `ListCases(buyer_id)`，內容下架也在其中（`TestAdminReadsBuyerMeasuresAndTheirNotes`）。
