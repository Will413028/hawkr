package io.github.will413028.hawkr.aftersales.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.aftersales.entity.RefundTaskEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Update;

@Mapper
public interface RefundTaskMapper extends BaseMapper<RefundTaskEntity> {
    @Update("""
        UPDATE refund_tasks
        SET resync_at = #{leaseUntil}
        WHERE id = #{id}
          AND status = #{status}
          AND (resync_at IS NULL OR resync_at <= #{now})
        """)
    int claimForResync(
            @Param("id") Long id,
            @Param("status") String status,
            @Param("now") java.time.LocalDateTime now,
            @Param("leaseUntil") java.time.LocalDateTime leaseUntil
    );
}
