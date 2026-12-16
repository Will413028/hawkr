package io.github.will413028.hawkr.aftersales.entity;

import com.baomidou.mybatisplus.annotation.*;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("aftersale_platform_decisions")
public class AfterSalePlatformDecisionEntity {
    @TableId(type = IdType.AUTO)
    private Long id;

    private String caseNo;

    private String outcome;

    private Long refundAmount;

    private String reason;

    private Long decidedByAdminId;

    private LocalDateTime decidedAt;
}
