package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.entity.projection.SkuCartProjection;
import io.github.will413028.hawkr.product.entity.projection.SkuNameProjection;
import io.github.will413028.hawkr.product.entity.projection.SkuProductRef;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.ResultMap;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.List;
import java.util.Optional;

@Mapper
public interface ProductSkuRepository extends BaseMapper<ProductSkuEntity> {
    @Select("SELECT * FROM product_sku WHERE product_id = #{productId} ORDER BY created_at ASC")
    @ResultMap("mybatis-plus_ProductSkuEntity")
    List<ProductSkuEntity> findByProductId(@Param("productId") Long productId);

    @Select("SELECT * FROM product_sku WHERE id = #{id}")
    @ResultMap("mybatis-plus_ProductSkuEntity")
    Optional<ProductSkuEntity> findById(@Param("id") Long id);

    @Delete("DELETE FROM product_sku WHERE product_id = #{productId}")
    int deleteByProductId(@Param("productId") Long productId);

    @Delete("""
        <script>
        DELETE FROM product_sku
        WHERE id IN
        <foreach item="id" collection="ids" open="(" separator="," close=")">
            #{id}
        </foreach>
        </script>
        """)
    int deleteByIdIn(@Param("ids") List<Long> ids);

    @Select("SELECT * FROM product_sku WHERE id = #{id} FOR UPDATE")
    @ResultMap("mybatis-plus_ProductSkuEntity")
    ProductSkuEntity findByIdForUpdate(@Param("id") Long id);

    @Update("""
        UPDATE product_sku
           SET stock_qty = stock_qty - #{quantity},
               version = version + 1
         WHERE id = #{skuId} AND stock_qty >= #{quantity}
        """)
    int deductStock(@Param("skuId") Long skuId, @Param("quantity") int quantity);

    @Update("""
        UPDATE product_sku
           SET stock_qty = stock_qty + #{quantity},
               version = version + 1
         WHERE id = #{skuId}
        """)
    int restoreStock(@Param("skuId") Long skuId, @Param("quantity") int quantity);

    @Select("""
        <script>
        SELECT id AS sku_id, product_id, stock_qty FROM product_sku
        WHERE id IN
        <foreach item="id" collection="ids" open="(" separator="," close=")">
            #{id}
        </foreach>
        </script>
        """)
    List<SkuProductRef> findSkuProductRefs(@Param("ids") List<Long> ids);

    @Select("""
        <script>
        SELECT s.id AS skuId,
               s.product_id AS productId,
               s.stock_qty AS stockQty,
               s.price AS price,
               s.sale_price AS salePrice,
               s.shipping_method::text AS shippingMethodJson,
               p.status AS productStatus,
               p.deleted_at AS productDeletedAt
        FROM product_sku s
        LEFT JOIN product p ON p.id = s.product_id
        WHERE s.id IN
        <foreach item="id" collection="ids" open="(" separator="," close=")">
            #{id}
        </foreach>
        </script>
        """)
    List<SkuCartProjection> findCartInfoBySkuIds(@Param("ids") List<Long> ids);

    @Select("""
        <script>
        SELECT product_id, sku_name FROM product_sku
        WHERE product_id IN
        <foreach item="pid" collection="productIds" open="(" separator="," close=")">
            #{pid}
        </foreach>
        ORDER BY product_id, created_at ASC
        </script>
        """)
    List<SkuNameProjection> findSkuNames(@Param("productIds") List<Long> productIds);

    @Select("""
        <script>
        SELECT DISTINCT ps.product_id AS productId,
               m->>'temperature' AS temperature
        FROM product_sku ps,
             jsonb_array_elements(ps.shipping_method) AS m
        WHERE ps.product_id IN
        <foreach item="pid" collection="productIds" open="(" separator="," close=")">
            #{pid}
        </foreach>
          AND m->>'temperature' IS NOT NULL
          AND m->>'temperature' &lt;&gt; ''
        ORDER BY ps.product_id, temperature
        </script>
        """)
    List<ProductDeliveryTempRow> findDeliveryTempByProductIds(@Param("productIds") List<Long> productIds);

    class ProductDeliveryTempRow {
        private Long productId;
        private String temperature;

        public Long getProductId() { return productId; }
        public void setProductId(Long productId) { this.productId = productId; }
        public String getTemperature() { return temperature; }
        public void setTemperature(String temperature) { this.temperature = temperature; }
    }

}
