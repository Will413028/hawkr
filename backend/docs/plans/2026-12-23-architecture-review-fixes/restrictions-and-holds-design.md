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
| 店家因終止而關閉 | 該店每個有效的終止處分一列 `STORE`，holder 是處分，`until` 是生效日加申覆期；賣家自己關的店不寫（現行規則：只看關店後 30 天） |
| 對已因終止關閉的店再成立終止 | 同上，補一列 |
| 終止撤銷（含連帶撤銷） | 先算完重開計畫，再刪該處分的列；該帳號的店上不再有對應待處理申覆的 `APPEAL` 列也刪（來源申覆還在審、只撤銷關聯終止時） |
| 預告終止隨關店結束 | 它是這次關店的原因：店上留它的列到申覆期滿；還沒生效就結束：刪它的列 |
| 對終止提出申覆 | 該帳號，以及由它衍生的關聯終止的帳號，每間店 `STORE` 一列，holder 是申覆，無期限 |
| 申覆期間新增衍生的關聯終止 | 替新帳號補上來源申覆的列 |
| 申覆待處理時開新店 | 同一交易替新店補 `STORE` 列；範圍是該帳號有效終止處分及其來源處分的待處理申覆 |
| 申覆裁定 | 先算完重開計畫，再刪該申覆的列；處分撤銷而由系統結案的申覆，由終止撤銷那一列一併清掉 |

- 重開店家：holder 是處分或申覆的保留代表還沒到可退場的時候，仍可重開；來函保留不算（現行規則）。
- 清除 `STORE` 時檢查該店與其帳號兩種對象。
- `Place` 對店家與帳號必須傳期限（可明確表示無期限）；證據快照的 `Place` 維持原行為。
- 登記來函時，個資已清除的帳號要一併記下並在後台顯示，比照店家現有的 `authority_order_prepurged_stores`。

## 交錯

- `ACCOUNT` 與 `STORE` 的保留：新增方先鎖 `identity` 帳號列，再鎖該帳號的店家列。清除端鎖其中一種，再以新語句不上鎖讀保留。`seller` 鎖店家列，帳號個資的清除鎖帳號列。
- `identity` 的 `LockAccount`、`ShareLockAccount` 現在遇到已刪除的帳號會回成功卻沒有鎖。改成一律鎖到列，是否已刪除當成回傳值。
- 身分雜湊到期清除現在完全沒有鎖，改成先鎖店家列。
- 證據快照的保留到期後被延長：延長時由擁有快照的模組先依 ID 順序鎖該來函應保留的快照，再改期限。`AuthorityOrderHoldExtended` 帶上商品名單，擁有者比對後回報缺少的；店家延長時不另外記錄：已清除的店由既有涵蓋狀態推導出 `PURGED_AFTER_HOLD_ENDED`，後台在來函上顯示（帳號個資的清除紀錄屬 6c-3）。清除端維持鎖快照後不上鎖讀保留；保留列只在快照刪除時一起刪。

## 帳號個資（6c-3；範圍 Will 2026-12-25 決定：保留這個帳號的所有資料，D13）

現況：刪帳號的交易與 `BuyerDeleted`、`AccountDeleted` 的訂閱者直接清資料（`buyer`、`cart`、`coupon`、`crm`、`social`、`review`、`im`、`assistant`、`procurement`、`moderation`、`ordering`、`notification`），全都不看保留。讓每個模組各自檢查，漏一個就會清掉該保留的資料。

改成把「刪除」與「清除」分開，因刪帳號而起的清除只在一處檢查保留：
- 刪除：立即。`AccountDeleted`、`BuyerDeleted`、`BuyerDeletionRequested` 的訂閱者只做停用：不能登入、對外看不到、停止互動、作廢優惠券、刪裝置 token。
- 放行清除：刪除交易只入列一個工作，沒有保留時也走這條路，只有一條路徑。工作在自己的交易鎖帳號列、讀保留；沒有保留就寫 `accounts.erasable_at` 並發 `AccountErasable`；有保留就不動，由定期 job 重試。不和刪除同交易，否則會先鎖 `notification` 再鎖 `cart`，違反鎖順序。
- 清除：`buyer` 訂閱 `AccountErasable`，在 `buyers` 記下可清除並發 `BuyerErasable`（帶買家 ID）；以買家為鍵的模組訂閱後者。清除端一律入列自己的 job。
- 補清 job（`review`、`social`、`im`、`crm`、`notification`、`buyer`）改讀「可清除」的狀態，不再讀「已停用」或「已關閉」。`pub_inactive_buyers`、`pub_closed_buyers` 只用來決定對外隱藏。
- `buyer.cleanup_pii` 的 30 天等待取消：清除只有 `erasable_at` 一個起點。
- 依時間到期、和刪帳號無關的清除，在共用的清除入口宣告保留政策（檢查哪些對象，或不檢查與理由）；測試擋下沒有宣告的 job。開工時逐一填表：`ordering` 收件資料、`assistant` 過期對話、`moderation.purge_expired_reports`、`notification.retention_sweep`、`delegation.purge_audit_logs`、`cart.expire`、`social.cleanup_views`、`seller` 身分雜湊。
- 守門：清資料的程式不得訂閱停用事件，清除 job 不得讀停用狀態。
- 放行之後才登記的來函，記為「登記時已清除」。
- 來函只指名店家時，店主的帳號資料照常清除，店家資料留著。
- 共有資料（訂單、對話、評價）：買賣雙方的帳號或店家任一方被保留就不清，不分觸發原因是刪帳號或到期（Will 2026-12-25）。由持有共有資料的模組在清除那一筆時檢查另一方，沒清的由補清 job 重試；和到期清除共用同一個檢查入口。
- 保留期間使用者自己刪改的資料不另存舊版本（Will 2026-12-25）。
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
| 身分雜湊快照與剪除 | 保留，改掛限制；限制失效時剪除，帳號或店家被保留時不剪除，解除後由對帳補剪 |
| 到期與終止生效的排程 job | 保留：準時補事件，每小時對帳兜底 |
| 證據清除以 `SKIP LOCKED` 認領 | 保留：清除可以跳過正在被保存的快照 |
| `owner_module` 欄 | 保留：同一個快照識別碼空間分屬五個模組；店家與帳號由 CHECK 固定 |
| 處分與限制各存一份起訖 | 保留到步驟 11：決定與效果分屬兩個模組；測試比對一致 |
| `db.BeforeCommit`（只供 `seller` 寫入 `preservation`） | 新增：`preservation` 是最後一個鎖，處分、關店與申覆在同一個交易巢狀呼叫，內層不知道外層還會不會發事件；同型機制是 Spring 的 `TransactionSynchronization.beforeCommit` |
| 停用時刪 session、角色與裝置 token | 保留：憑證與權限不算保留的資料（Will 2026-12-25） |
| 刪帳號前就清除（`BuyerDeletionRequested`） | 不沿用：這時還不能確定會刪除，也沒檢查保留 |
| `buyer` 關閉後再等 30 天清除 | 不沿用：找不到理由，清除只留一個起點 |
| 清除與刪除同交易 | 不沿用：違反鎖順序，且延後清除本來就要有工作 |
| 停用買家的訂單收件資料以 5 分鐘輪詢隱藏（`ordering.sync_recipient_visibility`） | 新增：是否結清取決於售後、付款、退款與爭議，爭議結案沒有對外事件，只靠事件推不齊；接受停用後才結清或重新開啟的訂單晚約 5 分鐘更新，停用當下另外立即排一次。重新評估：`payment` 發出爭議結案事件時改為事件觸發，輪詢只補漏 |
