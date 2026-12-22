# procurement 規格：收件地址（A9-3b-3b、B8 步驟 6a1、6a4）

`backend/docs/modules/procurement.md` 第 8 節的一部分；「§n」指該檔的節，「上面」「下面」指本檔。

- 詢價的送達地點只能從買家地址簿選。`SubmitAnswer` 的 DELIVERY_ADDRESS 只收 `address_id`：`option_id`、`free_text`、`unit_option_id`、`skip` 任一有值是 INVALID_ARGUMENT，其他欄位帶 `address_id` 也是。問題沒有選項、不接受自由文字、不能略過；agent 不抽取送達地點、地址或收件人，中斷（`ResumeRun`）不問這一格。
- 同一個 transaction 經 `Deps.Addresses`（buyer 模組的 `GetAddress`）讀本人的地址；不存在與別人的回同一個 NOT_FOUND。讀取不加鎖。
- 修訂列（`request_revisions`）存粗粒度的 `region_code`、`administrative_area`、`locality`（台灣是 twaddr 5、8 碼）與 `ship_to_id`，四欄同有同無。收件明細（收件人、電話、郵遞區號、地址兩行）只在 `request_ship_tos`；同一需求已有內容相同且未清除的列就沿用。明細不進 `slots.Set`、LLM 輸入、輪次文字、run 輸入與事件、錯誤訊息、log。
- 每條寫修訂的路徑（TURN、SubmitAnswer、Rewind、分類失效時的清除解析）保留或取代這四欄。Rewind 回到目標版本的四欄；目標版本的明細已清除時四欄視為未填。
- 重送比對包含 `address_id`（`turns.address_id`），不比對顯示訊息。
- 對賣家只給三個粗粒度欄位（`delivery_area`），賣家端讀取不 join `request_ship_tos`。賣家可見內容與回價的 hash 原像是 schema 版本 `v2`，不認得的版本（含 `v1`）回錯誤。
- 清除的意思固定：明細欄位設 NULL 並記 `erased_at`；修訂列與粗粒度地區保留，清除不寫新的修訂。
- 買家刪除帳號：已發布而保留的需求清除明細；未發布的需求連同明細刪除。刪除對話清除該需求全部明細（§7）。
- 每日清除（`retention.EraseDueShipTos`，River 週期 job，每 24 小時、啟動時也跑，同時只有一個）：被一筆以上發布引用的明細（發布的需求版本的 `ship_to_id`），每一筆引用它的發布都要三件事成立才清除：回價期限已過（`rfq.DeadlinePassed`）；沒有仍有效的回價（`quote.StandingOf`：現行版本、未撤回、賣家未婉拒、現在不晚於 `valid_until`，與接受報價同一個函式）；沒有進行中的訂單（接受單 `ACTIVE` 且 `shipped_at` 是 NULL）。沒有被發布引用的明細，需求的對話 `updated_at` 距今滿 30 天（含）才清除。買家改地址後，舊地址依發布條件、新地址依閒置條件。
- 每日清除一列一個 transaction；需求列、引用的發布列、明細列都以 NOWAIT 上鎖，拿不到就留到下一輪；鎖到之後才讀條件與取現在時間。單列失敗記 log（只有 `ship_to_id`）並繼續，最後合併回傳。
- 讀取點：版本欄位一律經 `slots.Load`；版本引用的明細已清除就當作沒有收件地址：`MissingRequired` 含地址、快照不回地區、TURN 與回答會重問、新版本不沿用那個 `ship_to_id`，`StartCandidateSearch`、發布預覽與執行回 `REQUIREMENT_NOT_READY`（預覽與執行在鎖住需求列之後讀）。需求已變更（§10）仍比版本原本的 `ship_to_id`。
