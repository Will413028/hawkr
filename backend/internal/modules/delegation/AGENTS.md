# delegation 模組

## 職責

代行營運的授權、工作階段、操作稽核，以及代行 Connect 共用的稽核元件；行為規格的唯一來源是 `backend/docs/modules/delegation.md`。

## 擁有的資料

schema `delegation`（`db/schema.sql`）五張表：`delegated_operation_sessions`（工作階段，主鍵是 UUIDv7）、`seller_delegation_authorizations`（每店一列的授權）、`delegation_authorization_audit_logs`（授權治理歷史，只追加）、`admin_operation_audit_logs`（操作稽核）、`admin_operation_audit_log_items`（逐項記錄）。欄位與語意見規格 §2。只存其他模組的 ID，不下跨 schema FK。

## 發布的讀取介面

無。沒有 `db/pub.sql`，所以沒有 `pub_*`。

## 模組內部結構

- 根套件只組裝 `Module`、轉呼叫、公開 `internal/model` 的型別別名與事件；整合測試在根套件，只經公開 API。
- 根套件的 `Deps` 是組裝 API，各子領域宣告最小 `Deps`。`internal/session` 管工作階段的寫入、狀態、授權述詞與管理員登出結束；`internal/authorization` 管授權與治理歷史，撤回時經 session 撤銷；`internal/audit` 管稽核與回看，經 session 判斷工作階段是否可用。
- `internal/model` 放公開型別及不碰 I/O 的規則（含 TTL 等常數）；`internal/store` 是 sqlc 生成的資料存取葉節點。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 不變量

- 代行沒有自己的憑證：呼叫者只來自已驗證的後台身分，代行請求另帶工作階段 ID，工作階段以 `id` 加 `actor_admin_id` 查詢，別人的與不存在回同一個 `NOT_FOUND` 並記安全 log；店主帳號帶代行標頭一律拒絕。守門：`TestADelegatedCallIsServedOnlyToTheOwnerOfALiveSession`、`TestAStoreOwnerBearerWithADelegationSessionIsRejected`。規格：`backend/docs/modules/delegation.md` §3。
- 管理員同時只代行一家、店家同時只被一位管理員代行。守門：DB 約束 `uidx_delegated_operation_sessions_active_actor`、`uidx_delegated_operation_sessions_active_store`。規格：§3。
- 狀態只儲存 ACTIVE、REVOKED（儲存的代碼一律 UPPER_SNAKE，ADR 2026-09-25-codemeta-retirement D3；守門：`TestStoredCodesInChecksAreUpperSnake`），到期在讀取時推導；輪詢不延長閒置期限。守門：`TestDelegationStatusFollowsTheOrderedRules`、`TestIdleTimeout`。規格：§3。
- 能力是封閉的十四項，金流只有 `ORDERS_REFUND`。守門：`TestCapabilitiesAreTheClosedFourteen`、DB CHECK `delegated_operation_sessions_capabilities_check`。規格：§3。
- 授權一律屬於一家店。守門：DB `NOT NULL`。
- 清理只刪逾 730 天的稽核列，不刪 session 與授權歷史。守門：`TestAuditRetentionDeletesOnlyRowsOlderThan730DaysInBatches`。
- 授權寫入與治理歷史同 transaction；撤回同時撤銷該店進行中的工作階段。守門：`TestAuthorizationAndItsHistoryCommitTogether`、`TestRevokingTheAuthorizationEndsRunningSessions`。規格：§4。
- 撤銷管理員角色在同一個 transaction 撤銷進行中的 session；後台登出是「結束」（`EndDelegationsOfAdmin`，同 `EndOwnDelegationSession` 寫 `ended_at`、`expires_at` 不改，之後的代行請求立即被拒），不寫 `REVOKED`、不取消排程。守門：`TestFailedSessionRevocationRollsBackTheRoleRevocation`、`TestAdminSignOutEndsItsDelegations`、`TestRoleRevocationAndDelegationRevocationRollBackTogether`。
- 排程發布（social 擁有排程）的授權失效有三個觸發點：撤回店家授權、撤銷管理員角色、治理撤銷單一 session；同 transaction 內一律「先取消排程、再鎖或改 delegation 的列」（social 在 delegation 之前鎖）。守門：`TestTriggersCancelSchedulesIncludingEndedSessions`、`TestRevokeAndScheduledJobDoNotDeadlock`、`platform/lockorder`。
- 第五個觸發點（A7-D25）：seller 的 `StoreSuspended`、`StoreClosed`、`StorePendingDeletion` 同 transaction 先取消該店的待發布排程、再結束進行中的 session（`EndDelegationsOfStore`，同登出的「結束」）；請求時發現店家不可代行只拒絕。守門：`TestStoreTriggersCancelSchedulesBeforeTouchingSessions`、`TestStoreSuspendedAndClosedEndThatStoresSessions`、`TestStoreNotDelegableAtRequestTimeRejectsWithoutRevoking`。規格：§3。
- 稽核（與寫入同 transaction 的 `SUCCEEDED` 與 `FAILED`、排程發布的重驗與稽核）的不變量在 `internal/audit/AGENTS.md`。代行寫入不由 delegation 開 transaction（A7-D26），`OnPostCreated` 等訂閱者在 social 的 transaction 內寫 `SUCCEEDED`（A7-D27）。
- `ORDERS_FULFILL`、`ORDERS_REFUND` 另要管理員角色的 `delegation.orders.*`，每個請求重算。守門：`TestFulfilmentNeedsBothTheStoreGrantAndTheAdminRole`。規格：§3。
- 開始代行要有 `delegation.sessions.create` 權限。守門：`TestStartDelegationRequiresTheCreatePermission`。
- 店家狀態只經 seller 的公開 API 讀取，`Deps.Seller` 必填，句子由 seller 提供。`Deps.Social` 必填（取消排程）。守門：`TestPreflightDenials`。規格：§5。

## 不負責

- 管理員身分與 Access 驗證：identity。identity 不 import delegation。
- 店家狀態、商品、貼文、訂單等業務資料：各資料擁有者；本模組只保存必要快照，店家狀態在需要時向 seller 讀取。
- HTTP 認證、限流與錯誤映射：`internal/httpapi`。

## 決策紀錄

從 account-service 沿用的每個機制、當時的決定與理由，以及與 account-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除前先讀那一列。相關 ADR：`docs/adr/2026-12-08-delegation-module-consolidated.md`（整合版）、`docs/adr/2026-09-25-row-identity-by-data-kind.md`（session ID 的型別）、`docs/adr/2026-10-04-admin-roles.md`（撤銷角色時撤銷進行中的代行）。
