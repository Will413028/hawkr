package io.github.will413028.hawkr.order.checkout.client;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.common.obs.grpc.GrpcStubFactory;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.coupon.grpc.*;
import org.springframework.stereotype.Component;
import java.util.concurrent.TimeUnit;

@Component
public class CheckoutCouponGrpcClient {
    private static final ObsLogger log = ObsLogger.forClass(CheckoutCouponGrpcClient.class);

    public static final long INTERNAL_READ_DEADLINE_SEC = 10L;

    private final CouponServiceGrpc.CouponServiceBlockingStub couponStub;

    public CheckoutCouponGrpcClient(GrpcStubFactory grpcStubFactory) {
        this.couponStub = grpcStubFactory.blocking("coupon", CouponServiceGrpc::newBlockingStub);
    }

    public CouponValidateResult validateCoupon(String templateId, long buyerId,
                                                long storeId, long orderAmount) {
        log.info("CheckoutCouponGrpcClient.validateCoupon.start", "驗證優惠券",
                "templateId", templateId);

        ValidateCouponRequest request = ValidateCouponRequest.newBuilder()
                .setTemplateId(templateId)
                .setBuyerId(buyerId)
                .setStoreId(String.valueOf(storeId))
                .setOrderAmount(String.valueOf(orderAmount))
                .build();

        ValidateCouponResponse response = couponStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .validateCoupon(request);
        CouponValidateResult result = response.getData();
        if (!result.getValid()) {
            throw new OrderBusinessException(GrpcResponseCode.COUPON_NOT_AVAILABLE, result.getDescription());
        }

        log.info("CheckoutCouponGrpcClient.validateCoupon.done", "優惠券驗證通過",
                "discountAmount", result.getDiscountAmount());
        return result;
    }

    public String reserveCoupon(String templateId, long buyerId, String orderNo, long storeId, long orderAmount) {
        log.info("CheckoutCouponGrpcClient.reserveCoupon.start", "鎖定優惠券",
                "templateId", templateId);

        ReserveCouponRequest request = ReserveCouponRequest.newBuilder()
                .setTemplateId(templateId)
                .setBuyerId(buyerId)
                .setOrderNo(orderNo)
                .setStoreId(String.valueOf(storeId))
                .setOrderAmount(String.valueOf(orderAmount))
                .build();

        ReserveCouponResponse response = couponStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .reserveCoupon(request);

        if (!response.getSuccess()) {
            throw new OrderBusinessException(GrpcResponseCode.COUPON_NOT_AVAILABLE, "優惠券鎖定失敗");
        }

        String instanceId = response.getInstanceId();
        log.info("CheckoutCouponGrpcClient.reserveCoupon.done",
                "優惠券鎖定成功，orderNo=" + orderNo + ", instanceId=" + instanceId);
        return instanceId;
    }

    public void consumeCoupon(String instanceId, long buyerId, String orderNo) {
        log.info("CheckoutCouponGrpcClient.consumeCoupon.start", "消耗優惠券",
                "instanceId", instanceId);

        ConsumeCouponRequest request = ConsumeCouponRequest.newBuilder()
                .setInstanceId(instanceId)
                .setBuyerId(buyerId)
                .setOrderNo(orderNo)
                .build();

        ConsumeCouponResponse response = couponStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .consumeCoupon(request);

        if (!response.getSuccess()) {
            String detail = "消耗優惠券回傳非成功，orderNo=" + orderNo
                    + ", code=" + response.getCode() + ", message=" + response.getMessage();
            if (response.getCode() == CouponNoVoucherForOrderException.CODE) {
                throw new CouponNoVoucherForOrderException(detail);
            }
            throw new IllegalStateException(detail);
        }
        log.info("CheckoutCouponGrpcClient.consumeCoupon.done", "消耗優惠券完成",
                "orderNo", orderNo);
    }

    public void releaseCouponByOrderNo(String orderNo, String couponInstanceId) {
        log.info("CheckoutCouponGrpcClient.releaseCoupon.start", "釋放優惠券", "orderNo", orderNo);

        ReleaseCouponRequest.Builder builder = ReleaseCouponRequest.newBuilder().setOrderNo(orderNo);
        if (couponInstanceId != null && !couponInstanceId.isEmpty()) {
            builder.setInstanceId(couponInstanceId);
        }
        ReleaseCouponRequest request = builder.build();

        ReleaseCouponResponse response = couponStub
                .withDeadlineAfter(INTERNAL_READ_DEADLINE_SEC, TimeUnit.SECONDS)
                .releaseCoupon(request);

        if (!response.getSuccess()) {
            throw new IllegalStateException(
                    "釋放優惠券回傳非成功，orderNo=" + orderNo + ", code=" + response.getCode()
                            + ", message=" + response.getMessage());
        }
        log.info("CheckoutCouponGrpcClient.releaseCoupon.done", "釋放優惠券完成", "orderNo", orderNo);
    }
}
