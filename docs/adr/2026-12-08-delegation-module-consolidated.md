# 代行整個成為 delegation 模組：授權、session、稽核、排程與代行 Connect（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-09-27-delegation-module.md` 的原決策與 4 則修訂；原檔保留歷史）；「代行 Connect」的冪等（以稽核列判重、重播快照）由 `2026-12-11-single-store-scoped-idempotency-layer.md` 取代；代行憑證、交接碼與不可代出貨、退款由 `2026-12-22-delegation-own-admin-identity-and-order-actions.md` 取代 |
| 領域 | identity |
| 日期 | 2026-12-08 |
| 決定者 | Will（原決策 2026-09-27；修訂 2026-09-28、2026-11-15、2026-11-16（A7-D22、A7-D25、A7-D26、A7-D27）、2026-12-08（B4-6a2）） |
| 影響範圍 | `backend/internal/modules/delegation`、`backend/internal/httpapi/delegation`、資源模組的 `<模組>DelegatedService`（`httpapi/social`、`httpapi/catalog`）、`backend/internal/platform/delegatedactor`、`backend/internal/platform/events`、`internal/arch` 的依賴表 |
| 取代 | `2026-09-27-delegation-module.md` |
| 部分被取代 | 冪等雜湊與逐筆理由：`2026-12-10-delegation-reason-per-session-and-seller-activity-log.md`；「代行 Connect」段的 `<模組>DelegatedService` 一項：`2026-12-10-delegated-access-same-resource-service.md` |

> 本檔整合舊檔至今有效的決定；各段的原始方案比較、量到的事實與歷史脈絡見舊檔與本檔「重送回應」段。

## 脈絡

代行（平台管理員以代行 session 代表店家操作）原本資料在 identity、編排留給 A10。單體不建跨 schema FK（主計畫 ADR D3）、管理員登出與撤銷可以用同 transaction 的事件或直接呼叫達成、模組不是服務，所以拆開的理由都不成立。之後 A7 把代行貼文搬進單體的 Connect、B4 把代行商品搬進來，形成現在的單段稽核模型；B4-6a2 量到重送會讀資源目前的樣子（資源被刪回 NOT_FOUND、被改回改過的樣子），改由獨立的回應表回第一次的結果。

約束（仍成立）：模組之間不得形成依賴環、只 import 對方根套件（主計畫 ADR D2）；social 與 catalog 不得 import delegation；跨模組鎖由下往上、資源模組在 delegation 之前（單體規則 4）；transaction 由最上層 use case 開、外部呼叫不在 transaction 內（單體規則 3、5）；系統未上線，無相容性約束。

## 決策

### 模組邊界與資格

- 代行的授權、Operation Session、稽核與編排整個是 `delegation` 模組（schema `delegation`），依賴 identity、seller 與被代行的模組；identity 不依賴它。對管理員與店家只存 ID。
- 代行資格存在 `delegation.admin_eligibilities`；撤回資格與撤銷該管理員進行中的代行同一個 transaction，建立 session 時鎖住資格列。
- 後台登出（`IdentityAdminService.SignOut`）由 HTTP handler 直接呼叫 delegation **結束**管理員進行中的 session（`expires_at` 拉回現在，憑證立刻失效）；撤銷（`REVOKED`）只留給治理動作。
- 建立只提供 session 與 handoff code；兌換時以 `crypto/rand` 產生至少 256 bit 的 operation credential，資料庫只存 SHA-256；單句 CAS 清除 code hash 並寫入 credential hash，只接受尚無 credential 的 session。

### 排程發布（A7-D22）

- 排程屬於店家，存在 `social.post_schedules`；到點時 social 鎖貼文列後，依 `scheduled_by_kind` 呼叫組裝點注入的授權實作（依賴反轉：social 定義介面、`cmd/hawkr` 注入 delegation 的實作；缺實作時啟動失敗）。拒絕就把排程寫成 `CANCELED`（`AUTHORITY_LOST`）、不重試。
- delegation 的實作以不鎖的讀取判斷「現在還能開這個代行嗎」，與 `StartDelegation` 共用同一個授權述詞。
- 撤回店家授權、撤回資格、角色被撤、治理撤銷指定 session、店家停權／關閉／等待刪除五個觸發點，在同一個 transaction 內先取消該店待發布的代行排程，再改 delegation 的列。店家不可代行時結束（不撤銷）進行中的 session。
- 排程到點發布的稽核由 delegation 訂閱 `PostPublished{origin=SCHEDULED}` 寫單段 SUCCEEDED，`idempotency_key = "schedule:<schedule_id>"`。

### 代行 Connect（A7-D25、A7-D26、A7-D27）

- 〔2026-12-10 由 `2026-12-10-delegated-access-same-resource-service.md` 取代：代行與店主共用同一支資源 service〕資源模組擁有 service：`hawkr.<模組>.v1alpha1.<模組>DelegatedService`（`SocialDelegatedService`、`CatalogDelegatedService`）；delegation 只提供共用的 interceptor（`httpapi/delegation`）與稽核元件，不含資源專屬程式。
- interceptor 讀 `X-HK-Operation-Session`，`ResolveDelegation` 唯讀解析（解析不到回 `UNAUTHENTICATED`、只記安全 log），`AuthorizeDelegated` 授權（拒絕寫 FAILED），成功處理後才 `TouchDelegation` 順延閒置。宣告表與 service 方法一一對應，缺漏或多出不能啟動；目標店家只來自 session。
- `DelegatedWrite(ctx, caller, write, do)` 不開 transaction：(1) 以 `(session_id, request_id)` 偵測重送；(2) 檢查 session 此刻還能用並有能力；(3) 檢查店家此刻可代行；(4) 把代行者 `platform/delegatedactor.Actor` 當寫入方法的明確參數交給資源模組。
- 資源模組在自己的 transaction 內為每個成功的寫入發一般領域事件（店主寫入 Actor 是 nil），帶代行者時以 `PublishRequired(…, delegatedactor.AuditHandler)` 發布。delegation 在同一個 transaction 內核對店家與代行者、以 transaction 內讀到的 session 再檢查一次、確認店家可代行，寫一列單段 `SUCCEEDED` 稽核；任何一步失敗整個 rollback，所以「有 SUCCEEDED 稽核」等於「寫入成功」。能力與動作只有一個來源（`PostWriteFor` 等），訂閱者與宣告表都由它而來。
- 〔2026-12-10 由 `2026-12-10-delegation-reason-per-session-and-seller-activity-log.md` 修改：理由只記在 session，刪逐筆 `operation_reason`、`notify_seller`，冪等雜湊只含請求內容〕冪等：代行寫入必帶 `request_id`（UUIDv4，AIP-155），對到稽核表 `(session_id, idempotency_key)` 唯一鍵；內容相同不呼叫 `do`、回第一次的結果（見「重送回應」），內容不同回 `DenialIdempotencyKeyReused`；並行重送撞唯一鍵回 `ErrOperationKeyTaken` 後收斂成重送；FAILED 列沒有冪等鍵，不占用 `request_id`。
- 稽核模型：成功與失敗都留紀錄（OWASP Logging Cheat Sheet、NIST SP 800-53 AU-2）。被拒絕的請求（讀取也寫）與業務失敗另開 transaction 寫 `FAILED`，`failure_reason` 記拒絕代碼或 `ErrorReason` 值名；`biz_code` 只留給舊 gateway 兩段式 confirm，A10 刪除。成功的讀取不稽核；`DelegatedRead` 自己做一次 session 與能力檢查。
- 鎖順序：稽核寫入只有 INSERT 與對自己剛寫的列的 UPDATE；資源模組的列鎖在任何衝突的 delegation 列鎖之前。
- 店主側 `ListPendingSchedules`、`CancelPostSchedule` 讓店主看見並取消代行排的貼文（`OWNER_CANCELED`）。
- gateway 的兩段式 `RecordDelegationAuditIntent`、`ConfirmDelegationAudit` 留到 A10（代行訂單搬進單體時統一到這個模型），之後刪除。

### 重送回應（B4-6a2，2026-12-08）

- 考慮過：（A）獨立的重送回應表；（B）回應寫進稽核列的 `after_snapshot`、以列的特徵分辨要清的列；（C）同 B 但連舊兩階段流程的證據一起清；（D）連冪等判斷也搬出稽核表。B、C 在 session 結束後改寫稽核列，且舊兩階段流程把變更證據放在同一欄、模組規格 §6 寫它 confirm 後不變；D 讓兩張表各有一份冪等狀態，舊流程仍靠稽核表的唯一鍵。
- 決策：A（Will 2026-12-08）。業界做法是冪等回應與稽核紀錄分開存、各有保存期限（Stripe idempotency keys、Brandur Leach〈Implementing Stripe-like Idempotency Keys in Postgres〉、AWS Powertools Idempotency；稽核定案後不可改：OWASP Logging Cheat Sheet、NIST SP 800-53 AU-9）。
- catalog、social 的寫入事件帶寫入後的資源快照（`ProductWritten.Snapshot`、`PostWritten.Snapshot` 含排程時間、代行發布的 `PostPublished.Snapshot`）。delegation 的訂閱者在同一個 transaction 寫稽核列與 `delegation.operation_replays` 一列（主鍵兼外鍵 `audit_log_id`，`ON DELETE CASCADE`）；事件沒帶快照或快照 ID 與資源 ID 不符就拒寫，寫入跟著 rollback。重送是否成立、內容是否相同由稽核列判斷，回應只從回應表讀（`ReplayedSnapshot`），不讀資源。
- 回應只活在重送窗口：session 結束（`ended_at`、`REVOKED`、到期、閒置逾時）後，週期 job `delegation.delete_ended_replays` 每 15 分鐘刪除回應列；稽核列完全不動。回應列不在時照 Stripe「鍵過期就當新請求」重驗 session，被拒回 session 的拒絕；session 還能用卻沒有回應列是不變量被破壞，回內部錯誤。

## 後果

- A10 的代行訂單沿用同形：`OrderingDelegatedService`、寫入方法收 Actor、事件帶快照、同一張回應表；屆時舊兩階段流程與它的 `after_snapshot` 證據一起退場。
- delegation 要訂閱每個資源模組的每種代行寫入事件，代價是每個資源一份宣告表與 handler；共用的 interceptor 與稽核元件只有一份。
- FAILED 列不與業務寫入同 transaction，寫不進去只記 log。

## 撤銷條件

- 代行資料與身分資料出現必須同一個 transaction、而事件無法表達的寫入：重新評估模組邊界。
- 排程改成「只依建立當下的授權」，或 social 與 delegation 合併：重新評估排程授權的依賴反轉與鎖順序。
- 合規要求失敗列也不可遺失：FAILED 改為與拒絕同步寫入、失敗時拒絕請求。
- 重送範圍不再限於同一個 session：回應的保存期限改用新的重送窗口。A10 讓舊兩階段流程退場後，再評估稽核表的冪等唯一鍵與 D 的分離。

## 相關

- `docs/adr/2026-09-27-delegation-module.md`（原決策與修訂全文）
- `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social.md`（A7-D22、A7-D25、A7-D26、A7-D27）
- `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`（B4-6a2；計畫已刪除）
- `backend/docs/modules/delegation.md`
