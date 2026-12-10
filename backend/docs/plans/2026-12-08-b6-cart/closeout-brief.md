# B6-6 收尾：設計審查的兩題取捨

來源：B6-6 獨立設計審查（2026-12-11），範圍 `4c305cc88..5ba1525e1`；本簡報經一輪獨立評論後改寫。

## 前提題

被改的程式會不會在後續步驟被重寫、搬移或刪除？cart 不會：B8 只呼叫 `RemovePurchased`，不改 cart 的 schema 或 `GetCart`（`2026-09-24-go-modular-monolith.md` B8 段）；重工量 0 個檔。唯一會動 cart schema 的是延後項「跨裝置保存勾選狀態」（B6 計畫「延後」），與這兩題無關。題 2 依賴的 catalog 不變條件（SKU 只軟刪）所在的 B4-6、B4-7 尚未完成，目前沒有測試守著，所以題 2 的選項要自帶守門。系統從未上線，改 schema 與 v1alpha1 對外行為沒有相容性成本。

## 題 1：購物車的保存期限（`cart_lines.updated_at` 沒有讀取者）

### 業界基準（2026-12-11 查官方文件）

- commercetools：每台 cart 有 `deleteDaysAfterLastModification`，最後修改後滿 N 天刪除，專案預設 90 天，登入顧客的 cart 也一樣（[Project carts settings](https://docs.commercetools.com/api/projects/carts)、[2020-01-08 release](https://docs.commercetools.com/api/releases/2020-01-08-default-project-values-for-deletion)）。
- Saleor：依「最後一次變更」自動刪未完成的 checkout：無列 6 小時、匿名 30 天、有使用者或 email 的 90 天（[Checkout lifecycle](https://docs.saleor.io/developer/checkout/lifecycle)）。
- Shopify Storefront API：未使用、放棄的 cart 建立後 30 天內過期（[Cart guide](https://shopify.dev/docs/storefronts/headless/building-with-the-storefront-api/cart)）。

結論：三家都讓登入者的購物車也過期，依據是最後修改時間；登入者的常見期限是 90 天。本簡報前一版寫的「登入者購物車常見不過期」是錯的，已撤回。

### 既有機制為什麼存在

Java 的 `updated_at` 由 trigger 寫，沒有讀取者；舊的 `GuestCartCleanupJob` 只清訪客車，登入者的列永久保存。新模組照搬了「登入者不過期」，`updated_at` 也沒有讀取者（`rg -n "UpdatedAt|updated_at" backend/internal/modules/cart backend/internal/httpapi/cart -g '!*_test.go'`：只有 3 支寫入 query、`models.go` 與 schema）。

### 選項

| 選項 | 內容 | 失敗條件 | 可逆性 |
|---|---|---|---|
| A 照基準：90 天未修改就刪（建議） | 保留 `updated_at` 當最後修改時間，加索引 `(buyer_id, updated_at)` 供 job 讀；cart 新增 River 週期 job，每天分批刪除 `updated_at < now - 90 天` 的列（以買家為單位整台刪，與寫入共用每位買家的 advisory lock，避免刪到剛加入的列）；期限是模組常數；`cart.md` 寫明保存期限 | 買家 90 天沒動購物車，回來發現清空（三家都接受這個結果） | 期限改常數即可 |
| B 刪欄位，不設過期 | 刪 `updated_at` | 偏離三家基準；已下架商品長期佔住 100 列上限；個資留存沒有期限 | 上線後再加回時，既有列沒有真實最後修改時間 |
| C 維持現狀 | 欄位不動 | 留一個沒有讀取者的欄位，讓人以為已有過期機制 | — |

以整台為單位：commercetools 與 Saleor 的期限都掛在整台 cart，不是單列；本模組沒有 cart 父列，所以「整台的最後修改時間」是該買家所有列的 `max(updated_at)`，job 刪「最大值也超過 90 天」的買家的全部列。

### 限制帳

| 限制 | 類別 | 來源 |
|---|---|---|
| 系統未上線，沒有使用資料可以調整期限 | REAL（缺資料）：所以照業界預設 90 天，不自訂 | 根目錄 `AGENTS.md` |
| 收尾想少改程式 | SELF-IMPOSED，不採用 | — |

推翻建議的事實：產品決定購物車要永久保存（例如當成收藏清單使用）。那時要另做收藏功能，不是延長購物車。

## 題 2：查不到的 SKU 歸在店家 ID 0 的一組

### 事實

catalog 的 SKU 與商品只軟刪（`db/queries/products.sql:39,58,64`；店家退場 `purge_retired_store` 也是軟刪，`products.sql:455,458`），全 repo 沒有 `DELETE FROM` `catalog.product_skus`／`catalog.products`。`GetSkuSnapshots`（`exports.sql:32`）不過濾 `deleted_at`，已刪的 SKU 仍回傳店家與 `sku_deleted`。Java product-service 的硬刪只影響它自己的資料庫，cart 不讀。所以「查不到」只在資料不一致時發生。`cart_lines.sku_id` 沒有跨 schema 外鍵；「只軟刪」沒有測試守著。

### 業界基準

官方文件沒找到 Shopify、commercetools 對「line 指向已刪商品」的明文處理（2026-12-11 搜尋；Shopify 社群回報封存商品會讓 cart 查詢回 null 錯誤，是被當成 bug 回報的）。治本的做法是跨邊界的參照完整性：擁有資料的一方不硬刪（墓碑／軟刪，讀取方看得到「已刪」），或硬刪時發事件讓依賴方在同一個 transaction 清掉參照。repo 已有後者的模式：cart 訂閱 `BuyerDeleted` 在發布者的 transaction 內刪列（`internal/app/cart.go`）。兩者都成立時，「查不到」就是程式錯誤，不需要給它一個對外的表示法。

### 既有機制為什麼存在

讓查不到的列沿用「依店家分組」的結構（`internal/line/assemble.go`），handler 對 0 特判不設店家卡片，`line.go:228` 對 0 跳過自己店檢查。

### 選項

| 選項 | 內容 | 失敗條件 | 可逆性 |
|---|---|---|---|
| A 改回內部錯誤，加守門（建議） | 查不到是不變條件被破壞，回 internal；拿掉 0 的特判；加 arch 測試禁止 catalog 對 `product_skus`、`products` 寫 `DELETE`。要同步改 `cart.md` §4、計畫 B6-3 的驗收、integration 測試、`mutation/b6-3.json` | 只要有一列資料不一致，整台購物車打不開；`RemoveCartItems` 寫完後會重讀購物車，買家無法自救，只能靠修資料 | 可逆 |
| B 讀取時自動移除查不到的列 | 拿掉 0 的特判，`GetCart` 略過並刪除這類列，加同一個守門 | 掩蓋資料錯誤；讀取路徑帶寫入 | 可逆 |
| C 維持 0 號組，記進盤點表 | CARRYOVER 寫明 | 每個新消費端（B8、App）都要知道 0 的意思 | 可逆，消費端越多越貴 |

### 限制帳

| 限制 | 類別 | 來源 |
|---|---|---|
| 未上線，對外行為可改 | REAL（允許改） | 根目錄 `AGENTS.md` |
| catalog 收尾（B4-6、B4-7）未完成，可能新增清理 | REAL（尚未決定的步驟；守門讓它違反時 CI 變紅） | `2026-11-24-b4-catalog.md` |
| 收尾想少改程式 | SELF-IMPOSED | — |

推翻建議的事實：catalog 決定要硬刪（例如保存期限清理）。那時照基準由 catalog 發刪除事件、cart 在同一個 transaction 刪列，守門的 arch 測試改成要求有這個訂閱；不是改採 B。
