package io.github.will413028.hawkr.aftersales.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.entity.projection.SellerCaseRef;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.List;

@Mapper
public interface AfterSaleCaseMapper extends BaseMapper<AfterSaleCaseEntity> {
    @Update("""
            UPDATE aftersale_cases
               SET partner_id = #{partnerId},
                   odno = #{odno},
                   validation_no = #{validationNo}
             WHERE order_no = #{orderNo}
               AND status IN ('20', '25')
               AND return_shipping_method = '3002'
               AND partner_id IS NULL
            """)
    int updateLabelInfo(
            @Param("orderNo") String orderNo,
            @Param("partnerId") String partnerId,
            @Param("odno") String odno,
            @Param("validationNo") String validationNo
    );

    @org.apache.ibatis.annotations.Select("""
            SELECT * FROM aftersale_cases
             WHERE status IN ('20', '25')
               AND return_shipping_method = '3002'
               AND partner_id IS NULL
               AND label_retry_count = 0
               AND (label_retry_at IS NULL OR label_retry_at <= NOW())
               AND ship_trade_no IS NOT NULL
               AND created_at < NOW() - INTERVAL '5 minutes'
             LIMIT #{limit}
            """)
    List<AfterSaleCaseEntity> selectRetryCandidates(@Param("limit") int limit);

    @Update("""
            UPDATE aftersale_cases
               SET label_retry_at = #{leaseUntil}
             WHERE case_no = #{caseNo}
               AND label_retry_count = 0
               AND (label_retry_at IS NULL OR label_retry_at <= #{now})
            """)
    int claimLabelRetry(@Param("caseNo") String caseNo,
                        @Param("now") java.time.LocalDateTime now,
                        @Param("leaseUntil") java.time.LocalDateTime leaseUntil);

    @Update("""
            UPDATE aftersale_cases
               SET label_retry_at = #{expiredAt}
             WHERE case_no = #{caseNo}
               AND label_retry_at = #{expectedLeaseUntil}
            """)
    int releaseLabelRetryLease(@Param("caseNo") String caseNo,
                               @Param("expectedLeaseUntil") java.time.LocalDateTime expectedLeaseUntil,
                               @Param("expiredAt") java.time.LocalDateTime expiredAt);

    @Update("""
            UPDATE aftersale_cases
               SET label_retry_count = 1
             WHERE case_no = #{caseNo}
               AND label_retry_count = 0
            """)
    int markLabelRetried(@Param("caseNo") String caseNo);

    @org.apache.ibatis.annotations.Select("""
            SELECT * FROM aftersale_cases
             WHERE status IN ('20', '25')
               AND return_shipping_method = '3002'
               AND partner_id IS NULL
               AND (label_retry_count = 1
                    OR (label_retry_count = 0 AND label_retry_at IS NOT NULL))
               AND created_at < NOW() - INTERVAL '10 minutes'
             LIMIT #{limit}
            """)
    List<AfterSaleCaseEntity> selectExhaustedCandidates(@Param("limit") int limit);

    @Update("""
            UPDATE aftersale_cases
               SET label_retry_count = 0,
                   label_retry_at = NULL
             WHERE case_no = #{caseNo}
            """)
    int resetLabelRetryCount(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET label_retry_count = 2
             WHERE case_no = #{caseNo}
               AND (label_retry_count = 1
                    OR (label_retry_count = 0 AND label_retry_at IS NOT NULL))
            """)
    int markLabelRetryExhausted(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET appeal_state = '10',
                   appeal_submitted_at = #{now},
                   appeal_reason = #{appealReason},
                   appeal_description = #{appealDescription}
             WHERE case_no = #{caseNo}
               AND status IN ('60', '33')
               AND appeal_state = '0'
            """)
    int markAppealed(@Param("caseNo") String caseNo,
                     @Param("now") java.time.LocalDateTime now,
                     @Param("appealReason") String appealReason,
                     @Param("appealDescription") String appealDescription);

    @org.apache.ibatis.annotations.Select("""
            SELECT * FROM aftersale_cases
             WHERE case_no = #{caseNo}
             FOR UPDATE
            """)
    AfterSaleCaseEntity selectByCaseNoForUpdate(@Param("caseNo") String caseNo);

    @org.apache.ibatis.annotations.Select("""
            SELECT * FROM aftersale_cases
             WHERE case_no = #{caseNo}
             FOR UPDATE SKIP LOCKED
            """)
    AfterSaleCaseEntity tryLockCaseForPayoutRelease(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET appeal_state = '30',
                   appeal_resolved_at = #{now},
                   status = #{targetStatus}
             WHERE case_no = #{caseNo}
               AND appeal_state = '10'
            """)
    int markAppealResolved(@Param("caseNo") String caseNo,
                           @Param("targetStatus") String targetStatus,
                           @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET last_rejected_at = #{now}
             WHERE case_no = #{caseNo}
            """)
    int stampLastRejectedAt(@Param("caseNo") String caseNo,
                            @Param("now") java.time.LocalDateTime now);

    @Select("SELECT store_id FROM aftersale_cases WHERE case_no = #{caseNo}")
    Long findStoreIdByCaseNo(@Param("caseNo") String caseNo);

    @Select("SELECT buyer_id FROM aftersale_cases WHERE case_no = #{caseNo}")
    Long findBuyerIdByCaseNo(@Param("caseNo") String caseNo);

    @org.apache.ibatis.annotations.Select("""
            <script>
            SELECT * FROM aftersale_cases
             WHERE appeal_state &lt;&gt; '0'
               <if test="appealStateValue != null">
                 AND appeal_state = #{appealStateValue}
               </if>
             ORDER BY appeal_submitted_at DESC
             LIMIT #{limit} OFFSET #{offset}
            </script>
            """)
    List<AfterSaleCaseEntity> selectAppealsForAdmin(
            @Param("appealStateValue") String appealStateValue,
            @Param("limit") int limit,
            @Param("offset") int offset);

    @org.apache.ibatis.annotations.Select("""
            <script>
            SELECT COUNT(*) FROM aftersale_cases
             WHERE appeal_state &lt;&gt; '0'
               <if test="appealStateValue != null">
                 AND appeal_state = #{appealStateValue}
               </if>
            </script>
            """)
    long countAppealsForAdmin(@Param("appealStateValue") String appealStateValue);

    @org.apache.ibatis.annotations.Select("""
            SELECT * FROM aftersale_cases
             WHERE status = '0'
               AND appeal_state = '0'
               AND auto_escalated = false
               AND process_deadline IS NOT NULL
               AND process_deadline < NOW()
             LIMIT #{limit}
             FOR UPDATE SKIP LOCKED
            """)
    List<AfterSaleCaseEntity> selectProcessTimeoutCandidates(@Param("limit") int limit);

    @Update("""
            UPDATE aftersale_cases
               SET appeal_state = '10',
                   auto_escalated = true,
                   escalated_at = #{now},
                   appeal_submitted_at = #{now}
             WHERE case_no = #{caseNo}
               AND auto_escalated = false
               AND status = '0'
               AND appeal_state = '0'
               AND process_deadline IS NOT NULL
               AND process_deadline < NOW()
            """)
    int markAutoEscalated(@Param("caseNo") String caseNo,
                          @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '60',
                   last_rejected_at = #{now},
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
               AND process_deadline IS NOT NULL
               AND process_deadline < NOW()
            """)
    int markAutoRejected(@Param("caseNo") String caseNo,
                         @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '25'
             WHERE case_no = #{caseNo}
               AND status = '20'
            """)
    int markReturnInTransit(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET status = '27',
                   return_delivered_at = #{deliveredAt},
                   auto_confirm_at = #{autoConfirmAt},
                   seller_picked_up_at = #{sellerPickedUpAt}
             WHERE case_no = #{caseNo}
               AND status IN ('20', '25', '26')
            """)
    int markReturnDelivered(@Param("caseNo") String caseNo,
                            @Param("deliveredAt") java.time.LocalDateTime deliveredAt,
                            @Param("autoConfirmAt") java.time.LocalDateTime autoConfirmAt,
                            @Param("sellerPickedUpAt") java.time.LocalDateTime sellerPickedUpAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '26',
                   store_arrived_at = #{storeArrivedAt},
                   store_pickup_deadline_at = #{storePickupDeadlineAt}
             WHERE case_no = #{caseNo}
               AND status IN ('20', '25')
            """)
    int markReturnAtStore(@Param("caseNo") String caseNo,
                          @Param("storeArrivedAt") java.time.LocalDateTime storeArrivedAt,
                          @Param("storePickupDeadlineAt") java.time.LocalDateTime storePickupDeadlineAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '28',
                   return_provider_status = #{providerStatus},
                   return_provider_message = #{providerMessage}
             WHERE case_no = #{caseNo}
               AND status IN ('20', '25', '26', '27')
            """)
    int markReturnFailed(@Param("caseNo") String caseNo,
                         @Param("providerStatus") String providerStatus,
                         @Param("providerMessage") String providerMessage);

    @Update("""
            UPDATE aftersale_cases
               SET return_provider_status = #{providerStatus},
                   return_provider_message = #{providerMessage}
             WHERE case_no = #{caseNo}
            """)
    int stampReturnProviderInfo(@Param("caseNo") String caseNo,
                                @Param("providerStatus") String providerStatus,
                                @Param("providerMessage") String providerMessage);

    @Update("""
            UPDATE aftersale_cases
               SET status = '50',
                   closed_at = #{closedAt}
             WHERE case_no = #{caseNo}
               AND status IN ('40')
            """)
    int closeIfNotClosed(@Param("caseNo") String caseNo,
                         @Param("closedAt") java.time.LocalDateTime closedAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '20',
                   return_shipment_no = #{returnShipmentNo},
                   return_shipping_method = #{returnShippingMethod},
                   ship_trade_no = #{shipTradeNo},
                   label_retry_count = 0,
                   process_deadline = NULL,
                   ship_back_deadline_at = #{shipBackDeadlineAt}
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int markReturnPending(@Param("caseNo") String caseNo,
                          @Param("returnShipmentNo") String returnShipmentNo,
                          @Param("returnShippingMethod") String returnShippingMethod,
                          @Param("shipTradeNo") String shipTradeNo,
                          @Param("shipBackDeadlineAt") java.time.LocalDateTime shipBackDeadlineAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '40',
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int markRefundProcessingFromResolution(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET status = '50',
                   closed_at = #{closedAt},
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int closeByCouponCompensation(@Param("caseNo") String caseNo,
                                  @Param("closedAt") java.time.LocalDateTime closedAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '60',
                   last_rejected_at = #{lastRejectedAt},
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int markRejectedByResolution(@Param("caseNo") String caseNo,
                                 @Param("lastRejectedAt") java.time.LocalDateTime lastRejectedAt);

    @Update("""
            UPDATE aftersale_cases
               SET status = '30'
             WHERE case_no = #{caseNo}
               AND status = '27'
            """)
    int markReturnReceived(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET status = '30'
             WHERE case_no = #{caseNo}
               AND status IN ('20', '25', '26', '27', '28')
            """)
    int markReturnReceivedByAdmin(@Param("caseNo") String caseNo);

    @Select("""
            SELECT case_no FROM aftersale_cases
             WHERE status = '27'
               AND auto_confirm_at IS NOT NULL
               AND auto_confirm_at <= #{cutoff}
             ORDER BY auto_confirm_at ASC
             LIMIT #{limit}
            """)
    java.util.List<String> findAutoConfirmExpired(@Param("cutoff") java.time.LocalDateTime cutoff,
                                                  @Param("limit") int limit);

    @Select("""
            SELECT case_no FROM aftersale_cases
             WHERE status = '26'
               AND store_pickup_deadline_at IS NOT NULL
               AND store_pickup_deadline_at <= #{cutoff}
             ORDER BY store_pickup_deadline_at ASC
             LIMIT #{limit}
            """)
    java.util.List<String> findStorePickupExpired(@Param("cutoff") java.time.LocalDateTime cutoff,
                                                  @Param("limit") int limit);

    @Select("""
            SELECT case_no FROM aftersale_cases
             WHERE status = '26'
               AND store_pickup_deadline_at IS NOT NULL
               AND warned_store_pickup_24h_at IS NULL
               AND store_pickup_deadline_at > #{now}
               AND store_pickup_deadline_at <= #{cutoff}
             ORDER BY store_pickup_deadline_at ASC
             LIMIT #{limit}
            """)
    java.util.List<String> findStorePickup24hWarnCandidates(@Param("now") java.time.LocalDateTime now,
                                                            @Param("cutoff") java.time.LocalDateTime cutoff,
                                                            @Param("limit") int limit);

    @Select("""
            SELECT case_no FROM aftersale_cases
             WHERE status = '27'
               AND auto_confirm_at IS NOT NULL
               AND warned_confirm_receipt_24h_at IS NULL
               AND auto_confirm_at > #{now}
               AND auto_confirm_at <= #{cutoff}
             ORDER BY auto_confirm_at ASC
             LIMIT #{limit}
            """)
    java.util.List<String> findConfirmReceipt24hWarnCandidates(@Param("now") java.time.LocalDateTime now,
                                                               @Param("cutoff") java.time.LocalDateTime cutoff,
                                                               @Param("limit") int limit);

    @Select("""
            SELECT case_no FROM aftersale_cases
             WHERE status = '20'
               AND ship_back_deadline_at IS NOT NULL
               AND warned_ship_back_24h_at IS NULL
               AND ship_back_deadline_at > #{now}
               AND ship_back_deadline_at <= #{cutoff}
             ORDER BY ship_back_deadline_at ASC
             LIMIT #{limit}
            """)
    java.util.List<String> findShipBack24hWarnCandidates(@Param("now") java.time.LocalDateTime now,
                                                         @Param("cutoff") java.time.LocalDateTime cutoff,
                                                         @Param("limit") int limit);

    @Update("""
            UPDATE aftersale_cases
               SET warned_store_pickup_24h_at = #{now}
             WHERE case_no = #{caseNo}
               AND status = '26'
               AND warned_store_pickup_24h_at IS NULL
            """)
    int stampStorePickup24hWarned(@Param("caseNo") String caseNo,
                                  @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET warned_confirm_receipt_24h_at = #{now}
             WHERE case_no = #{caseNo}
               AND status = '27'
               AND warned_confirm_receipt_24h_at IS NULL
            """)
    int stampConfirmReceipt24hWarned(@Param("caseNo") String caseNo,
                                     @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET warned_ship_back_24h_at = #{now}
             WHERE case_no = #{caseNo}
               AND status = '20'
               AND warned_ship_back_24h_at IS NULL
            """)
    int stampShipBack24hWarned(@Param("caseNo") String caseNo,
                               @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '33',
                   closed_at = #{now}
             WHERE case_no = #{caseNo}
               AND status = '20'
               AND ship_back_deadline_at IS NOT NULL
               AND ship_back_deadline_at <= NOW()
            """)
    int markReturnPendingTimeoutAutoClosed(@Param("caseNo") String caseNo,
                                           @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '40'
             WHERE case_no = #{caseNo}
               AND status = '33'
               AND appeal_state = '10'
            """)
    int markReturnPendingTimeoutByAppealToRefund(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET status = '50',
                   closed_at = #{now}
             WHERE case_no = #{caseNo}
               AND status = '33'
               AND appeal_state = '10'
            """)
    int markReturnPendingTimeoutByAppealToClosed(@Param("caseNo") String caseNo,
                                                 @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '31',
                   auto_complete_at_stamp = #{now}
             WHERE case_no = #{caseNo}
               AND status = '26'
            """)
    int markAutoCompletedFromAtStore(@Param("caseNo") String caseNo,
                                     @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '32',
                   auto_complete_at_stamp = #{now}
             WHERE case_no = #{caseNo}
               AND status = '27'
            """)
    int markAutoCompletedFromDelivered(@Param("caseNo") String caseNo,
                                       @Param("now") java.time.LocalDateTime now);

    @Update("""
            UPDATE aftersale_cases
               SET status = '40'
             WHERE case_no = #{caseNo}
               AND status IN ('30', '31', '32')
            """)
    int markRefundProcessingFromReceived(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET description = #{newDescription}
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int appendDescription(@Param("caseNo") String caseNo,
                          @Param("newDescription") String newDescription);

    @Update("""
            UPDATE aftersale_cases
               SET status = '70',
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int markCancelledByBuyer(@Param("caseNo") String caseNo);

    @Update("""
            UPDATE aftersale_cases
               SET status = '71',
                   process_deadline = NULL
             WHERE case_no = #{caseNo}
               AND status = '0'
            """)
    int markCancelledByConfirmReceipt(@Param("caseNo") String caseNo);

    @org.apache.ibatis.annotations.Select("""
            SELECT COUNT(*) FROM aftersale_cases
             WHERE order_no = #{orderNo}
               AND (status NOT IN ('33','50','60','70','71')
                    OR (status = '60' AND appeal_state = '10')
                    OR (status = '33' AND appeal_state = '10'))
            """)
    int countActiveCasesByOrder(@Param("orderNo") String orderNo);

    @Select("""
            SELECT order_no, status, appeal_state
            FROM aftersale_cases
            WHERE store_id = #{storeId}
            """)
    List<SellerCaseRef> selectStoreCaseRefs(@Param("storeId") long storeId);
}
