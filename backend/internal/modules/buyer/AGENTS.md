# buyer 模組

## 職責

買家業務身分與個人資料的擁有者：stint、profile、頭像、收貨地址、收藏、追蹤、個人封鎖、瀏覽、刪除，以及額度週期與預設額度。行為規格的唯一來源是 `backend/docs/modules/buyer.md`。

## 擁有的資料

schema `buyer`（`db/schema.sql`）：`buyers`、`evidence_snapshots`、`shipping_addresses`、`favorites`、`seller_subscriptions`、`blocked_buyers`、`blocked_stores`、`visit_history`、`restrictions`。買家快照依 `capture_id` 與內容版本唯一；保全由 `internal/platform/preservation` 管理（規格 §3、§9）。

## 發布的讀取介面

形狀在 `db/pub.sql`，定義在 `db/objects.sql` 與手寫 migration；消費端只呼叫函式。改形狀等於改契約：同一次變更內更新 `pub.sql` 與所有消費端。守門：`TestPubContractsMatchMigrations`（internal/app）。語意見規格 §10。

- `buyer.pub_inactive_buyers() RETURNS SETOF buyer.pub_inactive_buyer (buyer_id bigint)`：此刻不是營運中的買家（刪除中與已關閉），沒有時間參數。給 social 每日對帳核對複本、review 的讀取過濾，不給求值呼叫。守門：`TestInactiveBuyersAndDeletionRequestedEvent`。
- `buyer.pub_closed_buyers() RETURNS SETOF buyer.pub_closed_buyer (buyer_id bigint)`：此刻已關閉（CLOSED）的買家，不含刪除中，沒有時間參數。給 im、crm 的讀取過濾。守門：`TestClosedBuyersAndLockNotClosed`、`TestPubClosedBuyersIsInlined`。
- `buyer.pub_erasable_buyers()`：放行清除的買家。
- `buyer.pub_blocked_buyers() RETURNS SETOF buyer.pub_blocked_buyer (blocker_buyer_id bigint, blocked_buyer_id bigint)` 與 `buyer.pub_blocked_stores() RETURNS SETOF buyer.pub_blocked_store (blocker_buyer_id bigint, store_id bigint)`：封鎖現況，一列一個封鎖，強一致、沒有時間參數，兩種對象不共用 kind 欄位。給 social 的述詞內聯使用。守門：`TestPubBlocksIsInlinedAndUsesTheIndexes`。

## 模組內部結構

根套件只組裝與轉呼叫。`internal/profile`、`address`、`favorite`、`follow`、`block`、`visit`、`membership`、`deletion`、`evidence`、`restriction` 各管自己的 use case；`stint` 共用買家鎖與狀態檢查；`model` 放型別與輸入規則；`text` 放錯誤句。依賴圖在 `internal/arch/modules.go` 的 `InternalDependencies`。

## 不變量

守門測試在本模組，其他模組的另標。

- 帳號活著 ⇔ 買家活著；一帳號一生一個買家（`UNIQUE (account_id)`），只在建帳 transaction 內建立，只由 offboarding 關閉。守門：`TestAccountCreatedCreatesTheOnlyBuyer`、`TestRequestClosedDeletesAccountAndCompletes`（offboarding）。
- 關閉只停用，清除要 `erasable_at`；守門：`TestOnlyReleasedBuyersAreSwept`。
- 刪帳前置條件：帳號列鎖先於買家列；`BeginDeletion`／`CloseForDeletion` 重送安全。守門：`TestDeletionParticipantIdempotency`、`TestCompletePendingChecksOrdersAgain`（offboarding）。
- `LockActive`（`FOR KEY SHARE`）與 `BeginDeletion`（`FOR UPDATE`）序列化。守門：`TestLockActiveSerializesWithBeginDeletion`。
- 事件只在真正插入或刪除時發布。守門：`TestIdempotentEvents`。規格：§5。
- 更新以版本條件比對，profile 在買家列鎖內合併。守門：`TestProfileVersionCAS`、`TestAddressVersionCASAndDefaultBumps`、`TestConcurrentProfilePatchesPreserveBothFields`。
- 頭像（UUID `avatar_asset_id`）在版本條件的 transaction 內 Confirm 新資產、MarkDeleted 被換掉的，清除買家時 MarkDeleted 舊資產；回滾時新資產仍是暫存。守門：`TestReplacingTheAvatarConfirmsTheNewAssetAndMarksTheOldDeleted`、`TestRolledBackAvatarWriteLeavesTheNewAssetStaged`、DB `buyers_avatar_asset_check`。
- 檢舉 snapshot 與首個 `REPORT_CASE` preservation hold 同 transaction 提交；PII 清理略過仍有 active preservation hold 的 snapshot。Cleanup 刪 snapshot 時同 transaction 對 SECURE copy 呼叫 media `MarkDeleted`。
- 限制一措施一列，到期靠比對時間（§6a）。守門：`TestARestrictionHoldsUntilItIsLiftedOrItsEndPasses`。
- 地址最多一個 default，上限 `model.MaxAddresses`。守門：DB partial UNIQUE、`TestAddressDefaultsAndOwnership`、`TestAddressCap`。
- 買家封鎖與店封鎖分兩張表；封鎖買家依 buyer_id 升冪鎖兩列。守門：`TestBuyerAndStoreBlocksWithTheSameIDAreIndependent`、`TestMutualBlocksDoNotDeadlock`、`TestBlockingAClosedBuyerFails`。
- 每個買家的權益都是 `free` 方案，額度週期以 stint 建立時間為錨點逐月滾動，額度是常數，沒有方案表、指派入口與指派表。守門：`TestEntitlementIsFreePlanWithRollingPeriod`、`TestDefaultEntitlementQuota`、`TestEnumChecksMatchGo`。
- 公開 ID 為正數（商品與 SKU 為非零 UUID）、批次不超過 `MaxBatchSize`，在存取資料庫前檢查。守門：`TestInvalidIDsRejectedBeforeDatabaseAccess`、`TestNilUUIDsRejectedBeforeDatabaseAccess`、`TestBatchBoundariesRejectedBeforeDatabaseAccess`。

## 不負責

- 店家狀態與自我追蹤檢查由 `internal/httpapi/buyer` 經 seller port；未結訂單與刪除編排由 `offboarding`；店家封鎖列由 seller 擁有、清除。
- 商品瀏覽數屬 catalog；收藏、追蹤、瀏覽、會員卡的顯示補料由 `internal/httpapi/buyer`，legacy payload 由 `internal/legacy`。
- TGOS、Redis、通知 inbox、MemberLevel、會員計費、email 副本不搬。

## 決策紀錄

從 buyer-service 沿用的每個機制、當時的決定與理由，以及與 buyer-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。相關 ADR：`docs/adr/2026-09-30-account-created-provisions-buyer.md`、`docs/adr/2026-12-24-offboarding-process-manager-consolidated.md`、`docs/adr/2026-10-03-media-references-owner-side.md`、`docs/adr/2026-09-18-buyer-membership-entitlement-model.md`。
