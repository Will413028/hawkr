# 使用者錯誤的開發者訊息用文字目錄的代號，不用句子本身

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-25） |
| 領域 | contract |
| 日期 | 2026-12-25 |
| 影響範圍 | `backend/internal/platform/apperr`、`backend/internal/platform/uitext`、`backend/internal/httpapi/rpc`、`backend/cmd/uitext-gen` |

## 脈絡

`docs/adr/2026-09-25-api-error-model.md` 的 2026-10-17 修訂已決定：`Status.message` 與 `FieldViolation.description` 給開發者看，由 reason 與 metadata 產生，不隨請求語系變。沒有 reason 的使用者錯誤沒有東西可以產生，`apperr.ForUser` 因此把使用者句同時當成開發者訊息與 log 內容，結果同一個錯誤的 log 隨請求語系變成中文或英文，搜尋與彙總會拆成兩組。

約束：
- 外部：AIP-193 把 `Status.message` 定為給開發者看的英文訊息，使用者文字放 `LocalizedMessage`（https://google.aip.dev/193）。
- 繼承：開發者訊息不隨請求語系變，client 不顯示它（同檔 2026-10-17 修訂）。仍成立。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| A. 用目錄代號，由生成器帶進 `uitext.Message` | log 不直接顯示句子，要用代號查目錄 | 採用 |
| B. 每個使用者錯誤另寫一句英文開發者訊息 | 約 880 個呼叫點各多維護一句，內容和目錄重複 | 否決 |
| C. 維持使用者句 | log 語言隨使用者變 | 否決 |

## 決策

1. `uitext.Message` 帶目錄代號（模組目錄是 `<模組>.<key>`，共用目錄是 key 本身），由生成碼填入。
2. 以使用者句建立的錯誤與欄位違規，`Status.message`、`FieldViolation.description`、`error` 字串與 log 都用代號；使用者句只進 `LocalizedMessage`。
3. `apperr.Error` 與 `apperr.FieldViolation` 分開存使用者句與開發者訊息，不以旗標區分同一個字串。

這份決策補上 `docs/adr/2026-09-25-api-error-model.md` 2026-10-17 修訂沒有涵蓋的情況：沒有 reason 的使用者錯誤。該檔的決定不變。

## 後果

- 句子帶參數時，log 只有代號，沒有參數值；需要數值的錯誤用 `Metadata`。
- 改目錄的 key 會改變 log 的代號。上線後若有告警依代號比對，改 key 時一併更新。
- **重新評估條件**：排查問題時經常因為缺參數值而查不出原因，就把參數一併寫進開發者訊息。
