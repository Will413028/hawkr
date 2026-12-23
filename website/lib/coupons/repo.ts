import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type Campaign,
	TargetType,
	type Voucher,
	VoucherStatus,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { type MoneyValue, minorToMoney } from "@hawkr/api/proto/money";
import { couponAppClient, couponPublicClient } from "../connect/coupon";
import { imageUri } from "../media/image";
import {
	minorNumber,
	minorUnits,
	minorUnitsOrZero,
} from "../money/minor-units";

export type CouponKind = "cash" | "percent";

export interface CouponItem {
	id: string;
	instanceId?: string;
	templateId?: string;
	name: string;
	title?: string;
	type?: "amount" | "percent" | string;
	kind?: CouponKind;
	value?: number;
	discountAmount?: number;
	discountPercent?: number;
	maxDiscountAmount?: number;
	min_spend?: number;
	thresholdAmount?: number;
	expires_at?: number;
	starts_at?: number;
	sellerName?: string;
	sellerAvatarUrl?: string;
	hasStore: boolean;
	applicableStoreId?: string;
	claimRequired?: boolean;
	claimed?: boolean;
	cashMoney?: MoneyValue;
	maxDiscountMoney?: MoneyValue;
	thresholdMoney?: MoneyValue;
	memberOnly?: boolean;
}

export interface MyCouponItem extends CouponItem {
	status: "unused" | "used" | "expired" | "locked" | "void" | string;
}

export interface CartAvailableCoupon extends CouponItem {
	estimatedDiscount: bigint;
	thresholdAmountExact: bigint;
	discountAmountExact?: bigint;
}

const MAX_CHECKOUT_PAGES = 20;

function timestampMilliseconds(
	value?: Parameters<typeof timestampDate>[0],
): number | undefined {
	return value ? timestampDate(value).getTime() : undefined;
}

function campaignToCoupon(campaign: Campaign): CouponItem {
	const kind = campaign.discount.case === "percent" ? "percent" : "cash";
	const value =
		campaign.discount.case === "cash"
			? minorNumber(campaign.discount.value.amount)
			: campaign.discount.case === "percent"
				? campaign.discount.value.percent
				: 0;
	return {
		id: campaign.id,
		templateId: campaign.id,
		name: campaign.title,
		title: campaign.title,
		type: kind === "percent" ? "percent" : "amount",
		kind,
		value,
		discountAmount:
			campaign.discount.case === "cash"
				? minorNumber(campaign.discount.value.amount)
				: undefined,
		discountPercent:
			campaign.discount.case === "percent"
				? campaign.discount.value.percent
				: undefined,
		maxDiscountAmount:
			campaign.discount.case === "percent"
				? minorNumber(campaign.discount.value.maxAmount)
				: undefined,
		min_spend: minorNumber(campaign.thresholdAmount),
		thresholdAmount: minorNumber(campaign.thresholdAmount),
		starts_at: timestampMilliseconds(campaign.startTime),
		expires_at: timestampMilliseconds(campaign.endTime),
		sellerName: campaign.store?.name,
		sellerAvatarUrl: imageUri(campaign.store?.logo, "avatar"),
		hasStore: campaign.storeId !== "",
		applicableStoreId: campaign.storeId || undefined,
		claimRequired: true,
		claimed: false,
		cashMoney:
			campaign.discount.case === "cash"
				? campaign.discount.value.amount
				: undefined,
		maxDiscountMoney:
			campaign.discount.case === "percent"
				? campaign.discount.value.maxAmount
				: undefined,
		thresholdMoney: campaign.thresholdAmount,
		memberOnly: campaign.targetType === TargetType.MEMBER,
	};
}

function voucherStatus(voucher: Voucher): MyCouponItem["status"] {
	if (voucher.status === VoucherStatus.AVAILABLE && voucher.expired) {
		return "expired";
	}
	switch (voucher.status) {
		case VoucherStatus.AVAILABLE:
			return "unused";
		case VoucherStatus.LOCKED:
			return "locked";
		case VoucherStatus.REDEEMED:
			return "used";
		case VoucherStatus.VOIDED:
			return "void";
		default:
			return "unused";
	}
}

function voucherToCoupon(voucher: Voucher): MyCouponItem | undefined {
	if (!voucher.campaign) return undefined;
	const coupon = campaignToCoupon(voucher.campaign);
	return {
		...coupon,
		id: voucher.id,
		instanceId: voucher.id,
		status: voucherStatus(voucher),
		claimRequired: false,
		claimed: true,
	};
}

function statusesFor(status?: string): VoucherStatus[] {
	switch (status) {
		case "unused":
		case "expired":
			return [VoucherStatus.AVAILABLE];
		case "locked":
			return [VoucherStatus.LOCKED];
		case "used":
			return [VoucherStatus.REDEEMED];
		case "void":
		case "revoked":
			return [VoucherStatus.VOIDED];
		default:
			return [];
	}
}

function pageSizeOf(value: number | undefined, fallback: number): number {
	return Math.max(1, Math.min(100, Math.trunc(value ?? fallback)));
}

async function listVouchers({
	pageSize,
	statuses,
	checkout,
}: {
	pageSize: number;
	statuses?: VoucherStatus[];
	checkout?: { stores: { storeId: string; orderAmount: MoneyValue }[] };
}): Promise<Voucher[]> {
	const vouchers: Voucher[] = [];
	let pageToken = "";
	let pagesFetched = 0;
	do {
		const response = await couponAppClient().listMyVouchers({
			pageSize,
			pageToken,
			statuses,
			checkout,
		});
		vouchers.push(...response.vouchers);
		pagesFetched += 1;
		pageToken =
			checkout && pagesFetched < MAX_CHECKOUT_PAGES
				? response.nextPageToken
				: "";
	} while (pageToken);
	return vouchers;
}

export interface CheckoutStoreAmount {
	storeId: string;
	orderAmount: bigint;
}

export async function fetchAvailableCoupons({
	pageSize = 20,
	stores = [],
	currency,
}: {
	pageSize?: number;
	stores?: readonly CheckoutStoreAmount[];
	currency?: string;
} = {}): Promise<{ records: CartAvailableCoupon[]; total: number }> {
	const priced = stores.filter(
		(store) => store.storeId && store.orderAmount > BigInt(0),
	);
	if (priced.length === 0 || !currency) {
		return { records: [], total: 0 };
	}
	const vouchers = await listVouchers({
		pageSize: pageSizeOf(pageSize, 20),
		statuses: [VoucherStatus.AVAILABLE],
		checkout: {
			stores: priced.map((store) => ({
				storeId: store.storeId,
				orderAmount: minorToMoney(currency, store.orderAmount),
			})),
		},
	});
	const records = vouchers.flatMap((voucher) => {
		const coupon = voucherToCoupon(voucher);
		return coupon
			? [
					{
						...coupon,
						estimatedDiscount: minorUnitsOrZero(voucher.estimatedDiscount),
						thresholdAmountExact: minorUnitsOrZero(
							voucher.campaign?.thresholdAmount,
						),
						discountAmountExact:
							voucher.campaign?.discount.case === "cash" &&
							voucher.campaign.discount.value.amount
								? minorUnits(voucher.campaign.discount.value.amount)
								: undefined,
					},
				]
			: [];
	});
	return { records, total: records.length };
}

export async function fetchMyCoupons({
	status,
	pageSize = 20,
}: {
	status?: string;
	pageSize?: number;
} = {}): Promise<MyCouponItem[]> {
	const pageLimit = pageSizeOf(pageSize, 20);
	const vouchers = await listVouchers({
		pageSize: pageLimit,
		statuses: statusesFor(status),
	});
	const coupons = vouchers.flatMap((voucher) => {
		const coupon = voucherToCoupon(voucher);
		return coupon ? [coupon] : [];
	});
	return status
		? coupons.filter((coupon) => coupon.status === status).slice(0, pageLimit)
		: coupons.slice(0, pageLimit);
}

export async function fetchClaimableCampaigns({
	pageSize = 20,
	pageToken,
	storeId,
}: {
	pageSize?: number;
	pageToken?: string;
	storeId?: string;
} = {}): Promise<{ items: CouponItem[]; nextPageToken: string }> {
	const response = await couponPublicClient().listClaimableCampaigns({
		pageSize: pageSizeOf(pageSize, 20),
		pageToken,
		storeId,
	});
	return {
		items: response.campaigns.map(campaignToCoupon),
		nextPageToken: response.nextPageToken,
	};
}

export async function claimCouponVoucher(
	campaignId: string,
): Promise<MyCouponItem | undefined> {
	const response = await couponAppClient().claimCoupon({ campaignId });
	return response.voucher ? voucherToCoupon(response.voucher) : undefined;
}

export async function claimCoupon(campaignId: string): Promise<boolean> {
	await claimCouponVoucher(campaignId);
	return true;
}
