# contentmatch 模組規格

本文是 `contentmatch` 模組行為的唯一來源。它保存內容下架圖片的 PDQ bank、按帳號範圍與內容種類查詢候選，不可變命中事件與人工放行紀錄；`moderation` 擁有待審與判定。寫入方法必須在呼叫端 transaction 內呼叫，所有方法由 context 取得連線。

## 1. 公開介面與資料

- `Register(ctx, Registration)` 在呼叫端 transaction 內保存一張被下架圖片的指紋、標題、owner 帳號、措施參照、根來源措施、適用的內容種類、當下的關聯帳號 ID 快照及 `ends_at`。輸入的 `ApplicableKinds` 可為空，`Register` 會自動併入條目自身的 `ContentKind`（取聯集）；存入的 `applicable_kinds` 必為非空且只含 `PRODUCT`、`POST`，相同種類去重並排序。唯一鍵 `(measure_id, content_kind, content_id, pdq_hash)` 讓同一措施重送或同一圖片重複引用時只留一筆。
- `MatchesHigh(ctx, Content)` 給存檔用：只以圖片距離回答有沒有高信心命中，不讀樣本文字，成本不隨內文長度增加。候選規則與 `Match` 同一份。
- `Match(ctx, Content, onlyMeasureID)` 給背景工作用，選出來源，唯讀、不取列鎖。有高信心時只在距離最近的樣本之間以標題相似度決定，否則以標題相似度判定低信心；只讀這些樣本的標題。輸入是內容種類、ID、內容識別、帳號、標題與各圖指紋；回傳最佳命中與信心，沒有命中回 `false`。`onlyMeasureID` 非零時只比該措施登記的樣本（回掃用）。候選只含 `kind = ANY(applicable_kinds)` 的條目：owner 帳號與措施建立時快照的關聯帳號，在措施未結束時都可命中；正常結束後至 `ends_at + 180 days` 僅 owner 可命中；超過期限不回傳。條件完全依查詢時間運算，不依賴清理 job 已執行。這份內容（種類、ID、內容識別）人工放行過時，來源序號不大於放行界線的候選排除，其他照比。命中另帶 `SamplesThrough`：這次讀到的候選中最大的來源序號。
- `RecordRelease(ctx, matchEventID)` 在呼叫端 transaction 內依命中事件寫放行紀錄 `match_releases`（內容種類、ID、內容識別、帳號、界線 `samples_through`）；重複時取較大的界線。來源序號 `source_seq` 在根來源第一次登記樣本時取號，同一根來源後來的樣本沿用。
- `MeasuresSampledAfterEvent(ctx, matchEventID)` 回傳對該內容適用、來源序號大於事件界線的措施 ID。
- `SampleScope(ctx, measureID)` 回傳該措施樣本涵蓋的帳號（owner 與關聯帳號快照）與適用內容種類。
- `RecordMatchEvent(ctx, MatchEventInput)` 在呼叫端 transaction 內寫入一次候選命中，保留新內容與候選條目的快照、命中時的 entry measure、根來源 measure、PDQ 距離、標題 Jaccard 與時間。事件的 `bank_entry_id` 不設外鍵，因此 bank 條目撤銷或期限清除後仍保留。Go 沒有更新或刪除事件的介面；`MatchEventsByEntryMeasure` 依 entry measure 讀取事件，`MatchEventByID` 依事件 ID 讀取不可變快照。
- 分級是純計算：指紋品質須大於 49；PDQ 距離不超過 17 為高信心；18–31 且標題 Jaccard 至少 0.50 為低信心；其餘不命中。最佳命中依信心、PDQ 距離、標題相似度與候選 ID 決勝。標題相似度每個候選只在圖片距離不超過 31 時算一次。`Classify` 是公開函式，`moderation` 以命中的距離與相似度分級。
- `UpdateMeasureEndsAt` 依措施 revision 更新 bank 的 `ends_at`；舊 revision 不覆蓋新值。`EndMeasure` 將期限設成 `MeasureEnded.OccurredAt`。自然到期不依賴事件，直接由 `ends_at` 推導。`RevokeMeasure` 刪除該措施自己的 bank 條目，不修改 `moderation` 的待審；不可變命中事件保留。

## 2. 指紋登記與措施生命週期

- catalog 只登記 `PRODUCT`，social 只登記 `POST`。兩者在 `moderation` 建立措施的 transaction 內（`ApplyTakedown`），對每張被下架內容的公開圖片讀取 media 指紋；指紋缺失或品質不大於 49 時略過。標題採措施建立時的商品標題或貼文本文。entry 的根來源取 `DerivedFromMeasureID`（若有）或該措施自身；`applicable_kinds` 由主要認定的政策類別對 `PRODUCT`、`POST` 的適用性計算，並由 `Register` 與條目自身的內容種類取聯集。
- 關聯帳號 ID 由 seller 的 `MeasureLinkedAccountIDs` 以措施 owner 當下的 `account_identity_hashes` 計算，查詢重用 `seller.identity_hash_hits` 與 `LinkedAccountHits` 同一套 keyed hash 比對規則。`contentmatch` 存下當下快照；之後的 KYC 變化不回溯改寫 bank 條目。
- `moderation` 在處分 transaction 內直接呼叫：改結束時間時 `UpdateMeasureEndsAt`（只接受較新的 revision），提前結束時 `EndMeasure`，撤銷時 `RevokeMeasure`。措施正常到期後不需事件，時間條件進入 180 天 owner-only 保留期。
- 所有上述寫入加入 owner 措施建立或變更的 transaction。contentmatch 在全域模組鎖序中排在 `seller` 之後、`catalog` 之前；措施訂閱者先登記 bank、再建立證據 hold。bank 初次登記使用 `ON CONFLICT DO NOTHING`，不更新已存在的 bank 列。

## 3. 清理與期限

- `contentmatch.cleanup_expired_bank_entries` 每 15 分鐘排程，啟動時也執行；每輪分批清空 `ends_at <= at` 且仍在保留期內條目的 `linked_account_ids`，並刪除 `ends_at + 180 days <= at` 的條目。
- 同一輪也分批刪除界線以內已經沒有任何適用該帳號的 bank 條目的放行紀錄。清理每次最多處理 1000 筆清空與 1000 筆刪除。重跑不改變結果，持續排程會收斂；候選查詢在清理前後都使用相同時間條件。
- `bank_entries` 只存圖片指紋、owner 與關聯帳號快照、標題及措施期限，不是證據副本或 preservation holder。原始 owner 證據照 catalog、social 與 preservation 的規則保存。

## 4. 不負責

- 圖片解碼、PDQ 產生、品質計算與資產保存：media。
- media 指紋、觸發比對與公開阻擋：`catalog`、`social`。
- 待審與判定：`moderation`；待辦來源：`reviewqueue`。
