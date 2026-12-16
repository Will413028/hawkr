package io.github.will413028.hawkr.order.entity;

import com.baomidou.mybatisplus.annotation.*;
import java.util.UUID;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("order_items")
public class OrderItemEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private String orderNo;

    private UUID productId;

    private String productName;

    private UUID skuId;

    private String skuName;

    private Integer quantity;

    private Long listPrice;

    private Long unitPrice;

    private Long shareDiscount;

    private Long actualPayAmount;

    private String refundStatus;

    private String imageObjectKey;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;
}
