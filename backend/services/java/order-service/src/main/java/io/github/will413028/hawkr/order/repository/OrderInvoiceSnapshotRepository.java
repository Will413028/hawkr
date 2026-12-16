package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.entity.OrderInvoiceSnapshotEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

@Mapper
public interface OrderInvoiceSnapshotRepository extends BaseMapper<OrderInvoiceSnapshotEntity> {
    @Select("""
            SELECT * FROM order_invoice_snapshots
            WHERE order_no = #{orderNo}
            ORDER BY snapshot_version DESC
            LIMIT 1
            """)
    OrderInvoiceSnapshotEntity findLatestByOrderNo(@Param("orderNo") String orderNo);

    @Select("""
            SELECT * FROM order_invoice_snapshots
            WHERE order_no = #{orderNo}
              AND revision_idempotency_key = #{idempotencyKey}
            """)
    OrderInvoiceSnapshotEntity findByRevisionIdempotencyKey(@Param("orderNo") String orderNo,
                                                            @Param("idempotencyKey") String idempotencyKey);
}
