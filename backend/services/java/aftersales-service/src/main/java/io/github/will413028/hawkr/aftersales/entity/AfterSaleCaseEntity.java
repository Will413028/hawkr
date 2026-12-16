package io.github.will413028.hawkr.aftersales.entity;

import com.baomidou.mybatisplus.annotation.*;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("aftersale_cases")
public class AfterSaleCaseEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private String caseNo;

    private String orderNo;

    private Long buyerId;

    private Long storeId;

    private String status;

    private String reason;

    private String description;

    private Long refundableAmount;

    private Long shippingFee;

    private String deliveryTemp;

    private String buyerName;

    private String buyerPhone;

    private String buyerCity;

    private String buyerDistrict;

    private String buyerAddressDetail;

    private String buyerPostalCode;

    private String transactionId;

    private String paymentMethod;

    private String merId;

    private String shippingMethod;

    private String returnShipmentNo;

    private String returnShippingMethod;

    private String shipTradeNo;

    private String partnerId;

    private String odno;

    private String validationNo;

    private Short labelRetryCount;

    @TableField("label_retry_at")
    private LocalDateTime labelRetryAt;

    private LocalDateTime returnDeliveredAt;

    private LocalDateTime autoConfirmAt;

    private String returnProviderStatus;

    private String returnProviderMessage;

    private LocalDateTime storeArrivedAt;

    private LocalDateTime storePickupDeadlineAt;

    private LocalDateTime sellerPickedUpAt;

    private LocalDateTime autoCompleteAtStamp;

    @TableField("warned_store_pickup_24h_at")
    private LocalDateTime warnedStorePickup24hAt;

    @TableField("warned_confirm_receipt_24h_at")
    private LocalDateTime warnedConfirmReceipt24hAt;

    private LocalDateTime shipBackDeadlineAt;

    @TableField("warned_ship_back_24h_at")
    private LocalDateTime warnedShipBack24hAt;

    @TableField("return_stuck_alerted_at")
    private LocalDateTime returnStuckAlertedAt;

    private LocalDateTime deliveredAt;

    private LocalDateTime closedAt;

    private String appealState;

    private LocalDateTime appealSubmittedAt;

    private LocalDateTime appealResolvedAt;

    private LocalDateTime lastRejectedAt;

    private String appealReason;

    private String appealDescription;

    private LocalDateTime processDeadline;

    private Boolean autoEscalated;

    private LocalDateTime escalatedAt;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
