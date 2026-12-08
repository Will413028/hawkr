package io.github.will413028.hawkr.aftersales.entity;

import com.baomidou.mybatisplus.annotation.*;
import lombok.Data;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Data
@TableName("refund_tasks")
public class RefundTaskEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private String caseNo;

    private Long cancelId;

    private String orderNo;

    private String transactionId;

    private Long refundAmount;

    private String paymentMethod;

    private String refundOutcome;

    private String status;

    private String externalRefId;

    private String lastError;

    private Integer retryCount;

    private Integer maxRetryCount;

    private LocalDateTime nextRetryTime;

    private String providerStatus;

    private String providerMessage;

    private LocalDateTime resyncAt;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
