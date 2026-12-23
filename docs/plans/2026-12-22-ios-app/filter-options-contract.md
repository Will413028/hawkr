# 步驟 3c 契約草稿：列表總數與篩選選項件數

狀態：Will 2026-12-23 同意整組（D16，ADR `docs/adr/2026-12-23-product-search-single-method-and-filter-options.md`）。基底 commit `6b67e7e27`。

## 前提

- 要改的程式沒有排定重寫、搬移或刪除：`catalog` 已在單體內，`api/` 是現行契約。
- 系統從未上線，契約可以直接改。
- 在 App 裡，件數與價格上下限只出現在篩選面板，點「篩選」才打開；列表本身只顯示總數（`ios/HawkrMockups/CatalogMock.swift` 的 `FilterSheet`、`screens-brief.md`「列表與篩選」）。
- 面板編輯的是草稿條件，按「套用」才生效；草稿改變時件數要跟著重算，否則勾了「只看特價」後，分類件數仍是舊的，會篩到空結果。
- `ListProducts` 還有不需要選項的呼叫端：網頁首頁熱銷（`website/lib/api/cached.ts`）、店家頁、合輯下一頁。
- 分類固定兩層，10 個頂層、52 個葉節點，商品只掛葉節點（`backend/docs/modules/catalog.md` §4）。
- 未量測：十萬件商品時的聚合時間。

## 具名系統對照

| 題目 | 具名系統 | 計畫 3c 原文 | 差異 |
|---|---|---|---|
| 何時計算選項 | Google Retail：`facetSpecs` 是空的就不回選項（[search](https://docs.cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs.placements/search)）。Algolia：`facets` 預設是空的，不取選項（[facets](https://www.algolia.com/doc/api-reference/api-parameters/facets)）。Shopify：GraphQL 欄位，有選取才回（[ProductConnection](https://shopify.dev/docs/api/storefront/latest/connections/ProductConnection)） | 第一頁一律回 | 有，見 F1 |
| 排除自身條件 | Google：由 `excludedFilterKeys` 指定，文件以顏色為例（[FacetSpec](https://docs.cloud.google.com/retail/docs/reference/rest/v2/FacetSpec)）。Elasticsearch：以 `post_filter` 讓聚合不受該條件影響（[post_filter](https://www.elastic.co/docs/reference/elasticsearch/rest-apis/filter-search-results)） | 排除自身條件 | 無；規則固定在伺服器，不開放 client 指定 |
| 總數封頂 | Shopify 搜尋的 `totalCount` 最多 1,000（[SearchResultItemConnection](https://shopify.dev/docs/api/storefront/latest/connections/SearchResultItemConnection)） | 1,000，另有下限標記 | 無 |
| 選項件數的範圍 | Shopify 佈景主題：超過 5,000 件的 collection 不顯示篩選，搜尋的篩選只算前 1,000 筆（[storefront filtering](https://shopify.dev/docs/storefronts/themes/navigation-search/filtering/storefront-filtering/support-storefront-filtering)）。Algolia 可能回近似值並標示 | 不封頂的精確值 | 比 Shopify 嚴格；能否成立看量測 |
| 選項的格式 | Shopify：通用的 `Filter{id, label, type, values}`，選項由商家設定。Google：`Facet{key, values}` | 以種類區分 | 目前三種篩選是固定的，用具名欄位；日後的商品屬性由資料決定，屆時加一個 `repeated` 欄位，不改既有欄位 |

## 採用的方案

舊的設計有兩個問題，只補欄位會讓它們變成兩份：

- `ListProducts` 與 `SearchProducts` 的篩選、排序、分頁相同，handler 都呼叫 `ListPublicProducts`，差別只有關鍵字。網頁因此依有沒有關鍵字分成兩條路（`website/lib/market/fetchMarketPage.ts`）。
- `ListProducts` 的 `collection_id` 與 `filter`、`sort` 互斥，是另一種查詢塞在同一個方法裡。

| 題目 | 業界做法 | 建議 |
|---|---|---|
| F0 瀏覽與搜尋 | Google Retail 用同一個方法，`query` 空白就是瀏覽分類（[SearchRequest](https://retail.googleapis.com/$discovery/rest?version=v2)）。Shopify 則分開 | 合成一個 `SearchProducts`，`query` 選填；合輯獨立成 `ListCollectionProducts`；刪除 `ListProducts` |
| F1 選項件數 | Google 要求才回，另有只算選項、不回商品的 `FACETED_SEARCH_ONLY`；eBay 以 `fieldgroups` 要求（[Browse API](https://developer.ebay.com/api-docs/buy/static/api-browse.html)） | 獨立方法 `GetProductFilterOptions`，等於把 Google 的「只算選項」拆成一個方法 |
| F2 套用按鈕 | NN/g 建議手機用批次套用（[Applying Filters](https://www.nngroup.com/articles/applying-filters/)），並讓總件數隨時看得到（[Mobile Faceted Search](https://www.nngroup.com/articles/mobile-faceted-search/)） | 保留批次套用，按鈕寫「顯示 128 件商品」 |
| F3 0 件的分類 | Shopify 範例停用沒有結果且未勾的選項 | 顯示 0、停用；已勾的仍可取消 |
| F4 網頁 | 沒有查到外部依據；依根目錄 `AGENTS.md`「同一次變更更新所有消費端」 | 3c 把網頁換到新方法；件數的畫面排成計畫內的步驟 3d，先提版面 |

F1 不照抄成模式參數的理由：選項不隨排序與頁碼改變，分開才能各自快取與重試，也不會有一半欄位是空的回應。
F0 不選 Shopify 做法的理由：我們的兩個方法除了關鍵字沒有差別。

## 契約

刪除 `ListProducts` 與它的兩個訊息。

```proto
service CatalogPublicService {
  rpc SearchProducts(SearchProductsRequest) returns (SearchProductsResponse) {
    option idempotency_level = NO_SIDE_EFFECTS;
  }
  rpc GetProductFilterOptions(GetProductFilterOptionsRequest) returns (GetProductFilterOptionsResponse) {
    option idempotency_level = NO_SIDE_EFFECTS;
  }
  rpc ListCollectionProducts(ListCollectionProductsRequest) returns (ListCollectionProductsResponse) {
    option idempotency_level = NO_SIDE_EFFECTS;
  }
}

message SearchProductsRequest {
  string query = 1 [(hawkr.common.v1alpha1.limits).max_runes = 100];
  ProductFilter filter = 2;
  ProductSort sort = 3;
  int32 page_size = 4;
  string page_token = 5;
}

message ListCollectionProductsRequest {
  string collection_id = 1 [(google.api.field_behavior) = REQUIRED];
  int32 page_size = 2;
  string page_token = 3;
}

message ListCollectionProductsResponse {
  repeated ProductSummary products = 1;
  string next_page_token = 2;
  int32 total_size = 3 [(google.api.field_behavior) = OUTPUT_ONLY];
  bool total_size_is_lower_bound = 4 [(google.api.field_behavior) = OUTPUT_ONLY];
}

message GetProductFilterOptionsRequest {
  string query = 1 [(hawkr.common.v1alpha1.limits).max_runes = 100];
  ProductFilter filter = 2;
}

message GetProductFilterOptionsResponse {
  repeated CategoryFilterOption categories = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  int32 on_sale_product_count = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
  google.type.Money min_price = 3 [(google.api.field_behavior) = OUTPUT_ONLY];
  google.type.Money max_price = 4 [(google.api.field_behavior) = OUTPUT_ONLY];
  int32 total_size = 5 [(google.api.field_behavior) = OUTPUT_ONLY];
  bool total_size_is_lower_bound = 6 [(google.api.field_behavior) = OUTPUT_ONLY];
}

message CategoryFilterOption {
  string category_id = 1 [(google.api.field_behavior) = OUTPUT_ONLY];
  int32 product_count = 2 [(google.api.field_behavior) = OUTPUT_ONLY];
}
```

## 行為（現行規格在 `backend/docs/modules/catalog/public-lists.md`）

- `query` 選填：空白是瀏覽，排序預設 `LATEST`，指定 `RELEVANCE` 回 `invalid_argument`；有值是搜尋，預設 `RELEVANCE`。`GetProductFilterOptions` 的比對規則相同。`SearchProductsResponse` 的欄位不變。
- `categories`：忽略 `category_ids`，其他條件照算。只回葉節點，沒有列出的分類是 0 件。名稱由 client 以 `ListCategories` 對照；大類的件數是底下葉節點的和。
- `on_sale_product_count`：忽略 `on_sale`，其他條件照算後，有特價的商品數。
- `min_price`、`max_price`：忽略 `price_min` 與 `price_max`，其他條件照算；是符合商品的 `min_price` 最小值與 `max_price` 最大值，只看買家幣別。沒有商品時兩個都不設。
- 選項件數是精確值，不套用 1,000 的封頂；所以總數寫「超過 1,000 件」時，單一分類仍可能顯示 3,200。
- `total_size`：全部條件都套用後的總數，封頂規則與列表相同。
- 幣別：價格上下限只看買家幣別；分類與特價件數和列表一樣，只有帶價格條件時才限定幣別。目前只有 TWD，兩者沒有差別。
- 只計入買家看得到的商品，用同一份 `CatalogVisibilityPredicate`。
- `SearchProducts` 的 `total_size` 每一頁都回，瀏覽時也回。
- `ListCollectionProducts` 回總數：模組另加集合總數的方法，涵蓋規則與人工兩種，並核對頁面讀到的集合版本；不放進與首頁區塊共用的 `collectionPage`。
- 既有篩選、排序與 `page_token` 不變。

## 驗收的差異

- 「第二頁不回選項」刪除，改為「列表與搜尋不觸發聚合」。
- 排除自身條件分成分類、特價、價格三個測試與三個 mutant；另測以大類為範圍時，特價件數與價格上下限留在該大類內，分類件數不受限。
- 量測資料：十萬件商品分散在 52 個葉節點，價格有高有低，含部分特價與不可曝光的店家。既有的 `backend/internal/app/catalog_visibility_plan_integration_test.go` 把商品全放在一個分類、沒有特價，不能直接沿用。
- 量測情境：不帶條件、單一大類、寬鬆的關鍵字、全部條件並用。超過 200 ms 就停下，不自動改成近似值。
- 瀏覽時每頁多一次總數查詢：量加上前後的時間，含符合的商品很少的條件；同樣以 200 ms 為停止門檻。

## 要一起改的登記處

- 新方法：`backend/internal/httpapi/viewer.go`、`effects.go`、`httpapi/catalog/ports.go` 與 `handler_test.go` 的 `fakeModule`。
- 新查詢：`backend/internal/arch/catalogvis.go`。
- `mutation/b4-6.json` 以 `SearchProducts` 那行總數查詢為錨點，且只能有一處相符。
- `docs/conventions/api-design-guidelines-connect.md` 的「目前沒有畫面需要」總數已過時。
- 刪除 `ListProducts` 的呼叫端：`website/lib/market/fetchMarketPage.ts`、`website/lib/api/cached.ts`、`website/lib/discovery/home-blocks.ts`、`website/features/sellers/storefront/SellerProductsClient.tsx`、`website/tests/e2e/helpers/catalog-fixtures.ts`。後台的 `CatalogAdminService.ListProducts` 不動。
