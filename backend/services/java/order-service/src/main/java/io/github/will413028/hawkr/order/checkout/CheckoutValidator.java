package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.ShippingTemperature;
import org.springframework.stereotype.Component;

import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;

@Component
public class CheckoutValidator {

    public ValidationResult validate(List<ResolvedItem> items) {
        List<ValidationError> errors = new ArrayList<>();
        if (items == null || items.isEmpty()) {
            errors.add(new ValidationError("EMPTY_ITEMS", "結帳商品不可為空"));
            return new ValidationResult(false, Set.of(), errors);
        }
        long firstSeller = items.get(0).storeId();
        if (items.stream().anyMatch(i -> i.storeId() != firstSeller)) {
            errors.add(new ValidationError("DIFFERENT_SELLER", "結帳商品必須來自同一賣家"));
            return new ValidationResult(false, Set.of(), errors);
        }
        Set<String> tempIntersection = null;
        for (ResolvedItem item : items) {
            Set<String> itemTemps = item.shippingOptions().stream()
                    .map(SkuShippingOption::temperatureCode)
                    .collect(Collectors.toSet());
            if (tempIntersection == null) {
                tempIntersection = new HashSet<>(itemTemps);
            } else {
                tempIntersection.retainAll(itemTemps);
            }
        }
        if (tempIntersection == null || tempIntersection.isEmpty()) {
            errors.add(new ValidationError("TEMP_ZONE_INCOMPATIBLE", "商品的配送溫層不相容，無法合併配送"));
            return new ValidationResult(false, Set.of(), errors);
        }
        return new ValidationResult(true, tempIntersection, List.of());
    }

    public record ResolvedItem(
            UUID skuId,
            String skuName,
            int quantity,
            long unitPrice,
            long listPrice,
            long stockQty,
            long storeId,
            UUID productId,
            String productName,
            List<SkuShippingOption> shippingOptions,
            String imageObjectKey,
            boolean isActive
    ) {
        public String inferredTemperature() {
            boolean hasAmbient = shippingOptions.stream()
                    .anyMatch(o -> ShippingTemperature.AMBIENT.value().equals(o.temperatureCode()));
            if (hasAmbient) return ShippingTemperature.AMBIENT.value();
            boolean hasChilled = shippingOptions.stream()
                    .anyMatch(o -> ShippingTemperature.CHILLED.value().equals(o.temperatureCode()));
            if (hasChilled) return ShippingTemperature.CHILLED.value();
            return ShippingTemperature.FROZEN.value();
        }
    }

    public record SkuShippingOption(String temperatureCode) {}

    public record ValidationResult(boolean valid, Set<String> deliveryTempIntersection, List<ValidationError> errors) {}

    public record ValidationError(String errorCode, String errorMessage) {}

    public record UnavailableItemInfo(String skuId, String skuName, String reason, String requestedQty, String availableQty) {}

    public record ResolveResult(List<ResolvedItem> resolved, List<UnavailableItemInfo> unavailable) {}
}
