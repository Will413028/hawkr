import type { CartAvailableCoupon } from "@/lib/coupons/repo";

export interface CartCouponAvailabilityContext {
	orderAmount: bigint;
	storeAmounts?: Readonly<Record<string, bigint>>;
	now?: number;
}

export interface CartCouponAvailability {
	usable: boolean;
	reason: string | null;
}

function ntFormat(n: bigint): string {
	return `NT$ ${(n > BigInt(0) ? n : BigInt(0)).toLocaleString("zh-TW")}`;
}

const NOT_APPLICABLE: CartCouponAvailability = {
	usable: false,
	reason: "本次訂單不適用",
};

export function getCartCouponAvailability(
	coupon: CartAvailableCoupon,
	context: CartCouponAvailabilityContext,
): CartCouponAvailability {
	const now = context.now ?? Date.now();
	const threshold = coupon.thresholdAmountExact;

	if (coupon.claimRequired === true && coupon.claimed === false) {
		return { usable: false, reason: "需先到領券中心領取" };
	}

	if (coupon.starts_at != null && coupon.starts_at > now) {
		return { usable: false, reason: "尚未到可使用時間" };
	}

	if (coupon.expires_at != null && coupon.expires_at < now) {
		return { usable: false, reason: "優惠券已逾期" };
	}

	const orderAmount =
		coupon.applicableStoreId && context.storeAmounts
			? (context.storeAmounts[coupon.applicableStoreId] ?? BigInt(0))
			: context.orderAmount;

	if (orderAmount <= BigInt(0)) {
		return NOT_APPLICABLE;
	}

	if (threshold > orderAmount) {
		return {
			usable: false,
			reason: `再購買 ${ntFormat(threshold - orderAmount)} 即可使用`,
		};
	}

	if (coupon.estimatedDiscount <= BigInt(0)) {
		return NOT_APPLICABLE;
	}

	return { usable: true, reason: null };
}
