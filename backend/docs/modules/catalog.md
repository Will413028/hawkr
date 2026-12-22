# catalog 模組行為規格

本文是單體 `catalog` 模組行為的唯一來源：商品、規格（選項軸與 SKU）、庫存與平台分類樹。決策在 ADR `docs/adr/2026-11-24-catalog-from-scratch-design.md` 與 `docs/adr/2026-12-15-catalog-write-model-and-connect-contract-decisions.md`，沿用盤點在 `backend/internal/modules/catalog/CARRYOVER.md`。實作隨 B4 各子步驟增加；本文只寫已實作的部分，其餘標明步驟。

## 1. 範圍與公開介面

- 實作在 `internal/modules/catalog`，自己的 `catalog` schema 與 migration，登記在 `internal/app/modules.go` 的 `modules()`。不依賴 fulfillment（D10：運費與配送方式歸 seller 的運費設定，B3）。
- 根套件的方法：`DeductStock`、`RestoreStock`、`AdjustStock`、`SetStock`、`SetRating`、`RecordSales`、`Categories`、`IsLeafCategory`、`CreateProduct`、`UpdateProduct`、`SetProductStatus`、`DeleteProduct`、`Product`、`PublicProduct`、`AdminProduct`、`GetEvidenceSnapshot`、`ListSellerProducts`、`CountSellerProducts`、`ListPublicProducts`、`ListPublicProductsOfStores`、`ListCollectionProducts`、`ListAdminProducts`、`AdminCreateCollection`／`AdminUpdateCollection`／`AdminDeleteCollection`／`AdminGetCollection`／`AdminListCollections`、`SuggestProductNames`、`SuggestHashtags`、`TrendingHashtags`、`ProductCards`、`ProductStoreIDs`、`StoresWithPublicProducts`、`CheckoutSnapshot`、`SkuCartInfo`、`Purchasability`、`AddFavorite`／`RemoveFavorite`、`Etag`／`ParseEtag`。
- 模組內依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 2. 資料

| 表 | 內容 |
|---|---|
| `categories` | 兩層分類樹；名稱 `LocalizedText`（JSONB，必有 zh-TW）；葉節點有 `shopify_taxonomy_id` |
| `products` | 商品：`DRAFT`／`ACTIVE`／`ARCHIVED`、`deleted_at`、價格區間與 `currency`（店家幣別的副本，`UNIQUE (id, currency)`）、反正規化計數、描述區塊 JSON、`searchable_text`（含選項軸名稱與值，pg_trgm GIN 索引）、`content_version`（etag）、`low_stock_threshold`（選填，預設 5） |
| `product_option_axes`、`product_option_values` | 0–2 個選項軸與有序的值 |
| `product_skus` | 選項值的組合；`price`、`compare_at_price`、`currency`（與商品同值，`(product_id, currency)` 外鍵到 `products` 保證相等）、`stock_qty`、`deleted_at` |
| `stock_operations`、`stock_movements` | 庫存帳本：一次操作一列（冪等鍵只有結帳的 `DEDUCT`／`RESTORE` 有，全域唯一，一個部分唯一索引；賣家的 `ADJUST`／`SET` 沒有鍵），明細是有號 delta |
| `product_images` | 圖庫與描述圖片的資產引用 |
| `product_hashtags` | 商品的 hashtag 值集合 |
| `sales_orders` | 銷量累計的去重：`order_no` 主鍵，同一筆訂單只累計一次（B8 之前 Java order 的 MQ 會重送，之後退場） |
| `restock_queue` | 補貨通知的佇列（D26）：`sku_id` 主鍵，`seq`、`due_at`、`claimed_until`（租約）、`claim_token`、`attempts`、`last_error`、`failed_at` |
| `product_collections`、`product_collection_items` | 商品集合（D66）：`kind` 是 `RULE`（篩選欄位 `category_ids`、`price_min`／`price_max` 與 `currency`（可空，CHECK 保證只在 `price_min` 或 `price_max` 有值時才有幣別）、`hashtags`＋`hashtag_all`、`store_ids`、`on_sale` 與 `sort`）或 `MANUAL`（篩選欄位全空、`sort` 為 NULL，CHECK 強制），`version` 是 etag；人工集合的商品以 `position`（0 起、集合內唯一）排序，刪集合連帶刪項目。初版 7 個集合由 migration seed（固定 UUID `01a21100-0000-7000-8000-00000000000N`） |
| `evidence_snapshots` | `capture_id`、商品、店家、捕捉時間、商品內容版本與凍結內容；唯一鍵 `(capture_id, content_kind, content_id, content_sha256)`，建立後不可改內容 |

## 3. 庫存

- 扣減（`DeductStock(ctx, key, items)`）：先插入 `stock_operations`（`ON CONFLICT DO NOTHING`），再依 SKU ID 升序逐一 `UPDATE … WHERE stock_qty >= n AND deleted_at IS NULL`，每個寫一筆 `stock_movements`（delta 為負）。任何一個 SKU 不足整次回滾，回 `*InsufficientStockError`（第一個不足的 SKU）；SKU 不存在或已刪除回 `ErrSkuNotFound`。
- 重送：同一個 key 內容相同（品項與數量，不論順序）回成功且不改庫存；內容或種類不同回 `ErrIdempotencyKeyReused`。併發的同一個 key 在 UNIQUE 上排隊，後到的看到 0 列後走重送路徑。
- 歸還（`RestoreStock(ctx, key, deductKey, items)`）：依 `deductKey` 找原扣減（不存在回 `ErrDeductionNotFound`），先鎖原扣減列，再檢查每個 SKU 的累計歸還量不超過原扣減量（`ErrRestoreExceedsDeduction`）；`items` 為空表示歸還剩下的全部（沒有剩下的也回 `ErrRestoreExceedsDeduction`）。歸還不檢查 SKU 是否已刪除。
- 賣家調整（`AdjustStock(ctx, storeID, skuID, delta, actor)`）：賣家改自己店家某個既有 SKU 的庫存，`storeID` 由呼叫端推導。用有號變動量而不是絕對值，因為 `stock_movements` 存的是有號 delta（`delta <> 0` 的只增不改帳本）。先插入 `kind = 'ADJUST'` 的 `stock_operations`，再 `UPDATE … FROM products WHERE store_id = n AND 結果 BETWEEN 0 AND 2147483647`，寫一筆 movement。SKU 不存在、不屬於該店家或已刪除（含商品已刪除）回 `ErrSkuNotFound`；結果小於 0 回 `*InsufficientStockError`；結果超過 int32 上限回 `ErrInvalidStockInput`；失敗整筆回滾（含操作列）。模組層沒有冪等鍵：同一個呼叫再做一次就是再調整一次，重送由 API 層的冪等紀錄擋下（第 10 節）。
- 輸入：key 1–200 字元、頭尾無空白；品項 1–100 個、數量為正、同一個 SKU 不重複；違反回 `ErrInvalidStockInput`。
- transaction：全部寫入在呼叫方的 transaction 內，沒有時自己開一個；呼叫方 transaction 內失敗時必須整個回滾。
- 扣減時點是「下單即扣、逾時未付歸還」（D2）；歸還的觸發在 B8。

- 賣家設定（`SetStock(ctx, storeID, skuID, quantity, expected, actor)`）：把自己店家某個 SKU 的庫存設成絕對值，比對與寫入是同一句條件式 `UPDATE … WHERE stock_qty = expected`；現值不等於 `expected` 回 `*StockMismatchError`（帶現值），整次不生效、不留操作列。成功記一列 `SET` 操作與差額 movement（差額為 0 時只有操作列）。`quantity`、`expected` 在 0 到 int32 上限。重送：同鍵且（SKU、quantity、expected）相同回成功、不再比對現值（第一次已生效）。
- `ADJUST`、`SET` 沒有模組層的冪等：沒有鍵也沒有請求雜湊，防重送只有 API 層的單一冪等層（第 10 節）。庫存調整與設定不改商品的 etag。

## 4. 分類

- 種子在 migration `catalog_taxonomy_seed`：10 個頂層分組、52 個葉節點，每個葉節點對照的 Shopify 分類 ID 在該 migration。ID 由 Shopify ID 決定（頂層由 `top:<zh-TW 名稱>`），各環境相同。
- 沒有執行期寫入與管理畫面；要改分類就加 migration。新增子層或受管制品類前先做資格審核（ADR general-ecommerce-scope-cut）。
- `IsLeafCategory`：分類存在、有上層、沒有子節點。商品只能掛葉節點。

## 5. 商品寫入（B4-2b）

呼叫端（B4-3 的 handler）從登入身分推導 `storeID` 與 `media.Uploader`（店家所屬帳號），不信任 client 送的店家；這一層每個寫入與賣家讀取都以 `storeID` 限定，商品不是這家店的或已刪除回 `ErrProductNotFound`。輸入不合法回 `*InvalidInputError{Field, Reason}`（`errors.Is(err, ErrInvalidInput)`），使用者面文字由呼叫端依欄位與原因產生。

- `CreateProduct` 建立草稿，transaction 的第一組語句取 seller 的 `LockNotRetired`（店家列的共享鎖，在新圖 `Confirm` 與 INSERT 之前）：退場轉移對店家列 `FOR UPDATE`，兩者序列化，店家已退場時回 NotFound 且不留商品，所以 `catalog.purge_retired_store` 清完之後不會有漏網的 live 商品（只有新增路徑要守門；其餘寫入都先 `LockOwnProduct`，退場清理已軟刪除的商品找不到）；`UpdateProduct` 整體取代內容（狀態不變）；`SetProductStatus` 切換狀態；`DeleteProduct` 設 `deleted_at` 並把它還在的 SKU 一併標刪除（不可還原，列與圖片引用保留；刪除後扣減與賣家調整找不到這些 SKU，歸還原扣減仍可，D2）。全部在一個 transaction，並以 `LockOwnProduct` 鎖商品列。鎖順序：新圖的 `Confirm` 在鎖商品列之前，既有 SKU 列在商品列之後一次依 ID 升序鎖住（與 `DeductStock` 同序）；`MarkDeleted` 要比對寫入前後的圖，在商品列鎖住之後（media 只 INSERT 不鎖既有列，見 media.md）。讀取（`Product`、`PublicProduct`）以一句 SQL 讀出商品列與全部子表，是一份快照（會被別的模組呼叫，不開 `InReadSnapshot`，backend/AGENTS.md 規則 3）。
- 狀態（D22）：`DRAFT`、`ACTIVE`、`ARCHIVED` 任兩個都能互切，目標不是有效狀態回 `*InvalidInputError`，切成目前狀態是 no-op。切成 `ACTIVE` 時商品必須至少有 1 張主圖，ACTIVE 的商品每次 `UpdateProduct` 也一樣，否則 `ErrActiveRequiresGalleryImage`；有生效中的 `PRODUCT` 措施時，切成 `ACTIVE` 回 `ErrActiveMeasure`；有 `OPEN` 的重刊比對待審時，切成 `ACTIVE`（含已是 `ACTIVE` 的重送）回 `ErrMatchReviewPending`（`CONTENT_MATCH_REVIEW_PENDING`，failed_precondition），不寫入任何東西。從其他狀態切成 `ACTIVE` 時店家必須已設定運費（B3 R6，經 `Deps.ShippingFeeConfigured` 讀 seller），否則回 failed_precondition＋`SHIPPING_FEE_NOT_CONFIGURED`，不寫入、不發事件；已是 `ACTIVE` 的重送、下架與編輯不檢查，運費不進可見性條件。`first_published_at` 只在第一次設成 `ACTIVE` 時填，之後不變、切回其他狀態也不清除。分類必須是葉節點。措施不修改商品狀態，撤銷後原狀態立即恢復可見性。
- 選項與 SKU（D18）：0–2 個軸，軸名稱不重複，每軸 1–50 個值且不重複；SKU 以組合辨識，每個位置的值必須在該軸的值內、沒有軸的位置為空、組合不重複；沒有軸的商品剛好一個預設 SKU；SKU 最多 100 個。價格為正整數（該幣別的最小單位，TWD 小數位 0 所以就是元），`compare_at_price` 必須大於售價。更新時組合還在就更新價格（庫存不動）、新組合新增（庫存給初始值）、不在輸入的組合以 `deleted_at` 刪除。
- 價格區間（D19）：每次 SKU 寫入的同 transaction 以沒刪除 SKU 的最小與最大價重算 `min_price`／`max_price`。
- 描述（D17 A）：`paragraph`（純文字）、`image`（新 token 或現有 `AssetID`，alt）、`list`（項目）、`table`（列的儲存格）。上限（D21）：區塊 100、描述圖片 20、整份描述的總字數 3000（段落、清單、表格文字合計）、清單 50 項、表格 50 列 × 10 欄、清單項與儲存格 200 字；上限寫在 `api/` 商品寫入訊息欄位的自訂 option，`uitext-gen` 生成 Go／TS／Dart 常數，DB CHECK 保留並由 drift 測試對齊。JSON 存在 `products.description`，圖片區塊只含 `asset_id`。
- 圖片：圖庫最多 9 張（待確認）與描述圖片都在 `product_images`（`GALLERY`／`DESCRIPTION`，各自從 0 起排序）。新 token 在同 transaction 內、鎖商品列之前 `media.ConfirmFields`（公開圖片），既有的圖以 `AssetID` 引用且必須屬於這個商品；沒有被引用的現有資產同 transaction `MarkDeleted`。Confirm 或 MarkDeleted 失敗整筆回滾。同一個 token 或資產不得出現兩次。
- hashtag（D14）：明確輸入，正規化與驗證是 `platform/hashtag`（與 social 同一份：去頭尾空白與 `#`、NFC、ASCII 小寫；字元集 a-z、0-9、漢字；1–40 字；最多 10 個）；寫入 `product_hashtags(name, display_name, position)`。
- `searchable_text`：標題、描述文字（段落、清單項、儲存格）、hashtag 名稱、分類名稱（en，缺時 zh-TW），以單一空格相接。

- 運送設定檔（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S2）：`products.shipping_profile_id BIGINT`，可空，空代表用店家預設設定檔；沒有跨 schema 外鍵，寫入時（`CreateProduct`、`UpdateProduct`）經 `Deps.ShippingProfileInStore`（seller 的 `ShippingProfileInStore`）驗證設定檔屬於同一家店，否則回 `*InvalidInputError`（欄位 `ShippingProfileID`、原因 `UNKNOWN`），小於或等於 0 回原因 `INVALID`。更新是整體取代：不帶就是清掉、回到預設。`SellerProduct.shipping_profile_id` 帶出（空代表預設）；`SkuSnapshot.ShippingProfileID` 供 cart 與結帳分組報價；`ShippingProfileUsage(storeID)` 回每個設定檔使用中（未刪除）的商品數，`OnShippingProfileDeleted` 訂閱 seller 的 `ShippingProfileDeleted`（訂閱者名稱 `catalog.shipping_profile_deleted`），在 seller 刪除設定檔的同一個交易內把使用它的商品改回未指定（不增加 `content_version`）。上架閘門 `ShippingFeeConfigured` 的意思是「店家有預設運送設定檔」。
- 金額與幣別（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S6S7）：對外契約所有金額是 `google.type.Money`（`units` 加 `nanos`，空值是欄位不設），模組內部與 DB 存該幣別最小單位的整數加 `currency`；Money 與整數只經 `internal/platform/money` 在 handler 邊界轉換，幣別表現在只有 TWD（小數位 0，與 Stripe 對 TWD 一致，不照 ISO 4217 的 2 位）。請求的 Money 若幣別不在表內、`nanos` 超出該幣別小數位、`units` 與 `nanos` 正負號不一致、或欄位缺漏，回 `INVALID_ARGUMENT` 並指向該欄位；`compare_at_price` 的幣別必須與 `price` 相同。寫入時商品每個 SKU 的幣別必須等於店家幣別（seller `stores.currency`，由 `Deps.StoreCurrency` 在寫入 transaction 內讀取，店列已被 `LockStoreNotRetired` 鎖住），不符回 `INVALID_ARGUMENT`（`skus[].price`，reason 為幣別與店家不符）；商品與 SKU 的 `currency` 是店家幣別的副本，建立時寫入。買家的價格篩選（D33）不用 Money：`ProductFilter.price_min`／`price_max` 是選填的 `int64`，單位是篩選幣別的最小單位，沒給就是沒有該端的限制；幣別由伺服器補，取自 `money.DefaultBuyerRegion`（今天是 `TW`）經 `money.CurrencyForRegion` 查得的幣別，client 不帶。`ListProductsResponse`、`SearchProductsResponse` 的 OUTPUT_ONLY 欄位 `price_filter_currency_code` 回這個幣別，不論有沒有帶價格篩選都回，client 依它決定輸入框的小數位。比對只在同幣別的商品之間進行，不換算；模組收到價格卻沒有幣別是 `INVALID_ARGUMENT`（`Price`）。分頁 token 綁定的篩選內容含價格與幣別。商品集合是營運者擁有的金額，用後台獨立的 `CollectionRuleFilter`（`price_min`／`price_max` 是 `google.type.Money`，兩端幣別必須相同且在收單表內），幣別存在集合的 `currency` 欄，列出集合商品時以集合自己的幣別比對，不取買家幣別；沒有價格條件的集合沒有幣別。指定 `collection_id` 的公開列表不帶篩選，回應的 `price_filter_currency_code` 仍是買家幣別。證據快照內容帶商品的 `currency`。

## 6. 讀取與列表

- `Product`（賣家，任何狀態、沒刪除）、`PublicProduct`（ACTIVE 或 ARCHIVED、沒刪除、店家在 `at` 可曝光；草稿回 `ErrProductNotFound`，下架的商品頁保留，D24 Q10）與 `AdminProduct`（任何店家、任何狀態、沒刪除）回完整內容：描述區塊、圖庫、選項軸、SKU、hashtag、`LowStockThreshold`、`Version`。
- 供貨狀態（D70，ADR `docs/adr/2026-12-09-public-product-availability-states.md`）：`AvailabilityOf(status, inStock)` 是唯一規則，公開商品、卡片、SKU、收藏卡片、補貨訂閱與賣家 SKU 回應都用它。商品不是 `ACTIVE`（下架、草稿、已刪的 SKU）是 `DISCONTINUED`；`ACTIVE` 時 SKU 庫存大於 0、商品至少一個 SKU 庫存大於 0 是 `IN_STOCK`，否則 `OUT_OF_STOCK`。對外是 `ProductAvailability` 的同名值，client 只依它分支，不由庫存推導。
- 版本與 etag（D24 Q5）：`Product.Version` 起始為 1，只在賣家可編輯的內容（`UpdateProduct`）與狀態（`SetProductStatus` 實際改變狀態）改變時加一；庫存調整與設定、扣減與歸還、銷量、收藏數、評分、價格區間重算都不加。`UpdateProduct` 與 `SetProductStatus` 的 `version` 必填（`< 1` 回 `*InvalidInputError`），在鎖住商品列之後比對，不符回 `ErrVersionConflict`；`DeleteProduct` 的 `version` 選填（0 不比對）。對外 etag 是 `Etag(version)`，`ParseEtag` 還原。
- 建立沒有模組層的冪等：`CreateProduct(ctx, storeID, uploader, in, actor)` 不帶 `request_id`，每次呼叫建立一個商品，`products` 沒有請求鍵與請求雜湊的欄位；防重送只有 API 層的單一冪等層（第 10 節）。新圖的 `Confirm` 與商品寫入在同一個 transaction，失敗一起回滾。
- 賣家清單與計數（Q6a、Q11）：`ListSellerProducts(storeID, SellerFilter{Status, StockStatus, Query}, after, size)` 與 `CountSellerProducts` 共用篩選。`Query` 以 `searchable_text ILIKE %query%` 比對（`%`、`_`、`\` 跳脫）；`StockStatus` 的 `LOW`、`OUT_OF_STOCK` 只比對 ACTIVE 的商品：`LOW` 是至少一個沒刪除的 SKU 庫存大於 0 且小於或等於商品的門檻（`low_stock_threshold`，沒設用 `DefaultLowStockThreshold` = 5），`OUT_OF_STOCK` 是至少一個 SKU 庫存為 0，兩者各自獨立。門檻範圍 0–9999（0 表示只有售完才提醒）。
- `ListPublicProducts(at, PublicFilter, sort, after, size)`：只含買家看得到的商品（標準可見性條件：ACTIVE、沒刪除、店家在 `at` 可曝光（`seller.pub_exposable_stores(at)`）、沒有生效中的 `PRODUCT` 下架措施（`seller.pub_content_takedowns()`）、沒有 `OPEN` 的重刊比對待審（`seller.pub_open_match_reviews()`）；條件文字只定義在 `internal/arch` 的 `CatalogVisibilityPredicate`，內嵌於每支買家面 query、由 arch lint 逐字強制；不用 DB 函式（單體規則 2、6）；單筆頁用含 ARCHIVED 的 viewable 版本）；`at` 是請求的 clock。購物車與結帳快照的 `Active`、`Purchasability` 與 `DeductStock` 用同一個定義，不可見的商品扣庫存回 `ErrProductNotPurchasable`（`PRODUCT_NOT_PURCHASABLE`）；`ProductCards` 回 `Visible`，已下架的商品直接連結仍可瀏覽（`Visible` 真、`available` 假），被措施下架、有 `OPEN` 重刊比對待審、店家不可曝光或商品沒有上架過的卡片 `Visible` 為假、買家 API 只回 id 與 `visible`，client 顯示「已無法瀏覽」且不可點；已刪除的商品只回 id 與 `deleted`。`PRODUCT_NOT_PURCHASABLE` 搭配 failed_precondition，涵蓋商品沒上架、被平台下架、有 `OPEN` 重刊比對待審與店家不可曝光（含停權），client 提示商品已無法購買並請買家從購物車移除。篩選：分類（頂層展開成它底下的葉節點）、價格區間（與 [min_price, max_price] 有交集）、hashtag（ANY／ALL）、店家、關鍵字（`searchable_text ILIKE`，GIN trigram 索引）。排序 `LATEST`（預設）、`PRICE_ASC`、`PRICE_DESC`、`SALES`、`RATING`、`RELEVANCE`（`word_similarity`，要有關鍵字）。`ListPublicProductsOfStores(at, storeIDs, …)` 是指定店家的最新上架，`storeIDs` 為空回空頁（供 buyer 的追蹤中動態）。`SuggestProductNames`、`SuggestHashtags`、`TrendingHashtags` 只算可見商品。
- 特價（`PublicFilter.OnSale`，對外 `ProductFilter.on_sale`，D66）：至少一個沒刪除的 SKU 有 `compare_at_price`。`skus_compare_at_check` 保證劃線價存在時高於售價，所以不需要比較價格，也不需要衍生欄位；條件套在每支公開列表與 `CountPublicProducts`，不帶時不篩選。
- 商品集合（D66，B4-6b1e1a）：`ListCollectionProducts(at, id, after *CollectionCursor, size)` 回集合的公開商品與集合目前的 `version`。規則集合把存下的篩選與排序交給 `ListPublicProducts`，結果與帶同樣篩選的公開列表相同；人工集合依 `position` 列出、略過買家看不到的商品（同一份 visible 條件），keyset 的 `Key` 是 `position`。`CollectionCursor.Version` 與集合目前版本不同回 `ErrCollectionCursorStale`（集合改過之後舊 token 失效），找不到回 `ErrCollectionNotFound`。對外是公開 `ListProducts` 帶 `collection_id`：與 `filter`、`sort` 互斥（帶了回 invalid_argument），`page_token` 綁定集合 ID 與版本，過期回 invalid_argument（`page_token`），不存在回 not_found。
- 集合的後台寫入（`CatalogAdminService` 的 `CreateCollection`、`UpdateCollection`、`DeleteCollection`；權限 `catalog.collections.create`／`update`／`delete`，讀取 `catalog.collections.list`／`get`）：名稱去頭尾空白後 1–100 字；規則集合的排序不指定是 `LATEST`、不接受 `RELEVANCE`，分類必須存在（可給頂層），價格下限不大於上限，hashtag 依 `platform/hashtag` 正規化後存名稱，分類至多 20、hashtag 至多 10、店家至多 50；人工集合不得帶規則、商品至多 100、不重複且必須存在且沒刪除（可以是草稿或下架，讀取時才判斷可見）。`kind` 建立後不能改。修改與刪除必帶 etag，在鎖住集合列之後比對，不符回 `ErrCollectionVersionConflict`（aborted）；修改整體取代規則與商品清單。`AdminGetCollection` 回人工集合的商品（依位置，略過已刪除的商品，草稿與下架仍列出）；`AdminListCollections` 只回集合本身，`ProductIDs` 為空，商品清單用單筆讀取。每次寫入在同一個 transaction 寫一列 `adminaudit`（`target_type = catalog_collection`，detail 記操作、種類、名稱、版本與商品 ID），稽核失敗整筆回滾。- `ListAdminProducts(AdminFilter{StoreID, Query}, after, size)`：全站沒刪除的商品，最新建立在前，回傳符合篩選的總數（每頁相同）。
- 後台商品列表（`CatalogAdminService.ListProducts`，D93）：`status` 篩選是 `DRAFT`／`ACTIVE`／`ARCHIVED` 其一，不設是不篩（`UNSPECIFIED` 不是有效值）；`total_size` 與頁面同一組條件（店家、關鍵字、狀態），每頁都回、不隨游標變；`page_token` 綁定 `query`、`store_id`、`status`，換條件後舊 token 回 `INVALID_ARGUMENT`。`ProductSummary.category_id` 是分類 ID，分類名稱由 client 以公開 `ListCategories` 對照（分類樹只隨 migration 變動）。`GetProductStats(store_id 選填)` 回沒刪除商品各狀態的數量與總數，不設 `store_id` 是全站；權限 `catalog.product_stats.get`，唯讀不留稽核。（ADR `docs/adr/2026-12-13-admin-product-pages-catalog-admin.md`）
- 分頁是 keyset（`ListCursor{Key, ID}`）：賣家與後台的 `Key` 是建立時間的微秒數，公開列表依排序決定（`LATEST` 是首次上架的微秒數，價格低到高取負值，評分乘 1000 取整，相關度乘 10^6 取整），同鍵依 ID 遞減；頁大小預設與上限 100。游標的編碼與跟請求參數的綁定在對外層（B4-3b）。列帶主圖庫第一張的 object key、沒刪除 SKU 的庫存總和（上限 int32）。
- 公開排序依排序拆成各自的 query，各有對應的索引（§10）；`searchable_text` 的 ILIKE 有 GIN 索引。
- 生效中的商品限制措施依 `seller.pub_content_takedowns()` 排除於可見性之外，不寫入 `products.status`；賣家措施期間不能重新切成 `ACTIVE`（B4-5c）。
- 重刊比對（B4-5g1c-4b）：`OPEN` 待審依 `seller.pub_open_match_reviews()` 排除於可見性之外，商品狀態維持賣家意圖；放行即恢復可見。切成 `ACTIVE` 與非草稿 `UpdateProduct` 改了標題或圖片集合時，在同一個寫入交易內排入 `catalog.screen_product` job（只帶商品 ID）。worker（`internal/screen`）在交易外讀最新商品（已刪或 `DRAFT` 就結束），取圖片指紋與 `contentmatch.Candidates`、以 `BestMatch` 計分，命中時先在 catalog 自己的交易凍結被計分的那份內容（含各圖 PDQ），再開另一筆交易呼叫 `seller.AssessRepostInTx`，以 `AssessRepostInput.EvidenceRef` 明確交出快照；證據就是評分當下的內容，之後才改的內容由結案重篩處理。凍結與 `AssessRepostInTx` 在同一個 transaction：凍結只做不鎖列的 INSERT（`catalog.evidence_snapshots` 與 media 的副本列），鎖序檢查器不追蹤，之後才依 seller → catalog → contentmatch → preservation 取鎖；worker 不鎖商品。`AssessRepostInTx` 回 `AssessActionNone` 時整個 transaction 回滾，不留快照與 SECURE 副本列；開待審時 `MatchReviewOpened` 訂閱者在同一 transaction 掛 `MATCH_REVIEW` 保全，沒有 grace。輸入、找不到、前提或權限類錯誤取消 job，其餘交給 River 重試。待審或下架期間 `AssessRepostInTx` 不處理同一內容（已有 `OPEN` 待審或生效下架），期間的編輯因此不會被篩選：`MatchReviewClosed`（`RELEASED`、`VOIDED`）與 `MeasureRevoked` 時，catalog 鎖商品後比對現況與事件帶的快照（`MatchReviewClosed.EvidenceRef`、`MeasureRevoked.EvidenceSnapshots`），標題或圖片集合不同才在同一交易排入篩選；內容沒改就不排，避免把管理員已放行的同一內容再開一次待審。鎖商品讓同時發生的編輯與結案依序執行。

## 7. 評分、銷量與補貨通知（B4-3b）

- `SetRating(ctx, productID, average, count)`：review 在自己的 transaction 內把商品的評分平均（0 到 5）與評價則數設成絕對值；沒有版本欄，並行呼叫靠商品列的行鎖序列化，後提交的勝出；不改 etag。`count` 為 0 時 `average` 必為 0，不合法回 `*InvalidInputError`，商品不存在回 `ErrProductNotFound`（已刪除的商品仍更新）。
- `RecordSales(ctx, orderNo, items)`：把一筆訂單的銷量累計到各商品（同商品先加總），同一個 `orderNo` 只累計一次（`sales_orders` 去重），重送回 nil 不再累計。與呼叫方的 transaction 同進退；任何商品不存在整筆回滾並回 `ErrProductNotFound`。在呼叫方的 transaction 內回 error 時，呼叫方必須回滾那個 transaction（這裡不開 savepoint，否則登記了訂單卻沒累計，之後的重送被去重擋下）。
- 補貨通知（D26）：SKU 由不可買變可買（庫存大於 0、SKU 未刪、商品 ACTIVE 且未刪、店家可曝光），來源不限（`SetStock`、`AdjustStock`、`RestoreStock`、商品切成 ACTIVE）。偵測與排入在寫入的 transaction 內：庫存增加後該 SKU 庫存等於增加量（即原本是 0）且此刻可買，就寫一列 `restock_queue`，`due_at` 是請求時間加 5 分鐘；商品切成 ACTIVE 對它每個沒刪除的 SKU 都寫一列，不讀庫存。
- 合併與處理中的請求：沒被認領的列不動（保留較早的 `due_at`）；被認領處理中的列只把 `seq` 加一。worker 完成時只在 `seq` 與 claim token 都沒變才刪，變了就放掉租約、`due_at` 設成現在加 5 分鐘（`RerunDelay`）、`attempts` 保留，所以處理中的轉換不會遺失。
- worker（River 週期 job，每 30 秒，`PeriodicJobs()` 與 `AddWorkers` 匯出，B4-6 接線）：以 `FOR UPDATE SKIP LOCKED` 認領到期且沒被認領（或租約已過）的列並寫 5 分鐘租約，在 transaction 外重新確認可買、讀最新的名稱與主圖，呼叫 `RestockNotifier.NotifyRestocked`；不可買就不通知、刪列。通知是一次性訂閱，重處理安全。
- 失敗：同一列 `attempts` 加一、`due_at` 退避（1 分鐘起倍增，上限 1 小時）、記 `last_error`；累計 5 次設 `failed_at` 停手，列保留，新請求會重置。
- 清訂閱：商品或 SKU 刪除的 transaction 內排一個依 `sku_id` 唯一的 River job（`catalog.restock_purge_sku`，最多 10 次），worker 呼叫 `PurgeSKUSubscriptions`。買家訂閱前由 `LockSKUForSubscription` 在訂閱的 transaction 內 `FOR SHARE` 鎖 SKU 列並確認未刪，所以刪除提交後不會再有該 SKU 的訂閱。
- 不以店家恢復曝光觸發通知（Will 2026-11-27）。

## 8. 給別的模組與轉接層的批次讀取與收藏數（B4-4a）

- `ProductCards(at, ids, includeInactive)`：沒刪除的商品的卡片（`ProductSummary`）；`includeInactive` 為假只回 ACTIVE 且店家在 `at` 可曝光的，為真任何狀態（含草稿、下架、店家不可曝光）都回，直接連結仍可瀏覽。缺席的 ID 是不存在或已刪除。
- `ProductSummary.SingleSkuID`（`single_sku_id`）只在商品有一個未刪除 SKU 時帶該 SKU ID，否則為空。
- `ProductStoreIDs(ids)`：沒刪除的商品所屬店家，任何狀態、不看曝光。
- `StoresWithPublicProducts(at)`：至少有一件 ACTIVE 且沒刪除的商品、店家在 `at` 可曝光的店家 ID，升序（沒有時是空切片）。
- `CheckoutSnapshot(skuIDs)`、`SkuCartInfo(skuIDs)`（D20，不版本化）：同一句查詢回 `SkuSnapshot`：SKU 與商品此刻的標題、選項值（以 ` / ` 串接，預設 SKU 為空）、主圖 key、售價、原價（有才有值）、庫存、商品狀態。不過濾狀態與刪除（訂單與購物車仍指向已下架、已刪除的 SKU），`Active` 是商品符合標準可見性條件且 SKU 沒刪除；不看庫存。缺席的 SKU 是不存在。配送方式、重量與尺寸不在 catalog（D10），快照不帶。
- `Purchasability(數量 map)`：可購買性的唯一判斷，購物車、結帳與補貨通知共用；每個 SKU 依序判定：不 `Active` 或查不到 → `PurchaseNotPurchasable`，庫存 0 → `PurchaseOutOfStock`，庫存小於要求數量 → `PurchaseInsufficientStock` 帶可買數量，其餘 `PurchaseOK`。單筆快照用 `SkuSnapshot.Purchase(數量)`。數量小於 1 回 `*InvalidInputError`。
- 批次輸入最多 `MaxBatchIDs`（200）個，超過或含零值回 `*InvalidInputError`；空輸入回空 map。
- `AddFavorite(productID)`／`RemoveFavorite(productID)`（D3）：buyer 在收藏列同一個 transaction 內加減收藏數，ctx 沒有 transaction 時是單句寫入；不改 etag。`AddFavorite` 對已刪除的商品回 `ErrProductNotFound`；`RemoveFavorite` 下限 0、已刪除的商品照減（計數跟著收藏列走）。重複與去重是呼叫方的事（收藏列的唯一鍵），這裡不去重。
- 轉接：`internal/legacy/catalogserver` 以舊的 product gRPC 契約服務 Java order 的 `DeductStock`、`RestoreStock`、`BatchGetProductForCheckout`；`internal/legacy/catalogconsumer` 消費 `order.cancelled`（歸還）與 `order.sales.accumulated`（銷量）。兩者的歸還鍵是 `catalogserver.RestoreKey(stock_tx_id)`，指向原扣減 `stock_tx_id`。組裝在 B4-6。

## 9. 代行寫入與批次下架（B4-5d）

- `CreateProduct`、`UpdateProduct`、`SetProductStatus` 帶明確的代行者參數（店主傳 nil），成功的寫入在商品寫入的 transaction 內發事件（`ProductCreated`、`ProductUpdated`、`ProductPublished`、`ProductUnpublished`，已在目標狀態時發 `ProductPublishRepeated`、`ProductUnpublishRepeated`）；帶代行者的事件要有稽核 handler（`delegatedactor.AuditHandler`）才發得出去。重送由 API 層的冪等紀錄在呼叫模組之前就回了第一次的結果，不進模組、不發事件。`SetProductStatus` 回傳寫入後（no-op 時是目前）在同一個 transaction 內讀出的商品。
- `UnpublishProducts`（D29）原子批次下架：商品依 ID 升序鎖列，任一項版本與目前不符整批回 `*BatchVersionConflictError`（`errors.Is(err, ErrVersionConflict)` 成立，列出全部衝突的商品）、沒有寫入；已經下架的項目視為成功（不改版本，`VersionBefore` 與 `VersionAfter` 都是目前版本）；代行者的批次裡有草稿商品整批回 `*BatchNotPublishedError`（`errors.Is(err, ErrNotPublished)`，列出全部草稿）、沒有寫入；別家或不存在的商品整批回 `ErrProductNotFound`；成功發一個 `ProductsUnpublished`（項目依商品 ID 升序），並把同一份項目回給呼叫方（呼叫方據它組回應，不再讀商品）。
- 代行者可以把商品切回草稿（`ProductDrafted`，已是草稿時 `ProductDraftRepeated`；店主同樣發這兩個事件），不得下架草稿商品（回 `ErrNotPublished`，與 social 的代行下架同規則）。
- `DeleteProduct(ctx, storeID, productID, version, actor)`、`AdjustStock`、`SetStock` 帶代行者參數（店主傳 nil）。帶代行者時在寫入的 transaction 內發 `ProductDeleted`、`ProductStockAdjusted`、`ProductStockSet`，要有稽核 handler 才發得出去；店主呼叫不發這三個事件（沒有其他訂閱者，不為它多讀商品）。`ProductStockAdjusted`、`ProductStockSet` 帶寫入後讀出的商品；`ProductDeleted` 帶刪除前讀出的商品與當時的版本（刪除後讀不到商品，稽核記的是被刪掉的內容）。庫存寫入不改商品版本，事件的版本是當下版本。
- 刪除已刪除的商品：店主與代行者都回 `ErrProductNotFound`（`NOT_FOUND`，AIP-135；D79 不依呼叫者分歧）；API 層同店同 `request_id` 的重送由冪等層在呼叫之前回第一次的結果（第 10 節），所以刪除後以同一個 `request_id` 重送仍回第一次的成功。代行的 `DeleteProduct` 必須帶 `etag`，空的回 `INVALID_ARGUMENT`（欄位 `etag`）；店主的 `etag` 選填，帶了才比對。

## 9a. 店主與代行共用的 `SellerCatalogAppService`（B4-6b2a3，D74、D75）

- 店主與代行呼叫同一支 service（ADR `docs/adr/2026-12-10-delegated-access-same-resource-service.md`）；沒有 `CatalogDelegatedService`。請求帶 `X-Delegation-Session`（加管理員的 Bearer）就是代行：目標店家只來自 session，以 session 的代行能力授權，不讀帳號；沒帶就是店主，以帳號的賣家能力（`seller.CapProductManage`）授權。
- 每支方法在 `internal/httpapi/catalog/declaration.go` 同時宣告賣家能力與代行能力、稽核動作，缺漏或多出都不能啟動：`ListMyProducts`、`GetMyProduct`、`CountMyProducts` 是 `products.read`；`CreateProduct`、`UpdateProduct`、`AdjustStock`、`SetStock` 是 `products.write`；`SetProductStatus`、`BatchArchiveProducts` 是 `products.publish`；`DeleteProduct` 是 `products.delete`（預設不授予，D75）。`SetProductStatus` 的稽核動作依目標狀態：`ACTIVE` 記 `PRODUCT_PUBLISH`、`ARCHIVED` 記 `PRODUCT_UNPUBLISH`、`DRAFT` 記 `PRODUCT_DRAFT`。
- 所有寫入必填 `request_id`（UUIDv4，AIP-155），API 層統一當冪等鍵（D79）：範圍是（被操作的店家、Connect 方法全名、`request_id`），店主與代行共用，換 session 或換人重送不重做。紀錄與寫入在同一個 transaction 提交，保存 24 小時，之後由每小時的 `idempotency.purge` 清除，到期後同鍵當新請求。存第一次的回應：成功與業務錯誤（`NOT_FOUND`、`ABORTED`、`ALREADY_EXISTS`、`FAILED_PRECONDITION`、`PERMISSION_DENIED`）原樣重播，重播不讀目前的資源；錯誤文字是第一次請求的語系；代行 session 或店家狀態的拒絕不存；驗證失敗、未登入、暫時不可用與內部錯誤不存，可用同鍵重試；圖片還在處理或尚未就緒屬於驗證失敗（`INVALID_ARGUMENT` 的欄位違規），不存，圖片就緒後同鍵重送會執行。同鍵內容不同（請求去掉 `request_id` 後的雜湊）回 `INVALID_ARGUMENT`＋`IDEMPOTENCY_KEY_REUSED`；同鍵的請求還在處理中回 `ABORTED`＋`REQUEST_IN_PROGRESS` 與 `RetryInfo`（D81），client 退避後重送。這是唯一的冪等層：模組層沒有 `request_id` 欄位、雜湊或重送分支。代行時每次嘗試都記一列稽核：執行與重播的成功是 `SUCCEEDED`（重播的列複製第一次稽核列的資源 ID、名稱、版本與批次品項），其餘是 `FAILED` 帶 reason；重播的錯誤其 reason 讀冪等紀錄存下的錯誤種類與原因（`error_kind`、`error_reason`），不從 Connect code 反推。代行的 `audit_log_id` 不進回應。
- 代行的 `ListMyProducts` 每頁最多 50 筆（`page_size` 更大時夾到 50），店主照共通上限。
- `BatchArchiveProducts`：1 到 50 項 `{product_id, etag}`，商品不得重複；整批原子（第 9 節 `UnpublishProducts`）：任一項版本不符回 `ABORTED` 與 `VERSION_CONFLICT`（`conflictingProductIds`），代行的批次含草稿回 `FAILED_PRECONDITION` 與 `PRODUCT_NOT_PUBLISHED`（`notPublishedProductIds`），都不寫入；回應依請求順序列出每項的新 etag 與 `ARCHIVED`。冪等比對的請求內容含項目順序（重播的回應依第一次的請求順序），同一個 `request_id` 換順序重送回 `IDEMPOTENCY_KEY_REUSED`。
- `SetStock` 的預期值比對失敗（模組的 `*StockMismatchError`）回 `ABORTED` 與 `VERSION_CONFLICT`（D96），`ErrorInfo.metadata` 的 `conflictTarget` 是 `stock`、`currentQuantity` 是目前的庫存（十進位字串），client 以它顯示現值、不重讀商品；訊息是英文開發者訊息，使用者句子屬於 reason。庫存不足（結果小於 0）、庫存數量不合法與上架沒有主圖的使用者句子在模組 `internal/text`（zh-TW、en），經 `catalog.*Text(ctx)` 取得。冪等重播同樣原樣重播這個 `ABORTED`。（ADR `docs/adr/2026-12-13-inventory-page-operational-stock-conflict-reason.md`）

## 10. 商品措施證據（B4-5c）

- `MeasureCreated` 的 `CONTENT_TAKEDOWN` 訂閱者同時登記公開商品圖片指紋：使用 media 的 sRGB PDQ hash，僅存品質大於 49 的圖片，標題取措施當下的商品標題；措施 owner 與關聯帳號 ID 由 seller 交易內查詢並快照。bank 條目保存措施的根來源（有 `DerivedFromMeasureID` 時取其值，否則取措施自身）與適用的內容種類（主要認定類別適用種類與條目自身種類的聯集，由 `contentmatch.Register` 併入）。`MeasureRevoked` 刪除該措施的 bank 條目；`MeasureRevised` 更新 `ends_at`，`MeasureEnded` 設為事件時間。自然到期由 `ends_at` 推導，結束後 180 天只供原 owner 比對，關聯帳號 ID 由 contentmatch cleanup job 清除。
- `MeasureCreated` 與 `MeasureRevoked` 由 catalog 在原 seller transaction 內同步訂閱。建立時只處理 `PRODUCT` 對象，鎖商品列並確認商品所屬店家等於措施店家；不符時整筆措施交易回滾。每個措施、商品只保存一份快照，內容包括商品文字、分類、價格、圖片引用、描述、選項、SKU 與 hashtag。
- `AuthorityOrderTargetsRecorded`、`AuthorityOrderHoldExtended` 與 `AuthorityOrderRevoked` 由 catalog 在 seller transaction 內同步訂閱。來函指名的商品各以 order ID 為 `capture_id` 凍結快照，SECURE 圖片副本以事件帶入的目標帳號作 `CopyToSecure` uploader，並設 `AUTHORITY_ORDER` hold 到來函 `hold_until`；商品不存在或不屬於目標帳號／指定店家時，登記 transaction 回滾。期限延長更新該 holder，撤銷釋放該 holder。`StoreRetired` 不解除主管機關來函保全；B4-6 會清理退場商品與其 live 圖片，evidence snapshots 與 SECURE 複本仍由 preservation holder 管理。
- `MatchReviewOpened` 由 catalog 在 seller transaction 內同步訂閱：`PRODUCT` 待審一定帶篩選時凍結的快照（含各圖 `pdq_hash`／`pdq_quality`），catalog 驗快照的商品與店家後加 `MATCH_REVIEW` hold；沒帶快照就回錯誤讓整筆回滾。`MeasureCreated` 帶入既有 catalog 快照參照時（確認待審），驗快照的商品與店家後從快照的標題與 PDQ 登記指紋並加 `MEASURE` hold，不讀現況商品，所以商品已改圖或軟刪仍成立。所有快照的圖片都附 PDQ（媒體有指紋時）。
- `capture_id` 是直接措施的 measure ID、主管機關來函的 order ID、比對待審的 review ID；報告建立的快照用案件 ID。快照內容不可變，依 `(capture_id, content_kind, content_id, content_sha256)` 去重。直接措施在 seller transaction 中建立快照與 `MEASURE` hold；以案件快照建立措施時沿用該 ID，另加 `MEASURE` hold；來函 snapshot 使用 `AUTHORITY_ORDER` hold。
- 圖片先複製到 SECURE，由 evidence snapshot 擁有複本。案件結案、措施撤銷或店家退場只更新 preservation holder 的期限。Cleanup 以 `FOR UPDATE SKIP LOCKED` 立即刪除沒有 active preservation hold 的快照，並在同一 transaction 對 SECURE 副本呼叫 `MarkDeleted`；不設 grace。這套清理政策與其他四個擁有快照的模組共用 `internal/platform/evidence`，catalog 只提供 claim 與刪列的 SQL。
- `GetEvidenceSnapshot` 依 snapshot ID 以 typed Protobuf message 回傳凍結內容，admin 權限為 `catalog.evidence_snapshots.get`。快照來源包括 `MEASURE`、`AUTHORITY_ORDER` 與案件證據，各自由 preservation holder 控制保存期限。
- 建立快照時，`CopyToSecure` 回 NotFound 代表引用的證據圖片無法使用，回傳帶商品 ID 的 `EvidenceImageUnavailableError`；seller handler 把錯誤映射到對應的 `Takedown.Contents[i]`，使用 catalog `internal/text` 的句子。這與商品不存在或不屬於措施店家的 `TakedownContentError` 分開處理。
- admin 轉換證據描述時，缺少圖片資料的圖片區塊或未知區塊種類都回內部錯誤，不輸出未設定 oneof 的 `EvidenceBlock`。

## 11. 內部結構

- `internal/model` 放對外型別與錯誤；`internal/stock` 是庫存的冪等扣減與歸還；`internal/taxonomy` 讀分類樹；`internal/counter` 是評分與銷量；`internal/restock` 是補貨佇列（迴圈政策在 `platform/workqueue`）、River 週期 worker、清訂閱 job 與買家訂閱的 SKU 守衛；`internal/product` 是商品的寫入、讀取與兩種列表；`internal/collection` 是商品集合的後台寫入、稽核與集合商品列表（規則集合轉呼叫 `product.ListPublic`，人工集合用 `ListPublicCollectionProducts`）；`internal/evidence` 是措施快照與清理 worker；`internal/screen` 是重刊篩選 job 與 worker；跨模組的 holder 期限由 `platform/preservation` 管理，媒體副本由快照 cleanup 在同一 transaction 呼叫 `MarkDeleted`；`internal/description` 是描述區塊的純驗證與編碼；`internal/store` 是 sqlc 的查詢套件。
- 公開列表依排序各有一支 query（`ListPublicProductsLatest`、`PriceAsc`、`PriceDesc`、`Sales`、`Rating`、`Relevance`），ORDER BY 與 keyset 條件都在有索引的欄位或運算式上（`products_public_*_idx`；`Relevance` 的比對走 `products_search_idx`，分數只對符合的列排序），不用依排序參數切換的 `CASE`，列表才不會退化成全表掃描；EXPLAIN 驗收是 `internal/app` 的 `TestBuyerVisibilityFunctionsAreInlinedAndUseNamedIndexes`。
- `RELEVANCE` 的前提：先以 trigram ILIKE 比對出符合的列，再只對這些列依 `word_similarity` 排序，成本隨符合筆數成長。延後：量測到搜尋延遲超過預算，或低選擇性關鍵字（符合筆數很大）造成退化時，改用 GiST 索引搭配 `<<->` 排序，或換搜尋引擎（D15 的觸發）。
