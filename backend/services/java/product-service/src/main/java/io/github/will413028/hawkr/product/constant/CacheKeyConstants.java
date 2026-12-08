package io.github.will413028.hawkr.product.constant;

public final class CacheKeyConstants {
    private CacheKeyConstants() {}

    public static final String PRODUCT_DETAIL_PREFIX = "prod:detail:";

    public static final String PRODUCT_LIST_PREFIX = "prod:list:";

    public static final String CATEGORY_ALL = "cat:all";

    public static String detailKey(String productId) {
        return PRODUCT_DETAIL_PREFIX + productId;
    }

    public static String listKeyPattern(Long storeId) {
        if (storeId != null) {
            return PRODUCT_LIST_PREFIX + storeId + ":*";
        }
        return PRODUCT_LIST_PREFIX + "*";
    }

    public static String productListKey(Long storeId, String queryHash) {
        long storeIdValue = storeId != null ? storeId : 0L;
        return String.format("%s%d:%s", PRODUCT_LIST_PREFIX, storeIdValue, queryHash);
    }

    public static String productOriginsSummaryKey(Long categoryId, int limit) {
        return String.format("prod:origins:summary:%s:%d",
                categoryId != null ? categoryId : "all", limit);
    }

    public static String productListPattern(Long storeId) {
        return listKeyPattern(storeId);
    }
}
