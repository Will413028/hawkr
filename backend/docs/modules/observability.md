# 觀測資料規格

本文是單體（`serve`、`worker`）送出哪些觀測資料、以及告警規則行為的唯一來源。實作在 `internal/platform/telemetry`（建 provider）、`internal/httpapi/rpc`（RPC 指標）與 `internal/platform/jobs`（佇列指標）。

## 1. 設定與送出

- `OTEL_EXPORTER_OTLP_ENDPOINT`：同機收集器的 OTLP/HTTP base URL（`http` 或 `https`，不帶 query 與 fragment）。trace 送到 `<base>/v1/traces`，指標送到 `<base>/v1/metrics`。程式不知道收集器後面接什麼後端。
- 只有 `HAWKR_DEV=1` 可以省略：省略時仍產生 trace id（回應的 `X-Trace-Id` 不變），但不送出任何資料。其他情況缺少、或值不合格式，啟動失敗。
- 舊 gateway 的同名變數是 OTLP/gRPC 的位址（`.env.template`），兩者的值不能共用。
- resource 屬性：`service.namespace=hawkr`、`service.name=hawkr-serve` 或 `hawkr-worker`、`service.instance.id`（每個程序啟動時隨機產生）。Prometheus 上是 `job="hawkr/hawkr-serve"`、`job="hawkr/hawkr-worker"` 與 `instance`；其他 resource 屬性不會變成 label。
- 送出是非同步的：失敗只記 log（`telemetry.error`、`telemetry.shutdown_failed`），不影響請求與 job。指標每 60 秒送一次。
- 結束時先停 HTTP 或 job，再送完緩衝的資料，最多等 10 秒。
- log 是寫到 stderr 的 JSON，由部署環境收集，不經 OTLP 送出。

## 2. Trace

每個 HTTP 請求各自一條 trace，不接受 client 的 `traceparent`。機敏上傳路徑的 token 與網址的 query（含登入的授權碼）不進 span。`worker` 目前不產生 span。

## 3. 指標

| 指標 | 型別、單位 | 屬性 | 誰送 |
|---|---|---|---|
| `process.uptime` | gauge、s | 無 | `serve`、`worker` |
| `rpc.server.call.duration` | histogram、s（semconv 建議的 bucket） | `rpc.system.name=connectrpc`、`rpc.method`（`套件.Service/Method`）、`rpc.status_code`、`error.type`、`hawkr.rpc.streaming` | `serve` |
| `hawkr.rpc.unary.requests` | counter、`{request}` | `outcome`（`ok`、`error`） | `serve` |
| `hawkr.jobs.discarded` | gauge、`{job}` | `kind` | `worker` |
| `hawkr.jobs.retryable` | gauge、`{job}` | `kind` | `worker` |
| `hawkr.jobs.oldest_available.age` | gauge、s | `queue` | `worker` |

- `rpc.status_code` 是 Connect 結果碼（成功是 `ok`）。`error.type` 只在伺服器錯誤時出現，值同結果碼：`unknown`、`deadline_exceeded`、`unimplemented`、`internal`、`unavailable`、`data_loss`；其餘（例如 `not_found`、`permission_denied`）是正常拒絕。handler panic 記為 `internal`。
- `hawkr.rpc.streaming=true` 只出現在 streaming 方法。屬性不含使用者、店家或請求內容。各方法的次數與錯誤由這個 histogram 推導。
- `hawkr.rpc.unary.requests` 是可用性 SLO 的來源：只算 unary，`error` 的判定同 `error.type`；兩個 `outcome` 在啟動時就送 0，第一筆錯誤才算得出增量。streaming 不算，因為 `serve` 重啟時會以 `unavailable` 結束所有長連線。
- 只算進到 Connect interceptor 的請求。限流、CSRF、來源檢查等在它之前的拒絕，以及 unary 請求解碼失敗或超過大小上限，不在內；檔案路由、webhook 與轉給 gateway 的路徑也沒有 RPC 指標。
- 佇列指標在每次送出前以一次唯讀查詢讀 `river.river_job`（5 秒逾時）。沒有任何 discarded 或 retryable 時回報一筆不帶 `kind` 的 0；每個 worker 佇列都有一筆年齡，沒有到期的可執行 job 就是 0。查詢失敗時那一次不送任何值。
- River 會定期清掉結束的列，所以 discarded 是現況的列數，不是累計次數。

## 4. 告警

`backend/deploy/grafana/hawkr-rules.yml`（Grafana alerting provisioning，資料源 uid `prometheus`）。SLO：unary RPC 可用性 30 天 99.5%；95% 的 unary RPC 在 500ms 內。

| 規則 | 條件 | 嚴重度 |
|---|---|---|
| 可用性快速燒 | 錯誤比例在 1h 與 5m 都超過 14.4 × (1 − 99.5%)，且 1h 至少 100 個請求 | critical |
| 可用性中速燒 | 6h 與 30m 都超過 6 倍，且 6h 至少 100 個請求 | critical |
| 可用性慢速燒 | 3d 與 6h 都超過 1 倍，且 3d 至少 500 個請求 | warning |
| 延遲中速燒 | unary RPC 超過 500ms 的比例在 6h 與 30m 都超過 6 × (1 − 95%)，且 6h 至少 100 個請求 | warning |
| 延遲慢速燒 | 3d 與 6h 都超過 1 倍，且 3d 至少 500 個請求 | warning |
| 佇列延遲 | 某佇列最老一筆等超過 10 分鐘 | critical |
| job 被丟棄 | 有 discarded 的列（列被 River 清掉前持續告警） | warning |
| worker 沒有指標 | 5 分鐘沒有佇列指標（程序停了、送不出來或查不到佇列） | critical |
| serve 沒有指標 | 5 分鐘沒有 `process.uptime`（程序停了或送不出來） | critical |

- 低流量時請求數不到下限，可用性與延遲告警不會觸發；這段由部署環境從外部探測公開 API 補。
- `process.uptime` 固定回報，所以沒有流量的 `serve` 和停掉的分得出來。
- 不告警 error log 暴增：它是原因不是症狀，和上面的規則重複；log 用來查原因。
