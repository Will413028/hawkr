import { Code, ConnectError } from "@connectrpc/connect";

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
