# B4-6b1 決策簡報：買家端商品列表翻頁、搜尋總數、商品 sitemap（2026-12-08，Will 拍板照建議）

## 前提
- 被改的程式在 B4-6b1 之後沒有排定重寫：店面 `features/sellers/storefront/*`、店面預覽 `features/seller-center/preview/PreviewProductsTab.tsx`、市集 `lib/hooks/useMarketProducts.ts`、`lib/api/main-tab-pages.ts`、搜尋 `features/search/components/SearchResultsClient.tsx`、`features/home/components/HomeCompactSearchExperience.tsx`、`app/api/public/search/products/route.ts`。系統未上線，契約自有。
- 舊頁碼列與總數是舊 Java REST（offset＋`total`）的形狀，不是產品需求。店面第 2 頁以後本來就在瀏覽器端抓（`SellerProductsClient.tsx`），伺服器只產第一頁。

## 業界基線
- 商品列表：Baymard Institute 列表頁研究，「載入更多」＋延遲載入優於頁碼與無盡無限捲動；Shopify Storefront API、GitHub GraphQL 只有游標。
- 可分享與可爬：Google Search Central 的無限捲動指引是每段有自己的 URL、以一般連結串起；`rel=next/prev` 2019 起不再使用。
- 搜尋總數：Elasticsearch `track_total_hits` 預設精確到 10,000、超過只回下限；Algolia `nbHits`；Amazon「over N results」。Baymard 認為搜尋結果顯示件數有用。

## 決定
1. 翻頁（D60）：店面、店面預覽、搜尋結果改「載入更多」，市集維持自動載入；已載入位置以 token 寫進 URL、第一段由伺服器產生，取代 `?page=` 與 sessionStorage 頁數快照。推翻條件：需要跳頁。
2. 搜尋總數（D61）：`SearchProductsResponse` 加有上限的總數（上限內精確，超過回下限並標示），client 顯示「N 件」或「N+ 件」；`ListProducts` 不加。
3. 商品 sitemap（D62）：延後，觸發：上線前 SEO 工作；前置：後端列出所有公開商品的 keyset 路徑與規模驗證，接 `app/sitemap.ts` 分片。

## 審查
獨立審查 1 輪：findings 12（blocking 2）；修 10（搜尋範圍、URL token 選項、SEO 與約束帳措辭、sitemap 拆出、總數選項拆分、還原順序）、駁回 1（店面用 `ListStoreProducts`：該 RPC 屬 `CatalogDelegatedService`，`catalog.proto:118`）、nit 1 修（sitemap 另列靜態路由）。
