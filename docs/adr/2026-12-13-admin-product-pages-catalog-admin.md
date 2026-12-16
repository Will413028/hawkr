# admin 商品頁改用 CatalogAdminService：只顯示識別、擁有者與狀態，別的領域資料以引用取得

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-13） |
| 領域 | catalog |
| 日期 | 2026-12-13 |
| 影響範圍 | `api/hawkr/admin/catalog/v1alpha1/catalog.proto`、`api/hawkr/admin/seller/v1alpha1/seller.proto`、`backend/internal/modules/catalog`、`backend/internal/modules/seller`、`admin/src/app/admin/products`、merchants 詳情頁、首頁 KPI |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D93、B4-6b4 |

## 脈絡

B4-6b4 把 admin 商品頁從舊 REST 改走 `CatalogAdminService`。舊頁欄位來自 Java DTO 全欄位照搬（分類名、店名、產地、重量尺寸、運送方式、createdBy、庫存、特價），列表以頁碼分頁，KPI 靠「當頁自己數」。營運人員在這頁做的事只有三件：定位商品與店家與狀態、看買家當時看到的證據快照、按下架建限制措施。admin 商品頁在計畫中只有 B4-6b4 一條會改寫，這次的形狀就是終態，重工量為 0。

約束帳：
- 「6b1 已定的 proto 不能擴」是 SELF-IMPOSED：proto 是我方擁有的 `v1alpha1`，系統未上線。
- 「舊頁有這欄所以保留」是 SELF-IMPOSED：舊頁是公司時期照搬。
- REAL：D10（catalog 不存運送方式、重量尺寸、運費）與 D63／D17（產地不在契約），是 Will 已拍板的資料歸屬。
- REAL：模組依賴方向，catalog 可依賴 seller，seller 擁有店名。

## 選項

- **店名**：catalog 回應內嵌店名／seller 新增 `BatchGetStores`（Google AIP-231），admin 以本頁 store_id 批次取／只顯示 store_id 連結。
- **分類名**：proto 加名稱／admin 端以公開 `ListCategories` 整棵樹對照 `category_id`（樹只隨 migration 變動、不分頁，可長期快取）。
- **狀態計數**：只加 `status` 篩選並沿用 `total_size`（KPI 每卡一次列表查詢）／加 `status` 篩選與 `GetProductStats`（比照 `GetStoreStats`）／捨棄計數。
- **分頁 UX**：只有下一頁與回第一頁／上一頁與下一頁、游標進網址、顯示「共 N 筆」／無限捲動。
- **庫存**：列表加總數或 `stock_status`／列表不顯示，詳情逐 SKU。

業界基線（憑記憶整理，未逐一查證）：Stripe Dashboard、Shopify 後台的列表只放識別、擁有者、狀態、時間，其餘以引用連到擁有資料的頁面；AIP-158 只給 `next_page_token`，Stripe 與 Shopify 用上一頁與下一頁箭頭加總數、沒有跳頁，Stripe 把游標放網址參數。

## 決策

- 分類名由 admin 端用 `ListCategories` 對照；`ProductSummary` 加 `category_id`。賣家名由 seller 新增 `BatchGetStores`，admin 以本頁 store_id 批次取。
- 產地、重量尺寸、運送方式、createdBy 捨棄；「平台人員改過什麼」由代行稽核頁回答。
- 庫存只在詳情逐 SKU 顯示；價格改為「售價＋原價（劃線）」，不把 `compare_at_price` 塞進舊「特價」欄。
- `ListProducts` 加 `status` 篩選，新增 `GetProductStats(store_id 選填)`；刪當頁自數的卡。
- 分頁改上一頁／下一頁，目前游標寫進網址，顯示「共 N 筆」，不做跳頁。

## 理由

取捨：失去列表一次看到店名與分類名的單請求便利，換來 catalog 不帶別人領域的資料、改名一致性不落到 catalog，且 `BatchGetStores` 之後訂單、評價等後台列表也會重用。捨棄的欄位沒有任何營運動作需要它們。keyset 游標本來就不能跳頁，業界後台也不做；游標進網址讓重新整理與分享不丟位置。分頁與版面屬 UX 變更，已由 Will 同意。

## 預期結果

- admin 商品列表為封面、標題、店名、分類名、狀態、價格區間、建立時間；詳情為 `Product` 全部加分類麵包屑。
- merchants 詳情的上架數與首頁 KPI 讀 `GetProductStats`。

## 後續

- 實作在計畫 B4-6b4；mutation 含「status 篩選被忽略 → 紅」與「下一頁不帶上一頁游標 → 紅」。
- 觸發條件：商品量大到按狀態分組計數變慢時改 counter 表，RPC 不變。

## 撤銷條件

- 營運出現「依分類或庫存篩選全平台商品」的工作（例如食安事件）：proto 加 `category_id`、`stock_status` 篩選。
- 後台需要「依店名排序商品」：批次取名無法跨頁排序，改 catalog 側索引或搜尋服務。
- token 加上到期時，頁面在 `INVALID_ARGUMENT` 回第一頁。

## 相關

- 原 B4 計畫 D93（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`）；ADR `2026-11-24-catalog-from-scratch-design.md` D10、D17、`2026-12-15-storefront-product-lists-pagination-cards-and-home-blocks.md` D63
- `docs/conventions/api-design-guidelines-connect.md`
- 決策簡報：簡報未進版控；要點已摘於本檔
- Google AIP-231 BatchGet：https://google.aip.dev/231
