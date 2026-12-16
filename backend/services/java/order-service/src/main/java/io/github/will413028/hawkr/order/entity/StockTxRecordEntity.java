package io.github.will413028.hawkr.order.entity;

import com.baomidou.mybatisplus.annotation.*;
import io.github.will413028.hawkr.order.config.typehandler.JsonbTypeHandler;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName(value = "stock_tx_records", autoResultMap = true)
public class StockTxRecordEntity {
    @TableId(type = IdType.INPUT, value = "stock_tx_id")
    private String stockTxId;

    private String orderNo;

    private String phase;

    private String status;

    @TableField(typeHandler = JsonbTypeHandler.class)
    private String payloadSnapshot;

    private String lastError;

    private Integer retryCount;

    private LocalDateTime nextRetryTime;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
