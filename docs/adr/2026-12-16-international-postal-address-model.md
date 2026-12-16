# 地址改用國際通用模型，台灣代碼表降為台灣的地區資料

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-16） |
| 領域 | contract |
| 日期 | 2026-12-16 |
| 影響範圍 | `api/hawkr/common/v1alpha1/postal_address.proto` 與所有引用它的 proto；`backend/internal/platform/twaddr`、`backend/pkg/twaddr`；`backend/internal/modules/{buyer,seller,procurement}`、未來的 ordering；運費規則（`QuoteStoreShippingFee`）；`packages/hawkr-twaddr-ts`；website、admin |
| 相關 | 取代 `docs/adr/2026-10-04-address-town-code.md`；起因 `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`；計畫 `backend/docs/plans/2026-12-16-b8-ordering.md` |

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

- 計畫 `backend/docs/plans/2026-12-16-b8-ordering.md` 新增「地址模型國際化」步驟（排在步驟 3 前），先盤點所有消費端。
