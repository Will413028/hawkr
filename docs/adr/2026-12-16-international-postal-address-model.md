# 地址改用國際通用模型，台灣代碼表降為台灣的地區資料

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-16） |
| 領域 | contract |
| 日期 | 2026-12-16 |
| 影響範圍 | `api/hawkr/common/v1alpha1/postal_address.proto` 與所有引用它的 proto；`backend/internal/platform/twaddr`、`backend/pkg/twaddr`；`backend/internal/modules/{buyer,seller,procurement}`、未來的 ordering；運費規則（`QuoteStoreShippingFee`）；`packages/hawkr-twaddr-ts`；website、admin |
| 相關 | 取代 `docs/adr/2026-10-04-address-town-code.md`；起因 `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` |

## 脈絡

2026-10-04 的 ADR 把地址定成「台灣的內政部 8 碼鄉鎮市區代碼加明細」，前提是平台只服務台灣。B8 決定 RFQ 詢價要帶收件地址時，Will 指出平台不是台灣專用（2026-12-16）。現在代碼綁在共用地址訊息、buyer 收貨地址、seller 店家與 KYC 地址、店家所在地與運費規則上（`rg -l -i twaddr` 68 個檔，2026-12-16）。

約束：
- inherited，不再成立：「只服務台灣」。Will 2026-12-16 推翻。
- inherited，仍成立：顯示文字在呈現層，API 只傳識別（多語系 ADR `2026-12-06-multi-locale-architecture-consolidated.md`）；參考資料由單一來源生成到各平台。
- external：無正式資料（系統未上線），既有地址列可由 migration 重建。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **基準：國際通用地址結構——`region_code`（ISO 3166-1 alpha-2）、`administrative_area`、`locality`、`postal_code`、`address_lines`、收件人；各國的必填欄位、格式與驗證由資料驅動（Google AIP `google.type.PostalAddress`、Google libaddressinput、Shopify／Stripe 的地址欄）** | 全平台地址欄位、契約與 client 表單重做；運費規則改成依國家與地區 | ✓ |
| 維持台灣代碼為模型，只在 RFQ 用別的形狀 | 平台同時有兩套地址模型 | ✗ |
| 維持台灣代碼為模型，日後要擴國時再改 | 擴國時要改的面更大，且 RFQ 這次就要寫新欄位 | ✗ |

## 決策

- 共用地址訊息改成國際結構（國家、行政區、城市、郵遞區號、地址行），對齊 `google.type.PostalAddress` 的語意；儲存同一組欄位。國家必填。
- 台灣地址的行政區與城市選單、驗證與郵遞區號推導，用 twaddr 的資料當「台灣的規則」；twaddr 不再出現在資料模型或契約的欄位名稱上。其他國家依各自規則驗證，沒有規則的國家只驗必填與長度。
- 運費規則、店家所在地與詢價的粗粒度位置，改以國家加行政區（必要時加城市或郵遞區號）表示。
- 2026-10-04 ADR 的「代碼表只增不刪」與「單一來源生成 client 對照表」仍適用於 twaddr 這份台灣資料。

## 後果

- 取捨：一次動到 buyer、seller、procurement、運費與兩個 web client，換來單一地址模型；未上線，現在改最便宜。
- 台灣以外國家的驗證規則先只做必填與長度，有實際市場時再補該國資料。
- 重新評估：若決定只做台灣，回到代碼模型的成本是改一次欄位，不必回退本 ADR 的結構（台灣是其中一個國家）。

## Followup

- 計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 新增「地址模型國際化」步驟（排在步驟 3 前），先盤點所有消費端。

## 修訂：配送範圍、賣家國家、行政區的值與公開位置（2026-12-16，Will 決定）

脈絡：計畫步驟 2a 盤點時發現本 ADR 沒寫的四個取捨：運費設定 `seller.shipping_fee_settings` 沒有地點維度，「配送限台灣本島」只存在凍結的 CodeMeta `ShippingArea`；賣家 KYC 依台灣統編與商工登記查詢；`administrative_area`、`locality` 的值未定；公開店家資料傳 `town_code`。

決策：
- **A1 配送範圍**：每店宣告可寄送範圍，清單每筆是 `region_code`，可加 `administrative_area` 收窄；一店一組運費（現行固定運費、免運門檻、處理天數不變）；收件地址不在範圍內時結帳拒絕。平台設定可開放的國家，現在只有 `TW`。不做依區分級的運費（Shopify shipping zones），觸發條件：出現跨國或離島分價的賣家。
- **A2 賣家國家**：本階段只收台灣賣家；店家與 KYC 地址也存國際欄位，`region_code` 限 `TW`。外國賣家需要另一套 KYC 與 Stripe 帳戶國家，另案。
- **A3 欄位值**：有平台資料集的國家，`administrative_area` 與 `locality` 存資料集的穩定鍵——台灣是 twaddr 的縣市 5 碼與鄉鎮市區 8 碼；沒有資料集的國家存使用者輸入的文字。顯示名稱在呈現層由資料集推導（多語系 ADR）。`postal_code` 台灣由伺服器依 twaddr 推導，不由使用者填。
- **A4 公開位置**：`PublicStore`、`StoreCard` 以 `region_code`、`administrative_area`、`locality` 取代 `town_code`；「附近店家」只對 `TW` 生效。

考慮過的方案與取捨見計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 2a 的決定簡報；不採用：依區分級運費、現在就收外國賣家、`administrative_area` 存名稱（`google.type.PostalAddress` 原義，違反多語系 ADR）或 ISO 3166-2（台灣鄉鎮無對應標準碼）、公開位置只到行政區。

## 修訂：運費區取代 A1 的範圍清單與擋離島（2026-12-16，Will 決定）

> 本段（A5）已被 `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` 取代（Will 2026-12-17）：區域改由賣家在運送設定檔內自訂，金額帶幣別。

脈絡：A1（一店一組運費＋可寄送範圍）的範圍只到行政區，表達不了鄉鎮層級的離島，而 fulfillment ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 的 D2 補充要求擋離島；兩者是同一個「不做物流定價」簡化的配套。業界基準是平台定義區域、賣家逐區開關與計價：Shopify shipping profile 的 zones、Etsy shipping profile 的目的地運費、Amazon 賣家自配送 shipping template 的預切區域（美國本土與阿拉斯加、夏威夷分開，等同本島與離島）。

決策（A5）：
- 平台以資料定義互斥的運費區，`internal/platform/shipzone` 依地址解析唯一區域；現在只有 `TW_MAIN` 與 `TW_ISLANDS`（澎湖、金門、連江三縣，與綠島、蘭嶼、琉球三鄉）。開放新國家時補該國區域資料。
- 每店一組處理天數，加逐區費率（固定運費、免運門檻可空）；沒有費率的區域不寄，目的地落在這種區域時結帳拒絕。
- 計價只做固定運費＋免運門檻：商品沒有重量資料。觸發：catalog 有重量時加依重量的費率類型。
- 購物車在知道地址前以買家預設收貨地址報價，沒有地址時不給金額。
- RFQ（QUOTE 來源）訂單不經運費區，運費由賣家在報價中填寫。

取代：本 ADR 修訂 A1；fulfillment ADR 2026-12-08 修訂的「D2 補充：只寄本島、結帳擋離島」。不採用：(a) 擋離島保留為平台規則（一開放離島或海外就要換模型，平台黑名單與賣家範圍兩套規則並存）、(b) 範圍細到鄉鎮仍一組運費（寄離島只能收本島運費）、(d) 區域只開關不分價（同 (b) 的問題）。
