# B3 fulfillment 的執行決定：出貨歸訂單、運費設定歸 seller、舊物流整段刪除不留轉接

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-24 至 2026-12-08 分次決定） |
| 領域 | fulfillment |
| 日期 | 2026-12-08 |
| 影響範圍 | `backend/internal/modules/seller`（運費設定、報價、上手任務）、`backend/internal/modules/catalog`（上架要求運費設定）、已刪的 Java shipping-service、`payuni-webhook-service`、gateway 物流路由、CodeMeta 物流值域、website 與 admin 的物流介面 |
| 相關 | 方向 ADR `2026-11-15-fulfillment-seller-managed-shipping.md`（含 2026-11-24、2026-12-08 修訂）；沿用盤點 `backend/internal/modules/seller/carryover/core-5.md`；主計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md` 的 B3（延後項）、B6、B8 |
| related-commits | `1069907af`（PR #571）、`050beb197`（PR #575）、`7d1226540`、`f5c17d46c`、`0633da75d`（PR #591）、`fa715ded1`（PR #603）、`d82766baa`（PR #605）、`762bad82d` |
| 執行計畫 | 已刪除，取回：`git show 762bad82d:./backend/docs/plans/2026-11-24-b3-fulfillment.md`；附件（`premise-review.md` P1–P6、`decision-brief.md` v1 D1–D15、`interface-inventory.md`（含 Java 既有缺陷 24 條）、`caller-inventory.md`、`client-inventory.md`、`sku-shipping-temperature-brief.md`）：`git show 762bad82d:./backend/docs/plans/2026-11-24-b3-fulfillment/<附件>` |

## 脈絡

Java shipping-service（144 檔、52 RPC、19 表）與 `payuni-webhook-service` 隨物流商退場（ADR 2026-11-15）。約束：

- external：台灣物流商多賣家模式都要簽約，不簽（ADR 2026-11-15）。
- inherited，仍成立：B8 之前結帳在 Java order；依賴方向 cart、ordering → seller（`internal/arch/modules.go`）。
- inherited，不再成立：獨立出貨模組、物流開通能力 `CapShippingSetup`、分級運費表、配送方式契約。系統從未上線，不受相容性約束。
- 業界基線：賣家自寄的出貨記在訂單底下（Etsy、eBay、Amazon 自配送、Shopee）；運費設定屬於商店（Shopify、Etsy shipping profile），結帳快照金額；介面先提示缺的前提、伺服器擋、結帳照設定收費（Etsy、eBay）。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 出貨擁有者（P1、P2） | **A 訂單（B8 ordering）擁有出貨記錄與狀態機，下游由訂單推，不反向讀出貨** | 多倉或物流回寫時要在 ordering 內加 FulfillmentOrder 層 | ✓ |
| | B 獨立 fulfillment 模組 | 兩份狀態靠事件同步，正是 Java 缺陷來源；invoice 依賴形成環 | ✗ |
| B3–B8 空窗（P3） | **A 刪掉 Java 端所有依賴 shipping 的程式，訂單停在已付款，結帳運費 0** | 空窗期無法示範完成與轉帳 | ✓ |
| | B Java 最小補丁推到 DELIVERED；C 完整轉接 | 在 B8 會刪的程式上加功能 | ✗ |
| 運費設定形狀（P4） | **A 每店一份：固定運費、可空免運門檻、處理天數 1–7；純函式報價** | 不能依商品分費率 | ✓ |
| | B 多份設定加商品引用（Etsy） | 多一組 UI 與 catalog 參照，台灣單區無使用情境 | ✗ |
| 物流 port（P5） | **A 延後到決定上線並簽約** | 現在不展示 port | ✓ |
| | B 在 B8 做最小 port | 沒有生產使用者 | ✗ |
| 物流開通能力（R6、R6 修訂） | **A 刪 `CAP_SHIPPING_SETUP`，寫入用 `CAP_STOREFRONT_WRITE`，上手任務伺服器推導 `SHIPPING_FEE`，商品轉 ACTIVE 要求已設定運費，不建預設運費** | 賣家上架前多一步 | ✓ |
| | B 改名為「運費設定已填」能力（R6 初版）；C 平台預設運費（Amazon） | B 把可選前提塞進授權；C 賣家不知情地吸收運費 | ✗ |
| 運費前提的把關層（R6b） | **A 介面提示＋伺服器擋（B3），結帳收費寫進 B8 驗收** | 空窗期 Java 結帳仍收 0 | ✓ |
| | B 只在結帳擋（Shopify） | 買家結帳才失敗 | ✗ |
| SKU 配送方式（R9） | **A 保留賣家端 SKU 配送方式，只刪即時報價；結帳拿掉溫層歸 B6，須在 B4 D10 之前** | B6 前仍有溫層欄位 | ✓ |
| | B 全刪 | Java 結帳以溫層交集，新商品結不了帳 | ✗ |
| 配送範圍與履約模式（R10） | **A 只寄本島，B8 結帳擋離島；訂單不建履約模式欄位，不補 Java migration** | 不能寄離島 | ✓ |
| | B 地區費率（本島／離島）；C 全國單一運費照收 | B 多一張表與報價輸入；C 賣家默默吸收離島差額 | ✗ |

## 決策

- **D1（P1、P2）** 出貨記錄、狀態機歸 B8 ordering；`modules.go` 刪 `fulfillment`；invoice 開票由 ordering 呼叫。
- **D2（P3）** Java shipping、`payuni-webhook-service`、Uber 與其他服務依賴 shipping 的程式直接刪，不留 stub 或轉接；B3–B8 結帳運費 0。
- **D3（P4）** `seller.shipping_fee_settings`（主鍵 `store_id`、CHECK 約束、`version` 樂觀併發），報價純函式；處理天數必填，表單初始值 3。
- **D4（P5）** 物流 port 延後。
- **D5（P6）** catalog 不存配送方式、不依賴運費設定（B4 D10 修訂）。
- **D6（R1）** 移除超商、標籤、開通、異常介面；出貨與收貨畫面歸 B8。
- **D7（R2）** 契約不帶配送方式；`ShippingMethod` 3001–3003 刪，3005 由 procurement 自己表達。
- **D8（R3）** 賣家新訂單推播綁 `order.paid`。
- **D9（R4）** 設計書改寫；4 份 Uber ADR 與免運補貼、物流財務、運費快取、結帳免運降級 ADR 標 superseded。
- **D10（R5）** `shipping_ambient.go` 由 B4 刪，B3 只帶走引用。
- **D11（R6 修訂、R6b）** 如上表；錯誤沿用 `SHIPPING_FEE_NOT_CONFIGURED`。
- **D12（R7→R8）** R7（結帳配送欄位移 B6）被 R8 撤回：client 跟隨 B3 刪後的結帳契約，與步驟 4、5 同批合進 dev。
- **D13（R9）** 如上表。
- **D14（R10）** 如上表，見 ADR 2026-11-15 的 2026-12-08 修訂。
- **CodeMeta**：只刪未被引用的物流值；仍被 Java 與 website 引用的 `ShippingStatus` 等隨 B8、B9 最後消費者刪。

## 理由

業界自寄模式把出貨放在訂單、運費設定放在商店；獨立模組與轉接的必要條件（物流商、兩份狀態）已不存在。空窗期的成本只落在從未上線的 Java 訂單，B8 整段重寫。

## 結果

- B3 完成（2026-12-08）：Java shipping、`payuni-webhook-service`、Uber、gateway 物流路由已刪；seller 運費設定與上架閘門合進 dev；`mutation/b3-2b.json` 4/4 KILLED；dev 各 workflow 除既有基線 `SellerOrderFilterIT` 外全綠。
- 收尾設計審查 1 輪：findings 3（blocking 0），修 2、記 1（報價 API 簽章於 B8 重審）。

## 撤銷條件

- 決定上線並簽物流合約，或需要多倉、第三方倉：重開 D1、D4。
- 決定支援離島或海外：重開 D14，加地區費率。
- 賣家要依商品分運費：D3 改為多份設定加商品引用。

## Followup

- 已移至主計畫 B3「B3 收尾後的延後項」與 B8、B6 段（承運商清單、退貨買家自寄歸 B9、結帳運費快照、離島擋下、報價 API 簽章、溫層、CodeMeta 殘值、`ActingStore` 測試）。
