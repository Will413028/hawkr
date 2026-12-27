# identity/internal/account

帳號建立、角色、停權與刪除的生命週期。

## 不變量

- 新帳號不授予角色（買家由 buyer 訂閱 `AccountCreated` 建立）。守門：`TestLoginCreatesAnAccountForEachProvider`。規格：§2。
- 刪帳只停用並留下墓碑（登入身分的列保留，同一個身分不會再建帳號），發 `AccountDeleted`、排放行清除 job，不清 email。守門：`TestDeletionLeavesATombstoneAndKeepsTheLoginIdentity`、`accounts_deleted_check`。規格：§4。
- 放行清除鎖帳號列後讀 `ACCOUNT` 保留，沒有才寫 `erasable_at`、清 email 並發一次 `AccountErasable`。守門：`TestHeldAccountIsReleasedOnlyAfterEveryHoldEnds`、`TestReleaseAndHoldRegistrationSerializeOnTheAccountRow`、`accounts_erasable_check`。規格：§4。
- 停權不排 job，認證結果帶 `SuspendedAt`、不回錯誤。守門：`TestSuspendedAccountStillAuthenticatesAndCarriesTheSuspensionTime`。規格：§4。
- 停權紀錄與 `suspended_at` 同一個 transaction，每個未解除的來源一列；第一個來源成立才刪 session 與發事件，最後一個解除才清 `suspended_at` 與發事件。守門：`TestFailureAfterTheRecordRollsTheRecordBack`、`TestRepeatedSuspendKeepsTheFirstRecord`、`TestEachSourceSuspendsUntilEveryOneIsLifted`。規格：§4。
- 停權、解除入口只由 `moderation` 呼叫。守門：`TestSuspensionEntriesAreOnlyCalledByModeration`（`internal/arch`）。規格：§4。
- 帳號生命週期 ACTIVE → PENDING_DELETION → DELETED；等待刪除時 `GrantRole` 回 FailedPrecondition。守門：`TestDeletionPendingRefusesGrantRole`、`accounts_deletion_pending_check`。規格：§4。
- 授予、移除角色與刪帳都先鎖帳號列；`DeleteAccount` 只由 offboarding 呼叫。守門：無。規格：§3、§4。
- 不是角色的值（例如 `BUYER`）授予或移除回 InvalidInput。守門：`TestRemoveRole`、`account_roles_role_check`。規格：§3。
