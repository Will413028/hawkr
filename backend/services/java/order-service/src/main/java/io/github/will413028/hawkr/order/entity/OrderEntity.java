package io.github.will413028.hawkr.order.entity;

import com.baomidou.mybatisplus.annotation.*;
import io.github.will413028.hawkr.order.config.typehandler.ReviewSnapshotTypeHandler;
import io.github.will413028.hawkr.order.config.typehandler.StringListTypeHandler;
import lombok.Data;

import java.time.LocalDateTime;
import java.util.List;

@Data
@TableName("orders")
public class OrderEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private String orderNo;

    private Long buyerId;

    private Long storeId;

    private Long totalOriginalAmount;

    private Long totalActualAmount;

    private String status;

    private String paymentMethod;

    private String transactionId;

    private String checkoutId;

    private String deliveryTemp;

    private String shippingMethod;

    private Long shippingFee;

    private String shippingFeePayer;

    private String recipientName;

    private String recipientPhone;

    private String shippingAddress;

    private String shippingNote;

    private String orderRemark;

    private String cvsStoreId;

    private String cvsStoreName;

    private Integer dimensionSum;

    private String shippingArea;

    private String senderCity;

    private String senderDistrict;

    private String merId;

    private String commerceModel;

    private String collectionModel;

    private String fulfillmentMode;

    private String invoiceModel;

    private String policyVersion;

    private Long acceptanceId;

    private String couponInstanceId;

    private Long discountAmount;

    private Long sellerBorneDiscountAmount;

    private Long refundTotalAmount;

    private String shipmentNo;

    @TableField(typeHandler = StringListTypeHandler.class)
    private List<String> shipmentPhotoKeys;

    @TableField(typeHandler = StringListTypeHandler.class)
    private List<String> receiptPhotoKeys;

    @TableField(typeHandler = ReviewSnapshotTypeHandler.class)
    private ReviewSnapshot review;

    private LocalDateTime confirmedAt;

    private String confirmType;

    private String receiptStatus;

    private LocalDateTime receiptStatusEnteredAt;

    private LocalDateTime receiptReviewDueAt;

    private LocalDateTime paymentDeadline;

    private Integer paymentAttempts;

    private LocalDateTime payTime;

    private LocalDateTime shipTime;

    private LocalDateTime autoCompleteAt;

    private LocalDateTime countdownPausedAt;

    private Integer countdownPauseCount;

    private String cancelReason;

    private String cancelRemark;

    private String cancelByRole;

    private LocalDateTime cancelledAt;

    private LocalDateTime deliveredAt;

    private Boolean isReviewed;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
