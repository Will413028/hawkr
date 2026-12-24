# offboarding 模組

## 職責

帳號刪除與店家關閉的流程管理者：解析帳號、買家與店家，協調等待訂單了結、關閉參與者與刪除帳號，推進關閉中的店家；App、後台與訂單完成 consumer 共用公開 API。行為規格的唯一來源是 `backend/docs/modules/offboarding.md`。

## 擁有的資料

schema `offboarding`（`db/schema.sql`）：`deletion_requests`（流程狀態）、`request_attempts`（append-only 申請紀錄）；沒有跨 schema FK。讀取模型：無，公開 API 回傳流程 `State`。

## 發布的讀取介面

無。沒有 `db/pub.sql`，所以沒有 `pub_*`。唯一的讀取是 Go 的 `Reader.AccountsWithOpenRequest`（只需 `*db.DB`），形狀見 `backend/docs/modules/offboarding.md` §1。

## 模組內部結構

- 根套件宣告公開 API、`Orders`（`HasUnsettledOrders`，由 `ordering.Reader` 實作）與 `Ordering`（`ListPaidStoreOrderIDs`、`CancelTerminatedStoreOrder`，由 `ordering.Module` 實作）。
- `internal/request` 執行申請，`internal/model` 定義輸入與狀態，`internal/store` 是 sqlc 生成的查詢。
- 依賴 identity、buyer、seller、ordering；依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 不變量

- 訂單 port 失敗回 unavailable 且不寫入。守門：`TestOrdersErrorWritesNothing`。規格：§3。
- 不論申請者，店家都是參與者，同一個 transaction 關閉買家、店家與帳號（停權店家也一樣）。守門：`TestAdminRequestClosesStoreBuyerAndAccountTogether`、`TestOwnerRequestClosesStoreBuyerAndAccountTogether`、`TestAdminRequestDeletesSuspendedSeller`。規格：§4、§5。
- 店家的未結訂單與買家的一樣阻擋刪帳，查詢失敗 fail-closed，交易內店家換過就不寫入，沒有覆寫旗標。守門：`TestAdminRequestIsPendingWhileTheStoreHasOpenOrders`、`TestStoreOrdersErrorFailsClosed`、`TestStoreReplacedAfterTheSnapshotWritesNothing`、`TestStoreOpenedBetweenSnapshotAndTransactionWritesNothing`、`TestOwnerRequestIsPendingWhileTheStoreHasOpenOrders`。規格：§5。
- `CompletePending` 沒有待辦申請時不查訂單；兩側都了結才完成。守門：`TestCompletePendingWithoutARequestDoesNotQueryOrders`、`TestCompletePendingChecksTheStoreAfterTheBuyerSideClears`。規格：§6。
- 關閉中的店家只在鎖住後重查了結條件成立時關閉，一家失敗不擋其他家。守門：`TestReconcileClosesAClosingStoreOnlyOnceItsOrdersAreSettled`、`TestReconcileRechecksTheOrdersAfterLockingTheStore`、`TestOneFailingStoreDoesNotStopTheOthers`。規格：§6。
- 有店家沒有 SELLER、有 SELLER 沒有店家、帳號沒有現任買家，都回 internal 且不寫入。守門：`TestStoreWithoutSellerRoleIsInternalError`、`TestSellerRoleWithoutStoreIsInternalError`、`TestAccountWithoutBuyerIsInternalError`。規格：§3、§5。
- 申請進入等待時帳號同交易進入 PENDING_DELETION，等待期間不能開店，等待中的店家不能自己關店。守門：`TestStoreCannotOpenWhileAccountPendingDeletion`、`TestPendingStoreCannotBeClosedOrReplacedByOwner`、`TestAdminPendingIncludesStoreAndCompletesIt`。規格：§3、§5。
- 申請列的讀取不鎖列（單體規則 4：自己的列排在買家、店家之後）；已刪除帳號沒有帳號列可鎖，並行完成同一筆待辦時 `completeRequest` 把 0 列當成已完成。守門：`TestCompletePendingOnDeletedAccountToleratesConcurrentCompletion`。
- 同帳號只有一筆 PENDING_ORDERS（DB partial UNIQUE，交易內先 `identity.LockAccount` 序列化），每次受理追加 attempt。守門：`TestPendingRequestUniqueAndRepeatedRequest`、`TestConcurrentRequestsReuseOneProcessRow`、`TestAdminAttemptAfterOwnerPendingIsRecorded`、`TestRequestConstraints`（DB CHECK）。規格：§2、§3、§7。
- 未結訂單在受理的 transaction 內、鎖住帳號、買家與店家之後查；交易前讀到的店家或 SELLER 與交易內不同就不寫入。守門：`TestAnOrderPlacedWhileTheAccountIsBeingDeletedIsNeverOrphaned`、`TestStoreOpenedBetweenSnapshotAndTransactionWritesNothing`、`TestSellerGrantedBeforeTransactionLockIsNotDeleted`。規格：§7。
- 關閉買家只有本模組一條路徑，鎖順序帳號列、買家列、店家列、上層模組；刪帳同時檢查帳號已刪與買家已關。守門：`TestDeletionLocksBuyerAndSellerBeforeSocialRows`、`TestRequestClosedDeletesAccountAndCompletes`、`TestCompletePendingChecksOrdersAgain`。規格：§7。
- 買家刪帳時兩個方向的封鎖都刪。守門：`TestRequestClosedDeletesBlocksInBothDirections`。規格：§7。
- 帳號只由本模組刪除；推進以店為單位的 job，刪帳完成另一個 job，每小時掃描只入列補漏。守門：`TestEnteringClosingAndEndingOrdersEnqueueTheAdvance`、`TestAPaymentAfterTheTerminationEnqueuesTheAdvance`、`TestOneStoreFailingLeavesTheOtherStoresAndDeletionsAlone`、`TestReconcileBatchesAndContinuesAfterError`。規格：§6。
- 管理員的理由由本模組驗證與正規化。守門：`TestDeleteAccountValidatesItsInput`（httpapi/seller）、DB CHECK `request_attempts_reason_check`。規格：§8。

## 不負責

- buyer stint、PII 與收藏等清理：buyer 模組。
- 帳號的 SELLER 角色、墓碑與登入 session 的刪除：identity 模組。
- 訂單是否未結的判斷：ordering。
- Connect、legacy consumer 與後台路由：各入口及 `cmd` 組裝。

## 決策紀錄

從舊服務沿用的每個機制、當時的決定與理由，以及與舊服務的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。相關 ADR：`docs/adr/2026-12-24-offboarding-process-manager-consolidated.md`（流程管理者放置、關閉買家只由本模組編排、等待刪除是 identity 保存的帳號狀態）、`docs/adr/2026-09-30-account-created-provisions-buyer.md`（帳號活著 ⇔ 買家活著）。
