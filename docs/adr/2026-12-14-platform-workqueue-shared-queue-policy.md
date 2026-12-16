# 資料表佇列的共用政策放 `platform/workqueue`，嘗試次數模型對齊 River

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-14；D3 的 outbox 修訂與 D26 為 2026-11-27 決定，併入本 ADR） |
| 領域 | architecture |
| 日期 | 2026-12-14 |
| 影響範圍 | `backend/internal/platform/workqueue`、`backend/internal/modules/catalog`（`restock_queue`、補貨訂閱清理）、`backend/internal/modules/review`（評分重算佇列）、`backend/internal/modules/buyer`（補貨訂閱守衛）、`backend/docs/modules/catalog.md` §7 |
| 相關 | ADR `2026-11-24-catalog-from-scratch-design.md`（D3 原決策、D20）、`2026-12-06-go-modular-monolith-consolidated.md`（鎖順序）；原 B4 計畫 D3 修訂、D26、D97、D98（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

商品的評分、補貨通知與補貨訂閱清理，都是「寫入端在自己的 transaction 內留一筆待辦、另一個 worker 之後處理」的非同步工作。

- 外部：無（未上線）。
- 繼承：單體規則禁止上層模組鎖了自己的列之後同步呼叫下層模組的計數方法（`platform/lockorder`）；仍成立，B4-4d 合併後 dev CI 就因此出現鎖順序違規。
- 繼承：評分原由 review 在評價寫入的 transaction 內呼叫 `SetRating`（ADR `2026-11-24-catalog-from-scratch-design.md` D3）；不再成立，違反上一條。
- 繼承：補貨通知原採「每 SKU 一個 River job 加標記」；不再成立，標記有漂移窗口，也無法合併短時間內重複的轉換。

B4-3b、B4-4e 先各自寫了一份佇列（評分、補貨），認領、租約、退避、失敗上限的規則各寫一遍；restock 的處理中請求到達與嘗試次數規則落後於評分佇列，D97 才對齊。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：transactional outbox（寫入與待辦同一 transaction，polling publisher 以 `FOR UPDATE SKIP LOCKED` 認領，失敗退避、記錯誤、超過上限停手）；River 的 job 嘗試模型是處理前先提交 `attempts + 1`，處理成功才完成 | 每個消費端要有自己的表與 SQL（推論） | 採用 |
| 評分：review 在評價 transaction 內同步呼叫 `SetRating` | 違反鎖順序（計畫 D3 修訂的依據：B4-4d 合併後 dev CI 鎖順序違規）；商品不存在要回滾評價 | 否決 |
| 評分：advisory lock 序列化 | 原本的序列化手段；評分改成每商品一列待辦後不需要（推論） | 否決 |
| 補貨：每 SKU 一個 River job 加標記 | 每個轉換要排 job 並維護 `restock_pending` 標記、job-id 綁定與店家曝光觸發；改成佇列列後這些全部刪除，transition 在處理中到達也不遺失（commit `74d34bb72`、`8fcb3cce6` 的訊息；`git show 74d34bb72`） | 否決（2026-11-27 取代） |
| 兩份佇列各自維護 | 認領、租約、退避、上限規則寫兩遍，需要逐份對齊 | 否決 |
| 共用的是政策，不是表：`platform/workqueue` 擁有認領、租約、退避、嘗試次數與失敗上限，各模組的表與 SQL 留在自己的 schema | 模組要接一層共用型別 | 採用 |

## 決策

- 評分與補貨都走 transactional outbox。review 在自己的 transaction 內寫「待重算」列（每商品一列、帶序號）；review 的 worker 先鎖 catalog 商品列、無鎖讀 review 統計、呼叫 `SetRating` 寫絕對值、之後清商品快取，序號未變才刪列；另有定期全量對帳補買家停用等不經評價寫入的變動；拿掉 advisory lock 與「商品不存在就回滾評價」。銷量在 ordering 搬進單體時照同一規則。收藏（buyer 在 catalog 下層）維持同 transaction。
- 補貨通知以 SKU 為粒度（D26）：SKU 由不可買變可買（有庫存、ACTIVE、未刪、店家可曝光）時，catalog 在同 transaction 寫入 `restock_queue`（到期約 5 分鐘後，已有列則合併），週期 worker 認領、重新確認可買、呼叫 buyer `FanOut`，成功才刪列。不以店家恢復曝光觸發。一次性訂閱、有貨時拒絕訂閱、不設到期。
- `restock_queue` 對齊評分佇列的政策（D97）：被認領處理中的列到達新請求時只把 `seq` 加一，worker 完成時 `seq` 與 claim token 都沒變才刪，變了就放掉租約、`due_at` 設成現在加 `RerunDelay`、保留 `attempts`；處理中到達的轉換因此不再有 5 分鐘 debounce。共用政策放 `internal/platform/workqueue`，各表的 SQL 留在模組。
- 嘗試次數模型對齊 River（D98）：處理前先在自己的 statement 以 claim token 提交 `attempts + 1`，每項在 `context.WithTimeout` 內執行，關機時還原這次的 attempt，累計 5 次後設 `failed_at` 停手，新請求重置。
- 清補貨訂閱改 River job（依 `sku_id` 唯一，在商品或 SKU 刪除的 transaction 內排入），刪 `restock_purge_queue`。買家訂閱前由 `LockSKUForSubscription` 在訂閱的 transaction 內 `FOR SHARE` 鎖 SKU 列並確認未刪，所以刪除提交後不會再有該 SKU 的訂閱；buyer 不 import catalog，經 app 層的 port 接上。

## 後果

- 接受：每個消費端各有一張表與一組 SQL，只共用政策；review 的評分在評價提交後才反映到商品（最終一致），由序號與全量對帳保證收斂。
- 接受：restock 在處理中到達的轉換用重跑取代 debounce，可能多通知一次的窗口由「一次性訂閱，重處理安全」吸收。
- 缺口：review 評分佇列沒有 crash 後重新認領的測試，擁有者是下一次改 `internal/platform/workqueue` 的人（`backend/docs/plans/2026-09-24-go-modular-monolith.md` B4 條）。
- 重新評估：出現第三種需要 outbox 的消費端且鍵或合併語意與前兩者都不同；或佇列量大到 polling 延遲不可接受（改事件驅動或外部 broker）。
