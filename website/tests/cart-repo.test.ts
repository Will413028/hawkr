import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

const realFetch = globalThis.fetch;
let calls: Array<{ url: string; init: RequestInit }> = [];
let respond: (url: string, init: RequestInit) => Response;

function jsonResponse(payload: unknown, status = 200): Response {
	return new Response(JSON.stringify(payload), {
		status,
		headers: { "content-type": "application/json" },
	});
}

function requestJson(index = 0): unknown {
	return JSON.parse(
		new TextDecoder().decode(calls[index].init.body as Uint8Array),
	);
}

const fakeLocalStorage = {
	store: {} as Record<string, string>,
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
	respond = () => jsonResponse({ cart: { groups: [], totalQuantity: 0 } });
	__setEnvForTest(null);
	__setFlavorForTest("dev");
	getEnv();
	globalThis.fetch = async (
		url: string | URL | Request,
		init: RequestInit = {},
	) => {
		calls.push({ url: String(url), init });
		return respond(String(url), init);
	};
	fakeLocalStorage.store = { "hkui:auth:active-role": "buyer" };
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

test("GetCart uses Connect GET and carries selected SKU IDs", async () => {
	const { fetchCart } = await import("../lib/cart/repo");
	respond = () =>
		jsonResponse({
			cart: {
				groups: [
					{
						store: { id: "42", name: "鮮果舖" },
						lines: [
							{
								skuId: "sku-9",
								title: "蘋果",
								price: { currencyCode: "TWD", units: "120" },
								quantity: 2,
							},
						],
						selectedSubtotal: { currencyCode: "TWD", units: "240" },
						shippingFeePreview: { amount: { currencyCode: "TWD", units: "0" } },
					},
				],
				totalQuantity: 2,
			},
		});

	const result = await fetchCart(["sku-9"]);

	assert.equal(calls.length, 1);
	assert.match(
		calls[0].url,
		/\/hawkr\.cart\.v1alpha1\.CartAppService\/GetCart\?connect=v1&encoding=json&message=/,
	);
	assert.equal(String(calls[0].init.method).toUpperCase(), "GET");
	assert.equal(calls[0].init.body, null);
	const query = new URL(calls[0].url, "http://page.invalid").searchParams;
	assert.deepEqual(JSON.parse(query.get("message") ?? "{}"), {
		selectedSkuIds: ["sku-9"],
	});
	assert.equal(result.groups[0].selectedSubtotal?.units, 240n);
	assert.equal(result.groups[0].selectedSubtotal?.currencyCode, "TWD");
	assert.equal(result.totalQuantity, 2);
});

test("AddCartItem uses the generated Connect request and carries the selected SKU", async () => {
	const { addCartItem } = await import("../lib/cart/repo");
	respond = () => jsonResponse({ cart: { groups: [], totalQuantity: 3 } });

	const result = await addCartItem({ skuId: "sku-9", quantity: 3 });

	assert.equal(calls.length, 1);
	assert.match(
		calls[0].url,
		/\/hawkr\.cart\.v1alpha1\.CartAppService\/AddCartItem$/,
	);
	assert.equal(String(calls[0].init.method).toUpperCase(), "POST");
	assert.deepEqual(requestJson(), {
		skuId: "sku-9",
		quantity: 3,
	});
	assert.equal(result.totalQuantity, 3);
});

test("UpdateCartItemQuantity sends an absolute Connect quantity", async () => {
	const { setCartItemQuantity } = await import("../lib/cart/repo");
	respond = () => jsonResponse({ cart: { groups: [], totalQuantity: 6 } });

	const result = await setCartItemQuantity("sku-9", 6);

	assert.match(
		calls[0].url,
		/\/hawkr\.cart\.v1alpha1\.CartAppService\/UpdateCartItemQuantity$/,
	);
	assert.deepEqual(requestJson(), {
		skuId: "sku-9",
		quantity: 6,
	});
	assert.equal(result.totalQuantity, 6);
});

test("RemoveCartItems batches SKU IDs in one Connect request", async () => {
	const { removeCartItems } = await import("../lib/cart/repo");
	respond = () => jsonResponse({ cart: { groups: [], totalQuantity: 0 } });

	const result = await removeCartItems(["sku-9", "sku-10"]);

	assert.equal(calls.length, 1);
	assert.match(
		calls[0].url,
		/\/hawkr\.cart\.v1alpha1\.CartAppService\/RemoveCartItems$/,
	);
	assert.deepEqual(requestJson(), {
		skuIds: ["sku-9", "sku-10"],
	});
	assert.equal(result.totalQuantity, 0);
});

test("Connect errors retain the server message", async () => {
	const { addCartItem } = await import("../lib/cart/repo");
	respond = () =>
		jsonResponse(
			{
				code: "failed_precondition",
				message: "Cart item cannot be updated",
			},
			400,
		);

	await assert.rejects(
		addCartItem({ skuId: "sku-9", quantity: 1 }),
		(err: unknown) => {
			assert.match((err as Error).message, /Cart item cannot be updated/);
			return true;
		},
	);
});
