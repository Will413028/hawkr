import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import { getEnv } from "@/lib/config/env";
import { server } from "@/tests/mocks/server";
import { confirmCheckout } from "./repo";

const BASE = getEnv().serverApiBase;

const ITEMS = [{ skuId: "101", productId: "843856384063471755", quantity: 2 }];

function captureConfirmBody() {
	const seen: Array<Record<string, unknown>> = [];
	server.use(
		http.post(`${BASE}/app/checkout/confirm`, async ({ request }) => {
			seen.push((await request.json()) as Record<string, unknown>);
			return HttpResponse.json({
				code: 0,
				message: "success",
				data: { orderNos: ["O250912001"], totalPayAmount: "980" },
			});
		}),
	);
	return seen;
}

describe("confirm 的 wire body", () => {
	it("confirm body 逐鍵固定", async () => {
		const seen = captureConfirmBody();

		const result = await confirmCheckout({
			checkoutId: "chk-1",
			items: ITEMS,
			deliveryTemp: "3202",
			recipientName: "王小明",
			recipientPhone: "0912345678",
			shippingAddress: "桃園市",
		});

		expect(result.totalPayAmount).toBe(BigInt(980));

		expect(Object.keys(seen[0]).sort()).toEqual([
			"checkoutId",
			"deliveryTemp",
			"items",
			"orderRemark",
			"recipientName",
			"recipientPhone",
			"shippingAddress",
			"shippingNote",
		]);
	});
});
