package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.entity.OrderItemEntity;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.List;

public interface OrderItemRepository extends BaseMapper<OrderItemEntity> {
    @Select("SELECT * FROM order_items WHERE order_no = #{orderNo} ORDER BY id ASC")
    List<OrderItemEntity> findByOrderNo(@Param("orderNo") String orderNo);

    @Select("SELECT * FROM order_items WHERE id = #{id}")
    OrderItemEntity findById(@Param("id") long id);

    @Select("SELECT * FROM order_items WHERE id = #{id} FOR UPDATE")
    OrderItemEntity findByIdForUpdate(@Param("id") long id);

    @Update("UPDATE order_items SET refund_status = #{refundStatus} WHERE id = #{id}")
    int updateRefundStatus(@Param("id") long id, @Param("refundStatus") String refundStatus);

    @Select("SELECT COUNT(*) FROM order_items WHERE order_no = #{orderNo} AND refund_status IN ('20', '21')")
    int countRefundedByOrderNo(@Param("orderNo") String orderNo);

    @Select("SELECT COUNT(*) FROM order_items WHERE order_no = #{orderNo}")
    int countByOrderNo(@Param("orderNo") String orderNo);

    @Select("SELECT * FROM order_items WHERE order_no = #{orderNo} ORDER BY id ASC LIMIT 1")
    OrderItemEntity findFirstByOrderNo(@Param("orderNo") String orderNo);
}
