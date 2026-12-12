# delegation 模組行為規格

本文是單體 `delegation` 模組行為的唯一來源。代行營運的授權、工作階段、操作稽核與管理員代行資格。

## 1. 範圍與公開介面

- 判定店家授權與管理員資格、建立與撤銷工作階段、核發 credential、兌換一次性 handoff code。
- 管理店家的代行授權及只追加的治理歷史（§4）。
- 記錄舊 gateway 的兩階段操作稽核與唯讀回看；操作理由與案件編號由工作階段提供（§6）。
- gateway 編排跨服務寫入，經 `internal/legacy/delegationservice` 呼叫模組的公開 API；舊契約的業務碼與文字映射在該轉接層。gateway、領域服務與兩個前端的代行行為見 [詳細設計書 56](../detailed-design/56-delegated-operations-detailed-design.md)。
- 根套件只組裝 `Module`、轉呼叫、公開 `internal/model` 的型別別名與事件。
- 模組沒有 `db/pub.sql`，不發布 `pub_*`。

## 2. 資料

六張表在 schema `delegation`（`db/schema.sql`），只保存 identity 的管理員 ID 與其他模組的帳號、店家 ID，不對其他 schema 下 FK；管理員身分資料由 identity 擁有，顯示資料經 identity 的公開 API 取得。

- `admin_eligibilities`：管理員代行資格，只存管理員 ID；沒有列即未開通。
- `delegated_operation_sessions`：操作者、對象、店家快照、理由、必填案件編號、能力與期限；credential、handoff code 只存雜湊。主鍵是 bigint IDENTITY（舊 gateway 與 admin 契約以數字 ID 指稱）。
- `seller_delegation_authorizations`：每店終生一列的授權；全域列有定義但營運不建立。
- `delegation_authorization_audit_logs`：授權治理歷史及冪等紀錄，只追加。
- `admin_operation_audit_logs`：先寫 PENDING intent、再以 CAS 確認一次；理由與案件編號按 `session_id` 從工作階段讀取，`resource_id` 原樣保存為 text。
- `admin_operation_audit_log_items`：批次動作的逐項記錄，隨稽核列保存。

TTL、閒置、handoff、分頁與保留天數是 `internal/model` 的常數，不是環境變數。

讀取模型：無。清單、時間線及摘要由本模組的表直接查詢。

## 3. 工作階段

- 狀態只儲存 `ACTIVE`、`REVOKED`（儲存的代碼一律 UPPER_SNAKE；舊 gRPC 與事件對外仍是小寫，由 legacy delegationservice 轉換）。hard 到期（1800 秒）與閒置到期（900 秒）在讀取時推導，所有「進行中」查詢都含兩個到期述詞。
- 結束代行把 `ended_at` 設為現在、`expires_at` 取 `LEAST(expires_at, 現在)`（不早於 `issued_at` 加一秒），`revision` 加一；對已終止的 session 重放是冪等。
- `revision` 只在結束與撤銷時增加；輪詢、活動延長與代行讀寫不改它。session 列永不硬刪，只有 `admin_eligibilities` 會 `DELETE`。
- 輪詢（`ResolveDelegation` 的 activity 為假）不延長閒置期限；代行資源的反查（activity 為真）才會延長。
- 管理員同時只代行一家、店家同時只被一位管理員代行，由 partial unique index 與寫入檢查守住。
- 建立只交付一次性 handoff code；handoff code 與 credential 都只存 SHA-256。兌換以一條 CAS 同時清掉 code 雜湊並寫入 credential 雜湊，credential 是兌換時以 CSPRNG 核發的 256 bit 隨機值。同一個 code 再兌換回 9282；已兌換 session 的同鍵重放只回摘要，不再發 code 或改寫雜湊。
- handoff code 與 credential 不進 log。
- 同一個冪等鍵併發建立共用一個 session；尚未兌換時的重放重簽 handoff code（新的雜湊與期限，不改 `revision`），已核發 credential 的列不重簽。
- 建立時，同一個 transaction 先結束同一管理員與同一店家已到期（hard 或閒置）卻仍佔著 partial unique index 的列，再檢查衝突。
- handoff code 有效 60 秒，前綴 `dhof_`；credential 前綴 `dops_`。
- 能力是封閉的九項；Go 規則與 DB CHECK 都拒絕履約、退款與金流能力。
- `display_code` 格式為 `OPS-` 加 13 碼 0-9A-Z，以 CSPRNG 產生，撞號重試。
- 建立工作階段必須提供 `case_reference`；沿用既有格式，長度 4–200、不得有首尾空白或控制字元，且至少含一個 ASCII 數字。
- 開始代行要有管理員角色的權限 `delegation.sessions.create`（`platform/adminperm`）：`StartDelegation` 在自己的 transaction 內以 identity 的 `AdminAllows`（`FOR SHARE`）檢查，沒有時回 `DenialAdminNotAllowlisted`（permission denied）。代行資格（`admin_eligibilities`）獨立於角色。

### 撤銷

- 模組自己寫入的 `revoke_reason` 是固定值（`internal/model` 的 `RevokeReason*`），DB 只有長度的 CHECK：撤回資格 `delegation_disabled`、撤回店家授權 `authorization_revoked`、撤銷管理員角色 `admin_role_revoked`。
- `RevokeDelegationSession` 的理由由呼叫端帶入（1–200 字）：gateway 在授權鏈第 8 項命中時帶 `store_not_operable`（`pkg/delegation`），人工撤銷帶操作者填的文字。
- 角色撤銷的 `revoked_by_admin_id` 是 NULL：系統因角色變動而撤銷，沒有操作者；誰撤的在 identity 的 `admin_role_events`。
- 後台登出是「結束」不是撤銷：`internal/httpapi/identity` 直接呼叫 `EndDelegationsOfAdmin`，結束管理員進行中的 session（`ended_at` 與 `expires_at` 夾值與 `EndDelegationSession` 相同，憑證立刻失效），不寫 `REVOKED`，也不取消排程。撤銷只留給治理動作（不再信任這個人或授權）。
- 排程發布的授權重驗與立即取消（A7-D22；社群貼文由 social 擁有，delegation 提供授權實作與取消呼叫）：到點時 social 的 job 鎖貼文列後問 `NewScheduleAuthorizer` 的實作，session 沒被撤銷（已結束或到期不擋）、session 的店家就是排程的店家，加上 `preflight` 與 `StartDelegation` 共用的授權述詞（資格、角色權限、店家可代行、授權有效且含 `posts.publish`；管理員不存在是拒絕不是錯誤），全部用不鎖的讀取（identity 的 `AdminAllowsNow`）；拒絕時排程轉 `AUTHORITY_LOST`。四個觸發點在同一個 transaction 內先取消排程、再改 delegation 的列：撤回店家授權（取消 → 鎖授權列 → 撤銷 session）、撤回代行資格與撤銷管理員角色（不鎖地列出該管理員未撤銷的 session → 取消 → 改資格列或撤銷 session）、治理撤銷單一 session（取消 → 改 session）。取消的範圍包含已結束的 session。
- 第五個授權失效的觸發點（A7-D25）：訂閱 seller 的 `StoreSuspended`、`StoreClosed`、`StorePendingDeletion`，在同一個 transaction 內先取消該店待發布的代行排程（`AUTHORITY_LOST`，social 的列在 delegation 之前鎖），再結束進行中的 session（`EndDelegationsOfStore`，`expires_at` 夾值同登出，不寫 `REVOKED`）。請求時發現店家不可代行（不存在、已關閉、等待刪除、停權）只拒絕，不撤銷也不結束 session。
- 撤回代行資格時，刪除資格與撤銷進行中的 session 在同一個 transaction，任一處失敗整個回滾。
- 訂閱 identity 的 `AdminRoleRevoked`（`OnAdminRoleRevoked`，組裝點 `newDelegation` 訂閱）：剩下的角色不再允許 `delegation.sessions.create` 時，在撤銷角色的同一個 transaction 撤銷該管理員進行中的代行。
- 撤銷保留較早的結束時間。

## 4. 店家授權

- 授權寫入與治理歷史同 transaction；撤回同時撤銷該店進行中的工作階段。
- 店家層級授權列一旦存在，即遮蔽全域列，無論它是否有效。
- 治理需要已開通資格的管理員；授權的店家必須存在。
- 授權的三處冪等鍵以唯一鍵與 `ON CONFLICT DO NOTHING` 守住；重放比對 action、resource 與 payload hash，不同 payload 回衝突。
- `revision` 僅在結束或撤銷時增加；授權寫入以互斥 CAS 判定。

## 5. 店家狀態

- 店家狀態由模組直接呼叫 seller 的公開 API 讀取（`Deps.Seller`，根套件的 `storeStateOf`）。`Deps.Seller` 必填，nil 時建構就 panic。
- 只讀店家的場合（運維子命令 `delegation-eligibility`、`admin-role` 與 characterization 測試）傳 `seller.NewReader(db, now)`，只要資料庫；`serve` 傳 seller 模組。
- 只有店家不存在是 `DenialStoreNotDelegable`（legacy 轉接層對應 9265）。已關閉的店家存在，狀態是 `Found` 加 `Closed`，拒絕是 `DenialStoreClosed`（9265 只在 legacy `bizCodes`）。
- 可營運與原因來自 seller 的 `StoreActionDelegate`（`Store.ActionUnavailableReasons`，由 `CapStorefrontWrite` 缺的條件對應：已關閉、等待刪除、停權）。等待刪除與停權是 `DenialStoreNotOperable`、9272。
- preflight 的標籤與 `StartDelegation` 被拒時的錯誤是 seller 給的句子（`seller.StoreActionUnavailableText`）；delegation 不自己寫這些句子，不可營運而沒有句子是內部錯誤。
- seller 的其他錯誤原樣傳出：不是拒絕，也沒有「讀不到」的狀態（seller 在行程內）。

## 6. 操作稽核

- 舊 gateway 的兩階段流程：寫入前先記 PENDING intent；confirm 只從 PENDING 轉移一次。沒有逐筆賣家通知，操作理由與案件編號由 intent 的 `session_id` 對應工作階段讀取；稽核列永不硬刪。
- 排程到點發布走單段稽核：delegation 訂閱 social 的 `PostPublished`（origin SCHEDULED、發起者種類 DELEGATION），在發布的同一個 transaction 寫一列 `SUCCEEDED`（`POST_PUBLISH`、`posts.publish`、`SCHEDULED`），冪等鍵 `schedule:<排程 ID>`，重送撞唯一鍵當成功；理由與案件編號由事件的工作階段 ID 讀取。四個取消觸發點的 session 以 social 的 `PendingSchedulerRefs`（目前有待發布代行排程的 session ID）與該管理員沒被撤銷的 session 求交集，不依 session 年齡截斷。
- 代行 Connect 的稽核（A7-D25；ADR `2026-12-08-delegation-module-consolidated`「代行 Connect」）：互動寫入由 social 在自己的 transaction 內發一般的貼文事件（A7-D26、A7-D27：代行者 `platform/delegatedactor` 是寫入方法的明確參數、事件的選用附帶資訊，delegation 不開外層 transaction），delegation 的訂閱者同 transaction 寫單段 `SUCCEEDED`（沒有冪等鍵，每次嘗試一列；重送由 API 層冪等紀錄回應，delegation 不查稽核表判重）；被拒絕的請求（能力不足、session 已失效、店家不可代行，含讀取）與寫入的業務失敗另開 transaction 寫 `FAILED`（沒有冪等鍵；`failure_reason` 是拒絕的代碼或業務失敗的 `ErrorReason` 值名、沒有原因是 `INTERNAL`，新路徑不寫數字 `biz_code`（它只留給 gateway 兩段式的過渡邊界）；讀取的 FAILED 用 `*_READ` 動作；憑證解析不到 session 不寫列、只記結構化安全 log；成功的讀取不稽核。gateway 的兩段式 intent／confirm 在 A10 統一到此模型後刪除。
- `origin=scheduled` 是排程執行的 intent（gateway 的兩階段路徑，不動）：session 已到期仍可寫入，已撤銷仍拒絕；只支援貼文、必須帶 `resourceId`；理由由相同 session 提供，找不到有效工作階段回 9279。
- 逐筆代行寫入不產生賣家通知；結束與撤銷也不發逐筆通知。session 結束摘要屬 B4-6b2f，不在本步實作。
- intent 需要可用的工作階段與有效輸入；冪等鍵綁定指令、資源與 payload。
- 批次上限 50。
- 動作（24 個）、原因碼與能力（11 個）都有 DB CHECK。`products.delete` 可以授予，但不在預設集合：沒有授權紀錄時 preflight 提供的能力是 `DefaultCapabilities()`（全部能力去掉 `products.delete`），要代行刪除必須在授權裡明確授予（D75）。
- 保留 730 天，只下發給畫面；清理是維運 SQL，不含 session。
- 代行 Connect 只有 API 層的單一冪等層（`platform/idempotency`，catalog 規格第 10 節「request_id」）：重送由冪等紀錄回應，delegation 不存重送回應，也沒有寫入後的資源快照。重播（成功與存下的錯誤都算）在冪等紀錄的 transaction 之外記一列 `REPLAYED` 稽核（`RecordDelegatedReplay`，D86；資源 ID、名稱、版本與批次品項複製自同店同 `request_id` 最早的 `SUCCEEDED` 列，所以庫存與批次的重播列也帶資源；第一次是失敗、沒有 `SUCCEEDED` 列時不複製，列仍寫出），被拒的嘗試與第一次執行的錯誤記 `FAILED`（`RecordDelegatedFailure`，用 `db.WithoutTx` 不隨外層回滾；`failure_reason` 是拒絕的代碼或錯誤的原因）。代行貼文重播的回應是第一次存下的回應，所以回應裡的 `audit_log_id` 指第一次的稽核列，重播自己的稽核列 ID 不回給 client。session 檢查在冪等層之前與寫入內各做一次。

## 7. 管理員代行資格

- 代行資格沒有後台畫面；營運以 `hawkr delegation-eligibility enable|disable` 呼叫 `SetAdminEligibility`，撤回時同步撤銷進行中的工作階段。
- 建立 session 時鎖住資格列，避免與撤回交錯後留下 active session。

## 8. 分頁

- 列表以 OFFSET 分頁並回總數；分頁參數經驗證，不截斷。

## 9. 商品的代行寫入與批次下架（B4-5d）

- 商品寫入事件（catalog 的 `ProductCreated`、`ProductUpdated`、`ProductPublished`、`ProductUnpublished`、`*Repeated`、`ProductsUnpublished`、`ProductDrafted`、`ProductDraftRepeated`、`ProductDeleted`、`ProductStockAdjusted`、`ProductStockSet`）由 `OnProduct*` 訂閱者以 `delegatedactor.AuditHandler` 具名訂閱，同 transaction 寫一列 SUCCEEDED（動作與能力由 `ProductWriteFor` 決定：建立、修改、調整與設定庫存 `products.write`，上下架、批次下架與轉草稿 `products.publish`，刪除 `products.delete`）；稽核列以 `session_id` 取得理由與案件編號，不發逐筆賣家通知。
- API 入口（B4-6b2a3，D74）：商品的代行走店主的 `SellerCatalogAppService`（catalog 規格第 9a 節）。`rpc.NewInterceptor` 收可代行的 App 方法集合（由各 httpapi 套件的代行宣告表組成）：帶 `X-HK-Operation-Session` 的 App 請求只有在集合內才略過帳號檢查，其餘回 `PERMISSION_DENIED`；`httpapi/delegation` 的 interceptor 掛在 App service 上時沒有標頭就照店主路徑，有標頭才以 `ResolveDelegation`、`AuthorizeDelegated` 解析出代行呼叫者。
- 批次下架（D29）：一個 `request_id` 一列 `PRODUCT_BATCH_UNPUBLISH`（`resource_id` 為 NULL、`resource_name` 是商品數）；商品逐項記在 `admin_operation_audit_log_items`（`resource_id`、名稱、請求版本、寫入後版本；已下架的項目兩個版本相同）。`DelegatedWriteResult.Items` 在重送時帶回第一次的清單。

