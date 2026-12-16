<!-- 快照 commit afc5717c8（branch dev）；唯讀盤點，未改 repo、未跑測試、未起容器、未做 git 操作；產生器在 _gen/*.py -->
# B8 ordering 舊系統盤點 summary

## 各檔列數
| 檔 | 列數 |
|---|---|
| rpc.csv | 34（rpc-servers.csv 的 order-service 34 列；proto 實作 29，5 列不在 proto） |
| rest.csv | 17 |
| tables.csv | 13（12 張現存表＋flyway_schema_history） |
| events.csv | 54 |
| schedulers.csv | 22 |
| outbound.csv | 28 |
| codemeta.csv | 41 |
| tests.csv | 10（Java `*IT.java`，共 72 個 @Test） |
| defects.md | 19 條（D-1…D-19） |
| deferred.md | 173 條（64 檔，依檔去重） |

CSV 第一行是 `#` 開頭的註解（快照 commit 與產生指令），讀取時要略過。

## 需要 Will 決定的取捨（只列改範圍、對外契約、資料模型或成本者；題 1、2、3、7 已由 ADR 2026-12-16 兩份決定，其餘題由 ordering-b8 的 D1、D4、D5、D6、D10、D11 回答（D8 未決），回填留到計畫步驟 12）
1. 已決（ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D1、D2）：不做台灣電子發票，invoice-service 整個退場，不建 invoice 模組、不移交快照表、不寫 legacy relay；退場是 B8 前的獨立步驟（計畫步驟 1）。
2. 已決（同 ADR D3、D4）：B8a 同時刪除 Java order-service 與 aftersales-service，不寫 legacy orderserver 轉接；只剩這兩支服務呼叫的 legacy 介面一併刪。
3. 已決（invoice-retirement ADR D3；賣家取消限未出貨、必填原因、全額退款：`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D13）：seller_cancellations 歸 ordering，不經 B9 aftersales。
4. 結帳模型：維持「先建單再付款」或改伺服器端結帳紀錄（無 Redis）；CheckoutValidate 是否與 Preview 合併；多店結帳與 coupon 以結帳群組鎖。
5. 銷量（sales_count）口徑：付款即累計（Java 現況）或訂單完成（規格寫法）；影響 catalog 排序資料（D-6）。
6. 狀態機：54 DELIVERY_FAILED_NO_REFUND 保留或退役；逾期未出貨取消與自動完成的天數；是否保留 aftersales payout hold（撥款前申訴窗）語意。
7. 已決（`docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D7）：fulfillment_mode、commerce、collection、invoice_model、policy_version 全刪，OrderPolicySnapshotPersistenceIT 退役。
8. ListAbnormalOrdersForAdmin（異常訂單）新定義，以及 refund_total_amount 與後台資金流水改讀 payment 後的後台詳情內容。
9. order_no 新方案（D-15）與 RFQ 非目錄商品（sku_id NULL）在新 schema 是否仍支援。
10. 0 元訂單是否由 ordering 直接標為已付款（Java 靠 PaymentMethod ZERO_AMOUNT 事件路徑）。

## aftersales-service 的盤點

在 `aftersales/`（`aftersales/summary.md` 有列數與產生指令），由計畫步驟 2 產出。

## 未驗證／未查到
- 未查到：external-systems.csv 無 order-service 列；cart 與 media 的 gRPC server 在單體與 compose 都找不到（outbound.csv 據此標「否」，已用 rg 查，但沒有啟動環境驗證）。
- 未驗證：INTERNAL_AUTH_MODE 的正式環境預設值（D-11 只看到本機 compose 預設寬鬆）。
- 未列舉：gateway 測試與其他 Go 程式對 order_client 的測試呼叫；Flutter App 是否呼叫訂單端點（App 凍結，未查）；website `app/api/seller` 代理路由（未逐一檢視）。
- 未對應：62 個 `*Test.java` 單元測試沒有逐一列入 tests.csv（計畫要的是 IT 對照表）；未查到任何訂單的 characterization 測試（只看到 media 的），計畫要求出貨前先寫，未驗證是否存在。
- 部分行號來自讀檔時的記錄，rest.csv、rpc.csv、tables.csv 的路由與呼叫行號已以 `nl`／`rg -n` 抽查校正，events.csv 與 outbound.csv 的行號只抽查約三分之一。
- deferred.md 是關鍵字命中行去重，未逐條重讀上下文；少數行是標題或背景，不是延後項本身。
- defects.md 全是靜態閱讀的結論，沒有執行重現；D-4 的重複付款是否已被 payment 層擋住未確認。
- CodeMeta 的「擁有者」標記還沒做（B8 交付物），codemeta.csv 只給去向建議。
