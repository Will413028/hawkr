# 模組邊界、同交易規則、狀態檢查鎖與金流指令（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` 的原決策與 3 則修訂；D3 的鎖標準是 Will 2026-12-30 的新決定） |
| 領域 | architecture |
| 日期 | 2026-12-30 |
| 影響範圍 | `backend/internal/arch`、`backend/internal/app` 的接線、`backend/internal/modules`、`backend/internal/platform/{lockorder,db}` |
| 取代 | `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` |
| 相關 | `docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`、`docs/adr/2026-12-28-moderation-owns-review-and-enforcement-consolidated.md`、`docs/adr/2026-12-24-offboarding-process-manager-consolidated.md`、`docs/adr/2026-12-30-hold-registry-lock.md` |

> 選項比較、量到的數字與各則修訂當時的脈絡見被取代的原檔。

## 脈絡

2026-12-23 的架構審查發現同一類繞路反覆出現：下層模組經注入介面呼叫上層、治理與下架規則壓在底層的 `seller`、公開的鎖方法被當成手寫外鍵、退款與關閉付款的指令只存在會被丟棄的 job。根因是模組照搬遷來源的微服務切，同一條規則的資料落在兩個模組。

約束：
- external：系統未上線，沒有資料要搬、沒有相容性窗口。
- external：Stripe 的冪等鍵只保存 24 小時；補送超過這個時間要靠自己的唯一約束與先查後送。
- inherited，仍成立：跨模組一致性留在同一個交易、不用 outbox（`docs/adr/2026-12-06-go-modular-monolith-consolidated.md` 的 D4）。單一程序單一資料庫，訂閱者只做原子的狀態變更或入列。

## 決策

### D1 模組照唯一寫入者與同交易規則切

- 模組照業務能力切，資料獨佔，依賴圖無環（Shopify：<https://shopify.engineering/shopify-monolith>）。
- `seller` 只留店家身分、KYC、封鎖名單與店家層的限制狀態；限制狀態只有一個寫入入口，由上層呼叫。
- 治理案件、處分與內容審查合成頂層的 `moderation`；它保存決定，在同一個交易裡往下呼叫內容擁有者套用或解除下架，下架狀態存在各內容擁有者。
- 運送設定、潛在賣家名單各自成模組；`contentmatch`、`preservation` 是一般模組，進依賴表與鎖順序。

### D2 依賴表描述執行期的呼叫方向

- 反向 port 為 0 條，由編譯器與依賴表守住，事件訂閱也算依賴；規則以 `docs/adr/2026-12-26-module-dependencies-as-concrete-types.md` 為準。
- `seller`→`buyer`：清除封鎖名單直接讀 `buyer.pub_erasable_buyers()`。只靠 `BuyerErasable` 事件的話，job 遺失後沒有東西會補清。
- `payment`→`identity`：建立收款帳戶時記下店家的帳號編號（建立後不變，由測試守住），保留判斷與聯絡信箱都用它，不往上問 `seller`。
- 必須有人接的事件用 `PublishRequired` 指名訂閱者，另列具名清單。同一個交易的訂閱者除了原子的狀態變更與入列，也可以送 `pg_notify`（commit 後才送達）。

### D3 跨模組的鎖

- 公開的鎖方法只留對帳號、買家、店家的狀態檢查；`pub_*` 不得上鎖。「跨模組鎖就合併模組」只適用於兩邊都在改的業務資料。
- 狀態檢查能不能不上鎖，看晚到的一列會不會被讀取濾掉，而且有人清。兩者都成立才不上鎖，改成寫入時檢查加退場清理；否則保留鎖，並由 arch 測試列名呼叫者。是不是金錢或法律義務不是標準。
- 保留鎖：`social` 買家寫入（讚數與留言數預先算好，讀取過濾救不了；`inactive_authors` 複本正確的條件是同交易訂閱加這把鎖）、`imageai` 用量與額度、`notification` 裝置 token（也擋停權後註冊）。
- `procurement` 買家側不上鎖：不存「買家已離開」的複本，賣家端讀 `buyer.pub_closed_buyers()`，run 開始前與寫結果前再查一次買家狀態。
- PostgreSQL 外鍵取代不了這些鎖：離開是改狀態，不是刪除父列。
- 清除與登記依法保留共用的鎖見 `docs/adr/2026-12-30-hold-registry-lock.md`。

### D4 金流指令由已提交的業務列推到終態

- 退款與關閉付款的指令不得只存在 job。`ordering` 已提交的業務列就是待送的命令（撥款是 `ordering.orders`，退款與關閉付款是各依據列），送達後在那一列標記「`payment` 已接受」；補送只掃尚未標記的列，發現 `payment` 已有對應列時也標記，重複送由 `payment` 的冪等擋。超過 24 小時仍未送達的命令每趟記一筆錯誤紀錄。
- 標記只記命令有沒有送到；退款與撥款的成敗仍向 `payment` 讀，`ordering` 不存副本。
- 會讓標記失效的事件在同一個交易處理：已取消訂單收到付款成功時清掉取消紀錄的標記；撤銷退款依據時清掉訂單的撥款標記。
- `payment` 在送到金流商之前擋下的退款不落列、回錯誤；job 重試，耗盡時寫 `jobs.job_discarded`，由補送再入列。金流商確定拒絕的退款是 `FAILED` 列。

### D5 死結自動重試

- 最外層的 `db.InTx` 對 `40P01` 與 `40001` 重跑整個閉包，最多 3 次；閉包內不得有資料庫以外的副作用，由 arch 測試守住。鎖順序保留作預防。

## 取捨與後果

- 換到：依賴表可信；新增內容模組不必改底層；金流指令不會因 job 遺失而停住。
- D3 保留的三處仍會和刪帳、停權、店家退場互相等待。沒有全部拿掉，因為要多三套清理，清理落後時已離開買家的留言仍公開；沒有全部保留，因為 `procurement` 的複本漏寫時沒有東西會補。
- D4 遇到程式錯誤時，買家一直看到「處理中」，錯誤紀錄每輪重複，直到人工修好。沒有落成永久的 `FAILED`：這種拒絕可能因額度空出而解除，失敗列會讓買家再也收不到退款。
- D4 沒有在 `ordering` 的交易裡寫 `payment` 的列（鎖順序相反），也沒有另建退款請求表（多一份要保持一致的狀態）。

## 撤銷條件

- 治理的寫入和店家身分出現同交易規則，而且不能以「上層呼叫 `seller` 的單一入口」表達 → 重新評估 D1 的歸屬。
- 不上鎖的呼叫點留下看得到而且清不掉的殘留列 → 該點恢復同步鎖。
- 保留鎖的呼叫點改成讀取時過濾而且有清理 → 該點拿掉鎖。
