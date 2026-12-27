# moderation 模組行為規格：處分的鎖順序、事件、待辦與已知限制

模組規格索引：`backend/docs/modules/moderation.md`。本檔由 seller 的規格移入，沿用原 `§N` 編號。

## 18. 交易邊界與鎖順序

- 鎖順序：identity 帳號列先於店家列，店家列是帳號全部的 stint（依 `store_id`，`LockAccountStores`；所有關店路徑都鎖它，不先鎖目前的 stint 再寫措施（會與措施寫入的升序鎖互鎖）），再來是案件列（多筆依 id 升序）、通報列（多筆依 id 升序）、詢問列、認定列、措施列（含 `case_measures`）、待審列、請求列（本模組各表的先後唯一來源是 `internal/platform/lockorder.Tables`，檢查器在測試中比對，單純 INSERT 只算持有、不算等待）（發詢問、記下回覆與撤回：店家列 → 案件列 → 詢問列；決定與移動造成的 `NO_REPORTS` 關閉在鎖案件之後以一個 UPDATE 撤回還沒結束的詢問，同時鎖住它）。分案、移動、決定與建立措施都先鎖店家列：同一家店、同一個類別的開案由它串行（`cases_one_open` 只是保底，撞到時是 invalid_argument，不是 23505）；決定在店家列之後先鎖案件、再讀成員並鎖成員通報；分案、移動與直接設定結果在鎖通報之前先鎖相關案件；補充只鎖原通報列（不鎖案件、不改案件的版本）；建立措施的來源通報（`measure.lockSourceReports`）在店家列之後依 id 升序鎖，連到案件（`source_case_id`）時不鎖案件：關閉案件的指令都先鎖同一組店家列。`TestConcurrentTriageOfTheSameStoreAndCategoryOpensExactlyOneCase`、`TestDecideAndAConcurrentTriageNeverLeaveAnUnresolvedMemberInAClosedCase`、`TestDecideAndMoveNeverDeadlockWithASupplementToTheSameReport`、`TestTriageAndDecideNeverDeadlockWithCreatingMeasures`（壓力測試，各 200 輪）。開店、`CloseCurrent` 與終止合作的關店自己先鎖帳號；`BeginDeletion`／`CloseForDeletion` 只由 `offboarding` 在已鎖住帳號列的 transaction 內呼叫，本模組不再鎖帳號。跨帳號的寫入（建立關聯終止、撤銷有關聯終止的來源）一律依 `account_id` 升序先鎖 identity 帳號列再鎖各帳號的 stint；撤銷在鎖之前預讀要碰的帳號、鎖住之後重讀，範圍變了（剛好有新的關聯終止）整個 transaction 重來（`retryScope`）。
  - 賣家對終止合作措施的申覆（`measure.lockForRequest`）同一套：不加鎖預讀以它為來源的關聯終止所在的帳號，與來源帳號依 `account_id` 升序鎖（`stint.LockAccounts`），鎖措施列之後重讀，範圍變了回 `errScopeChanged` 由 `retryScope` 重來，因為申覆要在被關聯帳號的店家寫保留列，被關聯帳號的清理要和這筆申覆競爭同一組店家列（`TestLinkedSourceAppealBlocksThePurgeOfTheLinkedAccount`）；終止合作的申覆與來函的登記、完成、延長與撤銷在店家鎖之前先依 `account_id` 升序鎖 identity 帳號列。
  - `TestConcurrentSourceRevokeAndLinkedCreateNeverDeadlock`、`TestConcurrentMeasureCreationAndCloseOnAnAccountWithTwoStintsNeverDeadlock`（壓力測試，各 200 次）。主管機關來函的登記、完成、延長保存與撤銷在帳號鎖之後依 `account_id` 升序鎖被指名帳號的店家列（`stint.LockAccounts`），讓寫入保存條件的一方和個資清理在同一組店家列上競爭。撤銷接著以 `FOR UPDATE` 鎖來函列；完成與延長保存不先鎖來函列，重讀並比對版本後讓 catalog 處理證據，最後以帶版本條件的 `UPDATE` 寫來函列，版本不符整筆回滾（`TestAuthorityOrderExtensionAndRevocationConcurrently`）。catalog 對來函保全的延長與解除在 commit 前才寫 `preservation`。登記時鎖住之後把已清理的店家記進 `authority_order_prepurged_stores`，涵蓋狀態 `PURGED_BEFORE_REGISTRATION` 只看這份快照，不比較清理與登記的時鐘（多實例時鐘有差）；來函對象的位置連續由 `prev_position` 外鍵保證。

- 治理事件的發出時機：`ReportReceived`——每次送出：新的通報、補充（帶 `SupplementID`）；`ReportResolved`——通報有了結果，每筆一次（個別設定、不開案件直接設定、案件結案帶入都算）；`MeasureCreated`——建立措施；`MeasureRevised`——賣家看得到的內容（理由、結束時間）實際改變（結束時間改為現在不算，那是 `MeasureEnded`）；`MeasureEnded`——admin 結束 RISK 措施、接受解除請求，或店家關閉而結束預告終止（作者是系統），自然到期不發；`MeasureRevoked`——admin 撤銷、接受申覆或連帶撤銷，效果的解除另由 `StoreUnsuspended` 表示；`ContentReleased`——撤銷時一次帶齊解除下架的措施、關閉與重新打開的待審，內容擁有者訂閱它而不逐筆訂閱；`MeasureRequestSubmitted`——賣家提出申覆或解除請求（帶 `Kind`）；`MeasureRequestDecided`——admin 裁定（帶 `Kind`、`Outcome`），接受申覆同時發 `MeasureRevoked`，接受解除請求同時發 `MeasureEnded`；`MeasureRequestClosed`——待處理請求由平台結案（`Cause`：`REVOKED` 或 `ENDED`）；`StoreSuspended`／`StoreUnsuspended`——帳號從未停權變停權、恢復（同一段停權帶同一個 `SuspensionID`）。事件不帶原檢舉人的聯絡方式。

## 21. 發布的讀取介面

- `moderation.pub_review_items(at timestamptz) RETURNS SETOF moderation.pub_review_item`：`at` 這一刻營運要處理的社群、治理與處分待辦（社群案件見 `backend/docs/modules/moderation.md` §7），是各支 `review_<種類>(at)` 的 `UNION ALL`，成員、開始與期限的規則只在那些函式。`reviewqueue` 模組讀它排序分頁（`due_at, start_at, kind, item_id` 的 keyset），沒有排序保證；`at` 由呼叫方傳入。
- `moderation` 的 9 種待辦各有營運期限（日曆時間，讀取時推導、不另存，規則只在 `moderation.review_<種類>(at)`（`SHARED_BANK_ACCOUNT` 例外，在 `reviewqueue` 的 `items.sql`，見 `reviewqueue.md`），Go 不寫時長；催辦靠 admin UI 強調與排班輪詢，不推播）：`REPORT_TRIAGE` 待分案（建立起，檢舉人選 `FOOD_SAFETY` 4 小時，其他 72 小時）；`CASE_DECISION` 待決定（從可以決定起算；依案件嚴重度 `CRITICAL` 24 小時、`HIGH` 72 小時、`MEDIUM` 168 小時、`LOW` 336 小時）；`CASE_INQUIRY_OVERDUE` 詢問逾期（賣家期限 `due_at` 起 24 小時）；`AUTHORITY_ORDER` 來函（登記的 `due_at`）；`AUTHORITY_TARGET_NOTICE` 告知被指名者（暫不告知的確認日期起 72 小時）；`MEASURE_APPEAL`、`MEASURE_LIFT_REQUEST`（提出起 168 小時；解除請求僅限措施仍生效中）；`MEASURE_REVIEW` 複審（`review_by` 前 24 小時進入，期限是 `review_by`）；`SHARED_BANK_ACCOUNT` 共用銀行帳號（處分的限制在 `effective_restrictions(at)`，別的帳號在處分建立之後才同步同一個 fingerprint，命中的帳號自己沒有生效中的處分、這一對沒有「已檢視」；開始是這一對最早一筆符合條件的 fingerprint 寫入時間，期限 168 小時；命中的定義與處分頁的關聯帳號共用 `seller.measure_identity_hits`，一對一列，多把金鑰不重複，只列出、不自動處分；處置存在 `measure_linked_reviews`，由 `MarkLinkedAccountReviewed` 寫入，冪等；已知限制：處分建立之後，受處分帳號自己新同步的 fingerprint 不進快照，比不到）。時長是起始值，依營運數據校準。
- `MEASURE_APPEAL` 含店家措施、買家措施與隱藏的待決申覆；隱藏沒有措施，項目帶 `case_id`，後台連到案件頁。

## 23. 已知限制

- **治理事件沒有訂閱者**：§18 的治理事件還沒有 notification 的訂閱與送達紀錄。解除條件：notification 與資料保存期限搬進單體。

- **身分比對的防線邊界**：只擋「同一個身分」，用別人的證件、人頭入駐不在防線內（ADR 後果）。處分建立之後才由被處分帳號新增的申請不在快照裡；被處分的帳號開不了新店，既有申請的核准要求帳號沒有停權，所以不會被核准。核准與「另一個帳號的處分同時寫入」不需要額外的鎖：處分在核准讀取之後才 commit，結果等於「先核准、後處分」，是合法的序列順序，之後的核准都會看到快照。快照從防詐保存表 `account_identity_hashes` 取（2026-10-30 起，取代「只能取到處分當下還沒清理的 KYC」的缺口）：舊 stint 關閉滿 184 天（第二段清理）之後才被處分，它用過的身分仍在快照裡；缺口縮到關店滿 5 年之後才被處分的舊 stint。代價是 blind index 多保存 5 年（沒有明文，條款與告知事項寫明目的與期間，資料最小化的取捨記在 ADR 的修訂）。重新評估的條件：5 年的期限改動（法源核對後）、要開始擋借證件、人頭入駐，或關聯帳號的反查要涵蓋已清理的 stint 時。

- **保留的自由文字**：管理員的自由文字理由（措施的 `statement` 與內部註記 `governance_notes`、後台刪帳號的 `request_attempts.reason`）是稽核文字，可能夾帶賣家的個資，保留，個資清理不動它們。登入檢舉人的 `reporter_buyer_id` 不隨買家刪除清掉：它是指向買家墓碑列的擬名鍵，買家的個資由 buyer 自己的刪除流程清除，清掉它會讓檢舉人無法查自己的檢舉、也讓去重失效。通報與補充的描述是自由文字，可能含個資，保留：它們是通報的實質內容，後續調查需要。重新評估的條件：隱私政策定稿時，或 notification 與資料保存期限搬進單體時。

- **詢問沒有賣家端**：回覆只由管理員記下系統外收到的內容（`reply_channel` 只有 `PHONE`、`EMAIL`、`MESSAGING`、`OTHER`），賣家看不到也不能回覆。解除條件：賣家中心的詢問回覆（改成多則回覆時才拆表，觸發是賣家要能補交）與 notification 搬進單體。

- **解除請求不能撤回，也不能由申覆取代**：待處理期間賣家只能等裁定。解除條件：第一個要求撤回的實際案例，或上線後解除請求裁定的中位數超過 7 天（`MEASURE_LIFT_REQUEST` 的期限）。
