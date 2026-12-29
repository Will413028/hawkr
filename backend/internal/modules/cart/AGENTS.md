# cart 模組

## 職責

登入買家的購物車：記錄買家要買哪些規格（SKU）、各幾件。價格、名稱、店家、庫存與能不能買每次讀取時向 catalog 即時查，不存快照、不鎖定。行為規格的唯一來源是 `backend/docs/modules/cart.md`。

## 擁有的資料

schema `cart`（`db/schema.sql`）：`carts`（一位買家一列，最後修改時間與買家鎖）、`cart_lines`（主鍵 `(buyer_id, sku_id)`，數量 1–99，FK 到 `carts` 並 cascade 刪除）、`cart_shipping_selections`（主鍵 `(buyer_id, store_id)`，買家每店選的寄送選項，`option_id` 空代表合成選項，FK 到 `carts` 並 cascade 刪除）。讀取模型：無。

## 發布的讀取介面

無。

## 模組內部結構

- 根套件只保留 `Module`、`New`、轉呼叫方法、對外型別別名與常數。
- `internal/line` 是唯一的子領域（購物車的列與讀取組裝）；`internal/model` 放對外型別；`internal/text` 是伺服器句子；`internal/store` 是 sqlc 的查詢套件。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 不變量

- 能不能買只有 catalog 一份定義：寫入用 `SkuSnapshot.Purchase`，模組不自己判斷可見性或庫存（`cart.md` §3）。
- 每位買家最多 `MaxLines`（100）列，不超過 catalog 批次上限 `MaxBatchIDs`；每條寫入在碰任何列之前先鎖該買家在 `carts` 的那一列（`TestConcurrentAddsOfDifferentSkusStayWithinTheLineLimit`、`TestEveryWritePathWaitsForTheBuyerLock`，`cart.md` §2）。買家列不上鎖（`RequireNotClosed`），晚寫入的購物車由 `cart.purge_sweep` 清（`TestACartWriteCommittedAfterTheBuyerClosedIsPurgedByTheSweep`）。
- 單列數量 1–`MaxLineQuantity`（99）：Go 常數檢查加 DB `cart_lines_quantity_check`（`TestAddItemSumsQuantityAndCapsALineAt99`）。
- 不存價格、名稱、店家、狀態或運費；只存買家對每店寄送選項的選擇，選擇失效時預覽退回最便宜（`cart.md` §4、§6）。
- 整台購物車 `ExpireAfter`（90 天）未修改就由每日 River job `cart.expire` 整台刪除，帳號被保留者除外；改數量、移除與扣件數也算修改；正在被寫入的購物車跳過（`TestExpireDeletesWholeCartsUntouchedForNinetyDaysOnly`、`TestExpireSkipsACartBeingChangedAndKeepsItOnceTheChangeCommits`、`TestRemovalsCountAsChangesForExpiry`、`TestQuantityChangesCountAsChangesForExpiry`、`TestAnEmptiedCartIsKeptUntilItExpires`，`cart.md` §2）。
- 停用的買家不能寫購物車（`TestAClosedBuyerCannotWriteTheCart`）；資料到 `BuyerErasable` 才清，帳號被保留就留到解除（`TestErasableBuyersCartIsQueuedThenClearedOnlyWhenNotHeld`）。
- catalog 只軟刪規格：已刪的規格留在原店家的組、算不能買；快照查不到規格是參照完整性被破壞，回內部錯誤（arch `TestCatalogNeverHardDeletesProductsOrSkus`，`cart.md` §4）。
- 已買的件數只在呼叫方（ordering）的 transaction 內扣除：`RemovePurchased` 不在 transaction 內就拒絕，扣件數而不刪整列；cart 不匯出給 ordering 的讀取（`TestRemovePurchasedSubtractsTheBoughtQuantityOnlyInTheCallersTransaction`，`cart.md` §5）。

## 不負責

- 扣庫存、建單、結帳前的價格與運費確定：`ordering`。
- 店家卡片、圖片網址與原因句子的對外組裝：httpapi 的 cart handler（B6-3b）。
- 訪客購物車與合併：不存在（ADR `docs/adr/2026-12-08-cart-b6-design.md` D1）。

## 決策紀錄

從 cart-service 沿用的每個機制、當時的決定與理由，以及與 cart-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。ADR：`docs/adr/2026-12-08-cart-b6-design.md`。
