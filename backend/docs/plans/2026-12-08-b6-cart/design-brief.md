# B6 cart 從零設計決策簡報

快照：dev `4c305cc88`。輸入：同目錄 `interface-inventory.md`、`client-inventory.md`、`defects.md`（CD1–CD24）。
證據標記：【量】= 本次跑指令或讀碼得到的事實；【讀】= 讀文件或官方網頁；【推】= 推論，未驗證。

名詞（第一次出現時說明）：
- **預留（reservation）**：結帳時先把庫存或購物車品項「扣住」一段時間，讓別人買不走、自己也改不了。
- **快照（snapshot）**：把加入當下的價格、名稱存成一份副本，之後不跟著商品變。
- **轉接層（adapter）**：讓還沒改寫的舊服務（Java order）繼續用舊介面呼叫新模組的過渡程式。
- **REAL／SELF-IMPOSED 限制**：REAL 是這一步改不動的（外部系統、法規、缺資料、不是我們擁有的依賴）；SELF-IMPOSED 是我們自己的程式或自己的計畫順序造成的。

---

## 0. 前提題：這次會碰到的東西，有沒有已排定要重寫、搬移或刪除的？

**結論：有三塊，三塊的排程都是 SELF-IMPOSED。建議 B6 不做 Java order 的轉接層、不在 Java 結帳拿掉溫層；D59（B4-6c 等 B6 拿掉結帳溫層）的前提已不成立，建議請 Will 改判。**

| 會碰到的程式 | 排定的去向 | 若 B6 先遷就它要做的事（重工量） | 分類 |
|---|---|---|---|
| Java order-service（108 個 `.java`、11,543 行【量】`find … | xargs wc -l`） | B8 整個刪除重寫 | (a) 轉接層 `internal/legacy/cartserver`：3 支 RPC（Lock、Unlock、RemoveByCheckoutId）＋新 schema 要保留 `status`／`checkout_id`／`lock_expire_time` 三欄與每分鐘解鎖排程；(b) Java 結帳拿掉溫層：`deliveryTemp` 在 order-service 8 檔 35 處【量】`rg -c -i 'deliveryTemp\|delivery_temp'`，加 `order.proto`、gateway、website `lib/checkout/*` 約 10 檔【量】 | SELF-IMPOSED：B8 是我們自己的步驟；沒有 B6 現在做不到的前提 |
| gateway 的 cart 路由（4 支 handler、5 條 OpenAPI 路徑【量】） | 隨模組搬進單體刪除 | 無（B6 本來就刪） | — |
| website `lib/cart/resolve.ts`（124 行【量】，唯一使用者 `components/shared/AddToCartButton.tsx`【量】） | B4-6b1 打算改成呼叫 `CatalogPublicService` | B4-6b1 先改一次，B6 再刪一次：124 行白改 | SELF-IMPOSED |

### 關鍵事實：Java 的 9 個 cart 呼叫點今天能不能走到？

- order-service 呼叫 cart 9 處：CheckoutLock 2、CheckoutUnlock 2、RemoveItemsByCheckoutId 2（含重試 worker）、死碼 2（`unlockCartForOrder`、`removeCartItemsForOrder` 無呼叫者），另 1 處在 worker【量】（`client-inventory.md` §2，`rg -n 'cartGrpcClient\.'`）。
- 新結帳路徑 `CheckoutConfirm`：`CheckoutService.java:349-357` 先檢查「選的溫層在商品溫層交集內」，不在就丟 `CHECKOUT_VALIDATION_FAILED`；建單（`:418` → `OrderService.createOrderFromCheckout` → 鎖購物車 `:791`）在它之後【量，讀碼】。單體 `catalogserver` 從不填溫層【量】（`interface-inventory.md` §8），所以交集永遠是空集合 → 這條路徑**今天就全部被拒**，鎖購物車根本走不到。B4 計畫第 101 行也記錄「Java 結帳因快照沒有配送方式在接線後全部被驗證拒絕，過渡期接受（Will 2026-11-27）」【讀】。
- 舊路徑 `POST /api/v1/orders` → `OrderGrpcService.createOrder`（`:216-249`）不檢查溫層、直接信任 client 給的價格，`checkoutId` 非空就鎖購物車【量，讀碼】。它是一條會被 B8 刪掉、而且價格由 client 決定的路徑；website 是否還送 `checkoutId` 沒有查【推】。
- 結論：轉接層只能救回「信任 client 價格的舊建單路徑」，而且要把鎖定欄位與解鎖排程帶進新 schema——等於把 CD3、CD4、CD5、CD6、CD16 的根因搬進新模組。**不做轉接層**。B6 到 B8 之間 Java 結帳完全不可用，與 B3（訂單停在已付款）、B4-4a（結帳被拒）已接受的狀態同類，系統未上線。

### 關於 D59（B4-6c 刪 Java product-service 要等 B6 拿掉結帳溫層）

- D59 的理由是「否則新商品結不了帳」（主計畫第 389 行【讀】）。但上面已量到：Java 結帳現在就結不了帳，B4-6c 刪 product-service 不會讓狀態更差。
- 「B6 拿掉結帳溫層」實際要改的全是 Java order、`order.proto`、website checkout（B8 的範圍）；cart 自己的 DB、Redis、Java 程式**沒有任何溫層欄位**【量】，只有 `cart.proto` 一個永遠空的 `delivery_temps`（CD21）。新 cart 契約從零寫就不會有它。
- 建議：D59 改成「B4-6c 不等 B6」；Java 結帳的溫層隨 B8 刪 Java order 一起消失，不另外改。**這是 Will 2026-12-08 已決的事，要他重判**；能推翻本建議的事實：有任何人（展示、demo 流程）在 B8 前需要 Java 結帳能成功——若有，那麼要做的是「拿掉溫層＋轉接層」兩者，而不是只拿掉溫層。

### B6 與 B8 要不要合併或換順序？

- 建議：**不合併，B6 先做、只做購物車本身；結帳的扣住與清車整個歸 B8**。理由：購物車的增刪改查與結帳無關，website 今天就需要它；B8 已經很大（多店結帳、運費快照、付款、出貨狀態機）。
- B6 對 B8 交付的是一組 in-process 函式（見 D2），B8 在自己的 transaction 裡呼叫。這樣兩步之間沒有任何過渡程式。

---

## D1 資料模型與擁有權（含訪客購物車）

**建議：只有登入買家有購物車；一張表 `cart_lines`，主鍵 `(buyer_id, sku_id)`，只存「誰、哪個 SKU、幾件、何時加入、何時改」；不存店家、價格、名稱、圖片、狀態、結帳 ID。B6 不做訪客購物車、合併、訪客清理。**

- 業界基線：
  - commercetools、Shopify 都支援匿名購物車，登入時合併【讀】。commercetools：匿名購物車保留到被合併或購物車壽命到期，預設最後修改後 90 天刪除，合併同品項取較大數量（https://docs.commercetools.com/api/carts-orders-overview）。Shopify 的 `cart` 只靠 cart ID 查詢、`buyerIdentity` 可之後再綁（https://shopify.dev/docs/api/storefront/latest/objects/Cart）。
  - 匿名購物車在這些系統存在的條件是「未登入也能加入購物車」。
- 舊機制為何存在：Java 照通用電商做了訪客車＋merge；但 website 加入購物車要先登入（`useAuthGate`）、從不送 `guestId`、從不呼叫 merge【量】（`client-inventory.md` §4）。`guest_id` 還可被猜測（CD15）。
- 選項：
  - A. 只做會員購物車（建議）。失敗條件：產品決定未登入也要能加入購物車。
  - B. 做伺服器發 opaque cookie 的訪客購物車＋登入合併＋過期清理。失敗條件：沒有 client 用它 → 一整套死碼加一個排程（違反「不留技術債」）。
- 身分：每個帳號都是買家（API 規範第二節，ADR `2026-09-30-account-created-provisions-buyer`）【讀】，所以 CD7「純賣家帳號以 account_id 當 buyer_id」在單體不存在；`buyer_id` 從 `rpc.PrincipalFrom` 解出。
- 新機制的必要條件：
  - `cart_lines` 表：購物車要跨裝置、跨 session 存在（website 已是伺服器端購物車）。
  - `OnBuyerDeleted`（in-process 事件、同 transaction 刪該買家的列；前例 coupon `CARRYOVER.md` 第 24、31 列【量】）：買家刪帳後不能留下以其 `buyer_id` 為鍵的資料。
  - 不需要 `id` 代理鍵：同一買家同一 SKU 只有一列，自然鍵就是唯一識別。
- 能推翻建議的事實：Will 要開放未登入加入購物車（UI 流程改動，需他同意）。屆時的終態：伺服器發的 httpOnly cookie 購物車、登入時依 commercetools 規則合併、最後修改 N 天後清理（那時才需要排程）。
- 可逆性：高。加訪客車是加表或加欄，不動既有資料。
- 限制帳：

| 限制 | 分類 | 來源 |
|---|---|---|
| website 沒有訪客購物車 | SELF-IMPOSED（我們的 client），但改它是 UI 流程改動，需 Will 同意 | `client-inventory.md` §4；repo `AGENTS.md`「UI 改動」 |
| 每個帳號都是買家 | REAL（本步不改的已決架構） | ADR `2026-09-30-account-created-provisions-buyer` |
| 不須相容舊 `cart_items` 資料 | REAL（從未上線） | repo `AGENTS.md`「上線前不受相容性約束」 |

---

## D2 結帳時的扣住：購物車上鎖 vs 結帳預留，放哪裡

**建議：購物車沒有「鎖定」狀態。B8 結帳在單一 transaction 內：讀要買的購物車列（列鎖 `FOR UPDATE`）→ 扣庫存 → 建單 → 刪掉已購買的購物車列。庫存的扣住由「建單即扣庫存」完成，訂單本身就是預留；若之後需要限時預留，歸 ordering 的結帳 session，不歸 cart。**

- 業界基線：
  - Medusa：加入購物車只檢查庫存，**下單時**才建 reservation（`completeCartWorkflow`）【讀】https://docs.medusajs.com/resources/commerce-modules/inventory/inventory-in-flows
  - Saleor：預留是選用功能，掛在 checkout 物件上、限時（`stockReservationExpires`），且明說不保證結帳完成前不被賣光【讀，來自官方頁的搜尋摘要】https://docs.saleor.io/developer/checkout/stock
  - commercetools：購物車可 freeze（凍結價格與折扣），凍結的購物車登入時不合併；預留掛在購物車或訂單上（`ReserveOnOrder` 細節未讀到，標【推】）https://docs.commercetools.com/api/carts-orders-overview
  - Shopify：購物車金額是「預估，結帳時才確定」【讀】；購物車頁沒提到預留。
  - 共同點：**購物車不鎖品項**；扣住庫存發生在下單（Medusa）或結帳物件（Saleor）。
- 舊機制為何存在：Java cart 與 order 是兩個服務兩個資料庫，無法同 transaction，只好用「鎖 2 分鐘＋事後刪＋重試表＋每分鐘解鎖排程」湊出跨服務一致性；結果產生 CD3（部分鎖不回滾）、CD4（2 分鐘後刪不到，已買的品項回到購物車）、CD5（重試永遠標成功）、CD6、CD16、CD17。單體裡 ordering→cart 是 in-process 依賴（`modules.go:18`【量】），這個前提已不存在。
- 選項：
  - A. 同 transaction 刪列（建議）。失敗條件：B8 決定「付款成功才扣庫存」而不是建單時扣（那段時間沒人扣住庫存）。
  - B. cart 保留 `status/checkout_id/lock_expire_time` 與解鎖排程。失敗條件：與 A 同時存在就是兩套扣住機制；它本身就是 CD3–CD6 的根因。
  - C. ordering 建「結帳 session」表做限時預留（Saleor 型）。失敗條件：沒有「建單前有一段需要保證庫存的長時間步驟」時，它是多出來的狀態機。
- 能推翻建議的事實：B8 設計成付款前不建單（例如 Stripe deferred intent 先確認付款再建單），中間有幾分鐘需要保證庫存 → 選 C，放 ordering。
- cart 要交給 B8 的介面（in-process，帶呼叫者的 tx）：讀某買家指定 SKU 的列（列鎖）、刪除指定 SKU 的列。函式名與簽章在 B8 開工時依結帳需求定（前例：seller `QuoteStoreShippingFee` 在 B3 交付後 B8 重審簽章）。**B6 只交付這兩支，並以 integration 測試證明同 tx rollback 時列還在。**
- 可逆性：高。C 可以之後在 ordering 加，不動 cart。
- 限制帳：

| 限制 | 分類 | 來源 |
|---|---|---|
| cart 與 order 在不同服務、不能同 transaction | SELF-IMPOSED，已消失 | `modules.go:18`；主計畫 B8「checkout 在單一 transaction 內完成」 |
| Java order 呼叫 Lock/Unlock/Remove | SELF-IMPOSED（B8 刪），且今天走不到（第 0 節） | `CheckoutService.java:349-357,418` |

---

## D3 價格、名稱、庫存：快照 vs 即時

**建議：全部即時讀 catalog；購物車列不存任何商品資料的快照。價格的確定點是 B8 結帳時 catalog 的結帳快照（B4 D20）。**

- 業界基線：
  - commercetools：line item 是加入當下的快照，但「讀取購物車不刷新價格，只有更新購物車才刷新」【讀】——它存快照是因為購物車本身是計價結果的持久化物件（含折扣、稅）。
  - Shopify：購物車金額是預估，結帳時才確定【讀】。
  - 加入後價格變動的提示（Amazon 類「價格已變動」）【推，未讀官方文件】。
- 舊機制為何存在：跨服務讀商品要 RPC，Java 把名稱、圖片、價格、上限存進列，減少讀取；但顯示價用加入時價格（CD9），上限用加入時庫存（CD10），兩者都是錯的資料。
- 選項：
  - A. 全部即時（建議）。失敗條件：catalog 批次讀太慢或不可用（in-process 同一個 DB，一次查詢）。
  - B. 存 `price_at_add` 只用來顯示「價格已變動」。必要條件：UI 要這個提示。現在沒有這個 UI。
  - C. 照舊存全部快照。失敗條件：資料過期（CD9、CD10 即實例）。
- 能推翻建議的事實：要做「加入後降價／漲價」提示（UI 同意）→ 加 B 的一欄，可逆。
- 限制帳：catalog 已有 `SkuCartInfo` 批次匯出（`catalog.go:430`【量】）——REAL 的現有能力，不是限制。

---

## D4 可購買性的計算與上限

**建議：**
1. **可購買性的規則只有一份，放在 catalog**（擁有商品、庫存、可見性的模組），cart 與 B8 ordering 都呼叫它；cart 只負責「這個數量夠不夠」。原因列舉：`PRODUCT_UNAVAILABLE`（下架、刪除、店家停權等不可見）、`OUT_OF_STOCK`、`INSUFFICIENT_STOCK`（帶目前可買數量）。**拿掉 `LOOKUP_FAILED`**：in-process 讀失敗就整個請求失敗，不偽裝成某一列不可買。
2. **購物車列數上限，常數 ≤ catalog `MaxBatchIDs`（200【量】`counters.go:31`），建議 100**，AddItem 檢查，超過回 `FAILED_PRECONDITION`＋`ErrorInfo{CART_LINE_LIMIT_REACHED}`；以測試釘住「cart 上限 ≤ catalog 批次上限」，修 CD11。
3. **每列數量上限與庫存分開**：寫入時（Add、SetQuantity）以即時庫存檢查，超過回 `INSUFFICIENT_STOCK`（拒絕，不靜默截斷，metadata 帶可買數量讓 client 顯示）；另有固定的單列上限常數防溢位（CD13）。目前 catalog 沒有「限購」概念，所以不造 `max_limit` 欄（CD10）。
4. **不能買自己店的商品**：AddItem 時以 seller 解出買家是否擁有該店（`cart → seller` 既有依賴），用專用原因 `CANNOT_BUY_OWN_PRODUCT`（修 CD19 的誤導 6002）；結帳時 B8 再檢查一次（購物車不是安全邊界）。
- 業界基線：Medusa 加入時檢查庫存、下單時預留【讀】；Shopify 單次 mutation 最多 250 行【讀】（每車上限頁面未寫）。
- 舊機制為何存在：`ProductPurchasabilityRules` 是 Java common 的共用碼，因為兩個 Java 服務各自需要；單體裡應由擁有資料的模組匯出。
- 選項：(A) catalog 匯出規則（建議）；(B) cart 自己判斷 `Active/StockQty`。B 的失敗條件：catalog 可見性定義（B4 D38 單一定義）改了，cart 與 ordering 各自漂移。
- 能推翻的事實：catalog 的 `SkuSnapshot.Active` 已完整代表可見性（含停權、措施）時，規則只剩庫存比較，B 也可接受——開工時讀 `GetSkuSnapshots` 的 SQL 確認【推】。
- 新機制必要條件：列數上限——catalog 批次上限 200 是 REAL 的下游限制（不在本步改），且讀取成本隨列數線性成長。

---

## D5 Connect 契約形狀

**建議：`hawkr.cart.v1alpha1.CartAppService`（只給登入帳號；未登入 `UNAUTHENTICATED`），4 支方法，型別化欄位，錯誤照規範第八節。**

| 方法 | 語意 | 主要錯誤 |
|---|---|---|
| `GetCart` | 回整個購物車：依店家分組（`hawkr.common.StoreCard`），每列帶即時價格、原價、名稱、圖片（`hawkr.common.Image`）、數量、`purchasable`＋原因 enum；每店小計與運費預覽（D10）；總件數單一定義（修 CD17） | — |
| `AddCartItem` | sku_id＋數量，已有就加總 | `NOT_FOUND`（SKU 不存在）、`FAILED_PRECONDITION`＋`ErrorInfo`：`PRODUCT_UNAVAILABLE`／`INSUFFICIENT_STOCK`／`CART_LINE_LIMIT_REACHED`／`CANNOT_BUY_OWN_PRODUCT`；`INVALID_ARGUMENT`（數量） |
| `UpdateCartItemQuantity` | 設定絕對數量（冪等） | `NOT_FOUND`、`INSUFFICIENT_STOCK`、`INVALID_ARGUMENT` |
| `RemoveCartItems` | 一次刪多個 SKU（取代 website「清空 = 逐筆 DELETE」） | 不存在的 SKU 不報錯 |

- 數量為 0 不代表刪除（刪除有自己的方法）；`status` 欄不存在（修 CD12）；`delivery_temps` 不存在（CD21）。
- `AddCartItem` 是加總語意、非冪等：client 的 `connect/retry` 不得自動重試它【推，需確認 `@hawkr/api` 的重試只套用在冪等方法】。替代：只提供「設定數量」，加入時 client 先讀再設——多一次往返且有競態，不建議。
- 原因 enum 是 proto enum；文字由 `@hawkr/ui-text` 生成，website 不再手寫 6001–6010 對照（`AddToCartButton.tsx`、`ProductPurchaseBox.tsx`【量】）。
- 業界基線：Shopify `cartLinesAdd`／`cartLinesUpdate`／`cartLinesRemove` 三件組【讀】；本建議同形，加一支讀取。
- 失敗條件：之後要訪客車時，`AppService` 不收未登入 → 要加 `CartPublicService` 或改服務類別（可逆，v1alpha1）。

---

## D6 Redis 快取

**建議：不用。GetCart 每次讀 DB＋in-process 讀 catalog、seller。**

- 舊機制為何存在：每次 GetCart 要跨服務打 Product、Seller RPC（10s、2s×2 deadline），快取省 RPC。單體裡是同一個 Postgres 的兩三個查詢。
- 拿掉後 CD1、CD2、CD20 一併消失（根因是快取失效路徑漏寫）。
- 必要條件（將來才加）：量到 GetCart 延遲超出預算，且瓶頸在 DB 讀取。屆時先加索引或合併查詢，快取最後。
- 可逆性：高。

## D7 排程

**建議：B6 沒有任何排程。**
- 解鎖排程：D2 拿掉鎖，必要條件消失。
- 訪客清理：D1 沒有訪客車，必要條件消失。
- 會員購物車不自動過期（commercetools 預設 90 天刪【讀】是因為它的購物車含匿名與多購物車；會員單一購物車的列由刪 SKU 時的讀取時過濾與買家刪帳處理）。被刪除的 SKU：GetCart 讀不到 → 顯示 `PRODUCT_UNAVAILABLE`，讓買家自己移除【推：catalog 的批次讀是否回傳已刪除 SKU 要開工時確認；`SkuSnapshot.Deleted` 欄存在【量】】。
- 重新評估的觸發：開放訪客車（D1）或 B8 選了限時預留（D2-C，該排程歸 ordering）。

## D8 MQ 消費者（`seller.profile.changed`）

**建議：不搬。** 它唯一的作用是刪 Redis `seller:meta:*`（`interface-inventory.md` §3【量】）；D6 拿掉快取、店家資料 in-process 讀，必要條件消失。`internal/legacy/sellerrelay` 若因此沒有其他消費者，隨 Java cart 一起刪（開工時以 `rg` 確認其他消費者【推】）。

## D9 配送溫層的移除與 B4-6c 的順序

**建議：新 cart 契約不帶溫層；Java 結帳的溫層不在 B6 改，隨 B8 刪 Java order 消失；D59 改判為 B4-6c 不等 B6（見第 0 節）。** 同時修正主計畫第 410 行過期描述（`cartUiStore.ts` 已無溫層，CD24【量】）；website 的溫層實際在 `lib/checkout/*`、`useCheckoutValidation.ts`、`features/cart/CartClient.tsx`（9 處）【量】，屬 B8 的結帳改寫。
- 失敗條件：B8 前需要 Java 結帳成功（第 0 節）。

## D10 運費預覽

**建議：GetCart 每個店家分組回傳以 seller `QuoteStoreShippingFee`（`shipping_fee.go:40`【量】）算的運費預覽；輸入是該店「被選取的可購買列」小計。選取由 client 以 `GetCart` 的請求欄位（選取的 SKU 清單）傳入，伺服器不存選取狀態。店家未設定運費時預覽回「未設定」狀態，不顯示 0（與 B8 的 `SHIPPING_FEE_NOT_CONFIGURED` 一致）。**
- 為何不只算全部列：website 允許在店內逐列勾選（`cartSelection.ts`【量】），免運門檻依小計變，算全部會顯示錯的運費。
- 選項：(A) 請求帶選取（建議，無新狀態）；(B) 購物車存 `selected` 欄（新欄，必要條件：選取要跨裝置保存——目前沒有這需求）；(C) 不預覽，交 B8 結帳預覽。C 違反主計畫 B6 段已決範圍（Will 2026-11-24）。
- 能推翻的事實：B8 的結帳預覽本來就要回運費且購物車頁直接用它 → 改 C，B6 少一塊。
- cart 不存運費、不存配送方式【讀】主計畫第 409 行。

## D11 `website/lib/cart/resolve.ts` 由誰改

**建議：B6 刪除它，B4-6b1 不碰。** 它的作用是「商品卡沒有 SKU 時抓商品詳情、取第一個 SKU、用 client 算的特價」加入購物車【量，讀碼】——這是 client 猜規格與價格，根因修法是：加入購物車一律帶 `sku_id`，單一規格商品由 catalog 的卡片資料直接提供 SKU、多規格開規格選擇。多規格時的行為若改變（例如開選擇器）是 UI 流程改動，要 Will 同意。重工：B4-6b1 改它就是白改 124 行（SELF-IMPOSED）。
- 失敗條件：catalog 的商品卡片契約沒有預設 SKU ID → B6 要先在 catalog 契約加欄位（擴大 B6 範圍到 `api/` catalog，B6-1 要含它）。

## D12 需要決策的缺陷處置

| 缺陷 | 建議處置 | 依據 |
|---|---|---|
| CD1、CD2、CD20 | 消失（D6 無快取） | — |
| CD3、CD4、CD5、CD6、CD16、CD17 | 消失（D2 無鎖、同 tx 刪；D5 單一總數定義）；B6 寫 integration：rollback 後列還在 | — |
| CD7 | 消失（每個帳號都是買家） | API 規範第二節 |
| CD8、CD14、CD22 | 接受（舊路徑退場） | — |
| CD9 | 即時價（D3） | — |
| CD10、CD11、CD13 | 庫存即時檢查、列數上限、單列上限（D4） | — |
| CD12、CD21 | 新契約用 enum、無溫層 | — |
| CD15、CD18、CD23 | 消失（D1 無訪客車與 merge） | — |
| CD19 | 專用原因 `CANNOT_BUY_OWN_PRODUCT`（D4） | — |
| CD24 | 修計畫文字（D9） | — |

CodeMeta：`CartItemStatus`、錯誤碼 6001–6010 隨 B6 退場；`CartItemUnavailableReason` 仍被 Java order 的 4001 使用【量】（`code_meta.go:258`），凍結保留到 B8。

---

## 3. 決策依賴順序

1. **可以現在一起決定**（互不依賴）：第 0 節（不做轉接層、D59 改判、B6/B8 不合併）、D1（只有會員車）、D2（無鎖，扣住歸 B8）、D3（即時讀）、D6、D7、D8、D11。
2. 依賴 D1–D3：D4（上限、原因、規則放 catalog）、D5（契約）。
3. 依賴 D5：D10（運費預覽的請求欄位）、D12 的契約相關處置。
4. 需要 Will 的 UI 同意：D11 的多規格加入行為；D1 若要訪客車。

## 4. 建議步驟拆分

| 步驟 | 範圍（模組／目錄） | 驗收 | 被擋於 |
|---|---|---|---|
| B6-1 契約 | `api/`（cart proto、`ErrorReason` 新值；若 D11 需要，catalog 卡片加預設 SKU）、`packages/hawkr-api-ts` 生成、`ui-text` 目錄的原因文字 | buf lint／breaking、生成 drift | 第 0 節、D1–D5、D10、D11 |
| B6-2 catalog 匯出可購買性 | `internal/modules/catalog`（單一規則匯出，ordering 之後共用） | integration：停權店、措施、刪除 SKU、缺貨四種原因 | D4 |
| B6-3 cart 模組 | `internal/modules/cart`（schema、服務、`OnBuyerDeleted`、給 B8 的兩支 in-process 函式）、`internal/httpapi` 掛載、`CARRYOVER.md` | integration：上限、庫存、自購、刪帳、同 tx rollback；mutation 清單 | B6-1、B6-2 |
| B6-4 website 改接 | `website/lib/cart/*`（刪 `resolve.ts`）、`lib/hooks/useCart.ts`、`AddToCartButton.tsx`、`ProductPurchaseBox.tsx`、`CartClient.tsx` 的錯誤文案改 ui-text | lint、typecheck、unit；e2e 交 CI | B6-3；D11 的 UI 同意 |
| B6-5 刪舊路徑 | Java cart-service、gateway cart 路由與 OpenAPI 5 條、compose／`dev.sh`／`init-databases.sh`／`pom.xml`、MQ topology 的 cart queue、`catalogserver` 的 `GetProductSimple`／`BatchGetSkuCartInfo`、CodeMeta `CartItemStatus` 與 6001–6010、`mutation/b1-4-5.json` 錨點、主計畫第 410 行 | 各 workflow 全綠；`rg` 舊符號為 0 | B6-4 |

B6-5 的注意點：Java order-service 編譯依賴 `cart.proto` 的生成碼與 `CartGrpcClient`。不改 Java order：`cart.proto` 與 Java 生成碼保留到 B8 刪 Java order 時一起刪（觸發：B8），執行期呼叫失敗屬第 0 節已接受的狀態。替代是刪 Java order 的 cart client（改 9 處後 B8 整個刪），白工，不建議。

## 未驗證項

- website 舊建單路徑 `POST /orders` 是否仍送 `checkoutId`【推】。
- catalog 的 `GetSkuSnapshots` 是否回傳已刪除 SKU、`Active` 是否已含停權與措施【推，`SkuSnapshot.Deleted`／`Active` 欄存在是【量】】。
- `@hawkr/api` 的 `connect/retry` 是否只重試冪等方法【推】。
- commercetools `ReserveOnOrder` 細節、Saleor 預留設定名稱未從官方參考頁直接讀到（Saleor 是搜尋摘要）。
- `sellerrelay` 是否還有 cart 以外的消費者【推】。
