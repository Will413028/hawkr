const MAX_PATH_DECODE_PASSES = 16;

const GENERIC_BFF_FORWARDED_HEADERS = new Set([
	"accept",
	"accept-language",
	"baggage",
	"connect-protocol-version",
	"connect-timeout-ms",
	"content-type",
	"idempotency-key",
	"if-match",
	"if-none-match",
	"range",
	"sentry-trace",
	"traceparent",
	"tracestate",
	"x-hawkr-client",
]);

export function isAllowedGenericBffRequestHeader(name: string): boolean {
	return GENERIC_BFF_FORWARDED_HEADERS.has(name.toLowerCase());
}

export function encodeGenericBffPath(path: string[]): string {
	return path.map(encodeURIComponent).join("/");
}

function hasUnsafeProxyPathCharacter(segment: string): boolean {
	for (const character of segment) {
		const code = character.charCodeAt(0);
		if (code <= 32 || code === 127 || "\\/?#".includes(character)) return true;
	}
	return false;
}

export function isUnsafeProxyPath(path: string[]): boolean {
	return path.some((rawSegment) => {
		let segment = rawSegment;
		let stable = false;
		for (let pass = 0; pass < MAX_PATH_DECODE_PASSES; pass += 1) {
			try {
				const decoded = decodeURIComponent(segment);
				if (decoded === segment) {
					stable = true;
					break;
				}
				segment = decoded;
			} catch {
				return true;
			}
		}
		return (
			!stable ||
			segment === "." ||
			segment === ".." ||
			hasUnsafeProxyPathCharacter(segment)
		);
	});
}
