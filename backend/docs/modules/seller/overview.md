# seller 模組行為規格：概覽、開店申請、Profile 與封鎖

模組規格索引：`backend/docs/modules/seller.md`。各節沿用原 `§N` 編號。

## 1. 範圍與公開面

店家業務身分與店家 profile 的擁有者：申請開店、profile、logo 與封面、店家封鎖、限制與停權推導、KYC、關店與清理，以及刪除帳號時的店家參與者。措施（警告、停權、終止合作、內容下架）、認定、申覆、案件詢問、主管機關來函與比對待審由 `moderation` 擁有（`backend/docs/modules/moderation.md`），`moderation` 經本模組的公開方法寫入限制與關店原因。

### 1.1 資料

- schema `seller`（表在 `db/schema.sql`，view、函式與複合型別在 `db/objects.sql`）：`store_blocks`（店家封鎖）、`stores`（一列一個 stint；`first_exposed_at` 是公開時間，永久保留；`public_updated_at` 只在公開欄位的值真的改變時前進（`PublicStore.UpdateTime` 取它，沒有時取 `created_at`，ADR `2026-12-09-public-store-update-time.md`）；`retired_at` 是退場（第一段清理）、`pii_purged_at` 是個資清理（第二段）；沒有關店欄位，關店的紀錄只在 `store_closures`）、`store_closures`（關店的唯一一份紀錄：每次關店一列，`reopened_at` 為 NULL 的是目前這一次，恢復營業補上 `reopened_at`，永久保留）、`store_closing_reasons`（進入關閉中的各來源原因）、`store_closure_reasons`（關閉時留下的原因，§11）。
  - `restrictions`（帳號受到的限制，一個來源一列；停權事件的 ID 是 `stores.suspension_id`）、`measure_identities`（停權建立時快照的身分 blind index，沒有生效中的限制就刪，以 `restriction_id` 為鍵）、`account_identity_hashes`（防詐保存的比對索引：統編與 provider 回報的銀行帳號 fingerprint 的 blind index，沒有明文，不隨個資清理刪除，來源 stint 關店滿 5 年由清理 job 刪，§13）。
  - `kyc_applications`（以 `store_id` 為鍵）、`kyc_documents`（公司補充文件，主鍵 `(application_id, position)`）、`kyc_reviews`（審核紀錄，append-only）、`kyc_review_issues`（退回的逐項問題）、`kyc_registration_checks`（公司型申請的登記資料查詢快照：一次查詢一列，結果寫入後不再改）、`kyc_document_accesses`（公司補充文件的讀取紀錄：誰、哪一張、何時，記實際送出的 asset_id，append-only，不掛授權）、`agreement_acceptances`（入駐同意紀錄）。
  - `payout_capabilities`（收款帳戶轉帳能力的閘門副本，payment 的 `PayoutAccountChanged` 寫入，§13.1）、`evidence_snapshots`（檢舉用的店家快照，§1.3）。
  - KYC 申請、審核、稽核與限制的 ID 是 UUIDv7（應用層產生）；`store_id` 是 IDENTITY（原因見 §23）。停權狀態由 `restrictions` 推導，`stores.suspension_id` 只記停權事件已發出。可曝光沒有持久化的公告列，現算自 `seller.pub_exposable_stores(at)`。圖片與證件的資產 ID 是 UUID（資產本身由 media 擁有）。

- SQL 的 view 與函式（寫在 `db/objects.sql`、手寫 migration，單體規則 6；Atlas 只讀 `schema.sql`）：`store_requirement_flags`（view，每家店與時間無關的條件一欄一個布林：`active`、`not_closing`、`onboarding_complete`、`has_store_name`、`has_logo`、`has_address`（`locality` 有值），以及閘門的兩個來源欄 `kyc_approved`（平台審核已核准）與 `transfers_active`（收款帳戶的轉帳能力副本），`onboarding_complete` 是這兩欄的 AND、給 SQL 端的消費者；`stint.WithConditions` 讀它填 `Store.Conditions`）、`effective_restrictions(at)`（「限制生效中」唯一的定義；`EffectiveRestrictions`、`EffectiveRestrictionsAll`、身分比對與 `pub_exposable_stores` 都讀它；寫成單一 SELECT，不用 UNION ALL，外層的帳號條件才推得進索引，`TestExposableStoresJoinProbesRestrictionsByAccount`）。`has_store_name` 只看 NOT NULL，「不是空白」由 `stores_store_name_check` 保證（頭尾不是 Unicode 空白，`platform/trimtext.Check`，與寫入端的 `trimtext.Trim` 同一個集合，`TestStoreNameCheckRejectsEveryUnicodeSpaceAtEitherEnd`）。

### 1.2 子領域套件

- `internal/payout` 收款帳戶（payment 模組擁有）的 `PayoutAccountChanged` 訂閱者：閘門副本、fingerprint 防詐 hash（§13.1）；`internal/onboarding` 申請開店；`internal/agreement` 入駐同意紀錄；`internal/block` 店家封鎖與買家刪除後的清除；`internal/evidence` 檢舉用的店家快照（§1.3）；`internal/profile` 讀取與 profile、logo、封面的寫入；`internal/standing` 給 `moderation` 的店家狀態與限制、終止合作關店方法；`internal/suspension` 限制的寫入（`WriteRestriction`）、停權事件標記的維護（`Recompute`）、身分快照（`RecordIdentities`）、`ActingStore`，以及到期與對帳 job；`internal/closing` 關店（查店家未結訂單的 port `Orders` 在這裡宣告）、恢復營業（`ReopenPlan`、`Reopen`）與刪帳參與者；`internal/purge` 關店後的兩段清理（每小時 River 排程：關店 30 天退場——清公開內容、釋放 logo 與封面並發 `StoreRetired`；關店 184 天清店家的註冊資料與 KYC（收款帳戶由 payment 刪除）；證件在刪除時 `MarkDeleted`）；`internal/kyc` 是 KYC 認證（草稿、送出、取消、審核、顯示全文、身分比對、證件圖片；加密與 blind index 用 `internal/platform/seal`，與 identity 共用）；`internal/exposure` 是可曝光規則的套用（`Classify`）；`internal/stint` 是共用的列鎖（`LockAccountOf`）、停權狀態的推導（`Derive`、`Load`）、型別轉換與快取失效；`internal/model` 是型別、儲存的代碼、能力、事件與輸入規則；`internal/store` 是 sqlc 生成物。鄉鎮市區代碼的表在 `platform/twaddr`。

### 1.3 公開的 Go 讀取

- 檢舉證據（呼叫端是 `moderation` 的送出檢舉）：`LockReportEvidenceTarget` 鎖店家列，`FreezeReportEvidence` 以案件 ID 凍結快照並掛 `REPORT_CASE` hold，都要呼叫端的 transaction。可凍結的是公開過（`first_exposed_at` 有值或此刻可公開曝光）且個資未清除的店家，含已關閉的；其餘回查無。`seller.evidence_snapshots` 只收公開店面欄位（店名、簡介、獎項、網站、縣市與行政區、logo 與封面的 SECURE 複本），不收電話、聯絡人、客服信箱與地址行；同一案件內容沒變不多存。`EvidenceSnapshotsByIDs` 讀取；`seller.cleanup_evidence_snapshots` 清掉沒有保存登記、店家與帳號也沒有保留列的快照。
- `CurrentStoreExists`（未關閉的店家是否存在）與 `TaxIDStores`（給一組統編，回傳未關閉店家與符合該統編的申請中最新一筆的公司名稱與狀態）：給 `prospect` 的轉換與統編對帳。
- 讀取模型：沒有獨立的讀取模型。`CurrentStore` 與 `Store` 回傳完整的 stint（含已關閉的，`Status` 標示）；對外怎麼呈現由 ADR `2026-10-03-public-store-identity-and-visibility` 決定：店面頁只給可公開曝光的店家，卡片只給曾經公開過的店家（`first_exposed_at` 有值，或此刻可公開曝光），見 §12。

- 店家與停權狀態的公開讀取：`CurrentStore(accountID)` 與 `Store(storeID)` 回傳店家與推導的停權狀態：`Store.Sanctions` 是唯一來源（帳號此刻生效中的限制，依據、風險類型、主要依據的類別，給 legacy 分類用），用 `Suspended()` 判斷；`Sanctions` 是 nil（沒有推導過）視為停權，legacy 的出口（`sellerreason.Classify`、`Of`）遇到 nil 回錯誤，`TestStoreWithoutDerivedSuspensionIsTreatedAsSuspended`、`TestUnderivedSanctionsAreRejected`。開店 `Apply` 會拒絕帳號有生效中的限制，因此透過公開操作不會建立一個繼承舊 stint 限制的新 stint。後台 `GetStore`、賣家 `GetMyStore`（`suspended`）與 legacy（停權原因碼、`seller.suspended` 的原因）都用它。

- 只為 legacy SellerService 存在的公開讀取（`internal/legacy/sellerserver` 是唯一的呼叫方；每個方法的 doc comment 寫了退場時機，呼叫方搬進單體、改呼叫 §12 的方法時刪除）：`BatchStores(ids)`（含已關閉的 stint，每個帶推導的停權，依輸入順序）、`StoresWithExposure(ids)`（同上加 `Exposable`：規則仍只有 `seller.pub_exposable_stores`，與 `exposedRows` 同一個 `classify`；固定四次查詢）、`ResolvePrincipals(ids)`（存活的 stint 的 store_id 到帳號；已關閉的不解析，舊契約的 unresolved 是「沒有存活的店家列」，舊 seller-service 關店等於軟刪除）、`StoreIDsByAccount(accountID)`（全部 stint，不鎖）、`ExposableStoreIDsByCounty(countyCodes)`（內政部 5 碼縣市代碼，每個要求的縣市都有鍵；以 `seller.pub_exposable_stores(at)` 現算可曝光的店再依縣市過濾）、`MatchCertificateHolder(storeID, holderName)`（業者名稱歸屬比對，呼叫方是 product-service 的農業認證自動核准（設計書 19 §8.5.1 是呼叫端行為）：請求 `store_id` 與 `holder_name`（原樣送出，正規化在 seller 端），回應 `matched`（公司名稱相符即 true）、`matched_field`（`COMPANY_NAME`／`NONE`，稽核只記欄位名不記值）、`has_reference`；基準只有目前 stint 上人工核准（`KYCStatusApproved`）的企業賣家申請的公司名稱（不要求收款帳戶啟用；平台不收本名，收款開通 ADR D37，個人賣家沒有基準），正規化是去除空白與全形空白、全半形、大小寫與公司型態後綴表（含農場、商行、工作室等商號用詞），不做子字串或編輯距離，規則在 `model.MatchCertHolder`；回傳只有判定與相符的欄位，名字不出模組；沒有基準時 `HasReference` 為 false，讀取失敗回錯誤，呼叫方 fail-closed）。批次最多 `MaxBatchSize` 個。
  - `TestBatchStoresIncludesClosedStintsInInputOrderWithTheDerivedSuspension`、`TestStoresWithExposureAgreesWithExposableStores`、`TestResolvePrincipalsExcludesClosedStints`、`TestStoreCarriesTheEffectiveMeasuresOfTheSameRead`、`TestClosedStintReadsItsSuspensionAndReapplyWaitsUntilItEnds`、`TestExposableStoreIDsByCountyAppliesTheExposureRule`、`TestExposableStoreIDsByCountyReadsTheAnnouncedValue`、`TestMatchCertificateHolder` 驗證。

- `MeasureLinkedAccountIDs(ctx, q, accountID)` 是給措施建立交易使用的唯讀方法，必須傳入呼叫端 transaction 的 `db.DBTX`。它以 `account_identity_hashes` 中措施 owner 當下的 KYC 雜湊，經共用的 `identity_hash_hits` 查詢取得不同帳號 ID；比對欄位、`key_id` 與 hash 規則和 `LinkedAccountHits` 共用，不讀或寫 `measure_identities`。內容下架時用它把關聯帳號快照寫入 contentmatch bank。

### 1.4 不在本模組

- 潛在賣家名單：`prospect` 模組（`backend/docs/modules/prospect.md`）。
- 後台的店家 Connect 方法（`SellerAdminService`：清單、統計、讀取、KYC 審核；停權與關店由措施產生，後台沒有直接關店的方法）：`internal/httpapi/seller` 的 `Admin`，授權由 service 名稱（管理員）。後台刪整個帳號是 `IdentityAdminService.DeleteAccount`，呼叫 `offboarding`（管理員為申請者、本模組為參與者，同一個 transaction）。
- 後台的店家回應（`ListStores`、`BatchGetStores`、`GetStore`）一律遮罩聯絡資料（`platform/redact`，與訂單收件資料同一套）：`contact_name` 只露首尾字，`contact_mobile` 與 `contact_phone` 只露末三碼（不足 9 字全遮），`address` 保留國家、縣市與行政區，清掉郵遞區號與地址行；沒有值的欄位仍是空的。`store_name`、`support_email` 與商家認證的公司登記資料不遮。
- `ListStores.query` 比對店名（部分、不分大小寫）或 `store_code`（完全相同），不比對任何聯絡資料。
- `SellerAdminService.RevealStoreContact(id, reason, case_reference)` 回聯絡人姓名、手機、電話與地址的原值，權限 `seller.store_contacts.reveal`。已關閉的店照 `GetStore` 回傳，個資清理後的欄位是空的；不存在的店回 `not_found`。讀取與後台紀錄在同一個 transaction（對象 `store`、店家 ID；`detail` 只有理由代碼與案件編號），寫不進紀錄就不回原值。理由代碼與各自的使用時機、案件編號規則見 `identity.md` §6.1。
- `SellerAdminService.BatchGetStores(ids)`（D93，AIP-231）：給後台列表以 `store_id` 批次取店家（商品、訂單等列表顯示店名）。`ids` 1 到 100 個、每個是正整數；回應是完整的後台 `Store`，依請求順序、重複的 id 只回一次，已關閉與停權的店照樣回傳；任何一個 id 找不到整批回 `NOT_FOUND`（後台看得到全部店家，沒有「從沒公開過」要藏，與公開 `BatchGetStores` 的部分結果不同）。權限 `seller.stores.batch_get`，唯讀不留稽核。模組方法 `StoresByIDs`。

- 每個 Connect 方法的能力宣告與啟動檢查：`internal/httpapi/seller`（宣告表、只掛在 `SellerAppService` 的 interceptor 呼叫 `ActingStore`）。本模組只回 `apperr` 的分類；停權的 PermissionDenied 帶 `apperr.ReasonSellerSuspended`，前置條件的 FailedPrecondition 帶 `apperr.ReasonSellerRequirementMissing`（`model.Authorize`，`TestAuthorizeDenialsCarryTheirReason`）。

- 刪除帳號的編排、未結訂單的查詢：`offboarding`。

- 粉絲數、評價統計的補資料：`internal/httpapi/seller`。

- 措施、申覆、解除請求、案件詢問與主管機關來函的方法與後台待辦在 `moderation`（`backend/docs/modules/moderation.md`）；檢舉人的方法在 `ModerationAppService`。店家的公開違規列表與店家評分不做（ADR `2026-10-18-seller-governance-consolidated`）。

- 商品瀏覽的打點與限流、儀表板的瀏覽數（計數屬 catalog，`backend/docs/modules/catalog.md` §12）：`internal/httpapi/seller`。舊的 `merchant.verification.*` 通知已停發，審核與開通的結果通知由 A8 的通知模組承接。賣家的 KYC Connect 方法（`SaveKYCDraft`、`GetMyKYC`、`SubmitKYC`、`CancelKYC`）與統編登記資料查詢（`internal/platform/gcis`）；admin 的 KYC 審核方法（`SellerAdminService` 的 `ListKYCApplications`、`GetKYCApplication`、`ApproveKYC`、`RejectKYC`，與補充文件端點 `GET /api/files/admin/seller/kyc_applications/{application_id}/documents/{position}`）：`internal/httpapi/seller` 的 `Admin` 與 `AdminDocuments`。畫面：website 與 admin。vendor portal、推薦排行：`agent`、`discovery`。

## 2. 申請開店與店家身分

- 每個帳號最多一個目前的 stint（`status` 不是 `CLOSED`）：DB `stores_current_account` partial UNIQUE；開店在 transaction 內先 `identity.LockAccount` 再檢查，所以 UNIQUE 只是保底。重新入駐建立新的 stint，帶新的 `store_id` 與 `store_code`（`store_code` 每個 stint 一個，不重用）。`TestApplyRejectsSecondStoreAndReonboardsWithNewStint` 驗證。
- 店家幣別（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S7，計畫 D17）：`stores.currency TEXT NOT NULL`，CHECK 限平台幣別表（`internal/platform/money`）內的值；開店時由賣家國別（`postaladdr.SellerRegion`，現在只收台灣賣家）經 `money.CurrencyForRegion` 決定，現在是 TWD，模組不寫死幣別；建立後不變，換幣別是之後「整店換算商品價格」的明確操作（幣別表多於一種時才做）。公開 Go API：`Store.Currency` 與 `StoreCurrency(ctx, storeID)`（讀取在呼叫方的 transaction 內）；賣家 App 的 `Store.currency_code`（OUTPUT_ONLY，字串，值是 `stores.currency`，由 `GetMyStore`、`UpdateMyStore` 等回傳店家的方法填入）讓 client 知道商品價格要用哪個幣別，商品編輯器建立商品時用它（代行的編輯器也讀這個欄位：`GetMyStore` 可由持 `STOREFRONT_READ` 的代行 session 呼叫，只回 session 的店家，其餘 `SellerAppService` 方法不可代行，見 delegation 規格）；後台的 `Store` 目前不帶這個欄位；catalog 寫入商品時以它驗證 Money 的幣別。運費金額由 `shipping` 模組保存。

- SELLER ⇔ 帳號有目前的 stint：開店時在同一個 transaction 授予，任何關閉（`CloseCurrent`、`CloseForDeletion`、終止合作的關店）在同一個 transaction 移除，恢復營業（`closing.Reopen`）在同一個 transaction 重新授予（前提：帳號存活且未被 identity 停權，與開店同一個判斷；被停權的帳號撤銷終止只撤銷紀錄、不重開）。`offboarding` 遇到有 SELLER 卻沒有店家，當成不變量被破壞。

- 開店先驗證全部輸入，任何一欄不合法就不建店、不授予角色、不發事件：`TestApplyValidatesEverythingBeforeWriting`、`TestApplyEventFailureRollsBackStoreAndRole`。

- 地址用國際地址結構 `hawkr.common.v1alpha1.PostalAddress`（ADR `2026-12-16-international-postal-address-model`，含修訂 A2–A4）：`stores` 的 `region_code`、`postal_code`、`administrative_area`、`locality`、`address_line1`、`address_line2`，`kyc_applications` 的同一組欄位加 `company_` 前綴，`kyc_registration_checks` 的同一組欄位無前綴。本階段只收台灣賣家，`region_code` 限 `TW`（DB 的 `*_region_code_check`，A2）；`TW` 的 `administrative_area` 是 twaddr 的縣市 5 碼、`locality` 是鄉鎮市區 8 碼（前 5 碼等於 `administrative_area`），`postal_code` 由伺服器依 `locality` 推導並忽略請求值。寫入端經 `model.NormalizeAddress`（`postaladdr.Normalize(…, ForSeller(), …)`，欄位路徑 `address`、`company_address`），整個地址可以不設（不設的店家沒有 `Profile.Address`）；設了就一定有 `region_code`、`administrative_area`、`locality`（三者與 `postal_code` 全有或全無，`*_address_group_check`），地址行可以是 0 到 2 行（可以只填到鄉鎮市區），有行就一定有國家。`UpdateProfileInput.Address` 與 `KYCDraftInput.CompanyAddress` 非 nil 時整個換掉，零值（空地址）是清掉。「店家地址」必填欄位（`MissingStoreFields`）要至少 1 行地址行。店家地址（`Store.address`、`ApplyStoreRequest.address`、`UpdateMyStoreRequest`）的對外語意：不設表示沒有填，可以只填到鄉鎮市區（沒有地址行）；有地址行就一定有鄉鎮市區；送出 KYC 之前要填（至少 1 行地址行），申請審核中或已核准時不能清掉（`invalid_argument`，欄位 `address`）；`update_mask` 列 `address` 時整個換成請求的地址，請求沒有 `address` 就是清掉。「沒有填」由伺服器判斷：`administrative_area`、`locality` 都是空字串，且每一行地址行去掉前後空白之後都是空，就當作沒有填（不看 `region_code` 與 `postal_code`；草稿或表單只帶預設的 `region_code: "TW"` 不算有填），店家與 KYC 公司地址的寫入路徑相同（`model.AddressOrNil`）；商工登記拆出來的地址不經這條規則。`TestAddressWithoutAreaOrLinesIsStoredAsNotFilled` 驗證。網站網址的 scheme 與主機在寫入前轉成小寫（DB 的 CHECK 區分大小寫）。文字欄位不存空字串（沒有值是 NULL）。

- 開店先鎖 identity 帳號列，再鎖買家列（`buyer.ShareLockByAccount`），再鎖帳號全部的 stint，之後才讀開店條件；新增限制用同一順序。

- 入口、gateway 與舊服務都讀本模組，店家只有一份資料。有 SELLER 卻沒有現任店家是不變量被破壞：`gatewayproxy` 回 500、`offboarding` 回 internal，不當成「沒有店家」。

- 入駐同意（ADR `2026-11-13-seller-platform-review-and-identity-matching`「入駐同意紀錄」）：現行版本與網址（站內路徑，對外由 `internal/httpapi` 以 `PUBLIC_WEB_ORIGIN` 組成絕對網址）只在 `internal/model/agreement_gen.go` 的 `CurrentAgreements`，它由 `website/scripts/generate-legal.ts` 從 `website/docs/legal/` 的正本與 manifest 產生，不得手改；改版是改正本（版本行）或 manifest 後在 `website` 跑 `pnpm gen:legal`。同意的紀錄與開店、送出 KYC 的寫入在同一個 transaction，每次同意事件一列（KYC 的列綁定那次送出的審核紀錄，由資料表的 CHECK 把關）；關店 184 天的第二段清理（`StoreRetention`，連線紀錄）把來源 IP 與 User-Agent 清成 NULL，其餘保留。

### 2.1 身分鍵與 stint 的生命週期

- `store_id`（`seller.stores` 主鍵，`BIGINT GENERATED ALWAYS AS IDENTITY`，建立後不變）是賣家歸屬的 aggregate 身分，跨服務的賣家歸屬鍵一律用它；`store_code`（`BIGINT NOT NULL`，唯一索引 `stores_store_code`，範圍 1–9999999999）是對外的店家代碼（店面網址與舊服務的店家識別）；`account_id`（非唯一，建立後不變）是登入 principal，同一個帳號可累積多個 stint。三者是不同的值，不得互相代入，也不得假設任兩者相等（包含守衛比對與測試 fixture）。`store_id` 由資料庫發號，`store_code` 由 seller 自己產生，兩者不同來源。
- `store_code` 由 `onboarding.RandomStoreCode` 產生：西元年後兩碼乘以 10^8，加上 8 位 `crypto/rand`；撞到 `stores_store_code` 時換一個再試，最多 5 次（`maxStoreCodeAttempts`），連續撞號回錯誤；撞號不使 transaction 失效（`INSERT … ON CONFLICT DO NOTHING`）。
- 開店的順序（同一個 transaction）：鎖 identity 帳號列（`LockAccount`）→ 鎖買家列（`FOR KEY SHARE`，與買家限制寫入的 `FOR UPDATE` 互斥；帳號沒有買家列是不變量被破壞，回內部錯誤、不建店，`TestOpeningFailsForAnAccountWithoutABuyer`）→ 確認沒有目前的 stint、帳號沒有生效中的停權或終止合作、帳號沒有被 identity 停權（`OpeningState.AccountSuspended`，identity 停權的帳號開店要等全部來源解除，與停權序列化；`TestOpeningWaitsForASuspensionAndThenIsRefused`）、沒有目前店家的帳號買家身分沒有受限（`buyer.AccountRestricted`；受限回 `PERMISSION_DENIED` 與 `BUYER_RESTRICTED`，訊息與開店入口的原因同一句；ADR `2026-12-27-buyer-enforcement-as-measures`；`TestARestrictedBuyerCannotOpenAStoreUntilLifted`、`TestARestrictionLeavesAnAccountThatAlreadyHasAStoreUnchanged`、`TestOpeningWaitsForARestrictionInFlightAndIsRefused`、`TestARestrictionWaitsForAnOpeningInFlight`） → 建立 stint → 授予 SELLER → 發 `StoreOpened`；帳號等待刪除時 identity 拒絕授予，整筆回滾。`Apply` 與 `CloseMyStore`（對外的關店方法，契約是 `api/hawkr/seller/v1alpha1/seller.proto`；有未結訂單回 `failed_precondition`，停權中也可以關店）都先鎖 identity 帳號列、再鎖該帳號的 stint（帳號列先於店家列），序列化同一帳號併發的開店與關店；`stores_current_account` 是最後的資料庫防線。
- `status`：`ACTIVE`、`CLOSING`（關閉中，停止接單）、`CLOSED`；停權不存在這裡，由措施在讀取時推導（§5）。轉移：`Apply` 建立 `ACTIVE`；關店（賣家自助、終止合作、帳號刪除）`ACTIVE` → `CLOSING`，原因全部解除回 `ACTIVE`，關閉時 `CLOSING` → `CLOSED`（§11）；恢復營業（終止合作撤銷或申覆成立，退場前，§11）`CLOSED` → `ACTIVE`；退場與個資清理後 row 保留。
- 索引：`stores_current_account`（`UNIQUE(account_id) WHERE status <> 'CLOSED'`，每個帳號至多一個目前的 stint，「找某人現在的店」走它）、`stores_account`（以帳號找全部的 stint）、`stores_store_code`（MerID 唯一性的防線）。
- 只有賣家走 insert-new-stint：帳號再次開店另開新列、舊列保留，新列必須鑄新 `store_code`。買家與帳號同生命週期，不重新授予。
- 店家的下游清理在 stint 退場（關店後的第一段清理）發 `StoreRetired` 時進行；關店本身（`StoreClosed`）不觸發，因為關店在退場前可逆。帳號刪除的事件只由 offboarding 發，關店時帳號仍在，不發。
- legacy 讀取 `GetCurrentStoreID(account_id)`：回帳號目前的 `store_id`，沒有目前的店回 `NotFound`（呼叫方只認 gRPC `NotFound`，不解析業務碼字串）；`ResolvePrincipals` 回 `{code, message, principals, unresolved_ids}`，只解析存活（未關閉）stint 的 `store_id` 到 `account_id`，已關閉或不存在的 id（含非正數）只出現在 `unresolved_ids`，不把 id 原樣回填；`principals` 的 value 保持 int64（純內部呼叫，不經 gateway）；批次上限 `MaxBatchSize`，呼叫方一次送整批。

## 3. 店家 profile、logo 與封面

- profile 是部分更新：nil 保留原值，空字串清成沒有值，合併後整體再驗證一次；換圖時所有不需寫入的拒絕（能力、版本、合併後的驗證）都在 staged token 轉正之前，被拒的請求不消耗 token（`TestRejectedProfileUpdateDoesNotConsumeTheStagedToken`）；店名與介紹沒有鎖，審核中與核准之後都能改（`TestStoreNameAndDescriptionStayEditableWhileSubmittedAndAfterApproval`）；完成新手引導是獨立的 `CompleteOnboarding`（只設旗標、冪等、不重新驗證其他欄位，`TestCompleteOnboardingDoesNotRevalidateStoredFields`）；合併後沒有任何改變時不寫入（版本、etag 不變，店主寫入不發事件，過期的版本照樣衝突）。`TestUpdateProfileKeepsOmittedFieldsAndClearsExplicitEmpty`、`TestUpdateProfileWithoutChangesIsANoOp` 驗證。

- 店家聯絡欄位：聯絡人姓名、聯絡人手機、客服信箱（`stores.contact_name`、`contact_mobile`、`support_email`）、商店電話（`contact_phone`）與地址都是店家擁有的欄位。送出 KYC 要地址與客服信箱齊全（聯絡人姓名、手機與商店電話選填，物流只用地址與客服信箱聯絡店家）：申請自己的缺項先回 `invalid_argument`，之後店家資料還缺回 `failed_precondition`，缺哪些看 `KYCApplication.missing_store_fields`；必填的規則只有一份（`model.MissingStoreFields`，`kyc` 的 `missingStoreFields` 讀店家目前的值套用）。店家目前的申請在審核中或已核准時，地址與客服信箱不能清掉（`profile` 的 `checkRequiredNotCleared`、`model.ClearedLockedFields`），其他狀態與還沒有申請可以清（送出前再檢查完整性），原本就缺的不算；聯絡人姓名與手機任何時候都能清掉。格式與上限由 `normalizeContact` 驗證：聯絡人姓名去空白後 1 到 50 字（`model.ContactNameMaxRunes`）、手機正規化為 09 開頭的 10 碼（拒絕市話）、客服信箱格式正確且至多 254（`model.SupportEmailMaxRunes`，`stores` 的 CHECK 同值）。守門：`TestMissingStoreFieldsOnlyRequiresAddressAndSupportEmail`、`TestClearedLockedFieldsDependsOnApplicationStatus`、`TestNormalizeContactFields`、`TestSubmitKYCRequiresTheStoreContactData`、`TestRequiredStoreFieldsCannotBeClearedWhileTheApplicationIsSubmittedOrApproved`、`TestStoreContactLimitsAndRejectedApplicationAreEnforcedByTheDatabase`。

- `UpdateMyStore` 的 `request_id`（UUIDv4，必填）：冪等走 API 層 `platform/idempotency`，鍵是（店家、方法全名、`request_id`），店主與代行共用；同一個 `request_id` 同內容重送回第一次的回應、只寫一次，內容不同回 `INVALID_ARGUMENT`。
- 代行寫入（ADR `2026-12-10-delegated-access-same-resource-service`）：`UpdateMyStore` 接受有 `STOREFRONT_WRITE` 的代行工作階段，走同一個 handler 與 `UpdateProfile`。聯絡人姓名、手機、客服信箱只由店主維護：代行的 `GetMyStore`、`UpdateMyStore` 與重播回應不含這三欄，`update_mask`（含 `*` 與沒有 mask 時帶值）指到任一欄回 `PERMISSION_DENIED`、什麼都不寫；商店電話與地址不在此限。聯絡人三欄在讀出冪等紀錄之後才拿掉，重播店主的回應也不會帶給代行。圖片以上傳它的管理員身分確認。`UpdateProfile` 只在帶代行者時於同一 transaction 發 `StoreProfileUpdated`（有變更）或 `StoreProfileUpdateRepeated`（沒有變更），事件只帶變更欄位名（logo、封面記 `logo`、`cover`），不帶值。
- 樂觀鎖（ADR `2026-09-25-optimistic-concurrency-etag`）：`stores.version` 是 etag 的來源；`UpdateProfile`（文字欄位、logo、封面同一支，`LogoToken`、`CoverToken` 非空才換圖）必須帶讀到的版本（沒帶回 InvalidInput），以 `WHERE version = $n` 的條件式 UPDATE 為準，文字與圖片在同一個 transaction，每次寫入以前一次的版本為條件；換圖與寫入在同一個 transaction，版本不符整筆回滾。關店清掉 logo、封面，也讓版本加一；停權與進入等待不改 client 可編輯的欄位，版本不變。`TestUpdateProfileVersionCAS`、`TestImagesAreConfirmedWithTheStoreRowAndUseVersion` 驗證。

- 沒有 SEO 欄位：店家頁的 title、description 由 website 從可見資料生成（ADR `2026-10-09-store-seo-platform-generated`）；要加覆寫的觸發與位置（賣家的 `UpdateMyStore`，不是後台）寫在該 ADR。

## 4. 店家封鎖

- 店家封鎖（`store_blocks`）：店家封鎖一位買家，主鍵 (store_id, buyer_id)，buyer_id 不建外鍵，買家刪帳不刪；`BuyerErasable` 後由 `seller.clear_buyer_blocks` job 刪以他為對象的列，店家或店主帳號有未到期保留的店留著，`seller.clear_buyer_blocks_sweep`（每小時、啟動即跑）重試。封鎖名單由 httpapi 略過已關閉的買家。單向：只擋買家在這家店的新互動（檢查在 social），不擋下單。`BlockBuyer`／`UnblockBuyer` 冪等，回「有沒有改變」；模組 API 不做能力檢查（封鎖是保護動作，停權時仍要能封鎖與解除），誰能代表店家操作由 httpapi 的 `ActingStore` 決定。`ListBlockedBuyers`（keyset）、`StoreBlocksBuyer`、`StoresBlockingBuyer`（批次，給列表每列的 `viewer_can_comment`）。不發布 `seller.pub_blocks`：封鎖不篩選讀取，檢查是依 ID 的查詢。`TestStoreBlockAndUnblockAreIdempotent`、`TestStoreBlocksAreDirectedAndBatchedPerBuyer`、`TestListBlockedBuyersPaginatesNewestFirst`、`TestClearErasableBuyerBlocksDeletesOnlyThatBuyersRows`、`TestClearingBuyerBlocksSkipsHeldStoresAndSweepRetries` 驗證。

- `BlockBuyer` 不鎖也不查對象買家（seller 依賴 buyer 只有封鎖補清讀 `buyer.pub_erasable_buyers()`）：與買家刪帳並發時可能留下指向已關閉買家的列，也收得進不存在的 buyer_id；這是接受的現況，因為對已關閉買家沒有效果，對象是否存在由 `internal/httpapi/seller` 的 handler 從留言參照或買家 API 解析時把關，封鎖名單裡的已關閉買家由 handler 組裝名單時略過，模組不提供這個行為。名單顯示出現問題時重新評估。
