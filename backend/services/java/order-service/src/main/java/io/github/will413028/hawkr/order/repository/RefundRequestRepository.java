package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.entity.RefundRequestEntity;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.List;

public interface RefundRequestRepository extends BaseMapper<RefundRequestEntity> {
    @Select("SELECT * FROM refund_requests WHERE request_no = #{requestNo}")
    RefundRequestEntity findByRequestNo(@Param("requestNo") String requestNo);

    @Select("SELECT * FROM refund_requests WHERE request_no = #{requestNo} FOR UPDATE")
    RefundRequestEntity findByRequestNoForUpdate(@Param("requestNo") String requestNo);

    @Select("SELECT * FROM refund_requests WHERE order_no = #{orderNo} ORDER BY created_at ASC, request_no ASC")
    List<RefundRequestEntity> findByOrderNo(@Param("orderNo") String orderNo);

    @Update("""
        UPDATE refund_requests
        SET status = #{status}, updated_at = NOW()
        WHERE request_no = #{requestNo}
    """)
    int updateStatus(@Param("requestNo") String requestNo, @Param("status") String status);
}
