package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.InvoiceCarrierType;
import io.github.will413028.hawkr.order.grpc.CheckoutInvoiceRequest;
import io.github.will413028.hawkr.invoice.grpc.InvoiceInputSpec;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.lang.reflect.Method;

import static org.assertj.core.api.Assertions.assertThat;

class CheckoutServiceInvoiceInputSpecTest {
    private static InvoiceInputSpec map(CheckoutInvoiceRequest in) throws Exception {
        Method m = CheckoutService.class.getDeclaredMethod("toInvoiceInputSpec", CheckoutInvoiceRequest.class);
        m.setAccessible(true);
        return (InvoiceInputSpec) m.invoke(null, in);
    }

    @Test
    @DisplayName("打統編必須明說 carrierType=TAX_ID，否則 invoice-service 回 9305")
    void taxIdSetsCarrierType() throws Exception {
        InvoiceInputSpec spec = map(CheckoutInvoiceRequest.newBuilder()
                .setBuyerTaxId("77777177")
                .setBuyerTitle("範例測試股份有限公司")
                .build());

        assertThat(spec.getCarrierType()).isEqualTo(InvoiceCarrierType.TAX_ID.value());
        assertThat(spec.getBuyerTaxId()).isEqualTo("77777177");
        assertThat(spec.getBuyerName()).isEqualTo("範例測試股份有限公司");
        assertThat(spec.getValue()).isEmpty();
    }

    @Test
    @DisplayName("捐贈碼走 DONATION ＋ value，統編那一格不動")
    void donationSetsCarrierTypeAndValue() throws Exception {
        InvoiceInputSpec spec = map(CheckoutInvoiceRequest.newBuilder()
                .setDonationCode("25885")
                .build());

        assertThat(spec.getCarrierType()).isEqualTo(InvoiceCarrierType.DONATION.value());
        assertThat(spec.getValue()).isEqualTo("25885");
        assertThat(spec.getBuyerTaxId()).isEmpty();
    }

    @Test
    @DisplayName("捐贈碼優先：兩者都帶時不設成 TAX_ID——三選一違規交給 A15 回 9306，不在 mapper 猜")
    void donationWinsWhenBothPresent() throws Exception {
        InvoiceInputSpec spec = map(CheckoutInvoiceRequest.newBuilder()
                .setDonationCode("25885")
                .setBuyerTaxId("77777177")
                .build());

        assertThat(spec.getCarrierType()).isEqualTo(InvoiceCarrierType.DONATION.value());
    }

    @Test
    @DisplayName("只給 profileId 時不設 carrierType——那條路走 identityFromPreference，不走手動輸入")
    void profileIdLeavesCarrierTypeEmpty() throws Exception {
        InvoiceInputSpec spec = map(CheckoutInvoiceRequest.newBuilder()
                .setProfileId("7499933495532191744")
                .build());

        assertThat(spec.getCarrierType()).isEmpty();
        assertThat(spec.getProfileId()).isEqualTo("7499933495532191744");
    }

    @Test
    @DisplayName("整包空的 invoice 不設 carrierType——那是 USE_BUYER_DEFAULT，已上架 App 的常態")
    void emptyRequestLeavesCarrierTypeEmpty() throws Exception {
        InvoiceInputSpec spec = map(CheckoutInvoiceRequest.newBuilder().build());

        assertThat(spec.getCarrierType()).isEmpty();
        assertThat(spec.getValue()).isEmpty();
    }
}
