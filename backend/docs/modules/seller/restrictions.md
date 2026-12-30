# seller 模組行為規格：限制與停權推導

模組規格索引：`backend/docs/modules/seller.md`。限制由 `moderation` 的措施寫入（`backend/docs/modules/moderation/measures.md`）；本檔沿用原 `§N` 編號。

## 5. 限制與停權

- 措施的紀錄以 `account_id` 與 `store_id` 記歸屬，效果以帳號為單位，存在 `seller.restrictions`：停權與終止措施各對應一列限制（`kind` 是 `SUSPENDED` 或 `TERMINATED`、來源 `(source_kind, source_id, kind)` 唯一、`affects_identity`、`starts_at`、`ends_at`、`lifted_at`）。限制與措施在同一個 transaction 寫（`suspension.WriteRestriction`：建立、改期、結束、撤銷與連帶撤銷、隨關店結束、內容比對連帶終止），起訖照措施、撤銷寫 `lifted_at`。`affects_identity` 是停權或非預告的終止。帳號有生效中的限制（`lifted_at` 為 NULL、`starts_at` 不晚於 now、`ends_at` 為 NULL 或晚於 now；now 是注入的 clock）就是停權；「生效中的限制」只有 SQL 函式 `effective_restrictions(at)` 一個定義。新增限制先鎖 identity 帳號列再鎖店家列，開店 `Apply` 同一順序，所以停權與開店併發時不會兩邊都成立（`TestANewRestrictionWaitsForTheAccountLockThatOpeningHolds`）。**停權狀態不存在店家列上，讀取時推導，推導點只有一個：`stint.Derive`**（查詢 `EffectiveRestrictions`；結果放進 `Store.Sanctions`）。措施的 `state`（ISSUED、SCHEDULED、ACTIVE、ENDED、REVOKED）也是讀取時推導，不存。`TestSuspensionIsDerivedAtReadTimeWithoutAnyJob`、`TestSuspensionStateChangesTogetherEverywhere`、`TestMeasureFollowsTheAccount`。

- `StoreSuspended`／`StoreUnsuspended` 只由 `suspension.Recompute` 發出，事件 ID 是 `stores.suspension_id`（UUIDv7）：帳號從沒有生效中的限制變成有時，在**帳號目前的 stint** 上寫入新 ID 並發 `StoreSuspended`，全部解除時清掉、發帶同一個 `SuspensionID` 的 `StoreUnsuspended`；持續受限中新增、結束或撤銷其中一個限制（只要還有一個生效中）不換 ID、不發事件，所以事件不帶停權的種類。沒有目前的 stint（所有 stint 都關閉）時沿用已經標記的那一家，沒有標記的就不開始。`TestRevokingOneOfTwoOverlappingMeasuresKeepsTheRestrictionAndTheEventID`、`TestTwoRiskMeasuresOnOneAccountBothSucceedAndShareOnePeriod`、`TestExpiryOnAnAccountWithoutAStintEndsThePeriodOnTheClosedStint`。

- **Recompute 先鎖再讀**：先鎖住帳號全部的 stint（依 `store_id` 的順序；寫措施的流程一律先經 `stint.LockAccountOf` 以同一個順序鎖，不會互鎖），鎖住之後才讀限制；先讀再鎖會讓兩個同時進行的重算各拿對方還沒 commit 之前的限制，把生效中的停權結束掉。`TestRecomputeReadsMeasuresAfterLockingTheStores`。限制到期但標記還沒被 job 清掉時帳號開了新的 stint：其他 stint 上的標記在下一次 `Recompute` 以 `StoreUnsuspended` 結束，新 stint 受限時取得自己的 ID；`Recompute` 不刪身分快照；沒有生效中限制的快照由每小時對帳刪，最晚晚一小時，帳號或店家被依法保留時不刪（見 `backend/docs/modules/seller/kyc.md`）。

## 17. 措施生效中的定義

- **生效判斷分兩邊**。效果（停權、身分比對、曝光、KYC 審核暫停）一律讀限制：`effective_restrictions(at)`（`starts_at <= at ∧ (ends_at IS NULL ∨ ends_at > at) ∧ lifted_at IS NULL`），指定帳號的 `EffectiveRestrictions`（走 `restrictions_account`）與問全部帳號的 `EffectiveRestrictionsAll`（清單的停權篩選 `stint.SuspendedAccounts`、每小時的對帳，走 `restrictions_active_timed`、`restrictions_active_open`）；`seller.account_sanction_lifted_at(account_id, at)` 是帳號最近一次限制解除的時間（在 at 以前到期或解除、而且真的生效過的；只給 `review_kyc_application` 算暫停審核的起點）。處分列表與解除申請、複查讀措施本身：SQL 函式 `moderation.active_measures(at)`（`ActiveMeasureIDs`、`review_measure_lift_request`、`review_measure_review`），「預定生效」是 `ScheduledMeasureIDs`；`StateOf` 是措施狀態的 Go 寫法（順序：已撤銷、警告、已結束、預定生效、生效中，不認得的種類 panic；預告期間內因店家關閉而結束的措施 `ends_at` 早於 `starts_at`，是 ENDED；devseed 不寫自己的措施 SQL，`TestDevSeedHasNoMeasureSQLOfItsOwn`）。
