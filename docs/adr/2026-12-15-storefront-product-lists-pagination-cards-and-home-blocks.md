# 買家端商品列表：載入更多翻頁、有上限的搜尋總數、卡片欄位、首頁由伺服器區塊組成

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-08 至 2026-12-10；結案時補寫成文，整合 D60–D69、D72；D62 延後）；D61 中「`ListProducts` 不加總數」由 `docs/adr/2026-12-23-product-search-single-method-and-filter-options.md` 取代 |
| 領域 | frontend |
| 日期 | 2026-12-15 |
| 影響範圍 | `api/hawkr/catalog/v1alpha1`、`api/hawkr/discovery`、`backend/internal/modules/catalog`、`backend/internal/modules/discovery`、`website/features/home`、`website/features/market`、`website/features/product`、`website/features/search`、`backend/docs/modules/catalog.md` §6、§8、`backend/docs/modules/discovery.md` |
| 相關 | ADR `2026-11-24-catalog-from-scratch-design.md`（D10、D17）、`2026-12-09-public-product-availability-states.md`、`2026-10-27-general-ecommerce-scope-cut.md`；原 B4 計畫 D60–D69、D72（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

B4-6b1 把 website 買家端的商品列表、搜尋、商品頁、首頁換到新契約。舊畫面有頁碼加 sessionStorage 頁數快照、前端用「最新 100 筆」篩出七個寫死的首頁貨架（六個指向生鮮分類，新分類樹沒有）、卡片上的產地與規格單位、商品頁的宅配運送說明。

- 外部：無（未上線，部署不在線）。
- 外部：食品原產地標示規定不適用一般電商。
- 繼承：新 `Product` 不帶配送方式（ADR `2026-11-24-catalog-from-scratch-design.md` D10）、沒有產地與描述樣式（D17）；仍成立。
- 繼承：公開讀取不依觀看者，CDN 與快取不需要 `Vary`；仍成立。
- 不再成立：寫死在 website 的貨架分類名稱比對、前端的 `cycleProducts` 位移補滿。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **翻頁（D60）** 基準：Baymard 列表頁研究，「載入更多」加延遲載入優於頁碼與無盡捲動；Google 的無限捲動指引是每段有自己的 URL；Shopify Storefront API、GitHub GraphQL 只有游標 | 不能跳頁 | 採用：店面、店面預覽、搜尋改載入更多，市集維持自動載入；token 寫進 URL、第一段由伺服器產生，取代 `?page=` 與頁數快照 |
| **搜尋總數（D61）** 基準：Elasticsearch `track_total_hits`（預設精確到 10,000，超過回下限）、Algolia `nbHits`、Amazon「over N results」 | 超過上限時不精確 | 採用：`SearchProductsResponse` 加有上限的總數，client 顯示「N 件」或「N+ 件」；`ListProducts` 不加 |
| **卡片欄位（D64）** A 全部跟隨契約 | 賣家設了折扣但列表看不出來，促銷失效 | 否決 |
| B 加劃線價與低庫存旗標 | 低庫存旗標隨庫存變動讓公開列表快取更快過期，語意是商品頁級訊息 | 否決 |
| C 加劃線價，單一 SKU 直接加入購物車、多 SKU 進商品頁選規格，拿掉步進器 | 沒有列表直接加購轉換的資料 | 採用 |
| **店面預覽（D65）** 公開 `ListProducts` 對本人放寬曝光 | 公開回應依 cookie 變化，CDN 快取要 `Vary` 或私有化，違反公開讀取不依觀看者 | 否決 |
| 店面頁本人改走 seller 讀取並刪預覽頁 | 公開頁要分辨本人，失去 ISR 與快取，或 client 二次換資料閃爍 | 否決 |
| 預覽 token（簽章網址） | 沒有分享需求時多餘 | 否決 |
| 預覽併入 6b2，改讀 `SellerCatalogAppService.ListMyProducts`（ACTIVE） | 6b2 延後期間預覽仍吃舊資料 | 採用 |
| **首頁（D66）** 基準：Shopify collection（規則集合與人工集合）加首頁區塊指向集合；momo、PChome、Amazon 由營運管理版位加演算法貨架，每段各自在伺服器查詢並快取 | 要建集合與區塊的模型與後台編輯 | 採用 |
| 貨架維持寫死在 website | 分類名稱比對已失效，最新 100 筆前端篩選讓舊商品與特價商品不出現 | 否決 |
| **追蹤店家分頁（D69）** B 追蹤列表另做篩選與排序 | 重複公開列表的邏輯 | 否決；A 採用：依最新排序的時間軸，隱藏篩選與排序（Etsy、蝦皮、Instagram Shop 的追蹤中同形） |
| **商品頁配送方式（D63）** B 改讀 seller 的運費設定 | B3 是否有公開讀取 RPC 未確認 | 否決；A 採用：拿掉，B3 公開讀取就緒時再加回 |

## 決策

- **翻頁與總數（D60、D61）**：見上表。
- **卡片（D64）**：`ProductSummary` 加 `compare_at_min_price`、`compare_at_max_price`（同 Shopify `compareAtPriceRange`，取自 `Sku.compare_at_price`）與只在單一 SKU 時設定的 `single_sku_id`；`SellerProductSummary` 同步加劃線價。卡片拿掉產地、hashtag、規格單位、剩餘件數與低庫存提示（留商品頁）與數量步進器；單一 SKU 顯示「加入購物車」直接加 `single_sku_id`，多 SKU 顯示「選擇規格」連商品頁；收藏狀態登入後以 `BatchCheckFavorites` 補，補貨狀態不上卡片。
- **首頁（D66、D68、D72）**：集合歸 catalog（規則集合存 `ProductFilter` 加排序，人工集合存商品清單，`ProductFilter` 加 `on_sale`），首頁區塊歸 discovery（有序，每段指向集合、推薦店家或貼文）；定義存後端、營運可在 admin 改、各段在伺服器查詢。直接替換，不保留舊讀取當過渡（部署不在線）。首頁由伺服器元件逐段讀 `ListHomeBlocks`：各段獨立失敗即隱藏、載入沿用骨架；失敗與 partial 不快取、不當 client 初始資料；每個上游時限短於呼叫者；載入更多用 `useInfiniteQuery` 並依商品 ID 去重；刪首頁 tab-bootstrap 端點與記憶體快取。特價貨架原依省下金額排，`ProductSort` 沒有折扣排序，規則集合先依銷量。
- **產地（D67）**：不做。平台是一般電商、初版不放食品，食品原產地標示規定不適用；首頁產地專區刪除，商品不加產地欄位。
- **商品頁（D63）**：新 `Product` 不帶配送方式，商品頁拿掉宅配與運送說明區塊；同類的產地列與描述文字樣式是契約本身沒有的欄位，一併拿掉。
- **延後（D62）**：商品 sitemap。觸發：上線前 SEO 工作；前置：列出所有公開商品的 keyset 路徑與規模驗證（已併入 `backend/docs/plans/2026-09-24-go-modular-monolith.md` B4 條的延後項）。

## 後果

- 接受：賣家想依折扣排的特價貨架先依銷量；需要折扣排序時另加排序並維護折扣欄位與索引。
- 接受：搜尋列表與總數不在同一快照、每頁都重算總數（延後項，觸發：搜尋效能量測或使用者看到件數與列表不一致）。
- 重新評估：需要跳頁（回到頁碼）；營運實際上不改首頁（首頁區塊的後台編輯沒人用）；B3 公開運費讀取就緒（商品頁加回配送方式）。
