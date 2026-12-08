package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.FavoriteCountEventDedupEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;

import java.time.LocalDateTime;

@Mapper
public interface FavoriteCountEventDedupRepository extends BaseMapper<FavoriteCountEventDedupEntity> {
    @Insert("""
        INSERT INTO favorite_count_event_dedup(event_id, event_type, product_id)
        VALUES (#{eventId}::uuid, #{eventType}, #{productId})
        ON CONFLICT (event_id) DO NOTHING
        """)
    int insertIfAbsent(@Param("eventId") String eventId,
                       @Param("eventType") String eventType,
                       @Param("productId") Long productId);

    @Delete("DELETE FROM favorite_count_event_dedup WHERE consumed_at < #{before}")
    int deleteBefore(@Param("before") LocalDateTime before);
}
