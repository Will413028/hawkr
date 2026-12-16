const DEV_GATEWAY_BASE = "http://localhost:8080/api/v1";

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

interface UpstreamParts {
	origin: string;
	apiPath: string;
	rootPath: string;
}

function upstreamParts(apiBaseUrl: string): UpstreamParts {
	const base = new URL(apiBaseUrl);
	const apiPath = base.pathname.replace(/\/+$/, "");
	return {
		origin: base.origin,
		apiPath,
		rootPath: apiPath.replace(/\/api\/v1$/, ""),
	};
}

const PROXY_ROUTES = {
	connect: {
		source: "/api/connect",
		upstream: (p: UpstreamParts) => p.rootPath,
	},
	auth: { source: "/api/auth", upstream: () => "/api/auth" },
	files: { source: "/api/files", upstream: () => "/api/files" },
	api: { source: "/api/v1", upstream: (p: UpstreamParts) => p.apiPath },
} as const;

function proxyTarget(
	route: (typeof PROXY_ROUTES)[keyof typeof PROXY_ROUTES],
	requestUrl: string,
	apiBaseUrl: string,
): string {
	const incoming = new URL(requestUrl);
	const parts = upstreamParts(apiBaseUrl);
	const suffix = incoming.pathname.slice(route.source.length);
	const upstream = new URL(`${route.upstream(parts)}${suffix}`, parts.origin);
	upstream.search = incoming.search;
	return upstream.toString();
}

export function apiProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_GATEWAY_BASE,
): string {
	return proxyTarget(PROXY_ROUTES.api, requestUrl, apiBaseUrl);
}

export function connectProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_GATEWAY_BASE,
): string {
	return proxyTarget(PROXY_ROUTES.connect, requestUrl, apiBaseUrl);
}

export function authProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_GATEWAY_BASE,
): string {
	return proxyTarget(PROXY_ROUTES.auth, requestUrl, apiBaseUrl);
}

export function filesProxyTarget(
	requestUrl: string,
	apiBaseUrl = process.env.API_BASE_URL || DEV_GATEWAY_BASE,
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
	let parts: UpstreamParts;
	try {
		if (!raw) throw new Error("unset");
		const base = new URL(raw);
		if (base.protocol !== "https:" && base.protocol !== "http:") {
			throw new Error("not http(s)");
		}
		parts = upstreamParts(raw);
	} catch {
		throw new Error(
			`API_BASE_URL must be an absolute http(s) URL (e.g. https://api.<your-domain>/api/v1) for the /api rewrites (got "${raw ?? ""}")`,
		);
	}
	return Object.values(PROXY_ROUTES).map((route) => ({
		source: `${route.source}/:path*`,
		destination: `${parts.origin}${route.upstream(parts)}/:path*`,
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
