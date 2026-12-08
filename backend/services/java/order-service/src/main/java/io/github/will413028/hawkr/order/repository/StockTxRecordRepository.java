package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.common.utils.code.StockTxPhase;
import io.github.will413028.hawkr.common.utils.code.StockTxStatus;
import io.github.will413028.hawkr.order.entity.StockTxRecordEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Param;

import org.apache.ibatis.annotations.ResultMap;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

public interface StockTxRecordRepository extends BaseMapper<StockTxRecordEntity> {
    @ResultMap("mybatis-plus_StockTxRecordEntity")
    @Select("SELECT * FROM stock_tx_records WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}")
    StockTxRecordEntity findByStockTxIdAndPhase(@Param("stockTxId") String stockTxId,
                                                 @Param("phase") String phase);

    default StockTxRecordEntity findDeductByOrderNo(String orderNo) {
        return findByOrderNoAndPhase(orderNo, StockTxPhase.DEDUCT.value());
    }

    @ResultMap("mybatis-plus_StockTxRecordEntity")
    @Select("SELECT * FROM stock_tx_records WHERE order_no = #{orderNo} AND phase = #{phase}")
    StockTxRecordEntity findByOrderNoAndPhase(@Param("orderNo") String orderNo,
                                               @Param("phase") String phase);

    default List<StockTxRecordEntity> findPendingCompensation(int limit) {
        return findPendingCompensationByStatus(limit,
                StockTxPhase.DEDUCT.value(),
                StockTxStatus.INIT.value(),
                StockTxStatus.FAILED.value());
    }

    @ResultMap("mybatis-plus_StockTxRecordEntity")
    @Select("""
        SELECT * FROM stock_tx_records
        WHERE phase = #{phase}
        AND status IN (#{statusInit}, #{statusFailed})
        AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        AND created_at < NOW() - INTERVAL '2 minutes'
        ORDER BY created_at, stock_tx_id
        LIMIT #{limit}
    """)
    List<StockTxRecordEntity> findPendingCompensationByStatus(
            @Param("limit") int limit,
            @Param("phase") String phase,
            @Param("statusInit") String statusInit,
            @Param("statusFailed") String statusFailed);

    default List<StockTxRecordEntity> findFailedRestores(int limit) {
        return findFailedRestoresByStatus(limit,
                StockTxPhase.RESTORE.value(),
                StockTxStatus.FAILED.value());
    }

    @ResultMap("mybatis-plus_StockTxRecordEntity")
    @Select("""
        SELECT * FROM stock_tx_records
        WHERE phase = #{phase}
        AND status = #{status}
        AND (next_retry_time IS NULL OR next_retry_time <= NOW())
        ORDER BY created_at, stock_tx_id
        LIMIT #{limit}
    """)
    List<StockTxRecordEntity> findFailedRestoresByStatus(
            @Param("limit") int limit,
            @Param("phase") String phase,
            @Param("status") String status);

    @Update("""
        UPDATE stock_tx_records
        SET next_retry_time = #{leaseUntil}, updated_at = NOW()
        WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}
          AND (next_retry_time IS NULL OR next_retry_time <= NOW())
    """)
    int claimForCompensation(@Param("stockTxId") String stockTxId,
                             @Param("phase") String phase,
                             @Param("leaseUntil") LocalDateTime leaseUntil);

    @Update("""
        UPDATE stock_tx_records
        SET status = #{status}, order_no = #{orderNo}, updated_at = NOW()
        WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}
    """)
    int updateStatusAndOrderNo(
            @Param("stockTxId") String stockTxId,
            @Param("phase") String phase,
            @Param("status") String status,
            @Param("orderNo") String orderNo
    );

    @Update("""
        UPDATE stock_tx_records
        SET status = #{status}, last_error = #{lastError},
            retry_count = retry_count + 1,
            next_retry_time = NOW() + (INTERVAL '1 second' * #{retryDelaySeconds}),
            updated_at = NOW()
        WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}
    """)
    int updateFailed(
            @Param("stockTxId") String stockTxId,
            @Param("phase") String phase,
            @Param("status") String status,
            @Param("lastError") String lastError,
            @Param("retryDelaySeconds") int retryDelaySeconds
    );

    @Update("""
        UPDATE stock_tx_records
        SET status = #{status}, updated_at = NOW()
        WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}
    """)
    int updateStatus(@Param("stockTxId") String stockTxId,
                     @Param("phase") String phase,
                     @Param("status") String status);

    @org.apache.ibatis.annotations.Insert("""
        INSERT INTO stock_tx_records
            (stock_tx_id, order_no, phase, status, payload_snapshot, retry_count, created_at, updated_at)
        VALUES
            (#{stockTxId}, #{orderNo}, #{phase}, #{status}, #{payloadSnapshot}::jsonb, 0, NOW(), NOW())
        ON CONFLICT (stock_tx_id, phase) DO NOTHING
    """)
    int insertRestoreIfAbsent(@Param("stockTxId") String stockTxId,
                              @Param("orderNo") String orderNo,
                              @Param("phase") String phase,
                              @Param("status") String status,
                              @Param("payloadSnapshot") String payloadSnapshot);

    @Update("""
        UPDATE stock_tx_records
        SET status = #{status}, updated_at = NOW()
        WHERE stock_tx_id = #{stockTxId} AND phase = #{phase}
        """)
    int markManualInterventionByStatus(@Param("stockTxId") String stockTxId,
                                       @Param("phase") String phase,
                                       @Param("status") String status);

    default int markManualIntervention(String stockTxId, String phase) {
        return markManualInterventionByStatus(stockTxId, phase, StockTxStatus.MANUAL_INTERVENTION.value());
    }

    default int deleteCompletedBefore(LocalDateTime before) {
        return deleteCompletedBeforeByStatus(before, List.of(
                StockTxStatus.SUCCESS.value(),
                StockTxStatus.COMPENSATED.value(),
                StockTxStatus.MANUAL_INTERVENTION.value()));
    }

    @Delete("""
        <script>
        DELETE FROM stock_tx_records
        WHERE updated_at &lt; #{before}
          AND status IN
          <foreach item="s" collection="statuses" open="(" separator="," close=")">#{s}</foreach>
        </script>
    """)
    int deleteCompletedBeforeByStatus(@Param("before") LocalDateTime before,
                                       @Param("statuses") List<String> statuses);
}
