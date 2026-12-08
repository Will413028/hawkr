# cart 模組行為規格

本文是單體 `cart` 模組行為的唯一來源。設計決定見 ADR `docs/adr/2026-12-08-cart-b6-design.md` 與計畫 `backend/docs/plans/2026-12-08-b6-cart.md`（D0–D12）。

## 1. 範圍與公開介面

- 只有登入買家有購物車，一位買家一台。模組以 `buyer_id` 識別擁有者；需要判斷「自己店的商品」的寫入另帶 `account_id`（`Owner`）。
- 讀寫：`Cart(buyerID, selected)`、`AddItem(owner, sku, qty)`、`SetItemQuantity(owner, sku, qty)`、`RemoveItems(buyerID, skus)`；寫入方法回傳寫入後的購物車（勾選為空）。
- 給 ordering：只有 `RemovePurchased(buyerID, [(sku, 件數)])`。訂單依結帳請求的確認內容建立，不讀購物車（ADR 2026-12-09 修訂）。
- 事件：訂閱 `buyer.BuyerDeleted`（`cart.buyer_deleted`），在發布者的 transaction 內刪該買家所有列。模組不發布事件。
- 依賴：catalog（`SkuCartInfo`）、seller（`StoreIDsByAccount`、`ShippingFee` 與純函式 `QuoteShippingFee`）、buyer（事件型別）。

## 2. 列與上限

- 一列是 `(buyer_id, sku_id)`，數量 1–99（`MaxLineQuantity`，DB CHECK 同值）。
- 每位買家最多 100 列（`MaxLines`）。上限 ≤ catalog `MaxBatchIDs`（200），讀取時一次批次查得完。
- `AddItem` 是加總：已在購物車就把數量加上去，不是冪等。加總超過 99 回 failed_precondition（不帶 reason）。購物車已有 100 列而且是新的規格回 failed_precondition 與 `CART_LINE_LIMIT_REACHED`；已有的規格加量不受列數限制。
- 並發：每條寫入（加入、改數量、移除、ordering 扣件數、刪買家）都在 transaction 內先 `pg_advisory_xact_lock(hashtextextended('cart.lines:' || buyer_id, 0))`，再讀寫。同一位買家的寫入因此序列化：列數與加總正確，加入也不會把剛被改數量或刪掉的列以舊值寫回。
- `SetItemQuantity` 是絕對值、冪等；列不存在回 not_found（拿鎖後最先檢查，早於 catalog 與自己店的檢查）；不受列數上限影響。數量不在 1–99 回 invalid_argument（0 不代表刪除）。
- `RemoveItems` 收 1–100 個規格（重複的視為一個），不在購物車裡的忽略。

## 3. 能不能買

- 寫入時（加入以加總後的數量、改數量以新數量）呼叫 catalog 的 `SkuSnapshot.Purchase`，規則只在 catalog：
  - 規格不存在（快照沒有這個 SKU）：加入回 not_found；改數量回 failed_precondition 與 `PRODUCT_NOT_PURCHASABLE`。
  - 買家看不到或不能買：failed_precondition 與 `PRODUCT_NOT_PURCHASABLE`。
  - 庫存 0：failed_precondition 與 `INSUFFICIENT_STOCK`，metadata `availableQuantity` = `0`。
  - 庫存不足：同上，`availableQuantity` 是現有庫存，也就是這一列最多能放的件數（加入時已在購物車的數量也算在內，句子寫「只剩 N 件」）。
- 自己店的商品：商品店家在呼叫者帳號的店家清單裡，回 failed_precondition 與伺服器的句子，不帶 reason。seller 讀取失敗時整個請求失敗（不放行）。
- 錯誤的句子在 `internal/text`（zh-TW、en）。

## 4. 讀取組裝

- 每次讀取都從 `cart_lines` 讀列、一次批次向 catalog 讀快照；catalog 讀取失敗整個請求失敗（D4）。不存價格、名稱、店家或運費。
- 每列附快照（查不到時沒有）與 `Purchase`（以列的數量判斷）。查不到的規格算不能買。
- 依店家分組：組內依加入時間由舊到新；組的順序依組內最早加入的列。查不到的規格沒有店家，歸在店家 ID 0 的一組。
- `TotalQuantity` 是所有列的數量總和。
- 勾選：呼叫方給的 SKU 清單（最多 100 個，不在購物車裡的忽略、重複的視為一個）。每組的 `SelectedSubtotal` 是勾選而且能買的列的售價乘數量。組內有勾選能買的列時才算運費預覽：店家沒設定運費是「未設定」（不是 0），有設定時用 seller `QuoteShippingFee` 依小計算（達免運門檻是 0）。

## 5. 給 ordering 的移除

- `RemovePurchased` 不開自己的 transaction；context 裡沒有 transaction 就回錯，件數小於 1 也回錯。同一個規格出現多次時件數相加。
- 在呼叫方的 transaction 內先拿買家鎖，再對每個規格扣掉買走的件數：剩下的件數小於等於 0 就刪列，否則留下差額；不在購物車的規格略過。買家在結帳時另外加的件數因此保留。
- ordering 在扣完 catalog 庫存之後呼叫（`lockorder`：catalog 在 cart 之前）；鎖持有到 ordering commit，transaction 內不呼叫外部服務（單體規則 5），所以時間短。建單失敗回滾時購物車不變。

## 6. 已知限制

- 讀取時運費預覽每個有勾選的店家查一次 seller 設定（最多 100 家）。量到延遲超出預算時改成批次讀。
