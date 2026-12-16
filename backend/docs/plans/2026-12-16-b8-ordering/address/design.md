# 地址模型國際化：設計（步驟 2a）

決定：ADR `docs/adr/2026-12-16-international-postal-address-model.md` 與其修訂 A1–A4（Will 2026-12-16）。盤點：同目錄 `inventory.csv`（262 檔，搜尋含 snake／camel 拼法，快照 dev `0b999bcfc`，`python3 check_address_inventory.py` 檢查無空格、無漏列）。

## 1. 共用契約 `hawkr.common.v1alpha1.PostalAddress`

| 欄位 | 型別 | 規則 |
|---|---|---|
| `region_code` | string, REQUIRED | ISO 3166-1 alpha-2 大寫；必須是平台開放的國家（現在只有 `TW`），否則 `invalid_argument` |
| `postal_code` | string | `TW`：忽略請求值，伺服器依 `locality` 由 twaddr 推導（3 碼）並回傳。其他國家：選填，最多 16 字 |
| `administrative_area` | string | `TW`：twaddr 縣市 5 碼，必填。其他國家：文字，最多 100 字 |
| `locality` | string | `TW`：twaddr 鄉鎮市區 8 碼，必填，前 5 碼須等於 `administrative_area`。其他國家：文字，最多 100 字 |
| `address_lines` | repeated string | 1–2 行，每行 1–255 字；店家地址可為 0 行（現行「可只填鄉鎮市區」） |

- 不收 `recipients`、`organization`、`sublocality`、`sorting_code`、`language_code`：收件人與電話由持有地址的訊息自己帶（現行 buyer 收貨地址如此），其餘欄位沒有消費者。
- 欄位對齊 `google.type.PostalAddress` 的語意，但不直接 import 它：A3 讓 `TW` 的兩欄存代碼，語意已與原型不同，用自己的訊息避免誤用。
- update_mask 路徑仍是持有它的欄位，整個換掉。
- `StoreCard`、`PublicStore`：`town_code` 刪除，改 `region_code`、`administrative_area`、`locality` 三個 string 欄位（A4，空字串 = 沒有填或個資已清除）。
- `SellerRequirement.SELLER_REQUIREMENT_TOWN_CODE` 改名 `SELLER_REQUIREMENT_ADDRESS`，uitext 目錄同步。
- 對外語意寫進 `backend/docs/modules/{buyer,seller}` 的規格（ADR 2026-12-09），proto 不寫註解，順手刪除現有說明註解。

## 2. 驗證入口 `backend/internal/platform/postaladdr`

- `type Address struct{ RegionCode, PostalCode, AdministrativeArea, Locality string; Lines []string }`。
- `Normalize(a Address, p Policy) (Address, error)`：依國家分派規則，回傳正規化後的值（`TW` 填好 `PostalCode`）。`Policy` 只由兩個建構子產生：`ForShipping()`（收貨地址：`MinLines` 1，國家 = `EnabledRegions()`）與 `ForSeller()`（店家、KYC、商工登記結果：`MinLines` 0，國家 `{TW}`，A2）；建構子保證允許的國家是 `EnabledRegions()` 的子集。
- 國家代碼只用白名單判斷；`EnabledRegions()` 的單元測試斷言每個值都是 `golang.org/x/text/language` 的 `IsCountry()`（已在 `go.mod`，不新增依賴）。
- 平台開放的國家 `postaladdr.EnabledRegions()`：程式常數，現在只有 `TW`。開放新國家是產品決定，改常數並補該國規則或接受「只驗必填與長度」。
- 台灣規則用 `platform/twaddr`：`TownByCode`（`Town` 已帶 `CountyCode`、`PostalCode`）、新增 `CountyByCode`。twaddr 不再出現在任何 schema 欄位名或契約上。
- 錯誤以 `apperr` 的 invalid argument 回傳，欄位路徑用 proto 欄位名（`address.locality` 等），讓 client 標錯欄位。

## 3. 各模組 schema（新 migration 由 atlas diff 產生，舊 migration 不改）

共同欄組：`<前綴>region_code TEXT`、`postal_code TEXT`、`administrative_area TEXT`、`locality TEXT`、`address_line1 TEXT`、`address_line2 TEXT`（契約的 `address_lines` 上限 2 行，固定兩欄比陣列加自訂 function 簡單，同 Stripe `line1`／`line2`），CHECK：

- `region_code ~ '^[A-Z]{2}$'`；
- `region_code <> 'TW' OR (administrative_area ~ '^[0-9]{5}$' AND locality ~ '^[0-9]{8}$' AND left(locality, 5) = administrative_area AND postal_code ~ '^[0-9]{3}$')`；
- `address_line1`、`address_line2` 各為 NULL 或 1–255 字；`address_line2 IS NULL OR address_line1 IS NOT NULL`；收貨地址 `address_line1 NOT NULL`。

| 表 | 現欄 | 新欄 | 另加 |
|---|---|---|---|
| `buyer.shipping_addresses` | `town_code`、`address_detail` | 共同欄組，NOT NULL（`address_line2` 可空） | — |
| `seller.stores` | `town_code`、`address_detail`（可空） | 共同欄組，可空整組（國家、行政區、城市全空或全有；地址行可空） | `region_code = 'TW'`（A2）；個資清除把整組設 NULL |
| `seller.kyc_applications` | `company_town_code`、`company_address_detail` | `company_` 前綴的共同欄組 | `company_region_code = 'TW'` |
| `seller.kyc_registration_checks` | `town_code`、`address_detail` | 共同欄組（登記查回的地址拆解結果，可空整組） | `region_code = 'TW'`；比對改比 `(region_code, locality)`；`twaddr.Split` 拆出的結果由 `postaladdr` 正規化 |
| `seller.store_ship_to_regions`（新，A1） | — | `store_id`、`region_code`、`administrative_area`（NULL = 全國） | `UNIQUE NULLS NOT DISTINCT (store_id, region_code, administrative_area)`；`region_code` 須在開放國家內（app 層） |

依賴索引的 `exposure.sql`、`purge.sql`、`objects.sql`（公開店家投影）跟著改欄位。

## 4. 配送範圍與運費（A1）

- 賣家設定運費時一併設定可寄送範圍（至少一筆）；`SetShippingFeeSettings` 的 Connect 請求加 `repeated ShipToRegion ship_to`（`region_code`、`administrative_area`），版本號沿用現有 `version`。
- `QuoteStoreShippingFee(ctx, storeID, subtotal, dest postaladdr.Address)`：先檢查目的地是否在範圍內（同國且 `administrative_area` 為 NULL 或相等），不在時回 `DESTINATION_NOT_SERVED`（新 `ErrorReason`），再算運費。N4 的回傳（處理天數、規則版本）不變，由步驟 3 加。
- 計畫前提「配送限台灣本島」改寫為「平台只開放 `TW`；店家宣告可寄送範圍；不分區計價」。現有店家的 dev seed 預設 `TW` 全國。
- 設定可寄送範圍的賣家畫面是新 UI，照 AGENTS.md UI 規則先給 Will 確認（2b5 停止條件）。

## 4a. 未決：擋離島與配送範圍的關係

計畫步驟 3 與 fulfillment ADR 2026-11-15 的 2026-12-08 修訂 D2（B3 R10）要求結帳擋離島，理由是固定運費讓賣家默默吸收離島差額；A1 的範圍只到行政區，表達不了鄉鎮層級的離島（綠島、蘭嶼、琉球）。交 Will 拍板（計畫決定 A5），擋住 2b5 與步驟 3。

## 5. Client

- 買家收貨地址表單：國家欄（現在只有台灣，單一選項時不顯示選單，版面不變）；`TW` 時沿用現有縣市／鄉鎮選單（`TownFields`）送代碼，地址行一欄。顯示名稱由 `@hawkr/twaddr` 推導。現在沒有畫面顯示國家名稱，不新增目錄鍵；開放第二個國家時用 `Intl.DisplayNames`（CLDR），不手寫鍵。
- 店家、KYC 表單同上，國家固定台灣不顯示。
- 公開店家位置：`region_code = 'TW'` 時用 twaddr 顯示「縣市鄉鎮」；其他國家顯示原文字；「附近店家」只對 `TW` 生效。
- admin 店家明細與列表只改欄位對應。

## 6. 不變的部分

- twaddr 的資料、生成流程與「代碼只增不刪」（2026-10-04 ADR 仍適用的兩條）。
- 收貨地址的筆數上限、預設地址規則、店家個資清除的時點。
- `@hawkr/twaddr` 套件名不變（它就是台灣資料集）。
