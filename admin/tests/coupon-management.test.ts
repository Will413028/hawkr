import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
	CampaignStatus,
	TargetType,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import {
	buildCreateCampaignRequest,
	type CouponCampaignForm,
	campaignWriteActions,
	couponAmountText,
	endResultText,
	grantResultText,
	isDesignatedTarget,
	platformCampaignTargetType,
	setSellerQuotaRequest,
	voidVoucherRequest,
} from "../src/app/admin/coupons/coupon-management";

const baseForm: Omit<CouponCampaignForm, "issueLimit"> = {
	title: "夏日活動",
	discount: { kind: "percent" as const, percent: "15", maxDiscount: "300" },
	threshold: "1000",
	currency: "TWD",
	targetType: TargetType.DESIGNATED,
	designatedBuyers: [{ id: "buyer-1" }, { id: "buyer-2" }],
	startTime: "2026-12-10T09:00",
	endTime: "2026-12-31T23:59",
};

test("建立平台活動把不限與數量分別映射，百分比帶最高折抵", () => {
	const unlimited = buildCreateCampaignRequest({
		...baseForm,
		issueLimit: { kind: "unlimited" },
	});
	assert.equal(unlimited.campaign?.totalIssueLimit, undefined);
	assert.equal(unlimited.campaign?.discount.case, "percent");
	if (unlimited.campaign?.discount.case === "percent") {
		assert.equal(unlimited.campaign.discount.value.percent, 15);
		assert.deepEqual(unlimited.campaign.discount.value.maxAmount, {
			$typeName: "google.type.Money",
			currencyCode: "TWD",
			units: BigInt(300),
			nanos: 0,
		});
	}
	assert.equal(unlimited.campaign?.thresholdAmount?.currencyCode, "TWD");
	assert.equal(unlimited.campaign?.thresholdAmount?.units, BigInt(1000));
	const limited = buildCreateCampaignRequest({
		...baseForm,
		issueLimit: { kind: "limited", amount: "40" },
	});
	assert.equal(limited.campaign?.totalIssueLimit, 40);
});

test("沒有門檻時送 0 元的同幣別 Money，現金折抵也帶幣別", () => {
	const request = buildCreateCampaignRequest({
		...baseForm,
		discount: { kind: "cash", amount: "120" },
		threshold: "",
		issueLimit: { kind: "unlimited" },
	});
	assert.equal(request.campaign?.thresholdAmount?.currencyCode, "TWD");
	assert.equal(request.campaign?.thresholdAmount?.units, BigInt(0));
	if (request.campaign?.discount.case === "cash") {
		assert.equal(request.campaign.discount.value.amount?.currencyCode, "TWD");
		assert.equal(request.campaign.discount.value.amount?.units, BigInt(120));
	} else {
		assert.fail("expected cash discount");
	}
});

test("平台活動的三個金額都帶活動自己的幣別，沒有幣別時拒絕送出", () => {
	const request = buildCreateCampaignRequest({
		...baseForm,
		currency: "USD",
		issueLimit: { kind: "unlimited" },
	});
	assert.equal(request.campaign?.thresholdAmount?.currencyCode, "USD");
	if (request.campaign?.discount.case === "percent") {
		assert.equal(
			request.campaign.discount.value.maxAmount?.currencyCode,
			"USD",
		);
	} else {
		assert.fail("expected percent discount");
	}
	const cash = buildCreateCampaignRequest({
		...baseForm,
		currency: "USD",
		discount: { kind: "cash", amount: "120" },
		issueLimit: { kind: "unlimited" },
	});
	if (cash.campaign?.discount.case === "cash") {
		assert.equal(cash.campaign.discount.value.amount?.currencyCode, "USD");
	} else {
		assert.fail("expected cash discount");
	}
	assert.throws(
		() =>
			buildCreateCampaignRequest({
				...baseForm,
				currency: undefined,
				issueLimit: { kind: "unlimited" },
			}),
		MoneyError,
	);
});

test("顯示把 Money 轉回最小單位，缺值時拒絕", () => {
	assert.equal(
		couponAmountText({ currencyCode: "TWD", units: BigInt(300), nanos: 0 }),
		"300",
	);
	assert.throws(() => couponAmountText(undefined));
});

test("平台活動表單只提供全部與指定名單", () => {
	const page = readFileSync(
		new URL("../src/app/admin/coupons/page.tsx", import.meta.url),
		"utf8",
	);
	assert.match(page, /\[TargetType\.ALL, TargetType\.DESIGNATED\]/);
	assert.doesNotMatch(page, /TargetType\.MEMBER/);
});

test("平台對象映射拒絕未指定與未知 enum，明細只把 DESIGNATED 當指定名單", () => {
	assert.equal(platformCampaignTargetType(TargetType.ALL), TargetType.ALL);
	assert.equal(
		platformCampaignTargetType(TargetType.DESIGNATED),
		TargetType.DESIGNATED,
	);
	assert.equal(platformCampaignTargetType(TargetType.UNSPECIFIED), undefined);
	assert.equal(platformCampaignTargetType(999), undefined);
	assert.equal(isDesignatedTarget(TargetType.DESIGNATED), true);
	assert.equal(isDesignatedTarget(TargetType.UNSPECIFIED), false);
	assert.equal(isDesignatedTarget(999 as TargetType), false);
});

test("作廢請求使用選取列的券 ID", () => {
	const firstRow = { id: "voucher-first" };
	const selectedRow = { id: "voucher-selected" };
	const request = voidVoucherRequest(selectedRow, "客訴處理");
	assert.equal(request.voucherId, selectedRow.id);
	assert.notEqual(request.voucherId, firstRow.id);
	assert.equal(request.reason, "客訴處理");
});

test("提前結束與指定發放顯示伺服器回傳數量", () => {
	assert.equal(endResultText(7), "活動已提前結束，作廢 7 張未使用的券");
	assert.equal(
		grantResultText({ issued: 4, alreadyHeld: 2 }),
		"新發 4 張，已持有 2 人",
	);
});

test("只有平台 ALL 與 DESIGNATED 活動有平台寫入操作，店家活動沒有", () => {
	const platformCampaign = {
		issuer: { case: "issuerAdminId" as const, value: "admin-1" },
	};
	const storeCampaign = {
		issuer: { case: "issuerStoreId" as const, value: "store-1" },
	};
	for (const targetType of [TargetType.ALL, TargetType.DESIGNATED]) {
		assert.deepEqual(campaignWriteActions(platformCampaign, targetType), [
			"publish",
			"end",
			"grant",
		]);
	}
	for (const targetType of [
		TargetType.MEMBER,
		TargetType.UNSPECIFIED,
		999 as TargetType,
	]) {
		assert.deepEqual(campaignWriteActions(platformCampaign, targetType), []);
	}
	assert.deepEqual(campaignWriteActions(storeCampaign, TargetType.ALL), []);
	assert.equal(CampaignStatus.DRAFT, 1);
});

test("店家配額設定保留店家 ID 與活動上限", () => {
	const request = setSellerQuotaRequest("store-17", 8);
	assert.equal(request.storeId, "store-17");
	assert.equal(request.maxActiveCampaigns, 8);
	const merchantPage = readFileSync(
		new URL("../src/app/admin/merchants/[id]/page.tsx", import.meta.url),
		"utf8",
	);
	assert.match(merchantPage, /CouponAdminService\.method\.getSellerQuota/);
	assert.match(merchantPage, /CouponAdminService\.method\.setSellerQuota/);
	assert.match(merchantPage, /目前同時進行中的活動上限/);
	assert.match(
		merchantPage,
		/<strong>\{sellerQuota\.data\?\.maxActiveCampaigns\}<\/strong>/,
	);
	assert.match(
		merchantPage,
		/await setQuota\.mutateAsync\([\s\S]*?setSellerQuotaRequest\(storeId, maxActiveCampaigns\),\s*\);\s*await sellerQuota\.refetch\(\);/,
	);
});
