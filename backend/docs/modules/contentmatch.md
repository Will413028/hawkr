# contentmatch 模組規格

本文是 `contentmatch` 模組行為的唯一來源。它保存管理員選定的違規圖片的 PDQ bank、按帳號範圍與內容種類查詢候選，不可變命中事件與人工放行紀錄；`moderation` 擁有待審與判定。寫入方法必須在呼叫端 transaction 內呼叫，所有方法由 context 取得連線。

## 1. 公開介面與資料

- `Register(ctx, Registration)` 在呼叫端 transaction 內保存一張違規圖片的指紋、來源快照與原圖 asset ID、標題、owner 帳號、措施參照、根來源措施、適用的內容種類、當下的關聯帳號 ID 快照及 `ends_at`。輸入的 `ApplicableKinds` 可為空，`Register` 會自動併入條目自身的 `ContentKind`（取聯集）；存入的 `applicable_kinds` 必為非空且只含 `PRODUCT`、`POST`，相同種類去重並排序。唯一鍵 `(measure_id, content_kind, content_id, pdq_hash)` 讓同一措施重送或同一圖片重複引用時只留一筆。
- `MatchesHigh(ctx, Content)` 給存檔用：只以圖片距離回答有沒有高信心命中，不讀樣本文字，成本不隨內文長度增加。候選規則與 `Match` 同一份。
- `Match(ctx, Content, onlyMeasureID)` 給背景工作用，選出來源，唯讀、不取列鎖。有高信心時只在距離最近的樣本之間以標題相似度決定，否則以標題相似度判定低信心；只讀這些樣本的標題。輸入是內容種類、ID、內容識別、帳號、標題與各圖指紋；回傳最佳命中與信心，沒有命中回 `false`。`onlyMeasureID` 非零時只比該措施登記的樣本（回掃用）；另可帶要排除的樣本 ID（解除時的重新比對用）。停用的樣本記 `disabled_at` 與停用它的判錯紀錄 `disabled_by_correction_id`（兩者同時有或同時無）。停用的樣本不是候選（`Match`、`MatchesHigh`、回掃都一樣）。候選只含 `kind = ANY(applicable_kinds)` 的條目：owner 帳號與措施建立時快照的關聯帳號，在措施未結束時都可命中；正常結束後至 `ends_at + 180 days` 僅 owner 可命中；超過期限不回傳。條件完全依查詢時間運算，不依賴清理 job 已執行。這份內容（種類、ID、內容識別）人工放行過時，放行紀錄列出的樣本排除，其他照比。各圖指紋帶 asset ID，命中另帶 `ContentAssetID`：這份內容裡最接近樣本的那張圖。
- `RecordRelease(ctx, matchEventID)` 在呼叫端 transaction 內依命中事件寫放行紀錄 `match_releases`（內容種類、ID、內容識別、帳號、`sample_ids`）：當下看得到、適用該帳號與內容種類的樣本 ID；重複放行取聯集。存 ID 集合而不是序號界線：另一帳號的登記不受放行交易的帳號鎖阻擋，較早取號、較晚 commit 的樣本會被界線蓋掉。放行後不重新比對：放行後才 commit 的樣本由它那次登記的回掃處理，回掃不跳過待審中的內容，處置前取重刊帳號的店家鎖（`moderation.md` §9），與放行交易互斥。
- `RegisterViolating(ctx, ViolatingImages)` 是 `catalog`、`social` 登記違規圖片的共同流程：依管理員的選擇挑可偵測的圖，重新確認時先對齊，再逐張 `Register`。擁有者只讀快照、轉成圖片清單、提供標題與關聯帳號。
- `AlignContentSamples(ctx, measureID, kind, contentID, keep, applicableKinds)` 讓該措施這份內容的樣本對齊選擇：刪掉指紋不在 `keep` 的，保留其餘的列與 ID、改成新的適用種類，回傳保留的指紋與種類是否擴大。只在重新確認時、鎖內容之前呼叫；新處分沒有舊樣本，鎖住內容後只新增（全域鎖序）。`SampleActive(ctx, entryID)`（樣本存在且未停用）供處分前在鎖內重讀；對齊時保留下來的停用樣本重新啟用，視同有新登記而排回掃。
- `SampleScope(ctx, measureID)` 回傳該措施樣本涵蓋的帳號（owner 與關聯帳號快照）與適用內容種類。
- `RecordMatchEvent(ctx, MatchEventInput)` 在呼叫端 transaction 內寫入一次候選命中，保留新內容與候選條目的快照、命中時的 entry measure、根來源 measure、PDQ 距離、標題 Jaccard 與時間。事件的 `bank_entry_id` 不設外鍵，因此 bank 條目撤銷或期限清除後仍保留。Go 沒有更新或刪除事件的介面；`MatchEventsByEntryMeasure` 依 entry measure 讀取事件，`MatchEventByID` 依事件 ID 讀取不可變快照。
- 分級是純計算：指紋品質須大於 49；PDQ 距離不超過 17 為高信心；18–31 且標題 Jaccard 至少 0.50 為低信心；其餘不命中。最佳命中依信心、PDQ 距離、標題相似度與候選 ID 決勝。標題相似度每個候選只在圖片距離不超過 31 時算一次。`Classify` 是公開函式，`moderation` 以命中的距離與相似度分級。
- `UpdateMeasureEndsAt` 依措施 revision 更新 bank 的 `ends_at`；舊 revision 不覆蓋新值。`EndMeasure` 將期限設成 `MeasureEnded.OccurredAt`。自然到期不依賴事件，直接由 `ends_at` 推導。`RevokeMeasure` 刪除該措施自己的 bank 條目，不修改 `moderation` 的待審；不可變命中事件保留。

- 同一張圖：以命中事件記下的命中樣本指紋（`match_events.entry_pdq_hash`，樣本清掉後仍在）為準，列出啟用中、owner 帳號屬於「命中樣本的 owner 與其關聯帳號」且距離不超過高信心上限（17）的樣本。命中樣本已刪除時帳號範圍退回命中來源措施的帳號與該次內容的帳號。
- `DisableSamples`、`EnableSamples` 只寫 `bank_entries.disabled_at`，樣本列不刪。
- 「這張圖沒有問題」的判定存 `image_clearances`（指紋、帳號範圍、管理員、時間、撤回時間與撤回者），對樣本不設外鍵，來源措施撤銷後仍在。判定只用於提示：選圖時，距離不超過 17 且帳號在範圍內的未撤回判定回最近一次的時間，圖仍可選，新登記的樣本照常比對。判定沒有保存期限、清理排程不刪：它只含指紋、帳號 ID 與管理員 ID，不含圖片；只要同一批帳號可能再被下架同一張圖，提示就有用；撤回只能由管理員做（`ReactivateSamples`，樣本已不存在也可撤回）。

## 2. 指紋登記與措施生命週期

- 只有管理員選定的圖片成為樣本：直接下架、案件下架、確認待審時，`moderation` 在措施 transaction 內呼叫內容擁有者的 `RegisterViolatingImages`，擁有者先凍結內容，再從證據快照讀 PDQ、品質與標題（商品標題或貼文本文）。自動下架不登記，確認時才登記。缺指紋或品質不大於 49 的圖可以選、照記，但不登記。catalog 只登記 `PRODUCT`，social 只登記 `POST`。entry 的根來源取 `DerivedFromMeasureID`（若有）或該措施自身；`applicable_kinds` 由主要認定的政策類別對 `PRODUCT`、`POST` 的適用性計算，並由 `Register` 與條目自身的內容種類取聯集。回掃只在有登記樣本時排。
- 關聯帳號 ID 由 seller 的 `MeasureLinkedAccountIDs` 以措施 owner 當下的 `account_identity_hashes` 計算，查詢重用 `seller.identity_hash_hits` 與 `LinkedAccountHits` 同一套 keyed hash 比對規則。`contentmatch` 存下當下快照；之後的 KYC 變化不回溯改寫 bank 條目。
- `moderation` 在處分 transaction 內直接呼叫：改結束時間時 `UpdateMeasureEndsAt`（只接受較新的 revision），提前結束時 `EndMeasure`，撤銷時 `RevokeMeasure`。措施正常到期後不需事件，時間條件進入 180 天 owner-only 保留期。
- 所有上述寫入加入 owner 措施建立或變更的 transaction。contentmatch 在全域模組鎖序中排在 `seller` 之後、`catalog` 之前；bank 初次登記使用 `ON CONFLICT DO NOTHING`，不更新已存在的 bank 列。

### 2.1 圖片選擇

- 有圖的商品與貼文：直接下架、案件下架、確認待審必帶所選原圖或「沒有違規圖片」，其他情況帶了拒收；不屬於該內容或重複的 ID 拒收。
- 選擇記在 `moderation.measure_contents.violating_asset_ids`（NULL 不適用，空陣列沒有違規圖片）；選擇算入 request hash，順序無關。重新確認覆寫選擇並對齊樣本：以指紋判斷（兩張原圖同指紋時任一張被選就留），仍被選的保留原列與原 ID（放行紀錄因此仍有效），沒被選的刪除，之後再選回來算新樣本；仍被選而停用中的重新啟用。有新登記或適用種類擴大才排回掃。
- 版本：直接下架比內容識別，案件下架與確認待審比快照 ID；擁有者鎖住內容後核對，不符回版本衝突、不寫入。選圖的案件下架要帶 `submission`；沿用既有下架不收選擇。
- `moderation` 的 `GetTakedownImages` 回內容識別與各圖（能否偵測重貼），權限同建立措施。

## 3. 清理與期限

- `contentmatch.cleanup_expired_bank_entries` 每 15 分鐘排程，啟動時也執行；每輪分批清空 `ends_at <= at` 且仍在保留期內條目的 `linked_account_ids`，並刪除 `ends_at + 180 days <= at` 的條目。
- 同一輪也分批刪除 `sample_ids` 裡的樣本都已不存在的放行紀錄。清理每次最多處理 1000 筆清空與 1000 筆刪除。重跑不改變結果，持續排程會收斂；候選查詢在清理前後都使用相同時間條件。
- `bank_entries` 只存圖片指紋、owner 與關聯帳號快照、標題及措施期限，不是證據副本或 preservation holder。原始 owner 證據照 catalog、social 與 preservation 的規則保存。

## 4. 不負責

- 圖片解碼、PDQ 產生、品質計算與資產保存：media。
- media 指紋、觸發比對與公開阻擋：`catalog`、`social`。
- 待審與判定：`moderation`；待辦來源：`reviewqueue`。
