# seller 模組

## 職責

店家業務身分與 profile 擁有者：開店、KYC、運費設定、開通閘門（收款帳戶屬 payment，seller 存轉帳能力副本 `internal/payout`）、措施／內容比對待審與停權、治理（通報、案件、申訴）、關店與清理、商家名單、商品瀏覽數、刪帳參與者。行為規格索引：`backend/docs/modules/seller.md`（各節在 `seller/`）。

## 擁有的資料

schema `seller`（`db/schema.sql`；view／函式在 `db/objects.sql`），依前述子領域分組。圖片與證件資產 ID 為 UUID，由 media 擁有（寫入 tx 內 `Confirm` 與 `MarkDeleted`）。表單見規格 §1。讀取模型：無。

## 發布的讀取介面

形狀在 `db/pub.sql`，定義在 `db/objects.sql`；消費端只能呼叫函式，改形狀要同一次變更更新 `pub.sql` 與消費端。守門：`TestPubContractsMatchMigrations`（internal/app）。語意與各函式的守門測試見規格 §21。`pub_retired_stores()`（已退場的店）與寫入守門 `LockNotRetired`（`FOR KEY SHARE`）給 im、crm、moderation（店家檢舉人的送出）。`LockOpen` 給接受報價。

## 模組內部結構

- 根套件只保留 `Module`、`New`、`Migrations`、轉呼叫方法、型別別名與事件。
- `internal/` 的每個子領域管什麼見規格 §1.2。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`；增加子領域時同步修改。各子領域在自己套件宣告最小的 `Deps`，由根套件組裝。

## 不變量

- 一帳號最多一個目前 stint，SELLER 與它成對授予、移除。守門：`stores_current_account`、`TestApplyRejectsSecondStoreAndReonboardsWithNewStint`。規格：§2。
- 鎖順序：全域順序見 `backend/AGENTS.md` 單體規則 4；本模組內：帳號全部 stint、通報／案件／詢問／措施列（依 id 升序）。守門：`TestConcurrentSourceRevokeAndLinkedCreateNeverDeadlock`。規格：§18。
- 內容比對待審（`seller.match_reviews`、`review_content_match(at)`）見 `internal/measure/AGENTS.md`。守門：`match_review_integration_test.go`。
- 動作可用性各只有一處來源（`Can*`、`*UnavailableReasons`、`BlockFor`），API 的 `can_*` 共用。守門：`TestCanFlagsMatchWhetherTheActionSucceeds`。規格：§5–§8。
- 能力只由 `model.CapabilitiesOf` 推導；停權不擋關店與刪帳。守門：`TestActingStoreFailsClosed`。規格：§10。
- 開通閘門讀 view `store_requirement_flags` 的 `kyc_approved` 與 `transfers_active`（seller 的副本），`onboarding_complete` 是兩者的 AND、給 SQL 消費者；副本由 payment 的 `PayoutAccountChanged` 經同 transaction 的訂閱者（`internal/payout`）寫入，seller 不讀 payment 的表；核准與個資清理對 payment 只呼叫 `RequestAccount`（只 INSERT）與 `ForgetOwners`（只排 job）。守門：`TestExposureRequiresTheTransfersCapabilityOfThePaymentAccount`、`TestReapprovalQueuesCreationAgainAndCreationUsesTheCurrentContactEmail`、`TestPurgeAsksPaymentToForgetThePurgedStoreOnly`。規格：§13.1。
- 身分命中的定義只有函式 `measure_identity_hits(at)`：措施在 `effective_measures(at)` 而且帶身分效果（view `identity_effect_measures`，快照的寫入也讀它，Go 不判斷），身分是措施的快照加上被處分帳號還在 `account_identity_hashes` 的雜湊。處分頁的關聯帳號、標為已檢視、申請送出與核准的比對、待辦 `SHARED_BANK_ACCOUNT` 都讀它；待辦是推導的，只存「已檢視」（`measure_linked_reviews`），同步不寫待辦也不自動處分。守門：`TestFingerprintSyncedByTheSanctionedAccountAfterTheSanctionIsAHit`、`TestEffectiveNoticeTerminationCarriesNoIdentityEffect`、`TestSharedProviderBankFingerprintIsListedButNeverTerminates`。規格：§8。
- `MeasureLinkedAccountIDs` 是 transaction 內的唯讀查詢，供 `CONTENT_TAKEDOWN` 登記時快照 owner 當下的 KYC 關聯帳號；它重用 `identity_hash_hits`，不寫 `measure_identities`。公開介面形狀與規則見 `backend/docs/modules/seller/overview.md` §1.3。
- 一則內容同時只有一個生效中的內容下架措施：`measure_contents.measure_status` 由複合外鍵隨措施狀態同步，`evidence_owner_kind` 與 `evidence_snapshot_id` 只參照 owner 證據，部分唯一索引 `measure_contents_one_enforced` 保證，建立前 `checkNoActiveTakedown` 回 `CONTENT_TAKEDOWN_ACTIVE`（failed_precondition）；moderation 遇到時改綁定既有快照並加 `MEASURE` preservation hold。直接措施建立 owner 快照與 measure hold 同 transaction；撤銷依保存理由表更新 measure hold，StoreRetired 只調整自己的 active measure holds，不動 REPORT_CASE hold。守門：`TestSecondActiveTakedownOfTheSameContentIsRejected`。規格：§18。
- 事件與快取失效在寫入的 transaction 內；儲存代碼 UPPER_SNAKE 加 CHECK 等於 `Values()`。守門：`TestEventFailuresRollBackTheWholeCommand`、`TestChecksMatchGo`。規格：§18、§20。
- 單一子領域的不變量在 `internal/<子領域>/AGENTS.md`（碰該目錄時才載入）；跨子領域的才放這裡。

## 不負責

- Connect 方法、能力宣告與限流、粉絲數與評價補資料：`internal/httpapi/seller`。
- 刪帳編排、買家側未結訂單：`accountdeletion`；店家側查詢是本模組的 `Orders` port。
- 通知送達：notification；vendor portal、推薦排行：`agent`、`discovery`。

## 決策紀錄

從 seller-service 沿用的每個機制、當時的決定與理由，以及與 seller-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。相關 ADR：`docs/adr/` 的 `2026-12-06-seller-governance-consolidated.md`、`2026-11-13-seller-platform-review-and-identity-matching.md`、`2026-10-03-public-store-identity-and-visibility.md`、`2026-10-04-prospect-contact-points-and-matching.md`。
