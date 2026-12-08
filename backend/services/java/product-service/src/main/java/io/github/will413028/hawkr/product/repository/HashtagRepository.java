package io.github.will413028.hawkr.product.repository;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import io.github.will413028.hawkr.product.entity.HashtagEntity;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Update;

import java.util.List;

@Mapper
public interface HashtagRepository extends BaseMapper<HashtagEntity> {
    @Select("""
        INSERT INTO hashtag(id, name, created_at, updated_at)
        VALUES (#{id}, #{name}, NOW(), NOW())
        ON CONFLICT (name) DO UPDATE SET updated_at = NOW()
        RETURNING id
        """)
    Long upsertByName(@Param("id") Long id, @Param("name") String name);

    @Select("""
        <script>
        SELECT * FROM hashtag WHERE name IN
        <foreach collection="names" item="n" open="(" separator="," close=")">#{n}</foreach>
        </script>
        """)
List<HashtagEntity> findByNames(@Param("names") List<String> names);

    @Select("""
        <script>
        SELECT h.id, h.name, c.product_count
        FROM hashtag h
        CROSS JOIN LATERAL (
            SELECT COUNT(*)::int AS product_count
            FROM product_hashtag ph
            JOIN product p ON p.id = ph.product_id
            WHERE ph.hashtag_id = h.id
              AND p.status = '4004'
              AND p.deleted_at IS NULL
              AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
        ) c
        WHERE h.id IN
        <foreach collection="ids" item="i" open="(" separator="," close=")">#{i}</foreach>
        </script>
        """)
    List<HashtagWithCount> findWithPublicCountByIds(@Param("ids") List<Long> ids);

    class HashtagWithCount {
        private Long id;
        private String name;
        private Integer productCount;

        public Long getId() { return id; }
        public void setId(Long id) { this.id = id; }
        public String getName() { return name; }
        public void setName(String name) { this.name = name; }
        public Integer getProductCount() { return productCount; }
        public void setProductCount(Integer productCount) { this.productCount = productCount; }
    }

    @Select("""
        SELECT h.name, c.product_count
        FROM hashtag h
        JOIN LATERAL (
            SELECT COUNT(*)::int AS product_count
            FROM product_hashtag ph
            JOIN product p ON p.id = ph.product_id
            WHERE ph.hashtag_id = h.id
              AND p.status = '4004'
              AND p.deleted_at IS NULL
              AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
        ) c ON c.product_count > 0
        WHERE h.name LIKE CONCAT(#{prefix}, '%')
        ORDER BY c.product_count DESC, h.name ASC
        LIMIT #{limit}
        """)
    List<HashtagSuggestion> searchByPrefix(@Param("prefix") String prefix, @Param("limit") int limit);

    @Select("""
        SELECT h.name, c.product_count
        FROM hashtag h
        JOIN LATERAL (
            SELECT COUNT(*)::int AS product_count
            FROM product_hashtag ph
            JOIN product p ON p.id = ph.product_id
            WHERE ph.hashtag_id = h.id
              AND p.status = '4004'
              AND p.deleted_at IS NULL
              AND EXISTS (SELECT 1 FROM store_exposure se WHERE se.store_id = p.store_id AND se.exposable)
        ) c ON c.product_count > 0
        WHERE h.name ILIKE CONCAT('%', #{prefix}, '%')
        ORDER BY similarity(h.name, #{prefix}) DESC, c.product_count DESC, h.name ASC
        LIMIT #{limit}
        """)
    List<HashtagSuggestion> searchByContain(@Param("prefix") String prefix, @Param("limit") int limit);

    class HashtagSuggestion {
        private String name;
        private Integer productCount;

        public String getName() { return name; }
        public void setName(String name) { this.name = name; }
        public Integer getProductCount() { return productCount; }
        public void setProductCount(Integer productCount) { this.productCount = productCount; }
    }
}
