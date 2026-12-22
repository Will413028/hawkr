# procurement 規格：送達地區與收件資料

`backend/docs/modules/procurement.md` 第 8 節的一部分；「§n」指該檔的節。

- procurement 只知道送達地區：修訂列（`request_revisions`）存 `region_code`、`administrative_area`、`locality`（台灣是 twaddr 5、8 碼），三欄同有同無。任何一張表都沒有收件人、電話、郵遞區號或地址明細欄位。
- `SubmitAnswer` 的 DELIVERY_ADDRESS 只收 `delivery_area`（三欄）：`option_id`、`free_text`、`unit_option_id`、`skip` 任一有值是 INVALID_ARGUMENT，其他欄位帶 `delivery_area` 也是。代碼經 `postaladdr.Normalize`（`ForArea`：啟用的國別、不收地址行）驗證，違規欄位是 `delivery_area.region_code`、`delivery_area.administrative_area`、`delivery_area.locality`。問題沒有選項、不接受自由文字、不能略過；agent 不抽取送達地點、地址或收件人，中斷（`ResumeRun`）不問這一格。
- 從地址簿帶入是 client 的行為：只送出那筆地址的地區，procurement 不讀地址簿。
- 每條寫修訂的路徑（TURN、SubmitAnswer、Rewind、分類失效時的清除解析）保留或取代這三欄。讀取經 `slots.FromRevision`。
- 重送比對以顯示訊息（縣市與行政區名）與讀到的版本比對回答內容。
- 對賣家只給這三欄（`delivery_area`）。賣家可見內容與回價的 hash 原像是 schema 版本 `v2`，不認得的版本（含 `v1`）回錯誤。
- 收件人、電話與完整地址只在 `AcceptSellerQuote` 進入（§10），直接交給 ordering 寫進訂單。
