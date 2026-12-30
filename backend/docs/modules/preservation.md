# preservation 模組規格

本文是 `preservation` 模組行為的唯一來源。它登記依法保留與證據保全的 hold，讓清除工作在刪除前查得到。所有讀寫方法必須在呼叫端 transaction 內呼叫，由 context 取得連線。

## 1. 公開介面與資料

- 對象三種：證據快照（擁有者 social、im、review、buyer、catalog、seller）、店家（擁有者 seller）、帳號（擁有者 identity）。理由五種：`MEASURE`、`REPORT_CASE`、`AUTHORITY_ORDER`、`MATCH_REVIEW`、`APPEAL`。
- `Place` 對快照放一個不定期 hold；`PlaceSubject` 對店家或帳號放一個指定期限或不定期的 hold。同一鍵重送不改既有列。`CheckPlacement` 只驗輸入與 transaction，不寫入。
- `SetUntil`、`ShortenUntil`、`SetIndefinite`、`Release` 以（擁有者、理由）作用在該理由保住的所有對象；`ReleaseSubjectExcept` 解除一個對象上某種理由中、不在保留名單的 hold。
- 清除前讀取：`UnheldForClearing` 查快照，`HeldPartiesForClearing` 同時查店家與帳號。只供判斷的讀取：`PeekHeldSet`、`PeekHeldSubjects`（可限定理由種類），不取鎖，不得用來決定刪除。

## 2. 期限

`until` 為 NULL 是不定期；`until` 晚於查詢時間才算保留。沒有寬限期，也沒有預設期限。到期本身不刪列。證據快照的列在快照刪除時、於同一 transaction 由 `ReleaseSnapshots`（擁有者、快照 ID）刪除；店家與帳號的列只在放置者解除時刪除。

## 3. 交易與鎖

放置、改期、解除都加入呼叫端的 transaction，和造成它的變更一起提交或回滾。本模組在全域模組鎖序排最後。模組不發事件也不訂閱事件。

保證：登記或延長保留成功回傳之後，不會再有受保留資料的清除在資料庫定案；登記前已定案的，外部刪除（媒體檔案、金流商的收款帳戶）可能稍後才完成。全系統一把交易層級的 advisory lock（ADR `docs/adr/2026-12-30-hold-registry-lock.md`）：

| 操作 | 取鎖 |
|---|---|
| `HeldPartiesForClearing`、`UnheldForClearing` | 共享，之後以下一個語句讀保留；讀保留與刪除要在同一個 transaction |
| `PlaceSubject`、`SetUntil`、`SetIndefinite` | 獨占；呼叫端放在 `db.BeforeCommit` |
| `Place`（快照首次登記，先鎖快照列）、`Release`、`ReleaseSubjectExcept`、`ReleaseSnapshots`、`PeekHeldSet`、`PeekHeldSubjects`、`ShortenUntil`（只把不定期或較晚的期限提早，SQL 條件保證不延長） | 不取 |

登記端取獨占之後不得再等任何列鎖（本模組的 `holds` 除外）；清除端取共享之後可以鎖業務列。兩端死結由最外層 `db.InTx` 重試。同一個交易（含同交易的事件訂閱者與 `BeforeCommit`）不得先取共享再取獨占，執行期追蹤把它記成違規；清除交易裡要改期限的只能用 `ShortenUntil`。
