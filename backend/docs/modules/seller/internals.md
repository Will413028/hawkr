# seller 模組行為規格：交易與鎖順序、儲存代碼、pub_* 語意、已知限制

模組規格索引：`backend/docs/modules/seller.md`。各節沿用原 `§N` 編號。

## 18. 交易邊界與鎖順序

- 店家 stint 換新一律插入新列、不在同列重發，與買家對稱（ADR `docs/adr/2026-07-11-identity-store-stint-symmetry.md`）。
- 單一店家的業務寫入（`stint.Lock`，`LockStore`）鎖 `FOR NO KEY UPDATE`，與其他模組守門的 `FOR KEY SHARE` 不互斥；它搭配的更新不改 `stores` 的唯一鍵欄位（`store_id`、`store_code`、`account_id`、`current_closed_at`），改 `current_closed_at` 的關店與恢復營業走 `LockAccountStores`（`FOR UPDATE`），`RetireDueStores` 也是 `FOR UPDATE`（`TestOwnerGuardDoesNotBlockBusinessWritesOnTheSameStore`）。
- 其他模組的店家寫入守門 `LockNotRetired`（`LockStoreKeyShare`，`FOR KEY SHARE`）只與 `FOR UPDATE`（`RetireDueStores`、`LockAccountStores`）互斥；呼叫方先鎖買家列（`buyer.LockNotClosed`）再鎖店家列，之後才是自己模組的列。
- 鎖順序：identity 帳號列先於店家列，店家列是帳號全部的 stint（依 `store_id`，`LockAccountStores`；所有關店路徑都鎖它，不先鎖目前的 stint 再寫措施（會與措施寫入的升序鎖互鎖）），再來是通報列（多筆依 id 升序）、案件列（多筆依 id 升序）、詢問列、措施列（發詢問、記下回覆與撤回：店家列 → 案件列 → 詢問列；決定與移動造成的 `NO_REPORTS` 關閉在鎖案件之後以一個 UPDATE 撤回還沒結束的詢問，同時鎖住它）。分案、移動、決定與建立措施都先鎖店家列：同一家店、同一個類別的開案由它串行（`cases_one_open` 只是保底，撞到時是 invalid_argument，不是 23505）；決定在店家列之後先讀成員、鎖成員通報、最後鎖案件；補充只鎖原通報列（不鎖案件、不改案件的版本）；建立措施的來源通報（`measure.lockSourceReports`）在店家列之後依 id 升序鎖，連到案件（`source_case_id`）時不鎖案件：關閉案件的指令都先鎖同一組店家列。`TestConcurrentTriageOfTheSameStoreAndCategoryOpensExactlyOneCase`、`TestDecideAndAConcurrentTriageNeverLeaveAnUnresolvedMemberInAClosedCase`、`TestDecideAndMoveNeverDeadlockWithASupplementToTheSameReport`、`TestTriageAndDecideNeverDeadlockWithCreatingMeasures`（壓力測試，各 200 輪）。開店、`CloseCurrent` 與終止合作的關店自己先鎖帳號；`BeginDeletion`／`CloseForDeletion` 只由 `accountdeletion` 在已鎖住帳號列的 transaction 內呼叫，本模組不再鎖帳號。跨帳號的寫入（建立關聯終止、撤銷有關聯終止的來源）一律依 `account_id` 升序先鎖 identity 帳號列再鎖各帳號的 stint；撤銷在鎖之前預讀要碰的帳號、鎖住之後重讀，範圍變了（剛好有新的關聯終止）整個 transaction 重來（`retryScope`）。
  - 賣家對終止合作措施的申覆（`measure.lockForRequest`）同一套：不加鎖預讀以它為來源的關聯終止所在的帳號，與來源帳號依 `account_id` 升序鎖（`stint.LockAccounts`），鎖措施列之後重讀，範圍變了回 `errScopeChanged` 由 `retryScope` 重來，因為個資清理的 legal hold 含「關聯終止的來源有待處理的申覆」，被關聯帳號的清理要和這筆申覆競爭同一組店家列（`TestLinkedSourceAppealBlocksThePurgeOfTheLinkedAccount`）。`TestConcurrentSourceRevokeAndLinkedCreateNeverDeadlock`、`TestConcurrentMeasureCreationAndCloseOnAnAccountWithTwoStintsNeverDeadlock`（壓力測試，各 200 次）。主管機關來函的登記、完成與延長保存先依 `account_id` 升序鎖被指名帳號的店家列（`stint.LockAccounts`），再鎖來函列，讓寫入保存條件的一方和個資清理在同一組店家列上競爭；登記時鎖住之後把已清理的店家記進 `authority_order_prepurged_stores`，涵蓋狀態 `PURGED_BEFORE_REGISTRATION` 只看這份快照，不比較清理與登記的時鐘（多實例時鐘有差）；來函對象的位置連續由 `prev_position` 外鍵保證。

- 全域鎖順序見單體規則 4 與 `platform/lockorder` 的 `Modules`（每一次鎖列都適用，不在這裡重抄）。payment 在 seller 之下：payment 的同步 transaction 先鎖帳戶列，再經 `PayoutAccountChanged` 讓 seller 鎖副本列（`payout_capabilities`）；seller 的核准與個資清理在鎖住 seller 的列之後只對 payment 做 `INSERT … ON CONFLICT DO NOTHING` 與排 job，不等 payment 的既有列。本模組在 seller 內的順序是上面的第一條（店家與 stint 列 → 通報 → 案件 → 詢問 → 措施）。seller 在 transaction 內發出的事件，其同 transaction 訂閱者（例如 social 的 `OnMeasureCreated`）在 seller 的列之後鎖自己的列，所以措施建立與撤銷總是先 seller 後 social。

- 事件與快取失效都在寫入的 transaction 內：handler 失敗或 job 排入失敗，整筆回滾。進入等待刪除只在真的從 ACTIVE 轉移時發一次 `StorePendingDeletion`（`TestDeletionParticipantIdempotency`）。

- 本模組的事件由 `internal/legacy/sellerrelay`（`internal/app` 的 `subscribeSellerRelay`，serve 與 worker 都訂閱）轉成 RabbitMQ 訊息給 Java 與晚搬的 Go：`seller.deleted`（由 `StoreRetired`，關店 30 天後的退場時；`StoreClosed` 與 `StoreReopened` 不轉送：關店可逆，曝光與停權的變化各有事件）、`seller.suspended`、`seller.unsuspended`。可曝光變化不再轉送（B4-6d 刪除 `StoreExposureChanged` 與 relay 的 `seller.exposure.changed`；單體內的消費者直接讀 `seller.pub_exposable_stores(at)`，Java product-service 隨 B4 刪除）。不轉送的事件（`StoreOpened`、`StoreClosed`、`StoreReopened`、`StorePendingDeletion`、`KYCSubmitted`、`KYCApproved`、`KYCRejected`、`KYCCancelled`）與原因在 sellerrelay 的套件說明。治理事件（`ReportReceived`、`ReportResolved`（每筆通報有了結果發一次：個別設定、案件結案帶入都算）、`MeasureCreated`、`MeasureRevised`、`MeasureEnded`、`MeasureRevoked`、`MeasureRequestSubmitted`、`MeasureRequestDecided`、`MeasureRequestClosed`）沒有轉送，賣家、檢舉人與 admin 都以拉取的方式看到結果。

- 同 transaction 發布 lifecycle、profile、治理、KYC 與商家名單的事件，排入 website 的快取失效。商家名單的事件（原本給 agent 模組清理邀請；該模組已隨 A9-D1 刪除，目前沒有訂閱者）：`ProspectArchived{ProspectID}`（只在進行中變成封存時發；已封存的不發）、`ProspectMerged{SourceProspectID, TargetProspectID}`（輸家封存並指向贏家；輸家的封存只由這個事件表達，不另發 `ProspectArchived`）；還原不發事件。`TestArchiveProspectPublishesInTheTransactionOnlyOnTheTransition`、`TestMergeProspectsPublishesOnlyProspectMerged` 與兩個事件失敗回滾的測試驗證。

- 治理事件的發出時機：`ReportReceived`——每次送出：新的通報、補充（帶 `SupplementID`）；`ReportResolved`——通報有了結果，每筆一次（個別設定、不開案件直接設定、案件結案帶入都算）；`MeasureCreated`——建立措施；`MeasureRevised`——賣家看得到的內容（理由、結束時間）實際改變（結束時間改為現在不算，那是 `MeasureEnded`）；`MeasureEnded`——admin 結束 RISK 措施、接受解除請求，或店家關閉而結束預告終止（作者是系統），自然到期不發；`MeasureRevoked`——admin 撤銷、接受申覆或連帶撤銷，效果的解除另由 `StoreUnsuspended` 表示；`MeasureRequestSubmitted`——賣家提出申覆或解除請求（帶 `Kind`）；`MeasureRequestDecided`——admin 裁定（帶 `Kind`、`Outcome`），接受申覆同時發 `MeasureRevoked`，接受解除請求同時發 `MeasureEnded`；`MeasureRequestClosed`——待處理請求由平台結案（`Cause`：`REVOKED` 或 `ENDED`）；`StoreSuspended`／`StoreUnsuspended`——帳號從未停權變停權、恢復（以停權期間為單位）。事件不帶原檢舉人的聯絡方式。

## 20. 儲存的代碼與 CHECK

- 儲存的代碼是 UPPER_SNAKE 加 CHECK，DB 的值集合等於 Go 的 `Values()`：`TestChecksMatchGo`；其餘 CHECK 由 `TestSchemaConstraints`、`TestMeasureSchemaConstraints`、`TestReportSchemaConstraints` 驗證。

## 21. 發布的讀取介面（pub_*）語意

- 形狀宣告在 `db/pub.sql`（依賴表允許的上層模組的 sqlc 讀它，`internal/arch` 的 `TestSQLCReadsOnlyItsOwnSchemaAndAllowedPubContracts` 擋住讀內部表），定義在 `db/objects.sql` 與手寫的 migration，`internal/app` 的 `TestPubContractsMatchMigrations` 比對兩者（欄位、型別、參數與回傳，雙向；函式的寫法由 `TestSchemaFileMatchesMigrations` 檢查）。`pub.sql` 裡宣告成表的 `pub_exposable_store` 只是函式回傳列的形狀，消費端的 query 不得直接參照它，只能呼叫函式（同一個 arch 測試；pgx 手寫的 SQL 字串不在檢查範圍，現在單體的正式程式碼裡沒有 seller 表的手寫 SQL）。改 `pub_*` 的形狀等於改契約：同一次變更內更新 `pub.sql` 與所有消費端；底層欄位改型別或刪除時在同一份 migration 內 drop 再建。

- `seller.pub_exposable_stores(at timestamptz) RETURNS SETOF seller.pub_exposable_store (store_id bigint)`：`at` 這一刻可以公開曝光的店家，曝光規則唯一的家（ADR `2026-09-24-go-modular-monolith` 文末修訂的曝光規則段）。`at` 由呼叫方以請求的 clock 傳入，不用 `now()`；函式會被內聯（沒有 Function Scan），join 時每家店對 measures 的讀取是以帳號為鍵的索引探測。上層用法：`EXISTS (SELECT 1 FROM seller.pub_exposable_stores(sqlc.arg(now)::timestamptz) e WHERE e.store_id = p.store_id)`。`store_exposures`、`StoreExposureChanged` 與 15 分鐘對帳只為行程外的 legacy 消費者保留，消費者搬進單體後刪除。

- `seller.pub_content_takedowns() RETURNS SETOF seller.pub_content_takedown (measure_id, content_kind, content_id)`：此刻生效中（未撤銷）的內容下架措施的對象，一列一個（措施，內容）；同一則內容同時至多一個生效中的下架措施（唯一索引 `measure_contents_one_enforced`），所以一則內容至多一列；不收 `at`，因為下架建立即生效、沒有結束時間。給 social 每日對帳核對自己的複本，social 的讀取不 join 它（規格 `social.md` §4）。部分索引 `measures_active_takedown` 服務它。`TestPubContentTakedownsListsOnlyActiveTakedownTargets` 鎖住它。
- `seller.pub_lock_content_takedowns(p_measure_id uuid) RETURNS SETOF seller.pub_content_takedown`（VOLATILE）：一個措施此刻生效中的內容下架對象，同時對措施列與對象列 `FOR SHARE`（帶鎖的 SELECT 不能在 STABLE 函式裡）。撤銷措施的 UPDATE 寫 `measures.status` 與經複合外鍵同步的 `measure_contents.measure_status`，所以撤銷尚未提交時呼叫方等它、提交後在 READ COMMITTED 下重新評估而不回傳已撤銷的列；鎖持有到呼叫方的 transaction 結束，之後才開始的撤銷等呼叫方。給 social 每日對帳補漏在寫複本之前序列化撤銷（`social.md` §4）；呼叫方要在鎖自己模組的列之前呼叫它（seller 先於 social）。migration 手寫（`20261119130000_seller_pub_lock_content_takedowns.sql`）。`TestReconcileInsertWaitsForAnUncommittedRevokeAndWritesNothing`（social）鎖住它。

- `seller.pub_retired_stores() RETURNS SETOF seller.pub_retired_store (store_id bigint)`：已退場（`retired_at` 不為空：第一段清理完成、`StoreRetired` 已發）的店家，不含只是 CLOSED、還可以恢復營業的店；退場不可逆，列永久保留，沒有時間參數。給 im、crm 的讀取過濾；函式會被內聯（沒有 Function Scan）。守門：`TestRetiredStoresAndLockNotRetired`、`TestPubRetiredStoresIsInlined`。
- `LockNotRetired(ctx, storeID)` 是對應的寫入守門：在呼叫方的 transaction 內以 `FOR KEY SHARE`（`LockStoreKeyShare`）確認店家尚未退場，營運中、關店、等待刪除都放行，已退場與不存在回 NotFound，沒有 transaction 時回錯誤。不重用 `stint.Lock`（`FOR NO KEY UPDATE`，對 CLOSED 回 NotFound，語意是「寫入需要店家營運中」）。第一段清理的 `RetireDueStores` 是 `FOR UPDATE SKIP LOCKED`，正被守門鎖住的店這一輪被跳過、下一輪再退場（`TestLockNotRetiredSkipsTheStoreInRetireBatch`）。
- `LockOpen(ctx, storeID)`：procurement 接受報價的寫入守門。在呼叫方的 transaction 內以 `FOR SHARE`（`LockStoreShared`）鎖店家列，再確認店家此刻營業中（與店卡 OPEN 同一判定），否則回 FAILED_PRECONDITION；沒有 transaction 時回錯誤。用 `FOR SHARE` 是要擋住 `FOR NO KEY UPDATE` 的店家資料寫入（`LockNotRetired` 的 `FOR KEY SHARE` 擋不住）。

- `seller.pub_review_items(at timestamptz) RETURNS SETOF seller.pub_review_item (kind, item_id, 對象的鍵, store_id, store_name, start_at, due_at)`：`at` 這一刻營運要處理的全部待辦（10 種，都有期限），是 10 支 `review_<種類>(at)` 的 `UNION ALL`，成員、開始與期限的規則只在那些函式。`reviewqueue` 模組讀它排序分頁（`due_at, start_at, kind, item_id` 的 keyset），沒有排序保證；`at` 由呼叫方傳入。`TestPubReviewItemsIsTheUnionOfTheReviewFunctions` 鎖住它等於逐支函式的集合。

- 10 種待辦各有營運期限（日曆時間，讀取時推導、不另存，規則只在 `seller.review_<種類>(at)`，Go 不寫時長；催辦靠 admin UI 強調與排班輪詢，不推播）：`REPORT_TRIAGE` 待分案（建立起，檢舉人選 `FOOD_SAFETY` 4 小時，其他 72 小時）；`CASE_DECISION` 待決定（從可以決定起算；依案件嚴重度 `CRITICAL` 24 小時、`HIGH` 72 小時、`MEDIUM` 168 小時、`LOW` 336 小時）；`CASE_INQUIRY_OVERDUE` 詢問逾期（賣家期限 `due_at` 起 24 小時）；`AUTHORITY_ORDER` 來函（登記的 `due_at`）；`AUTHORITY_TARGET_NOTICE` 告知被指名者（暫不告知的確認日期起 72 小時）；`MEASURE_APPEAL`、`MEASURE_LIFT_REQUEST`（提出起 168 小時；解除請求僅限措施仍生效中）；`MEASURE_REVIEW` 複審（`review_by` 前 24 小時進入，期限是 `review_by`）；`KYC_APPLICATION` 商家認證（送出、最近一次恢復營業、最近一次停權結束三者最晚者起 168 小時；店家不是營運中或帳號停權時暫停）；`SHARED_BANK_ACCOUNT` 共用銀行帳號（處分在 `effective_measures(at)`，別的帳號在處分建立之後才同步同一個 fingerprint，命中的帳號自己沒有生效中的處分、這一對沒有「已檢視」；開始是這一對最早一筆符合條件的 fingerprint 寫入時間，期限 168 小時；命中的定義與處分頁的關聯帳號共用 `seller.measure_identity_hits`，一對一列，多把金鑰不重複，只列出、不自動處分；處置存在 `measure_linked_reviews`，由 `MarkLinkedAccountReviewed` 寫入，冪等；已知限制：處分建立之後，受處分帳號自己新同步的 fingerprint 不進快照，比不到）。時長是起始值，依營運數據校準。

## 23. 已知限制

每條寫現況與解除條件；搜尋沒有索引的觸發條件在 `CARRYOVER.md` 的觸發條件表。

- **數字 ID**：`store_id` 與停權期間的 `period_id` 是 IDENTITY（BIGINT），因為 Java 的消費者（coupon-service 的 `SellerSuspendedConsumer`、`SellerUnsuspendedConsumer`）仍以 BIGINT 存（product 的停權快照以 `period_id` 為 scope，Java 稱它 suspensionId）。最後一個數字 ID 的消費者改寫時，依 row-identity ADR 換 UUID。通報、認定、措施、請求、KYC 申請與審核、稽核列的 ID 是應用層產生的 UUIDv7，沒有 Java 的消費者。

- **未結訂單檢查的時間窗**：`Orders` port（§11）在 transaction 外問 ordering 的現況（實作是 `ordering.Reader`），與之後鎖帳號、關店之間仍可能有新訂單成立。解除條件：以 ordering 的判斷在同一個 transaction 內檢查（`CARRYOVER.md`「7c 審查後的結論」）。


- **治理事件沒有訂閱者**：§18 的治理事件還沒有 notification 的訂閱與送達紀錄。解除條件：notification 與資料保存期限搬進單體。

- **KYC 加密金鑰輪替沒有遷移 job**：HMAC 金鑰輪替有 `RehashKYCIdentities`（§13），加密金鑰輪替則要解密後重寫，這支 job 還沒有。解除條件：第一次輪替加密金鑰之前要先有它（沒有資料之前不做）。

- **身分比對的防線邊界**：只擋「同一個身分」，用別人的證件、人頭入駐不在防線內（ADR 後果）。處分建立之後才由被處分帳號新增的申請不在快照裡；被處分的帳號開不了新店，既有申請的核准要求帳號沒有停權，所以不會被核准。核准與「另一個帳號的處分同時寫入」不需要額外的鎖：處分在核准讀取之後才 commit，結果等於「先核准、後處分」，是合法的序列順序，之後的核准都會看到快照。快照從防詐保存表 `account_identity_hashes` 取（2026-10-30 起，取代「只能取到處分當下還沒清理的 KYC」的缺口）：舊 stint 關閉滿 184 天（第二段清理）之後才被處分，它用過的身分仍在快照裡；缺口縮到關店滿 5 年之後才被處分的舊 stint。代價是 blind index 多保存 5 年（沒有明文，條款與告知事項寫明目的與期間，資料最小化的取捨記在 ADR 的修訂）。重新評估的條件：5 年的期限改動（法源核對後）、要開始擋借證件、人頭入駐，或關聯帳號的反查要涵蓋已清理的 stint 時。

- **`SubmitKYC` 的限流只在程序內**：計數在 serve 程序的記憶體內，多個 instance 各自計數。解除條件：單體跑超過一個 instance 之前，換成共用的計數（入口的 IP 限流不是它的補償）。

- **保留的自由文字**：管理員的自由文字理由（措施的 `statement_to_seller` 與內部註記 `governance_notes`、後台刪帳號的 `request_attempts.reason`）是稽核文字，可能夾帶賣家的個資，保留，個資清理不動它們。登入檢舉人的 `reporter_buyer_id` 不隨買家刪除清掉：它是指向買家墓碑列的擬名鍵，買家的個資由 buyer 自己的刪除流程清除，seller 不依賴 buyer，清掉它會讓檢舉人無法查自己的檢舉、也讓去重失效。通報與補充的描述是自由文字，可能含個資，保留：它們是通報的實質內容，後續調查需要。重新評估的條件：隱私政策定稿時，或 notification 與資料保存期限搬進單體時。

- **搜尋是全表掃描**：後台店家清單的店名與電話、KYC 佇列的姓名、公司名稱與統編、商家名單的 ILIKE 搜尋都沒有索引，上線前的資料量不是問題；超過 1 萬列或 p95 超過 200 ms 時加 pg_trgm GIN（`CARRYOVER.md` 觸發條件表）。

- **詢問沒有賣家端**：回覆只由管理員記下系統外收到的內容（`reply_channel` 只有 `PHONE`、`EMAIL`、`MESSAGING`、`OTHER`），賣家看不到也不能回覆。解除條件：賣家中心的詢問回覆（改成多則回覆時才拆表，觸發是賣家要能補交）與 notification 搬進單體。

- **解除請求不能撤回，也不能由申覆取代**：待處理期間賣家只能等裁定。解除條件：第一個要求撤回的實際案例，或上線後解除請求裁定的中位數超過 7 天（`MEASURE_LIFT_REQUEST` 的期限）。
