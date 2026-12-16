# 後端改為 Go modular monolith：架構決策集（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-09-24-go-modular-monolith.md` 的原決策與 11 則修訂；原檔保留歷史） |
| 領域 | architecture |
| 日期 | 2026-12-06 |
| 影響範圍 | 整個 `backend/`（單體與過渡期 Java／gateway）、`api/`、前端的 API client |
| 取代 | `2026-09-24-go-modular-monolith.md` |
| 計畫 | `backend/docs/plans/2026-09-24-go-modular-monolith.md` |
| 盤點資料 | `backend/docs/plans/2026-09-24-go-modular-monolith/`（快照：monorepo `6c8bc0c15`） |

> 本檔整合 `2026-09-24-go-modular-monolith.md` 至今仍然成立的所有決定；已被取代的中間敘述（例如 OpenAPI spec-first、k8s 部署目標、已刪模組與早期 D3/D9 過渡文字）不保留，歷史與原始脈絡見原檔。

## 脈絡

- 系統**從未上線**：沒有真實使用者，也沒有要保留的資料，開發者一人加 coding agent。
- 遷移起點為 22 個 deployable（12 Go、10 Java）加 gateway：22 個資料庫、257 張表、730 個 gRPC RPC、212 筆 MQ 事件，服務之間存在 15 組雙向呼叫環，跨庫靠 outbox、saga、補償 worker、去重表拼湊一致性且已有多處缺口。
- 不可動的約束：
  - **部署目標（2026-11-01 定案）**：單體部署在 OCI 東京 `oci-a1`，website 部署在 Vercel（`docs/adr/2026-11-01-website-hosting-vercel.md`）；公司時期 k8s ＋ Cloudflare 的約束已不成立。
  - **不得連到舊公司端點（D9）**：prod 與 dev 都算，本機與 CI 一律使用本機服務或測試替身。

## D1 單一 Go module、單一 binary 的 modular monolith

**考慮過**：(a) 維持微服務 (b) 只合併 Go 服務、保留 Java (c) 單體，但保留 `go.work` 底下的多個 Go module

**決策**：`backend/` 目標為單一 `go.mod`、單一 binary，以 `serve`、`worker`、`migrate` 三種角色執行；Java 全部改寫成 Go。

- **否決 (a)**：微服務解決「多團隊獨立部署」的組織問題，在此不存在，卻須承擔全部維運與跨庫一致性成本。
- **否決 (b)**：兩套 toolchain 與慣例，且 Java 與 Go 無法共用 transaction，拿不到 D4 收益。
- **否決 (c)**：多 module 會保留各自版本與 CI matrix；邊界改由 `internal/` 與 arch test 強制（D2）。

## D2 模組邊界：由 arch test 強制的單向依賴圖

**模組的定義**：一組業務規則（不變量）與這些規則所管資料的唯一擁有者。

- 位置：`backend/internal/modules/<名稱>/`。
- 公開：`<名稱>.go`（對外方法與型別）、`events.go`（發出的事件）、`ports.go`（需要上層實作的介面）。
- 隱藏：`internal/` 底下的實作依子領域分包（`docs/adr/2026-09-27-module-internal-structure.md`），其他模組 import 不到。
- 擁有：一個 Postgres schema，只有它能寫入。
- **模組 `AGENTS.md`（2026-10-28、2026-10-31 定案）**：只放改程式前必知的固定七節與不變量摘要（6,000 bytes 上限，由 `.agentfile-lint.toml` 與 CI 守住）；行為規格的唯一來源在 `backend/docs/modules/<模組>.md`（詳見 `docs/adr/2026-10-31-agents-md-layering-consolidated.md`）。

**現行模組與依賴**（機械檢查的唯一來源是 `backend/internal/arch/modules.go`；`platform` 不是模組，可被依賴但不得依賴任何模組；`(http)` 可依賴全部模組）：

| 模組 | 內容與邊界 | 可依賴 |
|---|---|---|
| `preservation` | 跨模組證據保存登記（hold registry） | — |
| `contentmatch` | 內容下架指紋庫與重刊比對待審 | — |
| `identity` | 帳號、登入、opaque session、後台角色 | — |
| `media` | 資產儲存與生命週期（不認識業務） | — |
| `payment` | 收款帳戶、付款、退款、撥款（Stripe Connect + port；webhook inbox 在 `internal/platform/inbox`） | — |
| `buyer` | 買家資料、追蹤、收藏、封鎖、補貨訂閱 | `identity`, `media` |
| `seller` | 賣家入駐、KYC、治理、停權、運費設定、報價函式（不含推薦排行） | `identity`, `media`, `payment` |
| `content` | 首頁內容、banner、App 版本門檻 | `media`, `social`, `catalog` |
| `catalog` | 商品、規格 SKU、庫存、平台分類（無配送方式／運費） | `seller`, `buyer`, `media` |
| `invoice` | 電子發票與（B8 移交後的）發票快照 | `payment`, `buyer`, `seller`, `media` |
| `cart` | 購物車 | `catalog`, `buyer`, `seller` |
| `coupon` | 優惠券錢包與鎖定核銷 | `identity`, `buyer`, `seller` |
| `ordering` | 訂單、結帳與賣家自寄出貨記錄／狀態機 | `cart`, `coupon`, `catalog`, `payment`, `invoice`, `buyer`, `seller`, `identity`, `media` |
| `aftersales` | 買家取消／自寄退貨與退款觸發 | `ordering`, `coupon`, `payment`, `buyer`, `seller`, `media` |
| `review` | 訂單商品評價 | `ordering`, `catalog`, `buyer`, `seller`, `media` |
| `im` | 即時聊天 | `ordering`, `buyer`, `seller`, `media` |
| `crm` | 賣家顧客標籤與會員投射 | `buyer`, `seller` |
| `finance` | 過渡期保留（物流財務與責任判定已隨範圍裁切與 B2／B3 退場） | `aftersales`, `ordering`, `payment` |
| `social` | 店家貼文、留言、討論區 | `buyer`, `seller`, `media` |
| `discovery` | 推薦賣家排行 | `ordering`, `catalog`, `buyer`, `seller`, `review` |
| `delegation` | 代行授權、session、稽核與編排（獨立模組，不拆在 identity） | `identity`, `seller`, `ordering`, `catalog`, `social`, `media` |
| `accountdeletion` | 刪除帳號申請與清理流程 | `identity`, `buyer`, `seller` |
| `accountsuspension` | 帳號層停權單一入口 | `identity`, `seller` |
| `moderation` | 內容檢舉、案件、處置下架 | `social`, `seller`, `buyer`, `accountsuspension`, `media`, `review`, `im` |
| `reviewqueue` | 後台審閱佇列（聚合 `seller`/`payment`/`moderation`/`contentmatch` `pub_*`） | `seller`, `payment`, `moderation`（加 `PlatformPubDependencies: contentmatch`） |
| `procurement` | AI 採購（RFQ 與賣家報價；不含已刪的站外供應商入口） | `ordering`, `catalog`, `buyer`, `seller` |
| `assistant` | AI 買家助理 | `ordering`, `catalog`, `buyer` |
| `imageai` | AI 修圖、配額與風格管理 | `seller`, `media` |
| `notification` | 站內／email／推播通知（顯式訂閱發布方事件） | `identity`, `buyer`, `seller`, `review`, `im`, `social`, `procurement`, `delegation`, `payment`, `accountsuspension`, `moderation`, `coupon` |

- **已裁切或合併而不建的模組**：`pricebook`（`2026-10-27-general-ecommerce-scope-cut.md` D1 刪除）、`productimport`（同 ADR 2026-11-15 修訂刪除）、`fulfillment`（`2026-11-15-fulfillment-seller-managed-shipping.md` 修訂：運費設定歸 `seller`、出貨記錄歸 `ordering`）、`agent`（`2026-11-19-ai-service-monolith-scope.md` 拆為 `procurement`、`assistant`、`imageai` 且刪供應商入口）；定期配送設計書 67 已刪除。
- **反方向需要三選一**：(1) 單純顯示組裝移到 `httpapi`；(2) 下層通知上層改用同 tx 事件（D4）；(3) 下層需要上層前置檢查改用 port（目前已知僅剩 `accountdeletion` 定義、由 `ordering` 實作的「無未結訂單」檢查；原 seller 貼文前置檢查已於 2026-10-03 刪除）。

## D3 單一 database、每模組一個 schema、禁止跨 schema SQL

**決策**：
- 一個 Postgres database，每個模組一個同名 schema，不建跨 schema FK，參照其他模組一律存 ID。
- 模組自己的 `backend/internal/modules/<名稱>/db/` 分成兩個 desired-state 檔：`db/schema.sql` 放表、約束與索引（Atlas `src` 唯一讀取檔，避開 Atlas 社群版不支援 view），`db/objects.sql` 放 view、函式與複合型別（migration 以 `atlas migrate new` 手寫，`TestSchemaFileMatchesMigrations` 與 sqlc 依序讀兩檔）。`hawkr migrate` 於啟動前套用全部模組，無跨模組順序依賴。

**跨模組讀取的判斷順序**：
1. 資料的擁有者對嗎？用來篩選或排序的資料歸查詢方所有，事實發生方呼叫 API 更新。
2. 只是依 ID 取資料或補顯示欄位：批次呼叫對方的 Go API。
3. 各來源都擁有全部篩選與排序鍵：在 `httpapi` 依同一個全序做 keyset composition。
4. 要用下層模組的屬性篩選或排序：join 下層擁有者發布的唯讀 `<owner>.pub_*`（view 或帶時間參數的 `BEGIN ATOMIC` SQL 函式，時間由請求 clock 傳入；`db/pub.sql` 宣告回傳形狀，`CREATE` 僅允許 `CREATE SCHEMA` 與 `<自己>.pub_*`）。只有 `modules.go` 允許的上層模組才能 join。
   - **sqlc 模組**：`sqlc.yaml` 只讀自己的 `schema.sql` 加允許模組的 `pub.sql`，不合法的跨 schema 參照在生成時失敗，並由契約測試驗證 `pub.sql` 與實際 migration 一致。
   - **go-jet 模組（如 `social`）**：`make jet` 僅為自己生成表型別，跨模組只經 `pub.sql` 生成包裝（`internal/pubsql`）；逃生口（`CustomExpression`、`Token`、`Raw*`、`NewTable`）只許出現在生成檔（AST 測試），且每支登記 query 渲染出的 SQL 皆由 `internal/platform/querycheck` 以 pg_query 解析驗證。
   - 規則 6 例外僅剩 `RETURNS trigger` 函式。
5. 非同步讀取模型（outbox 投影表）：僅在實測 p95 超標、跨 `pub_*` join 無法靠索引解決時才建；以來源 tx 內 `InsertTx` 排入帶 ID 與版本的唯一投影 job，結算時比對版本並附掃描與重建指令，指令端不變量一律同步問擁有者。

## D4 Transaction 共用、跨模組鎖順序與縮窄後的同步事件

- **Transaction 由最上層 use case 開（`InTx`）**：被呼叫模組從 `ctx` 共用同一個 transaction；對跨模組開放的公開方法不得使用 `InReadSnapshot`（改提供加入呼叫方 tx 的入口如 `CreateInTx`，撞唯一鍵後不得在同一 tx 繼續下 SQL）。
- **同 transaction 事件（`events.go`）只做兩件事**：只寫自己列且無法在讀取時推導的原子狀態變更，或只排入 River job／寫 inbox（能於讀取時推導的可見性一律改 join `pub_*`）。
- **全域鎖順序（2026-11-06 修訂，由 `platform/lockorder` 機械檢查）**：每一次列鎖（`FOR UPDATE`/`FOR SHARE`/`UPDATE`/`DELETE`/衝突 `INSERT`）一律遵守 `lockorder.Modules` 由下往上順序：identity 帳號（`Identity.LockAccount`）→ buyer → seller（stint → 申請 → 公告列；措施與通報在店家後）→ 上層依 `modules.go` → 編排者最後；不得在鎖住上層列後再同步鎖定下層會碰的列。

## D5 外部 provider 呼叫與 webhook inbox 機制

- **出站呼叫不在 DB transaction 內**：先 commit 帶冪等鍵的模組業務 intent 列並排入 River job，由 worker 在 transaction 外呼叫外部 provider（Stripe、AMEGO、Apple、R2、FCM、LLM 等），再於新 transaction 寫回結果。
- **入站 webhook 單一機制（`backend/internal/platform/inbox`）**：`inbox` schema 擁有以 `(provider, event_id)` 唯一定址的收件表；入口驗簽後同 tx 寫 inbox 並排派送 job，commit 後回 2xx，模組 handler 由派送 job 呼叫後標記已處理，平台層負責補掃與到期清理。

## D6 非同步機制：River 取代 RabbitMQ

- 所有非同步任務、延遲／週期排程與高併發熱點計數（或批次更新）一律改用跑在 Postgres 上的 River；job 與業務寫入在同一 transaction 內排入。RabbitMQ 與 `backend/infra/mq/` 隨階段 B 完成在階段 C 一併刪除。

## D7 對外 HTTP 契約：Protobuf ＋ Connect（取代 OpenAPI spec-first）

- 原 D7（OpenAPI spec-first）已被 `docs/adr/2026-09-26-external-contract-protobuf-connect.md` 取代：對外 API 唯一來源是根目錄 `api/`（`buf lint`／`buf breaking`），由 `buf` 生成 Connect server 與 `@hawkr/api` TS client；`backend/gateway/` 退化為過渡期的 strangler facade，隨模組搬遷逐一縮小並於階段 C 刪除。

## D8 遷移策略：Strangler 並存（Go 先併入、Java 由下而上改寫）

- **階段 A**：先併入 Go 服務，對外入口於 A2 移至單體 `internal/httpapi`；單體對未搬遷 Java 服務的暫時呼叫與給 Java 的舊 gRPC／MQ 轉接集中於 `backend/internal/legacy/`（模組不得 import 它）。
- **階段 B**：依 `modules.go` 從葉節點往核心逐一將 Java 服務改寫成 Go，當下直接改用 in-process 呼叫與單一 tx，不重寫過渡 outbox/saga；退場前須通過特性測試與 Java integration 對照表。
- **階段 C**：最後一個 Java 服務與 gateway 退場後，移除 `internal/legacy/`、內部 proto、RabbitMQ、CodeMeta、`BIGINT` 過渡主鍵（換 UUID）與將對外契約 `v1alpha1` 升為 `v1`。

## D9 不連到舊公司端點的現行做法（2026-11-23 修訂）

- 原本計畫建置的 CI denylist gate 不建；「不連到舊公司端點」改由**設定面**維持：已刪除舊公司預設設定項（如 `TGOS_BASE_URL`），`MEDIA_BASE_URL` 在 compose 為必填且 `.env.template` 留空，沒有路徑能在未明確填入時連到舊公司，本機與 CI 一律使用本機服務或測試替身。

## 後果與重新評估

- **接受的代價**：單一 process 持有所有憑證；單一 Postgres 為共同故障點；遷移過渡期需維護 `internal/legacy/`；發票憑證無法透過獨立程序隔離。
- **重新評估的條件**：某模組需要獨立擴展或部署節奏、開發團隊擴編需分團隊擁有、或定期重跑 `cochange.py` 發現跨模組耦合度持續偏高時。
- **受影響的既有 ADR**：`2026-09-18-rfq-acceptance-order-atomicity.md` 整份 superseded；`2026-09-18-invoice-service-architecture.md` 的 ADR-01 改為獨立模組；`backend/docs/dev-guidelines/backend-service-responsibility-boundaries.md` §七 已加註單體例外不成立。
