package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.order.entity.GrantPaymentTaskEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

public interface GrantPaymentTaskRepository extends BaseMapper<GrantPaymentTaskEntity> {
    @Select("SELECT * FROM grant_payment_tasks WHERE order_no = #{orderNo}")
    GrantPaymentTaskEntity findByOrderNo(@Param("orderNo") String orderNo);

    default List<GrantPaymentTaskEntity> findPendingTasks(int limit) {
        return findPendingTasksByStatus(limit,
                WorkerTaskStatus.PENDING.value(), WorkerTaskStatus.FAILED.value(),
                WorkerTaskStatus.PROCESSING.value());
    }

    @Select("""
        SELECT * FROM grant_payment_tasks
        WHERE status IN (#{pending}, #{failed}, #{processing})
          AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        ORDER BY created_at ASC, task_id ASC
        LIMIT #{limit}
        """)
    List<GrantPaymentTaskEntity> findPendingTasksByStatus(@Param("limit") int limit,
                                                          @Param("pending") String pending,
                                                          @Param("failed") String failed,
                                                          @Param("processing") String processing);

    default int claimTask(long taskId, LocalDateTime leaseUntil) {
        return claimTaskByStatus(taskId, leaseUntil, WorkerTaskStatus.PROCESSING.value(),
                WorkerTaskStatus.PENDING.value(), WorkerTaskStatus.FAILED.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{processing},
            next_retry_time = #{leaseUntil},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status IN (#{pending}, #{failed}, #{processing})
          AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        """)
    int claimTaskByStatus(@Param("taskId") long taskId, @Param("leaseUntil") LocalDateTime leaseUntil,
                          @Param("processing") String processing,
                          @Param("pending") String pending, @Param("failed") String failed);

    default int deferForPayoutHold(long taskId, LocalDateTime nextEligibleAt, String reason) {
        return deferForPayoutHoldByStatus(taskId, nextEligibleAt, reason,
                WorkerTaskStatus.PENDING.value(), WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{pending},
            next_retry_time = #{nextEligibleAt},
            last_error = #{reason},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status = #{processing}
        """)
    int deferForPayoutHoldByStatus(@Param("taskId") long taskId,
                                   @Param("nextEligibleAt") LocalDateTime nextEligibleAt,
                                   @Param("reason") String reason,
                                   @Param("pending") String pending,
                                   @Param("processing") String processing);

    default int resetForRetry(String orderNo) {
        return resetForRetryByStatus(orderNo, WorkerTaskStatus.PENDING.value(),
                WorkerTaskStatus.FAILED.value(), WorkerTaskStatus.MANUAL_INTERVENTION.value(),
                WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{pending},
            retry_count = 0,
            next_retry_time = NOW(),
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status IN (#{failed}, #{manual}, #{processing})
        """)
    int resetForRetryByStatus(@Param("orderNo") String orderNo, @Param("pending") String pending,
                              @Param("failed") String failed, @Param("manual") String manual,
                              @Param("processing") String processing);

    default int markGrantTaskDone(long taskId) {
        return markGrantTaskDoneByStatus(taskId,
                WorkerTaskStatus.DONE.value(), WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{done},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status = #{processing}
        """)
    int markGrantTaskDoneByStatus(@Param("taskId") long taskId,
                                  @Param("done") String done, @Param("processing") String processing);

    default int markGrantTaskManualIntervention(long taskId, String lastError) {
        return markGrantTaskManualInterventionByStatus(taskId, lastError,
                WorkerTaskStatus.MANUAL_INTERVENTION.value(), WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{manual},
            last_error = #{lastError},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status = #{processing}
        """)
    int markGrantTaskManualInterventionByStatus(@Param("taskId") long taskId,
                                                @Param("lastError") String lastError,
                                                @Param("manual") String manual,
                                                @Param("processing") String processing);

    default int markGrantTaskMaxRetryReached(long taskId, int retryCount, String lastError) {
        return markGrantTaskMaxRetryReachedByStatus(taskId, retryCount, lastError,
                WorkerTaskStatus.MANUAL_INTERVENTION.value(), WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{manual},
            retry_count = #{retryCount},
            last_error = #{lastError},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status = #{processing}
        """)
    int markGrantTaskMaxRetryReachedByStatus(@Param("taskId") long taskId,
                                             @Param("retryCount") int retryCount,
                                             @Param("lastError") String lastError,
                                             @Param("manual") String manual,
                                             @Param("processing") String processing);

    default int markGrantTaskRetryScheduled(long taskId, int retryCount,
                                            LocalDateTime nextRetryTime, String lastError) {
        return markGrantTaskRetryScheduledByStatus(taskId, retryCount, nextRetryTime, lastError,
                WorkerTaskStatus.FAILED.value(), WorkerTaskStatus.PROCESSING.value());
    }

    @Update("""
        UPDATE grant_payment_tasks
        SET status = #{failed},
            retry_count = #{retryCount},
            next_retry_time = #{nextRetryTime},
            last_error = #{lastError},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status = #{processing}
        """)
    int markGrantTaskRetryScheduledByStatus(@Param("taskId") long taskId,
                                            @Param("retryCount") int retryCount,
                                            @Param("nextRetryTime") LocalDateTime nextRetryTime,
                                            @Param("lastError") String lastError,
                                            @Param("failed") String failed,
                                            @Param("processing") String processing);

    default int deleteCompletedBefore(LocalDateTime before) {
        return deleteCompletedBeforeByStatus(before, WorkerTaskStatus.DONE.value());
    }

    @Delete("""
        DELETE FROM grant_payment_tasks
        WHERE status = #{done}
          AND updated_at < #{before}
        """)
    int deleteCompletedBeforeByStatus(
            @Param("before") LocalDateTime before,
            @Param("done") String done);
}
