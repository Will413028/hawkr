package io.github.will413028.hawkr.aftersales.scheduler;

import com.baomidou.mybatisplus.core.MybatisConfiguration;
import com.baomidou.mybatisplus.core.metadata.TableInfoHelper;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import io.github.will413028.hawkr.aftersales.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.RefundTaskMapper;
import io.github.will413028.hawkr.aftersales.mapper.SellerCancelRequestMapper;
import io.github.will413028.hawkr.aftersales.mq.AfterSalesEventPublisherImpl;
import io.github.will413028.hawkr.aftersales.service.AfterSaleAuditService;
import io.github.will413028.hawkr.common.utils.code.AfterSalePlatformDecisionOutcome;
import io.github.will413028.hawkr.common.utils.code.PaymentMethod;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.payment.grpc.CreateRefundResponse;
import io.github.will413028.hawkr.payment.grpc.RefundDetail;
import org.apache.ibatis.builder.MapperBuilderAssistant;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.util.List;

import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class RefundTaskWorkerClaimTest {
    @Mock private RefundTaskMapper refundTaskMapper;
    @Mock private AfterSaleCaseMapper caseMapper;
    @Mock private SellerCancelRequestMapper cancelMapper;
    @Mock private PaymentGrpcClient paymentGrpcClient;
    @Mock private AfterSaleAuditService auditService;
    @Mock private AfterSalesEventPublisherImpl eventPublisher;

    private RefundTaskWorker worker;

    @BeforeAll
    static void initLambdaCache() {
        MybatisConfiguration config = new MybatisConfiguration();
        MapperBuilderAssistant assistant = new MapperBuilderAssistant(config, "");
        TableInfoHelper.initTableInfo(assistant, RefundTaskEntity.class);
    }

    @BeforeEach
    void setUp() {
        worker = new RefundTaskWorker(refundTaskMapper, caseMapper, cancelMapper,
                paymentGrpcClient, auditService, eventPublisher);
        when(refundTaskMapper.selectList(any())).thenReturn(List.of(pendingTask()));
        when(refundTaskMapper.selectById(1001L)).thenReturn(pendingTask());
    }

    @Test
    void claimSucceeds_callsCreateRefund() {
        when(refundTaskMapper.update(any(), any())).thenReturn(1);
        when(paymentGrpcClient.createRefund(anyString(), anyString(), anyString(), anyString()))
                .thenReturn(CreateRefundResponse.newBuilder()
                        .setCode(0)
                        .setData(RefundDetail.newBuilder().setRefundNo("RF-1").build())
                        .build());

        worker.processRefundTasks();

        verify(paymentGrpcClient).createRefund(eq("TXN-1"), anyString(), anyString(), anyString());
    }

    @Test
    void claimLost_doesNotCallCreateRefund() {
        when(refundTaskMapper.update(any(), any())).thenReturn(0);

        worker.processRefundTasks();

        verify(paymentGrpcClient, never()).createRefund(anyString(), anyString(), anyString(), anyString());
    }

    @Test
    void claimLease_mustExceedCreateRefundDeadline() {
        org.junit.jupiter.api.Assertions.assertTrue(
                RefundTaskWorker.CLAIM_LEASE_SEC > PaymentGrpcClient.CREATE_REFUND_DEADLINE_SEC,
                "租約(" + RefundTaskWorker.CLAIM_LEASE_SEC + "s) 必須 > CreateRefund deadline("
                        + PaymentGrpcClient.CREATE_REFUND_DEADLINE_SEC + "s)，否則租約到期時"
                        + "原持有者仍在打 PayUni，等於沒有搶佔");
    }

    private RefundTaskEntity pendingTask() {
        RefundTaskEntity t = new RefundTaskEntity();
        t.setId(1001L);
        t.setCaseNo("A001");
        t.setOrderNo("O100");
        t.setTransactionId("TXN-1");
        t.setRefundAmount(500L);
        t.setPaymentMethod(PaymentMethod.CREDIT_CARD.value());
        t.setRefundOutcome(AfterSalePlatformDecisionOutcome.FULL_REFUND.value());
        t.setStatus(WorkerTaskStatus.PENDING.value());
        t.setRetryCount(0);
        return t;
    }
}
