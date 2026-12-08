package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.entity.PaymentEventDedupEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

public interface PaymentEventDedupRepository extends BaseMapper<PaymentEventDedupEntity> {
    @Select("SELECT * FROM payment_event_dedup WHERE transaction_id = #{transactionId}")
    PaymentEventDedupEntity findByTransactionId(@Param("transactionId") String transactionId);

    @Insert("""
        INSERT INTO payment_event_dedup (transaction_id, order_no, event_type, payload_hash, processed_time)
        VALUES (#{transactionId}, #{orderNo}, #{eventType}, #{payloadHash}, NOW())
        ON CONFLICT (transaction_id) DO NOTHING
    """)
    int insertIdempotent(
            @Param("transactionId") String transactionId,
            @Param("orderNo") String orderNo,
            @Param("eventType") String eventType,
            @Param("payloadHash") String payloadHash
    );

    @Delete("DELETE FROM payment_event_dedup WHERE processed_time < NOW() - INTERVAL '7 days'")
    int deleteExpired();
}
