# preservation 模組規格

本文是 `preservation` 模組行為的唯一來源。它登記依法保留與證據保全的 hold，讓清除工作在刪除前查得到。所有讀寫方法必須在呼叫端 transaction 內呼叫，由 context 取得連線。

## 1. 公開介面與資料

- 對象三種：證據快照（擁有者 social、im、review、buyer、catalog、seller）、店家（擁有者 seller）、帳號（擁有者 identity）。理由五種：`MEASURE`、`REPORT_CASE`、`AUTHORITY_ORDER`、`MATCH_REVIEW`、`APPEAL`。
- `Place` 對快照放一個不定期 hold；`PlaceSubject` 對店家或帳號放一個指定期限或不定期的 hold。同一鍵重送不改既有列。`CheckPlacement` 只驗輸入與 transaction，不寫入。
- `SetUntil`、`SetIndefinite`、`Release` 以（擁有者、理由）作用在該理由保住的所有對象；`ReleaseSubjectExcept` 解除一個對象上某種理由中、不在保留名單的 hold。
- `HeldSet`、`Unheld` 查快照；`HeldSubjects` 查店家或帳號，可限定理由種類；`HeldParties` 同時查兩者。

## 2. 期限

`until` 為 NULL 是不定期；`until` 晚於查詢時間才算保留。沒有寬限期，也沒有預設期限。到期本身不刪列。證據快照的列在快照刪除時、於同一 transaction 由 `ReleaseSnapshots`（擁有者、快照 ID）刪除；店家與帳號的列只在放置者解除時刪除。

## 3. 交易與鎖

放置、改期、解除都加入呼叫端的 transaction，和造成它的變更一起提交或回滾。本模組在全域模組鎖序排最後。模組不發事件也不訂閱事件。
