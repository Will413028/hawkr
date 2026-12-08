# cart 模組的沿用盤點

## 沿用盤點

cart-service 的每個機制，搬進來時都重新判斷過（遷移計畫「模組完成的定義」）。逐項的舊行為與去向在 `backend/docs/plans/2026-12-08-b6-cart/interface-inventory.md`，決定見 B6 計畫 D0–D12。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| TSID 主鍵 `cart_items.id` | 列要有獨立身分（鎖定、結帳 ID 指向單列） | 不成立：沒有鎖定與結帳 ID（D2），一位買家一個規格只會有一列 | 自然鍵 `(cart, variant)`（Shopify、commercetools 同一 variant 合併成一列） | 改主鍵 `(buyer_id, sku_id)` |
| 訪客列 `guest_id` 與 `chk_owner_xor`、合併 | website 允許未登入加入購物車 | 不成立：加入購物車要先登入（D1，CD15） | 有訪客車才需要 | 刪除 |
| 加入時的價格、名稱、規格、圖片快照 | 購物車要顯示加入當下的價格 | 不成立：D3 即時讀 catalog | 讀取時取目前價格（Shopify、commercetools 的 cart 讀取重算） | 刪除 |
| `max_limit_snapshot` 限購 | catalog 有每人限購 | 不成立：`MaxLimit` 等於庫存，沒有獨立限購 | 寫入時檢查即時庫存 | 改成寫入時呼叫 `SkuSnapshot.Purchase` |
| `status`／`checkout_id`／`lock_expire_time` 鎖定 | 結帳期間凍結購物車 | 不成立：扣住歸 ordering 同一個 transaction（D2） | 結帳時扣庫存、建單，購物車不鎖 | 刪除（CD3–CD6、CD16、CD17 一併消失） |
| `store_id` 欄 | 讀購物車時要分店家 | 不成立：店家由 catalog 即時給 | 不存衍生資料 | 刪除 |
| `updated_at` 觸發函式 | 多個寫入路徑要一致更新時間 | 不成立：寫入只有本模組兩支 query，都帶 `@now` | 應用端寫時間，測試注入 clock | 改成 query 參數 |
| 自買防護（Seller／Buyer `ResolvePrincipals` 比對） | 不能買自己店的商品 | 成立 | 加入時比對商品店家與呼叫者的店家 | 改成 seller `StoreIDsByAccount` 包含商品店家就拒絕；訪客例外不存在 |
| 數量 `<=0`、`0` 代表刪除 | 舊 API 一支方法兼刪除 | 不成立：刪除有自己的方法（D5） | Shopify `cartLinesRemove` 獨立 | 數量 1–99，0 是 invalid_argument |
| 無列數上限 | — | 有風險：超過 catalog 批次 200 時整車讀不到（CD11） | 上限設在讀取的批次上限以內 | 100 列，advisory lock 保證並發不超過 |
| 讀取時 catalog 失敗降級成 `LOOKUP_FAILED` | 讀取要盡量顯示 | 不成立：單體內同一個 DB，失敗代表系統錯誤（D4） | 整個請求失敗 | 刪除，讀取失敗整個請求失敗 |

## 傳輸層的沿用盤點

舊 gateway 的 cart handler 與 gRPC 的機制。新的對外 API（`CartAppService`）在 B6-3b 照〈API 設計規範（Connect）〉。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| metadata 的 `account_id` 直接當 `buyer_id` | account 與 buyer 同值 | 不成立：業務鍵是 `buyer_id`，與 `account_id` 不可互換 | 入口解析 principal 再查業務鍵 | handler 以 buyer `CurrentBuyerID` 解析（B6-3b） |
| 回應 `code` 欄、gRPC status OK 的業務錯誤 | 公司時期 REST／gRPC 慣例 | 不成立 | Connect 錯誤碼＋`ErrorInfo` reason | `apperr` 與 `ErrorReason`（B6-1） |
| Redis 購物車與店家 meta 快取、`seller.profile.changed` 清快取 | 跨服務 RPC 太慢 | 不成立：in-process 讀同一個 Postgres（D6、D8） | 先量再快取 | 刪除 |
| 下游 RPC 逾時與重試（10s、2s×2） | 跨網路呼叫 | 不成立：in-process | 請求的 deadline 往下傳 | 刪除 |
| 數字欄位用字串 | 舊 REST 慣例 | 不成立 | proto3 JSON：`int32` 數字、`int64` 字串 | 照 Connect 規範 |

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

- 資料沒有搬移（系統從未上線），schema 是新的 baseline：一張 `cart.cart_lines`。
- 沒有訪客車、合併、鎖定、快照、快取、排程與 MQ 消費者。
- 加入是加總、單列上限 99；購物車上限 100 列；超過庫存拒絕並帶可買數量（舊行為是限購拒絕但可整數溢位繞過，CD13）。
- 讀取時查不到的規格顯示為不能買，不是 `LOOKUP_FAILED`；catalog 讀取失敗整個請求失敗。
- 不帶配送溫層（D9）。
