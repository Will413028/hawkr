package io.github.will413028.hawkr.order.repository;

import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.LocalDateTime;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class GrantPaymentTaskRepositoryCleanupScopeTest {
    @Test
    @DisplayName("deleteCompletedBefore 只帶 DONE(20)，不含 MANUAL_INTERVENTION(40)")
    void cleanupScope_doneOnly() {
        GrantPaymentTaskRepository repo = mock(GrantPaymentTaskRepository.class);
        LocalDateTime before = LocalDateTime.of(2026, 1, 1, 0, 0);
        when(repo.deleteCompletedBefore(before)).thenCallRealMethod();

        repo.deleteCompletedBefore(before);

        verify(repo).deleteCompletedBeforeByStatus(eq(before), eq(WorkerTaskStatus.DONE.value()));
    }
}
