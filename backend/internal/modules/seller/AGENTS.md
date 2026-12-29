# seller 模組

## 職責

店家業務身分與 profile 擁有者：開店、KYC、開通閘門（收款帳戶屬 payment，seller 存轉帳能力副本 `internal/payout`）、限制與停權推導、身分快照、關店與清理、刪帳參與者。措施、治理與比對待審屬 `moderation`，經本模組的公開方法寫限制與關店原因。行為規格索引：`backend/docs/modules/seller.md`（各節在 `seller/`）。

## 擁有的資料

schema `seller`（`db/schema.sql`；view／函式在 `db/objects.sql`），依前述子領域分組。圖片與證件資產 ID 為 UUID，由 media 擁有（寫入 tx 內 `Confirm` 與 `MarkDeleted`）。表單見規格 §1。讀取模型：無。

## 發布的讀取介面

形狀在 `db/pub.sql`，定義在 `db/objects.sql`；消費端只能呼叫函式，改形狀要同一次變更更新 `pub.sql` 與消費端。守門：`TestPubContractsMatchMigrations`（internal/app）。語意與各函式的守門測試見規格 §21。`pub_retired_stores()`（已退場的店）給 im、crm 的讀取過濾；寫入檢查有上鎖的 `LockNotRetired`（`FOR KEY SHARE`，moderation 店家檢舉人的送出等）與不上鎖的 `RequireNotRetired`（im、crm、catalog 建立商品、notification 收件人、procurement 賣家側；錯誤相同，`TestRequireNotRetiredRefusesLikeTheLockingCheckWithoutTakingALock`）。`LockOpen` 給結帳與接受報價，`RequireOpen` 是不上鎖的版本（接受報價預覽）。

## 模組內部結構

- 根套件只保留 `Module`、`New`、`Migrations`、轉呼叫方法、型別別名與事件。
- `internal/` 的每個子領域管什麼見規格 §1.2。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`；增加子領域時同步修改。各子領域在自己套件宣告最小的 `Deps`，由根套件組裝。

## 不變量

- 一帳號最多一個目前 stint，SELLER 與它成對授予、移除。守門：`stores_current_account`、`TestApplyRejectsSecondStoreAndReonboardsWithNewStint`。規格：§2。
- 鎖順序：全域順序見 `backend/AGENTS.md` 單體規則 4；本模組內帳號全部 stint 依 `store_id` 鎖。新增限制先鎖 identity 帳號。守門：`TestANewRestrictionWaitsForTheAccountLockThatOpeningHolds`。規格：§18。
- 動作可用性各只有一處來源（`Can*`、`*UnavailableReasons`、`BlockFor`），API 的 `can_*` 共用。
- 能力只由 `model.CapabilitiesOf` 推導；停權不擋關店與刪帳。守門：`TestActingStoreFailsClosed`。規格：§10。
- 開通閘門讀 view `store_requirement_flags` 的 `kyc_approved` 與 `transfers_active`（seller 的副本），`onboarding_complete` 是兩者的 AND、給 SQL 消費者；副本由 payment 的 `PayoutAccountChanged` 經同 transaction 的訂閱者（`internal/payout`）寫入，seller 不讀 payment 的表；核准與個資清理對 payment 只呼叫 `RequestAccount`（只 INSERT）與 `ForgetOwners`（只排 job）。守門：`TestExposureRequiresTheTransfersCapabilityOfThePaymentAccount`、`TestReapprovalQueuesCreationAgainAndCreationUsesTheCurrentContactEmail`、`TestPurgeAsksPaymentToForgetThePurgedStoreOnly`。規格：§13.1。
- 身分命中的定義只有函式 `measure_identity_hits(at)`：限制在 `effective_restrictions(at)` 且 `affects_identity`（快照寫入同此，Go 不判斷），身分是措施的快照加上被處分帳號還在 `account_identity_hashes` 的雜湊。處分頁的關聯帳號、標為已檢視、申請送出與核准的比對、待辦 `SHARED_BANK_ACCOUNT` 都讀它；待辦是推導的，「已檢視」存在 `moderation`，同步不寫待辦也不自動處分。守門：`TestFingerprintSyncedByTheSanctionedAccountAfterTheSanctionIsAHit`、`TestEffectiveNoticeTerminationCarriesNoIdentityEffect`、`TestSharedProviderBankFingerprintIsListedButNeverTerminates`。規格：§13。
- 店家快照（`internal/evidence`）只收公開店面欄位；新增店面欄位要先決定是否公開。守門：`TestStoreReportEvidenceKeepsOnlyThePublicProfile`。規格：§1.3。
- 事件與快取失效在寫入的 transaction 內；儲存代碼 UPPER_SNAKE 加 CHECK 等於 `Values()`。守門：`TestApplyEventFailureRollsBackStoreAndRole`、`TestChecksMatchGo`。規格：§18、§20。
- 單一子領域的不變量在 `internal/<子領域>/AGENTS.md`（碰該目錄時才載入）；跨子領域的才放這裡。

## 不負責

- 運送設定與運費報價：`shipping`（訂閱本模組的 `StoreOpened`）。
- Connect 方法、能力宣告與限流、粉絲數與評價補資料：`internal/httpapi/seller`。
- 刪帳編排、買家側未結訂單：`offboarding`；本模組不查訂單。
- 通知送達：notification；vendor portal、推薦排行：`agent`、`discovery`。

## 決策紀錄

從 seller-service 沿用的每個機制、當時的決定與理由，以及與 seller-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。相關 ADR：`docs/adr/` 的 `2026-12-06-seller-governance-consolidated.md`、`2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`、`2026-11-13-seller-platform-review-and-identity-matching.md`、`2026-10-03-public-store-identity-and-visibility.md`。
