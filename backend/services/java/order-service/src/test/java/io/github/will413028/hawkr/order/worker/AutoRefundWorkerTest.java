package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.PaymentMethod;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.AutoRefundTaskEntity;
import io.github.will413028.hawkr.order.grpc.client.PaymentGrpcClient;
import io.github.will413028.hawkr.order.repository.AutoRefundTaskRepository;
import io.github.will413028.hawkr.order.repository.OrderRepository;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.util.List;

import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class AutoRefundWorkerTest {
    @Mock private AutoRefundTaskRepository autoRefundTaskRepository;
    @Mock private PaymentGrpcClient paymentGrpcClient;
    @Mock private OrderRepository orderRepository;
    @Mock private AutoRefundTxHandler autoRefundTxHandler;

    @InjectMocks private AutoRefundWorker worker;

    @BeforeAll
    static void initTsid() {
        try { TsidUtil.init(300, 0); } catch (IllegalStateException ignored) { }
    }

    private AutoRefundTaskEntity nonAtmPendingTask() {
        AutoRefundTaskEntity t = new AutoRefundTaskEntity();
        t.setTaskId(123456789L);
        t.setOrderNo("O400280260");
        t.setTransactionId("T123");
        t.setAmount(500L);
        t.setPaymentMethod(PaymentMethod.CREDIT_CARD.value());
        t.setStatus(OrderConstants.TASK_STATUS_PENDING);
        t.setRetryCount(0);
        t.setMaxRetryCount(3);
        return t;
    }

    @Test
    void createRefundEnvelopeFailed_doesNotMarkDone_goesToUpdateFailed() {
        AutoRefundTaskEntity task = nonAtmPendingTask();
        when(autoRefundTaskRepository.findRetryable(anyInt())).thenReturn(List.of(task));
        when(autoRefundTaskRepository.claimTask(anyLong(), any())).thenReturn(1);
        when(paymentGrpcClient.createRefund(anyString(), anyLong(), anyString(), anyString()))
                .thenThrow(new IllegalStateException("createRefund 失敗: code=500, message=退款失敗: PayUni 拒退"));

        worker.process();

        verify(autoRefundTaskRepository, never()).markDoneByStatus(anyLong(), any());
        verify(autoRefundTxHandler, never()).completeAutoRefund(any(), any());
        verify(autoRefundTaskRepository, times(1)).updateFailed(eq(123456789L), any(), any(), anyInt());
    }

    @Test
    void claimLost_doesNotCallGrpcOrWriteAnyStatus() {
        AutoRefundTaskEntity task = nonAtmPendingTask();
        when(autoRefundTaskRepository.findRetryable(anyInt())).thenReturn(List.of(task));
        when(autoRefundTaskRepository.claimTask(anyLong(), any())).thenReturn(0);

        worker.process();

        verifyNoInteractions(paymentGrpcClient);
        verify(autoRefundTxHandler, never()).completeAutoRefund(any(), any());
        verify(autoRefundTaskRepository, never()).markDoneByStatus(anyLong(), any());
        verify(autoRefundTaskRepository, never()).updateFailed(anyLong(), any(), any(), anyInt());
        verify(autoRefundTaskRepository, never()).markManualIntervention(anyLong());
    }

    @Test
    void claimUsesFutureLease_longerThanCreateRefundDeadline() {
        org.junit.jupiter.api.Assertions.assertTrue(
                AutoRefundWorker.CLAIM_LEASE_SEC > PaymentGrpcClient.MONEY_MOVEMENT_DEADLINE_SEC,
                "租約長度必須大於 createRefund 的 deadline，否則原持有者還在跑租約就到期，搶佔等於沒有");

        AutoRefundTaskEntity task = nonAtmPendingTask();
        when(autoRefundTaskRepository.findRetryable(anyInt())).thenReturn(List.of(task));
        when(autoRefundTaskRepository.claimTask(anyLong(), any())).thenReturn(0);

        java.time.LocalDateTime before = io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc();
        worker.process();
        java.time.LocalDateTime after = io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc();

        org.mockito.ArgumentCaptor<java.time.LocalDateTime> captor =
                org.mockito.ArgumentCaptor.forClass(java.time.LocalDateTime.class);
        verify(autoRefundTaskRepository).claimTask(eq(123456789L), captor.capture());
        java.time.LocalDateTime lease = captor.getValue();
        org.junit.jupiter.api.Assertions.assertFalse(
                lease.isBefore(before.plusSeconds(AutoRefundWorker.CLAIM_LEASE_SEC)),
                "租約不得早於 now + CLAIM_LEASE_SEC");
        org.junit.jupiter.api.Assertions.assertFalse(
                lease.isAfter(after.plusSeconds(AutoRefundWorker.CLAIM_LEASE_SEC)),
                "租約不得晚於 now + CLAIM_LEASE_SEC");
    }
}
