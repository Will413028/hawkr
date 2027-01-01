# cart 模組行為規格

本文是單體 `cart` 模組行為的唯一來源。設計決定見 ADR `docs/adr/2026-12-08-cart-b6-design.md` （D0–D20；B6 計畫已刪除，取回：`git show 3ff8f4b51:./backend/docs/plans/2026-12-08-b6-cart.md`）。

## 1. 範圍與公開介面

- 只有登入買家有購物車，一位買家一台。模組以 `buyer_id` 識別擁有者；需要判斷「自己店的商品」的寫入另帶 `account_id`（`Owner`）。
- 讀寫：`Cart(buyerID, selected)`、`AddItem(owner, sku, qty)`、`SetItemQuantity(owner, sku, qty)`、`RemoveItems(buyerID, skus)`；寫入方法回傳寫入後的購物車（勾選為空）。
- 給 ordering：只有 `RemovePurchased(buyerID, [(sku, 件數)])`。訂單依結帳請求的確認內容建立，不讀購物車（ADR 2026-12-09 修訂）。
- 事件：訂閱 `buyer.BuyerErasable`（`cart.buyer_erasable`），在發布者的 transaction 內只排 `cart.purge_buyer`。買家停用（刪帳）不動購物車。模組不發布事件。
- 停用：每條寫入在同一個 transaction 先呼叫 `Deps.Buyers.RequireNotClosed`（不上鎖），已關閉的買家回 not_found；讀取由 API 層只接受未關閉的買家。檢查之後、提交之前關閉的買家，那次寫入照樣成立，買家可清除後由 `cart.purge_sweep` 清掉。
- 背景 job：`cart.expire`（每天，見 §2 保存期限）、`cart.purge_buyer`、`cart.purge_sweep`（每 15 分鐘補排可清除而仍有購物車的買家，讀 `buyer.pub_erasable_buyers()`）。清除與到期刪除都先鎖購物車列，再讀依法保留；帳號被保留的買家不刪，之後的排程重試。
- 依賴：catalog（`SkuCartInfo`）、seller（`StoreIDsByAccount`）、shipping（`QuoteStoreShippingFee`）、buyer（事件型別、`DefaultAddress`、依法保留用的 `AccountLookup`；不接店家的帳號查詢）。

## 2. 列與上限

- 一位買家一台購物車：`cart.carts` 一列（`buyer_id`、建立與最後修改時間），購物車的列 `cart.cart_lines` 以 FK 掛在它底下（`ON DELETE CASCADE`）。第一次加入時建立；列被移除光之後主表那一列仍保留，到期才刪。
- 一列是 `(buyer_id, sku_id)`，數量 1–99（`MaxLineQuantity`，DB CHECK 同值）。
- 每位買家最多 100 列（`MaxLines`）。上限 ≤ catalog `MaxBatchIDs`（200），讀取時一次批次查得完。
- `AddItem` 是加總：已在購物車就把數量加上去，不是冪等。加總超過 99 回 failed_precondition（不帶 reason）。購物車已有 100 列而且是新的規格回 failed_precondition 與 `CART_LINE_LIMIT_REACHED`，metadata `max` 是列數上限（`MaxLines`）；已有的規格加量不受列數限制。
- 並發：每條寫入在碰任何列之前先鎖住該買家在 `cart.carts` 的那一列（加入以 upsert 建立或更新它，改數量、移除、ordering 扣件數與清除以 `FOR UPDATE`），再讀寫。同一位買家的寫入因此序列化：列數與加總正確，加入也不會把剛被改數量或刪掉的列以舊值寫回。
- `SetItemQuantity` 是絕對值、冪等；列不存在（含沒有購物車）回 not_found（拿鎖後最先檢查，早於 catalog 與自己店的檢查）；不受列數上限影響。數量不在 1–99 回 invalid_argument（0 不代表刪除）。
- `RemoveItems` 收 1–100 個規格（重複的視為一個），不在購物車裡的忽略。
- 保存期限：整台購物車最後一次修改（加入、改數量、移除、ordering 扣件數，記在 `cart.carts.updated_at`；移除與扣件數真的改到列才算）滿 90 天（`ExpireAfter`）就整台刪除，與 commercetools 的 `deleteDaysAfterLastModification` 預設、Saleor 登入者 checkout 的期限相同（ADR 2026-12-08 D18）。只讀不算修改。`cart.expire` 每天跑一次，每批 500 台以 `FOR UPDATE SKIP LOCKED` 挑出到期的購物車並刪除：正在被寫入的購物車跳過（寫入一定會更新修改時間），挑出時已上鎖確認到期，所以不會刪到並發剛修改的購物車。帳號被保留的買家整台不刪，批次以 `(updated_at, buyer_id)` 游標往後走，不會擋住後面的購物車。

## 3. 能不能買

- 寫入時（加入以加總後的數量、改數量以新數量）呼叫 catalog 的 `SkuSnapshot.Purchase`，規則只在 catalog：
  - 規格不存在（快照沒有這個 SKU）：加入回 not_found（買家送來的 ID）；規格的商品非公開（`SkuSnapshot.Public` 為假：草稿、已刪除、下架措施、重刊扣住、店家不可曝光）而且購物車裡沒有這個規格時，加入回同一個 not_found，早於自己店的檢查，已在購物車裡的照購買規則回應；改數量時購物車已有的列查不到是內部錯誤（§4 參照完整性）。已軟刪的規格算不能買。
  - 買家看不到或不能買：failed_precondition 與 `PRODUCT_NOT_PURCHASABLE`。
  - 庫存 0：failed_precondition 與 `OUT_OF_STOCK`，沒有 metadata。
  - 庫存不足（剩餘大於 0）：failed_precondition 與 `INSUFFICIENT_STOCK`，metadata `availableQuantity` 是現有庫存，也就是這一列最多能放的件數（加入時已在購物車的數量也算在內，句子寫「只剩 N 件」）。
- 自己店的商品：商品店家在呼叫者帳號的店家清單裡，回 failed_precondition 與伺服器的句子，不帶 reason。seller 讀取失敗時整個請求失敗（不放行）。
- 錯誤的句子在 `internal/text`（zh-TW、en）。

## 4. 讀取組裝

- 每次讀取都從 `cart_lines` 讀列、一次批次向 catalog 讀快照；catalog 讀取失敗整個請求失敗（D4）。不存價格、名稱、店家或運費。
- 每列附快照與 `Purchase`（以列的數量判斷）。已軟刪的規格不附快照、算不能買，留在它原本店家的組。
- 參照完整性：catalog 的商品與規格只軟刪（arch `TestCatalogNeverHardDeletesProductsOrSkus` 守），所以購物車裡的每個規格都查得到；查不到代表這條不變條件被破壞，整個讀取回內部錯誤（ADR 2026-12-08 D19）。catalog 之後若要硬刪，由 catalog 發刪除事件、cart 在同一個 transaction 刪列，不在讀取時補救。
- 每列的 `MaxQuantity` 是可購買時 `min(MaxLineQuantity, Purchase.Available)`，不能買、庫存為 0 或規格已軟刪時是 0；只有能以目前數量購買的列才會一併產生 `MaxQuantityMessage`。
- 依店家分組：組內依加入時間由舊到新；組的順序依組內最早加入的列。
- `TotalQuantity` 是所有列的數量總和。
- 勾選：呼叫方給的 SKU 清單（最多 100 個，不在購物車裡的忽略、重複的視為一個）。每組的 `SelectedSubtotal` 是勾選而且能買的列的售價乘數量。組內有勾選能買的列時才算運費預覽，目的地是買家的預設收貨地址（buyer `DefaultAddress`，每次讀取查一次，不論有沒有勾選都查，供 `Cart.ShippingDestination`）。四種結果：沒有預設地址是「需要地址」（不呼叫 shipping）；店家沒有預設運送設定檔是「未設定」（不是 0）；店家的設定檔不寄到預設地址（shipping 回 `DESTINATION_NOT_SERVED`）是「不寄送」，不是 0 也不是錯誤；其餘用 shipping `QuoteStoreShippingFee` 依預設地址與小計取得該店的寄送選項（各選項的金額，達免運門檻是 0），再依買家的選擇決定預覽金額：買家每店選一個寄送方式，存在 `cart_shipping_selections(buyer_id, store_id, option_id)`（`option_id` 空代表合成選項 `combined`；PK `(buyer_id, store_id)`，FK 到 `carts` 並 cascade 刪除，所以買家刪除與購物車過期都一併清掉；選擇本身也算修改，會更新 `carts.updated_at`）。沒有選擇時用最便宜的選項（同價取第一個）；已存的選擇不在這次報價的選項裡（賣家刪了選項、這張單的設定檔不再提供，或合成選項不再成立）時退回現在最便宜的選項並標示 `selection_changed`，不改寫已存的選擇；只有一個選項時照樣回 `options`，由 client 決定不顯示選擇器（`TestShippingSelectionDefaultsToTheCheapestOptionAndIsPersisted`、`TestShippingSelectionFallsBackToTheCheapestAndFlagsItWhenTheOptionDisappears`）。預覽只是提示，購物車不擋勾選，不寄送由結帳擋下（ordering）。`ShippingDestination` 只帶預設地址的 `region_code`、`administrative_area`、`locality`，不帶郵遞區號與街道行，沒有預設地址時是空（`TestCartPreviewQuotesTheDefaultAddress`）。

## 5. 給 ordering 的移除

- `RemovePurchased` 不開自己的 transaction；context 裡沒有 transaction 就回錯，件數小於 1 也回錯。同一個規格出現多次時件數相加。
- 在呼叫方的 transaction 內先鎖購物車主表那一列（沒有購物車就直接返回），再對每個規格扣掉買走的件數：剩下的件數小於等於 0 就刪列，否則留下差額；不在購物車的規格略過。買家在結帳時另外加的件數因此保留。
- ordering 在扣完 catalog 庫存之後呼叫（`lockorder`：catalog 在 cart 之前）；鎖持有到 ordering commit，transaction 內不呼叫外部服務（單體規則 5），所以時間短。建單失敗回滾時購物車不變。

## 6. 對外契約（`hawkr.cart.v1alpha1.CartAppService`）

handler 在 `internal/httpapi/cart`，只做身分、ID 解析與畫面組裝；規則都在模組。呼叫者必須是登入的顧客帳號，買家由帳號解析（不收 client 傳的買家）。ID 是不透明字串；SKU ID 不是 UUID 時回 invalid_argument，`BadRequest` 指向該欄（清單帶索引，例如 `sku_ids[1]`）。金額是新台幣元的整數。

| 方法 | 冪等性 | 停權帳號 | 對應 |
|---|---|---|---|
| `GetCart` | `NO_SIDE_EFFECTS`（client 以 GET 呼叫；100 個 SKU ID 的請求約 4.4 KB，在網址長度內） | 可讀 | `Cart`，`selected_sku_ids` 最多 100 個 |
| `AddCartItem` | 不標：加總不是冪等，client 不自動重送 | 拒絕 | `AddItem` |
| `UpdateCartItemQuantity` | `IDEMPOTENT` | 拒絕 | `SetItemQuantity` |
| `RemoveCartItems` | `IDEMPOTENT` | 拒絕 | `RemoveItems`，`sku_ids` 1–100 個 |
| `SetShippingSelection` | `IDEMPOTENT` | 拒絕 | `SetShippingSelection`，`store_id`、`option_handle`（`combined` 或 `option_id` 的 uuid 標準寫法）必填，`selected_sku_ids` 同 `GetCart`（用來組出回傳的購物車與驗證選項）；購物車裡沒有該店回 `not_found`，handle 格式不對回 `invalid_argument`（欄位 `option_handle`），該店目前的報價選項裡沒有這個 handle 回 `failed_precondition`（沒有勾選該店商品、報價不存在時不驗證，只存）；回傳寫入後的整台購物車（`TestSetShippingSelectionRejectsUnknownHandlesAndStoresNotInTheCart`） |

清單上限以去重後的個數計（重複的 ID 視為一個）；請求清單上限不小於列數上限，滿車時能全選、一次清空（`limits_test.go`）。

- 錯誤 code 與 reason 照 §2、§3；每個錯誤都帶伺服器的 `LocalizedMessage`。寫入方法回傳寫入後的整台購物車（勾選為空）。
- `Cart.groups` 的順序與內容照 §4。`CartStoreGroup.store` 是店家卡片（與其他畫面同一個 `StoreCard`），讀不到卡片的店（例如已退場）不設。`selected_subtotal` 照 §4，是 `google.type.Money`，幣別是該店群組的幣別（組內規格的店家幣別，`StoreGroup.Currency`），沒有勾選時是 0；`shipping_fee_preview` 在組內沒有勾選能買的列時不設，`not_configured` 表示店家還沒設定運費（不是免運），`amount` 是預覽金額（`google.type.Money`，幣別同群組；達免運門檻是 0），`options`（`ShippingOptionPreview`：`handle`、`name`、`amount`，依選項建立順序，合成選項 handle 是 `combined`）與 `selected_option_handle` 只在 `amount` 時設，`amount` 等於被選中那個選項的金額，`selection_changed` 為真表示買家原本的選擇已失效、這次改用最便宜的；`address_required` 表示買家沒有預設收貨地址、無法試算，`not_served` 表示該店不寄送到預設地址；實際運費在結帳時決定。`Cart.shipping_destination`（`PostalAddress`，OUTPUT_ONLY）是預覽用的預設地址，只填 `region_code`、`administrative_area`、`locality`，沒有預設地址時不設；client 用它顯示「運費依預設地址（縣市鄉鎮）試算」，沒勾選任何商品時也能顯示。
- `CartLine`：`product_id`、`title`、`sku_name`（選項值以「 / 」相接，單一規格是空字串，與 catalog 匯出的 `SkuName` 同一份）在規格已軟刪時是空字串；`image` 是商品主圖，沒有圖不設；`price`（`google.type.Money`）在規格已軟刪時不設，`compare_at_price` 只在有原價時設。購物車不存價格也不存幣別，Money 由讀取當下 catalog 的 SKU 快照（含 `currency`）組成；換算規則見 catalog 規格 §5「金額與幣別」。`available_quantity` 是現在能買的件數（庫存），不能買或已不存在時是 0。
- 購買狀態只依 catalog 的 `AvailabilityOf`：只有 `IN_STOCK` 進入件數檢查；`OUT_OF_STOCK` 不可買且可買數量為 0，`DISCONTINUED` 與 `UNSPECIFIED` 不可買。另以 `SkuSnapshot.Active` 拒絕不可見或已刪除的商品／規格。
- `max_quantity` 是單列上限 99 與可購買庫存的較小值；不能買、庫存為 0 或規格已軟刪時是 0。`max_quantity_message` 只在 `max_quantity > 0` 且這一列能以目前數量購買時設定，說明是庫存還是單列上限生效；client 原樣顯示，不另設數量上限。
- `CartLine.unavailability` 在這一列不能以目前數量結帳時設，能買時不設。`reason`：`NOT_PURCHASABLE`（買家看不到或不能買，含規格已軟刪）、`OUT_OF_STOCK`（庫存 0）、`INSUFFICIENT_STOCK`（有庫存但少於這一列的數量，能買的件數看 `available_quantity`）；伺服器一律設，不會是 `UNSPECIFIED`。`message` 是給使用者看的完整一句話（`internal/text`），client 直接顯示，不另建對照表。

## 7. 已知限制

- 讀取時運費預覽每個有勾選的店家查一次 shipping 設定（最多 100 家）。量到延遲超出預算時改成批次讀。
