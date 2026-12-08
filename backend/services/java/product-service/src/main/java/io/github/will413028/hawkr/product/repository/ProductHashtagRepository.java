package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.ProductHashtagEntity;
import org.apache.ibatis.annotations.Delete;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.time.LocalDateTime;
import java.util.List;

@Mapper
public interface ProductHashtagRepository extends BaseMapper<ProductHashtagEntity> {
    @Select("""
        SELECT * FROM product_hashtag
        WHERE product_id = #{productId}
        ORDER BY position ASC
        """)
List<ProductHashtagEntity> findByProductId(@Param("productId") Long productId);

    @Select("""
        SELECT hashtag_id FROM product_hashtag
        WHERE product_id = #{productId}
        ORDER BY hashtag_id ASC
        """)
    List<Long> findHashtagIdsByProductId(@Param("productId") Long productId);

    @Insert("""
        <script>
        INSERT INTO product_hashtag(product_id, hashtag_id, display_name, position, created_at)
        VALUES
        <foreach collection="rows" item="r" separator=",">
            (#{r.productId}, #{r.hashtagId}, #{r.displayName}, #{r.position}, NOW())
        </foreach>
        </script>
        """)
    int batchInsert(@Param("rows") List<ProductHashtagEntity> rows);

    @Delete("""
        <script>
        DELETE FROM product_hashtag
        WHERE product_id = #{productId}
          AND hashtag_id IN
          <foreach collection="hashtagIds" item="hid" open="(" separator="," close=")">#{hid}</foreach>
        </script>
        """)
    int deleteByProductAndHashtags(
            @Param("productId") Long productId,
            @Param("hashtagIds") List<Long> hashtagIds);

    @Delete("DELETE FROM product_hashtag WHERE product_id = #{productId}")
    int deleteAllByProductId(@Param("productId") Long productId);

    @org.apache.ibatis.annotations.Update("""
        UPDATE product_hashtag
        SET display_name = #{displayName}, position = #{position}
        WHERE product_id = #{productId} AND hashtag_id = #{hashtagId}
        """)
    int updateBinding(
            @Param("productId") Long productId,
            @Param("hashtagId") Long hashtagId,
            @Param("displayName") String displayName,
            @Param("position") Short position);

    @Select("""
        WITH counts AS (
            SELECT ph.hashtag_id,
                   COUNT(DISTINCT ph.product_id) AS cnt
            FROM product_hashtag ph
            JOIN product p ON p.id = ph.product_id
            WHERE ph.created_at >= #{sqlStart}
              AND ph.created_at <  #{sqlEnd}
              AND p.status      =  #{activeStatus}
              AND p.deleted_at  IS NULL
              AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
            GROUP BY ph.hashtag_id
            ORDER BY cnt DESC, ph.hashtag_id ASC
            LIMIT #{limit}
        ),
        display_ranking AS (
            SELECT ph.hashtag_id,
                   ph.display_name,
                   COUNT(*)           AS dn_count,
                   MAX(ph.created_at) AS dn_latest
            FROM product_hashtag ph
            JOIN product p ON p.id = ph.product_id
            JOIN counts c  ON c.hashtag_id = ph.hashtag_id
            WHERE ph.created_at >= #{sqlStart}
              AND ph.created_at <  #{sqlEnd}
              AND p.status      =  #{activeStatus}
              AND p.deleted_at  IS NULL
              AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
            GROUP BY ph.hashtag_id, ph.display_name
        ),
        top_display AS (
            SELECT DISTINCT ON (hashtag_id) hashtag_id, display_name
            FROM display_ranking
            ORDER BY hashtag_id, dn_count DESC, dn_latest DESC
        )
        SELECT td.display_name AS hashtag,
               c.cnt::text     AS count
        FROM counts c
        JOIN top_display td USING (hashtag_id)
        ORDER BY c.cnt DESC, c.hashtag_id ASC
        """)
    List<PopularHashtagRow> selectPopularInRange(
            @Param("sqlStart") LocalDateTime sqlStart,
            @Param("sqlEnd") LocalDateTime sqlEnd,
            @Param("activeStatus") String activeStatus,
            @Param("limit") int limit);

    class PopularHashtagRow {
        private String hashtag;
        private String count;

        public String getHashtag() { return hashtag; }
        public void setHashtag(String hashtag) { this.hashtag = hashtag; }
        public String getCount() { return count; }
        public void setCount(String count) { this.count = count; }
    }
}
