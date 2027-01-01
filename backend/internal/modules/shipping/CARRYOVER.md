# shipping 模組的沿用盤點

從 `seller` 模組搬出（架構修正計畫步驟 9d）。模組現行的規則寫在 `AGENTS.md`。

## 沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 五張表、區域成員與重疊規則、費率型別、同店多設定檔依選項合併的計價 | 賣家要依地區與寄送方式定價 | 成立 | Shopify 的 `DeliveryProfile`、zone、rate | 原樣搬到 schema `shipping`，計價規則不變 |
| 寫入前鎖店家列（`seller` 的列鎖） | 同一店的並行寫入要串行，才守得住上限與唯一預設 | 串行成立；鎖別人模組的列不成立 | 以租戶鍵取 advisory lock | 改用依店家的交易層級 advisory lock；店家狀態檢查不上鎖 |
| 設定檔與選項列的 `FOR UPDATE` | 版本檢查與寫入之間不能被插入 | 不成立：所有寫入者已被 advisory lock 串行 | 一把鎖管一個聚合 | 刪除 |
| catalog 存商品時對設定檔 `FOR SHARE` | 商品不能引用不存在的設定檔 | 不成立：報價能改用預設 | 引用失效時回到預設設定檔 | 刪除，改成不上鎖檢查 |
| 報價分多句讀取 | 報價要看到一致的版本 | 成立 | 一次讀取整個聚合 | 改成一句 SQL；列表、單筆、寫入後回讀與報價共用這一句與同一段組裝（參數選全部或指定設定檔） |
| `etag` 版本檢查 | 兩個分頁同時編輯不互相覆蓋 | 成立 | 樂觀並行控制 | 沿用 |
| 開店時建立「標準運費」 | 每個開張的店要有一個選項，否則編輯不了設定檔 | 成立 | 開店事件的同步訂閱 | 改由本模組訂閱 `StoreOpened`，同一交易 |
| 刪設定檔時以事件要求 catalog 放開引用 | 商品清單與使用數要正確 | 成立 | 擁有者發事件、引用方處理 | 沿用，發布者改為本模組 |
| 開發種子直接寫表 | 本機要有固定的運費資料 | 成立 | seeds 直接寫入自己擁有的資料 | 搬到 `internal/devseed`，取同一把鎖 |
| Java shipping-service 的分級運費表 `shipping_fee_tiers`（配送方式、溫層、區域、尺寸分級，自增 id、`enabled`） | 平台串多家物流商、按物流商的價目表報價 | 不成立：物流商全數退場，賣家自寄（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` D2、D4 與 2026-11-24 修訂） | 賣家自寄的平台給賣家一份運費設定（Shopify shipping profile、Etsy shipping profile、eBay shipping policy），結帳快照金額 | **B3 2a 改寫**：`shipping_fee_settings`，主鍵 `store_id`、固定運費、可空免運門檻、處理天數 1–7、`version` 樂觀併發；純函式報價。不分目的地：只寄本島，B8 結帳擋離島（ADR 2026-12-08 修訂）。重新評估條件：決定支援離島或海外 |
| 運費設定的 upsert 與 etag：舊 `SaveMyShippingFee` 不帶 etag 建立、帶了整組覆寫 | 每店只有一筆、沒有 ID 可定址（「以呼叫者為範圍」的資源才准 `Save`，`docs/conventions/api-design-guidelines-connect.md` 第七節） | 不成立：設定檔一店多個、有 `profile_id` | AIP-133 `Create` 與 AIP-134 `Update`（etag 必填）分開；Shopify Admin API 的 `deliveryProfileCreate`、`deliveryProfileUpdate` 也是兩支（推測，依記憶，未逐頁查證） | **2b5 design-review 修正**：`CreateMyShippingProfile`（不帶 etag）、`UpdateMyShippingProfile`（`profile_id` 與 etag 必填）；模組層 `CreateShippingProfile`、`UpdateShippingProfile` 同樣分開，沒有「ID 為 0 代表建立」的分支 |
| 內容與目前相同時不寫入、版本不變 | 表單整組重送時避免無意義的版本跳號與 etag 失效 | 成立：更新是整組覆寫，client 重送相同內容很常見，而且每次寫入都會重建區域列 | 條件式寫入，相同內容不改版本（PUT 的冪等語意） | 沿用，比對時成員順序不計；integration 驗證 |
| 處理天數 1–7（區域層級，2b5b） | 處理天數進結帳的最長處理天數與日曆涵蓋檢查（計畫 N3），需要有上限 | 上限成立，區域層級不成立：處理天數是店家備貨的承諾，與寄到哪裡與用哪種寄法無關；放在區域會讓同一份備貨出現多個值 | Shopify 處理時間在 shipping profile、不在費率（推測，依記憶，未逐頁查證）；多設定檔取最大值 | **2b5d**：`shipping_profiles.handling_days`（1–7，`model.MinHandlingDays`、`MaxHandlingDays`），存檔時驗證；報價回各設定檔的值與最大值；運送天數搬到費率（`shipping_rates.transit_days_min`、`transit_days_max`） |
| 一個區域一個費率（2b5b，沿用未評估） | 區域與費率一對一，少一張表 | 不成立：賣家需要同時提供超商與宅配、平信與快遞這類寄法，每加一種型別就要多一個可為空的欄位 | Shopify 的一個 shipping zone 有多個 rate、買家在結帳選一個（`CartDeliveryOption`）；WooCommerce 同（ADR S10） | **2b5d**：`store_shipping_options`（店層級目錄，伺服器發 `option_id`，名稱可改）與 `shipping_rates` 主鍵 `(zone_id, option_id)`；型別、金額、免運門檻、運送天數在費率；每區 1–10 個、同選項一區一個；刪選項時若會讓區域沒有任何費率就拒絕，使用過的設定檔加一版 |
| 開店時自動建立一個「標準運費」選項（簡報寫「第一次建立設定檔時」） | 費率必須指到店內的選項；設定檔編輯畫面在第一次建立前就要能勾選項 | 成立；時機改在開店：設定檔建立前 client 沒有 `option_id` 可送，改成「每店至少一個」永遠成立，畫面不需要特例 | Shopify 每個 shipping profile 預設就有 General profile 與一個預設 rate（推測，依記憶） | **2b5d**：`shipping` 訂閱 `StoreOpened`，在建店的同一個交易插入一個選項（名稱取請求語系）；最後一個選項不能刪 |
| 免運門檻規則：門檻大於 0 且運費大於 0 | 門檻等於 0 等於永遠免運、運費等於 0 時門檻沒有意義 | 成立 | 免運條件是「訂單小計達到門檻」，沒有運費就不需要免運條件（Shopify 的免運費率同為門檻語意，推測） | 沿用，存檔時驗證；`QuoteRate` 以小計大於或等於門檻判定 |
| `shipping_profiles`、`shipping_zones`、`store_shipping_options` 的 BIGINT IDENTITY 主鍵 | 單一資料庫內產生、不重複的識別；`profile_id` 另被 `catalog.products.shipping_profile_id` 引用 | 成立 | 應用層產生的 UUIDv7 | 照搬：換 uuid 屬於階段 C（架構修正計畫步驟 9 的共同做法） |
| 關店或退場後設定列留著（拿掉 `store_id` 外鍵後沒有任何清除路徑） | 列不含個人資料；重新營業要沿用原本的運費設定 | 成立：只有區域名稱、地區代碼、選項名稱、金額與天數；店家列本身不刪除 | Shopify 停用商店後保留設定供重新啟用（推測，依記憶，未查證） | 保留，不建清除 job；設定列若開始存個人資料（例如寄件地址）就要進清除流程 |
| 存設定檔時刪掉所有區域再重寫（`zone_id` 每次更新都換新） | 區域、成員、費率沒有 `shipping` 之外的引用，也不在對外契約裡 | 成立：`api/` 與訂單快照只帶區域名稱，不帶 `zone_id`；更新由 advisory lock 串行並在同一交易 | 以聚合為單位整組取代（Shopify `deliveryProfileUpdate` 是增刪改清單，推測，依記憶） | 沿用整組重寫；出現要長期引用某個區域的需求時改成逐區 upsert |
| `shipping_rates` 只有主鍵 `(zone_id, option_id)` 的索引 | 依 `option_id` 的查詢不掃整張表 | 不成立：選項列表的區域計數、刪選項前的檢查、受影響設定檔的版本遞增與 `ON DELETE CASCADE` 都用 `option_id` 找費率 | 外鍵的參照欄位建索引 | 加 `shipping_rates_option_id_idx` |
| 以 `option_id`、`profile_id` 的大小當顯示順序 | 清單、費率與報價的順序要固定 | 不成立：ID 改為 uuid，大小不代表建立順序 | 排序用明確的欄位，ID 不當時間（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md` D2） | 清除計畫步驟 7：兩張表加 `position`，規則見模組規格 |
