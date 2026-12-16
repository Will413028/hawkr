function isLoopbackHost(hostname: string): boolean {
	return (
		hostname === "localhost" ||
		hostname === "127.0.0.1" ||
		hostname === "[::1]" ||
		hostname === "::1"
	);
}

function hostnameOf(host: string): string {
	const trimmed = host.trim().toLowerCase();
	if (trimmed.startsWith("[")) {
		const close = trimmed.indexOf("]");
		return close === -1 ? trimmed : trimmed.slice(0, close + 1);
	}
	const colon = trimmed.indexOf(":");
	return colon === -1 ? trimmed : trimmed.slice(0, colon);
}

const VERCEL_DEPLOYMENT_HOST_SUFFIX = ".vercel.app";

export function isVercelDeploymentHost(hostname: string): boolean {
	return hostname.endsWith(VERCEL_DEPLOYMENT_HOST_SUFFIX);
}

export function isCanonicalHost(
	host: string | null | undefined,
	webOrigin: string,
): boolean {
	if (!host) return false;
	const hostname = hostnameOf(host);
	if (!hostname) return false;
	if (isVercelDeploymentHost(hostname)) return false;
	if (isLoopbackHost(hostname)) return true;

	let canonical: string;
	try {
		canonical = new URL(webOrigin).hostname.toLowerCase();
	} catch {
		return false;
	}
	return hostname === canonical || hostname === `www.${canonical}`;
}

export const NOINDEX_HEADER_NAME = "X-Robots-Tag";
export const NOINDEX_HEADER_VALUE = "noindex, nofollow";
