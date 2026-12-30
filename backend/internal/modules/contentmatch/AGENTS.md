# contentmatch 模組

## 職責

下架內容的指紋庫（bank）、單一比對入口與分級、比對命中事件與人工放行紀錄。行為規格的唯一來源是 `backend/docs/modules/contentmatch.md`。

## 擁有的資料

schema `contentmatch`（`db/schema.sql`）：`bank_entries` 保存管理員選定的違規圖片的 PDQ、來源快照與原圖 ID、標題、根措施、適用內容種類、處分當下的帳號範圍與措施期限；`match_events` 保存不可變命中快照（含內容識別）；`match_releases` 保存人工放行過的內容、內容識別與放行時已存在的樣本 ID；`image_clearances` 保存「這張圖沒有問題」的判定。這不是證據保全，證據由內容 owner 保存。

## 發布的讀取介面

無 `pub_*`。跨模組讀取走 `Module` 的 `Match`、`SameImageSamples`、`SampleScope`、`SampleActive`、`PriorClearances`、`ContentsAffectedBy`、`MatchEventByID`、`MatchEventsByEntryMeasure`。

## 模組內部結構

- 根套件放 `Module`、`New`、`Migrations`、轉呼叫方法、對外型別別名、分級（`scoring.go`）與清理 job 登記。
- `internal/bank` 是指紋庫與命中事件的 use case；`internal/model` 放對外型別；`internal/store` 是 sqlc 的查詢套件。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。不依賴其他模組；圖片與標題演算法在 `internal/platform/pdq`、`textsim`。

## 不變量

- 寫入方法要求呼叫端的 transaction。守門：`TestWritesRequireTheCallersTransaction`。
- 關聯帳號 ID 是措施建立時的快照；改期只接受較新的 revision，結束設為事件時間，撤銷刪除該措施的條目並保留命中事件。守門：`TestMeasureEventsUpdateAndRevokeBankEntries`、`TestMatchEventRetainedAfterEntryMeasureRevocation`。
- 候選查詢只依查詢時間判斷措施未結束、結束後 180 天與超過保留期，不依賴清理 job。守門：`TestCandidatesApplyMeasureAndRetentionTimeWithoutCleanup`。
- 清理可重跑、分批執行，查詢走索引範圍。守門：`TestCleanupClearsExpiredLinkedAccountsAndDeletesExpiredEntries`、`TestCleanupQueriesUseEndedEntriesIndexRanges`。
- 鎖順序在 `seller` 之後、`catalog` 之前（`internal/platform/lockorder`）。

## 不負責

- 圖片解碼與指紋儲存：`media`。
- 觸發比對、凍結證據與公開阻擋：`catalog`、`social`。
- 待審、措施與人工判定：`moderation`。
- 扣住內容（`match_holds`）：`catalog`、`social`。
- 關聯帳號的計算：`seller`。

## 決策紀錄

沿用的機制與理由在同目錄的 `CARRYOVER.md`。ADR `docs/adr/2026-12-14-content-match-repost-detection.md`、`docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md`。
