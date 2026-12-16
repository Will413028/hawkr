# 賣家商品列表：完整編輯只有一個編輯頁，列上的快速動作各走單一欄位的 API，列表不顯示 hashtag

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-13） |
| 領域 | frontend |
| 日期 | 2026-12-13 |
| 影響範圍 | `website/features/seller-center/products/`、`website/features/seller-center/inventory/InventoryPage.tsx`、`website/features/product-editor/` |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D95、B4-6b2d、B4-6b3；ADR `2026-12-11-delegated-workspace-same-pages-no-per-write-confirm.md` |

## 脈絡

舊的 `ProductEditDrawer` 從商品列表與庫存頁的列開啟：收合時是「快速編輯」（逐 SKU 改價格、原價、庫存，上架／下架按鈕），展開後是整份商品表單（`ProductFormSections`）。它建在舊 REST 的部分更新上。新契約的 `UpdateProduct` 是整份取代並帶 etag、沒有 update_mask；庫存是逐 SKU 的 `SetStock`（比對預期值後寫入）／`AdjustStock`；`SetProductStatus` 帶 etag，`SellerProductSummary` 已有 etag。B4-6b2c 建共用編輯器 `features/product-editor/` 並刪掉抽屜依賴的舊表單。列表摘要沒有 hashtag；`MyProductFilter.query` 比對 `searchable_text`，已含標籤名稱。

約束帳：
- inherited：舊抽屜的形狀來自舊 REST 的部分更新，新契約下不成立。
- inherited：計畫原寫「InventoryPage 到 6b3 前仍要能用抽屜」——計畫分段是我方自定；6b2d 與 6b3 同一次推送，沒有上線空窗。
- inherited：舊列表顯示 hashtag——與舊程式一致，無需求來源。
- external：無（系統未上線）。

## 選項

1. **業界基準：單一完整編輯頁，列上只有單一欄位、單一 SKU 的快速動作**。Shopify 後台列表進商品頁，價格與數量另有批次編輯器與庫存頁逐規格調整（help.shopify.com/en/manual/products/bulk-editing-products、help.shopify.com/en/manual/products/inventory）；Amazon Seller Central「Manage All Inventory」在列上改價格與數量。列表的欄位是摘要，標籤是篩選條件不是欄位（Shopify 商品列表）。
2. **抽屜內嵌共用編輯器（抽屜版型）**：保留現有互動；一個編輯器要維護兩種呈現，6b2d 要等 6b2c 的介面，含選項軸、SKU 矩陣、圖庫與描述區塊的整份表單塞進抽屜。
3. **舊抽屜留到 6b3**：違反「呼叫端遷完才刪、不留新舊並行」，舊 `seller-repo` 路徑多活一波。
4. **hashtag 另一選項**：在 `SellerProductSummary` 加 hashtag——契約變更、列表每頁多 join 一張表，換來一個業界列表不放的欄位。

## 決定

- 刪除 `ProductEditDrawer` 與其 hook；列表與庫存頁的「編輯」連到 6b2c 的編輯路由（賣家 `/seller-center/products/{id}/edit`、代行 `/adm/{storeId}/products/{productId}/edit`）。
- 列上的快速動作：上下架用 `SetProductStatus` 帶摘要的 etag；逐 SKU 價格面板（價格、原價）以 `GetMyProduct` 讀、只改 SKU 價格、帶讀到的 etag 以 `UpdateProduct` 整份寫回，版本衝突顯示一句文字並重新讀取；逐 SKU 庫存在庫存頁以 `SetStock` 就地調整（B4-6b3）。
- 賣家商品列表不顯示 hashtag，標籤搜尋走 `query`；分類名稱以公開分類樹對照 `category_id`，與編輯器同源。

## 理由

選 1：只有一個編輯器，快速動作各自對應伺服器的單一欄位操作與並行控制（etag、預期庫存值），不需要第二份表單或部分更新契約。代價：價格面板是讀改寫兩次往返，且整份寫回時若他人同時改了別的欄位會以版本衝突拒絕、要重試；列表少了標籤一行。選 2 保留互動但維護成本高且塞不下新表單；選 3 留下並行舊路徑；選 4 為業界不放的欄位改契約。

## 預期結果

- `rg -n "ProductEditDrawer|useProductEditDrawer" website` 零命中（B4-6b2d 完成時）。
- 列表上下架、價格面板送出都帶 etag，mutation 拿掉 etag 測試變紅。

## 撤銷條件

- 賣家需要一次改多件商品的價格：加批次價格編輯（另立步驟，可能需要單一欄位的價格 RPC）。
- 有需求來源要求在列表依標籤管理商品：在摘要加 hashtag（加欄位，可逆）。

## 追蹤

- 計畫 B4-6b2d、B4-6b3 已依本決定改寫。

## 審查紀錄

- brief 由獨立 subagent 審查：findings 6（blocking 2：快速編輯的實際功能、上下架去向），已改入選項 1；Shopify／Amazon 的描述憑記憶，未逐頁核對。brief 取得方式：本機 scratchpad，未進版控。
