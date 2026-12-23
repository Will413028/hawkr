import { Code, ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";

export interface CheckoutFailure {
	reason: ErrorReason | undefined;
	metadata: Readonly<Record<string, string>>;
	rejected: boolean;
	turnedAway: boolean;
	removeVoucher: boolean;
	storeId: string | undefined;
}

const STORE_REASONS: readonly (ErrorReason | undefined)[] = [
	ErrorReason.DESTINATION_NOT_SERVED,
	ErrorReason.SHIPPING_FEE_NOT_CONFIGURED,
];

const VOUCHER_REASONS: readonly (ErrorReason | undefined)[] = [
	ErrorReason.CHECKOUT_VOUCHER_UNAVAILABLE,
	ErrorReason.COUPON_CAMPAIGN_NOT_ACTIVE,
	ErrorReason.COUPON_OUTSIDE_WINDOW,
	ErrorReason.COUPON_NOT_ELIGIBLE,
	ErrorReason.COUPON_STORE_SUSPENDED,
	ErrorReason.COUPON_ISSUE_LIMIT_REACHED,
	ErrorReason.COUPON_QUOTA_EXCEEDED,
	ErrorReason.COUPON_STORE_NOT_FOUND,
	ErrorReason.COUPON_STORE_NOT_PUBLIC,
];

const UNKNOWN_OUTCOME: readonly Code[] = [
	Code.Canceled,
	Code.Unknown,
	Code.DeadlineExceeded,
	Code.Internal,
	Code.Unavailable,
];

const TURNED_AWAY: readonly Code[] = [
	Code.Unauthenticated,
	Code.PermissionDenied,
	Code.ResourceExhausted,
];

export function checkoutFailure(err: unknown): CheckoutFailure {
	const error = ConnectError.from(err);
	const decision = classifyError(factsFromError(error));
	return {
		reason: decision.reason,
		metadata: decision.metadata ?? {},
		storeId: STORE_REASONS.includes(decision.reason)
			? decision.metadata?.storeId || undefined
			: undefined,
		rejected: !UNKNOWN_OUTCOME.includes(error.code),
		turnedAway: TURNED_AWAY.includes(error.code),
		removeVoucher: VOUCHER_REASONS.includes(decision.reason),
	};
}
