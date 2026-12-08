package io.github.will413028.hawkr.aftersales.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleResolutionEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

@Mapper
public interface AfterSaleResolutionMapper extends BaseMapper<AfterSaleResolutionEntity> {
    @Select("""
            SELECT * FROM aftersale_resolutions
             WHERE case_no = #{caseNo}
               AND resolution_type = #{rejectValue}
             ORDER BY created_at DESC
             LIMIT 1
            """)
    AfterSaleResolutionEntity selectLatestRejectByCaseNo(@Param("caseNo") String caseNo,
                                                         @Param("rejectValue") String rejectValue);
}
