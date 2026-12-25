import type { AuthStatus } from "@/lib/auth/session-state";
import { stripLocale } from "@/lib/intl/paths";

export const EARNINGS_PATH = "/seller-center/earnings";
export const EARNINGS_STORE_PARAM = "store";

export function isStorelessEarnings(
	pathname: string,
	status: AuthStatus,
	hasSeller: boolean,
): boolean {
	return (
		stripLocale(pathname) === EARNINGS_PATH &&
		(status === "signedIn" || status === "guest") &&
		!hasSeller
	);
}
