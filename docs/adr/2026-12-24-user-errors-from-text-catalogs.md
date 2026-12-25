# 使用者錯誤句只收文字目錄句，開發者錯誤走另一個入口

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-24） |
| 領域 | contract |
| 日期 | 2026-12-24 |
| 影響範圍 | `backend/internal/platform/apperr`、`backend/internal/platform/uitext`、`backend/internal/httpapi/rpc`、各模組 `internal/text`、`website/`、`admin/` |

## 脈絡

`apperr` 的建構函式收格式字串，沒有 `ErrorInfo.reason` 的錯誤會把那個字串原樣放進 `LocalizedMessage`。結果是寫死的中文與英文開發者訊息都可能顯示給使用者：英文介面出現中文，語系在讀出字串再包一次時遺失。這份決策修改 `docs/adr/2026-09-25-api-error-model.md` 的 D3、D4 與 `docs/adr/2026-12-06-multi-locale-architecture-consolidated.md` D3 中「文字由模組寫、經 `apperr` 收任意字串傳出」的部分，兩份的其餘決定不變。

約束：
- 繼承：沒有 `LocalizedMessage` 時，client 顯示該 code 的通用句（`2026-09-25-api-error-model.md` D3）；每個給使用者看的欄位違規都帶 `localized_message`（同檔 D4 與 2026-10-17 修訂）。仍成立：client 已照這兩條分派。
- 繼承：`message` 給開發者看、client 不顯示（同檔 D1，AIP-193）。仍成立。
- 外部：系統未上線，可直接改型別與 wire 上的內容。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：AIP-193 把兩種讀者分開，開發者訊息放 `Status.message`，使用者文字放 `LocalizedMessage`（https://google.aip.dev/193） | 建構入口要分兩個，既有呼叫點逐步改寫 | 採用，並以型別限制使用者入口只收目錄句 |
| A. client 寫錯才會發生的錯誤一律顯示通用句，欄位違規由伺服器填通用句 | 使用者看不到這類錯誤的具體原因 | 採用（D1） |
| B. 這類錯誤也全部寫 zh-TW 與 en 使用者句 | 約 400 句幾乎沒有人看得到的翻譯要維護 | 否決 |
| C. 保留格式字串入口，只用 lint 擋中文 | 擋不住英文開發者訊息流到畫面，也擋不住讀出字串再包一次而遺失語系 | 否決 |

## 決策

使用者看到的錯誤句只來自文字目錄。錯誤分兩個入口建立：

1. **使用者入口**只收 `uitext.Message`（`apperr.ForUser`、`rpc.UserError`、`rpc.UserFieldError`、`apperr.UserViolation`），語系隨句子走。
2. **開發者入口**收英文字串（`apperr.DeveloperOnly`、`rpc.DeveloperError`、`rpc.DeveloperFieldError`、`apperr.DeveloperViolation`），只進 `Status.message`、`FieldViolation.description` 與 log。頂層不帶 `LocalizedMessage`。client 寫錯才會發生的錯誤（ID、page token、版本、列舉值、畫面一定會送的必填欄）走這裡。
3. **欄位違規**沒有使用者句時，由 `internal/httpapi/rpc` 依請求語系填：錯誤帶 reason 就用該 reason 的句子，否則用該 code 的通用句。呼叫端不自己填。
4. 帶 `ErrorInfo.reason` 的錯誤以開發者訊息建立，句子由 `internal/httpapi/rpc/internal/text` 產生；以使用者入口建立又加 reason 時，顯示呼叫端給的句子。
5. 轉送別的錯誤時轉送整個錯誤的文字（`ForwardAsInvalidInput`、`ViolationFor`），不讀出字串再包一次。
6. `uitext.Message` 只由生成碼、給資料庫內容用的 `uitext.StoredContent` 與測試用的 `uitext.TestMessage` 建立。

## 後果

- **接受的代價**：收格式字串的舊入口在搬完之前並存，`internal/arch` 以逐套件只減不增的清單守住；搬完後刪除舊入口、清單與 `uitext.Message` 的公開欄位。
- client 顯示 Connect 錯誤只能用 `LocalizedMessage` 或通用句，直接顯示 `ConnectError.message` 會把英文開發者訊息露給使用者。
- **重新評估條件**：某句被歸為 client 寫錯、實際上使用者做得到而且能據以修正時，改為使用者句。
