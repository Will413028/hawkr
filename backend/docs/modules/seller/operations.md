# seller 模組行為規格：商家名單、商品瀏覽數、開發種子、運送設定檔

模組規格索引：`backend/docs/modules/seller.md`。各節沿用原 `§N` 編號。

## 15. 商家名單

- 商家名單的聯絡方式（ADR `2026-10-04-prospect-contact-points-and-matching`）：`prospect_contacts` 每列是類型（`EMAIL`、`PHONE`、`WEBSITE`、`SOCIAL`）、管理員輸入的原值、解析器 `model.ContactMatchKey` 推導的比對鍵（帶種類前綴；佔位值、共用平台的網域、短網址、貼文路徑、社群平台的裸網域都是 NULL，不參與比對）與是否主要的；Create 與 Update 整批替換（`Contacts` 在 Update 為 nil 保留、空清單清空）。某類型有聯絡方式時恰好一個主要的：同類型至多一個由 partial 唯一約束 `prospect_contacts_primary`、至少一個由 deferred 自我參照外鍵 `prospect_contacts_has_primary`，模組的 `model.NormalizeContacts` 在寫入前檢查（同類型多列必須恰好一列標主要的，只有一列時它就是主要的）。`ProspectContact` 回主要的 email，搜尋結果帶主要的網站。`TestExactlyOnePrimaryContactPerKindIsEnforcedByTheDatabase`、`TestUpdateProspectReplacesTheContactListAndKeepsOmittedFields`、`TestProspectContactReturnsThePrimaryEmail`、`TestSearchProspectsReturnsThePrimaryWebsite`、`internal/model` 的 `TestNormalizeContacts`、`TestContactMatchKey`。

- 商家名單的比對：統編是權威識別碼，在未封存（`prospects.live`：ACTIVE 與 CONVERTED）的業者之間 partial UNIQUE（`prospects_tax_id`），建立撞到回 AlreadyExists，修改與還原撞到回 FailedPrecondition，都帶 reason `PROSPECT_TAX_ID_HELD` 與 metadata `prospectIds`（持有者的 ID）；句子依操作與持有者的狀態（持有者進行中的修改說該做的是合併，已入駐的說請封存這筆，還原說不需要還原），確認不是同一家也繞不過。建立、修改（統編有改）與還原在檢查持有者之前以統編取交易級 advisory lock（`LockProspectTaxID`；統編沒有 aggregate 列可鎖），同一個統編的寫入排隊，應用層的檢查就是權威；撞到唯一約束代表程式有錯，照原樣傳回。合併搬統編不取鎖（輸家清除與贏家取得在同一個交易）。比對鍵不唯一：Create、改到聯絡方式的 Update（檢查新清單的全部比對鍵）與 Restore，與其他未封存的業者有相同比對鍵、而且 `prospect_distinct_pairs` 沒有標記時回 FailedPrecondition，reason `PROSPECT_MATCH_FOUND`、metadata `prospectIds` 是全部相符的業者（`model.NewProspectMatchFound`，模組附上，傳輸層沒有特例）；輸入的 `ConfirmedDistinct` 涵蓋全部相符的業者時才寫入，並在同一個 transaction 記下配對（較小的 ID 在前、管理員、時間，沒有相符的 ID 不記）。換圖的請求同樣在轉正之前做這些檢查。`TestSharedContactKeyNeedsConfirmationThenIsRemembered`、`TestSharedPlatformWebsitesAreNotMatchKeys`、`TestPlaceholderContactsNeverMatch`、`TestTaxIDIsUniqueAmongLiveProspects`、`TestUpdateProspectContactMatchNeedsConfirmation`、`TestArchiveNeedsTheCurrentVersionAndYieldsTaxIDAndMatching`。

- 合併：輸家與贏家都必須是 ACTIVE，兩列依 ID 順序鎖，兩邊的版本都要相符；輸家的聯絡方式併入贏家（同一個比對鍵、或同類型同一個值只留一列，贏家的主要聯絡方式不變；贏家在某類型沒有聯絡方式時，輸家那個類型的主要的成為主要的）、輸家的聯絡方式移走、輸家的「不是同一家」配對改掛贏家（變成自己對自己或重複的刪除，明確合併一對標記為不是同一家的業者就是撤銷那個標記）、分類補進贏家、已被輸家吸收的列改指贏家（`merged_into` 的鏈永遠一層）、統編只在贏家沒有時搬過去、輸家的統編一律釋放，輸家封存並記 `merged_into`（不可還原），贏家版本加一；輸家的聯絡方式之後再被建立會撞到贏家，建立前的比對也指向贏家。`TestMergeUnionsContactsAndRepointsDistinctPairs`、`TestMergeKeepsExactlyOnePrimaryPerKind`、`TestMergeTaxIDAndPathCompression` 驗證。

- 疑似重複清單是尚未處理的候選配對：ACTIVE 的業者之間名稱（忽略大小寫與前後空白）相同、或比對鍵相同（並行建立漏網的），排除已標記為不是同一家的；keyset 分頁（不是 LIMIT 501 截斷），永不自動合併；候選配對的處理方式是合併，或 `MarkProspectsDistinct`（直接標記不是同一家：不帶版本，只限兩個進行中的業者，冪等，不改寫第一次的管理員與時間；`TestMarkProspectsDistinctDismissesACandidatePair`）。`TestDuplicatesAreUnresolvedPairsBySameNameOrSharedKey` 驗證。

- 業者的寫入以 `prospects.version`（整列，文字、聯絡方式與圖片共用）做樂觀鎖：`UpdateProspect` 必帶讀到的版本，只有 ACTIVE 的業者可以改，沒有任何改變時不寫入（版本不變，過期的版本照樣衝突）；`OutreachStatus` 的 `CONVERTED` 只由轉成店家寫入，管理員不能手動設。合併（兩邊）、轉成店家、封存同樣必帶版本（etag ADR `2026-09-25-optimistic-concurrency-etag` 的判準）：沒帶回 InvalidInput，不符回 VersionConflict、什麼都不寫；版本檢查先於狀態檢查，不推斷重送：命令生效後帶舊版本再送一次一律 VersionConflict、不寫入、不發事件（`TestStaleEtagAfterArchiveMergeAndConvertConflicts`）；已經封存的業者帶目前的版本再封存，回傳目前的列、不寫入、不發事件；還原不帶版本（依據的是封存這個狀態）。`TestUpdateProspectOptimisticLock`、`TestConcurrentProspectUpdatesConflict`、`TestStaleVersionsRejectMergeConvertAndArchiveWithoutWriting` 驗證。

- 手動轉成店家（`ConvertProspect`，帶 `ExpectedVersion`）：店家必須是目前的 stint（`status <> CLOSED`），只有 ACTIVE 的業者可以轉（二次轉換、封存與被合併的回 FailedPrecondition），同一個店家只能被一個業者認領（`prospects_converted_store`，AlreadyExists）；`converted_store_id` 指向 `store_id`，`prospects_converted_check` 綁 CONVERTED、`converted_store_id`、`converted_at` 與 `outreach_status`。統編對帳以 KYC 申請的 `store_id` 為鍵、只對目前的 stint，已被其他業者認領的店家不列。`TestConvertProspectToStore`、`TestConcurrentConversionOfOneProspectSucceedsOnce`、`TestTaxIDMatchesAreKeyedByStoreID`、`TestTaxIDMatchesExcludeStoresClaimedByAnotherProspect` 驗證。

- 業者圖片：換圖在鎖住業者列的 transaction 內確認新圖（必須是公開圖片）並把被換掉的那一張 `MarkDeleted`；封存與合併把圖片欄位清成 NULL（`prospects_images_check`）並在同一個 transaction 把清掉的圖 `MarkDeleted`，封存之後的還原不會把圖帶回來。換圖併進 `UpdateProspect`（`Logo`、`Cover` 上傳 {暫存 token、選填且只收 https 的來源網址}）：在鎖住業者列的同一個版本條件 transaction 內，通過狀態、版本、驗證、統編與比對之後才確認 token（被拒絕的請求不消耗 token），一次寫文字、聯絡方式與圖片（版本只加一）。`TestProspectImagesAreConfirmedWithTheProspectAndUseVersion`、`TestProspectImageUploadValidation`、`TestRejectedProspectUpdateDoesNotConsumeTheStagedToken`、`TestProspectImageWriteLosesToAConcurrentEdit`、`TestArchiveAndMergeMarkImagesDeleted` 驗證。

- 採購候選搜尋：只看 ACTIVE（已入駐、封存、被合併的不出現），填了的條件是加權 OR、不是 AND，分類、地區、關鍵字是部分比對（使用者的 `%`、`_` 不當萬用字元，舊實作會），分類樹 ID 走子表，結果不排序（算分是 ai-service 的事），`Limit` 預設 500、上限 1000 只是安全上限。`TestSearchProspectsSemantics` 驗證。

- 範圍邊界：模組不含邀請子系統（沒有消費者）；`category`、`region` 的自由文字與分類樹 ID 並存，分類由後台 `CreateProspect`、`UpdateProspect` 的 `category_ids` 寫入，分類標註工具是 `services/ai-service/cmd/prospect-category-gen`。共用平台的排除清單（`prospectSharedHosts`）只有已知的 `linktr.ee` 與 `pinkoi.com`，新的共用平台出現時加進去。

- 合併不搬圖片（引用依 `prospect_id` 登記，沒有搬移的操作）：輸家的圖片釋放，贏家沒有圖片時要重新上傳。

## 16. 商品瀏覽數

歸屬與儲存形式（只追加的原始事件、依台北日彙總）的決策見 ADR `docs/adr/2026-09-18-product-view-stats-ownership-and-storage.md`。

- 商品瀏覽數以 `store_id` 為鍵，日以台北時間為界（`internal/platform/twtime`），期間由呼叫者給（賣家儀表板是最近 7 個完整台北日對前 7 日）；總次數、不去重（欄位名稱或顯示文案像是唯一數也不得改成去重；顯示文案由 App／Website 各自負責）；不回百分比，比較的呈現在 client。沒有商品與來源欄位（沒有讀取者）、`product_views_daily.store_id` 參照 `seller.stores`，列數隨店數乘天數成長。`TestRecordProductViewOnlyAppendsAnEvent`、`TestRollupBucketsByStoreAndTaipeiDayOfOccurrence`、`TestProductViewsBetweenCountsTaipeiDaysHalfOpen`、`TestProductViewsBetweenIsIsolatedPerStoreAndValidatesInput`、`TestViewRange`、`TestViewDayUsesTaipeiBoundaries` 驗證。

- 瀏覽事件的流程：

- 寫入：登入買家的 `RecordVisit(buyerID, productID)` 在同一個 transaction 發 `ProductViewed{EventID, OccurredAt, BuyerID, ProductID}`（沒有 StoreID，請求路徑不解析商品），`internal/app` 的 `subscribeSellerViews` 訂閱後呼叫 `IngestProductView`，只有一句 insert（以 `EventID` 為主鍵，重送不會多一列；`OccurredAt` 由 buyer 的 clock 給）；匿名打點呼叫 `RecordProductView`（`event_id` 由 `uuid.NewV7`、時間由注入的 clock）。seller 與 buyer 互不 import。

- 彙總（`seller.product_views_rollup`，每 5 分鐘、啟動即執行、unique）：依 `occurred_at, event_id` 讀一批（100 筆）沒處理的事件；在 DB transaction 之外以 `ProductStores`（一次批次呼叫、10 秒 deadline；商品 ID 是 catalog 的 UUID，`product_view_events.product_id` 也是 UUID；internal/app 以 catalog 的 `ProductStoreIDs` 實作）解析去重後的商品；再一個 transaction：取共享 advisory lock、`FOR UPDATE SKIP LOCKED` 鎖住仍沒處理的列，一句 SQL 內標記（`store_id`、`processed_at`、`outcome`）並以事件 `occurred_at` 的台北日曆日累加 `product_views_daily`——標記與計數在同一句，不會只成功一半。一次執行最多 50 批，積壓留給下一次。port 暫時性錯誤整個 job 回 error，這批沒有事件被標記，River 重試時只計一次。商品不存在、沒有店家或店家不在 `seller.stores` 標 `UNRESOLVED`（不計入任何地方、不重試，留著除錯；`TestRollupMarksEventsOfUnknownStoresUnresolvedAndTheBatchContinues`）。

- 重算：`RebuildProductViews` 以已處理（`COUNTED`）事件儲存的 `store_id` 在一個 transaction 內先刪區間、再重建（分成兩句：同一句的 CTE 看同一份 snapshot，刪除尚未生效，重建會撞主鍵），取獨占 advisory lock，彙總 job 與清理不會插進來；起日的台北 00:00 早於 now − 7 天回 InvalidInput（更早的事件可能已清掉）。重算只涵蓋原始事件的保留期，更早的日子只剩彙總，無法重建。

- 保留：已處理且 `occurred_at` 早於 now − 7 天的事件由 `seller.product_views_purge`（每小時）刪除；沒處理的不刪。

- 驗證：`TestRollup*`、`TestRebuild*`、`TestPurgeOnlyDeletesProcessedEventsOlderThanRetention`，以及 `internal/app` 的 `TestLoggedInProductViewSucceedsWithoutProductServiceAndIsRolledUpLater`（商品服務不通時瀏覽照樣成功，port 不在請求路徑上被呼叫）。

- 匿名打點入口是 `SellerPublicService.RecordProductView`：只計訪客，有呼叫者時回成功但不寫入（登入買家由 `RecordVisit` 計，同一次瀏覽不會算兩次），不檢查商品是否存在（只有一句 insert，不存在的商品不回錯，彙總 job 解析不到店家的事件標為 `UNRESOLVED`，不計入也不重試），每個來源 IP 每分鐘 120 次（`internal/httpapi/ratelimit.go` 的 `procedureTiers`，在程序的記憶體內計數）。

- 匿名打點寫入失敗時回錯誤給 client（client 對打點 fire-and-forget、靜默忽略）；打點被爬蟲觸發時計數會失真，現行防線只有每個來源 IP 的額度，沒有 bot detection。

- 儀表板的商品瀏覽區塊呼叫 `ProductViewsBetween` 本期與前一期各一次；該區塊失敗或逾時只讓區塊不設（記 warn），不變成 0，也不讓 `GetMyDashboard` 失敗。只讀每日彙總，最近一次彙總之後的瀏覽還沒計入。

- 不做：商品個別瀏覽數、去重統計、細分來源（登入／匿名、iOS／Android／Web）、即時排行。

## 19. 本機開發種子

- 本機開發的種子店家（`SeedDevStores`，`internal/devseed`，唯一的呼叫方是 `cmd/hawkr dev-seed`，由 `infra/seed-test-data.sh`（`make dev-seed` 是同一支）在 01-account.sql 之後呼叫（之前先跑 `dev-seed -check` 前提檢查），之後不需要額外的公告步驟；沒有只寫店家的對外目標）：明文 fixture（`internal/app/dev_seed.go`）是來源，固定的 `store_id`（以 `OVERRIDING SYSTEM VALUE` 寫入，IDENTITY 序號推到 9999 之後）與 `store_code`、已核准的 KYC（經 `kyc.Service.SeedApproved`，與 `SaveDraft` 同一支驗證與統編 blind index，以執行中的金鑰；種子的賣家是個人賣家，沒有身分欄位）、logo（固定的 key 與 asset ID，不經 media），都在同一個 transaction；它繞過開店、送出與審核的狀態轉移，不寫事件與審核紀錄，與 SQL 種子一樣。重跑是 idempotent 的 upsert（像 Rails 的 seeds：只擁有自己的實體，不是 `db:reset`）：原則：種子對它擁有的資料 idempotent，而且不繞過領域的副作用。只還原這兩家種子店的 fixture 資料（店家列 profile 欄位 upsert 回 fixture，版本鎖加一；KYC、通報、違規、瀏覽彙總這些只因使用而存在的子列只刪這兩家店的再重寫），種子以外的店家、它們的子列與 SELLER 角色原封不動，沒有 `TRUNCATE`。有下游消費者的生命週期狀態（生效中的停權與處分、停權期間、關閉、等待刪除、刪帳申請）不是種子的資料，不悄悄還原：前提檢查發現就拒絕，要後台 API 結束或撤銷措施（`SellerGovernanceAdminService.EndMeasure`、`RevokeMeasure`）或重建本機 DB；upsert 不寫 status 與關閉欄位，只以 WHERE 保證它們還在 fixture 的狀態。profile 有變時在同一個 transaction 發 `StoreProfileChanged` 並排入快取失效（與 `profile` 寫入同一組呼叫）；刪掉的 KYC 證件與通報、申訴的佐證的 media 資產在同一個 transaction 內 `MarkDeleted`；
  - 先鎖店家列（再申請列，與模組的寫入者同一個順序）才刪子列。可曝光現算（沒有公告列）。logo 與封面是 media 的資產，upsert 不覆寫列上已有的資產（沒有 logo 才補 fixture 的假資產，固定的 UUID，不經 media；`MarkDeleted` 對不存在的資產不動作）。IDENTITY 序號只往上推（目前序號、現有最大 `store_id`、9999 取最大值）。前提檢查（`dev-seed -check`，`infra/seed-test-data.sh` 在 01 之前跑，`SeedDevStores` 內鎖住店家列之後再檢查一次；種子帳號的刪帳申請由 `accountdeletion.Reader` 在 cmd 檢查）：01 重建的帳號（9、4、2001~2099、3001~3099，`devSeedRebuiltAccounts` 與 01 的 SQL 由測試雙向對齊）若擁有種子以外的未關閉店家（已關閉的沒有 SELLER 角色，01 動不到，不擋），或種子以外的店家佔用種子的 `store_code`，或種子店家有上述的生命週期狀態，整個中止、不寫資料、不自動刪店（重建帳號會讓店家失去 SELLER 角色，有店沒角色是壞掉的不變量）：處理方式是重建本機 DB，手動測試用新帳號（`make dev-token` 不帶 `-account`，`backend-e2e-verify` skill §2）。保護與 `dev-token` 相同：要有 `DEV_AUTH_KEY_FILE`（本機的 dev 金鑰），而且不能有 Cloudflare Access 設定。
  - 驗證：`TestDevSeedWritesStoresThatTheModuleServesAsExposable`（每家種子店可曝光、`CheckKYCKeys` 通過；mutation：拿掉 logo，測試失敗）、`TestDevSeedRerunRestoresSeedStoresAndLeavesOtherStoresUntouched`（種子店停權、改過資料後回到 fixture 且可曝光，使用者的店與 SELLER 角色、media ref 列不動；mutation：刪除非種子店，測試失敗）、`TestDevSeedCheckRefusesRebuiltAccountsThatOwnOtherStores`、`TestDevSeedCheckAllowsAClosedStoreOfARebuiltAccount`、`TestDevSeedRefusesLifecycleStateItWouldHaveToRevert`（mutation：拿掉停權的檢查，測試失敗）、`TestDevSeedRevalidatesTheStoreWhenItRestoresTheProfile`（mutation：不排 revalidate，測試失敗）、`TestDevSeedRetiresTheAssetsOfTheEvidenceItDeletes`、`TestDevSeedLogoNeverReusesARetiredAsset`、`TestDevSeedRebuiltAccountsMatchTheAccountSeed`、`TestEverySellerTableHasASeedDecision`、`TestDevSeedRefusesAnEnvironmentThatIsNotLocalDevelopment`。

## 24. 運送設定檔

ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`（S1–S5、S10）。運費由賣家自訂的運送設定檔、區域、寄送選項與費率決定，取代舊的每店單例 `shipping_fee_settings`。

- 資料：`store_shipping_options(option_id, store_id, name, version)`（每店的寄送選項目錄，伺服器發 `option_id`，名稱可改，店內不重複）、`shipping_profiles(profile_id, store_id, name, is_default, handling_days, version)`、`shipping_zones(zone_id, profile_id, position, name, is_rest_of_world)`、`shipping_zone_members(zone_id, region_code, administrative_area, locality)`（空字串代表該層級不限）、`shipping_rates(zone_id, option_id, kind, amount, additional_item_amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)`，主鍵 `(zone_id, option_id)`。金額存幣別最小單位整數，Money 與整數只經 `internal/platform/money`；費率幣別必須等於店家結算幣別。
- 規則（app 層驗證，違反回 `invalid_argument` 並逐欄位列出）：每店恰一個預設設定檔（店家的第一個設定檔必須是預設；把預設檔改成非預設不允許，要換預設就把另一個設為預設，舊預設在同一個交易降級並加一版）；名稱 1–50 字且同店不重複；每個設定檔至少一個、最多 50 個區域；每個區域至少一個、最多 10 個費率，同一個 `option_id` 在一個區域只出現一次，`option_id` 必須屬於同一家店（否則 `invalid_argument`，欄位 `profile.zones[i].rates[j].option_id`）；一般區域至少一個、最多 250 個成員，`locality` 要有 `administrative_area`，`region_code` 是兩個大寫字母；「其他地區」區域每個設定檔最多一個且不帶成員；同一設定檔內任兩個成員不得重疊（國家包含縣市、縣市包含鄉鎮，重複成員也算重疊）；每店最多 20 個設定檔。
- 時效：處理天數在設定檔上（1–7 個工作日，欄位 `profile.handling_days`）；運送天數區間在費率上（1–90 且最短不大於最長）。
- 寄送選項（ADR S10）：每店至少一個、最多 10 個；新店開店時在同一個交易自動建立「標準運費」（`zh-TW`「標準運費」、`en` 為 Standard shipping，取建立請求的語系），既有店由 migration 補一個。名稱 1–50 字、前後不得有空白、店內不重複（`already_exists`）。改名只改名稱，`option_id` 與費率不動。刪除：需帶 etag；最後一個選項不能刪（`failed_precondition`）；刪除會一併移除各區域的這個費率，若有區域只提供這個選項則整筆拒絕（`failed_precondition`），使用過它的設定檔各加一版；`zone_count` 是使用它的區域數。
- 費率（每個區域對每個選項至多一個）：`kind` 是 `FLAT`（每個設定檔每次報價一次運費 `amount`）或 `PER_ITEM`（第一件 `amount`，每多一件加 `additional_item_amount`；`FLAT` 不得設 `additional_item_amount`）。`free_shipping_threshold` 可為空，非空時大於 0 且 `amount` 大於 0（沿用「門檻 >0 且運費 >0」），金額與門檻上限 1,000,000,000 最小單位。
- 更新整組換掉：同一個交易內鎖店家列、驗證、更新設定檔列（版本加一）、刪除舊區域（成員與費率隨之刪除）後重寫。內容與目前相同時不寫入、版本不變。版本不符回 `aborted`（`VERSION_CONFLICT`）。
- 解析（`platform/shipzone.Resolve(profile, postaladdr.Address)`）：取唯一命中的成員（同一設定檔不重疊保證至多一個），未命中用「其他地區」區域，都沒有回 `failed_precondition`、reason `DESTINATION_NOT_SERVED`。平台範本（`TW_OFFSHORE_ISLANDS`：澎湖、金門、連江三縣與綠島、蘭嶼、琉球三鄉）是 `shipzone` 的資料檔，只是預填資料，測試斷言每個代碼存在於 twaddr。
- 計價：`QuoteStoreShippingFee(ctx, storeID, lines []{ProductID, ShippingProfileID, Quantity, Subtotal}, dest)`。呼叫端帶每行的商品設定檔（`ShippingProfileID` 空代表用店家預設檔；商品所屬設定檔是 catalog 的資料，seller 不讀 catalog）；各設定檔依行分組（件數與小計各自相加）、分別解析目的地，在命中的區域內對每個選項計價（免運門檻是該選項費率自己的門檻，以該設定檔的商品小計比較；一個選項免運不影響其他選項）。同店各設定檔依 `option_id` 合併：只列每個設定檔在命中區域都提供的選項，運費逐設定檔計價後相加；沒有任何共同選項時合成一個選項，handle 是保留字 `combined`（賣家的選項 handle 一律是十進位 `option_id`，不會相撞），名稱取文案目錄的「標準運費」，運費是各設定檔最便宜選項的加總（同價取較早建立的選項）。回傳 `Options`（依選項建立順序；每個帶 handle、名稱、運費與各設定檔的明細：運費、免運差額、命中區域含是否「其他地區」、實際採用的選項、該費率的運送天數、設定檔處理天數與設定檔版本）、整張報價的處理天數（各設定檔取最大值）與幣別。報價不含買家的選擇，由呼叫端（cart、ordering）依 handle 挑選。店家沒有預設設定檔回 `failed_precondition`＋`SHIPPING_FEE_NOT_CONFIGURED`；行指到別家店的設定檔回 `not_found`；任一設定檔不涵蓋目的地整筆回 `DESTINATION_NOT_SERVED`。小計不得為負、件數至少 1。

| Go 介面或 RPC | 能力 | 行為 |
|---|---|---|
| `QuoteShippingRate(locale, rate, quantity, subtotal)` | 純函式 | 單一費率的運費與免運差額：小計大於或等於門檻回運費 0、差額 0；低於門檻回運費與門檻差額；沒有門檻差額不設 |
| `QuoteStoreShippingFee(ctx, storeID, lines, dest)` | 模組內讀取 | 見上。供 cart 預覽與 ordering 結帳呼叫，不開報價 RPC |
| `ShippingFeeConfigured(ctx, storeID)` | 模組內讀取 | 店家是否有預設設定檔，供 catalog 上架檢查與開通任務；不參與 `MissingExposure` 或店家公開上架規則 |
| `ShippingProfileInStore(ctx, storeID, profileID)` | 模組內讀取 | 設定檔是否屬於該店，供 catalog 寫商品時驗證 |
| `ListMyShippingOptions` | `CAP_ACCOUNT_SELF_READ` | 店家的寄送選項，依建立順序；帶 `etag` 與 `zone_count`；停權店家可讀 |
| `CreateMyShippingOption` | `CAP_STOREFRONT_WRITE` | 建立選項（只有名稱），`option_id` 由伺服器產生；同名回 `already_exists`，名稱不合法回 `invalid_argument`，已有 10 個回 `failed_precondition`；停權與等待刪除同設定檔 |
| `UpdateMyShippingOption` | `CAP_STOREFRONT_WRITE` | 改名，`option_id` 與目前 etag 必填（沒帶 etag 回 `invalid_argument`，過期回 `aborted`＋`VERSION_CONFLICT`）；名稱沒變不寫入、etag 不變 |
| `DeleteMyShippingOption` | `CAP_STOREFRONT_WRITE` | 需帶 etag，規則見上 |
| `ListMyShippingProfiles` | `CAP_ACCOUNT_SELF_READ` | 預設檔在前；每筆帶區域、成員、費率（`google.type.Money`）與使用中的商品數（`product_count`，預設檔的數字只算明確指定它的商品）；停權店家可讀 |
| `GetMyShippingProfile` | `CAP_ACCOUNT_SELF_READ` | 讀一個設定檔，別家店的 ID 回 `not_found` |
| `CreateMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 建立設定檔，不帶 etag；`profile_id` 由伺服器產生。同名回 `already_exists`。金額幣別不一致、小數超過幣別最小單位回 `invalid_argument`；欄位錯誤以 `profile.zones[i]...` 路徑列在 BadRequest。停權與等待刪除不能寫入 |
| `UpdateMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 整組覆寫，`profile_id` 與目前 etag 必填（沒帶 etag 回 `invalid_argument`，過期回 `aborted`＋`VERSION_CONFLICT`）；其餘規則同建立 |
| `DeleteMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 需帶 etag；預設檔不能刪（`failed_precondition`）；同一個交易內發出 `ShippingProfileDeleted{StoreID, ProfileID}`（`events.PublishRequired`，訂閱者名稱 `catalog.shipping_profile_deleted`，沒有接線就整筆失敗），catalog 的訂閱者在同一個交易內把使用它的商品改為未指定（用預設）；刪除先鎖設定檔列，所以會等正在檢查該設定檔的商品存檔提交之後才執行 |
| `ListShippingZoneTemplates` | `CAP_ACCOUNT_SELF_READ` | 平台範本（key 與成員），不帶顯示名稱；`enabled_region_codes` 是運送區目的地的可選國家（`postaladdr.EnabledRegions()`），client 不另寫清單 |

`SHIPPING_FEE` 是 `GetMyOnboarding` 與 `GetStoreOnboarding` 共用任務清單中的伺服器推導任務：有預設設定檔時是 `COMPLETED`，沒有時是 `ACTION_REQUIRED`，下一步為 `EDIT_SHIPPING_FEE`。這個任務不改變 `complete`、`ONBOARDING_COMPLETE` 或 `onboarding_complete` view；也不加入 `MissingExposure`。預設運送設定檔是商品上架檢查的資料來源，不能因尚未建立而改變店家公開狀態。
