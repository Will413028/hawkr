package io.github.will413028.hawkr.product.repository;

import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.util.Collection;
import java.util.List;

@Mapper
public interface StoreExposureRepository {
    @Insert("""
        INSERT INTO store_exposure (store_id, exposable, version, updated_at)
        VALUES (#{storeId}, #{exposable}, #{version}, now())
        ON CONFLICT (store_id) DO UPDATE
        SET exposable = EXCLUDED.exposable,
            version = EXCLUDED.version,
            updated_at = EXCLUDED.updated_at
        WHERE store_exposure.version < EXCLUDED.version
        """)
    int upsertIfNewer(
            @Param("storeId") long storeId,
            @Param("exposable") boolean exposable,
            @Param("version") long version);

    @Select("SELECT version FROM store_exposure WHERE store_id = #{storeId}")
    Long findVersion(@Param("storeId") long storeId);

    @Select("""
        SELECT COALESCE((SELECT exposable FROM store_exposure WHERE store_id = #{storeId}), false)
        """)
    boolean isExposable(@Param("storeId") Long storeId);

    @Select("""
        <script>
        SELECT store_id FROM store_exposure
        WHERE exposable
          AND store_id IN
        <foreach collection="storeIds" item="sid" open="(" separator="," close=")">#{sid}</foreach>
        </script>
        """)
    List<Long> findExposableStoreIds(@Param("storeIds") Collection<Long> storeIds);
}
