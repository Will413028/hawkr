package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.CartCleanupRetryTaskEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

public interface CartCleanupRetryTaskRepository extends BaseMapper<CartCleanupRetryTaskEntity> {
    default List<CartCleanupRetryTaskEntity> findRetryable(int limit) {
        return findRetryableByStatus(limit,
                OrderConstants.TASK_STATUS_PENDING,
                OrderConstants.TASK_STATUS_FAILED,
                OrderConstants.TASK_STATUS_PROCESSING);
    }

    @Select("""
        SELECT * FROM cart_cleanup_retry_tasks
        WHERE status IN (#{statusPending}, #{statusFailed}, #{statusProcessing})
        AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        ORDER BY created_at, task_id
        LIMIT #{limit}
    """)
    List<CartCleanupRetryTaskEntity> findRetryableByStatus(
            @Param("limit") int limit,
            @Param("statusPending") String statusPending,
            @Param("statusFailed") String statusFailed,
            @Param("statusProcessing") String statusProcessing);

    default int claimTask(long taskId, LocalDateTime leaseUntil) {
        return claimTaskByStatus(taskId, leaseUntil,
                OrderConstants.TASK_STATUS_PROCESSING,
                OrderConstants.TASK_STATUS_PENDING,
                OrderConstants.TASK_STATUS_FAILED);
    }

    @Update("""
        UPDATE cart_cleanup_retry_tasks
        SET status = #{statusProcessing},
            next_retry_time = #{leaseUntil},
            updated_at = NOW()
        WHERE task_id = #{taskId}
          AND status IN (#{statusPending}, #{statusFailed}, #{statusProcessing})
          AND (next_retry_time IS NULL OR next_retry_time <= NOW())
    """)
    int claimTaskByStatus(
            @Param("taskId") long taskId,
            @Param("leaseUntil") LocalDateTime leaseUntil,
            @Param("statusProcessing") String statusProcessing,
            @Param("statusPending") String statusPending,
            @Param("statusFailed") String statusFailed);

    @Update("""
        UPDATE cart_cleanup_retry_tasks
        SET status = #{status}, last_error = #{lastError},
            retry_count = retry_count + 1,
            next_retry_time = NOW() + (INTERVAL '1 second' * #{retryDelaySeconds}),
            updated_at = NOW()
        WHERE task_id = #{taskId}
    """)
    int updateFailed(
            @Param("taskId") long taskId,
            @Param("status") String status,
            @Param("lastError") String lastError,
            @Param("retryDelaySeconds") int retryDelaySeconds
    );

    default int markDone(long taskId) {
        return markDoneByStatus(taskId, OrderConstants.TASK_STATUS_DONE);
    }

    @Update("UPDATE cart_cleanup_retry_tasks SET status = #{status}, updated_at = NOW() WHERE task_id = #{taskId}")
    int markDoneByStatus(@Param("taskId") long taskId, @Param("status") String status);

    default int markManualIntervention(long taskId) {
        return markManualInterventionByStatus(taskId, OrderConstants.TASK_STATUS_MANUAL_INTERVENTION);
    }

    @Update("UPDATE cart_cleanup_retry_tasks SET status = #{status}, updated_at = NOW() WHERE task_id = #{taskId}")
    int markManualInterventionByStatus(@Param("taskId") long taskId, @Param("status") String status);

    default int deleteCompletedBefore(LocalDateTime before) {
        return deleteCompletedBeforeByStatus(before,
                OrderConstants.TASK_STATUS_DONE,
                OrderConstants.TASK_STATUS_MANUAL_INTERVENTION);
    }

    @Delete("DELETE FROM cart_cleanup_retry_tasks WHERE status IN (#{statusDone}, #{statusIntervention}) AND updated_at < #{before}")
    int deleteCompletedBeforeByStatus(
            @Param("before") LocalDateTime before,
            @Param("statusDone") String statusDone,
            @Param("statusIntervention") String statusIntervention);
}
