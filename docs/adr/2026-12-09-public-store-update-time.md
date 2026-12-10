# 店家公開資料的更新時間只隨公開內容改變

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-09，照業界基準） |
| 領域 | seller |
| 日期 | 2026-12-09 |
| 影響範圍 | `backend/internal/modules/seller`（`stores.public_updated_at`、`PublicStore.UpdateTime`）、`api/hawkr/seller/v1alpha1/seller.proto`（`PublicStore.update_time` 的語意）、website 店家 sitemap |

## 脈絡

`PublicStore.update_time` 唯一的消費端是 website 店家 sitemap 的 `lastModified`（`website/lib/seller/list-stores.ts`、`website/app/sitemap.ts`）。原本取 `stores.updated_at`、`first_exposed_at` 與 `store_exposures.exposable_changed_at` 最晚的一個。B4-6d 刪除 `store_exposures` 後第三個來源消失；`updated_at` 在每次寫入都前進（聯絡資料、狀態變更），proto 註解自己承認它常晚於實際的公開內容變更。

約束：
- 繼承：沿用盤點 `backend/internal/modules/seller/carryover/transport-1.md`「公開時間另含重新曝光」；不再成立：它依賴被刪除的公告表，且不符合下列基準。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：lastmod 是頁面內容（主要內容、結構化資料、連結）最後一次重大修改的時間，不準確的 lastmod 會被搜尋引擎整站忽略（Google Search Central 的 sitemap 文件與 2023 年的 lastmod 說明；Bing 的 sitemap 指引同義） | 要一個只隨公開欄位改變的時間 | 採用 |
| `max(updated_at, first_exposed_at)` | 非公開欄位與狀態變更仍讓時間前進 | 否決：不準確 |
| 另記「重新曝光時間」 | 要記上一輪的可曝光狀態，等於縮小版的 `store_exposures` | 否決：重新曝光不改頁面內容，不是 lastmod 事件；被隱藏的店不在 sitemap，恢復時以新網址出現 |
| 不給店家網址 lastmod | 少了變更提示 | 否決：有準確來源時給比不給好 |
| 再加上該店商品的變動 | 跨 catalog 模組 | 延後：觸發條件同 D62（上線前的 SEO 工作），屆時與商品 sitemap 一起設計 |

## 決策

`stores.public_updated_at` 只在公開欄位（店名、介紹、鄉鎮市區、得獎、官網、logo、封面）的值真的改變時，由同一條 UPDATE 以 `IS DISTINCT FROM` 比對新舊值後寫入；`PublicStore.UpdateTime = COALESCE(public_updated_at, created_at)`。狀態變更、可曝光翻轉、聯絡資料、內容沒變的儲存都不動它。

## 後果

- 開店時寫入的內容以 `created_at` 為準，不需要回填。
- 個資清除不清這一欄（不是個資）。
- `TestPublicUpdateTimeMovesOnlyWhenPublicContentChanges` 與 `TestPublicStoreUpdateTimeIsTheLastPublicEditOrTheCreation` 守住。
