# 階段 C：清除舊系統，讓單體可以第一次部署

**Goal：** repo 裡只剩單體。舊 gateway、內部 gRPC、`pkg/`、CodeMeta、RabbitMQ、Redis 與公司時期的監控都刪除；實體的主鍵都是 uuid；每個模組只有一份 baseline migration；對外 API 是 `v1`。終態由步驟 13 的檢查逐項驗收，之後 `backend/docs/plans/2026-12-23-architecture-review-fixes.md` 步驟 15（部署）才開工。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md`（全域約束、階段 C）。本計畫取代該檔「階段 C：收尾」的清單；不做與延後的項目見「範圍」。

**附件：** `backend/docs/plans/2027-01-01-legacy-removal/`，快照 dev `4c0e9b6c7`。

- `inventory.csv`：要刪或要搬的每一處、消費端、處置與步驟。
- `id-columns.csv`：要換型別的欄位，由 `list-id-columns.py` 從各模組 `db/schema.sql` 產生；任何 `BIGINT` 欄位分不出類別都會印出來。只含 `schema.sql` 的欄位。
- `admin-id-inputs.csv`：後台要輸入 ID 的畫面與改法（步驟 8）。

本計畫的搜尋指令都在 repo 根目錄執行；`--hidden` 是為了搜到 `.github`、`.claude`、`.agents`。

## 前提（2027-01-01 核對）

- 會改到或取代的既有部署是否在線：不在線，從未上線。不留相容窗口、不搬資料，每一步的回滾是 revert；本機資料庫可以整個重建（`make dev-seed`）。已確認（根目錄 `AGENTS.md`「上線前不受相容性約束」）。
- 舊 gateway 沒有業務路由：只剩清快取、`/health`、docs 與 Apple Pay 驗證檔；Apple Pay 驗證檔由 `website/app/api/apple-pay/domain-association` 自己回。已確認（`rg -n '\.(GET|POST|Group)\(' backend/gateway -g '!*_test.go'`）。
- website、admin、iOS 沒有手寫的 `/api/v1` 呼叫，只剩設定、轉送路由與測試。已確認（排除測試後搜尋 `/api/v1`）。
- 單體的正式程式不使用 Redis、RabbitMQ、`backend/pkg` 與 CodeMeta；CodeMeta 還有架構測試的例外清單與 `internal/modules/content/codemeta_test.go` 引用。已確認（搜尋 `go-redis`、`REDIS_`、`amqp`、`hawkr/go-pkg`、`codemeta`）。
- ID 在對外契約已經是字串，只有 `api/hawkr/admin/notification/v1alpha1/notification.proto` 的三個欄位是 `int64`。已確認（搜尋 `int64 \w*id\b`）。
- 模組的 schema 由 `schema.sql`（表）加 `objects.sql`（view、函式、複合型別）組成；`pub.sql` 是同一批物件給其他模組 sqlc 看的形狀宣告，不拿來建資料庫。migration 與這兩者一致已由 `internal/app/main_integration_test.go` 的 `TestSchemaFileMatchesMigrations`、`TestPubContractsMatchMigrations` 守住。已確認。
- PostgreSQL 18 沒有 uuid 的 `min`、`max`。未確認，步驟 6 以 CI 實跑確認；影響 `max(store_id)` 這類查詢。
- iOS 的 CI 只手動觸發：動到 `api/` 的步驟由執行者手動觸發 `ios.yml` 或在本機跑 `make -C ios check`。

**驗收基線：** `dev` `4c0e9b6c7` 的 CI（backend monolith、supply chain、repo hygiene、commit messages）在開工前要確認全綠。沒有已知的既有失敗。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 「沒有 ID」在程式裡是零值 | 搜尋 `ID (==\|>\|<=) 0`、CHECK 的 `_id > 0`、proto 空字串。換成 uuid 後是 `uuid.Nil`；CHECK 刪除；JSON 的 `omitempty` 對 uuid 無效，要改 `omitzero` |
| 帳號與管理員各自發號、會同號 | media 的 `Uploader.Admin`。換成 uuid 後不會同號，但「哪一種身分」仍是授權條件，欄位保留 |
| 同一把鎖在所有呼叫端用同一個字串 | `hashtextextended('<名稱>:' \|\| id)`：`shipping`、`procurement`、`crm`、`im` 的 `db/queries`，以及 `internal/platform/idempotency/store.go` 的 Go 字串；搜尋 `hashtextextended`，範圍是 `backend/internal` 的 `*.sql` 與 `*.go` |
| ID 的大小順序等於建立順序 | `ORDER BY ... id` 與 keyset 分頁的 tiebreaker。UUIDv7 只大約成立，排序要有明確的時間欄（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md` D2） |
| 以 `max(store_id)` 代表「最新的店」、以 `min`、`max` 取群組內唯一值 | `moderation` 的 `authority_orders.sql`、`measures.sql`，`payment/db/objects.sql`，`seller/internal/devseed`。「最新」改用建立時間，唯一值改用 `(array_agg(...))[1]` |
| ID 在 TypeScript 是不透明字串 | client 的 ID 型別不會因為換 uuid 而編譯失敗，步驟 6、7、9、10 各跑一次 `rg -n 'BigInt\(\|Number\(\|\\d[+*]?\$/\|\\d\{' website admin/src -g '*.ts' -g '*.tsx'`，逐筆判定用在 ID 上的每一處 |
| 多筆鎖依 ID 排序取得 | `ORDER BY <id> FOR UPDATE` 與 Go 端排序後逐筆上鎖；資料庫與 Go 對 uuid 的排序要一致（位元組序） |
| 冪等鍵與扣庫存鍵由 ID 組成 | `ordering` 的 `checkout:%s:store:%d`（三處要一起改） |
| job 參數與通知參數的 JSON 帶 ID | `river:"unique"` 的參數、`notification/internal/registry` 的參數。沒有正式資料，不留舊格式 |
| 授權不依賴 ID 猜不到 | `backend/docs/plans/2026-12-23-architecture-review-fixes.md` 步驟 13 的拒絕測試（`backend/internal/httpapi/refusal/`）照跑 |

## 規模

| | 數量 | 位置 |
|---|---|---|
| 舊 gateway | 62 檔、5,606 行 | `git ls-files backend/gateway` |
| `backend/pkg` | 161 檔、25,815 行 | `git ls-files backend/pkg` |
| `internal/legacy` | 28 檔、9,271 行 | `git ls-files backend/internal/legacy` |
| 要換型別的欄位 | 228（步驟 6：9、步驟 7：11、步驟 9：85、步驟 10：123），另有 `objects.sql`、`pub.sql` 的複合型別與函式參數（`rg -n -i bigint backend/internal/modules/*/db/objects.sql backend/internal/modules/*/db/pub.sql`） | `id-columns.csv` |
| migration | 31 個目錄（26 個模組，加平台的 `adminaudit`、`bizcalendar`、`idempotency`、`inbox`、`viewerkey`），`seller` 最多（122 檔） | `ls -d backend/internal/*/*/db/migrations` |

## 範圍

- 做：`inventory.csv` 的每一列、`id-columns.csv` 步驟欄不是「不換」的每一列、migration baseline、`v1alpha1` 改 `v1`。
- 不做：
  - 各 ID 定義成不同的 Go 型別（例如 `BuyerID`、`StoreID`）：既有的實體 ID 都直接用 `uuid.UUID`，只改這幾種會有兩套寫法。`int64` 換 `uuid.UUID` 時Go 漏改的地方編譯不過；TypeScript 靠各步的搜尋。
  - CodeMeta 生成器輸出改用 `gofmt`（上層計畫原有的一項）：生成器在步驟 4 刪除。
  - 通知模板契約測試改成比對測試：DB 模板已經退場；開工步驟 13 時核對每個通知型別都有固定輸出的測試，缺的補上。
- 延後（收尾時搬到上層計畫，標成「上線前」，不擋部署計畫）：
  - 賣家入駐文件的律師確認、佔位符、條款補充與 PayUni 條款更正。觸發：對外開放註冊之前。
  - 文件改版的重新同意（`pending_agreements`、`AcceptSellerAgreements`）。觸發：有真實賣家之後第一次改版之前。
  - 首頁與關於頁的文案改寫。觸發：品牌文案定案。

## 步驟

- [ ] **1. 刪除舊 gateway 與通往它的路**（被擋於：無）
  - 範圍：`inventory.csv` 步驟 1 的每一列。（刪）`GATEWAY_URL`、`httpapi.Deps` 的 `Legacy`、`LegacyPrefixes`、`adminperm.LegacyGatewayForward`。（改）`API_BASE_URL`、`NEXT_PUBLIC_API_BASE_URL` 只放 origin，不帶 `/api/v1`。（改）`backend/docs/modules/observability.md` 刪掉舊 gateway 同名環境變數那一句。（改）`go.work` 移除 `./gateway`，Makefile 的舊服務目標、`backend-go-checks.yml` 的 gateway 部分、`go vet -tags gateway` 一起拿掉。（改）`backend/cmd/new-module` 的特性測試模板只留單體半邊。
  - 消費端：`rg --hidden -g '!.git' -n 'backend/gateway|gatewayproxy|GATEWAY_URL|LegacyPrefixes|LegacyGatewayForward|/api/v1|agui-frames|characterize|docker-compose-local' . -g '!**/node_modules/**' -g '!docs/adr/**' -g '!**/plans/**'`
  - 不能動：`/api/connect`、`/api/auth`、`/api/files` 的反代；webhook 路徑；特性測試的單體情境；`backend/workers/image-gateway`。
  - 驗收：單元測試斷言 `/api/v1/x`、`/store_map/return`、`/.well-known/x` 回 404，而且沒有 `GATEWAY_URL` 也能組出 serve；上面的搜尋只剩 `image-gateway`、歷史紀錄與這條 404 測試；website、admin、backend monolith、website e2e 的 CI 全綠。
  - 停止條件：發現任何 client 仍靠 `/api/v1` 取資料。
- [ ] **2. 刪除內部 gRPC、`pkg/` 與 RabbitMQ**（被擋於：步驟 1；步驟 3 的 discord-webhook-gateway 也用 `pkg/`，所以步驟 2、3 必須連著做、同一批合併）
  - 範圍：`inventory.csv` 步驟 2 的每一列。（改）`internal/app/app.go` 拿掉 `mountLegacy` 與三個 Connect 服務；`internal/app/seller.go` 拿掉 `legacySellerRatings`；`internal/arch` 拿掉 legacy 的例外。（改）`Makefile`、CI、文件拿掉 `GOWORK=off`。（改）`backend-monolith.yml` 的 CodeMeta 檢查拿掉 `--go-media` 與 `pkg/media`，否則會把 `pkg/` 寫回來。（改）單體的資料庫由 compose 直接建立。
  - 消費端：`rg --hidden -g '!.git' -n 'internal/legacy|backend/pkg|go-pkg|GOWORK|backend/api/proto|rabbitmq|init-databases' . -g '!**/node_modules/**' -g '!docs/adr/**' -g '!**/plans/**'`
  - 不能動：`buf.gen.connect.yaml`、根目錄 `api/`、Atlas 雜湊檢查、`infra/seed-data/` 與 `infra/seed-test-data.sh`（單體現行的 dev seed）。
  - 驗收：repo 裡的 `.proto` 只在 `api/`（`git ls-files '*.proto'`）；`go.mod` 沒有 `google.golang.org/grpc` 的直接依賴；乾淨環境 `make infra-up migrate dev-seed` 成功；PayUni 殘留基準已 `--update`；backend monolith 與 repo hygiene 的 CI 全綠。
  - 停止條件：`pkg/` 有單體沒有、但現行行為需要的程式。
- [ ] **3. 刪除公司時期的監控與文件**（被擋於：步驟 1）
  - 範圍：`inventory.csv` 步驟 3 的每一列。`detailed-design/`、`basic-design/`、`quick-reference/` 先做一張逐份判定表（放附件 `docs-disposition.csv`：檔、現行行為是否已在 `backend/docs/modules/`、併入哪裡、刪除、對應的模組 `AGENTS.md` 有沒有指向它的模組規格），再動手。
  - 消費端：`python3 scripts/check-doc-paths.py`；`rg --hidden -g '!.git' -n 'backend/monitoring|detailed-design|basic-design|quick-reference' . -g '!docs/adr/**' -g '!**/plans/**'`
  - 不能動：`backend/docs/modules/`、`runbooks/`、`postmortems/`、`monolith-development-guidelines.md`、`postgresql-design-guidelines-and-best-practices.md`；`backend/deploy/grafana`。
  - 驗收：`docs-disposition.csv` 沒有空格；文件路徑檢查通過；`make infra-up` 仍起得來 garage 與 otel-collector。
- [x] **4. 刪除 CodeMeta**（被擋於：步驟 2）
  - 範圍：`inventory.csv` 步驟 4 的每一列。website 用到 CodeMeta 的貼文狀態與代購畫面改用 `api/` 的 enum，文字走 `@hawkr/ui-text`。
  - 消費端：`rg --hidden -g '!.git' -ln 'codemeta' -i . -g '!**/node_modules/**' -g '!docs/adr/**' -g '!**/plans/**'`
  - 不能動：畫面上的文字與狀態判斷。
  - 驗收：上面的搜尋只剩沿用盤點（`CARRYOVER.md`、`carryover/`）這類歷史紀錄；PayUni 殘留基準已 `--update`，repo hygiene 通過；website、admin 的測試與 `check-enum-text` 通過；既有的貼文狀態測試改用 proto enum 後斷言不變。
- [x] **5. 每個模組壓成一份 baseline migration**（被擋於：步驟 2；開工時沒有其他分支帶著新 migration）
  - 範圍：（新）`backend/scripts/rebaseline.sh <模組或平台套件>`：由 `schema.sql` 加 `objects.sql` 產生第一個檔；種子資料放第二個檔，來源逐檔判定是種子還是一次性搬資料，後者不留（`rg -l '^\s*INSERT' backend/internal/*/*/db/migrations`）。（改）31 個 `db/migrations` 目錄。（刪、改）`inventory.csv` 步驟 5 列的舊 migration 測試。（改）`backend/AGENTS.md` 的 migration 規則：第一次部署之前，改 schema 就重產 baseline；第一次部署之後只追加。
  - 消費端：`rg --hidden -g '!.git' -ln 'db/migrations|schema_migrations|atlas' backend scripts .github -g '!**/plans/**'`
  - 不能動：`schema.sql`、`objects.sql` 的內容；`platform.schema_migrations` 的格式；種子資料的內容。
  - 驗收：一次性比對：在這一步的分支加一個暫時的 workflow `rebaseline-compare.yml`，以 `git archive <基底 commit>` 取出舊 migration，新舊各建一個資料庫，以 `migrate.DescribeSchema` 比對無差異（欄位順序不算差異：舊鏈以 `ADD COLUMN` 加在表尾），view、函式、型別、觸發器的定義另以 `pg_get_viewdef`、`pg_get_functiondef` 等逐項相同、種子表的列逐列相同，輸出存成 artifact；合併前刪掉這個 workflow，結果的連結寫進 PR。只在 CI 跑，不在本機起資料庫。常設的守門沿用 `TestSchemaFileMatchesMigrations`；mutation：拿掉 baseline 裡一個函式、一條 CHECK，它要失敗。PayUni 殘留基準已 `--update`。
  - 停止條件：比對有差異而且說不出原因。
- [x] **6. 換 uuid 的試點：prospect、地址、入駐同意、後台稽核**（被擋於：步驟 5）
  - 範圍：`id-columns.csv` 步驟 6 的 9 個欄位（含 `prospect.prospects.merged_into`）與它們的 Go 型別、查詢、HTTP 解析、seed。website 的地址編輯頁目前以 `Number(id)` 解析，改成不透明字串。`admin/src/lib/seller-prospects.ts` 以 `BigInt` 排序業者 ID，改用明確的排序鍵。同時修掉 ID 早已是 uuid、client 仍只認數字的兩處：優惠券編輯頁（`website/app/[locale]/(seller)/seller-center/coupons/[id]/edit/page.tsx`，現在一律落到新增）與 `storefrontProductPreview.ts`；各加一個 uuid 的測試。把做法寫成 `backend/docs/dev-guidelines/monolith-development-guidelines.md` 的一節（零值、`omitzero`、排序、解析錯誤），步驟 7–10 照用。
  - 消費端：`rg -n 'prospect_?id|address_?id|acceptance_?id|merged_into' -i backend/internal api website admin ios -g '!**/gen/**'`
  - 不能動：格式不合法的 ID 與不存在的 ID 對外的錯誤碼，照 `docs/conventions/api-design-guidelines-connect.md` 現行規定；稽核列的內容。
  - 驗收：拒絕測試全過；integration 覆蓋新增、讀取、分頁各一；mutation：拿掉查詢的擁有者條件要失敗。website e2e 的地址新增與編輯通過。
  - 停止條件：試點花的改動檔數推估步驟 10 超過一次審查看得完的量時，先回來重切步驟 10。
- [x] **7. 換 uuid：運送設定**（被擋於：步驟 6）
  - 範圍：`id-columns.csv` 步驟 7 的 11 個欄位（`shipping`、`catalog`、`ordering`、`cart`）。
  - 消費端：`rg -n 'profile_?id|zone_?id|option_?id' -i backend/internal api website admin ios -g '!**/gen/**'`
  - 不能動：運費計算與運送選項的顯示順序。順序若靠 ID，補明確的位置欄。
  - 驗收：運費計算的既有 integration 全過；新增一案：同一毫秒建立的兩個選項，順序仍依位置欄；mutation：拿掉排序的位置欄要失敗。
- [x] **8. 後台改用搜尋指定店家、買家、帳號**（被擋於：無；可以和步驟 1–7 平行）
  - 範圍：`admin-id-inputs.csv` 的每一個畫面。店家以名稱或 `store_code` 搜尋，買家與帳號以 Email 搜尋；選定後顯示名稱，完整 ID 可複製。同一個 Email 可能對到多個帳號：列出全部，附建立時間與角色讓人選，不自動選第一個。買家與帳號的搜尋框也接受完整 ID，因為以 LINE 登入的帳號可能沒有 Email。（新）`IdentityAdminService.ListAdmins`：管理員沒有可列出的 API；權限與稽核紀錄的讀取相同，只回 ID 與 Email。先重用後台既有的搜尋元件，沒有才新建一個共用元件。
  - 消費端：`rg -n '(店家|買家|帳號|管理員|賣家)[^"<]{0,4} ?ID|Store ID' admin/src`
  - 不能動：Email 的遮蔽與揭露規則（`RevealAccountEmail`）；各畫面送出的請求內容。
  - 驗收：`admin-id-inputs.csv` 每列有一個測試：搜尋、選定、送出的 ID 正確；Email 對到兩個帳號時必須由人選；`ListAdmins` 有授權的拒絕測試；admin、api contract、backend monolith 的 CI 全綠。
  - 停止條件：某個畫面沒有可用的查詢 API，而且補上它會揭露新的個資。
- [x] **9a. 換型別前先拿掉「ID 當數字、當時間」的用法**（被擋於：步驟 7、8；步驟 6 的停止條件觸發後於 2027-01-01 從步驟 9、10 切出）
  - 範圍：不換任何欄位型別，只涵蓋帳號、管理員、店家、買家四種 ID。(1) 以 ID 代表時間的排序、分頁游標、`id + 1` 接續，改成時間欄加 ID tiebreaker，索引與游標一起改；(2) `min`、`max` 取 ID 的查詢改寫；(3) TypeScript 與 Swift 把 ID 轉數字或以數字格式檢查的地方改成不透明字串；(4) 測試裡寫死的這四種 ID 收斂到 `internal/testkit` 的共用函式，換型別時只改一處。規則見 `backend/docs/dev-guidelines/monolith-development-guidelines.md` §5。
  - 消費端：`rg -n 'ORDER BY[^\n]*(account|admin|store|buyer)_id' backend/internal -g '*.sql'`、`rg -n -i '(min|max)\((\w+\.)?(account|admin|store|buyer)_id' backend/internal`，以及不變量表的 TypeScript 搜尋；逐筆判定並記在 PR。
  - 不能動：多筆上鎖的 ID 排序；金額與撥款計算；對外契約的形狀。
  - 驗收：每個改過排序的查詢有一案讓建立時間與 ID 順序相反；integration、mutation、website e2e 全過；上面的搜尋剩下的每筆都有理由。
- [x] **9. 換 uuid：帳號與管理員**（被擋於：步驟 9a）
  - 範圍：`id-columns.csv` 步驟 9 的 85 個欄位。連同 `objects.sql`、`pub.sql` 的複合型別與函式參數。先做管理員（51 欄）再做帳號（34 欄），各自一個 PR，各自全綠才合併。`notification.proto` 的三個 `int64` 改成字串。dev token 與 dev seed 的固定 ID 換成固定的 uuid。
  - 消費端：`rg -n 'account_?id|admin_?id' -i backend/internal api website admin ios -g '!**/gen/**' -g '!**/store/**'`；TypeScript 把 ID 當數字的地方：不變量表的搜尋，逐筆判定，`admin/src/features/delegated-operations/governance.ts` 是其中一處
  - 不能動：session 與登入流程；`Uploader.Admin` 的意義；稽核的 `admin_id` 可以對回管理員。
  - 驗收：拒絕測試、登入、停權、帳號刪除的 integration 全過；鎖順序檢查（`platform/lockorder`）通過；`make sqlc`、`make jet` 無差異，`TestPubContractsMatchMigrations` 通過；mutation：帳號與管理員的 ID 對調時授權測試要失敗。
- [x] **10. 換 uuid：店家與買家**（被擋於：步驟 9）
  - 範圍：`id-columns.csv` 步驟 10 的 123 個欄位。連同 `objects.sql`、`pub.sql` 的複合型別與函式參數。`website/features/sellers/card/SellerCardPage.tsx` 以數字格式檢查 `storeId`，改成不透明字串。店家與買家一起換：`social`、`im`、`review` 的 `actor_id`、`party_id`、`author_id` 同一欄存兩種 ID，分開換會有一段期間欄位型別對不上。7 個 `kind`＋ID 的欄位維持成對：它們在主鍵、唯一鍵與索引裡，跨 schema 沒有外鍵，拆成兩個可空欄位做不了主鍵。同一個分支依依賴方向逐模組 commit，整支合併；中間 commit 不要求編譯得過，合併點要求全綠。步驟 6 推估手寫檔的上界約 1,700，所以審查按類別分開派：SQL 的排序與鎖、HTTP 解析與授權、鎖名與冪等鍵、job 與通知的 JSON、client；純型別替換靠編譯器與 vet。
  - 消費端：`rg -n 'store_?id|buyer_?id' -i backend/internal api website admin ios -g '!**/gen/**' -g '!**/store/**'`
  - 不能動：`store_code`（公開店面網址）；冪等鍵與 advisory lock 的作用範圍；金額與撥款計算。
  - 驗收：integration、拒絕測試、鎖順序全過；`make sqlc`、`make jet` 無差異，`TestPubContractsMatchMigrations` 通過；冪等鍵三處格式相同由測試守住；同一個多店結帳並發下單的既有測試通過；mutation：只改其中一處扣庫存鍵的格式要失敗、把 `im` 的鎖少帶一個 ID 要失敗。website e2e 全過。
  - 完成後的狀態：本機資料庫要重建。
- [x] **11. 守住結果**（被擋於：步驟 10）
  - 範圍：（新）`internal/app` 的 integration 檢查（讀資料庫目錄，不解析 SQL 文字）：`BIGINT`、`BIGINT[]` 預設不准，金額、版本、序號、計數以完整欄名的名單放行（搬自 `list-id-columns.py`，`objects.sql` 另補名單），陣列一律不放行；ID 的例外只有 `assistant.events.seq`（排序欄）與 `procurement.agent_runs.job_id`（River 的 job 編號）。（刪）ADR `2026-09-25-row-identity-by-data-kind.md` 的過渡列：寫一份修訂，照 `docs/adr` 的規定。
  - 消費端：無。
  - 驗收：在複本加一個 `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` 、`foo_id BIGINT`、`merged_into BIGINT`、`foo_ids BIGINT[]`、`blocked_buyers BIGINT[]`，各要失敗；`list-id-columns.py` 只剩「不換」的列。
- [ ] **12. 對外 API 改名為 `v1`**（被擋於：步驟 10；開工時沒有其他分支在改 `api/`）
  - 範圍：`api/hawkr/**/v1alpha1` 目錄與 package、四端生成物與引用、`connectServices`、iOS 測試的固定回應、uitext 生成器、文件。由一支腳本改名後重新生成，不手改。`buf breaking` 拿掉 `ignore_unstable_packages`。
  - 消費端：`rg --hidden -g '!.git' -l 'v1alpha1' . -g '!**/node_modules/**' -g '!docs/adr/**' -g '!**/plans/**'`
  - 不能動：message、欄位編號、RPC 名稱與行為。
  - 驗收：改名前後的 descriptor 把 `v1alpha1` 換成 `v1` 後完全相同；上面的搜尋沒有結果；在複本刪掉一個欄位，`buf breaking` 要失敗；backend、website、admin、api contract CI 全綠，`ios.yml` 手動跑過。
- [ ] **13. 收尾**（被擋於：步驟 1–12）：`inventory.csv` 每一列核對完；獨立設計審查；核對每個通知型別都有固定輸出的測試，缺的補上；決定寫進 ADR；延後項搬到上層計畫並標觸發條件；上層計畫階段 C 標完成；刪除本計畫與附件。驗收：
  - `git ls-files '*.proto' | rg -v '^api/'`、`git ls-files backend/gateway backend/pkg backend/internal/legacy backend/docs/codemeta`、`rg -l 'v1alpha1' api backend/internal backend/cmd website admin ios packages` 都沒有輸出。
  - 31 個 `db/migrations` 目錄各只有 baseline 與（需要時）種子檔。
  - 乾淨的機器照 `backend/README.md` 起得來整套環境。

## 決定

- **D1 先壓 migration 還是先換 uuid**（狀態：已決 2027-01-01，Will；擋住步驟 5；需要的事實：無）
  - 背景：架構審查計畫步驟 14 原本寫「換 uuid → baseline」。
  - A：先壓成 baseline，之後換 uuid 直接改 `schema.sql` 並重產 baseline（建議）——不必為 228 個欄位寫轉型別的 migration，那些程式寫完就會被壓掉。代價是每一步合併後本機資料庫都要重建，而且第一次部署前 baseline 可以被改寫，部署後要改回只追加。
  - B：先寫 migration 換 uuid，最後再壓——本機資料留得住；代價是要寫並測試一批注定刪掉的轉換，整數也對不出原本的 uuid，仍要逐表補對照。
  - 結論：A。
- **D2 換成 uuid 後，後台人員怎麼指定店家、買家、帳號**（狀態：已決 2027-01-01，Will；擋住步驟 8；需要的事實：無）
  - 背景：後台的優惠券、代行營運、稽核、會員等畫面現在要人手動輸入數字 ID。uuid 有 36 個字元，只能複製貼上。店家已有公開的 `store_code`，帳號有 Email。
  - A：輸入欄改成搜尋：店家用名稱或 `store_code`，買家與帳號用 Email；畫面顯示名稱，完整 ID 可複製（建議）——後台操作的常見做法（例如 Stripe Dashboard 以搜尋找客戶、ID 供複製）。代價是多做後台畫面與查詢，而且 Email 不是唯一的，可能要從多個帳號裡選。已有 `ListStores`、`ListAccounts` 可用。
  - B：維持輸入 ID，只改成接受 uuid——改動最小；代價是只能從別的畫面複製，打不出來也看不出貼錯。
  - C：另外替買家與帳號發給人看的短編號——好唸好打；代價是多一套編號與唯一性規則，而且目前沒有需要口頭報編號的流程。
  - 結論：A。

## 進度

狀態值：未開始／進行中／程式完成待驗收／完成。

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 舊 gateway | 完成 | 本機 lint、vet、單元測試、build；CI 的 integration、mutation、e2e（PR #683） | 無 | `a59810372`、`a751d44c7` |
| 2 內部 gRPC、`pkg/`、RabbitMQ | 完成 | 本機 lint、vet、單元測試、生成無差異；從空的 volume 跑 `make infra-up`、`migrate`、`dev-seed`、`serve` 成功，`ListCategories` 有資料；CI 的 integration（PR #686） | 無 | `ccc6070f2` |
| 3 監控與文件 | 完成 | 文件路徑、註解檢查；PR #686 觸發到的 workflow 全過 | 無 | `ccc6070f2` |
| 4 CodeMeta | 完成 | 本機 lint、vet、單元測試、build；消費端搜尋只剩歷史紀錄與現行 ADR 檔名；CI 的 integration、e2e（PR #689） | 無 | `d483148b0` |
| 5 baseline | 完成 | 本機 lint、vet、單元測試、sqlc 無差異、`rebaseline.sh` 重跑無差異；CI 的新舊資料庫比對無差異（231 表、2147 欄、2885 約束、670 索引、45 函式、13 觸發器、89 筆種子；GitHub Actions run 53120155888）；CI 的 integration、mutation、e2e（PR #690） | 無 | `942a0b6bf` |
| 6 uuid 試點 | 完成 | 本機 lint、vet、單元測試、sqlc 與 baseline 無差異、website 與 admin 的 lint、測試、build；CI 的 integration、mutation、website e2e（PR #692） | 無 | `78c952e7d` |
| 7 uuid 運送設定 | 完成 | 本機 lint、vet、單元測試、sqlc 與 baseline 無差異、website 與 admin 的 lint、測試、build；CI 的 integration、mutation、website e2e（PR #693） | 無 | `1c312ffac` |
| 8 後台改用搜尋 | 完成 | 本機 lint、單元測試、admin 1,118 個測試與 build；CI 的 integration、mutation（PR #691） | 畫面未以瀏覽器看過 | `a41920540` |
| 9a 拿掉 ID 當數字、當時間的用法 | 完成 | 本機 lint、vet、單元測試、生成無差異、website／admin 測試與 build；CI 的 integration、mutation、website e2e（PR #694） | 無 | `70228b202` |
| 9b uuid 管理員 | 完成 | 本機 lint、vet、單元測試、生成無差異、website／admin 測試與 build；CI 的 integration、mutation、website e2e（PR #695） | 無 | `2d7624099` |
| 9c uuid 帳號 | 完成 | 本機 lint、vet、單元測試、生成無差異、對真資料庫套 migration 並核對 SQL；CI 的 integration、mutation、website e2e（PR #696） | 無 | `43751bf82` |
| 10 uuid 店家、買家 | 完成 | 本機 lint、vet、單元測試、生成無差異、對真資料庫套 migration 並核對 SQL；CI 的 integration、mutation、website e2e（PR #697） | 無 | `ad06992dc` |
| 11 守門 | 完成（`493dad111`） | 檢查的查詢對本機套完 migration 的資料庫跑過：11 種壞案例都抓到、現有欄位沒有誤報、名單沒有多餘；本機 lint、單元測試；`list-id-columns.py` 只剩兩個「不換」的欄位 | integration（CI） | |
| 12 `v1` | 程式完成待驗收 | 改名前後的 descriptor 換掉版本後完全相同（63 個檔）；複本刪掉一個欄位時 `buf breaking` 失敗；四端的 lint、單元測試與 build；iOS 測試與編譯在本機跑過 | integration、e2e（CI）；`ignore_unstable_packages` 要等改名進 `dev` 才能拿掉：改名本身會被它擋（兩個自訂選項換了名字） | |
| 13 收尾 | 未開始 | | | |
