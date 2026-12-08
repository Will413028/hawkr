package io.github.will413028.hawkr.common.utils.code.helper;

import io.github.will413028.hawkr.common.utils.code.CartItemUnavailableReason;

public final class ProductPurchasabilityRules {
    private ProductPurchasabilityRules() {
    }

    public record Purchasability(boolean purchasable, String reason) {
        public static final Purchasability OK = new Purchasability(true, "");

        public static Purchasability of(CartItemUnavailableReason r) {
            return new Purchasability(false, r.value());
        }
    }

    public static Purchasability evaluate(boolean isActive, long stockQty, long requestedQty) {
        if (!isActive) {
            return Purchasability.of(CartItemUnavailableReason.DELISTED);
        }
        if (stockQty <= 0) {
            return Purchasability.of(CartItemUnavailableReason.OUT_OF_STOCK);
        }
        if (stockQty < requestedQty) {
            return Purchasability.of(CartItemUnavailableReason.INSUFFICIENT_STOCK);
        }
        return Purchasability.OK;
    }

    public static Purchasability lookupFailed() {
        return Purchasability.of(CartItemUnavailableReason.LOOKUP_FAILED);
    }
}
