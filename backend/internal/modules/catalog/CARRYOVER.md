# catalog 模組的沿用盤點

<!-- 決策紀錄：不放進 AGENTS.md，因為 AGENTS.md 每次在這個目錄工作都會載入。模組現行的規則寫在 AGENTS.md。 -->

## 沿用盤點

product-service 的每個機制，搬進來時都重新判斷過（遷移計畫「模組完成的定義」）：ID 方案、extension、套件、共用 helper、舊的檢查邏輯、schema 慣例、CodeMeta 的值域與錯誤碼。從零設計會不同的，完成前提出來決定。對外 API（舊 gateway 的 handler）的機制在下一節。

表內 CD1–CD11 是 B4 計畫附件 `defects.md` 的缺陷編號（附件已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog/defects.md`）；每個缺陷的處置都已落在對應列與 `backend/docs/modules/catalog.md`。

<!-- 空的那一列要換成真正的內容：TestEveryMovedModuleHasACarryOverAudit 在任何一格空白時失敗。 -->

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| ID 方案：`product.id`、`hashtag.id` 用應用層 TSID，`product_sku.id` 用 BIGSERIAL | 跨進程不撞號；SKU id 不可枚舉 | 不成立：同一聚合兩種方案（CD10）；SKU id 外流到 cart、order 可被枚舉；TSID 沒有 node 位元 | 實體用應用層 UUIDv7，值的集合沒有 ID（ADR row-identity-by-data-kind） | D6：分類、商品、SKU 主鍵 UUIDv7（`Deps.NewID`）；hashtag、選項值、圖片引用是值的集合，用複合主鍵 |
| `status` VARCHAR(4) CodeMeta 數字碼（4001 草稿、4002 審核中〔預設〕、4003 未啟用、4004 啟用）＋`deleted_at`、`seller_deleted_at` | 賣家上下架；刪除後訂單與評價仍引用 | 狀態成立；預審不成立：沒有營運人員審，商品會永遠卡在審核中；CodeMeta 已凍結 | draft／active／archived 由賣家切換，不預審，違規事後治理（Shopify、蝦皮） | D16：`DRAFT`／`ACTIVE`／`ARCHIVED`（text＋CHECK，UPPER_SNAKE）；刪除是 `deleted_at`，列保留；`first_published_at` 保留，`ACTIVE` 必有它（`products_first_published_check`）；`seller_deleted_at` 不帶（D7：別人的狀態不複製進商品，可見性在讀取時 AND 店家可曝光與限制措施） |
| 庫存：`stock_transaction` 先查再扣、最後寫帳本；歸還用呼叫方帶的品項與數量（`StockService`） | 同一筆訂單重送只扣一次；取消時依原扣減歸還 | 需求成立；寫法不成立：併發雙扣（CD1）、歸還量信任呼叫方（CD2） | 帳本以冪等鍵 UNIQUE，先插帳本再條件扣減；歸還依原扣減（Shopify inventory adjustments） | D2：`stock_operations`（冪等鍵 UNIQUE）＋`stock_movements`（有號 delta）；扣減 `UPDATE … WHERE stock_qty >= n`；歸還只帶原扣減的鍵，累計不超過原扣減、先鎖原扣減列；重送內容不同回 `ErrIdempotencyKeyReused`；SKU 依 ID 升序鎖定；回歸測試 `TestConcurrentSameKeyDeductsOnce`、`TestRestoreFollowsTheOriginalDeduction`（mutation `b4-2.json`） |
| `stock_transaction`、`sales_count_event_dedup` 無清理，持續成長（CD5） | 庫存稽核；±1 計數去重 | 稽核成立；去重不成立：D3 改成同 transaction 更新與絕對值 | 帳本是稽核依據，量小時保留 | 去重表不建；`stock_movements` 只增不改、保留不清理（接受，B4 計畫 CD5） |
| 分類：`category` 自參照三層＋軟刪＋CodeMeta 狀態，admin 審核頁（CD11 打不存在的路由）；種子只有「蔬菜」「水果」「肉類」三筆（`V1__init_product_schema.sql:230-232`） | 商品掛分類、依分類瀏覽 | 不成立：沒有營運人員做分類審核；種子是食品電商遺留 | 平台擁有固定分類法，賣家只選葉節點；分類變更是營運發佈的資料版本（Shopify、Google、蝦皮） | D8：`catalog.categories` 兩層、名稱 `LocalizedText`（JSONB，必有 zh-TW）、`shopify_taxonomy_id` 對照；版本化 migration 種子（10 個頂層、52 個葉節點，`taxonomy-draft.md`）；沒有執行期寫入、沒有審核頁；商品只能掛葉節點（`IsLeafCategory`）；種子 ID 由 Shopify ID 決定，各環境相同 |
| 商品上的分類三層 ID 與名稱快照 `cat_l1..l3_name` | 列表與訂單顯示分類名稱 | 不成立：分類是平台資料，讀時 join 即可；訂單快照是訂單自己的事 | 訂單行凍結名稱與單價；分類名稱不反正規化到商品 | D20：商品只存 `category_id`；快照由結帳用的商品快照 API 提供（B4-4） |
| hashtag：`hashtag` 實體表＋`product_hashtag` 關聯；hashtag 是請求的明確清單，伺服器驗證上限 10 | 標籤搜尋、熱門、自動完成 | 實體表不成立：違反 ADR row-identity-by-data-kind；明確欄位輸入成立，沿用：Java 的 `CreateProductDTO.hashtags` 是明確清單，伺服器驗證上限 10 個、每個至多 40 字元（`HashtagInputValidator.java:12`、`:14`、`:35`，`ProductService.java:206`），不是從描述抽取 | 商品 tag 是值集合，明確欄位輸入（與 Java 相同，沿用）；熱門由查詢聚合（Shopify tags） | D14：`product_hashtags(product_id, name, display_name, position)`；正規化規則與 social 共用一份（B4-2b 抽到 `platform`）；商品用明確欄位 `hashtag_inputs`（沿用 Java 的明確清單）；各自聚合，不與貼文合併（Will 2026-11-24） |
| 價格：`price`＋`sale_price`（CHECK `0 < sale_price < price`）＋商品上 6 個 min／max 反正規化欄 | 顯示售價與原價、列表價格區間 | 成立；6 欄不成立：維護點多；限時特價是促銷的事 | `price`＋`compareAtPrice`；價格區間反正規化在商品上，同 transaction 重算 | D19：SKU `price`＋`compare_at_price`（`skus_compare_at_check`：大於售價）；商品 `min_price`／`max_price`（B4-2b 在 SKU 寫入時重算）；限時特價延後到促銷 |
| 規格：SKU 只有自由文字 `sku_name`＋`unit` | 一個商品多個規格 | 不成立：買家無法依規格篩選、賣家可建重複規格、client 畫不出選擇器 | 0–2 個選項軸，SKU 是值的組合，組合唯一（Shopify variants、蝦皮規格） | D18：`product_option_axes`／`product_option_values`；`product_skus` 的 `option1_value`、`option2_value`，`skus_combination_key` 對未刪除的 SKU 唯一；沒有選項的商品有一個預設 SKU（兩個選項值都是 NULL） |
| SKU 的 `shipping_method` JSONB（溫層、免運門檻、運費負擔者）、`restricted_category_codes`、商品的 `certifications`、`shipping_methods` | 運費與配送方式；範圍裁切前的食品與認證 | 不成立：運費規則歸 seller 的運費設定（B3，D10）；溫層與認證已裁切（ADR general-ecommerce-scope-cut） | 運費規則屬物流設定，商品只記實體屬性 | 不帶：catalog 不存配送方式、重量尺寸，不依賴運費設定（D10，Will 2026-11-24） |
| 圖片：`product.gallery` JSONB；描述 `description` JSONB blocks 內含圖片 | 商品圖庫與描述的圖文 | 圖片需求成立；JSONB 內嵌圖片不成立：引用只存在擁有者的表（ADR media-references-owner-side） | 有序資產引用清單；描述是結構化區塊（Shopify product media、Portable Text） | D17：`product_images(product_id, kind, position, asset_id, object_key, alt)`，`kind` 是 `GALLERY`／`DESCRIPTION`；描述是四種區塊（段落、圖片、清單、表格）的 JSON，圖片區塊以 `asset_id` 指向 `product_images`；儲存時 `Confirm`、移除時同 transaction `MarkDeleted`（B4-2b） |
| `searchable_text` ILIKE `%t%`，每個搜尋詞命中記 1 分加總成 `hit_count`（Java `ProductRepository.java:36-46`、`:78-84`），已有 partial GIN trigram 索引 `idx_product_search_trgm`（`V1__init_product_schema.sql:88-90`，`WHERE deleted_at IS NULL`） | 商品搜尋 | 成立；索引不是問題（Java 已有，不是無索引全表掃描）；不成立的是相關度與欄位：排序只數命中詞、不看相似度，`searchable_text` 不含選項軸與分類名稱 | 百萬列以下用 `pg_trgm`；量測觸發才換搜尋引擎（GitLab、Discourse） | D15：`searchable_text` 欄由寫入端組（標題、描述文字、hashtag、選項軸名稱與值、分類名稱；B4-3a 加入選項）；B4-3a 的搜尋與賣家關鍵字查詢一起建 `pg_trgm` 擴充與 GIN trigram 索引（`ILIKE` 命中、`word_similarity` 排相關度）。`pg_trgm` 由平台擁有（`internal/platform/migrate` 的 `extensions`，`Apply` 先裝；Atlas 的 dev database 由 `make atlas-diff` 先裝），索引由 Atlas 從 schema.sql 產生進 migration `product_api_support`，模組不寫 `CREATE EXTENSION`；排序用 `CASE` 算鍵、沒有索引，量測觸發才換 |
| `version` 欄（V16、V17）與 `expectedVersion` 409 | 並發修改偵測 | 成立；欄位不成立：ADR optimistic-concurrency-etag 規定用 etag | etag（If-Match 語意） | D4、B4-3a：欄位叫 `content_version`（起始 1），對外是 etag（`Etag`／`ParseEtag`）；只在賣家可編輯的內容與狀態改變時加一，庫存、銷量、收藏數、評分、價格區間重算都不加（Shopify 商品與庫存是不同資源）；`UpdateProduct`、`SetProductStatus` 必帶版本，`DeleteProduct` 選填 |
| `idempotency_request` 表＋`IdempotencyCleanupJob`；`FavoriteEventDedupCleanupJob` | 寫入重送冪等 | 不成立：D4 規定寫入帶 `request_id`；去重表隨 D3 消失 | 請求冪等鍵（Stripe） | 不帶表與清理 job：模組層不存冪等鍵或請求雜湊（B4-3a 建立商品與賣家庫存調整的模組層鍵與請求雜湊由 B4-6b2a3b2 刪除）；防重送只在 API 層單一的 `platform/idempotency`（D79），到期由它的週期 job 清除 |
| 商品與 SKU 的幣別（`products.currency`、`product_skus.currency`）取寫入當下店家的目前幣別（`internal/product/product.go` 的建立與更新），並驗證 SKU 與商品同幣別 | 價格要有幣別，且與店家結算幣別一致 | 成立：`stores.currency` 只在建店時寫入，沒有改幣別的操作，店家目前幣別與已存商品的幣別相同 | 金額帶自己的幣別；店家改結算幣別時重新定價 | 沿用（過渡）；新增改店家幣別的操作，或幣別表 accepted 加入第二個幣別時重新評估：新增改幣別操作時一併處理該店既有商品與 SKU；幣別表有第二個幣別後，商品幣別以賣家輸入為準並驗證在店家可用幣別內 |
| 依法保留的帳號查詢同時注入買家與店家（`accountParties`） | 保留規則要把宣告的對象換成帳號 | 不成立：catalog 只宣告店家 | 只注入用得到的依賴 | `Deps.StoreAccounts` 接 `seller.AccountLookup`；規則宣告了沒接的對象時 `Split` 回錯誤 |
| 讀取時 join seller 發布的下架與待審函式（`pub_*`） | 內容是否公開取決於 seller 的處分與待審 | 不成立：讓擁有內容的模組往下讀上層模組的表 | 內容服務自己保存可見性狀態，由處分事件更新（Meta、YouTube 的內容狀態） | 本模組自己存 `content_takedowns`（由 `moderation` 在措施的同一交易直接呼叫寫入與刪除）與 `match_holds`（儲存時同步比對寫入）；ADR `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md` |
| 重貼樣本的登記流程由本模組自己寫（讀快照、挑圖、對齊、逐張登記） | 管理員下架或確認時要把選定的圖登記成樣本 | 讀快照與轉成圖片清單成立；挑圖、對齊與登記參數不成立（與另一個擁有者相同） | 比對庫的寫入邏輯由比對服務擁有（推測） | 改：本模組只讀快照、轉圖片，呼叫 `contentmatch.RegisterViolating` |

## 傳輸層的沿用盤點

舊 gateway 的 handler 與 gRPC 的機制，以機制為單位（認證與身分、錯誤、分頁、快取、請求大小、限流、trace、下游呼叫的逾時與重試）。新的對外 API 照〈API 設計規範（Connect）〉。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| `store_id` 由請求帶（CD9），gateway 在代操作時覆寫；失敗時以帳號 ID 當 `store_id` | 賣家只能動自己的店 | 不成立：帳號 ID 與店家 ID 撞值可讀到他店商品 | 店家身分來自憑證（Shopify Admin API） | D4：賣家 API 不收 `store_id`，由呼叫者推導；B4-3 實作，回歸測試跨店讀取回 not_found |
| 一套 REST 路由涵蓋公開、買家、賣家、後台 | 依角色授權 | 不成立：權限宣告混雜 | 依角色分 service（API 設計規範 Connect） | D4：Public、Buyer、Seller、Admin、Delegated 各一支 service（B4-3） |
| 商品與分類的 Redis 快取、`DELETE /admin/products/cache` | 降低讀取延遲 | 不成立：同進程直接查 DB，沒有量測 | 沒有量測前不加快取 | 不帶（D5：沒有 client 呼叫的端點隨 Java 刪） |

## 與 product-service 的差異

資料沒有搬移（系統從未上線），schema 是新的 baseline。

- ID：UUIDv7（Java 是 TSID 與 BIGSERIAL）。
- 狀態：`DRAFT`／`ACTIVE`／`ARCHIVED`＋`deleted_at`（Java 是 4001–4004，預設「審核中」）。
- 庫存：`stock_operations`＋`stock_movements` 帳本（Java 的 `stock_transaction`），冪等鍵 UNIQUE；歸還依原扣減。
- 分類：兩層、版本化種子、`LocalizedText` 名稱、Shopify 對照（Java 三層可編輯、種子三筆）。
- 規格：0–2 個選項軸，SKU 是組合；價格 `price`＋`compare_at_price`（Java 自由文字規格、`price`＋`sale_price`）。
- 沒有：`certifications`、溫層、`shipping_methods`、`seller_deleted_at`、`version`（改叫 `content_version`）、分類名稱快照、`idempotency_request`（改成 `request_id`）。
- 賣家設定庫存（B4-3a）：`SetStock(quantity, expected)` 比對預期值的條件式 `UPDATE`，Java 沒有；低庫存門檻（每商品選填，預設 5）、關鍵字搜尋與賣家清單 `query`、後台游標列表與總數、公開單筆含 ARCHIVED 也是 B4-3a 新增，Java 的列表是 offset 與 ILIKE。
- 賣家調整庫存（B4-2b）：`AdjustStock` 以冪等鍵與有號 delta 記 `ADJUST` 操作，條件式更新、限定自己店家，既有 SKU 的庫存只由 stock 改（Java 沒有對應的專用方法）。
- 商品寫入（B4-2b）：整體取代；SKU 以選項值的組合辨識（Java 以 ID），組合在就更新價格、庫存不動；選項軸與值整組重寫。
- 描述：四種結構化區塊（段落、圖片、清單、表格），圖片區塊只存 `asset_id`（Java 的 `table_json`／`list_json` 是不解析的字串）；上限見 `internal/model/product.go`。
- hashtag：明確欄位輸入沿用 Java（`CreateProductDTO.hashtags`，上限 10）；變的是正規化在 `platform/hashtag` 與 social 同一份，標籤不再是實體表。
- 圖片引用：catalog 只釋放自己的媒體引用（編輯移除圖片、店家退場時 `MarkDeleted`）；刪除商品列保留。訂單不存商品圖，顯示時讀 catalog 目前的封面（ADR `docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`），catalog 不替訂單保留圖片。
- 計數與補貨（B4-3b）：`SetRating` 傳絕對值、由 review 的評分 worker 在 `LockProduct` 鎖住商品列的 transaction 內呼叫（D3，B4-4e 起非同步），沒有版本欄；Java 的 `ReviewStatsService` 以事件累計。銷量以 `sales_orders`（`order_no` 去重）冪等，`ordering` 在訂單完成的 transaction 內呼叫。補貨通知（D26）是新增：Java 只有賣家以外的路徑會通知、賣家補庫存不通知（視為缺陷）；實作是 transactional outbox 的 polling publisher（前例 media 的刪除請求表）：同 transaction 寫 `catalog.restock_queue`，River 週期 worker 經 `platform/workqueue` 以 `SKIP LOCKED` 認領、寫租約與每批的 claim token、在 transaction 外通知，失敗同列退避、5 次後 `failed_at` 停手（不刪）。必要條件：通知 port 不能在寫庫存的 transaction 內呼叫（單體規則 5），又不能因 crash 或下游失敗而漏掉；處理中的新轉換靠 `seq`（遞增序號）加 claim token 比對（完成只在兩者都沒變時刪，否則重新排、`due_at` 設成現在加 `RerunDelay`（restock 5 分鐘、評分 0）、`attempts` 保留），所以不需要 River 唯一鍵、標記或 job id 綁定（先前的每 SKU job 加 `restock_pending` 標記方案已移除）。切成 ACTIVE 對每個沒刪除的 SKU 都排、不讀庫存，避免與另一個 SKU 的 0 到正庫存並行時雙方互相看不到而漏通知。已刪 SKU 的訂閱由每日清掃分批刪除，見下方待補缺口表。不以店家恢復曝光觸發（Will 2026-11-27）。

## 步驟 9a 從 buyer 搬入的機制

| 舊機制 | 必要條件 | 今天是否成立 | 業界做法 | 決定 |
|---|---|---|---|---|
| restock dedup 表 | 重送 MQ | 不成立 | 業務狀態 claim | 一次性訂閱的刪除就是 claim，重送是 no-op |
| ProductEventType（restock MQ） | 跨語言事件 | 不成立 | 具名事件 | `catalog.RestockTargeted` |
| 補貨終態歷史 | 有已通知或取消歷史讀者 | 不成立；舊 ListActiveRestockSubscriptionsByBuyerID 與 ListRestock／BatchCheck 只讀待通知 | 純關聯複合主鍵，取消與通知後刪列 | PK (buyer_id, sku_id)（B4-4c：SKU 粒度，D26），另存 product_id 供顯示；無 UUID／status／notified_at；有界 FanOut 事件與刪除同 tx |
| applyRestockSubscribed | 商品卡要知道是否已訂閱 | 成立 | 批次讀取關聯 | `catalog.BatchCheckRestock`；舊 gateway 經 `internal/legacy/buyerserver` |
| buyer 的 `FanOut`、`PurgeRestockSKUs`、`RestockSubscribedSKUs` 與 catalog 的 `restockFanOut`、`RestockNotifier` | 訂閱在另一個模組 | 不成立 | 寫入者持有資料 | 步驟 9a 刪除，分批迴圈在 `internal/restock` |
| 刪帳時在 `buyer.erase` 內刪訂閱 | 放行後清除、保留中不清 | 成立 | 訂閱放行事件排清除，加定期補掃（同 cart） | `catalog.restock_purge_buyer` 與 `catalog.restock_buyer_purge_sweep` |

## 步驟 9b 從 seller、buyer 搬入的機制

| 舊機制 | 必要條件 | 今天是否成立 | 業界做法 | 決定 |
|---|---|---|---|---|
| 總次數、不去重（`seller_product_view_log` 到原始事件加每日彙總） | 需要原始總次數 | 不成立：唯一讀者看 7 日趨勢，重新整理與機器人會灌高 | 每日不重複（Plausible） | 同一訪客、商品、台北日一次（ADR `docs/adr/2026-12-26-product-views-daily-unique.md`） |
| 事件表、彙總、重建、清理 job 與三種 advisory lock | 寫入端解析不出店家，或讀取端不能直接計數 | 不成立：表與商品同在 catalog，一個店 14 日的列可直接計數 | 去重列直接計數 | `catalog.product_views`，只剩每日清除 |
| 登入買家以瀏覽事件計數、匿名打點只計訪客 | 兩條寫入路徑各看得到一半訪客 | 不成立 | 單一打點 | 都走 `RecordProductView`；`RecordVisit` 只記瀏覽紀錄 |
| 解析商品所屬店家的 port | 計數在 seller、商品在 catalog | 不成立 | 寫入者持有資料 | `INSERT … SELECT` 從可見商品取店家 |
| 台北日曆日、期間左閉右開 | 儀表板以台北日呈現 | 成立 | 同 | 沿用 |
| 匿名打點每 IP 每分鐘 120 次 | 公開寫入端點 | 成立 | 入口限流 | 沿用；另排除自報的機器人 |

## 待補的缺口

| 缺口 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 補貨佇列的認領、租約、退避與 `failed_at` 政策各模組各寫一份（restock 與 review 的評分佇列重複） | 同表輪詢的 polling publisher：同 transaction 寫列、併發 worker 不重複處理、crash 後租約過了接手、失敗退避、處理中的新請求不遺失 | 需求成立；三份手寫副本不成立：兩份政策已分歧（restock 無 claim token、完成與失敗不同 transaction），租約短於處理時間時另一個 worker 會刪掉別人處理中的列 | 單一個擁有政策的小套件，各表的 SQL 留在擁有模組（transactional outbox 的 polling publisher，如 Debezium outbox、River 之前的自建佇列） | B4-7b（Will 2026-12-14）：`internal/platform/workqueue` 擁有迴圈（排空到沒有列；嘗試次數模型對齊 River v0.44 的 job executor 與 CHANGELOG：處理前先在自己的 statement 以 claim token 為條件提交 `attempts + 1`，所以當機或卡住的項目由租約過期重新認領，已累計的一次就是重試上限；每項在 `context.WithTimeout(父 ctx, ItemTimeout)` 內執行，逾時與 handler 錯誤一樣記失敗、退避、`attempts` 達 5 設 `failed_at`；關機（只看父 ctx 的 `Err()`，不比對錯誤內容）在 Begin、handler 或 Commit 任一階段發生，該項放掉：`attempts` 還原成處理前的值、立刻到期、清 claim token；每項開始前剩餘時間不足 `ItemTimeout` 加停手餘裕就停止並把沒開始的列放掉，所以 run job 期限不會砍斷處理中的項目）、認領批次、租約（建構時檢查比最長執行時間長、`ItemTimeout` 比租約短）、退避與次數、`failed_at`、處理中到新請求後的重排（`due_at` 現在加各佇列的 `RerunDelay`、`attempts` 還原成處理前的值）、處理與完成同 transaction（`Tx` 有給才用）、失敗另開 transaction 用 `context.WithoutCancel`；`restock_queue` 對齊評分佇列改用 `seq` 與 claim token（migration `restock_queue_seq_token`），因通知 port 必須在 transaction 外（`FanOut` 在 transaction 內回 FailedPrecondition），restock 不給 `Tx`，完成是處理後的單句 SQL（通知一次性訂閱，重處理安全）。各佇列的週期 run job 以 `jobs.UniqueByArgs(1)` 在未完成時唯一（排除 completed，完成後下一個週期可再排；`TestRestockRunJobIsUniqueWhileUnfinished`、`TestRatingRunJobIsUniqueWhileUnfinished`）。守門：`workqueue_test.go`、`TestRestockRearmDueNowKeepsTheAttemptsOfTheRow`、`TestRestockTransitionWhileTheRowIsClaimedIsNotLost`、`TestRestockStartCountsTheAttemptBeforeNotifyAndACrashedRowIsReclaimedWithIt`、`TestRestockShutdownReleasesTheRowWithItsAttemptsRestoredAndDueNow`；mutation `mutation/b4-7b.json` |
| 清訂閱用另一張同形佇列表 `restock_purge_queue`，後改成逐 SKU 的 `catalog.restock_purge_sku` job | 商品或 SKU 刪除後，該 SKU 的補貨訂閱最後要清掉 | 清掉的需求成立；專用佇列與逐 SKU job 不成立：訂閱在本模組，查得到哪些列指向已刪的 SKU；一個 SKU 的訂閱數沒有上限，不在刪除的 transaction 同步刪 | 背景分批清除軟刪除父列的子列 | 步驟 9a：只留每日 `catalog.restock_orphan_sweep` 分批刪除（查依法保留），讀取端過濾已刪 SKU |
| 買家補貨訂閱與 SKU 刪除的競態：訂閱與刪除並行時留下指向已刪 SKU 的列 | 已刪 SKU 的訂閱不能顯示、通知，最後要清掉 | 原本以 `FOR SHARE` 鎖 SKU 加跨模組 port 排除；訂閱搬進 catalog 後不成立：清掃涵蓋留下的列，讀取端過濾 | 寫入不上鎖檢查，加背景清理 | 步驟 9a：刪 `LockSKUForSubscription`、`CatalogSKUGuard`、`buyer.Deps.SKUs`；外鍵當防呆。守門：`TestASubscriptionThatRacesTheSKUDeleteIsHiddenAndSwept` |
| 店家退場（`seller.StoreRetired`）時清理該店商品與商品圖片 | 退場店家的商品與目前引用圖片要標記刪除；evidence snapshots 與 SECURE 複本受 preservation 保護（D45） | 已補（B4-6a） | 事件 transaction 內排工作（transactional outbox），worker 分批處理（social 退場清理同形） | `OnStoreRetired` 在事件 transaction 內排 `catalog.purge_retired_store`（依店家唯一），worker 每批 200 筆鎖商品、軟刪商品與 SKU、對引用圖片 `MarkDeleted`，重跑收斂；不碰 evidence snapshots 與 SECURE 複本。守門：`TestRetiredStoreProductsSoftDeletedAndTheirImagesMarkedDeleted`、`TestWorkerAppBuilderRegistersRiverKindsPeriodicsAndConsumers` |
| 五個擁有快照的模組（buyer、review、im、catalog、social）各抄一份 evidence 清理（認領、略過有 hold 的、`MarkDeleted`、刪列、24 小時 River 週期 job）與 hold 包裝，與 catalog、social 的 `UnheldGrace` | 快照表、claim SQL 與內容型別各模組自己擁有（D37、D39、D43、D45）；清理政策只有一份 | 資料與 SQL 成立；五份抄寫不成立：政策已經漂移（`UnheldGrace` 只在兩份、review 的 `MarkDeleted` 沒去重）；grace 本身不成立：它掩蓋重刊篩選的凍結與開待審分屬兩個交易 | 擁有者各自存資料，政策放共用函式庫（Vault、Purview 的保全是中央登記、內容留在來源系統） | B4-7e：`internal/platform/evidence`（`Retention.Sweep`／`SweepInTx`、`Holds`、River 週期 job 與 worker helper、`ImageUnavailableError[M]`）；模組只留 claim 與刪列的 SQL、SECURE 複本 ID 抽取與內容型別。刪 `UnheldGrace`：重刊比對把凍結與開待審放同一個交易，`AssessActionNone` 以哨兵錯誤整筆回滾，開待審時 `MatchReviewOpened` 訂閱者在同一交易掛 `MATCH_REVIEW` hold。守門：`TestSweepKeepsHeldSnapshotsAndDeletesTheRest`、`TestScreenThatOpensNoReviewLeavesNoSnapshot`（catalog）、`TestScreenThatOpensNoReviewLeavesNoSnapshotAndNoSecureCopy`（social）、`mutation/b4-7e.json` |
| 集合（`collection`）的版本欄是整數 `Version`，與商品的 etag 機制並列 | 後台並發修改偵測 | 成立；兩套寫法不成立：ADR optimistic-concurrency-etag D1 涵蓋所有 client 讀取後修改的資源 | 資源帶 etag，由版本欄產生（AIP-154） | B4-7f：不改程式。`version` 只是 DB 欄（ADR D4）；對外 `Collection.etag` 與 Update、Delete 的必填 `etag` 已與商品同一做法（`catalog.Etag(c.Version)`、`rpc.RequiredVersionField`）。守門：`httpapi/catalog/collections_test.go` |
| 重刊比對的 job、worker 與處置呼叫放在內容模組（catalog、social 各一份 `internal/screen`），catalog 經注入的 port 呼叫 seller 的處置 | 寫入後非同步比對、命中要凍結證據並處置 | 需求成立；放在內容模組不成立：決定者不是擁有內容的模組，兩份流程相同，內容模組還得持有處置 port | 決定者訂閱內容事件並排自己的工作，向擁有者取內容與證據（ADR `docs/adr/2026-12-28-moderation-owns-review-and-enforcement-consolidated.md`） | 步驟 11-3：job 搬到 `moderation`；catalog 只發 `ProductContentChanged`、提供 `MatchContent`／`FreezeMatched`。job 不設唯一鍵（理由見 `backend/docs/modules/moderation.md` §9），凍結以內容識別核對，不用版本欄。守門：`TestProductIdentityCoversOnlyTitleAndImages`、`TestProductEditedBetweenMatchAndFreezeIsLeftToItsOwnJob`、`mutation/arch-fixes-step11-3.json` |
| `Holds.PlaceLocked` 信任呼叫者已持有快照列鎖，三個模組 10 處呼叫 | 掛 hold 時快照列不能被同時清理刪掉 | 需求成立；約定不成立：鎖是否持有沒有檢查 | 唯一入口自己取鎖 | B4-7f：`PlaceLocked` 刪除，所有呼叫（共 16 處）改用 `Holds.Place`，它一律對模組的快照列 `FOR UPDATE`（同交易重複鎖同一列不改鎖序）。守門：`TestHoldsPlaceLocksAndRequiresTheSnapshot`、`mutation/b4-7f.json` |
| 庫存調整與設定的代行稽核列沒有 SKU 與數量 | 後台稽核畫面要看出哪個規格、庫存從多少變多少 | 成立 | 稽核帶變更前後的值 | B4-7f：`ProductStockAdjusted`／`ProductStockSet` 帶 `StockChange{SkuID, QuantityBefore, QuantityAfter}`，delegation 寫進稽核列既有的 `changed_fields`（`sku_id`、`stock_quantity`），重送列沿用第一次的內容；後台 AuditLog 本來就回傳 `changed_fields`，不改 schema 與 proto。守門：`TestDelegatedDraftStockAndDeleteEachLeaveOneAuditRowOfTheirOwnAction`、`TestReplayAuditRowsCarryTheFirstAttemptsResourceAndBatchItems` |
| 店家通報只以沒有驗證的 `product_id` 文字指向商品，沒有凍結內容 | 被檢舉的商品事後可改，案件要看檢舉當下的內容 | 成立；沒有凍結不成立：ADR `docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md` 一律凍結 | 與其他四個擁有者同形：呼叫端 transaction 內先鎖對象、再凍結 | 步驟 11-8a：`LockReportEvidenceTarget`／`FreezeReportEvidence`，與措施、來函共用同一段凍結（去重、SECURE 複本、hold）。賣家刪除的商品資料仍在，檢舉可凍結（ADR `docs/adr/2026-12-27-unified-moderation-case-rules.md`：曾公開且資料未清除）。呼叫端在 11-8 下一段接上 |
| 措施與來函的快照雜湊含商品版本 `content_version` | 同一次 capture 內，內容相同不重複存 | 去重需求成立；含版本不成立：改狀態或沒改內容的儲存都讓版本前進，多存一份快照與一組圖片 | 內容定址只雜湊內容 | 步驟 11-8a：雜湊只含店家與快照內容（不含版本與 PDQ），`content_version` 欄照記 |

## 通知事件的裁決

Java product-service 對外發的事件只有 `ProductEventPublisher` 的五個（`backend/services/java/product-service/src/main/java/io/github/will413028/hawkr/product/mq/ProductEventPublisher.java`，取自刪除前一版 `605fdbea6^`）。逐一裁決；`events.csv` 的 product-service 列有同樣的去向。

| Java 發的事件 | 來源（行） | 裁決 |
|---|---|---|
| `product.certification.verify.requested` | `:26` | 刪：範圍裁切（ADR `2026-10-27-general-ecommerce-scope-cut`），認證整套刪除（B4-6c） |
| `product.certification.approved` | `:35` | 刪：同上，通知模板一併不帶 |
| `product.certification.rejected` | `:40` | 刪：同上 |
| `product.certification.revoked` | `:45` | 刪：同上 |
| `product.restock` | `:86`、`:108` | 保留為 catalog 的補貨轉換：同 transaction 寫 `restock_queue`，worker 分批發 `catalog.RestockTargeted`，notification 訂閱後發 `product_restocked`（D26、D28）。Java 只有賣家以外的路徑會通知，賣家補庫存不通知，新實作不分來源 |

賣家店家狀態事件（`seller.deleted`、`seller.suspended`、`seller.unsuspended`）是 Java 消費的，不是它發的；catalog 改成讀取時查可見性（D7），不裁決為通知。
| 重刊比對在儲存交易內同步詢問 `contentmatch.Match`，只扣住高信心（`match_holds`）；待審不再讓商品隱藏 | 事後比對讓高信心重刊先公開一段時間，低信心待審隱藏又會誤傷 | 成立 | 上傳時比對已知違規指紋、高信心擋下、其餘放行複審（ADR `2026-12-29-hold-high-confidence-reposts-at-save.md`） | 改為扣住＋背景處置 |
