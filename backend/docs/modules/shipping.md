# shipping 模組行為規格

本文是單體 `shipping` 模組行為的唯一來源：賣家的運送設定檔、區域、寄送選項、費率與運費報價。實作在 `internal/modules/shipping`，資料在 schema `shipping`；依賴 `seller`，被 `catalog`、`cart`、`ordering` 依賴。賣家 RPC 在 `SellerAppService`（`internal/httpapi/seller`）。歸屬決策：`docs/adr/2026-12-26-shipping-settings-own-module.md`。

## 運送設定檔

ADR `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`（S1–S5、S10）。運費由賣家自訂的運送設定檔、區域、寄送選項與費率決定，取代舊的每店單例 `shipping_fee_settings`。

- 資料：`store_shipping_options(option_id, store_id, position, name, version)`（每店的寄送選項目錄，伺服器發 `option_id`，名稱可改，店內不重複）、`shipping_profiles(profile_id, store_id, position, name, is_default, handling_days, version)`、`shipping_zones(zone_id, profile_id, position, name, is_rest_of_world)`、`shipping_zone_members(zone_id, region_code, administrative_area, locality)`（空字串代表該層級不限）、`shipping_rates(zone_id, option_id, kind, amount, additional_item_amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)`，主鍵 `(zone_id, option_id)`。金額存幣別最小單位整數，Money 與整數只經 `internal/platform/money`；費率幣別必須等於店家結算幣別。ID 都是 uuid，不代表順序。
- 顯示順序：寄送選項（清單、區域內的費率、報價的選項）依 `store_shipping_options.position`；設定檔清單預設檔在前、其餘依 `shipping_profiles.position`；報價的各設定檔明細依 `shipping_profiles.position`。兩個 `position` 各在店內唯一（`store_shipping_options_position_key`、`shipping_profiles_position_key`），建立時在店家的 advisory lock 內取目前最大值加一；改名、更新與換預設檔不改它，刪除留下空號、不重排，沒有調整順序的操作。
- 規則（app 層驗證，違反回 `invalid_argument` 並逐欄位列出）：每店恰一個預設設定檔（店家的第一個設定檔必須是預設；把預設檔改成非預設不允許，要換預設就把另一個設為預設，舊預設在同一個交易降級並加一版）；名稱 1–50 字且同店不重複；每個設定檔至少一個、最多 50 個區域；每個區域至少一個、最多 10 個費率，同一個 `option_id` 在一個區域只出現一次，`option_id` 必須屬於同一家店（否則 `invalid_argument`，欄位 `profile.zones[i].rates[j].option_id`）；一般區域至少一個、最多 250 個成員，`locality` 要有 `administrative_area`，`region_code` 是兩個大寫字母；「其他地區」區域每個設定檔最多一個且不帶成員；同一設定檔內任兩個成員不得重疊（國家包含縣市、縣市包含鄉鎮，重複成員也算重疊）；每店最多 20 個設定檔。
- 時效：處理天數在設定檔上（1–7 個工作日，欄位 `profile.handling_days`）；運送天數區間在費率上（1–90 且最短不大於最長）。
- 寄送選項（ADR S10）：每店至少一個、最多 10 個；新店開店時由本模組訂閱 seller 的 `StoreOpened`（訂閱者名稱 `shipping.store_opened`），在開店的同一個交易自動建立「標準運費」（`zh-TW`「標準運費」、`en` 為 Standard shipping，取建立請求的語系）；seller 以 `events.PublishRequired` 發布，沒有接線或建立失敗時整筆開店回滾。名稱 1–50 字、前後不得有空白、店內不重複（`already_exists`）。改名只改名稱，`option_id` 與費率不動。刪除：需帶 etag；最後一個選項不能刪（`failed_precondition`）；刪除會一併移除各區域的這個費率，若有區域只提供這個選項則整筆拒絕（`failed_precondition`），使用過它的設定檔各加一版；`zone_count` 是使用它的區域數。
- 費率（每個區域對每個選項至多一個）：`kind` 是 `FLAT`（每個設定檔每次報價一次運費 `amount`）或 `PER_ITEM`（第一件 `amount`，每多一件加 `additional_item_amount`；`FLAT` 不得設 `additional_item_amount`）。`free_shipping_threshold` 可為空，非空時大於 0 且 `amount` 大於 0（沿用「門檻 >0 且運費 >0」），金額與門檻上限 1,000,000,000 最小單位。
- 寫入的並行：設定檔與選項的六個寫入（各三個）、開店建預設選項與開發種子，都在交易開頭取同一把依店家的交易層級 advisory lock（`shipping.store:<store_id>`），每店上限、唯一預設、至少一個選項、區域不得沒有費率、費率引用的選項屬於本店都在鎖內檢查。店家狀態與權限的檢查（`seller` 的 `Store` 加 `Authorize`）不上鎖，停權與檢查同時發生時可能放行一次設定寫入。
- 更新整組換掉：同一個交易內取鎖、驗證、更新設定檔列（版本加一）、刪除舊區域（成員與費率隨之刪除）後重寫。內容與目前相同時不寫入、版本不變。版本不符回 `aborted`（`VERSION_CONFLICT`）。
- 解析（`internal/zone.Resolve(profile, postaladdr.Address)`）：取唯一命中的成員（同一設定檔不重疊保證至多一個），未命中用「其他地區」區域，都沒有回 `failed_precondition`、reason `DESTINATION_NOT_SERVED`。平台範本（`TW_OFFSHORE_ISLANDS`：澎湖、金門、連江三縣與綠島、蘭嶼、琉球三鄉）是 `internal/zone` 的資料檔，只是預填資料，測試斷言每個代碼存在於 twaddr。
- 計價：`QuoteStoreShippingFee(ctx, storeID, lines []{ProductID, ShippingProfileID, Quantity, Subtotal}, dest)`。呼叫端帶每行的商品設定檔（`ShippingProfileID` 空代表用店家預設檔；商品所屬設定檔是 catalog 的資料，本模組不讀 catalog）；各設定檔依行分組（件數與小計各自相加）、分別解析目的地，在命中的區域內對每個選項計價（免運門檻是該選項費率自己的門檻，以該設定檔的商品小計比較；一個選項免運不影響其他選項）。同店各設定檔依 `option_id` 合併：只列每個設定檔在命中區域都提供的選項，運費逐設定檔計價後相加；沒有任何共同選項時合成一個選項，handle 是保留字 `combined`（賣家的選項 handle 一律是十進位 `option_id`，不會相撞），名稱取文案目錄的「標準運費」，運費是各設定檔最便宜選項的加總（同價取較早建立的選項）。回傳 `Options`（依選項建立順序；每個帶 handle、名稱、運費與各設定檔的明細：運費、免運差額、命中區域含是否「其他地區」、實際採用的選項、該費率的運送天數、設定檔處理天數與設定檔版本）、整張報價的處理天數（各設定檔取最大值）與幣別。報價不含買家的選擇，由呼叫端（cart、ordering）依 handle 挑選。店家沒有預設設定檔回 `failed_precondition`＋`SHIPPING_FEE_NOT_CONFIGURED`；行指到本店沒有的設定檔（已刪除）時併入預設檔計價；任一設定檔不涵蓋目的地整筆回 `DESTINATION_NOT_SERVED`。小計不得為負、件數至少 1。預設檔、指定的設定檔、區域、成員、選項與費率用一句 SQL 讀完，結果只反映一個已提交的版本，不等待未提交的寫入；一次結帳只報價一次，檢查、金額與訂單快照用同一個結果。

| Go 介面或 RPC | 能力 | 行為 |
|---|---|---|
| `QuoteShippingRate(locale, rate, quantity, subtotal)` | 純函式 | 單一費率的運費與免運差額：小計大於或等於門檻回運費 0、差額 0；低於門檻回運費與門檻差額；沒有門檻差額不設 |
| `QuoteStoreShippingFee(ctx, storeID, lines, dest)` | 模組內讀取 | 見上。供 cart 預覽與 ordering 結帳呼叫，不開報價 RPC |
| `ShippingFeeConfigured(ctx, storeID)` | 模組內讀取 | 店家是否有預設設定檔，供 catalog 上架檢查與開通任務；不參與 `MissingExposure` 或店家公開上架規則 |
| `ShippingProfileInStore(ctx, storeID, profileID)` | 模組內讀取 | 設定檔是否屬於該店，供 catalog 寫商品時驗證 |
| `ListMyShippingOptions` | `CAP_ACCOUNT_SELF_READ` | 店家的寄送選項，依 `position`（建立的先後）；帶 `etag` 與 `zone_count`；停權店家可讀 |
| `CreateMyShippingOption` | `CAP_STOREFRONT_WRITE` | 建立選項（只有名稱），`option_id` 由伺服器產生；同名回 `already_exists`，名稱不合法回 `invalid_argument`，已有 10 個回 `failed_precondition`；停權與關閉中同設定檔 |
| `UpdateMyShippingOption` | `CAP_STOREFRONT_WRITE` | 改名，`option_id` 與目前 etag 必填（沒帶 etag 回 `invalid_argument`，過期回 `aborted`＋`VERSION_CONFLICT`）；名稱沒變不寫入、etag 不變 |
| `DeleteMyShippingOption` | `CAP_STOREFRONT_WRITE` | 需帶 etag，規則見上 |
| `ListMyShippingProfiles` | `CAP_ACCOUNT_SELF_READ` | 預設檔在前、其餘依 `position`；每筆帶區域、成員、費率（`google.type.Money`）與使用中的商品數（`product_count`，預設檔的數字只算明確指定它的商品）；停權店家可讀 |
| `GetMyShippingProfile` | `CAP_ACCOUNT_SELF_READ` | 讀一個設定檔，別家店的 ID 回 `not_found` |
| `CreateMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 建立設定檔，不帶 etag；`profile_id` 由伺服器產生。同名回 `already_exists`。金額幣別不一致、小數超過幣別最小單位回 `invalid_argument`；欄位錯誤以 `profile.zones[i]...` 路徑列在 BadRequest。停權與關閉中不能寫入 |
| `UpdateMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 整組覆寫，`profile_id` 與目前 etag 必填（沒帶 etag 回 `invalid_argument`，過期回 `aborted`＋`VERSION_CONFLICT`）；其餘規則同建立 |
| `DeleteMyShippingProfile` | `CAP_STOREFRONT_WRITE` | 需帶 etag；預設檔不能刪（`failed_precondition`）；同一個交易內發出 `ShippingProfileDeleted{StoreID, ProfileID}`（`events.PublishRequired`，訂閱者名稱 `catalog.shipping_profile_deleted`，沒有接線就整筆失敗），catalog 的訂閱者在同一個交易內把使用它的商品改為未指定（用預設）；catalog 存商品時檢查設定檔不上鎖，與刪除同時發生時商品可能留下已刪除的引用，報價會改用預設檔 |
| `ListShippingZoneTemplates` | `CAP_ACCOUNT_SELF_READ` | 平台範本（key 與成員），不帶顯示名稱；`enabled_region_codes` 是運送區目的地的可選國家（`postaladdr.EnabledRegions()`），client 不另寫清單 |

`SHIPPING_FEE` 是 `GetMyOnboarding` 與 `GetStoreOnboarding` 共用任務清單中的伺服器推導任務：有預設設定檔時是 `COMPLETED`，沒有時是 `ACTION_REQUIRED`，下一步為 `EDIT_SHIPPING_FEE`。這個任務不改變 `complete`、`ONBOARDING_COMPLETE` 或 `onboarding_complete` view；也不加入 `MissingExposure`。預設運送設定檔是商品上架檢查的資料來源，不能因尚未建立而改變店家公開狀態。
