package io.github.will413028.hawkr.product.repository;

import io.github.will413028.hawkr.product.entity.ProductCertificationReviewEventEntity;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Options;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.util.List;

@Mapper
public interface ProductCertificationReviewEventRepository {
    @Insert("""
        INSERT INTO product_certification_review_event
            (application_id, action, from_status, to_status, actor_role, actor_account_id,
             certification_type, certificate_no, reason_code, public_reason, internal_note,
             application_version, trace_id)
        VALUES
            (#{applicationId}, #{action}, #{fromStatus}, #{toStatus}, #{actorRole}, #{actorAccountId},
             #{certificationType}, #{certificateNo}, #{reasonCode}, #{publicReason}, #{internalNote},
             #{applicationVersion}, #{traceId})
        """)
    @Options(useGeneratedKeys = true, keyProperty = "id")
    int insert(ProductCertificationReviewEventEntity event);

    @Select("""
        SELECT * FROM product_certification_review_event
        WHERE application_id = #{applicationId}
        ORDER BY id DESC
        LIMIT #{limit} OFFSET #{offset}
        """)
    List<ProductCertificationReviewEventEntity> findByApplicationId(
            @Param("applicationId") Long applicationId,
            @Param("limit") int limit,
            @Param("offset") int offset);

    @Select("SELECT COUNT(*) FROM product_certification_review_event WHERE application_id = #{applicationId}")
    long countByApplicationId(@Param("applicationId") Long applicationId);
}
