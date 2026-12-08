package io.github.will413028.hawkr.product.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.io.Serializable;
import java.time.LocalDateTime;

@Data
@TableName("product_certification_review_event")
public class ProductCertificationReviewEventEntity implements Serializable {
    private static final long serialVersionUID = 1L;

    @TableId(type = IdType.AUTO)
    private Long id;

    private Long applicationId;

    private String action;

    private String fromStatus;

    private String toStatus;

    private String actorRole;

    private Long actorAccountId;

    private Integer certificationType;

    private String certificateNo;

    private String reasonCode;

    private String publicReason;

    private String internalNote;

    private Long applicationVersion;

    private String traceId;

    private LocalDateTime createdAt;
}
