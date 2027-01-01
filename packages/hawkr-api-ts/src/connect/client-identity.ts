import type { Interceptor } from "@connectrpc/connect";

export const CLIENT_HEADER = "X-Hawkr-Client";

export type ClientName = "web" | "web-server" | "admin";

const UNVERSIONED = "dev";
const VERSION_LENGTH = 9;
const VERSION_PATTERN = /^[0-9A-Za-z.+-]+$/;

export function clientIdentityHeaders(
	name: ClientName,
	version: string,
): Record<string, string> {
	return { [CLIENT_HEADER]: `${name}/${version}` };
}

export function clientIdentityInterceptor(
	headers: () => Record<string, string>,
): Interceptor {
	return (next) => (req) => {
		for (const [name, value] of Object.entries(headers())) {
			req.header.set(name, value);
		}
		return next(req);
	};
}

export function resolveAppVersion(
	env: Record<string, string | undefined>,
	production: boolean,
): string {
	const raw = env.APP_VERSION?.trim() || env.VERCEL_GIT_COMMIT_SHA?.trim();
	if (!raw) {
		if (!production) return UNVERSIONED;
		throw new Error(
			"APP_VERSION (or VERCEL_GIT_COMMIT_SHA) is required for a production build: set it to the git commit being built",
		);
	}
	const version = raw.slice(0, VERSION_LENGTH);
	if (!VERSION_PATTERN.test(version)) {
		throw new Error(
			`APP_VERSION must use only letters, digits, ".", "+" and "-" (got "${version}")`,
		);
	}
	return version;
}
