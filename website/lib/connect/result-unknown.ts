import { Code, ConnectError } from "@connectrpc/connect";
import { isNoResponse } from "@hawkr/api/connect/errors";

const UNKNOWN_CODES: ReadonlySet<Code> = new Set([
	Code.Canceled,
	Code.Unknown,
	Code.DeadlineExceeded,
	Code.Unavailable,
]);

export function isResultUnknown(err: unknown): boolean {
	return isNoResponse(err) || UNKNOWN_CODES.has(ConnectError.from(err).code);
}
