# 設計決策簡報：運送設定檔的費率資料模型（2b5b 之後、步驟 3 之前）

修訂 2（依獨立審查 `rates-brief-critique.md` 8 條修改）。

## 摘要（10 行內）
1. 審查紀錄：經過兩輪獨立審查，第 1 輪 8 條、第 2 輪 4 條，全部已處理。仍未查證：Etsy 與蝦皮的細節（出自第三方文章）；Shopify handle 失效時的行為；Shopify「部分同名時只列交集」的規則；BigCommerce 的買家選擇；以及「店層級選項目錄」的業界對照（屬推測設計）。
2. 前提問題：費率程式沒有排定要重寫，ordering 模組也還不存在，現在改等於零重工。要改的檔案：費率與預覽 52 檔，cart 選擇 11 檔，各有可重跑的指令（§1、§4B）。
3. 業界基準：一個區域有多個具名選項；買家在每個出貨群組只選一次（Shopify `CartDeliveryGroup`，在 hawkr 就是一店）；選擇存在購物車，以伺服器發的不透明 `handle` 識別；不同設定檔依名稱相加。
4. 建議 B：店層級的選項目錄 `store_shipping_options`，由伺服器發 `option_id`，顯示名稱可以改；每個區域的費率參照這個 option，同一 option 在一個區域只出現一次。
5. 買家每店選一個 `option_id`，存進 cart；跨設定檔用同一個 `option_id` 合併，取代 Shopify 的依名稱比對，因此不用正規化名稱，改名也不會讓選擇失效。
6. 沒有共同選項時，合成一個「標準運費」，金額是各設定檔最便宜選項的加總（Shopify 的「Shipping」）；存進 cart 時 `option_id` 為 NULL，不會和賣家的選項撞。
7. 選擇失效（option 被刪除或該店不再提供）時，預覽退回最便宜並標示已變更，送出時由金額比對擋下。免運門檻逐選項設定；處理天數移到設定檔，多設定檔取最大值，計畫第 175、179、187 行同步改。
8. 要請 Will 拍板 6 題，列在第 6 節。

---

## 1. 前提問題：這段程式是否排定被重寫、搬移或刪除？

- **沒有排定。** 計畫第 175 行寫步驟 3 是「`QuoteStoreShippingFee` 快照（擴充回傳賣家處理天數與規則版本，N4）」，屬於擴充，不是重寫。`ls backend/internal/modules` 裡沒有 ordering。
- **現在改的重工（實測，dev `642542a3e`，在 hawkr 根目錄跑）**：先設 `X="--glob !**/gen/** --glob !node_modules --glob !**/*.pb.go --glob !**/*connect.go --glob !**/*.gen.* --glob !**/*_gen.go --glob !**/*_gen_test.go --glob !**/*.sql.go --glob !backend/docs/plans/**"`（zsh 用 `${=X}` 展開）。
  - 費率與處理天數：`rg -l 'shipping_rates|ShippingRate\b|ShippingRateKind|shipzone\.Rate|RateKind|\.Rate\b|additional_item_amount|additionalItemAmount|SHIPPING_RATE_KIND|QuoteRate|HandlingDays|handling_days|handlingDays' backend api website admin packages mutation ${=X}`，得 **37 檔**。
  - 購物車預覽：`rg -l 'ShippingFeePreview|shippingFeePreview' backend website api ${=X}`，得 **15 檔**。
  - 兩者聯集 **52 檔**。生成檔不計，由 `make connect`、`make sqlc`、`make uitext` 重新產生。這是命中數，實際要改的會少一些，因為部分命中只是引用。
- **改在步驟 3 之後**：上面 52 檔照樣要改，另外還要改 ordering 的運費快照欄位、結帳的預覽與送出 RPC、ordering 測試與 mutation 清單（這是推論，模組尚未存在）。
- **分類**：「等步驟 3 再改」是我們自己的排程，屬於 SELF-IMPOSED。

## 2. 業界基準

| 系統 | 區域對選項 | 型別 | 買家選擇的單位、識別與失效 | 來源 |
|---|---|---|---|---|
| Shopify | 區域的 `methodDefinitions` 有多筆具名選項，名稱顯示在結帳頁 | Flat（可加滿額免運）、依訂單金額或重量的級距，以 `methodConditions` 決定適用條件；也可由物流商計算 | 選擇單位是 `CartDeliveryGroup`，即「share a delivery method and destination」的一組明細。每組有 `deliveryOptions`，每個選項帶 `handle`（「unique identifier of the delivery option」），買家的選擇存在購物車的 `selectedDeliveryOption`。同一組內的多個設定檔「same name are added together」，名稱不同時取最便宜的加總，顯示成單一個「Shipping」。預設值：「the cheapest rate displays as the default」。handle 失效後怎麼處理，文件沒寫（推測：重新報價並改選） | [CartDeliveryGroup](https://shopify.dev/docs/api/storefront/latest/objects/CartDeliveryGroup)、[CartDeliveryOption](https://shopify.dev/docs/api/storefront/latest/objects/CartDeliveryOption)、[Combined shipping rates](https://help.shopify.com/en/manual/fulfillment/setup/shipping-profiles/combined-shipping-rates)、[Setting up shipping rates](https://help.shopify.com/en/manual/fulfillment/setup/shipping-rates/setting-up-shipping-rates)、[DeliveryMethodDefinition](https://shopify.dev/docs/api/admin-graphql/latest/objects/DeliveryMethodDefinition) |
| WooCommerce | 一個區域多個 method | Flat、Free shipping、Local pickup | 區域內所有啟用的方法都列出，預設選第一個 | [Shipping zones](https://woocommerce.com/document/setting-up-shipping-zones/) |
| BigCommerce | 一個區域多個 method | `perorder`、`peritem`、`weight`（`range`）、`total`、`freeshipping`、物流商 | 買家選擇是推測 | [Shipping method API](https://docs.bigcommerce.com/docs/rest-management/shipping-v2/shipping-method) |
| Etsy | 設定檔內有標準運費，另可加 upgrades | 第一件加每多一件 | 購物車本來就按店分開，買家每店選一次升級；選了升級就不適用免運（出自第三方與論壇，未核對官方頁） | [Etsy help](https://help.etsy.com/hc/en-us/articles/115014115187-How-to-Set-Up-Shipping-Information)、[Flexport](https://support.portal.flexport.com/hc/en-us/articles/4412362724119-Set-Shipping-Upgrades-in-Etsy-and-Map-to-Service-Levels) |
| 蝦皮 | 賣家開啟多種物流方式 | 平台物流 | 買家每個賣場選一種物流方式（出自第三方文章） | [數位時代](https://www.bnext.com.tw/article/82928/myship-famistore-shopee-difference) |

**結論**：
- 一個區域對多個選項。
- 買家選擇的單位是「出貨群組」。在 hawkr，賣家自寄、一店一個出貨方，所以出貨群組等於一店。
- 不同設定檔依名稱合併；選擇存在購物車，用 handle 識別。

## 3. 現行機制為何存在
- 一個區域一個費率，是從 A5「逐區一個固定運費」和舊的 `shipping_fee_settings` 沿用過來的。ADR S3 只討論型別，沒有討論數量。
- 處理天數放在區域上，是 A5「每店一組」拆到逐區的結果。計畫「不能動」的只是 1–7 這個值域，沒有限定層級。

## 4. 選項

### A. 維持一對一（現狀）
- 失敗條件：賣家無法同時提供超商與宅配、平信與 EMS 這類寄法，每加一種型別就要多一個可為空的欄位。
- 推翻建議的事實：平台永遠只有一種寄法，例如改走平台物流或統一運價。
- 可逆性：現在 0 成本，之後再改要加上 ordering 契約的變更。
- 影響範圍：無。

### B. 一對多具名選項，每店依名稱選一次（建議，即業界基準）
- **資料**：`store_shipping_options(option_id, store_id, name 1–50, position)`；`shipping_rates(zone_id, option_id, kind, amount, additional_item_amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)`，主鍵 `(zone_id, option_id)`，每區 1–10 個。`handling_days` 移到 `shipping_profiles`。之後要做級距型別時，加子表 `shipping_rate_tiers(zone_id, option_id, lower, upper, amount)`。
- **穩定鍵**：比較兩種做法。
  - (i) 名稱當鍵：存的是正規化後的名稱（NFKC、去掉前後空白、連續空白縮成一個；區分大小寫）。取捨：改名，哪怕只是「標準」改成「標準運費」，都等於刪掉再新增，所有購物車裡的選擇都會失效，級距子表也要連動。好處是不用多一張表。
  - (ii) 伺服器發的穩定代碼（建議）：新增 `store_shipping_options(option_id PK, store_id, name, position)`，店內名稱不重複。每個區域的費率是 `shipping_rates(zone_id, option_id, …)`，主鍵 `(zone_id, option_id)`。設定檔存檔時，client 把 `option_id` 送回來，所以整組換掉也不會改變選項的身分；改名只改顯示文字。跨設定檔用 `option_id` 合併，賣家在每個區域都是從同一份目錄挑選項，不會出現「標準」和「標準 」不一致的問題。代價：多一張表，加上目錄的增刪 RPC（或併入設定檔的存檔）。
  - 對照 Shopify：`CartDeliveryOption.handle` 是伺服器發的「unique identifier of the delivery option」；delivery group 的 id「can change」，文件要求每次都用最新回應裡的值（[CartDeliveryOption](https://shopify.dev/docs/api/storefront/latest/objects/CartDeliveryOption)、[Delivery groups](https://shopify.dev/docs/storefronts/headless/building-with-the-storefront-api/cart/delivery-groups)）。handle 是不透明的，也就是不暴露名稱；購物車內容改變後 handle 會不會變，文件沒寫（推測：會隨報價重建而變）。(ii) 對外一樣是不透明的 ID，但比 Shopify 更穩，因為 hawkr 沒有存報價，必須讓選擇撐過重新報價。
  - 「店層級選項目錄」在業界的對照屬推測：Etsy 的 upgrades 是在店的設定裡啟用的，比較接近，但未核對官方頁。
- **每店選一次**：報價依店把各設定檔的費率依 `option_id` 合併、金額相加（Shopify 是「same name are added together」，有來源）。只列出訂單裡每個設定檔都有的 option，即交集；這一條屬推測，Shopify 文件沒寫部分同名時怎麼處理。交集為空時，合成一個「標準運費」選項，金額是各設定檔最便宜選項的加總（來源：Shopify 名稱不同時「the cheapest options are added together」，顯示為「Shipping」）。預設選最便宜的。
  - 合成選項的鍵：存進 cart 時 `option_id = NULL`；對外 `handle` 用保留字 `combined`。賣家的選項一律是數字 `option_id`，所以兩者不會撞。合成選項的顯示名稱由文案目錄提供，即使賣家也取名「標準運費」，兩者的身分仍然不同。
  - 這一點沒有偏離 Shopify：出貨群組等於店，是由「賣家自寄」這條 REAL 約束直接推出的，和 Shopify 依出貨地分組的結構相同。
  - **UX 量化**：選擇器的數量等於購物車裡的店數。若改成逐設定檔選，會變成店數 × 每店設定檔數，以 dev seed 計是每店 1 個設定檔，兩者相同；賣家建第二個設定檔（例如大型商品）時，逐設定檔選會讓該店多出一個選擇器。依名稱合併後一律是每店一個。
- **失效處理**：預覽時選擇的 `option_id` 不在可用清單裡（被刪除，或這張訂單的設定檔沒有提供），就改用最便宜的選項，回應帶 `selection_changed` 讓畫面提示。送出時以請求帶的「預期運費」和伺服器重算的結果做同交易比對（步驟 3 原本就有「價格變動整筆拒絕」），不符就回 `FAILED_PRECONDITION`，買家重新預覽。
- **選擇存在哪裡**：見 §6 第 3 題。基準是存在購物車（Shopify `selectedDeliveryOption`）：cart 加 `cart_shipping_selections(cart_id, store_id, option_id NULL)`，再加一個設定選擇的 RPC。影響範圍可重跑（同 §1 的 `X`）：`rg -l 'CartService|GetCart\b|cart_items|ShippingFeePreview' api/hawkr/cart backend/internal/modules/cart backend/internal/httpapi website/features/cart website/lib ${=X}` 得 **11 檔**（`cart.proto`、`httpapi/cart/app.go` 與它的測試、characterization `connect_test.go`、`httpapi/effects.go`、cart `cart.go`、`line/assemble.go`、`model/model.go`、`CARRYOVER.md`、website `shippingFeeSegment.ts` 與它的測試），再加上新的 migration 與 `db/queries`。和 §1 的 52 檔有部分重疊。
- **免運門檻**：門檻逐選項設定，判斷規則「門檻 >0 且運費 >0」不變，仍以該設定檔的商品小計比較。結果是「標準」可以設門檻、「快遞」可以不設，等同 Etsy「升級不適用免運」的效果，但由賣家決定。
  - 多設定檔合併時，每個設定檔各自判斷免運後再相加，維持 S2、S3 的語意。
- **處理天數**：移到設定檔。訂單的處理天數取該店訂單內各設定檔的最大值。步驟 3 的 N3（日曆涵蓋「現在＋30 分鐘＋最長處理天數」）、N4（快照帶處理天數），以及步驟 5 的逾期未出貨取消（計畫第 187 行「期限 = 賣家處理天數屆滿」，應讀快照裡的最大值），取值來源都改成「設定檔」；計畫第 175、179、187 行要同步改文字。運送天數放在選項上，快照存所選選項的值。
- **快照**：以值的形式存「選項名稱、型別、各設定檔的金額與免運結果、處理與運送天數、各設定檔的版本」。
- 失敗條件：賣家在某個設定檔漏設了某個 option，該店的混合訂單就只剩交集或合成選項。可以在存檔時提示「此選項未涵蓋所有設定檔」來減輕，這是畫面題。
- 推翻建議的事實：Will 決定買家不能選（改用 C），或平台改走統一物流。
- 可逆性與成本：52 檔、cart 11 檔，加上 seller 與 cart 各 1 個 migration；現在不用動 ordering。
- 影響範圍：表 `store_shipping_options`（新）、`shipping_rates`、`shipping_zones`、`shipping_profiles`、新的 cart 表；RPC `Save`、`Get`、`ListMyShippingProfiles`、`QuoteStoreShippingFee`、cart `ShippingFeePreview` 加上選擇 RPC；畫面為區域對話框、設定檔編輯（處理天數）、購物車運費列，三處都要重新確認。

### C. 一對多，但不讓買家選，系統自動取最便宜的
- 失敗條件：較貴但較快的選項永遠不會被選中，等於只有級距的功能。
- 可逆性：資料模型與 B 相同，之後補選擇只需要 cart 表、RPC 和畫面。這是 B 的 SELF-IMPOSED 分段。

### D. 費率規則存 JSONB
- 失敗條件：DB 的 CHECK 失效，和 repo 的 `TEXT`＋`CHECK` 慣例衝突（計畫第 175 行）。
- 推翻建議的事實：型別多到 10 種以上，各自參數都不同。

## 5. 約束帳

| 約束 | 標記 | 來源 |
|---|---|---|
| 賣家自寄、不串物流商：出貨群組等於店，沒有物流商計算的型別 | REAL | ADR fulfillment 2026-11-15、S3 |
| 沒有商品重量，做不了重量型別 | REAL（已實測：`rg -il 'weight\|重量' backend/internal/modules api/hawkr` 命中的都不是商品重量，由審查重跑；`rg -l weight backend/internal/modules/catalog api/hawkr/catalog` 零命中） | 實測 |
| 免運判斷「門檻 >0 且運費 >0」、處理天數 1–7 | REAL（不能動，計畫第 156 行）；B 保留值域，只改所在層級 | 計畫 |
| 只有 TWD | REAL，與本題無關 | ADR S4、S7 |
| 一個區域一個費率 | SELF-IMPOSED（沿用，沒有評估過） | migration `20261219144703` |
| 畫面已確認、2b5b／2b5c 已完成 | SELF-IMPOSED | 計畫進度表；AGENTS.md「上線前不受相容性約束」 |
| 等步驟 3 | SELF-IMPOSED | 計畫第 175、180 行 |
| 不做「依條件隱藏選項」的級距 | SELF-IMPOSED 延後（現有型別用不到）；觸發條件見 §6 | — |

## 6. 建議、最終狀態、觸發條件

**建議 B**，以 2b5d 在步驟 3 前完成。牽動 seller、cart、website 加 api，共 4 個模組，在 5 個的上限內。

最終狀態：
- 設定檔（處理天數）→ 區域 → 具名選項（型別、金額、門檻、運送天數）。
- 每店依名稱選一次，選擇存在購物車，預設最便宜。
- 快照存值。

觸發條件：
- 賣家要依金額分段的運費，或 catalog 有了重量資料：加級距子表與選項條件。
- 串接物流商：加物流商計算的型別（ADR 撤銷條件）。

**請 Will 拍板：**
1. 區域對費率：一對多（B），還是維持一對一（A）？建議 B。
2. 選項的身分：店層級目錄，由伺服器發 `option_id`、名稱可以改（建議），還是以正規化後的名稱當鍵（少一張表，但改名就會讓選擇失效）？建議 `option_id`。
3. 買家選擇的單位：每店選一次、依 option 合併，沒有共同選項時合成「標準運費」（基準），還是每個設定檔各選一次？建議每店一次。
4. 選擇存在哪裡：存在購物車（基準，cart 11 檔加 1 個 migration，重新整理後仍記得），還是由請求帶？建議存在購物車。
5. 選擇失效時：預覽退回最便宜並提示、送出時由金額比對擋下（建議），還是預覽就回錯誤？建議前者。
6. 免運門檻逐選項設定，處理天數移到設定檔並取最大值，並同步改計畫第 175、179、187 行？建議是。

未驗證：Etsy 與蝦皮的細節出自第三方文章；Shopify handle 失效時的行為、「只列交集」的規則、BigCommerce 的買家選擇，以及店層級選項目錄的業界對照，都是推測。
