import { Code, ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";

export interface CheckoutFailure {
	reason: ErrorReason | undefined;
	metadata: Readonly<Record<string, string>>;
	rejected: boolean;
	removeVoucher: boolean;
	storeId: string | undefined;
}

const STORE_REASONS: readonly (ErrorReason | undefined)[] = [
	ErrorReason.DESTINATION_NOT_SERVED,
	ErrorReason.SHIPPING_FEE_NOT_CONFIGURED,
];

const UNKNOWN_OUTCOME: readonly Code[] = [
	Code.Canceled,
	Code.Unknown,
	Code.DeadlineExceeded,
	Code.Internal,
	Code.Unavailable,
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
		removeVoucher: decision.reason === ErrorReason.CHECKOUT_VOUCHER_UNAVAILABLE,
	};
}
