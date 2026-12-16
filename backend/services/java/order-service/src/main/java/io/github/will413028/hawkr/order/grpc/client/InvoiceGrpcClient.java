package io.github.will413028.hawkr.order.grpc.client;

import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.invoice.grpc.InvoiceServiceGrpc;
import io.github.will413028.hawkr.invoice.grpc.ResolveOrderInvoiceModeInternalRequest;
import io.github.will413028.hawkr.invoice.grpc.ResolveOrderInvoiceModeInternalResponse;
import io.github.will413028.hawkr.invoice.grpc.ValidateOrderInvoiceInputInternalRequest;
import io.github.will413028.hawkr.invoice.grpc.ValidateOrderInvoiceInputInternalResponse;
import org.springframework.stereotype.Component;
import java.util.concurrent.TimeUnit;

@Component
public class InvoiceGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(InvoiceGrpcClient.class);

    private final InvoiceServiceGrpc.InvoiceServiceBlockingStub stub;

    public InvoiceGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.stub = grpcStubFactory.blocking("invoice", InvoiceServiceGrpc::newBlockingStub);
    }

    public ValidateOrderInvoiceInputInternalResponse validateOrderInvoiceInput(
            ValidateOrderInvoiceInputInternalRequest request) {
        try {
            return stub
                    .withDeadlineAfter(ProductGrpcClient.INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .validateOrderInvoiceInputInternal(request);
        } catch (Exception e) {
            log.warn("InvoiceGrpcClient.validateOrderInvoiceInput.error",
                    "發票前置驗證不可用，本次結帳略過該檢查: " + e.getMessage(),
                    "orderNo", request.getOrderNo());
            return null;
        }
    }

    public ResolveOrderInvoiceModeInternalResponse resolveOrderInvoiceMode(
            ResolveOrderInvoiceModeInternalRequest request) {
        try {
            return stub
                    .withDeadlineAfter(ProductGrpcClient.INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                    .resolveOrderInvoiceModeInternal(request);
        } catch (Exception e) {
            log.warn("InvoiceGrpcClient.resolveOrderInvoiceMode.error",
                    "發票模式解析不可用，本次 preview 不帶發票區: " + e.getMessage(),
                    "storeId", String.valueOf(request.getStoreId()));
            return null;
        }
    }
}
