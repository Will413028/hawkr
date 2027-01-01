# 架構審查修正：模組照寫入者與同交易規則重切、金流指令落成業務列、可部署可觀測

**Goal：** 2026-12-23 架構審查的 18 項發現（附件 `findings.md`）每一項都修到業界從零設計的做法，不留繞路機制。終態：

- 依賴表等於宣告出來的依賴，沒宣告就接不上，反向依賴由編譯器拒絕；反向依賴的例外在步驟 9 清空，`contentmatch`、`preservation` 的例外在步驟 11 清空。
- `seller` 只留店家身分、KYC、封鎖名單與店家層的限制狀態；治理案件、處分與檢舉在頂層的 `moderation`；下架狀態在各內容擁有者。
- 公開的鎖方法只剩對帳號、買家、店家的狀態檢查，而且只被金錢與法律流程呼叫；`pub_*` 裡沒有會上鎖的函式。
- 必須完成的金流指令（退款、關閉付款）不會因 job 遺失而停住：由已提交的列推到終態（機制見 D6）。
- 單體有映像與部署設定，觀測資料以 OTLP 送出，被丟棄的 job 有告警。

驗收見步驟 17。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md`（全域約束、模組完成的定義、階段 C）。延後項在收尾時搬到該檔「階段 C：收尾」的清單。

**決策：** 方向由 Will 2026-12-23 拍板（見「決定」D1–D3）；ADR `docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md`。

**附件：** `backend/docs/plans/2026-12-23-architecture-review-fixes/findings.md`：18 項發現、證據位置、處置與對應步驟，快照 dev `c2de84baf`。步驟 6 產出 `module-map.csv`。步驟 17 前兩份的處置與去向欄不得有空格。

## 前提（2026-12-23 對照程式核對）

- 會改到或取代的既有部署是否在線：不在線，從未上線。不留相容窗口、不搬資料；每一步的回滾是 revert。搬表寫的 migration 會在階段 C 壓成 baseline。已確認（根目錄 `AGENTS.md`「上線前不受相容性約束」）。
- B8 還沒做的是 11-3（website、admin 畫面）、11a（訂單個資到期清除）、11c（地址表單）、11g（爭議輸了向賣家追款）、12（收尾）（2026-12-24 重新核對）；11g 會改和步驟 6b 相同的撥款算式，排在 6b 之後，並沿用 6b 的 `RECOVERED_BY_DISPUTE`；A10 已完成（2026-12-24，計畫已刪除）。其餘的不會重寫本計畫的產出，只有兩邊同時改同一個檔的工作區衝突。已確認（讀兩份計畫的勾選框）。動到 `ordering`、`seller`、`delegation` 的步驟開工前先看 B8 的進度表，對方有進行中的步驟就排在它之後。
- `ordering.submit_refund` 與 `ordering.close_payment` 的重試上限是 7，River v0.51.2 預設退避下約 38 分鐘用完，最後一次失敗只寫 log `ordering.job_discarded`（`internal/modules/ordering/internal/lifecycle/jobs.go:20,110-121`）。已確認。
- 退款的來源有五種（取消、退貨、未收到、賣家主動退款、逾時付款），各有自己的 `RequestKey`；對照在 `internal/modules/ordering/internal/fulfillment/refunds.go`。已確認（計畫審查者讀檔）。
- payment 已有 `CreatePaymentRefund`：建立狀態 `PENDING` 的退款列，既有補掃涵蓋閒置的 `PENDING`、`REFUNDING` 列（`payment/db/queries/refunds.sql:150`、索引 `refunds_open`）。它拒絕在交易內被呼叫（`payment/internal/charge/refund.go:69-71`），而且付款尚未入帳時回錯誤、不建列。已確認。
- 全域鎖順序裡 payment 排在 ordering 之前（下層先鎖）。ordering 鎖了自己的列之後再往下鎖 payment 的列，會被鎖順序檢查判成倒退（`internal/platform/lockorder/checker.go:123`）。已確認。所以「在 ordering 的業務交易裡建立 payment 的列」和鎖順序衝突，見 D6。
- 撥款的補送沒有獨立的指令列，是從已完成的訂單重新推導（`ordering/db/queries/orders.sql` 的 `ListTransferResubmitCandidates`）。已確認。
- 沒有程式全域列出或告警 `discarded` 的 job。procurement 以 job ID 逐筆對帳（`internal/platform/jobs/jobs.go:97-113`、`procurement/internal/run/reconcile.go:170`）；payment、seller、notification、social 共 9 處 worker 自己處理最後一次嘗試。已確認。
- River 的 `HandleError` 每次失敗都會被呼叫，panic 走 `HandlePanic`；被丟棄的 job 保留一段時間後會被清掉，不能當死信佇列。已確認前半（讀 v0.51.2 原始碼）；保留期**未確認**。
- 模組之間的執行期呼叫有三處接線：`internal/app/app.go:376-418`（serve）、`app.go:850-886`（worker）、`internal/app/seller_commands.go:77-83`。已確認。
- 依賴表有 11 條邊沒有 Go import，但至少 6 條經 `internal/app` 的轉接器在執行期使用。所以依賴表目前既不等於 import，也不等於執行期呼叫。已確認。
- 單體部署在 OCI 東京 `oci-a1`，和交易 bot 同機、以容器資源上限隔離（ADR `docs/adr/2026-11-01-website-hosting-vercel.md` 決定 2）。已確認。`oci-a1` 的資源（2027-01-01 實測）：4 OCPU／23 GiB；30 天 CPU 平均 4.8%、p95 5.2%、5 分鐘平均的峰值 57.5%；可用記憶體最低 15.4 GiB；磁碟剩 131 GB。
- 交易閉包可以安全地整個重跑（死結自動重試的前提）：步驟 5a 到 5c 修完後成立（2026-12-24；arch 測試擋住累加與 goroutine，條件賦值留下的舊值仍靠審查）。修之前的盤點（附件 `intx-side-effects.md`，2026-12-24）：交易內沒有外部呼叫，入列都走交易的連線；但 11 個閉包重跑會重複累加或沿用第一次算的值，34 列可能留下回滾那次的舊值，`httpapi/social` 的 `toPosts` 在交易內開 goroutine 共用同一條交易連線。
- 單一交易實際鎖了幾個模組的業務列：已量（2026-12-24，CI run 51501371597，程式 `788732778`）。整合測試走過的 348 個開交易位置中，24 個在單一交易裡鎖到三個以上模組；沒有發現計畫以外的切錯邊界（`module-map.csv` 的 `transaction` 列）。只涵蓋測試走過的路徑。 步驟 12 後重量（2026-12-30，CI run 52666278787，程式 `58bbc1e39`，`transaction` 列已換成這次的）：387 個起點中 36 個鎖到三個以上模組，最多 8 個。舊資料換算成現在的擁有模組後是 345 個起點中 34 個，最多 11 個，所以總數沒有變少：治理以外從 24 個降到 12 個（`crm`、`im`、`notification`、結帳預覽等狀態檢查鎖拿掉），治理流程從 10 個升到 24 個；鎖到四個以上的從 7 個升到 21 個。治理的 24 個已逐一拆解（2026-12-31，比對兩份資料與程式，未做並行實驗）：9 個本來就鎖三個以上（舊的 10 個中兩個比對入口併成一個）；9 個是新流程或重做的流程（買家處分 6、停用樣本後重新比對 3）；3 個是同一筆寫入以前由 `internal/app` 的事件訂閱者做，模組測試沒接所以沒量到（措施改期、結束、接受改善，推論）；3 個是既有流程多了鎖（建立處分、送出申覆、撤銷來函）。確認多餘而拿掉的有兩種：來函的完成與延長仍鎖帳號與店家列，登記鎖取代同列鎖之後不再需要，兩者之間由版本比對擋下（撤銷要留兩把鎖：和引用該來函的處分互斥，對象還沒開店時只有帳號列可以排隊）；買家處分的 `LockNotClosed`，帳號鎖已擋住刪帳。建立處分與送出申覆的帳號鎖要留：同時開新店時，新店才不會漏掉限制或保留。拿掉多餘的鎖之後，起點數大致不變，只有來函的完成與延長各少兩個模組。

**驗收基線：** dev `c2de84baf`：`backend monolith` 執行中、`ios` 排隊中，其餘 14 個 workflow success；前一個有跑 backend 的 commit `dba284427` 上 `backend monolith`、`mutation`、`backend characterization` 都是 success。步驟 1 開工時補記 `c2de84baf` 上 `backend monolith` 的結論。`backend Java tests` 的 integration job 既有失敗（測試數低於寫死的下限 100），不在本計畫修。CI 是免費額度，一次只推一批。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 模組的 Go import 只走依賴表允許的方向 | `internal/arch/modules.go` 的 `Dependencies`、`TestRepositoryConformsToArchitecture` |
| 跨模組鎖列由下往上 | `internal/platform/lockorder`（手寫清單，`preservation` 是全域最後一鎖）、`TestLockOrderIsBottomUpOverTheDependencyTable`、`internal/platform/testdb` 的執行期追蹤 |
| SQL 只碰自己的 schema，跨模組讀取走 `pub_*` | `internal/arch/sqlc_test.go`、`TestPubContractsMatchMigrations` |
| migration 只往前；`schema.sql` 與 migration 一致 | `TestSchemaFileMatchesMigrations`、`TestDesiredStateIsSplitBetweenSchemaAndObjects`；模組登記在 `internal/app/modules.go` |
| 頭尾空白欄位登記在 `trimmedColumns` | `TestTrimmedTextChecksUseTheCanonicalPattern`、`TestModuleSQLDoesNotTrim` |
| 同一筆退款義務同時最多一個進行中的嘗試，前一次確定失敗才可用新的冪等鍵再送（步驟 6b 起；之前是只送一次） | payment 的 `refunds_request` 唯一約束、`refund_attempts_open` 唯一索引、`RequestKey`（`ordering/internal/model/aftersale.go:164-168`、`model.go:541-543`）；先查後送 |
| 有保留就不清除；限制逐來源解除 | `preservation.holds`、`seller` 的清除與能力判斷（步驟 6c 改寫） |
| job 的唯一鍵只擋未完成狀態 | `internal/platform/jobs/unique.go:10-22` |
| 同一筆訂單只有一個有效付款 | `payment_orders_order`、`payment_attempts_effective` |
| 同一個內容同時只有一個生效的下架 | `seller.measure_contents` 的 `measure_contents_one_enforced`（步驟 11 搬到內容擁有者時要保住） |
| 外部 provider 不在 DB transaction 內呼叫 | `backend/AGENTS.md` 規則 5 |
| 同交易訂閱者只做原子狀態變更、入列或送 `pg_notify` | `internal/platform/events/bus.go`、規則 4 |
| 後台 RPC 缺權限宣告時單體不能啟動 | `internal/httpapi` 的 `adminauth`、`admin_declarations_test.go` |
| 手寫程式不寫註解 | `TestHandWrittenCodeHasNoComments` |

步驟 6a、7、9、11、12 會改第一、二條所依賴的表（模組增減、邊的語意、鎖順序重排）。每一步開工時先依本表列出受影響的機制，一次處理；鎖順序在步驟 12 重排；步驟 11-2 把 `contentmatch` 移到 `seller` 之後、`catalog` 之前，步驟 11-4 把 `moderation` 移到 `delegation` 之後，其餘不動；`preservation` 仍是最後一鎖。

## 範圍

- 做：附件 F1–F18。
- 不做：
  - 把同交易事件改成 outbox。單一程序單一資料庫下是有意的取捨，熱門事件的訂閱者只做一次寫入加入列。
  - 導入外部授權系統（OpenFGA、Cerbos、OPA）。沒有第二個服務，也沒有資源分享關係。
  - 把對帳號、買家、店家的狀態檢查改成跨 schema FK。FK 只保證存在，表達不了「未退場」。
- 延後（收尾時搬到上層計畫階段 C 的清單）：
  - `RecordProductView` 留在 `SellerPublicService`，資料已歸 `catalog`：步驟 9b-2 不改 RPC 形狀。觸發條件已成立（2027-01-02 升 `v1`）：在步驟 17 移到 catalog 的 service，第一次部署前做，之後改就是破壞性變更。
  - `assistant` 的對話暫存、對話鎖與限流在記憶體（F13）。觸發：決定跑第二個副本之前。
  - migration 一檔一個 transaction，不能 `CREATE INDEX CONCURRENTLY`。觸發：第一次部署後第一個要在大表加索引的 migration。
  - 實測後端收到的訪客 IP（影響未登入限流與瀏覽去重）：經 Vercel 轉送後若不是訪客 IP，讓瀏覽打點改經 website 伺服器以來源簽章轉送，並重看未登入限流。觸發：第一次部署。
  - 證據圖片的小尺寸副本（現在縮圖載入原圖）。觸發：審查人員反映載入慢，或量到單頁超過 50 MB。
  - 「快照引用到快照內容」的讀取分派在後台有四份，合併成一份。觸發：新增第七種擁有者。
  - 第一次實際部署。觸發：步驟 15 完成。部署的同一個改動讓 `backend/scripts/rebaseline.sh` 拒絕改寫已存在的 baseline（只剩新模組能用），之後 schema 改動一律 `make atlas-diff`。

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
- [x] **3. 觀測資料以 OTLP 送出**（完成 2027-01-01，PR #675，CI 全過；套件與 Grafana 位置 Will 2027-01-01 同意）
  - 前提改變（2027-01-01，Will）：不用 Grafana Cloud，用 `oci-a1` 上自架的 Grafana、Prometheus、Tempo、Loki。log 由同機的 Alloy 從容器輸出收，程式維持 JSON 寫到 stderr，不以 OTLP 送，因此不加 log 的 exporter。整台機器停掉時監控一起停，由既有的 healthchecks.io 從外部發現。
  - 新增依賴（都在 `go.opentelemetry.io/otel/` 之下、v1.48.0、2026-12-03 發佈）：`exporters/otlp/otlptrace/otlptracehttp`、`exporters/otlp/otlpmetric/otlpmetrichttp`、`sdk/metric`、`metric`。不加 `otelconnect`。
  - 範圍：（新）`internal/platform/telemetry`：由環境變數 `OTEL_EXPORTER_OTLP_ENDPOINT` 建 trace 與指標的 provider，只送到同機的收集器（Alloy），不直接連 Tempo 或 Prometheus，換後端時不改程式（OpenTelemetry 的 agent 部署模式）；結束時送完；端點只有 `HAWKR_DEV=1` 時可省略，其餘情況缺了就啟動失敗。（改）`internal/app`：`serve` 與 `worker` 接上。（改）`internal/httpapi`：trace 用傳入的 provider；RPC 以一個延遲 histogram `rpc.server.call.duration` 記方法與結果碼，次數與錯誤由它推導。（改）`internal/platform/jobs`：worker 回報丟棄數、重試中數量、每個佇列最老一筆可執行 job 的等待時間，都在收集時查 `river.river_job`；丟棄數不從 `jobs.job_discarded` 事件推算，因為程序當掉後由 River 的 rescuer 丟棄的 job 沒有這筆事件。（新）`backend/deploy/grafana/hawkr-rules.yml`：告警規則，部署時放進 Grafana。以症狀為主：可用性與延遲 SLO 的燒率（multiwindow multi-burn-rate，Google SRE workbook）、佇列等待時間、沒有指標進來；SLO：可用性 30 天 99.5%、95% 的 RPC 在 500ms 內（Will 2027-01-01 同意）。
  - 不在這一步：`backend/monitoring/` 與它的引用（步驟 14）；`oci-a1` 的 Alloy 已開 OTLP 接收（`http://alloy:4318`，docker network `observability_obs`）並轉給 Tempo 與 Prometheus，2027-01-01 以測試資料驗證；放告警規則、從外部探測公開 API，隨步驟 15 第一次部署一起做。
  - 不能動：本機 compose 的 otel-collector；每個請求各自一條 trace、不接受 client 的 `traceparent`；機敏上傳 token 的遮蔽。
  - 驗收：unit 測試以記憶體 reader 斷言一個請求產生 span 與指標、錯誤帶結果碼、機敏 token 不進 span；沒設端點且沒開 `HAWKR_DEV` 時啟動失敗；端點收得到資料且關閉時送完；告警規則引用的指標名都存在於程式註冊的清單。integration 測試斷言佇列三個指標各有值，含 rescuer 丟棄的 job。
  - 已知限制：程序啟動後第一次送出指標前（最多 60 秒）的錯誤不計入可用性；streaming 故障沒有專屬告警。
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
- [x] **6. spike：目標模組地圖**（被擋於：無；產出要 Will 確認）
  - 範圍：產出附件 `module-map.csv`，不改產品行為。一列一個對象，欄位：唯一寫入者、和哪些資料有同交易的規則、現在的模組、去向、依據。對象：
    - `seller` 的 51 張表與 `internal/` 各子套件。
    - 三處接線裡所有「以另一個模組為實作」的 port（含 F6 的 10 條、`accountdeletion`→`ordering`、`assistant`→`seller`），每條標：正向且已在表、正向但漏登記、反向要消除、反向保留（唯讀或策略）。
    - 12 個公開的鎖方法與每個呼叫點，每個呼叫點標「違反時會壞什麼」：金錢或法律義務（保留同步鎖）、其餘（改成寫入時檢查加退場清理）。
    - `contentmatch`、`preservation`、`contentkind` 與 `moderation` 的表。
    - 29 個表外的 integration 測試 import 與處置。
    - 每個交易鎖到的模組集合：（改）`internal/platform/lockorder` 的測試用追蹤器加一個只在環境變數開啟時輸出的彙總（交易的呼叫點、鎖到的模組），推一輪 CI 取得輸出，列出在單一交易裡鎖了三個以上模組業務列的流程；有的話是還沒找到的切錯邊界，補進去向。這是本步驟唯一的程式改動，只動測試用的追蹤器。
    - `internal/platform/evidence`（import 了 `preservation`）、`bizcalendar`、`platform` schema 清單測試的去向。
  - 驗收：附件的檢查腳本（新，放附件）確認 51 張表、每條 port、每個鎖呼叫點都有一列且去向欄沒有空格；信任與安全模組、運送設定模組、潛在賣家名單模組、關店流程模組的名稱與依賴層級列成一張表交 Will 確認（D4）。
- [x] **6a. 關閉改成先停止接單、了結後才關**（F18 與原步驟 10；被擋於：B8 步驟 11a 進 `dev`，兩邊都改 `ordering`；三個子步驟在同一個分支連著做、一起推 `dev`，因為 6a-1 單獨上線時沒有人推進關閉；ADR `docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md`）
  - 6a-1 範圍：
    - （新）先寫會失敗的 integration 測試：查完未結訂單、關閉之前成立一筆訂單，分別對關店、終止合作生效、刪帳號（買家與店家訂單各一）。
    - （改）`seller`：`PENDING_DELETION` 換成 `CLOSING`，（新）關閉原因表，鍵是店家、種類、來源識別碼；（新）回到營業的事件；進入、解除某來源的原因、關閉三個轉移。買家與帳號的 `PENDING_DELETION` 不變。店主關店與終止生效都進入 `CLOSING`，不再查訂單；（刪）`seller`→`ordering` 的 `HasOpenStoreOrders` port。撤銷終止時解除該來源；沒有剩餘原因就回到營業。（改）`closing.go` 的 `ReopenPlan` 依關店紀錄的所有原因判斷。
    - （改）結帳與接受報價在鎖買家之後、扣庫存之前，依（帳號、店家）順序鎖每家店並重查可接單，和 `stint.go:132` 一致；`checkout.go:772` 只依店家排序，照用會死結。
  - 6a-2 範圍：
    - （改）`accountdeletion` 改名 `offboarding`，定期推進 `CLOSING` 的店家與待刪的買家：在鎖住後的同一個交易重查了結條件，成立才關閉。條件：未完成的訂單、未結案的售後與售後期限。
    - （改）`payment` 的 `account_purge`：先檢查款項再標 `purge_pending_at`；還有未了結的退款或撥款時不標記、不關閉、不刪除，了結後自動重排；`RetryPaymentAccountPurge`、`DeletePaymentAccountMapping` 套用同一個檢查。
    - （改）有未了結的撥款時，關閉中與關閉後仍可開通收款、看收入（`internal/httpapi/seller/declaration.go` 現在要求 `CapStorefrontWrite`）。（改）`ListBlockedSettlements` 列出店家已關閉的 `ACCOUNT_INACTIVE`；（新）後台動作「登記已用其他方式撥付」（權限、稽核）。
    - （改）「取消未出貨訂單」的選擇存在處分上，生效時帶進關閉原因；選了「取消未出貨訂單」時，`offboarding` 要 `ordering` 以系統身分取消並退款。
  - 6a-3 範圍：`api/` 的店家狀態與關店回應、website 的關店流程、admin 的店家狀態、後台處分的 proto 與表單；文案先給 Will 看過。
  - 消費端：`rg -n "HasOpenStoreOrders|HasOpenOrders|LockOpen|PENDING_DELETION|PendingDeletion|StorePendingDeletion" backend/internal backend/docs api admin/src website/app website/lib website/features website/messages packages ios mutation`
  - 不能動：重開店的規則；刪帳號的法定期限；鎖順序。
  - 6a-4 範圍（完成時設計審查的修正；Will 2026-12-24）：
    - payment 自己保存「店家已關閉」，登記站外撥款與卡住清單不再回頭讀 `seller`（邊界 ADR 的撤銷條件）；「平台欠賣家」與「要向賣家收回」分成兩個值。
    - 已關閉店家的收款以帳號為主體：列出帳號名下所有還有欠款的店，各自開通收款；重新開店後舊店仍領得到。關閉中的店改由能力表推導，拿掉繞過能力的特例。
    - 關店原因一個一列；終止只取消已付款未出貨的訂單，待付款由停權那條取消；進入關閉中與訂單結束時立即推進，每小時掃描只補漏；`offboarding` 直接依賴並登記 `ordering`。
  - 驗收：6a-1 的測試由紅轉綠；`CLOSING` 時不能下單、既有訂單仍可出貨與售後；每個了結條件各有一案擋住關閉；收款帳戶停用的店家關得掉，款項仍在後台看得到、帳戶不被清除，重新開通後款項撥出、帳戶自動清除；付款有未結束的銀行爭議時帳戶不被清除（B8 步驟 11g 與本步驟後完成的一方加上）；未了結時刪除對應被拒；登記其他方式撥付後不再撥第二次；兩個終止並存，撤銷一個仍關閉；關閉中撤銷終止 → 恢復營業；同時有刪帳號原因 → 仍關閉；關閉後撤銷終止 → 可重開。mutation：拿掉結帳的店家鎖、拿掉可接單重查、拿掉任一了結條件，各要失敗。
  - 停止條件：結帳拿不到店家的帳號；某種未完成的訂單狀態沒有逾期自動推進（關閉就需要期限）。
- [x] **6b. 退款義務和嘗試分開**（F17；被擋於：B8 步驟 11a 進 `dev`；ADR `docs/adr/2026-12-24-refund-obligation-separate-from-attempts.md`）
  - 6b-1 範圍：
    - （改）`payment` 的 schema 與轉移：外部編號、結果與「結果不明」移到 `refund_attempts`；義務的狀態由嘗試與結案紀錄推導，照 ADR 的表。（新）結案紀錄與「重複退款」待辦。
    - （改）事件、補掃與同步都以嘗試的外部編號找（現在 `RefundByExternal`、`RefundIDsByExternal` 只查 `refunds`，查無就把事件標為已處理）；已了結的義務收到事件也要重讀。
    - （改）撥款算式各處的 `<> 'FAILED'`；人工結案要能指定是哪一次嘗試。
    - （改）`RefundClosureByOrderNos`：已結案的算已了結並回結案時間，否則訂單個資不會清除。
    - （改）`ordering` 的買家退款狀態；步驟 1「額度空出來後補送」的案例改由 `WAIVED` 觸發。
  - 6b-2 範圍：後台動作的 RPC（權限、稽核）、`ordering` 撤銷退款依據的欄位與 `order_refunds` 檢視、admin 退款頁的待處理清單；文案先給 Will 看過。
  - 6b-3 範圍（完成時設計審查的修正；被擋於：B8 步驟 11g-1 進 `dev`，兩邊改同一批撥款查詢）：
    - 入帳金額移到嘗試列：義務的扣除額由算數的那次嘗試推導，來源額度直接加總嘗試；刪 `ResetRefundSettlement` 與乘以次數。
    - `refund_closures` 加指向 `payment.disputes` 的 `dispute_id`，CHECK 綁定種類；`reference` 只留給外部匯款。
    - 退款事件的路由鍵帶種類，處理與補掃共用同一個解析；刪 payload 前綴與 `KnownPaymentExternalIDs`。
    - 狀態進入時間獨立一欄，`updated_at` 只當補掃的閒置時鐘；刪或改正用不上的三個索引。
    - 退款異常只以嘗試結案，刪不帶嘗試的路徑；`ParseDate` 移到共用的 `httpapi/rpc`。
    - 待處理的退款（`NEEDS_ACTION`）與未處理的重複退款接進後台待辦 `reviewqueue`（Will 2026-12-24）：由 `payment.pub_review_items` 發布兩個新種類，開始時間是進入待處理的時間與發現重複的時間，期限是開始後 24 小時，和收款帳戶的待辦一致；讀取權沿用兩份清單各自的權限；點進去是異常頁的對應清單，異常頁保留。
    - 更正 `refunds.md` §11、§12 與 B8 計畫的過時缺口（只剩買家通知沒更正）；兩個模組的 `CARRYOVER.md` 與 `carryover/core.md` 補上本步沿用的機制。
    - 驗收：跨幣別重複退款以兩次實際入帳金額計算來源額度；重新退款不抹掉前一次的入帳金額；同一個爭議外部 ID 在另一個金流商改判不影響結案；對不回付款的付款事件在處理與補掃得到相同結果。每項附 mutation。
  - 消費端：`rg -n "RefundFailed|ReviveRefund|failRefund|RefundTotals|RefundByExternal|RefundIDsByExternal|RefundClosureByOrderNos|PAYMENT_REFUND_STATUS|PaymentRefundStatus" backend api admin/src website packages ios mutation -g '!node_modules'`；`rg -n "'FAILED'" backend/internal/modules/payment/db`；`ordering.order_refunds` 的讀取處。
  - 不能動：`RequestKey` 的組成；payment 在送出前擋下的退款不落列（步驟 1）。
  - 驗收：先寫會失敗的 integration 測試，事件一律從 webhook 入口打進來：退款被拒後賣家應得不增加、已轉的收回；每個後台動作一案；有進行中爭議時拒絕重退；重退後舊嘗試晚到成功 → 義務已了結並出現重複退款待辦，撥款與個資清除不受影響；沒有外部編號的嘗試晚到成功對得回來；`WAIVED` 後補放行，之後才成功則重新扣且 `ordering` 還原標記；舊嘗試先成功時，未送出的新嘗試不送；爭議未由買家勝出時不能登記取回；跨幣別先用估計值、真實金額到了取代，且不卡住同一筆付款的其他訂單。mutation：每條規則各一個，另加「事件只查 `refunds`」。
  - 停止條件：付款當時的比例在已提交的列上推導不出來。
- [x] **6d. 向賣家收不回來的款項可以認列損失**：不做（Will 2026-12-25）。sandbox 實測餘額 0、被平台停用、已刪除、已關閉的帳戶都收得回來，負餘額也不擋關閉帳戶，沒有東西需要結案。實測、重新評估的條件與原設計稿：`2026-12-23-architecture-review-fixes/write-off-brief.md`
- [x] **6e. 賣家收入頁與逐筆明細**（被擋於：6c；畫面與文案經 Will 同意；另一個 session 的錯誤訊息計畫第 5 步進 `dev`，兩邊都改 `payment`；上線前完成；D12；ADR `docs/adr/2026-12-25-seller-earnings-single-posting-function.md`）
  - 設計：`2026-12-23-architecture-review-fixes/earnings-design-brief.md`；畫面與文案：同目錄 `earnings-page-copy.md`（Will 2026-12-25 同意）。
  - 6e-1 記帳：`payment` 的明細表、以付款為單位的唯一入口（取代事實寫入點的 `requestSettle…`）、退款結果不明改為先鎖付款列、每日核對、架構測試。驗收：隨機事件測試每一步都檢查明細合計等於已確定應得；併發不重複記。mutation：漏記未放行的訂單、把預扣記進明細、待送的退款沖回、不記平台負擔。
  - 6e-2 API：四個餘額、每月摘要、收入明細、轉入紀錄；以帳號擁有的店家為主體的收款方法；現有的收款方法加店家識別碼。驗收：E8 的恆等式以含部分退款、爭議、跨幣別的情境測試；別人的店家被拒。
  - 6e-3 畫面：錢包頁改成收入頁；明細核對不一致進後台待辦（存下核對結果，文字先給 Will 看）；（刪）`GetMyClosedStorePayouts`、`CreateClosedStorePaymentOnboardingSession`、`RefreshClosedStorePaymentAccount`、`GetClosedStoreOrderEarnings` 與「商店已關閉」款項頁，入口、通知、說明中心與詞彙表一起改。
  - 消費端：`rg -n "ClosedStore|GetMyOrderEarnings|seller/payouts" api backend/internal website admin ios packages`
  - 不能動：對平決定要不要動錢的規則；明細不參與這個決定。
  - 驗收：每一種金錢變動各產生一列且同一來源重送不重複；明細總額等於對平結果；營業中、停權、關閉中、已關閉看到同一頁；不能讀別人的店。mutation 各一：漏寫一種來源、不檢查店家歸屬、依店家狀態擋下、更新舊列。
- [x] **6c. 限制與保留每個來源一列**（被擋於：6a-1）
  - 範圍：（新）`seller.restrictions`：帳號、種類、起訖、來源識別、是否影響身分比對（欄位、鎖與分段見 `backend/docs/plans/2026-12-23-architecture-review-fixes/restrictions-and-holds-design.md`）；同一來源同一種類唯一；能力判斷改讀它；（刪）`suspension_periods` 與從 `measures` 即時推算的路徑。（改）`preservation.holds` 的鍵從快照 UUID 改成對象種類加文字識別碼，擁有者清單加 `seller`、`identity`；新增保留的一方先鎖該店家或帳號列，清除端鎖住該列後不上鎖重讀；（刪）`purge.sql` 直接讀來函與處分的條件。
  - 消費端：`rg -n "suspension_periods|effective_measures|EffectiveMeasures|preservation\." backend/internal`
  - 驗收：兩個處分重疊，撤銷一個仍受限；未開店的帳號被終止後不能開店；兩個保留重疊，解除一個仍不清除；清除進行中新增保留，兩者不會同時成立。mutation 各一。
- [x] **7. 依賴表等於宣告的依賴，沒宣告就接不上**（被擋於：步驟 6；`backend/AGENTS.md` 規則 1 要求改表先更新 ADR，依據是 `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`，本步在該檔加一段修訂）
  - 開工對照（2026-12-25，程式 `d941a4adb`）：`payment`→`ordering`（步驟 8）與 `seller`→`ordering`（步驟 6a）已不存在。步驟 6c 新增了 `seller`→`buyer` 的 port（`seller.Deps.ErasableBuyers`），步驟 6 的清單沒有。六條邊推測沒有 import、`pub_*`、port 任何一種用途：`assistant`→`catalog`、`coupon`→`identity`、`delegation`→`media`、`discovery`→`buyer`、`moderation`→`media`、`ordering`→`identity`；以 7-3 的檢查結果為準，確認沒用就刪。帶 `integration` tag 的表外 import 是 30 組。
  - 開工設計審查（2026-12-25）補的漏列：每個模組收到的 `Parties`（`internal/app` 的 `accountParties`）型別屬於 platform，值卻是 `buyer.AccountLookup`、`seller.AccountLookup`。它讓 `payment` 反向查 `seller` 與 `buyer`，讓 `delegation` 查表外的 `buyer`；後兩者的保留規則都只宣告店家或帳號，用不到買家查詢。
  - 7-1a 消除反向 port（`ordering`、`notification`、`seller`、`buyer`）：
    - （改）`ordering` 在原本 8 個呼叫點以 `events.PublishRequired` 發 `SellerOrdersChanged`（店家編號），`notification` 以具名訂閱在同一個交易送 `pg_notify`，serve 與 worker 都要接，漏接時回錯誤（和現在沒綁定時一樣）；（刪）`SellerWorkspace` port、`internal/app` 的 `sellerWorkspace` 與它的 `bind`。不改由既有業務事件推出：哪些轉移會改變賣家清單由 `ordering` 決定，新增業務事件時不必記得改 `notification`。
    - （改）`internal/httpapi/seller` 直接向 `catalog` 問每個運送設定有幾件商品；（刪）`seller` 的 `ProfileProducts` port 與 `ShippingProfileUsage`。
    - （改）`seller` 的封鎖補清改成和其他模組一樣在自己的查詢讀 `buyer.pub_erasable_buyers()`；（刪）`ErasableBuyers` 注入與 `buyer.ErasableBuyerIDs`。登記正向邊 `seller`→`buyer`：無環，鎖順序裡 `buyer` 已在 `seller` 之前。`BlockBuyer` 維持不查買家（對不存在或已關閉的買家沒有效果，handler 已把關）。
    - 文件：`backend/docs/modules/seller/` 兩處「seller 不依賴 buyer」、`backend/docs/modules/notification.md`、`backend/docs/modules/ordering/aftersales.md`、`notification/AGENTS.md`。
  - 7-1b `payment` 不再往上問（`payment`、`seller`、`delegation`、`platform/preservation`；D14）：
    - （改）`payment.accounts` 新增 `owner_account_id`（NOT NULL），由 `seller` 往下呼叫 `RequestAccount` 時帶入。必要條件：法律保留以帳號為準，而 `payment` 的列只有店家編號。系統從未上線，migration 不補既有列；本機資料庫有舊列時重建。
    - （改）`payment` 的保留判斷改用自己的對照，同時檢查店家與帳號兩種保留的行為不變；（刪）`payment.Deps.Parties`。
    - （改）建立收款帳戶時用 `owner_account_id` 直接向 `identity` 問聯絡信箱，登記正向邊 `payment`→`identity`（無環，鎖順序裡 `identity` 最先）；（刪）`Owners` port、`internal/app` 的 `sellerOwners.OwnerContactEmail` 與它的 `bind`、`seller.OwnerContactEmail`。
    - 守門：`stores.account_id` 不可改，加一個檢查讓任何改它的查詢失敗，否則記下來的值會過期。
    - （改）`preservation` 加只收店家查詢的 gate（比照 `NewBuyerGate`）；`delegation` 只注入店家查詢。
    - 文件：`backend/docs/modules/payment*`、`backend/docs/modules/seller/`、`payment` 的 `AGENTS.md` 與 `CARRYOVER.md`。
  - 7-1c 只注入用得到的查詢與商品判斷（`cart`、`assistant`、`catalog`、`notification`、`social`）：
    - （改）前四個模組的 `Parties` 只收保留規則有宣告的那一半，否則沒用的邊會被算成有用到。
    - （改）`socialProducts.VerifyProduct` 的「可不可以掛這件商品」判斷搬進 `catalog` 的方法；`internal/app` 只剩錯誤轉換。
  - 7-2 表外的測試 import：依 `module-map.csv` 的 `test_import` 列處置（跨模組流程的測試搬到 `internal/app`；只是為了建店家的，改用 `internal/testkit/sellerfixture`）。`seller`→`buyer` 因 7-1 進表，不用搬。`moderation`→`catalog` 若能用測試替身就拿掉，否則列為具名例外，步驟 11 清空。測試只搬位置，案例數不變。testkit 不得變成繞道：7-3 對每個 testkit 套件宣告可依賴的模組，`sellerfixture` 只准 `seller` 與它在表內的依賴。
  - 7-3 依賴寫具體型別（D15、D17；做法、實測與成本見 `backend/docs/plans/2026-12-23-architecture-review-fixes/module-dependency-brief.md`）：
    - 每個模組：對外 `New(Deps)` 收具體型別，轉成模組內的介面再建構；轉接器搬進使用端；行為、鎖順序、訂閱不變。
    - 過渡：未轉換的模組列具名清單，只能變短。外部測試暫用 `NewWithPorts`（只在 `integration` 標籤下編譯），用到它的檔案也列清單，只能變短。兩份清單在 7-3g 清空並刪除。
    - 7-3a 允許清單檢查；`catalog`、`ordering`。
    - 7-3b1 `media`、`identity`；7-3b2 `payment`、`buyer`、`seller`。
    - 要守的是模組不能留住外面給的函式或介面。純函式（不回傳可變物件或介面，也不收模組物件）不查參數，模組的套件變數不得在宣告以外改寫；匯出方法可收 `io.Reader`、`db.DBTX`、`error`，不可收函式；建構函式可收具名的 SDK 與 HTTP client。腳本化的測試替身放 `<模組>/<模組>test`，只准測試 import。
    - 7-3c `cart`、`coupon`、`review`、`crm`、`im`；`coupon` 的消費事實改由呼叫端帶入（結帳兩處、HTTP 三處）。
    - 7-3d1 `content`、`discovery`，與 `delegation` 的代行操作拆步驟、刪 `InTx`；7-3d2 `social`、`delegation` 的依賴，代行排程改由 `delegation` 發動。
    - 7-3e 其餘模組：`notification`、`moderation`、`accountsuspension`、`offboarding`、`procurement`、`assistant`、`imageai`。這段超過 5 個模組，各模組改動小；開工盤點後若不小就再拆。
    - 7-3f 事件訂閱（D16）：訂閱直接寫處理方法，訂閱方對發布方要在依賴表內；`payment` 收關店事件改由 `seller` 直接呼叫；`contentmatch` 的三個訂閱是暫時例外，步驟 11 把它搬成模組時清空；`PublishRequired` 具名清單。
    - 檢查只讀宣告（7-3h2 起）：匯出函式、方法、變數的輸入型別，與 `New*` 回傳結構的匯出欄位；範圍、例外與靠審查的寫法見 `docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`。`preservation` 不受檢，步驟 11 成為模組時納入。
    - 供應商改成不公開內容的具體型別：`payment` 兩個與 `seller` 的公司登記、`media` 的物件儲存在 7-3b；`notification` 的推播與寄信、`procurement` 與 `assistant` 的語言模型、`imageai` 的圖片生成在 7-3e。在轉換前暫列具名清單，只能變短，7-3g 清空。
    - 收函式的匯出方法：`procurement.WatchRun` 改成回傳可逐筆讀取的結果、刪掉 `delegation` 的 `InTx`；`DelegatedRead`、`DelegatedWrite` 拆成只收資料的步驟（開始、完成、記失敗、記重送），由 `internal/httpapi/delegation` 的一個讀取與一個寫入函式串接，只有它能呼叫，由測試守住（7-3d）。授權、稽核列、錯誤與重送的行為不變；mutation：漏叫完成、漏記失敗各要失敗。
    - 7-3g 分三段：g1 模組自己的測試與 `internal/testkit`（自己的假介面改走 `export_test.go`，別的套件拿不到）、g2a `internal/app` 的測試改用真模組、g2b `internal/httpapi` 與 `internal/legacy` 的測試改用真模組並刪除 `NewWithPorts`、g3 測試的 import 邊界與文件。
    - 7-3g1 的測試工具：受測模組要的真模組由 `internal/testkit` 代建。每個套件宣告服務的模組，只能用該模組依賴表的遞移閉包，回傳值只准出現直接依賴，由 `internal/arch` 守住。`moderation`、`delegation` 的測試因此留在原處，不搬到 `internal/app`。
    - 7-3g 測試邊界與文件：刪除 `NewWithPorts`；`-tags integration` 的跨模組 import 也要在表內；`internal/testkit` 只准測試使用並宣告可依賴的模組；更新 ADR 對照表、`backend/AGENTS.md` 規則 1、各模組 `AGENTS.md`、`backend/docs/modules/ordering/aftersales.md` 仍寫著會員投影的兩處。
    - 7-3h 設計審查（完成前）的修正，分三批：h1 必填依賴缺了就在啟動時失敗、命令列工具改用窄型別、`procurement.WatchRun` 改回 `iter.Seq2`、店主帳號由資料庫 trigger 擋下變更；h2 依賴型別檢查縮成只讀宣告；h3 serve、worker 與 `internal/httpapi/httpapitest` 共用 `internal/assembly` 一份組裝。
    - 反向依賴只剩 `buyer`→`catalog`、`seller`→`catalog` 兩個暫時例外，步驟 9 消除。
  - 驗收：`GOWORK=off go test ./internal/arch/...` 綠；CI 的 backend monolith（含 integration）與 mutation 通過。mutation：加一條沒人用的邊、對外 `Deps` 加一個介面欄位、在 integration 測試加一個表外 import、未轉換清單多列或少列一個模組、拿掉 `notification` 對 `SellerOrdersChanged` 的訂閱、封鎖補清不看 `pub_erasable_buyers`、`payment` 的保留判斷不看帳號、加一條改 `stores.account_id` 的查詢，各要失敗。
  - 停止條件：靜態推導有判不出的 port，而且改寫接線也判不出。
- [x] **8. 付款建立不再回頭向 ordering 拉資料**（被擋於：步驟 1；spike 結論已由 Will 同意，2026-12-24）
  - 範圍：
    - spike 已完成（附件 `spike-payment-creation.md`，2026-12-24）：入口改叫 `ordering`，由它把訂單金額交給 `payment`，不改資料表與對外 API（已決，Will 2026-12-24）。原問題：買家按付款時 payment 為什麼要回頭問 ordering（`payment/internal/charge/service.go:127`）；建單的兩個入口（結帳、接受報價）各在什麼時點知道金額；`payment_orders.payment_id` 是 NOT NULL 外鍵，應收列能不能先於付款列存在；ordering 在結帳交易裡往下寫 payment 會不會撞鎖順序（結帳是新增訂單列，還沒有鎖住既有的 ordering 列）。列出可行的做法與各自要改的表。
    - 依 spike：消除 `payment`→`ordering` 的 `OrderForPayment` port 與「找不到訂單」的略過分支（`ordering/internal/lifecycle/lifecycle.go:235-237`）。金額或幣別不符、找不到訂單時，只對那一張自動全額退款，同一筆付款的其他訂單照常成立；不符的訂單由付款逾時 job 取消，完成程序補送遺失的退款（已決，Will 2026-12-24；原寫「進 `ANOMALY`」不採用，理由見附件）。
  - 消費端：`rg -n "OrderForPayment|paymentOrders|bindOrdering" backend/internal`；`api/` 裡付款狀態的 enum 與 admin 的顯示。
  - 不能動：多店一次結帳的 `repeated order_nos`、券群組鎖、鎖順序。
  - 驗收：integration：兩個建單入口建立後 payment 都有金額相符的應收資料；多店付款其中一張金額不符 → 該張退款送出、逾時後取消、買家看到已退，另一張正常成立；刪掉退款 job 後由完成程序補送。mutation：拿掉不符的退款入列、完成程序改回排除不符，各要失敗。步驟 7 的反向清單拿掉 `payment`→`ordering` 並調低上限。
  - 停止條件：spike 顯示應收列先於付款列存在要改 payment 的主要資料模型（`payment_orders` 與 `payments` 的關係）→ 帶選項回報，不直接做；完成後正常流程仍到得了金額不符 → 那是另一條要修的規則，回報。
- [x] **9. 搬只靠外鍵連到店家的資料**（被擋於：步驟 7；子步驟依 9a → 9b → 9c → 9d 的順序，9c 不依賴前兩個，可以平行）
  - 共同的做法（2026-12-26 對照程式後補）：系統從未上線，搬表就是在新位置建表、在舊位置刪表，不搬資料；IDENTITY 主鍵照舊，換 uuid 屬於階段 C。跨 schema 的外鍵全部拿掉，改由寫入時檢查。每個子步驟同一次改完 `internal/arch` 的依賴表與內部套件圖、`lockorder`、`internal/app/modules.go` 的 migration 登記、`trimmedColumns`、`retention_jobs_test.go`、模組規格 `docs/modules/`、`mutation/` 裡指到舊路徑的清單，以及沿用盤點：新模組寫自己的 `CARRYOVER.md` 與 `AGENTS.md`，搬動的列從 `buyer`、`seller` 移到新擁有者，`module-map.csv` 裡被本步驟推翻的說法一起改。背景 job 的名稱改成新模組的前綴。
  - 共同的不能動：`api/` 的 RPC 形狀；文案內容；錯誤的 `ErrorReason`。
  - 共同的驗收：本機跑 `gofmt -l`、`make lint-monolith`、`go vet -tags integration`、integration 編譯檢查、非 integration 單元測試、`mutation/*.json` 全部 `--validate`；integration 與 mutation 由 CI 跑，結果出來前標「待 CI」。
  - [x] **9a. 補貨訂閱搬進 `catalog`**（牽動 buyer、catalog、notification）
    - 範圍：（改）`buyer.restock_subscriptions` 搬成 `catalog.restock_subscriptions`，`sku_id` 對 `catalog.product_skus` 建外鍵；訂閱、取消、清單、批次查詢都改由 `catalog` 提供，買家的 RPC 由 `internal/httpapi/buyer` 改叫 `catalog`。（改）`RestockTargeted` 改由 `catalog` 發布，`notification` 的依賴表加上 `catalog`。（刪）`buyer.Deps.SKUs`、`LockSKUForSubscription`、`CatalogSKUGuard`、`restockFanOut` 轉接器與它跨模組的分批迴圈、`RestockSubscribedSKUs`。
    - 清除只留一條路：每日清掃分批刪除指向已刪 SKU 的訂閱，刪除前照舊查依法保留，被保留的留到下一次。（刪）逐 SKU 的 `catalog.restock_purge_sku` job 與刪 SKU 時的入列。不在刪 SKU 的交易裡同步刪：一個 SKU 的訂閱數沒有上限。清掃前留下的列沒有作用：不可購買的 SKU 不發通知，清單過濾已刪的 SKU。
    - 訂閱時檢查 SKU 未刪除、商品相符，不另外上鎖；剛好同時被刪的由清掃處理。SKU 是軟刪除，外鍵只保證列存在，當作防呆保留。
    - 買家刪除：發通知時以 `buyer.pub_closed_buyers()` 排除已關閉的買家；資料清除訂閱 `BuyerErasable`（放行清除），照 `cart` 的做法排入 job，並有定期補掃（`buyer.pub_erasable_buyers()`）接住遺失的 job 與關閉後才寫入的列，不是模組地圖寫的 `BuyerDeleted`：現況是在 `Erase` 階段、保留檢查通過後才刪，提早刪會略過保留。
    - 訂閱、取消時以不上鎖的方式檢查買家未關閉（`buyer` 沒有合用的唯讀方法才新增）；清單照舊對已關閉的買家回空。
    - 驗收：刪除 SKU 後清掃刪掉它的訂閱，清單在清掃前就看不到；有保留的買家不被刪、解除後由清掃刪除；買家放行清除後訂閱消失，job 遺失或關閉後才寫入的由補掃清掉；已關閉的買家收不到通知；補貨後每個訂閱者恰好一則通知。
  - [x] **9b. 商品瀏覽數搬進 `catalog` 並改成每日不重複**（牽動 seller、buyer、catalog、social、website；被擋於 9a；D18；ADR `docs/adr/2026-12-26-product-views-daily-unique.md`）。拆成兩個子步驟，各自可驗收：
    - [x] **9b-1 訪客識別共用元件**：（增）platform 套件，管每日 salt 與訪客雜湊（登入者用帳號，訪客用 IP 與 User-Agent，雜湊加入用途與內容 ID），salt 由它自己的 schema 擁有、每小時清一次過期的；（改）`social` 的貼文瀏覽改用它，（刪）`social.view_salts` 與 `social` 的雜湊程式。（改）`internal/httpapi/subject.go` 驗過來源簽章時，`ClientIPFrom` 回傳簽章裡的訪客 IP。必要條件：第二個使用者（商品瀏覽）出現，且兩邊都要同一個修正。
      - 驗收：同一人當天看兩篇貼文的雜湊不同；換日後同一人重新計一次；過期 salt 在下一輪清理後不存在；帶有效簽章時用簽章的 IP，簽章無效時用連線 IP。
    - [x] **9b-2 商品瀏覽**：（增）`catalog.product_views`，主鍵 `(store_id, view_day, product_id, viewer_key)`，另建 `view_day` 索引供清除，保留 16 天；`INSERT … SELECT` 從對外可見的商品取店家，`ON CONFLICT DO NOTHING`；不建商品外鍵。（改）`RecordProductView` 收登入者與訪客，排除後台身分、店家自己與自報為機器人的 User-Agent；儀表板的 `ProductViewsBetween` 改由 `catalog` 直接計數；website 儀表板加說明「同一人每天看同一件商品只計一次」，標題不變；proto 的說明、`docs/plans/2026-12-22-ios-app.md` 步驟 8、隱私權政策頁的保存資料一起核對更新。（刪）`seller` 的兩張瀏覽表、彙總、重建、清除與三種鎖，`ProductViewed` 事件與訂閱，`ProductStores` port、`CatalogProductStores`、`catalog.NewReader`。
      - 不能動：`RecordProductView` 與儀表板欄位的形狀；買家的瀏覽紀錄；每 IP 每分鐘 120 次的限流。
      - 驗收：同一訪客同日重複瀏覽只計一次，隔日再計；店家自己、後台、下架或不存在的商品不計也不報錯；登入買家只計一次；賣家存檔的交易未結束時瀏覽照常寫入；期間以台北日為界；16 天前的列被清除、14 個完整日內的不會。以合成資料（單店 14 日 10 萬列）在 CI 記錄計數的執行計畫，確認走主鍵索引。
  - [x] **9c. 潛在賣家名單成為模組 `prospect`**（牽動 seller、media）
    - 範圍：（增）模組 `prospect`，依賴 `seller`、`media`，鎖順序排在 `seller` 之後；4 張表、後台 RPC 的實作、圖片、合併與轉換整塊搬入。（刪）`internal/legacy/sellerserver` 的 `SearchSellerProspects` 與只供它用的搜尋：唯一呼叫方 ai-service 已不在 repo。（刪）沒有人訂閱的 `ProspectArchived`、`ProspectMerged` 事件。
    - 轉換時店家是否存在、以統編比對既有店家，改由 `seller` 提供兩個唯讀方法（給一組統編，回傳未關閉的店家，與符合該統編的申請中最新一筆的公司名稱與狀態）。統編比對清單在 `prospect` 以 (名單, 店家) 分批取自己的名單、再向 `seller` 問那一批，湊滿一頁或名單結束為止，不設掃描上限：設了就會出現空頁卻還有下一頁，後台會誤顯示為沒有待對帳的業者；不由 `seller` 發布 `pub_*`，因為 `backend/AGENTS.md` 規則 2 先用對方的 API，而且發布會讓統編對所有模組的 SQL 可見；已被轉換佔用的店家仍排除。
    - 不能動：未封存名單的統編唯一；合併、封存、轉換的狀態規則；後台權限名稱。
    - 驗收：比對清單在跨越批次邊界時不漏、不重複；轉換到已關閉的店家被拒；統編唯一的測試照舊通過。
  - [x] **9d. 運送設定成為模組 `shipping`**（牽動 seller、catalog、cart、ordering；被擋於 9b）
    - 範圍：（增）模組 `shipping`，依賴 `seller`，鎖順序在 `seller` 與 `catalog` 之間；5 張表、賣家 RPC 的實作與運費報價搬入；`catalog`、`cart`、`ordering` 改依賴它，`ShippingProfileDeleted` 改由它發布。（改）寫一份新 ADR 取代 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 的「運費設定放在 seller 模組」，並同時修訂 `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` 的歸屬，計價規則不變。（改）只有運送設定在用的 `internal/platform/shipzone` 併入 `shipping`。
    - 開店的預設運送選項：`shipping` 訂閱 `StoreOpened`，在同一個交易建立；發布改用 `PublishRequired` 具名訂閱，漏接時開店失敗，不會產生沒有選項的店家。
    - 寫入前的店家狀態檢查改成不上鎖：用現有的 `Store` 加 `seller.Authorize`（`crm` 的做法）與店家幣別，不新增方法。並行的後果只是剛被停權的店家多改到一次運費，不需要公開的鎖方法（D1）。六支寫入（設定檔與選項各三支）都先取同一把依店家的交易層級 advisory lock，和 `crm.tags` 同一個做法；它守住每店上限、唯一預設、至少一個選項、區域不得沒有費率、費率引用的選項屬於本店。
    - （改）報價用一句 SQL 讀完整組設定，一次結帳只報價一次：改用 advisory lock 後，結帳對店家列的鎖不再擋住賣家存運費，分句讀會混到兩個版本。（刪）`catalog` 存商品時對運送設定的跨模組 `FOR SHARE`：改成不上鎖檢查；報價遇到已不存在的設定檔時改用店家的預設，和刪除後放開引用的結果相同。
    - 不能動：報價算式（失效引用改用預設除外）、快照進訂單的內容、`apperr.ReasonShippingFee*`；刪除運送設定時 `catalog` 在同一個交易放開引用。
    - 驗收：並行建立不超過每店上限、恰好一個預設；刪選項與存設定檔並行時沒有區域失去費率；存商品與刪設定檔並行後仍能以預設報價；開店後恰好一個預設選項、訂閱失敗時整筆開店回滾；購物車預覽與結帳對同一組輸入報價相同；刪除使用中的運送設定後商品改用預設。
  - 收尾：反向依賴例外兩筆、`internal/assembly/catalog.go`、測試複本 `internal/testkit/{delegationfixture,moderationfixture}/modules.go` 的 `productStores`、`sellerfixture/exposure.go` 的 `products`、`partyfixture/skus.go` 與 buyer HTTP 測試的假件全部刪除；`rg -n "foundSKUs|partyfixture.SKUs|productStores|LockSKUForSubscription|ProductStores|seller\.(prospect|shipping_|store_shipping|product_view)|buyer\.restock_subscriptions" backend/internal -g '!**/migrations/**'` 在程式中為零（不算後台權限名 `seller.prospects.*`、讀遷移前 schema 的遷移測試、沿用盤點的歷史文字）；`module-map.csv` 的去向一致；完成前跑一次設計審查。
- [x] **10. 關店與終止流程搬到頂層流程模組**：併入步驟 6a（Will 2026-12-24，D4）。由 `seller` 進入關閉中、`offboarding` 依狀態推進，終止不必往上呼叫，所以不必等步驟 11。
- [x] **11. `moderation` 成為唯一的審查決定者；下架狀態歸內容擁有者**（被擋於：步驟 6c、7、9（皆已完成），以及本段子步驟計畫經審查；本計畫最大的一塊；ADR `docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md`、`docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`）
  - 子步驟順序：11-1 → 11-2 → 11-3 → 11-4 → 11-5 → 11-7 → 11-8 → 11-10 → 11-11 → 11-9；11-6 排在 11-8 之前（先把限制的資料與入口檢查做好；買家處分併進措施在 11-8 的 S3）；11-9 不依賴其他子步驟，但會改 17 個模組的 import，排在沒有別的子步驟進行中的時候。`seller` 的治理是 `moderation` 的下層，內容模組又在 `seller` 之上，所以先把「內容模組往下讀處分」與「`seller` 留下的程式讀處分表」拆掉（11-1 到 11-3），搬移（11-4）才不會出現反向依賴。
  - 開工盤點（2026-12-26，dev `6c1500f10`，讀程式）：
    - 要搬的表是 28 張。`module-map.csv` 只列 26 張，漏了步驟 6c 新增的 `authority_order_missing_evidence` 與 `authority_order_prepurged_accounts`，在 11-4 補列。它們彼此以外鍵成環（`measures`、`violations`、`cases`、`reports`、`authority_orders`），不能分批搬。
    - 留在 `seller` 的 5 個套件會碰要搬的表：`suspension`（從 `measures` 寫限制）、`closing`（結束預告終止、重開條件、終止生效）、`retain`（申覆中的保留）、`purge`（作廢待審比對、延長證據保留）、`stint`（查生效中的處分）；另有 `devseed` 的清表。`store_closure_reasons`、`store_closing_reasons` 有外鍵指到 `measures`。
    - 內容模組往上呼叫治理的有 4 種：`AssessRepost`、`RecordMissingEvidence`、`HasActiveMeasure`、`HasOpenMatchReview`；另有 `seller.pub_content_takedowns()`、`pub_lock_content_takedowns()`、`pub_open_match_reviews()` 三個 SQL 介面。`MeasureLinkedAccountIDs` 只讀 KYC 的身分雜湊，那些表留在 `seller`，所以是合法的往下呼叫，保留，只把處分編號從參數拿掉。
    - 治理查詢與待辦函式直接連 `seller.stores`（店名、個資清除時間、是否目前這一間），搬走後要換來源。
    - 撤銷處分時會連帶撤銷衍生的處分，每筆各發一次事件，內容模組的鎖與 `contentmatch` 的刪除因此交錯；只調整訂閱順序修不好。
    - `ResolveMatchReview` 放行時可能重開店家，卻沒有先取 `payment.LockStoreClosures`，和 `Revoke` 的順序相反（讀程式推得，未重現）。
  - 處分交易的鎖順序：帳號 → `payment` 的關店列 → 店家（同一帳號的全部店）→ 不上鎖重讀處分 → `contentmatch` 的刪改（所有連帶處分一次做完）→ 內容擁有者（依全域順序、各模組一次收整批）→ 套用或解除店家限制與關閉原因（列都在已持有的店家鎖之下），連同它們發的事件 → 最後鎖並寫 `moderation` 自己的列，引用的檢舉與來函也在這時才鎖 → `preservation`。
    - 全域順序因此要改一處：`moderation` 從 `delegation` 之前移到之後（兩者互不依賴）。店家限制會發 `StoreSuspended`，`delegation` 的訂閱者先鎖 `social` 的排程與貼文、再鎖自己的列；`moderation` 排在 `delegation` 之前時，自己的列先寫或後寫都會倒退。
    - 不上鎖重讀安全的依據：每一種處分寫入，都先鎖住它會讀寫的處分與待審所屬的店家。11-2 開工盤點（2026-12-26，讀程式，未重現）發現撤銷不符合：它會作廢重刊者的低信心待審，卻沒有鎖重刊者的店家。11-2 把「來源在撤銷範圍內、仍進行中的待審」的帳號加進鎖範圍，鎖後重查，範圍變了就重試，和現在「重開待審」的做法相同。
      - 店家退場只鎖退場的那一間：待審與處分都記在那間店，撤銷會鎖到它，兩邊互斥。
      - 代價：撤銷一個被很多人重刊的來源會鎖很多帳號的店家。高信心重刊的連帶撤銷現在就是這樣，沒有新增另一種風險。
      - 不採「先寫待審列再改內容」：11-4 把 `moderation` 移到後面之後會倒退。不採上鎖重讀：和「處分自己的列最後鎖」衝突。
      - 不採「一個交易只處理一個帳號、跨帳號的連帶撤銷改由背景工作」（2026-12-27 評估，讀程式）：重刊比對的範圍只有同一帳號加處分當下的 KYC 關聯帳號，不是全平台；來源已撤銷、衍生的終止還沒撤銷的空檔，關店流程仍會取消訂單並退款，無法復原。撤銷、申覆、放行比對共用同一份找範圍、上鎖、鎖後重查。重新評估的條件：比對範圍改成全平台、撤銷的重試用完 5 次、連帶處分改成由人逐件確認。
  - 共同的做法、不能動與驗收沿用步驟 9 的「共同」三項；例外是 11-6、11-7、11-8 會改 `api/`。另外不能動：「同一個內容同時只有一個生效的下架」；處分的狀態機規則、申覆次數與期限；通知的種類與文字。
  - [x] **11-1. 下架與待審狀態存在內容擁有者**（牽動 catalog、review、im、social、seller；被擋於：無）
    - 範圍：（增）`catalog`、`review`、`im` 各一張內容下架表，欄位照 `social.content_takedowns`，每個內容一個唯一約束，由擁有者保證「只有一個生效」；`catalog`、`social` 另存「待審比對中」的狀態。寫入沿用現有的 `MeasureCreated`、`MeasureRevoked`、`MatchReviewOpened`、`MatchReviewClosed` 訂閱者，同一個交易。（改）公開讀取、後台讀取、`internal/arch/catalogvis.go` 寫死的條件都改讀自己的表；撞到唯一約束回 `CONTENT_TAKEDOWN_ACTIVE`。待審的每一次狀態轉換都要通知擁有者，包括撤銷處分時重新打開待審（`revoke.go:509`，現在不發事件）。同一個交易通知多個內容時，依全域鎖順序（先 `catalog` 後 `social`）、同模組內依內容 ID 排序。
    - （改）店家退場從「一個交易最多 100 家店」改成一店一交易（`purge.go:91`）：退場會作廢待審、再逐店發 `StoreRetired`，而 `moderation` 已在那個事件裡刪改自己的列，同批第二家店才第一次鎖 `catalog` 或 `social` 就會倒退。
    - （刪）三個 `seller.pub_*`；port `HasActiveMeasure`、`HasOpenMatchReview`；`social` 每日與 `seller` 核對的 `syncTakedowns`。核對存在的條件是「social 那份是複本」，成為唯一一份之後條件不成立。
    - 驗收：四個擁有者各有下架、撤銷、重複下架被拒的 integration 測試；待審中的商品與貼文不公開、放行後恢復；撤銷處分而重新打開待審後內容仍不公開；兩家各有貼文與商品待審的店同一輪退場，鎖追蹤器無倒退；`rg -n "pub_content_takedowns|pub_lock_content_takedowns|pub_open_match_reviews" backend/internal -g '!**/migrations/**'` 為零。mutation：拿掉每個擁有者讀取時的下架條件。
  - [x] **11-2. `seller` 留下的程式不再碰處分表**（牽動 seller；被擋於 11-1）
    - 範圍：（改）限制改成由呼叫者給完整內容的寫入方法（帳號、種類、來源、起訖、是否影響身分比對、原因），`WriteMeasureRestriction` 不再從 `measures` 查；`restrictions` 的三個 `legacy_*` 欄位改成一般的原因欄位或刪除（依實際讀者決定，寫進沿用盤點）。關閉原因的外鍵改成來源識別碼；重開條件只看關閉原因自己有沒有全部解除。終止生效的定期 job、結束預告終止、作廢待審比對、延長證據保留、申覆中的保留都移到 `measure`，由 `StoreClosed`、`StoreRetired`、`StoreOpened` 的具名訂閱觸發，以 `PublishRequired` 發布（它現在只收一個訂閱名稱，`StoreOpened` 已指名 `shipping`，擴充成可指名多個）；`StoreOpened` 是因為申覆待處理時開新店，要在同一個交易替新店補保留（`onboarding.go:117`）。
    - （改）處分交易改成上面的鎖順序，`LockMeasuresForRevoke` 移到內容之後；連帶撤銷先算出整批，再逐模組套用一次。同一次把 `contentmatch` 在鎖順序移到 `seller` 之後、`catalog` 之前（依賴表沒有模組宣告依賴它，可以單獨移），處分直接呼叫它，刪除 `internal/app/contentmatch.go` 的三個訂閱並清空 `ClosureSubscriptionExceptions`；只改交易順序不移排序，鎖追蹤器會失敗。（修）`ResolveMatchReview` 先取 `payment.LockStoreClosures`。
    - 驗收：`seller/internal/{suspension,closing,retain,purge,stint,kyc,onboarding,profile}` 用到的 query 都不含要搬的 28 張表（一次性檢查腳本放附件）；並行測試：同時撤銷來源與建立衍生處分、同時放行比對與登記撥付、關店與撤銷終止、撤銷來源與重刊者的店退場，皆無死結且結果一致；放行比對的鎖測試在舊寫法要失敗。連帶撤銷一個商品下架與一個衍生貼文下架時鎖追蹤器無倒退（舊寫法應該失敗，先紅後綠）；申覆待處理時開新店，新店有保留。mutation：拿掉重讀、拿掉 `payment` 的鎖。
  - [x] **11-3. 重刊比對的工作搬到決定者**（牽動 catalog、social、moderation；被擋於 11-1）
    - 範圍：（改）`catalog`、`social` 在內容寫入時發一般事件，`moderation` 以具名訂閱只做入列；比對工作由 `moderation` 擁有，往下呼叫：交易外請 `catalog`／`social` 比對並回傳命中；開交易、鎖店家、請擁有者凍結證據並建立待審或下架；來源處分已失效就整個回滾（11-4 之後改成先重讀來源再凍結，見下）。命中帶著比對時的內容識別（商品是標題與圖片集合，貼文是內文與圖片），擁有者凍結時識別不同就放棄，由新內容自己的工作重比。不用版本欄：只改價格或標籤也會讓版本加一，卻不會排新的比對，舊命中會永久遺失（2026-12-27 盤點，讀程式）。發事件、略過重比、凍結核對共用同一個識別函式。放行、作廢待審、撤銷處分時，由擁有者在同一個交易內比對現況與凍結的快照，不同（或快照已不在）才發同一個內容變更事件；`moderation` 只有這一種觸發來源。不在工作執行時才比：放行會解除快照的保全，清理先刪掉快照時，沒改過的內容會被誤判為有改而再次隱藏（2026-12-27 `/code-review`）。（刪）port `AssessRepost` 與兩個內容模組各自的比對工作。
    - 不採「內容模組發 `RepostDetected`、訂閱者以錯誤回報來源已失效」：那是帶回傳值的指令，違反 `backend/AGENTS.md` 規則 4 與 ADR 2026-12-23；決定者往下呼叫就不需要回傳錯誤、也不必先凍結再回滾。
    - 11-4 之前 `moderation` 先呼叫 `seller.AssessRepostInTx`（依賴表已允許），過渡期維持現在的「先凍結、來源失效就整個交易回滾」，因為證據是那個方法的輸入；11-4 搬移後改成先重讀來源再凍結；所以本步可以單獨推 `dev` 並跑 integration；`moderation` 依賴表加 `catalog`、`contentmatch` 仍是 platform。
    - 驗收：低信心開一筆待審、高信心直接下架、來源已撤銷時不留快照也不留待審；沒有訂閱時寫入內容失敗而不是默默略過；比對後、凍結前改了標題、內文或圖片時，不會拿舊命中處理新內容；只改價格時仍照常處理。mutation：拿掉交易內對來源的重讀。
  - [x] **11-4. 治理與處分整塊搬進 `moderation`**（牽動 moderation、seller、catalog、social、im、review、notification、reviewqueue；超過 5 個模組但不能再拆：28 張表以外鍵成環，拆開會讓 `seller` 與 `moderation` 互相 import，編譯不過；被擋於 11-2、11-3）
    - 範圍：（改）`governance`、`measure` 兩個套件與 28 張表搬到 `moderation`，行為不變。和既有 `moderation.cases`、`reports` 撞名的先叫 `store_cases`、`store_reports`，11-8 合併時消失。`finding_moderation_reports` 補真的外鍵。`moderation` 依賴表加 `identity`、`payment`、`media`；處分改成直接呼叫擁有者的 `ApplyTakedowns`、`ReleaseTakedowns`，回傳證據參照，取代「訂閱者改寫事件裡的 map」。`RecordMissingEvidence` 改成 `catalog` 保存證據的方法回傳缺少的商品，由 `moderation` 自己記。
    - （改）`seller` 對外提供的方法（派工前先用 `rg` 對照每個呼叫點補齊，少一個就停下回報）：
      - 寫入：鎖帳號的全部店家、寫入與解除限制、重算停權並發事件、加入與解除關閉原因、重開店家。
      - 讀取：依帳號列店家與目前這一間、依店家編號批次取店名與帳號、個資是否已清除、店家是否曾公開、身分命中與關聯帳號、KYC 核准狀態。
    - 待辦的 10 個種類改由 `moderation.pub_review_items` 發布，只回店家編號；店名由 `internal/httpapi/reviewqueue` 向 `seller` 批次補。`SHARED_BANK_ACCOUNT` 的身分命中由 `seller` 發布唯讀函式。派工前先確認待辦的排序與搜尋沒有用到店名；有的話改由 `seller` 發布唯讀函式。
    - （改）待審的證據保全：高信心待審建立時掛的 `MATCH_REVIEW` 保全，結案或作廢時沒有釋放（11-1 讀程式推得，11-1 之前就如此）；重新打開的待審則沒有掛。開工時先寫會失敗的測試確認，再改成「待審進行中就有、結束就放」。
    - （改）`internal/platform/lockorder` 把 `moderation` 移到 `delegation` 之後，`backend/AGENTS.md` 規則 4 的順序說明一起改。
    - 盤點結論（2026-12-27，讀程式，未執行驗證）：28 張表往外的外鍵只指向 `seller.stores`；搬完沒有反向 import；每種處分交易都排得出不倒退的順序。分三個 commit：1a 行為修正、1b 在 `seller` 內整理介面（行為不變）、2 搬移。
    - （改）待審開啟與結束、機關文書三個事件也改成直接呼叫內容擁有者：擁有者不能 import `moderation`，事件型別搬走後就訂不到。共用的內容與證據參照型別放 `platform/contentkind`。`seller` 發的 `Store*` 事件由 `moderation` 訂閱，排在 `delegation` 與內容模組之後，並有測試守住順序。
    - （改）處分種類（含警告、內容下架）搬到 `moderation`；`seller` 只留停權、終止兩種限制，以及 `restrictions` 表存的三個依據值域。上面清單的「店家是否曾公開」「KYC 核准狀態」沒有呼叫者，不加。
    - （改）撤銷來源處分時不重開已清除店家的待審：清除時本來就作廢進行中的待審，而且證據可能已刪除，重新保全會讓整個撤銷失敗。關店但未清除的照舊重開。
    - `notification` 的檢舉人改問 `moderation`。權限名稱與 `api/` 不變；HTTP handler 只換呼叫對象。
    - 關店由 `offboarding` 發起：它在呼叫 `seller` 之前沒有鎖自己的列（`request/closing.go:95-112`），`StoreClosed` 訂閱者在 `delegation` 之後寫處分列，順序成立。
    - 測試：22 個 integration 檔（約 15,800 行）跟著搬；另外 12 個混合檔依斷言的對象拆開。
    - 驗收：搬移前後的測試名稱清單相同，除了具名列出的；`rg` 在 `seller` 找不到 28 張表名與內容類型代碼；`pub_*` 不得上鎖的檢查（現在沒有這個檢查，本步新寫）綠；既有 mutant 全部改指新路徑且仍會變紅；有待發布代行排程的店家，引用檢舉建立停權、帶著預告終止關店，鎖追蹤器都無倒退。
  - [x] **11-5. `contentmatch` 成為一般模組**（牽動 catalog、social、media、moderation；被擋於 11-4：在那之前 `seller` 會依賴它，而依賴規則要求它排在 `seller` 之前，和 11-2 定的鎖順序衝突）
    - 範圍：（改）搬到 `internal/modules/contentmatch` 並進依賴表；鎖順序已在 11-2 移好。純演算法 `pdq`、`textsim` 留在 `internal/platform`（搬出 `contentmatch` 目錄）：`media` 也用 `pdq`，它沒有資料也沒有業務規則，不該讓 `media` 依賴 `contentmatch`。
    - 驗收：鎖順序測試、依賴測試與對外型別檢查綠，沒有新增例外。
  - [x] **11-6. 刪除 `accountsuspension`，停權分成兩種範圍**（後台處分入口與期限、申覆移到 11-8；牽動 moderation、identity、buyer、notification、httpapi、admin；被擋於 11-4；D20 已決，確切範圍見 ADR `docs/adr/2026-12-27-unified-moderation-case-rules.md`）
    - 範圍：（刪）`accountsuspension`；`moderation` 直接呼叫 `identity`，`internal/arch/restricted_calls.go` 的允許名單改成 `moderation`。（增）買家限制，每個來源一列。（改）帳號停權也改成每個來源一列，全部解除才恢復：現在已停權的帳號再被停權時不留紀錄（`identity/internal/account/account.go:306`），後台開放解除後，解除一個就會全部解除。（改）只有買家身分能呼叫的 RPC，在 `internal/httpapi/effects.go` 的宣告表判斷；聊天與留言是買賣雙方共用的 RPC，身分在處理時才推導，由 `im`、`social` 推導出買家身分後問 `buyer`。ADR 已寫（D20）。（移到 11-8）後台解除停權與買家限制。
    - 分段：11-6a 刪 `accountsuspension`、停權每個來源一列、事件改由 `identity` 發布；11-6b `buyer` 的限制表與入口、`im`、`social` 的檢查、錯誤原因與通知；11-6c 受限的買家不能開店（檢查在建店的交易內，`Opening` 的結果一致）。後台的限制與解除、client 的提示改在 11-8 做（ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md`）：買家處分併進措施，舊案件頁不加暫時功能。
    - 驗收：有店的帳號可以被限制買家行為而店家照常營運；停權與開店並行的三個既有測試照舊；兩個案件各停權一次，解除一個仍停權、都解除才恢復，下一個請求就生效。
  - [x] **11-7. 後台審查契約集中到一個 package**（牽動 api、httpapi、admin、packages、ios 生成碼；被擋於 11-4）
    - 範圍：（改）處分、申覆決定、待審比對、認定、來函的 RPC 從 `hawkr.admin.seller` 移到 `hawkr.admin.moderation`；案件與檢舉的 RPC 留給 11-8 一次改完，避免搬兩次。`frozenAuditPending` 只換名稱，筆數不得增加。文案目錄的鍵跟著 package 改名，文字不變。賣家看自己的處分、申覆與詢問留在 `hawkr.seller`。
    - 驗收：admin 型別檢查、測試與後台權限宣告測試綠；RPC 數量前後相同；`auditPending` 筆數不增加。
  - [x] **11-8. 兩套檢舉與案件合成一套**（牽動 moderation、api、httpapi、website、admin、ios、notification、reviewqueue；被擋於 11-6、11-7；D19、D21 已決，細則見 ADR `docs/adr/2026-12-27-unified-moderation-case-rules.md`；開工時拆成「後端資料與規則」「買家與店家入口」「後台」三段，各自可驗收）
    - 範圍：（改）`store_cases`、`store_reports` 併入 `cases`、`reports`；檢舉一個入口；通報商品時把沒有驗證的 `product_id` 文字改成真正的商品對象，送出時由 `catalog` 凍結內容。（刪）`finding_reports` 與 `finding_moderation_reports` 合成一張。（修）買家刪除時，店家檢舉的說明目前沒有清除路徑，合併後走同一套清除。
    - 分段：11-8a（`catalog` 的檢舉凍結介面）之後依 [實作設計](2026-12-23-architecture-review-fixes/unified-moderation-design.md) 的 S1 到 S11 做，資料模型、契約、鎖順序、每段的範圍與驗收都在那一份；它取代原本的 11-8b、11-8b2、11-8c、11-8d、11-8e。後台版面 Will 已同意（2026-12-27），網站的處分與申覆頁動工前先給 Will 看版面。買家處分的規則見 ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md`。留下的後台寫入 RPC 都要寫稽核。
    - 申覆期限：店家的警告、停權、下架改成 184 天（Will 2026-12-27），是步驟 11「申覆次數與期限不動」的例外。
    - 驗收：D19、D21 與買家處分 ADR 的每條規則各一個測試；食安檢舉不論從商品或店家入口進來都用 4 小時期限；兩套舊 RPC 與舊表在 `rg` 為零。
  - [x] **11-9. `preservation` 成為一般模組**（使用它的有 17 個模組；被擋於：無）。分兩段：
    - 11-9a 先在 platform 內改介面：保留登記只存資料並回答「哪些對象被保留」；`NewGate`、`NewBuyerGate`、`NewStoreGate`、`Place` 收的函式改成收資料。`Policy` 與 `Drain`（清除迴圈）留在 platform、移到 `internal/platform/retention`，不拆給各模組自己串：迴圈只該有一份，而且 `internal/arch/retention_jobs_test.go` 靠 `preservation.Policy` 確認每個清除工作都查過依法保留，漏查會刪掉不可復原的資料。守門在同一次變更改認 `retention.Policy`，mutation：拿掉一個清除工作的 `Policy`，守門要失敗。`evidence` 的清掃迴圈同樣改成不收 `preservation`，留在 platform 當純函式庫，不併入模組（取代 `module-map.csv` 的「併入」：它會呼叫擁有者與 `media`，併入後 `preservation` 就不是最底層）。
    - 11-9b 搬到 `internal/modules/preservation`，17 條依賴進依賴表。鎖順序測試寫明規則：它只寫自己的 hold 列、不依賴任何模組，所以是「被依賴卻最後上鎖」的唯一例外，由測試檢查這兩個條件，不是豁免。
    - 停止條件：11-9a 做完後仍需要超過 5 筆具名的函式例外，代表它的用法就是平台函式庫，停下來把「要不要成為模組」交給 Will（會推翻 D1 的這一項）。
  - [x] **11-10. 收尾**：模組規格與 runbook 殘留的舊用詞（檢舉寫成「通報」、解除請求寫成「補正」）照用語表改；鎖順序檢查器補上 `INSERT … ON CONFLICT DO NOTHING` 的等待（現在不計，S8 因此刪掉一個測不到的 mutant），先量全 repo 會多出多少違規再決定怎麼修；新 ADR 整併取代四份舊 ADR 的歸屬段落，並寫明取代 ADR 2026-10-29 的 A7-D14（同案同檢舉人去重）、A7-D15（停權入口）、A7-D20（檢舉不存結果）與「同一帳號未解除的紀錄最多一筆」、ADR 2026-12-14 的比對工作歸屬，以及買家限制改存 `buyer`（ADR 2026-12-24 寫的是 `seller`）；`docs/modules/`、各模組 `AGENTS.md`、`CARRYOVER.md`、`module-map.csv`（補 2 張表、更正過期行號）；完成時的獨立設計審查。
  - [x] **11-11. 隱藏買家內容改成內容下架**（ADR `docs/adr/2026-12-28-buyer-content-hides-are-content-takedowns.md`，Will 2026-12-28 同意；牽動 moderation、social、review、im、reviewqueue、httpapi、admin、website；被擋於 11-10 的程式修正；排在 11-9 之前）
    - 範圍：（改）`content_takedowns` 接受買家內容，`review` 分開記評價本文與商家回覆；`moderation` 的隱藏改寫成 `CONTENT_TAKEDOWN` 處分，`violations.origin_measure_id` 與 `measure_requests.measure_id` 改成必填。（刪）`social.hides`、`review.hides`、`im.hides` 與 `Hide`、`Restore`、`HiddenContentsByHideIDs`；`violations.hide_owner_kind`、`hide_id`；`measure_requests.hide_violation_id`；`RevokeHide`、`CaseHideAction`、`can_revoke_hide`；待辦的 `HIDE_APPEAL`；保存期限、檢視與申覆裡為隱藏另寫的分支。
    - 不能動：內容對作者、賣家與其他人的可見規則；評分與留言數；買家看到的用語；買家內容不進內容比對。
    - 驗收：上列刪除項在 `rg` 為零；隱藏、撤銷、申覆成立與不成立、刪帳號、保存期限各有測試走處分的同一條流程；同一則評價的本文與回覆可各自下架與恢復；mutation 清單 `mutation/arch-fixes-step11-11.json`。
  - 消費端：`rg -n "accountsuspension|contentkind|pub_content_takedowns|pub_lock_content_takedowns|pub_open_match_reviews" backend`；`rg -n "SellerReportAppService|ModerationAppService|ModerationAdminService|SellerGovernanceAdminService" api website/app website/lib website/features admin/src packages ios mutation`；`rg -ln 'platform/(contentmatch|preservation|evidence)' backend/internal mutation`
  - 驗收（整步）：開工與完成各跑一次獨立設計審查；各子步驟照「模組完成的定義」；步驟 7 的「`pub_*` 不得上鎖」檢查啟用且綠；內容類型代碼在 `seller` 為零（`rg`）；`ClosureSubscriptionExceptions` 已清空，`internal/platform` 不再有 `contentmatch`、`preservation`。
- [x] **11b. 重複違規內容分級處理**（被擋於：無；步驟 11 與 D11 皆已完成；ADR `docs/adr/2026-12-29-hold-high-confidence-reposts-at-save.md`）
  - 範圍：（改）`contentmatch` 收下 `catalog`、`social` 各自的比對（`internal/evidence/matched.go`）與分級，成為單一比對入口，只回報命中；`catalog`、`social` 在內容寫入的交易內同步詢問，高信心時存檔成功但扣住不公開，再由現有的背景工作自動下架並開待審；背景工作沒有處分時要解除扣住；低信心照常公開並開待審，待審不再隱藏內容；（新）管理員判定的下架新增違規樣本時，回掃同一賣家與關聯帳號的既有內容，只比對新樣本，命中一律送人工、不自動下架；（新）`contentmatch` 記下待審放行，內容與來源都沒變就不再命中；（刪）`pending_match_reviews` 與 `CONTENT_MATCH_REVIEW_PENDING`，待審不再擋上架。沿用現有賣家文案；發現需要新文案時先給 Will 看。
  - 驗收：高信心、低信心、沒命中、回掃各一個 integration 測試；高信心的內容從存檔起就讀不到，放行後恢復；來源撤銷時扣住會解除；CI 以獨立步驟（不開 `-race`）在同一台機器交錯量有、沒有 500 筆樣本的存檔（商品 29 張圖、貼文 2200 字），95 百分位的增加不超過 50 毫秒，超過就停下交 Will。已有待審的內容存檔後高信心命中，仍會下架；放行後原樣重新上架不再命中，改了圖片或標題就會。mutation：把高信心改成低信心的處理、拿掉扣住、拿掉解除扣住、回掃改成自動下架、拿掉放行紀錄，各要失敗。
  - 需要人做的事：上線前以真實圖片量高信心的誤判率，偏高就關掉當下阻擋。
- [x] **11c. 違規樣本由管理員選定**（被擋於：無；ADR `docs/adr/2026-12-29-curated-violation-samples.md`；後台畫面 Will 2026-12-29 同意）
  - [x] **11c-1. 後台看得到證據圖片**：（新）讀取內容快照圖片的後台路由，沿用檢舉附件的授權與讀取紀錄；（改）案件頁、處分頁以縮圖取代圖片編號；待審頁並列這件內容與命中樣本所在內容的圖；快照的圖片欄位改成帶原圖編號與網址的訊息，不留只有編號的欄位；商品快照走一般讀取，刪掉 `OWNER_HELD`（現在賣家的處分頁把商品誤顯示成快照已清除）；讀圖路由用自己的限流層級，不佔後台 RPC 的額度。紀錄記的是「圖片被載入」，縮圖用原圖顯示。驗收：剛凍結、還在複製的圖片不當成檔案遺失；沒有權限讀不到；每次讀取有紀錄；快照以外的圖片編號被拒絕。
  - [x] **11c-2. 選圖**：（改）直接下架、案件裁決、確認待審三條路徑帶選圖或「沒有違規圖片」，以及看到的內容版本；建立與確認共用一個「從快照登記指定圖片」的方法；選擇納入請求雜湊；自動下架不登記；已有下架的案件拒收選圖。驗收：沒選就拒絕；沒選的圖不會命中；版本不同被拒絕；重送同鍵但選圖不同被拒絕；重開後再確認以新選擇為準；放行後新增的樣本會命中。mutation：登記全部圖片、自動下架也登記、拿掉版本檢查，各要失敗。
    - 開工設計審查補充（2026-12-29）：放行紀錄直接記下放行當時看得到的樣本 ID，不用序號界線（2026-12-29 實作時改定：關聯帳號的樣本先取號、後 commit 時，序號界線會把放行時還不存在的樣本一起蓋掉），否則較早的放行會蓋住之後新選的圖（驗收含同一根來源與這個並行順序）；樣本記快照編號與原圖編號，命中事件記這件內容命中的原圖編號；選擇以原圖編號記錄，由伺服器對到快照；「看到的內容版本」在案件與待審用快照編號，在直接下架用內容識別（只含文字與圖片，改狀態不算變）。
  - [x] **11c-3. 判錯原因與停用樣本**（ADR `docs/adr/2026-12-29-wrong-samples-are-disabled-with-memory.md`）：（新）三個解除入口必填原因；樣本可停用與重新啟用，不刪除；存「這張圖沒有問題」的判定，選圖時提示；受影響內容的重新比對，共用 `moderation.screen_content` 的比對、鎖序與凍結，處置另寫（該工作只新增處分或解除扣住，已下架的直接略過，不會撤銷）；判錯原因、停用的樣本與操作者存成不可變紀錄，後台能算出「樣本錯了」與「沒有違規圖片」的比例；（改）11c-2 已加的「鎖內重讀樣本是否存在」擴大到已停用的樣本；已確認而且只靠被停用的圖成立的重開待審。驗收：同時命中另一張違規圖的商品，停用樣本後仍不公開；同一張圖在兩個處分下都停用；已確認的重開待審而不自動撤銷，還有其他選定圖片的不動；存檔與停用並行時不會用已停用的樣本下架；重新比對不會升級成自動下架；來源處分撤銷後判定還在，再選到相近的圖會提示；重新啟用後回掃一律送人工。mutation：跳過重新比對、只停用一筆、拿掉重讀樣本、重新比對改成自動下架，各要失敗。
    - 重新比對的處置：無人確認的自動下架與只有待審的，沒有其他命中就撤銷或作廢，仍有命中就換成新的命中；已確認的重開待審；已被人處理的不動。
  - 消費端：`rg -n 'registerFingerprints|registerSnapshot|contentmatch\.Register' backend/internal/modules`；`rg -n 'ContentTakedownInput|CaseTakedownSpec|ResolveMatchReviewRequest|DecideAppealRequest|RevokeMeasureRequest' api/hawkr/admin`；`rg -n 'createMeasure|resolveMatchReview|decideCase|decideAppeal|revokeMeasure|secureAssetId' admin/src`
- [x] **11d. 買家看得到才通知**（被擋於：無；ADR 同 11c）
  - 範圍（ADR `docs/adr/2026-12-30-notices-follow-current-visibility.md`）：（新）`social.posts.followers_notified_at`，每分鐘找出買家看得到、發布未滿 7 天、還沒通知的貼文並發 `PostVisible`；`notification` 改訂閱它，`PostPublished` 只留給稽核；（改）`catalog.restock_run` 每次先從訂閱與現況排入到貨通知，涵蓋解除扣住、解除下架與店家恢復；（刪）`StockIncreased`、`ProductActivated`、`restock_queue.seq`。
  - 驗收：扣住的貼文放行後才通知，而且只有一次；店家不可公開時不通知，恢復後補上；超過 7 天不通知；看不到的期間補貨，解除扣住、解除下架、店家恢復後各通知一次。mutation：拿掉可見條件、已通知的檢查、7 天上限、可買條件、排入這一步、失敗列每輪重設，各要失敗。
- [x] **12. 鎖分級與鎖順序重排**（被擋於：步驟 9、11、11d）
  - 範圍：依步驟 6 的呼叫點分類：非金錢、非法律義務的呼叫點拿掉同步鎖，改成寫入時檢查加 `StoreRetired`／`BuyerDeleted` 訂閱者清理，讀取以擁有者發布的介面過濾；`internal/platform/lockorder` 依新的模組地圖重排一次；（新）arch 測試：公開的鎖方法只能被清單內的流程呼叫。
  - 消費端：`module-map.csv` 的 `lock` 列；`rg -n "LockAccount|LockActive|LockNotClosed|LockNotRetired|LockOpen|LockForDeletion|LockProduct|LockStore" backend/internal/modules`
  - 驗收：每個拿掉鎖的呼叫點有一個測試：父列退場後才提交的子列不會被看到，或被清掉。鎖順序測試與執行期追蹤綠。mutation：拿掉其中一個退場清理要失敗。
  - 停止條件：某個呼叫點拿掉鎖後會留下看得到的殘留列而且清不掉，該點保留鎖並記進清單。
  - 每個呼叫點拿掉鎖之前先答三件事，寫進該子步驟的 brief：讀取是否已濾掉退場的一方；晚寫入的列由哪個定期工作清、多久一次；鎖除了檢查狀態還有沒有替別的寫入排隊。三件都有答案才拿掉。買家鎖另和「建立買家限制」互斥：拿掉後，與限制同時送出的最後一筆會成立，接受（等同早幾毫秒送出）。`procurement` 賣家側的店家鎖同樣和店家停權、關閉互斥：拿掉後，能力檢查通過、與停權同時送出的最後一筆回價、撤回或婉拒會成立，接受（同一個理由；接受報價時 `LockOpen` 仍擋，不會成交）。
  - 開工設計審查（2026-12-30）更正 `module-map.csv` 的 `lock` 快照：`cart`、`catalog` 的補掃早已存在；`crm` 標籤靠既有的 advisory lock 排隊，不需要新機制；`notification` 補掃已不上鎖；`procurement` 退場店家的回價本來就保留、接受時會擋，不新增 `StoreRetired` 訂閱；`review` 評分重算由佇列按商品排隊，直接刪 `catalog.LockProduct`，不搬進 `catalog`（會多一條反向呼叫）。
  - 子步驟（各自一次派工、審查與 CI；一個最多 5 個模組；每步同步模組規格、`AGENTS.md` 與守門測試）：
    - [x] 12-1 讀取過濾與補掃都已具備，直接拿掉：`review`（送出評價、評分重算）、`crm`、`im`、`assistant`、`cart`。
    - [x] 12-2 `catalog` 建立商品、`notification` 收件人與偏好、`imageai` 刪除額度、`procurement` 賣家側回價與結帳預覽改成不上鎖的讀取。
    - [x] 12-3 `procurement` 買家側改成讀取時判斷後拿掉鎖（D23）；`social` 買家寫入、`notification` 裝置 token、`imageai` 用量與額度保留鎖，在 12-4b 列名。
    - [x] 12-4a 清除與登記依法保留共用一把鎖（D24）：`preservation` 取鎖、`lockorder` 追蹤認得這把鎖、拿掉 12-2 在 `notification` 補的帳號鎖。可和 12-3 平行。
    - [x] 12-4b（被擋於：12-3、12-4a）公開的狀態檢查鎖由 arch 測試列名呼叫者與理由（含 `coupon` 領券與發放、`moderation` 買家處分、`seller` 開店）；`coupon.Quote` 只讀卻對活動列上共享鎖，結帳試算改成不上鎖；重量單一交易鎖到幾個模組。`lockorder` 的模組順序只在找到具體倒置時才改：它必須列出依賴表的每個模組，不會因此縮短。
- [x] **13. 買家端 RPC 的擁有權宣告**（被擋於：無；可和 16 平行）
  - 現況（2026-12-31，讀程式與 proto 統計）：顧客端（`*PublicService`、`*AppService`）28 個 service、280 支 RPC。中央有三張表（`effects.go` 讀寫性質、`buyer_restrictions.go` 受限買家、`viewer.go` 公開讀取是否因人而異），沒有一張寫「誰的資源」。賣家能力另由各套件的 `declaration.go` 宣告。「呼叫者是誰」由各 handler 套件自己的函式解析（約 15 種），宣告不約束它。
  - 業界對照：GitLab 每個 REST endpoint 宣告權限與資源邊界，公開的要從固定清單選跳過理由，由 `gitlab:permissions:validate` 檢查；endpoint 內仍以 `authorize!` 檢查物件；共用測試要求允許的案例真的成功（<https://docs.gitlab.com/development/permissions/granular_access/rest_api_implementation_guide/>）。本步驟採同樣的分工。
  - 做法：
    - 宣告：三張中央表合成一張 `customerProcedures`，一支 RPC 一列，加上兩項：
      - 可用身分：帳號、session、買家、店家的集合，店家另分「必須有」與「可以沒有」；代行專用的方法（`RevealRecipientContact`）另標。公開的方法分開標「可讀登入者」與「回應因人而異」，後者成立時前者必須成立。
      - 請求欄位清單：每個識別欄位一筆，寫資源種類、和呼叫者的關係（擁有、參與、有往來、公開參照等固定清單）、拒絕的樣子（`not_found`、`permission_denied`、依資源狀態、憑證無效、靜默略過、引用無效、結帳的券無法使用）。設計上會轉移擁有權的（`RegisterDeviceToken`）是固定理由之一。範圍由清單推得，不另寫。
      - 缺列或矛盾時單體不能啟動；Connect 路徑查無宣告一律拒絕。proto 標了 `NO_SIDE_EFFECTS` 的必須宣告成讀取。
    - 解析：`internal/httpapi/rpc` 新增一個呼叫者解析器，取代各套件的函式與 `CurrentBuyerID` 介面。interceptor 只把該 RPC 的宣告放進 ctx；handler 向解析器要帳號、買家或店家，要了宣告以外的身分回內部錯誤；店家能力由解析器從該套件的能力宣告讀，handler 不傳（`ordering`、`delegation`、`imageai` 現在寫死或沒有表的，補上宣告）。宣告了能力的 RPC，中央表必須含店家，啟動時比對。解析時機、錯誤順序與「沒有店」時各套件的錯誤不變。串流的定期重驗用同一個解析器，以重新認證後的帳號解析。依請求欄位（`notification` 的 `audience`）或依資源（`chat`、`social`、檢舉）決定身分的 RPC，宣告多個可用身分，由 handler 決定要哪一個。
    - 執行的分工：可用身分由解析器執行；擁有權仍由模組帶擁有者條件的查詢執行，宣告決定的是必須有哪些拒絕案例。`SellerAppService` 照 ADR 決策 1 保留自己的 interceptor，handler 只從 ctx 取店家；13-2b 只改它豁免能力的方法。
    - 識別欄位：檢查器從 descriptor 列出請求（含巢狀訊息）裡名為 `id`、`ids`、`token` 或以 `_id`、`_ids`、`_no`、`_nos`、`_token`、`_tokens`、`_handle` 結尾的欄位，以及 key 是字串的 map；沒有歸類就啟動失敗。只豁免分頁欄位，以及名為 `request_id`、`client_request_id` 且標了 `UUID4` 格式的冪等鍵（採購買家端 15 支的 `request_id` 是採購需求的 ID，沒有這個格式）。`OUTPUT_ONLY` 欄位不列，但 Update 主體用來定位的 ID 要列；`UpdateMyShippingProfile`、`UpdateMyShippingOption` 的主體 ID 改標 `IDENTIFIER`（規範既有慣例，不改線上格式）。
    - 檔案路由（`/api/files/*`）的顧客端路由用同一個宣告型別，掛在 `fileRoute` 上由 `assemble` 檢查；讀寫性質照舊由 HTTP 方法決定。
  - 不採的做法：由 interceptor 依宣告解析店家並檢查能力。ADR `docs/adr/2026-12-06-seller-suspension-and-business-identity-consolidated.md` 決策 1 規定共用 service 不掛 interceptor、由模組以 `seller.Authorize` 檢查；而且有些 RPC 的身分要看請求或資源才知道。
  - 沿用盤點：

    | 機制 | 從零設計會怎麼做 | 決定 |
    |---|---|---|
    | 各套件的賣家能力宣告與模組的 `seller.Authorize` | 入口宣告、擁有者執行 | 沿用（ADR 決策 1）；比對測試保留 |
    | 三張中央表 | 一支 RPC 一列 | 合併 |
    | 代行宣告與稽核（`httpdelegation`） | 同現況：獨立的主體與解析 | 沿用；代行的呼叫不經解析器 |
    | 每帳號額度（`SubmitKYC`、`LookupBusinessRegistration`、檢舉的 `countReport`）、`procedureTiers` | 限流和授權分開 | 沿用，不進新表 |
    | `AudienceOf`、`adminauth` | 後台與顧客的授權模型不同 | 沿用 |
    | 擁有權在模組查詢內判斷 | 同現況，避免先查後動 | 沿用，補拒絕測試 |
    | 以欄位名找識別欄位 | 在 proto 標資源種類 | 用欄位名：標註也會漏寫，要發現漏寫還是得靠欄位名，所以標註省不掉這個檢查。重新評估：第二個用途（例如產生文件或 client 型別）需要資源種類時，改在 proto 標註 |
  - 子步驟（13-2 各組目錄不重疊，可平行）：
    - 13-1：合併成 `customerProcedures`、280 列的身分與欄位清單、識別欄位檢查、解析器與放宣告的 interceptor、檔案路由。完成後在這裡寫下需要拒絕案例的支數與欄位數。
    - 13-2：handler 改用解析器並刪除自己的。a `buyer`、`cart`、`payment`、`assistant`、`buyerprocurement`、`identity`；b `catalog`、`crm`、`coupon`、`sellerprocurement`、`imageai`、`delegation`、`seller`、`media`；c `ordering`、`chat`、`review`、`social`、`moderation`、`notification`。
    - 13-3：拒絕測試，照 13-2 的 a、b、c 分三批。integration 測試以真實模組與完整 handler 跑，單位是「RPC＋欄位」：乙帶甲的 ID 呼叫，再帶一個不存在的 ID 呼叫，依宣告的拒絕樣子斷言。`not_found`、憑證無效、靜默略過：兩個回應完全相同（`docs/conventions/api-design-guidelines-connect.md`）；`permission_denied`：照該碼；依資源狀態：公開與不公開的狀態各一案。每案都斷言甲的資料沒變、回應不含甲的資料，最後甲用同一個請求呼叫要成功；handler 要了宣告以外的身分時，解析器會拒絕，這一步就變紅（代行專用的方法由代行 session 做成功案例）。宣告多寫了沒用到的身分不會放行任何人，不另外檢查。案例名單放在不帶 integration tag 的測試檔，由單元測試和宣告表比對，多或少都失敗。
      - 需要拒絕案例的是關係為擁有、參與、有往來、憑證的欄位（206 個，名單在 `backend/internal/httpapi/refusal/roster_test.go`），公開參照不寫。
      - 修正可分辨的回應：清單由拒絕測試產生，不靠讀程式。13-1 讀程式已知的有 `AddCartItem`、`ClaimCoupon`（草稿活動與指定名單外回 `not_found`；會員限定維持 `COUPON_NOT_ELIGIBLE`；已持有券的人重領仍回原券）、`ListSpendingRecords`、`ReplyReview`、`CreateComment` 與 `CreateForumEntry` 的上層留言、`ListReplies`、留言與討論區的修改、刪除、收回讚，以及 `CompleteUpload`、`GetUpload` 的憑證錯誤碼。`cart`、`coupon`、`review`、消費紀錄是單點修正。
      - `social` 改成依動作取列：「可讀」「作者可改」「作者或店家可刪」各一個取列函式，條件與上鎖包在一起，取不到就是 `not_found`。只憑 ID 的 `GetComment`、`LockComment`、`GetForumEntry`、`LockForumEntry` 由 arch 測試限制呼叫者（同 `internal/arch/restricted_calls.go` 的做法）。先寫允許案例的測試：作者重複刪除自己的留言仍成功；店家可刪自己貼文下已下架的留言；作者編輯已下架的留言仍回 `failed_precondition`。收回讚只刪自己的讚，留言不存在、看不到、沒按過讚都回同樣的成功。
    - 13-4：店家只能發訊給有往來的買家，見 ADR `docs/adr/2026-12-31-store-messages-need-a-prior-relationship.md`；和 13-2、13-3 互不相依。
    - 13-5：完成前設計審查的修正，不改對外契約。
      - 賣家能力的宣告共用一個型別，寫明能力、在進入點或模組檢查、或豁免理由；含店家身分的 RPC 與檔案路由缺宣告就不能啟動，解析器遇到沒有宣告的也拒絕。每個 service 一張表不變。
      - 每種拒絕樣子都有可斷言的錯誤碼：引用無效的欄位歸回引用無效，版本前提另立一種；「依資源狀態」只留給公開時 `permission_denied`、不公開時 `not_found` 的資源，框架要求兩種狀態都有。
      - `SendMessageToBuyer` 的買家改成有往來才行，並有拒絕案例；`store_code` 等命名納入識別欄位檢查，像識別碼卻不是的明列。
      - 刪掉沒有使用者的資源種類與代行專用標記（取代 13-1 欄位宣告裡的「資源種類」）；檔案路由的宣告改成靜態表。
      - 沿用：`CrmAppService` 九支請求帶 `store_id`，不是自己的店回 `permission_denied`。店家其實由帳號就能決定，但店家 ID 是公開的，不違反規範；拿掉欄位是契約變更。重新評估：下一次改 `CrmAppService` 的契約時。
  - 消費端：`rg -n "rpc\.RequireAccount|rpc\.AccountBuyerID|CurrentBuyerID|rpc\.PrincipalFrom" backend/internal/httpapi -g '!gen/**'`；`rg -n "customerEffects|buyerRestrictionRules|publicViewerDependent" backend/internal`
  - 不能動：對外契約（proto、錯誤碼與 reason、錯誤順序）、每支現行要求的賣家能力、代行的稽核。拒絕測試若發現現行回應違反錯誤碼規範，照規範修，逐項列在進度表。
  - 驗收：拿掉一支 RPC 的宣告 → 啟動檢查的測試失敗；識別欄位沒歸類 → 失敗；handler 要了宣告以外的身分 → 失敗；新增「擁有某資源」的宣告而沒有拒絕案例 → 比對測試失敗；拿掉一個模組查詢的擁有者條件 → 拒絕測試失敗（都寫成 mutation）。arch 測試限定 `CurrentBuyerID`、`CurrentStore`、`ActingStore`、`RequireAccount`、`PrincipalFrom` 在 `backend/internal/httpapi` 的呼叫位置：解析器、`adminauth`、限流、代行、web 登入、`SellerAppService` 的 interceptor，以及查別人帳號而不是呼叫者的 `identity/admin.go`。
- [x] **14. 階段 C 寫成自己的計畫**（被擋於：步驟 9、11、11b、12；B8 步驟 11-3 刪掉 website 5 個、admin 3 個舊 REST 呼叫點）
  - 範圍：上層計畫的階段 C 是一串清單，沒有逐項驗收，而且它的驗收句「repo 裡不再有 `.proto`」和對外契約用 proto 相反（原意是內部 gRPC 的 proto）。這一步不執行階段 C，而是把它寫成一份獨立的階段計畫：刪 `internal/legacy`、gateway、`pkg/`、OpenAPI 清單與兩個 gateway 檢查、特性測試 workflow、搬遷清單檢查、`backend/monitoring/` 的公司時期設定（先處理步驟 3 列的四個引用）；IDENTITY 換 uuid；migration baseline；`v1alpha1` 改 `v1`。順序固定：本計畫步驟 9–12 之後（每張表只在最終位置改一次）→ 刪 legacy → 換 uuid → baseline → 改名。（改）上層計畫階段 C 的驗收句。
  - 驗收：新計畫檔存在、通過一輪獨立審查、每一項有可執行的驗收；上層計畫的驗收句已更正。
  - 結果：計畫 `2027-01-01-legacy-removal`（2027-01-02 執行完並刪除，結果寫在上層計畫的階段 C）。順序改成先壓 baseline 再換 uuid（Will 同意）。
- [ ] **15. 部署產物**（被擋於：步驟 3、4、步驟 14 產出的階段 C 計畫執行完（2027-01-02 完成）；映像基底與反向代理的選擇要 Will 同意）
  - 範圍：（新）單體的 Dockerfile（arm64，一個映像，`migrate`、`serve`、`worker` 三個進入點）；（新）compose：Postgres 自架在同一台、`migrate` 是一次性服務、`serve` 與 `worker` 等它成功才起、反向代理在前、容器資源上限；`CLIENT_IP_HEADER` 依反向代理設為必填；（新）CI 建映像並推到映像倉庫、手動觸發的部署 workflow；（新）Postgres 每日異地備份與還原程序文件。新 ADR 補上 2026-11-01 留下的「部署方式與資源上限」。
  - 驗收：CI 的映像建置 job 綠；CI 內以 compose 啟動後 `/readyz` 回 200；還原演練在第一次部署前、於 `oci-a1` 上做一次：從異地備份還原到空的資料庫，`hawkr migrate` 回報無待套用、抽查三張表的列數與備份時一致，結果記在還原程序文件（需要人做）。
  - 需要人做的事：映像倉庫與部署金鑰、備份的異地儲存位置、網域。
- [x] **16. 守門減量：先量再砍**（被擋於：無）
  - 範圍：對每個 workflow 與 arch 測試記三件事：防的是哪一種失敗、過去三個月有沒有因真缺陷變紅（從 CI 紀錄統計）、跑一次多久。產出附件 `gates.csv`。三個月沒紅過而且防的是慣例的，列成建議清單交 Will；手寫 mutation 清單只要求金流、授權、鎖與不變量的步驟，其餘不再要求（改 `mutation/README.md`）。「不寫註解」與 commit 訊息格式是 Will 訂的規則，不列入。
  - 驗收：`gates.csv` 每個 workflow 與每個 arch 測試各一列、三欄不空。
- [ ] **17. 收尾**：`findings.md` 逐項核對；`module-map.csv` 逐列對照搬完的程式（`check-module-map.py` 只適用步驟 6 的快照，表搬走後會失敗）；獨立設計審查；決定都在 ADR；現行行為併入 `backend/docs/modules/` 與單體開發規範；模組 `CARRYOVER.md` 的沿用盤點更新；延後項附觸發條件搬到上層計畫階段 C；需要人做的事列給 Will；刪除本計畫與附件。驗收：兩份附件無空格；`docs/adr/index.md` 有本計畫每個已決定的題目；沒有反向依賴的例外、`preservation` 與 `contentmatch` 的例外清單是空的。

## 決定

- **D1 修到什麼程度**（已決 2026-12-23，Will）：照業界從零設計的做法治本，不採登記式的折衷。10 條反向呼叫 6 條消除、3 條留在只能變短的允許清單、1 條補登記；`seller` 拆開，治理、處分與 `moderation` 合成頂層的信任與安全模組，下架狀態歸內容擁有者；鎖依後果分級；`contentmatch`、`preservation` 成為一般模組；退款與關閉付款不得只存在 job（機制見 D6）；買家端補擁有權宣告。ADR：`docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`。
- **D2 Postgres 放哪**（已決 2026-12-23，Will）：自架在 `oci-a1`。附帶義務：每日異地備份與一次還原演練（步驟 15）。
- **D3 死結與序列化失敗**（已決 2026-12-23，Will）：最外層交易自動重試（步驟 5）。前提是交易閉包沒有資料庫以外的副作用，由步驟 5 的盤點與 arch 測試守住。
- **D6 退款與關閉付款由誰保存指令**（已決 2026-12-23，Will：選項 A。原先同意的是選項 B，審查發現它和鎖順序衝突後重新拍板）
  - A：`ordering` 已提交的業務列就是指令，`ordering` 的完成程序把「該送而 payment 沒有退款列」的補送到完成；payment 在送到金流商之前擋下的不落列、回錯誤，由補送重試到原因排除（Will 2026-12-24 改，原本是落成 `FAILED` 的退款列；依據 `backend/docs/plans/2026-12-23-architecture-review-fixes/refused-refund-brief.md`）。和撥款同一個模式；不動鎖順序；維持 2026-12-16 的決定（job 列當 outbox、不建請求表、ordering 不存 payment 狀態副本），補上它缺的那一塊：job 遺失後的補送。Stripe 工程師 Brandur 描述的 completer 是這個形狀（<https://brandur.org/idempotency-keys>）。失效條件：某種退款來源在已提交的列上推導不出金額。（採用）
  - B：在 `ordering` 的業務交易裡建立 payment 的退款列。指令從一開始就在 payment。失效條件（已成立）：payment 在鎖順序排在 ordering 之前，五個入口都要改成先鎖 payment 的列再鎖自己的列，還要新增一個跨模組的鎖方法，正是 D1 要減少的東西；`CreateRefund` 現在明文拒絕在交易內被呼叫。
  - C：`ordering` 新增一張退款請求表（明確的指令列），完成程序讀它。比 A 多一張表與一份要和業務列保持一致的狀態；A 推導不出金額時才需要。
- **D4 模組地圖的細節**（已決 2026-12-24，Will：第二版簡報六項全部採用，第六項是 D7）：審查合成一個 `moderation`、關閉改成先停止接單、限制與保留每個來源一列、重複違規內容分級處理、API 依使用者分 package。ADR：`docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md`。
- **D7 金流商確定拒絕的退款怎麼收尾**（已決 2026-12-24，Will）：義務和嘗試分開，結案前扣住這筆金額，重新退款這次一起做。ADR：`docs/adr/2026-12-24-refund-obligation-separate-from-attempts.md`。
- **D8 款項要不要擋關店**（已決 2026-12-24，Will：A）：Will 原先同意的是「訂單、售後、退款、撥款都走完才關」，審查發現款項可能永遠停住（收款帳戶停用、金流商永久拒絕）。
  - A：款項不擋關店，改成擋「清除收款帳戶」。店家關得掉，款項在 `payment` 繼續處理。（採用）
  - B：照原案，另設期限後轉人工。店家與刪帳號會多等一段沒有意義的時間。
- **D9 買家已由銀行爭議拿回錢的退款**（已決 2026-12-24，Will：A）：
  - A：結案，賣家這筆仍扣住。（採用；放款會讓平台付兩次）
  - B：等 B8 步驟 11g 做完再開放，期間停在待處理。
- **D10 終止時哪些情況預設取消未出貨訂單**（已決 2026-12-24，Will）：管理員每次可改，只決定預設值。預設取消：`FRAUD`、`FOOD_SAFETY_INCIDENT`、`PLATFORM_SECURITY`、`LICENSE_REVOKED`；`LINKED_ACCOUNT` 跟隨它所關聯的處分；其餘讓賣家出貨，逾期未出貨會自動取消。
- **D12 賣家怎麼看收入與未撥付的錢**（已決 2026-12-25，Will）：做一個所有店家狀態共用的收入頁與逐筆明細（步驟 6e），不在關店頁補一行總額；明細由單一函式記帳，頂部分處理中、待轉入、保留中、待收回，用入帳幣別。ADR：`docs/adr/2026-12-25-seller-earnings-single-posting-function.md`。
- **D13 主管機關來函要求保留帳號時，刪帳號後留哪些資料**（已決 2026-12-25，Will：A）：A 這個帳號的所有資料都留到保留全部解除（採用）；B 只留登入身分、訂單與聊天，要維護清單、新功能容易漏掉。只影響被來函指名的帳號，以及和它共有的訂單、對話、評價（雙方任一方被保留就不清）；使用者自己刪改的資料不另存舊版本。上線前由法律專業人員確認，並寫進隱私權政策。放行後才收到的來函，還沒清掉的資料照留；共有資料與到期清除不為同時發生的登記加鎖（這一點由 D24 取代）；session、角色與裝置 token 不算（Will 2026-12-25 照建議）。ADR：`docs/adr/2026-12-25-account-erasure-separate-from-deletion.md`。
- **D14 `payment` 要不要繼續向 `seller` 問店主信箱**（已決 2026-12-25，Will）：拿掉，改由 `payment` 用自己記下的帳號編號問 `identity`；保留的反向 port 從 3 條變 2 條。取代 D1 裡「3 條留在允許清單」的數字。ADR 修訂 3。
- **D15 依賴怎麼查**（已決 2026-12-26，Will；同日由 D17 取代）：每個模組一個組裝函式，讀它宣告的型別，不追蹤值的流向。取代「依賴表等於執行期的呼叫方向」：這對任意 Go 程式無法用靜態分析保證，追值的檢查兩輪審查各找到約 9 種繞法。不採 dig／fx（新增依賴，錯誤延到啟動時）與只查 import（16 組只存在於接線的依賴看不到）。ADR：`docs/adr/2026-12-26-module-dependencies-declared-by-assembly-functions.md`。
- **D16 事件訂閱算不算依賴**（已決 2026-12-26，Will）：算；`payment` 收關店事件改成 `seller` 直接呼叫。ADR：`docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`。
- **D17 依賴用具體型別，兩條反向依賴也消除**（已決 2026-12-26，Will）：取代 D15 的組裝函式與 D14 的「保留 2 條」。循環由 Go 編譯器拒絕，自寫檢查縮成型別允許清單。同日再定：該檢查只讀宣告的型別，不追型別內部（Will 要求照業界做法重構；先前做到 886 行）。
- **D18 瀏覽數怎麼算**（已決 2026-12-26，Will）：改成同一人每天同一件商品計一次，直接由去重列計數，不做彙總；儀表板加說明文字。ADR：`docs/adr/2026-12-26-product-views-daily-unique.md`。
- **D19 合併後案件以什麼為單位**（已決 2026-12-26，Will）：同一個對象同時一案，對象是內容、商品、店家或買家，自動開案，類別記在認定上。ADR：`docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`。
- **D20 買家限制擋什麼、存在哪裡**（已決 2026-12-26，Will）：擋所有以買家身分的寫入（下單、評價、留言、聊天）；既有訂單的收貨與售後、檢舉照常；每個來源一列，存在 `buyer`，後台可解除。同一份 ADR。
- **D21 合併後檢舉的規則**（已決 2026-12-26，Will）：結果由案件推導、可對單筆另標；再送算補充；一律凍結對象內容、另可附 5 個檔案；每天共用 20 筆；處分與結案同一個交易；期限取最早的一個。後台合併列表的版面另外取得同意。同一份 ADR。
- **D11 被擋下的內容怎麼覆核**（已決 2026-12-29，Will）：不回錯誤、不另存；存檔時同步比對，高信心扣住不公開並走現有的自動下架與人工覆核，低信心照常公開並送人工，新增樣本時回掃且一律送人工，放行過的內容原樣重新上架不再命中；延遲門檻 50 毫秒。ADR：`docs/adr/2026-12-29-hold-high-confidence-reposts-at-save.md`。
- **D12 違規樣本怎麼來、判錯怎麼修正、何時通知**（已決 2026-12-29，Will）：管理員選定違規圖片，自動下架不登記；判錯時選原因，樣本錯了就移除整張圖並重新比對；貼文第一次看得到才通知，限發布後 7 天。ADR：`docs/adr/2026-12-29-curated-violation-samples.md`。
- **D22 樣本判錯時「同一張圖」怎麼認、怎麼修正**（已決 2026-12-29，Will 要求照業界最佳做法治本）：與判定重貼同一個門檻（17）；停用而不刪除，並記住這張圖沒有問題；管理員看圖確認一次。ADR：`docs/adr/2026-12-29-wrong-samples-are-disabled-with-memory.md`。
- **D23 哪些狀態檢查可以拿掉鎖**（已決 2026-12-30，Will：照建議；ADR `docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md` D3）：標準從「是不是金錢或法律義務」改成「晚到的一列會不會被讀取濾掉，而且有人清」。這和 ADR `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` 的重新評估條件（殘留看得到又清不掉就恢復同步鎖）一致，ADR 只加修訂。PostgreSQL 外鍵對父列取的也是 `FOR KEY SHARE`；外鍵取代不了它，因為這裡檢查的是父列狀態。建議逐處決定：
  - `social` 買家寫入：保留。讚數與留言數是預先算好的，讀取過濾救不了；`inactive_authors` 複本正確的條件是「同交易訂閱加這把鎖」，由測試守住。
  - `imageai` 用量與額度：保留。
  - `notification` 裝置 token：保留（帳號 `FOR SHARE`），它也擋停權後註冊。
  - `procurement` 買家側：刪掉 `requester_deactivated_at` 複本，賣家端直接讀 `buyer.pub_closed_buyers()`，run 開始前再查一次買家狀態；完成後九個入口與送出都改成不上鎖。
  - 替代方案：四處全部保留（`procurement` 的複本留著，漏寫沒有人補）；四處全部拿掉（要多做三套清理，清理落後時刪帳買家的留言仍公開）。
- **D24 清除資料與登記依法保留怎樣互斥**（已決 2026-12-30，Will：照建議；ADR `docs/adr/2026-12-30-hold-registry-lock.md`）：ADR `docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md` 要求清除端先鎖店家或帳號列再讀保留，43 處清除有 35 處沒做（`2026-12-23-architecture-review-fixes/hold-gate-inventory.md`，讀程式推得，未做並行實驗；其中共有資料與到期清除是 D13 同意的例外，最初的簡報沒有寫出來，2026-12-30 更正後 Will 再次決定照建議，維持共用鎖並取代那個例外，保證的寫法一併改正，見 ADR 修訂）。鎖換到的是「登記成功之後不再有資料被刪」；清除先完成時兩種做法資料都已不在。這個強度是自選的，不是已知的法規要求；選它是因為清除是硬刪，沒有緩衝區。
  - 建議：互斥收進 `preservation`，全系統一把交易層級 advisory lock。`HeldParties` 先取共享、再以下一句讀保留；登記店家或帳號保留（`PlaceSubject`）與延長（`SetUntil`、`SetIndefinite`）取獨占，都在 commit 前執行。解除與縮短不取。不逐對象上鎖：同一交易會分次查不同對象，排序管不住死結，一批也可能要數百把。
  - 配套：`im.erase_party` 不必併交易（清證據的每一批在同一個交易重新確認快照與雙方的保留，`platform/evidence` 的 `batch`；先前那次確認只是提早略過）；`lockorder` 追蹤認得這把鎖；改寫 `preservation` 是「全域最後一鎖」的規則（清除端取鎖後還會鎖業務列）；拿掉 12-2 在 `notification` 補的兩處帳號鎖；延長快照保留也取獨占、清快照前讀保留取共享，不必先鎖快照列；寫新的 ADR。
  - 失效條件：清除批次太久會讓登記與後來的清除一起等，實作時先量批次時間，太久才改逐對象並規定一次取齊；清除端取共享鎖後去等登記端已鎖的列會死結，由 `db.InTx` 重試，要有並行測試。
  - 替代方案：照原 ADR 逐處補鎖（新的清除程式會再漏）；不鎖、接受極短空窗；先軟刪再硬刪（每張個資表多一個狀態，刪帳承諾期限變長）。
- **D5 守門要砍哪些**（已決 2027-01-01，Will；事實在 `gates.csv`）：刪 `backend-characterization`、`backend-sqlc-generated-diff` 兩個已沒有檢查對象的 workflow；刪已結案步驟的 mutation 清單 338 份（只在清單改動時跑，不是回歸防線，卻要跟著每次重構更新），留還沒結案的 `mutation/ios-6.json`，以後步驟結案時就刪；架構測試不刪（整包 31 秒）。

執行順序：6b → 6a → 6c → 6e → 7 → 9 → 11 → 11b → 11c → 11d → 12；6a 與 6b 等 B8 步驟 11a 進 `dev`；8、13、16 可以先做；步驟 3 已完成。

## 進度

狀態值：未開始／進行中／程式完成待驗收／完成。

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 退款與關閉付款不因 job 遺失而停住 | 完成 | 單元測試、lint（含 integration tag）0 issues、vet；`/code-review` 最後一輪 1 個發現、已修；CI（`e16e53859`）的 backend monolith（含 integration）與 mutation 通過，14 個新 mutant 皆 KILLED | 無 | `e16e53859` |
| 2 平台處理被丟棄的 job | 完成 | 單元測試、lint、vet；`/code-review` 0 個發現；CI（`0bfb4d777`）的 backend monolith 含 integration 與 mutation 通過，兩個新 mutant 皆 KILLED | 無 | `454b52f11` |
| 3 觀測以 OTLP 送出 | 未開始 | | | |
| 4 dev 模式開關 | 完成 | 單元測試、lint、vet；`/code-review` 0 個發現；CI（`f3801f43d`）的 backend monolith（含 integration）、backend characterization、mutation 通過，三個新 mutant 皆 KILLED | 無 | `f3801f43d` |
| 5 DB 逾時、連線池、死結重試 | 完成 | 單元測試、lint（含 integration tag）0 issues、vet；`/code-review`：5a 到 5c 一輪 1 個發現已修，5d 兩輪共 10 個發現（修 9、駁回 1）；CI（`a60bbf8b7`）的 backend monolith（含 integration）與 mutation 通過，62 個 mutant 皆 KILLED（5b、5c 的清單由手動觸發的 mutation run 51497490799 補跑） | 無 | `30eeb1224` 到 `a60bbf8b7` |
| 6 spike：目標模組地圖 | 完成 | `check-module-map.py` 通過，拿掉任一列或清空去向會失敗；鎖追蹤器單元測試、lint（含 integration tag）0 issues；量測用的 CI integration run 51501371597 通過；簡報獨立審查 | 無 | `788732778` |
| 6b 退款義務和嘗試分開 | 完成 | 6b-1：單元測試、lint（含 integration tag）0 issues、vet；`/code-review` 5 個發現皆已修；CI（`b1f72585e`）的 backend monolith（含 integration）與 mutation 通過，補跑的 mutation run 51536049641 皆 KILLED。6b-2：本機檢查全過；`/code-review` 4 個發現，3 個已修、1 個由 Will 決定不補；CI 的 backend monolith（含 integration，`294859573`）、admin、website（含 e2e）與 mutation（run 51556735844）通過。設計審查：10 個發現（blocking 0），9 個排進 6b-3，1 個由 Will 決定後也排進 6b-3。6b-3：本機檢查全過；`/code-review` 0 個發現；CI 的 backend monolith（含 integration）與 mutation（`bcbd43fc9`，加手動補跑的 run 51576149355）、admin、website（含 e2e，`6d66789a7`）通過 | 6b-2 的 iOS CI：GitHub 兩次都沒分配到機器，Will 同意不等（只改生成檔）；6b-3 的 iOS CI 同樣不列驗收條件 | `1e45fcade` 到 `bcbd43fc9` |
| 6a 先停止接單、了結後才關 | 完成 | 本機檢查全過；完成時 `/code-review` 2 個發現皆已修；設計審查兩輪：第 1 輪 12 個發現（blocking 1）全修，第 2 輪 8 個（blocking 0），7 個已修、1 個由 Will 決定另成步驟 6e（已關閉店家的賣家看不到未撥付金額）；CI（`e83353565`）的 backend monolith（含 integration）、website（含 e2e）、admin 通過；mutation：`4317fb80c` 的 run 51611813715 跑全部改到的清單，當中存活、編譯失敗或沒驗到的由 run 51618081801 補跑，64 個皆 KILLED | iOS CI 不列驗收條件（只改生成檔） | `db2074f79` 到 `e83353565` |
| 6c 限制與保留每個來源一列 | 完成 | 本機檢查全過；每一段各一輪 `/code-review`，發現皆已修；設計審查：開工時兩輪，完成時兩輪：第 1 輪 10 個發現（blocking 1），7 個已修、2 個由 Will 決定接受並寫進 ADR、1 個分兩批修完；第 2 輪 5 個（blocking 0），皆已修；CI（`6d25debd8`）的 backend monolith（含 integration）通過；mutation：`6be89cabf` 的 push 與手動補跑的 run 51732871646 通過；admin、website（含 e2e）與 API 契約在 `145ec9a9d` 通過 | 無 | `0d4a95227` 到 `6d25debd8` |
| 6e 賣家收入頁與逐筆明細 | 完成 | 本機檢查全過；每一段各一輪 `/code-review`（發現 0、3、4、2，blocking 0，皆已修）；完成時的設計審查 10 個發現（blocking 0），9 個已修、1 個記錄（查詢成本隨歷史成長，觸發條件寫在 `payment` 的 `CARRYOVER.md`）；CI（`f56084d62`）的 backend monolith（含 integration）、mutation、website（含 e2e）通過；admin 與 API 契約在 `ec3de5bf4` 通過 | iOS 只改生成碼，CI 沒有結果；Stripe 的餘額與撥款元件沒有對真的測試帳戶載入過 | `88c43adea` 到 `f56084d62` |
| 6d 收不回來的款項認列損失 | 不做 | sandbox 實測；開工前設計審查 8 個發現（blocking 3），因為不做而關閉 | Stripe 自己停用的帳戶與正式環境沒有測 | |
| 7 依賴表等於宣告的依賴 | 完成 | 每段本機檢查全過、各一輪 `/code-review`，發現都已修或記錄；完成時的設計審查 10 個發現（blocking 0），修正分 7-3h 三批；CI（`c4372201b`）的 backend monolith（含 integration）與 mutation 通過 | 沒有實際啟動 serve 或 worker 手動驗證；改版前的本機資料庫裡，未到點的代行排程會停在 PENDING（未上線，重建即可） | `d8c842c94` 到 `c4372201b` |
| 8 付款建立不再回頭拉資料 | 完成 | 單元測試、lint（含 integration tag）0 issues、vet；`/code-review` 0 個發現；CI（`5641a246c`）的 backend monolith（含 integration）與 mutation 通過，六個新 mutant 皆 KILLED | 無 | `be0c203dc`、`5641a246c` |
| 9 搬只靠外鍵連到店家的資料 | 完成 | 開工設計審查 14 個發現（blocking 0）：13 個改進計畫，1 個列成 D18（已決）。9a、9c：單元測試、lint（含 integration tag）0 issues、vet、integration 編譯、新舊 mutant 編譯；`/code-review` 各一輪，共 3 個發現皆已修；CI 的 integration 全過，mutation 有 1 個存活（買家清除的保留斷言被 9a 刪掉），補回斷言後在 CI 變紅。9b-1：本機檢查全過，`/code-review` 1 個發現已修，CI 的 integration、mutation、jet drift 全過。9b-2：本機檢查全過，`/code-review` 1 個發現（契約檔的過時註解）已修，CI 全過（含 integration、mutation、網站 e2e、iOS）。9d：本機檢查全過；`/code-review` 2 個發現（1 修、1 駁回：本計畫前提是不搬資料）；完成前設計審查 8 個發現（blocking 0）：7 修、1 記入延後；CI 的 integration 與 mutation 全過 | 隱私權政策頁的文字等 Will 同意後另行提交 | 9a `11ae60574`；9c `ce954756d`、`28d87aa66`；9b-1 `62da0b3f7`；9b-2 `dbeed8029`；9d `c561d3369` |
| 10 關店流程模組 | 併入 6a | | | |
| 11 `moderation` 合併 | 完成（11-1 到 11-5、11-6、11-7、11-8a 完成；11-8 的設計審查完成，S1 到 S4 完成（S2、S3 的 CI：`632159a0c`，含 49 份 mutation 清單；S4：`a35722592`，22 份）；S5 的 `/code-review` 4 個發現（blocking 4）全修，CI 通過（`c725847e3`），23 份 mutation 清單只剩 1 個指錯位置的 mutant，已改；S6 的 `/code-review` 4 個發現（blocking 0）全修，CI 與 41 份 mutation 清單通過（`427661f90`）；S7 的 `/code-review` 3 個發現、S8 的 2 個發現（都是 blocking 0）全修，CI 與 35 份 mutation 清單通過（`80e364ad6`）；S9 拆成入口、後台案件、通知與待辦、刪除四段後端加 website、admin 兩段前端，`/code-review` 3 個發現（blocking 1）全修，CI 與 119 份 mutation 清單通過（`8a2ffbf05`）；S10 兩次 `/code-review` 共 3 個發現（blocking 2）全修，S11 的 6 個發現（blocking 0）全修，integration 通過（`c9fcee7ea`），受影響的 133 份 mutation 清單通過（其中含 admin 的 15 份在 `2e4270ba6` 重跑：測試直接比較 DOM 元素，失敗時耗盡記憶體，已改）；11-8、11-9、11-10、11-11 完成） | 開工設計審查第 1 輪 12 個發現（blocking 3），第 2 輪 7 個新發現（blocking 1），18 個已改進計畫、1 個 nit 不採用。11-1：本機檢查全過；`/code-review` 1 個發現（新測試的斷言與作廢規則相反）已修；CI 第一輪 4 個 integration 測試的準備資料有錯、2 個 mutant 存活（一個指錯測試，一個因重構成為等價），修正後 CI（`0ff8c0db3`）的 integration 與 mutation 全過。11-2：本機檢查全過；`/code-review` 7 個發現（blocking 1：終止生效的每小時補救沒有排程）全修；CI 第一輪失敗：一支查詢仍讀已刪除的欄位，關店會失敗，另有 2 個新測試的準備資料有錯；修正後 CI（`c39cbab9a`）的 integration、受影響的 45 份 mutation 清單全過。11-3：本機檢查全過；`/code-review` 1 個發現（blocking：快照可能在重比前被清掉，沒改的商品放行後又被隱藏）已修；CI 第一輪 2 個 integration 測試的情境有錯（編輯下架中的貼文；固定時鐘使關店與建立同時），修正後（`f8b0b5531`）integration 全過，受影響的 73 份 mutation 清單全過。11-4：本機檢查全過；`/code-review` 8 個發現（blocking 2：`seller` 的 migration 沒打包、鎖順序表沒改）全修；搬移後 CI 失敗四輪，修掉的產品問題有：`moderation` 的資料庫函式引用 `seller`、五個處分流程先寫自己的表才寫其他模組、店家退場改由 `catalog`、`social` 自己清待審、dev-seed 指令少一個訂閱者；最後（`3942c3d91`）integration 全過，受影響的 66 份 mutation 清單（1337 個）有 7 個存活（6 個指錯位置，1 個因測試變弱而補測試），修正後該 3 份清單全過。11-5：本機檢查全過；`/code-review` 0 個發現；`6bac588b0` 的 integration 一次通過，受影響的 36 份 mutation 清單全過。11-7：23 個 RPC 搬移，總數 440 不變，權限、稽核與限流對照表除名稱外逐筆相同，`auditPending` 40 筆不變；`/code-review` 1 個發現（blocking 1，整合測試少給依賴）已修；`ad11e190b` 的全部 CI 與受影響的 22 份 mutation 清單全過。11-8a：`/code-review` 2 個發現（blocking 2：賣家刪除商品就擋掉檢舉、內容沒變卻重複保存）已修；`605d512c9` 的 integration 與受影響的 31 份 mutation 清單全過。11-6a：`/code-review` 2 個發現（blocking 1：時鐘差會漏刪停權帳號的推播 token）已修；CI 第一輪一個新測試的組裝漏了依賴，修正後 `ba996a2c0` 的 integration 與 24 份 mutation 清單全過。11-6b：`/code-review` 2 個發現（blocking 1：受限後重送已成功的下單拿不到原結果；網站把明確拒絕顯示成可能已下單）已修；`d8ef27152` 的 integration 與受影響的 55 份 mutation 清單全過。11-6c：`/code-review` 無發現；`757dcb8e6` 的 integration 與受影響的 7 份 mutation 清單全過。11-8 設計審查第 1 輪主要發現 20 個（blocking 5）全數併入設計。S1：`/code-review` 2 個發現（blocking 1：店家快照結案後沒有到期日）已修，`49039279b` 的 integration 與受影響的 17 份 mutation 清單全過。11-10：完成時的設計審查第 1 輪 18 個發現（blocking 1）全修；`/code-review` 1 個發現（產生碼過期）已修；`2bc705598` 的 integration 與受影響的 14 份 mutation 清單全過。11-11：`/code-review` 4 個發現（blocking 1：隱藏買家內容的動作能對店家內容建立處分），2 個已修、2 個駁回（上線前不搬資料）；設計審查第 2 輪 6 個新發現（blocking 0）全修，解除隱藏改成一律通知；CI 第一輪 5 個 integration 測試與 6 個 mutant 的準備資料或斷言過期，修正後 `441a6a437` 的 integration 全過，受影響的 177 份 mutation 清單剩 1 個指到舊 migration 的 mutant，改指後該份清單通過（`84331dd74`）。11-9：`/code-review` 3 個發現（blocking 3，同一原因：測試準備與新模組範本漏給 `preservation`）全修；另補上刪除證據快照時一併刪除其保留登記；`045f89624` 的 integration 與受影響的 mutation 清單一次全過 | 無 | 11-1 `0d6ae6248`、`7f1c0b051`、`0ff8c0db3`；11-2 `51e901441`、`8dc77727e`、`c39cbab9a`；11-3 `8c1f805b9`、`f8b0b5531`；11-4 搬移 `d5787f0c1`，修正 `076343de7`、`384cf670d`、`4168e63c5`、`635ab1a34`、`3942c3d91`；11-5 `6bac588b0`；11-7 `ad11e190b`；11-8a `605d512c9`；11-6a `b247da7c4`、`ba996a2c0`；11-6b `d8ef27152`；11-6c `757dcb8e6`；11-8 S1 `49039279b`；S9 `8a2ffbf05`；S10 `365868749`、`aefb5f348`、`039fa8db5`、`8de25c60a`；S11 `4543c0cc0`、`049726d41`、`4b8d0dd68`、`c9fcee7ea`、`2e4270ba6`；11-10 `12d0d0295`、`2bc705598`；11-11 `1a67f139d`、`5b7d0a340`、`dc0131916`、`441a6a437`、`84331dd74`；11-9 `3e8caa134`、`e6c6725a9`、`045f89624` |
| 11b 重複違規內容分級 | 完成 | 本機檢查全過。`/code-review` 兩輪：第一輪 3 個發現（blocking 0）全修，存檔比對改設計後再審一輪，0 個發現。CI 的 integration 全過；存檔時間 95 百分位的增加：商品 2.0 毫秒、貼文 2.0 毫秒（門檻 50）。58 份受影響的 mutation 清單在 `59f6dbc2d` 全過，之後改到的 3 份在 `4c4d5c8f1` 重跑全過 | 高信心門檻的誤判率要用真實圖片量，上線前做 | `ba1049118`、`669ddcaba`、`59f6dbc2d`、`4c4d5c8f1` |
| 11c 違規樣本由管理員選定 | 完成 | 開工設計審查 15 個發現（blocking 0），改進 11c-1 或寫回 11c-2、11c-3，1 個列成 D22（已決）。11c-1：單元測試、lint、vet、integration 編譯、admin 與 website 檢查；`/code-review` 一輪 2 個發現皆已修；CI 通過（integration `65e7303be`、mutation `9e8304d4f`、iOS 與前端 `879f3c0b0`） ；11c-2：本機檢查全過，`/code-review` 一輪 8 個發現皆已修；CI 通過（integration `f5b23b04c`；mutation 三份清單 55 個被抓到、0 個存活，1 個因型別改變編譯不過，已改寫待重跑） | 11c-3：`/code-review` 一輪 10 個發現皆已修，CI 通過（integration `1739f6bad`、mutation `5d9a6ae7a`）；iOS 的 CI 分不到 macOS 機器，`make -C ios check` 在本機通過（`1739f6bad`），UI 測試未跑；完成前設計審查 12 個發現（blocking 1）皆已修，CI 通過（integration `efce4ef28`、mutation `394676dc0`）；11c-1～11c-3 的畫面未在瀏覽器看過 | |
| 11d 買家看得到才通知 | 完成 | 本機 20 項檢查；`/code-review` 3 個發現（blocking 0）：修 2、照原規則寫進 ADR 並補測試 1 | 回填 migration 沒在有資料的庫上跑過 | CI `366fdeda9`：integration 通過，mutation 本次改到的 5 份與另跑的 2 份全過 |
| 12 鎖分級與重排 | 完成 | 開工設計審查 13 個發現（blocking 3）：12 個改進計畫、1 個（鎖的分級標準）列成 D23 交 Will。12-1：本機 20 項檢查；`/code-review` 1 個發現已修（失去租約的佇列工作改成回復寫入）；CI `52664d13c` integration 通過，mutation 自動 5 份與加跑 6 份無存活。12-2：主 session 審查 1 個發現已修（清除前沒鎖帳號就讀依法保留，違反 ADR 2026-12-24），`/code-review` 1 個發現已修（兩個競態測試太早觸發）；CI `959e492d7` integration 通過，mutation 自動 7 份與加跑 8 份無存活。12-3：`/code-review` 1 個發現已修（買家狀態查詢改成逐列查，不掃整張表）；mutation 加跑 192 個無存活。12-4a：`/code-review` 2 個發現（blocking 1：同一交易先取共享再取獨占會死結）都已修；加跑 12 份有 1 個存活，補測試後抓到。12-4b：`/code-review` 0 個；CI `b0c4900a7` integration 通過，mutation 422 個無存活。完成前設計審查 10 個發現（blocking 1）：修 7、記 1、交 Will 2（已決，見 D24 與 ADR 修訂）；修正的 `/code-review` 0 個；CI `58bbc1e39` integration 通過，mutation 自動 155 個與加跑 21 份 378 個無存活；三個清除量測都低於 5 秒；鎖的重量見前提 | 治理流程的鎖已拆解（見前提），來函完成與延長的帳號鎖和店家鎖、買家處分的買家資料鎖已拿掉，撤銷來函的兩把鎖保留（2026-12-31；`/code-review` 2 個發現都已修；CI `cdff86fd8` integration 通過，mutation 18 份 425 個無存活）；來函頁文案沒在瀏覽器看過 | `58bbc1e39`、`7a9ef8b22`、`471ef5e81` |
| 13 買家端擁有權宣告 | 完成 | 開工設計審查兩輪：第 1 輪 13 個發現（blocking 3），整體改寫；第 2 輪 11 個（blocking 1），皆已改進計畫。13-1：lint、vet、單元測試、integration 編譯、mutation 清單檢查；三張舊表逐支比對 0 不符；`/code-review` 2 個發現（修 1、記入 13-3 1）；integration 與 mutation 的 CI 通過。13-2、13-4：lint、vet、單元測試、integration 編譯、mutation 清單檢查；`/code-review` 0 個發現。13-3：`/code-review` 兩次共 3 個發現（皆修）；206 個欄位的拒絕案例與 mutation 的 CI 通過（PR #671、#672）。照規範修正的回應：看不到的留言與討論區留言、未公開商品加入購物車、草稿與指定名單外的優惠活動、不存在商店的消費紀錄，都和不存在相同；上傳憑證無效回 `invalid_argument`；封鎖或回覆別店評價和不存在是同一個錯誤。另修好付款 API 不認得 `stripe_payments`、買家拿不到付款畫面資料。完成前設計審查 9 個發現（blocking 0）：8 個由 13-5 修，1 個記入沿用。13-5：能力與檢查位置改前改後各 101 筆 0 差異；lint、vet、單元測試、integration、mutation 的 CI 通過（PR #673）；`/code-review` 1 個發現（修） | 公開參照的識別欄位只有宣告，拒絕樣子沒有測試斷言；付款 API 沒有對真的 Stripe 跑過 | 13-1 `c48f53756`、`c9c338f2c`；13-2 `ec0178727`、`1654e9206`、`9aba5fffb`；13-4 見 `feat(im): let a store message only buyers it has dealt with`；13-3 `a94c19e31`、`efb8e8b70`、`949784d7c`、`c8d5e29d2`、`edc4ff79b`；13-5 `2b3dfaeab` 與它的前一個 commit |
| 14 階段 C 寫成自己的計畫 | 完成 | 兩輪獨立審查：第一輪 blocking 6、should 13、nit 3，第二輪 should 7、nit 3，全部修正；文件路徑檢查 | 無（只有文件） | 本列所在的 commit |
| 15 部署產物 | 未開始 | | | |
| 16 守門先量再砍 | 完成 | `gates.csv` 151 列：27 個 workflow、124 個架構測試，各欄不空；統計期間 2026-10-01 到 2027-01-01；`mutation/README.md` 改成只有金流、授權、鎖與不變量要附清單 | CI 變紅只以失敗步驟分類，沒有逐次確認是不是真缺陷；本機變紅來自 session 紀錄，含刻意改壞的驗證 | 見 `docs(plan): measure every gate` |
| 17 收尾 | 未開始 | | | |
