# B3 步驟 6：SKU 配送方式刪除後，結帳溫層從哪來（決策簡報，2026-12-05）

## 問題

R8 讓步驟 6 刪掉賣家端 SKU 配送方式設定（website `SkuShippingEditor` 的方式選擇、seller-app `product_setup_spec_screen`／`product_upload_service` 的 `shippingMethods`）。但步驟 4、5 分支 `b3-a2-backend-delete` 的 Java 結帳仍以 SKU 的 `shippingMethods` 推導溫層：`CheckoutService.java:551` 把每筆配送方式的 `temperature` 收成集合，`CheckoutValidator.java:27-41` 取交集，空集合回 `TEMP_ZONE_INCOMPATIBLE`。gateway 建商品時替每筆配送方式補 `Temperature=3201`（`seller_product.go:468`、`:589`，`admin_delegated_product.go:998`，常數在 `shipping_ambient.go`）。結論：SKU 沒有任何配送方式 → 交集空 → 新商品結不了帳；client 的「交集恰好一個才結帳」本身正確：寫入路徑只產生常溫，交集最多一個值；只有 dev 種子資料（`backend/infra/seed-data/04-product.sql` 仍有 3202／3203）可能產生多值，這類購物車會被擋，屬種子資料問題。

## 前提題

被改的程式是否已排定改寫、搬移或刪除？是。

- 結帳的溫層欄位（`deliveryTemp`、`deliveryTempIntersection`、`TEMP_ZONE_INCOMPATIBLE`）排在 B6 cart（主計畫 `:402` 延後項）；gateway `shipping_ambient.go` 與商品建立的溫層補值排在 B4（B4 計畫 D11 整檔刪、D10 商品無配送方式）。
- 這兩個排程都是我們自己的計畫分段，程式在我們邊界內 → **SELF-IMPOSED**。B4 另一個 session 並行修改同檔是協調成本，同屬 SELF-IMPOSED。
- 返工量：選項 A 還原的 client SKU 配送方式 UI（website 約 1 檔元件＋表單接線，seller-app 3 檔＋測試）在 B4 依 D10 會整段丟棄，全數是丟棄工；選項 C 的刪除在 B6 本來就要做，沒有丟棄工，但牽動至少 6 個模組（見下方「C 的影響範圍」），超過 hawkr 一步 3–4 個模組的拆步規則。

## 業界基準

一般電商（Shopify、WooCommerce、momo 等）沒有冷鏈時，商品不帶溫層、結帳不驗溫層；溫層只在有冷鏈商品時才是商品屬性（單值），購物車依溫層拆單或擋下不相容組合。本專案已依 ADR `2026-10-27-general-ecommerce-scope-cut` 裁掉溫層，所以基準是：**結帳契約不帶溫層，不做溫層交集驗證**。

## 現有機制為什麼存在

溫層交集是生鮮冷鏈時期的設計（設計書 20 §溫層相容性）。範圍裁切後只剩常溫，gateway 用 `shipping_ambient.go` 硬補常溫讓舊流程繼續跑；它的必要條件（有多種溫層、物流商依溫層收費）已不存在。

## 選項

| 選項 | 做法 | 失敗條件 | 反悔代價 |
|---|---|---|---|
| A 保留 SKU 配送方式設定（建議） | 步驟 6 不刪賣家端 SKU 配送方式設定（只刪即時報價），溫層照舊由 gateway 補常溫；等 B4／B6 一起換掉 | website 與代行路徑沒有「至少一種」的驗證（`SkuShippingEditor.tsx:140`、`productFormAdapter.ts:76,169`；seller-app 有，`product_setup_spec_screen.dart:389`），沒勾就上架會結不了帳——dev 現況就是如此，不是本步驟引入；B4 依 D10 丟棄這段 UI | 低；不寫新程式，只是不刪 |
| B 後端缺省成常溫 | Java `CheckoutValidator` 把沒有配送方式的 SKU 視為常溫 | 為避開單一案例加特判（根 `AGENTS.md`「不留技術債」）；B6 仍要再刪 | 低，B6 刪掉 |
| C 結帳契約拿掉溫層 | 在步驟 4、5 分支刪 `deliveryTemp` 必填、`deliveryTempIntersection`、`TEMP_ZONE_INCOMPATIBLE` 與 Java 溫層交集；client 刪 `deliveryTemp`；三者同批合進 dev | Java 其他流程（訂單建立、出貨）仍讀 `delivery_temp` 欄位時要一起處理——需先 `rg` 確認；與 B6 計畫的溫層延後項重疊，B6 要改寫該延後項 | 中：牽動 order.proto 與 Java；但與 B6 的終態一致，沒有丟棄工 |

## 限制帳

| 限制 | 分類 | 來源 |
|---|---|---|
| 溫層已裁切，只剩常溫 | REAL（已決 ADR） | ADR `2026-10-27-general-ecommerce-scope-cut` |
| 溫層欄位排在 B6、`shipping_ambient.go` 排在 B4 | SELF-IMPOSED（我們自己的分段） | 主計畫 `:382`、`:395`、`:402`；B4 計畫 D10、D11 |
| 「溫層歸 B4／B6，B3 不碰」 | SELF-IMPOSED（Will 2026-11-24 確認的分段前提，可由 Will 推翻） | 本計畫前提第 5 條 |
| B4 另一個 session 並行改 gateway 商品 handler | SELF-IMPOSED（協調成本） | worktree 清單 |
| 系統未上線，不受相容性約束 | REAL | 根 `AGENTS.md` |

## C 的影響範圍（審查實測，`b3-a2-backend-delete`）

`git grep -n -i -E 'delivery_?temp|deliveryTemp|DeliveryTemp|TEMP_ZONE_INCOMPATIBLE' b3-a2-backend-delete -- <path>`：`backend/api/proto`（order 11、cart 1）、Java order-service 約 40、aftersales 5（`AfterSaleCaseService.java:127` 複製訂單溫層）、cart-service 1、java-proto 21、gateway（`checkout.go` 12、`order.go` 7、`cart.go` 2、`admin_delegated_order.go` 4 與測試）、openapi 19、`legacy/gen` 需重新生成、website 與 buyer-app 購物車。兩個 `delivery_temp` 欄位都可為 NULL（order V1:31、aftersales V1:30），訂單建立不會因移除而壞。

## 建議

A：不刪賣家端 SKU 配送方式設定（只刪即時報價），結帳溫層維持現狀，C 的工作留在 B6 當成自己的步驟做。理由：業界基準是 C，但 C 牽動至少 6 個模組，依 hawkr 拆步規則必須拆成獨立步驟；在那之前，A 不寫新程式、不留特判（B 是特判），也不比 dev 現況更差。

會推翻建議的事實：B4 先於 B6 刪掉商品配送方式（D10）而 B6 尚未拿掉結帳溫層——那時 A 的前提消失，必須先完成 C 或改成 B。

終態與觸發：結帳不帶溫層（觸發：B6 開工，C 寫成 B6 的一步；B4 D10 刪商品配送方式前必須已完成）；`shipping_ambient.go` 由 B4 刪。
