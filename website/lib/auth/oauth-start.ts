import type { LoginProvider } from "@/lib/api/auth";

export const OAUTH_START_PATH = "/api/auth";

export type LoginErrorKey = "accessDenied" | "unavailable" | "failed";

const LOGIN_ERROR_KEYS: Readonly<Record<string, LoginErrorKey>> = {
	access_denied: "accessDenied",
	unavailable: "unavailable",
	invalid_flow: "failed",
	provider_error: "failed",
	login_failed: "failed",
	login_required: "failed",
};

export function loginErrorKey(
	code: string | null | undefined,
): LoginErrorKey | null {
	if (!code || !Object.hasOwn(LOGIN_ERROR_KEYS, code)) return null;
	return LOGIN_ERROR_KEYS[code];
}

export type LinkErrorKey =
	| { ns: "auth.error"; key: LoginErrorKey }
	| { ns: "auth.linkError"; key: "alreadyLinked" };

export function linkErrorKey(
	code: string | null | undefined,
): LinkErrorKey | null {
	if (code === "identity_already_linked") {
		return { ns: "auth.linkError", key: "alreadyLinked" };
	}
	const key = loginErrorKey(code);
	return key ? { ns: "auth.error", key } : null;
}

export function linkStartUrl(
	provider: LoginProvider,
	returnTo: string,
): string {
	return `${OAUTH_START_PATH}/${provider}/start?${new URLSearchParams({ link: "1", return_to: returnTo })}`;
}

export function oauthStartUrl(
	provider: LoginProvider,
	returnTo: string,
): string {
	return `${OAUTH_START_PATH}/${provider}/start?${new URLSearchParams({ return_to: returnTo })}`;
}

export function parseLoginProvider(
	value: string | null | undefined,
): LoginProvider | null {
	return value === "google" || value === "line" ? value : null;
}
