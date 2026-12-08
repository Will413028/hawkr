package io.github.will413028.hawkr.product.domain;

import io.github.will413028.hawkr.seller.grpc.PublicCityStores;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

public final class ProductSellerCitySummaryPolicy {
    private static final int PREVIEW_LIMIT = 6;

    private ProductSellerCitySummaryPolicy() {}

    public record Summary(
            String cityCode,
            String cityName,
            long productCount,
            long sellerCount,
            List<String> previewStoreIds) {}

    public static List<Summary> aggregate(
            List<PublicCityStores> cities, Map<Long, Long> publicProductCountsByStore) {
        List<Summary> result = new ArrayList<>(cities.size());
        for (PublicCityStores city : cities) {
            long productCount = 0;
            List<String> storesWithProducts = new ArrayList<>();
            for (String rawStoreId : city.getStoreIdsList()) {
                long count;
                try {
                    count = publicProductCountsByStore.getOrDefault(Long.parseLong(rawStoreId), 0L);
                } catch (NumberFormatException e) {
                    throw new IllegalArgumentException(
                            "seller-service returned non-numeric store_id: " + rawStoreId, e);
                }
                if (count <= 0) {
                    continue;
                }
                productCount += count;
                storesWithProducts.add(rawStoreId);
            }
            List<String> preview = List.copyOf(
                    storesWithProducts.subList(0, Math.min(PREVIEW_LIMIT, storesWithProducts.size())));
            result.add(new Summary(
                    city.getCityCode(), city.getCityName(), productCount,
                    storesWithProducts.size(), preview));
        }
        return result;
    }
}
