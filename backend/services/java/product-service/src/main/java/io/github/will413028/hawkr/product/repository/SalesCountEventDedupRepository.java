package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.SalesCountEventDedupEntity;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;

@Mapper
public interface SalesCountEventDedupRepository extends BaseMapper<SalesCountEventDedupEntity> {
    @Insert("""
        INSERT INTO sales_count_event_dedup(order_no)
        VALUES (#{orderNo})
        ON CONFLICT (order_no) DO NOTHING
        """)
    int insertIfAbsent(@Param("orderNo") String orderNo);
}
