# 觀測資料規格

本文是單體（`serve`、`worker`）送出哪些觀測資料、以及告警規則行為的唯一來源。實作在 `internal/platform/telemetry`（建 provider）、`internal/httpapi/rpc`（RPC 指標）、`internal/platform/jobs`（佇列指標與 job 的失敗 log）、`internal/platform/logging`（log 的格式與遮蔽）與 `internal/httpapi` 的請求總結行。

## 1. 設定與送出

- `OTEL_EXPORTER_OTLP_ENDPOINT`：同機收集器的 OTLP/HTTP base URL（`http` 或 `https`，不帶 query 與 fragment）。trace 送到 `<base>/v1/traces`，指標送到 `<base>/v1/metrics`。程式不知道收集器後面接什麼後端。
- 只有 `HAWKR_DEV=1` 可以省略：省略時仍產生 trace id（回應的 `X-Trace-Id` 不變），但不送出任何資料。其他情況缺少、或值不合格式，啟動失敗。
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
| `rpc.server.call.duration` | histogram、s（semconv 建議的 bucket） | `rpc.system.name=connectrpc`、`rpc.method`（`套件.Service/Method`）、`rpc.status_code`、`error.type`、`hawkr.rpc.streaming`、`client` | `serve` |
| `hawkr.rpc.unary.requests` | counter、`{request}` | `outcome`（`ok`、`error`）、`client` | `serve` |
| `hawkr.jobs.discarded` | gauge、`{job}` | `kind` | `worker` |
| `hawkr.jobs.retryable` | gauge、`{job}` | `kind` | `worker` |
| `hawkr.jobs.oldest_available.age` | gauge、s | `queue` | `worker` |

- `rpc.status_code` 是 Connect 結果碼（成功是 `ok`）。`error.type` 只在伺服器錯誤時出現，值同結果碼：`unknown`、`deadline_exceeded`、`unimplemented`、`internal`、`unavailable`、`data_loss`；其餘（例如 `not_found`、`permission_denied`）是正常拒絕。handler panic 記為 `internal`。
- `hawkr.rpc.streaming=true` 只出現在 streaming 方法。屬性不含使用者、店家或請求內容。各方法的次數與錯誤由這個 histogram 推導。
- `client` 是 `X-Hawkr-Client`（§5.2）的名稱；格式不符是 `invalid`，沒帶是 `none`。版本不進指標。
- `hawkr.rpc.unary.requests` 是可用性 SLO 的來源：只算 unary，`error` 的判定同 `error.type`；每個 `client` 與 `outcome` 的組合在啟動時就送 0，第一筆錯誤才算得出增量。streaming 不算，因為 `serve` 重啟時會以 `unavailable` 結束所有長連線。
- 只算進到 Connect interceptor 的請求。限流、CSRF、來源檢查等在它之前的拒絕，以及 unary 請求解碼失敗或超過大小上限，不在內；檔案路由與 webhook 也沒有 RPC 指標。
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

## 5. Log

log 是寫到 stderr 的 JSON，一行一筆，由 `internal/platform/logging` 輸出；River 與 `http.Server` 自己的訊息也走同一個出口，`serve`、`worker` 與子命令啟動時把它設為 `slog` 的預設 logger（事件名 `river.message`、`http.server_error`，原文在 `detail`）。

### 5.1 共用欄位

呼叫端不手寫下列欄位。

| 欄位 | 出現時機 |
|---|---|
| `time`、`level`、`msg` | 每一行 |
| `service` | 每一行：`hawkr-serve`、`hawkr-worker` 或 `hawkr-<子命令>` |
| `version` | 每一行：build 的 `vcs.revision`，沒有就是 `dev` |
| `trace_id`、`span_id` | context 帶 span 時 |
| `job_id`、`job_kind`、`job_attempt` | River job 裡 |

### 5.2 請求總結行 `http.request`

`serve` 的每個 HTTP 請求剛好一行，在請求結束時寫（streaming 亦同，client 正常斷線不是錯誤）。健康檢查成功時不寫。

| 欄位 | 內容 |
|---|---|
| `method` | HTTP method |
| `route` | Connect 是 procedure；其他是登記的 mux pattern；沒有對到是 `unmatched`。不記原始路徑與 query |
| `http_status` | HTTP 狀態碼 |
| `code` | Connect 結果碼，只有 Connect 請求有 |
| `duration_ms`、`response_bytes` | 處理時間與回應本體大小 |
| `principal` | `account:<id>` 或 `admin:<id>`；匿名不帶 |
| `delegation_session_id` | 管理員帶代行工作階段時，只記可解析為 UUID 的 ID |
| `client_ip` | 完整 IP；保留 30 天，由收集端執行 |
| `user_agent` | 截到 256 字元 |
| `client`、`client_version` | 由 `X-Hawkr-Client` 解析；沒帶就兩欄都省略，格式不符記 `client=invalid`、不記 `client_version` 也不記原值 |
| `reason` | `ErrorReason` |
| `error` | 伺服器端看得到的原因 |
| `panic`、`stack` | 只有 panic |

#### `X-Hawkr-Client`

client 在每個 API 請求以 `X-Hawkr-Client: <名稱>/<版本>` 報上自己。

| 名稱 | 誰送 | 版本 |
|---|---|---|
| `web` | website 在瀏覽器發的請求（含代行工作區；website 的代行轉送保留瀏覽器送的值） | git commit 前 9 碼 |
| `web-server` | website 伺服器端自己發的請求 | 同上 |
| `admin` | 營運後台在瀏覽器發的請求（BFF 轉送時保留） | git commit 前 9 碼 |
| `ios` | iOS App | `CFBundleShortVersionString` |

- 版本限 `[0-9A-Za-z.+-]{1,64}`。名稱不在表上、版本不合格式或同一請求帶多個值，都算格式不符。
- website、admin 的版本在建置時取 `APP_VERSION`，沒有就取 `VERCEL_GIT_COMMIT_SHA`；正式環境的建置兩者都沒有就失敗，其他環境是 `dev`。同一個值是 Sentry 的 `release`，所以 `client_version` 可以和同一版的 Sentry 錯誤對起來。iOS 沒有 Sentry。
- 瀏覽器導覽（登入導向、直接開檔案）不能帶自訂 header；預簽 PUT 直接到物件儲存，不帶。
- 只用於記錄：client 可以任意填寫，不影響授權、限流與強制更新。

### 5.3 事件名與欄位名

- `msg` 是固定的 `<領域>.<事件>`（小寫、底線、點分隔），例如 `payment.anomaly`。不放句子；變動值放欄位。
- 欄位名 snake_case。錯誤一律 `error`。時間長度用 `_ms` 結尾的整數。
- 同一概念只用一個名字：`account_id`、`admin_id`、`buyer_id`、`store_id`、`order_no`、`payment_id`、`payment_order_id`、`refund_id`、`movement_id`、`dispute_id`、`external_id`、`external_account_id`、`upload_id`、`asset_id`、`object_key`、`item_key`、`intent_id`、`delivery_id`、`product_id`、`review_id`、`run_id`、`turn_id`、`conversation_id`、`message_id`、`delegation_session_id`、`check_id`、`correction_id`、`content_kind`、`content_id`、`route`、`type`、`status`、`reason`、`attempts`、`count`、`retry_in_ms`。

### 5.4 等級

| 等級 | 意思 |
|---|---|
| Error | 需要有人處理。`http.request` 的伺服器錯誤結果碼（與指標 `error.type` 同一個函式）、5xx、panic；job 用盡重試被丟棄（`jobs.job_discarded`）或被取消（`jobs.job_cancelled`） |
| Warn | 系統會自己恢復或已降級。資料庫時限中止；job 失敗但會重試（`jobs.job_failed`） |
| Info | 正常結果（含使用者輸入錯誤）與啟動訊息；`serve` 重啟時結束的長連線（`code` 是 `unavailable`）；下載途中使用者離開（`file.client_aborted`；來源讀取失敗是 Error 的 `file.source_read_failed`） |

回傳錯誤的地方不記 log，由邊界記一次：請求是 `http.request`，job 是上表的三個事件。

### 5.5 不記什麼

- 不記請求與回應的內容、header、cookie、query，對外呼叫也一樣，沒有例外。
- 不寫姓名、電話、email、地址、token、金鑰、簽章、身分證字號、銀行帳號與 KYC 內容；要指認對象就記 ID。
- 持有機敏值的型別實作 `slog.LogValuer`，印出 `***`。它只在該值直接當欄位值時生效，不要把含這些型別的外層 struct 整個記出來。
- 禁用欄位名（`logging.ForbiddenKeys()`）：`.golangci.yml` 的 sloglint 在檢查時擋，handler 在執行時把值換成 `***`；`internal/arch` 比對兩份名單。
- 欄位值只收基本型別、`error`、`time`、`slog.LogValuer`、`fmt.Stringer`（輸出 `String()`）與這些型別的 slice；其他（struct、map、`[]byte`）由 handler 換成型別名稱。
- 所有字串值與訊息裡的 email 會遮蔽；`error` 另經 `logging.SafeError`：PostgreSQL class 22 的訊息與 LLM provider 的錯誤內文會拿掉，實作 `LogText()` 的錯誤只印它（Stripe API 錯誤不含 message）。adapter 在自己的邊界處理 OAuth、Stripe 傳輸與商工登記的錯誤字串。
- `panic` 的值走同一套清理；`stack` 是 Go 的堆疊，參數只有位址，沒有內容。遮蔽只認得 email，panic 訊息不要放其他個資。

### 5.6 Stripe 對外呼叫

每次 HTTP 嘗試一行：`stripe.request`（2xx、3xx 是 Info，4xx、5xx 是 Warn）、`stripe.request_failed`、`stripe.response_unreadable`（Warn）。欄位只有 `method`、`path`（不含 query）、`http_status`、`duration_ms`、`stripe_request_id`（到 Stripe 後台查原始請求）、`stripe_account`、`idempotency_key`（我們的鍵都是資料列的 UUID）、`error_type`、`error_code`、`decline_code`、`param` 與傳輸失敗的 `error`。

### 5.7 CI 守門

sloglint（不用全域 logger、有 context 就用 `*Context`、訊息是常數、不混用參數形式、欄位名 snake_case、禁用欄位名）與 `internal/arch`（事件名格式；`cmd` 以外不用 `fmt.Print*`、`os.Stdout`、`os.Stderr` 代替 log；不用 `slog.Default`，`slog.SetDefault` 只在 `internal/app/app.go` 給第三方套件用）。
