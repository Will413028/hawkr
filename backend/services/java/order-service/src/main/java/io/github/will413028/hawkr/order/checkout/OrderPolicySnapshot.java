package io.github.will413028.hawkr.order.checkout;

public record OrderPolicySnapshot(
        String commerceModel,
        String collectionModel,
        String fulfillmentMode,
        String invoiceModel,
        String policyVersion
) {
}
