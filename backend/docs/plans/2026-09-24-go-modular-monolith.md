# 後端改為 Go modular monolith：遷移計畫

**Goal：** 把 21 個 deployable（12 Go、9 Java）加 gateway，改成一個 Go module、一個 binary、一個資料庫的 modular monolith。完成後刪除內部 gRPC／proto、RabbitMQ、Flyway 與 Java toolchain。

**決策與理由：** `docs/adr/2026-12-06-go-modular-monolith-consolidated.md`（D1–D9）。本檔只寫步驟、驗收與進度，不重複理由。

**盤點資料：** `2026-09-24-go-modular-monolith/`，快照為 monorepo `6c8bc0c15`，說明見該目錄的 `README.md`。

**在整體路線中的位置：** 第 3 步。第 4 步後端 CD 以本計畫完成後的單一 image 為對象；第 5 步前端 CD 與本計畫互相獨立。

> **階段 B 的改寫順序（2026-09-24 確認）**：依 D8「從依賴最少的往核心」，payment 排在 ordering 之前。這樣 ordering 改寫時，可以直接以 in-process 的方式呼叫 Go 版 payment，下單到付款當下就能用單一 transaction，不必先為遠端的 Java payment 寫一套過渡用的 outbox 或事件。金流「編排」仍然最後做：ordering（checkout 與付款結果）、aftersales（退款）、finance（撥款）。

> **對外契約定案（2026-09-26）**：Protobuf＋Connect 取代 D7 的 OpenAPI spec-first（ADR `2026-09-26-external-contract-protobuf-connect.md`；content 試點通過，證據併入該 ADR）。前端改用生成的 client 併進「模組完成的定義」，原本的階段 D 取消；0.6 的規格改為現有 API 清單，生成的 server 與 oapi-codegen 已刪除。A0 改為 gateway 當過渡入口、隨模組搬遷縮小（Will 決定）。

## 全域約束

- 系統從未上線：不做資料搬移、不雙跑、不切流量。並存只是為了讓開發環境一直能跑、CI 一直是綠的。
- 不得連到舊公司的任何端點，prod 與 dev 都算（ADR D9）。本機與 CI 只使用本機服務或測試替身。
- 暫時的轉接程式碼只能放在 `internal/legacy/`。模組不得 import 它，只有組裝點接線。
- 不搬設計書有寫、但程式沒接上的功能（ADR D8 的清單）。
- 每一步結束時，CI 必須全綠。已知的既有違規要和本次新增分開陳述。
- commit 與 push 依使用者授權；commit 訊息使用 Conventional Commits，subject 以小寫開頭。

## 模組完成的定義

每個模組都要逐項完成，才算搬遷完成，舊服務才能刪除。

- [ ] 目錄 `internal/modules/<名稱>/` 以 `make new-module` 建立（0.5）。`AGENTS.md` 寫明職責、擁有的資料、不變量、讀取模型、不負責什麼。
- [ ] **沿用盤點**：`CARRYOVER.md` 的「沿用盤點」表（決策紀錄不放進每次都載入的 `AGENTS.md`），舊服務被沿用的每個機制一行（ID 方案、extension、套件、共用 helper、舊的檢查邏輯、schema 慣例），欄位是必要條件、今天是否成立、業界在同樣條件下的做法、決定。舊 gateway 的 handler 另有「傳輸層的沿用盤點」表，以機制為單位（認證與身分、錯誤、分頁、快取、請求大小、限流、trace、下游呼叫的逾時與重試）：content 的這張表是設計審查追出來的，模板改成一開始就要求。從零設計會不同的項目，完成前提出來決定，不默默修補，也不只記待決。表存在而且每格有填由 `TestEveryMovedModuleHasACarryOverAudit` 檢查。
- [ ] **公司時期未完成項**：舊服務在公司時期留下的 open issue、未完成項與未合併分支（維護者的個人清單，依模組分組），逐項對照現在的程式碼決定：在模組裡修掉、因設計改變而不再成立，或刪除並寫理由。
- [ ] **獨立設計審查**：完成前由沒參與實作的 agent 只看設計做一次審查：照搬而沒重新評估的機制、在既有結構上將就的修補、只記待決的項目，並對照舊實作與業界做法。發現的項目處理完，或補進盤點表並有結論。
- [ ] schema 放在模組自己的 `db/`（Atlas），通過 arch 與 SQL 檢查：只碰自己的 schema，沒有跨 schema FK。
- [ ] 公開 API（`<名稱>.go`、`events.go`、`ports.go`）的依賴不超出 ADR D2 的表。
- [ ] **RPC 去向**：`rpc-servers.csv` 中這個服務的每個 RPC，`disposition` 欄都已填寫：模組 API、http handler，或刪除並註明理由。
- [ ] **事件去向**：`events.csv` 中這個服務產生或消費的每一筆，都已填寫：直接呼叫、同 transaction 事件、River job，或刪除。
- [ ] **副本去向**：`replicas.csv` 中這個服務持有或被複製的每一列，都已填寫：保留快照、刪除改查詢，或讀取模型。
- [ ] 外部 provider 呼叫都符合 D5：先寫 intent，再由 River job 呼叫。
- [ ] **代碼值與錯誤碼的去向**：舊服務用到的每個 CodeMeta 值域與錯誤碼逐一決定去向：proto enum、模組的 Go 型別與 CHECK、client 的呈現層、`ErrorReason`，或刪除。CodeMeta 那一段標上擁有者，結論寫進沿用盤點（ADR `2026-09-25-codemeta-retirement.md` 的過渡第 3 步）。
- [ ] 測試：unit 測試，加上跑在自己 schema 上的 integration 測試（testcontainers）。Java 改寫的模組，另有 integration 測試對照表，全數對上或標記退場理由。
- [ ] 特性測試：這個模組的對外 endpoint 情境寫一次、透過 driver 介面操作，REST driver 對舊 gateway、Connect driver 對單體都通過（ADR `2026-09-26-external-contract-protobuf-connect.md` D4）。骨架由 `make new-characterization` 產生，共用的部分在 `internal/httpapi/characterize`，經 gateway 的執行用 `scripts/characterize.sh <模組>`，在 CI 的 `backend-characterization.yml` 跑，以該 job 的結論為證據（本機不跑整套環境，A7 計畫 A7-2v）。
- [ ] **對外 API**：以根目錄 `api/` 的 proto 重新設計（〈API 設計規範（Connect）〉，不照搬舊的路徑與 envelope），單體以 Connect handler 提供，在單體的 `connectServices` 加一列（A2 起入口在單體，gateway 不再代理 Connect）。
- [ ] **client**：website 與 admin 中用到這個模組的，改用生成的 client，刪除該模組的手寫 REST 呼叫與型別；gateway 刪除該模組的 REST 路由，現有 API 清單（`api/openapi/openapi.yaml`）一起刪掉對應的端點。第二個讓 website 與 admin 都改用 Connect 的模組，把兩邊逐字重複的 Connect 錯誤分類器與重試做成 pnpm workspace 的共用套件（Will 2026-09-26；試點計畫的 client 沿用盤點）。兩支 Flutter App 已凍結、不改接線（ADR `2026-12-06-ios-only-swift-single-app.md` D3、D4）：App 專用路徑（Bearer、分段續傳）由 Connect integration 測試涵蓋；設計 proto 前逐一讀該模組的 Flutter 畫面與 model，列出 App 需要的欄位。
- [ ] 刪除舊服務的目錄、compose service、CI workflow 的路徑。proto 只在仍有 Java 呼叫方時保留，並移到 `internal/legacy/`。
- [ ] **通知型別**：舊服務發往 notification 的每個事件逐一裁決：在 `internal/modules/notification` 定義通知型別並以 in-process 事件訂閱，或不做並附理由；不經 `internal/legacy` 轉接（A8 計畫 D13，Will 2026-11-23；ADR `docs/adr/2026-10-05-notification-module.md` 2026-11-23 修訂）。
- [ ] 不連到舊公司的任何端點（全域約束、ADR D9）：自動檢查 `check-legacy-endpoints` 已在轉 public 時移除（`7fb87b1d6`），完成時以 `rg` 確認模組與轉接層只用本機服務或測試替身。
- [ ] 檢查這個模組相關的既有 ADR：仍然有效，或新增 ADR 取代，並標記 superseded。

## 階段 0：地基（不改變任何既有行為）

- [x] **0.1 單體骨架**
  - `backend/go.mod`：新的 module path。
  - `cmd/hawkr`：`serve`、`migrate` 子命令。`worker` 在第一個註冊 job worker 的模組搬進來時加入：River 要求至少一個 worker，沒有 worker 的角色只能空轉。
  - `internal/{platform,modules,httpapi,legacy,arch}`。對外入口叫 `httpapi`，避免套件名和標準庫的 `net/http` 撞名。
  - 過渡期把 `.` 加進 `go.work`。
- [ ] **0.2 platform**
  - [x] 核心機制：`config`（缺少或格式錯誤的設定一次回報，不退回預設值）、`db`（`InTx` 與從 ctx 取 transaction）、`events`（同 transaction 的 in-process 事件，transaction 外呼叫直接回錯誤，D4）、`jobs`（River，`Enqueue` 跟隨呼叫方的 transaction，D6）、`testdb`（integration 測試用的 Postgres）。
  - [ ] 其餘平台類套件在第一個用到它的模組搬進來時一起搬，不先搬沒有使用者、沒被測到的程式碼：logger、otel、errors、timeutil、pagination、httputil、httpclient、middleware、ratelimit、redis、crypto、phone。codemeta 不再擴充：凍結，隨模組搬遷退場（ADR `2026-09-25-codemeta-retirement.md`）。
    - 隨 A1 搬入（2026-09-25）：
      - `apperr`：取代 `pkg/errors` 的分類，模組只回報種類（目前只有 content 用到的 InvalidInput、NotFound）與訊息，對外的狀態碼由 http 層決定。業務碼等第一個需要它的模組再加。
      - `tsid` 不搬：實體的主鍵改成應用層以 Go 標準庫 `uuid.NewV7()` 產生的 UUIDv7，不另建 platform 套件；舊服務改寫前照舊使用 `pkg/tsid`。識別的規則見 ADR `2026-09-25-row-identity-by-data-kind.md` 與 PostgreSQL 設計規範 §二。
      - `revalidate`：從 goroutine 改成 River job，見責任邊界規範 §9.5 的單體註記。
      - log 用標準庫的 `log/slog`，不搬 `pkg/logger`（zap）。
      - `timeutil`、`pagination`、`mediaurl` 沒有搬：模組的 API 直接收 `time.Time`，分頁與 object key 的檢查各只有幾行，放在使用它的模組。
      - `--go-media` 另外輸出到 `internal/modules/media/ref_type.go`，CI 檢查 `--go`、`--go-media` 生成物的 drift。
    - [x] **ID 策略**（2026-09-25 決定）：`pkg/tsid` 沒有 node 位元，serve 的多個 replica 加上 worker 同一毫秒會撞號。改成依資料性質決定識別：實體用 UUIDv7，值的集合與關聯表用複合鍵，不需要任何部署協調（ADR `2026-09-25-row-identity-by-data-kind.md`）。content 已照做。
  - [ ] 帶業務語意的套件不進 platform，隨所屬模組搬：delegation、rolestate、payuni、moderation、blocklist、geocode、sms、mail。
  - [x] 沒人使用的套件刪除：`membershipkernel`、`csvutil`。`pkg/cmd` 不刪：`protonumericlint` 是 `make` 的 proto 數字型別檢查（`backend/Makefile`），隨 proto 契約退場。
  - 外部呼叫的 intent（D5）由 River job 承載：業務列與帶冪等鍵的 job 在同一個 transaction 內寫入，worker 在 transaction 外呼叫 provider。共用的 helper 在第一個外部整合搬進來時，依實際需要抽出。
- [x] **0.3 arch 檢查**（Go test）
  - [x] 依賴表是單一檔案（`internal/arch/modules.go`），由 ADR D2 的表轉成。每個模組的實際 import 必須在表內。
  - [x] 模組不得 import `internal/legacy`；platform 不得 import 模組。
  - [x] migration 的隔離：每個模組的 migration 單獨套用在空的 database 上，參照別的模組（例如跨 schema FK）就套用失敗，把物件建在自己的 schema 以外就被列出來。由 Postgres 本身判斷，不另寫 SQL parser。
  - [x] query 的隔離：每個模組的 sqlc 只讀自己的 `db/schema.sql`，參照別的模組的 query 在 `sqlc generate` 時就失敗。`make sqlc` 以 `scripts/gen-sqlc.sh` 的同一個 image 生成；`backend-monolith` 重新生成並比對，並確認 `internal/arch/testdata/sqlc-foreign-schema` 這份故意違規的 fixture 因為 schema 不存在而失敗。
  - [x] 每條規則都附一份故意違規的 fixture，而且這份 fixture 必須讓檢查失敗。
- [x] **0.4 Atlas 與 migration**
  - [x] `internal/platform/migrate`：migration 檔 embed 進 binary，`hawkr migrate` 依登記順序套用全部模組。套用前驗證 `atlas.sum`（以 Go 重新實作 Atlas 的演算法，已用 12 個服務的 `atlas.sum` 逐位元比對）；已套用的檔案不得修改或刪除；新檔案的版本不得早於已套用的版本；以 advisory lock 保證同時只有一個 migrate。執行期與 CI 都不需要 Atlas CLI。
  - [x] `cmd/hawkr/modules.go` 登記每個模組；測試保證 `internal/modules` 底下的每個模組都有登記。
  - [x] 開發時產生 migration 用的 Atlas 設定（每個模組自己的 `db/`：schema、migrations、`atlas.sum`），隨 A1 試點建立並實際跑一次。
    - Atlas 以 database 範圍執行，產生的 DDL 帶 schema 名稱；`schema.sql` 要寫 `CREATE SCHEMA IF NOT EXISTS public;`，否則 Atlas 會產生 `DROP SCHEMA public`。
    - 目前沒有模組使用 Postgres extension，platform 也沒有對應的機制。content 原本的 pg_trgm 索引拿掉了，理由見 content 模組的 `AGENTS.md`（兩個字的中文關鍵字用不到索引）。第一個真正需要 extension 的模組搬進來時（social 的 hashtag 搜尋用 `similarity()`，A7），照這個已經在 2026-09-25 實測過的做法加上：
      - extension 是整個 database 共用的，不屬於任何模組，裝在共用的 `extensions` schema，引用時寫完整名稱（例如 `extensions.gin_trgm_ops`）。
      - Atlas 社群版不管理 extension：模組 migration 目錄開頭放一個手寫的 migration，冪等地建立（`CREATE SCHEMA IF NOT EXISTS extensions` 加 `CREATE EXTENSION IF NOT EXISTS … WITH SCHEMA extensions`），`atlas migrate hash` 後再 diff；`schema.sql` 也寫同樣兩句。模組之間因此沒有套用順序的依賴。Atlas docker 的 `baseline` 需要登入 Pro，不採用。
      - `ForeignObjects` 接受 `extensions` schema，但要列出其中不屬於 extension 的物件（`pg_depend.deptype = 'e'`），並檢查 `pg_extension` 都裝在 `extensions`：裝在別的 schema 時，其他模組的 `CREATE EXTENSION IF NOT EXISTS … WITH SCHEMA extensions` 會變成 no-op，引用就找不到。
    - `TestSchemaFileMatchesMigrations` 把每個模組的 `schema.sql` 與 migration 分別套用在空的 database 上，比對 `DescribeSchema` 的結果（表、欄位、約束、索引、sequence、view、函式、enum、domain、trigger），sqlc 讀的檔與部署的 schema 因此不會分岔。`schema.sql` 本身也必須通過 `ForeignObjects`：它若建立別的模組的表，參照別的模組的 query 就能通過 sqlc 生成。CHECK 的 `IN` 清單要寫成 `col::text IN (…)`，否則 Atlas 產生的寫法經 Postgres 重新解析後文字不同（語意相同）。
  - `-- atlas:txmode none` 這類 directive 目前明確拒絕：新的 baseline 都是空表，不需要 `CREATE INDEX CONCURRENTLY`；真的需要時再實作。
- [x] **0.5 模組模板與 scaffold**（2026-09-27，從 A1 的 content 抽出）
  - `make new-module name=<x> from=<舊服務>`（`cmd/new-module`，開發工具、不部署）：`AGENTS.md`（各節）與 `CARRYOVER.md`（兩張沿用盤點表，空列讓 `TestEveryMovedModuleHasACarryOverAudit` 失敗到填好為止）、公開 API 的根套件（embed migration、`Deps`）、`db/` 的 `schema.sql`、`atlas.hcl`、`sqlc.yaml`、只套用自己 migration 的 integration 測試骨架；登記到 `cmd/hawkr/modules.go`，以 Atlas 產生建立 schema 的第一個 migration。名稱必須已在依賴表。`make sqlc` 略過還沒有 query 的模組。
  - `make new-characterization name=<x> legacy=<舊服務>`：特性測試骨架（driver、情境、Connect 與 REST driver、直接打單體與經 gateway 的執行、起舊服務的 `legacy.sh`）。共用的部分抽成 `internal/httpapi/characterize`，起服務的腳本是模組無關的 `scripts/characterize.sh`（設計審查的發現：刪 content-service 時一起刪掉的 harness 之後每個模組都要用）。`ch.Run` 在沒有情境時失敗。
  - 模板本身由 `cmd/new-module` 的測試守住：產生的 Go 檔合法而且 gofmt 過、`legacy.sh` 語法正確、登記加在清單最後。
- [x] **0.13 單體的 golangci-lint 進 CI**（Will 2026-09-27；排在 A2 的 C10 之後、0.12 之前，搬程式時就受 lint 約束）
  - 單體另寫一份設定（只掃 `cmd`、`internal`）：standard（errcheck、govet、staticcheck、unused、ineffassign）、errorlint、nilerr、gocritic 的 diagnostic 類、bodyclose、noctx、gosec、exhaustive；forbidigo 在模組裡禁止直接呼叫 `time.Now()`（時間由 Deps 注入）；depguard 禁用 `log`（用 `slog`）與正式程式的 `math/rand`。不用 prealloc。舊服務沿用 `backend/.golangci.yml`（公司時期為 gateway 寫的，ruleguard 指向 `gateway/ruleguard`，對單體跑不起來），隨遷移刪除。
  - 零問題為門檻，現有的問題一次修完、不留基準線（2026-09-27 以暫時設定量到 77 個：errcheck 44、prealloc 19、errorlint 10、其他 4；正式設定的數字以實跑為準）。
  - `backend-monolith.yml` 加 lint job（golangci-lint 的版本鎖定）；`backend/AGENTS.md` 的指令段加上本機的跑法。
  - 驗收：CI 的 lint job 通過；突變：在模組裡加一個 `time.Now()`、把一個 `%w` 改成 `%v`，各自要被擋。
  - 結果（2026-09-27）：設定是 `backend/.golangci.monolith.yml`，本機跑 `make lint-monolith`（一般與 `integration` tag 各一次），CI 的 lint job 釘 golangci-lint v2.13.2。修掉的問題：一般 122 個、integration 143 個，最多的是 errcheck 34／46、noctx 30／31、gosec 23／24。`//nolint` 都是單行、附理由：gosec 是整數原位元轉換與 `new-module` 產生檔的權限；errorlint 是下游錯誤只留在 log 文字的地方。設定層的排除只有三條：forbidigo 只管 `internal/modules/`、測試檔的特定 gosec 規則、`convert.go` 的 G101。突變：加 `time.Now()` 被 forbidigo 擋，`%w` 改 `%v` 被 errorlint 擋。修 errorlint 時把下游錯誤改成 `%w`，下游帶的 `*apperr.Error` 就蓋過了外層的欄位錯誤；integration 測試與 code review 抓到後，一律改成下游只當文字，並加上單元測試。race、integration 都通過。
- [x] **0.12 模組內部的結構**（ADR `2026-09-27-module-internal-structure.md`，Will 2026-09-27；排在 A2 的 C10 之後）
  - `internal/arch` 加上檢查：根套件不得 import `internal/store`；每個模組的 `internal/` 套件依賴圖（寫在模組的 `AGENTS.md` 或測試的表），不准反向與循環。
  - 重構 content、media、identity：use case 搬進 `internal/<子領域>/`，對外型別移到 `internal/model` 並在根套件以別名公開，根套件只轉呼叫；整合測試維持經公開 API。
  - `cmd/new-module` 的模板改成產生這個結構，模板的測試同步。
  - 代行拆成 `delegation` 模組（ADR `2026-09-27-delegation-module.md`）：新 schema 重建三張表、程式從 identity 搬進 delegation 的 `internal/`；identity 在管理員登出、移除時發事件，delegation 在同一個 transaction 撤銷；`internal/legacy/delegationservice` 改接 delegation；依賴表的說明同步。
  - 驗收：unit 與 integration 測試、`internal/arch` 的新檢查（突變：在根套件加一個 `store` 的 import 要失敗）、`make new-module` 產生的骨架可以編譯。
  - 結果（2026-09-28，commit 分三段）：
    - `internal/arch` 的依賴圖寫在 `modules.go`，是唯一來源，模組的 `AGENTS.md` 只指向它。檢查擋下這些情況：
      - 根套件 import `store`，沒有例外；
      - 未宣告的套件；
      - 反向或循環的依賴；
      - `internal/` 以外的子套件；
      - 圖上有、磁碟上沒有的節點。
    - content、media、identity、delegation 都是門面加 `internal/<子領域>`。`Deps` 由根套件定義，各子領域宣告自己需要的最小依賴，`model` 保持葉節點。`Jobs` 介面只有一個擁有者（`internal/platform`），AIP-158 的每頁筆數正規化也收成一份。
    - 模板產生同樣的結構，模板測試會對產生的骨架跑依賴圖檢查，也會編譯特性測試的骨架。
    - delegation 是獨立模組（schema `delegation`），四張表不對 identity 下 FK；管理員名稱由 identity 的 `Admins` 以每頁一次的批次查詢取得。
    - design-review 的三項由 Will 決定（2026-09-28，寫在 delegation ADR 文末的修訂）：
      - 代行資格（allowlist）搬進 delegation：停用資格時在同一個 transaction 撤銷進行中的代行；營運以 `hawkr delegation-eligibility` 操作。
      - 後台登出由 httpapi 直接呼叫 delegation 撤銷，不經事件：改用 Access 後，identity 在登出時沒有要寫的資料。
      - 代行 credential 只在兌換 handoff code 時以亂數簽發、只存 hash：create 只回 handoff code，admin BFF 以管理員身分讀 session 摘要對帳；HMAC 金鑰與輪替、`nextval` 預取、`OVERRIDING SYSTEM VALUE` 都刪除。gateway、admin BFF、舊契約 proto、現有 API 清單與設計書 56 同步。
    - 驗收：unit、integration（testcontainers）、`make lint-monolith` 0 個問題；gateway 全套測試；admin 566 項測試；proto 生成物比對；gateway JSON 契約 gate。突變：在根套件加 `store` 的 import，arch 測試失敗。
    - 已知限制（不在 0.12 範圍）：media 換圖時 release 的競態，留給 B1 放進同一個 transaction 根治。
- [x] **0.6 OpenAPI**（2026-09-26 由 Connect 取代，ADR `2026-09-26-external-contract-protobuf-connect.md`：規格保留為現有 API 清單，`internal/httpapi/openapi`、規格 lint 與 oapi-codegen 刪除；以下是當時的做法）
  - 選定生成工具並做小規模驗證：Go strict server 介面、TS client、Dart client 各一個。
  - 從 swag 轉出初始規格（約 600 個 endpoint），以 `scripts/gateway-json-contract-check.py` 的 baseline 驗證 wire 格式一致。
  - CI 加入規格 lint 與生成物 drift 檢查。
  - 生成工具：Go 用 oapi-codegen 的 strict server，TS 用 openapi-typescript 加 openapi-fetch，Dart 用 openapi-generator 的 dart-dio。選擇理由與被否決的方案見 ADR `2026-09-25-openapi-toolchain.md`。
  - 規格：`api/openapi/openapi.yaml`，OpenAPI 3.0.3，612 個 operation。swag 的 Swagger 2.0 以 kin-openapi 轉成 3.0 後正規化：
    - operationId 取 handler 函式名。
    - path 依 gin 路由表加上 `/api/v1`；PayUni 回跳與 Apple 網域驗證等 7 條本來就在根目錄。
    - schema 名稱去掉 Go package 前綴。
    - 錯誤回應收斂成 `ErrorEnvelope`，成功回應的 allOf 攤平成 envelope。
    - tag 改成唯一的 ASCII 名稱，中文放進 description。
    - 補上 web 用的 cookie 認證。
    - 註解本身寫錯的地方，以 handler 為準修正：與 path 樣板對不上的參數、缺少的 200、`*/*`、SSE 與 `c.String` 回應的 content type。path 參數的名稱不影響 wire，其餘沿用註解；`/app/auth/providers/{id}` 的 POST 與 DELETE 因為 OpenAPI 不允許同一層只差參數名，統一叫 `id`。
  - wire 驗證：Check B 改成比對規格與 handler 的實際輸出（原本比的是 `@Success` 註解），解析器也補上 `m["key"] = …` 這種條件式欄位。共比對 116 支 handler，找到的落差都以 wire 為準改進規格：baseline 原本登記的 3 支、`listAvailableCoupons` 的 records 形狀，以及 coupon 模板漏掉的 `claimRequired`、`claimed`、`targetAccounts[].phone`。baseline 的 Check B 條目歸零。Check A（舊身分名）也改為掃描規格，規格裡既有的 17 個舊名與程式碼端的條目同源登記。
  - 路由覆蓋：gateway 的路由表與規格逐條比對（`gateway/internal/router/openapi_coverage_test.go`），也檢查 operationId 等於 handler 方法名，因為 Check B 靠這個對應找 handler。還沒寫進規格的 44 條登記在該測試裡：代行營運 24、binary 串流 proxy 9、沒寫註解 4、swag 漏收 1、PayUni webhook 1、本機工具 5。所屬模組搬遷時補齊（模組完成的定義：對外 endpoint 都在 OpenAPI 規格內）。
  - lint：`internal/httpapi/openapi/spec_test.go`，檢查結構、operationId、envelope、content type 與命名規則。v1 既有的 149 個命名例外登記在 `api/openapi/lint-baseline.json`，只准變短。
  - 生成物：`internal/httpapi/openapi/openapi.gen.go`，以 `make openapi` 生成，`backend-monolith` workflow 比對 drift；`strict_test.go` 驗證只註冊部分 operation、query 綁定、envelope 的 wire 形狀，以及錯誤一律是 `ErrorEnvelope`。TS 與 Dart 的生成物在階段 D 接進各前端，drift 檢查放在各前端的 CI。
  - 已知的精度缺口，在模組搬遷、handler 改由規格生成時逐一收緊：
    - swag 沒有 required 與 nullable 的資訊，所以 DTO 欄位全是選填，也沒有 nullable。
    - 110 支 handler 的成功回應 data 是自由物件或沒有 data，無法比對。
    - 4 處陣列沒有元素型別。
  - 規格成為唯一來源後，gateway 的 swag 註解不再維護；改 gateway 的輸出時改規格，Check B 與路由覆蓋會檢查。
- [x] **0.7 D9 gate**（`scripts/check-legacy-endpoints.py`、`legacy-endpoints` workflow）
  - denylist：舊公司網域的 host、公司 infra IP、PlanetScale host、公司 R2 帳號、舊公司的 ghcr.io 組織、公司的 Workers 子網域與 OSS bucket，再加上盤點時找到的公司第三方帳號：Sentry org、Firebase 專案、Google OAuth client（3 個 GCP 專案）。Apple 的 `DEVELOPMENT_TEAM` 是打包簽章身分，不是執行期連線，歸第 5 步前端 CD。
  - 新單體的路徑（`backend/cmd/`、`backend/internal/`）零容忍；其他路徑以 `scripts/legacy-endpoints-baseline.json` 起算（建立時 476 個檔案、2322 個命中），只能減少、不能增加；減少時要求 `--update` 鎖住新低點。Markdown 與 `docs/` 是歷史紀錄，不在範圍內。
- [x] **0.8 盤點 gate**（`backend/scripts/check-migration-inventory.py`、`backend-migration-inventory` workflow）
  - `rpc-servers.csv`、`events.csv`、`replicas.csv` 加上 `disposition` 欄，格式為 `<種類>: <說明>`：RPC 是 `api`、`http`、`removed`；事件是 `call`、`in-tx-event`、`job`、`removed`；副本是 `snapshot`、`query`、`read-model`、`removed`。
  - 何時必須填：RPC 在實作它的服務目錄刪除時；事件在 producer 與 consumer 都刪除時（只刪一邊時，事件還經由 legacy adapter 流動）；副本在持有它的服務刪除時。只存在於設計書的事件（doc-only）不需要填。
  - 刪除某個服務之前，先跑 `python3 backend/scripts/check-migration-inventory.py --assume-gone <服務>`，列出要補的項目。
- [x] **0.9 本機環境**
  - compose 裡一個 Postgres，同時放單體的 database 與 Java 服務各自的 database；加上 Redis，以及過渡期仍需要的 RabbitMQ。
  - 單體 config 的預設值全部指向本機。
  - 做法：基礎設施拆到 `docker-compose-infra.yml`（Postgres 18、Redis、RabbitMQ、OTel collector），不需要 `.env` 就能起；`docker-compose-local.yml` 以 `include` 引入同一份。18 的 image 拒絕沿用 17 的 volume，volume 改名為 `postgres18_data`。
  - config 對必填設定仍不給預設值（0.2）；本機的值集中在 `Makefile`（`make infra-up`、`migrate`、`serve`），全部指向本機，環境變數蓋不掉、命令列可以覆寫。
  - `scripts/init-databases.sh`：加入單體的 `hawkr`，清單等於單體加上每個舊服務的 `DB_NAME`（補上一直缺少的 `hawkr_product_import`，移除沒有服務使用的 `hawkr_marketing`）。修正既有 bug：initdb 階段的暫時 server 只聽 unix socket，腳本用 TCP 連不上，首次啟動時一個 database 都沒建（過去靠 `./dev.sh up` 事後補建才沒被發現）。
  - gateway 的 host port 8080 沒有程式在聽，拿掉，讓在本機跑的單體（`:8080`）可以和舊服務同時跑。
  - 驗證（2026-09-25）：空的 volume 首次啟動就建好 23 個 database；12 個 Go 服務的 Atlas migration、10 個 Java 服務的 Flyway migration（9.22.3，只警告未測試 18）都在 18 上套用成功；`make migrate` 可重跑，`make serve` 的 `/healthz`、`/readyz` 回 204，停掉 Postgres 後 `/readyz` 回 503。
- [x] **0.10 指令檔**
  - 指令檔一律是 `AGENTS.md`，所有 `CLAUDE.md` 移除（2026-09-25 使用者決定）：backend、admin、website 的內容併入各自的 `AGENTS.md`；兩支 App 的 `CLAUDE.md` 改名為 `AGENTS.md`。website 保留 Next.js 管理的規則區塊，`next dev` 因此只更新 `AGENTS.md`、不會再建立 `CLAUDE.md`（已用 Next.js 自己的函式驗證）。
  - 根目錄 `AGENTS.md`：monorepo 地圖、與 CI 相同的檢查、跨專案契約、共通規則。原本分散在各子專案「跨 Repo 共識」裡仍然有效的規則集中到這裡；`dev` 分支、promote、跨 repo session 這些公司時期的流程移除。
  - `backend/AGENTS.md` 改寫：單體的結構與規則、指令、仍然有效的契約規則。舊程式註解引用的「`CLAUDE.md` §N」指向私人封存的 `backend/CLAUDE.md`。
  - `backend/docs/dev-guidelines/` 裡只適用舊服務或已不再適用的 9 份規範，檔頭加上適用範圍與退場時間；責任邊界規範 §七 加註單體內 saga 與 outbox 的例外已不成立。
- [x] **0.11 CI**：新增 `backend-monolith` workflow，涵蓋 build、vet、`test -race`、arch、SQL、Atlas、Connect 生成物 drift、D9 gate、盤點 gate、integration 測試（OpenAPI drift 於 2026-09-26 隨 Connect 定案移除）。

**驗收**

- 在 backend 根 module 執行 `go build ./... && go test ./...`，全部通過。
- arch、SQL、D9、盤點四個 gate 的故意違規 fixture，都會讓檢查失敗。
- 在空的本機 Postgres 上，`hawkr migrate` 成功；`hawkr serve` 能啟動並回應 health check。
- 新的 workflow 在 GitHub 上是綠燈。

## 階段 A：Go 服務與 gateway 併進單體

- [x] **A0 gateway 當過渡入口，隨模組搬遷縮小**（2026-09-26 重新定義，Will 決定）
  - 原做法（gateway 的 REST handler 經 `internal/legacy` 整批搬進單體、單體取代 gateway）取消：對外契約改為 Connect（ADR `2026-09-26-external-contract-protobuf-connect.md`），每個模組搬遷時 API 都要重新設計，整批搬進來的約 600 支 REST handler 與測試都會再刪一次。
  - 做法（strangler facade）：gateway 繼續負責認證、CSRF、CORS、限流與還沒搬的模組的 REST，並依 service 名稱把 Connect 代理給單體（試點的「過渡期架構」，`gateway/internal/router/routes_connect.go`）。gateway 不再加功能，只做搬遷需要的改動。
  - 每個模組搬遷：gateway 刪掉該模組的 REST 路由、handler 與 gRPC client，單體的 `connectServices` 加一列（模組完成的定義）。
  - A2 identity 搬進單體時，入口移到單體：認證、session、CSRF、CORS、限流成為 `internal/httpapi` 的中介層，還沒搬的 REST 由單體轉給 gateway，gateway 改成信任單體帶的身分 header（與現在單體信任 gateway 的方式相反）。這樣 gateway 不必回頭呼叫單體驗證 session。
  - 最後一個模組（階段 B 的 Java 改寫）搬完時刪除 gateway（階段 C）。
  - 完成（2026-09-26）：Connect 代理與依 service 名稱的授權已在試點步驟 4 建好；之後的義務寫在模組完成的定義、A2 與階段 C。
- [x] **A1 content**（試點，2026-09-27 完成）
  - 用它驗證整套做法：模板、schema、Connect 的 handler，以及 media 的公開 API 加上呼叫 Java 的暫時實作。
  - 試點結束後，把學到的調整回寫模板與本計畫：模板見 0.5，本計畫的模組完成定義加上傳輸層的沿用盤點與特性測試的骨架。
  - 對外契約由 Connect 試點驗證並通過（ADR `2026-09-26-external-contract-protobuf-connect.md`）。
  - [x] 模組本體（2026-09-25）：`internal/modules/content` 的 schema 與新 baseline、sqlc、公開 API、unit 與 integration 測試；與 content-service 的差異寫在模組的 `CARRYOVER.md`。media 只有公開 API（`internal/modules/media`，登記在 `apiOnly`）。
  - [x] worker 角色：`hawkr worker`，第一個 job 是 website 的快取失效。
  - [x] http 層與 `internal/legacy` 裡呼叫 Java media-service 的 client（2026-09-25，Connect 試點的步驟 4）：`internal/httpapi/{rpc,content}`、`internal/legacy/mediaservice`，gateway 以 Connect 代理給單體。
  - [x] buyer-app 的 `recipe_model.dart` 把食譜 ID 解析成 `int`（`int.tryParse(...) ?? 0`），UUID 會被靜默變成 0：隨試點步驟 6.6 改成字串。
  - [x] 去向與刪除 content-service（2026-09-26）。刪除前的最後一次特性測試（試點步驟 8）同一份情境對舊的 gateway＋content-service 與單體都通過，四個 client 已換成 Connect（試點步驟 6）。
    - `rpc-servers.csv` 的 21 個 RPC 都填了去向：站點文案 3 支與 `GetIngredientSuggestions` 刪除，其餘對應到 Connect 的方法；content-service 沒有事件與副本。
    - gateway 刪掉 content 的 REST 路由、handler 與 gRPC client，現有 API 清單刪掉對應的 20 個端點與只被它們引用的 schema（`maxRESTOperations` 612 → 592）。`api/proto/content` 沒有 Java 呼叫方，連同 `pkg/proto/content` 與 Java 的副本刪除。
    - 盤點漏列的站點文案讀取方：gateway 的退貨文案 SSE 先讀 key `return-policy`、沒有值才退回 ai-service 的固定文案；後台頁刪除後已經寫不進值，改成一律由 ai-service 回固定文案。
    - 特性測試的 REST driver 與經 gateway 的執行（`scripts/characterize-legacy-content.sh`）隨 content-service 刪除；情境與 Connect driver 留在 CI 的 integration 測試，gateway 的 Connect 代理由 gateway 自己的 router 測試涵蓋。
    - `./dev.sh` 的 gateway 補上 `MONOLITH_HOST`（預設 `host.docker.internal`）：已搬進單體的模組在 compose 環境裡由 gateway 代理給本機跑的單體（0.9 讓兩者並存，但一直沒接上）。
  - [x] 模組完成的定義逐項核對（2026-09-27）
    - 公司時期未完成項：快照（wiki 的 legacy-backlog）沒有 A1 的項目。
    - 相關 ADR：版本門檻 ADR 的 D2、D7 加註；D10 的前提（兩個 repo、沒有共用套件）在 monorepo 不成立，由 `2026-09-27-app-version-gate-shared-package.md` 取代，檢查邏輯抽成 `packages/hawkr_app_update`（Will 決定）；首頁動態排序的 ADR 加註從未實作、依 D8 不搬。
    - D9：baseline 鎖在 317 個檔案、1210 個命中。
    - 獨立設計審查：9 項發現，沒有駁回。改 4：排程的 CHECK 與寫入端不一致（新 migration 與測試）、A7 與 B4 記下 banner 點擊行為要確認商品與貼文存在、設計書 25 與 50 加上單體註記、A1 逐項寫出結論。記 2：盤點表補上 CodeMeta 的 `AccountType`、`AssetReferenceType`；刪掉的兩條告警沒有替代，單體的監控（River job 的狀態、存活）記進 wiki 的 CD 待辦。交給 Will 決定 3 項並照決定做完：快取失效的重試改成退避（§9.5 的單體註記）、特性測試的共用部分抽成 `internal/httpapi/characterize` 並保留經 gateway 的執行到 A2（另一項「只剩一個 driver 的特性測試與 handler 測試重複」併入這個決定：A2 時一起退役）。
- [x] **A2 identity**（2026-09-29 完成；Clerk 已由自建登入取代，ADR `2026-10-30-identity-self-hosted-federated-login.md`）：來自 account-service，不含代行編排；入口從 gateway 移到單體（見 A0），IM 的 WebSocket 與還沒搬的 SSE、REST 經單體轉給 gateway，直到所屬模組搬遷。A2 計畫已依 D9 分流後刪除：沿用盤點在模組 `CARRYOVER.md`，決定在 ADR `2026-09-27-identity-opaque-sessions.md`、`2026-09-27-identity-clerk.md`（含後台改用 Cloudflare Access 的修訂）與 `2026-10-30-identity-self-hosted-federated-login.md`。
- [x] **A3 buyer、seller**：seller 不含推薦排行；buyer 往上的補資料移到 http。階段計畫已壓縮成 ADR `docs/adr/2026-11-23-buyer-seller-a3-execution-decisions.md`（其「相關」欄列出各決定所在的 ADR；原計畫與盤點取回：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller.md` 與同名目錄）；下面兩個子項已併入該檔的步驟 7。
  - seller 第一個 `*AppService`：實作錯誤模型 ADR `2026-09-25-api-error-model.md` D10 的賣家停權（`permission_denied` 加 `ErrorInfo.reason` `SELLER_SUSPENDED`，取代 9240 加 HTTP 409），在同一個變更加入 `ErrorReason` 的值、單體裡能力檢查的產生、client 把它轉成賣家身分的停權狀態，並端到端驗證（Connect 試點的通過條件 7）。能力檢查的做法（逐方法宣告、Redis 快取、fail-open）依模組完成的定義重新評估 ADR `2026-09-18-seller-capability-authorization.md`。
  - 申請成為商家：舊 gateway 的 `POST /app/sellers` 在 seller-service 建店並授予 SELLER 之後，才驗證城市代碼，驗證失敗回 400 而商店與角色已經寫入（A2 的 compose 驗收，2026-09-29）。搬進 seller 模組時，輸入驗證放在建店之前，建店與授予角色同一個 transaction。
  - 收款開通改走 payment port（PayUni 換 Stripe Connect，作品集為主）：決定在 ADR `2026-11-13-payment-onboarding-provider-port-stripe.md` 的「決定編號」。改的是 A3b 已完成的 7c、8b、8f（KYC、PayUni 綁定、後台審核）；付款、退款、撥款與物流的部分寫在 B2、B3、B8–B10。
  - A3 延後項（A3 計畫 11d 搬回，來源步驟見各項；觸發由 11d 補的已標明）：
    - seller-app 物流標籤期限 `labelExpireAt` 由 Java `LocalDateTime.toString()` 產生、不帶時區，App 一律當臺北時間讀；Java 時區不是臺北時會差 8 小時（11h 審查發現，未查 Java 實際時區）。觸發：B8 ordering 搬遷時契約改用帶時區的時間。
  - 商品與訂單側的停權連動（下架、取消待付款訂單）仍由 Java consumer 處理。觸發：B 階段 catalog、ordering 搬進單體時。
  - 賣家儀表板的訂單數據改呼叫 order 模組公開 API、刪 `GetStorePeriodOrderStats`／`GetSellerOrderStatusCounts` 的 legacy client，並重評自買單判斷（`buyer_id <> store_id` 比的是不同業務鍵，兩個區塊口徑不一致）。觸發：B 階段 order 搬進單體時。
  - 儀表板請求帶期間（`from`／`to`）。觸發：UI 要範圍選擇時。
  - 管理員理由（`close_reason`、刪帳號理由）的個資清理不動。觸發：隱私政策定稿或 A8 時重新評估。
  - 店家搜尋全表掃描。觸發：超過 1 萬列或 p95 超過 200 ms 時加索引。
  - 停權篩選以帳號陣列傳入清單、`ActingStore` 熱路徑的 query plan 未量測。觸發：p95 變差時清單改接專用查詢。
  - 後台「顯示全文」不加限流。觸發：A8 的稽核告警。
  - 第一個非 OWNER 後台角色、`GetSession` 回 permissions、UI 依權限隱藏（UI 改動先問 Will）。觸發：第二位管理員加入且職務確定時。
  - 代行資格併入後台角色。觸發：A10。
  - 指派、認領與審閱佇列實體化成工作項目表（跨模組合併亦同）。觸發：第 2 位有裁定權限的管理員、第一個推導不出的工作狀態、或 social／invoice 搬進單體時。
  - `ListReviewQueue` 效能線（5 千筆開著的待辦 p95 19.7 ms）。觸發：p95 超過 300 ms 時改實體化。
  - 升級用 `priority`。觸發：出現主管角色時。
  - QA 抽樣。觸發：第 2 位管理員，或每週裁定超過約 50 件時。
  - 申訴複核者不得是原決定者（條款 18.4）。觸發：出現第二個角色時。
  - 審閱佇列依呼叫者的權限過濾種類。觸發：角色開始分工時。
  - 案件聚合與「通報與措施的合併時間軸」。觸發：上線後第一次出現同一家店、同一事件 3 筆以上的通報時。
  - `REPORT_INVESTIGATE` 的調查期限與「等賣家回覆」的暫停規則。觸發：上線後累積 20 筆結案通報，取 P90 訂值並加暫停。
  - 透明度匯出。觸發：進入歐盟營運或台灣立法時。
  - 違規申訴的期限或「不能申訴」原因欄位（`can_appeal` 以外）。觸發：條款加上期限時。
  - SubmitKYC、統編查詢的限流用程序內計數。觸發：單體多於一個 instance 時改共用儲存。
  - 商業登記非 01 的名稱查詢對照。觸發：取得需要授權 IP 的名稱查詢端點的樣本時。
  - `SHIPPING_SETUP` 條件放寬成「PayUni 已註冊」並實測 C2C 與宅配能否在審核中建店；物流 Connect 方法宣告 `SHIPPING_SETUP`。作廢：超商與宅配開通隨 B3 刪除，不再放寬這個條件（`SHIPPING_SETUP` 的去留見 B3 子計畫）。
  - 物流表單改送鄉鎮代碼，刪 `taiwan_cities_data`、website 的同形表、兩端的臺台轉換與 `townByName`。觸發：開始搬物流模組，或取得 PayUni sandbox 時。
  - shipping 的 Uber 報價需要經緯度，沒有經緯度的地址報價失敗。作廢：Uber 與運費報價隨 B3 刪除（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 修訂），不再需要經緯度。
  - coupon 收券人清單的電話是空的（電話在 buyer）。觸發：coupon 搬進單體時（A6 crm 接上 buyer 電話查詢時可提前）。
  - sitemap 店家超過 45,000 家要分片（現在全部輸出並回報 Sentry）。觸發：店家數超過 45,000 時。
  - 第 6 刀 code-review 第 2 輪 5 個 nit（記憶滿 500 筆整個清空、`preview-host-noindex` 測試的 reset 位置、`lib/forum` 依賴 `lib/seller` 的共用記憶、`GetStore` 失敗時跳過討論串檢查、sitemap 測試名與斷言不符）。觸發：下次改店家或討論串 guard、sitemap 時一起修。
  - 店家 SEO 覆寫（賣家編輯店家處）。觸發：上線開索引後 Search Console 顯示店家頁標題問題時。
  - buyer-app `category_repository` 的手寫記憶體快取整個 App session 不刷新。觸發：B catalog 改寫分類讀取、改由 Riverpod provider 管理時。
  - `BatchGetStores` 的 100 上限在 TS 與 Dart 各一份（來源 `seller.proto` 註解）。觸發：上限改變時兩端一起改。
  - buyer-app 地址 ID 仍以 `int` 保存。觸發：結帳改走 Connect 時。
  - 非工程人員譯者或第三個語系出現時，共用文案改用 TMS。觸發：出現譯者或第三語系時。
  - website 語言切換器（設計要 Will 同意，網址不依瀏覽器語言導向）。觸發：`en` 加進 `publishedLocales` 之前（`LAUNCH_BLOCKERS` 閘門）。
  - `/en/<不存在的網址>` 回語系正確的 404（現在回 zh-TW 的 `global-not-found`）。觸發：同上。
  - en 介面英文文字齊全，含 `EN_IDENTITY.description`。觸發：同上。
  - middleware matcher 擋不到被排除前綴底下沒人服務的子路徑（`/images/products/1`、`/api/products/1`）。觸發：同上。
  - `navigation-layer` 測試補「非字面、非外部網址的 `<a href>` 必須來自 `useLocalizedHref`／`localizeHref`」。觸發：同上。
  - 商店頁 en 版（App Store Connect，不在 repo）。觸發：en 發佈門檻。
  - 規則 E 的 translator 判斷與 ARB 判斷沒有 mutant（mutation runner 沒有 `packages/` 的 stack）。觸發：runner 加套件 stack 時補。
  - CI mutation job 的 flutter stack 沒有真實清單跑過。觸發：第一份 Flutter 清單。
  - 法律文件中文正本與英文參考譯本的條款效力、R5 的詐欺犯罪危害防制條例第 37 條保存期（關店後 6 個月）請律師確認。觸發：上線前。
  - website 檢舉選單在 `useSellerSelf` 載入前短暫顯示於自己的店；`notice` 全空白未 trim。觸發：下次改 website 檢舉表單時。
  - 檢舉詳情的佐證只顯示張數、不顯示縮圖。觸發：使用者回饋需要回看佐證，或 admin 機敏檔路由開放檢舉人讀取（觸發由 11d 補，取自 wiki pending-details）。
  - 「我的檢舉」卡片與詳情不顯示商品名稱（沒有以 product_id 讀商品的 API）。觸發：商品模組提供以 id 讀取的公開 API 時。
  - website 補充說明字數上限（`validateSupplementDescription` 超長分支）與帳號選單「我的檢舉」入口沒有 vitest 測試。觸發：下次改這兩處時補測試並加進 mutation 清單。
  - website 店名讀取失敗時一直顯示佔位（`useStoreCardViews` 的 `settled` 沒有錯誤與重讀）。觸發：改 `useStoreCardViews` 或使用者回報時。
  - dev seed `01-account.sql` 先授 SELLER 後開店的空窗。觸發：改 dev seed 流程時。
  - [x] #2805 與 D5 outbound client 的遮罩：B2 步驟 2 完成（`97fb901d9`、`a2f4d92e4`；mutation 待 CI）。
  - 根目錄 pnpm workspace 引入 turbo。觸發：CI 時間成為瓶頸時。

A2、A3 的帳號、買家、賣家 ID 仍被 Java 服務存成 `BIGINT`，主鍵照 ID 策略的過渡規則暫用 `bigint GENERATED ALWAYS AS IDENTITY`，不用 TSID；最後一個 Java 消費者改寫後，以一個 migration 換成 uuid。
- [x] **A4 pricebook**：取消，不搬。pricebook 整個刪除（ADR `2026-10-27-general-ecommerce-scope-cut.md` D1），執行計畫 `2026-10-27-ecommerce-scope-cut`（已刪除，見該 ADR 文末修訂）步驟 5、6；完成時勾掉這一項。
- [x] **A5 invoice**：取消，不搬（Will 2026-12-16，ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D1、D2）：不做台灣電子發票，invoice-service 整個退場，排在 B8 之前的獨立步驟；以下子項只留作歷史，不再執行。原文：先不接手發票快照，等 B8 的 ordering。刪除 `internal/legacy/bizcalendarrelay` 時，一併刪 `platform/bizcalendar` 的 `CalendarImported` 事件型別與 `worker` 的 invoice client 接線。
  - 工作日行事曆（A3 計畫 10f-4，Will 2026-11-22）：invoice 搬進單體時刪掉 `services/invoice-service/internal/domain/bizday.go` 與 `invoice_business_day_mirror`，申訴 SLA 改用 `internal/platform` 的行事曆與假日資料。同時刪掉 10f-4b 為鏡像加的東西：單體的推送與它的 legacy client、推送用的環境變數、invoice-service 的 `ReplaceBusinessDayMirror` RPC 與涵蓋區間的表、相關告警規則。invoice 自己的曆制把補班的週六算成休息日（既有缺陷，10f-4a 記錄），改用 platform 的行事曆後消失，搬遷時加一個補班日的測試。
  - 機敏檔的後台讀取（A3 計畫 8f-1 留下的終點）：稅籍佐證與發票 PDF 改由 invoice 模組的 `/api/files/admin/invoice/...` 端點提供，網址由擁有者的 Connect 方法回傳，讀取經 `media.Media.ReadSecure`，存取紀錄進 invoice 模組（先寫再讀，寫不進去就不送），admin 的檢視不帶 asset ID。舊 invoice-service 的 admin 發票 PDF 下載目前不記讀取者，搬遷時一併補上。
  - 發票申訴的違規累計交給 seller（Will 2026-10-28，ADR `2026-09-18-invoice-service-architecture.md` 文末修訂）：invoice 搬進單體時刪掉 `seller_tax_profiles` 的 `violation_window_days`、`violation_threshold`、`suspension_days` 三欄與 `recommendation`、`suggestedSuspendDays`（含 proto、openapi、gateway DTO，以及 admin 申訴頁與建立處分對話框對它們的使用）；admin 改為顯示去重後的已確認申訴作為依據，由管理員經 seller 的 `CreateMeasure` 建立認定；決定發票是否新增認定類別（58A X-a、X3）。
- [x] **A6 review、im、crm**（緊接 A7，排在 A4、A5、A8 之前：A7 不寫往舊 im／review 的橋（S3），聊天與評價的封鎖、檢舉在 A7-4e 到 A6 的 client 步驟之間本機會失敗，Will 2026-10-18 接受（A7 計畫 Q1）；階段計畫已壓縮成 ADR（`docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md`、`2026-11-22-im-realtime-delivery-connect-streaming.md`、`2026-11-22-deactivated-identity-guard-at-owner.md`、`2026-11-23-review-im-crm-a6-execution-decisions.md`；原計畫取回：`git show 79c5bfa41:./backend/docs/plans/2026-11-19-a6-review-im-crm.md`），2026-11-23 完成（A6-0 到 A6-7a，PR #443、#444 合併進 dev）；決定 A6-D1 到 A6-D27 已拍板（Will 2026-11-19 起））
  - 封鎖（A7-D2 留下）：聊天與評價的封鎖、檢舉入口改用對話或評價的參照，im、review 以 in-process 呼叫 buyer、seller 的「是否封鎖」模組 API（A7-1b 建好，A7 不做 legacy gRPC）；moderation 加聊天與評價對象（快照、隱藏與還原 in-process）；CRM「黑名單」併入店家封鎖，分頁改名「封鎖名單」或拿掉；店家封鎖後訂單相關聯絡是否例外在這裡設計。完成時刪 `pkg/blocklist`、`pkg/moderation`。
  - A6 自己的橋（不是 S3 造成的）：review relay（給 Java order、product 與 notification）、crm 的 `order.completed`／`aftersales.refund.completed` consumer、coupon legacy client、orderservice 補 3 支方法；刪 legacy `reviewservice`、`crmservice` client（決定簡報 §1.2）。
  - A6 延後項（A6-7 收尾搬回，細節與觸發見階段計畫「延後」）：評分聚合改由 review 發布 `pub_*`、刪 Java 全量覆寫副本（觸發：catalog 搬遷）；CRM 投影改讀 ordering 的 `pub_*`、先評後退款不計分、im「進行中訂單」精確查詢（觸發：ordering 搬遷，B8）；notification 消費 review、im 事件並刪 relay（觸發：A8）；聊天回覆引用的 `reply_to` 契約欄位（觸發：產品要恢復）；seller-app 回覆評價與全部已讀畫面（觸發：做這兩個畫面時）；`api/proto/review` 與 `pkg/proto/review` 隨舊 seller-service 刪除（觸發：A3 收尾）。
  - IM 的即時通道依 ADR `2026-09-26-external-contract-protobuf-connect.md` D7 決定：預設是 server streaming 收訊息、unary 送出；需要瀏覽器上的雙向即時而保留 WebSocket 時，明列為第二套契約。扇出和 A7 拿掉的留言即時推一起設計（A7-D10）。
- [x] **A7 social**（2026-10-17 提前，排在 A6 之前；原本排在 A6 之後只是計畫分段）：階段計畫已壓縮成 ADR `docs/adr/2026-11-19-social-moderation-a7-execution-decisions.md`（其「相關」欄列出各決定所在的 ADR；原計畫取回：`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social.md`），本段只記結論。決定：A7-D1 到 A7-D5′ 見 `git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10d-a7-social-brief.md`（Will 2026-10-17）；A7-D6 到 A7-D13、S1、S3、Q1–Q6 見上述 ADR（選項原稿：`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/decision-brief.md`）（Will 2026-10-18）。規模：社群 REST 40 條（brief 口徑 42 含 2 條商品 hashtag）加代行貼文 6 條、RPC 34 支、表 10 張、事件 14 列；約 15.5 session【推】。
  - 新模組 social 與 moderation；封鎖在 buyer（個人）與 seller（店家）；店家內容被平台下架是 seller 的新措施種類「內容下架」；處分紀錄歸執行效果的模組（買家的社群處分在 social）；後台待辦加 moderation 的 `pub_*` 來源。
  - 排程發布歸 social；delegation 撤銷 session 時在同一個 transaction 取消，並以同步訂閱者寫稽核（A7-D6 選 D）。代行貼文 6 條路由在 A7 改走單體 Connect（S1），legacy SocialService 不寫，`api/proto/social`、`pkg/proto/social` 在 A7 收尾刪除。
  - 留言不即時推（A7-D10 不做），gateway 的留言 SSE 刪除；瀏覽數含匿名（每日換 salt 的雜湊去重）；計數同 transaction。
  - 店主 Connect Get（與 List 回同一個 Post 訊息），並刪除 `GET /app/sellers/posts/:id` 與 ADR `2026-09-26-external-contract-protobuf-connect.md` 文末修訂登記的 D5 例外（A3b 步驟 10d 第 3a-① 刀新增）。
  - 讚與留言的互動者身分：照 ADR `2026-10-17-social-actor-identity.md`（M1 (kind, id)、S2、I3）；`actor_id` 隨 buyer、store 換 uuid 時換型別。
  - content 的 banner 點擊行為（`post`）改成經 social 的公開 API 確認貼文存在，ID 格式同時換成 UUID：依賴表的 content 加上 social，並更新 ADR D2 的表（content 模組 `CARRYOVER.md` 的沿用盤點；現在只檢查非空）。
  - 賣家中心的動態數徽章改由伺服器提供數量：website 現在只從前 50 筆貼文算（`useSellerPosts`），超過就少算（A3 計畫第 4C 刀的決定）。
  - 完成（2026-11-19）：結果見 ADR `2026-11-19-social-moderation-a7-execution-decisions.md`；進度表與完成定義核對取回：`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social.md`、同目錄 `2026-10-18-a7-social/dod-social.md`、`dod-moderation.md`。
  - A7 延後項（各附觸發條件，自 A7 計畫搬回）：
  - 聊天與評價的封鎖、檢舉入口改送參照；im、review 改查 buyer、seller 的封鎖；moderation 加聊天與評價對象（隱藏與還原 in-process）；CRM「黑名單」併入店家封鎖；店家封鎖後訂單相關聯絡的例外；刪 `pkg/blocklist`、`pkg/moderation`（`internal/platform/textfilter` 成為唯一的詞典）。觸發：A6（決定簡報 §4 的 A6-0 到 A6-7）。
  - notification 消費社群事件、刪除 `socialrelay`；作者被隱藏內容與收到警告的推播（Q6）、帳號停權與解除的通知（消費 `accountsuspension` 的事件，帶理由，A7-D17）、依案件決定通知該案每位檢舉人（A7-D20）；封鎖雙方之間不送互動通知的規則從 relay 搬進 notification 建立通知的地方，帶著 A7-3 的同一個測試。觸發：A8。
  - `socialrelay` 的 `post.created` fan-out 每個追蹤者查兩次封鎖、一次買家資料（每人約三次讀取），而且每個追蹤者一次 `Enqueue`、沒有批次插入（`jobs.Enqueuer` 只有單筆）：追蹤者少時成本可忽略，relay 隨 notification 搬進單體（A8）而刪除。觸發：出現追蹤者超過 1,000 的店家。
  - notification-service 的自我略過（`template_handler.go` 的 `actorFieldByEventType`）把買家 ID 拿去比店家 ID，兩者編號空間不同，數字相同時正常通知會被誤丟；是舊程式既有的缺陷，A7-3 的 relay 已先以帳號擋下真正的自我通知。notification 搬進單體時改以帳號比對（Will 2026-11-17）。觸發：A8。
  - 買家處分的完整階梯（有期限的參與限制、次數、90 天累計）的參數與買家對處分的申覆（Q2 (iii)；brief「還不能定的」第 1 項）。觸發：買家條款寫好。
  - 處分理由的 App 與 website 畫面（Q6：A7 只做 API）。觸發：UI 稿核可。
  - 店家範圍留言列表（`ListStoreComments` 不指定貼文）跨貼文依 `comments.created_at` 排序，沒有店家層級的索引支撐，延遲隨店家留言總數成長（推論，未量測；A7-2c 審查）。觸發：上線前的效能量測，或單店留言量達到量測顯示列表延遲超標。
  - 討論區留言的讚（4a-1 拿掉了從未生效的按鈕，Will 2026-11-17）。觸發：產品決定要讓討論區能按讚。
  - 社群收件匣的 UI 稿。API 在 A7-2 先做，UI 稿在 A7-4 前另外核可，只擋 4a、4d 的收件匣畫面（brief 文案段末）。
  - 案件改判（moderation 的指令經各模組非手動的撤銷連帶撤銷，另加撤銷原因）。觸發：通報人對處置的申訴（10e R12）。
  - 軟刪貼文與留言的保留期和清理 job。觸發：隱私權政策訂出保留期。在那之前，買家刪除時只清掉列上的 PII（留言不存作者快照）。
  - 兩個請求同時下架同一則內容時，後到的撞 `measure_contents_one_enforced` 回未分類的 internal error 而不是 `CONTENT_TAKEDOWN_ACTIVE`（資料一致，只是訊息；A7-4b 審查）。觸發：上線前的錯誤分類盤點。
  - 後台建立內容下架時逐則讀 social 快照（最多 20 則，形狀檢查在讀取前；批次化要重寫三種內容的 owner 查詢與 reads 守門，A7-4a-2b /code-review）。觸發：上限調高到 20 則以上，或量到後台建立措施的延遲超標。
  - middleware 的兩份手寫 TTL memo（`lib/seller/canonical-redirect.ts` 的賣家、`lib/forum/thread-guard.ts` 的討論串）抽成共用 helper（A7-4a-2b 設計審查）。觸發：middleware 再加第三份同類 memo，或改其中一份的 TTL／容量規則。
  - 店家留言頁的頁面說明「查看 {name} 的留言與顧客討論」仍寫死中文、沒有 en（`SellerMessagesPage.tsx`）。觸發：Will 核可 en 文案。
  - website 預覽的貼文分頁改成唯讀：照原排程留在 10d 第 6 刀（A3 計畫），不併進 A7-4a。
  - A7-1c 留給 A7-4 的兩項（觸發：A7-4 的賣家端與後台畫面）：後台的類別下拉（`ASSESSABLE_CATEGORIES`）沒有社群的 `SPAM`、`HARASSMENT`、`HATE`，伺服器已接受；店主讀自己的店（`OwnerPosts`、`ListOwnPosts`）仍看得到被下架的貼文且沒有標記。
  - 單體 revalidate 失敗沒有告警（River worker 的失敗與 discarded job；Loki 規則只看舊的 `revalidate.send.*`）。觸發：單體告警管道建立時或上線前。
  - #3513 SLA 告警（moderation 待辦列 72 小時期限，無主動告警；Will 2026-11-19 延後）。觸發：單體告警管道建立時或上線前，屆時以「逾期待辦數」指標加告警規則。
  - 設計文件中 `social-service` 的殘留 166 筆、17 個檔（最多的是基本設計書 56 的 70 筆；41 號設計書 §7.1、§12.1、§13、§14、§15、§3.7 引用、bindings `comment.#`）。觸發：下次修改該設計書時，或 A10 文件整理。
  - `pkg/mq` 剩餘的 social routing key／event type 常數與 `socialrelay`。觸發：A8 notification 搬進單體時刪。
  - lockorder 檢查器看不到 SQL 函式內的鎖（`pub_lock_content_takedowns`）。觸發：再新增一個在 pub 函式內鎖列的機制時，改成檢查器可見的形式。
  - supply chain（dev 既有失敗）：`next@16.4.1` GHSA-mfr8-8qww-v76h、GHSA-vc7v-qv4w-wrv8（修正版 16.4.5，需 Will 同意升級）與 `osv-scanner.toml` 3 筆 unused ignore（GHSA-xxph-c9ww-hj94、GHSA-w573-9ffj-6ff9、GHSA-crwc-vw2r-qr6m）。觸發：立即（medium 90 天期限自 2026-11-19 起）。
- [x] **A8 notification**（完成，2026-11-26，Will 決定跳過 A8-6 的真機推播驗收；程式完成，真機驗收延後）：依 ADR `2026-10-05-notification-module.md`：通知型別定義在程式碼、逐一明確訂閱，不照搬 wildcard。決定：通知 ADR 的修訂與 `docs/adr/2026-11-23-notification-a8-execution-decisions.md`（A8 計畫 D0–D32 的對照在該檔；計畫已刪除，取回：`git show fc5131393:./backend/docs/plans/2026-11-23-a8-notification.md`）；行為規格 `backend/docs/modules/notification.md`。notification-service、gateway 通知路由與 SSE 平台、payload golden 契約、`pkg/mail` 已刪。
  - A8 延後項（階段計畫「延後項」搬回，2026-11-26）：
    - 接上 order、aftersales 的賣家工作區發布者（`notification.PublishSellerWorkspace`，D19）；到那時賣家中心沒有即時同步。觸發：order、aftersales 搬進單體（B8、B9）。
    - 還沒搬的服務的通知型別（訂單、出貨、退款、發票、商品認證、庫存與訂單逾期預警、`order.delivered`、ATM 退款通知參數）：逐一裁決（做型別並訂閱，或不做附理由），不經 `internal/legacy`。觸發：各發送端搬進單體（B2–B10、A5），由「模組完成的定義」的通知型別條目承接。
    - 食安事件通知近 6 個月購買者。觸發：B8。
    - 真實寄信驗收（Resend 帳號與交易信子網域）、真機推播驗收（Firebase、APNs、Notification Service Extension 的 App ID）。觸發：Will 買網域與完成 Apple、Firebase 設定（清單見階段計畫「需要人做的事」）。
    - SMS、LINE、Web Push 重新評估。觸發：未觸達率連續 4 週超過 10%。
    - 買家處分的申訴流程（階段計畫 D25）。觸發：上線前產品決定。
    - 特性測試豁免（階段計畫 D31，Will 2026-11-26，比照 A6-D27）；FCM 憑證錯誤告警延後（D32，Will 2026-11-26；觸發：單體告警管道建立時或上線前，同時承接未觸達率 metric）。
    - 設計審查的接受項（推播不收斂、`actor_account_ids` 無讀取端、停寄名單 HMAC 輪替、重送 `RequeuedAt`、串流無心跳、公告與 fan-out 兩套）：結論與重新評估條件在 `internal/modules/notification/CARRYOVER.md`「A8-8 設計審查的處置」。
- [x] **A9 agent**（完成，2026-11-25，Will 決定；決定見 ADR `2026-11-19-ai-service-monolith-scope.md` 與 `2026-11-20-ai-service-a9-execution-decisions.md`，pending P1–P5 細節在後者 Followup）
  - 階段計畫已壓縮成上列兩份 ADR 並刪除（取回：`git show a5af6fb77:./backend/docs/plans/2026-11-19-a9-agent.md`，附件同目錄）；本段以下是計畫建立前的原文。
  - AI 助理與 procurement 的串流（AG-UI，12 支 SSE）：依 ADR `2026-09-26-external-contract-protobuf-connect.md` D7 在這一步決定改成 proto 的 server streaming，或保留 AG-UI 的 SSE 並明列為第二套契約（AG-UI 是外部的開放格式）。
  - 採購不再依賴 pricebook（執行計畫 `2026-10-27-ecommerce-scope-cut` 已刪除，ADR `2026-10-27-general-ecommerce-scope-cut.md` D2）：品項只解析到平台分類樹與 LLM 召回，報價只看供應商報的價，沒有行情依據與價格冷熱判斷；`procurement_price_previews` 已刪行情欄位。A9 搬採購時不接 pricebook，也不恢復農產行情。
  - 延後項（原執行計畫 `2026-10-27-ecommerce-scope-cut`「延後」，計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂，2026-10-29）：
    - ai-service `cmd/resolver-eval` 的觀察邏輯（`observe` 仍照拿掉行情前的回應形狀解析），以及 `Unavailable` 與 `categoryDescribeStage` 的命名在拿掉 pricebook 後是否仍名實相符、`cropidentity.GateOption` 以 variadic 保留舊簽章的寫法。觸發：A9 搬採購、或下一次要跑線上 `resolver-eval` 時先審查。
  - A9 收尾後的 pending（P1–P5，細節在 ADR `2026-11-20-ai-service-a9-execution-decisions.md` Followup，Will 2026-11-25 決定之後再改）：D5 對 assistant 與 imageai 的例外、6 份 ai-service 時期 ADR 標 superseded、三份 `CARRYOVER.md` 補公司時期未完成項、獨立 design-review、API key／en 文案審閱／150 秒重連測試／Vercel 實量。
  - A9 延後項（A9 計畫的「延後」搬回，2026-11-25）：
    - `cmd/new-module` 模板的 integration test 產生無呼叫者的 `setup`，新模組在第一個真實測試前會被 `lint-monolith` 擋。觸發：下次跑 `make new-module`。
    - ~~notification-service 的 `MailConfig` 已無呼叫者。觸發：A8。~~（A8-7a 隨服務刪除，`pkg/mail` 於 A8-8 刪除）
    - ~~notification 直接訂閱單體採購事件、刪 `procurement` 的 relay。觸發：A8。~~（A8-3c 訂閱 `RfqPublished`，A8-3f 刪 relay 與 `delivery_state`）
    - 採購建單與商品讀取改 in-process（目前經 `internal/legacy` 的 ordering、catalog client）。觸發：B8 ordering、B4 catalog 搬進單體。
    - 召回 eval 與別名層。觸發：上線前需要召回率基準（A9-D7）。
    - LLM 指標接告警，並補回 AI 告警規則（供應商停用、設定不完整、token 預算逼近與用盡、抽取降級）。觸發：單體開始匯出指標（主計畫「單體告警管道」）。
- [ ] **A10 delegation**：從 gateway 搬出代行編排；session 與稽核資料留在 delegation 模組（原寫 identity，已併入 delegation）；治理部分（預檢、開始、撤銷、列表、授權）由 B4-6b2a4 接手，改走 `hawkr.admin.delegation.v1alpha1.DelegationAdminService`，舊 gateway 治理路由與舊 gRPC 治理 RPC 已刪；A10 只剩工作區編排與兩段式稽核。
  - 子計畫：`backend/docs/plans/2026-12-22-a10-delegation.md`（步驟、決定與進度只記在那裡）。
  - 代行寫入搬進單體時，在領域寫入的同一個 transaction 以 `FOR SHARE` 讀 session 列檢查狀態，再寫入與寫稽核（撤銷與寫入序列化）。理由：撤銷以 session 為準，gateway 與領域服務不同 DB 時無法保證撤銷前後的順序，同 DB 後成本只是一次加鎖讀取。
  - 代行貼文的 6 條路由排在 A7-2d 改走單體 Connect（A7 計畫 S1），A10 只剩商品與訂單的路由；A7-2d 完成後，代行 Connect 的第一版形狀（credential、能力、`request_id`、限流）記在 ADR `2026-09-27-delegation-module.md` 的修訂段，A10 沿用或修訂。
  - 代行改店面（gateway 店面四條路由目前固定回 503）：設計書 56 §6.1.7 與 §2.2 第 2 列附近仍描述 gateway 呼叫 seller-service `UpdateSeller`；A10 依 seller 模組的欄位與限制重新設計店面代行，並改寫這些段落（Will 2026-10-28）。
  - 代行營運有 24 條路由不在現有 API 清單裡（gateway 的 `routesNotInSpec`，另有 binary 代理 9 條等），搬遷時以路由表為準，不能只看 `openapi.yaml`。
  - website 的代行 client（`lib/api/delegated.ts`、`app/(delegated)/adm/api/_upstream.ts`）還送 `X-Requested-With`，理由是 gateway 的 CSRF guard；A2 之後 gateway 沒有這道檢查，入口的 CSRF 看 `Sec-Fetch-Site`／Origin。它在 56 號設計書的 header 允許清單裡，改 client 時一起改清單。
  - 從 B4 搬回的項目（觸發：A10 開工與 gateway 代行工作區移除）：代行理由碼的 `caseReferenceRequired` 旗標與 admin `model.ts` 的可空 `caseReference`（恆為 true，隨舊 gateway 代行 REST 刪）；稽核表的 `idempotency_key` 與唯一索引、`ON CONFLICT` 去重；舊 proto 的 `RecordAuditIntent`、`ConfirmAuditResult`（含 Batch）、`RedeemHandoff`、`GetCurrentSession`、`EndSession`、`RevokeSession`、`RevokeSessionsByActor`、`GetSessionSummary`；gateway 的 `/delegated-operations/current`、`/current/summary`、`/handoff/redeem` 與 `orchestrator.go`、`batch.go`；`pkg/delegation` 剩餘型別；`schedule:<id>` 一次寫入的需求。
  - 庫存稽核列沒記 SKU 與數量：2026-12-15 重判觸發已成立，改在 B4-7f 處理（catalog 庫存事件帶 SKU 與數量），不延到 A10。
- [x] **A11 discovery**：從 seller 搬出推薦賣家排行。主體已在 A3 步驟 7d、8c 完成（2026-10-03，`internal/modules/discovery`、`DiscoveryPublicService.SuggestRecommendedSellers`）。
  - `Orders`、`Products` 兩個 port 仍由 legacy 接 Java。觸發：B4 catalog、B8 ordering 搬進單體時改接 Go 模組。

每一步還要處理兩件事：
- 這個服務原本提供給 Java 呼叫方的 gRPC server，移進單體的 `internal/legacy/`。
- 這個服務原本消費的 Java 事件，改由 legacy 的 RabbitMQ adapter 接收。

另外，服務原本的樂觀鎖（seller、social、delegation 的 `expectedVersion` 與各領域的 `*_VERSION_CONFLICT` 碼；invoice 在 A5）改成 ADR `2026-09-25-optimistic-concurrency-etag.md` 的做法，列進該模組的沿用盤點。

**階段驗收**

- 12 支 Go 服務的目錄都已刪除；入口是單體，gateway 只剩還沒改寫的 Java 模組的 REST 路由（階段 B 逐一刪除）。
- 單體對 Java 的所有依賴都只經過 `internal/legacy/`。
- 舊的 Go CI workflow 已併入 `backend-monolith`。

## 階段 B：Java 改寫成 Go

每個模組開工前，先完成兩件事：
1. 這個模組對外 endpoint 的特性測試，已經以 REST driver 經舊 gateway 對 Java 跑過並通過；改寫後以 Connect driver 對單體跑同一份情境（ADR `2026-09-26-external-contract-protobuf-connect.md` D4）。
2. 列出這個 Java 服務的 integration 測試對照表。

順序依 ADR D8，由下而上：

- [x] **B1 media**：2026-11-24 完成（B1-1 到 B1-10，PR #455、#467 合併進 dev；Java media-service 已刪，B1-D7 修訂，Will 2026-11-24）。
  - 決定見 ADR `docs/adr/2026-11-21-media-b1-execution-decisions.md`（計畫已壓縮刪除，取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media.md`，附件同目錄）。
  - media 改成不認識業務（ADR `2026-10-03-media-references-owner-side.md`，Will 2026-10-03）：只存資產與生命週期（暫存→確認→刪除），引用只在擁有者的表；刪除是擁有者經 outbox 送出的明確指令，GC 只清過期沒確認的暫存檔；機敏下載由擁有者授權後向 media 要短效的簽章網址；拿掉 `asset_reference` 與 media 端的 `(ref_type, ref_id)`。B1 之前的做法（每個 ref 只有一個同步 job 寫引用、只精準解除退場的圖）在 B1 時換成確認／刪除的介面。
  - B1 搬儲存時要帶走的不變量：寫入 `public/` 的圖片剝除 metadata、只留方向（Java `ImageMetadataStripper`，49 號設計書 §8.1；2026-10-31）。
  - 延後項（原執行計畫 `2026-10-27-ecommerce-scope-cut`「延後」，計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂，2026-10-29）：CodeMeta `AssetReferenceType` 的食譜值（content 的食譜已刪）還被 Java media-service 使用。單體的 `media/ref_type.go` 與 `media/finalize_args.go` 已在 B1-5 刪除；`pkg/media/ref_type.go` 與 `pkg/media/client.go` 仍被舊 Go 服務（ai-service、invoice-service 的 `internal/client/media`）使用。觸發：CodeMeta 值隨下面「media 殘留清理」刪；`pkg/media` 隨最後一個 import 它的舊 Go 服務目錄刪除（`rg -l 'go-pkg/media"' -g '*.go' backend/services` 為 0 時），同時拿掉 `generate.sh --go-media` 與 `backend-monolith.yml` 的對應路徑。
  - B1 收尾後的延後項（來源：子計畫「範圍」的延後，2026-11-23 搬到這裡）：
    - Java 呼叫端與舊 Go 服務遷出後的 media 殘留清理（Java media-service 本身已在 B1-10 刪除）：四個 Java 呼叫端的 `MediaGrpcClient`、`java-proto` 的 `media.proto`、`api/proto/media`、`internal/legacy/gen/media`、CodeMeta 中仍被引用的 `AssetReferenceType` 值。觸發：最後一個 Java 呼叫端（B3、B4、B8、B9）與 Go invoice-service、ai-service 遷出。
    - Java 服務的 21 條上傳流程恢復（取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media/upload-routing.md` 第三節）。觸發：B3、B4、B8、B9 各自改寫時改用 Go media 的 `Confirm`。
    - 舊 Go 服務的 3 條上傳流程恢復（同附件第四節，B1-D11；評價圖、聊天傳圖已隨 A6-6 改走單體的 `Confirm`，B1-9）。觸發：稅籍證明與發票解鎖佐證是 B10；AI 風格縮圖已在 B1-9 改成 `imageai` 在自己的 transaction 內 `Confirm` 與 `MarkDeleted`。
    - 服務內部直傳的接線：託運單 PDF 走 `PutSecure`（B1-D14）。作廢：託運單隨物流商退場不存在（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-11-24 修訂），B3 不接；`PutPublic` 只收圖片的限制不變，`PutSecure` 留給之後有機敏檔案直傳的模組。
    - 公開圖片 CDN 快取拉長：目前 `Cache-Control: public, max-age=3600`（Will 2026-11-23）。觸發：有了「刪除資產時清 CDN 快取」的機制。
- [x] **B2 payment**：完成（2026-11-25）；決定見 ADR `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`（計畫已壓縮刪除，取回：`git show 4d5af0c1d:./backend/docs/plans/2026-11-23-b2-payment.md`）。物流財務與責任判定已刪（commit `5883f499e`）。收款模式改為 separate charges and transfers，轉帳機制在 B2 做（收款開通 ADR D20 修訂，Will 2026-11-23）。
  - 不改寫、直接刪（Will 2026-11-23）：PayUni 特有的流程 `AtmReactivationService`、`PendingPaymentReconcile*`、`PaymentReturnController`、`PaymentPageService`、`UnknownPaymentFallbackConsumer`、`PayUniRefund*Consumer`、`RescueRefundConsumer`，由 Stripe 的 webhook（inbox、event id 去重）與冪等鍵取代。
  - `createRefund` 依 D5 修正。
  - 換金流（收款開通 ADR D1、D5）：付款不再走 PayUni，改經 payment port，作品集的 adapter 是 Stripe Connect 測試模式；付款建立、webhook（先寫 inbox、event id 去重）都走 port。`internal/legacy/sellerserver` 回給 Java 的 `payuni_mer_id` 改由 port 的外部帳戶 ID 取代；Java 與 Go 舊服務的 PayUni 程式隨本步刪除。
  - B2 延後項（步驟 8 收尾搬回，細節見同一 commit 的子計畫「範圍」與附件 `adr-review.md`）：
    - 訂單的 `consolidated`／`is_consolidated_order` 與 invoice-service 依它判斷開立方的分支：多賣家合併付款不做（B2 範圍），欄位沒有新的寫入來源。觸發：B8 ordering 搬遷時刪欄位與分支，或 A5 invoice 接手發票快照時一起處理。
    - `orders.mer_id` 欄位（物流與售後仍讀，B2 起寫空字串）。觸發：B3 刪 Java shipping、B8 ordering 搬遷後沒有讀者時刪。
    - Stripe 對平台持有資金的時間上限：以 Stripe 官方文件查證並附連結；短於「完成期限加售後期限」時收款模式改 destination charges 加手動撥款。觸發：決定上線前。代理收付的法規前提同此觸發。
    - live 網域的 Apple Pay 註冊：每個顯示 Apple Pay 的網域用平台金鑰呼叫 `POST /v1/payment_method_domains`（docs.stripe.com/payments/payment-methods/pmd-registration）。觸發：決定上線前。
    - 非 B2 造成的 ADR 殘句與漏標狀態列（`adr-review.md`）：`membership-billing-payuni-period` 改 superseded by scope cut；`logistics-amount-semantics-separation`、`logistics-cost-true-up`、`responsibility-based-cost-attribution` 補 superseded by 11-15；`seller-governance-consolidated` 的保留期引用改指 `2026-11-13-seller-platform-review-and-identity-matching`；`public-store-identity-and-visibility` 的 PayUni 曝光條件與 MerID 句、`optimistic-concurrency-etag` :60 的 `RebindPayUni` 例子改寫。觸發：下一次動到該 ADR，最晚 B3 收尾。
    - 2026-09-18-webhook-two-phase-transaction（已刪除，見 git 歷史） 標 superseded。觸發：B3 刪 `payuni-webhook-service`（Uber 切片仍用兩段交易）。
- [x] **B3 fulfillment**（不建 `fulfillment` 模組）：2026-12-08 完成（子計畫步驟 0–8；PR #571、#575、#576、#577、#591、#603、#605）。
  - 決定見 ADR `docs/adr/2026-12-08-fulfillment-b3-execution-decisions.md`（P1–P6、R1–R10）；計畫已壓縮刪除，取回：`git show 762bad82d:./backend/docs/plans/2026-11-24-b3-fulfillment.md`（附件同目錄）。本段以下的條目若與該 ADR 衝突，以 ADR 為準。
  - 範圍（ADR `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 與其 2026-11-24 修訂）：出貨只做賣家自寄；`internal/modules/seller` 擁有賣家的運費設定（固定運費、免運門檻可空、處理天數 1–7、預設 3 個工作日）與純函式報價，經 Connect 對外，賣家設定畫面在本步做；出貨記錄與含出貨的訂單狀態機歸 B8 ordering，不在本步。`internal/arch/modules.go` 刪除 `fulfillment` 模組與指向它的邊。
    - 理由：台灣在地物流商的多賣家模式都要簽約（綠界的平台商 PlatformID 要專案合作開通、物流沒有平台商測試編號；PayUni 代理商 API 要簽約，2026-10-29 決定不簽）；國外的 Shippo Platform Account 要人工開通，EasyPost 開子帳號只能用正式金鑰，兩家都不支援台灣超商。業界做法（Etsy、eBay、Amazon、Shopee）把賣家自寄的出貨記在訂單底下，獨立出貨模組的必要條件隨物流商退場消失。
    - 物流 port 與模擬 adapter 延後到決定上線並簽物流合約時（ADR 修訂 D3）；webhook inbox 去重的示範由 B2 payment 承擔。
    - 不帶過來：PayUni 物流與 `payuni-webhook-service` 的超商、宅配建單與貨態；超商門市電子地圖、追蹤號碼的自動查詢、即時運費報價。client 上依賴這些的介面在本步一起刪（UI 流程改動先取得同意）。
    - 直接刪、不改寫、不留 stub 也不寫轉接（Will 2026-11-23、2026-11-24）：Java shipping-service 整個（Tcat、PayUni 建單、`ShipmentLabel*`、`BatchHomeLabelService`、`StoreMapService`、`BuyerStorePickupService`、`OnboardingService`、`ShipmentAnomalyService`、貨態與標籤對帳排程、運費規則與 `HolidayService`）、`payuni-webhook-service` 整個（連同 gateway 的 `routes_webhook_simulator.go` 與 `routes_payment.go` 裡的代理）、Uber 程式，以及 Java order、aftersales、product 與 Go invoice-service 裡依賴 shipping 的程式（order 的 `ShipmentCreationBackstopScheduler`、`ShippingFeeGrpcFetcher`）。B3 到 B8 之間 Java 訂單停在已付款、結帳運費固定 0；訂單完成、轉帳觸發、crm 的 `order.completed` 與有已付款訂單的賣家關店在這段期間不會發生（系統未上線）。有 client 介面的要先取得 UI 同意：超商門市地圖（buyer-app `store_map_webview_screen.dart`、`store_pickup_form_screen.dart`，website `lib/checkout/store-pickups.ts`）、seller-app 配送異常看板（`features/shipment_anomaly/`）。
    - 開工前的設計書盤點已併入子計畫步驟 1、7：設計書 65、06、20–23 改寫成自寄或加退場說明；`internal/legacy/sellerserver` 回給 Java 的物流 `MerId` 隨 Java shipping 退場刪除。
    - 假日：假日資料的擁有者已搬到單體 `internal/platform/bizcalendar`（A3 計畫 10f-4，2026-11-22）。Java `HolidayService` 與 `holidays` 表隨 shipping 刪除；原先列的 4 支匯入 RPC（`ImportHolidays` 等）在 proto 與程式裡不存在（B3 `interface-inventory.md` D6），沒有要刪的 RPC。
    - 延後出去的項目：出貨記錄、狀態機與收貨畫面見 B8；退貨物流見 B9；配送溫層欄位與 `shipping_ambient.go` 見 B4、B6。
  - 刪除 Uber 即時配送（ADR `2026-10-27-general-ecommerce-scope-cut.md` D4）：Java shipping 的 Uber 程式、payuni-webhook-service 的 Uber webhook、只服務它們的 proto RPC 與生成物、CodeMeta 的 Uber 值域、`.env.template` 與 `docker-compose-local.yml` 的 Uber 設定、`backend/docs/runbooks/uber-quote-retention/`，4 份 Uber ADR 標 superseded；設計書 03、06、09、58 描述 3003（Uber）的段落與 `backend/docs/runbooks/uber-quote-retention.md` 一併刪除；清單見原執行計畫 `2026-10-27-ecommerce-scope-cut` 的「延後」（計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂；Will 2026-10-29）。
  - 上一項的清單與觸發條件的來源是原執行計畫 `2026-10-27-ecommerce-scope-cut` 的「延後」（計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂）；補充範圍：CodeMeta 的 Uber 值域是 `ShippingMethod` 3003、`UberDeliveryOutcome`、`ShipmentAnomalyType` 的 4 個 UBER 值與錯誤碼 9024（`pkg/errors/bizcode`），Java 仍實作的 proto（order、shipping）裡的 Uber 欄位與 RPC 隨之刪除，client 裡斷言「3003 一律 unsupported」的回歸測試（website `lib/checkout/shipping-requirements.unit.test.ts`、`lib/seller/shipment-provider.unit.test.ts`，buyer-app `test/core/codemeta/shipping_presentation_test.dart`）在值域刪除時一起改。對外契約不帶配送方式：`ShippingMethod` 3001、3002、3003 刪除，3005（RFQ 站外出貨）由 procurement 以自己的欄位表達（B3 R2，Will 2026-11-24）。
  - 4 份 Uber ADR 與免運補貼、物流財務、運費快取、結帳免運降級 4 份 ADR 在 B3 標 superseded（指向 ADR `2026-11-15-fulfillment-seller-managed-shipping.md`）：`2026-09-11-uber-commerce-model-seller-direct`、`2026-09-11-uber-logistics-fee-charge-trigger`、`2026-09-14-uber-create-idempotency-precommit-key`、`2026-09-06-uber-webhook-slice-in-payuni-webhook-service`、`2026-09-11-free-shipping-subsidy-attribution`、`2026-09-11-logistics-finance-domain-ownership`、`2026-09-18-shipping-fee-cache-no-warmup-no-scheduler`、`2026-09-18-checkout-free-shipping-and-degradation`。
  - B3 收尾後的延後項（來源：子計畫「範圍」的延後與步驟 2c、4 的記錄，2026-12-08 搬到這裡）：
    - B8 ordering：出貨記錄、含出貨的訂單狀態機、承運商清單、client 出貨與收貨畫面、ordering→invoice 開票、結帳運費快照，見 B8 段；另加：`OrderStatus.DELIVERY_FAILED_NO_REFUND`（54）的唯一驅動事件已隨物流退場，保留或退役在 B8 狀態機設計時決定；order-service 的 `chk_orders_fulfillment_mode`、V14 回填的 `PLATFORM_LOGISTICS` 與新訂單一律 `SELLER_MANAGED`：不補 migration，隨 Java order-service 刪除；B8 的訂單表不建履約模式欄位（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-12-08 修訂，Will）。觸發：B8 開工。
    - B9 aftersales：退貨物流改買家自寄回填，見 B9 段。觸發：B9 開工。
    - B6 cart：結帳契約拿掉配送溫層——2026-12-08 改判（B6 計畫 D0、D9）：cart 沒有溫層欄位，Java 結帳的溫層隨 B8 刪 Java order 消失，不擋 B4-6c。
    - CodeMeta 仍被引用而保留的物流值：`ShippingStatus` 整組（website `shippingStatusText` 後備文字、Java `ShippingStatus`）、`ShippingMethod` `TAQBIN`、`ShippingType` `HOME_DELIVERY`、`CollectionModel` `PROVIDER_COLLECTED`。觸發：最後一個消費者（Java order／aftersales、website 舊訂單呈現）隨 B8、B9 退場時刪。
    - seller 授權路徑：刪 KYC 測試後，沒有 integration 測試走資料庫推導的條件經 `ActingStore` 回 FailedPrecondition＋`missingRequirements`。觸發：下一次改 seller 授權路徑時補一條等待刪除店家的案例。
    - 物流 port 與真實 adapter：觸發是決定上線並簽物流合約（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 修訂 D3）。
    - B1 的託運單 `PutSecure` 接線：已作廢（見 B1 段）。
- [x] **B4 catalog**（完成，B4-0 到 B4-7）
  - B4-0 到 B4-7 全部完成（2026-12-15，B4-7 為 PR #636–#641）。B4 計畫與附件已依 `backend/docs/plans/README.md` 刪除：決定在 ADR `docs/adr/2026-11-24-catalog-from-scratch-design.md`（D1–D20）、`docs/adr/2026-12-14-platform-workqueue-shared-queue-policy.md`、`docs/adr/2026-12-14-evidence-snapshots-owner-module-and-preservation-registry.md`、`docs/adr/2026-12-14-product-restriction-measures-visibility-and-categories.md`、`docs/adr/2026-12-14-content-match-repost-detection.md`、`docs/adr/2026-12-15-catalog-write-model-and-connect-contract-decisions.md`、`docs/adr/2026-12-15-storefront-product-lists-pagination-cards-and-home-blocks.md`，以及代行、冪等、錯誤句子、後台商品頁等同期 ADR（索引 `docs/adr/index.md`）；現行行為在 `backend/docs/modules/catalog.md` 等模組規格；沿用盤點見 `backend/internal/modules/catalog/CARRYOVER.md`。計畫全文、決定表與進度紀錄經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史，附件在同一 commit 的 `./backend/docs/plans/2026-11-24-b4-catalog/`。
  - 搬回主計畫的延後項（各帶觸發）：
    - A10：代行理由碼的 `caseReferenceRequired` 旗標與 admin `model.ts` 的可空 `caseReference`（三個理由碼都必填，旗標已恆為 true）。觸發：A10 開工。已併入下方 A10 條。
    - A10：6b2a3 延後的稽核 `idempotency_key`、舊 gRPC 代行 RPC 與 gateway `/delegated-operations/*` 路由。觸發：A10 移除 gateway 代行工作區。已併入下方 A10 條。
    - B8：ordering 在結帳時登記自己的媒體引用。觸發：B8 開工。已併入 B8 條。
    - Stage C：各模組 migration 壓成一個 baseline 的條目已含 catalog。
    - 其餘延後項（沿自子計畫，觸發不變）：D5 未改寫的端點（有畫面需要）；admin 新增／刪除分類（有分類管理畫面）；`RELEVANCE` 排序成本（量測到搜尋延遲超預算或低選擇性關鍵字退化，改 GiST `<<->` 或搜尋引擎，D15）；搜尋列表與總數不在同一快照（搜尋效能量測，或使用者看到件數與列表不一致）；D35 DSA statement-of-reasons 大類對應（要出透明度報告或服務歐盟用戶）；D44 TERREG 下架令與 NCMEC 通報步驟（服務歐盟用戶）；D38 事件維護的 `buyer_visible` 旗標（引入獨立搜尋索引時重議）；social／im／review 快照路徑改造（下一個新內容種類加入措施時）；D48 跨賣家觸發（開放權利人通報）；D62 商品 sitemap（上線前 SEO 工作，前置是公開商品 keyset 路徑與規模驗證）；D96 庫存頁逐 SKU 週銷量分析（B8 提供逐 SKU 週銷量）；procurement migration 取消舊格式時未取消進行中的 `CLARIFICATION_RESUME` run（上線前任何需要保留 procurement 資料的 migration）。
    - website `pnpm architecture:check`：B4 收尾已修掉過期的 `components/ui/Badge.tsx`（從未存在），檢查可以跑完，但回報 8 個既有的分層違規（`lib/` 往 `features/` 的向上 import 5 處、`app/` 路由內的相對 import 1 處、測試 import `app/` 2 處），不在 CI。觸發：把這個檢查接進 CI 時一併整理（需搬 `couponAvailability`、`sellerAgreements.gen` 等）。
    - 補測缺口：review 評分佇列沒有 crash 後重新認領的測試。擁有者：下一次改 `internal/platform/workqueue`。
    - 設計審查覆蓋缺口：2026-12-15 已補審 evidence、collection、screen 並對 Java 原始碼核對 CARRYOVER；發現由 B4-7f 處理。
    - ShippingTemperature 與 `product.proto` 的 `temperature`：擁有者 B8，移除條件是 Java order-service 刪除（見 B8 條與 catalog CARRYOVER）。
- [x] **B5 productimport**：不改寫，整個移除（Will 2026-11-15 範圍裁切，ADR `2026-10-27-general-ecommerce-scope-cut` 文末的 2026-11-15 修訂）。Java product-import-service、gateway 的 `/app/product_import_jobs` 端點、product 與 media 的匯入專用 RPC 與資料表、MQ 拓撲與 CodeMeta 值域一併刪除。
- [x] **B6 cart**（完成，2026-12-11，B6-1 到 B6-6c，PR #608–#623）
  - 決定見 ADR `docs/adr/2026-12-08-cart-b6-design.md`（D0–D20，Will 2026-12-08 至 2026-12-11）。計畫已刪除，取回：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart.md`（附件：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart/<附件>`）：只有登入買家的極簡購物車，不存快照；每位買家一列 `cart.carts` 當鎖與修改時間，90 天未修改整台刪（D18、D20）；結帳扣住歸 B8；運費預覽用 seller 報價純函式。沿用盤點 `backend/internal/modules/cart/CARRYOVER.md`。
  - 延後項：
    - `cart.proto` 與 Java 引用的那組項目，觸發是 B8 刪 Java order-service，列在 B8 段。
    - 訪客購物車：觸發是產品決定開放未登入加入購物車（之後加 `CartPublicService` 與合併，v1alpha1 可加）。
    - 跨裝置保存勾選狀態：觸發是出現這個需求（目前勾選由 client 帶在請求裡）。
- [x] **B7 coupon**（完成，2026-12-05，B7-0 到 B7-6，PR #551 與 dev `d91172b2e`）：決定見 `docs/adr/2026-12-05-coupon-b7-execution-decisions.md`（D1–D18）；沿用盤點 `backend/internal/modules/coupon/CARRYOVER.md`。計畫已刪除，取回：`git show f4182d3f6:./backend/docs/plans/2026-11-23-b7-coupon.md`（附件：`git show f4182d3f6:./backend/docs/plans/2026-11-23-b7-coupon/<附件>`）。
- [ ] **B8 ordering**（含原 B9 售後主線，分 B8a 結帳到完成、B8b 取消與退貨退款；不寫 legacy orderserver 轉接；B8a 同時刪 Java order-service 與 aftersales-service，ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D3–D5；子計畫 `backend/docs/plans/2026-12-16-b8-ordering.md`）
  - 從 B4 搬來：結帳建立訂單時，訂單快照用到的商品圖片要登記訂單自己的媒體引用（ADR `docs/adr/2026-10-03-media-references-owner-side.md`）；catalog 只釋放自己的引用，不替訂單保留圖片（catalog `CARRYOVER.md`）。同時 Java order-service 刪除時，刪 CodeMeta `ShippingTemperature`、`api/proto/product/product.proto` 與 `services/java/shared/java-proto` 的 `temperature`，以及 `legacy/catalogserver`、`legacy/catalogconsumer` 與 `product.proto` 剩下的三支 RPC。
  - 出貨記錄、含出貨的訂單狀態機歸 ordering，不建 `fulfillment` 模組（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-11-24 修訂 D1，B3 `premise-review.md` P1；Will 2026-11-24）。細節（表結構、狀態名、事件）在 B8 計畫決定，本條只列範圍：
    - 出貨記錄 0..N 筆（承運商、追蹤號碼、出貨時間），作品集先開放整單一筆；訂單的出貨狀態由出貨記錄推導。
    - 含出貨的訂單狀態機：賣家回填出貨；逾期未出貨取消（期限用賣家運費設定的處理天數）；逾期自動完成；買家確認收貨；買家回報「未收到」轉售後（B9）。
    - 結帳運費（B3 R6，Will 2026-12-08）：結帳在同一個 transaction 呼叫 seller 的 `QuoteStoreShippingFee` 並把結果快照進訂單；店家沒有運費設定時結帳失敗（`SHIPPING_FEE_NOT_CONFIGURED`），不收 0 元、不給預設運費。B3 到 B8 之間 Java 結帳運費固定 0（B3 P3）。驗收：integration 覆蓋有門檻免運、未達門檻、未設定三種情況，mutation 拿掉報價呼叫要變紅。
    - 配送範圍只限台灣本島（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-12-08 修訂，Will）：結帳以收件地址的鄉鎮代碼擋下離島，錯誤經 `ErrorReason`；訂單表不建履約模式欄位，承運商與追蹤號碼只在出貨記錄。驗收：離島地址結帳失敗的 integration 測試，mutation 拿掉離島檢查要變紅；schema 沒有履約模式欄位與物流商代碼。
    - seller 的 `QuoteShippingFee`／`QuoteStoreShippingFee` 在 B3 交付時沒有呼叫者：開工時依結帳快照需求（多店、要不要快照規則版本）重審簽章，再接線（B3 收尾設計審查）。
    - 承運商清單（賣家回填時選用）。
    - client 的賣家出貨畫面與買家收貨畫面（UI 流程改動先取得同意）。
    - 下游由 ordering 呼叫，不反向讀出貨狀態：ordering→payment 的轉帳觸發（發票已退場，ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D1）。
  - B2 留給 B8 的付款項（ADR `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`）：多店一次結帳（拿掉 Java `DIFFERENT_SELLER` 的等價限制，前提 B6、B3），`CreatePayment` 傳 N 張訂單；平台券依比例分攤到各店訂單、coupon 改鎖結帳群組（D14）；結帳頁內嵌付款（Stripe deferred intent，付款頁只留重試入口）；`CloseForOrder` 在 N>1 時只關那一張訂單。
    - 結帳呼叫 seller 的報價純函式（B3 交付），把運費快照進訂單；契約不帶配送方式。
    - 開工前先補出貨的特性測試：B3 沒有保留任何 Java 出貨或運費端點的語意，這份責任在本步（B3 計畫「驗收基線」）。
  - checkout 在單一 transaction 內完成：扣庫存、建單、鎖定優惠券、移除購物車已買的件數（ADR `2026-12-08-cart-b6-design.md` 2026-12-09 修訂，Will）。
    - 訂單依結帳請求帶的買家確認內容 `(sku, 件數, 預期單價)` 建立，不重讀購物車；任一列的現價與預期單價不符就整筆拒絕（「價格已變動」，經 `ErrorReason`），client 重新整理結帳頁。驗收：價格變動拒絕的 integration，mutation 拿掉比對要變紅。
    - 購物車只經 `cart.RemovePurchased(buyerID, [(sku, 件數)])` 扣件數（在本 transaction 內、扣完 catalog 庫存之後，依 `lockorder`）；購物車不是要買什麼的依據，請求裡不在購物車的規格照樣可以結帳。
    - 開工時決定建單與付款確認的先後：若要先確認付款再建單（例如 Stripe deferred intent 先確認），改成伺服器端的結帳紀錄（列、單價、總額、版本，進入結帳頁時建立），本條的請求內容就是它的雛形。
  - 訂單上的物流投影欄與付款副本刪除。
  - 新 schema 從零設計，不沿用 Java `orders`（B3 premise-review 選項 A，Will 2026-12-05；Java 過渡期不寫 Flyway V15）：不建 `fulfillment_mode` 單值欄，V14 其餘三個政策快照常數欄重審；不繼承新訂單恆寫 NULL 的舊配送欄位（`shipping_method` 等）及其跨服務讀者（gateway、invoice、aftersales、assistant 一併清）；不照搬 `VARCHAR(50/255)` 欄寬與 `ColumnWidth`，收件人姓名與明細用 `TEXT` + `CHECK (char_length(...) <= N)`；收件地址採結構化 twaddr 代碼＋明細，不搬 `InputValidator.requireAddress`（只收繁中、必含「號」的 PayUni 規則）。
  - 訂單的付款經 payment port（收款開通 ADR `2026-11-13-payment-onboarding-provider-port-stripe.md`）；`order.proto` 的 `shipping_status` 不再是 PayUni 狀態碼字串。
  - 訂單號重新設計，不照搬 `OrderNoGenerator`：`"O" + TSID % 10^9` 加上 `UNIQUE(order_no)`，約 3.7 萬筆訂單就有一半機率撞號（生日界）。訂單號是給人看的編號，另開 `UNIQUE` 欄，不由 ID 截斷或取模（PostgreSQL 設計規範 §二）。
  - agent 的「接受報價 → 建單」改在同一個 transaction 內完成，並標記 RFQ ADR 為 superseded。
  - B7 延後項（B7-6 收尾搬回，見 B7 ADR 的 D1、D3、D17）：刪除 `internal/legacy/couponserver` 的 order 部分（Validate／Reserve／Consume／Release，呼叫方都在 Java order-service），結帳在同一個 transaction 內呼叫 coupon 的 `Lock`／`Redeem`／`Release` 並改傳 voucher id；Java 的 `coupon_consumption_tasks` 隨 order-service 刪除；MEMBER 投影改成同 transaction 事件並 backfill，刪除 `internal/legacy/couponconsumer`；投影同時接收退款事件，全額退款的訂單不算數，買家在該店沒有其他有效完成訂單就移出會員（D17）。
- [ ] **B9 aftersales**：併入 B8（B8b），不建 `aftersales` 模組（ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D3）；以下範圍由 B8 子計畫承接。
  - 作品集範圍（Will 2026-11-23）：只做主線——買家取消（未出貨）→ 退款；買家申請退貨 → 賣家同意或拒絕 → 買家自寄並回填追蹤號碼 → 賣家確認收貨 → 退款；逾期由伺服器狀態機推進（賣家不回應、買家逾期未寄）。不做：平台介入裁決（`AfterSaleResolutionService`）與只為它存在的流程；部分退款只保留「指定金額，不超過可退上限」一種，不照搬各種變形。
  - 不改寫、直接刪（Will 2026-11-23）：平台建退貨物流單的 `ShipmentLabelConsumer`、`AfterSaleLabelRetryService`、`ShipmentCreationFailedConsumer`、`ReturnShipmentStatusConsumer`、`StorePickupTimeoutScheduler`，與 PayUni 特有的 `UnknownRefundFallbackConsumer`，以及只發營運告警的 `ReturnStuckAlertScheduler`（作品集沒有人值班接告警）；退貨改成買家自寄、回填追蹤號碼。退貨物流是買家自寄：買家填承運商與追蹤號碼，賣家確認收貨，不經物流商（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-11-24 修訂；B3 不做，B9 開工時做）。
  - 取消、退款任務、優惠券補償在同一個 transaction 內完成。
  - B7 延後項（B7-6 收尾搬回）：刪除 `internal/legacy/couponserver` 剩下的補償券轉接 `GrantSellerCompensationCoupon`；B8、B9 都完成後整個 `couponserver` 與 `internal/legacy/proto/coupon` 一起刪；售後在自己的 transaction 內呼叫 coupon 的 `IssueCompensation`，冪等鍵沿用 `(source_type, source_id)`（D4）。
  - 設定「進行中售後」旗標。
  - `refund_tasks`、`auto_refund_tasks`、`payment_refunds` 收斂成一張退款命令表：payment 的退款列（B2 `RequestRefund`，呼叫端冪等鍵）加上 payment 的 job 就是重試機制，aftersales 不另建重試任務表。
  - 退款經 payment port（收款開通 ADR `2026-11-13-payment-onboarding-provider-port-stripe.md`）；PayUni 的超商與 ATM 轉帳退款不再適用，非原路退款依 port 的能力描述處理。
- [x] **B10 finance**：退場（Will 2026-11-23）。賣家撥款在 B2 做（B2 計畫 D1、D6）；ordering 呼叫撥款在 B8 改 in-process；物流財務與責任判定的程式已刪（commit `5883f499e`、`125db5844`、`28a120564`），剩下的物流表隨 Java payment-service 在 B2 退場。平台手續費與對帳報表不做：作品集沒有營運人員對帳，separate charges and transfers 下的手續費只是轉帳金額少撥一段，真的要收時在 payment 的轉帳金額計算加一個費率即可；ADR `payuni-channel-fee-bearer` 在 B2 收尾時標 superseded。

**階段驗收**

- `services/java/` 已刪除，Java 的 CI workflow 也已刪除。
- 205 個 Java integration 測試全數對應到 Go 測試，或已標記退場理由。

## 階段 C：收尾

- [ ] 過渡期用 `bigint GENERATED ALWAYS AS IDENTITY` 當主鍵的模組（identity、buyer、seller 等），在最後一個 Java 消費者改寫後以一個 migration 換成 uuid（ADR `2026-09-25-row-identity-by-data-kind.md` D1）。必須在後端 CD（第 4 步）之前完成：上線前這個 migration 沒有資料成本，上線後連號 ID 就對外可列舉。
- [ ] 刪除 `internal/legacy/`、`api/proto/`、`pkg/proto/`、`services/java/shared/java-proto`，以及內部 gRPC 的 buf 設定（`buf.gen.yaml`、`buf.gen.legacy.yaml`）與 gRPC 相關依賴。對外契約的 buf（根目錄 `api/`、`buf.gen.connect.yaml`、各消費端的 `buf.gen.yaml`）保留。
- [ ] 前端：最後一個模組搬完時，刪除兩支 App 的 Dio 與手寫的 transport、web 的手寫 REST client；前端的 API base URL 與設定通過 D9 gate。
- [ ] 最後一個模組搬完時刪除 gateway 目錄，連同現有 API 清單（`api/openapi/openapi.yaml`）、gateway JSON contract gate 與路由覆蓋測試。
- [ ] 刪除 `infra/mq/`（含 Terraform topology）、`pkg/mq`、compose 裡的 RabbitMQ。
- [ ] 刪除 `pkg/`（剩下的內容此時應已全部歸入 platform 或各模組）。若 `go.work` 只剩單體，也一併刪除。
- [ ] CI：刪除 proto 生成檔比對、Java、以 module 為單位的 integration matrix；notification 模板契約測試改成每個通知型別的比對測試（ADR `2026-10-05-notification-module.md`）。
- [ ] 對外 API 的 package 從 `v1alpha1` 一次改名成 `v1`（ADR `2026-09-26-external-contract-protobuf-connect.md` D2）：proto 的 package 與目錄、單體的 `connectServices`、四端的生成物與引用；改名之後 `buf breaking`（`WIRE_JSON`）才開始擋破壞性變更。必須在後端 CD（第 4 步）第一次部署之前完成：上線後改名本身就是破壞性變更，也會換掉 CDN 的快取鍵。
- [ ] 各模組上線前累積的 migration 壓成一個 baseline（Will 2026-09-25 決定；B4 收尾時確認 catalog 也要在第一次部署之前壓成一個 baseline）：系統還沒上線，已套用的只有本機與測試的 database，壓掉沒有成本；第一次部署之後才開始累積。必須在後端 CD（第 4 步）第一次部署之前完成。
  - identity 的 `20260927071536_clerk_identity.sql` 為了既有列把 `accounts.clerk_user_id` 與 `admins.clerk_user_id`（之後改名為 `access_subject`）填成 `unlinked:<id>`：壓成 baseline 時這兩句一起消失，兩個欄位直接是 NOT NULL，沒有佔位值（A2 C9 的 design-review）。
- [ ] CodeMeta 生成器（`backend/docs/codemeta/scripts/generate.sh`）的 Go 輸出改成先寫出、再交給 `gofmt`，不再自己計算對齊（Will 2026-09-25 決定）：自算對齊是為了在沒有 Go 的 runner 上重跑生成比對，monorepo 的 CI 跑生成器時都有 Go。
- [ ] 刪除 CodeMeta：沒有任何值域的擁有者是 CodeMeta、也沒有舊的消費端時，刪除 `backend/docs/codemeta/`、生成器、`internal/platform/codemeta`、`pkg/codemeta`、`pkg/errors/bizcode`、gateway 的鏡像與各 client 的 CodeMeta 生成物（ADR `2026-09-25-codemeta-retirement.md` 過渡第 4 步）。
  - 延後項（原執行計畫 `2026-10-27-ecommerce-scope-cut`「延後」，計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂，2026-10-29）：CodeMeta 裡同時被 Java 用到、所以沒在該計畫刪的值域（`AssetReferenceType` 的食譜值、`ShippingTemperature`、`ProductCertification*`、Uber 的 `ShippingMethod` 3003 等；清單見上面 B1、B3、B4）。觸發：各值域隨最後一個 Java 消費者退場時刪；剩下沒有擁有者的值域，隨本項刪除 CodeMeta 一起消失。
- [ ] 賣家入駐文件改版時的重新同意（`pending_agreements`、`AcceptSellerAgreements`）：上線之前，或版本第一次在有真實賣家之後改版時加上，處理已入駐的賣家與換申請主體的情況（ADR `2026-10-19-seller-kyc-payuni-consolidated.md`「入駐同意紀錄」）。
- [ ] 賣家入駐文件上線前的條文工作（ADR `2026-10-19-seller-kyc-payuni-consolidated.md`「入駐同意紀錄」）：
  - 律師確認三份條文（賣家契約、KYC 個資蒐集告知、PayUni 條款的取得方式）。
  - 填入營運主體、聯絡信箱、平台網址等佔位符（`〔營運者名稱〕`、`〔聯絡信箱〕`、`〔平台網址〕` 等）：這是條文改變，正本的版本行要遞增，再跑 `pnpm gen:legal`。
  - 依代理商契約更正 PAYUNI_TERMS：取得條款正本存進 `website/docs/legal/`，manifest 改用 `doc`，版本改用正本的日期。
- [ ] website 首頁與關於頁整體的生鮮行銷調性文案改寫（原執行計畫 `2026-10-27-ecommerce-scope-cut`「延後」，計畫已刪除，見 ADR `2026-10-27-general-ecommerce-scope-cut` 文末修訂，2026-10-29；步驟 7 只刪了溫層、冷鏈、有機、認證等字句，沒有重寫整體語氣）。觸發：品牌文案改寫（作品集的品牌改名素材 `brand/` 定案後）。
- [ ] 文件：
  - MQ 事件總覽（36 號）、Proto 管理規範封存。
  - 設計書與模組的對應寫進各模組的 `AGENTS.md`。

**驗收**

- repo 裡不再有 `.proto`、`pom.xml` 和 RabbitMQ 設定。
- backend 的 D9 baseline 為 0。
- 單體的實體表沒有 IDENTITY 主鍵。

## 階段 D：前端改用生成的 client（2026-09-26 取消）

對外契約改為 Protobuf＋Connect 後，前端改用生成的 client 併進「模組完成的定義」（每個模組搬遷時一起做），收尾（刪 Dio 與手寫的 client、D9）移到階段 C。

## 進度

| 階段 | 狀態 | 備註 |
|---|---|---|
| 0 地基 | 進行中 | 已完成：0.1；0.2 的核心機制；0.3 的依賴方向、migration 與 query 隔離檢查；0.4 的 migration 套用器與 Atlas 開發設定；0.6 的 OpenAPI 規格與生成工具（2026-09-26 由 Connect 取代，規格改為現有 API 清單）；0.7 的 D9 gate；0.8 的盤點 gate；0.9 的本機環境；0.10 的指令檔；0.11 的 `backend-monolith` workflow（含 integration 測試）；0.5 的模組模板與 scaffold（2026-09-27，從 content 抽出）。單體統一使用 Postgres 18。前置修正：CodeMeta 的 Go 輸出從 `docs/` 移到 `internal/platform/codemeta`，因為中文目錄名不是合法的 import path，會讓根 module 無法建置 |
| A Go 併入 | 進行中 | A0、A1、A2 完成；A4 取消（pricebook 刪除）。A3 完成（2026-11-23，決定見 ADR `2026-11-23-buyer-seller-a3-execution-decisions.md`；延後項見 A 段「A3 延後項」）；收款開通換 Stripe 已完成，決定在 `adr/2026-11-13-payment-onboarding-provider-port-stripe.md`。A7 完成（2026-11-19：social、moderation 進單體、social-service 與 40 條社群 REST、6 條代行貼文路由刪除，四端改 Connect；決定見 ADR `2026-11-19-social-moderation-a7-execution-decisions.md`）。A6 完成（2026-11-23：review、im、crm 進單體、三個舊服務與 33 條 REST 刪除，四端改 Connect；兩支 App 真機登入驗證延後，延後項見 A6 段，決定見 ADR `2026-11-23-review-im-crm-a6-execution-decisions.md`）。A8 完成（2026-11-26：notification 進單體、舊服務與通知路由刪除，四端改 Connect；兩支 App 真機推播驗收延後，延後項見 A8 段）。A5 取消（2026-12-16，發票退場）；A10 未開始（A9、A11 見各段）|
| B Java 改寫 | 進行中 | B1、B2、B3、B4、B6、B7 完成；B5、B10 取消；B8（含 B9 售後主線）規劃中（2026-12-16） |
| C 收尾 | 未開始 | |
| D 前端 client | 取消（2026-09-26） | 併進模組完成的定義，收尾在階段 C |
