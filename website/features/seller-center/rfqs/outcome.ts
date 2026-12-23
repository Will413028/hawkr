import { Code, ConnectError } from "@connectrpc/connect";
import {
	classifyError,
	type DefaultErrorText,
	factsFromError,
} from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";

const UNKNOWN_OUTCOME: readonly Code[] = [
	Code.Canceled,
	Code.Unknown,
	Code.DeadlineExceeded,
	Code.Internal,
	Code.Unavailable,
	Code.DataLoss,
];

export function isUnknownOutcome(error: unknown): boolean {
	return UNKNOWN_OUTCOME.includes(ConnectError.from(error).code);
}

const CLOSED_AFTER_REPLAY_CHECK: readonly ErrorReason[] = [
	ErrorReason.RFQ_DECLINED_BY_SELLER,
	ErrorReason.RFQ_REQUESTER_DELETED,
	ErrorReason.RFQ_REQUEST_CLOSED,
	ErrorReason.RFQ_RESPONSE_DEADLINE_PASSED,
	ErrorReason.RFQ_CHECKOUT_ALREADY_ACTIVE,
	ErrorReason.RFQ_REQUEST_CHANGED,
];

export function provesNotApplied(
	error: unknown,
	defaults: DefaultErrorText,
): boolean {
	const failure = submitError(error, defaults);
	if (failure.kind === "conflict") return true;
	if (failure.kind === "fields") {
		const fields = Object.keys(failure.fields);
		return (
			fields.length > 0 &&
			fields.every(
				(field) => field.startsWith("quote.") && field !== "quote.total_amount",
			)
		);
	}
	const { reason } = classifyError(factsFromError(ConnectError.from(error)));
	return reason !== undefined && CLOSED_AFTER_REPLAY_CHECK.includes(reason);
}
