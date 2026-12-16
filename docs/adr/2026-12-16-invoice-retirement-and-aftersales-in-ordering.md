# 發票整個退場、售後主線併入 ordering：B8 前退場 invoice-service，B8／B9 合成一個階段

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-16） |
| 領域 | architecture |
| 日期 | 2026-12-16 |
| 影響範圍 | `backend/services/invoice-service`、`backend/api/proto/invoice`、`backend/internal/legacy/invoiceservice`、`backend/internal/legacy/bizcalendarrelay`、gateway 發票路由、website 與 admin 的發票畫面、seller 的發票權限值；`backend/services/java/order-service`、`backend/services/java/aftersales-service`、`backend/internal/legacy/{orderservice,paymentserver,paymentrelay,couponserver,couponconsumer}`；未來的 `backend/internal/modules/ordering` |
| 相關 | 取代 `docs/adr/2026-09-18-invoice-service-architecture.md`；修訂 `docs/adr/2026-10-27-general-ecommerce-scope-cut.md`；單體 ADR `docs/adr/2026-12-06-go-modular-monolith-consolidated.md`；主計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md` 的 A5、B8、B9 |
| 簡報 | 本機 scratchpad 的 `b8-brief.md` 與兩輪審查（未進版控）；本檔已收錄其基線、選項與量測 |

## 脈絡

B8 要把 Java order-service 改寫成 Go `ordering` 模組。開工盤點（dev `afc5717c8`）發現兩個會決定階段切分的依賴：訂單在付款、取消、退款時呼叫發票（舊 Go invoice-service，原 A5 才搬），Java aftersales-service（原 B9 才搬）又以 gRPC 查訂單、改訂單狀態。

約束：

- external：無。系統從未上線，沒有使用者、資料或供應商契約要相容。
- inherited，仍成立：CI `backend-proto-generated-diff.yml` 要求 Java proto 副本與 `backend/api/proto` 一致；主計畫「模組完成的定義」要求仍有 Java 呼叫方的 proto 保留並移到 `backend/internal/legacy/`。Java order-service 有 7 個檔（2 main、5 test）在編譯期依賴 invoice proto，在 B8a 刪除 Java 之前這條成立。
- inherited，不再成立：「台灣電子發票是範圍內功能」。Will 2026-12-16 決定不做，作品集收款是 Stripe sandbox。「aftersales 是獨立服務所以是獨立模組」只是舊的部署切分。「B9 之後才搬售後」與「A5 之後才搬發票」是我們自己的計畫分段，不是限制。

業界基線：
- 發票：不需要發票的市場或範圍就不建發票子系統；需要時是訂單付款／退款事件驅動的下游模組。
- 售後：退貨、取消、退款是訂單聚合底下的子實體，與訂單共用狀態機。Medusa 的 Return、Claim、Exchange 屬 Order 模組並綁定 order（<https://docs.medusajs.com/resources/commerce-modules/order/return>）；Shopify Admin API 的 `Return`、`Refund` 掛在 `Order` 底下（<https://shopify.dev/docs/api/admin-graphql/latest/objects/Return>）；Saleor 的退貨與退款是 order 的 grant refund／return 流程。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 發票範圍 | **A 整個退場，不改寫成模組；A5 取消** | 之後要做電子發票時從零設計 | ✓ |
| | B 改寫成單體模組（原 A5） | 搬移非測試 Go 46,755 行（手寫約 3.46 萬）、75 支 RPC，換一個 Will 不要的功能 | ✗ |
| 退場時機 | **c B8 前單獨退場；Java 編譯依賴的 2 支內部 RPC（`ResolveOrderInvoiceModeInternal`、`ValidateOrderInvoiceInputInternal`）縮成約 110 行的 proto，移到 `backend/internal/legacy/proto/invoice`，B8a 隨 Java 刪** | 丟棄工：縮小 proto、`gen-java-proto.sh` 2 行、workflow 約 2 行，B8a 刪 | ✓ |
| | a 併入 B8a，與刪 Java order-service 同一步 | 零丟棄工；B8a 刪除面從 Java 18,251 行加上發票 46,755 行，B8 整個設計期帶著發票死程式 | ✗ |
| | b B8 前退場，Java 端拿掉發票呼叫 | 7 個 Java 檔的修改到 B8a 整包丟 | ✗ |
| 售後邊界 | **A 售後主線併入 ordering；B8／B9 同一階段，分 B8a（結帳到完成）、B8b（取消、退貨、退款），不寫轉接；B8a 到 B8b 間本機售後不可用** | 間隔期無法用售後做其他驗證；賣家首頁「進行中售後」計數回 0 | ✓ |
| | B 併入 ordering，間隔期保留 legacy orderserver 轉接給 Java aftersales | 轉接（server 2 支、client 4 支）到 B8b 整份丟 | ✗ |
| | C 售後獨立成 `aftersales` 模組（原 B9） | ordering 要查「有無進行中售後」（4 支呼叫）、售後要改訂單狀態，兩模組互相依賴，需改成事件或反轉介面才打得斷 | ✗ |

## 決定

- **D1** 不做台灣電子發票。invoice-service、`backend/api/proto/invoice`、`internal/legacy/invoiceservice`、`internal/legacy/bizcalendarrelay`、gateway 發票路由、website 與 admin 的發票畫面、seller 的 `INVOICE_MANAGE`／`INVOICE_TAX_REMEDY` 一併刪除。主計畫 A5 改為取消；B8 段「發票快照移交給 invoice」「ordering→invoice 開票呼叫」刪除。
- **D2** 退場排在 B8 之前的獨立步驟；只為 Java 編譯期依賴保留縮小的 legacy invoice proto，B8a 刪 Java order-service 時一起刪。
- **D3** 售後主線（Will 2026-11-23 的作品集範圍）併入 `ordering` 模組，不建 `aftersales` 模組；B9 併入 B8，分 B8a、B8b。arch 表刪 `aftersales`、`finance` 兩列。
- **D4** B8a 同時刪除 Java order-service 與 aftersales-service，不寫 legacy orderserver 轉接；只剩這兩支服務呼叫的 `paymentserver` RPC、`paymentrelay`、`couponserver`（含補償券轉接）、`couponconsumer` 在 B8a 一起刪。`paymentserver` 的 `GetPaymentFactsInternal` 只有 invoice-service 呼叫，隨 D2 刪。
- **D5** B8a 到 B8b 間本機售後不可用、賣家首頁售後計數回 0，Will 2026-12-16 接受（比照 A7 Q1）。

## 理由

- 發票對 Will 的作品集沒有價值，改寫成模組的成本是退場的數倍；保留它只為了「計畫寫了 A5」是自設的分段。
- 時機選 c 不選 a：多付約 110 行加 4 行設定的丟棄工，換到 B8 設計與實作期間 repo 裡沒有發票程式，B8a 的刪除面也只剩訂單與售後本身。b 的丟棄工是 c 的數倍，被排除。
- 售後選 A：業界把售後建模成訂單的子實體；分成兩個模組會在第一天就形成依賴循環，要用事件或反轉介面去打斷一個本來不該存在的邊界。B 的轉接只服務間隔期，系統未上線，間隔期壞掉的成本只落在本機驗證，低於寫完就丟的轉接。

## 預期結果

- B8 前的退場步驟完成後，`rg -l -i invoice backend/internal backend/services website admin` 只剩 legacy invoice proto 與其生成物；B8a 完成後為零。
- `backend/internal/arch` 的模組表沒有 `invoice`、`aftersales`、`finance`。
- B8b 完成後，取消、退貨、退款在 `ordering` 單一狀態機內，退款經 payment `CreatePaymentRefund`（`RequestKey` 冪等），券補償同 transaction 呼叫 coupon。

## 撤銷條件

- 需要開台灣電子發票：以單體模組從零設計，不取回舊 invoice-service。
- 加入平台仲裁、客服工單或跨訂單的申訴累計等不屬於單一訂單的不變量：重評是否抽出獨立的 `disputes` 模組。
- 刪除 invoice-service 後本機 Java 結帳失敗（執行期 fail-open 推論錯）：D2 改為在 Java 端拿掉呼叫。

## Followup

- 執行步驟寫在 B8 子計畫與主計畫 A5、B8、B9 段。
