package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.common.utils.code.IdempotencyRequestStatus;
import io.github.will413028.hawkr.product.entity.IdempotencyRequestEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.Optional;

@Mapper
public interface IdempotencyRepository extends BaseMapper<IdempotencyRequestEntity> {
    @Select("SELECT * FROM idempotency_request WHERE key = #{key}")
    Optional<IdempotencyRequestEntity> findByKey(@Param("key") String key);

    @Select("SELECT * FROM idempotency_request WHERE key = #{key} AND store_id = #{storeId}")
    Optional<IdempotencyRequestEntity> findByKeyAndStoreId(@Param("key") String key, @Param("storeId") Long storeId);

    default int tryInsert(String key, Long storeId, String endpoint, String requestHash) {
        return tryInsertWithStatus(key, storeId, endpoint, requestHash,
                IdempotencyRequestStatus.IN_PROGRESS.value());
    }

    @Update("""
        INSERT INTO idempotency_request (key, store_id, endpoint, status, request_hash)
        VALUES (#{key}, #{storeId}, #{endpoint}, #{status}, #{requestHash})
        ON CONFLICT DO NOTHING
        """)
    int tryInsertWithStatus(@Param("key") String key, @Param("storeId") Long storeId,
                            @Param("endpoint") String endpoint, @Param("requestHash") String requestHash,
                            @Param("status") String status);

    default int markSucceeded(String key, Long storeId, String responseBody) {
        return markStatus(key, storeId, IdempotencyRequestStatus.SUCCEEDED.value(), responseBody);
    }

    default int markFailed(String key, Long storeId) {
        return markStatus(key, storeId, IdempotencyRequestStatus.FAILED.value(), null);
    }

    @Update("""
        UPDATE idempotency_request
        SET status = #{status},
            response_body = COALESCE(CAST(#{responseBody} AS jsonb), response_body)
        WHERE key = #{key} AND store_id = #{storeId}
        """)
    int markStatus(@Param("key") String key, @Param("storeId") Long storeId,
                   @Param("status") String status, @Param("responseBody") String responseBody);

    @Update("DELETE FROM idempotency_request WHERE created_at < NOW() - INTERVAL '24 hours'")
    int deleteExpired();

    @Update("DELETE FROM idempotency_request WHERE key = #{key} AND store_id = #{storeId}")
    int deleteByKeyAndStoreId(@Param("key") String key, @Param("storeId") Long storeId);
}
