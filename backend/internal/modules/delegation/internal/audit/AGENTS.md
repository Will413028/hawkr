# delegation/internal/audit

代行操作的稽核：與寫入同一個 transaction 記的 `SUCCEEDED` 與 `FAILED`、排程到點發布的稽核與回看。

## 不變量

- 到點重驗與 `StartDelegation` 共用 `internal/session/authority.go` 的授權述詞，全部不鎖的讀取，session 只擋 `REVOKED`；單段 `SUCCEEDED` 稽核由 `OnPostPublished` 在發布的 transaction 內寫，`request_id` 是 `schedule:<排程 ID>`；稽核表沒有唯一約束，一列靠 social 排程 job 的列鎖與 `PENDING` 檢查。守門：`TestAuthorityLostByDirectDataChangeCancelsAtRun`、`TestScheduledPublishOfAnEndedSessionPublishesWithOneSucceededAudit`。規格：§3、§6。
- 代行步驟（`Begin…`、`Complete…`、`AuthorizeDelegated`；A7-D26、A7-D27）不開 transaction，也不判重送：重送由 API 層的 `platform/idempotency` 處理，寫入步驟在它的 transaction 內執行。`BeginDelegatedWrite` 先重驗 session 與店家，預先產生稽核 ID 經 `delegatedactor.Actor.AuditID` 交給資源模組；資源模組在自己的 transaction 內發帶代行者的一般事件，訂閱者（`OnPostCreated` 等）依事件種類決定動作與能力、呼叫 `RecordOperation` 以那個 ID 寫單段 `SUCCEEDED`；`CompleteDelegatedWrite` 以 ID 確認稽核列存在，不在就是內部錯誤。規格：§6。
- 上一條的守門：`TestDelegatedWriteRechecksSessionAndCapabilityBeforeTheWrite`、`TestDelegatedWritePassesTheActorAndReturnsThisWritesAuditRow`、`TestDelegatedWriteWithoutAnAuditRowIsAnInternalError`、`TestPostWriteSubscribersMapEachEventKindToItsAuditActionAndCapability`、`TestPublishRequiredFailsClosedWithoutTheNamedHandler`。
- 代行寫入的成功與失敗列：每次嘗試一列：執行是 `SUCCEEDED`，重播（含重播存下的錯誤，D86）是 `REPLAYED`，拒絕與業務失敗以 `db.WithoutTx` 另開 transaction 寫 `FAILED`，`failure_reason` 是拒絕的代碼、`ErrorReason` 或 `INTERNAL`（`model.FailureReasonOf`）。守門：`TestEveryDelegatedPostWriteLeavesOneSucceededAuditRow`、`TestSocialFailureLeavesNoSucceededRowButAFailedRow`、`TestRecordDelegatedFailureAndReplayEachWriteOneRow`、`TestFailureReasonOfClassifiesTheCause`、`TestFailureReasonCheckRejectsUnknownCodes`。規格：§6。
- 稽核列寫入時就是最終結果，不發逐筆代行操作通知。守門：`TestRecordedOperationCarriesTheOutcomeAndSessionReason`、`TestOperationAuditRequiresAUsableSessionAndAValidInput`。規格：§6。
- 商品的代行寫入同貼文（`OnProductCreated` 等，能力與動作由 `ProductWriteFor` 一處決定）；批次下架（D29）是一個 `ProductsUnpublished` 事件、一列 `PRODUCT_BATCH_UNPUBLISH`（`resource_id` 為 NULL、名稱是商品數）加 `admin_operation_audit_log_items` 的逐項記錄（版本前後）。守門：`TestBatchUnpublishWritesOneAuditRowWithItsItems`、`TestBatchUnpublishConflictWritesNothingAndTheRetryRecordsOneRow`、`TestMissingProductCapabilityIsRejectedForEveryWriteAndLeavesFailedRows`。
- 不存重送回應與重播快照：重送由 API 層冪等紀錄回應；`RecordReplay` 寫的 `REPLAYED` 列複製同店同 `request_id` 最早一列 `SUCCEEDED` 的資源、名稱、版本與批次品項。
