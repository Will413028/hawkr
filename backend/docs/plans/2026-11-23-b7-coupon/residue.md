# B7-5d coupon 殘留盤點

以下命令皆從 repository root 執行。C1–C13 與 `client-inventory.md` §7 的逐列 rg 命令均在此重跑；額外展開命令用來列出計數背後的檔案與欄位。exit 1 且無輸出表示 rg 無匹配；經管線的計數則照原始 stdout 記錄。

## C1–C13

### C1

命令：

```sh
rg -il coupon backend/gateway --glob '*.go' | wc -l
```

結果（exit 0）：

```text
       4
```

### C2

命令：

```sh
rg -i coupon backend/gateway --glob '*.go' --glob '!*_test.go' | wc -l
```

結果（exit 0）：

```text
      22
```

### C3

命令：

```sh
rg -il coupon backend/internal backend/cmd --glob '*.go' --glob '!**/gen/**' --glob '!*_test.go' --glob '!**/codemeta/**' | wc -l
```

結果（exit 0）：

```text
      55
```

### C4

命令：

```sh
rg -n 'CouponServiceGrpc' backend/services --glob '*.java' --glob '!**/target/**'
```

結果（exit 0）：

```text
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/client/CouponGrpcClient.java:38:        var stub = grpcStubFactory.blocking("coupon", CouponServiceGrpc::newBlockingStub)
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClient.java:41:    private final CouponServiceGrpc.CouponServiceBlockingStub couponStub;
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClient.java:44:        this.couponStub = grpcStubFactory.blocking("coupon", CouponServiceGrpc::newBlockingStub);
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java:6:import io.github.will413028.hawkr.coupon.grpc.CouponServiceGrpc;
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java:34:    private CouponServiceGrpc.CouponServiceBlockingStub stub;
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java:39:        stub = mock(CouponServiceGrpc.CouponServiceBlockingStub.class);
```

### C4b

命令：

```sh
rg -il coupon backend/services/java/cart-service --glob '*.java'
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### C4c

命令：

```sh
rg -il coupon backend/services/java --glob '*.java' --glob '!**/target/**' --glob '!coupon-service/**' --glob '!shared/**' | wc -l
```

結果（exit 0）：

```text
      71
```

### C5

命令：

```sh
rg -n "app/coupons|coupon_templates|admin/coupons|coupon_quotas" website --glob '!node_modules' --glob '!.next' | wc -l
```

結果（exit 0）：

```text
       0
```

### C6

命令：

```sh
rg -n "app/coupons|coupon_templates|admin/coupons|coupon_quotas" admin --glob '!node_modules' --glob '!.next' | wc -l
```

結果（exit 0）：

```text
       7
```

### C7

命令：

```sh
rg -n "app/coupons|coupon_templates" buyer-app/lib --glob '!*.g.dart' | wc -l
```

結果（exit 0）：

```text
       0
```

### C8

命令：

```sh
rg -n "app/coupons|coupon_templates|admin/coupons" seller-app/lib --glob '!*.g.dart' | wc -l
```

結果（exit 0）：

```text
       0
```

### C9

命令：

```sh
rg -n -i coupon packages --glob '!node_modules' | wc -l
```

結果（exit 0）：

```text
     865
```

### C10

命令：

```sh
rg -n "couponTemplateId" website buyer-app/lib seller-app/lib admin --glob '!node_modules' --glob '!.next' --glob '!*.g.dart' | wc -l
```

結果（exit 0）：

```text
      14
```

### C11

命令：

```sh
rg -n 'operationId' backend/api/openapi/openapi.yaml | rg -i coupon
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### C12

命令：

```sh
rg -c -i coupon backend/api/openapi/openapi.yaml
```

結果（exit 0）：

```text
9
```

### C13

命令：

```sh
rg -n 'CouponServiceGrpc|pb/coupon|proto/coupon' backend --glob '*.go' -l | rg -v 'pb.go'
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

## 計數展開

### C1 files

命令：

```sh
rg -il coupon backend/gateway --glob '*.go'
```

結果（exit 0）：

```text
backend/gateway/internal/handler/order.go
backend/gateway/internal/handler/aftersales.go
backend/gateway/internal/handler/checkout.go
backend/gateway/internal/middleware/logger.go
```

### C2 lines

命令：

```sh
rg -n -i coupon backend/gateway --glob '*.go' --glob '!*_test.go'
```

結果（exit 0）：

```text
backend/gateway/internal/middleware/logger.go:82:	"caseno": {}, "checkoutid": {}, "coupontemplateid": {}, "eshipid": {},
backend/gateway/internal/middleware/logger.go:106:	"couponamount": {}, "couponcount": {}, "couponminspend": {},
backend/gateway/internal/handler/aftersales.go:31:	CouponAmount         string `json:"couponAmount"`                      // 優惠券金額（resolutionType=4 時必填）
backend/gateway/internal/handler/aftersales.go:32:	CouponMinSpend       string `json:"couponMinSpend"`                    // 優惠券門檻（resolutionType=4 時必填）
backend/gateway/internal/handler/aftersales.go:33:	CouponMessage        string `json:"couponMessage"`                     // 優惠券說明
backend/gateway/internal/handler/aftersales.go:151:	CouponAmount      string `json:"couponAmount"`
backend/gateway/internal/handler/aftersales.go:152:	CouponMinSpend    string `json:"couponMinSpend"`
backend/gateway/internal/handler/aftersales.go:153:	CouponMessage     string `json:"couponMessage"`
backend/gateway/internal/handler/aftersales.go:244:			CouponAmount:      r.CouponAmount,
backend/gateway/internal/handler/aftersales.go:245:			CouponMinSpend:    r.CouponMinSpend,
backend/gateway/internal/handler/aftersales.go:246:			CouponMessage:     r.CouponMessage,
backend/gateway/internal/handler/aftersales.go:643:		CouponAmount:         req.CouponAmount,
backend/gateway/internal/handler/aftersales.go:644:		CouponMinSpend:       req.CouponMinSpend,
backend/gateway/internal/handler/aftersales.go:645:		CouponMessage:        req.CouponMessage,
backend/gateway/internal/handler/checkout.go:287:	CouponTemplateID string                `json:"couponTemplateId"` // 使用者選擇的優惠券模板 ID
backend/gateway/internal/handler/checkout.go:307:	CouponTemplateID string                `json:"couponTemplateId"` // 使用者選擇的優惠券模板 ID
backend/gateway/internal/handler/checkout.go:645:		CouponTemplateID string                `json:"couponTemplateId"`
backend/gateway/internal/handler/checkout.go:666:		CouponTemplateId: req.CouponTemplateID,
backend/gateway/internal/handler/checkout.go:730:		CouponTemplateID string                  `json:"couponTemplateId"`
backend/gateway/internal/handler/checkout.go:758:		CouponTemplateId: req.CouponTemplateID,
backend/gateway/internal/handler/order.go:38:	CouponInstanceId    string `json:"couponInstanceId,omitempty"`
backend/gateway/internal/handler/order.go:284:		CouponInstanceId:    d.CouponInstanceId,
```

### C2 file counts

命令：

```sh
rg -c -i coupon backend/gateway --glob '*.go'
```

結果（exit 0）：

```text
backend/gateway/internal/handler/aftersales.go:12
backend/gateway/internal/handler/checkout.go:6
backend/gateway/internal/handler/order.go:2
backend/gateway/internal/middleware/logger.go:2
```

### C3 files

命令：

```sh
rg -il coupon backend/internal backend/cmd --glob '*.go' --glob '!**/gen/**' --glob '!*_test.go' --glob '!**/codemeta/**'
```

結果（exit 0）：

```text
backend/internal/app/coupon.go
backend/internal/app/modules.go
backend/internal/legacy/orderservice/orderservice.go
backend/internal/app/module_events.go
backend/internal/app/buyer_ports.go
backend/internal/app/notification.go
backend/internal/app/app.go
backend/internal/legacy/couponserver/errors.go
backend/internal/legacy/couponserver/server.go
backend/internal/legacy/catalogconsumer/rabbitmq.go
backend/internal/legacy/couponconsumer/consumer.go
backend/internal/legacy/couponconsumer/rabbitmq.go
backend/internal/arch/modules.go
backend/internal/modules/catalog/catalog.go
backend/internal/platform/lockorder/lockorder.go
backend/internal/platform/adminperm/adminperm.go
backend/internal/httpapi/buyer/membership.go
backend/internal/httpapi/buyer/ports.go
backend/internal/platform/apperr/apperr.go
backend/internal/modules/notification/vouchers.go
backend/internal/httpapi/adminauth/adminauth.go
backend/internal/httpapi/coupon/admin.go
backend/internal/modules/notification/notification.go
backend/internal/httpapi/coupon/app.go
backend/internal/httpapi/coupon/convert.go
backend/internal/httpapi/coupon/declaration.go
backend/internal/modules/coupon/admin.go
backend/internal/modules/coupon/events.go
backend/internal/modules/coupon/coupon.go
backend/internal/platform/uitext/catalog_gen.go
backend/internal/httpapi/server.go
backend/internal/modules/notification/internal/text/text_gen.go
backend/internal/modules/coupon/internal/store/campaigns.sql.go
backend/internal/httpapi/effects.go
backend/internal/modules/coupon/internal/store/expiry.sql.go
backend/internal/modules/coupon/internal/store/vouchers.sql.go
backend/internal/modules/notification/internal/registry/coupon.go
backend/internal/modules/coupon/internal/store/membership.sql.go
backend/internal/modules/notification/internal/registry/catalog.go
backend/internal/modules/coupon/internal/store/models.go
backend/internal/modules/notification/internal/model/model.go
backend/internal/modules/coupon/internal/admin/admin.go
backend/internal/modules/coupon/internal/read/read.go
backend/internal/modules/coupon/internal/qualify/qualify.go
backend/internal/modules/coupon/ports.go
backend/internal/modules/coupon/internal/membership/membership.go
backend/internal/modules/notification/internal/intake/subscribers_coupon.go
backend/internal/modules/coupon/internal/rows/rows.go
backend/internal/modules/coupon/internal/purge/purge.go
backend/internal/modules/coupon/internal/model/model.go
backend/internal/modules/coupon/internal/voucher/voucher.go
backend/internal/modules/coupon/internal/campaign/campaign.go
backend/internal/modules/coupon/internal/expiry/expiry.go
backend/internal/modules/coupon/internal/text/text_gen.go
backend/internal/modules/notification/subscriptions.go
```

### C4c files

命令：

```sh
rg -il coupon backend/services/java --glob '*.java' --glob '!**/target/**' --glob '!coupon-service/**' --glob '!shared/**'
```

結果（exit 0）：

```text
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/service/AfterSalesEventPublisher.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/service/AfterSaleResolutionService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/worker/TaskCleanupJob.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/entity/AfterSaleResolutionEntity.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/scheduler/ReturnStuckAlertScheduler.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/mapper/AfterSaleCaseMapper.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/client/CouponGrpcClient.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/worker/CouponConsumptionWorker.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/client/OrderGrpcClient.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/entity/CouponConsumptionTaskEntity.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/entity/OrderEntity.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/AfterSalesGrpcService.java
backend/services/java/aftersales-service/src/test/java/io/github/will413028/hawkr/aftersales/service/AfterSaleResolutionServiceTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/OrderExpiryCancellationService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/CouponReleaseService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/OrderService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/config/RabbitMqConfig.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/OrderGrpcService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/converter/OrderProtoConverter.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderInvoiceSnapshotInternalTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceSellerOrdersTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceDelegatedReadTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumer.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/CouponConsumptionTaskRepository.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/FinancialLogRepository.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/OrderRepository.java
backend/services/java/aftersales-service/src/test/java/io/github/will413028/hawkr/aftersales/grpc/client/CouponGrpcClientTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/worker/CouponConsumptionWorkerReleaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/worker/TaskWorkerClaimLeaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/UberOrderCreationGuardWiringTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceStorePeriodOrderStatsTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/PaymentEventHandler.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceStoreOrderStatsTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/AfterSalesCountdownConsumer.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceCancelCouponReleaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderExpiryCancellationServiceTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceBuyerIdentityTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderInvoiceSnapshotReviseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/CouponReleaseServiceTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceTestHarness.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceCreateRfqOrderTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/PaymentEventHandlerSalesOutboxTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/OrderPaidInvoiceFieldsTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/OrderPolicySnapshotChainContractTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/OrderAmountLimitConfirmTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/dto/SellerSuspensionEventPayload.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/constant/OrderConstants.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutConfirmCouponCompensationTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/repository/RepositoryOrderingSqlTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CouponNoVoucherForOrderException.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClient.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/CheckoutService.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/migration/UberDirectSchemaContractTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/service/OnboardingSettingSelectionDeterminismTest.java
backend/services/java/product-service/src/main/java/io/github/will413028/hawkr/product/mq/SellerExposureChangedConsumer.java
backend/services/java/shipping-service/src/main/java/io/github/will413028/hawkr/shipping/mapper/ShipmentAnomalyQueryMapper.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutValidatorFreeShippingTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutUberQuoteWiringTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/mapper/ShipmentAnomalyQueryMapperSqlTest.java
backend/services/java/product-service/src/test/java/io/github/will413028/hawkr/product/migration/RestrictedCategoryCodesSchemaContractTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/mapper/UberDeliveryQueryMapperSqlTest.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/mq/MqConstants.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/OrderItemStatus.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/FinancialLogType.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/AfterSaleResolutionType.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/AfterSalesEventType.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/GrpcResponseCode.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/AfterSaleAuditAction.java
backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code/helper/AfterSaleCaseStatusRules.java
```

### C4c corrected files

命令：

```sh
rg -il coupon backend/services/java --glob '*.java' --glob '!**/target/**' --glob '!**/coupon-service/**' --glob '!**/shared/**'
```

結果（exit 0）：

```text
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/service/AfterSalesEventPublisher.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/service/AfterSaleResolutionService.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/entity/AfterSaleResolutionEntity.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/scheduler/ReturnStuckAlertScheduler.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/mapper/AfterSaleCaseMapper.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/client/CouponGrpcClient.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/client/OrderGrpcClient.java
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/grpc/AfterSalesGrpcService.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/migration/UberDirectSchemaContractTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/service/OnboardingSettingSelectionDeterminismTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/mapper/ShipmentAnomalyQueryMapperSqlTest.java
backend/services/java/shipping-service/src/test/java/io/github/will413028/hawkr/shipping/mapper/UberDeliveryQueryMapperSqlTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/worker/TaskCleanupJob.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/worker/CouponConsumptionWorker.java
backend/services/java/aftersales-service/src/test/java/io/github/will413028/hawkr/aftersales/service/AfterSaleResolutionServiceTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/OrderExpiryCancellationService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/CouponReleaseService.java
backend/services/java/shipping-service/src/main/java/io/github/will413028/hawkr/shipping/mapper/ShipmentAnomalyQueryMapper.java
backend/services/java/product-service/src/main/java/io/github/will413028/hawkr/product/mq/SellerExposureChangedConsumer.java
backend/services/java/aftersales-service/src/test/java/io/github/will413028/hawkr/aftersales/grpc/client/CouponGrpcClientTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/service/OrderService.java
backend/services/java/product-service/src/test/java/io/github/will413028/hawkr/product/migration/RestrictedCategoryCodesSchemaContractTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/dto/SellerSuspensionEventPayload.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/constant/OrderConstants.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CouponNoVoucherForOrderException.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClient.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumer.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/checkout/CheckoutService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/PaymentEventHandler.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/CouponConsumptionTaskRepository.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/FinancialLogRepository.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/entity/CouponConsumptionTaskEntity.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/entity/OrderEntity.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/repository/OrderRepository.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/config/RabbitMqConfig.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/OrderGrpcService.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/converter/OrderProtoConverter.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/UberOrderCreationGuardWiringTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderInvoiceSnapshotInternalTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceCancelCouponReleaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceSellerOrdersTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderExpiryCancellationServiceTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceDelegatedReadTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/CouponReleaseServiceTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceStorePeriodOrderStatsTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceTestHarness.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceStoreOrderStatsTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/repository/RepositoryOrderingSqlTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderGrpcServiceBuyerIdentityTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/service/OrderServiceCreateRfqOrderTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/grpc/OrderInvoiceSnapshotReviseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/OrderPolicySnapshotChainContractTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/PaymentEventHandlerSalesOutboxTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/worker/CouponConsumptionWorkerReleaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/worker/TaskWorkerClaimLeaseTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutValidatorFreeShippingTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/OrderAmountLimitConfirmTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutConfirmCouponCompensationTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/OrderPaidInvoiceFieldsTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/CheckoutUberQuoteWiringTest.java
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/AfterSalesCountdownConsumer.java
```

### C9 files

命令：

```sh
rg -l -i coupon packages --glob '!node_modules'
```

結果（exit 0）：

```text
packages/hawkr-api-ts/src/gen/hawkr/buyer/v1alpha1/buyer_pb.ts
packages/hawkr-api-ts/src/gen/hawkr/common/v1alpha1/error_reason_pb.ts
packages/hawkr_ui_text/tool/enum_manifest.g.json
packages/hawkr_ui_text/lib/src/ui_text.g.dart
packages/hawkr-api-ts/src/gen/hawkr/notification/v1alpha1/notification_pb.ts
packages/hawkr_ui_text/test/golden_calls.g.dart
packages/hawkr_ui_text/test/golden.g.json
packages/hawkr-api-ts/src/gen/hawkr/admin/coupon/v1alpha1/coupon_pb.ts
packages/hawkr_api/lib/gen/hawkr/buyer/v1alpha1/buyer.pb.dart
packages/hawkr-api-ts/src/gen/hawkr/coupon/v1alpha1/coupon_pb.ts
packages/hawkr_api/lib/gen/hawkr/buyer/v1alpha1/buyer.pbjson.dart
packages/hawkr_api/lib/gen/hawkr/notification/v1alpha1/notification.pbenum.dart
packages/hawkr_api/lib/gen/hawkr/notification/v1alpha1/notification.pbjson.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.pbjson.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.pb.dart
packages/hawkr_api/lib/gen/hawkr/common/v1alpha1/error_reason.pbenum.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.pbserver.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.pbenum.dart
packages/hawkr_api/lib/gen/hawkr/coupon/v1alpha1/coupon.connect.spec.dart
packages/hawkr_api/lib/gen/hawkr/common/v1alpha1/error_reason.pbjson.dart
packages/hawkr-ui-text-ts/src/messages/en.gen.json
packages/hawkr-ui-text-ts/src/keys.gen.ts
packages/hawkr-ui-text-ts/src/messages/zh-TW.gen.json
packages/hawkr-ui-text-ts/tests/golden.gen.json
packages/hawkr-ui-text-ts/src/enum-manifest.gen.json
packages/hawkr-ui-text-ts/tests/golden-calls.gen.ts
packages/hawkr-ui-text-ts/src/zh-tw.gen.ts
```

### C10 lines

命令：

```sh
rg -n "couponTemplateId" website buyer-app/lib seller-app/lib admin --glob '!node_modules' --glob '!.next' --glob '!*.g.dart'
```

結果（exit 0）：

```text
buyer-app/lib/features/cart/presentation/widgets/checkout_payment_sheet.dart:170:          if (_appliedCouponId.isNotEmpty) 'couponTemplateId': _appliedCouponId,
buyer-app/lib/features/cart/presentation/widgets/checkout_payment_sheet.dart:246:  String _couponTemplateIdFrom(Voucher coupon) => coupon.campaign.id;
buyer-app/lib/features/cart/presentation/widgets/checkout_payment_sheet.dart:336:          if (_appliedCouponId.isNotEmpty) 'couponTemplateId': _appliedCouponId,
buyer-app/lib/features/cart/presentation/widgets/checkout_payment_sheet.dart:788:              final couponId = _couponTemplateIdFrom(selected);
website/lib/checkout/repo.ts:33:	couponTemplateId?: string;
website/lib/checkout/repo.ts:361:		...(body.couponTemplateId
website/lib/checkout/repo.ts:362:			? { couponTemplateId: body.couponTemplateId }
website/lib/checkout/coupon-template-id.unit.test.ts:20:			couponTemplateId: "campaign-1",
website/lib/checkout/coupon-template-id.unit.test.ts:26:				json: expect.objectContaining({ couponTemplateId: "campaign-1" }),
website/tests/checkout-repo.test.ts:104:test("confirmCheckout includes couponTemplateId and OpenAPI-required recipient fields", async () => {
website/tests/checkout-repo.test.ts:118:		couponTemplateId: "campaign-123",
website/tests/checkout-repo.test.ts:125:	assert.equal(body.couponTemplateId, "campaign-123");
website/features/checkout/screens/CheckoutClient.tsx:413:				? { couponTemplateId: draft.coupon.templateId }
website/features/checkout/screens/CheckoutClient.tsx:555:				? { couponTemplateId: d.coupon.templateId }
```

## `client-inventory.md` 逐列命令

### R1 CouponsReceive

命令：

```sh
rg -n CouponsReceive backend/gateway
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R2 OpenAPI coupon lines

命令：

```sh
rg -n -i coupon backend/api/openapi/openapi.yaml
```

結果（exit 0）：

```text
15759:        couponTemplateId:
15979:        couponTemplateId:
17946:        couponInstanceId:
19308:        couponAmount:
19310:        couponMessage:
19312:        couponMinSpend:
19339:        couponAmount:
19342:        couponMessage:
19345:        couponMinSpend:
```

### R3 Website seller view

命令：

```sh
rg -n "view.*seller" website/lib website/features | rg -i coupon
```

結果（exit 0）：

```text
website/features/account/screens/coupons/CouponsClient.unit.test.ts:41:		views: new Map(ids.map((id) => [id, { href: `/sellers/${id}` }])),
```

### R4 Admin coupon files

命令：

```sh
rg -c -i coupon admin --glob '!node_modules' --glob '!.next'
```

結果（exit 0）：

```text
admin/src/features/invoices/admin-actions.ts:1
admin/tests/coupon-management.test.ts:7
admin/src/features/invoices/types.ts:1
admin/src/components/Layout/Sidebar.tsx:1
admin/src/styles/pages/Coupons.css:31
admin/tests/dispute-detail-media-contract.test.ts:9
admin/src/app/admin/coupons/page.tsx:41
admin/src/app/admin/coupons/[id]/page.tsx:40
admin/src/app/admin/merchants/[id]/page.tsx:10
admin/src/app/admin/coupons/coupon-management.ts:5
```

### R5 Buyer fetchCouponTemplates

命令：

```sh
rg -n "fetchCouponTemplates" buyer-app/lib
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R6 Seller app REST paths

命令：

```sh
rg -n "app/coupons|coupon_templates|admin/coupons" seller-app/lib --glob '!*.g.dart'
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R7 Seller app store card fields

命令：

```sh
rg -n 'campaign\.store|campaign\.storeId|hasStore\(\)' seller-app/lib/features/coupon
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R8 Java reactor

命令：

```sh
rg -n -i coupon backend/services/java/pom.xml
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R9 Topology coupon

命令：

```sh
rg -n -i coupon backend/infra/mq/topology/topology.yaml
```

結果（exit 0）：

```text
156:    key: aftersales.case.coupon_compensated
```

### R10 Infra alert coupon

命令：

```sh
rg -n -i coupon backend/monitoring/prometheus/rules/infra-alerts.yml
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R11 Compose coupon

命令：

```sh
rg -n -i coupon backend/docker-compose-local.yml
```

結果（exit 0）：

```text
316:      COUPON_SERVICE_HOST: host.docker.internal
317:      COUPON_SERVICE_GRPC_PORT: 9941
441:      COUPON_SERVICE_HOST: host.docker.internal
442:      COUPON_SERVICE_GRPC_PORT: 9941
```

### R12 Java app configs

命令：

```sh
rg -n -i coupon backend/services/java/*/src/main/resources/application.yml
```

結果（exit 0）：

```text
backend/services/java/order-service/src/main/resources/application.yml:86:        coupon:
backend/services/java/order-service/src/main/resources/application.yml:87:          host: ${COUPON_SERVICE_HOST:127.0.0.1}
backend/services/java/order-service/src/main/resources/application.yml:88:          port: ${COUPON_SERVICE_GRPC_PORT:9941}
backend/services/java/aftersales-service/src/main/resources/application.yml:73:        coupon:
backend/services/java/aftersales-service/src/main/resources/application.yml:74:          host: ${COUPON_SERVICE_HOST:127.0.0.1}
backend/services/java/aftersales-service/src/main/resources/application.yml:75:          port: ${COUPON_SERVICE_GRPC_PORT:9941}
```

### R13 Admin coupon.issued

命令：

```sh
rg -n 'coupon\.issued' admin/src
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

## 其他收斂檢查

### R14 CodeMeta old domains

命令：

```sh
rg -n 'Coupon(Type|TargetType|TemplateStatus|InstanceStatus|RedemptionAction|EventType)' backend/internal/platform/codemeta/code_meta.go backend/docs/codemeta buyer-app/lib/core/codemeta/code_meta.dart seller-app/lib/core/codemeta/code_meta.dart website/lib/codemeta/generated.ts backend/services/java/shared/common-core/src/main/java/io/github/will413028/hawkr/common/utils/code --glob '!**/target/**'
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R15 CI coupon-service

命令：

```sh
rg -n -i 'coupon-service|coupon-service/Dockerfile|services/java/coupon-service' .github/workflows .github/dependabot.yml
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R16 Docker/local refs

命令：

```sh
rg -n -i 'coupon-service|coupon-service/Dockerfile' backend/dev.sh backend/docker-compose-local.yml backend/services/java --glob '!**/coupon-service/**' --glob '!**/target/**'
```

結果（exit 0）：

```text
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/scheduler/ReturnStuckAlertScheduler.java:278:     * 被下面這條 grep 證明是不完整的（漏了 cart-service {@code CartService}、coupon-service {@code CouponGrpcService}
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumer.java:30: * 比照 coupon-service 同款修復）掃描該賣家全部 {@code PENDING_PAYMENT(0)} 訂單號 → 逐筆透過
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/dto/SellerSuspensionEventPayload.java:14: * <p>{@code storeId}（Plan C Phase 0 擴充，比照 coupon-service 同名 record）：JSON key 是
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/OrderGrpcService.java:1942:     * <p><b>{@code discount_funding} 恆為空字串</b>：判別欄是 coupon-service 的
backend/services/java/order-service/src/main/resources/db/migration/V14__add_order_policy_and_receipt_snapshot.sql:144:    '賣家負擔的商品折扣（元）。費基公式的減項。⚠️ 連帶契約：coupon-service 必須在核銷回應中回傳 bearer 拆分，'
backend/services/java/order-service/src/main/resources/db/migration/V14__add_order_policy_and_receipt_snapshot.sql:151:--   REMOVE-WHEN: coupon-service 的 bearer 拆分契約落地，order 端改為必填
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java:109:    @DisplayName("releaseCouponByOrderNo 已知券 id → order_no 與 instance_id 都送（舊 coupon-service 要讀 instance_id）")
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java:26: * 比照 coupon-service 同名測試（Plan C Phase 1 Task 2 已修過的同款 bug，order-service 當時漏掉）。
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java:58:    @DisplayName("store_id 欄位缺失 → 丟棄訊息，不呼叫 repository（比照 coupon-service 的 fail-closed 防呆）")
```

### R17 notification template

命令：

```sh
rg -n 'coupon\.issued' admin/src
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R18 obsolete batch coupon MQ constants

命令：

```sh
rg -n 'BATCH_COUPON_TASK|seller\.marketing\.batch' backend/services/java
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```

### R19 active source coupon-service references

命令：

```sh
rg -n -i coupon-service backend --glob '*.go' --glob '*.java' --glob '*.yaml' --glob '*.yml' --glob '*.xml' --glob '*.sql' --glob '!backend/docs/**' --glob '!**/target/**'
```

結果（exit 0）：

```text
backend/services/java/aftersales-service/src/main/java/io/github/will413028/hawkr/aftersales/scheduler/ReturnStuckAlertScheduler.java:278:     * 被下面這條 grep 證明是不完整的（漏了 cart-service {@code CartService}、coupon-service {@code CouponGrpcService}
backend/internal/legacy/couponserver/server.go:5:// 契約與舊 coupon-service 相同（業務失敗用 code／message 的 envelope、gRPC 狀態是 OK），只有四處不同：
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/grpc/OrderGrpcService.java:1942:     * <p><b>{@code discount_funding} 恆為空字串</b>：判別欄是 coupon-service 的
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumer.java:30: * 比照 coupon-service 同款修復）掃描該賣家全部 {@code PENDING_PAYMENT(0)} 訂單號 → 逐筆透過
backend/services/java/order-service/src/main/resources/db/migration/V14__add_order_policy_and_receipt_snapshot.sql:144:    '賣家負擔的商品折扣（元）。費基公式的減項。⚠️ 連帶契約：coupon-service 必須在核銷回應中回傳 bearer 拆分，'
backend/services/java/order-service/src/main/resources/db/migration/V14__add_order_policy_and_receipt_snapshot.sql:151:--   REMOVE-WHEN: coupon-service 的 bearer 拆分契約落地，order 端改為必填
backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/mq/dto/SellerSuspensionEventPayload.java:14: * <p>{@code storeId}（Plan C Phase 0 擴充，比照 coupon-service 同名 record）：JSON key 是
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java:26: * 比照 coupon-service 同名測試（Plan C Phase 1 Task 2 已修過的同款 bug，order-service 當時漏掉）。
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/mq/SellerSuspendedConsumerTest.java:58:    @DisplayName("store_id 欄位缺失 → 丟棄訊息，不呼叫 repository（比照 coupon-service 的 fail-closed 防呆）")
backend/services/java/order-service/src/test/java/io/github/will413028/hawkr/order/checkout/client/CheckoutCouponGrpcClientTest.java:109:    @DisplayName("releaseCouponByOrderNo 已知券 id → order_no 與 instance_id 都送（舊 coupon-service 要讀 instance_id）")
```

## 剩餘命中的理由

### Gateway 與 OpenAPI

- C1 的 4 個 Go 檔、C2 的 22 行只剩 4 組現有契約欄位：`middleware/logger.go` 遮罩 checkout／aftersales 欄位；`handler/order.go` 回傳訂單擁有的 `couponInstanceId`；`handler/aftersales.go` 保留售後補償 RPC 的金額、門檻與訊息欄位；`handler/checkout.go` 把 `couponTemplateId` 交給 Java order 的 checkout／legacy couponserver。這些是 B8／B9 前仍使用的欄位，依 user scope 保留。
- C5–C8、R1、R5–R7 均沒有舊 REST 路徑或已刪常數。R3 的唯一 website 命中在 Connect coupon 畫面的單元測試，測的是賣家頁 href，不是 `view=seller` RPC。
- C11 沒有 coupon operationId；R2/C12 剩 9 個 OpenAPI 欄位，都是 checkout 的 `couponTemplateId`、訂單的 `couponInstanceId`、售後補償欄位。它們由 Java order／aftersales 持有，B8／B9 前仍需保留。
- R4 的 admin 命中分成兩類：`admin/src/app/admin/coupons/**`、`admin/src/features/**`、`admin/src/styles/pages/Coupons.css`、`admin/tests/coupon-management.test.ts` 是 Connect 券管理 UI；invoice actions/types 與 dispute media 測試是發票／售後資料。R13/R17 在 `admin/src` 沒有 `coupon.issued`；清單提到的舊通知模板頁在目前 worktree 沒有該文字。
- C13 沒有舊 gateway 的 `CouponServiceGrpc`／`pb/coupon`／`proto/coupon` Go 引用。五支仍用的 legacy RPC 由 `internal/legacy/couponserver` 透過移入 legacy 的生成碼提供；C4 證明 Java order、aftersales 與 checkout client 測試仍是呼叫端。

### 單體 Go 命中（C3）

C3 的 55 個檔案全都可由以下現行所有權解釋；逐檔路徑列在上方 C3 files 原始輸出。

- `backend/internal/modules/coupon/**`、`backend/internal/httpapi/coupon/**`、`backend/internal/app/coupon.go`：單體 coupon 模組、領域 API 與 Connect handler；明確不得改行為。
- `backend/internal/legacy/couponserver/{errors.go,server.go}`、`backend/internal/legacy/orderservice/orderservice.go`：五支保留的 Java gRPC RPC 及訂單欄位轉接。
- `backend/internal/legacy/couponconsumer/{consumer.go,rabbitmq.go}` 及其 app/worker 接線：coupon consumer 自行宣告佇列，依 task 指示保留，不加入 topology。
- `backend/internal/httpapi/buyer/{membership.go,ports.go}` 與 `backend/internal/app/buyer_ports.go`：`CouponApplied` 消費紀錄投影，欄位由折扣金額推導，沒有 coupon RPC。
- `backend/internal/modules/notification/**`、`backend/internal/app/notification.go`、`backend/internal/platform/uitext/catalog_gen.go`：coupon 到期通知、偏好類別與生成文案由 notification 擁有。
- `backend/internal/httpapi/{adminauth/adminauth.go,effects.go,server.go}`、`backend/internal/platform/{adminperm/adminperm.go,apperr/apperr.go}`、`backend/internal/arch/modules.go`、`backend/internal/platform/lockorder/lockorder.go`、`backend/internal/app/{app.go,modules.go,module_events.go}`：現行 Connect 授權、錯誤、依賴圖、交易鎖順序與模組組裝。
- `backend/internal/legacy/catalogconsumer/rabbitmq.go`、`backend/internal/modules/catalog/catalog.go`、`backend/internal/modules/notification/internal/registry/catalog.go`：僅在 catalog／notification 模組說明或組合處提及 coupon；不是舊 coupon service 的佇列或呼叫端。

### Java 與 packages 命中

- C4 的 2 個 production client（order checkout、aftersales compensation）及 4 個 order client 測試命中保留的五支 legacy RPC。
- C4c 原命令的 `!coupon-service/**`、`!shared/**` glob 不是以搜尋根目錄為基準，不能拿該排除結果下負面結論；原命令列出 71 檔。以 `!**/coupon-service/**`、`!**/shared/**` 重跑後是 63 檔。這 63 檔是 order 的驗券／鎖券／釋放、aftersales 的補償／事件與相關測試；shipping/product 的少數 schema、migration fixture 或賣家曝光程式沒有呼叫 coupon RPC。額外 8 個 shared 命中列在 corrected output 以外：售後補償事件／狀態／稽核值，以及 Java order 仍用的鎖券錯誤碼與退款欄位。無 coupon-service 實作殘留。
- C9 的 865 行只在生成 packages：Connect coupon/admin coupon API、buyer 的 `CouponApplied` 欄位、notification coupon event，以及 CodeMeta／UI text 生成清單與文案。它們是 B7-3／5c 的現行生成契約，不是舊 REST client。
- C10 的 14 行都是 website、buyer app 的 checkout request／repo 與其測試送 `couponTemplateId`；Java order 在 B8 前由 couponserver 將 template id 對到可用 voucher。

### MQ、compose、CI 與歷史字樣

- R9 唯一保留的 topology key 是 `aftersales.case.coupon_compensated`，屬售後補償事件，非 coupon service queue；R18 的舊 batch coupon task event/routing key 無使用者，已刪除。
- R11/R12 的兩組 `COUPON_SERVICE_HOST`／port 是 order、aftersales Java caller 的 legacy gRPC 設定，compose 指向 monolith `host.docker.internal:9941`，應用預設 port 也為 `9941`。第三服務的設定已移除。
- R10 沒有 coupon-service alert 文案；R15 的 workflow/dependabot 沒有 coupon-service path；R16 沒有 dev script、compose、Dockerfile 或服務建置矩陣指向已刪除的服務。R14 沒有六個已退場 CodeMeta coupon enum；生成器已重生其他語言輸出。seller.suspended 的 CodeMeta 描述已移除舊 coupon consumer 並重生。
- R19 剩餘的 `coupon-service` 字串都不是執行路由、build path 或 DI：
  - `backend/internal/legacy/couponserver/server.go` 說明五支 RPC 與舊 wire envelope 相同，是 legacy 轉接契約的來源註記。
  - Java order／aftersales 原始 Javadoc、測試描述與 V14 migration column comment 記錄舊服務時期的錯誤／欄位契約；它們不建立服務依賴。V14 的 bearer split 是目前尚未完成的欄位契約，Java 訂單／核銷邏輯依本 task 明確保留。
  - `ReturnStuckAlertScheduler.java` 與 seller suspension 文件字樣是歷史 grep／同款修復參照，不參與執行；seller.suspended relay 保留給 Java order，coupon consumer 已不在該 Rabbit 路徑。

R13 確認通知模板文字沒有 coupon.issued；因為命令沒有匹配，沒有需要刪除或改寫的頁面行。所有未屬於上述生成契約、Java legacy caller、coupon 模組／consumer、buyer 欄位或歷史文件的命中均已清除。

### R20 MQ 設計文件歷史命中

命令：

```sh
rg -n -i 'coupon\.seller\.suspended|coupon\.seller\.unsuspended|coupon\.buyer\.deleted|coupon\.issued|coupon\.expiring|coupon-service' backend/infra/mq/README.md backend/docs/detailed-design/36-mq-and-event-catalog.md
```

結果（exit 0）：

```text
backend/docs/detailed-design/36-mq-and-event-catalog.md:5:> **B7 coupon 退場說明（2026-12-05）**：B7-5 後 Java `coupon-service`、`coupon.seller.*`／`coupon.buyer.deleted` queues 與 `coupon.issued`／`coupon.expiring` MQ publishers 已退場。本書其餘 coupon-service、MQ routing 與消費者列描述 B7-5 之前的現況；現況以 `backend/docs/plans/2026-11-23-b7-coupon.md`、`backend/infra/mq/topology/topology.yaml` 與 `backend/internal/legacy/couponconsumer/` 為準。到期提醒改由單體 in-process `VoucherExpiring` 事件交給 notification 模組。
backend/docs/detailed-design/36-mq-and-event-catalog.md:56:        Coupon[coupon-service]
backend/docs/detailed-design/36-mq-and-event-catalog.md:162:- **頭像 / 第三方外部圖類 passthrough 欄位**：值語意為「`objectKey` **或** 第三方外部完整 URL」（Google 頭像等外部圖是《多媒體與圖片 URL 規範》唯二例外之一，無 objectKey），故**不強制** `*Key` 命名——維持**中性名**（不加 `_url` / `_key` 後綴），消費端一律以 `mediaurl.BuildURL`（對完整 URL passthrough、對 objectKey 組裝）統一處理。此為刻意設計（accept-as-designed），非命名違規。現存屬此類的事件欄位：`product.viewed`、`chat.message.sent.sender_avatar`（歷史 `coupon.issued.coupon_image_url` 帶 `_url` 後綴為既有殘留，語意同此類 passthrough）。**例外收斂（49 §6.3/S3 批 2）**：`order.paid` / `order.cancelled.*` 的賣家頭像（賣家 logo，恆為 objectKey，非第三方外部圖）已由中性名 `seller_avatar` 改為 `*Key` 明名 `seller_avatar_key`。**例外收斂（49 §6.3/S3 批 3）**：shipping 出貨事件的 `seller_avatar`（`shipment.delivered` / `shipment.status.changed`／退貨變體，來源 `ShippingEventPayload.sellerAvatarKey`）與 `shipment.created.buyer_avatar`（來源 `ShipmentCreatedPayload.buyerAvatarKey`，均為 seller logo／buyer avatar objectKey，S9 cascade 自 seller/buyer）已改為 `seller_avatar_key` / `buyer_avatar_key`；**例外收斂（49 §6.3/S3 批 4）**：`post.created.seller_avatar`（來源 `PostCreatedEvent.SellerAvatarKey`，賣家 logo objectKey）與 `review.created.buyer_avatar`（來源 `ReviewCreatedEvent.BuyerAvatarKey`，買家頭像 objectKey/外部 URL passthrough）已改為 `seller_avatar_key` / `buyer_avatar_key`；**例外收斂（49 §6.1／hawkr-website#430 P4 批）**：`comment.created` / `comment.replied` 的 fat snapshot（`CommentSnapshot`，L3 camelCase 契約）中性名 `userAvatar` 已改為 `avatarKey`——它同時是 gateway 直接轉發的 SSE 對外欄位，而對外 JSON 的頭像欄一律 `avatarKey`（不帶 user/buyer/target 主體前綴），故此欄跟著對外契約走而非留在中性名清單。至此全平台 MQ avatar 欄位收斂完成。
backend/docs/detailed-design/36-mq-and-event-catalog.md:256:| `hawkr.marketing` | Topic | coupon-service | 行銷/優惠券事件 | `EXCHANGE_MARKETING` | `ExchangeMarketing` |
backend/docs/detailed-design/36-mq-and-event-catalog.md:294:| `hawkr.coupon.dlx` | Topic | coupon-service consume side（`buyer.deleted` / `seller.suspended` / `seller.unsuspended` consumer） |
backend/docs/detailed-design/36-mq-and-event-catalog.md:436:| `buyer.deleted` | 單體 buyer 模組（`BuyerDeleted` 事件，`CloseForDeletion` 關閉買家的同一個 transaction 發出，`internal/legacy/buyerrelay` 轉送；帳號可能仍存活於其他角色）| ① coupon-service `BuyerDeletedConsumer`（Java，queue `coupon.buyer.deleted`，批量作廢 owner 全部 UNUSED instance——自 `account.deleted` 遷入，2026-07-16）<br/>② im-service（queue `im.buyer.deleted`）<br/>③ social-service（queue `social.buyer.deleted`，soft-delete cms_comment / cms_seller_forum）<br/>④ notification-service（queue `notification.buyer.deleted`）<br/>⑤ **crm-service（queue `crm.buyer.deleted`，抹除 `crm_customers` 的 `nickname`／`phone` 個資快取）**| `BuyerDeletedEvent`（`pkg/mq/events.go`）| ✅ 各 queue 對應 `.dlq`（coupon 端 `coupon.buyer.deleted.dlq`；Go 端由 `topology.yaml` `retry:` 展開，§2.2 註） | coupon：`WHERE owner AND status='0'` 重跑 affected=0 天然冪等；im/social/notification：刪除 / soft-delete 類天然冪等；**crm：`UPDATE ... WHERE nickname <> '已刪除帳號' OR phone <> ''` 重跑 affected=0，天然冪等** |
backend/docs/detailed-design/36-mq-and-event-catalog.md:452:- coupon-service 消費邏輯：[07 號設計書 §5.19](07-coupon-service-detailed-design.md#519-買家刪除自動作廢-unused-couponbuyerdeletedconsumer)。
backend/docs/detailed-design/36-mq-and-event-catalog.md:479:| `seller.suspended` | 單體 seller 模組（`StoreSuspended` 事件，停權措施生效時在同一個 transaction 內發出，`internal/legacy/sellerrelay` 轉送；`reasonCode` 與 `reasonLabel` 在轉送當下讀店家生效中的措施）| **多 consumer**：order `SellerSuspendedConsumer`（`order.seller.suspended` → 批次取消未付款單，03 §5.1a.2）、coupon `SellerSuspendedConsumer`（`coupon.seller.suspended` → 停用 ACTIVE 模板，07 §5.20）、notification（`notification.seller.suspension` → 通知賣家，12 §7.10）、im `SellerSuspendedConsumer`（強制斷 WS `DisconnectUser`，14 §6.5.4）| `SellerSuspendedEvent { eventId(BaseEvent), eventType=SELLER_SUSPENDED, suspensionId, accountId, reasonCode, reasonLabel }`（`pkg/mq/events.go`；`reasonCode` 為 CodeMeta SellerSuspensionReason **Value 數字碼**（`9601`/`9602`/`9603`），與 DB/domain/gRPC 全鏈路同形態——一次切換依據＝盤點坐實 consumer 對此值零依賴（im 僅 log、notification 模板只渲染 reasonLabel、product/order/coupon 不讀值判斷）；`reasonLabel` optional/omitempty，人類可讀 CodeMeta label，供 notification 字面代入模板渲染）| ✅ 各 consumer 端：`order.seller.suspended.dlq` / `dlq.coupon.seller.suspended`（各經該服務自有 DLX）| 各 consumer 自然冪等：coupon 只挑 ACTIVE、order 逐筆 CAS（已付款/已取消跳過）；重送 0 副作用，無 dedup 表 |
backend/docs/detailed-design/36-mq-and-event-catalog.md:480:| `seller.unsuspended` | 單體 seller 模組（`StoreUnsuspended` 事件，`internal/legacy/sellerrelay` 轉送）| coupon `SellerUnsuspendedConsumer`（`coupon.seller.unsuspended` → 還原 `disabled_by_suspension=TRUE` 模板，07 §5.20）、notification（解除通知，12 §7.10）| `SellerUnsuspendedEvent { eventId(BaseEvent), eventType=SELLER_UNSUSPENDED, suspensionId, accountId }`（`pkg/mq/events.go`）| ✅ `dlq.coupon.seller.unsuspended` | coupon：`WHERE disabled_by_suspension=TRUE`；重放 0 副作用 |
backend/docs/detailed-design/36-mq-and-event-catalog.md:501:| `coupon.issued` | coupon-service `CouponEventPublisher.publishCouponIssued`（走 `CouponEventType.COUPON_ISSUED.value()`） | notification-service（Go，DB seed 動態 binding） | `CouponIssuedEvent`（含 eventId UUID） | ❌ 無 DLQ | eventId UUID |
backend/docs/detailed-design/36-mq-and-event-catalog.md:502:| `coupon.expiring` | coupon-service `CouponEventPublisher.publishCouponExpiring`（`CouponExpiringWarningJob` 每日掃描 fan-out，`CouponEventType.COUPON_EXPIRING.value()`） | notification-service（Go，動態 binding） | `CouponExpiringEvent`（snake_case wire，含 event_id UUID） | ❌ 無 DLQ | notification reference_id `expiring_{coupon_instance_id}_{date_key}`（UNIQUE，策略 3）|
backend/docs/detailed-design/36-mq-and-event-catalog.md:856:| `coupon.issued` | coupon-service | notification-service | 推播「優惠券發放」 |
backend/docs/detailed-design/36-mq-and-event-catalog.md:959:| `publishCouponIssued` | `services/java/coupon-service/src/main/java/io/github/will413028/hawkr/coupon/event/CouponEventPublisher.java` | `coupon.issued` | 🟠 routing key 硬編碼 `private static final String ROUTING_KEY_COUPON_ISSUED = "coupon.issued"`，未走 `MqConstants` |
backend/docs/detailed-design/36-mq-and-event-catalog.md:1241:- coupon-service `BuyerDeletedConsumer` 用 SQL CAS `WHERE owner_buyer_id=? AND status='0'` 重跑 0 row affected → 天然冪等，**無需 dedup table**
backend/docs/detailed-design/36-mq-and-event-catalog.md:1260:| **4** | **SQL CAS / 終態自然冪等（WHERE 終態 affected=0）** | 業務 UPDATE 帶條件，重跑 affected=0 自動跳過 | 業務操作本身對終態冪等（重跑 0 副作用） | `UPDATE x SET status=? WHERE id=? AND status=?` | coupon-service `BuyerDeletedConsumer`、product-service `SellerDeletedConsumer`、aftersales mapper SQL CAS。⚠️ **order-service 對 `shipment.status.changed` 不屬本 pattern**（它是無守衛直接覆蓋，見 §3.3 該事件的冪等欄） |
backend/docs/detailed-design/36-mq-and-event-catalog.md:1304:| 單體 buyer 模組 | Go | `buyer.deleted` | coupon-service `BuyerDeletedConsumer` | Java |
backend/docs/detailed-design/36-mq-and-event-catalog.md:1312:| coupon-service | Java | `coupon.issued` | notification-service | Go |
backend/docs/detailed-design/36-mq-and-event-catalog.md:1352:| `CouponEventType` | 同上目錄 | 1 個 `coupon.issued` |
```

理由：README 的 routing 範例已改成目前仍存在的 queue；`36-mq-and-event-catalog.md` 在檔頭新增 B7 退場說明，後續命中均是 B7 前的歷史設計資料，不能當成現況 consumer／routing。

### R21 已移除的 coupon-service 環境設定

命令：

```sh
rg -n 'AUTO_RELEASE_ENABLED|AUTO_EXPIRE_ENABLED|COUPON_ADMIN_FALLBACK_IMAGE_KEY' backend --glob '!**/docs/**'
```

結果（exit 1）：

```text
（無輸出；rg exit 1，表示沒有匹配）
```
