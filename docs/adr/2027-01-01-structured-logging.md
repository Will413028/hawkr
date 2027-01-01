# 後端 log：每個請求一行只記中繼資料的總結，寫 stderr 由收集器收

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2027-01-01） |
| 領域 | architecture |
| 日期 | 2027-01-01 |
| 影響範圍 | `backend/internal/platform/logging`、`internal/httpapi`、`internal/platform/jobs`、所有 log 呼叫、`backend/.golangci.yml`、`backend/docs/modules/observability.md` |

## 脈絡

改造前，Connect 請求由 interceptor 記一行、interceptor 之前的錯誤另記一行，webhook、檔案與登入路由各記各的；429、CSRF 拒絕與 404 沒有記錄。訊息是中文句子、欄位名不一致，trace 與 job 的編號靠呼叫端手寫，機敏資料靠寫的人記得。

## 考慮過的方案

### 記什麼

| 方案 | 代價 | 判定 |
|---|---|---|
| 記請求與回應內容，加遮蔽 | 遮蔽名單要跟著每個欄位維護，漏一個就是個資外洩；量大 | 不採用 |
| 每個請求一行，只記中繼資料（誰、從哪裡、對什麼、結果） | 重現問題要靠 ID 回資料庫查，看不到當時的輸入 | 採用 |

### 怎麼送出

| 方案 | 代價 | 判定 |
|---|---|---|
| 程式直接送 OTLP logs | 多一條程式內的送出與緩衝路徑，收集器不在時要決定丟棄或阻塞 | 不採用 |
| 寫 stderr 的 JSON，由同機的 Alloy 收 | 收集端要解析 JSON；保留期限與轉送不在 repo 裡 | 採用 |

## 決定

- 每個 HTTP 請求剛好一行 `http.request`，由最外層 middleware 寫；內層只把自己知道的事放進請求紀錄。做法同 Stripe 的 canonical log lines（<https://stripe.com/blog/canonical-log-lines>）。
- 不記的項目照 OWASP Logging Cheat Sheet 的「Data to exclude」（<https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html>）：token、密碼、金鑰、個資與銀行資料；完整 IP 保留，期限 30 天由收集端執行。
- 事件名、欄位、等級、遮蔽與守門的唯一來源是 `backend/docs/modules/observability.md` 第 5 節。

## 代價

- 沒有請求內容，輸入造成的問題要靠 `trace_id`、資源 ID 與資料庫重建。
- 事件名與欄位名成為告警與查詢的介面，改名要一起改收集端的查詢。
- handler 把任意 struct 與 map 換成型別名稱，要記的內容得逐欄列出。
- 查 Stripe 呼叫的內容要拿 `stripe_request_id` 到 Stripe 後台。
