package io.github.will413028.hawkr.order.grpc.client;

import java.util.List;

public record SellerCaseClassification(
        long activeCaseCount,
        List<String> activeOrderNos,
        List<String> completedOverrideOrderNos) {
}
