# 單體開發規範

Go modular monolith（`go.mod`、`cmd/`、`internal/`）的結構與規則全文。`backend/AGENTS.md` 的「單體的結構」與「單體規則」是本檔的摘要，編號相同；決策與理由見 ADR `docs/adr/2026-12-06-go-modular-monolith-consolidated.md` 與 `docs/adr/2026-09-27-module-internal-structure.md`。

## 1. 單體的結構

- `cmd/hawkr`：唯一部署的 binary，子命令 `serve`、`worker`、`migrate`、`dev-token`、`dev-seed`、`admin-role`、`admin-audit`。它只負責命令列進入；`internal/app` 是 composition root，建立模組並接事件、HTTP handlers、worker、consumer 與週期工作。`cmd/new-module` 是開發時產生模組骨架的工具（`make new-module`），不部署。
- `internal/app`：單體 composition root，只依賴 platform、模組公開 API 與 httpapi；模組不可依賴它，`cmd/hawkr` 也不可直接依賴模組。
- `internal/platform`：跨模組的基礎設施（`db` 的 `InTx`／`InReadSnapshot`、`events`、`jobs`（River）、`apperr`、`adminperm`、`seal`、`viewerkey`（瀏覽去重的訪客雜湊，自己的 schema 放每日 salt，過期的由每小時的 job 刪除；不記錄、不儲存原始 IP 與 User-Agent）、`twtime`（單體唯一的台北時區）、`uitext`（共用文案目錄的 Go 執行期，`catalog/` 是來源、`catalog_gen.go` 由 `cmd/uitext-gen` 生成）等，完整清單看目錄）。platform 不得依賴任何模組。
- `internal/modules/<名稱>`：業務模組。根套件是它的公開 API，實作放在自己的 `internal/`。`db/` 放 `schema.sql`、`objects.sql`、`queries/`、`migrations/` 與 `atlas.hcl`；sqlc 生成到 `internal/store`，不得手改（go-jet 的例外見規則 2）。新模組以 `make new-module` 產生骨架。
- `internal/httpapi`：對外的入口（遷移計畫 A2）：認證（顧客 Google、LINE 聯合登入與 opaque session、後台 Cloudflare Access，見根目錄 `AGENTS.md` 與 ADR `docs/adr/2026-12-06-identity-self-hosted-federated-login-consolidated.md`；沒有帳號的供應商用 agent 邀請的 session cookie，見 API 規範 §二）、CORS、CSRF、限流，只做傳輸與畫面需要的讀取組裝。`rpc.ClientIPFrom` 在來源簽章驗過且身分是 visitor 時是簽章裡的訪客 IP，否則是連線 IP；登入端點的限流用連線 IP（`rpc.ConnectionIPFrom`）。`rpc` 是共用的授權、錯誤轉換、逾時、log、分頁 token 與 field mask，各模組的 handler 在同名子套件，`server.go` 掛上每個 service。`adminauth`：每支 `*AdminService` 方法與 `/api/files/admin/…` 路由都要宣告一個權限（`platform/adminperm`）或明列豁免，缺漏時單體不能啟動，未宣告的一律拒絕（ADR `docs/adr/2026-10-04-admin-roles.md`）。`internal/httpapi/gen` 由 `api/` 生成，不得手改。
- `internal/arch`：依賴方向檢查。

## 2. 單體規則（都由測試或 CI 強制）

1. 模組只能 import 依賴表允許的其他模組，而且只能 import 對方的根套件。integration 測試的 import 也算。`Deps`、建構函式與匯出方法的參數只收具體型別（對方模組、資料、時鐘、產生 ID 的函式），不收介面或其他函式；事件訂閱方依賴發布方。需要真模組的測試用 `internal/testkit`，HTTP 測試用 `internal/httpapi/httpapitest`，兩者只准測試使用。依賴表在 `internal/arch/modules.go`；改它等於改架構，先說明理由並更新 ADR 或計畫。型別允許清單在 `internal/arch/deptypes.go`，理由見 `docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`。
2. SQL 只碰自己模組的 schema，不建跨 schema FK；表一律寫完整名稱（`content.banners`）。sqlc 只讀自己的 `schema.sql`（與 `objects.sql`）加依賴表允許的模組的 `db/pub.sql`。跨模組讀取依序判斷：資料是不是放錯了擁有者；只是依 ID 補顯示欄位就呼叫對方 API；各來源都擁有全部篩選與排序鍵就在 httpapi 做 keyset composition；要用下層的屬性篩選或排序，就 join 擁有者發布的唯讀 `<owner>.pub_*`（view，或時間由請求傳入的 `BEGIN ATOMIC` 函式），算「現在的狀態」；讀取模型只在量測觸發後才建，由 outbox 投影。資料庫端的旗標或計數依賴別的模組的事實時，由同 transaction 的訂閱者把事實複製進自己的表（規則 4），`pub_*` 只給對帳用。`pub.sql` 只放 `CREATE SCHEMA` 與 `pub_*` 的形狀，函式宣告成 `RETURNS SETOF <自己>.pub_*`（`internal/arch/sqlc_test.go`、`internal/app` 的 `TestPubContractsMatchMigrations`）。多支 query 共用同一個可見性述詞時改用 go-jet（目前只有 `social`，`make jet`），邊界由 `internal/platform/querycheck` 等守門測試強制，細節與重新評估條件見 ADR `docs/adr/2026-09-27-module-internal-structure.md` 的修訂。現有的 `pub_*` 見擁有者的 `AGENTS.md`「發布的讀取介面」。
3. transaction 由最上層的 use case 用 `db.InTx` 開；需要一致快照的唯讀讀取（多個語句拼成一個結果、跨頁）由最上層用 `db.InReadSnapshot` 開（唯讀 `REPEATABLE READ`，不能開在 `InTx` 內，ctx 已有 transaction 時回錯誤）；repository 一律用 `db.Conn(ctx)`，不自己開 transaction。最外層的 `InTx` 遇死結（`40P01`）或序列化失敗（`40001`，含提交時）會 rollback 後重跑整個閉包，最多 3 次（巢狀 `InTx`、`InSavepoint`、`InReadSnapshot` 不重跑），閉包必須可以整個重跑：不累加外層變數（開頭重設，或成功後才寫回）、外層的累積值與快取在閉包內建立、不開 goroutine、不吞掉查詢錯誤。`internal/arch` 的 `TestTransactionClosuresCanBeRerun` 擋下閉包內啟動 goroutine，以及沒先在同一閉包重設就以舊值更新閉包外變數（`+=`、`++`、`append`、map 寫入、`delete`、`max` 等）；它只檢查傳給 `InTx` 的函式字面值本體（含以函式值呼叫），不追進被呼叫的函式，也不檢查條件賦值留下的舊值，這兩類靠審查。重試只是最後防線，鎖順序仍要避免死結：測試資料庫（`internal/platform/testdb`）記到真的死結就讓測試失敗。會被別的模組呼叫的方法不得用 `InReadSnapshot`（另給加入呼叫方 transaction 的入口），撞唯一鍵後不得在同一個 transaction 繼續下 SQL。
4. 下層通知上層、而且需要原子性時，用 `events.Publish`（必須在 transaction 內）；同 transaction 的訂閱者只做兩種事：原子的狀態變更（只寫自己的列、讀取時推導不出來；把擁有者的事實複製進自己的表，並讓依賴它的旗標與計數一起改，也算，例如 social 在買家刪帳的 transaction 記下 `inactive_authors` 並重新求值他的內容，因為旗標的維護必須與事實同一個 transaction 才沒有中間狀態），或只 `Enqueue` job／寫 inbox。其餘副作用與外部呼叫用 `jobs.Enqueue`。跨模組 transaction 內，可能被兩個以上模組鎖到的列由下往上鎖：identity 帳號列 → buyer → seller → 上層模組（依依賴表由下往上）→ 編排者自己的列。
5. 外部 provider（PayUni、AMEGO、Apple、R2、FCM、LLM）不在 DB transaction 內呼叫：先在 transaction 內寫業務列並排入帶冪等鍵的 job，由 worker 在 transaction 外呼叫。外部進來的 webhook 先寫 inbox。
6. 模組的 desired state 分兩個檔：`db/schema.sql` 只放表、約束、索引與 enum 型別；view、函式與複合型別（含 `pub_*`）放 `db/objects.sql`（Atlas 社群版在 desired state 裡遇到 view 就報錯），放錯檔由 `internal/arch` 的 `TestDesiredStateIsSplitBetweenSchemaAndObjects` 擋。第一次部署之前，改任一檔後跑 `scripts/rebaseline.sh <模組或平台套件>`：由這兩個檔重產唯一的 baseline migration 並更新 `atlas.sum`；種子資料在第二個檔（`20261231000001_seeds.sql`），改過後重跑同一支腳本重算 `atlas.sum`；本機資料庫要重建。第一次部署之後只追加：`schema.sql` 的變更由 Atlas（`atlas migrate diff`，只讀 `schema.sql`）產生，`objects.sql` 的變更用 `atlas migrate new` 手寫再 `atlas migrate hash`，改到底層欄位時在同一份 migration 內 drop 再建，已套用的 migration 不得修改或刪除，要改就新增一個。函式一律 `BEGIN ATOMIC`（唯一的例外：觸發函式 `RETURNS trigger`，Postgres 只允許以 plpgsql 等程序語言寫它；函式只能參照模組自己的表，別的模組擁有的事實要由訂閱者複製進自己的表，見規則 2 與 4）、回傳型別不用表或 view 的整列（表加欄位時內聯會失敗；兩者由 `TestSchemaFileMatchesMigrations` 對每個模組檢查）。`schema.sql` 加 `objects.sql` 與 migration 套用後的結果必須相同（`TestSchemaFileMatchesMigrations`；sqlc 也依序讀兩個檔）。模組要登記在 `internal/app/modules.go`。沒有自己資料的模組（目前只有 `reviewqueue`）不建 `db/schema.sql` 與 migration，sqlc 只讀依賴表允許的 `pub.sql`，不登記在 migration 清單（`modules()`；改登記在同檔的 `withoutData`）；第一次要存自己的資料時再建（`make new-module` 的骨架）。
7. 不得出現舊公司的端點或帳號識別碼。
8. 頭尾空白只有 `internal/platform/trimtext` 一個定義（Unicode White_Space，與 `strings.TrimSpace` 同一個集合）：寫入端用 `trimtext.Trim` 或 `strings.TrimSpace`（同一個集合，`trimtext` 的 `TestTrimAndStringsTrimSpaceRemoveTheSameSetOverAllRunes` 逐碼位斷言），DB 的 CHECK 寫 `trimtext.Check(欄位)` 的展開並登記在 `internal/app` 的 `trimmedColumns`；schema 與 query 不用只去 U+0020 的 `btrim`／`trim`，也不自己定義空白（指定空白字元的 trim、比對樣式裡的空白、`\s`／`[:space:]` 這類正則類別）（`TestTrimmedTextChecksUseTheCanonicalPattern`、`internal/arch` 的 `TestModuleSQLDoesNotTrim`）。

## 3. 本機環境與測試

單體的本機設定值集中在 `Makefile`：資料庫是本機的 PostgreSQL 19，其餘服務由 `docker-compose-infra.yml` 起；連別的 database 用 `make migrate DATABASE_URL=…`。`make serve`／`make worker` 帶上 `HAWKR_DEV=1` 與 `DEV_AUTH_KEY_FILE`（`make dev-key` 產生的本機 dev 金鑰）。dev 環境只由 `HAWKR_DEV=1` 決定：它與 `CF_ACCESS_*` 啟動時互斥；沒開時不接受 dev key，`serve` 必填 `CF_ACCESS_TEAM_DOMAIN`、`CF_ACCESS_ADMIN_AUD`、`ORIGIN_AUTH_SECRET`。顧客登入用的 Google、LINE 設定是 shell 環境變數（見 `backend/docs/modules/identity.md` §7），Makefile 不讀檔。

integration 測試的 schema 由 `pg.NewDB(t, testdb.Jobs(), testdb.Migrations(…))` 給，不在測試裡套 migration（測 migration 本身的除外），獨立的測試加 `t.Parallel()`（`internal/platform/testdb`）。

## 4. 有硬上限的外部依賴

用滿時會回錯、拒絕服務或丟資料的依賴（API 配額、免費層額度、連線數、磁碟與物件儲存容量、第三方 rate limit），接上正式路徑之前要有三樣：

- 指標：同時量得到目前用量與上限值，算得出佔比。
- 告警：逼近上限一條，已碰到上限的失敗計數一條；「服務掛了」的告警不算，上限用盡時服務通常還活著。
- 預算：寫在模組規格裡的用量估計、上限與單位成本。

不能失敗的狀態（例如 session）不放在按次計費的服務上。

## 5. 實體 ID

決策見 `docs/adr/2026-09-25-row-identity-by-data-kind.md`；哪些資料是實體、哪些用複合鍵見 PostgreSQL 設計規範 §二。把一個 `bigint` ID 換成 uuid 時逐項做。

### 欄位與產生

- `schema.sql`：實體是 `uuid PRIMARY KEY`，不設 DEFAULT；大量、只追加的紀錄（如 `adminaudit.records`）是 `uuid PRIMARY KEY DEFAULT uuidv7()`。引用欄、`objects.sql` 與 `pub.sql` 的複合型別與函式參數一起改。拿掉 identity 與 `_id > 0` 的 CHECK；兩個 ID 成對的 `low < high` CHECK 保留。改完跑 `scripts/rebaseline.sh`。
- 全零值：每張表一個 `CONSTRAINT <table>_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[…]))`，列出所有 `NOT NULL` 的 uuid 欄（含主鍵與生成欄）；刻意寫全零的欄位不列，登記在 `internal/app` 的 `zeroIDExceptions`（`TestRequiredIDsRejectTheZeroUUID`）。
- 產生：模組的 `Deps` 收 `NewID func() uuid.UUID`，列進 `required.Deps`（與它的 `TestNewNamesEveryMissingDependency`），組裝點給 `uuid.NewV7`。
- SQL 裡直接寫列（測試、backfill）用 `uuidv7()`；seed 要固定值時寫版本欄是 7 的常數。拿掉 `OVERRIDING SYSTEM VALUE` 與序號的 `setval`。

### Go

- 型別是標準庫的 `uuid.UUID`，可為 NULL 的是 `*uuid.UUID`（`sqlc.yaml` 的 `uuid` override）。
- 「沒有 ID」是 `uuid.Nil()`：檢查用 `== uuid.Nil()`，不是 `<= 0`；分頁游標解出來的 ID 是 `uuid.Nil()` 要拒絕；JSON 標籤用 `omitzero`（`omitempty` 對陣列型別無效）。
- 輸出用 `id.String()`。
- 解析：`internal/httpapi` 一律 `rpc.ParseUUID`（只收 36 字元的標準寫法），不直接呼叫 `uuid.Parse`。格式不合法是 `InvalidArgument`；格式合法但不存在、與別人的資源，回同一個答案。

### 排序、分頁與鎖

- ID 不當時間用：`ORDER BY <時間欄>, <id>`，索引與游標帶同樣兩欄。不以 `id + 1` 接續批次，改用 `(時間欄, id) > (…)`。
- PostgreSQL 19 沒有 uuid 的 `min`、`max`（[Aggregate Functions](https://www.postgresql.org/docs/19/functions-aggregate.html) 的適用型別清單沒有 uuid）：「最新的一筆」依時間欄取，群組內唯一值用 `(array_agg(x))[1]`。
- 依 ID 鎖多列或成對時，SQL 的 `ORDER BY`、`LEAST`、`GREATEST` 與 Go 的 `slices.SortFunc(ids, uuid.UUID.Compare)` 都是位元組序。

### 換型別時一起查

- 以 ID 組成的字串：`hashtextextended` 鎖名、冪等鍵、扣庫存鍵。
- 帶 ID 的 JSON：job 參數（含 `river:"unique"`）、通知參數。
- 文案目錄裡型別是 `integer` 的 ID 參數。使用者看不懂 uuid，句子改用名稱。

### 測試

- 要一個存在過以外的 ID 用 `uuid.NewV7()`；拒絕測試（`internal/httpapi/refusal`）的假 ID 必須是合法的 uuid，否則在解析就被擋下，沒有測到授權。
- 鎖住排序的測試要讓建立時間與 ID 順序相反（注入的 clock 往回撥）。

### Client

- ID 是不透明字串：只比相等，不用 `Number`、`BigInt` 或數字的正規表示式解析；要排序用明確的欄位（如 `create_time`），ID 只當最後的 tiebreaker。
- TypeScript 不會因為換型別編譯失敗，在 repo 根目錄搜尋並逐筆判定：`rg -n 'BigInt\(|Number\(|\\d[+*]?\$/|\\d\{' website admin/src -g '*.ts' -g '*.tsx'`。
