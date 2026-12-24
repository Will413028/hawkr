# 步驟 6c 設計：限制與保留每個來源一列

依據：`docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md`。本稿寫 ADR 與計畫沒有寫到的部分。未上線，沒有資料搬移與相容性約束。

## 為什麼要做

步驟 11 會把處分與來函搬出 `seller`。能力判斷、曝光、開店、清除現在都直接從 `seller.measures`、`measure_requests`、`authority_orders` 推算，搬走之後 `seller` 就讀不到。所以限制與保留要先成為擁有者自己的資料，由上層呼叫方法寫入。

## 限制

- 新表 `seller.restrictions`：`id`、`account_id`、`kind`（`SUSPENDED`、`TERMINATED`）、`source_kind`（目前只有 `MEASURE`）、`source_id`（文字）、`affects_identity`、`starts_at`、`ends_at`、`lifted_at`。`(source_kind, source_id, kind)` 唯一。解除是寫 `lifted_at`，不刪列。
- 不放 `store_id`：沒有只限一間店的需求，現況就是同一帳號的店一起受限；出現需求時再加欄位與範圍判斷。
- 舊 gateway 需要的依據、終止事由、風險類型另放 `legacy_basis`、`legacy_termination_ground`、`legacy_risk_ground`，唯一讀取者是 `internal/legacy/sellerreason`，隨它退場刪除。沒有讀取者的認定類別不帶。
- 生效：`starts_at <= at`、`lifted_at` 空、`ends_at` 空或晚於 `at`。只有一個定義（SQL 函式），Go 端不再有第二份時間判斷。
- 寫入：處分建立、改期、撤銷、隨關店結束時，在同一個交易呼叫 `seller` 內部的限制方法。警告與內容下架不產生限制。處分仍是「決定」的紀錄，限制是「效果」的紀錄。兩者的起訖時間只由同一個方法在同一個交易寫入，並有測試比對兩份一致。
- 改讀限制：能力判斷、曝光、開店、重開、推進關店的對帳、`account_sanction_lifted_at`（改讀 `lifted_at` 與 `ends_at`）、審查佇列中「帳號目前是否受限」的條件、後台清單的停權篩選。
- 留在處分：處分列表的狀態與「尚未生效」、解除申請與處分複查這類審查處分本身的項目。
- 身分比對：`measure_identities` 改成掛在限制上，只看 `affects_identity` 且生效中的限制。
- 帳號停權留在 `identity`，不複製進這張表（ADR）。
- 鎖：新增任何一種限制與開店都先鎖 `identity` 帳號列，再鎖店家列，兩者不會交錯。沒有開過店的帳號也能有限制列；`measures.store_id` 仍必填，後台從未開店的帳號下終止處分由步驟 11 提供入口。

## 停權事件

`suspension_periods` 剩下的唯一用途是記得「停權事件已發、還沒發解除」以及提供通知的冪等鍵。改成 `stores.suspension_id`（UUID，可空）：從不受限變成受限時產生並發 `StoreSuspended`，全部限制解除時清空並以同一個 ID 發 `StoreUnsuspended`。事件與通知的 `PeriodID` 改成 `SuspensionID`。每小時對帳照舊，一個帳號失敗不擋其他帳號。掛在目前的店；沒有目前的店時沿用已掛著的那間；開新店時舊的結束、新的開始；沒有店的帳號不發事件。

## 保留

- `preservation.holds` 的鍵：`subject_kind`（`EVIDENCE_SNAPSHOT`、`STORE`、`ACCOUNT`）、`owner_module`、`subject_id`（文字）、`holder_kind`、`holder_id`。`STORE` 的擁有者固定是 `seller`，`ACCOUNT` 固定是 `identity`，由 CHECK 限制。holder 新增 `APPEAL`。
- `STORE`、`ACCOUNT` 的列依下表寫入，一律在該交易的事件全部發布之後才寫（`preservation` 是最後一鎖）：

| 事件 | 保留列 |
|---|---|
| 登記來函 | 指名帳號：`ACCOUNT` 一列；指名店家：`STORE` 一列；`until` 是來函期限 |
| 延長來函 | 改 `until` |
| 撤銷來函 | 刪該來函的列 |
| 終止處分成立 | 該帳號每間店 `STORE` 一列，holder 是處分，`until` 是生效日加申覆期 |
| 終止改期 | 依新的生效日改 `until` |
| 終止撤銷（含連帶撤銷） | 刪該處分的列 |
| 對終止提出申覆 | 該帳號，以及由它衍生的關聯終止的帳號，每間店 `STORE` 一列，holder 是申覆，無期限 |
| 申覆期間新增衍生的關聯終止 | 替新帳號補上來源申覆的列 |
| 申覆裁定或撤回 | 先算完重開計畫，再刪該申覆的列 |

- 重開店家的判斷只看 holder 是申覆的保留，來函保留不影響能否重開（現行規則）。
- 清除 `STORE` 時檢查該店與其帳號兩種對象。
- `Place` 對店家與帳號必須傳期限（可明確表示無期限）；證據快照的 `Place` 維持原行為。
- 登記來函時，個資已清除的帳號要一併記下並在後台顯示，比照店家現有的 `authority_order_prepurged_stores`。

## 交錯

- `ACCOUNT` 與 `STORE` 的保留：新增方先鎖 `identity` 帳號列，再鎖該帳號的店家列。清除端鎖其中一種，再以新語句不上鎖讀保留。`seller` 鎖店家列，帳號個資的清除鎖帳號列。
- `identity` 的 `LockAccount`、`ShareLockAccount` 現在遇到已刪除的帳號會回成功卻沒有鎖。改成一律鎖到列，是否已刪除當成回傳值。
- 身分雜湊到期清除現在完全沒有鎖，改成先鎖店家列。
- 證據快照的保留到期後被延長：延長時由擁有快照的模組先依 ID 順序鎖該來函應保留的快照，再改期限；缺少的快照逐筆回報。清除端維持鎖快照後不上鎖讀保留；保留列只在快照刪除時一起刪。

## 帳號個資（6c-3，範圍待 Will 決定）

現況：刪帳號的交易與 `BuyerDeleted`、`AccountDeleted` 的訂閱者直接清資料（`buyer`、`cart`、`coupon`、`crm`、`social`、`review`、`im`、`assistant`、`procurement`、`moderation`、`ordering`、`notification`），全都不看保留。讓每個模組各自檢查，漏一個就會清掉該保留的資料。

改成把「刪除」與「清除」分開，保留只在一處檢查：
- 刪除：立即。不能登入、session 與角色清掉、對外看不到、待辦的互動停止。沿用 `AccountDeleted`、`BuyerDeleted`。
- 清除：`identity` 鎖帳號列後讀保留，沒有保留才發新事件 `AccountErasable`，並記 `erasable_at`。沒有保留時和刪除在同一個交易；有保留時由定期 job 在保留全部解除後發。所有清資料的訂閱者改訂這個事件，`buyer` 刪地址、頭像、收藏等也移過來。
- 事件發出之後才登記的來函，記為「登記時已清除」。
- 不因刪帳號、而是依時間到期的清除（訂單完成後的收件資料等）另外檢查買賣雙方帳號與店家的保留。
- 保留中的已刪除帳號，email 不影響別人註冊或自動連結；`accounts_deleted_check` 一起改。

業界：保留是累加的，解除一個不影響另一個（Google Vault <https://support.google.com/vault/answer/7664657>）；帳號刪除而有保留時，資料轉成不可登入但留存的狀態，保留全部解除後才刪（Microsoft Purview <https://learn.microsoft.com/en-us/purview/inactive-mailboxes-in-office-365>）；法律保留與保存期限各自獨立（S3 Object Lock <https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html>）。

## 刪除

`suspension_periods`、`effective_measures`、`identity_effect_measures`、`StoreHolds`、`RetireDueStores` 內讀 `measures` 的條件、Go 端第二份生效判斷。`contentmatch` 自己的措施投影只管內容下架，不在範圍。

## 分段

1. 6c-1 限制與停權事件。
2. 6c-2 保留的鍵、店家與帳號對象、交錯。
3. 6c-3 刪除與清除分成兩個事件，清除遵守保留。

## 沿用盤點

| 機制 | 決定 |
|---|---|
| 每小時對帳推進到期與預告終止 | 保留：判斷依時鐘即時正確，對帳只補事件 |
| 保留登記集中在 `preservation` | 保留：ADR 2026-12-14 |
| 以列鎖防交錯，不用 advisory lock | 保留：ADR 2026-12-24；要鎖的列本來就存在 |
| 同一帳號所有店家一起受限 | 保留；重新評估：出現只限一間店的需求 |
| 身分雜湊快照與剪除 | 保留，改掛限制；限制失效時剪除 |
| 到期與終止生效的排程 job | 保留：準時補事件，每小時對帳兜底 |
| 證據清除以 `SKIP LOCKED` 認領 | 保留：清除可以跳過正在被保存的快照 |
| `owner_module` 欄 | 保留：同一個快照識別碼空間分屬五個模組；店家與帳號由 CHECK 固定 |
| 處分與限制各存一份起訖 | 保留到步驟 11：決定與效果分屬兩個模組；測試比對一致 |
