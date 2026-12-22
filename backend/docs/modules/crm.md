# crm 模組行為規格

本文是單體 `crm` 模組與它的對外服務 `CrmAppService`（`api/hawkr/crm/v1alpha1/crm.proto`）行為的唯一來源。實作的不變量與守門測試見 `backend/internal/modules/crm/AGENTS.md`，從舊服務沿用的機制見同目錄的 `CARRYOVER.md`。產品與資料政策見 ADR `docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md`，投影的冪等鍵見 ADR `docs/adr/2026-11-23-review-im-crm-a6-execution-decisions.md`。

## 1. 範圍

- crm 是店家對買家的客戶管理：分類、標籤與消費統計。資源只屬於店家。
- 客戶資料不含電話、Email、地址。暱稱與頭像在讀取時由 buyer 補。
- 沒有關鍵字搜尋，客戶以分類、單一標籤與排序找。
- crm 不暴露訂單；看某位買家的訂單用店家訂單列表的買家篩選。
- 封鎖不在 crm，只在 seller 的店家封鎖名單；`VIP` 與標籤沒有任何阻擋效果。

## 2. 授權

每個方法都帶 `store_id`，依序檢查：

1. 沒有登入：unauthenticated。
2. 呼叫者沒有店：not_found。
3. `store_id` 不是呼叫者的店：permission_denied。
4. 店家沒有賣家能力 `CAP_MARKETING`：已關閉回 not_found；停權回 permission_denied 與 `SELLER_SUSPENDED`；等待刪除回 failed_precondition 與 `SELLER_REQUIREMENT_MISSING`（規則在 `backend/docs/modules/seller.md`）。

請求格式（ID、分頁、`update_mask`）在授權之前檢查，錯誤是 invalid_argument。

## 3. 客戶

- 客戶在買家於這家店的第一筆訂單完成時建立，分類是 `NORMAL`；退款不建立客戶。店家不能自己新增或刪除客戶。
- `total_spent` 是該客戶已完成訂單的淨額總和（§6），幣別是建立客戶當下店家的幣別，之後不變。
- `order_count` 是完成的訂單數，退款不扣。
- `first_order_time` 是系統記錄第一筆完成訂單的時間。
- `tags` 依名稱升序。
- `display`：買家已刪除時只有 `deleted` 為真；沒有設定的暱稱與頭像不設。

### 3.1 ListCustomers

- `type` 只列該分類；明確送出 `CUSTOMER_TYPE_UNSPECIFIED` 是 invalid_argument。`tag_id` 只列貼了該標籤的客戶，不是這家店的標籤時結果是空的一頁。兩者同時給是且。
- `sort` 不設是首筆完成訂單時間，另有累計消費與訂單數。`descending` 不設是小的在前。同值依買家 ID、同方向排序。
- `page_size` 不設是 20，超過 100 以 100 計，負數是 invalid_argument。
- `page_token` 只能用在同一家店、同一組篩選與排序。不回總數，結束只看 `next_page_token`。

### 3.2 GetCustomer

這家店沒有這位客戶、買家已關閉或店家已退場，一律是 not_found。

### 3.3 UpdateCustomer

- 分類是唯一可以修改的欄位，值是 `NORMAL` 或 `VIP`；`update_mask` 沒有列 `type` 是 invalid_argument。
- 不是客戶的買家是 not_found，不會因此建立客戶。

## 4. 標籤

- 名稱去掉頭尾空白後 1 到 50 個字元，在同一家店內唯一，大小寫視為不同。
- 每家店最多 200 個標籤，每位客戶最多 20 個。

| 方法 | 行為 | 拒絕 |
|---|---|---|
| `CreateTag` | 建立標籤 | 店家已達上限：failed_precondition 與 `CRM_STORE_TAG_LIMIT`；同名：already_exists 與 `CRM_TAG_NAME_TAKEN`。兩者同時成立回上限 |
| `ListTags` | 列出全部標籤，名稱升序，不分頁 | |
| `UpdateTag` | 改名稱；`update_mask` 必須列 `name` | 標籤不存在或屬於別家店：not_found；同名：already_exists 與 `CRM_TAG_NAME_TAKEN` |
| `DeleteTag` | 刪除標籤與它在客戶身上的關聯 | 標籤不存在或屬於別家店：not_found |
| `AddCustomerTags` | 替客戶貼上 1 到 20 個名稱：不存在的先建立，重複的名稱與已貼的只算一次；回貼完後的客戶 | 不是客戶：not_found；超過店家上限：failed_precondition 與 `CRM_STORE_TAG_LIMIT`；超過客戶上限：failed_precondition 與 `CRM_CUSTOMER_TAG_LIMIT`。依此順序 |
| `RemoveCustomerTag` | 移除一個標籤，客戶本來沒有時也成功；標籤本身保留；回移除後的客戶 | 不是客戶：not_found |

- `AddCustomerTags` 是一個整體：任何一步失敗，標籤與關聯都不寫入。名稱不合法時錯誤指向該筆 `tag_names[i]`。

## 5. 給其他模組的讀取

- `VIPStatuses(買家, 店家清單)`：每家店回是否 `VIP`，不是客戶的店是否。一次最多 100 家。買家的會員卡列表使用。
- `CustomersAmong(店家, 買家清單)`：回清單裡哪些是這家店的客戶，一次最多 500 位，需要 `CAP_MARKETING`。優惠券選買家使用。

## 6. 消費統計

統計由訂單完成與退款完成兩種事件累加而成，是 ordering 搬進單體之前的過渡投影。

- 每張訂單記一個淨額：完成時加實付金額，部分退款減退款金額，全額退款歸零。
- 訂單對 `total_spent` 的貢獻是 `max(淨額, 0)`，只有已完成的訂單才算。
- 兩種事件的先後不影響結果：退款先到時先記在訂單上，完成事件到了才計入；已全額退款的訂單完成後貢獻是 0，但仍建立客戶並計入 `order_count`。
- 同一事件重送只計一次。訂單完成以事件 ID 辨識；退款以 `external_ref_id` 辨識，缺少時以 `case_no`，因為退款重發時事件 ID 會換。
- 同一單號的買家或店家與先前記錄的不同、金額為負、部分退款金額不是正數，都是不合法的事件，不重試。
- 買家已關閉或店家已退場時略過事件，不寫入任何資料。

## 7. 刪帳與退場

- 買家關閉或店家退場後，讀取立刻看不到相關的客戶、標籤與 VIP 狀態，寫入回 not_found，不等資料清除。
- 買家關閉後刪除該買家在所有店的客戶列、貼標與訂單淨額紀錄；店家退場後另刪該店的標籤。
- 清除由背景 job 分批執行，每批最多 500 列；每 15 分鐘補排仍有資料的對象。
