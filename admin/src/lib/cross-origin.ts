const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

export function isCrossOriginWrite(
	method: string,
	headers: Headers,
	ownOrigin: string,
): boolean {
	if (SAFE_METHODS.has(method.toUpperCase())) return false;
	const site = headers.get("sec-fetch-site");
	if (site !== null) return site !== "same-origin" && site !== "none";
	const origin = headers.get("origin");
	if (origin !== null) return origin !== ownOrigin;
	return false;
}
