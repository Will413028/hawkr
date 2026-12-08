package io.github.will413028.hawkr.product.entity;

import com.baomidou.mybatisplus.annotation.FieldFill;
import com.baomidou.mybatisplus.annotation.FieldStrategy;
import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import com.baomidou.mybatisplus.annotation.Version;
import io.github.will413028.hawkr.product.config.typehandler.GovVerifyPayloadTypeHandler;
import lombok.Data;

import java.io.Serializable;
import java.time.LocalDateTime;

@Data
@TableName(value = "product_certification_application", autoResultMap = true)
public class ProductCertificationApplicationEntity implements Serializable {
    private static final long serialVersionUID = 1L;

    @TableId(type = IdType.INPUT)
    private Long id;

    private Long productId;

    private Long storeId;

    private Long submittedByAccountId;

    private Integer certificationType;

    private String certificateNo;

    private String status;

    private String source;

    private Boolean requiresManualReview;

    private String govVerifyState;

    @TableField(typeHandler = GovVerifyPayloadTypeHandler.class)
    private GovVerifyPayload govVerifyPayload;

    private LocalDateTime govVerifiedAt;

    @Version
    private Long version;

    private LocalDateTime submittedAt;

    private LocalDateTime reviewedAt;

    private Long reviewedByAccountId;

    private String reasonCode;

    private String publicReason;

    private String internalNote;

    @TableField(fill = FieldFill.INSERT, updateStrategy = FieldStrategy.NEVER)
    private LocalDateTime createdAt;

    @TableField(fill = FieldFill.INSERT_UPDATE)
    private LocalDateTime updatedAt;

    @Data
    public static class GovVerifyPayload implements Serializable {
        private static final long serialVersionUID = 1L;

        private String certType;
        private String certNo;
        private String queriedAt;
        private Boolean found;
        private String validity;
        private String statusRaw;
        private String expiresOn;
        private String holderName;
        private String holderAddress;
        private String issuerName;
        private String productSummary;
        private Integer matchedCount;
        private String rawExcerptJson;
    }
}
