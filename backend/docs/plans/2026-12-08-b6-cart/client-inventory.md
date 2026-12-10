# B6 cart 消費端盤點

快照：dev `4c305cc88`。指令都在 repo 根目錄執行。

## 1. backend/gateway（REST → cart gRPC，4 支 RPC）

指令：`rg -l -i 'cart' backend/gateway --glob '!*_test.go'` → 11 檔：`cmd/doc.go`、`internal/router/{constants,routes,routes_cart}.go`、`internal/grpc/{testing,di,cart_client}.go`、`internal/handler/{cart,holder,di,dev_cache}.go`、`internal/cache/redis.go`。

| 路由 | handler | gRPC | 備註 |
|---|---|---|---|
| `GET /api/v1/public/carts?guest_id=` | `GetCartList` `handler/cart.go:157-219` | GetCart | OptionalJWTAuth；組 `imageUrl`/`logoUrl`（`mediaurl.BuildURL`）；`listPrice` omitempty |
| `POST /api/v1/public/carts/items` body `{guestId, skuId, quantity}` | `AddToCart` :109-146 | AddItem | |
| `PUT /api/v1/public/carts/items/:sku_id/quantity` body `{guestId, quantity}` | `SetItemQuantity` :232-269 | SetItemQuantity | |
| `DELETE /api/v1/public/carts/items/:sku_id?guest_id=` | `DeleteCartItem` :331-361 | SetItemQuantity(quantity=0) | |
| `POST /api/v1/app/carts/merge` body `{guestId}` | `MergeCart` :282-318 | MergeCart | JWTAuth 必登入；code≠0 → `"merge cart failed"` |

- 路由註冊：`backend/gateway/internal/router/routes_cart.go:9-24`；常數 `router/constants.go:56-60`；`routes.go:28`。
- `resolveCartBuyerID`（`handler/cart.go:84-97`）：無登入 → 0；`BuyerID.CurrentBuyerID` 回 `buyerid.ErrNoCurrentBuyer`（純賣家帳號）→ **回 raw account_id 當 buyer_id**；其他錯 → 回錯。測試釘住 fallback：`backend/gateway/internal/handler/cart_test.go:577`。
- guest_id：**gateway 沒有任何 cookie 處理**（`rg -n -i 'cookie' backend/gateway/internal/handler/cart.go` 無命中）；GET/DELETE 讀 query `guest_id`，POST/PUT 讀 body `guestId`；`buyerID==0 && guestID==""` → 400。
- gRPC client：`backend/gateway/internal/grpc/cart_client.go:19-94`，`CART_SERVICE_HOST`/`CART_SERVICE_GRPC_PORT`（預設 9927），每支 30s timeout；`WithAuthContext(ctx, userID, "")` 只帶 account_id、**不帶 account type**（`metadata_interceptor.go:24-32`）→ MergeCart 的 `requireAccountType(BUYER)` 只在 `SKIP_ACCOUNT_TYPE_CHECK=true` 下通過（compose 預設 true，`backend/docker-compose-local.yml:423`）。
- dev 清快取：`backend/gateway/internal/cache/redis.go:18`、`handler/dev_cache.go:15,35,38`。
- OpenAPI（`rg -n '^\s{2}/api/v1/(public|app)/carts' backend/api/openapi/openapi.yaml` → 5 條路徑）：`mergeCart` :6115、`getCartList` :11030、`addToCart` :11067、`deleteCartItem` :11112、`setItemQuantity` :11161。
- 計畫清單：`backend/docs/plans/2026-09-24-go-modular-monolith/rpc-calls.csv:253-256`（gateway→cart 4 列）、`rpc-pairs.csv:38`。

## 2. Java order-service（3 支 RPC）

指令：`rg -n 'cartGrpcClient\.' backend/services/java/order-service/src/main` → 9 個呼叫點。Client：`order/grpc/client/CartGrpcClient.java:21-72`（10s deadline；`callAsAccount(buyerId)`；unlock、remove **吞例外只 log**，也不看回應 code）。

| 呼叫點 | RPC | 結帳步驟 |
|---|---|---|
| `OrderService.java:147`（`createOrder`，gRPC 入口 `OrderGrpcService.java:241`） | CheckoutLock | 建單前，`checkoutId` 非空才鎖；code≠0 → `throwLockFailureWithOrderAlreadyCreatedCheck` |
| `OrderService.java:791`（`createOrder` 新版，經 `createOrderFromCheckout` :740，`CheckoutService.java:418`） | CheckoutLock | 同上 |
| `OrderService.java:226`、`:876` | CheckoutUnlock（不帶 sku_ids → 全解） | 建單失敗補償（`cartLocked` 為 true 時） |
| `OrderService.java:662`（`cleanupCartAfterOrderCreation`） | RemoveItemsByCheckoutId | 建單成功後，立刻呼叫一次並寫 `cart_cleanup_retry_tasks` |
| `worker/CartCleanupRetryWorker.java:56` | RemoveItemsByCheckoutId | 背景重試 |
| `OrderService.java:687`（`unlockCartForOrder`）、`:698`（`removeCartItemsForOrder`） | Unlock / Remove | **無呼叫者**（`rg -n 'unlockCartForOrder|removeCartItemsForOrder' backend/services/java/order-service/src/main backend/internal` 只命中定義） |

- order 端的 cart 相關表：`cart_cleanup_retry_tasks`（`backend/docs/plans/2026-09-24-go-modular-monolith/db-tables.csv:10`、`idrefs.csv:65`）。
- 測試：`order-service/src/test/.../CartGrpcClientCheckoutLockAccountIdTest.java:93-95`。
- 計畫清單：`rpc-calls.csv:694-696`、`rpc-pairs.csv:56`。

## 3. backend/internal（單體）

指令：`rg -n -il 'cart' backend/internal --glob '!**/gen/**'`。

- 沒有 cart 模組、沒有 legacy cart client（`rg -n 'CartService|cart_client|pb/cart' backend/internal --glob '!**/gen/**'` 無業務命中）。
- 依賴表：`backend/internal/arch/modules.go:16` `"cart": {"catalog","buyer","seller"}`；`:18` `ordering` 依賴 `cart`。
- 鎖序：`backend/internal/platform/lockorder/lockorder.go:11` 已列 `cart`。
- cart 用到的 legacy server：`internal/legacy/catalogserver/server.go:180` `GetProductSimple`、`:217` `BatchGetSkuCartInfo`（兩者 disposition「B6 刪」：`rpc-servers.csv:502-503`），底層 `internal/modules/catalog/catalog.go:430` `SkuCartInfo`；`internal/legacy/sellerserver/server.go:274` `BatchGetSellerMeta`、`:290` `ResolvePrincipals`；`internal/legacy/buyerserver/server.go:165` `ResolvePrincipals`。
- seller meta 失效事件轉送：`internal/legacy/sellerrelay`（`backend/docs/modules/seller/internals.md:16`）。
- CodeMeta Go：`internal/platform/codemeta/code_meta.go:688-706` `CartItemStatus`；`backend/pkg/errors/bizcode/bizcode.go:19-27` 6001–6010。
- cart 7 支 RPC 在 `rpc-servers.csv:167-173`，disposition 空白。

## 4. website

指令：`rg -l 'lib/cart|@/lib/hooks/useCart' website --glob '!node_modules' --glob '!.next' --glob '!**/*.test.*'`、`rg -n 'carts' website --glob '!node_modules' --glob '!tests/**' --glob '!docs/**'`。

| 檔 | 用途 |
|---|---|
| `website/lib/cart/repo.ts:4-58` | 4 支 REST：GET `/public/carts`、POST `/items`、PUT `/items/{sku}/quantity`、DELETE `/items/{sku}`；**不送 guestId** |
| `website/lib/cart/index.ts:75-136` | load/add/set/remove/clear（clear = 逐筆 DELETE）；`CartError` 帶 code/status |
| `website/lib/cart/types.ts:1-141` | wire 型別；讀 `listPrice`（:80）、`purchasable`、`unavailableReason`、`status`；**不讀 `deliveryTemps`** |
| `website/lib/cart/resolve.ts:50` | 呼 `/products/{id}`（商品 API，非 cart）——**B4-6b1 範圍** |
| `website/lib/cart/saved.ts` | 「稍後再買」純 localStorage，不打 API |
| `website/lib/cart/flyToCart.ts` | 動畫，無 API |
| `website/lib/hooks/useCart.ts:76,111,120` | 只在 `signedIn` 時有資料；處理 6001、6003 |
| `website/lib/api/client.ts:221-222` | `/public/carts*` 不加 `/app` 前綴 |
| `website/app/api/v1/[...path]/route.ts:58` | BFF 反代：`/api/v1/public/carts*` 不進快取 |
| `website/components/shared/AddToCartButton.tsx:27-29,83,116`、`features/product/components/ProductPurchaseBox.tsx:38-40,99,136,229` | 6002/6007/6003/6006 對照手寫文案；`useAuthGate` 登入才可加入 |
| `website/features/cart/CartClient.tsx:80,226,535,671` | 未登入顯示登入引導 |
| `website/features/cart/{cartSelection,couponAvailability,cartUiStore}.ts`、`components/*` | UI 狀態；`cartUiStore.ts` 不含溫層 |
| `website/features/checkout/screens/CheckoutClient.tsx:170,298-306,536,549,608` | 用 `useCart` 的品項組結帳；6005 處理 |
| `website/lib/checkout/{draft,repo,delivery-temp}.ts` | 溫層來自 order checkout validate（見 interface-inventory §8） |
| `website/lib/codemeta/generated.ts:341,1295` | `CartItemStatus`、`CartItemUnavailableReason`（knip 基準列為未用 export：`website/docs/plans/2026-11-15-remove-storybook/knip-baseline.json:815-816`） |
| e2e | `website/tests/e2e/cart-image-fallback.spec.ts`、`cart-seller-selection.spec.ts` |

- **website 沒有訪客購物車，也沒有呼叫 merge**：`rg -n 'carts/merge|/merge|guestId|guest_id' website --glob '!node_modules' --glob '!.next' --glob '!**/*.test.*'` 無 cart 命中。
- 與 B4-6b1 重疊（`backend/docs/plans/2026-11-24-b4-catalog.md:219`）：`website/lib/cart/resolve.ts`（另有 `lib/api/index.ts`、`lib/search/repo.ts` 非 cart）。

## 5. admin

`rg -n -i 'cart' admin/src --glob '!**/codemeta/**'` 無命中；只有 `admin/src/lib/codemeta/generated.ts`（CodeMeta 生成物）。

## 6. compose、腳本、CI

- `backend/docker-compose-local.yml:380-425` cart-service 服務；gateway `:29-30`、order-service `:220-221` 的 `CART_SERVICE_HOST/GRPC_PORT`。
- `backend/dev.sh:11,394`（JAVA_SERVICES 與啟動清單）、`backend/.env.template:57`、`backend/scripts/init-databases.sh:64`（建 `hawkr_cart`）、`backend/services/java/pom.xml:27`（module）。
- MQ：`backend/infra/mq/topology/topology.yaml:8,61-67`。
- 監控：`backend/monitoring/grafana/provisioning/dashboards/json/load-balance.json:197`（文字提及）、`business.json:181`（`hawkr_cart_created_total`；`rg -n 'cart_created|cart\.created' backend --glob '!**/monitoring/**'` 無命中，指標沒有發送端）。
- CI：`rg -n -i 'cart' .github/` 無命中；cart 經 `services/java` 路徑被這些 workflow 涵蓋（`rg -l 'services/java' .github/workflows`）：`backend-java-tests.yml`、`backend-characterization.yml`、`backend-proto-generated-diff.yml`、`supply-chain.yml`。
- mutation：`mutation/b1-4-5.json:97-98` 以 `registerCartRoutes` 行當錨點，刪 gateway cart 路由時這個 mutant 會過期。

## 7. CodeMeta

| 值域 | 使用者 | 是否只有 cart |
|---|---|---|
| `CartItemStatus`（NORMAL=0, LOCKED=1） | cart DB/Java、Go `codemeta`、website/admin 生成檔 | 是 |
| `CartItemUnavailableReason`（DELISTED/OUT_OF_STOCK/INSUFFICIENT_STOCK/LOOKUP_FAILED） | cart GetCart，**也**被 order checkout 4001 的 `unavailable_items[].reason` 用（`backend/internal/platform/codemeta/code_meta.go:258`） | 否 |
| 錯誤碼 6001–6010 | `GrpcResponseCode.java:32-40`、`bizcode.go:19-27`、`backend/docs/codemeta/error-codes.md`；website 手寫對照 6001/6002/6003/6005/6006/6007 | 是 |

指令：`rg -n -l 'CartItemStatus|CartItemUnavailableReason' backend/docs/codemeta website/lib admin/src backend/internal backend/pkg backend/gateway`。
- `rg -n "seller.profile.changed|SellerProfileChanged" backend --glob "!services/java/**"`：刪 cart 消費者後 sellerrelay 的路由與 Go 事件定義（B6-5，第 2 輪審查 N1）
