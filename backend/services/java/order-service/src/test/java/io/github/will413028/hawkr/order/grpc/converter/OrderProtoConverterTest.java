package io.github.will413028.hawkr.order.grpc.converter;

import io.github.will413028.hawkr.order.entity.OrderEntity;
import io.github.will413028.hawkr.order.TestIds;
import io.github.will413028.hawkr.order.entity.OrderItemEntity;
import io.github.will413028.hawkr.order.grpc.OrderAfterSalesView;
import io.github.will413028.hawkr.order.grpc.OrderDetailView;
import io.github.will413028.hawkr.order.grpc.OrderSummaryView;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import org.junit.jupiter.api.Test;

import java.time.LocalDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

class OrderProtoConverterTest {
    @Test
    void summaryAndDetailViewsCarrySellerStoreCode() {
        OrderEntity order = baseOrder();
        SellerMeta sellerMeta = SellerMeta.newBuilder()
                .setSellerName("Seller X")
                .setLogoKey("logo.jpg")
                .setStoreCode("2649605557")
                .build();

        OrderSummaryView summary = OrderProtoConverter.toSummaryView(
                order, List.of(), sellerMeta, null, "", false);
        assertThat(summary.getStoreCode()).isEqualTo("2649605557");

        OrderDetailView detail = OrderProtoConverter.toDetailView(
                order, List.of(), List.of(), sellerMeta, null, "", false);
        assertThat(detail.getStoreCode()).isEqualTo("2649605557");
    }

    @Test
    void viewsLeaveStoreCodeBlankWhenSellerLookupDegrades() {
        OrderEntity order = baseOrder();

        OrderSummaryView summary = OrderProtoConverter.toSummaryView(
                order, List.of(), null, null, "", false);
        assertThat(summary.getStoreCode()).isEmpty();
        assertThat(summary.getSellerName()).isEmpty();
    }

    @Test
    void nonCatalogLineWithNullSkuIdPassesAllReadPaths() {
        OrderEntity order = baseOrder();
        OrderItemEntity item = nonCatalogItem();

        OrderSummaryView summary = OrderProtoConverter.toSummaryView(
                order, List.of(item), null, null, "", false);
        assertThat(summary.getItems(0).getSkuId()).isEmpty();
        assertThat(summary.getItems(0).getSkuName()).isEqualTo("文旦柚 200 公斤");

        OrderDetailView detail = OrderProtoConverter.toDetailView(
                order, List.of(item), List.of(), null, null, "", false);
        assertThat(detail.getItems(0).getSkuId()).isEmpty();

        OrderAfterSalesView afterSales = OrderProtoConverter.toAfterSalesView(
                order, List.of(item), "");
        assertThat(afterSales.getItems(0).getSkuId()).isEmpty();
        assertThat(afterSales.getItems(0).getSkuName()).isEqualTo("文旦柚 200 公斤");
    }

    @Test
    void catalogLineStillCarriesSkuId() {
        OrderEntity order = baseOrder();
        OrderItemEntity item = nonCatalogItem();
        item.setSkuId(TestIds.id(5150L));

        OrderSummaryView summary = OrderProtoConverter.toSummaryView(
                order, List.of(item), null, null, "", false);
        assertThat(summary.getItems(0).getSkuId()).isEqualTo(TestIds.id(5150L).toString());
    }

    private static OrderItemEntity nonCatalogItem() {
        OrderItemEntity item = new OrderItemEntity();
        item.setId(7001L);
        item.setOrderNo("O_TEST_001");
        item.setSkuId(null);
        item.setSkuName("文旦柚 200 公斤");
        item.setProductName("文旦柚");
        item.setQuantity(1);
        item.setUnitPrice(30000L);
        item.setListPrice(30000L);
        item.setShareDiscount(0L);
        item.setActualPayAmount(30000L);
        item.setRefundStatus("0");
        item.setImageObjectKey("");
        return item;
    }

    private static OrderEntity baseOrder() {
        OrderEntity order = new OrderEntity();
        order.setOrderNo("O_TEST_001");
        order.setCreatedAt(LocalDateTime.of(2026, 5, 3, 1, 2, 3));
        order.setUpdatedAt(LocalDateTime.of(2026, 5, 3, 1, 2, 3));
        order.setStatus("10");
        order.setTotalActualAmount(100L);
        order.setStoreId(1001L);
        order.setBuyerId(2001L);
        order.setShippingMethod("3002");
        order.setDeliveryTemp("3201");
        return order;
    }
}
