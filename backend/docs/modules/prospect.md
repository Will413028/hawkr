# prospect 模組行為規格：潛在賣家名單

本文是單體 `prospect` 模組行為的唯一來源：站外業者的 BD 名單（建立、比對、更新、封存、合併、轉成店家、統編對帳、圖片）。後台 Connect 方法是 `SellerProspectAdminService`（`internal/httpapi/seller` 的 `Prospects`，12 支），授權是 `adminperm` 的 `seller.prospects.*`、`seller.prospect_duplicates.list`、`seller.prospect_tax_id_matches.list`、`seller.prospect_distinct_pairs.create`；聯絡方式撞到其他業者時模組回 `PROSPECT_MATCH_FOUND`（metadata `prospectIds`），`confirmed_distinct_prospect_ids` 在 Create、Update、Restore 的請求上。模組不發事件、沒有背景 job。

## 資料

schema `prospect`：`prospects`（`prospect_id` 是 IDENTITY；稽核欄是 `created_by_admin_id`、`updated_by_admin_id`）、`prospect_contacts`（聯絡方式）、`prospect_distinct_pairs`（標記為不是同一家的配對）、`prospect_categories`（分類樹 ID）。

## 行為

- 商家名單的聯絡方式（ADR `2026-10-04-prospect-contact-points-and-matching`）：`prospect_contacts` 每列是類型（`EMAIL`、`PHONE`、`WEBSITE`、`SOCIAL`）、管理員輸入的原值、解析器 `model.ContactMatchKey` 推導的比對鍵（帶種類前綴；佔位值、共用平台的網域、短網址、貼文路徑、社群平台的裸網域都是 NULL，不參與比對）與是否主要的；Create 與 Update 整批替換（`Contacts` 在 Update 為 nil 保留、空清單清空）。某類型有聯絡方式時恰好一個主要的：同類型至多一個由 partial 唯一約束 `prospect_contacts_primary`、至少一個由 deferred 自我參照外鍵 `prospect_contacts_has_primary`，模組的 `model.NormalizeContacts` 在寫入前檢查（同類型多列必須恰好一列標主要的，只有一列時它就是主要的）。`TestExactlyOnePrimaryContactPerKindIsEnforcedByTheDatabase`、`TestUpdateProspectReplacesTheContactListAndKeepsOmittedFields`、`TestProspectReturnsTheMarkedPrimaryContactAsEntered`、`internal/model` 的 `TestNormalizeContacts`、`TestContactMatchKey`。

- 商家名單的比對：統編是權威識別碼，在未封存（`prospects.live`：ACTIVE 與 CONVERTED）的業者之間 partial UNIQUE（`prospects_tax_id`），建立撞到回 AlreadyExists，修改與還原撞到回 FailedPrecondition，都帶 reason `PROSPECT_TAX_ID_HELD` 與 metadata `prospectIds`（持有者的 ID）；句子依操作與持有者的狀態（持有者進行中的修改說該做的是合併，已入駐的說請封存這筆，還原說不需要還原），確認不是同一家也繞不過。建立、修改（統編有改）與還原在檢查持有者之前以統編取交易級 advisory lock（`LockProspectTaxID`；統編沒有 aggregate 列可鎖），同一個統編的寫入排隊，應用層的檢查就是權威；撞到唯一約束代表程式有錯，照原樣傳回。合併搬統編不取鎖（輸家清除與贏家取得在同一個交易）。比對鍵不唯一：Create、改到聯絡方式的 Update（檢查新清單的全部比對鍵）與 Restore，與其他未封存的業者有相同比對鍵、而且 `prospect_distinct_pairs` 沒有標記時回 FailedPrecondition，reason `PROSPECT_MATCH_FOUND`、metadata `prospectIds` 是全部相符的業者（`model.NewProspectMatchFound`，模組附上，傳輸層沒有特例）；輸入的 `ConfirmedDistinct` 涵蓋全部相符的業者時才寫入，並在同一個 transaction 記下配對（較小的 ID 在前、管理員、時間，沒有相符的 ID 不記）。換圖的請求同樣在轉正之前做這些檢查。`TestSharedContactKeyNeedsConfirmationThenIsRemembered`、`TestSharedPlatformWebsitesAreNotMatchKeys`、`TestPlaceholderContactsNeverMatch`、`TestTaxIDIsUniqueAmongLiveProspects`、`TestUpdateProspectContactMatchNeedsConfirmation`、`TestArchiveNeedsTheCurrentVersionAndYieldsTaxIDAndMatching`。

- 合併：輸家與贏家都必須是 ACTIVE，兩列依 ID 順序鎖，兩邊的版本都要相符；輸家的聯絡方式併入贏家（同一個比對鍵、或同類型同一個值只留一列，贏家的主要聯絡方式不變；贏家在某類型沒有聯絡方式時，輸家那個類型的主要的成為主要的）、輸家的聯絡方式移走、輸家的「不是同一家」配對改掛贏家（變成自己對自己或重複的刪除，明確合併一對標記為不是同一家的業者就是撤銷那個標記）、分類補進贏家、已被輸家吸收的列改指贏家（`merged_into` 的鏈永遠一層）、統編只在贏家沒有時搬過去、輸家的統編一律釋放，輸家封存並記 `merged_into`（不可還原），贏家版本加一；輸家的聯絡方式之後再被建立會撞到贏家，建立前的比對也指向贏家。`TestMergeUnionsContactsAndRepointsDistinctPairs`、`TestMergeKeepsExactlyOnePrimaryPerKind`、`TestMergeTaxIDAndPathCompression` 驗證。

- 疑似重複清單是尚未處理的候選配對：ACTIVE 的業者之間名稱（忽略大小寫與前後空白）相同、或比對鍵相同（並行建立漏網的），排除已標記為不是同一家的；keyset 分頁（不是 LIMIT 501 截斷），永不自動合併；候選配對的處理方式是合併，或 `MarkProspectsDistinct`（直接標記不是同一家：不帶版本，只限兩個進行中的業者，冪等，不改寫第一次的管理員與時間；`TestMarkProspectsDistinctDismissesACandidatePair`）。`TestDuplicatesAreUnresolvedPairsBySameNameOrSharedKey` 驗證。

- 業者的寫入以 `prospects.version`（整列，文字、聯絡方式與圖片共用）做樂觀鎖：`UpdateProspect` 必帶讀到的版本，只有 ACTIVE 的業者可以改，沒有任何改變時不寫入（版本不變，過期的版本照樣衝突）；`OutreachStatus` 的 `CONVERTED` 只由轉成店家寫入，管理員不能手動設。合併（兩邊）、轉成店家、封存同樣必帶版本（etag ADR `2026-09-25-optimistic-concurrency-etag` 的判準）：沒帶回 InvalidInput，不符回 VersionConflict、什麼都不寫；版本檢查先於狀態檢查，不推斷重送：命令生效後帶舊版本再送一次一律 VersionConflict、不寫入（`TestStaleEtagAfterArchiveMergeAndConvertConflicts`）；已經封存的業者帶目前的版本再封存，回傳目前的列、不寫入；還原不帶版本（依據的是封存這個狀態）。`TestUpdateProspectOptimisticLock`、`TestConcurrentProspectUpdatesConflict`、`TestStaleVersionsRejectMergeConvertAndArchiveWithoutWriting` 驗證。

- 手動轉成店家（`ConvertProspect`，帶 `ExpectedVersion`）：店家必須是目前的 stint（`status <> CLOSED`，`seller.CurrentStoreExists`；不存在或已關閉回 NotFound），只有 ACTIVE 的業者可以轉（二次轉換、封存與被合併的回 FailedPrecondition），同一個店家只能被一個業者認領（`prospects_converted_store`，AlreadyExists）；`converted_store_id` 記 `store_id`（沒有跨 schema 外鍵，寫入前檢查），`prospects_converted_check` 綁 CONVERTED、`converted_store_id`、`converted_at` 與 `outreach_status`。`TestConvertProspectToStore`、`TestConcurrentConversionOfOneProspectSucceedsOnce` 驗證。

- 統編對帳：以 (業者, 店家) 排序分頁，只看 ACTIVE 且有統編的業者；`prospect` 一批 500 筆取自己的名單，向 `seller.TaxIDStores` 問這一批統編的未關閉店家（公司名稱與狀態取該店符合該統編的申請中最新一筆），排除已被任何業者認領的店家。湊滿一頁就回傳；一次請求最多掃 5,000 筆業者，到上限時回傳已找到的列（可能是空的）與續查游標。整次讀取在同一個快照內。`TestTaxIDMatchesAreKeyedByStoreID`、`TestTaxIDMatchesExcludeStoresClaimedByAnotherProspect`、`TestTaxIDMatchesPageAcrossBatchesAndTheScanLimit` 驗證。

- 業者圖片：換圖在鎖住業者列的 transaction 內確認新圖（必須是公開圖片）並把被換掉的那一張 `MarkDeleted`；封存與合併把圖片欄位清成 NULL（`prospects_images_check`）並在同一個 transaction 把清掉的圖 `MarkDeleted`，封存之後的還原不會把圖帶回來。換圖併進 `UpdateProspect`（`Logo`、`Cover` 上傳 {暫存 token、選填且只收 https 的來源網址}）：在鎖住業者列的同一個版本條件 transaction 內，通過狀態、版本、驗證、統編與比對之後才確認 token（被拒絕的請求不消耗 token），一次寫文字、聯絡方式與圖片（版本只加一）。`TestProspectImagesAreConfirmedWithTheProspectAndUseVersion`、`TestProspectImageUploadValidation`、`TestRejectedProspectUpdateDoesNotConsumeTheStagedToken`、`TestProspectImageWriteLosesToAConcurrentEdit`、`TestArchiveAndMergeMarkImagesDeleted` 驗證。

- 範圍邊界：模組不含邀請子系統（沒有消費者）；`category`、`region` 的自由文字與分類樹 ID 並存，分類由後台 `CreateProspect`、`UpdateProspect` 的 `category_ids` 寫入，共用平台的排除清單（`prospectSharedHosts`）只有已知的 `linktr.ee` 與 `pinkoi.com`，新的共用平台出現時加進去。

- 合併不搬圖片（沒有搬移圖片引用的操作）：輸家的圖片釋放，贏家沒有圖片時要重新上傳。

## 已知限制

- 名單的 ILIKE 搜尋沒有索引；超過 1 萬列或 p95 超過 200 ms 時加 pg_trgm GIN。
- 轉成店家與店家關閉之間沒有鎖：檢查之後才關閉的店家仍會被記為已轉換。
