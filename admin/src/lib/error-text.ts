import { ConnectError } from "@connectrpc/connect";
import { errorText, isNoResponse } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";

export function errorMessage(err: unknown): string {
	return errorText(err, defaultErrorTextZhTW);
}

export function connectErrorText(caught: unknown, fallback: string): string {
	if (isNoResponse(caught)) return fallback;
	if (caught instanceof Error && !(caught instanceof ConnectError)) {
		return caught.message || fallback;
	}
	const failure = submitError(caught, defaultErrorTextZhTW);
	return failure.kind === "message" ? failure.message : errorMessage(caught);
}
