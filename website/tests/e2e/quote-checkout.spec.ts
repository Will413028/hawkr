import { expect, test } from "@playwright/test";
import {
	fulfillConnect,
	mockBuyerAddresses,
	paymentMethod,
	seedStoredActiveRole,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { installStripeStub } from "./helpers/mock-stripe";

const ORDER_NO = "O-QUOTE-1";

function connectMethod(service: string, method: string): RegExp {
	return new RegExp(`/api/connect/hawkr\\.${service}/${method}(?:\\?|$)`);
}

test("accept and pay a quote with the locked quote lines and an address in its district", {
	tag: ["@ui"],
}, async ({ page }) => {
	await setupGatewayMocks(page, {
		session: "identity",
		identity: { accountId: "300", roles: ["buyer"] },
	});
	await seedStoredActiveRole(page, "buyer");
	await installStripeStub(page);
	await mockBuyerAddresses(page, [
		{
			id: "quote-address",
			receiverName: "測試收件人",
			receiverPhone: "0912345678",
			locality: "68000020",
			addressLine: "中正路 1 號",
			defaultAddress: true,
		},
	]);
	await page.route(
		connectMethod(
			"procurement\\.v1alpha1\\.BuyerProcurementAppService",
			"PreviewQuoteCheckout",
		),
		(route) =>
			fulfillConnect(route, {
				store: { id: "1", name: "帆布工坊" },
				item: "帆布袋",
				spec: "米白 40×35cm",
				quantity: 50,
				goodsAmount: { currencyCode: "TWD", units: "9000" },
				shippingAmount: { currencyCode: "TWD", units: "200" },
				taxAmount: { currencyCode: "TWD", units: "460" },
				totalAmount: { currencyCode: "TWD", units: "9660" },
				handlingDays: 5,
				validUntilTime: "2099-01-01T00:00:00Z",
				deliveryArea: {
					regionCode: "TW",
					administrativeArea: "68000",
					locality: "68000020",
				},
				acceptability: "QUOTE_ACCEPTABILITY_ACCEPTABLE",
				paymentPublishableKey: "pk_test_e2e",
				sellerFacingPayloadHash: "hash-1",
				sellerResponseVersion: "3",
			}),
	);
	const accepted: Record<string, unknown>[] = [];
	await page.route(
		connectMethod(
			"procurement\\.v1alpha1\\.BuyerProcurementAppService",
			"AcceptSellerQuote",
		),
		(route) => {
			accepted.push(route.request().postDataJSON());
			return fulfillConnect(route, {
				orderNo: ORDER_NO,
				paymentDeadline: "2099-01-01T00:00:00Z",
			});
		},
	);
	const succeeded = {
		payment: {
			orderNos: [ORDER_NO],
			status: "PAYMENT_STATUS_SUCCEEDED",
			amount: { currencyCode: "TWD", units: "9660" },
		},
	};
	for (const method of ["CreatePayment", "GetPayment"] as const) {
		await page.route(paymentMethod(method), (route) =>
			fulfillConnect(route, succeeded),
		);
	}
	await page.route(
		connectMethod("ordering\\.v1alpha1\\.OrderingAppService", "GetOrder"),
		(route) =>
			fulfillConnect(route, {
				order: {
					orderNo: ORDER_NO,
					status: "ORDER_STATUS_PAID",
					amounts: { payableAmount: { currencyCode: "TWD", units: "9660" } },
				},
			}),
	);

	await page.goto("/checkout?request_id=r1&seller_response_id=s1&version=3");
	await expect(page.getByText("帆布袋")).toBeVisible();
	await page.getByRole("button", { name: "確認下單並付款" }).click();

	await expect(page).toHaveURL(/\/checkout\/success\?order=O-QUOTE-1/);
	expect(accepted).toHaveLength(1);
	expect(accepted[0]).toMatchObject({
		requestId: "r1",
		sellerResponseId: "s1",
		expectedSellerFacingHash: "hash-1",
		destination: { locality: "68000020" },
	});
});
