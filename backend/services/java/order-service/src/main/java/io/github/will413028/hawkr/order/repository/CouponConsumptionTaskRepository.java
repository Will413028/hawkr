package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.CouponConsumptionTaskEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

public interface CouponConsumptionTaskRepository extends BaseMapper<CouponConsumptionTaskEntity> {
    default List<CouponConsumptionTaskEntity> findRetryable(int limit) {
        return findRetryableByStatus(limit,
                OrderConstants.TASK_STATUS_PENDING,
                OrderConstants.TASK_STATUS_FAILED,
                OrderConstants.TASK_STATUS_PROCESSING);
    }

    @Select("""
        SELECT * FROM coupon_consumption_tasks
        WHERE status IN (#{statusPending}, #{statusFailed}, #{statusProcessing})
        AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        ORDER BY created_at, task_id
        LIMIT #{limit}
    """)
    List<CouponConsumptionTaskEntity> findRetryableByStatus(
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
        UPDATE coupon_consumption_tasks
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
        UPDATE coupon_consumption_tasks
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

    default int enqueueRelease(long taskId, String orderNo, String couponInstanceId) {
        return enqueueTask(taskId, orderNo, OrderConstants.COUPON_TASK_TYPE_RELEASE, couponInstanceId,
                OrderConstants.TASK_STATUS_PENDING, OrderConstants.DEFAULT_MAX_RETRY_COUNT);
    }

    @Insert("""
        INSERT INTO coupon_consumption_tasks
            (task_id, order_no, task_type, coupon_instance_id, status, retry_count, max_retry_count, next_retry_time)
        VALUES (#{taskId}, #{orderNo}, #{taskType}, #{couponInstanceId}, #{status}, 0, #{maxRetryCount}, NOW())
        ON CONFLICT (order_no, task_type) DO NOTHING
    """)
    int enqueueTask(
            @Param("taskId") long taskId,
            @Param("orderNo") String orderNo,
            @Param("taskType") String taskType,
            @Param("couponInstanceId") String couponInstanceId,
            @Param("status") String status,
            @Param("maxRetryCount") int maxRetryCount);

    @Insert("""
        INSERT INTO coupon_consumption_tasks
            (task_id, order_no, task_type, coupon_instance_id, status, retry_count, max_retry_count, next_retry_time)
        VALUES (#{taskId}, #{orderNo}, #{taskType}, #{couponInstanceId}, #{status}, 0, #{maxRetryCount}, NOW() + make_interval(secs => #{delaySeconds}))
        ON CONFLICT (order_no, task_type) DO UPDATE
            SET status = EXCLUDED.status, retry_count = 0, next_retry_time = EXCLUDED.next_retry_time, updated_at = NOW()
    """)
    int enqueueTaskAfter(
            @Param("taskId") long taskId,
            @Param("orderNo") String orderNo,
            @Param("taskType") String taskType,
            @Param("couponInstanceId") String couponInstanceId,
            @Param("status") String status,
            @Param("maxRetryCount") int maxRetryCount,
            @Param("delaySeconds") int delaySeconds);

    default int enqueueReleaseAfter(long taskId, String orderNo, String couponInstanceId, int delaySeconds) {
        return enqueueTaskAfter(taskId, orderNo, OrderConstants.COUPON_TASK_TYPE_RELEASE, couponInstanceId,
                OrderConstants.TASK_STATUS_PENDING, OrderConstants.DEFAULT_MAX_RETRY_COUNT, delaySeconds);
    }

    default int markReleaseDone(String orderNo) {
        return markDoneByOrderNoAndType(orderNo, OrderConstants.COUPON_TASK_TYPE_RELEASE, OrderConstants.TASK_STATUS_DONE);
    }

    @Update("UPDATE coupon_consumption_tasks SET status = #{status}, updated_at = NOW() WHERE order_no = #{orderNo} AND task_type = #{taskType}")
    int markDoneByOrderNoAndType(@Param("orderNo") String orderNo, @Param("taskType") String taskType, @Param("status") String status);

    default int markDone(long taskId) {
        return markDoneByStatus(taskId, OrderConstants.TASK_STATUS_DONE);
    }

    @Update("UPDATE coupon_consumption_tasks SET status = #{status}, updated_at = NOW() WHERE task_id = #{taskId}")
    int markDoneByStatus(@Param("taskId") long taskId, @Param("status") String status);

    default int markManualIntervention(long taskId) {
        return markManualInterventionByStatus(taskId, OrderConstants.TASK_STATUS_MANUAL_INTERVENTION);
    }

    @Update("UPDATE coupon_consumption_tasks SET status = #{status}, updated_at = NOW() WHERE task_id = #{taskId}")
    int markManualInterventionByStatus(@Param("taskId") long taskId, @Param("status") String status);

    default int deleteCompletedBefore(LocalDateTime before) {
        return deleteCompletedBeforeByStatus(before,
                OrderConstants.TASK_STATUS_DONE,
                OrderConstants.TASK_STATUS_MANUAL_INTERVENTION);
    }

    @Delete("DELETE FROM coupon_consumption_tasks WHERE status IN (#{statusDone}, #{statusIntervention}) AND updated_at < #{before}")
    int deleteCompletedBeforeByStatus(
            @Param("before") LocalDateTime before,
            @Param("statusDone") String statusDone,
            @Param("statusIntervention") String statusIntervention);
}
