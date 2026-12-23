# delegation 模組的沿用盤點

從 account-service 沿用的每個機制重新判斷的結論（遷移計畫「模組完成的定義」），以及與 account-service 的差異。模組現行的職責、資料與不變量在同目錄的 `AGENTS.md`，行為規格在 `backend/docs/modules/delegation.md`。

## 沿用盤點

每列重新檢查 account-service 的前提。設計書 56 的業務不變量仍有效；單體歸屬、FK、ID 與事件依較新的 ADR。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 管理員操作稽核與 session 建立時的 IP 欄 | 管理員操作需要逐次 IP 證據 | 不成立：決定不記錄，兩欄沒有寫入值 | 無寫入端的資料欄不建立；登入時 IP 可由 Access 紀錄查詢 | 刪除 `client_ip` 與 `create_client_ip` 欄、舊 proto 欄位及 UI 的 IP 顯示。 |
| 四表 TSID、session ID 為十進位 | 單一發號者，舊端讀 bigint | 前者不成立，後者仍成立 | UUIDv7；排序用時間加 ID | 四表都用應用端產生的 UUIDv7；session ID 在數字消費端退場後（A10 步驟 4）由 bigint IDENTITY 換成 UUIDv7。 |
| `display_code` 從 ID 推導 | ID 不可列舉 | IDENTITY 不成立 | 隨機、不透明且 UNIQUE 的顯示碼 | 保留 `OPS-` 加 13 碼格式，以 CSPRNG 產生、撞號重試。 |
| credential 的核發時機與儲存 | 建立與兌換分屬不同 host | 不成立：管理員身分本身就能在工作區網域出示 | 代理操作沿用登入者自己的身分（ADR `2026-12-22-delegation-own-admin-identity-and-order-actions`） | 沒有 credential、兌換與其欄位；代行請求是管理員 Bearer 加工作階段 ID，以 `id` 加 `actor_admin_id` 查詢。 |
| 一次性 handoff code 用七述詞 CAS | 跨 host 只兌換一次 | 不成立 | 後台直接開工作區網址 | 沒有 handoff code、兌換、`CreateDelegationHandoff` 與其欄位。 |
| PENDING intent、跨服務寫入、confirm | gateway 仍編排且跨庫 | 不成立（A10 步驟 2：gateway 不再寫入資源） | 同庫時單 transaction | 兩階段、冪等鍵、數字業務碼、前後快照與 `PENDING` 已刪除，稽核只在寫入的 transaction 記一列。 |
| 店面稽核的三個動作（改資料、換 logo、換封面各一） | gateway 時期是三條路由 | 不成立（A10 步驟 5：同一支 `UpdateMyStore` 一次寫入） | 一次寫入一列稽核，列出變更欄位 | 只留 `STOREFRONT_UPDATE`，`changed_fields` 只記欄位名與標籤、不記值；舊列由 migration 改碼，不刪。 |
| 自建 outbox dispatcher、lease 與退避 | account-service 獨立部署 | 不成立 | 同 transaction 發事件，訂閱者排可靠 job | 逐筆代行寫入不產生賣家通知；session 結束摘要由 B4-6b2f 處理。 |
| hard 1800 秒、idle 900 秒，讀取時推導 | 有短效工作階段 | 成立 | 儲存終態、期限以當前時間計算 | 沿用全部進行中述詞；活動只由資源反查順延。 |
| 九個 capability（B1-D16 加第十個 `media.upload`）；action 無 CHECK | 能力封閉、稽核動作可能擴充 | 能力封閉成立；無 CHECK 違背設計書 §6.5.3 | Go 枚舉與 DB CHECK 一起管儲存碼 | 十四能力（D75 加 `products.delete`、A10 步驟 7a 加 `posts.delete`、步驟 8a 加 `ORDERS_FULFILL`、步驟 9a 加 `ORDERS_REFUND`，四者預設不授予）與 26 個 action 均 CHECK，reason_code 亦 CHECK。 |
| 店家授權遮蔽全域授權 | 平台政策要一次授權全部店家 | 不成立：沒有建立、治理畫面與歷史，營運不建全域列 | 需要平台政策時連同治理與稽核一起做 | A10 收尾刪除全域列與優先序查詢，`target_store_id` 改 NOT NULL；`PLATFORM_POLICY` 仍是單店授權可選的依據。 |
| `DELEGATION_*` 行為環境變數 | 各部署需不同業務規則 | 不成立 | 規則為常數 | TTL 等沿用預設值作常數；移除 credential 金鑰與輪替環境變數。 |
| 稽核保留 730 天只顯示，維運 SQL 清理 | 保留期要有執行者 | 不成立：沒有人跑維運 SQL，單體已有週期工作 | 固定保留期由系統自動清理（Google Workspace、Google Cloud Logging） | 每日工作分批刪除超過 730 天的稽核列，與畫面同一個常數；session 與授權歷史不刪（ADR `2026-12-23-delegation-audit-retention-job`）。 |
| 模組直接呼叫 seller-service 讀狀態 | 寫入前需驗店家狀態 | 判定需求成立；seller 搬進單體後直接依賴成立（依賴表允許 delegation → seller） | 資料擁有者的公開 API 在請求路徑上回答，不經過傳入的快照 | A3b 步驟 9d：模組以 `Deps.Seller` 讀店家（只有不存在是 `DenialStoreNotDelegable`（legacy 對應 9265），已關閉是 `DenialStoreClosed`（9265 只在 legacy `bizCodes`）；可營運與句子來自 seller 的 `StoreActionDelegate`（第 5b 刀）、seller 的其他錯誤原樣傳出、不當成拒絕：seller 在行程內，沒有跨服務的「暫時讀不到」，所以沒有「讀不到」的狀態；`Deps.Seller` 必填、建構時為 nil 就 panic），公開 API 不再收 `StoreState`。 |
| `revision` 僅在結束或撤銷時增加 | 前端對帳狀態轉移 | 成立 | 版本代表對外可見的狀態變化 | 沿用；授權寫入以互斥 CAS 判定。 |
| 三處冪等鍵、稽核 hash 不比對 | 重送不得重做 | 鍵需求成立；稽核端判重不成立：冪等層已綁定請求內容 | 請求雜湊只存在冪等紀錄（Stripe idempotency keys） | 只有 API 層 `platform/idempotency`；稽核表沒有唯一鍵。 |
| 每個代行寫入另算 `payload_hash` 存進稽核列 | 有人用它比對或舉證 | 不成立：沒有比對、沒有讀取端 | 同上 | 刪除欄位、參數、`Actor.PayloadHash` 與各處的雜湊。 |
| 稽核列先寫後改、另有 `confirmed_at` | 寫入前先記 `PENDING`，事後確認 | 不成立：結果在 INSERT 前就完整 | 稽核紀錄只追加不改（NIST SP 800-53 AU-9） | 單一 INSERT 寫最終結果，刪 `confirmed_at`。 |
| 工作階段時間強制整秒（CHECK、`date_trunc`） | 舊 parser 只收 3 位小數秒 | 不成立：parser 已刪，對外是 `google.protobuf.Timestamp` | `timestamptz` 原精度，顯示端決定格式 | 刪除 CHECK 與截秒。 |
| 維運補正動作 `AUDIT_CORRECTION` | 有補正流程與寫入端 | 不成立：沒有寫入端，`PENDING` 已刪 | 有流程時再加 | 從 enum、CHECK 與文案刪除，proto 編號重排，不留 `reserved`。 |
| 單體代行寫入的重送讀回資源（B4-5d） | 重送回第一次的結果 | 需求成立；讀回不成立：兩次之間資源被改或刪，重送回目前的樣子或 NOT_FOUND | 冪等回應與稽核分開存、各有保存期限（Stripe idempotency keys、Brandur 的 Postgres `idempotency_keys`） | 回應由 API 層的 `platform/idempotency` 存 24 小時（D79），delegation 不存回應：B4-5d 的事件快照、重送回應表與回放用的快照型別由 B4-6b2a3b2 刪除；重播記一列 `REPLAYED` 稽核，資源與批次品項複製自第一次的稽核列。守門：`TestReplayAuditRowsCarryTheFirstAttemptsResourceAndBatchItems`、`TestReplayedErrorAuditCauseComesFromTheRecordedKindAndReason`（mutation `b4-6.json`） |
| CodeMeta 下發中文標籤、session 存理由快照 | 舊契約仍讀文字 | 不成立：Connect 只傳理由 enum | 文字由 client 呈現；事實快照按需保存 | session 只存 `reason_code`，沒有理由標籤欄。 |
| `admin_accounts.delegation_enabled` 人工 SQL，取消不撤銷 | 小型營運名單 | 資格屬代行；跨 schema 兩步無原子性 | 併入後台角色權限 `delegation.sessions.create`，不另存資格；撤銷角色與撤銷 session 同 transaction | 沒有資格表；`OnAdminRoleRevoked` 撤銷 active session。 |
| gateway 登出呼叫 `RevokeSessionsByActor` | 登出與撤銷分服務 | Access 處理登出，identity 沒有登出寫入 | 上層直接呼叫授權擁有者 | `internal/httpapi/identity` 直接呼叫 delegation 結束進行中的 session（A7-D22：登出是結束不是撤銷）。 |
| 稽核 `resource_id` bigint 與未使用的 image key | 資源 ID 都是數字 | 不成立，訂單以訂單號指稱 | 不透明 ID 用 text | `resource_id` 用 text；移除未寫入的 image key。 |
| `varchar(n)`、status/notify 預設、未使用索引 | DB 防止違反產品長度，省略欄位有預設 | 產品長度成立，其餘不成立 | CHECK 業務長度，必要欄位顯式寫入 | 保留產品長度 CHECK，其餘 text；移除兩個 DEFAULT 及無讀取端索引。 |
| OFFSET 分頁及總數 | 舊契約用頁碼 | 頁碼不成立（沒有呼叫端）；總數由治理列表的 `total_size` 使用 | keyset/page token | 只有 keyset 游標，沒有 OFFSET；治理列表回總數。 |
| 與 identity 管理員表的 FK | 四表與管理員在同 schema | 已不成立 | 跨模組只存 ID，讀取經公開 API | 五表無跨 schema FK，並由 identity 公開 API 查管理員。 |

## 傳輸層的沿用盤點

代行的對外介面只有 Connect，舊 gateway 沒有代行路由；契約依〈API 設計規範（Connect）〉。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| gateway 解析管理員身分並傳 actor ID | 舊 gateway 提供代行 HTTP | 不成立：gateway 的代行路由已刪除 | 入口驗證，模組只接受已驗身分 | 由 `internal/httpapi` 驗 Access token。 |
| gRPC 業務碼 9260–9299、中文拒絕訊息 | 舊 client 依現行契約處理 | 不成立：舊代行契約已刪除 | 模組回錯誤種類，入口映射協定與文案 | 核心用 `DelegationError`，Connect 回 `ErrorReason`。 |
| gateway 以 OFFSET 回 page、page_size、total | 舊列表 UI 使用頁碼 | 不成立：舊契約已刪除 | keyset/page token | 治理列表用 keyset。 |
| gateway/服務間的即時讀取，無代行快取 | 撤銷必須立即生效 | 成立 | 授權事實每請求重查，避免快取失效競態 | 不加可跨撤銷的快取；以 DB 查詢判定。 |
| gateway 的請求大小與限流 | 代行入口需防濫用 | 成立；規則屬入口 | 邊界統一限制大小與頻率 | 由 `internal/httpapi` 的共用護欄管理。 |
| gateway 產生/傳遞 trace、request ID | 跨服務稽核須串聯 | 成立 | 可信入口產生 ID 並往下傳 | adapter 保存既有 correlation/request ID；新入口依共用 tracing 規則。 |
| seller-service 讀取 1200ms deadline，confirm 重試 | 舊跨服務編排 | 店家讀取不再跨服務、confirm 已刪除，皆不成立 | 同程序呼叫沿用請求的 ctx | 店家讀取是同程序呼叫，沒有獨立 deadline；confirm 重試隨 gateway 編排刪除（A10 步驟 2）。 |
| website 的店面專用 BFF 路由與代行專用 storefront repo | 代行寫入沒有可用的方法 | 不成立（A10 步驟 5 起 `UpdateMyStore` 可代行） | 代登入走原產品的同一套頁面與 API | 刪除；代行用店主的 repo 加代行 transport，差異只用能力表達（`store.contact`、`store.close`、`account.profile` 只有店主有）。 |
| website 的貼文與圖片上傳專用 BFF 路由、代行專用發文畫面與 `delegatedCommands` | 代行貼文只能走縮減版的建立與發布 | 不成立（A10 步驟 7a 起代行可用店主的貼文方法） | 代登入走原產品的同一套頁面與 API | 刪除；代行用店主的 repo 與頁面加代行 transport，差異只用能力表達（`posts.write`、`posts.publish`、`posts.delete`、`media.upload`、`comments.block` 只有店主有）。 |
| 公開頁快取更新只認店主的登入 | 只有店主能改店面 | 不成立：代行者沒有店主登入 | 伺服器端以操作者身分核對目標後失效快取 | server action 以管理員身分呼叫 `GetSession`，店家 ID 只取自工作階段。 |
| website BFF 拒絕保留標頭，瀏覽器另用 `X-Page-Session-Id` | 瀏覽器標頭會轉發到單體 | 不成立：BFF 以全新的標頭組上游請求 | 轉發採允許清單，一個標頭名稱 | 瀏覽器到單體都用 `X-Delegation-Session`，刪拒絕清單；`Origin`、`X-Requested-With` 與轉發允許清單保留。 |
| website BFF 逐方法列代行白名單 | BFF 是授權點 | 不成立：單體的代行宣告表漏列就不能啟動 | 授權只在資源伺服器判斷 | 資源 service 只列 service；只有 `DelegationAdminService` 列方法。 |
| admin 一般 BFF 擋 `delegated-operations` 路徑與舊代行標頭 | gateway 有代行路由 | 不成立：路由已刪除 | 不寫 | 刪除；一般 BFF 仍需要的路徑檢查移到它自己的模組。 |
| website 結束代行時中止登記中的寫入 | 有寫入端登記 | 不成立：唯一登記者已刪 | 伺服器在寫入 transaction 內重驗工作階段 | 刪除登記與中止。 |


## 與 account-service 的差異

資料沒有搬移（系統從未上線）；五張代行表位於獨立 `delegation` schema，管理員 ID 不下跨 schema FK。代行操作事件走同步 transaction bus，不再有代行 outbox 表。其餘對外與 schema 差異以上方盤點及設計書 56 為準。
