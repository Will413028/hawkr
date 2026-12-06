# contentmatch 平台套件規格

本文是 `platform/contentmatch` 行為的唯一來源。它保存內容下架圖片的 PDQ bank、按帳號範圍與內容種類查詢候選、不可變命中事件及供營運審核的命中列；本步不做指紋比對、措施動作或人工待審結案。

## 1. 公開介面與資料

- `Register(ctx, q, Registration)` 在呼叫端 transaction 內保存一張被下架圖片的指紋、標題、owner 帳號、措施參照、根來源措施、適用的內容種類、當下的關聯帳號 ID 快照及 `ends_at`。輸入的 `ApplicableKinds` 可為空，`Register` 會自動併入條目自身的 `ContentKind`（取聯集）；存入的 `applicable_kinds` 必為非空且只含 `PRODUCT`、`POST`，相同種類去重並排序。唯一鍵 `(measure_id, content_kind, content_id, pdq_hash)` 讓同一措施重送或同一圖片重複引用時只留一筆。
- `Candidates(ctx, q, at, accountID, kind)` 是唯讀查詢，只回傳 `kind = ANY(applicable_kinds)` 的條目。owner 帳號與措施建立時快照的關聯帳號，在措施未結束時都可命中；正常結束後至 `ends_at + 180 days` 僅 owner 可命中；超過期限不回傳。條件完全依 `at` 運算，不依賴清理 job 已執行。
- `RecordMatchEvent(ctx, q, MatchEventInput)` 在呼叫端 transaction 內寫入一次候選命中，保留新內容與候選條目的快照、命中時的 entry measure、根來源 measure、PDQ 距離、標題 Jaccard 與時間。事件的 `bank_entry_id` 不設外鍵，因此 bank 條目撤銷或期限清除後仍保留。Go 沒有更新或刪除事件的介面；`MatchEventsByEntryMeasure` 依命中的措施讀取事件，供 g1c-3 重開相關待審。
- `OpenReview(ctx, q, ReviewInput)` 在呼叫端 transaction 內建立 `OPEN` 待審列。`due_at` 由 `platform/bizcalendar` 自建立日往後加兩個工作天；行事曆未涵蓋期限時回錯誤並回滾。
- `UpdateMeasureEndsAt` 依措施 revision 更新 bank 的 `ends_at`；舊 revision 不覆蓋新值。`EndMeasure` 將期限設成 `MeasureEnded.OccurredAt`。自然到期不依賴事件，直接由 `ends_at` 推導。`RevokeMeasure` 在同 transaction 將該措施的 OPEN review 設為 `RELEASED`、`resolution_cause = BANK_ENTRY_REVOKED`、結案時間設成事件時間，再刪除該措施自己的 bank 條目；已結案 review 不改狀態，bank 參照由 FK 清空，命中事件保留。
- `match_reviews` 保存 `match_review_id`、可空的 bank 條目參照、命中內容種類與 ID、owner 帳號、PDQ 距離、標題 Jaccard、`due_at`、狀態、建立與結案時間、結案原因及人工結案者。狀態只允許 `OPEN`、`RELEASED`、`CONFIRMED`；系統撤銷結案只允許 `BANK_ENTRY_REVOKED` 且沒有 admin ID，人工結案的原因為 NULL 並記正數 admin ID。結案 RPC 在 B4-5g1c。
- `contentmatch.pub_review_items(at)` 只發布 `created_at <= at` 的 OPEN 列；它帶出 `match_review_id`、bank 參照、命中欄位、owner、分數、建立時間與期限，交給 reviewqueue 排序。後台 subject 是 `match_review_id`。

## 2. 指紋登記與措施生命週期

- catalog 只登記 `PRODUCT`，social 只登記 `POST`。兩者在 seller 的 `MeasureCreated` transaction 內，對每張被下架內容的公開圖片讀取 media 指紋；指紋缺失或品質不大於 49 時略過。標題採措施建立時的商品標題或貼文本文。entry 的根來源取 `DerivedFromMeasureID`（若有）或該措施自身；`applicable_kinds` 由主要認定的政策類別對 `PRODUCT`、`POST` 的適用性計算，並由 `Register` 與條目自身的內容種類取聯集。
- 關聯帳號 ID 由 seller 的 `MeasureLinkedAccountIDs` 以措施 owner 當下的 `account_identity_hashes` 計算，查詢重用 `seller.identity_hash_hits` 與 `LinkedAccountHits` 同一套 keyed hash 比對規則。contentmatch 存下當下快照；之後的 KYC 變化不回溯改寫 bank 條目。
- `MeasureRevised` 只接受較新的 revision 並更新 `ends_at`；`MeasureEnded` 把 `ends_at` 設為事件時間；`MeasureRevoked` 依上列順序結案 OPEN review 並刪除 bank 條目。措施正常到期後不需事件，時間條件進入 180 天 owner-only 保留期。
- 所有上述寫入加入 owner 措施建立或變更的 transaction。contentmatch 在全域模組鎖序中排在最後的 `preservation` 之前；措施訂閱者先登記 bank、再建立證據 hold。bank 初次登記使用 `ON CONFLICT DO NOTHING`，不更新已存在的 bank 列。

## 3. 清理與期限

- `contentmatch.cleanup_expired_bank_entries` 每 15 分鐘排程，啟動時也執行；每輪分批清空 `ends_at <= at` 且仍在保留期內條目的 `linked_account_ids`，並刪除 `ends_at + 180 days <= at` 的條目。
- 清理每次最多處理 1000 筆清空與 1000 筆刪除。重跑不改變結果，持續排程會收斂；候選查詢在清理前後都使用相同時間條件。
- `bank_entries` 只存圖片指紋、owner 與關聯帳號快照、標題及措施期限，不是證據副本或 preservation holder。原始 owner 證據照 catalog、social 與 preservation 的規則保存。

## 4. 不負責

- 圖片解碼、PDQ 產生、品質計算與資產保存：media。
- 指紋比對、標題 Jaccard 計算、命中門檻、是否建待審與措施動作：B4-5g1c。
- 待審放行或確認的 Connect RPC：B4-5g1c。
