# procurement 規格：單位、數量、規格與成交前預覽

`backend/docs/modules/procurement.md` 的延伸；「§n」指該檔的節。

- 單位是 `hawkr.common.v1alpha1.Unit`，儲存代碼是 `PIECE`、`SET`、`BOX`、`PACK`、`PAIR`、`KILOGRAM`、`METER`（DB CHECK 列出允許值），顯示文字在共用文案目錄。買家講數量而這段需求從沒提過任何單位時用 `PIECE`，不另外發問；提過清單外的單位之後不補預設，單位留空由問題卡問；清單外的單位不寫入，以問題卡請買家從清單選。
- 規格（`spec`）是需求版本的選填欄位（500 字元）：品牌、型號、尺寸、顏色、材質抽到規格，品項只放東西本身。缺規格時問一次、可略過。規格進賣家可見內容與 hash，內容是純文字，網址不做成連結。換品項而這次沒帶新規格時清掉舊規格，「略過規格」也一併作廢。
- 回價的數量是正整數，單位沿用發布的需求版本，賣家不填；沒有計價基準與單位換算。`outside_buyer_requested_range` 是「貨款」對「單價區間 × 供貨數量」的整數比較。
- 直接回答數量填小數和抽取路徑一樣：成功，`rejected` 記 `QUANTITY_NOT_INTEGER`，同時選的單位照樣寫入。
- `PreviewQuoteCheckout`（買家唯讀，`quote.PreviewCheckout`）：輸入是需求、回價與期望版本。回店家卡、品項、規格、數量與單位、貨款、運費、稅額、總額、處理天數、有效期、送達地區、可否接受、付款公開金鑰（與 `PreviewCheckout` 同一個設定來源）、賣家可見內容 hash 與版本。可否接受和 `AcceptSellerQuote` 走同一段判斷（`quote.judge`，同樣的鎖，不寫任何東西）：不可接受仍回資料與 `QuoteAcceptability`；不存在、不屬於本人、沒有這個版本或對話已刪除回 NOT_FOUND。不檢查收件地址與營運日曆（那兩項在接受時才有輸入）。
