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

    /** 取賣家 store_id（[B-207] #1181：seller workspace realtime emit 用，scalar projection 非 Entity） */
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

    /**
     * 買家各 OrderStatus 原始筆數（GROUP BY status，筆數為 0 的狀態不回）
     * WHERE 條件必須與 countByUserIdAndStatus 完全一致（僅 buyer_id），SSOT 見 03 §2.1
     */
    @Select("""
        SELECT status, COUNT(*) AS count
        FROM orders
        WHERE buyer_id = #{buyerId}
        GROUP BY status
        """)
    List<OrderStatusCountResult> countMyOrdersGroupByStatus(@Param("buyerId") long buyerId);

    /**
     * 賣家訂單列表與筆數共用的 WHERE 片段（56 號設計書 §6.1.10）。
     * <p>
     * 分頁是手寫 LIMIT/OFFSET ＋ 獨立 COUNT，兩句 SQL 的條件一旦分岔，total 就會與 records
     * 對不上（前端翻頁看到空白頁，且不會報錯）。這裡用編譯期常數把片段共用出去，讓「兩邊一致」
     * 由結構保證而不是靠人眼比對；{@code OrderRepositorySellerFilterSqlTest} 另從渲染後的 SQL
     * 反向釘住這條不變式，防止之後有人把片段就地展開回其中一句。
     * <p>
     * ⚠️ <b>keyword 的比對範圍恰為 order_no、recipient_name，以及 order_items 的 product_name／
     * sku_name 四者，不得加入 recipient_phone 或完整 shipping_address。</b>
     * 判準是「列表投影看得到的才可以搜」：收件人姓名在賣家與代行的列表投影裡本來就未遮罩顯示
     * （代行投影只把地址遮到縣市區），搜尋它只是省去翻頁；而電話這支列表 RPC 從不回傳、
     * 地址也只給到縣市區 ⇒ 拿它們當搜尋條件等於造出一支 oracle——輸入一個值看有沒有命中，
     * 就能在完全不揭露該值的前提下確認它存在，而且不會留下 ORDER_PII_REVEAL 稽核紀錄
     * （56 號設計書 §8.1.5／A16）。
     * <p>
     * 訂單編號是 "O" + 9 位數字（TSID 取模，不含日期、不遞增），故只能 {@code ILIKE '%q%'}，
     * prefix 匹配沒有意義。品名走 order_items 半連接而非 JOIN，避免一單多品時列表出現重複列。
     */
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

    /**
     * 付款成功：原子更新狀態 + 付款資訊（status/transaction_id/pay_time/payment_method）
     * 僅當 status = PENDING_PAYMENT('0') 時才更新，避免 updateById 全欄位覆蓋問題
     */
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

    /**
     * 條件式狀態更新（多種合法舊狀態）：僅當當前狀態在允許清單內時才更新
     * 用於退款等可從多種狀態轉換的場景
     */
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

    /**
     * 根據 checkout_id 查詢訂單（冪等檢查用）
     * 排除已取消訂單，允許使用者取消後以相同 checkout_id 重新下單
     * <p>
     * checkout_id 上沒有唯一約束（同一個 checkout_id 取消後可再建單），所以 LIMIT 1 是從一個
     * 可能不只一列的集合裡挑一列——沒有 ORDER BY 就是任意挑，冪等重試會回到不同的訂單號。
     * 取最新一筆才對應「這個結帳最後成立的訂單」。
     */
    @Select("""
        SELECT * FROM orders
        WHERE checkout_id = #{checkoutId} AND status != '80'
        ORDER BY created_at DESC, id DESC
        LIMIT 1
        """)
    OrderEntity findByCheckoutId(@Param("checkoutId") String checkoutId);

    @Select("SELECT * FROM orders WHERE acceptance_id = #{acceptanceId}")
    OrderEntity findByAcceptanceId(@Param("acceptanceId") Long acceptanceId);

    /**
     * 反查 buyer 是否已有 PENDING_PAYMENT 訂單包含當前任一 sku（03 §5.1.2）
     * 用於 CartService.CheckoutLock 失敗時分流：有 → ORDER_ALREADY_CREATED(4092)；無 → CHECKOUT_LOCK_FAILED(6005)
     */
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

    /**
     * 查詢已超時的待付款訂單
     */
    @Select("""
        SELECT * FROM orders
        WHERE status = '0'
          AND payment_deadline IS NOT NULL
          AND payment_deadline < NOW()
        ORDER BY payment_deadline ASC, id ASC
        LIMIT 100
        """)
    List<OrderEntity> findExpiredPendingOrders();

    /**
     * §5.9 賣家完成處理（CVS 取號 / 宅配叫件成功）→ 清空 processing_deadline
     * 冪等：僅當 processing_deadline IS NOT NULL 時才更新（避免無謂寫入）
     */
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

    /**
     * 查詢已到期的已送達訂單（待自動完成）。
     * 暫停中（countdown_paused_at IS NOT NULL）的訂單跳過，03 §5.8。
     */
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

    /**
     * 暫停自動完成倒數（03 §5.8）。
     * 冪等：僅當 status=40 且尚未暫停時生效。
     */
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

    /**
     * 恢復自動完成倒數（03 §5.8）。
     * stopwatch 模式：auto_complete_at += (NOW - countdown_paused_at)；恢復後清空 countdown_paused_at。
     * 冪等：僅當 status=40 且暫停中時生效。
     */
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

    /**
     * 對帳兜底（03 §5.8.7）：暫停早於 thresholdAt 的訂單，由 worker 反查 AfterSales 確認是否需要恢復。
     */
    @Select("""
        SELECT order_no FROM orders
        WHERE status = '40'
          AND countdown_paused_at IS NOT NULL
          AND countdown_paused_at < #{thresholdAt}
        ORDER BY countdown_paused_at ASC, id ASC
        LIMIT #{limit}
        """)
    List<String> scanStalledPausedOrders(@Param("thresholdAt") LocalDateTime thresholdAt, @Param("limit") int limit);

    /**
     * 確認收貨或自動完成：DELIVERED(40) → COMPLETED(50)
     * 冪等：僅當 status = DELIVERED(40) 時才更新
     */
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

    /**
     * 遞增付款嘗試次數
     */
    @Update("""
        UPDATE orders
        SET payment_attempts = COALESCE(payment_attempts, 0) + 1,
            updated_at = NOW()
        WHERE order_no = #{orderNo}
        """)
    int incrementPaymentAttempts(@Param("orderNo") String orderNo);

    /**
     * 標記訂單已評論（冪等：僅 is_reviewed = FALSE 時更新）
     */
    @Update("UPDATE orders SET is_reviewed = TRUE, updated_at = NOW() WHERE order_no = #{orderNo} AND is_reviewed = FALSE")
    int markReviewed(@Param("orderNo") String orderNo);

    /**
     * 寫入訂單評論快照（訂單層級單一）。most-recent-wins：僅當尚無快照、或新評論的 createdAt
     * 晚於現存快照時才覆寫，確保訂單詳情顯示「最近一筆」商品評論（不受 MQ 到達順序影響）。
     * 評論不可改/刪 → 凍結快照，重送同事件不覆寫（03 設計書 §6.1 / §8.9）。
     */
    @Update("UPDATE orders SET review = #{review,jdbcType=OTHER,typeHandler=io.github.will413028.hawkr.order.config.typehandler.ReviewSnapshotTypeHandler}, updated_at = NOW() "
            + "WHERE order_no = #{orderNo} AND (review IS NULL OR (review->>'createdAt') < #{createdAt})")
    int updateOrderReview(@Param("orderNo") String orderNo, @Param("review") ReviewSnapshot review, @Param("createdAt") String createdAt);

    /**
     * 消費紀錄（買家會員卡 / 賣家顧客消費明細）納入的訂單狀態（SSOT，三支查詢共用）。
     * <p>
     * <b>COMPLETED(50)</b>：買家確認收貨的正常已完成消費。
     * <b>PARTIALLY_REFUNDED(60)</b>：CodeMeta「唯一進入轉移 = 50→60」，且本 repository
     * 的 {@link #applyPartialRefundByStatus} 也只有 {@code status = CASE WHEN status = '50'}
     * 這一條路徑會寫成 60——所以 60 在語意上就是「一筆已完成的消費，事後退了部分款」，
     * 漏掉它會讓買家自己退過款的那幾筆整個從消費紀錄消失。
     * <p>
     * <b>刻意不含 FULLY_REFUNDED(70)</b>，兩個獨立理由：
     * <ol>
     *   <li>70 可由 10/20/30/32/35/40/50/60 任一狀態進入
     *       （AfterSalesRefundEventHandler.applyFullRefund 的 allowedStatuses），
     *       不等於「已完成的消費」——可能是付了款根本沒收到貨就整筆退掉；</li>
     *   <li>更關鍵：FULL 路徑<b>不維護</b> {@code refund_total_amount}（applyFullRefund 只做
     *       狀態 CAS），納入只會顯示「金額 X／退回 0」這種錯誤資訊。crm-service 也是同一個
     *       判斷（{@code crm.go}「FULL_REFUND does not trust order-service's
     *       refund_total_amount (known unreliable on that path)」）。</li>
     * </ol>
     */
    private static List<String> spendingRecordStatuses() {
        return List.of(OrderStatus.COMPLETED.value(), OrderStatus.PARTIALLY_REFUNDED.value());
    }

    /**
     * 查詢買家在各賣家的累計消費金額與累計退款額
     * 用於買家「會員卡」清單。狀態集合見 {@link #spendingRecordStatuses()}。
     * <p>
     * total_spending 是<b>毛額</b>（不扣退款），total_refund 另欄回傳——與明細列表的
     * 「金額 / 退回」兩欄同語意，逐列相加即等於這裡的兩個總和，前端不會加不起來。
     */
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

    /**
     * 查詢買家在特定賣家的消費紀錄（含折扣與已完成退款金額）
     * 用於買家「消費紀錄」明細與賣家 CRM 顧客消費紀錄。狀態集合見 {@link #spendingRecordStatuses()}。
     */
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

    /** 與 {@link #findBuyerOrdersForSeller} 必須同一組狀態，否則 total 與 records 對不上、分頁破掉。 */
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

    /**
     * 賣家工作台 Dashboard 桶 count（03 §2.1 SSOT）：status IN(statuses) 且 order_no 不在 excludeOrderNos。
     * <p>
     * excludeOrderNos 為被售後覆蓋（active ∪ terminal-override）需從生命週期三桶排除的訂單；
     * 空集合時不加 NOT IN 條件。用於 pending / in_progress / completed 第一段。
     */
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

    /**
     * 賣家工作台 Dashboard completed 第二段（03 §2.1 SSOT）：order_no IN(includeOrderNos) 且 status IN(statuses)。
     * <p>
     * includeOrderNos 為 terminal-override 售後（已排除 active）的訂單；statuses 傳生命週期非終態集
     * {10,20,30,32,35,40}，把「售後已結但 order.status 尚未達終態」的訂單補入 completed。
     * includeOrderNos 空集合時回 0（AND 1=0）。
     */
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

    /**
     * 查詢近 N 天營收排名前 N 的賣家
     * 用於推薦商家 API
     */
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

    /**
     * 近 N 天各店的訂單統計（ListStoreOrderStats，單體 discovery 推薦排行用）。
     * 成立訂單（qualifying）= status IN #{qualifyingStatuses}（已付款、未取消、未全額退款；與
     * findTopSellersByRevenue 同一組狀態集合，部分退款仍是成立的購買），時間窗以付款時間 {@code pay_time} 計；
     * 賣家取消 = status = #{cancelledStatus} 且 cancel_by_role = #{sellerRole}，時間窗以取消時間
     * {@code cancelled_at} 計。兩個條件互斥（一筆訂單只有一個狀態），所以 FILTER 只看狀態、時間窗在 WHERE。
     * 只回至少有一筆成立或賣家取消訂單的店；以 store_id 升冪做 keyset 分頁（store_id &gt; #{afterStoreId}，
     * 0＝從頭；store_id 是 BIGINT，游標與排序同為數值比較）。
     */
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

    /**
     * 單店在時間窗 [startMs, endMs)（Unix ms）內的成立訂單統計（GetStorePeriodOrderStats，單體賣家儀表板用）。
     * 成立訂單與 findStoreOrderStats 同一組狀態集合（#{qualifyingStatuses}），時間窗以付款時間 {@code pay_time} 計；
     * 不排除自買單（與 findStoreOrderStats 一致）。營收 = 實付金額 total_actual_amount 減去已完成的退款金額
     * refund_total_amount（NOT NULL DEFAULT 0；部分退款在進行中狀態也會累加），所以部分退款的訂單只計實際收到的部分。
     * 時間以毫秒傳入、由資料庫轉成 timestamptz，不依賴 JDBC 連線的時區。沒有符合的訂單時回一列全為 0。
     */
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

    /**
     * Buyer 自願取消未付款訂單：CAS 狀態更新 + cancel_by_role='BUYER'（cancel_reason / cancel_remark 留 NULL，03 §5.3.1）
     * ＋ cancelled_at 結案時間（issue #2471，理由見 {@link #cancelOrderInternalCas}）
     */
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

    /**
     * 賣家停權批次取消未付款單掃描（03 §5.1a.2）：查該賣家全部 {@code PENDING_PAYMENT(0)} 訂單號。
     * 逐筆走 {@code PaymentEventHandler.cancelExpiredOrderInTx}，繼承悲觀鎖 + CAS 全部既有防護，
     * 本查詢僅負責「挑出候選 orderNo」，非最終取消判定（CAS 於取消當下才鎖定真實狀態）。
     */
    @Select("""
        SELECT order_no FROM orders
        WHERE store_id = #{storeId}
          AND status = #{status}
        """)
    List<String> findPendingPaymentOrderNosBySeller(
            @Param("storeId") long storeId,
            @Param("status") String status);

    /**
     * Coupon Reserve 成功後回填 coupon_instance_id（冪等：僅當欄位為 NULL 時寫入）。
     * 03 §2.1 INV-3：只動 coupon_instance_id 一個欄位，避免 updateById 全欄位覆蓋。
     */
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

    /**
     * 賣家停權 IM 訂單關聯回填（14 號設計書 §6.5.1 路徑②／§6.5.2）：
     * 反查買賣雙方之間「關聯」訂單的最近一筆 order_no。
     * 判準 status NOT IN (0,80)：排除 PENDING_PAYMENT(0) 與 CANCELLED(80)，
     * 其餘（PAID 10 ～ FULLY_REFUNDED 70）皆算關聯。取最近一筆即可（HasOrderBetween 只需 bool + 參考單號）。
     */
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
