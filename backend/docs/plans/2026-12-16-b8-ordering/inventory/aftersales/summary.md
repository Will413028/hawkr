<!-- 快照 commit 698fc36f3（git rev-parse HEAD = 698fc36f31f07ff5caf3bcccfa261a6bd38862b7，branch dev）；唯讀盤點 backend/services/java/aftersales-service；未改 repo、未跑測試、未起容器 -->
# aftersales-service 盤點 summary

範圍：Java aftersales-service，去向依 ADR 2026-12-16 invoice-retirement D3（主線併入 ordering）與 ADR 2026-12-16 ordering-b8 D3、D5、D6、D13、D14。主線只有取消、退貨、退款請求、未收到；平台仲裁與補償券一律刪除並寫理由（主計畫 B9 範圍）。格式沿用上一層 inventory。

## 各檔列數與產生指令
| 檔 | 列數 | 驗證指令 |
|---|---|---|
| rpc.csv | 25 | `grep -c ',aftersales-service,' backend/docs/plans/2026-09-24-go-modular-monolith/rpc-servers.csv` = 25；`grep -c '^\s*rpc ' backend/api/proto/aftersales/aftersales.proto` = 22（3 列不在 proto：GetRefundPageUrl、RetryPrintReturnLabel、HandleRefundPageReturn） |
| rest.csv | 18 | gateway 路由 routes_aftersales.go 14-20、26-30、36 與 routes_admin.go 13-17 共 18 條 |
| tables.csv | 10 | `grep -c 'CREATE TABLE' backend/services/java/aftersales-service/src/main/resources/db/migration/V1__init_aftersales_tables.sql` = 9，加 flyway_schema_history；migration 檔共 12 個（`ls ... \| wc -l`） |
| events.csv | 33 | 21 個 aftersales routing key 與 seller.after_sale.updated 的產生、其餘為 events.csv 內列 aftersales-service 為消費者的 key；`@RabbitListener` 在 aftersales-service main 為 0 |
| schedulers.csv | 9 | `rg -n '@Scheduled' backend/services/java/aftersales-service/src/main` = 7，加兩列 Java 沒有的缺口 |
| outbound.csv | 12 | grpc/client 目錄 6 個 client，逐方法列出 |
| codemeta.csv | 17 | 值域與錯誤碼 9001-9026 依用途分組 |
| tests.csv | 28 | 28 個測試檔，@Test／@ParameterizedTest 共 171（`rg -c '@Test\|@ParameterizedTest'` 逐檔加總，與 tests.csv 第三欄逐檔核對，0 筆不符）；Testcontainers 的 IT 4 個 |
| defects.md | 11 條 | 逐條附證據 |

Java main 原始碼 66 個檔（`find backend/services/java/aftersales-service/src/main -name '*.java' | wc -l`）。

## 去向分布（rpc.csv 25 列）
- 改寫成 ordering 的 Connect 方法：CreateAfterSaleCase、GetMyAfterSaleCases、GetAfterSaleCaseDetail、CancelAfterSaleCase、GetSellerAfterSaleCases、GetSellerAfterSaleCaseDetail、ResolveAfterSaleCase、ConfirmReturnReceipt、CancelShipment（9 列）。
- 待決：SupplementEvidence（N6）、ListAfterSaleCasesForAdmin（N7）（2 列）。
- 刪除：其餘 14 列（平台仲裁 6、內部 RPC 4、已不存在的方法 3、強制確認 1）。

## 要先看的事
1. Java 的退貨流程已走不通（defects A-1），Java 不是退貨規格；退貨與未收到以 ADR 為準，未收到在 Java 完全不存在。
2. 新增的待決問題 N1-N9 在 backend/docs/modules/ordering.md 的「待決」章節，逐條有問題、選項、建議、出處。
3. payment 的退款、移轉、建立付款方法拒絕在 transaction 內呼叫，與計畫步驟 10「同 tx 寫退款請求」衝突（N2）。

## 未驗證
- 賣家逾期不確認收貨的新規則、被拒後再申請、退貨輸入欄位：SSOT 沒寫，見 N1、N6、N9。
- 本機沒有執行任何 Java 測試；測試描述來自閱讀測試方法名稱與前幾行（推論）。
