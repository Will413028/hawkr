# 會員資格與客戶消費統計直接讀訂單，不另存投影

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-22）；取代 `docs/adr/2026-12-05-coupon-b7-execution-decisions.md` 的「MEMBER 資格（D3、D17）」一列，該檔其餘決定不變 |
| 領域 | engagement |
| 日期 | 2026-12-22 |
| 影響範圍 | `backend/internal/modules/ordering`（新的唯讀介面）、`coupon`（`store_buyer_membership`）、`crm`（`customers`、`order_nets`、`ledger`）、`backend/internal/legacy/{couponconsumer,crmconsumer}`、`internal/app` 接線 |

## 脈絡

coupon 用 `store_buyer_membership` 判斷買家是不是店家會員；crm 用 `customers.total_spent`、`order_count`、`order_nets`、`ledger` 記客戶的消費統計。兩者都是訂單完成與退款事件餵出來的複本。

約束：
- inherited，不再成立：訂單在 Java 服務，coupon 與 crm 讀不到。ordering 已在同一個程序、同一個資料庫。
- inherited，不再成立：同步查訂單時，訂單服務故障會連帶讓領券失敗（B7 BD28）。現在沒有跨服務呼叫。
- inherited，仍成立：讀取模型只在量測觸發後才建（`docs/adr/2026-12-06-go-modular-monolith-consolidated.md`），理由是每個投影都要維護重送、順序與重建。
- inherited，仍成立：ordering 依賴 coupon（結帳鎖券），所以 coupon 不能依賴 ordering。
- external：系統未上線，沒有要搬的資料。

## 選項

| 方案 | 代價 | 判定 |
|---|---|---|
| **基準：由訂單的擁有者算，使用者讀**。Fowler 認為讀寫分離的模型對多數系統增加風險，應有明確理由才用（<https://martinfowler.com/bliki/CQRS.html>） | 客戶列表每次加總該店訂單 | ✓ |
| 同 transaction 事件更新投影（原計畫步驟 7、11） | 訂單完成與退款兩種事件都要接、去重、處理先後；漏接就與訂單不符，要另做重建工具 | ✗ |
| 訂單加「已退款金額」欄位與涵蓋索引，再讀時加總 | 20 萬筆的店從約 1.4 秒降到 0.2–0.3 秒；但退款成敗只以 payment 為準（`docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`），這個欄位會變成第二份可能不一致的數字 | ✗，量測觸發再議 |

量測（2026-12-22，本機暫時的 Postgres 18，共 62 萬筆合成訂單，只量加總與前 21 筆，不含標籤與已關閉買家的條件）：單店 2 萬筆 30–84 ms，20 萬筆約 1.4 秒。

## 決策

- 「訂單的淨額」與「有沒有實際消費」只在 ordering 定義一次，ordering 既有的重複退款判斷改用它。
- **客戶**：在這家店至少有一張已完成的訂單，全額退款也算。訂單數是已完成的訂單數，退款不扣；累計消費是各訂單淨額的總和；首單時間是最早的完成時間。賣家因此仍看得到常退貨的買家。
- **會員**（`MEMBER` 券）：至少有一張已完成且未全額退款的訂單。
- crm 讀 `ordering.pub_*`，以店家為參數。crm 只存賣家自己寫的分類與標籤，沒有設定過就是 `NORMAL`。
- coupon 定義 port，由 `internal/app` 接 ordering。
- 刪除 `store_buyer_membership`、`order_nets`、`ledger`、`customers` 的統計欄位，以及兩個舊 consumer。

## 取捨與後果

- 犧牲客戶列表在大店的速度，換到數字永遠與訂單一致，以及少兩個 consumer、三張表與事件去重。
- 「客戶」與「會員」是兩個定義，規格要分別寫清楚。
- 已完成的訂單目前不會再退款（申請限完成前），完成後數字不變；日後支援完成後退款時，讀取自動反映。

## 重新評估

單店已完成訂單超過 5 萬筆，或客戶列表 p95 超過 500 ms（兩個都是自訂值）：先評估涵蓋索引，再評估讀取模型。
