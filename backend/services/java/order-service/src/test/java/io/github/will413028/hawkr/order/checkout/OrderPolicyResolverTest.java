package io.github.will413028.hawkr.order.checkout;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

class OrderPolicyResolverTest {

    @Test
    void resolvesSellerManagedPolicySnapshot() {
        OrderPolicySnapshot snapshot = new OrderPolicyResolver().resolve();

        assertThat(snapshot.commerceModel()).isEqualTo("SELLER_DIRECT");
        assertThat(snapshot.collectionModel()).isEqualTo("SELLER_MERCHANT");
        assertThat(snapshot.fulfillmentMode()).isEqualTo("SELLER_MANAGED");
        assertThat(snapshot.invoiceModel()).isEqualTo("SELLER_TO_BUYER");
        assertThat(snapshot.policyVersion()).isEqualTo("v1-foundation");
    }
}
