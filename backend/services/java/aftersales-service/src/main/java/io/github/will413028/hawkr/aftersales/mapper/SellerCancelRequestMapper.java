package io.github.will413028.hawkr.aftersales.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.aftersales.entity.SellerCancelRequestEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Update;

@Mapper
public interface SellerCancelRequestMapper extends BaseMapper<SellerCancelRequestEntity> {
    @Update("""
            UPDATE seller_cancel_requests
               SET status = '20'
             WHERE id = #{id}
               AND status IN ('10')
            """)
    int completeIfNotCompleted(@Param("id") Long id);

    @Update("""
            UPDATE seller_cancel_requests
               SET status = '10'
             WHERE id = #{id}
               AND status IN ('0')
            """)
    int markRefundProcessing(@Param("id") Long id);

    @Update("""
            UPDATE seller_cancel_requests
               SET status = '20'
             WHERE id = #{id}
               AND status IN ('0')
            """)
    int markCompletedFromPending(@Param("id") Long id);

    @Update("""
            UPDATE seller_cancel_requests
               SET status = '30'
             WHERE id = #{id}
               AND status IN ('0')
            """)
    int markFailedFromPending(@Param("id") Long id);
}
