# cart 模組的沿用盤點

## 沿用盤點

cart-service 的每個機制，搬進來時都重新判斷過（遷移計畫「模組完成的定義」）。逐項的舊行為與去向在 B6 計畫附件 `interface-inventory.md`（計畫已刪除，取回：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart/interface-inventory.md`），決定見 ADR `docs/adr/2026-12-08-cart-b6-design.md` D0–D20。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| TSID 主鍵 `cart_items.id` | 列要有獨立身分（鎖定、結帳 ID 指向單列） | 不成立：沒有鎖定與結帳 ID（D2），一位買家一個規格只會有一列 | 自然鍵 `(cart, variant)`（Shopify、commercetools 同一 variant 合併成一列） | 改主鍵 `(buyer_id, sku_id)` |
| 訪客列 `guest_id` 與 `chk_owner_xor`、合併 | website 允許未登入加入購物車 | 不成立：加入購物車要先登入（D1，CD15） | 有訪客車才需要 | 刪除 |
| 加入時的價格、名稱、規格、圖片快照 | 購物車要顯示加入當下的價格 | 不成立：D3 即時讀 catalog | 讀取時取目前價格（Shopify、commercetools 的 cart 讀取重算） | 刪除 |
| `max_limit_snapshot` 限購 | catalog 有每人限購 | 不成立：`MaxLimit` 等於庫存，沒有獨立限購 | 寫入時檢查即時庫存 | 改成寫入時呼叫 `SkuSnapshot.Purchase` |
| `status`／`checkout_id`／`lock_expire_time` 鎖定 | 結帳期間凍結購物車 | 不成立：扣住歸 ordering 同一個 transaction（D2） | 結帳時扣庫存、建單，購物車不鎖 | 刪除（CD3–CD6、CD16、CD17 一併消失） |
| `store_id` 欄 | 讀購物車時要分店家 | 不成立：店家由 catalog 即時給 | 不存衍生資料 | 刪除 |
| `updated_at` 觸發函式 | 多個寫入路徑要一致更新時間 | 不成立：整台的修改時間只有本模組的寫入路徑會改，都在寫入的同一個 transaction 內更新（`OpenCart`、`TouchCart`，帶 `@now`） | 應用端寫時間，測試注入 clock | 改成 query 參數；欄位移到 `cart.carts`，是保存期限的依據（下一列）；`cart_lines` 不再有 `updated_at`（D20） |
| 只清訪客車的 `GuestCartCleanupJob`；登入者的列永久保存 | 訪客車會無限增長 | 訪客車不成立（D1）；但登入者也需要保存期限：已下架的規格會長期佔住 100 列上限，個資沒有期限 | commercetools `deleteDaysAfterLastModification` 預設 90 天、Saleor 有使用者的 checkout 90 天、Shopify cart 30 天，都依最後修改時間、整台為單位（2026-12-11 查官方文件） | 每日 River job `cart.expire`：整台 90 天未修改就刪，以 `cart.carts.updated_at` 判斷、`FOR UPDATE SKIP LOCKED` 跳過正在被寫入的購物車（ADR D18、D20，Will 2026-12-11） |
| 自買防護（Seller／Buyer `ResolvePrincipals` 比對） | 不能買自己店的商品 | 成立 | 加入時比對商品店家與呼叫者的店家 | 改成 seller `StoreIDsByAccount` 包含商品店家就拒絕；訪客例外不存在 |
| 數量 `<=0`、`0` 代表刪除 | 舊 API 一支方法兼刪除 | 不成立：刪除有自己的方法（D5） | Shopify `cartLinesRemove` 獨立 | 數量 1–99，0 是 invalid_argument |
| 無列數上限 | — | 有風險：超過 catalog 批次 200 時整車讀不到（CD11） | 上限設在讀取的批次上限以內 | 100 列，寫入先鎖 `cart.carts` 該買家那一列，並發不超過（D20） |
| 沒有購物車主表：買家鎖用 `pg_advisory_xact_lock`、整台修改時間以改寫每一列的 `updated_at` 模擬（B6-2、B6-6a 新增，非沿用） | 「一張 `cart_lines`」（D1） | 不成立：系統未上線、schema 可改；模擬讓 `updated_at` 兼單列與整台兩種意思、過期要 `GROUP BY` 全表並另加索引 | commercetools `Cart`、Saleor `Checkout`、Shopify `Cart`、Medusa `cart` 都是一台一筆紀錄、修改時間掛在上面，列在底下 | 新增 `cart.carts`（主鍵 `buyer_id`），鎖、修改時間與期限都掛在它；`cart_lines` FK cascade（ADR D20，Will 2026-12-11） |
| 讀取時查不到的規格歸到店家 ID 0 的組（B6-3a 新增，非沿用） | 讓查不到與已刪的規格沿用依店家分組 | 不成立：catalog 只軟刪，快照會帶已刪規格的店家；查不到只在資料不一致時發生 | 擁有資料的一方不硬刪，或硬刪時發事件讓參照方同 transaction 清掉（repo 的 `BuyerDeleted` 模式） | 已刪的規格留在原店家的組；查不到回內部錯誤；arch 測試禁止硬刪 catalog 商品與規格（ADR D19，Will 2026-12-11） |
| 讀取時 catalog 失敗降級成 `LOOKUP_FAILED` | 讀取要盡量顯示 | 不成立：單體內同一個 DB，失敗代表系統錯誤（D4） | 整個請求失敗 | 刪除，讀取失敗整個請求失敗 |
| 運費預覽用寫死的台灣占位地址試算（2b5c 之前，不帶目的地） | 運費依目的地區域不同，預覽要有目的地 | 不成立：運費區域由賣家自訂（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S1），占位地址會讓離島、海外買家看到錯的數字 | 購物車以買家已存的預設地址預估運費，沒有地址就要求輸入（Shopify 的購物車運費預估需要地址，推測，依記憶） | **2b5c**：預覽以 buyer 的預設地址（`DefaultAddress`，每次讀取查一次）報價；沒有預設地址回 `address_required`，目的地沒有任何區域寄送回 `not_served`，店家沒有設定回 `not_configured`，其餘是金額或免運 |
| 運費預覽只回一個金額（2b5c） | 一店一個運費，買家沒有選擇 | 不成立：賣家可提供多個寄送選項（ADR `2026-12-20-shipping-profiles-seller-zones-money-consolidated` S10），買家在每個出貨群組選一次 | Shopify `CartDeliveryGroup`／`CartDeliveryOption`：選擇存在購物車，以不透明 handle 識別 | **2b5d**：`cart.cart_shipping_selections(buyer_id, store_id, option_id)`（`option_id` 空代表合成選項 `combined`），`SetShippingSelection` RPC；預覽回各選項、目前選擇與 `selection_changed`，選擇失效時退回最便宜、不改寫已存的選擇；不存價格，所以選擇撐得過重新報價（`TestShippingSelectionFallsBackToTheCheapestAndFlagsItWhenTheOptionDisappears`） |
| 依法保留的帳號查詢同時注入買家與店家（`accountParties`） | 保留規則要把宣告的對象換成帳號 | 不成立：cart 只宣告買家 | 只注入用得到的依賴 | `Deps.BuyerAccounts` 接 `buyer.AccountLookup`；規則宣告了沒接的對象時 `Split` 回錯誤 |

## 傳輸層的沿用盤點

舊 gateway 的 cart handler 與 gRPC 的機制。新的對外 API（`CartAppService`）在 B6-3b 照〈API 設計規範（Connect）〉。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| metadata 的 `account_id` 直接當 `buyer_id` | account 與 buyer 同值 | 不成立：業務鍵是 `buyer_id`，與 `account_id` 不可互換 | 入口解析 principal 再查業務鍵 | handler 以 buyer `CurrentBuyerID` 解析（B6-3b） |
| 回應 `code` 欄、gRPC status OK 的業務錯誤 | 公司時期 REST／gRPC 慣例 | 不成立 | Connect 錯誤碼＋`ErrorInfo` reason | `apperr` 與 `ErrorReason`（B6-1） |
| Redis 購物車與店家 meta 快取、`seller.profile.changed` 清快取 | 跨服務 RPC 太慢 | 不成立：in-process 讀同一個 Postgres（D6、D8） | 先量再快取 | 刪除 |
| 下游 RPC 逾時與重試（10s、2s×2） | 跨網路呼叫 | 不成立：in-process | 請求的 deadline 往下傳 | 刪除 |
| 數字欄位用字串 | 舊 REST 慣例 | 不成立 | proto3 JSON：`int32` 數字、`int64` 字串 | 照 Connect 規範 |

## CodeMeta 值域與錯誤碼的去向

依 ADR `docs/adr/2026-09-25-codemeta-retirement.md`。來源：舊 `GrpcResponseCode.java`（快照 `4c305cc88`）與 `interface-inventory.md` §1、§2。

| 舊值 | 去向 |
|---|---|
| `CartItemStatus`（NORMAL、LOCKED） | 刪除：沒有鎖定（D2），表沒有狀態欄 |
| `CartItemUnavailableReason`（含 `LOOKUP_FAILED`） | proto enum `CartLineUnavailableReason`（NOT_PURCHASABLE、OUT_OF_STOCK、INSUFFICIENT_STOCK）；`LOOKUP_FAILED` 刪除（D4）。CodeMeta 那段已在 B8 步驟 9 刪除 |
| 503 `SERVICE_UNAVAILABLE` | 刪除：in-process，catalog 讀取失敗是內部錯誤 |
| 6001 `CART_ITEM_NOT_FOUND` | not_found 與模組句子，不帶 reason |
| 6002 `INVALID_SKU` | 加入時查不到規格：not_found 與模組句子；不能買：failed_precondition 與 `PRODUCT_NOT_PURCHASABLE` |
| 6003 `CART_ITEM_LOCKED` | 刪除：沒有鎖定（D2） |
| 6005 `CHECKOUT_LOCK_FAILED` | 刪除：沒有鎖定（D2） |
| 6006 `CART_SELF_ITEM_NOT_ALLOWED` | failed_precondition 與模組句子，不帶 reason（B6-1） |
| 6007 `CART_PRODUCT_DATA_INVALID` | 刪除：沒有快照要驗格式 |
| 6008 `CART_SKU_IDS_REQUIRED`、6009 `CART_SKU_IDS_DUPLICATED` | invalid_argument（`sku_ids` 欄位）；重複視為一個，不再是錯誤 |
| 6010 `CART_QUANTITY_EXCEEDS_MAX_LIMIT` | 超過庫存：failed_precondition 與 `INSUFFICIENT_STOCK`（metadata `availableQuantity`）；單列超過 99：failed_precondition 與模組句子 |
| — （新增） | `CART_LINE_LIMIT_REACHED`（100 列上限，D4） |

## 給 ordering 的介面

`RemovePurchased` 由 `ordering` 結帳在建單的同一個 transaction 扣掉買到的件數（D2 修訂）。

## Java 測試對照

| Java 測試 | 去向 |
|---|---|
| `CartItemRepositoryIT` 訪客自有列刪除（2 支） | 刪除：沒有訪客列（D1） |
| `CartItemRepositoryIT.uuidIdsRoundTripThroughMapper` | 不需要：sqlc 型別由生成保證 |
| `CartItemRepositoryIT.uuidForeachLockUnlockRemove` | 改寫：鎖定不存在；結帳刪列由 `TestRemovePurchasedSubtractsTheBoughtQuantityOnlyInTheCallersTransaction` 守 |
| `CartServiceSelfItemTest` 加入的自買防護（grandfathered／diverged／RPC 失敗 fail-closed，6 支） | 改寫：`TestBuyersCannotAddTheirOwnStoresProducts`；seller 讀取失敗直接回錯（fail-closed） |
| `CartServiceSelfItemTest` merge 系列（9 支） | 刪除：沒有合併（D1） |
| `CartServiceSellerMetaTest`、`CartCacheServiceSellerMetaTest`、`SellerGrpcClientBatchMetaTest` | 刪除：沒有店家 meta 快取與 RPC（D6）；店家卡片在 B6-3b 的 handler 讀 |

## 公司時期未完成項

快照（維護者的公司時期未完成項清單）沒有 B6 cart 的項目。

## 與 cart-service 的差異

- 資料沒有搬移（系統從未上線），schema 是新的 baseline：`cart.carts`（一位買家一列）與 `cart.cart_lines`。
- 沒有訪客車、合併、鎖定、快照、快取與 MQ 消費者；唯一的排程是整台 90 天未修改就刪的 `cart.expire`（D18）。
- 加入是加總、單列上限 99；購物車上限 100 列；超過庫存拒絕並帶可買數量（舊行為是限購拒絕但可整數溢位繞過，CD13）。
- 已軟刪的規格顯示為不能買，留在原店家的組；查不到的規格是參照完整性被破壞，回內部錯誤（D19），不是 `LOOKUP_FAILED`；catalog 讀取失敗整個請求失敗。
- 不帶配送溫層（D9）。
