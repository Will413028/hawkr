package io.github.will413028.hawkr.cart.entity;

import com.baomidou.mybatisplus.annotation.*;
import java.util.UUID;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("cart_items")
public class CartItemEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private Long buyerId;

    private String guestId;

    private Long storeId;

    private UUID skuId;

    private Integer quantity;

    private Long addedUnitPrice;

    private Long addedListPrice;

    private Integer maxLimitSnapshot;

    private String skuNameSnapshot;

    private UUID productId;

    private String specNameSnapshot;

    private String imageObjectKey;

    private String status;

    private String checkoutId;

    private LocalDateTime lockExpireTime;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;
}
