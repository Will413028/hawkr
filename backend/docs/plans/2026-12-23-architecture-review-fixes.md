# 架構審查修正：模組照寫入者與同交易規則重切、金流指令落成業務列、可部署可觀測

**Goal：** 2026-12-23 架構審查的 16 項發現（附件 `findings.md`）每一項都修到業界從零設計的做法，不留繞路機制。終態：

- 依賴表描述的是執行期實際的呼叫方向，例外只有 3 條具名、唯讀或策略注入的反向 port，清單只能變短。
- `seller` 只留店家身分、KYC、封鎖名單與店家層的限制狀態；治理案件、處分與檢舉在頂層的信任與安全模組；下架狀態在各內容擁有者。
- 公開的鎖方法只剩對帳號、買家、店家的狀態檢查，而且只被金錢與法律流程呼叫；`pub_*` 裡沒有會上鎖的函式。
- 必須完成的金流指令（退款、關閉付款）不會因 job 遺失而停住：由已提交的列推到終態（機制見 D6）。
- 單體有映像與部署設定，觀測資料以 OTLP 送出，被丟棄的 job 有告警。

驗收見步驟 17。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md`（全域約束、模組完成的定義、階段 C）。延後項在收尾時搬到該檔「階段 C：收尾」的清單。

**決策：** 方向由 Will 2026-12-23 拍板（見「決定」D1–D3）；ADR `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`。

**附件：** `backend/docs/plans/2026-12-23-architecture-review-fixes/findings.md`：16 項發現、證據位置、處置與對應步驟，快照 dev `c2de84baf`。步驟 6 產出 `module-map.csv`。步驟 17 前兩份的處置與去向欄不得有空格。

## 前提（2026-12-23 對照程式核對）

- 會改到或取代的既有部署是否在線：不在線，從未上線。不留相容窗口、不搬資料；每一步的回滾是 revert。搬表寫的 migration 會在階段 C 壓成 baseline。已確認（根目錄 `AGENTS.md`「上線前不受相容性約束」）。
- B8 還沒做的是 11-3（website、admin 畫面）、11a（訂單個資到期清除）、12（收尾）；A10 已完成（2026-12-24，計畫已刪除）。剩下的不會重寫本計畫的產出，只有兩邊同時改同一個檔的工作區衝突。已確認（讀兩份計畫的勾選框）。動到 `ordering`、`seller`、`delegation` 的步驟開工前先看 B8 的進度表，對方有進行中的步驟就排在它之後。
- `ordering.submit_refund` 與 `ordering.close_payment` 的重試上限是 7，River v0.51.2 預設退避下約 38 分鐘用完，最後一次失敗只寫 log `ordering.job_discarded`（`internal/modules/ordering/internal/lifecycle/jobs.go:20,110-121`）。已確認。
- 退款的來源有五種（取消、退貨、未收到、賣家主動退款、逾時付款），各有自己的 `RequestKey`；對照在 `internal/modules/ordering/internal/fulfillment/refunds.go`。已確認（計畫審查者讀檔）。
- payment 已有 `CreatePaymentRefund`：建立狀態 `PENDING` 的退款列，既有補掃涵蓋閒置的 `PENDING`、`REFUNDING` 列（`payment/db/queries/refunds.sql:150`、索引 `refunds_open`）。它拒絕在交易內被呼叫（`payment/internal/charge/refund.go:69-71`），而且付款尚未入帳時回錯誤、不建列。已確認。
- 全域鎖順序裡 payment 排在 ordering 之前（下層先鎖）。ordering 鎖了自己的列之後再往下鎖 payment 的列，會被鎖順序檢查判成倒退（`internal/platform/lockorder/checker.go:123`）。已確認。所以「在 ordering 的業務交易裡建立 payment 的列」和鎖順序衝突，見 D6。
- 撥款的補送沒有獨立的指令列，是從已完成的訂單重新推導（`ordering/db/queries/orders.sql` 的 `ListTransferResubmitCandidates`）。已確認。
- 沒有程式全域列出或告警 `discarded` 的 job。procurement 以 job ID 逐筆對帳（`internal/platform/jobs/jobs.go:97-113`、`procurement/internal/run/reconcile.go:170`）；payment、seller、notification、social 共 9 處 worker 自己處理最後一次嘗試。已確認。
- River 的 `HandleError` 每次失敗都會被呼叫，panic 走 `HandlePanic`；被丟棄的 job 保留一段時間後會被清掉，不能當死信佇列。已確認前半（讀 v0.51.2 原始碼）；保留期**未確認**。
- 模組之間的執行期呼叫有三處接線：`internal/app/app.go:376-418`（serve）、`app.go:850-886`（worker）、`internal/app/seller_commands.go:77-83`。已確認。
- 依賴表有 11 條邊沒有 Go import，但至少 6 條經 `internal/app` 的轉接器在執行期使用。所以依賴表目前既不等於 import，也不等於執行期呼叫。已確認。
- 單體部署在 OCI 東京 `oci-a1`，和交易 bot 同機、以容器資源上限隔離（ADR `docs/adr/2026-11-01-website-hosting-vercel.md` 決定 2）。已確認。`oci-a1` 的剩餘 CPU 與記憶體：**未確認**，只有 Will 能查，擋住步驟 15 的資源上限數值。
- 交易閉包可以安全地整個重跑（死結自動重試的前提）：步驟 5a 到 5c 修完後成立（2026-12-24；arch 測試擋住累加與 goroutine，條件賦值留下的舊值仍靠審查）。修之前的盤點（附件 `intx-side-effects.md`，2026-12-24）：交易內沒有外部呼叫，入列都走交易的連線；但 11 個閉包重跑會重複累加或沿用第一次算的值，34 列可能留下回滾那次的舊值，`httpapi/social` 的 `toPosts` 在交易內開 goroutine 共用同一條交易連線。
- 單一交易實際鎖了幾個模組的業務列：已量（2026-12-24，CI run 51501371597，程式 `788732778`）。整合測試走過的 348 個開交易位置中，24 個在單一交易裡鎖到三個以上模組；沒有發現計畫以外的切錯邊界（`module-map.csv` 的 `transaction` 列）。只涵蓋測試走過的路徑。

**驗收基線：** dev `c2de84baf`：`backend monolith` 執行中、`ios` 排隊中，其餘 14 個 workflow success；前一個有跑 backend 的 commit `dba284427` 上 `backend monolith`、`mutation`、`backend characterization` 都是 success。步驟 1 開工時補記 `c2de84baf` 上 `backend monolith` 的結論。`backend Java tests` 的 integration job 既有失敗（測試數低於寫死的下限 100），不在本計畫修。CI 是免費額度，一次只推一批。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 模組的 Go import 只走依賴表允許的方向 | `internal/arch/modules.go` 的 `Dependencies`、`TestRepositoryConformsToArchitecture` |
| 跨模組鎖列由下往上 | `internal/platform/lockorder`（手寫清單，`preservation` 是全域最後一鎖）、`TestLockOrderIsBottomUpOverTheDependencyTable`、`internal/platform/testdb` 的執行期追蹤 |
| SQL 只碰自己的 schema，跨模組讀取走 `pub_*` | `internal/arch/sqlc_test.go`、`TestPubContractsMatchMigrations` |
| migration 只往前；`schema.sql` 與 migration 一致 | `TestSchemaFileMatchesMigrations`、`TestDesiredStateIsSplitBetweenSchemaAndObjects`；模組登記在 `internal/app/modules.go` |
| 頭尾空白欄位登記在 `trimmedColumns` | `TestTrimmedTextChecksUseTheCanonicalPattern`、`TestModuleSQLDoesNotTrim` |
| 同一筆退款只送 provider 一次 | payment 的 `refunds_request` 唯一約束、`RequestKey`（`ordering/internal/model/aftersale.go:164-168`、`model.go:541-543`）；先查後送 |
| job 的唯一鍵只擋未完成狀態 | `internal/platform/jobs/unique.go:10-22` |
| 同一筆訂單只有一個有效付款 | `payment_orders_order`、`payment_attempts_effective` |
| 同一個內容同時只有一個生效的下架 | `seller.measure_contents` 的 `measure_contents_one_enforced`（步驟 11 搬到內容擁有者時要保住） |
| 外部 provider 不在 DB transaction 內呼叫 | `backend/AGENTS.md` 規則 5 |
| 同交易訂閱者只做原子狀態變更或入列 | `internal/platform/events/bus.go`、規則 4 |
| 後台 RPC 缺權限宣告時單體不能啟動 | `internal/httpapi` 的 `adminauth`、`admin_declarations_test.go` |
| 手寫程式不寫註解 | `TestHandWrittenCodeHasNoComments` |

步驟 7、9、10、11、12 會改第一、二條所依賴的表（模組增減、邊的語意、鎖順序重排）。每一步開工時先依本表列出受影響的機制，一次處理；鎖順序只在步驟 12 重排一次，之前的步驟只做新增模組必要的插入。

## 範圍

- 做：附件 F1–F16、F18；F17 見 D7。
- 不做：
  - 把同交易事件改成 outbox。單一程序單一資料庫下是有意的取捨，熱門事件的訂閱者只做一次寫入加入列。
  - 導入外部授權系統（OpenFGA、Cerbos、OPA）。沒有第二個服務，也沒有資源分享關係。
  - 把對帳號、買家、店家的狀態檢查改成跨 schema FK。FK 只保證存在，表達不了「未退場」。
- 延後（收尾時搬到上層計畫階段 C 的清單）：
  - `assistant` 的對話暫存、對話鎖與限流在記憶體（F13）。觸發：決定跑第二個副本之前。
  - migration 一檔一個 transaction，不能 `CREATE INDEX CONCURRENTLY`。觸發：第一次部署後第一個要在大表加索引的 migration。
  - 第一次實際部署。觸發：階段 C 的 IDENTITY 換 uuid、`v1alpha1` 改 `v1`、migration baseline 完成。

## 步驟

每一步的檔案標（新）（改）（刪）。「依步驟 6」的步驟，在步驟 6 完成、Will 確認模組地圖後，由主 session 補上範圍與驗收並審過再開工。

- [x] **1. 退款與關閉付款不會因 job 遺失而停住**（被擋於：A10 步驟 9b 的 CI 結論，它剛改同一批退款列）
  - 範圍（D6 選項 A）：
    - 先讀來源並列出：五種退款來源各自的入列點、`RequestKey`、已提交的業務列上哪些欄位足以推導「該退多少」（對照在 `fulfillment/refunds.go`）；關閉付款的觸發點與 payment 那邊的終態。
    - （改）`ordering`：新增定期的完成程序，從已提交的業務列推導「該送而 payment 沒有對應退款列」的退款，重新入列同一個 job（同一個 `RequestKey`；job 的唯一鍵擋住重複）；做法與 `ResubmitTransfers` 相同，寬限時間取同一個值。關閉付款同樣由完成程序補送：已取消而 payment 那邊仍是未結束狀態的付款。
    - （改）「付款尚未入帳」是等待：job 回可辨識的結果，不消耗重試次數的意義由完成程序承接。
    - payment 在送到金流商之前擋下的退款（超過可退上限、不可退的付款）不落列，`CreateRefund` 照現況回錯誤：job 重試，耗盡時寫 `jobs.job_discarded`，完成程序再入列，原因排除後自動完成（Will 2026-12-24，依據 `backend/docs/plans/2026-12-23-architecture-review-fixes/refused-refund-brief.md`）。
    - （改）`backend/docs/modules/ordering/aftersales.md`、`ordering/errors-limits.md`、`payment.md`。
  - 消費端：`rg -n "KindSubmitRefund|KindClosePayment|SubmitRefundArgs|ClosePaymentArgs|RefundsByRequestKeys|CloseOrderPayment" backend/internal mutation backend/docs`；買家看到的退款狀態在 `fulfillment/refunds.go` 的 `refundStates`。
  - 不能動：`RequestKey` 的組成；退款上限在列鎖下檢查；payment 的 `CreateRefund` 不在交易內被呼叫；鎖順序。
  - 驗收：先寫在現況會失敗的 integration 測試，五種來源各一案加關閉付款一案：照 `fulfillment_integration_test.go:817-879` 的做法刪掉 `river.river_job` 的列模擬 job 遺失，直接呼叫完成程序，再跑 job，斷言退款送出、買家看到已退款（關閉付款：payment 的付款進入已結束狀態）。另兩案：payment 已有成功的退款列時完成程序不再入列；payment 擋下時 job 回錯誤、不落列、買家看到處理中，額度空出來後由完成程序補送並完成。mutation 清單 `mutation/arch-fixes-step1.json`：拿掉完成程序的入列 → 第一組失敗；把候選條件改成也撈已有退款列的 → 「不再入列」失敗。integration 與 mutation 待 CI。
  - 停止條件：某種退款來源在已提交的列上推導不出金額。
- [x] **2. 平台統一處理被丟棄的 job**（被擋於：無）
  - 範圍：（改）`internal/platform/jobs/jobs.go`：River client 設 `ErrorHandler`，`HandleError` 與 `HandlePanic` 在 `Attempt >= MaxAttempts` 時寫一筆固定事件名的 error log（job kind、id、次數、錯誤）。（刪）`ordering` 的 `RunJob` 與它的 12 個呼叫點、`TestWorkerRunJobLogsDiscardedOnlyOnFinalAttempt`、`mutation/b8-4.json` 對應的 mutant。payment、seller、notification、social 那 9 處「最後一次嘗試」是業務上的終態處理，不動。（改）`backend/docs/modules/ordering.md` §6.4、`ordering/errors-limits.md`、`ordering/aftersales.md`。以修訂段改寫 `docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md` 的 N11（固定事件名從 ordering 專屬改成平台共用）；不新增列出丟棄 job 的後台或子命令（N7 維持），告警在步驟 3 接。
  - 消費端：`rg -n "RunJob\(|job_discarded" backend mutation docs`
  - 不能動：各模組 job 的重試上限與唯一鍵；上述 9 處。
  - 驗收：unit 測試直接以 `rivertype.JobRow` 呼叫 handler：`Attempt < MaxAttempts` 不寫事件，`Attempt == MaxAttempts` 寫一筆且帶 kind；`HandlePanic` 同樣兩案。mutation：拿掉 `ErrorHandler` 的設定、拿掉次數判斷，各要失敗。`python3 scripts/mutation/run.py --validate mutation/*.json` 通過。
- [ ] **3. 觀測資料以 OTLP 送出**（被擋於：Will 同意新增的依賴；Grafana Cloud 帳號）
  - 範圍：（改）`internal/app`、`internal/httpapi/server.go`：trace、指標、log 以 OTLP 送出，端點與金鑰由環境變數給；指標至少有 RPC 的次數、錯誤、延遲，以及 job 的丟棄數、重試中數量、佇列最老一筆的等待時間。job 的丟棄數以 `river.river_job` 的狀態計數，不從 `jobs.job_discarded` 事件推算：程序當掉後由 River 的 rescuer 丟棄的 job 不經過 `ErrorHandler`，沒有這筆事件。`backend/monitoring/` 還被 `backend/docker-compose-infra.yml:81,97`、`backend/go.work:6`、`.github/dependabot.yml:77`、`.github/workflows/backend-characterization.yml:19` 引用，這一步不刪；本機的 otel-collector 設定沿用，公司時期的儀表板與告警在步驟 14 隨 legacy 一起處理。告警規則寫成檔案進 repo。錯誤回報不另接服務，用 log 告警。
  - 消費端：`rg -n "Tracer|otel" backend/internal backend/cmd backend/docker-compose-infra.yml`
  - 不能動：本機 compose 的 otel-collector 與特性測試 workflow 的啟動方式。
  - 驗收：unit 測試以記憶體 exporter 斷言一個請求產生 span 與指標、佇列三個指標各有值（丟棄數另驗 rescuer 丟棄的 job 也算進去）；告警規則檔由一個測試檢查它引用的指標名都存在於程式註冊的清單；沒設端點且沒有 dev 開關時啟動失敗（依賴步驟 4 的開關，這一條在步驟 4 完成後補）。
  - 需要人做的事：同意套件清單（開工時列出名稱、版本、發佈日期）；建立 Grafana Cloud 帳號並把 OTLP 端點與金鑰放進本機 secret。
- [x] **4. dev 模式要明確開關**（被擋於：無）
  - 範圍：（改）`internal/app/identity.go`：新增明確的 dev 開關（環境變數），取代 `requireDevEnvironment` 現在的判斷（有 dev 金鑰且沒設 Cloudflare Access）與它的 5 個呼叫點（`identity.go:131`、`payment.go:31`、`notification.go:39,59,104`）。沒開 dev 卻給了 dev 金鑰，啟動失敗；沒開 dev 時 `ORIGIN_AUTH_SECRET` 必填。`CLIENT_IP_HEADER` 必填的值取決於反向代理，留到步驟 15。（改）`backend/Makefile`、`backend/scripts/characterize.sh`、`backend/.env.template`、`backend/AGENTS.md`、`backend/docs/modules/identity.md`、`admin/README.md`、用到 `DEV_AUTH_KEY_FILE` 的測試檔。
  - 消費端：`rg -n "DEV_AUTH_KEY_FILE|requireDevEnvironment|ORIGIN_AUTH_SECRET" --hidden -g '!node_modules' .`
  - 不能動：dev token 的格式與 `make dev-token` 的用法。
  - 驗收：設定驗證的 unit 測試四案：開 dev＋dev 金鑰（可啟動）、沒開 dev＋dev 金鑰（失敗）、開 dev＋Cloudflare Access（失敗）、沒開 dev＋Access＋沒有 `ORIGIN_AUTH_SECRET`（失敗）。mutation：拿掉第二案的檢查要失敗。`backend characterization` 在 CI 綠。
- [x] **5. DB 逾時、連線池、死結重試**（被擋於：無）
  - 範圍：
    - 盤點已完成（附件 `intx-side-effects.md`）。分四個子步驟；5a 到 5c 在同一個分支連著做、一起推 `dev`：重試開著而閉包沒修完會算錯，不單獨推。
    - **5a**：（改）`internal/platform/db`：最外層的 `InTx` 對 `40P01`（死結）與 `40001`（序列化失敗）重跑整個閉包，最多 3 次、帶隨機間隔；巢狀的不重試。（新）`internal/platform/testdb` 的測試輔助：讓指定表的第一次提交以指定錯誤碼失敗，之後的提交正常。修附件第 2 類兩筆與第 3 類「累加」11 個閉包。
    - **5b**：附件第 3 類「沿用舊值」中 payment、identity、media、notification、coupon 的閉包開頭重設；金流路徑（`markMovementCalled`、`markRefundCalled`、`markCalled`）各附一個提交失敗後認領不成立的 integration 測試。
    - **5c**：「沿用舊值」其餘模組；（新）arch 測試擋住閉包內對外層變數的累加與 goroutine，要認得以函式值傳遞的 `InTx`。
    - **5d**：逾時與連線池（以下兩點）。
    - （改）`serve` 的連線設 `lock_timeout` 5 秒（預設，可推翻：短於請求預設逾時 15 秒，才能回可辨識的錯誤）與 `statement_timeout` 60 秒（等於請求上限 `maxTimeout`）；`migrate`、River 的 migration、`dev-seed` 與營運子命令都不設；media 三處與 im 一處的 `SET LOCAL` 是刻意的短值，保留。payment 在金流商回應之後的寫入，等鎖上限改用它自己的寫入時限 15 秒（`db.WithLockWait`），不被 5 秒截斷。逾時以連線的啟動參數設定，前提是直連 Postgres（自架，Will 2026-12-23；`LISTEN` 本來就需要直連）；中間若加連線池代理 PgBouncer，要改成設在資料庫角色上。
    - （改）`worker` 的連線只設 `statement_timeout` 1 小時（等於最長的 job 時限），不設 `lock_timeout`。2026-12-24 由主 session 改（原寫與 `serve` 相同）：job 各有自己的時限（River 預設 1 分鐘，長的到 1 小時），套請求的上限會讓只試一次的採購 job 直接被丟棄、推播在送出後記不下結果而重送、排程貼文停在 `PENDING`、單句清理每次都在 60 秒回滾（`/code-review` 發現）。連線上限只擋沒有時限的語句。
    - （改）`internal/app/app.go` 的 worker 連線池下限由 worker 槽數加 River 自用的 5 條算出，池比它小就啟動失敗；沒設 `DB_MAX_CONNS` 時就用這個下限。
    - （改）等鎖逾時（`55P03`）、語句時限（`57014`）與交易時限（`25P04`）對外回 unavailable，不重跑交易。
  - 消費端：`rg -n "InTx\(|lock_timeout|statement_timeout|MaxConns" backend/internal backend/cmd`（`InTx(` 約 398 處，多數寫成 `DB.InTx(`；盤點以 Go 的語法樹走訪閉包，不以人工逐一讀）
  - 不能動：隔離等級（READ COMMITTED）；鎖順序仍保留作預防。
  - 驗收：integration 測試：兩個交易以相反順序鎖兩列，兩邊都成功提交（重試生效）；一個交易持鎖，另一個在 `lock_timeout` 後拿到可辨識的錯誤，時間短於請求逾時；`hawkr migrate` 跑超過 60 秒的語句不被中斷（以設定檢查代替真的等）。mutation：拿掉重試 → 第一個測試失敗；拿掉 `lock_timeout` → 第二個失敗。
  - 停止條件：盤點出的副作用搬不出交易（它需要和寫入一起成敗）時停下列出。
- [ ] **6. spike：目標模組地圖**（被擋於：無；產出要 Will 確認）
  - 範圍：產出附件 `module-map.csv`，不改產品行為。一列一個對象，欄位：唯一寫入者、和哪些資料有同交易的規則、現在的模組、去向、依據。對象：
    - `seller` 的 51 張表與 `internal/` 各子套件。
    - 三處接線裡所有「以另一個模組為實作」的 port（含 F6 的 10 條、`accountdeletion`→`ordering`、`assistant`→`seller`），每條標：正向且已在表、正向但漏登記、反向要消除、反向保留（唯讀或策略）。
    - 12 個公開的鎖方法與每個呼叫點，每個呼叫點標「違反時會壞什麼」：金錢或法律義務（保留同步鎖）、其餘（改成寫入時檢查加退場清理）。
    - `contentmatch`、`preservation`、`contentkind` 與 `moderation` 的表。
    - 29 個表外的 integration 測試 import 與處置。
    - 每個交易鎖到的模組集合：（改）`internal/platform/lockorder` 的測試用追蹤器加一個只在環境變數開啟時輸出的彙總（交易的呼叫點、鎖到的模組），推一輪 CI 取得輸出，列出在單一交易裡鎖了三個以上模組業務列的流程；有的話是還沒找到的切錯邊界，補進去向。這是本步驟唯一的程式改動，只動測試用的追蹤器。
    - `internal/platform/evidence`（import 了 `preservation`）、`bizcalendar`、`platform` schema 清單測試的去向。
  - 驗收：附件的檢查腳本（新，放附件）確認 51 張表、每條 port、每個鎖呼叫點都有一列且去向欄沒有空格；信任與安全模組、運送設定模組、潛在賣家名單模組、關店流程模組的名稱與依賴層級列成一張表交 Will 確認（D4）。
- [ ] **6a. 關閉店家或買家時，不會留下剛成立的訂單**（F18；被擋於：無；動到 `ordering`、`seller`、`accountdeletion`，開工前先看 B8 的進度）
  - 範圍：
    - （新）先寫會失敗的 integration 測試：查完未結訂單、關閉之前成立一筆訂單，分別對關店、終止合作生效、刪帳號（買家訂單與店家訂單各一）。
    - （改）結帳在鎖買家之後、扣庫存之前，用既有的 `seller.LockOpen` 鎖每家店，依（帳號、店家）排序，和 `stint.go:132` 一致；現成的順序只依店家（`checkout.go:772`），照用會死結，而且同層順序執行期追蹤看不到。
    - （改）關店、終止、刪帳號鎖住店家與買家之後，在同一個交易重查店家訂單與買家訂單。
  - 消費端：`rg -n "HasOpenStoreOrders|HasOpenOrders|LockOpen" backend/internal`
  - 不能動：各入口遇到未結訂單時的處理（拒絕、維持限制、等待刪除）；鎖順序。
  - 驗收：上述測試由紅轉綠；鎖順序執行期追蹤綠。mutation：拿掉結帳的店家鎖、拿掉任一處交易內重查，各要失敗。
  - 停止條件：結帳拿不到店家的帳號而無法依同一順序鎖。
- [ ] **7. 依賴表等於執行期的呼叫方向**（被擋於：步驟 6；`backend/AGENTS.md` 規則 1 要求改表先更新 ADR，依據是 `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`）
  - 範圍：
    - （改）`internal/arch`：一條邊「被用到」的定義改成 Go import、`pub_*` SQL、或三處接線裡的 port 任一成立；新增檢查：三處接線的每條跨模組 port 都在表內，或在反向允許清單內；表裡的鍵必須有模組目錄；沒被用到的邊失敗；import 檢查另跑一次 `-tags integration`；`pub_*` 不得含 `FOR UPDATE` 或 `FOR SHARE`（步驟 11 刪掉最後一個後才啟用）。
    - （改）`internal/arch/modules.go`：補上漏登記的正向邊（至少 `social`→`catalog`，其餘依步驟 6）；（新）反向清單，每條標「保留」或「待消除（步驟 N）」：保留 `payment`→`seller`（帳戶擁有者）、`coupon`→`ordering`（消費紀錄）、`social`→`delegation`（排程授權）；待消除 `payment`→`ordering`（步驟 8）、`buyer`→`catalog` 與 `seller`→`catalog` 的 `ProductStores`（步驟 9）、`seller`→`ordering`（步驟 10）。測試：清單的條數有寫死的上限，只能調低；「保留」的 port 不在交易內寫入。「鍵必須有模組目錄」對 `preservation`、`contentmatch` 以明列的例外通過，步驟 11 清空。
    - （改）`ordering` 發「店家的訂單有變動」事件，`notification` 訂閱；（刪）`SellerWorkspace` port。
    - （改）「幾個商品在用這個運送設定」改由 `internal/httpapi/seller` 向 catalog 問；（刪）`ProfileProducts` port。
    - （改）`socialProducts.VerifyProduct` 的判斷搬進 catalog 的方法。
    - 29 個表外測試 import 依步驟 6 的處置搬走。
    - （改）ADR 的模組對照表與各模組 `AGENTS.md` 的依賴一節。
  - 消費端：`rg -n "arch\.Dependencies|arch\.Check" backend`；三處接線；`rg -n "依賴" backend/internal/modules/*/AGENTS.md`
  - 驗收：`GOWORK=off go test ./internal/arch/...` 綠。mutation：加一條沒人用的邊、在接線多接一條沒登記的 port、在 integration 測試加一個表外 import、在反向清單加一條而不調高上限，各要失敗。
- [ ] **8. 付款建立不再回頭向 ordering 拉資料**（被擋於：步驟 1；本步驟的 spike 結論要 Will 確認）
  - 範圍：
    - 先做 spike（產出附件 `spike-payment-creation.md`，不改產品程式）：買家按付款時 payment 為什麼要回頭問 ordering（`payment/internal/charge/service.go:127`）；建單的兩個入口（結帳、接受報價）各在什麼時點知道金額；`payment_orders.payment_id` 是 NOT NULL 外鍵，應收列能不能先於付款列存在；ordering 在結帳交易裡往下寫 payment 會不會撞鎖順序（結帳是新增訂單列，還沒有鎖住既有的 ordering 列）。列出可行的做法與各自要改的表。
    - 依 spike：消除 `payment`→`ordering` 的 `OrderForPayment` port 與「找不到訂單」的略過分支（`ordering/internal/lifecycle/lifecycle.go:235-237`）。金額或幣別不符改成進付款列的 `ANOMALY`（`payments_status_check` 已有這個值）並出現在後台清單，不再只寫 log。
  - 消費端：`rg -n "OrderForPayment|paymentOrders|bindOrdering" backend/internal`；`api/` 裡付款狀態的 enum 與 admin 的顯示。
  - 不能動：多店一次結帳的 `repeated order_nos`、券群組鎖、鎖順序。
  - 驗收：integration：兩個建單入口建立後 payment 都有金額相符的應收資料；竄改金額後付款成功 → 進 `ANOMALY` 並出現在後台清單。mutation：拿掉進 `ANOMALY` 的分支要失敗。步驟 7 的反向清單拿掉 `payment`→`ordering` 並調低上限。
  - 停止條件：spike 顯示應收列先於付款列存在要改 payment 的主要資料模型（`payment_orders` 與 `payments` 的關係）→ 帶選項回報，不直接做；完成後正常流程仍到得了金額不符 → 那是另一條要修的規則，回報。
- [ ] **9. 搬只靠外鍵連到店家的資料**（被擋於：步驟 7 與 D4；一個子步驟搬一塊，依步驟 6 補細節）
  - 範圍：`buyer.restock_subscriptions` 搬進 catalog，對 `product_skus` 建真的 FK，（刪）`LockSKUForSubscription` 與 buyer→catalog 的 port；瀏覽統計 2 張表搬進 catalog，（刪）`ProductStores` port；潛在賣家名單 4 張表成為獨立模組；運送設定 5 張表與報價函式成為獨立模組（新 ADR 取代 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 的歸屬）。每個子步驟牽動不超過 5 個模組。
  - 不能動：`api/` 的 RPC 形狀。
  - 驗收：各子步驟照「模組完成的定義」；`TestSchemaFileMatchesMigrations`、`TestPubContractsMatchMigrations`、鎖順序測試綠；反向允許清單與步驟 6 的去向一致。
- [ ] **10. 關店與終止流程搬到頂層流程模組**（被擋於：步驟 6a、7、11 與 D4；排在 11 之後，因為處分會動到店家，關店先上移會讓還在 `seller` 的處分往上呼叫）
  - 範圍：依步驟 6。方向：流程模組往下問 `ordering` 有沒有未結訂單、再叫 `seller` 改狀態；（刪）seller→ordering 的 `HasOpenStoreOrders` port；`seller` 只留狀態轉移。
  - 驗收：依步驟 6 補；關店與下單並行的 integration 測試（未結訂單存在時關店被擋、關店後不能下單）。
- [ ] **11. 信任與安全模組；下架狀態歸內容擁有者**（被擋於：步驟 6、7、9 與 D4；本計畫最大的一塊，依步驟 6 拆子步驟）
  - 範圍：治理案件 18 張表、處分 10 張表與 `moderation` 合成頂層模組，在所有內容模組之上；`seller` 保留店家層的限制狀態（`suspension_periods`），由上層寫入。內容下架的決定在這個模組，它在同一個交易裡往下呼叫內容擁有者的「套用／解除下架」；im、review、catalog 各自保存下架狀態（照 social 現有的做法）；（刪）`seller.measure_contents` 的內容類型列舉、`seller.pub_content_takedowns`、`seller.pub_lock_content_takedowns`、`internal/platform/contentkind` 在 seller 的用途。`contentmatch`、`preservation` 搬成一般模組，進依賴表與鎖順序；`internal/platform/evidence` 對 `preservation` 的 import 依步驟 6 的去向處理（`platform` 不得依賴模組）；`preservation` 是全域最後一鎖而又被多個模組依賴，「被依賴者排前面」的測試要為它寫明規則而不是豁免。新 ADR 取代 `docs/adr/2026-12-06-seller-governance-consolidated.md` 的歸屬。
  - 不能動：「同一個內容同時只有一個生效的下架」；處分的狀態機規則；`api/` 的 RPC 形狀（service 所屬的 proto package 要不要跟著搬，在步驟 6 列成一題）。
  - 驗收：開工與完成各跑一次獨立設計審查；各子步驟照「模組完成的定義」；步驟 7 的「`pub_*` 不得上鎖」檢查啟用且綠；新增一個假想的內容類型不需要改 `seller` 的任何檔案（以 `rg` 內容類型代碼在 `seller` 為零證明）。
- [ ] **12. 鎖分級與鎖順序重排**（被擋於：步驟 9、10、11）
  - 範圍：依步驟 6 的呼叫點分類：非金錢、非法律義務的呼叫點拿掉同步鎖，改成寫入時檢查加 `StoreRetired`／`BuyerDeleted` 訂閱者清理，讀取以擁有者發布的介面過濾；`internal/platform/lockorder` 依新的模組地圖重排一次；（新）arch 測試：公開的鎖方法只能被清單內的流程呼叫。
  - 驗收：每個拿掉鎖的呼叫點有一個測試：父列退場後才提交的子列不會被看到，或被清掉。鎖順序測試與執行期追蹤綠。mutation：拿掉其中一個退場清理要失敗。
  - 停止條件：某個呼叫點拿掉鎖後會留下看得到的殘留列而且清不掉，該點保留鎖並記進清單。
- [ ] **13. 買家端 RPC 的擁有權宣告**（被擋於：無；可和 9–12 平行）
  - 範圍：（新）每支買家端 RPC 宣告「公開／本人／擁有某資源」之一，缺宣告時單體不能啟動；約 15 種解析函式收成一個；宣告為「擁有某資源」的每支 RPC 都要有「別人的 ID 會被拒絕」的測試，由一個測試比對宣告表與測試清單。
  - 消費端：`rg -n "rpc\.RequireAccount|CurrentBuyerID" backend/internal/httpapi`
  - 驗收：拿掉一支 RPC 的宣告 → 啟動測試失敗；新增一支「擁有某資源」的 RPC 而沒有拒絕測試 → 比對測試失敗（兩個都寫成 mutation）。
- [ ] **14. 階段 C 寫成自己的計畫**（被擋於：步驟 9、10、11、12；B8 步驟 11-3 刪掉 website 5 個、admin 3 個舊 REST 呼叫點）
  - 範圍：上層計畫的階段 C 是一串清單，沒有逐項驗收，而且它的驗收句「repo 裡不再有 `.proto`」和對外契約用 proto 相反（原意是內部 gRPC 的 proto）。這一步不執行階段 C，而是把它寫成一份獨立的階段計畫：刪 `internal/legacy`、gateway、`pkg/`、OpenAPI 清單與兩個 gateway 檢查、特性測試 workflow、搬遷清單檢查、`backend/monitoring/` 的公司時期設定（先處理步驟 3 列的四個引用）；IDENTITY 換 uuid；migration baseline；`v1alpha1` 改 `v1`。順序固定：本計畫步驟 9–12 之後（每張表只在最終位置改一次）→ 刪 legacy → 換 uuid → baseline → 改名。（改）上層計畫階段 C 的驗收句。
  - 驗收：新計畫檔存在、通過一輪獨立審查、每一項有可執行的驗收；上層計畫的驗收句已更正。
- [ ] **15. 部署產物**（被擋於：步驟 3、4、步驟 14 產出的階段 C 計畫執行完；資源上限數值被擋於 Will 查 `oci-a1` 的剩餘資源；映像基底與反向代理的選擇要 Will 同意）
  - 範圍：（新）單體的 Dockerfile（arm64，一個映像，`migrate`、`serve`、`worker` 三個進入點）；（新）compose：Postgres 自架在同一台、`migrate` 是一次性服務、`serve` 與 `worker` 等它成功才起、反向代理在前、容器資源上限；`CLIENT_IP_HEADER` 依反向代理設為必填；（新）CI 建映像並推到映像倉庫、手動觸發的部署 workflow；（新）Postgres 每日異地備份與還原程序文件。新 ADR 補上 2026-11-01 留下的「部署方式與資源上限」。
  - 驗收：CI 的映像建置 job 綠；CI 內以 compose 啟動後 `/readyz` 回 200；還原演練在第一次部署前、於 `oci-a1` 上做一次：從異地備份還原到空的資料庫，`hawkr migrate` 回報無待套用、抽查三張表的列數與備份時一致，結果記在還原程序文件（需要人做）。
  - 需要人做的事：`oci-a1` 的剩餘資源、映像倉庫與部署金鑰、備份的異地儲存位置、網域。
- [ ] **16. 守門減量：先量再砍**（被擋於：無）
  - 範圍：對每個 workflow 與 arch 測試記三件事：防的是哪一種失敗、過去三個月有沒有因真缺陷變紅（從 CI 紀錄統計）、跑一次多久。產出附件 `gates.csv`。三個月沒紅過而且防的是慣例的，列成建議清單交 Will；手寫 mutation 清單只要求金流、授權、鎖與不變量的步驟，其餘不再要求（改 `mutation/README.md`）。「不寫註解」與 commit 訊息格式是 Will 訂的規則，不列入。
  - 驗收：`gates.csv` 每個 workflow 與每個 arch 測試各一列、三欄不空。
- [ ] **17. 收尾**：`findings.md` 與 `module-map.csv` 逐項核對；獨立設計審查；決定都在 ADR；現行行為併入 `backend/docs/modules/` 與單體開發規範；模組 `CARRYOVER.md` 的沿用盤點更新；延後項附觸發條件搬到上層計畫階段 C；需要人做的事列給 Will；刪除本計畫與附件。驗收：兩份附件無空格；`docs/adr/index.md` 有本計畫每個已決定的題目；步驟 7 的反向清單只剩 3 條「保留」、上限是 3、`preservation` 與 `contentmatch` 的例外清單是空的。

## 決定

- **D1 修到什麼程度**（已決 2026-12-23，Will）：照業界從零設計的做法治本，不採登記式的折衷。10 條反向呼叫 6 條消除、3 條留在只能變短的允許清單、1 條補登記；`seller` 拆開，治理、處分與 `moderation` 合成頂層的信任與安全模組，下架狀態歸內容擁有者；鎖依後果分級；`contentmatch`、`preservation` 成為一般模組；退款與關閉付款不得只存在 job（機制見 D6）；買家端補擁有權宣告。ADR：`docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`。
- **D2 Postgres 放哪**（已決 2026-12-23，Will）：自架在 `oci-a1`。附帶義務：每日異地備份與一次還原演練（步驟 15）。
- **D3 死結與序列化失敗**（已決 2026-12-23，Will）：最外層交易自動重試（步驟 5）。前提是交易閉包沒有資料庫以外的副作用，由步驟 5 的盤點與 arch 測試守住。
- **D6 退款與關閉付款由誰保存指令**（已決 2026-12-23，Will：選項 A。原先同意的是選項 B，審查發現它和鎖順序衝突後重新拍板）
  - A：`ordering` 已提交的業務列就是指令，`ordering` 的完成程序把「該送而 payment 沒有退款列」的補送到完成；payment 在送到金流商之前擋下的不落列、回錯誤，由補送重試到原因排除（Will 2026-12-24 改，原本是落成 `FAILED` 的退款列；依據 `backend/docs/plans/2026-12-23-architecture-review-fixes/refused-refund-brief.md`）。和撥款同一個模式；不動鎖順序；維持 2026-12-16 的決定（job 列當 outbox、不建請求表、ordering 不存 payment 狀態副本），補上它缺的那一塊：job 遺失後的補送。Stripe 工程師 Brandur 描述的 completer 是這個形狀（<https://brandur.org/idempotency-keys>）。失效條件：某種退款來源在已提交的列上推導不出金額。（採用）
  - B：在 `ordering` 的業務交易裡建立 payment 的退款列。指令從一開始就在 payment。失效條件（已成立）：payment 在鎖順序排在 ordering 之前，五個入口都要改成先鎖 payment 的列再鎖自己的列，還要新增一個跨模組的鎖方法，正是 D1 要減少的東西；`CreateRefund` 現在明文拒絕在交易內被呼叫。
  - C：`ordering` 新增一張退款請求表（明確的指令列），完成程序讀它。比 A 多一張表與一份要和業務列保持一致的狀態；A 推導不出金額時才需要。
- **D4 模組地圖的細節**（未決；擋住步驟 9、10、11、12）：簡報 `module-boundary-brief.md`，2026-12-24 交 Will。五題與建議：名稱（`trustsafety`、`storeclosure`、`shipping`、`prospect`）；關店流程獨立成模組；`seller` 新增帳號限制表與店家保留登記；拍板後同步改步驟 9、10、11 的範圍（步驟 11 仍寫只保留 `suspension_periods`）；內容比對流程搬到 `trustsafety`；proto package 跟著搬。
- **D7 金流商確定拒絕的退款怎麼收尾**（F17；由另一個 session 轉述 Will 2026-12-24 同意簡報建議 1B＋2A、延後 2B，**待 Will 確認**）：簡報 `failed-refund-brief.md`。確認後要修訂 ADR 2026-12-18 的 R2a 並排一個步驟，被擋於 B8 步驟 11a 進 `dev`；那一步要讓 11a 的 `RefundClosureByOrderNos` 把已登記結案的退款算成已結案並回結案時間，否則那些訂單的個資不會清除。
- **D5 守門要砍哪些**（未決；不擋其他步驟；需要的事實：步驟 16 的 `gates.csv`）。

拍板順序：D4、D7 現在；D5 在步驟 16 之後。步驟 1、2、4、5、6、6a、7、13、16 不等任何決定；步驟 3 等 Will 同意依賴與開帳號。

## 進度

狀態值：未開始／進行中／程式完成待驗收／完成。

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 退款與關閉付款不因 job 遺失而停住 | 完成 | 單元測試、lint（含 integration tag）0 issues、vet；`/code-review` 最後一輪 1 個發現、已修；CI（`e16e53859`）的 backend monolith（含 integration）與 mutation 通過，14 個新 mutant 皆 KILLED | 無 | `e16e53859` |
| 2 平台處理被丟棄的 job | 完成 | 單元測試、lint、vet；`/code-review` 0 個發現；CI（`0bfb4d777`）的 backend monolith 含 integration 與 mutation 通過，兩個新 mutant 皆 KILLED | 無 | `454b52f11` |
| 3 觀測以 OTLP 送出 | 未開始 | | | |
| 4 dev 模式開關 | 完成 | 單元測試、lint、vet；`/code-review` 0 個發現；CI（`f3801f43d`）的 backend monolith（含 integration）、backend characterization、mutation 通過，三個新 mutant 皆 KILLED | 無 | `f3801f43d` |
| 5 DB 逾時、連線池、死結重試 | 完成 | 單元測試、lint（含 integration tag）0 issues、vet；`/code-review`：5a 到 5c 一輪 1 個發現已修，5d 兩輪共 10 個發現（修 9、駁回 1）；CI（`a60bbf8b7`）的 backend monolith（含 integration）與 mutation 通過，62 個 mutant 皆 KILLED（5b、5c 的清單由手動觸發的 mutation run 51497490799 補跑） | 無 | `30eeb1224` 到 `a60bbf8b7` |
| 6 spike：目標模組地圖 | 程式完成待驗收 | `check-module-map.py` 通過，拿掉任一列或清空去向會失敗；鎖追蹤器單元測試、lint（含 integration tag）0 issues；量測用的 CI integration run 51501371597 通過；簡報獨立審查 | D4 等 Will 確認 | `788732778` |
| 6a 關閉時不留下剛成立的訂單 | 未開始 | | | |
| 7 依賴表等於執行期呼叫方向 | 未開始 | | | |
| 8 付款建立不再回頭拉資料 | 未開始 | | | |
| 9 搬只靠外鍵連到店家的資料 | 未開始 | | | |
| 10 關店流程模組 | 未開始 | | | |
| 11 信任與安全模組 | 未開始 | | | |
| 12 鎖分級與重排 | 未開始 | | | |
| 13 買家端擁有權宣告 | 未開始 | | | |
| 14 階段 C 寫成自己的計畫 | 未開始 | | | |
| 15 部署產物 | 未開始 | | | |
| 16 守門先量再砍 | 未開始 | | | |
| 17 收尾 | 未開始 | | | |
