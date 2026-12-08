package io.github.will413028.hawkr.aftersales.entity;

import com.baomidou.mybatisplus.annotation.*;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("aftersale_appeal_events")
public class AfterSaleAppealEventEntity {
    @TableId(type = IdType.AUTO)
    private Long id;

    private String caseNo;

    private String eventType;

    private String actorType;

    private Long actorId;

    private String label;

    private String description;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;
}
