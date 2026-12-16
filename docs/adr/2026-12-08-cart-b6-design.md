# cart 模組 B6 的決定：只記登入買家要買的規格與件數，不鎖、不存快照，結帳的扣住歸訂單

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-08） |
| 領域 | buyer |
| 日期 | 2026-12-08 |
| 影響範圍 | `backend/internal/modules/catalog`（可購買性匯出、商品卡片的單一規格）、`api/` 的 cart 與 catalog 契約、`ErrorReason`、website 的購物車與加入購物車、Java cart-service 與 gateway 的 cart 路由（刪除） |
| 相關 | 單體 ADR `2026-09-24-go-modular-monolith.md`；B6 計畫（已刪除，取回：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart.md`，附件：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart/<附件>`；決定 D0–D20；附件 `design-brief.md` 有業界基線、限制清單與各選項的失敗條件，`defects.md` 有舊服務的缺陷 CD1–CD24） |

## 脈絡

Java cart-service 改寫成單體模組。約束：

- external：catalog 一次批次查詢最多 200 個 SKU（`MaxBatchIDs`）。
- inherited，仍成立：系統從未上線，不搬購物車資料、不受舊契約相容約束；依賴方向 cart → catalog、buyer、seller，ordering → cart（`internal/arch/modules.go`）。
- inherited，不再成立：訪客購物車與合併（website 加入購物車要先登入，從不送訪客 id）；結帳時鎖定購物車列、到期解鎖排程與 order 端的清理重試；加入時的價格、名稱、限購快照；Redis 快取與 `seller.profile.changed` 的快取失效消費者；配送溫層。舊服務留下的缺陷（鎖到期後已買的列回到購物車、部分鎖定不回滾、快取與資料庫不一致、超過 200 列時整車無法確認）都出在這些機制上。
- 業界基線：Shopify Storefront Cart、Saleor、Medusa、commercetools 的購物車都是「想買什麼」的清單，價格與庫存讀取時即時算；庫存的預留或扣除在結帳或下單時，由結帳單或訂單持有；只有訂單存價格快照。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 擁有者（D1） | **A 只有登入買家，一張 `cart_lines`，主鍵（買家、SKU）** | 之後開放訪客加入購物車時要加 `CartPublicService` 與合併 | ✓ |
| | B 照舊支援訪客車、合併與清理 | 三個機制沒有任何呼叫方 | ✗ |
| 結帳扣住（D2） | **A 購物車不鎖；訂單在同一個 transaction 扣庫存、建單、刪已買列** | 結帳頁開著時庫存可能被別人買走，下單時才知道 | ✓ |
| | B 購物車鎖列（舊做法） | 鎖到期與清理的競態，CD1、CD3–CD5 | ✗ |
| 快照（D3） | **A 不存，即時讀 catalog** | 每次讀購物車都要批次查 catalog | ✓ |
| | B 存加入時的價格與名稱 | 顯示舊價，需要失效機制 | ✗ |
| 可購買性（D4） | **A 規則只在 catalog 一份，cart 與 ordering 共用；列數上限 100、每列 1–99；寫入時檢查即時庫存，不足就拒絕並帶可買件數** | 讀 catalog 失敗時整個請求失敗，不再顯示「暫時無法確認」 | ✓ |
| | B cart 自己判斷 | 與 catalog 的可見性定義漂移 | ✗ |
| 運費預覽（D10） | **A `GetCart` 依請求帶的勾選 SKU 算每店運費，伺服器不存勾選** | 勾選不跨裝置保存 | ✓ |
| | B 購物車存勾選欄 | 沒有跨裝置保存的需求 | ✗ |
| 多規格加入購物車（D11） | **A 商品卡片在只有一個規格時帶 `single_sku_id`，client 直接加入；多規格先選規格；刪 website 的 `resolve.ts`** | 多規格商品從卡片加入要多一步 | ✓ |
| | B client 抓商品詳情、取第一個規格、自己算特價（舊做法） | client 猜規格與價格 | ✗ |

## 決定

1. **D0** B6 不做給 Java order-service 的轉接層，也不和 B8 合併：Java 結帳目前全部被驗證拒絕，呼叫 cart 的 9 處走不到。B4 計畫的 D59 隨之改判，B4-6c 不等 B6。
2. **D1–D3** 如上表方案 A。
3. **D4** 錯誤原因只給 client 要分支的：`PRODUCT_NOT_PURCHASABLE`（沿用 catalog 扣庫存已用的值，client 提示移除）、`INSUFFICIENT_STOCK`（metadata `availableQuantity`，0 是缺貨，client 提示改件數）、`CART_LINE_LIMIT_REACHED`（client 提示先移除）。單列超過 99 與買自己店的商品只回 failed_precondition 與伺服器的句子（API 規範第八節）。購物車列的原因是 `CartLineUnavailableReason`，文字由伺服器給（`CartLineUnavailability.message`）。
4. **D5** `hawkr.cart.v1alpha1.CartAppService`：`GetCart`、`AddCartItem`（加總，非冪等，client 不自動重送）、`UpdateCartItemQuantity`（絕對值，冪等）、`RemoveCartItems`（冪等）。
5. **D6–D8** 不要 Redis 快取、排程、MQ 消費者；`sellerrelay` 的 `seller.profile.changed` 路由隨唯一的消費者刪除。
6. **D9** 新契約不帶配送溫層；Java 端的溫層隨 B8 刪 Java order-service 消失。
7. **D10、D11** 如上表方案 A。

## 結果

- 購物車沒有要同步或解鎖的狀態：讀取永遠是 catalog 的現況，結帳的一致性由訂單的單一 transaction 保證。
- catalog 的可購買性判斷成為 cart 與 ordering 共用的單一定義。
- `cart.proto`（舊 gRPC）、Java 生成碼、`CartItemUnavailableReason` 與 Java order-service 的 cart client 保留到 B8 刪 Java order-service。

## 修訂：結帳從確認內容建單，購物車只扣件數（2026-12-09，Will）

D2 的「訂單在同一個 transaction 扣庫存、建單、刪已買列」不變；改的是訂單怎麼知道要買什麼。原設計在結帳時讀購物車（`FOR UPDATE`）再刪那些列，有兩個問題：買家在結帳頁確認後改了件數或商品改了價，訂單會用買家沒確認過的件數與現價；刪整列會吃掉買家同時加上去的件數。

- 訂單依結帳請求帶的確認內容 `(sku, 件數, 預期單價)` 建立；任一列現價與預期單價不符就整筆拒絕，買家重新確認。購物車不是要買什麼的依據。
- cart 只匯出 `RemovePurchased(buyerID, [(sku, 件數)])`：在呼叫方的 transaction 內、拿買家鎖，扣掉買走的件數，扣到 0 以下刪列；不在購物車的規格略過。cart 不再匯出給 ordering 的讀取。
- 業界基線：commercetools 從購物車建單時帶購物車版本，不符就拒絕；Shopify、Saleor 從結帳物件建單。這裡用請求帶確認內容，是它們的輕量版；B8 若決定先確認付款再建單，改成伺服器端的結帳紀錄（觸發條件寫在單體計畫 B8）。
- 不選：結帳時加鎖重讀購物車（訂單件數可能不是買家確認的，也沒防價格變動）；購物車版本號（改別家店的列也會讓結帳失敗，還要新增表）。


## 修訂：購物車的保存期限與跨模組參照（2026-12-11，Will，B6-6 設計審查）

- **D18 保存期限**：整台購物車最後一次修改滿 90 天就刪除，由 cart 的每日 River job `cart.expire` 做；`updated_at` 是它的依據。業界基線（2026-12-11 查官方文件）：commercetools 每台 cart 的 `deleteDaysAfterLastModification` 預設 90 天，登入顧客也一樣；Saleor 依最後變更刪除未完成的 checkout，有使用者的 90 天、匿名 30 天；Shopify Storefront 的 cart 建立後 30 天內過期。原設計沿用 Java「登入者的列永久保存」，`updated_at` 沒有讀取者。不選：刪掉 `updated_at`、不設過期（偏離三家，已下架的規格長期佔住 100 列上限，個資沒有期限）。期限以整台為單位：commercetools 與 Saleor 都掛在 cart 上，不是單列。
- **D19 跨模組參照**：catalog 的商品與規格只軟刪，由 arch 測試 `TestCatalogNeverHardDeletesProductsOrSkus` 守；cart 讀到查不到的規格就回內部錯誤，已軟刪的規格留在原店家的組、算不能買。原設計把查不到與已刪的規格都歸到店家 ID 0 的組，同一個 ID 兼「沒有店家」，handler 與自己店檢查都要對 0 特判。之後 catalog 若要硬刪，照 `buyer.BuyerDeleted` 的模式發刪除事件、cart 在同一個 transaction 刪列，並調整守門。不選：讀取時自動刪除查不到的列（掩蓋資料錯誤，讀取路徑帶寫入）。
- **D20 購物車主表**（2026-12-11，Will，B6-6a 第 2 輪設計審查，要求業界做法、治本）：新增 `cart.carts`（一位買家一列，`created_at`、`updated_at`），`cart_lines` FK 到它並 cascade 刪除。整台的最後修改時間、買家鎖與保存期限都掛在這一列：寫入先以 upsert 或 `FOR UPDATE` 鎖它，`cart.expire` 以 `FOR UPDATE SKIP LOCKED` 挑到期的列刪除。業界基線：commercetools `Cart`（`lastModifiedAt`）、Saleor `Checkout`、Shopify `Cart`（`updatedAt`）、Medusa `cart` 都是一台購物車一筆紀錄，列掛在底下。取代 D18 原本的做法：沒有主表時以 `pg_advisory_xact_lock` 當買家鎖、移除時把剩下每一列的 `updated_at` 一起改寫來模擬整台修改時間、過期以 `GROUP BY ... HAVING max(updated_at)` 掃全表並加 `(buyer_id, updated_at)` 索引；`updated_at` 兼單列與整台兩種意思，索引它會讓每次改數量都不能 HOT 更新。`carts.updated_at` 不建索引：每台一列、每天掃一次，沒有量測前不建，寫入因此仍可 HOT 更新。修改時間只往前（`GREATEST`），並發寫入的時鐘先後不會讓它倒退。「一張 `cart_lines`」（D1）是 B6-2 的設計選擇，不是限制：系統未上線、schema 可改。

## 修訂：執行中的決定 D12–D17（2026-12-09 至 2026-12-10，Will；計畫刪除時從計畫搬入）

- **D12** 缺陷處置照附件 `design-brief.md` D12 表。
- **D13**（Will 2026-12-09）cart 不對 Java cart-service 跑特性測試，B6-3b2 改成對模組規格的 Connect 驗收情境；B6-5 不再等 REST driver。事實：單體沒有掛 `legacy/catalogserver`（`internal/app/app.go` 的 `MountLegacy`），Java cart 讀不到單體的商品；系統從未上線、cart API 依 D1–D12 重新設計、實作在 B6-3b1 已合併，階段 B「改寫前先對舊系統跑」的時機已過，此時補跑只剩對照證據，約 200 行 REST driver 與 `legacy.sh` 會在 B6-5 全部刪除。舊行為已由 附件 `interface-inventory.md` 與 附件 `defects.md` 盤點。與 catalog 的差別：catalog 在改寫前對 Java product-service 跑過。不定通用規則，B8 遇到時再決定。
- **D14**（Will 2026-12-10）B6-4 拆成 B6-4a（購物車、商品頁）與 B6-4b（市集卡、刪 `resolve.ts`，被擋於 B4-6b1）。事實：website 市集列表仍走舊 REST，`ProductRecord` 只有 `skuNames`、沒有 SKU ID，`single_sku_id` 要等 B4-6b1 改接生成 client 才拿得到；原計畫漏列此相依。
- **D15**（Will 2026-12-10，B6-4a 第 2 輪審查 R4）單列數量上限與原因句由伺服器下發：`CartLine.max_quantity` 與 `max_quantity_message`；client 不留任何數量規則常數與手寫原因句；購物車頁夾到上限並在列旁顯示原因，商品頁顯示伺服器的拒絕句。選項比較：伺服器下發（採用）、Cart 層單一上限讓 client 取較小值（原因句仍在 client）、只補文案（規則兩份來源）。新步 B6-4c。
- **D16**（Will 2026-12-10，要求業界做法）website 加入購物車只送 `sku_id` 與數量（Shopify `cartLinesAdd`、Medusa、Saleor 同型）；提示與 GA4 `add_to_cart` 取 `AddCartItem` 回傳的 `Cart` 該列與店家，數量記本次加入件數，找不到該列不送事件；刪 `CartInput`、`ResolvedCartInput`、`cartInputToGA4`，各加入路徑的 `item_id` 一律是商品 ID。由 B6-4b 完成。
- **D17**（Will 2026-12-10，B6-5）刪 sellerrelay 的 `seller.profile.changed` 路由時，seller 模組的 in-process 事件 `StoreProfileChanged` 一起刪：唯一訂閱者是這條路由（notification 明列不通知），沒有消費者的事件是死機制，之後真有消費者再加。測試改看同一處排的 `revalidate` job。另：B6-5 開工盤點實測 Java `MqConstants` 的 `SELLER_PROFILE_CHANGED`、cart queue 與 `hawkr.cart.dlx` 常數沒有任何引用（原延後理由不成立），一併刪；6005 `CHECKOUT_LOCK_FAILED` 仍被 Java order-service `OrderService` 引用，改列延後。`product.proto` 的 `GetProductSimple`、`BatchGetSkuCartInfo` 連同 Java product-service 的實作與只服務它們的查詢一起刪。
