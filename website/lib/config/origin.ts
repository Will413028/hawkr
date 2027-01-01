export function parseOrigin(name: string, raw: string): string {
	let parsed: URL;
	try {
		parsed = new URL(raw);
	} catch {
		throw new Error(
			`${name} must be an absolute http(s) origin (got "${raw}")`,
		);
	}
	const authorityStart = raw.indexOf("://");
	const pathStart =
		authorityStart >= 0 ? raw.indexOf("/", authorityStart + 3) : -1;
	const hasOnlyOptionalRootPath =
		pathStart === -1 || pathStart === raw.length - 1;
	if (
		(parsed.protocol !== "https:" && parsed.protocol !== "http:") ||
		parsed.username ||
		parsed.password ||
		parsed.pathname !== "/" ||
		parsed.search ||
		parsed.hash ||
		raw.includes("?") ||
		raw.includes("#") ||
		!hasOnlyOptionalRootPath
	) {
		throw new Error(
			`${name} must be a credential-free http(s) origin without path, query or fragment (got "${raw}")`,
		);
	}
	return parsed.origin;
}
