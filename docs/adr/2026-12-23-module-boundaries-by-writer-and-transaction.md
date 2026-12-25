# 模組邊界照唯一寫入者與同交易規則重切；金流指令落成業務列；死結自動重試

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；修訂 `docs/adr/2026-12-06-go-modular-monolith-consolidated.md` 的模組表（D2）與「只剩一條反向 port」；`seller` 的治理與運費設定歸屬另由各搬遷步驟的新 ADR 取代 `2026-12-06-seller-governance-consolidated.md`、`2026-11-15-fulfillment-seller-managed-shipping.md` 的對應段落 |
| 領域 | architecture |
| 日期 | 2026-12-23 |
| 影響範圍 | `backend/internal/arch`、`backend/internal/app` 的接線、`seller`、`moderation`、`catalog`、`buyer`、`ordering`、`payment`、`notification`、`social`、`im`、`review`、`backend/internal/platform/{contentmatch,preservation,lockorder,db}` |

## 脈絡

2026-12-23 的架構審查（快照 dev `c2de84baf`）發現同一類繞路機制反覆出現：

- 三處接線（`backend/internal/app/app.go:376-418`、`:850-886`、`seller_commands.go:77-83`）有 10 條下層模組經注入介面呼叫上層的 port，形成 catalog⇄seller、ordering⇄payment、ordering⇄coupon、social⇄delegation 的執行期循環；依賴表看不到，表裡另有 11 條邊沒有 Go import 卻有 6 條在執行期使用。
- `seller` 有 51 張表；治理案件 18 張與處分 10 張互相參照成環，其餘（運送設定、潛在賣家名單、瀏覽統計）只靠一條外鍵掛在 `stores`。
- 內容下架的規則在底層：`seller.measure_contents` 寫死六種內容類型與四個擁有者，四個內容模組往下讀它，其中一個 `pub_*` 函式會上鎖。
- 12 個公開的鎖方法當手寫外鍵，配 26 項的全域鎖順序。
- `contentmatch`、`preservation` 有 schema 與業務規則，卻在 `internal/platform`，不受依賴表約束。
- 退款與關閉付款的指令只存在 River job，重試 7 次（約 38 分鐘）後丟棄，買家一直看到處理中。

根因：模組是照搬遷來源的微服務名字切的，同一條規則的資料落在兩個模組時，每次補一個機制繞過「不建跨 schema FK」與「鎖由下往上」。

約束：
- external：系統未上線，沒有資料要搬、沒有相容性窗口。
- external：Stripe 的冪等鍵只保存 24 小時；補送超過這個時間要靠自己的唯一約束與先查後送。
- inherited，不再成立：「和進行中的 B8、A10 衝突」。兩份計畫剩下的步驟不會重寫這些程式（讀兩份計畫的勾選框核對）。
- inherited，不再成立：「改動小」「和現有程式一致」。根目錄規則明訂上線前不以此限縮選項。
- inherited，仍成立：跨模組一致性留在同一個交易、不用 outbox（同一份 2026-12-06 ADR 的 D4）。理由是單一程序單一資料庫，訂閱者只做一次寫入或入列。

## 選項

| 方案 | 代價與失效條件 | 判定 |
|---|---|---|
| **基準：模組照業務能力切，資料獨佔，宣告的依賴圖無環；循環用搬職責、依賴反轉或事件打破；到處被引用的核心實體瘦身到只剩身分**（Shopify：<https://shopify.engineering/shopify-monolith>、<https://shopify.engineering/enforcing-modularity-rails-apps-packwerk>）。信任與安全是獨立能力，比對庫與處置分開（Meta HMA：<https://facebook.github.io/ThreatExchange/hma/architecture.html>）。必須完成的指令先落成列，由背景程序推到完成（<https://brandur.org/idempotency-keys>）。死結重跑整個交易（<https://www.postgresql.org/docs/current/mvcc-serialization-failure-handling.html>） | 約 8–12 個搬遷步驟；改寫兩份近期整合的 ADR 的歸屬；上線前零資料成本，上線後每張表都要資料搬遷。失效條件：盤點發現某塊資料和店家身分有同交易規則，那一塊就不搬 | ✓ |
| 只登記：反向 port 進第二張表並由測試比對，`seller` 只在內部分包 | 1–2 步。失效條件：登記把 6 條結構問題合法化，鎖方法與底層的內容類型列舉都不會減少；新增內容模組仍要改 `seller` | ✗ |
| 治理留在 `seller`，`measure_contents` 改成不寫死類型的通用登記 | 改動小，能消掉寫死的清單。失效條件：底層仍擁有「哪些內容被下架」，四個上層模組仍往下讀它或鎖它；治理與店家身分改變的原因不同卻綁在同一個模組 | ✗ |
| 全部消除反向 port（含唯讀查詢） | 圖上沒有任何例外。失效條件：`coupon` 要自己養消費投影，正是 `2026-12-22-coupon-membership-and-crm-stats-read-ordering.md` 剛刪掉的東西 | ✗ |

兩份未看過結論的獨立草稿都選了基準的變體。它們提出的最強反方：治理上移是最貴的一項，換到的「第五個內容模組不必改 `seller`」目前沒有需求。否決理由見「取捨」。

## 決策

- 依賴表描述執行期的呼叫方向：Go import、`pub_*` SQL、接線裡的 port 都算，三處接線由測試比對。
- 反向 port 逐條處置：
  - 消除 6 條：補貨訂閱與瀏覽統計搬進 `catalog`；「幾個商品在用這個運送設定」由入口層組裝；關店流程上移到流程模組；付款建立不再由 `payment` 回頭向 `ordering` 拉資料（做法待執行計畫步驟 8 的 spike）；`ordering` 改發事件給 `notification`。
  - 保留 3 條，進只能變短的允許清單，只准唯讀或策略注入、不得在交易內寫入：`payment`→`seller`（帳戶擁有者）、`coupon`→`ordering`（消費紀錄）、`social`→`delegation`（排程授權）。
  - `social`→`catalog` 是漏登記的正向依賴，補進表。
- `seller` 只留店家身分、KYC、封鎖名單與店家層的限制狀態。限制狀態只有一個寫入入口，由上層呼叫，不是複本。
- 治理案件、處分與 `moderation` 合成頂層的信任與安全模組；它保存決定，在同一個交易裡往下呼叫內容擁有者套用或解除下架，下架狀態存在各內容擁有者（`social` 現有的做法）。
- 運送設定、潛在賣家名單各自成模組；`contentmatch`、`preservation` 成為一般模組，進依賴表與鎖順序。
- 公開的鎖方法只留對帳號、買家、店家的狀態檢查，只被金錢與法律流程呼叫；其餘呼叫點改成寫入時檢查加退場清理。`pub_*` 不得上鎖。「跨模組鎖就合併模組」只適用於兩邊都在改的業務資料。
- 退款與關閉付款的指令不得只存在 job：必須由已提交的列推到終態，被明確拒絕的進需人工處理的終態。`ordering` 已提交的業務列就是指令，由 `ordering` 的完成程序把「該送而 `payment` 沒有對應列」的補送到完成，和撥款同一個模式；`payment` 明確拒絕時落成 `FAILED` 的退款列，結果只向 `payment` 讀（維持 `2026-12-16-ordering-aftersales-mainline-rules.md` 的「job 列當 outbox、不建請求表、ordering 不存 payment 狀態副本」）。否決「在 `ordering` 的交易裡寫 `payment` 的列」：`payment` 在鎖順序排在 `ordering` 之前，五個退款入口都要先鎖 `payment` 再鎖自己的列，還要新增跨模組的鎖方法。否決另建退款請求表：多一份要和業務列保持一致的狀態，只有業務列推導不出金額時才需要。
- 最外層的 `db.InTx` 對 `40P01` 與 `40001` 重跑整個閉包，最多 3 次；前提是閉包內沒有資料庫以外的副作用，由 arch 測試守住。鎖順序保留作預防。

## 取捨與後果

- 換到：依賴表可信；新增內容模組不必改底層；鎖順序表縮短；金流指令不會因 job 遺失而停住。
- 付出：約 10 個搬遷步驟，其中信任與安全模組最大（約 28＋4 張表改歸屬，三個內容模組各加下架狀態）。現在做的理由是上線前搬表沒有資料成本，上線後同樣的事要資料搬遷，而且第一次部署前還要換主鍵與壓 migration baseline，每張表只想在最終位置改一次。
- 沒有採「只修內容下架」：治理與處分是同一個外鍵環，拆不開；留在 `seller` 就會讓 `seller` 同時因店家身分與治理規則兩種原因改動。
- 自動重試讓交易閉包必須可重跑；之後新增交易內的非資料庫副作用會被 arch 測試擋下。

## 撤銷條件

- 模組地圖盤點發現治理的寫入和店家身分有同交易規則，而且不能以「上層呼叫 `seller` 的單一入口」表達 → 治理留在 `seller`，只把內容下架上移。
- 鎖追蹤顯示拿掉同步鎖的呼叫點留下看得到而且清不掉的殘留列 → 該點恢復同步鎖。
- 允許清單的 3 條被用來在交易內擋寫入 → 改成消除。

## 相關

- 執行計畫：`backend/docs/plans/2026-12-23-architecture-review-fixes.md`（完成後刪除，決定以本檔為準）。
- 取捨簡報與審查證據是 repo 外的本機暫存檔，未進版控；本檔已含選項、理由與量到的數字。

## 修訂 1（2026-12-24，架構審查修正計畫步驟 1）

原決策段保留歷史。「`payment` 明確拒絕時落成 `FAILED` 的退款列」與「被明確拒絕的進需人工處理的終態」改成：`payment` 在送到金流商之前擋下的退款（超過可退金額、付款不能退款）不落列，回錯誤；job 重試，耗盡時寫 `jobs.job_discarded`，完成程序再入列，原因排除後自動完成。

- 理由：這種拒絕不是永久的。已成功的退款之後仍可能被金流商改判失敗，額度空出來時，同一把冪等鍵的失敗列會讓買家再也不會自動收到退款。Adyen 對超額退款的說明也是修正後重新送出（<https://docs.adyen.com/online-payments/refund>）。正常流程走不到這個拒絕：`ordering` 送出退款前已用已提交的退款總額擋住上限（讀程式推得）。
- 替代方案：落列但可重新開啟（退款狀態多一條「失敗 → 重新處理」的路）；維持永久失敗列（上述情況要人工退款）；進後台人工處理（佔住可退金額，且要新增重送動作與 API）。
- 代價：遇到程式錯誤時，買家一直看到「處理中」，錯誤紀錄每輪重複，直到人工修好。
- 金流商自己確定拒絕的退款仍是 `FAILED`，不在這次修訂範圍。

## 修訂 2（2026-12-24，Will）

原決策段保留歷史。完成程序的補送改成只掃尚未標記「payment 已接受」的列：撥款是 `ordering.orders`，退款與關閉付款是各依據列（取消紀錄、退貨、未收到回報、賣家主動退款）。業務列就是待送的命令，送達後標記（transactional outbox）；job 呼叫成功後標記，掃描發現 payment 已有對應列時也標記，重複送由 payment 的冪等擋。超過 24 小時仍未送達的命令每趟記一筆錯誤紀錄。

- 理由：原本的掃描沒有「已送達」可讀，每 10 分鐘走完全部歷史訂單，讀取量隨歷史增加。
- 替代方案：job 永不放棄（job 列遺失時沒有東西會發現）；在 `ordering` 的交易裡寫 `payment` 的列（鎖順序，原決策段已否決）。
- 界線：`ordering` 仍不存 payment 狀態副本。標記只記自己的命令有沒有送到，不記退款或撥款成敗；畫面與判斷仍向 `payment` 讀。
- 會讓標記失效的事件在同一個交易處理：已取消訂單收到付款成功時清掉取消紀錄的標記；撤銷退款依據時清掉訂單的撥款標記。

## 修訂 3（2026-12-25，架構審查修正計畫步驟 7）

原決策段保留歷史。「保留 3 條反向 port」改成 2 條（Will）：拿掉 `payment`→`seller`，留 `coupon`→`ordering` 與 `social`→`delegation`。其餘是盤點現況後的補充。

- 登記正向依賴 `seller`→`buyer`，取代 `2026-09-24-go-modular-monolith.md` 的「buyer 與 seller 互不依賴」。清除封鎖名單要知道買家的個資能不能清，步驟 6c 用注入的函式取得；改成和其他模組一樣讀 `buyer.pub_erasable_buyers()`。無環，鎖順序不變。替代方案是只靠 `BuyerErasable` 事件，但 job 遺失後沒有東西會補清。
- `payment` 建立收款帳戶時記下店家的帳號編號，法律保留用它判斷，聯絡信箱直接問 `identity`（登記正向依賴 `payment`→`identity`）。原本兩件事都往上問 `seller`，而 `seller` 只是把店家編號換成帳號編號。替代方案是維持反向 port；帳號編號建立後不變（由測試守住），記下來沒有過期問題，所以不需要例外。
- port 看值由哪個模組提供，不看欄位型別：platform 型別的欄位裝著模組的函式，也算跨模組。
- 一般事件不計入依賴表：發布方不認識訂閱方；訂閱方 import 事件型別時照樣要在表內。`internal/app` 代為轉換的訂閱不列。必須有人接的事件（`PublishRequired`）會指名訂閱，另列具名清單，避免反向 port 改成事件就躲過檢查；它不能回傳資料。
- 同一個交易的事件訂閱者除了原子的狀態變更與入列，也可以送 `pg_notify`：它在 commit 後才送達，回滾就不送，和通知列現有的寫入路徑相同。

## 修訂 4（2026-12-26，架構審查修正計畫步驟 7，Will）

取代修訂 3 的「port 看值由哪個模組提供」與「一般事件不計入依賴表」兩條，以及「依賴表等於執行期的呼叫方向」的說法。

- 依賴表等於宣告出來的依賴：import、`pub_*` 查詢、組裝函式提到的模組與事件訂閱的聯集。沒有宣告就接不上。
- `internal/app` 裡每個模組只有自己的組裝函式能填它的 `Deps`，參數與回傳只准具體型別。這讓依賴寫在簽章上，和 Spring Modulith、Packwerk、dig 一樣讀宣告的型別。原本追蹤值流向的做法放棄：Go 可以把函式放進任何容器再取出，靜態分析無法保證找到來源。
- 收介面或函式的 platform 函式，只能在完全不提到模組的工廠函式裡呼叫，因此 platform 物件不會包著模組，也不需要允許名單。
- 事件的訂閱方依賴發布方。`payment` 不再訂閱 `seller` 的 `StoreClosed` 與 `StoreReopened`，改由 `seller` 在同一個交易直接呼叫 `payment`。
- 必須有人接的事件（`PublishRequired`）仍另列具名清單：發布方會指名訂閱，漏接要失敗。
- 替代方案：dig／fx 要新增外部套件，接線錯誤延到啟動時才出現；只查 import 看不到經注入形成的循環，這次審查找到的循環正是這一種。
