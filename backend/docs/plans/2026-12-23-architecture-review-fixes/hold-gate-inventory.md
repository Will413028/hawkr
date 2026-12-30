# 讀依法保留後清除資料的盤點（步驟 12-4）

處置：ADR `docs/adr/2026-12-30-hold-registry-lock.md`（清除前讀取與登記共用一把 advisory lock）。

唯讀盤點，對照 dev `d5c2928d7`；由讀程式得出，沒有做並行實驗。清除 43 處：沒鎖 35、部分 1、已鎖 7。處置見計畫 D24。

表 2 是改動前(`d5c2928d7`)的狀態;2B 的互斥結論與表後兩段已依登記鎖落地後的程式改寫。


## 表 2

### 2A 讀 retention.Gate 後刪除或清除

「登記端」指 2B:它鎖的是 identity.accounts 列與該帳號全部 seller.stores 列(FOR UPDATE)。買家列、內容列、advisory lock 與它不互斥。

| file:line | 工作 | 讀保留前同交易已鎖 | 被查對象 | 判定 | 備註 |
|---|---|---|---|---|---|
| catalog/internal/restock/restock.go:282(刪 :286) | catalog.restock_orphan_sweep | restock_subscriptions 列 FOR UPDATE(LockDeletedSkuSubscriptions) | 多位買家→帳號 | 沒鎖 |  |
| catalog/internal/restock/subscription.go:140(刪 :144) | catalog.restock_purge_buyer | 該買家訂閱列 FOR UPDATE | 買家→帳號 | 沒鎖 |  |
| catalog/internal/product/retire.go:52(清 :62-:71) | catalog.purge_retired_store | catalog.products 批次 FOR UPDATE | 店家(+其帳號) | 沒鎖 |  |
| procurement/internal/run/purge.go:49(清 :58) | procurement.run_event_purge | agent_runs FOR UPDATE SKIP LOCKED | 一批多位買家 | 沒鎖 |  |
| procurement/internal/retention/retention.go:163,171 | procurement.purge_buyer | agent_runs、request_revisions、requests FOR UPDATE | 買家;多列含往來的多個店家 | 沒鎖 |  |
| procurement/internal/retention/order_data.go:74→retention.go:236 | procurement clear acceptance | requests FOR UPDATE(LockAcceptanceRequest) | 買家+需求往來的多個店家 | 沒鎖 |  |
| procurement/internal/retention/expiry.go:112→retention.go:236 | procurement expire conversation | LockBuyerSubmits advisory、需求/對話列 | 買家+多個店家 | 沒鎖 | advisory lock 與登記端不互斥 |
| coupon/internal/purge/purge.go:107(刪 :115) | coupon.purge_buyer | coupon_target_accounts FOR UPDATE OF t | 買家+多個券的店家 | 沒鎖 |  |
| cart/internal/line/erase.go:45(刪 :49) | cart.purge_buyer | cart.carts FOR UPDATE | 買家 | 沒鎖 |  |
| cart/internal/line/expire.go:28 Drain(刪 :41) | cart.expire | carts FOR UPDATE SKIP LOCKED | 一批多位買家 | 沒鎖 |  |
| ordering/internal/purge/purge.go:179(清 :194-:208) | ordering purge personal data | checkouts、orders FOR UPDATE | 買家+店家 | 沒鎖 | 之前還呼叫 ReleaseOrderEvidence |
| review/internal/purge/purge.go:103 Drain | review.purge_author | reviews FOR NO KEY UPDATE | 買家+各評價的店家 | 沒鎖 |  |
| im/internal/purge/purge.go:122 Drain | im.erase_party | 訊息列 FOR NO KEY UPDATE OF m | 每列買家或店家 | 沒鎖 |  |
| im/internal/purge/purge.go:151(刪 :137) | im.erase_party 證據 | 讀保留自成一個交易,沒有任何鎖;刪除在另一個交易 | 買家或店家 | 沒鎖 | 這次讀取只是提早略過；清證據的每一批在自己的交易重新確認 |
| crm/internal/purge/purge.go:103 Drain | crm.erase_party | crm.customers FOR UPDATE | 買家+店家(一批多個) | 沒鎖 |  |
| crm/internal/purge/purge.go:175(刪 :180) | crm.erase_party tags | crm.tags FOR UPDATE | 店家 | 沒鎖 |  |
| delegation/internal/audit/retention.go:21 Drain | delegation.purge_audit_logs | audit_logs FOR UPDATE SKIP LOCKED | 一批多個賣家帳號+店家 | 沒鎖 |  |
| moderation/internal/retention/retention.go:69 Drain | moderation.purge_expired_reports | cases、reports FOR UPDATE | 一列最多:檢舉買家/店家+被檢舉買家/店家 | 沒鎖 |  |
| moderation/internal/retention/retention.go:190(刪 :203-:206) | moderation.erase_reporter | 無(EraseReporter 只開交易) | 檢舉人帳號(刪其所有買家 ID 紀錄) | 沒鎖 |  |
| payment/internal/account/service.go:609(deferIfHeld;刪在 deleteRow→deleteLocked) | payment.account_purge | payment.accounts FOR UPDATE(及金錢未結列) | 店家(+其帳號) | 沒鎖 | payment 的列與登記端不互斥 |
| payment/internal/account/service.go:838(刪 :852) | payment.account_purge(後台 DeleteMapping) | payment 金錢列與 accounts FOR UPDATE | 店家(+其帳號) | 沒鎖 |  |
| social/internal/purge/purge.go:145(scrubBodies 與 purgeBuyerBatch 共用) | social.purge_buyer_content | 留言/討論區列 FOR UPDATE | 買家+多個店家 | 沒鎖 |  |
| social/internal/purge/purge.go:431,439(清 :483-:511;證據 :523) | social.purge_store_content | posts/comments/forum_entries FOR UPDATE | 店家+討論區多位買家 | 沒鎖 | :523 清證據時不重讀店家鎖 |
| notification/internal/purge/purge.go:113 Drain(三步) | notification.retention_sweep | deliveries/intents/inbox_items 列 FOR UPDATE SKIP LOCKED | 一批多個帳號與店家 | 沒鎖 | 計畫已點名 |
| notification/internal/purge/recipient.go:128 Drain(三步) | notification.purge_recipient | 目標帳號 FOR SHARE(:130),再鎖 intent/delivery/inbox 列 | 一列含多位收件人帳號+多個店家;只鎖目標帳號 | 部分 | 其他收件人帳號與不屬目標帳號的店家沒鎖(計畫已點名帳號) |
| notification/internal/purge/recipient.go:166(刪 :170) | notification.purge_recipient 偏好 | 帳號 FOR SHARE、preference_overrides FOR UPDATE | 目標帳號 | 已鎖 |  |
| notification/internal/intake/intake.go:215 | notification process intent(略過收件人) | 收件帳號 FOR SHARE(:212) | 帳號+店家 | 已鎖 | 推論:該店家屬於此帳號,登記端會鎖帳號;帳號查無時忽略錯誤 |
| assistant/internal/retention/retention.go:145(清 :150) | assistant.purge_buyer | assistant sessions/user_states 等 FOR UPDATE | 買家 | 沒鎖 |  |
| assistant/internal/retention/retention.go:213(刪 :222) | assistant.purge_expired_chats | 到期 session FOR UPDATE SKIP LOCKED | 一批多位買家 | 沒鎖 |  |
| identity/internal/account/erasure.go:39(清 :46-:52) | identity.release_erasure | identity.accounts FOR UPDATE(:28) | 帳號 | 已鎖 |  |
| buyer/internal/deletion/deletion.go:190(清 :194-:222) | buyer.erase | buyer.buyers FOR UPDATE(:183) | 帳號 | 沒鎖 | 買家列不是登記端鎖的列;:218 連帶清證據 |
| buyer/internal/deletion/deletion.go:254(刪 :262) | buyer.cleanup_pii(別人對他的封鎖) | buyer 列+blocked_buyers FOR UPDATE OF k | 被封鎖者帳號+多位封鎖者帳號 | 沒鎖 |  |
| seller/internal/purge/purge.go:138(退場 :142) | seller.purge_pii 第一階段 | seller.stores FOR UPDATE OF s SKIP LOCKED(RetireDueStores) | 店家+帳號 | 已鎖 | 登記端鎖帳號的全部店家,所以互斥 |
| seller/internal/purge/purge.go:207 | seller.purge_pii 第二階段 | 同上 | 一批店家+帳號 | 已鎖 |  |
| seller/internal/purge/purge.go:284(刪 :297) | seller.purge_pii 身分雜湊 | stores FOR UPDATE OF s SKIP LOCKED(ExpiredIdentityHashStores) | 一批店家+帳號 | 已鎖 |  |
| seller/internal/suspension/suspension.go:101(刪 :105) | seller.reconcile_suspensions | LockAccountStores FOR UPDATE(jobs.go:166) | 帳號+其全部店家 | 已鎖 |  |
| seller/internal/block/clear.go:74(刪 :82) | seller.clear_buyer_blocks | store_blocks FOR UPDATE | 買家+多個店家 | 沒鎖 |  |
| buyer/internal/evidence/evidence.go:236→platform/evidence/evidence.go:155(刪 :183) | buyer.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個買家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |
| catalog/internal/evidence/evidence.go:535→platform/evidence/evidence.go:155(刪 :183) | catalog.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個店家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |
| im/internal/evidence/evidence.go:496→platform/evidence/evidence.go:155(刪 :183) | im.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個買家+店家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |
| review/internal/evidence/evidence.go:390→platform/evidence/evidence.go:155(刪 :183) | review.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個買家+店家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |
| seller/internal/evidence/evidence.go:250→platform/evidence/evidence.go:155(刪 :183) | seller.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個店家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |
| social/internal/evidence/evidence.go:438→platform/evidence/evidence.go:155(刪 :183) | social.cleanup_evidence_snapshots(含 PurgeUnheldOfAuthor/PurgeForBuyer) | 只鎖快照列 FOR UPDATE OF s SKIP LOCKED | 一批多個買家+店家 | 沒鎖 | 快照層級的保留另由 :141 Unheld 讀取 |

### 2B 登記店家/帳號保留(PlaceSubject)的呼叫點

| file:line(PlaceSubject) | 觸發 | 先鎖的列 | 與清除端是否互斥 |
|---|---|---|---|
| moderation/internal/retain/retain.go:37(authority.go:409 OrderRegistered,BeforeCommit) | CreateAuthorityOrder | authority.go:330→:498-506:每個目標帳號 identity.accounts FOR UPDATE、這些帳號全部 seller.stores FOR UPDATE;:346 驗證店家屬於帳號 | 清除端鎖到帳號列(任何強度)或該帳號任一店家列就互斥 |
| moderation/internal/measure/retention.go:21(create.go:844) | 建立終止處分 | create.go:880 帳號 FOR UPDATE(Kind.Restrictive() 時;終止屬限制類為推論)、:884 LockAccountStores | 同上 |
| moderation/internal/measure/retention.go:21(subscribers.go:47 OnStoreClosed,同步事件同交易) | 關店 | closing.close:seller LockAccountStores(stint.LockAccountOf)、closing.go:350 RemoveRole→identity.accounts FOR UPDATE(LockLiveAccount;帳號已刪除時是否仍鎖到列未確認) | 互斥,不靠帳號或店家列:清除端讀保留前拿共享、登記端在 BeforeCommit 拿排他的登記鎖(`modules/preservation/db/queries/registry.sql:2`、`:5`);帳號已刪除時 `LockLiveAccount` 鎖不到列(`modules/identity/db/queries/accounts.sql:11` 只取 `deleted_at IS NULL`)不影響結論 |
| moderation/internal/measure/retention.go:98(appeal.go:137 holdSubmittedAppeal) | 終止處分申覆 | appeal.go:194 各關聯帳號 FOR UPDATE、:199 LockAccountStores | 同上(關聯帳號集合在鎖後重讀仍相同為推論) |
| moderation/internal/measure/retention.go:98(create.go:848 holdSourceAppeals) | 由來源處分建終止 | 同 create.go:880,884 | 互斥,不靠帳號或店家列:清除端讀保留前拿共享、登記端在 BeforeCommit 拿排他的登記鎖(`modules/preservation/db/queries/registry.sql:2`、`:5`) |
| moderation/internal/measure/retention.go:98(subscribers.go:23 OnStoreOpened) | 開店 | seller onboarding.go:89 帳號 FOR UPDATE | 同上 |

快照層級保留:每個放置都先鎖同一快照列。六個模組的 `internal/evidence/evidence.go` 都經 `platform/evidence/evidence.go:54` 的 `Holds.Place`,沒有 `Lock` 回錯,有 `Lock` 先鎖再寫;六個 `Lock` 都是 `LockEvidenceSnapshotByID`(`FOR UPDATE`),與快照清除的 `FOR UPDATE SKIP LOCKED` 互斥。`preservation.go:84` 是它們的 Registry,不是另一條放置路徑。

範圍外觀察的結論:刻意如此。ADR `docs/adr/2026-12-25-account-erasure-separate-from-deletion.md:27` 決定「來函只指名店家時,店主的帳號資料照常清除」,所以只宣告 `Accounts` 的清除(`identity.release_erasure`、`buyer.erase`)不看店家保留。
