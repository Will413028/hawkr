import { skipToken } from "@tanstack/react-query";
import type { AuthStatus } from "./session-state";

export function accountQueryFn<TFn extends (...args: never[]) => unknown>(
	status: AuthStatus,
	fn: TFn,
): TFn | typeof skipToken {
	return status === "signedIn" ? fn : skipToken;
}

export function accountQueryPending(
	status: AuthStatus,
	queryIsPending: boolean,
): boolean {
	if (status === "unknown") return true;
	return status === "signedIn" && queryIsPending;
}
