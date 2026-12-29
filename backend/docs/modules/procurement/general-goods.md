# procurement 規格：單位、數量、規格與成交前預覽

`backend/docs/modules/procurement.md` 的延伸；「§n」指該檔的節。

- 單位是 `hawkr.common.v1alpha1.Unit`，儲存代碼是 `PIECE`、`SET`、`BOX`、`PACK`、`PAIR`、`KILOGRAM`、`METER`（DB CHECK 列出允許值），顯示文字在共用文案目錄。買家講數量而這段需求從沒提過任何單位時用 `PIECE`，不另外發問；提過清單外的單位之後不補預設，單位留空由問題卡問；清單外的單位不寫入，以問題卡請買家從清單選。
- 規格（`spec`）是需求版本的選填欄位（500 字元）：品牌、型號、尺寸、顏色、材質抽到規格，品項只放東西本身。缺規格時問一次、可略過。規格進賣家可見內容與 hash，內容是純文字，網址不做成連結。換品項而這次沒帶新規格時清掉舊規格，「略過規格」也一併作廢。
- 回價的數量是正整數，單位沿用發布的需求版本，賣家不填；沒有計價基準與單位換算。`outside_buyer_requested_range` 是「貨款」對「單價區間 × 供貨數量」的整數比較。
- 直接回答數量填小數和抽取路徑一樣：成功，`rejected` 記 `QUANTITY_NOT_INTEGER`，同時選的單位照樣寫入。
- `PreviewQuoteCheckout`（買家唯讀，`quote.PreviewCheckout`）：輸入是需求、回價與期望版本。回店家卡、品項、規格、數量與單位、貨款、運費、總額、處理天數、有效期、送達地區、可否接受、付款公開金鑰（與 `PreviewCheckout` 同一個設定來源）、賣家可見內容 hash 與版本。可否接受和 `AcceptSellerQuote` 走同一段判斷（`quote.judge`）：接受時上鎖讀，預覽在唯讀快照（`InReadSnapshot`）裡不上鎖讀同樣的資料、不等任何列鎖、不寫任何東西（`TestPreviewQuoteCheckoutDoesNotWaitForTheLocksAcceptTakes`）。不可接受仍回資料與 `QuoteAcceptability`；不存在、不屬於本人、沒有這個版本或對話已刪除回 NOT_FOUND。不檢查收件地址與營運日曆（那兩項在接受時才有輸入）。

## 參考圖

- 買家可給需求的規格附最多 3 張參考圖（選填），只收圖片，格式與大小依 media 的公開圖片規則；上傳沿用 media 的暫存 token，寫版本的 transaction 內 `media.ConfirmFields`（`VisibilityPublic`）。
- 圖存在 `request_reference_images`（屬於一張需求）；版本以 `reference_image_ids` 保存順序。寫版本的查詢要求陣列的每個 ID 都屬於同一張需求（DB 另限 3 個）；沿用既有圖時，不屬於本需求或已刪除回 INVALID_ARGUMENT（`reference_images.images[i].reference_image_id`）。替換、移除、倒回都不刪列也不刪檔。
- `SubmitAnswer.reference_images` 只收 `slot_key = SPEC`（其他欄回 INVALID_ARGUMENT `reference_images`），是送出後的完整清單：不帶欄位表示不變，空清單表示全部移除；每項恰好是既有圖 ID 或暫存 token，不得重複。帶了它時，選項與文字可以都不帶（只改圖）：這是一個回答，不是略過；清單非空時對話裡記一則買家訊息「參考圖 N 張」（依請求語系，歷史訊息照原文），規格問題視為已回答。略過（`skip`）不得帶此欄位，回 INVALID_ARGUMENT（`skip`、`reference_images`）。同一個 `client_request_id` 重送要是同一份清單（暫存 token 以 SHA-256 比對），否則視為內容不同。
- 圖屬於規格這一格：`Rewind` 的 `SPEC` 以文字或圖任一有變動的版本為準，回到目標版的整份內容；換品項而這次沒帶新規格時，圖和規格一起清掉。
- 圖不送模型、不進提示、不進候選搜尋。
- website 的發布前核對頁只顯示參考圖；按「更改參考圖」開視窗編輯，按「儲存」才送出一次完整清單，失敗時留在視窗內用同一個請求編號重試。不在每次增刪時自動送出：client 自己保管未送出的清單會卡住、遺失或把舊品項的圖帶回來。
- 賣家可見內容帶 `reference_images`，取自該發布凍結的版本。hash 原像在有圖時多一欄 `referenceImageIds`（依順序），沒圖時原像與 hash 不變；改圖因此讓舊報價和改規格一樣不能接受。
- 讀取（買家快照、回合結果、發布預覽、成交前預覽、賣家清單與詳情）每張圖回 `reference_image_id` 與 `image`。`image` 不帶值表示買家已移除；清單是空的表示沒有附圖。
- 刪除：買家 `DeleteConversation`、對話到期清除與 `BuyerDeleted` 在同一個 transaction 把該需求全部附件列設 `deleted_at` 並 `media.MarkDeleted`，重跑結果相同。需求有任何還沒清除訂單個資的接受單（含已取消）時不刪；全部清除後就照刪。
- 訂單個資清除（`procurement.md`「訂單個資清除」）：需求的接受單全部清除時，job 刪除全部附件，不論對話是否還在。
- 鎖順序：附件列排在這兩條路徑既有的鎖之後（`DeleteConversation` 與到期清除：買家送出鎖、run、現行版本、需求、對話列、附件列；`BuyerDeleted`：run、版本、需求、對話、附件列）。清除接受單資料的 job：需求列、接受單列、附件列。回答在送出鎖、現行版本、需求之後插入附件，所以與刪除對話互斥：刪除後的上傳確認掛不上圖。
