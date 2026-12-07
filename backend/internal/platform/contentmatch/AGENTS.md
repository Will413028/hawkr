# contentmatch 平台套件

## 職責

平台共用內容指紋 bank、候選查詢、比對事件與 scoring；不擁有待審或執行措施。行為規格唯一來源是 `backend/docs/modules/contentmatch.md`。

## 擁有的資料

schema `contentmatch`。`bank_entries` 保存每個受處分內容圖片的 PDQ、標題、根措施、適用內容種類、處分當下的帳號範圍與措施期限；`match_events` 保存不可變命中快照。這不是證據保全，證據仍由內容 owner 保存。

## 發布的讀取介面

`Candidates` 只回傳適用新內容種類的條目，並以查詢時間區分措施未結束、結束後 180 天及超過保留期；查詢不仰賴清理 job 已執行。行為細節見 `backend/docs/modules/contentmatch.md`。

## 模組內部結構

根套件是公開 API、排程與 job 登記；`db/` 放 schema 與 migration，`internal/store` 放本平台套件的 SQL 存取實作。

## 不變量

- linked account IDs 是措施建立時的快照；措施修訂更新 `ends_at`，措施結束設為事件時間，撤銷刪除該措施的 bank 條目並保留不可變命中事件。
- 結束時間到達時清空 linked account IDs；`ends_at + 180 days` 到達時刪除 bank 條目。清理可重跑，分批執行。
- 所有寫入使用呼叫端 transaction；查詢可在呼叫端 transaction 內使用傳入的 `db.DBTX`。
- `Classify` 與 `BestMatch` 依 D49 的 PDQ、標題 Jaccard 與品質門檻分類；待審期限與生命週期由 seller 擁有。

## 不負責

圖片解碼由 media 負責；來源內容與 KYC 關聯帳號由 seller、catalog、social 負責；待審、措施動作與人工判定由 seller 負責。

## 決策紀錄

D47–D53 與 B4-5g1a 規格見 `backend/docs/plans/2026-11-24-b4-catalog.md`、`backend/docs/plans/2026-11-24-b4-catalog/b4-5g-brief.md`。
