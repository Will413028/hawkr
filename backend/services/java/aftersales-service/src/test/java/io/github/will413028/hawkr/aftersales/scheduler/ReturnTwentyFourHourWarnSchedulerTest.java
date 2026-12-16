package io.github.will413028.hawkr.aftersales.scheduler;

import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.service.AfterSalesEventPublisher;
import io.github.will413028.hawkr.common.mq.MqConstants;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.time.LocalDateTime;
import java.util.List;

import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class ReturnTwentyFourHourWarnSchedulerTest {
    @Mock private AfterSaleCaseMapper caseMapper;
    @Mock private AfterSalesEventPublisher eventPublisher;

    private ReturnTwentyFourHourWarnScheduler scheduler;

    @BeforeEach
    void setUp() {
        scheduler = new ReturnTwentyFourHourWarnScheduler(caseMapper, eventPublisher);
        when(caseMapper.findStorePickup24hWarnCandidates(any(), any(), eq(200))).thenReturn(List.of());
        when(caseMapper.findConfirmReceipt24hWarnCandidates(any(), any(), eq(200))).thenReturn(List.of());
        when(caseMapper.findShipBack24hWarnCandidates(any(), any(), eq(200))).thenReturn(List.of());
    }

    @Test
    void storePickup_candidateMatches_publishesThenStamps() {
        AfterSaleCaseEntity entity = caseWith("A001", "O100", "26", "3002");
        entity.setStorePickupDeadlineAt(LocalDateTime.of(2026, 5, 23, 1, 0));

        when(caseMapper.findStorePickup24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("A001"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(true);

        scheduler.checkWarnings();

        verify(eventPublisher).tryPublishCaseTransitionWithContext(
                eq("aftersales.case.return_at_store_24h"),
                eq(MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_AT_STORE_24H),
                eq("A001"), eq("O100"), eq(2001L), eq(1001L), eq("system"), anyMap());

        InOrder inOrder = inOrder(eventPublisher, caseMapper);
        inOrder.verify(eventPublisher).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap());
        inOrder.verify(caseMapper).stampStorePickup24hWarned(eq("A001"), any(LocalDateTime.class));
    }

    @Test
    void storePickup_publishFails_doesNotStamp() {
        AfterSaleCaseEntity entity = caseWith("A002", "O200", "26", "3002");
        entity.setStorePickupDeadlineAt(LocalDateTime.of(2026, 5, 23, 1, 0));

        when(caseMapper.findStorePickup24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("A002"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(false);

        scheduler.checkWarnings();

        verify(eventPublisher).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap());
        verify(caseMapper, never()).stampStorePickup24hWarned(anyString(), any());
    }

    @Test
    void confirmReceipt_candidateMatches_publishesThenStamps() {
        AfterSaleCaseEntity entity = caseWith("B001", "O200", "27", "3001");
        entity.setAutoConfirmAt(LocalDateTime.of(2026, 5, 23, 1, 0));

        when(caseMapper.findConfirmReceipt24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("B001"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(true);

        scheduler.checkWarnings();

        verify(eventPublisher).tryPublishCaseTransitionWithContext(
                eq("aftersales.case.return_delivered_24h"),
                eq(MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_DELIVERED_24H),
                eq("B001"), eq("O200"), eq(2001L), eq(1001L), eq("system"), anyMap());

        InOrder inOrder = inOrder(eventPublisher, caseMapper);
        inOrder.verify(eventPublisher).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap());
        inOrder.verify(caseMapper).stampConfirmReceipt24hWarned(eq("B001"), any(LocalDateTime.class));
    }

    @Test
    void confirmReceipt_publishFails_doesNotStamp() {
        AfterSaleCaseEntity entity = caseWith("B002", "O220", "27", "3001");
        entity.setAutoConfirmAt(LocalDateTime.of(2026, 5, 23, 1, 0));

        when(caseMapper.findConfirmReceipt24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("B002"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(false);

        scheduler.checkWarnings();

        verify(caseMapper, never()).stampConfirmReceipt24hWarned(anyString(), any());
    }

    @Test
    void shipBack_candidateMatches_publishesThenStamps() {
        AfterSaleCaseEntity entity = caseWith("C001", "O300", "20", "3001");
        entity.setShipBackDeadlineAt(LocalDateTime.of(2026, 6, 20, 1, 0));

        when(caseMapper.findShipBack24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("C001"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(true);

        scheduler.checkWarnings();

        verify(eventPublisher).tryPublishCaseTransitionWithContext(
                eq("aftersales.case.return_pending_24h"),
                eq(MqConstants.EVENT_TYPE_AFTERSALES_CASE_RETURN_PENDING_24H),
                eq("C001"), eq("O300"), eq(2001L), eq(1001L), eq("system"), anyMap());

        InOrder inOrder = inOrder(eventPublisher, caseMapper);
        inOrder.verify(eventPublisher).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap());
        inOrder.verify(caseMapper).stampShipBack24hWarned(eq("C001"), any(LocalDateTime.class));
    }

    @Test
    void shipBack_publishFails_doesNotStamp() {
        AfterSaleCaseEntity entity = caseWith("C002", "O320", "20", "3001");
        entity.setShipBackDeadlineAt(LocalDateTime.of(2026, 6, 20, 1, 0));

        when(caseMapper.findShipBack24hWarnCandidates(any(), any(), eq(200)))
                .thenReturn(List.of("C002"));
        when(caseMapper.selectOne(any())).thenReturn(entity);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap()))
                .thenReturn(false);

        scheduler.checkWarnings();

        verify(caseMapper, never()).stampShipBack24hWarned(anyString(), any());
    }

    @Test
    void noCandidates_noPublishCalls() {
        scheduler.checkWarnings();

        verify(caseMapper, never()).stampStorePickup24hWarned(anyString(), any());
        verify(caseMapper, never()).stampConfirmReceipt24hWarned(anyString(), any());
        verify(caseMapper, never()).stampShipBack24hWarned(anyString(), any());
        verify(eventPublisher, never()).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap());
    }

    private AfterSaleCaseEntity caseWith(String caseNo, String orderNo, String status, String returnShippingMethod) {
        AfterSaleCaseEntity e = new AfterSaleCaseEntity();
        e.setCaseNo(caseNo);
        e.setOrderNo(orderNo);
        e.setStatus(status);
        e.setReturnShippingMethod(returnShippingMethod);
        e.setBuyerId(2001L);
        e.setStoreId(1001L);
        return e;
    }
}
