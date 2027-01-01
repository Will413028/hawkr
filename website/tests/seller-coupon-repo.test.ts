import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";

const realFetch = globalThis.fetch;
const globals = globalThis as Record<string, unknown>;

let calls: Array<{ url: string; init: RequestInit }>;
let responseBodies: unknown[];

const fakeLocalStorage = {
	store: { "hkui:auth:active-role": "seller" } as Record<string, string>,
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
	calls = [];
	responseBodies = [{}];
	__setEnvForTest(null);
	__setFlavorForTest("dev");
	getEnv();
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
		calls.push({ url, init: requestInit });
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

test("fetchSellerCoupons maps the requested Connect page", async () => {
	responseBodies = [
		{
			campaigns: [
				{
					campaign: {
						id: "campaign-1",
						title: "回購券",
						cash: { amount: { currencyCode: "TWD", units: "100" } },
						thresholdAmount: { currencyCode: "TWD", units: "500" },
						targetType: "TARGET_TYPE_ALL",
						startTime: "2026-06-19T00:00:00Z",
						endTime: "2026-07-09T23:59:59Z",
					},
					status: "CAMPAIGN_STATUS_ACTIVE",
					totalIssueLimit: 100,
					issuedCount: 20,
					expired: false,
				},
			],
			nextPageToken: "next",
			maxActiveCampaigns: 5,
			activeCampaigns: 1,
		},
		{
			campaigns: [
				{
					campaign: {
						id: "campaign-2",
						title: "會員券",
						percent: {
							percent: 10,
							maxAmount: { currencyCode: "TWD", units: "200" },
						},
						targetType: "TARGET_TYPE_MEMBER",
					},
					status: "CAMPAIGN_STATUS_ENDED",
					totalIssueLimit: 50,
					issuedCount: 7,
					expired: false,
				},
			],
			nextPageToken: "",
			maxActiveCampaigns: 5,
			activeCampaigns: 1,
		},
	];

	const { fetchSellerCoupons } = await import("../lib/seller/repo");
	const coupons = await fetchSellerCoupons({ pageSize: 1 });

	assert.equal(calls.length, 1);
	assert.match(calls[0].url, /CouponAppService\/ListCampaigns/);
	assert.equal(messageOf(calls[0]).pageSize, 1);
	assert.equal(coupons[0].id, "campaign-1");
	assert.equal(coupons[0].name, "回購券");
	assert.equal(coupons[0].type, "amount");
	assert.equal(coupons[0].value, 100);
	assert.equal(coupons[0].min_spend, 500);
	assert.equal(coupons[0].starts_at, Date.parse("2026-06-19T00:00:00Z") / 1000);
	assert.equal(
		coupons[0].expires_at,
		Date.parse("2026-07-09T23:59:59Z") / 1000,
	);
	assert.equal(coupons[0].usage_limit, 100);
	assert.equal(coupons[0].usage_count, 20);
});

test("fetchSellerCoupon maps campaign details and designated buyer names", async () => {
	responseBodies = [
		{
			campaign: {
				campaign: {
					id: "campaign-specific",
					title: "指定買家券",
					cash: { amount: { currencyCode: "TWD", units: "120" } },
					thresholdAmount: { currencyCode: "TWD", units: "600" },
					targetType: "TARGET_TYPE_DESIGNATED",
				},
				status: "CAMPAIGN_STATUS_ACTIVE",
				totalIssueLimit: 50,
				issuedCount: 2,
				expired: false,
			},
			designatedBuyers: [{ buyerId: "buyer-1", name: "小明" }],
			availableCount: 2,
			lockedCount: 0,
			redeemedCount: 0,
			voidedCount: 0,
		},
	];

	const { fetchSellerCoupon } = await import("../lib/seller/repo");
	const coupon = await fetchSellerCoupon("campaign-specific");

	assert.match(calls[0].url, /CouponAppService\/GetCampaign/);
	assert.equal(messageOf(calls[0]).campaignId, "campaign-specific");
	assert.equal(coupon?.id, "campaign-specific");
	assert.deepEqual(coupon?.buyerAccountIds, ["buyer-1"]);
	assert.deepEqual(coupon?.targetAccounts, [
		{ buyerId: "buyer-1", nickname: "小明" },
	]);
});

test("createSellerCoupon sends CampaignInput using the generated Connect shape", async () => {
	responseBodies = [
		{ store: { currencyCode: "TWD" } },
		{ campaign: { campaign: { id: "campaign-new" } } },
	];
	const { createSellerCoupon } = await import("../lib/seller/repo");

	const result = await createSellerCoupon({
		name: "6月回購券",
		type: "amount",
		value: 100,
		min_spend: 500,
		usage_limit: 100,
		starts_at: Date.parse("2026-06-19T00:00:00Z") / 1000,
		expires_at: Date.parse("2026-07-09T00:00:00Z") / 1000,
		targetType: "all",
		status: "active",
	});

	assert.equal(result.id, "campaign-new");
	assert.match(calls[0].url, /SellerAppService\/GetMyStore/);
	assert.match(calls[1].url, /CouponAppService\/CreateCampaign$/);
	assert.equal(calls[1].init.method, "POST");
	const body = JSON.parse(String(calls[1].init.body));
	assert.equal(body.campaign.title, "6月回購券");
	assert.deepEqual(body.campaign.cash.amount, {
		currencyCode: "TWD",
		units: "100",
	});
	assert.deepEqual(body.campaign.thresholdAmount, {
		currencyCode: "TWD",
		units: "500",
	});
	assert.equal(body.campaign.targetType, "TARGET_TYPE_ALL");
	assert.equal(body.campaign.startTime, "2026-06-18T16:00:00Z");
	assert.equal(body.campaign.endTime, "2026-07-09T15:59:59Z");
	assert.equal(body.campaign.totalIssueLimit, 100);
});

test("createSellerCoupon preserves membership and designated buyer targets", async () => {
	const { createSellerCoupon } = await import("../lib/seller/repo");
	const storeBody = { store: { currencyCode: "TWD" } };
	responseBodies = [storeBody, {}, storeBody, {}, storeBody, {}];
	const body = {
		name: "會員專屬券",
		type: "amount" as const,
		value: 120,
		starts_at: Date.parse("2026-06-19T00:00:00Z") / 1000,
		expires_at: Date.parse("2026-07-09T00:00:00Z") / 1000,
		targetType: "members" as const,
		status: "active",
	};
	await createSellerCoupon(body);
	let wire = JSON.parse(String(calls[1].init.body));
	assert.equal(wire.campaign.targetType, "TARGET_TYPE_MEMBER");

	calls = [];
	await createSellerCoupon({
		...body,
		targetType: "specific",
		buyerAccountIds: ["buyer-1", "buyer-2"],
	});
	wire = JSON.parse(String(calls[1].init.body));
	assert.equal(wire.campaign.targetType, "TARGET_TYPE_DESIGNATED");
	assert.deepEqual(wire.campaign.designatedBuyerIds, ["buyer-1", "buyer-2"]);

	calls = [];
	await createSellerCoupon({
		...body,
		type: "percent",
		value: 15,
		maxDiscountAmount: 250,
		targetType: "all",
	});
	wire = JSON.parse(String(calls[1].init.body));
	assert.equal(wire.campaign.percent.percent, 15);
	assert.deepEqual(wire.campaign.percent.maxAmount, {
		currencyCode: "TWD",
		units: "250",
	});
});

test("deleteSellerCoupon ends the campaign through Connect", async () => {
	const { deleteSellerCoupon } = await import("../lib/seller/repo");
	await deleteSellerCoupon("campaign-1");
	assert.match(calls[0].url, /CouponAppService\/EndCampaign$/);
	assert.equal(calls[0].init.method, "POST");
	assert.deepEqual(JSON.parse(String(calls[0].init.body)), {
		campaignId: "campaign-1",
	});
});
