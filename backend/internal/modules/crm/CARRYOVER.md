# crm 模組的沿用盤點

<!-- 決策紀錄：不放進 AGENTS.md，因為 AGENTS.md 每次在這個目錄工作都會載入。模組現行的規則寫在 AGENTS.md。 -->

來源：`git show 79c5bfa41:./backend/docs/plans/2026-11-19-a6-review-im-crm/step-3-design.md` §12 與 §0.4，Will 的決定 A6-D2（黑名單）、A6-D8（只顯示暱稱與訂單統計）、A6-D18（W1–W5）。本檔對應 A6-3b（模組）；Connect 與 handler 在 A6-5。消費統計的投影已在 B8 步驟 7 退場，改讀 ordering（ADR `docs/adr/2026-12-22-coupon-membership-and-crm-stats-read-ordering.md`）。

## 沿用盤點

crm-service 的每個機制，搬進來時都重新判斷過（遷移計畫「模組完成的定義」）：ID 方案、extension、套件、共用 helper、舊的檢查邏輯、schema 慣例、CodeMeta 的值域與錯誤碼。從零設計會不同的，完成前提出來決定。對外 API（舊 gateway 的 handler）的機制在下一節。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| ledger＋投影（`crm_customer_ledger` 逐事件加減 `total_spent`、`order_count`） | 訂單與退款的資料在別的服務，crm 拿不到訂單表 | 不成立：ordering 在同一個資料庫 | 讀時聚合訂單的擁有者 | 刪除：`order_nets`、`ledger`、統計欄位與 consumer 全部退場，讀 `ordering.pub_store_customers` |
| 暱稱、電話快取欄＋列表讀取後非同步回寫（M9） | crm 要顯示暱稱與按暱稱搜尋 | 不成立：A6-D8 只留暱稱，buyer 有 `BatchDisplay` | 讀時補，不存個資副本 | 改：刪 `nickname`、`phone`；暱稱由 httpapi 讀時經 buyer 補（刪帳者顯示 Deleted） |
| 列表的關鍵字搜尋（暱稱、電話 `ILIKE`） | 賣家要按名字找客戶 | 不成立：沒有個資副本，buyer 沒有搜尋 API 與 profile 變更事件 | 搜尋走擁有者的索引 | 不做（A6-D18 W5 (a)）；賣家以分類、標籤、排序找人；UI 改動在 A6-6，要先取得 Will 同意 |
| `GetCustomer` 回電話、Email、預設地址、優惠券數（向 identity、buyer、coupon 取） | CRM 詳情要聯絡方式 | 不成立：A6-D8 只顯示暱稱與訂單統計 | 賣家看不到買家聯絡方式，除非有訂單履約需要 | 改：`Customer` 沒有聯絡欄位；去 identity 依賴；優惠券數不做、不建 coupon legacy client（W3）；訂單由擁有者提供（A6-5） |
| TSID `id`（客戶）、`BIGSERIAL`（`customer_tags`） | 別的服務或 client 拿這個 ID 當鍵 | 不成立：client 都以 `buyerId` 定位 | 關聯表用自然鍵，自有實體用 UUIDv7（row-identity ADR） | 改：`customers` 主鍵 `(store_id, buyer_id)`；`tags.id` 是 UUIDv7；`customer_tags` 主鍵是三欄自然鍵 |
| `customer_type` 字串無 CHECK，註解 `normal, vip, blocklist` | 賣家要區分一般與 VIP；封鎖要在客戶列表裡操作 | 不成立：封鎖只在店家封鎖名單（A6-D2 (i)） | enum＋CHECK | 改：CHECK 只有 `NORMAL`、`VIP`；儲存的代碼是 UPPER_SNAKE（ADR 2026-09-25-codemeta-retirement D3 與 `TestStoredCodesInChecksAreUpperSnake`，設計書寫的小寫與它衝突，以測試強制的為準）；`SetCustomerType` 驗值域與列數 |
| 標籤：`crm_tags` 無 `UNIQUE(store_id,name)`、`customer_tags` FK 只指 `tags(id)`、`AddCustomerTags` 任何錯誤當不存在而新建、單筆失敗只記 warn 並回成功 | 同店標籤名稱唯一、標籤與客戶同店、批次是原子的 | 成立（舊碼的缺陷） | 唯一鍵＋複合 FK＋單 transaction | 改：`UNIQUE(store_id,name)`；複合 FK `(store_id, tag_id)`；`AddCustomerTags` 單 transaction，名稱不存在才建，任何錯誤整批回滾；加標籤數上限（每店 200、每客戶 20，W4）；刪除 `SearchCustomersByTags` 等沒有呼叫者的 RPC |
| `page`／`size`＋`COUNT`、`LIMIT/OFFSET`、`ORDER BY` 無次序鍵（M18） | 賣家要翻頁 | 成立，但 OFFSET 隨深度變慢、同值的列跨頁會重複或遺漏 | keyset，不回總數 | 改：`(排序鍵, buyer_id)` keyset；三個排序欄位 × 兩個方向各一句查詢與索引 |
| `buyer.deleted` 只抹 `nickname`、`phone`，客戶列、標籤、ledger 保留；店家退場沒有處理 | 刪帳後不留對可識別個人的主觀標註 | 不成立：沒有個資欄後只剩標註與統計，標籤是對可識別個人的主觀註記 | 刪帳清除，並關閉「刪後重放舊事件重建」 | 改（A6-D18 W2 (b)）：訂閱 `BuyerDeleted`、`StoreRetired`，同 transaction 只排清除 job（A6-3c 起不存複本）；清除分類與貼標。守門見 `AGENTS.md` 帳號清除與刪帳分開後：改訂 `BuyerErasable`，停用只靠讀取述詞隱藏 |
| `first_order_at` 的語意（舊 `created_at`） | 列表預設排序要有「最早成為客戶」的時間 | 成立 | 取事件的完成時間 | 沿用語意：讀 ordering 最早的訂單完成時間 |
| 客戶累計金額的幣別 | 累計金額要有單一幣別，且與訂單金額同幣別 | 成立：`stores.currency` 只在建店時寫入 | 金額帶自己的幣別 | 改：不存，讀訂單的幣別 |

## 傳輸層的沿用盤點

舊 gateway 的 handler 與 gRPC 的機制，以機制為單位（認證與身分、錯誤、分頁、快取、請求大小、限流、trace、下游呼叫的逾時與重試）。新的對外 API 照〈API 設計規範（Connect）〉。本步（A6-3b）沒有對外入口，下列各項的落地在 A6-5。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 認證與身分（gateway 以「有訂單」判斷店家能不能操作某位客戶） | 店家只能操作自己的客戶 | 成立 | store_id 由 session 決定，資源以 `(store_id, buyer_id)` 授權 | 改：所有方法帶呼叫者決定的 `store_id`，客戶列不屬於這家店回 NotFound；貼標的資格由 DB 保證（只有客戶才有 `customer_tags`）；session 解析在 A6-5 |
| 錯誤（舊 gateway 的錯誤碼） | client 要能分辨可處理的情境 | 成立 | 錯誤分類＋ reason | 改：`apperr` 分類加模組端的 `Reason` 常數（`CRM_CUSTOMER_NOT_FOUND`、`CRM_TAG_NOT_FOUND`、`CRM_TAG_NAME_TAKEN`、`CRM_STORE_TAG_LIMIT`、`CRM_CUSTOMER_TAG_LIMIT`）；proto 的 `ErrorReason` 在 A6-5 定案；句子在 `internal/text`（zh-TW、en） |
| 分頁 page／size＋總數 | 見 M18 | 不成立 | keyset | 改：見上；不回總數（Q9） |
| 下游呼叫的逾時與重試 | 訂單服務不能無限等 | 成立 | 明確 deadline、失敗重試 | 沿用 `orderservice` 的逾時；失敗由 River 退避重試，有上限 |
| 請求大小與限流 | 防濫用 | 成立 | 入口統一 | 不在模組：A6-5；名稱 50 字元、單次 20 個名稱、`VIPStatuses` 100 家店在模組與 DB CHECK |

## 與 crm-service 的差異

資料沒有搬移（系統從未上線），schema 是新的 baseline。

- 表：`customers`（賣家的分類註記，主鍵 `(store_id, buyer_id)`；無 TSID `id`、`nickname`、`phone`、統計欄位）、`tags`（UUIDv7、`UNIQUE(store_id,name)`）、`customer_tags`（三欄自然鍵、複合 FK）。消費統計讀 ordering。
- 儲存的代碼（`customer_type`、清除 job 的 `party_kind`）是 UPPER_SNAKE（`NORMAL`、`VIP`、`BUYER`、`STORE`）。
- 沒有 `blocklist`；沒有客戶列表的關鍵字搜尋；詳情沒有電話、Email、地址、優惠券數。
- `legacy/crmservice` 已在 A6-6e 刪除（`httpbuyer.Ports.CRM` 換成 `crm.VIPStatuses`）；`services/crm-service` 目錄、compose 項目、`api/proto/crm` 與 `pkg/proto/crm` 已在 A6-6e 刪除。

## A6-3c 停用身分改由擁有者守門的沿用盤點

設計：`git show 79c5bfa41:./backend/docs/plans/2026-11-19-a6-review-im-crm/step-3c-design.md` §9.3、§9.5。

| 照搬的機制 | 從零設計 | 結論 |
|---|---|---|
| `inactive_parties`、`LockParty`／`LockPartyShared`（基準形狀但放錯擁有者） | 事實與守門應在擁有者 | 不成立；改不上鎖的 `RequireNotClosed`＋`RequireNotRetired`（步驟 12-1，讀取過濾與 `crm.erase_sweep` 涵蓋晚寫入的列；標籤排隊靠 `LockStoreTags`），刪表（`crm_drop_inactive_parties`）與 advisory lock |
| 「Deactivate 與 retireBatch 的死結論證」 | 新設計的 retireBatch 是 `FOR UPDATE SKIP LOCKED`，不等待、不進 lockorder 的等待集合 | 論證不再需要，已刪除 |
| 標籤與客戶寫入只讀複本、不取鎖 | 寫入要與轉移串行 | 不成立（步驟 12-1）：晚寫入的列由讀取過濾看不到、`crm.erase_sweep` 補清（`TestATagCommittedAfterTheStoreRetiredIsHiddenThenErased`）；`requireActiveStore`、`IsStoreInactive` 刪除，守門的 NotFound 對應 `tagNotFound`／客戶 NotFound |
| 抹除 job、保底掃描 | 抹除形狀在 crm 自己 | 成立，保留；`Deactivate` 改名 `EnqueueErase`（只排 job），掃描改 `UNION ALL` 讀兩個 pub，保留 `(kind, party_id)` keyset |

觸發條件（門檻是推測，沒有量測）：(1) 店家 `retired_at` 落後於排定時點超過 1 小時（4 輪）：該店在下一輪不用 `SKIP LOCKED`、改為等待取鎖；(2) `crm.erase_sweep` 單輪耗時超過 30 秒，或 `SELECT count(*) FROM buyer.buyers WHERE status = 'CLOSED'` 超過 10 萬列：改為 buyer 加部分索引、seller 加 `WHERE retired_at IS NOT NULL` 的索引（設計 W5 (a)）。

## A6-5d 可見性與讀寫一致（fix round 2）

| 照搬的機制 | 從零設計 | 結論 |
|---|---|---|
| handler 在寫入提交後以 `BatchDisplay.deleted` 判斷客戶不可見 | 可見性由擁有資料的模組在寫入前判斷 | 不成立；刪除 handler 檢查。寫入路徑的 `requireCustomerParties` 以 `buyer.RequireNotClosed`（與 `pub_closed_buyers` 同一事實）在寫入前回 NotFound，`BatchDisplay` 只做顯示對應；`TestInactiveBuyerIsInvisibleAndReadOnlyToSellers` 驗證 NotFound 且什麼都沒寫 |
| 讀取在店家關閉或不存在時回空頁或略過檢查，寫入回 NotFound | 讀寫同一個結論 | 改：讀取也回 NotFound（客戶層 `CUSTOMER_NOT_FOUND`，`ListTags` 為 `TAG_NOT_FOUND`）；`TestInactiveStoreIsInvisibleAndReadOnlyToSellers` 期望同步改 |
| 停權時依 ADR D3 把收縮類方法與必要讀取放行（social 的 `CapContentContract`） | CRM 資料從不公開，停權的店家沒有東西需要收回 | 不適用（Will 2026-11-22）；九個方法全是 `CapMarketing`，停權整體被擋；ADR 修訂記一行；`TestDeclarationsMatchTheModuleChecks` 守宣告與模組一致，`TestSuspendedStoreIsRejectedByTheModuleForWritesAndReads` 守模組九個方法都擋 |

## 公司時期未完成項

舊公司 repo 的 issue 只有一行標題，內文取不到。

| 項目 | 結論 | 依據 |
|---|---|---|
| #3367：crm 用模糊搜尋解析訂單、找不到就無限重試；改成直接呼叫後重新設計解析方式 | 已不適用：crm 不消費訂單事件，讀 `ordering.pub_store_customers` | `internal/modules/crm/db/queries/customers.sql` |
