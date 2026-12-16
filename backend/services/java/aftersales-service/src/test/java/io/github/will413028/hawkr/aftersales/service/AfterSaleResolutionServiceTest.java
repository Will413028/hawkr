package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import io.github.will413028.hawkr.aftersales.exception.AfterSalesBusinessException;
import io.github.will413028.hawkr.aftersales.grpc.client.CouponGrpcClient;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleResolutionMapper;
import io.github.will413028.hawkr.aftersales.mapper.RefundTaskMapper;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import io.github.will413028.hawkr.common.utils.code.AfterSaleResolutionType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.PaymentMethod;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.coupon.grpc.GrantSellerCompensationCouponResponse;
import io.github.will413028.hawkr.coupon.grpc.SellerCompensationCouponData;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class AfterSaleResolutionServiceTest {

    @Mock private AfterSaleCaseMapper caseMapper;
    @Mock private AfterSaleResolutionMapper resolutionMapper;
    @Mock private RefundTaskMapper refundTaskMapper;
    @Mock private CouponGrpcClient couponGrpcClient;
    @Mock private AfterSaleAuditService auditService;
    @Mock private AfterSalesProperties properties;
    @Mock private AfterSalesEventPublisher afterSalesEventPublisher;
    @Mock private AfterSaleCaseService caseService;

    @InjectMocks private AfterSaleResolutionService service;

    private static final Long SELLER = 2683382637L;
    private static final Long BUYER = 2608240571L;
    private static final String CASE_NO = "A110159113";
    private static final Long CASE_ID = 2700000000001L;

    @BeforeAll
    static void initTsid() {
        try { TsidUtil.init(700, 0); } catch (IllegalStateException ignored) { }
    }

    private AfterSaleCaseEntity pendingCase() {
        AfterSaleCaseEntity c = new AfterSaleCaseEntity();
        c.setId(CASE_ID);
        c.setCaseNo(CASE_NO);
        c.setOrderNo("O400280260");
        c.setStoreId(SELLER);
        c.setBuyerId(BUYER);
        c.setStatus(AfterSaleCaseStatus.PENDING.value());
        c.setPaymentMethod(PaymentMethod.CREDIT_CARD.value());
        c.setRefundableAmount(500L);
        c.setMerId("HAWK2683382637");
        c.setDeliveryTemp("NORMAL");
        c.setBuyerName("測試買家");
        c.setBuyerPhone("0912345678");
        return c;
    }

    @BeforeEach
    void setup() {
        when(caseMapper.selectOne(any())).thenReturn(pendingCase());
    }

    @Test
    void couponCompensation_grantFailed_throwsAndDoesNotCloseCase() {
        when(couponGrpcClient.grantSellerCompensationCoupon(
                anyString(), anyString(), anyString(), anyString(), anyString(), anyString(), anyString()))
                .thenReturn(GrantSellerCompensationCouponResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("補償金額必須大於 0")
                        .build());

        AfterSalesBusinessException ex = assertThrows(AfterSalesBusinessException.class, () ->
                service.resolve(SELLER, CASE_NO, AfterSaleResolutionType.COUPON_COMPENSATION.value(),
                        null, null, null, 0L, 500L, "補償"));

        assertEquals(GrpcResponseCode.AFTERSALE_COUPON_COMPENSATION_FAILED.code(), ex.code());
        verify(resolutionMapper, never()).insert(any());
        verify(caseMapper, never()).closeByCouponCompensation(anyString(), any());
        verify(afterSalesEventPublisher, never()).publishCaseTransition(any(), any(), any(), any(), any(), any(), any());
    }

    @Test
    void couponCompensation_grantSuccess_insertsAndClosesCase() {
        when(couponGrpcClient.grantSellerCompensationCoupon(
                anyString(), anyString(), anyString(), anyString(), anyString(), anyString(), anyString()))
                .thenReturn(GrantSellerCompensationCouponResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setData(SellerCompensationCouponData.newBuilder().setTemplateId("9988").build())
                        .build());
        when(caseMapper.closeByCouponCompensation(anyString(), any())).thenReturn(1);

        service.resolve(SELLER, CASE_NO, AfterSaleResolutionType.COUPON_COMPENSATION.value(),
                null, null, null, 100L, 600L, "補償");

        verify(resolutionMapper, times(1)).insert(any());
        verify(caseMapper, times(1)).closeByCouponCompensation(eq(CASE_NO), any());
    }

    @Test
    void couponCompensation_sendsTheCaseIdAsSourceId() {
        when(couponGrpcClient.grantSellerCompensationCoupon(
                anyString(), anyString(), anyString(), anyString(), anyString(), anyString(), anyString()))
                .thenReturn(GrantSellerCompensationCouponResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setData(SellerCompensationCouponData.newBuilder().setTemplateId("9988").build())
                        .build());
        when(caseMapper.closeByCouponCompensation(anyString(), any())).thenReturn(1);

        service.resolve(SELLER, CASE_NO, AfterSaleResolutionType.COUPON_COMPENSATION.value(),
                null, null, null, 100L, 600L, "補償");

        verify(couponGrpcClient).grantSellerCompensationCoupon(
                eq(String.valueOf(SELLER)), eq(String.valueOf(BUYER)), eq("100"), eq("600"), eq("補償"),
                eq(CASE_NO), eq(String.valueOf(CASE_ID)));
    }

    @Test
    void returnRefund_isUnsupportedAndDoesNotAdvance() {
        AfterSalesBusinessException ex = assertThrows(AfterSalesBusinessException.class, () ->
                service.resolve(SELLER, CASE_NO, AfterSaleResolutionType.RETURN_REFUND.value(),
                        null, null, null, null, null, null));

        assertEquals(GrpcResponseCode.INVALID_PARAM.code(), ex.code());
        verify(resolutionMapper, never()).insert(any());
        verify(caseMapper, never()).markReturnPending(anyString(), any(), anyString(), any(), any());
    }

    @Test
    void resolve_callerIdDiffersFromCaseStoreId_throwsNotOwner() {
        Long wrongCallerId = 9999999999L;

        AfterSalesBusinessException ex = assertThrows(
                AfterSalesBusinessException.class,
                () -> service.resolve(wrongCallerId, CASE_NO, AfterSaleResolutionType.FULL_REFUND_NO_RETURN.value(),
                        null, null, null, null, null, null));
        assertEquals(GrpcResponseCode.AFTERSALE_NOT_OWNER.code(), ex.code());
    }


    @Test
    @DisplayName("全額退款（免退貨）→ 建 PENDING 退款任務，不發額外的買家操作事件")
    void fullRefundNoReturn_insertsPendingRefundTask() {
        AfterSaleCaseEntity c = pendingCase();
        c.setTransactionId("TXN1");
        when(caseMapper.selectOne(any())).thenReturn(c);
        when(properties.getRefund()).thenReturn(new AfterSalesProperties.RefundConfig());
        when(caseMapper.markRefundProcessingFromResolution(CASE_NO)).thenReturn(1);

        service.resolve(SELLER, CASE_NO, AfterSaleResolutionType.FULL_REFUND_NO_RETURN.value(),
                null, null, null, null, null, null);

        ArgumentCaptor<RefundTaskEntity> taskCaptor = ArgumentCaptor.forClass(RefundTaskEntity.class);
        verify(refundTaskMapper).insert(taskCaptor.capture());
        assertEquals(CASE_NO, taskCaptor.getValue().getCaseNo());
        assertEquals("TXN1", taskCaptor.getValue().getTransactionId());
        assertEquals(WorkerTaskStatus.PENDING.value(), taskCaptor.getValue().getStatus());
    }
}
