package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.order.entity.FinancialLogEntity;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.util.List;

public interface FinancialLogRepository extends BaseMapper<FinancialLogEntity> {
    @Insert("""
        INSERT INTO financial_logs (log_id, source_ref_no, type, amount, external_txn_id, created_at)
        VALUES (#{logId}, #{sourceRefNo}, #{type}, #{amount}, #{externalTxnId}, NOW())
        ON CONFLICT (type, external_txn_id) DO NOTHING
    """)
    int insertIdempotent(
            @Param("logId") long logId,
            @Param("sourceRefNo") String sourceRefNo,
            @Param("type") String type,
            @Param("amount") long amount,
            @Param("externalTxnId") String externalTxnId
    );

    @Select("""
        SELECT COALESCE(SUM(amount), 0) FROM financial_logs
        WHERE source_ref_no = #{sourceRefNo} AND type = #{type}
    """)
    long sumAmountByType(@Param("sourceRefNo") String sourceRefNo, @Param("type") String type);

    @Select("SELECT * FROM financial_logs WHERE source_ref_no = #{sourceRefNo} ORDER BY created_at ASC, log_id ASC")
    List<FinancialLogEntity> findBySourceRefNo(@Param("sourceRefNo") String sourceRefNo);
}
