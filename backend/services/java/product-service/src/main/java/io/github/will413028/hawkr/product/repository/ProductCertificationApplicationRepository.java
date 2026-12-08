package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity.GovVerifyPayload;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.ResultMap;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

@Mapper
public interface ProductCertificationApplicationRepository
        extends BaseMapper<ProductCertificationApplicationEntity> {
    String RESULT_MAP = "mybatis-plus_ProductCertificationApplicationEntity";

    @ResultMap(RESULT_MAP)
    @Select("""
        <script>
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.certification_type = #{certificationType}
          AND pca.certificate_no = #{certificateNo}
          AND pca.status IN
          <foreach collection="statuses" item="s" open="(" separator="," close=")">#{s}</foreach>
        ORDER BY pca.id DESC
        </script>
        """)
    List<ProductCertificationApplicationEntity> findByProductTypeCertNoAndStatuses(
            @Param("productId") Long productId,
            @Param("certificationType") Integer certificationType,
            @Param("certificateNo") String certificateNo,
            @Param("statuses") List<String> statuses);

    @ResultMap(RESULT_MAP)
    @Select("""
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.certification_type = #{certificationType}
          AND pca.status = 'SUBMITTED'
          AND pca.certificate_no <> #{certificateNo}
        FOR UPDATE
        """)
    List<ProductCertificationApplicationEntity> lockSubmittedByProductAndTypeExceptCertNo(
            @Param("productId") Long productId,
            @Param("certificationType") Integer certificationType,
            @Param("certificateNo") String certificateNo);

    @Update("""
        UPDATE product_certification_application
        SET requires_manual_review = TRUE
        WHERE id = #{id} AND requires_manual_review = FALSE
        """)
    int markRequiresManualReview(@Param("id") Long id);

    @Update("""
        <script>
        UPDATE product_certification_application
        SET status = #{toStatus},
            reviewed_at = #{reviewedAt},
            version = version + 1
        WHERE status = #{expectedStatus}
          AND id IN
          <foreach collection="ids" item="id" open="(" separator="," close=")">#{id}</foreach>
        </script>
        """)
    int transitionToTerminalStatus(@Param("ids") List<Long> ids,
                                   @Param("expectedStatus") String expectedStatus,
                                   @Param("toStatus") String toStatus,
                                   @Param("reviewedAt") LocalDateTime reviewedAt);

    @Insert("""
        INSERT INTO product_certification_application
            (id, product_id, store_id, submitted_by_account_id, certification_type, certificate_no,
             status, source, requires_manual_review, gov_verify_state, gov_verify_payload,
             gov_verified_at, version, submitted_at, created_at, updated_at)
        VALUES
            (#{id}, #{productId}, #{storeId}, #{submittedByAccountId}, #{certificationType},
             #{certificateNo}, 'SUBMITTED', #{source}, #{requiresManualReview}, #{govVerifyState},
             #{govVerifyPayload, typeHandler=io.github.will413028.hawkr.product.config.typehandler.GovVerifyPayloadTypeHandler},
             #{govVerifiedAt}, 0, #{submittedAt}, #{submittedAt}, #{submittedAt})
        ON CONFLICT DO NOTHING
        """)
    int insertSubmittedIfAbsent(
            @Param("id") Long id,
            @Param("productId") Long productId,
            @Param("storeId") Long storeId,
            @Param("submittedByAccountId") Long submittedByAccountId,
            @Param("certificationType") Integer certificationType,
            @Param("certificateNo") String certificateNo,
            @Param("source") String source,
            @Param("requiresManualReview") boolean requiresManualReview,
            @Param("govVerifyState") String govVerifyState,
            @Param("govVerifyPayload") GovVerifyPayload govVerifyPayload,
            @Param("govVerifiedAt") LocalDateTime govVerifiedAt,
            @Param("submittedAt") LocalDateTime submittedAt);

    @ResultMap(RESULT_MAP)
    @Select("SELECT pca.* FROM product_certification_application pca WHERE pca.id = #{id} FOR UPDATE")
    Optional<ProductCertificationApplicationEntity> findByIdForUpdate(@Param("id") Long id);

    @ResultMap(RESULT_MAP)
    @Select("SELECT pca.* FROM product_certification_application pca WHERE pca.id = #{id}")
    Optional<ProductCertificationApplicationEntity> findById(@Param("id") Long id);

    @ResultMap(RESULT_MAP)
    @Select("""
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.certification_type = #{certificationType}
          AND pca.status = 'APPROVED'
        """)
    Optional<ProductCertificationApplicationEntity> findApprovedByProductAndType(
            @Param("productId") Long productId,
            @Param("certificationType") Integer certificationType);

    @ResultMap(RESULT_MAP)
    @Select("""
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.status = 'APPROVED'
        ORDER BY pca.certification_type, pca.id
        """)
    List<ProductCertificationApplicationEntity> findApprovedByProductId(@Param("productId") Long productId);

    @Update("""
        UPDATE product_certification_application
        SET status = #{toStatus},
            reviewed_at = #{reviewedAt},
            reviewed_by_account_id = #{reviewedByAccountId},
            reason_code = #{reasonCode},
            public_reason = #{publicReason},
            internal_note = COALESCE(#{internalNote}, internal_note),
            version = version + 1
        WHERE id = #{id}
          AND version = #{expectedVersion}
          AND status = #{allowedFromStatus}
        """)
    int casTransitionStatus(@Param("id") Long id,
                            @Param("expectedVersion") Long expectedVersion,
                            @Param("allowedFromStatus") String allowedFromStatus,
                            @Param("toStatus") String toStatus,
                            @Param("reviewedAt") LocalDateTime reviewedAt,
                            @Param("reviewedByAccountId") Long reviewedByAccountId,
                            @Param("reasonCode") String reasonCode,
                            @Param("publicReason") String publicReason,
                            @Param("internalNote") String internalNote);

    @Update("""
        UPDATE product_certification_application
        SET gov_verify_state = #{govVerifyState},
            gov_verify_payload = #{govVerifyPayload,
                typeHandler=io.github.will413028.hawkr.product.config.typehandler.GovVerifyPayloadTypeHandler},
            gov_verified_at = #{govVerifiedAt},
            version = version + 1
        WHERE id = #{id}
          AND version = #{expectedVersion}
        """)
    int casUpdateGovVerifyResult(@Param("id") Long id,
                                 @Param("expectedVersion") Long expectedVersion,
                                 @Param("govVerifyState") String govVerifyState,
                                 @Param("govVerifyPayload") GovVerifyPayload govVerifyPayload,
                                 @Param("govVerifiedAt") LocalDateTime govVerifiedAt);

    @ResultMap(RESULT_MAP)
    @Select("""
        <script>
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.status = 'APPROVED'
        <if test="submittedTypes != null and submittedTypes.size() > 0">
          AND pca.certification_type NOT IN
          <foreach collection="submittedTypes" item="t" open="(" separator="," close=")">#{t}</foreach>
        </if>
        FOR UPDATE
        </script>
        """)
    List<ProductCertificationApplicationEntity> lockApprovedByProductExcludingTypes(
            @Param("productId") Long productId,
            @Param("submittedTypes") List<Integer> submittedTypes);

    @ResultMap(RESULT_MAP)
    @Select("""
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.status = 'SUBMITTED'
        FOR UPDATE
        """)
    List<ProductCertificationApplicationEntity> lockSubmittedByProductId(
            @Param("productId") Long productId);

    @ResultMap(RESULT_MAP)
    @Select("""
        <script>
        SELECT pca.* FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.store_id = #{storeId}
        <if test="status != null and status != ''">
          AND pca.status = #{status}
        </if>
        ORDER BY pca.submitted_at DESC, pca.id DESC
        LIMIT #{limit} OFFSET #{offset}
        </script>
        """)
    List<ProductCertificationApplicationEntity> findByProductAndStore(
            @Param("productId") Long productId,
            @Param("storeId") Long storeId,
            @Param("status") String status,
            @Param("limit") int limit,
            @Param("offset") int offset);

    @Select("""
        <script>
        SELECT COUNT(*) FROM product_certification_application pca
        WHERE pca.product_id = #{productId}
          AND pca.store_id = #{storeId}
        <if test="status != null and status != ''">
          AND pca.status = #{status}
        </if>
        </script>
        """)
    long countByProductAndStore(@Param("productId") Long productId,
                                @Param("storeId") Long storeId,
                                @Param("status") String status);

    @ResultMap(RESULT_MAP)
    @Select("""
        <script>
        SELECT pca.* FROM product_certification_application pca
        <if test="keyword != null and keyword != ''">
        JOIN product p ON p.id = pca.product_id
        </if>
        <where>
          <if test="status != null and status != ''">AND pca.status = #{status}</if>
          <if test="certificationType != null">AND pca.certification_type = #{certificationType}</if>
          <if test="storeId != null">AND pca.store_id = #{storeId}</if>
          <if test="submittedFrom != null">AND pca.submitted_at &gt;= #{submittedFrom}</if>
          <if test="submittedTo != null">AND pca.submitted_at &lt;= #{submittedTo}</if>
          <if test="keyword != null and keyword != ''">
            AND (p.name ILIKE '%' || #{keyword} || '%' OR pca.certificate_no ILIKE '%' || #{keyword} || '%')
          </if>
        </where>
        ORDER BY pca.submitted_at DESC, pca.id DESC
        LIMIT #{limit} OFFSET #{offset}
        </script>
        """)
    List<ProductCertificationApplicationEntity> findForAdmin(
            @Param("status") String status,
            @Param("certificationType") Integer certificationType,
            @Param("storeId") Long storeId,
            @Param("keyword") String keyword,
            @Param("submittedFrom") LocalDateTime submittedFrom,
            @Param("submittedTo") LocalDateTime submittedTo,
            @Param("limit") int limit,
            @Param("offset") int offset);

    @Select("""
        <script>
        SELECT COUNT(*) FROM product_certification_application pca
        <if test="keyword != null and keyword != ''">
        JOIN product p ON p.id = pca.product_id
        </if>
        <where>
          <if test="status != null and status != ''">AND pca.status = #{status}</if>
          <if test="certificationType != null">AND pca.certification_type = #{certificationType}</if>
          <if test="storeId != null">AND pca.store_id = #{storeId}</if>
          <if test="submittedFrom != null">AND pca.submitted_at &gt;= #{submittedFrom}</if>
          <if test="submittedTo != null">AND pca.submitted_at &lt;= #{submittedTo}</if>
          <if test="keyword != null and keyword != ''">
            AND (p.name ILIKE '%' || #{keyword} || '%' OR pca.certificate_no ILIKE '%' || #{keyword} || '%')
          </if>
        </where>
        </script>
        """)
    long countForAdmin(@Param("status") String status,
                       @Param("certificationType") Integer certificationType,
                       @Param("storeId") Long storeId,
                       @Param("keyword") String keyword,
                       @Param("submittedFrom") LocalDateTime submittedFrom,
                       @Param("submittedTo") LocalDateTime submittedTo);
}
