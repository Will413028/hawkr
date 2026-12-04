package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.CollectionModel;
import io.github.will413028.hawkr.common.utils.code.CommerceModel;
import io.github.will413028.hawkr.common.utils.code.FulfillmentMode;
import io.github.will413028.hawkr.common.utils.code.InvoiceModel;
import org.springframework.stereotype.Component;

@Component
public class OrderPolicyResolver {

    public static final String POLICY_VERSION = "v1-foundation";

    public OrderPolicySnapshot resolve() {
        return new OrderPolicySnapshot(
                CommerceModel.SELLER_DIRECT.value(),
                CollectionModel.SELLER_MERCHANT.value(),
                FulfillmentMode.SELLER_MANAGED.value(),
                InvoiceModel.SELLER_TO_BUYER.value(),
                POLICY_VERSION);
    }
}
