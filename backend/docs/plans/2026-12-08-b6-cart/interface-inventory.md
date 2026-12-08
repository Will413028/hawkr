# B6 cart 介面盤點（舊系統即規格）

快照：dev `4c305cc88`。路徑縮寫：`CS` = `backend/services/java/cart-service/src/main/java/io/github/will413028/hawkr/cart/`，`RES` = `backend/services/java/cart-service/src/main/resources/`，`COMMON` = `backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/`。
「去向」欄依 `../2026-12-08-b6-cart.md` 的決定 D0–D12 填寫（2026-12-08）。

產出指令（全部在 repo 根目錄）：
- `find backend/services/java/cart-service -type f -not -path '*/target/*' | grep -v test | xargs wc -l` → 21 個主程式／設定檔（CartService 503 行、CartGrpcService 343、CartItemRepository 278、CartCacheService 172）
- `rg -n 'CART_|INVALID_SKU|CHECKOUT_LOCK_FAILED|SERVICE_UNAVAILABLE\(' COMMON/utils/code/GrpcResponseCode.java`
- `rg -n 'SELLER_BIZ|CART|SELLER_PROFILE_CHANGED' COMMON/mq/MqConstants.java`

## 1. RPC（`backend/api/proto/cart/cart.proto` 的 `hawkr.cart.CartService`，7 支）

共通：所有回應都是 `code`（int32）＋欄位；業務錯誤走 `CartBusinessException` → 回應 `code`，gRPC status OK（`CS/grpc/CartGrpcService.java:70-75` 等）；參數錯誤與身分錯誤丟 gRPC `INVALID_ARGUMENT`／`UNAUTHENTICATED`；其他例外交 `GrpcErrorHandler`。數字欄位全是字串（`ProtoConversionUtils.parseIntRequired`／`parseUuidRequired`，`CartGrpcService.java:323-329`）。
擁有者解析 `resolveOwner`（`CartGrpcService.java:310-321`）：metadata 有 `account_id` 就當 `buyer_id`、忽略 request 的 `guest_id`；否則 `guest_id` 必填，空 → `UNAUTHENTICATED`。`guest_id` 不驗格式、不驗長度（DB `VARCHAR(64)`，`RES/db/migration/V1__init_cart_schema.sql:12`）。

| item | behavior | evidence | 去向 |
|---|---|---|---|
| AddItem | quantity 解析失敗 → INVALID_ARGUMENT；`<=0` → INVALID_ARGUMENT。呼叫 Product `GetProductSimple`（10s deadline）；RPC 例外 → 503 SERVICE_UNAVAILABLE；回應 code≠0（含 not found、參數錯）→ 6002 INVALID_SKU；`is_active=false` → 6002。解析 store_id/price/list_price/max_limit/product_id，失敗 → 6007 CART_PRODUCT_DATA_INVALID（訊息帶例外文字）；`list_price` 空 → 等於 price；`max_limit` 空 → `Integer.MAX_VALUE`。**會員才做自買防護**：Seller `ResolvePrincipals([store_id])`＋Buyer `ResolvePrincipals([buyer_id])`，任一 RPC 失敗 → 503；任一 unresolved → fail-closed 6002（不是 6006）；兩個 principal 相等 → 6006 CART_SELF_ITEM_NOT_ALLOWED。訪客不檢查自買。限購：讀現有列（不分狀態）的 quantity，`現有+要加 > max_limit` → 6010（訊息含上限）——**拒絕，不截斷**（proto 註解寫「限購截斷時 message 提示」與實作不符）。寫入：TSID 新 id，`ON CONFLICT (buyer_id|guest_id, sku_id)` upsert：`quantity = LEAST(舊+新, 新 max_limit)`，刷新 max_limit/名稱/規格/圖片/product_id，**不刷新** `added_unit_price`/`added_list_price`；`WHERE status='0'`，衝突列為 LOCKED → 0 列 → 6003 CART_ITEM_LOCKED。成功後刪 Redis 購物車 key，回 `total_items` = 該擁有者全部列數（含 LOCKED、含已過期未解鎖） | `CartGrpcService.java:51-79`；`CS/service/CartService.java:86-199`；`CS/repository/CartItemRepository.java:13-65,113-123` | 改寫成 AddCartItem（D4/D5，B6-3） |
| GetCart | NORMAL 列先讀 Redis hash，miss 或 Redis 錯 → DB `status='0'` 並回填；LOCKED 列每次讀 DB，只取 `lock_expire_time > NOW()`（已過期但排程還沒解鎖的列兩邊都不出現）。依 store_id 分組（DB 排序 store_id, created_at；LinkedHashMap 保序）。賣家 meta：Redis `seller:meta:{id}` 批次 → miss 的打 Seller `BatchGetSellerMeta`（2s×2 次重試，失敗降級空）→ 有 store_code 才回填；取不到的欄位回空字串並 log error。SKU 即時資訊：Product `BatchGetSkuCartInfo`（10s，例外降級空 map，**不檢查回應 code**）。每列：`price`/`list_price` = 加入時快照；`status` = DB 值 `"0"`/`"1"`（proto 註解寫 `"NORMAL"/"LOCKED"`，實際送 value）；`stock_qty` = 即時（查不到 → `"0"`）；`delivery_temps` = SkuCartInfo.delivery_temps（查不到 → 不填）；`purchasable/unavailable_reason` 見下列推導。`estimated_total_amount` = 只算 NORMAL 且 purchasable 的 `added_unit_price × quantity`（快照價）；`total_items` = NORMAL＋未過期 LOCKED 列數。空車 → groups 空、0、0 | `CartGrpcService.java:82-153`；`CartService.java:201-288`；`CartCacheService.java:25-87` | 改寫成 GetCart 即時組裝＋運費預覽（D3/D10，B6-3） |
| purchasable / unavailable_reason 推導 | `ProductPurchasabilityRules.evaluate(is_active, stock, qty)`：`!is_active` → DELISTED；`stock<=0` → OUT_OF_STOCK；`stock<qty` → INSUFFICIENT_STOCK；否則 OK（空字串）。SkuCartInfo 缺 → LOOKUP_FAILED。stock 字串解析失敗當 0。LOCKED 列也套同一規則 | `COMMON/utils/code/helper/ProductPurchasabilityRules.java:17-32`；`CartGrpcService.java:121-135`；`CartService.java:269-283` | 改寫成 catalog 匯出可購買性（D4，B6-2） |
| MergeCart | `requireAccountType(BUYER)`＋`requireAccountId`；`guest_id` 空 → INVALID_ARGUMENT。Redis `SETNX merge_lock:{guest}:{buyer}` TTL 10s，拿不到 → 直接回成功、`removed_self_owned_count=0`；Redis 錯 → 視為拿到。`@Transactional`。讀訪客 NORMAL 列（LOCKED 不合併、留在訪客車），空 → 0。對所有 distinct store_id 做 Seller `ResolvePrincipals` 必須全解析、Buyer 必須解析，否則 6002 且不動任何列。自家商品：principal 相同的 store 整店刪除（訪客 NORMAL 列），`removed_self_owned_count` = 被刪的 distinct SKU 數。其餘逐列：會員沒有同 SKU → 改擁有者（`buyer_id=?, guest_id=NULL`，保留訪客的價格快照與 max_limit）；會員已有（**不分 NORMAL/LOCKED**）→ 會員列 `quantity = min(和, 會員列 max_limit_snapshot)` 經 `updateById`、刪訪客列。最後刪兩邊 Redis key | `CartGrpcService.java:156-181`；`CartService.java:290-358`；`CartCacheService.java:160-171`；`CartItemRepository.java:234-266` | 刪除（D1 無訪客車與合併） |
| SetItemQuantity | quantity 解析失敗或 `<0` → INVALID_ARGUMENT。找列（會員/訪客），無 → 6001 CART_ITEM_NOT_FOUND；LOCKED → 6003。`0` → 刪（SQL 帶 `status='0'`）；否則 `> max_limit_snapshot` → 6010，再 `UPDATE ... WHERE status='0'`（影響 0 列不報錯）。**不重查商品、不檢查庫存或上架**；上限用加入時的快照。刪 Redis key，回 total_items | `CartGrpcService.java:184-212`；`CartService.java:360-403`；`CartItemRepository.java:125-167` | 改寫成 UpdateCartItemQuantity（D5，B6-3） |
| CheckoutLock | `requireAccountType(BUYER)`；`checkout_id` 空 → INVALID_ARGUMENT；sku_ids 逐個 parseUuid。空 → 6008；重複 → 6009。單一 UPDATE：`status='1', checkout_id, lock_expire_time = now+2 分鐘`，條件 `buyer_id AND sku_id IN (...) AND (status='0' OR (status='1' AND checkout_id=同一個))`（同 checkout 可重入並延長）。更新列數 ≠ SKU 數 → 6005 CHECKOUT_LOCK_FAILED（**已更新的列不回滾**，無 transaction）。只支援會員（無 guest 分支）。刪會員 Redis key | `CartGrpcService.java:215-243`；`CartService.java:38,405-430`；`CartItemRepository.java:169-192` | 刪除（D2 扣住歸 B8，B6-5） |
| CheckoutUnlock | 同上身分與 checkout_id 檢查；sku_ids 空 → 解鎖該 checkout 全部；重複 → 6009。`UPDATE status='0', checkout_id=NULL, lock_expire_time=NULL WHERE buyer_id AND checkout_id AND status='1' [AND sku_id IN]`；0 列也回成功 | `CartGrpcService.java:246-274`；`CartService.java:432-447`；`CartItemRepository.java:194-216` | 刪除（D2 扣住歸 B8，B6-5） |
| RemoveItemsByCheckoutId | **不**檢查 account type，只要 `account_id` 存在（否則 UNAUTHENTICATED）；checkout_id 空 → INVALID_ARGUMENT；重複 → 6009。`DELETE WHERE buyer_id AND checkout_id [AND sku_id IN]`——不看 status、不看鎖是否過期；0 列也成功 | `CartGrpcService.java:277-308`；`CartService.java:449-464`；`CartItemRepository.java:218-232` | 改寫成匯出給 ordering 的呼叫方 tx 刪列（D2，B6-3） |

錯誤碼一覽（`rg -n 'CART_|INVALID_SKU|CHECKOUT_LOCK_FAILED|SERVICE_UNAVAILABLE\(' COMMON/utils/code/GrpcResponseCode.java`，7 個 cart 專用＋2 個共用）：503 SERVICE_UNAVAILABLE（:17）、6001（:32）、6002 INVALID_SKU（:33）、6003（:34）、6005（:35）、6006（:36）、6007（:37）、6008（:38）、6009（:39）、6010（:40）。6004 不存在。

## 2. 資料表與欄位（`cart_items`，DB `hawkr_cart`，單表）

Flyway 4 支：`ls RES/db/migration` → V1..V4。

| item | behavior | evidence | 去向 |
|---|---|---|---|
| `id BIGINT PK` | TSID，app 產生（node-id-base 400） | V1:10；`CartService.java:165`；`RES/application.yml:83-86` | 刪除（主鍵改 (buyer_id, sku_id)，B6-3） |
| `buyer_id BIGINT NULL` | 原 `account_id`，V3 改名；**可能是 raw account_id**（gateway fallback，見 client-inventory） | V1:11；V3:1,6-10 | 保留→改寫成 cart_lines.buyer_id 業務鍵（D1，B6-3） |
| `guest_id VARCHAR(64) NULL` | 訪客識別，client 提供，不驗格式 | V1:12 | 刪除（D1） |
| `store_id BIGINT NOT NULL` | 原 `seller_account_id`，V2 改名；來自 GetProductSimple | V1:13；V2:1-6 | 刪除（D3 店家即時讀 catalog） |
| `sku_id UUID NOT NULL`、`product_id UUID NOT NULL` | V4 由 BIGINT 改 UUID（drop/add，**先 `DELETE FROM cart_items`**）；V1 的 `product_id DEFAULT 0` 消失 | V4:1-9 | 保留 sku_id；product_id 刪除（D3，B6-3） |
| `quantity INT NOT NULL CHECK (>0)` | `chk_quantity_positive` | V1:15,29 | 保留→cart_lines 數量＋上限（D4，B6-3） |
| `added_unit_price BIGINT`、`added_list_price BIGINT` | 加入時快照（元），upsert 衝突不更新 | V1:16-17,64-65；Repository:34,61 | 刪除（D3） |
| `max_limit_snapshot INT` | = 加入時 `stock_qty`（catalogserver `MaxLimit = StockQty`），upsert 時刷新 | V1:18,66；`backend/internal/legacy/catalogserver/server.go:203` | 刪除（D4 改即時庫存） |
| `sku_name_snapshot VARCHAR(255)`（商品名）、`spec_name_snapshot VARCHAR(255) DEFAULT ''`、`image_object_key VARCHAR(512) DEFAULT ''` | 快照，upsert 時刷新 | V1:19,21-22 | 刪除（D3） |
| `status VARCHAR(4) DEFAULT '0' CHECK IN ('0','1')` | CodeMeta `CartItemStatus` NORMAL=`0`、LOCKED=`1` | V1:23,31；`COMMON/utils/code/CartItemStatus.java:8-9` | 刪除（D2 無鎖；CodeMeta 於 B6-5 刪） |
| `checkout_id VARCHAR(64)`、`lock_expire_time TIMESTAMPTZ` | 鎖定時填，解鎖清空 | V1:24-25 | 刪除（D2） |
| `created_at`、`updated_at TIMESTAMPTZ` | trigger `update_updated_at_column()`（public schema 函式）在 UPDATE 時更新 | V1:1-7,26-27,57-61 | 保留→改寫成加入與更新時間（B6-3） |
| `chk_owner_xor` | buyer_id 與 guest_id 恰一個非 NULL | V1:33-36 | 刪除（D1） |
| 索引 | `uk_cart_buyer_sku (buyer_id, sku_id) WHERE buyer_id IS NOT NULL`、`uk_cart_guest_sku (guest_id, sku_id) WHERE guest_id IS NOT NULL`（V4 重建）、`idx_cart_checkout_id`（partial）、`idx_cart_lock_expire (lock_expire_time) WHERE status='1'`、`idx_cart_guest_updated (updated_at) WHERE guest_id IS NOT NULL`、`idx_cart_buyer_store (buyer_id, store_id)` | V1:39-55；V3:3-4；V4:11-12 | 改寫成主鍵 (buyer_id, sku_id)（D1，B6-3） |

## 3. MQ

| item | behavior | evidence | 去向 |
|---|---|---|---|
| 消費 `seller.profile.changed` | exchange `hawkr.seller`（topic, durable）→ queue `cart.seller.profile.changed`（durable，DLX `hawkr.cart.dlx`，DLQ routing key `cart.seller.profile.changed.dlq`）。manual ack。payload `store_id` 空 → ack 丟棄；`event_type ≠ SELLER_PROFILE_CHANGED` → ack 丟棄；`store_id` 非數字 → ack 丟棄；成功 → `DEL seller:meta:{store_id}` 後 ack；其他例外 → nack 進 DLQ。冪等（只刪 key） | `CS/config/RabbitMqConfig.java:14-49`；`CS/mq/SellerProfileChangedConsumer.java:27-66`；`COMMON/mq/MqConstants.java:10,26,56-58`；`backend/infra/mq/topology/topology.yaml:8,61-67` | 刪除（D8，B6-5；sellerrelay 路由一併刪） |
| 發布端 | 單體 seller 模組 `StoreProfileChanged` 經 `internal/legacy/sellerrelay` 轉送 | `backend/docs/modules/seller/internals.md:16`；`backend/docs/plans/2026-09-24-go-modular-monolith/events.csv:131` | 刪除（D8 cart 路由，B6-5） |
| cart 發布的事件 | 無（`rg -n 'convertAndSend|RabbitTemplate' backend/services/java/cart-service/src/main` 無命中） | — | 保留→不發布事件（D8，B6-3） |

## 4. 排程

| item | behavior | evidence | 去向 |
|---|---|---|---|
| UnlockExpiredItemsJob | cron `0 */1 * * * ?`（每分鐘），開關 `UNLOCK_EXPIRED_ENABLED`（預設 true）。`UPDATE status='0', checkout_id=NULL, lock_expire_time=NULL WHERE status='1' AND lock_expire_time <= NOW()`，全表單句；**不刪 Redis 購物車快取**；無分散式鎖（多副本同時跑，冪等） | `CS/scheduler/UnlockExpiredItemsJob.java:14-32`；`CartItemRepository.java:268-274`；`application.yml:90-92` | 刪除（D7，B6-5） |
| GuestCartCleanupJob | cron `0 0 3 * * ?`（每天 03:00，JVM 時區；compose 設 `TZ: UTC`），開關 `GUEST_CLEANUP_ENABLED`，天數 `GUEST_CLEANUP_DAYS` 預設 30。`DELETE WHERE guest_id IS NOT NULL AND updated_at < now-30d`（不看 status，LOCKED 訪客列也刪；只看最後修改，不看最後瀏覽）；**不刪 Redis**；單句無批次 | `CS/scheduler/GuestCartCleanupJob.java:16-38`；`CartItemRepository.java:276-277`；`application.yml:93-96` | 刪除（D1/D7，B6-5） |
| 鎖 TTL | `LOCK_TTL_MINUTES = 2` | `CartService.java:38,415` | 刪除（D2，B6-5） |

## 5. Redis 快取（`CS/constant/CacheKeyConstants.java`）

| item | behavior | evidence | 去向 |
|---|---|---|---|
| `cart:b:{buyer_id}` / `cart:g:{guest_id}` | Hash，field = sku_id，value = `CartItemEntity` JSON（只放 NORMAL 列）。TTL 7 天。GetCart miss 時回填（先 DEL 再 putAll）；空清單 → DEL。所有寫入路徑結束時 DEL（AddItem、SetItemQuantity、MergeCart 兩把、Lock/Unlock/Remove 會員那把）。單筆反序列化失敗跳過該筆；Redis 錯 → 降級 DB | `CacheKeyConstants.java:4-6,12,20-25`；`CartCacheService.java:25-87` | 刪除（D6 無快取，B6-5） |
| `seller:meta:{store_id}` | String JSON `{name, logoUrl(實為 logo key), city, district, storeCode}`，TTL 1 天；缺 storeCode 的不寫入、讀到也當 miss；`seller.profile.changed` 時 DEL | `CacheKeyConstants.java:8,14,27-29`；`CartCacheService.java:89-158` | 刪除（D6 無快取，B6-5） |
| `merge_lock:{guest_id}:{buyer_id}` | `SETNX` TTL 10s，不主動釋放 | `CacheKeyConstants.java:10,16,31-33`；`CartCacheService.java:160-171` | 刪除（D1/D6，B6-5） |
| gateway dev 清快取 | `cart` → `cart:b:*`、`cart:g:*`、`seller:meta:*` | `backend/gateway/internal/cache/redis.go:18` | 刪除（D6，B6-5） |

## 6. 對外呼叫（3 個 gRPC client，5 支 RPC）

`rg -n 'stub\.|\.resolvePrincipals\(|\.batchGetSellerMeta\(|\.getProductSimple\(|\.batchGetSkuCartInfo\(' backend/services/java/cart-service/src/main/java` 對應 `backend/docs/plans/2026-09-24-go-modular-monolith/rpc-calls.csv:59-63`（5 列）。

| item | behavior | evidence | 去向 |
|---|---|---|---|
| ProductService.GetProductSimple | AddItem 用；deadline 10s；例外上拋（→503）。伺服端已是單體 `internal/legacy/catalogserver`（`catalog.SkuCartInfo`）：空/非 UUID → codeInvalidParam；查無 → codeNotFound；`MaxLimit = StockQty`；`ListPrice = CompareAtPrice ?? Price` | `CS/grpc/client/ProductGrpcClient.java:29-39`；`backend/internal/legacy/catalogserver/server.go:180-204` | 改寫成 in-process catalog 匯出（B6-2/B6-3） |
| ProductService.BatchGetSkuCartInfo | GetCart 用；10s；例外 → 空 map；不看 code。伺服端上限 `maxCartSkus = 200`，超過回 codeInvalidParam 且 map 空；不認得的 ID 略過；**不填 `delivery_temps`**；inactive 也回 | `ProductGrpcClient.java:41-64`；`server.go:30,217-238` | 改寫成 in-process catalog 匯出（B6-2/B6-3） |
| SellerService.BatchGetSellerMeta | GetCart 用；2s × 2 次；code≠0 視為失敗；最終降級空 map。伺服端 `internal/legacy/sellerserver` | `CS/grpc/client/SellerGrpcClient.java:25-70`；`backend/internal/legacy/sellerserver/server.go:274` | 改寫成 in-process seller 匯出（D3，B6-3） |
| SellerService.ResolvePrincipals | AddItem（會員）、MergeCart；5s；code≠0 → INTERNAL → 503 | `SellerGrpcClient.java:72-89`；`sellerserver/server.go:290` | 改寫成 in-process 自己店檢查（D4，B6-3） |
| BuyerService.ResolvePrincipals | 同上，傳 `[buyer_id]` | `CS/grpc/client/BuyerGrpcClient.java:22-39`；`backend/internal/legacy/buyerserver/server.go:165` | 改寫成 in-process 自己店檢查（D4，B6-3） |

## 7. 設定（`RES/application.yml`）

| item | behavior | evidence | 去向 |
|---|---|---|---|
| port | HTTP 9926、gRPC 9927（`GRPC_PORT`），reflection on | :1-7 | 刪除（改單體 httpapi 掛載，B6-5） |
| DB | `hawkr_cart`，Hikari min 2 / max 10，connection-timeout 30s；`prepareThreshold=0`；Flyway baseline-on-migrate, baseline 0 | :33-55 | 改寫成單體 cart schema（B6-3；舊庫 B6-5 刪） |
| Redis | timeout 5000ms | :42-47 | 刪除（D6，B6-5） |
| RabbitMQ | host/port/user/password | :28-32 | 刪除（D8，B6-5） |
| gRPC 目標 | product `PRODUCT_SERVICE_HOST:9913`；seller、buyer `LEGACY_*_GRPC_HOST:9941`（單體 legacy gRPC） | :66-82 | 刪除（改 in-process，B6-5） |
| 排程 | 見 §4 | :88-96 | 刪除（D7，B6-5） |
| 身分檢查 | `hawkr.auth.skip-account-type-check` / `SKIP_ACCOUNT_TYPE_CHECK`，compose 預設 `true` | `COMMON/grpc/GrpcAuthAutoConfiguration.java:17`；`backend/docker-compose-local.yml:423` | 刪除（改單體 session，B6-5） |

## 8. 配送溫層相關（全部）

`rg -n -i 'deliveryTemp|delivery_temp' backend/services/java/cart-service backend/api/proto/cart backend/gateway/internal/handler/cart.go backend/internal/legacy/catalogserver backend/api/proto/product` 加 website 的 `rg -n -i 'deliveryTemp' website/lib/checkout website/features`：

| item | behavior | evidence | 去向 |
|---|---|---|---|
| `CartItemView.delivery_temps = 10` | 註解「如 3201/3202/3203」；Java 直接轉 SkuCartInfo 的值 | `backend/api/proto/cart/cart.proto:80`；`CartGrpcService.java:127-128` | 延後（觸發：B8 刪 Java order-service） |
| `SkuCartInfo.delivery_temps = 2` | 單體 catalogserver 從不填 → **現況永遠空陣列** | `backend/api/proto/product/product.proto:782`；`catalogserver/server.go:226-231` | 延後（觸發：B8 刪 Java order-service） |
| gateway `CartItemResponse.DeliveryTemps` (`deliveryTemps`) | 原樣轉出 | `backend/gateway/internal/handler/cart.go:67,197` | 刪除（D9，B6-5 刪 gateway cart） |
| website cart wire 型別 | **不讀** `deliveryTemps`（`CartItemWire` 無此欄） | `website/lib/cart/types.ts:1-18` | 刪除（D9，B6-4 改生成 client） |
| website 結帳溫層 | 來自 order 的 checkout validate `deliveryTempIntersection`，不是 cart：`lib/checkout/delivery-temp.ts:1-5`、`lib/checkout/repo.ts:11,169,183,257,277`、`lib/checkout/draft.ts:36,56`、`features/checkout/screens/CheckoutClient.tsx:328,353,456` | 同左 | 延後（D9，觸發：B8 刪 Java order-service） |
| order-service `createOrder(..., String deliveryTemp)` | 結帳鏈路帶溫層 | `backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/OrderService.java:130-138` | 延後（D9，觸發：B8 刪 Java order-service） |
| 計畫描述的 `features/cart/cartUiStore.ts` | `rg -n -i 'deliveryTemp' website/features/cart/cartUiStore.ts` 無命中——計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md:410` 的這一項已過期 | — | 刪除（主計畫該項過期，D9，B6-6 更正） |
| cart DB、Redis、Java 程式本身 | 無溫層欄位（`rg -n -i 'temp' RES/db/migration` 無命中） | — | 刪除（D9 新契約不帶溫層，B6-5） |
