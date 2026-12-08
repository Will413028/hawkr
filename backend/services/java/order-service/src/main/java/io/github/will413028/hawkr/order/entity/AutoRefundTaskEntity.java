package io.github.will413028.hawkr.order.entity;

import com.baomidou.mybatisplus.annotation.*;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("auto_refund_tasks")
public class AutoRefundTaskEntity {
    @TableId(type = IdType.INPUT, value = "task_id")
    private Long taskId;

    private String orderNo;

    private String transactionId;

    private Long amount;

    private String paymentMethod;

    private String status;

    private String lastError;

    private Integer retryCount;

    private Integer maxRetryCount;

    private LocalDateTime nextRetryTime;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
