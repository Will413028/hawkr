import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import { __setEnvForTest } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

const realFetch = globalThis.fetch;
const globals = globalThis as Record<string, unknown>;

let fetchCalls: Array<{ url: string; init: RequestInit }>;
let responseBodies: unknown[];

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

function messageOf(call: { url: string }): Record<string, unknown> {
	const message = new URL(call.url, "http://page.invalid").searchParams.get(
		"message",
	);
	return message ? JSON.parse(message) : {};
}

beforeEach(() => {
	fetchCalls = [];
	responseBodies = [{}];
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	globals.window = {
		dispatchEvent() {},
		localStorage: fakeLocalStorage,
	};
	globals.localStorage = fakeLocalStorage;
	globalThis.fetch = async (
		input: string | URL | Request,
		init: RequestInit = {},
	) => {
		const request = input instanceof Request ? input : undefined;
		const url = request?.url ?? String(input);
		const rawBody = request ? await request.clone().text() : init.body;
		const body =
			rawBody instanceof Uint8Array
				? new TextDecoder().decode(rawBody)
				: rawBody;
		const requestInit = request
			? { ...init, method: request.method, headers: request.headers, body }
			: { ...init, body };
		fetchCalls.push({ url, init: requestInit });
		return new Response(JSON.stringify(responseBodies.shift() ?? {}), {
			status: 200,
			headers: { "content-type": "application/json" },
		});
	};
});

afterEach(() => {
	globalThis.fetch = realFetch;
	__setEnvForTest(null);
	__setFlavorForTest(null);
	delete globals.window;
	delete globals.localStorage;
});

test("fetchAvailableCoupons preserves int64 checkout amounts across pages", async () => {
	responseBodies = [
		{
			vouchers: [
				{
					id: "voucher-1",
					campaign: {
						id: "campaign-1",
						title: "指定名單券",
						storeId: "seller-1",
						cash: { amount: { currencyCode: "TWD", units: "80" } },
						thresholdAmount: { currencyCode: "TWD", units: "300" },
						targetType: "TARGET_TYPE_DESIGNATED",
						store: {
							id: "seller-1",
							name: "小農商店",
							storeCode: "small-farm",
						},
						startTime: "2026-01-01T00:00:00Z",
						endTime: "2027-01-01T00:00:00Z",
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: false,
					estimatedDiscount: { currencyCode: "TWD", units: "80" },
				},
			],
			nextPageToken: "next-page",
		},
		{
			vouchers: [
				{
					id: "voucher-2",
					campaign: {
						id: "campaign-2",
						title: "第二張券",
						percent: {
							percent: 10,
							maxAmount: { currencyCode: "TWD", units: "100" },
						},
						thresholdAmount: { currencyCode: "TWD", units: "0" },
						startTime: "2026-01-01T00:00:00Z",
						endTime: "2027-01-01T00:00:00Z",
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: false,
					estimatedDiscount: { currencyCode: "TWD", units: "25" },
				},
			],
			nextPageToken: "",
		},
	];

	const { fetchAvailableCoupons } = await import("../lib/coupons/repo");
	const result = await fetchAvailableCoupons({
		stores: [{ storeId: "seller-1", orderAmount: BigInt("9007199254740993") }],
		currency: "TWD",
		pageSize: 1,
	});

	assert.equal(result.total, 2);
	assert.equal(fetchCalls.length, 2);
	assert.match(
		fetchCalls[0].url,
		/hawkr\.coupon\.v1alpha1\.CouponAppService\/ListMyVouchers\?/,
	);
	assert.equal(messageOf(fetchCalls[0]).pageSize, 1);
	assert.deepEqual(messageOf(fetchCalls[0]).checkout, {
		stores: [
			{
				storeId: "seller-1",
				orderAmount: { currencyCode: "TWD", units: "9007199254740993" },
			},
		],
	});
	assert.equal(result.records[0].instanceId, "voucher-1");
	assert.equal(result.records[0].templateId, "campaign-1");
	assert.equal(result.records[0].name, "指定名單券");
	assert.equal(result.records[0].kind, "cash");
	assert.equal(result.records[0].value, 80);
	assert.equal(result.records[0].min_spend, 300);
	assert.equal(result.records[0].sellerName, "小農商店");
	assert.equal(result.records[0].hasStore, true);
	assert.equal(result.records[0].applicableStoreId, "seller-1");
	assert.equal(result.records[0].estimatedDiscount, BigInt(80));
});

test("fetchAvailableCoupons skips Connect when cart context is missing", async () => {
	const { fetchAvailableCoupons } = await import("../lib/coupons/repo");
	const result = await fetchAvailableCoupons({ pageSize: 50 });
	assert.deepEqual(result, { records: [], total: 0 });
	assert.equal(fetchCalls.length, 0);
});

test("fetchMyCoupons filters expired AVAILABLE vouchers on its single page", async () => {
	responseBodies = [
		{
			vouchers: [
				{
					id: "voucher-live",
					campaign: {
						id: "campaign-live",
						title: "可用券",
						cash: { amount: { currencyCode: "TWD", units: "50" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: false,
				},
			],
			nextPageToken: "older",
		},
		{
			vouchers: [
				{
					id: "voucher-expired",
					campaign: {
						id: "campaign-expired",
						title: "過期券",
						cash: { amount: { currencyCode: "TWD", units: "80" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: true,
				},
			],
			nextPageToken: "more-expired",
		},
	];

	const { fetchMyCoupons } = await import("../lib/coupons/repo");
	const records = await fetchMyCoupons({ status: "expired", pageSize: 1 });

	assert.equal(fetchCalls.length, 1);
	assert.deepEqual(messageOf(fetchCalls[0]).statuses, [
		"VOUCHER_STATUS_AVAILABLE",
	]);
	assert.equal(records.length, 0);
});

test("fetchMyCoupons does not follow a page after filtering expired AVAILABLE vouchers", async () => {
	responseBodies = [
		{
			vouchers: [
				{
					id: "voucher-expired",
					campaign: {
						id: "campaign-expired",
						title: "過期券",
						cash: { amount: { currencyCode: "TWD", units: "80" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: true,
				},
			],
			nextPageToken: "next",
		},
		{
			vouchers: [
				{
					id: "voucher-live",
					campaign: {
						id: "campaign-live",
						title: "可用券",
						cash: { amount: { currencyCode: "TWD", units: "50" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: false,
				},
			],
			nextPageToken: "more",
		},
	];

	const { fetchMyCoupons } = await import("../lib/coupons/repo");
	const records = await fetchMyCoupons({ status: "unused", pageSize: 1 });

	assert.equal(fetchCalls.length, 1);
	assert.deepEqual(records, []);
});

test("fetchMyCoupons filters and caps its single page at the requested size", async () => {
	responseBodies = [
		{
			vouchers: [
				{
					id: "voucher-expired",
					campaign: {
						id: "campaign-expired",
						title: "過期券",
						cash: { amount: { currencyCode: "TWD", units: "80" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: true,
				},
				{
					id: "voucher-live-1",
					campaign: {
						id: "campaign-live-1",
						title: "可用券一",
						cash: { amount: { currencyCode: "TWD", units: "50" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_AVAILABLE",
					expired: false,
				},
			],
			nextPageToken: "next",
		},
	];

	const { fetchMyCoupons } = await import("../lib/coupons/repo");
	const records = await fetchMyCoupons({ status: "unused", pageSize: 2 });

	assert.equal(fetchCalls.length, 1);
	assert.equal(records.length, 1);
	assert.deepEqual(
		records.map((record) => record.instanceId),
		["voucher-live-1"],
	);
});

test("fetchMyCoupons requests the generated redeemed status for the used tab", async () => {
	responseBodies = [
		{
			vouchers: [
				{
					id: "voucher-used",
					campaign: {
						id: "campaign-used",
						title: "已使用券",
						cash: { amount: { currencyCode: "TWD", units: "80" } },
						thresholdAmount: { currencyCode: "TWD", units: "0" },
					},
					status: "VOUCHER_STATUS_REDEEMED",
					expired: false,
				},
			],
			nextPageToken: "",
		},
	];

	const { fetchMyCoupons } = await import("../lib/coupons/repo");
	const records = await fetchMyCoupons({ status: "used", pageSize: 10 });

	assert.deepEqual(messageOf(fetchCalls[0]).statuses, [
		"VOUCHER_STATUS_REDEEMED",
	]);
	assert.equal(records[0].status, "used");
});

test("fetchClaimableCampaigns requests one page with the optional store filter", async () => {
	responseBodies = [
		{
			campaigns: [
				{
					id: "campaign-claimable",
					title: "新客券",
					storeId: "seller-1",
					percent: {
						percent: 10,
						maxAmount: { currencyCode: "TWD", units: "100" },
					},
					thresholdAmount: { currencyCode: "TWD", units: "500" },
					store: { id: "seller-1" },
				},
			],
			nextPageToken: "next-page",
		},
	];

	const { fetchClaimableCampaigns } = await import("../lib/coupons/repo");
	const { items: records, nextPageToken } = await fetchClaimableCampaigns({
		storeId: "seller-1",
		pageToken: "this-page",
	});

	assert.match(fetchCalls[0].url, /\/ListClaimableCampaigns\?/);
	assert.equal(fetchCalls.length, 1);
	assert.equal(messageOf(fetchCalls[0]).storeId, "seller-1");
	assert.equal(messageOf(fetchCalls[0]).pageToken, "this-page");
	assert.equal(nextPageToken, "next-page");
	assert.equal(records[0].id, "campaign-claimable");
	assert.equal(records[0].templateId, "campaign-claimable");
	assert.equal(records[0].hasStore, true);
	assert.equal(records[0].claimRequired, true);
});

test("claimCoupon sends the campaign id in the Connect request", async () => {
	responseBodies = [{ voucher: { id: "voucher-1" } }];

	const { claimCoupon } = await import("../lib/coupons/repo");
	const ok = await claimCoupon("campaign-claim-1");

	assert.equal(ok, true);
	assert.equal(fetchCalls.length, 1);
	assert.match(
		fetchCalls[0].url,
		/hawkr\.coupon\.v1alpha1\.CouponAppService\/ClaimCoupon$/,
	);
	assert.equal(fetchCalls[0].init.method, "POST");
	assert.deepEqual(JSON.parse(String(fetchCalls[0].init.body)), {
		campaignId: "campaign-claim-1",
	});
});
