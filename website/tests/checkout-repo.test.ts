import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

const realFetch = globalThis.fetch;
let calls: Array<{ url: string; init: RequestInit }> = [];

const fakeLocalStorage = {
	store: { "hkui:auth:active-role": "buyer" } as Record<string, string>,
	getItem(key: string) {
		return this.store[key] ?? null;
	},
	setItem(key: string, value: string) {
		this.store[key] = value;
	},
	removeItem(key: string) {
		delete this.store[key];
	},
};

beforeEach(() => {
	calls = [];
	__setEnvForTest(null);
	__setFlavorForTest("dev");
	getEnv();
	globalThis.fetch = async (
		url: string | URL | Request,
		init: RequestInit = {},
	) => {
		calls.push({ url: String(url), init });
		const data = String(url).includes("/checkout/preview")
			? {
					checkoutId: "preview-123",
					subtotal: "900",
					shippingFee: "80",
					discountAmount: "0",
					totalPayAmount: "980",
				}
			: { orderNos: ["O123456789"], totalPayAmount: "999" };
		return new Response(
			JSON.stringify({
				code: 0,
				data,
			}),
			{ status: 200, headers: { "content-type": "application/json" } },
		);
	};
	(globalThis as Record<string, unknown>).window = {
		dispatchEvent() {},
		localStorage: fakeLocalStorage,
	};
	(globalThis as Record<string, unknown>).localStorage = fakeLocalStorage;
});

afterEach(() => {
	globalThis.fetch = realFetch;
	__setEnvForTest(null);
	__setFlavorForTest(null);
	delete (globalThis as Record<string, unknown>).window;
	delete (globalThis as Record<string, unknown>).localStorage;
});

test("confirmCheckout sends OpenAPI string quantities while preserving 64-bit ids as strings", async () => {
	const { confirmCheckout } = await import("../lib/checkout/repo");

	const result = await confirmCheckout({
		checkoutId: "checkout-123",
		items: [
			{
				skuId: "101",
				productId: "843856384063471760",
				quantity: 9,
			},
		],
		deliveryTemp: "3202",
		shippingNote: "",
		orderRemark: "",
		recipientName: "Buyer",
		recipientPhone: "0900000000",
		shippingAddress: "Taoyuan",
	});

	assert.deepEqual(result.orderNos, ["O123456789"]);
	assert.equal(result.totalPayAmount, BigInt(999));
	assert.equal(calls.length, 1);
	assert.equal(calls[0].url, `${getEnv().apiBaseUrl}/app/checkout/confirm`);
	const body = JSON.parse(String(calls[0].init.body));
	assert.deepEqual(body.items, [
		{
			skuId: "101",
			productId: "843856384063471760",
			quantity: "9",
		},
	]);
	assert.equal(typeof body.items[0].quantity, "string");
	assert.equal(typeof body.items[0].productId, "string");
	assert.equal("shippingMethod" in body, false);
	assert.equal("receiverZipCode" in body, false);
	assert.equal(body.shippingNote, "");
	assert.equal(body.orderRemark, "");
});

test("confirmCheckout includes couponTemplateId and OpenAPI-required recipient fields", async () => {
	const { confirmCheckout } = await import("../lib/checkout/repo");

	await confirmCheckout({
		checkoutId: "checkout-123",
		items: [
			{
				skuId: "101",
				productId: "843856384063471760",
				quantity: 9,
			},
		],
		deliveryTemp: "3202",
		couponTemplateId: "campaign-123",
	});

	assert.equal(calls.length, 1);
	const body = JSON.parse(String(calls[0].init.body));
	assert.equal(body.recipientName, "");
	assert.equal(body.recipientPhone, "");
	assert.equal(body.couponTemplateId, "campaign-123");
});

test("previewCheckout keeps legacy string quantities for backend preview validation", async () => {
	const { previewCheckout } = await import("../lib/checkout/repo");

	const result = await previewCheckout({
		items: [
			{
				skuId: "101",
				productId: "843856384063471760",
				quantity: 9,
			},
		],
		deliveryTemp: "3202",
	});

	assert.equal(result.checkoutId, "preview-123");
	assert.equal(result.totalPayAmount, BigInt(980));
	assert.equal(calls.length, 1);
	assert.equal(calls[0].url, `${getEnv().apiBaseUrl}/app/checkout/preview`);
	const body = JSON.parse(String(calls[0].init.body));
	assert.deepEqual(body.items, [
		{
			skuId: "101",
			productId: "843856384063471760",
			quantity: "9",
		},
	]);
	assert.equal(typeof body.items[0].quantity, "string");
});

test("checkout string amounts and raw JSON tokens preserve int64 precision", async () => {
	const preciseAmount = "9007199254740993";
	globalThis.fetch = async (
		url: string | URL | Request,
		init: RequestInit = {},
	) => {
		calls.push({ url: String(url), init });
		const responseText = String(url).includes("/checkout/preview")
			? `{"code":0,"data":{"checkoutId":"preview-precise","totalOriginalAmount":"${preciseAmount}","totalShippingFee":"80","totalDiscount":"7","totalActualAmount":${preciseAmount}}}`
			: `{"code":0,"data":{"orderNos":["O123456789"],"totalPayAmount":"${preciseAmount}"}}`;
		return new Response(responseText, {
			status: 200,
			headers: { "content-type": "application/json" },
		});
	};
	const { confirmCheckout, previewCheckout } = await import(
		"../lib/checkout/repo"
	);
	const request = {
		items: [{ skuId: "101", productId: "123", quantity: 1 }],
		deliveryTemp: "3202",
	};

	const preview = await previewCheckout(request);
	assert.equal(preview.subtotal, BigInt(preciseAmount));
	assert.equal(preview.shippingFee, BigInt(80));
	assert.equal(preview.discountAmount, BigInt(7));
	assert.equal(preview.totalPayAmount, BigInt(preciseAmount));
	assert.equal(preview.raw.totalActualAmount, preciseAmount);

	const confirmed = await confirmCheckout({
		...request,
		checkoutId: "preview-precise",
	});
	assert.equal(confirmed.totalPayAmount, BigInt(preciseAmount));
});

test("checkout requests echo the selected deliveryTemp unchanged", async () => {
	const { confirmCheckout, previewCheckout } = await import(
		"../lib/checkout/repo"
	);
	const items = [
		{ skuId: "101", productId: "843856384063471760", quantity: 1 },
	];

	for (const deliveryTemp of ["3202", "3203"]) {
		calls = [];
		await previewCheckout({
			items,
			deliveryTemp,
		});
		await confirmCheckout({
			checkoutId: "checkout-123",
			items,
			deliveryTemp,
		});

		assert.equal(calls.length, 2);
		for (const call of calls) {
			assert.equal(
				JSON.parse(String(call.init.body)).deliveryTemp,
				deliveryTemp,
			);
		}
	}
});
