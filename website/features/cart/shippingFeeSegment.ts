import type { ShippingFeePreview } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { minorUnits } from "@/lib/money/minor-units";

export type ShippingFeeSegment =
	| { kind: "amount"; amount: bigint }
	| { kind: "free" }
	| { kind: "pending" }
	| { kind: "notServed" }
	| { kind: "notConfigured" };

export function shippingFeeSegment(
	preview: ShippingFeePreview | undefined,
): ShippingFeeSegment | undefined {
	switch (preview?.fee.case) {
		case "amount": {
			const amount = minorUnits(preview.fee.value);
			return amount > BigInt(0) ? { kind: "amount", amount } : { kind: "free" };
		}
		case "addressRequired":
			return { kind: "pending" };
		case "notServed":
			return { kind: "notServed" };
		case "notConfigured":
			return { kind: "notConfigured" };
		default:
			return undefined;
	}
}
