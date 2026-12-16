package io.github.will413028.hawkr.order.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import java.util.UUID;
import io.github.will413028.hawkr.common.utils.code.OrderStatus;
import io.github.will413028.hawkr.common.utils.code.ReceiptStatus;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.BuyerMerchantSummaryResult;
import io.github.will413028.hawkr.order.entity.BuyerSellerOrderResult;
import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.entity.OrderStatusCountResult;
import io.github.will413028.hawkr.order.entity.ReviewSnapshot;
import io.github.will413028.hawkr.order.entity.SellerOrderQuery;
import io.github.will413028.hawkr.order.entity.SellerRevenueResult;
import io.github.will413028.hawkr.order.entity.StoreOrderStatsResult;
import io.github.will413028.hawkr.order.entity.StorePeriodOrderStatsResult;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;

public interface OrderRepository extends BaseMapper<OrderEntity> {
    @Select("SELECT * FROM orders WHERE order_no = #{orderNo}")
    OrderEntity findByOrderNo(@Param("orderNo") String orderNo);

    @Select("SELECT * FROM orders WHERE order_no = #{orderNo} FOR UPDATE")
    OrderEntity findByOrderNoForUpdate(@Param("orderNo") String orderNo);

    @Select("SELECT store_id FROM orders WHERE order_no = #{orderNo}")
    Long findStoreIdByOrderNo(@Param("orderNo") String orderNo);

    @Select("""
        <script>
        SELECT * FROM orders
        WHERE buyer_id = #{buyerId}
        <if test="statusList != null and !statusList.isEmpty()">
            AND status IN
            <foreach collection="statusList" item="s" open="(" separator="," close=")">#{s}</foreach>
        </if>
        ORDER BY created_at DESC, id DESC
        LIMIT #{size} OFFSET #{offset}
        </script>
    """)
    List<OrderEntity> findByUserIdAndStatus(
            @Param("buyerId") long buyerId,
            @Param("statusList") List<String> statusList,
            @Param("size") int size,
            @Param("offset") int offset
    );

    @Select("""
        <script>
        SELECT COUNT(*) FROM orders
        WHERE buyer_id = #{buyerId}
        <if test="statusList != null and !statusList.isEmpty()">
            AND status IN
            <foreach collection="statusList" item="s" open="(" separator="," close=")">#{s}</foreach>
        </if>
        </script>
    """)
    long countByUserIdAndStatus(@Param("buyerId") long buyerId, @Param("statusList") List<String> statusList);

    @Select("""
        SELECT status, COUNT(*) AS count
        FROM orders
        WHERE buyer_id = #{buyerId}
        GROUP BY status
        """)
    List<OrderStatusCountResult> countMyOrdersGroupByStatus(@Param("buyerId") long buyerId);

    String SELLER_ORDER_FILTER = """
            WHERE store_id = #{q.storeId}
              AND buyer_id != #{q.storeId}
            <if test="q.buyerId != 0">
                AND buyer_id = #{q.buyerId}
            </if>
            <if test="q.statusList != null and !q.statusList.isEmpty()">
                AND status IN
                <foreach collection="q.statusList" item="s" open="(" separator="," close=")">#{s}</foreach>
            </if>
            <if test="q.keywordPattern != null">
                AND (
                    order_no ILIKE #{q.keywordPattern}
                    OR recipient_name ILIKE #{q.keywordPattern}
                    OR EXISTS (
                        SELECT 1 FROM order_items oi
                        WHERE oi.order_no = orders.order_no
                          AND (oi.product_name ILIKE #{q.keywordPattern}
                               OR oi.sku_name ILIKE #{q.keywordPattern})
                    )
                )
            </if>
            <if test="q.dateFrom != null">
                AND created_at &gt;= #{q.dateFrom}
            </if>
            <if test="q.dateTo != null">
                AND created_at &lt;= #{q.dateTo}
            </if>
            """;

    @Select("<script>SELECT * FROM orders " + SELLER_ORDER_FILTER
            + "ORDER BY created_at DESC, id DESC LIMIT #{size} OFFSET #{offset}</script>")
    List<OrderEntity> findSellerOrders(
            @Param("q") SellerOrderQuery query,
            @Param("size") int size,
            @Param("offset") int offset
    );

    @Select("<script>SELECT COUNT(*) FROM orders " + SELLER_ORDER_FILTER + "</script>")
    long countSellerOrders(@Param("q") SellerOrderQuery query);

    @Select("""
        SELECT * FROM orders
        WHERE (#{orderNo} = '' OR order_no LIKE CONCAT('%', #{orderNo}, '%'))
        AND (#{buyerId} = 0 OR buyer_id = #{buyerId})
        AND (#{storeId} = 0 OR store_id = #{storeId})
        AND (#{status} = '' OR status = #{status})
        ORDER BY created_at DESC, id DESC
        LIMIT #{size} OFFSET #{offset}
    """)
    List<OrderEntity> searchOrders(
            @Param("orderNo") String orderNo,
            @Param("buyerId") long buyerId,
            @Param("storeId") long storeId,
            @Param("status") String status,
            @Param("size") int size,
            @Param("offset") int offset
    );

    @Select("""
        SELECT COUNT(*) FROM orders
        WHERE (#{orderNo} = '' OR order_no LIKE CONCAT('%', #{orderNo}, '%'))
        AND (#{buyerId} = 0 OR buyer_id = #{buyerId})
        AND (#{storeId} = 0 OR store_id = #{storeId})
        AND (#{status} = '' OR status = #{status})
    """)
    long countSearchOrders(
            @Param("orderNo") String orderNo,
            @Param("buyerId") long buyerId,
            @Param("storeId") long storeId,
            @Param("status") String status
    );

    @Update("""
        UPDATE orders
        SET status = #{newStatus},
            transaction_id = #{transactionId},
            pay_time = #{payTime},
            payment_method = #{paymentMethod},
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status = #{expectedOldStatus}
        """)
    int updatePaymentConfirmed(
            @Param("orderNo") String orderNo,
            @Param("expectedOldStatus") String expectedOldStatus,
            @Param("newStatus") String newStatus,
            @Param("transactionId") String transactionId,
            @Param("payTime") LocalDateTime payTime,
            @Param("paymentMethod") String paymentMethod
    );

    @Update("""
        <script>
        UPDATE orders SET status = #{newStatus}, updated_at = NOW()
        WHERE order_no = #{orderNo} AND status IN
        <foreach collection="oldStatuses" item="s" open="(" separator="," close=")">#{s}</foreach>
        </script>
        """)
    int updateStatusIfMatchAny(
            @Param("orderNo") String orderNo,
            @Param("newStatus") String newStatus,
            @Param("oldStatuses") List<String> oldStatuses
    );

    default int applyPartialRefund(String orderNo, long refundAmount) {
        return applyPartialRefundByStatus(orderNo, refundAmount,
                OrderStatus.COMPLETED.value(), OrderStatus.PARTIALLY_REFUNDED.value(),
                OrderStatus.FULLY_REFUNDED.value(), OrderStatus.CANCELLED.value());
    }

    @Update("""
        UPDATE orders
        SET refund_total_amount = refund_total_amount + #{refundAmount},
            status = CASE WHEN status = #{completed} THEN #{partiallyRefunded} ELSE status END,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status NOT IN (#{fullyRefunded}, #{cancelled})
        """)
    int applyPartialRefundByStatus(
            @Param("orderNo") String orderNo,
            @Param("refundAmount") long refundAmount,
            @Param("completed") String completed,
            @Param("partiallyRefunded") String partiallyRefunded,
            @Param("fullyRefunded") String fullyRefunded,
            @Param("cancelled") String cancelled
    );

    @Select("""
        SELECT * FROM orders
        WHERE checkout_id = #{checkoutId} AND status != '80'
        ORDER BY created_at DESC, id DESC
        LIMIT 1
        """)
    OrderEntity findByCheckoutId(@Param("checkoutId") String checkoutId);

    @Select("SELECT * FROM orders WHERE acceptance_id = #{acceptanceId}")
    OrderEntity findByAcceptanceId(@Param("acceptanceId") Long acceptanceId);

    @Select("""
        <script>
        SELECT o.* FROM orders o
        WHERE o.buyer_id = #{buyerId}
          AND o.status = '0'
          AND EXISTS (
              SELECT 1 FROM order_items oi
              WHERE oi.order_no = o.order_no
                AND oi.sku_id IN
                <foreach collection="skuIds" item="s" open="(" separator="," close=")">#{s}</foreach>
          )
        ORDER BY o.created_at DESC, o.id DESC
        LIMIT 1
        </script>
        """)
    OrderEntity findLatestPendingPaymentByBuyerAndSkus(
            @Param("buyerId") long buyerId,
            @Param("skuIds") List<UUID> skuIds
    );

    @Select("""
        SELECT * FROM orders
        WHERE status = '0'
          AND payment_deadline IS NOT NULL
          AND payment_deadline < NOW()
        ORDER BY payment_deadline ASC, id ASC
        LIMIT 100
        """)
    List<OrderEntity> findExpiredPendingOrders();

    @Update("""
        UPDATE orders
        SET processing_deadline = NULL,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND processing_deadline IS NOT NULL
        """)
    int clearProcessingDeadline(@Param("orderNo") String orderNo);

    @Update("""
        <script>
        UPDATE orders
        SET status = #{status},
            auto_complete_at = #{autoCompleteAt},
            countdown_paused_at = NULL,
            delivered_at = NOW(),
            -- E 軸（收貨確認）入口。🔴 不是選配：DB CHECK chk_orders_receipt_axis_present
            -- 要求 delivered_at 非 NULL ⇒ receipt_status 必須非 NULL，少這兩行整句 23514 失敗，
            -- 而失敗會被 MQ consumer 的重試包住 ⇒ 對呼叫端是靜默的（V14 ②）。
            -- 用 COALESCE 不用直接賦值：本 SQL 的 WHERE 只鎖 status，若某天允許重投遞，
            -- 直接賦值會把已經前進的 E 軸（BUYER_CONFIRMED 等）打回 PENDING。
            -- 值由 ReceiptStatus CodeMeta enum 供給（本波已建），不在 SQL 內寫字面值。
            receipt_status = COALESCE(receipt_status, #{receiptStatusPending}),
            receipt_status_entered_at = COALESCE(receipt_status_entered_at, NOW()),
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status IN
            <foreach collection="allowedStatuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
        </script>
        """)
    int updateOrderDelivered(
            @Param("orderNo") String orderNo,
            @Param("status") String status,
            @Param("autoCompleteAt") LocalDateTime autoCompleteAt,
            @Param("allowedStatuses") List<String> allowedStatuses,
            @Param("receiptStatusPending") String receiptStatusPending
    );

    default int updateOrderDelivered(String orderNo, String status, LocalDateTime autoCompleteAt,
                                     List<String> allowedStatuses) {
        return updateOrderDelivered(orderNo, status, autoCompleteAt, allowedStatuses,
                ReceiptStatus.PENDING.value());
    }

    @Select("""
        SELECT * FROM orders
        WHERE status = '40'
          AND auto_complete_at IS NOT NULL
          AND auto_complete_at <= NOW()
          AND countdown_paused_at IS NULL
        ORDER BY auto_complete_at ASC, id ASC
        LIMIT #{limit}
        """)
    List<OrderEntity> findAutoCompleteOrders(@Param("limit") int limit);

    @Update("""
        UPDATE orders
        SET countdown_paused_at = NOW(),
            countdown_pause_count = countdown_pause_count + 1,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status = '40'
          AND countdown_paused_at IS NULL
        """)
    int pauseCountdown(@Param("orderNo") String orderNo);

    @Update("""
        UPDATE orders
        SET auto_complete_at = auto_complete_at + (NOW() - countdown_paused_at),
            countdown_paused_at = NULL,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status = '40'
          AND countdown_paused_at IS NOT NULL
        """)
    int resumeCountdown(@Param("orderNo") String orderNo);

    @Select("""
        SELECT order_no FROM orders
        WHERE status = '40'
          AND countdown_paused_at IS NOT NULL
          AND countdown_paused_at < #{thresholdAt}
        ORDER BY countdown_paused_at ASC, id ASC
        LIMIT #{limit}
        """)
    List<String> scanStalledPausedOrders(@Param("thresholdAt") LocalDateTime thresholdAt, @Param("limit") int limit);

    default int completeDeliveredOrder(String orderNo, String confirmType, String receiptPhotoKeys) {
        return completeDeliveredOrderByStatus(orderNo, confirmType, receiptPhotoKeys,
                OrderStatus.COMPLETED.value(), OrderStatus.DELIVERED.value(),
                receiptStatusFor(confirmType));
    }

    static String receiptStatusFor(String confirmType) {
        if (OrderConstants.CONFIRM_TYPE_MANUAL.equals(confirmType)) {
            return ReceiptStatus.BUYER_CONFIRMED.value();
        }
        if (OrderConstants.CONFIRM_TYPE_AUTO.equals(confirmType)) {
            return ReceiptStatus.AUTO_CONFIRMED.value();
        }
        throw new IllegalArgumentException(
                "未知的 confirmType=" + confirmType + "，無法決定收貨確認軸的狀態。"
                        + "新增確認方式時必須同批決定它對應哪一個 ReceiptStatus，"
                        + "以及它算不算「買家表示過意見」（那決定撥款資格）");
    }

    @Update("""
        UPDATE orders
        SET status = #{completed},
            confirmed_at = NOW(),
            confirm_type = #{confirmType},
            receipt_photo_keys = CAST(#{receiptPhotoKeys} AS jsonb),
            -- E 軸出口。與上面的 status CAS 同一句 ⇒ 訂單軸與收貨確認軸不可能分歧。
            -- ⚠️ 不另加 receipt_status 的 allowed-from：本句的 WHERE 已經鎖死
            -- status = DELIVERED，而 DELIVERED→COMPLETED 只會成功一次；
            -- 再加一層 allowed-from 只會在重投遞時多一種 rows=0 的靜默失敗。
            receipt_status = #{receiptStatus},
            receipt_status_entered_at = NOW(),
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND status = #{delivered}
        """)
    int completeDeliveredOrderByStatus(
            @Param("orderNo") String orderNo,
            @Param("confirmType") String confirmType,
            @Param("receiptPhotoKeys") String receiptPhotoKeys,
            @Param("completed") String completed,
            @Param("delivered") String delivered,
            @Param("receiptStatus") String receiptStatus
    );

    @Update("""
        UPDATE orders
        SET payment_attempts = COALESCE(payment_attempts, 0) + 1,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
        """)
    int incrementPaymentAttempts(@Param("orderNo") String orderNo);

    @Update("UPDATE orders SET is_reviewed = TRUE, updated_at = NOW() WHERE order_no = #{orderNo} AND is_reviewed = FALSE")
    int markReviewed(@Param("orderNo") String orderNo);

    @Update("UPDATE orders SET review = #{review,jdbcType=OTHER,typeHandler=io.github.will413028.hawkr.order.config.typehandler.ReviewSnapshotTypeHandler}, updated_at = NOW() "
            + "WHERE order_no = #{orderNo} AND (review IS NULL OR (review->>'createdAt') < #{createdAt})")
    int updateOrderReview(@Param("orderNo") String orderNo, @Param("review") ReviewSnapshot review, @Param("createdAt") String createdAt);

    private static List<String> spendingRecordStatuses() {
        return List.of(OrderStatus.COMPLETED.value(), OrderStatus.PARTIALLY_REFUNDED.value());
    }

    default List<BuyerMerchantSummaryResult> findBuyerMerchantSummary(long buyerId) {
        return findBuyerMerchantSummaryByStatuses(buyerId, spendingRecordStatuses());
    }

    @Select("""
        <script>
        SELECT store_id,
               SUM(total_actual_amount) AS total_spending,
               SUM(COALESCE(refund_total_amount, 0)) AS total_refund,
               MAX(created_at) AS last_order_time
        FROM orders
        WHERE buyer_id = #{buyerId}
          AND status IN
          <foreach collection="statuses" item="s" open="(" separator="," close=")">#{s}</foreach>
        GROUP BY store_id
        ORDER BY MAX(created_at) DESC, store_id DESC
        </script>
        """)
    List<BuyerMerchantSummaryResult> findBuyerMerchantSummaryByStatuses(
            @Param("buyerId") long buyerId,
            @Param("statuses") List<String> statuses
    );

    default List<BuyerSellerOrderResult> findBuyerOrdersForSeller(long buyerId, long storeId, int size, int offset) {
        return findBuyerOrdersForSellerByStatuses(buyerId, storeId, spendingRecordStatuses(), size, offset);
    }

    @Select("""
        <script>
        SELECT order_no, created_at, total_actual_amount, COALESCE(discount_amount, 0) AS discount_amount,
               shipping_address, recipient_phone, COALESCE(shipping_fee, 0) AS shipping_fee,
               COALESCE(refund_total_amount, 0) AS refund_total_amount
        FROM orders
        WHERE buyer_id = #{buyerId}
          AND store_id = #{storeId}
          AND status IN
          <foreach collection="statuses" item="s" open="(" separator="," close=")">#{s}</foreach>
        ORDER BY created_at DESC, id DESC
        LIMIT #{size} OFFSET #{offset}
        </script>
        """)
    List<BuyerSellerOrderResult> findBuyerOrdersForSellerByStatuses(
            @Param("buyerId") long buyerId,
            @Param("storeId") long storeId,
            @Param("statuses") List<String> statuses,
            @Param("size") int size,
            @Param("offset") int offset
    );

    default long countBuyerOrdersForSeller(long buyerId, long storeId) {
        return countBuyerOrdersForSellerByStatuses(buyerId, storeId, spendingRecordStatuses());
    }

    @Select("""
        <script>
        SELECT COUNT(*) FROM orders
        WHERE buyer_id = #{buyerId}
          AND store_id = #{storeId}
          AND status IN
          <foreach collection="statuses" item="s" open="(" separator="," close=")">#{s}</foreach>
        </script>
        """)
    long countBuyerOrdersForSellerByStatuses(
            @Param("buyerId") long buyerId,
            @Param("storeId") long storeId,
            @Param("statuses") List<String> statuses
    );

    @Select("""
        SELECT COUNT(*) FROM orders
        WHERE store_id = #{storeId}
          AND status = #{status}
        """)
    long countBySellerAndStatus(
            @Param("storeId") long storeId,
            @Param("status") String status
    );

    @Select("""
        <script>
        SELECT COUNT(*) FROM orders
        WHERE store_id = #{storeId}
          AND status IN
            <foreach collection="statuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
        </script>
        """)
    long countBySellerInProgress(
            @Param("storeId") long storeId,
            @Param("statuses") List<String> statuses
    );

    @Select("""
        <script>
        SELECT COUNT(*) FROM orders
        WHERE store_id = #{storeId}
          AND buyer_id != #{storeId}
          AND status IN
            <foreach collection="statuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
          <if test="excludeOrderNos != null and excludeOrderNos.size() > 0">
            AND order_no NOT IN
            <foreach collection="excludeOrderNos" item="o" open="(" separator="," close=")">
                #{o}
            </foreach>
          </if>
        </script>
        """)
    long countBySellerStatusExcludingOrders(
            @Param("storeId") long storeId,
            @Param("statuses") List<String> statuses,
            @Param("excludeOrderNos") List<String> excludeOrderNos
    );

    @Select("""
        <script>
        SELECT COUNT(*) FROM orders
        WHERE store_id = #{storeId}
          AND buyer_id != #{storeId}
          AND status IN
            <foreach collection="statuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
          <choose>
            <when test="includeOrderNos != null and includeOrderNos.size() > 0">
              AND order_no IN
              <foreach collection="includeOrderNos" item="o" open="(" separator="," close=")">
                  #{o}
              </foreach>
            </when>
            <otherwise>
              AND 1 = 0
            </otherwise>
          </choose>
        </script>
        """)
    long countBySellerOrdersInStatus(
            @Param("storeId") long storeId,
            @Param("includeOrderNos") List<String> includeOrderNos,
            @Param("statuses") List<String> statuses
    );

    @Select("""
        <script>
        SELECT store_id,
               SUM(total_actual_amount) AS total_revenue,
               COUNT(*)                 AS order_count
        FROM orders
        WHERE status IN
            <foreach collection="statuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
          AND created_at >= NOW() - make_interval(days => #{days})
        GROUP BY store_id
        ORDER BY total_revenue DESC, store_id DESC
        LIMIT #{limit}
        </script>
        """)
    List<SellerRevenueResult> findTopSellersByRevenue(
            @Param("days") int days,
            @Param("limit") int limit,
            @Param("statuses") List<String> statuses
    );

    @Select("""
        <script>
        SELECT store_id,
               COUNT(DISTINCT buyer_id) FILTER (WHERE status IN
                   <foreach collection="qualifyingStatuses" item="s" open="(" separator="," close=")">
                       #{s}
                   </foreach>
               ) AS distinct_buyers,
               COUNT(*) FILTER (WHERE status IN
                   <foreach collection="qualifyingStatuses" item="s" open="(" separator="," close=")">
                       #{s}
                   </foreach>
               ) AS qualifying_orders,
               COUNT(*) FILTER (WHERE status = #{cancelledStatus} AND cancel_by_role = #{sellerRole})
                   AS seller_cancelled_orders
        FROM orders
        WHERE store_id IS NOT NULL
          AND store_id &gt; #{afterStoreId}
          AND ((status IN
                   <foreach collection="qualifyingStatuses" item="s" open="(" separator="," close=")">
                       #{s}
                   </foreach>
                AND pay_time >= NOW() - make_interval(days => #{days}))
               OR (status = #{cancelledStatus} AND cancel_by_role = #{sellerRole}
                AND cancelled_at >= NOW() - make_interval(days => #{days})))
        GROUP BY store_id
        ORDER BY store_id ASC
        LIMIT #{limit}
        </script>
        """)
    List<StoreOrderStatsResult> findStoreOrderStats(
            @Param("days") int days,
            @Param("afterStoreId") long afterStoreId,
            @Param("limit") int limit,
            @Param("qualifyingStatuses") List<String> qualifyingStatuses,
            @Param("cancelledStatus") String cancelledStatus,
            @Param("sellerRole") String sellerRole
    );

    @Select("""
        <script>
        SELECT COUNT(*)                                                   AS qualifying_orders,
               COUNT(DISTINCT buyer_id)                                   AS distinct_buyers,
               COALESCE(SUM(total_actual_amount - refund_total_amount), 0) AS revenue
        FROM orders
        WHERE store_id = #{storeId}
          AND status IN
            <foreach collection="qualifyingStatuses" item="s" open="(" separator="," close=")">
                #{s}
            </foreach>
          AND pay_time >= to_timestamp(CAST(#{startMs} AS double precision) / 1000.0)
          AND pay_time &lt; to_timestamp(CAST(#{endMs} AS double precision) / 1000.0)
        </script>
        """)
    StorePeriodOrderStatsResult findStorePeriodOrderStats(
            @Param("storeId") long storeId,
            @Param("startMs") long startMs,
            @Param("endMs") long endMs,
            @Param("qualifyingStatuses") List<String> qualifyingStatuses
    );

    @Update("""
        UPDATE orders SET status = #{newStatus}, cancel_reason = #{cancelReason},
            cancel_remark = #{cancelRemark}, cancel_by_role = #{cancelByRole},
            cancelled_at = NOW(), processing_deadline = NULL, updated_at = NOW()
        WHERE order_no = #{orderNo} AND status IN ('0', '10', '20')
        """)
    int cancelOrderInternalCas(
            @Param("orderNo") String orderNo,
            @Param("newStatus") String newStatus,
            @Param("cancelReason") String cancelReason,
            @Param("cancelRemark") String cancelRemark,
            @Param("cancelByRole") String cancelByRole
    );

    @Update("""
        UPDATE orders SET status = #{newStatus}, cancel_by_role = 'BUYER',
            cancelled_at = NOW(), updated_at = NOW()
        WHERE order_no = #{orderNo} AND status = #{expectedOldStatus}
        """)
    int cancelOrderByBuyerCas(
            @Param("orderNo") String orderNo,
            @Param("expectedOldStatus") String expectedOldStatus,
            @Param("newStatus") String newStatus
    );

    @Update("""
        UPDATE orders SET status = #{newStatus}, cancel_reason = #{cancelReason},
            cancel_by_role = 'SYSTEM', cancelled_at = NOW(), updated_at = NOW()
        WHERE order_no = #{orderNo} AND status = #{expectedOldStatus}
        """)
    int cancelOrderByPaymentExpireCas(
            @Param("orderNo") String orderNo,
            @Param("expectedOldStatus") String expectedOldStatus,
            @Param("newStatus") String newStatus,
            @Param("cancelReason") String cancelReason
    );

    @Select("""
        SELECT order_no FROM orders
        WHERE store_id = #{storeId}
          AND status = #{status}
        """)
    List<String> findPendingPaymentOrderNosBySeller(
            @Param("storeId") long storeId,
            @Param("status") String status);

    @Update("""
        UPDATE orders
        SET coupon_instance_id = #{instanceId},
            updated_at = NOW()
        WHERE order_no = #{orderNo}
          AND coupon_instance_id IS NULL
        """)
    int updateCouponInstanceIdIfAbsent(
            @Param("orderNo") String orderNo,
            @Param("instanceId") String instanceId
    );

    @Select("""
        SELECT order_no FROM orders
        WHERE buyer_id = #{buyerId}
          AND store_id = #{storeId}
          AND status NOT IN ('0', '80')
        ORDER BY created_at DESC, id DESC
        LIMIT 1
        """)
    String findLatestRelatedOrderNoBetween(
            @Param("buyerId") long buyerId,
            @Param("storeId") long storeId
    );
}
