# B4-6b1c 決策簡報：D64 列表卡片欄位、D65 店面預覽資料來源

標記：量＝讀程式或契約確認；推＝推論；猜＝沒有依據的估計。業界來源這一輪沒有連網查證，依公開文件的已知內容撰寫，連結列出供核對（推）。

## 前提問題

- 改動對象會不會被後續步驟重寫：`MarketProductCard` 與 `mapProduct` 不在 6b2 範圍，6b1c1 改完就是最終形（量：計畫 B4-6b2 只列 `seller-repo`、代行 repo 與共用編輯器）。`PreviewProductsTab` 讀 `useSellerProducts`→`fetchSellerProducts`，而這條 hook 6b2 會整條改成 `SellerCatalogAppService`（量：計畫第 223、228 行）。所以 D65 若在 6b1c3 先改，6b2 會再碰一次同一個資料來源（推）。
- 「卡片必須維持現有樣子」是自訂限制：卡片是自家程式，系統沒上線，沒有使用者習慣要保護（量：根 `AGENTS.md`「上線前不受相容性約束」）。真正的限制只有：Q2 公開讀取不依觀看者、可快取（自家 ADR 級決策，但它背後是 CDN 快取這個實際效能理由，視為 REAL 等級的設計約束）；以及資料是否存在。

## D64：列表卡片顯示什麼、`ProductSummary` 帶什麼

### 業界基準（推，依公開文件）

| 項目 | 做法 | 來源 |
|---|---|---|
| 劃線價 | Shopify `Product.compareAtPriceRange`、`priceRange` 直接在列表物件上；Dawn 主題卡片顯示 Sale 標籤與劃線價。Amazon、momo、PChome、蝦皮卡片都顯示原價／折扣 | https://shopify.dev/docs/api/storefront/latest/objects/Product |
| 可購買 | Shopify `availableForSale` 布林；卡片只顯示「Sold out」，不顯示件數 | 同上 |
| 低庫存急迫感 | Shopify 卡片不顯示；Amazon 只在商品頁「Only N left」；Etsy 卡片偶見「Only 1 left」類徽章；Baymard 指出稀缺訊息在商品頁有效，列表上過多徽章增加掃讀負擔 | https://baymard.com/blog/list-item-design-ecommerce |
| 標籤／產地 | 主流卡片不放 tag chips；產地只在生鮮類平台（例：台灣小農平台）出現在卡片；Baymard 建議列表只放「足以比較」的屬性，依品類而定 | https://baymard.com/research/product-lists |
| 快速加購 | Shopify Dawn「Quick add」：單一 variant 直接加入，多 variant 開選擇器 modal；Amazon、momo 多規格商品導向商品頁；沒有主流平台在卡片放數量步進器給多規格商品 | https://github.com/Shopify/dawn （`quick-add.liquid`） |
| 每人狀態 | Shopify、Etsy 的列表 HTML 可快取，收藏心形在 client 端另以登入身分補（Etsy 收藏為 client 載入） | 推 |

### 現行機制為何存在（量）

- 卡片的 `stock`、`unit`、`origin`、`hashtags` 來自舊 REST 單一商品型（一商品一價），步進器上限 `Math.min(99, stock)`、`AddToCartButton` 再經 `lib/cart/resolve.ts` 用 `GetProduct` 挑「第一個可買的 SKU」（量：卡片第 56–68 行、計畫 6b1a）。
- 也就是說多規格商品從卡片加購時，買家沒選規格，系統替他挑了一個（推：這是舊單規格模型留下的錯誤行為，不是設計）。

### 選項

| 選項 | 內容 | 失敗條件 |
|---|---|---|
| A 全部跟隨契約 | 拿掉產地、標籤、劃線價、件數、單位；售完看 `availability`；收藏改 `BatchCheckFavorites` | 賣家設了折扣但列表看不出來，促銷失效（推：電商列表的價格比較是核心） |
| B A＋劃線價＋低庫存旗標 | 契約加 `compare_at_min_price` 與 `low_stock` 布林 | 低庫存旗標隨庫存變動，讓公開列表快取更快過期；而且依賣家門檻計算，語意是「商品頁級」訊息 |
| C A＋劃線價，快速加購改「單 SKU 直接加、多 SKU 進商品頁／選擇器」，拿掉步進器 | 契約加 `compare_at_min_price`、`sku_count`（或 `default_sku_id` 只在單 SKU 時設） | 若量測顯示列表直接加購轉換明顯更高（目前沒資料） |

### 建議：C

- 劃線價：加。所有對照系統都在列表帶（推）；資料已存在於 `Sku.compare_at_price`（量）。
- 低庫存、件數：不放卡片，留在商品頁。理由是件數是易變資料，違反 Q2 的快取目的（推），且主流卡片不顯示（推）。售完仍用 `availability`（量）。
- 產地、hashtag：拿掉，與 D63 對產地的處置一致（量：D63）。若之後要做品類屬性，走 D17 結構化資料，另開決策。
- 單位：拿掉；單位屬於規格（SKU option），卡片顯示價格區間即可（推）。
- 快速加購：步進器拿掉。單 SKU 商品顯示「加入購物車」直接加 `default_sku_id` 數量 1；多 SKU 顯示「選擇規格」連到商品頁（之後要 modal 再加，不需契約變更）。這同時刪掉 `resolve.ts` 替買家挑 SKU 的路徑（推：可減少一條 `GetProduct` 往返）。
- 收藏狀態：client 端登入後以 `BatchCheckFavorites` 補（量：RPC 存在）。補貨訂閱狀態：卡片不顯示（售完卡片只顯示「售完」，訂閱在商品頁）；buyer 沒有批次查補貨的 RPC（量：buyer.proto 只有 List/Subscribe/Unsubscribe），不為卡片新增。

契約變更（`ProductSummary`）：

```proto
// 各 SKU 劃線價中的最小值；沒有 SKU 設劃線價不設。
optional int64 compare_at_min_price = 14 [(google.api.field_behavior) = OUTPUT_ONLY];
optional int64 compare_at_max_price = 15 [(google.api.field_behavior) = OUTPUT_ONLY];
// 只有一個 SKU 時設，client 用它從卡片直接加入購物車。
optional string default_sku_id = 16 [(google.api.field_behavior) = OUTPUT_ONLY];
```

（用 min/max 對齊 Shopify `compareAtPriceRange` 與既有 `min_price`/`max_price`；卡片顯示「劃線 = 有 compare_at_min_price 且大於 min_price」。）

- 推翻條件：Will 的產品定位是生鮮小農（產地是購買決策核心）→ 產地改為結構化欄位加回；或上線後量到卡片步進器的加購率顯著高於「選擇規格」。
- 可逆性與成本：上線前加欄位、拿掉 UI 都可逆；成本為 proto 三個欄位＋catalog 查詢聚合＋卡片簡化，6b1c1 範圍內（推）。

| 限制 | 類型 | 來源 |
|---|---|---|
| 公開列表不依觀看者、可快取 | REAL（快取效能） | api-baseline-brief Q2 |
| 補貨批次查詢 RPC 不存在 | SELF-IMPOSED（自家契約，可加） | buyer.proto（量） |
| 卡片現有欄位與步進器 | SELF-IMPOSED | `MarketProductCard.tsx` |
| catalog 不存配送／產地 | SELF-IMPOSED（自家決策） | D10、D17、D63 |
| 多規格商品需買家選規格 | REAL（買家意圖，代挑會送錯貨） | 推 |

終態：卡片＝圖、標題、店家、價格區間＋劃線價、評分、銷量、售完標示、收藏心形（client 補）、單 SKU 加入／多 SKU 選規格。觸發：6b1c1 開工即採用。

## D65：店面預覽的資料來源

### 業界基準（推，依公開文件）

| 系統 | 做法 | 來源 |
|---|---|---|
| Shopify | 店家開店前店面有密碼頁；店家在後台登入狀態下可直接看真實店面（admin session 繞過密碼），主題預覽用 `preview_theme_id` 參數；草稿商品不出現在店面，商品編輯頁另有「Preview」 | https://help.shopify.com/en/manual/online-store/themes/password-page |
| Etsy | 開店流程中「Preview your shop」，開店後店家看的就是公開店面 | https://help.etsy.com/hc/en-us/articles/115015672808 |
| Amazon Brand Stores | 建置器內的 Preview，走賣家後台的已驗證讀取，不是公開端點 | https://advertising.amazon.com/help （Stores builder） |
| 蝦皮賣家中心 | 「我的商店」預覽是前台頁面，賣家帳號登入看自己賣場 | 推 |

共通點：沒有一家讓公開 API 依觀看者放寬；放寬發生在「店家已驗證 session 的頁面層」（Shopify 密碼繞過）或「賣家後台的已驗證讀取」（Amazon）。

### 現行機制為何存在（量）

`PreviewProductsTab` 已經讀賣家自己的清單（`fetchSellerProducts`，status=ON），再以 `previewProductRecord(item, view)` 轉成卡片。它本來就是「賣家已驗證讀取＋共用卡片」的模式，只是讀的是舊 REST；問題只出在計畫把它歸到 6b1c（公開列表遷移）。

### 前提質疑：該不該是獨立頁

真實店面頁＋本人橫幅（Shopify 模式）可省掉一套預覽頁，但店面頁是公開、可快取、伺服器渲染（量：`getCachedStore`、`getCachedSellerStorefrontProducts`）；讓它對本人換資料，就是讓公開頁依觀看者，等同 Q2 的 B 案（推）。在 Q2 下，獨立的已驗證預覽頁是正確分界；合併頁面只在「店面頁本來就不快取」時才划算。

### 選項

| 選項 | 內容 | 失敗條件 |
|---|---|---|
| A 移到 6b2，讀 `SellerCatalogAppService.ListMyProducts`（ACTIVE），共用卡片對映 | 同一條 hook 只遷一次 | 6b2 延後很久，預覽在此期間仍吃舊 REST（舊後端尚存，功能不壞，推） |
| B 公開 `ListProducts` 對本人放寬曝光 | 少一條讀取 | 公開回應依 cookie 變化，CDN 快取需 `Vary` 或私有化，違反 Q2 |
| C 店面頁本人改走 seller 讀取＋橫幅，刪預覽頁 | 少一個頁面 | 公開頁要分辨本人，失去 ISR／快取，或要在 client 端二次換資料造成閃爍 |
| D 預覽 token（簽章網址） | 可分享給他人看 | 沒有分享需求時是多餘機制（無必要條件） |

### 建議：A

- 預覽保留為賣家中心內的獨立頁，資料走 `SellerCatalogAppService.ListMyProducts(status=ACTIVE)`；卡片元件共用，對映函式從 `SellerProductSummary` 轉成與 D64 相同的卡片型別。需確認 `SellerProductSummary` 有 `min_price`/`max_price`，若 D64 加了 `compare_at_*`，賣家摘要也要同步加（推：否則預覽看不到劃線價，與真實店面不一致）。
- 6b1c3 改為空步驟，併入 6b2，翻頁依 D60 改載入更多。
- 推翻條件：出現「分享預覽給他人」需求 → 加 D；或店面頁決定不快取 → C 變便宜。
- 可逆性：完全可逆，成本為一個 hook 遷移（推）。

| 限制 | 類型 | 來源 |
|---|---|---|
| 公開讀取不依觀看者 | REAL（快取） | Q2 |
| 公開列表排除未開店店家 | SELF-IMPOSED（但正確，不應為預覽改） | catalog 曝光規則 |
| 6b2 重寫 seller 讀取 | SELF-IMPOSED（計畫排程） | 計畫 B4-6b2 |
| 舊 REST 在 6b2 前仍可用 | REAL（目前事實，推） | 舊 gateway |

終態：預覽頁＝賣家已驗證讀取＋公開卡片元件，與公開店面分開。觸發：6b2 遷移 `useSellerProducts` 時一併完成。
