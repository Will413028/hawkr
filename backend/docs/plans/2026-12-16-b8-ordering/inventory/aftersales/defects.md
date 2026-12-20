<!-- 快照 commit 698fc36f3（branch dev）；唯讀盤點 backend/services/java/aftersales-service；每條附證據行，推論標「推論」 -->
# aftersales-service 的缺陷與反常（唯讀盤點）

P = backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales

| 編號 | 缺陷 | 證據 | 對新設計的影響 |
|---|---|---|---|
| A-1 | 退貨流程在 Java 已走不通：RETURN_REFUND 決議回 INVALID_PARAM，把案件推進到 RETURN_PENDING 的 `markReturnPending` 在 main 程式碼沒有呼叫方（只有一個測試以 `never()` 驗證），所以 RETURN_PENDING 之後的狀態（待寄回、運送中、已送達）都到不了 | P/service/AfterSaleResolutionService.java:84；P/mapper/AfterSaleCaseMapper.java:304；backend/services/java/aftersales-service/src/test/java/io/github/will413028/hawkr/aftersales/service/AfterSaleResolutionServiceTest.java:144；`rg -n 'markReturnPending\(' backend/services/java` 只有這三處 | Java 不是退貨流程的規格來源，退貨狀態機以兩份 ADR 的 D3、D5、D6 為準；退貨的測試不能照搬 |
| A-2 | `CASE_RETURN_APPROVED` 事件型別只有常數，沒有發布處 | backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/AfterSalesEventType.java:15；`rg -n 'CASE_RETURN_APPROVED' backend/services/java` 只有常數與 MqConstants.java:158 | 新「退貨同意」事件是新增的（events.csv ReturnApproved） |
| A-3 | 內部 RPC（HasActiveCase、CancelActiveCaseOnConfirmReceipt、GetOrderPayoutHold、GetSellerCaseClassification）沒有 requireAccountType／isInternalCall 檢查；與 order inventory D-11 同類 | P/grpc/AfterSalesGrpcService.java:1189-1346 | 隨 B8a 刪除，不寫轉接 |
| A-4 | 退款單號 = case_no + "-" + retry_count，重試換號，不是冪等鍵（推論：同一案件重試時 payment 端看到的是不同退款，若前一次其實已成功會重複退） | P/scheduler/RefundTaskWorker.java:127-131 | 新設計用子實體 UUID 當 RequestKey，payment 以同鍵不同金額拒絕（payment/internal/charge/refund.go:106） |
| A-5 | 案件編號 = "A" + TSID % 1e9，與訂單編號同一個取模撞號缺陷（order defects 的訂單編號條目） | P/service/AfterSaleCaseService.java:94 | 子實體只用 UUIDv7，不另產使用者可見編號 |
| A-6 | 建案前置條件綁 DELIVERED 與送達後 60 小時；DELIVERED 在 D3 退役 | P/service/AfterSaleCaseService.java:49-51,74-81 | 前置改為「已出貨且未完成」（D5） |
| A-7 | 被拒（REJECTED，狀態 60）的案件仍佔住「每單一筆未結案」的 partial UNIQUE，買家只能走申訴；申訴在新設計不做 | backend/services/java/aftersales-service/src/main/resources/db/migration/V1__init_aftersales_tables.sql:89-90、V4__add_status_71_to_active_index.sql（排除 50、70、71） | N1 已決：結案後（被拒、撤回、逾期視為撤回）完成前可再申請；partial UNIQUE 只涵蓋 `('REQUESTED','APPROVED','SHIPPED_BACK')` |
| A-8 | 本機 aftersales-service 無法完整運作：media（9937）沒有服務；order-service gRPC 目標（9915）是 Java order-service 同樣在 B8 刪除（推論，依 order defects D-2） | backend/services/java/aftersales-service/src/main/resources/application.yml:63-75 | 無；整包刪除 |
| A-9 | `rpc-calls.csv`／`rpc-servers.csv` 仍列 aftersales-service 的 Shipping、AckAtmRefundAccepted 呼叫與 GetRefundPageUrl、RetryPrintReturnLabel、HandleRefundPageReturn 三個方法，但 proto 與 Java 都已無 | backend/docs/plans/2026-09-24-go-modular-monolith/rpc-servers.csv（25 列 vs proto 22 個 rpc）；aftersales-service 的 grpc/client 目錄只有 Buyer、Coupon、Media、Order、Payment、Seller 六個 client | 計畫附件是舊快照；以本盤點為準 |
| A-10 | aftersale_audit_logs 只寫不讀 | `rg -n 'auditLogMapper' backend/services/java/aftersales-service/src/main` 只有 AfterSaleAuditService.java:43 的 insert | tables.csv 該表刪除 |
| A-11 | 賣家逾期未回應的處理是「自動拒絕或升級平台」，D6 改為「視為同意」，語意相反 | P/scheduler/CaseProcessTimeoutWorker.java:44-126；P/config/AfterSalesProperties.java:19-24 | 不能沿用 Java 的逾期語意，測試要重寫 |
