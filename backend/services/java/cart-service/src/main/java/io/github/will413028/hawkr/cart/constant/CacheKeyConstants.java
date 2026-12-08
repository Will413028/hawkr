package io.github.will413028.hawkr.cart.constant;

public final class CacheKeyConstants {
    public static final String CART_BUYER_PREFIX = "cart:b:";

    public static final String CART_GUEST_PREFIX = "cart:g:";

    public static final String SELLER_META_PREFIX = "seller:meta:";

    public static final String MERGE_LOCK_PREFIX = "merge_lock:";

    public static final long CART_TTL_SECONDS = 7L * 24 * 60 * 60;

    public static final long SELLER_META_TTL_SECONDS = 24L * 60 * 60;

    public static final long MERGE_LOCK_TTL_SECONDS = 10L;

    private CacheKeyConstants() {}

    public static String cartKey(Long buyerId, String guestId) {
        if (buyerId != null) {
            return CART_BUYER_PREFIX + buyerId;
        }
        return CART_GUEST_PREFIX + guestId;
    }

    public static String sellerMetaKey(Long storeId) {
        return SELLER_META_PREFIX + storeId;
    }

    public static String mergeLockKey(String guestId, Long buyerId) {
        return MERGE_LOCK_PREFIX + guestId + ":" + buyerId;
    }
}
