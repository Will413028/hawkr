# B6 cart 既有缺陷（疑似）

快照：dev `4c305cc88`。縮寫同 interface-inventory.md。證據都是讀碼推論（未跑實驗），除非另註。

| ID | 缺陷 | 證據 | 建議處置 |
|---|---|---|---|
| CD1 | **鎖過期解鎖後購物車快取不失效**：CheckoutLock 刪會員快取 → 之後 GetCart 只把 NORMAL 列回填（不含鎖定列）→ 排程每分鐘把過期鎖改回 NORMAL 但不刪 Redis → 這些品項在快取 TTL（7 天）內從購物車消失，直到下一次寫入。GuestCartCleanupJob 同樣不刪快取，被刪的訪客列仍顯示，改數量回 6001 | `CS/scheduler/UnlockExpiredItemsJob.java:27`；`CartItemRepository.java:272`；`CartService.java:202-207,425`；`CacheKeyConstants.java:12`；`GuestCartCleanupJob.java:33` | 修＋回歸測試（建議新模組不用 Redis 快取，直接讀 DB；理由與條件由規劃者定） |
| CD2 | **GetCart 快取回填競態**：讀 DB → 另一請求寫入並 DEL → 本請求把舊資料 putAll，舊快取存活 7 天 | `CartService.java:203-207`；`CartCacheService.java:50-77` | 同 CD1（拿掉快取即消失） |
| CD3 | **CheckoutLock 部分成功不回滾**：單句 UPDATE 在 autocommit 下執行，列數不符只丟 6005，已鎖的列留在 LOCKED（2 分鐘）；order 端 `lockResult != 0` 時 `cartLocked` 仍是 false，不補償解鎖 | `CartService.java:416-423`（類別無 `@Transactional`）；`OrderService.java:147-150,791-795` | 修＋回歸測試（同 transaction，列數不符 rollback） |
| CD4 | **鎖 TTL 2 分鐘後 RemoveItemsByCheckoutId 什麼都刪不到**：解鎖排程清掉 `checkout_id`，之後的 remove（含重試 worker）以 checkout_id 比對 → 0 列、回成功 → 已購買品項回到購物車 | `CartService.java:38`；`CartItemRepository.java:218-232,272`；`CartCleanupRetryWorker.java:56` | 需要決策（鎖改綁訂單生命週期，或建單與清車同 transaction——新單體 ordering→cart in-process 可做到） |
| CD5 | **清車重試 worker 永遠標成功**：`CartGrpcClient.removeItemsByCheckoutId` 吞所有例外、不看 code，worker 的 catch 永遠進不去 → 第一次就 `markDone` | `order/grpc/client/CartGrpcClient.java:59-70`；`order/worker/CartCleanupRetryWorker.java:55-60` | 屬 order 端；B6 以 in-process 同 transaction 取代時一併消失，記錄即可（或 B8 修） |
| CD6 | **MergeCart 會改到結帳中的鎖定列**：會員同 SKU 列不分狀態，LOCKED 列也被 `updateById` 加量，結帳中的數量被改；且 `updateById` 寫回整個 entity | `CartService.java:338-347`；對照 AddItem upsert 的 `WHERE status='0'`（`CartItemRepository.java:35`） | 修＋回歸測試（鎖定列跳過或拒絕） |
| CD7 | **buyer_id 退回 raw account_id**：純賣家帳號以 account_id 當 buyer_id 讀寫 `cart_items`，與真正 buyer_id 同數值空間可能撞號（讀到別人的車）；且 AddItem 會員分支 Buyer `ResolvePrincipals(account_id)` 解不出 → 一律 6002，所以這條 fallback 實際只讓 GetCart/SetItemQuantity 可用 | `backend/gateway/internal/handler/cart.go:84-97`；`V3__cart_account_id_to_buyer_id.sql:6-10`；`CartService.java:126-137` | 需要決策（建議：無 buyer profile → 不給購物車，業務表只放 buyer_id，符合 backend AGENTS.md「身分」規則） |
| CD8 | **V4 `DELETE FROM cart_items`** 清空所有購物車（含 LOCKED 結帳中的列）來換 UUID 欄位 | `V4__cart_product_and_sku_id_to_uuid.sql:1` | 接受（未上線、資料不搬；B6 新 schema 從零開始） |
| CD9 | **價格快照當顯示價與估算總額**：`price`、`estimated_total_amount` 用加入時 `added_unit_price`，即時價 `SkuCartInfo.price` 有拿到卻不用；商品降價/漲價後購物車顯示舊價，結帳由 order 重算 → 兩邊數字不一致 | `CartService.java:282`；`CartGrpcService.java:114-115`；`product.proto:783`；`replicas.csv:25` | 需要決策（業界多顯示即時價並標示變動） |
| CD10 | **max_limit 是加入時庫存快照**：`MaxLimit = StockQty`；SetItemQuantity 只比對快照，不重查 → 補貨後無法加量、缺貨時可加到舊庫存。庫存 0 時 AddItem 回 6010「上限 0 件」而不是缺貨 | `catalogserver/server.go:203`；`CartService.java:118,154,380`；`product.proto:759` | 需要決策（限購與庫存應是兩個概念；新設計是否有獨立限購欄位） |
| CD11 | **購物車品項無上限，但 BatchGetSkuCartInfo 上限 200**：超過 200 個 SKU 時 catalogserver 回 code 錯、map 空，Java 不看 code → 全部 LOOKUP_FAILED、估算 0 | `catalogserver/server.go:30,219-221`；`ProductGrpcClient.java:55-58` | 修＋回歸測試（定購物車品項上限並在 AddItem 檢查） |
| CD12 | **`status` 線上格式與 proto 註解不符**：送 DB value `"0"`/`"1"`，proto 寫 `"NORMAL"`/`"LOCKED"` | `CartGrpcService.java:116`；`cart.proto:75`；`CartItemStatus.java:8-9` | 新契約改 proto enum；記錄即可 |
| CD13 | **AddItem 限購是拒絕不是截斷**，proto 說「限購截斷時 message 提示」；另 `max_limit` 缺值時用 `Integer.MAX_VALUE`，`currentQty + quantity` 可整數溢位繞過檢查 | `CartService.java:118,154`；`cart.proto:43` | 修（以 int64 或先檢 quantity 上限）＋測試；文案契約依新 proto |
| CD14 | **MergeCart/CheckoutLock/Unlock 依賴 account type，gateway 不送**：只在 `SKIP_ACCOUNT_TYPE_CHECK=true`（compose 預設）或內部呼叫下通過；正式環境關掉 skip 時 gateway 的 merge 全部 UNAUTHENTICATED | `CartGrpcService.java:158,217,248`；`gateway/internal/grpc/cart_client.go:44-48,90-94`；`metadata_interceptor.go:24-32`；`docker-compose-local.yml:423` | 接受（舊路徑退場；新模組用 session 身分） |
| CD15 | **訪客身分可猜測、無綁定**：`guest_id` 由 client 任意給、不驗格式；知道他人 guest_id 即可讀改其購物車；超過 64 字元 → DB 錯誤變 INTERNAL。website 目前完全不使用訪客車與 merge | `CartGrpcService.java:310-321`；`V1:12`；client-inventory §4 | 需要決策（保留訪客車就由伺服器發 opaque cookie；或移除訪客車、merge、清理排程） |
| CD16 | **鎖過期到排程解鎖之間（最長 1 分鐘）品項從購物車消失**：GetCart NORMAL 查詢不含 status='1'，LOCKED 查詢要求 `lock_expire_time > NOW()` | `CartItemRepository.java:77-83,101` | 修＋測試（以時間判斷狀態，不靠排程） |
| CD17 | **`total_items` 定義不一**：AddItem/SetItemQuantity 用 `COUNT(*)`（含過期鎖列），GetCart 用 NORMAL＋未過期 LOCKED | `CartService.java:194,285,487-491` | 修（單一定義） |
| CD18 | **訪客清理看 `updated_at`**：只看最後修改，瀏覽不續期；不看 status，LOCKED 訪客列也刪 | `GuestCartCleanupJob.java:32-33`；`CartItemRepository.java:276` | 隨 CD15 決策 |
| CD19 | **自買防護只在會員路徑**：訪客可加入任何商品，merge 時才靜默刪；fail-closed 用 6002「商品不存在或已下架」，誤導使用者 | `CartService.java:126-141,77-84` | 需要決策（錯誤原因改專用 reason） |
| CD20 | **賣家 meta 缺 store_code 時每次 GetCart 都打 Seller RPC**（不寫快取，2s×2） | `CartCacheService.java:107-111,129-133`；`SellerGrpcClient.java:25-26` | 接受（新模組 in-process 讀 seller，問題消失） |
| CD21 | **delivery_temps 永遠空**：catalogserver 不填，cart 照轉；website 也不讀 | `catalogserver/server.go:226-231`；`website/lib/cart/types.ts:1-18` | 刪欄位（B6 拿掉溫層，計畫 `2026-09-24-go-modular-monolith.md:389,410`） |
| CD22 | **order 端死碼** `unlockCartForOrder`、`removeCartItemsForOrder` 無呼叫者 | `OrderService.java:680-700` | 接受（隨 Java order 退場） |
| CD23 | **merge 鎖在 transaction 外且 Redis 故障時放行**：同一 guest 平行 merge 到兩個 buyer（不同 key）可以同時轉移；`transferOwnerToMember` 不檢查 guest_id 仍為原值 | `CartService.java:292-299,341`；`CartItemRepository.java:242-243`；`CacheKeyConstants.java:31-33` | 修＋測試（`SELECT ... FOR UPDATE` 訪客列或條件更新） |
| CD24 | **計畫文字過期**：`2026-09-24-go-modular-monolith.md:410` 說 `features/cart/cartUiStore.ts` 帶溫層，現況無 | `rg -n -i 'deliveryTemp' website/features/cart/cartUiStore.ts` 無命中 | 規劃時修正計畫 |
