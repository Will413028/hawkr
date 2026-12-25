# delegation 模組行為規格

本文是單體 `delegation` 模組行為的唯一來源。代行營運的授權、工作階段、操作稽核。

## 1. 範圍與公開介面

- 判定店家授權與管理員的角色權限、建立、結束與撤銷工作階段。
- 管理店家的代行授權及只追加的治理歷史（§4）。
- 在與寫入同一個 transaction 記操作稽核並提供唯讀回看；操作理由與案件編號由工作階段提供（§6）。
- 工作區（website 的 `/adm`）的畫面行為見 §11。
- 根套件只組裝 `Module`、轉呼叫、公開 `internal/model` 的型別別名與事件。
- 模組沒有 `db/pub.sql`，不發布 `pub_*`。

## 2. 資料

五張表在 schema `delegation`（`db/schema.sql`），只保存 identity 的管理員 ID 與其他模組的帳號、店家 ID，不對其他 schema 下 FK；管理員身分資料由 identity 擁有，顯示資料經 identity 的公開 API 取得。

- `delegated_operation_sessions`：操作者、對象、店家快照、理由、必填案件編號、能力與期限。主鍵是應用端產生的 UUIDv7（稽核列的 `session_id` 同型別）；對外契約以字串指稱。
- `seller_delegation_authorizations`：每店終生一列的授權。
- `delegation_authorization_audit_logs`：授權治理歷史，只追加。
- `admin_operation_audit_logs`：每列寫入時就是最終結果（`SUCCEEDED`、`FAILED`、`REPLAYED`），沒有待確認狀態，寫入後不改；理由與案件編號按 `session_id` 從工作階段讀取，`resource_id` 原樣保存為 text。
- `admin_operation_audit_log_items`：批次動作的逐項記錄，隨稽核列保存。

TTL、閒置、分頁與保留天數是 `internal/model` 的常數，不是環境變數。

讀取模型：無。清單、時間線及摘要由本模組的表直接查詢。

## 3. 工作階段

- 狀態只儲存 `ACTIVE`、`REVOKED`（儲存的代碼一律 UPPER_SNAKE）。hard 到期（1800 秒）與閒置到期（900 秒）在讀取時推導（掃描寫入 `ended_at` 之前也是），所有「進行中」查詢都含兩個到期述詞。
- 結束代行把 `ended_at` 設為現在、`revision` 加一，`expires_at` 保留建立時的值（是否進行中看 `status` 與 `ended_at`）；對已終止的 session 重放是冪等。
- 結束只有一個轉移點（B4-6b2f，D94）：`FinishDelegationSessions` 以 `WHERE status = 'ACTIVE' AND ended_at IS NULL` 一次性轉移，同 transaction 寫 `end_reason` 並發 `delegation.SessionEnded`；對已結束的 session 再結束回 0 列、不再發事件。主動結束、登出、店家不可代行、撤銷、撤回角色或資格、撤回店家授權、到期七條路徑都經它，`TestOnlyFinishWritesEndedAt` 守住查詢檔只有它寫 `ended_at`。事後撤銷已結束的 session 只把狀態改 `REVOKED`（`MarkEndedDelegationRevoked`），不改 `end_reason`、不再發事件。（ADR `docs/adr/2026-12-13-delegation-session-end-state-machine.md`）
- `end_reason` 儲存細：`ENDED_BY_OPERATOR`、`OPERATOR_SIGNED_OUT`、`STORE_UNAVAILABLE`、`REVOKED`、`OPERATOR_DEAUTHORIZED`、`STORE_AUTHORIZATION_REVOKED`、`EXPIRED`、`IDLE_EXPIRED`（DB CHECK 與 `ended_at` 同有同無）；到期以掃描寫入，`ended_at` 是 `LEAST(expires_at, last_active_at + 900 秒)`。
- 到期掃描：river periodic job `delegation.expire_sessions` 每 1 分鐘（`RunOnStart`）呼叫 `SweepExpiredDelegations`，把已到期（hard 或閒置）且 `ended_at` 為空的 session 走同一個 finish。掃描停擺只延遲摘要，請求仍由讀取時推導的到期擋住。
- `revision` 只在結束與撤銷時增加；輪詢、活動延長與代行讀寫不改它。session 列永不硬刪。
- 代行身分沒有自己的憑證：管理員身分只來自已驗證的後台身分，工作階段以 `id` 加 `actor_admin_id` 查詢。代行請求帶 `X-Delegation-Session: <工作階段 ID>`；ID 不是秘密。別人的、不存在的與格式不對的（不是 36 字元的 UUID）回同一個 `NOT_FOUND`。排程保存的發起者 ref 是工作階段 ID 字串；不是 UUID 的 ref 視為工作階段不存在，到點時排程以授權失效取消。管理端請求欄位的 `session_id` 不是 UUID 時回 `INVALID_ARGUMENT`。
- `GetSession` 不延長閒置期限；代行資源的請求（讀與寫）才以 `TouchDelegation` 延長。
- 管理員同時只代行一家、店家同時只被一位管理員代行，由 partial unique index 與寫入檢查守住。
- `StartDelegation` 只回工作階段；沒有交接碼，後台直接開 `<工作區網域>/adm/{工作階段 ID}/products`。
- 模組不存開始代行的冪等鍵：重送由 API 層 `platform/idempotency` 回放第一次的回應。
- 建立時，同一個 transaction 先結束同一管理員與同一店家已到期（hard 或閒置）卻仍佔著 partial unique index 的列，再檢查衝突。
- 能力是封閉的十四項；金流能力只有 `ORDERS_REFUND`（涵蓋賣家取消訂單與主動退款，ADR `2026-12-23-delegated-refunds-execute-the-sellers-request`），履約只有 `ORDERS_FULFILL`（ADR `2026-12-22-delegation-own-admin-identity-and-order-actions` D4）。儲存碼與 proto enum 名去掉型別前綴後一致，一律 UPPER_SNAKE（`PRODUCTS_DELETE`、`MEDIA_UPLOAD`）。高風險只有刪除商品（`PRODUCT_DELETE`、能力 `PRODUCTS_DELETE`）、刪除貼文（`POST_DELETE`、能力 `POSTS_DELETE`，依賴 `POSTS_READ`）、出貨（`ORDER_SHIP`、能力 `ORDERS_FULFILL`，依賴 `ORDERS_READ`）、取消訂單（`ORDER_CANCEL`）與訂單退款（`ORDER_REFUND`，兩者能力 `ORDERS_REFUND`，依賴 `ORDERS_READ`）與揭露個資（`ORDER_PII_REVEAL`）；發布、下架、排程、取消排程（`POST_SCHEDULE_CANCEL`，能力 `POSTS_PUBLISH`，不論排程由誰建立）與轉草稿是中風險。
- 進行中的代行請求的有效能力是工作階段開始時的能力與「當下」授權能力的交集（D92，比照 AWS 在請求時評估權限）：模組對每個代行請求重讀店家的授權，授權不存在、已撤回或已過期時有效能力為空。調降授權因此立刻讓進行中的工作階段失去被移除的能力，該能力的請求回 `PERMISSION_DENIED`（`CAPABILITY_DENIED`，稽核記 `FAILED`）；調高授權不會讓進行中的工作階段多出能力（只取交集，不取聯集）。工作階段的儲存值仍是開始時的能力，治理畫面顯示的是儲存值。
- 有些能力另要管理員角色的權限（`internal/session` 的對照表：`ORDERS_FULFILL` 對 `delegation.orders.fulfill`、`ORDERS_REFUND` 對 `delegation.orders.refund`）：有效能力＝店家目前的授權 ∩ 管理員目前的角色 ∩ 開始時的能力。preflight（所以也包括開始）、每個代行請求與排程重驗都以工作階段的管理員當下的角色計算，不沿用開始時的結果；沒有對照的能力不受影響。目前只有全放行的 `OWNER` 角色。
- 代行出貨走店主的 `ShipOrder`：成功與出貨在同一個 transaction 寫一列 `SUCCEEDED`（`ORDER_SHIP`、資源是訂單號，不含收件人資料），被拒與失敗寫 `FAILED`，重送寫 `REPLAYED`；店主出貨不寫代行稽核。
- 代行取消走店主的 `CancelSellerOrder`（能力 `ORDERS_REFUND`）：取消、退款命令、店主通知意圖與一列 `SUCCEEDED`（`ORDER_CANCEL`、資源是訂單號；`changed_fields` 只記 `cancel_reason`「取消原因」，不含買家資料）在同一個 transaction；被拒與失敗寫 `FAILED`，重送寫 `REPLAYED`；店主取消不寫代行稽核、不通知店主。代行者的工作階段要求店家可代行，已涵蓋店主路徑的 `CapOrderContract`（店家未關閉）。
- 代行退款走店主的 `RefundSellerOrder`（能力 `ORDERS_REFUND`，訂單與金額規則同店主）：退款記錄、退款命令、店主通知意圖與一列 `SUCCEEDED`（`ORDER_REFUND`、資源是訂單號；`changed_fields` 記 `refund_reason`「退款原因」與 `refund_amount`「退款金額」，不含買家資料）在同一個 transaction；被拒與失敗寫 `FAILED`，重送寫 `REPLAYED`；店主退款不寫代行稽核、不通知店主。售後案件的方法全部不可代行。
- `display_code` 格式為 `OPS-` 加 13 碼 0-9A-Z，以 CSPRNG 產生，撞號重試。
- 建立工作階段必須提供 `case_reference`；沿用既有格式，長度 4–200、不得有首尾空白或控制字元，且至少含一個 ASCII 數字。
- 開始代行時指定時長 `ttl_seconds`，1–1800 秒；後台提供 5、10、15、30 分鐘。
- 開始代行要有管理員角色的權限 `delegation.sessions.create`（`platform/adminperm`）：`StartDelegation` 在自己的 transaction 內以 identity 的 `AdminAllows`（`FOR SHARE`）檢查，沒有時回 `DenialAdminNotAllowlisted`（permission denied）。角色權限是管理員能否代行的唯一條件；找不到管理員或沒有權限，preflight 與排程重驗都回同一個拒絕。

### 撤銷

- 模組自己寫入的 `revoke_reason` 是固定值（`internal/model` 的 `RevokeReason*`），DB 只有長度的 CHECK：撤回店家授權 `authorization_revoked`、撤銷管理員角色 `admin_role_revoked`。
- `RevokeDelegationSession` 的理由由呼叫端帶入（1–200 字），是操作者填的文字。
- 角色撤銷的 `revoked_by_admin_id` 是 NULL：系統因角色變動而撤銷，沒有操作者；誰撤的在 identity 的 `admin_role_events`。
- 後台登出是「結束」不是撤銷：`internal/httpapi/identity` 直接呼叫 `EndDelegationsOfAdmin`，結束管理員進行中的 session（寫 `ended_at`，與 `EndOwnDelegationSession` 相同，之後的代行請求立即被拒），不寫 `REVOKED`，也不取消排程。撤銷只留給治理動作（不再信任這個人或授權）。
- 排程發布的授權重驗與立即取消（A7-D22；社群貼文由 social 擁有，delegation 提供授權實作與取消呼叫）：代行排程的工作 `delegation.publish_scheduled` 由本模組收到 `PostScheduled` 時排入，到點時經 social 鎖貼文列後判斷授權：session 沒被撤銷（已結束或到期不擋）、session 的店家就是排程的店家，加上 `preflight` 與 `StartDelegation` 共用的授權述詞（角色權限、店家可代行、授權有效且含 `posts.publish`；管理員不存在是拒絕不是錯誤），全部用不鎖的讀取（identity 的 `AdminAllowsNow`）；拒絕時排程轉 `AUTHORITY_LOST`。三個觸發點在同一個 transaction 內先取消排程、再改 delegation 的列：撤回店家授權（取消 → 鎖授權列 → 撤銷 session）、撤銷管理員角色（不鎖地列出該管理員未撤銷的 session → 取消 → 撤銷 session）、治理撤銷單一 session（取消 → 改 session）。取消的範圍包含已結束的 session。
- 第四個授權失效的觸發點（A7-D25）：訂閱 seller 的 `StoreSuspended`、`StoreClosed`、`StoreClosing`，在同一個 transaction 內先取消該店待發布的代行排程（`AUTHORITY_LOST`，social 的列在 delegation 之前鎖），再結束進行中的 session（`EndDelegationsOfStore`，同登出，不寫 `REVOKED`）。請求時發現店家不可代行（不存在、已關閉、關閉中、停權）只拒絕，不撤銷也不結束 session。店家回到營業（`StoreResumed`）時，結束的授權與取消的排程不恢復。
- 撤銷管理員角色時，刪除角色列與撤銷進行中的 session 在同一個 transaction，任一處失敗整個回滾。
- 訂閱 identity 的 `AdminRoleRevoked`（`OnAdminRoleRevoked`，組裝點 `newDelegation` 訂閱）：剩下的角色不再允許 `delegation.sessions.create` 時，在撤銷角色的同一個 transaction 撤銷該管理員進行中的代行。
- 撤銷保留較早的結束時間。

## 4. 店家授權

- 授權寫入與治理歷史同 transaction；撤回同時撤銷該店進行中的工作階段。
- 授權一律屬於一家店，沒有全平台授權。
- 含 `ORDERS_REFUND` 的授權，依據必須是賣家同意的（`CONTRACT` 或 `TICKET`）；`PLATFORM_POLICY` 回 `INVALID_ARGUMENT`。開通、重新開通與調整共用同一個檢查，改依據或加能力都不能繞過。
- 調整授權是整份取代：依據、依據編號、能力與到期時間都以這次送出的值為準。沒帶 `effective_until` 就是無期限，所以呼叫端要送回不想改的到期時間。
- 治理方法的權限由入口依角色宣告把關（`httpapi/adminauth`），模組只要求管理員身分；授權的店家必須存在。
- 授權的開通、調整與撤回不存冪等鍵：重送由 API 層 `platform/idempotency` 回放；對已開通的店家再開通回 `AUTHORIZATION_ALREADY_ACTIVE`，對已撤回的授權再撤回回 `already_revoked` 而不寫新歷史。
- `revision` 僅在結束或撤銷時增加；授權寫入以互斥 CAS 判定。

## 5. 店家狀態

- 店家狀態由模組直接呼叫 seller 的公開 API 讀取（`Deps.Seller`，根套件的 `storeStateOf`）。`Deps.Seller` 必填，nil 時建構就 panic。
- 只讀店家的場合（運維子命令 `admin-role` 與 characterization 測試）傳 `seller.NewReader(db, now)`，只要資料庫；`serve` 傳 seller 模組。
- 只有店家不存在是 `DenialStoreNotDelegable`。已關閉的店家存在，狀態是 `Found` 加 `Closed`，拒絕是 `DenialStoreClosed`。
- 可營運與原因來自 seller 的 `StoreActionDelegate`（`Store.ActionUnavailableReasons`，由 `CapStorefrontWrite` 缺的條件對應：已關閉、關閉中、停權）。關閉中與停權是 `DenialStoreNotOperable`。
- preflight 的標籤與 `StartDelegation` 被拒時的錯誤是 seller 給的句子（`seller.StoreActionUnavailableText`）；delegation 不自己寫這些句子，不可營運而沒有句子是內部錯誤。
- seller 的其他錯誤原樣傳出：不是拒絕，也沒有「讀不到」的狀態（seller 在行程內）。

## 6. 操作稽核

- 稽核只有一種寫法：與它描述的寫入或讀取在同一個 transaction 記一列；拒絕與業務失敗另開 transaction 記一列。沒有逐筆賣家通知，操作理由與案件編號由 `session_id` 對應工作階段讀取；稽核列只在超過保留期後由清理工作刪除（見下）。
- 商品與貼文的建立與修改，稽核只記資源 ID、名稱與寫入後的版本，不記改了哪些欄位；庫存的調整與設定另記規格與前後數量。稽核列存 user agent，不存 IP。
- 排程到點發布走單段稽核：delegation 訂閱 social 的 `PostPublished`（origin SCHEDULED、發起者種類 DELEGATION），在發布的同一個 transaction 寫一列 `SUCCEEDED`（`POST_PUBLISH`、`POSTS_PUBLISH`、`SCHEDULED`），`request_id` 與 correlation 是 `schedule:<排程 ID>`；稽核表沒有唯一約束，只寫一列靠 social 排程 job 鎖列並檢查排程仍是 `PENDING`；理由與案件編號由事件的工作階段 ID 讀取。四個取消觸發點的 session 以 social 的 `PendingSchedulerRefs`（目前有待發布代行排程的 session ID）與該管理員沒被撤銷的 session 求交集，不依 session 年齡截斷。
- 店面寫入的代行：`UpdateMyStore` 能力 `STOREFRONT_WRITE`、稽核動作 `STOREFRONT_UPDATE`。一次更新一列（文字、logo、封面同一列），`changed_fields` 列出變更欄位的名稱與標籤（`logo`、`cover` 在內），所有欄位都不記前後值；沒有任何變更也寫一列、`changed_fields` 空。`resource_id` 是店家 ID、`resource_name` 是店名。聯絡人三欄代行不能讀也不能改（seller 規格 §3）；指到它們的請求寫 `FAILED`。冪等鍵與店主共用，回應一律在讀出冪等紀錄之後拿掉聯絡人三欄。原本的 logo、封面兩個獨立動作已移除，舊列由 migration 改為 `STOREFRONT_UPDATE`。
- 代行 Connect 的稽核（A7-D25；ADR `2026-12-08-delegation-module-consolidated`「代行 Connect」）：互動寫入由 social 在自己的 transaction 內發一般的貼文事件（A7-D26、A7-D27：代行者 `platform/delegatedactor` 是寫入方法的明確參數、事件的選用附帶資訊，delegation 不開外層 transaction），delegation 的訂閱者同 transaction 寫單段 `SUCCEEDED`（每次嘗試一列；重送由 API 層冪等紀錄回應，delegation 不查稽核表判重）；被拒絕的請求（能力不足、session 已失效、店家不可代行，含讀取）與讀取、寫入的業務失敗另開 transaction 寫 `FAILED`（`failure_reason` 是拒絕的代碼或業務失敗的 `ErrorReason` 值名、沒有原因是 `INTERNAL`；讀取的 FAILED 用 `*_READ` 動作；工作階段不是呼叫者本人的不寫列、只記結構化安全 log；成功的讀取也寫一列 `SUCCEEDED`（見「動作數」一條）。
- 除代行取消訂單與代行退款（通知店主，見 notification 規格 §2.1）外，逐筆代行寫入不產生賣家通知；結束與撤銷也不發逐筆通知。session 結束摘要見第 10 節。
- 記成功需要可用的工作階段、工作階段擁有的能力與有效輸入（`request_id` 必填）。請求內容的比對只在冪等層，稽核列不存內容雜湊。
- 商品批次的項目上限 50。
- 動作（26 個）、原因碼與能力（14 個）都有 DB CHECK。`products.delete`、`posts.delete`、`ORDERS_FULFILL`、`ORDERS_REFUND` 可以授予，但不在預設集合：沒有授權紀錄時 preflight 提供的能力是 `DefaultCapabilities()`（全部能力去掉 `products.delete`、`posts.delete`、`ORDERS_FULFILL` 與 `ORDERS_REFUND`），要代行刪除、出貨或取消退款必須在授權裡明確授予（D75）。
- 稽核列保留 730 天（`DelegationAuditRetentionDays`，後台畫面顯示同一個常數；ADR `docs/adr/2026-12-23-delegation-audit-retention-job.md`）。river periodic job `delegation.purge_audit_logs` 每日一次（`RunOnStart`）分批（每批 500 列，`AuditPurgeBatch`）刪除 `created_at` 早於 730 天的 `admin_operation_audit_logs` 與其逐項記錄；剛好 730 天的列保留。目標店家、或賣家帳號被依法保留的列也保留，解除後下次清除。session、授權與授權治理歷史不刪。開始時間早於保留期截止點（與清理工作同一個常數與時鐘）的 session，賣家的工作階段與後台摘要帶 `records_expired`；畫面以一行保留期說明取代動作數與清單，不把清理後的 0 呈現成沒有動作。天數由回應的 `audit_retention_days` 給 client。
- 代行 Connect 只有 API 層的單一冪等層（`platform/idempotency`，catalog 規格第 10 節「request_id」）：重送由冪等紀錄回應，delegation 不存重送回應，也沒有寫入後的資源快照。重播（成功與存下的錯誤都算）在冪等紀錄的 transaction 之外記一列 `REPLAYED` 稽核（`RecordDelegatedReplay`，D86；資源 ID、名稱、版本與批次品項複製自同店同 `request_id` 最早的 `SUCCEEDED` 列，所以庫存與批次的重播列也帶資源；第一次是失敗、沒有 `SUCCEEDED` 列時不複製，列仍寫出），被拒的嘗試與第一次執行的錯誤記 `FAILED`（`RecordDelegatedFailure`，用 `db.WithoutTx` 不隨外層回滾；`failure_reason` 是拒絕的代碼或錯誤的原因）。代行貼文重播的回應是第一次存下的回應，代行寫入的回應不帶稽核列 ID。session 檢查在冪等層之前與寫入內各做一次。

## 7. 分頁

- 治理 Connect 的四個列表（工作階段、稽核、授權、授權歷史）以 `(created_at, id)` 的 keyset 游標分頁（`DelegationPaging.After`，查詢條件 `(created_at, id) < (游標)`，排序新到舊），仍回 `total_size`。`page_token` 綁定方法與篩選條件，換條件重用回 `INVALID_ARGUMENT`；`page_size` 預設 20、上限 50。

## 8. 商品的代行寫入與批次下架（B4-5d）

- 商品寫入事件（catalog 的 `ProductCreated`、`ProductUpdated`、`ProductPublished`、`ProductUnpublished`、`*Repeated`、`ProductsUnpublished`、`ProductDrafted`、`ProductDraftRepeated`、`ProductDeleted`、`ProductStockAdjusted`、`ProductStockSet`）由 `OnProduct*` 訂閱者以 `delegatedactor.AuditHandler` 具名訂閱，同 transaction 寫一列 SUCCEEDED（動作與能力由 `ProductWriteFor` 決定：建立、修改、調整與設定庫存 `products.write`，上下架、批次下架與轉草稿 `products.publish`，刪除 `products.delete`）；稽核列以 `session_id` 取得理由與案件編號，不發逐筆賣家通知。
- API 入口（B4-6b2a3，D74）：商品的代行走店主的 `SellerCatalogAppService`（catalog 規格第 9a 節）。`rpc.NewInterceptor` 收可代行的 App 方法集合（由各 httpapi 套件的代行宣告表組成）：帶 `X-Delegation-Session` 的 App 請求沒有登入回 `UNAUTHENTICATED`，不在集合內或不是管理員身分回 `PERMISSION_DENIED`，通過才略過帳號檢查；`httpapi/delegation` 的 interceptor 掛在 App service 上時沒有標頭就照店主路徑，有標頭才以 `OwnDelegationSession`、`TouchDelegation`、`AuthorizeDelegated` 解析出代行呼叫者。
- 店家讀取的代行（D18，ADR `2026-12-10-delegated-access-same-resource-service` 修訂「seller 收斂的觸發」）：`SellerAppService` 也有代行宣告表（`httpapi/seller` 的 `DelegatedDeclaration`，第四個 `httpapi/delegation` interceptor，掛在店主的 `acting` interceptor 之前）。可代行的是 `GetMyStore` 與 `UpdateMyStore`（寫入規則見下一條）。讀取：能力 `STOREFRONT_READ`、稽核動作 `STOREFRONT_READ`、資源種類 `storefront`，店家只取自 session，經 `httpdelegation.Read` 讀（成功的讀取依讀取稽核規則寫列，被拒絕的寫 `FAILED`），回應不含聯絡人姓名、手機與客服信箱；其餘方法全部登記為不可代行並寫明理由，缺一個方法啟動就失敗（`Declaration.check`），帶代行標頭呼叫不可代行的方法由 `rpc.NewInterceptor` 回 `PERMISSION_DENIED`，不會走到店主的帳號與店家解析。店主的能力表（`httpapi/seller/declaration.go` 的 `declarations`）不動，兩張表並存：前者回答店主帳號需要哪個店家能力，後者回答代行 session 能呼叫哪些方法。目的：代行的商品編輯器讀 `Store.currency_code`。
- 訂單讀取的代行：`OrderingAppService` 的 `ListSellerOrders`、`GetSellerOrder`、`GetSellerOrderStatusCounts`（能力 `ORDERS_READ`、動作 `ORDER_READ`）與代行專用的 `RevealRecipientContact`（`ORDERS_READ`、`ORDER_PII_REVEAL`）可代行；揭露同樣經 `httpdelegation.Read`，稽核寫不進去就不回資料。查詢或揭露自己失敗（例如別家店的訂單回 `NOT_FOUND`）寫一列帶訂單號的 `FAILED`，原錯誤照樣回傳；所有代行讀取（`*_READ` 與揭露）相同，`MEDIA_UPLOAD` 仍只記拒絕。遮罩規則見 `ordering/contract.md` §8.1。
- 批次下架（D29）：一個 `request_id` 一列 `PRODUCT_BATCH_UNPUBLISH`（`resource_id` 為 NULL、`resource_name` 是商品數）；商品逐項記在 `admin_operation_audit_log_items`（`resource_id`、名稱、請求版本、寫入後版本；已下架的項目兩個版本相同）。`DelegatedWriteResult.Items` 在重送時帶回第一次的清單。


## 9. 治理 Connect（B4-6b2a4ab）

- 後台的代行治理走 `hawkr.admin.delegation.v1alpha1.DelegationAdminService`，15 個方法：預檢（`PreflightDelegation`）、開始（`StartDelegation`）、工作階段列表與撤銷與摘要（`ListSessions`、`RevokeSession`、`GetSessionSummary`）、管理員本人工作階段的讀取與結束（`GetSession`、`EndSession`）、稽核列表（`ListAuditLogs`，可依工作階段、管理員、店家、動作、資源種類、結果與時間篩選）、能力目錄（`ListCapabilities`）、授權的列表、讀取、開通、調整、撤回與歷史（`ListAuthorizations`、`GetAuthorization`、`GrantAuthorization`、`UpdateAuthorization`、`RevokeAuthorization`、`ListAuthorizationHistory`）。
- 寫入（開始、開通、調整、撤回授權）帶 `request_id`（UUIDv4，必填），冪等走 API 層 `platform/idempotency`，鍵為（店家、方法加呼叫的管理員、`request_id`）：同一個 `request_id` 由同一位管理員重送回放第一次的回應，內容不同回 `INVALID_ARGUMENT`；不同管理員的同一個 `request_id` 互不相干。`request_id` 只寫進模組的 `request_id` 稽核欄。`RevokeSession` 沒有 `request_id`（撤銷以狀態判定冪等）。
- `StartDelegation` 只回工作階段（快取的回應裡沒有任何憑證）。
- `GetSession(session_id)` 與 `EndSession(session_id)` 只作用於呼叫者本人的工作階段，兩者都要求 `delegation.sessions.create`。查詢條件是 `id` 加 `actor_admin_id`；別人的與不存在回同一個 `NOT_FOUND`，內容相同。讀不到時記安全 log（`security_event=delegation_session_not_owned`，帶登入的管理員 ID、session ID、是否屬於他人，不含個資）。
- `GetSession` 回工作階段，`capabilities` 是目前有效的能力（開始時的能力與店家當下授權的交集，§3），不是進行中（已結束、已撤銷、到期或閒置逾時）時為空。它不延長閒置期限。
- `EndSession` 走 §3 的單一結束轉移（`end_reason` 為 `ENDED_BY_OPERATOR`），回結束後的工作階段。沒有 `request_id`，以狀態判定冪等：已結束或已撤銷的工作階段重送回成功與目前狀態，不改結束時間與原因、不再發事件；已到期但掃描尚未結束的工作階段在此時結束，原因記 `EXPIRED` 或 `IDLE_EXPIRED`，不記成操作者結束。契約標 `IDEMPOTENT`，client 可以自動重試。
- 每個寫入方法（含 `EndSession`）宣告為 `auditAudited`，在同一個 transaction 呼叫 `adminaudit.Record`（對象種類 `store` 或 `delegation_session`）；讀取方法是 `auditReadOnly`。新權限：`delegation.sessions.{preflight,list,get,revoke}`、`delegation.audit_logs.list`、`delegation.capabilities.list`、`delegation.authorizations.{list,get,create,update,revoke}`、`delegation.authorization_history.list`；開始沿用 `delegation.sessions.create`。
- 能力與稽核動作是 delegation 擁有的 proto enum（`hawkr.delegation.v1alpha1.Capability`、`AuditAction`）。儲存值是去掉型別前綴的 enum 名（能力 `PRODUCTS_DELETE`、稽核動作 `PRODUCT_DELETE`）：能力直接用 enum 名轉換，沒有對照表；稽核動作由 `httpapi/delegation` 的宣告表（`AuditActionDeclarations`）明列對應。（ADR `docs/adr/2026-12-11-delegation-governance-connect-enums.md`）
- 宣告表、proto enum、模組登錄表與資料庫 CHECK 必須一致：`CheckEnums` 比對前三者，`CheckStoredCodes` 另外讀 `pg_constraint` 比對 11 個 CHECK（動作、能力三處、資源種類、結果、風險、來源、理由、授權動作、稽核來源）。一致性只由 CI 測試守（`TestCheckStoredCodesAgainstTheRealConstraintsAndAfterTheyDrift` 對已 migrate 的 schema 跑、`TestEnumDeclarationsAgreeWithTheProtoAndTheModule`），不在啟動時讀資料庫；前提是 schema 與程式同一次部署。
- 能力目錄的風險與相依由模組的 `Capability.RiskLevel()` 與 `DependsOn()` 提供（原本只在舊 gateway）：`storefront.write` 依 `storefront.read`；`products.write` 依 `products.read`；`products.publish` 依 `products.read`、`products.write`；`posts.write` 依 `posts.read`；`posts.publish` 依 `posts.read`、`posts.write`；`products.delete` 不依賴其他能力。模組的 `ValidateCapabilities` 在開始、開通與調整三個入口強制，缺相依回 `INVALID_ARGUMENT`，handler 不重複檢查。調整授權不改工作階段儲存的能力，但進行中的請求以開始時的能力與當下授權的交集判斷（D92，見 §3）：調降立即生效，撤回授權仍會撤銷工作階段。
- 稽核回應不含 `resource_image_key`、`action_label`；動作文字由 uitext 目錄（`AuditAction`）提供，失敗文字是開放字串 `failure_reason`；`changed_fields[].label` 是儲存的資料。
- 預檢不允許時以 `PreflightDenial` enum 回原因（不再回 `denied_label` 文字），文字在 uitext 目錄；其餘拒絕沿用模組的錯誤文字。

## 10. 賣家代行活動頁與結束摘要（B4-6b2f，D76、D94）

- 賣家讀自己店家的代行紀錄走 `hawkr.delegation.v1alpha1.DelegationAppService`，兩個唯讀方法，沒有任何寫入方法：操作者與管理員不能關閉、刪除或修改這份紀錄。呼叫者必須是帳號（`PrincipalAccount`），管理員回 `PERMISSION_DENIED`；店家由呼叫者帳號的現任店家決定（`ActingStore`，能力 `CapAccountSelfRead`），請求沒有店家 ID 欄位，所以讀不到別家店。
- `ListMyDelegationSessions`：本店所有代行 session，新到舊（`created_at`、`id` 倒序），含進行中與已結束，不隱藏任何一筆。每筆帶管理員顯示名（`actor_display_name`，建立 session 時的快照，D76 顯示真名）、`reason`、`case_reference`、能力、`start_time`、`end_time`（進行中為空）、`state`、讀取、修改、揭露個資三個動作數。`state` 是粗分類：`ACTIVE`（進行中且未到期）、`ENDED`（`ENDED_BY_OPERATOR`、`OPERATOR_SIGNED_OUT`、`STORE_UNAVAILABLE`）、`EXPIRED`（`EXPIRED`、`IDLE_EXPIRED`，或已過期但掃描還沒寫入）、`REVOKED`（session 狀態為 `REVOKED`，含事後撤銷）。細的 `end_reason` 與 `revoke_reason` 不給賣家（`revoke_reason` 是管理員的自由文字，D94 B5）。
- `ListMyDelegationActions(session_id)`：該 session 內的動作，新到舊，含讀取與揭露（`ORDER_PII_REVEAL`），列出稽核結果為 `SUCCEEDED` 與 `FAILED` 的列（`REPLAYED` 不列）。每筆帶動作、能力、資源種類、資源 ID 與名稱、結果、時間；不帶變更前後內容、request_id、user agent。`session_id` 不屬於呼叫者的店家與不存在一樣回 `NOT_FOUND`。
- 分頁：兩個方法都是 token 分頁（`page_size` 預設 20、上限 50；`page_token` 不透明並綁定呼叫者的店家與 session，換店家或換 session 重用回 `INVALID_ARGUMENT`）；沒有總數。
- 動作數只算 `SUCCEEDED` 的稽核列：讀取（`AuditAction.IsRead()`，清單由 `ReadAuditActions()` 傳給查詢）、揭露（`ORDER_PII_REVEAL`）、修改（其餘）。成功的代行讀取在讀取成功後寫一列 `SUCCEEDED`：模組的讀取 RPC 共用 `httpdelegation.Read`；動作與能力取自方法宣告（`STOREFRONT_READ`、`PRODUCT_READ`、`POST_READ`、`ORDER_READ`）；單筆讀取（商品詳情、貼文詳情）帶被讀資源的 ID，列表與計數讀取不帶 ID，請求代碼取自 correlation（沒有則新產生），同一個請求一列、不聚合不抽樣；寫入失敗就整個讀取回錯誤、不交資料（失敗關閉）；讀取自己失敗只寫 `FAILED` 不寫成功列；`MEDIA_UPLOAD` 仍是只記拒絕的動作。讀取動作的標籤不再帶「（被拒絕）」，成功或被拒由結果欄區分。後台（admin）面的「操作數」（`DelegationAuditSummary` 的 `OperationCount`）與稽核清單預設都排除成功的 `*_READ` 列：操作數只算揭露與修改；清單在沒有指定 `action` 時不含成功的讀取，被拒絕的讀取（`FAILED`）照列，指定 `action` 為某個讀取動作時列出該動作的全部列；賣家面的讀取數不受影響。每次讀取一列，稽核表的寫入量隨讀取量成長；讀取列依同一個 730 天保留期清除，沒有抽樣。
- 後台的工作階段摘要（`GetSessionSummary`，後台稽核頁與工作區的結束對話框讀同一份）：時長、成功操作數、高風險成功操作數、失敗筆數 `failed_operation_count`，以及依動作代碼分組的成功筆數 `action_counts`（由 SQL 分組，讀取類 `*_READ` 不列入）。
- 結束摘要：`delegation.SessionEnded{EventID, OccurredAt, SessionID, StoreID, SellerAccountID, Reason, EndReason, ReadCount, ChangeCount, RevealCount}` 在 finish 的 transaction 內發布，notification 訂閱後建立型別 `delegation_session_ended` 的通知給該店（分類 `CategoryAccount`：站內與 email 不可關，推播可關；渠道站內、推播、email）。冪等鍵是 session ID，所以事件重送也只有一則。通知文字只寫「平台人員」、理由類別與三個動作數，不放姓名（參數快照不存第三方名稱）；讀取與揭露不另發通知。目前的 zh-TW 與 en 文字是暫時的開發者字串，深連結是 `/seller-center/delegation-activity`。

## 11. 工作區畫面（website 的 `/adm`）

- 介面文案不用「切換身分」「登入賣家帳號」這類說法：管理員全程用自己的身分。
- 側欄不列出錢包、店面預覽、通知、處置與措施、申訴與詢問、封鎖買家、代行紀錄與詢價（`DELEGATED_HIDDEN_HREFS`）。其他沒有開放代行的模組照常列出，點進去顯示不在本次代行授權範圍。
- 沒有某一區的讀取能力時，整頁顯示未授權；沒有寫入、發布或刪除能力時不顯示對應的操作。能力以工作階段回傳的為準，伺服器仍是唯一的授權判定。
- 店面、商品、貼文與訂單頁與店主是同一套畫面。差異：店面頁不顯示聯絡人姓名、手機與客服電子信箱（由店主維護）、登入資訊與關閉商店；訂單頁的收件資料與買家備註先遮罩，每次揭露都留稽核，也不顯示匯出、聯絡買家與預計轉入金額。
- 橫條的權限清單名稱取自共用文案目錄，依店面、商品、貼文、訂單與檔案分組。
- 儀表板的數字取自各清單方法的總數，沒有代行專用的統計；沒有讀取能力的區塊不查詢。
- 工作區每 30 秒、視窗重新取得焦點與重新連線時重讀工作階段。到期或撤銷後伺服器立即拒絕寫入，畫面最晚在下一次重讀時換成阻擋畫面，並清除代行的快取。
- 「返回 ADM」與「操作紀錄」只是導覽，不結束工作階段；只有「結束代行」會結束。工作區沒有管理員登出。
- 送出結束後立即停止寫入並清除快取。伺服器沒有確認結果時維持停止寫入，顯示可重試的阻擋畫面，不當作已結束。
- 結束成功後回到後台該店家的詳情頁；不知道店家時回後台的代行紀錄。
