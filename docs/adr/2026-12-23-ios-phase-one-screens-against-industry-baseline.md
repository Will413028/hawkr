# iOS App 第一階段的畫面對齊業界基準：放寬「不改後端」，補篩選資訊、店家頁與評價

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；P1 中選項件數放在列表回應的部分由 `docs/adr/2026-12-23-product-search-single-method-and-filter-options.md` 取代 |
| 領域 | frontend |
| 日期 | 2026-12-23 |
| 影響範圍 | `ios/`、`api/hawkr/catalog`、`backend/internal/modules/catalog`、計畫 `docs/plans/2026-12-22-ios-app.md` |
| 相關 | 取代 `docs/adr/2026-12-22-ios-phase-one-foundations.md` 的 D7 中「略過推薦店家」的部分（貼文仍略過）；P2 完成時會修訂 `docs/adr/2026-11-24-catalog-from-scratch-design.md` 的 D18 |

## 脈絡

第一版畫面提案受計畫自訂的「不改 `api/` 與後端」限制，與業界做法有三個落差：列表沒有總數與選項件數；規格是自由文字，不能篩選顏色或尺寸；店家頁延後，店家卡沒有去處。正式畫面還沒開始寫，此時改的成本最低。

約束：

- 外部：能建立帳號的 App 要能在 App 內刪除帳號；有使用者產生內容的 App 要有檢舉與封鎖（App Store 審核準則 5.1.1(v)、1.2）。上架時才生效。
- 外部：只有一位開發者。
- 不再成立而拿掉：「本階段不改後端」。後端由同一人維護，系統從未上線，沒有相容性要顧。

## 考慮過的方案

| 題目 | 決策 | 沒選的方案與理由 |
|---|---|---|
| P1 篩選資訊 | 基準：列表回總數與每個選項的件數（[Shopify Storefront API 篩選](https://shopify.dev/docs/storefronts/headless/building-with-the-storefront-api/products-collections/filter-products.md)、[Baymard 篩選件數](https://baymard.com/guidelines/467-indicating-the-number-of-matches-for-filtering-options)）。後端補總數、分類與特價的件數、價格上下限；回應格式能容納日後新增的篩選種類 | 維持現況：不動契約，但使用者套用後才知道沒有商品。引入搜尋引擎：以目前規模沒有必要，多一套要維護的索引 |
| P2 商品的結構化屬性 | 基準：依標準分類定義屬性（[Shopify Standard Product Taxonomy](https://shopify.github.io/product-taxonomy/)）。另開後端計畫，商品屬性（品牌、材質）與規格軸（顏色、尺寸）分開建模，列為上線關卡 | 放進 iOS 計畫：會牽動賣家上架表單與代管編輯，拖住 App。不做：有真實商品後要搬資料，代價最高 |
| P3 店家頁 | 基準：商城能從商品進店家。做最小店家頁（資訊、店內商品、店內搜尋與排序），首頁同時補推薦店家 | 店家卡不可點：少一個畫面，但是死路 |
| P4 評價 | 基準：能讀評價內容，星等分布可用來篩選（[Baymard 評價分布](https://baymard.com/research-articles/user-ratings-distribution-summary)）。商品頁顯示前幾則，加完整列表與檢舉 | 只有統計：少一個畫面，但看得到分數、看不到原因 |
| P5 購買按鈕 | 本階段不放，購物車是下一份計畫的第一項 | 基準是商品頁有購買按鈕；現在一起做會讓第一階段包含結帳與付款，範圍大增，而 App 在完整之前不會公開，沒有使用者受影響 |
| P6 刪除帳號 | 上架前必做，與帳號階段一起做 | 併入登入步驟：還要處理未完成訂單的等待、連帶關店與結果不明，超出登入範圍 |

## 決策

採用上表 P1–P6。

## 理由與代價

共同取捨是用較長的第一階段，換取契約與畫面一次做對。

- 代價：第一階段多一個後端步驟與兩個畫面，網頁的列表契約也會同時得到新欄位。
- 代價：選項件數要另外聚合，不能沿用先截 1000 筆的總數查詢，否則比例失真；速度還沒量。
- 代價：P2 完成前，顏色與尺寸仍不能篩選。

## 後果

重新評估的條件：

- P1：以合理的測試資料量測，聚合超過列表的延遲目標時，改成獨立 RPC 或只回總數。
- P2：確定只經營少數品類。
- P5：決定讓 App 在購物車之前公開。

後續：P2、P6 與「評價作者無法封鎖」（`BlockAuthor` 的 `review_id` 封鎖的是回覆的店家，`ReviewAuthor` 沒有識別碼）列在計畫的延後清單，收尾時搬回主清單。
