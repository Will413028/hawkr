import { describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ authedFetch: vi.fn() }));

vi.mock("../api/client", () => ({ authedFetch: mocks.authedFetch }));

import { previewCheckout } from "./repo";

describe("previewCheckout", () => {
	it("preserves the selected coupon campaign id", async () => {
		mocks.authedFetch.mockResolvedValue({
			code: 0,
			data: { checkoutId: "checkout-1" },
		});

		await previewCheckout({
			items: [{ skuId: "sku-1", productId: "product-1", quantity: 1 }],
			shippingMethod: "3001",
			deliveryTemp: "3202",
			couponTemplateId: "campaign-1",
		});

		expect(mocks.authedFetch).toHaveBeenCalledWith(
			"/app/checkout/preview",
			expect.objectContaining({
				json: expect.objectContaining({ couponTemplateId: "campaign-1" }),
			}),
		);
	});
});
