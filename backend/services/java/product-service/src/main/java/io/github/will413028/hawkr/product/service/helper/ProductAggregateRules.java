package io.github.will413028.hawkr.product.service.helper;

import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity.ShippingMethodItem;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public final class ProductAggregateRules {
    private ProductAggregateRules() {}

    public static long aggregateStock(List<ProductSkuEntity> skus) {
        if (skus == null || skus.isEmpty()) {
            return 0L;
        }
        long total = 0L;
        for (ProductSkuEntity sku : skus) {
            if (sku == null || sku.getStockQty() == null) continue;
            total += sku.getStockQty();
        }
        return total;
    }

    public static List<ShippingMethodItem> mergeShippingMethods(List<ProductSkuEntity> skus) {
        if (skus == null || skus.isEmpty()) {
            return new ArrayList<>();
        }
        List<ProductSkuEntity> sorted = new ArrayList<>(skus);
        sorted.sort(Comparator.comparing(
            ProductSkuEntity::getId,
            Comparator.nullsLast(Comparator.naturalOrder())
        ));

        Map<String, ShippingMethodItem> merged = new LinkedHashMap<>();
        for (ProductSkuEntity sku : sorted) {
            if (sku == null || sku.getShippingMethod() == null) continue;
            for (ShippingMethodItem m : sku.getShippingMethod()) {
                if (m == null || isBlank(m.getType()) || isBlank(m.getTemperature())) continue;
                String key = m.getType() + "|" + m.getTemperature();
                ShippingMethodItem existing = merged.get(key);
                if (existing == null) {
                    merged.put(key, copy(m));
                } else {
                    mergeFreeThreshold(existing, m);
                }
            }
        }

        List<ShippingMethodItem> result = new ArrayList<>(merged.values());
        result.sort(Comparator
            .comparing(ShippingMethodItem::getType, Comparator.nullsLast(Comparator.naturalOrder()))
            .thenComparing(ShippingMethodItem::getTemperature, Comparator.nullsLast(Comparator.naturalOrder())));
        return result;
    }

    private static void mergeFreeThreshold(ShippingMethodItem existing, ShippingMethodItem incoming) {
        Long curr = parseThreshold(existing.getFreeThreshold());
        Long inc  = parseThreshold(incoming.getFreeThreshold());
        if (inc == null) return;
        if (curr == null || inc < curr) {
            existing.setFreeThreshold(incoming.getFreeThreshold());
        }
    }

    private static Long parseThreshold(String s) {
        if (isBlank(s)) return null;
        try {
            long v = Long.parseLong(s);
            return v > 0 ? v : null;
        } catch (NumberFormatException ignored) {
            return null;
        }
    }

    private static ShippingMethodItem copy(ShippingMethodItem src) {
        ShippingMethodItem c = new ShippingMethodItem();
        c.setType(src.getType());
        c.setTemperature(src.getTemperature());
        c.setFreeThreshold(src.getFreeThreshold());
        c.setFeePayer(src.getFeePayer());
        return c;
    }

    private static boolean isBlank(String s) {
        return s == null || s.isEmpty();
    }
}
