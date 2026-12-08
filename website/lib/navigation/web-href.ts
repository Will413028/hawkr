export interface NormalizeWebHrefOptions {
	allowExternal?: boolean;

	allowInsecureHttp?: boolean;
}

const INTERNAL_BASE = "https://hawkr.invalid";

export function normalizeWebHref(
	value: unknown,
	options: NormalizeWebHrefOptions = {},
): string | undefined {
	const candidate = typeof value === "string" ? value.trim() : "";
	if (!candidate) return undefined;
	for (let index = 0; index < candidate.length; index++) {
		const code = candidate.charCodeAt(index);
		if (code <= 0x1f || code === 0x7f) return undefined;
	}

	if (candidate.startsWith("/")) {
		if (/^\/[\\/]/.test(candidate) || candidate.includes("\\")) {
			return undefined;
		}
		try {
			const url = new URL(candidate, INTERNAL_BASE);
			if (url.origin !== INTERNAL_BASE) return undefined;
			return `${url.pathname}${url.search}${url.hash}`;
		} catch {
			return undefined;
		}
	}

	if (!options.allowExternal) return undefined;
	try {
		const url = new URL(candidate);
		if (url.protocol === "https:") return url.toString();
		if (options.allowInsecureHttp && url.protocol === "http:") {
			return url.toString();
		}
	} catch {}
	return undefined;
}
