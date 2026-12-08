package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.baomidou.mybatisplus.core.metadata.IPage;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.entity.projection.ProductPublicationBriefProjection;
import io.github.will413028.hawkr.product.entity.projection.ProductSellerRef;
import io.github.will413028.hawkr.product.entity.projection.RestockTransitionProjection;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.ResultMap;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.Collection;
import java.util.List;
import java.util.Optional;

@Mapper
public interface ProductRepository extends BaseMapper<ProductEntity> {
    @Select("SELECT * FROM product WHERE id = #{id} AND deleted_at IS NULL")
    @ResultMap("mybatis-plus_ProductEntity")
    Optional<ProductEntity> findById(@Param("id") Long id);

    @Select("SELECT * FROM product WHERE id = #{id}")
    @ResultMap("mybatis-plus_ProductEntity")
    Optional<ProductEntity> findByIdIncludingDeleted(@Param("id") Long id);

    @Select("SELECT * FROM product WHERE id = #{id} AND store_id = #{storeId} AND deleted_at IS NULL AND seller_deleted_at IS NULL")
    @ResultMap("mybatis-plus_ProductEntity")
    Optional<ProductEntity> findByIdAndStoreId(@Param("id") Long id, @Param("storeId") Long storeId);

    @Select("""
        <script>
        SELECT p.*,
            (
                <choose>
                    <when test="tokens != null and !tokens.isEmpty()">
                        <foreach collection="tokens" item="t" separator="+">
                            (CASE WHEN p.searchable_text ILIKE CONCAT('%', #{t}, '%') THEN 1 ELSE 0 END)
                        </foreach>
                    </when>
                    <otherwise>0</otherwise>
                </choose>
            ) AS hit_count
        FROM product p
        WHERE p.deleted_at IS NULL
        <if test="storeId != null">
            AND p.store_id = #{storeId}
        </if>
        <if test="excludeSellerDeleted">
            AND p.seller_deleted_at IS NULL
        </if>
        <if test="requireExposableStore">
            AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
        </if>
        <if test="(categoryLv1Ids != null and !categoryLv1Ids.isEmpty()) or (categoryLv2Ids != null and !categoryLv2Ids.isEmpty()) or (categoryLv3Ids != null and !categoryLv3Ids.isEmpty())">
            AND (
                <trim prefixOverrides="OR ">
                <if test="categoryLv1Ids != null and !categoryLv1Ids.isEmpty()">
                    p.category_lv1 IN
                    <foreach collection="categoryLv1Ids" item="cid" open="(" separator="," close=")">#{cid}</foreach>
                </if>
                <if test="categoryLv2Ids != null and !categoryLv2Ids.isEmpty()">
                    OR p.category_lv2 IN
                    <foreach collection="categoryLv2Ids" item="cid" open="(" separator="," close=")">#{cid}</foreach>
                </if>
                <if test="categoryLv3Ids != null and !categoryLv3Ids.isEmpty()">
                    OR p.category IN
                    <foreach collection="categoryLv3Ids" item="cid" open="(" separator="," close=")">#{cid}</foreach>
                </if>
                </trim>
            )
        </if>
        <if test="status != null and status != ''">
            AND p.status = #{status}
        </if>
        <if test="tokens != null and !tokens.isEmpty()">
            AND (
            <foreach collection="tokens" item="t" separator=" OR ">
                p.searchable_text ILIKE CONCAT('%', #{t}, '%')
            </foreach>
            )
        </if>
        <if test="canonicalHashtags != null and !canonicalHashtags.isEmpty()">
            <choose>
                <when test="matchAll">
                    AND (
                        SELECT COUNT(DISTINCT h.id)
                        FROM product_hashtag ph
                        JOIN hashtag h ON h.id = ph.hashtag_id
                        WHERE ph.product_id = p.id
                          AND h.name IN
                          <foreach collection="canonicalHashtags" item="hn" open="(" separator="," close=")">#{hn}</foreach>
                    ) = #{hashtagCount}
                </when>
                <otherwise>
                    AND EXISTS (
                        SELECT 1 FROM product_hashtag ph
                        JOIN hashtag h ON h.id = ph.hashtag_id
                        WHERE ph.product_id = p.id
                          AND h.name IN
                          <foreach collection="canonicalHashtags" item="hn" open="(" separator="," close=")">#{hn}</foreach>
                    )
                </otherwise>
            </choose>
        </if>
        <!-- 02 §5.3.4 server-side filter -->
        <if test="deliveryTempFilter != null and !deliveryTempFilter.isEmpty()">
            AND EXISTS (
                SELECT 1 FROM product_sku ps,
                    jsonb_array_elements(ps.shipping_method) AS m
                WHERE ps.product_id = p.id
                  AND m->>'temperature' IN
                  <foreach collection="deliveryTempFilter" item="t" open="(" separator="," close=")">#{t}</foreach>
            )
        </if>
        <if test="certificationTypes != null and !certificationTypes.isEmpty()">
            AND (
            <foreach collection="certificationTypes" item="ct" separator=" OR ">
                p.certifications @> jsonb_build_array(jsonb_build_object('name', #{ct}))
            </foreach>
            )
        </if>
        <if test="priceMinFilter != null">
            AND p.price_max >= #{priceMinFilter}
        </if>
        <if test="priceMaxFilter != null">
            AND p.price_min &lt;= #{priceMaxFilter}
        </if>
        <if test="storeIds != null and !storeIds.isEmpty()">
            AND p.store_id IN
            <foreach collection="storeIds" item="sid" open="(" separator="," close=")">#{sid}</foreach>
        </if>
        <if test="followedProductIds != null and !followedProductIds.isEmpty()">
            AND p.id IN
            <foreach collection="followedProductIds" item="pid" open="(" separator="," close=")">#{pid}</foreach>
        </if>
        ORDER BY
        <if test="tokens != null and !tokens.isEmpty()">hit_count DESC,</if>
        <choose>
            <when test="sort == 'PRICE_ASC'">p.price_min ASC NULLS LAST, p.id DESC</when>
            <when test="sort == 'PRICE_DESC'">p.price_max DESC NULLS LAST, p.id DESC</when>
            <when test="sort == 'RATING'">p.rating DESC NULLS LAST, p.created_at DESC, p.id DESC</when>
            <when test="sort == 'SALES'">p.sales_count DESC, p.created_at DESC, p.id DESC</when>
            <otherwise>p.created_at DESC, p.id DESC</otherwise>
        </choose>
        </script>
        """)
    @ResultMap("mybatis-plus_ProductEntity")
    IPage<ProductEntity> findPageByCondition(
            Page<ProductEntity> page,
            @Param("storeId") Long storeId,
            @Param("categoryLv1Ids") List<Long> categoryLv1Ids,
            @Param("categoryLv2Ids") List<Long> categoryLv2Ids,
            @Param("categoryLv3Ids") List<Long> categoryLv3Ids,
            @Param("status") String status,
            @Param("tokens") List<String> tokens,
            @Param("canonicalHashtags") List<String> canonicalHashtags,
            @Param("matchAll") boolean matchAll,
            @Param("hashtagCount") int hashtagCount,
            @Param("sort") String sort,
            @Param("deliveryTempFilter") List<String> deliveryTempFilter,
            @Param("certificationTypes") List<String> certificationTypes,
            @Param("priceMinFilter") Long priceMinFilter,
            @Param("priceMaxFilter") Long priceMaxFilter,
            @Param("storeIds") List<Long> storeIds,
            @Param("followedProductIds") List<Long> followedProductIds,
            @Param("excludeSellerDeleted") boolean excludeSellerDeleted,
            @Param("requireExposableStore") boolean requireExposableStore
    );

    @Select("""
        <script>
        SELECT origin AS origin, COUNT(*)::text AS productCount
        FROM product
        WHERE deleted_at IS NULL
          AND status = '4004'
          AND origin IS NOT NULL
          AND origin &lt;&gt; ''
          AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = product.store_id AND se.exposable)
        <if test="categoryId != null">
            <choose>
                <when test="categoryLevel == 1">AND category_lv1 = #{categoryId}</when>
                <when test="categoryLevel == 3">AND category = #{categoryId}</when>
                <otherwise>AND category_lv2 = #{categoryId}</otherwise>
            </choose>
        </if>
        GROUP BY origin
        ORDER BY COUNT(*) DESC, origin ASC
        LIMIT #{limit}
        </script>
        """)
    List<OriginSummaryRow> findPublicOriginsSummary(
            @Param("categoryId") Long categoryId,
            @Param("categoryLevel") int categoryLevel,
            @Param("limit") int limit
    );

    @Select("""
        SELECT store_id AS storeId, COUNT(*) AS productCount
        FROM product
        WHERE deleted_at IS NULL
          AND seller_deleted_at IS NULL
          AND status = '4004'
          AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = product.store_id AND se.exposable)
        GROUP BY store_id
        """)
    List<StoreProductCountRow> findPublicProductCountsByStore();

    class StoreProductCountRow {
        private Long storeId;
        private Long productCount;

        public Long getStoreId() { return storeId; }
        public void setStoreId(Long storeId) { this.storeId = storeId; }
        public Long getProductCount() { return productCount; }
        public void setProductCount(Long productCount) { this.productCount = productCount; }
    }

    class OriginSummaryRow {
        private String origin;
        private String productCount;

        public OriginSummaryRow() {}

        public OriginSummaryRow(String origin, String productCount) {
            this.origin = origin;
            this.productCount = productCount;
        }

        public String getOrigin() { return origin; }
        public void setOrigin(String origin) { this.origin = origin; }
        public String getProductCount() { return productCount; }
        public void setProductCount(String productCount) { this.productCount = productCount; }
    }

    @Select("""
        <script>
        SELECT COUNT(*) > 0 FROM product WHERE deleted_at IS NULL
        <choose>
            <when test="level == 1">AND category_lv1 = #{categoryId}</when>
            <when test="level == 2">AND category_lv2 = #{categoryId}</when>
            <when test="level == 3">AND category = #{categoryId}</when>
            <otherwise>AND 1 = 0</otherwise>
        </choose>
        </script>
        """)
    boolean existsInCategoryLevel(
            @Param("categoryId") Long categoryId,
            @Param("level") int level);

    @Select("""
        <script>
        SELECT id FROM product WHERE deleted_at IS NULL
        <choose>
            <when test="level == 1">AND category_lv1 = #{categoryId}</when>
            <when test="level == 2">AND category_lv2 = #{categoryId}</when>
            <when test="level == 3">AND category = #{categoryId}</when>
            <otherwise>AND 1 = 0</otherwise>
        </choose>
        </script>
        """)
    List<Long> findIdsByCategoryLevel(
            @Param("categoryId") Long categoryId,
            @Param("level") int level);

    @Update("""
        <script>
        UPDATE product
        SET category = #{lv3Id},
            category_lv2 = #{lv2Id},
            category_lv1 = #{lv1Id},
            updated_by = #{updatedBy},
            updated_at = NOW(),
            version = version + 1
        WHERE deleted_at IS NULL AND id IN
        <foreach collection="ids" item="id" open="(" separator="," close=")">
            #{id}
        </foreach>
        </script>
        """)
    int batchUpdateCategoryHierarchy(
            @Param("ids") List<Long> ids,
            @Param("lv3Id") Long lv3Id,
            @Param("lv2Id") Long lv2Id,
            @Param("lv1Id") Long lv1Id,
            @Param("updatedBy") Long updatedBy);

    @Select("""
        SELECT id FROM product
        WHERE store_id = #{storeId}
          AND deleted_at IS NULL
          AND status = #{status}
        """)
    List<Long> findProductIdsBySellerAndStatus(
            @Param("storeId") Long storeId,
            @Param("status") String status);

    @Select("""
        SELECT id FROM product
        WHERE store_id = #{storeId}
          AND deleted_at IS NULL
        """)
    List<Long> findProductIdsByStoreId(@Param("storeId") Long storeId);

    @Update("""
        <script>
        UPDATE product
        SET status = #{status},
            updated_by = #{updatedBy},
            updated_at = NOW(),
            version = version + 1
        WHERE deleted_at IS NULL AND id IN
        <foreach collection="ids" item="id" open="(" separator="," close=")">
            #{id}
        </foreach>
        </script>
        """)
    int batchUpdateStatusByIds(
            @Param("ids") List<Long> ids,
            @Param("status") String status,
            @Param("updatedBy") Long updatedBy);

    @Update("""
        UPDATE product
           SET seller_deleted_at = NOW(),
               updated_at = NOW()
         WHERE store_id = #{storeId}
           AND deleted_at IS NULL
           AND seller_deleted_at IS NULL
        """)
    int stampSellerDeletedByMerchant(@Param("storeId") Long storeId);

    @Update("UPDATE product SET sales_count = sales_count + #{qty} WHERE id = #{id}")
    int incrementSalesCount(@Param("id") Long id, @Param("qty") int qty);

    @Update("""
        UPDATE product SET stock_qty =
            (SELECT COALESCE(SUM(stock_qty), 0) FROM product_sku WHERE product_id = #{id})
        WHERE id = #{id}
        """)
    int reaggregateStockFromSku(@Param("id") Long id);

    @Select("SELECT stock_qty FROM product WHERE id = #{id}")
    Long findStockQtyById(@Param("id") Long id);

    @Update("""
        UPDATE product
           SET favorite_count = favorite_count + #{delta}
         WHERE id = #{id}
           AND deleted_at IS NULL
           AND (#{delta} > 0 OR favorite_count > 0)
        """)
    int incrementFavoriteCount(@Param("id") Long id, @Param("delta") long delta);

    @Update("""
        UPDATE product
           SET rating = #{rating},
               review_count = #{reviewCount}
         WHERE id = #{id}
           AND deleted_at IS NULL
        """)
    int updateReviewStats(@Param("id") Long id,
                          @Param("rating") java.math.BigDecimal rating,
                          @Param("reviewCount") long reviewCount);

    @Update("""
        UPDATE product
           SET certifications = #{certifications,
                   typeHandler=io.github.will413028.hawkr.product.config.typehandler.CertificationListTypeHandler},
               version = version + 1,
               updated_at = NOW()
         WHERE id = #{id}
        """)
    int updateCertificationProjection(
            @Param("id") Long id,
            @Param("certifications") List<ProductEntity.CertificationItem> certifications);

    @Select("""
        <script>
        SELECT id              AS productId,
               stock_qty       AS stockQty,
               status          AS status,
               name            AS name,
               gallery->0->>'objectKey' AS primaryObjectKey,
               store_id        AS storeId,
               deleted_at      AS deletedAt
        FROM product
        WHERE id IN
        <foreach collection="ids" item="id" open="(" separator="," close=")">#{id}</foreach>
        </script>
        """)
    List<RestockTransitionProjection> findRestockTransitionFields(@Param("ids") List<Long> ids);

    @Select("""
        <script>
        SELECT id AS productId, store_id AS sellerId
        FROM product
        WHERE id IN
        <foreach collection="ids" item="id" open="(" separator="," close=")">#{id}</foreach>
        </script>
        """)
    List<ProductSellerRef> findProductSellerRefs(@Param("ids") List<Long> ids);

    @Select("""
        <script>
        SELECT p.id, p.name, p.status, p.first_published_at, p.deleted_at, p.seller_deleted_at,
               COALESCE(se.exposable, false) AS store_exposable
        FROM product p
        LEFT JOIN store_exposure se ON se.store_id = p.store_id
        WHERE p.id IN
        <foreach collection="ids" item="id" open="(" separator="," close=")">#{id}</foreach>
        </script>
        """)
    List<ProductPublicationBriefProjection> findPublicationBriefByIdsIncludingDeleted(
            @Param("ids") Collection<Long> ids);
}
