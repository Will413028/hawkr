# catalog 模組行為規格

本文是單體 `catalog` 模組行為的唯一來源：商品、規格（選項軸與 SKU）、庫存與平台分類樹。決策在 ADR `docs/adr/2026-11-24-catalog-from-scratch-design.md` 與 `docs/adr/2026-12-15-catalog-write-model-and-connect-contract-decisions.md`，沿用盤點在 `backend/internal/modules/catalog/CARRYOVER.md`。實作隨 B4 各子步驟增加；本文只寫已實作的部分，其餘標明步驟。

## 1. 範圍與公開介面

- 實作在 `internal/modules/catalog`，自己的 `catalog` schema 與 migration，登記在 `internal/app/modules.go` 的 `modules()`。不依賴 fulfillment（D10：運費與配送方式歸 `shipping` 模組，B3）。
- 根套件的方法：`DeductStock`、`RestoreStock`、`AdjustStock`、`SetStock`、`SetRating`、`RecordSales`、`Categories`、`IsLeafCategory`、`CreateProduct`、`UpdateProduct`、`SetProductStatus`、`DeleteProduct`、`VerifyLinkable`、`Product`、`PublicProduct`、`AdminProduct`、`GetEvidenceSnapshot`、`LockReportEvidenceTarget`／`FreezeReportEvidence`、`ListSellerProducts`、`CountSellerProducts`、`ListPublicProducts`、`ListPublicProductsOfStores`、`ListCollectionProducts`、`ListAdminProducts`、`AdminCreateCollection`／`AdminUpdateCollection`／`AdminDeleteCollection`／`AdminGetCollection`／`AdminListCollections`、`SuggestProductNames`、`SuggestHashtags`、`TrendingHashtags`、`ProductCards`、`ProductStoreIDs`、`StoresWithPublicProducts`、`CheckoutSnapshot`、`SkuCartInfo`、`Purchasability`、`AddFavorite`／`RemoveFavorite`、`SubscribeRestock`／`UnsubscribeRestock`／`ListRestock`／`BatchCheckRestock`、`Etag`／`ParseEtag`。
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
| `sales_orders` | 銷量累計的去重：`order_no` 主鍵，同一筆訂單只累計一次 |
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
- 扣減時點是「下單即扣、逾時未付歸還」（D2）；歸還由 `ordering` 在取消的 transaction 內觸發。

- 賣家設定（`SetStock(ctx, storeID, skuID, quantity, expected, actor)`）：把自己店家某個 SKU 的庫存設成絕對值，比對與寫入是同一句條件式 `UPDATE … WHERE stock_qty = expected`；現值不等於 `expected` 回 `*StockMismatchError`（帶現值），整次不生效、不留操作列。成功記一列 `SET` 操作與差額 movement（差額為 0 時只有操作列）。`quantity`、`expected` 在 0 到 int32 上限。重送：同鍵且（SKU、quantity、expected）相同回成功、不再比對現值（第一次已生效）。
- `ADJUST`、`SET` 沒有模組層的冪等：沒有鍵也沒有請求雜湊，防重送只有 API 層的單一冪等層（第 10 節）。庫存調整與設定不改商品的 etag。

## 4. 分類

- 種子在 migration `catalog_taxonomy_seed`：10 個頂層分組、52 個葉節點，每個葉節點對照的 Shopify 分類 ID 在該 migration。ID 由 Shopify ID 決定（頂層由 `top:<zh-TW 名稱>`），各環境相同。
- 沒有執行期寫入與管理畫面；要改分類就加 migration。新增子層或受管制品類前先做資格審核（ADR general-ecommerce-scope-cut）。
- `IsLeafCategory`：分類存在、有上層、沒有子節點。商品只能掛葉節點。

## 5. 商品寫入（B4-2b）

呼叫端（B4-3 的 handler）從登入身分推導 `storeID` 與 `media.Uploader`（店家所屬帳號），不信任 client 送的店家；這一層每個寫入與賣家讀取都以 `storeID` 限定，商品不是這家店的或已刪除回 `ErrProductNotFound`。輸入不合法回 `*InvalidInputError{Field, Reason}`（`errors.Is(err, ErrInvalidInput)`），使用者面文字由呼叫端依欄位與原因產生。

- `CreateProduct` 建立草稿，transaction 的第一組語句取 seller 的 `LockNotRetired`（店家列的共享鎖，在新圖 `Confirm` 與 INSERT 之前）：退場轉移對店家列 `FOR UPDATE`，兩者序列化，店家已退場時回 NotFound 且不留商品，所以 `catalog.purge_retired_store` 清完之後不會有漏網的 live 商品；每日的 `catalog.retired_store_sweep` 對已退場（`seller.pub_retired_stores()`）且仍有 live 商品的店家重排清除（只有新增路徑要守門；其餘寫入都先 `LockOwnProduct`，退場清理已軟刪除的商品找不到）；`UpdateProduct` 整體取代內容（狀態不變）；`SetProductStatus` 切換狀態；`DeleteProduct` 設 `deleted_at` 並把它還在的 SKU 一併標刪除（不可還原，列與圖片引用保留；刪除後扣減與賣家調整找不到這些 SKU，歸還原扣減仍可，D2）。全部在一個 transaction，並以 `LockOwnProduct` 鎖商品列。鎖順序：新圖的 `Confirm` 在鎖商品列之前，既有 SKU 列在商品列之後一次依 ID 升序鎖住（與 `DeductStock` 同序）；`MarkDeleted` 要比對寫入前後的圖，在商品列鎖住之後（media 只 INSERT 不鎖既有列，見 media.md）。讀取（`Product`、`PublicProduct`）以一句 SQL 讀出商品列與全部子表，是一份快照（會被別的模組呼叫，不開 `InReadSnapshot`，backend/AGENTS.md 規則 3）。
- 狀態（D22）：`DRAFT`、`ACTIVE`、`ARCHIVED` 任兩個都能互切，目標不是有效狀態回 `*InvalidInputError`，切成目前狀態是 no-op。切成 `ACTIVE` 時商品必須至少有 1 張主圖，ACTIVE 的商品每次 `UpdateProduct` 也一樣，否則 `ErrActiveRequiresGalleryImage`；有生效中的 `PRODUCT` 措施時，切成 `ACTIVE` 回 `ErrActiveMeasure`；有 `OPEN` 的重刊比對待審時，切成 `ACTIVE`（含已是 `ACTIVE` 的重送）回 `ErrMatchReviewPending`（`CONTENT_MATCH_REVIEW_PENDING`，failed_precondition），不寫入任何東西。從其他狀態切成 `ACTIVE` 時店家必須已設定運費（B3 R6，讀 shipping 的 `ShippingFeeConfigured`），否則回 failed_precondition＋`SHIPPING_FEE_NOT_CONFIGURED`，不寫入、不發事件；已是 `ACTIVE` 的重送、下架與編輯不檢查，運費不進可見性條件。`first_published_at` 只在第一次設成 `ACTIVE` 時填，之後不變、切回其他狀態也不清除。分類必須是葉節點。措施不修改商品狀態，撤銷後原狀態立即恢復可見性。
- 選項與 SKU（D18）：0–2 個軸，軸名稱不重複，每軸 1–50 個值且不重複；SKU 以組合辨識，每個位置的值必須在該軸的值內、沒有軸的位置為空、組合不重複；沒有軸的商品剛好一個預設 SKU；SKU 最多 100 個。價格為正整數（該幣別的最小單位，TWD 小數位 0 所以就是元），`compare_at_price` 必須大於售價。更新時組合還在就更新價格（庫存不動）、新組合新增（庫存給初始值）、不在輸入的組合以 `deleted_at` 刪除。
- 價格區間（D19）：每次 SKU 寫入的同 transaction 以沒刪除 SKU 的最小與最大價重算 `min_price`／`max_price`。
- 描述（D17 A）：`paragraph`（純文字）、`image`（新 token 或現有 `AssetID`，alt）、`list`（項目）、`table`（列的儲存格）。上限（D21）：區塊 100、描述圖片 20、整份描述的總字數 3000（段落、清單、表格文字合計）、清單 50 項、表格 50 列 × 10 欄、清單項與儲存格 200 字；上限寫在 `api/` 商品寫入訊息欄位的自訂 option，`uitext-gen` 生成 Go／TS／Dart 常數，DB CHECK 保留並由 drift 測試對齊。JSON 存在 `products.description`，圖片區塊只含 `asset_id`。
- 圖片：圖庫最多 9 張（待確認）與描述圖片都在 `product_images`（`GALLERY`／`DESCRIPTION`，各自從 0 起排序）。新 token 在同 transaction 內、鎖商品列之前 `media.ConfirmFields`（公開圖片），既有的圖以 `AssetID` 引用且必須屬於這個商品；沒有被引用的現有資產同 transaction `MarkDeleted`。Confirm 或 MarkDeleted 失敗整筆回滾。同一個 token 或資產不得出現兩次。
- hashtag（D14）：明確輸入，正規化與驗證是 `platform/hashtag`（與 social 同一份：去頭尾空白與 `#`、NFC、ASCII 小寫；字元集 a-z、0-9、漢字；1–40 字；最多 10 個）；寫入 `product_hashtags(name, display_name, position)`。
- `searchable_text`：標題、描述文字（段落、清單項、儲存格）、hashtag 名稱、分類名稱（en，缺時 zh-TW），以單一空格相接。

- 運送設定檔（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S2）：`products.shipping_profile_id BIGINT`，可空，空代表用店家預設設定檔；沒有跨 schema 外鍵，寫入時（`CreateProduct`、`UpdateProduct`）讀 shipping 的 `ShippingProfileInStore` 驗證（不上鎖，之後被刪除的引用在報價時改用預設）設定檔屬於同一家店，否則回 `*InvalidInputError`（欄位 `ShippingProfileID`、原因 `UNKNOWN`），小於或等於 0 回原因 `INVALID`。更新是整體取代：不帶就是清掉、回到預設。更新時送來的值等於商品目前存的值、而該設定檔已不在本店（存檔與刪除並行留下的引用），存成未指定；送來其他不存在的值照舊拒絕。`SellerProduct.shipping_profile_id` 帶出（空代表預設）；`SkuSnapshot.ShippingProfileID` 供 cart 與結帳分組報價；`ShippingProfileUsage(storeID)` 回每個設定檔使用中（未刪除）的商品數，`OnShippingProfileDeleted` 訂閱 shipping 的 `ShippingProfileDeleted`（訂閱者名稱 `catalog.shipping_profile_deleted`），在 shipping 刪除設定檔的同一個交易內把使用它的商品改回未指定（不增加 `content_version`）。上架閘門 `ShippingFeeConfigured` 的意思是「店家有預設運送設定檔」。
- 金額與幣別（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S6S7）：對外契約所有金額是 `google.type.Money`（`units` 加 `nanos`，空值是欄位不設），模組內部與 DB 存該幣別最小單位的整數加 `currency`；Money 與整數只經 `internal/platform/money` 在 handler 邊界轉換，幣別表現在只有 TWD（小數位 0，與 Stripe 對 TWD 一致，不照 ISO 4217 的 2 位）。請求的 Money 若幣別不在表內、`nanos` 超出該幣別小數位、`units` 與 `nanos` 正負號不一致、或欄位缺漏，回 `INVALID_ARGUMENT` 並指向該欄位；`compare_at_price` 的幣別必須與 `price` 相同。寫入時商品每個 SKU 的幣別必須等於店家幣別（seller `stores.currency`，由 `Deps.StoreCurrency` 在寫入 transaction 內讀取，店列已被 `LockStoreNotRetired` 鎖住），不符回 `INVALID_ARGUMENT`（`skus[].price`，reason 為幣別與店家不符）；商品與 SKU 的 `currency` 是店家幣別的副本，建立時寫入。買家的價格篩選（D33）不用 Money：`ProductFilter.price_min`／`price_max` 是選填的 `int64`，單位是篩選幣別的最小單位，沒給就是沒有該端的限制；幣別由伺服器補，取自 `money.DefaultBuyerRegion`（今天是 `TW`）經 `money.CurrencyForRegion` 查得的幣別，client 不帶。`SearchProductsResponse` 的 OUTPUT_ONLY 欄位 `price_filter_currency_code` 回這個幣別，不論有沒有帶價格篩選都回，client 依它決定輸入框的小數位。比對只在同幣別的商品之間進行，不換算；模組收到價格卻沒有幣別是 `INVALID_ARGUMENT`（`Price`）。分頁 token 綁定的篩選內容含價格與幣別。商品集合是營運者擁有的金額，用後台獨立的 `CollectionRuleFilter`（`price_min`／`price_max` 是 `google.type.Money`，兩端幣別必須相同且在收單表內），幣別存在集合的 `currency` 欄，列出集合商品時以集合自己的幣別比對，不取買家幣別；沒有價格條件的集合沒有幣別。指定 `collection_id` 的公開列表不帶篩選，回應的 `price_filter_currency_code` 仍是買家幣別。證據快照內容帶商品的 `currency`。

## 6. 讀取與列表

- `Product`（賣家，任何狀態、沒刪除）、`PublicProduct`（ACTIVE 或 ARCHIVED、沒刪除、店家在 `at` 可曝光；草稿回 `ErrProductNotFound`，下架的商品頁保留，D24 Q10）與 `AdminProduct`（任何店家、任何狀態、沒刪除）回完整內容：描述區塊、圖庫、選項軸、SKU、hashtag、`LowStockThreshold`、`Version`。
- 供貨狀態（D70，ADR `docs/adr/2026-12-09-public-product-availability-states.md`）：`AvailabilityOf(status, inStock)` 是唯一規則，公開商品、卡片、SKU、收藏卡片、補貨訂閱與賣家 SKU 回應都用它。商品不是 `ACTIVE`（下架、草稿、已刪的 SKU）是 `DISCONTINUED`；`ACTIVE` 時 SKU 庫存大於 0、商品至少一個 SKU 庫存大於 0 是 `IN_STOCK`，否則 `OUT_OF_STOCK`。對外是 `ProductAvailability` 的同名值，client 只依它分支，不由庫存推導。
- 版本與 etag（D24 Q5）：`Product.Version` 起始為 1，只在賣家可編輯的內容（`UpdateProduct`）與狀態（`SetProductStatus` 實際改變狀態）改變時加一；庫存調整與設定、扣減與歸還、銷量、收藏數、評分、價格區間重算都不加。`UpdateProduct` 與 `SetProductStatus` 的 `version` 必填（`< 1` 回 `*InvalidInputError`），在鎖住商品列之後比對，不符回 `ErrVersionConflict`；`DeleteProduct` 的 `version` 選填（0 不比對）。對外 etag 是 `Etag(version)`，`ParseEtag` 還原。
- 建立沒有模組層的冪等：`CreateProduct(ctx, storeID, uploader, in, actor)` 不帶 `request_id`，每次呼叫建立一個商品，`products` 沒有請求鍵與請求雜湊的欄位；防重送只有 API 層的單一冪等層（第 10 節）。新圖的 `Confirm` 與商品寫入在同一個 transaction，失敗一起回滾。
- 賣家清單與計數（Q6a、Q11）：`ListSellerProducts(storeID, SellerFilter{Status, StockStatus, Query}, after, size)` 與 `CountSellerProducts` 共用篩選。`Query` 以 `searchable_text ILIKE %query%` 比對（`%`、`_`、`\` 跳脫）；`StockStatus` 的 `LOW`、`OUT_OF_STOCK` 只比對 ACTIVE 的商品：`LOW` 是至少一個沒刪除的 SKU 庫存大於 0 且小於或等於商品的門檻（`low_stock_threshold`，沒設用 `DefaultLowStockThreshold` = 5），`OUT_OF_STOCK` 是至少一個 SKU 庫存為 0，兩者各自獨立。門檻範圍 0–9999（0 表示只有售完才提醒）。
- 公開列表、搜尋、篩選選項與商品集合：規格在 `backend/docs/modules/catalog/public-lists.md`。
- 後台商品列表（`CatalogAdminService.ListProducts`，D93）：`status` 篩選是 `DRAFT`／`ACTIVE`／`ARCHIVED` 其一，不設是不篩（`UNSPECIFIED` 不是有效值）；`total_size` 與頁面同一組條件（店家、關鍵字、狀態），每頁都回、不隨游標變；`page_token` 綁定 `query`、`store_id`、`status`，換條件後舊 token 回 `INVALID_ARGUMENT`。`ProductSummary.category_id` 是分類 ID，分類名稱由 client 以公開 `ListCategories` 對照（分類樹只隨 migration 變動）。`GetProductStats(store_id 選填)` 回沒刪除商品各狀態的數量與總數，不設 `store_id` 是全站；權限 `catalog.product_stats.get`，唯讀不留稽核。（ADR `docs/adr/2026-12-13-admin-product-pages-catalog-admin.md`）
- 分頁是 keyset（`ListCursor{Key, ID}`）：賣家與後台的 `Key` 是建立時間的微秒數，公開列表依排序決定（`LATEST` 是首次上架的微秒數，價格低到高取負值，評分乘 1000 取整，相關度乘 10^6 取整），同鍵依 ID 遞減；頁大小預設與上限 100。游標的編碼與跟請求參數的綁定在對外層（B4-3b）。列帶主圖庫第一張的 object key、沒刪除 SKU 的庫存總和（上限 int32）。
- 公開排序依排序拆成各自的 query，各有對應的索引（§10）；`searchable_text` 的 ILIKE 有 GIN 索引。
- 生效中的商品下架存在 `catalog.content_takedowns`，由 `MeasureCreated`／`ContentReleased` 訂閱者在措施的同一交易寫入與刪除（每件商品至多一列，重複回 `CONTENT_TAKEDOWN_ACTIVE`），可見性依它排除，不寫入 `products.status`；賣家措施期間不能重新切成 `ACTIVE`（B4-5c）。
- 重刊比對：`OPEN` 待審存在 `catalog.pending_match_reviews`（由 `MatchReviewOpened`／`MatchReviewClosed` 訂閱者維護，店家退場時由 `catalog` 自己的 `StoreRetired` 訂閱者在同一交易刪除該店的列，撤銷措施重新打開待審時由 `ContentReleased` 帶出，此時以待審原有的證據參照掛回 `MATCH_REVIEW` 保全；待審結案或作廢時釋放，不分信心高低；已清除店家的待審不重開），依它排除於可見性之外，商品狀態維持賣家意圖；放行即恢復可見。比對的排程與處置屬於 `moderation`（`moderation.md` §9）。catalog 只做兩件事：切成 `ACTIVE`，或非草稿的 `UpdateProduct` 改了內容識別時，在寫入的交易內以 `PublishRequired` 發 `ProductContentChanged`（只帶商品 ID；沒有 `moderation.product_content` 訂閱者時寫入失敗）；並提供 `MatchContent`／`FreezeMatched`。內容識別是標題與圖片集合的雜湊（`internal/model.ProductIdentity`），發不發事件、和先前快照比是否沒改、凍結時核對共用它；只改價格、庫存或標籤不改變它。`MatchContent` 在交易外讀最新商品（不存在、`DRAFT`、沒圖，就回無命中），以圖片指紋與 `contentmatch.Candidates`／`BestMatch` 計分。`FreezeMatched` 要在呼叫方的交易內：鎖商品列，商品不存在、已是草稿或識別與命中時不同就放棄（新內容自己的事件會再比對），否則凍結內容（含各圖 PDQ）回 `EvidenceRef`。待審以 `RELEASED`、`VOIDED` 結案（含 `ContentReleased.ReviewsClosed`）與撤銷下架時，catalog 在同一個交易內鎖商品列，以內容識別比較現況與事件帶的快照：不同、沒有快照參照或快照列讀不到才再發 `ProductContentChanged`；相同、商品不存在或是 `DRAFT` 就不發。比較在解除快照保全的同一個交易裡做，清理工作還刪不掉它。

## 7. 評分、銷量與補貨通知（B4-3b）

- `SetRating(ctx, productID, average, count)`：review 在自己的 transaction 內把商品的評分平均（0 到 5）與評價則數設成絕對值；沒有版本欄，並行呼叫靠商品列的行鎖序列化，後提交的勝出；不改 etag。`count` 為 0 時 `average` 必為 0，不合法回 `*InvalidInputError`，商品不存在回 `ErrProductNotFound`（已刪除的商品仍更新）。
- `RecordSales(ctx, orderNo, items)`：把一筆訂單的銷量累計到各商品（同商品先加總），同一個 `orderNo` 只累計一次（`sales_orders` 去重），重送回 nil 不再累計。與呼叫方的 transaction 同進退；任何商品不存在整筆回滾並回 `ErrProductNotFound`。在呼叫方的 transaction 內回 error 時，呼叫方必須回滾那個 transaction（這裡不開 savepoint，否則登記了訂單卻沒累計，之後的重送被去重擋下）。
- 補貨通知（D26）：SKU 由不可買變可買（庫存大於 0、SKU 未刪、商品 ACTIVE 且未刪、店家可曝光），來源不限（`SetStock`、`AdjustStock`、`RestoreStock`、商品切成 ACTIVE）。偵測與排入在寫入的 transaction 內：庫存增加後該 SKU 庫存等於增加量（即原本是 0）且此刻可買，就寫一列 `restock_queue`，`due_at` 是請求時間加 5 分鐘；商品切成 ACTIVE 對它每個沒刪除的 SKU 都寫一列，不讀庫存。
- 合併與處理中的請求：沒被認領的列不動（保留較早的 `due_at`）；被認領處理中的列只把 `seq` 加一。worker 完成時只在 `seq` 與 claim token 都沒變才刪，變了就放掉租約、`due_at` 設成現在加 5 分鐘（`RerunDelay`）、`attempts` 保留，所以處理中的轉換不會遺失。
- worker（River 週期 job，每 30 秒，`PeriodicJobs()` 與 `AddWorkers` 匯出，B4-6 接線）：以 `FOR UPDATE SKIP LOCKED` 認領到期且沒被認領（或租約已過）的列並寫 5 分鐘租約，在 transaction 外重新確認可買、讀最新的名稱與主圖，再分批通知訂閱者；不可買就不通知、刪列。通知是一次性訂閱，重處理安全。
- 失敗：同一列 `attempts` 加一、`due_at` 退避（1 分鐘起倍增，上限 1 小時）、記 `last_error`；累計 5 次設 `failed_at` 停手，列保留，新請求會重置。
- 訂閱：`restock_subscriptions` 是 SKU 粒度的一次性訂閱，只存待通知關聯，PK (buyer_id, sku_id)，另存 `product_id` 供清單顯示；不設到期，取消與通知後刪除，沒有終態歷史（計畫 D26）。`sku_id` 對 `product_skus` 的外鍵只是防呆（SKU 是軟刪除）。方法是 `SubscribeRestock`、`UnsubscribeRestock`、`ListRestock`（keyset，新的在前）、`BatchCheckRestock`（以商品回報任一 SKU 已訂閱，一次至多 100）。
- 訂閱與取消先以不上鎖的 `buyer.ProfileByBuyerID` 確認買家未關閉（刪除中仍可寫）。訂閱再檢查 SKU 未刪除且屬於該商品，不另外上鎖，否則回找不到；與刪除並行而留下的列由清掃處理。有沒有貨、商品是否停售（`RESTOCK_SKU_IN_STOCK`、`RESTOCK_PRODUCT_DISCONTINUED`，皆 failed_precondition；下架前已有的訂閱保留，重新上架且有貨時照補貨偵測通知，D70）由 `internal/httpapi/buyer` 經 catalog 的 port 預檢。
- 清單與批次查詢不列已刪 SKU 的訂閱，清單對已關閉的買家回空。
- 通知：一批最多 100 位訂閱者一個 transaction，刪訂閱列與發 `RestockTargeted`（帶買家、商品、SKU、名稱、主圖、時間）同交易；以 `buyer.pub_closed_buyers()` 略過已關閉的買家；還有訂閱而一批沒有進展時回錯誤。
- 已刪 SKU 的清除只有一條路：每日 `catalog.restock_orphan_sweep`（`SweepDeletedSKUs`）分批刪除，刪除前查買家的依法保留，被保留的留到下一次。刪 SKU 的 transaction 不動訂閱。
- 買家放行清除：訂閱 `buyer.BuyerErasable`（`catalog.buyer_erasable`），同交易只排 `catalog.restock_purge_buyer`；每 15 分鐘 `catalog.restock_buyer_purge_sweep` 依 `buyer.pub_erasable_buyers()` 補排，接住遺失的 job 與關閉後才寫入的列。清除時查依法保留，保留中不刪。
- 不以店家恢復曝光觸發通知（Will 2026-11-27）。

## 8. 給別的模組與轉接層的批次讀取與收藏數（B4-4a）

- `ProductCards(at, ids, includeInactive)`：沒刪除的商品的卡片（`ProductSummary`）；`includeInactive` 為假只回 ACTIVE 且店家在 `at` 可曝光的，為真任何狀態（含草稿、下架、店家不可曝光）都回，直接連結仍可瀏覽。缺席的 ID 是不存在或已刪除。
- `VerifyLinkable(productID, storeID)`：商品能否被這家店掛在貼文上，以模組的 `Now` 走 `ProductCards` 的公開可見性。看不到（不存在、刪除、未上架、店家不可曝光）回 `ErrLinkProductUnavailable`，屬於別家店回 `ErrLinkProductNotOwned`。
- `ProductSummary.SingleSkuID`（`single_sku_id`）只在商品有一個未刪除 SKU 時帶該 SKU ID，否則為空。
- `ProductStoreIDs(ids)`：沒刪除的商品所屬店家，任何狀態、不看曝光。
- `StoresWithPublicProducts(at)`：至少有一件 ACTIVE 且沒刪除的商品、店家在 `at` 可曝光的店家 ID，升序（沒有時是空切片）。
- `CheckoutSnapshot(skuIDs)`、`SkuCartInfo(skuIDs)`（D20，不版本化）：同一句查詢回 `SkuSnapshot`：SKU 與商品此刻的標題、選項值（以 ` / ` 串接，預設 SKU 為空）、主圖 key、售價、原價（有才有值）、庫存、商品狀態。不過濾狀態與刪除（訂單與購物車仍指向已下架、已刪除的 SKU），`Active` 是商品符合標準可見性條件且 SKU 沒刪除；不看庫存。缺席的 SKU 是不存在。配送方式、重量與尺寸不在 catalog（D10），快照不帶。
- `Purchasability(數量 map)`：可購買性的唯一判斷，購物車、結帳與補貨通知共用；每個 SKU 依序判定：不 `Active` 或查不到 → `PurchaseNotPurchasable`，庫存 0 → `PurchaseOutOfStock`，庫存小於要求數量 → `PurchaseInsufficientStock` 帶可買數量，其餘 `PurchaseOK`。單筆快照用 `SkuSnapshot.Purchase(數量)`。數量小於 1 回 `*InvalidInputError`。
- 批次輸入最多 `MaxBatchIDs`（200）個，超過或含零值回 `*InvalidInputError`；空輸入回空 map。
- `AddFavorite(productID)`／`RemoveFavorite(productID)`（D3）：buyer 在收藏列同一個 transaction 內加減收藏數，ctx 沒有 transaction 時是單句寫入；不改 etag。`AddFavorite` 對已刪除的商品回 `ErrProductNotFound`；`RemoveFavorite` 下限 0、已刪除的商品照減（計數跟著收藏列走）。重複與去重是呼叫方的事（收藏列的唯一鍵），這裡不去重。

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

- `MeasureCreated` 的 `CONTENT_TAKEDOWN` 訂閱者同時登記公開商品圖片指紋：使用 media 的 sRGB PDQ hash，僅存品質大於 49 的圖片，標題取措施當下的商品標題；措施 owner 與關聯帳號 ID 由 seller 交易內查詢並快照。bank 條目保存措施的根來源（有 `DerivedFromMeasureID` 時取其值，否則取措施自身）與適用的內容種類（主要認定類別適用種類與條目自身種類的聯集，由 `contentmatch.Register` 併入）。撤銷措施時 seller 直接呼叫 `contentmatch` 刪除該措施的 bank 條目；改結束時間更新 `ends_at`，提前結束設為事件時間。自然到期由 `ends_at` 推導，結束後 180 天只供原 owner 比對，關聯帳號 ID 由 contentmatch cleanup job 清除。
- `MeasureCreated` 與 `ContentReleased` 由 catalog 在原 seller transaction 內同步訂閱。建立時只處理 `PRODUCT` 對象，鎖商品列並確認商品所屬店家等於措施店家；不符時整筆措施交易回滾。每個措施、商品只保存一份快照，內容包括商品文字、分類、價格、圖片引用、描述、選項、SKU 與 hashtag。
- `AuthorityOrderTargetsRecorded`、`AuthorityOrderHoldExtended` 與 `AuthorityOrderRevoked` 由 catalog 在 seller transaction 內同步訂閱。來函指名的商品各以 order ID 為 `capture_id` 凍結快照，SECURE 圖片副本以事件帶入的目標帳號作 `CopyToSecure` uploader，並設 `AUTHORITY_ORDER` hold 到來函 `hold_until`；商品不存在或不屬於目標帳號／指定店家時，登記 transaction 回滾。期限延長時先依快照 ID 順序鎖住來函指名商品的快照再更新該 holder，指名的商品已經沒有快照的經 `Deps.RecordMissingEvidence` 回報給 seller（`TestExtendingAnOrderReportsOnlyTheSweptSnapshot`、`TestExtendingAnOrderWaitsForTheSweepHoldingTheSnapshot`）；撤銷釋放該 holder。延長與撤銷對 holder 的寫入在 commit 前才做（`preservation` 在鎖順序最後）。`StoreRetired` 不解除主管機關來函保全；B4-6 會清理退場商品與其 live 圖片，evidence snapshots 與 SECURE 複本仍由 preservation holder 管理。
- `MatchReviewOpened` 由 catalog 在 seller transaction 內同步訂閱：`PRODUCT` 待審一定帶篩選時凍結的快照（含各圖 `pdq_hash`／`pdq_quality`），catalog 驗快照的商品與店家後加 `MATCH_REVIEW` hold；沒帶快照就回錯誤讓整筆回滾。`MeasureCreated` 帶入既有 catalog 快照參照時（確認待審），驗快照的商品與店家後從快照的標題與 PDQ 登記指紋並加 `MEASURE` hold，不讀現況商品，所以商品已改圖或軟刪仍成立。所有快照的圖片都附 PDQ（媒體有指紋時）。
- `capture_id` 是直接措施的 measure ID、主管機關來函的 order ID、比對待審的 review ID；報告建立的快照用案件 ID。快照內容不可變，依 `(capture_id, content_kind, content_id, content_sha256)` 去重。`content_sha256` 只由店家與快照內容決定（圖片以原圖 asset ID 計，不含 PDQ 與商品版本），`content_version` 記建立快照當下的版本。直接措施在 seller transaction 中建立快照與 `MEASURE` hold；以案件快照建立措施時沿用該 ID，另加 `MEASURE` hold；來函 snapshot 使用 `AUTHORITY_ORDER` hold。
- 圖片先複製到 SECURE，由 evidence snapshot 擁有複本。案件結案、措施撤銷或店家退場只更新 preservation holder 的期限。Cleanup 以 `FOR UPDATE SKIP LOCKED` 立即刪除沒有 active preservation hold 的快照，並在同一 transaction 對 SECURE 副本呼叫 `MarkDeleted`；不設 grace。這套清理政策與其他四個擁有快照的模組共用 `internal/platform/evidence`，catalog 只提供 claim 與刪列的 SQL。
- 檢舉證據由呼叫端在自己的 transaction 內分兩步取得：`LockReportEvidenceTarget` 鎖商品列，`FreezeReportEvidence` 以案件 ID 凍結快照並設 `REPORT_CASE` hold，沒有 transaction 回錯誤。曾公開過（`first_published_at` 有值）且資料未清除的商品都能凍結，含下架、退回草稿、平台下架中、店家目前不可曝光與賣家已刪除（快照含刪除當下的 SKU）；從未公開與不存在回同一個找不到（`ErrProductNotFound`，`apperr.KindNotFound`）。退場店家清除後圖片已不在，回 `EvidenceImageUnavailableError`。措施與來函只看未刪除的商品。
- `GetEvidenceSnapshot` 依 snapshot ID 以 typed Protobuf message 回傳凍結內容，admin 權限為 `catalog.evidence_snapshots.get`。快照來源包括 `MEASURE`、`AUTHORITY_ORDER` 與案件證據，各自由 preservation holder 控制保存期限。
- 建立快照時，`CopyToSecure` 回 NotFound 代表引用的證據圖片無法使用，回傳帶商品 ID 的 `EvidenceImageUnavailableError`；seller handler 把錯誤映射到對應的 `Takedown.Contents[i]`，使用 catalog `internal/text` 的句子。這與商品不存在或不屬於措施店家的 `TakedownContentError` 分開處理。
- admin 轉換證據描述時，缺少圖片資料的圖片區塊或未知區塊種類都回內部錯誤，不輸出未設定 oneof 的 `EvidenceBlock`。

## 11. 內部結構

- `internal/model` 放對外型別與錯誤；`internal/stock` 是庫存的冪等扣減與歸還；`internal/taxonomy` 讀分類樹；`internal/counter` 是評分與銷量；`internal/restock` 是補貨佇列（迴圈政策在 `platform/workqueue`）、River 週期 worker、買家的補貨訂閱與清除；`internal/product` 是商品的寫入、讀取與兩種列表；`internal/collection` 是商品集合的後台寫入、稽核與集合商品列表（規則集合轉呼叫 `product.ListPublic`，人工集合用 `ListPublicCollectionProducts`）；`internal/evidence` 是措施快照與清理 worker；`internal/views` 是商品瀏覽的去重寫入、計數與清除（§12）；跨模組的 holder 期限由 `platform/preservation` 管理，媒體副本由快照 cleanup 在同一 transaction 呼叫 `MarkDeleted`；`internal/description` 是描述區塊的純驗證與編碼；`internal/store` 是 sqlc 的查詢套件。
- 公開列表依排序各有一支 query（`ListPublicProductsLatest`、`PriceAsc`、`PriceDesc`、`Sales`、`Rating`、`Relevance`），ORDER BY 與 keyset 條件都在有索引的欄位或運算式上（`products_public_*_idx`；`Relevance` 的比對走 `products_search_idx`，分數只對符合的列排序），不用依排序參數切換的 `CASE`，列表才不會退化成全表掃描；EXPLAIN 驗收是 `internal/app` 的 `TestBuyerVisibilityFunctionsAreInlinedAndUseNamedIndexes`。
- `RELEVANCE` 的前提：先以 trigram ILIKE 比對出符合的列，再只對這些列依 `word_similarity` 排序，成本隨符合筆數成長。延後：量測到搜尋延遲超過預算，或低選擇性關鍵字（符合筆數很大）造成退化時，改用 GiST 索引搭配 `<<->` 排序，或換搜尋引擎（D15 的觸發）。

## 12. 商品瀏覽數

決策見 ADR `docs/adr/2026-12-26-product-views-daily-unique.md`；賣家儀表板是唯一讀者。

- 計數單位：同一訪客、同一件商品、同一個台北日算一次。訪客識別是 `internal/platform/viewerkey`（登入者用帳號，訪客用 IP 與 User-Agent；雜湊含用途與商品 ID，salt 每日更換）。表是 `catalog.product_views`，主鍵 `(store_id, view_day, product_id, viewer_key)`，重複的瀏覽以 `ON CONFLICT DO NOTHING` 丟掉。
- 入口是 `SellerPublicService.RecordProductView`，登入者與訪客都呼叫；每個來源 IP 每分鐘最多 120 次，超過回 `resource_exhausted`（帶 `RetryInfo`）。買家的 `RecordVisit` 只記瀏覽紀錄，不計數。
- 不計但回成功：不存在、已刪除或對外不可見（非 ACTIVE、店家不可曝光、有生效中的下架措施或待審）的商品；店主看自己店的商品；後台身分；`viewerkey.DeclaredBot` 認定自報為機器人的 User-Agent（含 `bot`、`crawl`、`spider`、`slurp`、`facebookexternalhit`，不分大小寫）；沒有帳號也取不到 IP 的呼叫。店主未登入時看自己的商品仍會計入。`product_id` 不是合法的非零 UUID 回 `invalid_argument`。
- 寫入是一句 `INSERT … SELECT`，不建商品外鍵、不鎖店家列或商品列，賣家存檔的交易進行中照常寫入。
- 儀表板以 `ProductViewsBetween(storeID, start, end)` 直接計數：期間兩端必須是台北 00:00，左閉右開；起點不早於終點回 `invalid_argument`。數字是每日不重複的加總，不是訪客數。儀表板取最近 7 個完整台北日與前 7 日各一次；失敗或逾時只讓該區塊不設。
- 保留 16 個台北日（含今天）：`catalog.product_views_purge` 每日（啟動時也跑一次）分批刪除更早的列。已刪除商品與退場店家的列都留到到期。
- 不做：原始總次數、單一商品的瀏覽數、超過 14 日的趨勢、細分來源。

