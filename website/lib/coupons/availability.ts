import type { CartAvailableCoupon } from "@/lib/coupons/repo";

export interface CartCouponAvailabilityContext {
	orderAmount: bigint;
	now?: number;
}

export interface CartCouponAvailability {
	usable: boolean;
	reason: string | null;
}

function ntFormat(n: bigint): string {
	return `NT$ ${(n > BigInt(0) ? n : BigInt(0)).toLocaleString("zh-TW")}`;
}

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

	if (threshold > context.orderAmount) {
		return {
			usable: false,
			reason: `再購買 ${ntFormat(threshold - context.orderAmount)} 即可使用`,
		};
	}

	if (coupon.estimatedDiscount <= BigInt(0)) {
		return { usable: false, reason: "本次訂單不適用" };
	}

	return { usable: true, reason: null };
}
