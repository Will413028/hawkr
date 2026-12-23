# 商品瀏覽與搜尋合成一個方法，篩選選項件數用獨立方法

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；取代 `docs/adr/2026-12-15-storefront-product-lists-pagination-cards-and-home-blocks.md` 的 D61 中「`ListProducts` 不加總數」，以及 `docs/adr/2026-12-23-ios-phase-one-screens-against-industry-baseline.md` 的 P1 中選項件數放在列表回應、獨立 RPC 只當退路的部分，兩份的其餘決定不變 |
| 領域 | catalog |
| 日期 | 2026-12-23 |
| 影響範圍 | `api/hawkr/catalog/v1alpha1`、`backend/internal/modules/catalog`、`backend/internal/httpapi/catalog`、`website/`、`ios/` |
| 相關 | 計畫 `docs/plans/2026-12-22-ios-app.md` 步驟 3c、3d；契約 `docs/plans/2026-12-22-ios-app/filter-options-contract.md` |

## 脈絡

列表要補總數、各選項的件數與價格上下限。原計畫直接在 `ListProducts` 與 `SearchProducts` 各補一份欄位，並在第一頁一律回選項。兩個方法的篩選、排序、分頁相同，差別只有關鍵字；`ListProducts` 的 `collection_id` 又與篩選、排序互斥。

約束：

- 外部：無。系統從未上線，契約可以直接改。
- 繼承：App 的件數只出現在打開後的篩選面板，面板按套用才生效（Will 2026-12-23 同意的畫面）；仍成立。
- 繼承：商品查詢用 Postgres，沒有搜尋引擎；以目前規模仍成立。
- 不再成立而拿掉：「第一頁回選項」與「獨立方法只當退路」，兩者都是自訂的。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| F0 瀏覽與搜尋 | 基準：Google Retail 用同一個方法，`query` 空白就是瀏覽（[SearchRequest](https://docs.cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs.placements/search)） | 所有呼叫端要改 | 採用 |
| | 維持兩個方法（Shopify Storefront API 也分開） | 同樣的欄位與規則維護兩份 | 否決：兩者除了關鍵字沒有差別 |
| F1 選項件數 | 基準：放在搜尋的回應，請求指定才算（Google `facetSpecs`、Algolia `facets`、eBay `fieldgroups`） | 改變勾選時要連商品一起重抓，或再加「不要商品」的模式 | 否決 |
| | 獨立方法，等於 Google 的 `FACETED_SEARCH_ONLY` 模式 | 同時需要列表與件數的畫面要發兩個請求，兩者可能有瞬間落差 | 採用 |
| | 第一頁一律回 | 首頁熱銷、店家頁等呼叫端白付聚合的成本 | 否決 |
| F2 套用按鈕 | 顯示符合的件數（[NN/g](https://www.nngroup.com/articles/mobile-faceted-search/) 建議總件數隨時看得到） | 勾選改變時要重算 | 採用 |
| | 只寫「套用」 | 多個條件合起來沒有商品時，套用後才知道 | 否決 |
| F3 0 件的分類 | 停用並顯示 0（[Shopify 範例](https://shopify.dev/docs/storefronts/themes/navigation-search/filtering/storefront-filtering/support-storefront-filtering)） | 清單較長 | 採用 |
| | 隱藏 | 改條件時選項忽然消失或出現 | 否決 |

## 決策

- **F0**：`SearchProducts` 的 `query` 改為選填，空白是瀏覽；合輯的商品改用 `ListCollectionProducts`；刪除公開的 `ListProducts`。瀏覽、搜尋與合輯都回封頂 1,000 的總數。
- **F1**：新增 `GetProductFilterOptions`，回葉節點分類件數、特價件數、價格上下限與總數。計算一種選項時排除它自己的條件；選項件數是精確值。
- **F2**：面板維持按下才套用，按鈕寫「顯示 N 件商品」，超過上限時寫「超過 1,000 件」。
- **F3**：0 件的分類顯示 0 並停用，已勾的仍可取消。
- **F4**：網頁在同一次變更換到新方法；網頁顯示件數排成計畫步驟 3d，先提版面。

## 理由與代價

業界把件數放在搜尋回應，適合商品與篩選欄同時顯示、由呼叫端指定選項的通用 API。這裡的條件不同：件數在打開面板後才用，改變勾選時只需要重算件數；Postgres 的聚合本來就是另外的查詢，放在同一個回應也省不到。選項不隨排序與頁碼改變，分開後可以各自快取與重試，聚合慢也不拖累列表。

- 代價：網頁側欄要並行發兩個請求；打開面板多一次往返，面板要有載入與失敗的狀態。
- 代價：瀏覽的每一頁多一次總數查詢。
- 代價：總數封頂而選項件數精確，畫面可能同時出現「超過 1,000 件」與單一分類 3,200 件。

## 後果

重新評估的條件：

- 十萬件商品的測試資料下，選項或總數查詢超過 200 ms：停下重新決定，不自動改成近似值。
- 換成搜尋引擎，選項能與結果同一次算出。
- 商品的結構化屬性完成（計畫 D10）：在回應加一個 `repeated` 欄位，不改既有欄位。
