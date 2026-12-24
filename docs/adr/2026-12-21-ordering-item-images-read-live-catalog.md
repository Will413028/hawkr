# 訂單明細不存商品圖，顯示時向 catalog 讀取目前封面圖（D35）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-21） |
| 領域 | fulfillment |
| 日期 | 2026-12-21 |
| 影響範圍 | `backend/internal/modules/ordering`、`backend/internal/modules/review`、`backend/internal/httpapi`（步驟 6／8 展示層） |
| 相關 | `docs/adr/2026-10-03-media-references-owner-side.md`；`docs/adr/2026-11-24-catalog-from-scratch-design.md`；`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md`（D35、步驟 3a／3b／6） |

## 脈絡

B8 步驟 3 開工前設計審查發現原計畫 `order_items` 寫「登記媒體引用」與 `media` 現況衝突，且 `catalog.SkuSnapshot` 只有 `CoverKey`、沒有 `CoverAssetID`。同樣的問題也存在於 `review.reviews.item_image_key`。

約束：
- external：系統尚未上線，無既有訂單或評價資料；無外部法規要求電商訂單明細保存商品宣傳照副本，退貨與未收到爭議另有買賣雙方於申請時獨立上傳並保留的 `after_sale_evidence`。
- inherited，仍成立：`media` 已廢除跨模組引用登記，資產由確認者擁有並於換圖時 `MarkDeleted`（`docs/adr/2026-10-03-media-references-owner-side.md`）；`catalog` 禁止硬刪商品與規格（`TestCatalogNeverHardDeletesProductsOrSkus`、`docs/adr/2026-11-24-catalog-from-scratch-design.md`）。
- inherited，不再成立：舊 Java `order_items.image_object_key` 依賴跨服務媒體引用登記與手動清理（隨 B8 刪除）。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **基準**：訂單明細不存商品圖，顯示時由展示層（`httpapi`）向 `catalog` 讀取目前商品／SKU 封面圖，無圖或 `QUOTE` 單不顯示圖（[Shopify Admin GraphQL Order](https://shopify.dev/docs/api/admin-graphql/latest/objects/Order)／Amazon 做法） | 賣家事後換圖時歷史訂單顯示最新封面圖；依賴爭議由 `after_sale_evidence` 各自舉證 | **✓ 採用** |
| eBay 成交快照模式：`order_items` 存來源圖並於結帳同 tx 入列非同步 job，commit 後 `media.CopyPublic`＋`media.Confirm` 建立訂單自有副本 | 每筆明細多存一份 R2 物件與複製 job；步驟 3b 須擴充 `catalog.SkuSnapshot` 並依賴 `media`；還需定義訂單結案後的 `MarkDeleted` 回收生命週期 | ✗ |
| 僅存不可變 `image_object_key` 文字快照（舊 Java 與現存 `review.reviews.item_image_key`） | 與 `media` 擁有者回收模型衝突：賣家換圖呼叫 `MarkDeleted` 後，歷史訂單與評價的圖片 key 會懸空失效 | ✗ |

## 決策

採基準方案（**D35**）：`ordering.order_items` 不存任何商品圖欄位，展示層（`httpapi`）於讀取訂單／評價時直接向 `catalog` 查詢目前商品／SKU 封面圖；`review.reviews.item_image_key` 於步驟 6 一併刪除並改讀 `catalog` 目前商品圖。步驟 3b 不依賴 `media`（`media` 僅供步驟 11 `after_sale_evidence` 使用）。

## 理由

`catalog` 只軟刪不硬刪，向 `catalog` 讀取目前封面圖不會出現懸空失效 key，也不必在結帳路徑維護跨模組 R2 複製與非同步回收。商品圖只是商品描述而非交易裁決證據，hawkr 退貨與「未收到」流程已有獨立上傳的 `after_sale_evidence`，不必為所有正常交易複製額外圖片。

## 預期結果

- 步驟 3a `ordering.order_items` 不含圖片欄位（已落地於 commit `a2e6a8205`）。
- 步驟 6 將 `review.reviews.order_item_id` 遷為 `UUID` 時同步刪除 `review.reviews.item_image_key`，並由 `httpapi` 讀 `catalog` 目前封面圖。

## 撤銷條件

- 未來出現營運或法規要求「爭議處理時必須比對買家下單當下的原始商品宣傳圖」且 `after_sale_evidence` 不足以支撐時，改採非同步 `media.CopyPublic` 建立訂單自有副本。

## Followup

- 步驟 6 執行 `review.reviews.item_image_key` 移除與 `httpapi` 讀取 `catalog` 目前封面圖（已列於 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 6）。
