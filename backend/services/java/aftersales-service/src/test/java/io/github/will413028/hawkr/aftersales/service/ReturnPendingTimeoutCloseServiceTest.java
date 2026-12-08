package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.time.LocalDateTime;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.ArgumentMatchers.*;
import static org.mockito.Mockito.*;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class ReturnPendingTimeoutCloseServiceTest {
    @Mock private AfterSaleCaseMapper caseMapper;
    @Mock private AfterSaleAuditService auditService;
    @Mock private AfterSalesEventPublisher eventPublisher;

    private ReturnPendingTimeoutCloseService service;
    private final LocalDateTime now = LocalDateTime.of(2026, 8, 8, 3, 0);

    private final EventPrincipals principals = new EventPrincipals(4001L, 5001L);

    @BeforeEach
    void setUp() {
        AfterSalesProperties properties = new AfterSalesProperties();
        properties.getReturnConfig().setTimeoutDays(7);
        service = new ReturnPendingTimeoutCloseService(caseMapper, auditService, eventPublisher, properties);
    }

    @Test
    void casSucceedsAndPublishSucceeds_closesCase() {
        when(caseMapper.markReturnPendingTimeoutAutoClosed(eq("A001"), any())).thenReturn(1);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap(), any()))
                .thenReturn(true);

        assertTrue(service.closeExpiredCase(expiredCase("A001"), now, principals));

        verify(auditService).log(eq("A001"), isNull(), isNull(), anyString(), anyString(), any());
        verify(eventPublisher).tryPublishCaseTransitionWithContext(
                eq("aftersales.case.auto_completed_return_pending_timeout"),
                anyString(), eq("A001"), eq("O100"), eq(2001L), eq(1001L), eq("system"), anyMap(),
                eq(principals));
    }

    @Test
    void casAffectedZero_returnsFalseWithoutSideEffects() {
        when(caseMapper.markReturnPendingTimeoutAutoClosed(eq("A002"), any())).thenReturn(0);

        assertFalse(service.closeExpiredCase(expiredCase("A002"), now, principals));

        verify(auditService, never()).log(anyString(), any(), any(), anyString(), anyString(), any());
        verify(eventPublisher, never()).tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap(), any());
    }

    @Test
    void publishFails_throwsSoTxRollsBack() {
        when(caseMapper.markReturnPendingTimeoutAutoClosed(eq("A003"), any())).thenReturn(1);
        when(eventPublisher.tryPublishCaseTransitionWithContext(
                anyString(), anyString(), anyString(), anyString(), any(), any(), anyString(), anyMap(), any()))
                .thenReturn(false);

        assertThrows(EventPublishFailedException.class,
                () -> service.closeExpiredCase(expiredCase("A003"), now, principals));
    }

    private AfterSaleCaseEntity expiredCase(String caseNo) {
        AfterSaleCaseEntity e = new AfterSaleCaseEntity();
        e.setCaseNo(caseNo);
        e.setOrderNo("O100");
        e.setStatus("20");
        e.setBuyerId(2001L);
        e.setStoreId(1001L);
        e.setReturnShippingMethod("3001");
        e.setShipBackDeadlineAt(now.minusHours(1));
        return e;
    }
}
