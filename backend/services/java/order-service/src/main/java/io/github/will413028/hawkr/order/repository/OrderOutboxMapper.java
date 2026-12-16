package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.common.utils.code.OutboxEventStatus;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

@Mapper
public interface OrderOutboxMapper extends BaseMapper<OrderOutboxEntity> {
    default List<OrderOutboxEntity> findDispatchable(LocalDateTime now, int limit) {
        return findDispatchableByStatus(now, limit,
                OutboxEventStatus.PENDING.value(), OutboxEventStatus.FAILED.value());
    }

    @Select("""
            SELECT * FROM order_outbox
            WHERE status IN (#{pending}, #{failed})
              AND (next_retry_at IS NULL OR next_retry_at <= #{now})
            ORDER BY id ASC
            LIMIT #{limit}
            """)
    List<OrderOutboxEntity> findDispatchableByStatus(@Param("now") LocalDateTime now,
                                                     @Param("limit") int limit,
                                                     @Param("pending") String pending,
                                                     @Param("failed") String failed);

    default int claimForDispatch(Long id, LocalDateTime leaseUntil, LocalDateTime now) {
        return claimForDispatchByStatus(id, leaseUntil, now,
                OutboxEventStatus.PENDING.value(), OutboxEventStatus.FAILED.value());
    }

    @Update("""
            UPDATE order_outbox
            SET next_retry_at = #{leaseUntil}
            WHERE id = #{id}
              AND status IN (#{pending}, #{failed})
              AND (next_retry_at IS NULL OR next_retry_at <= #{now})
            """)
    int claimForDispatchByStatus(@Param("id") Long id,
                                 @Param("leaseUntil") LocalDateTime leaseUntil,
                                 @Param("now") LocalDateTime now,
                                 @Param("pending") String pending,
                                 @Param("failed") String failed);

    default int markSent(Long id, LocalDateTime sentAt) {
        return markSentByStatus(id, sentAt, OutboxEventStatus.SENT.value());
    }

    @Update("""
            UPDATE order_outbox
            SET status = #{sent},
                sent_at = #{sentAt}
            WHERE id = #{id}
              AND status <> #{sent}
            """)
    int markSentByStatus(@Param("id") Long id,
                         @Param("sentAt") LocalDateTime sentAt,
                         @Param("sent") String sent);

    default int markFailedGuarded(Long id, int retryCount, LocalDateTime nextRetryAt) {
        return markFailedGuardedByStatus(id, retryCount, nextRetryAt,
                OutboxEventStatus.FAILED.value(), OutboxEventStatus.SENT.value());
    }

    @Update("""
            UPDATE order_outbox
            SET status = #{failed},
                retry_count = #{retryCount},
                next_retry_at = #{nextRetryAt}
            WHERE id = #{id}
              AND status <> #{sent}
            """)
    int markFailedGuardedByStatus(@Param("id") Long id,
                                  @Param("retryCount") int retryCount,
                                  @Param("nextRetryAt") LocalDateTime nextRetryAt,
                                  @Param("failed") String failed,
                                  @Param("sent") String sent);

    default int markDeadGuarded(Long id) {
        return markDeadGuardedByStatus(id,
                OutboxEventStatus.DEAD.value(), OutboxEventStatus.SENT.value());
    }

    @Update("""
            UPDATE order_outbox
            SET status = #{dead},
                next_retry_at = NULL
            WHERE id = #{id}
              AND status <> #{sent}
            """)
    int markDeadGuardedByStatus(@Param("id") Long id,
                                @Param("dead") String dead,
                                @Param("sent") String sent);
}
