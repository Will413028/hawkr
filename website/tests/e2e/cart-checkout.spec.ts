import { expect, test } from "@playwright/test";
import {
	fulfillConnect,
	mockBuyerAddresses,
	paymentMethod,
	seedStoredActiveRole,
	setupGatewayMocks,
} from "./helpers/mock-gateway";
import { installStripeStub } from "./helpers/mock-stripe";

const ORDER_NO = "O-CART-1";

const money = (units: string) => ({ currencyCode: "TWD", units });

function orderingMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.ordering\\.v1alpha1\\.OrderingAppService/${method}(?:\\?|$)`,
	);
}

test("cart checkout previews, confirms and lands on the payment page", {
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
			id: "checkout-address",
			receiverName: "測試收件人",
			receiverPhone: "0912345678",
			locality: "63000050",
			addressLine: "測試路 1 號",
			defaultAddress: true,
		},
	]);
	await page.route(
		"**/api/connect/hawkr.cart.v1alpha1.CartAppService/**",
		(route) =>
			fulfillConnect(route, {
				cart: {
					groups: [
						{
							store: {
								id: "901",
								storeCode: "901",
								name: "鮮果測試農場",
								status: "STORE_CARD_STATUS_OPEN",
							},
							lines: [
								{
									skuId: "sku-pear",
									productId: "product-pear",
									title: "珍珠芭樂",
									price: money("120"),
									quantity: 2,
									availableQuantity: 5,
									maxQuantity: 5,
								},
							],
							selectedSubtotal: money("240"),
						},
					],
					totalQuantity: 2,
				},
			}),
	);
	await page.route(orderingMethod("PreviewCheckout"), (route) =>
		fulfillConnect(route, {
			stores: [
				{
					store: { id: "901", name: "鮮果測試農場" },
					items: [
						{
							skuId: "sku-pear",
							productId: "product-pear",
							productTitle: "珍珠芭樂",
							quantity: 2,
							unitPrice: money("120"),
							lineTotal: money("240"),
						},
					],
					selectedShippingOptionHandle: "std",
					shippingFee: money("60"),
					payableAmount: money("300"),
					handlingDays: 2,
				},
			],
			itemsSubtotal: money("240"),
			shippingFeeTotal: money("60"),
			discountTotal: money("0"),
			payableTotal: money("300"),
			paymentPublishableKey: "pk_test_e2e",
		}),
	);
	const confirmed: Record<string, unknown>[] = [];
	await page.route(orderingMethod("ConfirmCheckout"), (route) => {
		confirmed.push(route.request().postDataJSON());
		return fulfillConnect(route, {
			orders: [{ orderNo: ORDER_NO, payableAmount: money("300") }],
			payableTotal: money("300"),
		});
	});
	await page.route(orderingMethod("GetOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				orderNo: ORDER_NO,
				status: "ORDER_STATUS_PENDING_PAYMENT",
				timeline: { paymentDueAt: "2099-01-01T00:00:00Z" },
			},
		}),
	);
	const anomaly = {
		payment: {
			orderNos: [ORDER_NO],
			status: "PAYMENT_STATUS_ANOMALY",
			amount: money("300"),
		},
	};
	for (const method of ["CreatePayment", "GetPayment"] as const) {
		await page.route(paymentMethod(method), (route) =>
			fulfillConnect(route, anomaly),
		);
	}

	await page.goto("/cart");
	await expect(page.locator(".cart-page__checkout")).toHaveAttribute(
		"aria-disabled",
		"false",
	);
	await page.locator(".cart-page__checkout").click();
	await expect(page).toHaveURL(/\/checkout$/);
	await page.getByLabel("給賣家的備註").fill("請放管理室");
	await page.getByRole("button", { name: "確認下單並付款" }).click();

	await expect(page).toHaveURL(/\/orders\/O-CART-1$/);
	await expect(page.getByText("這筆付款需要人工處理")).toBeVisible();
	expect(confirmed).toHaveLength(1);
	expect(confirmed[0]).toMatchObject({
		receiverName: "測試收件人",
		storeSelections: [{ storeId: "901", buyerNote: "請放管理室" }],
	});
});
