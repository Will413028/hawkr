package io.github.will413028.hawkr.order.exception;

import io.github.will413028.hawkr.order.checkout.CheckoutValidator.UnavailableItemInfo;

import java.util.List;

public class UnavailableItemsException extends RuntimeException {
    private final List<UnavailableItemInfo> items;

    public UnavailableItemsException(List<UnavailableItemInfo> items) {
        super(buildMessage(items));
        this.items = items != null ? items : List.of();
    }

    public List<UnavailableItemInfo> getItems() {
        return items;
    }

    private static String buildMessage(List<UnavailableItemInfo> items) {
        if (items == null || items.isEmpty()) {
            return "商品不可購買";
        }
        StringBuilder sb = new StringBuilder("商品不可購買：");
        for (int i = 0; i < items.size(); i++) {
            if (i > 0) sb.append("、");
            UnavailableItemInfo u = items.get(i);
            sb.append(u.skuName() != null && !u.skuName().isEmpty() ? u.skuName() : "SKU " + u.skuId())
                    .append("（").append(u.reason()).append("）");
        }
        return sb.toString();
    }
}
