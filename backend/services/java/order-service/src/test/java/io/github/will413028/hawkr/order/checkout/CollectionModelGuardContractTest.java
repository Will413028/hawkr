package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.CollectionModel;
import io.github.will413028.hawkr.common.utils.code.CommerceModel;
import io.github.will413028.hawkr.common.utils.code.FulfillmentMode;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.InvoiceModel;
import io.github.will413028.hawkr.common.utils.code.ShippingMethod;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

@DisplayName("收款模式守門的政策契約")
class CollectionModelGuardContractTest {
    private static void invokeGuard(OrderPolicySnapshot policy) throws Exception {
        CheckoutService service = newServiceWithoutDependencies();

        Method m;
        try {
            m = CheckoutService.class.getDeclaredMethod(
                    "requireSupportedCollectionModel", OrderPolicySnapshot.class);
        } catch (NoSuchMethodException e) {
            throw new AssertionError(
                    "找不到 requireSupportedCollectionModel(OrderPolicySnapshot)——"
                            + "它被改名、改簽章或搬走了？本測試對『目標不存在』一律 FAIL，"
                            + "因為 skip 會讓收款模式的守護在目標消失的那一刻靜默失效", e);
        }
        m.setAccessible(true);
        try {
            m.invoke(service, policy);
        } catch (InvocationTargetException e) {
            if (e.getCause() instanceof RuntimeException re) {
                throw re;
            }
            throw e;
        }
    }

    private static CheckoutService newServiceWithoutDependencies() throws Exception {
        var ctor = CheckoutService.class.getDeclaredConstructors()[0];
        ctor.setAccessible(true);
        Object[] args = new Object[ctor.getParameterCount()];
        return (CheckoutService) ctor.newInstance(args);
    }

    private static OrderPolicySnapshot policyWith(String collectionModel) {
        return new OrderPolicySnapshot(
                CommerceModel.SELLER_DIRECT.value(), collectionModel,
                FulfillmentMode.SELLER_MANAGED.value(), InvoiceModel.SELLER_TO_BUYER.value(),
                OrderPolicyResolver.POLICY_VERSION);
    }

    @Nested
    @DisplayName("collection_model → 是否放行")
    class CollectionModelGuard {
        @Test
        @DisplayName("賣家收款 → 放行（可否接單由 can_accept_orders 擋）")
        void sellerMerchantPasses() {
            assertThatCode(() -> invokeGuard(policyWith(CollectionModel.SELLER_MERCHANT.value())))
                    .doesNotThrowAnyException();
        }

        @Test
        @DisplayName("平台代收沒有收款路徑 → 結帳當下 fail-closed")
        void platformCollectionFailsClosed() {
            assertThatThrownBy(() -> invokeGuard(policyWith(CollectionModel.PLATFORM_AGENT_MERCHANT.value())))
                    .isInstanceOf(OrderBusinessException.class)
                    .satisfies(e -> assertThat(((OrderBusinessException) e).code())
                            .as("必須回 PLATFORM_COLLECTION_NOT_CONFIGURED，而不是通用參數錯誤——"
                                    + "維運看到的碼決定他去查哪裡")
                            .isEqualTo(GrpcResponseCode.PLATFORM_COLLECTION_NOT_CONFIGURED.code()));
        }

        @Test
        @DisplayName("未知／未啟用／空白的 collection_model 一律 fail-closed")
        void unknownCollectionModelFailsClosed() {
            String[] denied = {
                    CollectionModel.PROVIDER_COLLECTED.value(),
                    CollectionModel.EXTERNAL_PREPAID.value(),
                    "",
                    "  ",
                    "SOMETHING_NEW",
            };
            for (String model : denied) {
                assertThatThrownBy(() -> invokeGuard(policyWith(model)))
                        .as("collection_model='" + model + "' 必須被擋下")
                        .isInstanceOf(OrderBusinessException.class)
                        .satisfies(e -> assertThat(((OrderBusinessException) e).code())
                                .isEqualTo(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN.code()));
            }
            assertThatThrownBy(() -> invokeGuard(policyWith(null)))
                    .as("collection_model=null 必須被擋下")
                    .isInstanceOf(OrderBusinessException.class)
                    .satisfies(e -> assertThat(((OrderBusinessException) e).code())
                            .isEqualTo(GrpcResponseCode.FULFILLMENT_COMMERCE_MODEL_UNKNOWN.code()));
        }

        @Test
        @DisplayName("守門方法的簽章不得吃 boolean")
        void guardDoesNotTakeBooleanFromRequest() {
            boolean found = false;
            for (Method m : CheckoutService.class.getDeclaredMethods()) {
                if (!m.getName().equals("requireSupportedCollectionModel")) {
                    continue;
                }
                found = true;
                for (Class<?> p : m.getParameterTypes()) {
                    assertThat(p)
                            .as("requireSupportedCollectionModel 出現 boolean 參數——收款主體又變成由呼叫端傳入的旗標了")
                            .isNotEqualTo(boolean.class)
                            .isNotEqualTo(Boolean.class);
                }
            }
            assertThat(found).as("找不到 requireSupportedCollectionModel").isTrue();
        }
    }

    @Nested
    @DisplayName("政策推導：結帳固定採賣家履約")
    class PolicyResolution {
        private final OrderPolicyResolver resolver = new OrderPolicyResolver();

        @Test
        @DisplayName("商流、收款、履約與開票政策固定為賣家直營")
        void resolvesSellerDirectPolicy() {
            OrderPolicySnapshot policy = resolver.resolve();

            assertThat(policy.commerceModel()).isEqualTo("SELLER_DIRECT");
            assertThat(policy.collectionModel()).isEqualTo("SELLER_MERCHANT");
            assertThat(policy.fulfillmentMode()).isEqualTo("SELLER_MANAGED");
            assertThat(policy.invoiceModel()).isEqualTo("SELLER_TO_BUYER");
        }

        @Test
        @DisplayName("推導結果滿足 DB 政策矩陣")
        void resolvedPolicySatisfiesDbMatrix() {
            OrderPolicySnapshot policy = resolver.resolve();
            boolean consignment = CommerceModel.PLATFORM_CONSIGNMENT.value().equals(policy.commerceModel());
            boolean platformCollected = CollectionModel.PLATFORM_AGENT_MERCHANT.value().equals(policy.collectionModel());
            assertThat(consignment).isEqualTo(platformCollected);

            boolean platformInvoice = InvoiceModel.PLATFORM_TO_BUYER.value().equals(policy.invoiceModel());
            assertThat(platformInvoice).isEqualTo(platformCollected);
        }

        @Test
        @DisplayName("結帳履約模式一律為賣家履約")
        void fulfillmentIsSellerManaged() {
            assertThat(resolver.resolve().fulfillmentMode())
                    .isEqualTo(FulfillmentMode.SELLER_MANAGED.value());
        }
    }

}
