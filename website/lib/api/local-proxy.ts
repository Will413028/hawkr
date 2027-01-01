import { parseOrigin } from "../config/origin";

const DEV_API_ORIGIN = "http://localhost:8080";

interface ApiProxyEnvironment {
	NODE_ENV?: string;
	API_BASE_URL?: string;
	PLAYWRIGHT_E2E_API_PROXY?: string;
}

function isLoopbackHostname(hostname: string): boolean {
	return (
		hostname === "localhost" ||
		hostname === "127.0.0.1" ||
		hostname === "::1" ||
		hostname === "[::1]"
	);
}

export function isLocalApiProxyEnabled(
	requestUrl: string,
	env: ApiProxyEnvironment = process.env,
): boolean {
	if (env.NODE_ENV === "development") return true;
	if (env.NODE_ENV !== "production") return false;
	if (env.PLAYWRIGHT_E2E_API_PROXY !== "1") return false;

	try {
		return isLoopbackHostname(new URL(requestUrl).hostname.toLowerCase());
	} catch {
		return false;
	}
}

const PROXY_ROUTES = {
	connect: { source: "/api/connect", upstream: "" },
	auth: { source: "/api/auth", upstream: "/api/auth" },
	files: { source: "/api/files", upstream: "/api/files" },
} as const;

function proxyTarget(
	route: (typeof PROXY_ROUTES)[keyof typeof PROXY_ROUTES],
	requestUrl: string,
	apiBaseUrl: string,
): string {
	const incoming = new URL(requestUrl);
	const origin = parseOrigin("API_BASE_URL", apiBaseUrl);
	const suffix = incoming.pathname.slice(route.source.length);
	const upstream = new URL(`${origin}${route.upstream}${suffix}`);
	upstream.search = incoming.search;
	return upstream.toString();
}

export function connectProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_API_ORIGIN,
): string {
	return proxyTarget(PROXY_ROUTES.connect, requestUrl, apiBaseUrl);
}

export function authProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_API_ORIGIN,
): string {
	return proxyTarget(PROXY_ROUTES.auth, requestUrl, apiBaseUrl);
}

export function filesProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_API_ORIGIN,
): string {
	return proxyTarget(PROXY_ROUTES.files, requestUrl, apiBaseUrl);
}

export function isLocalApiProxyBuild(
	env: Pick<
		ApiProxyEnvironment,
		"NODE_ENV" | "PLAYWRIGHT_E2E_API_PROXY"
	> = process.env,
): boolean {
	return env.NODE_ENV === "development" || env.PLAYWRIGHT_E2E_API_PROXY === "1";
}

export function apiProxyRewrites(
	env: ApiProxyEnvironment = process.env,
): { source: string; destination: string }[] {
	if (isLocalApiProxyBuild(env)) return [];
	const raw = env.API_BASE_URL?.trim();
	if (!raw) {
		throw new Error(
			"API_BASE_URL must be an absolute http(s) origin (e.g. https://api.<your-domain>) for the /api rewrites",
		);
	}
	const origin = parseOrigin("API_BASE_URL", raw);
	return Object.values(PROXY_ROUTES).map((route) => ({
		source: `${route.source}/:path*`,
		destination: `${origin}${route.upstream}/:path*`,
	}));
}

export async function passThroughToUpstream(
	req: Request,
	target: string,
): Promise<Response> {
	const headers = new Headers();
	for (const [k, v] of req.headers.entries()) {
		const lk = k.toLowerCase();
		if (lk === "host" || lk.startsWith("x-nextjs-")) continue;
		headers.set(k, v);
	}
	let upstream: Response;
	try {
		upstream = await fetch(target, {
			method: req.method,
			headers,
			body:
				req.method === "GET" || req.method === "HEAD"
					? undefined
					: await req.arrayBuffer(),
			redirect: "manual",
			signal: req.signal,
		});
	} catch {
		return new Response("upstream unreachable", { status: 502 });
	}
	const respHeaders = new Headers(upstream.headers);
	respHeaders.delete("content-encoding");
	respHeaders.delete("transfer-encoding");
	respHeaders.delete("content-length");
	const setCookies = upstream.headers.getSetCookie();
	respHeaders.delete("set-cookie");
	for (const cookie of setCookies) respHeaders.append("set-cookie", cookie);
	return new Response(upstream.body, {
		status: upstream.status,
		headers: respHeaders,
	});
}
