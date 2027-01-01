const LOCAL_BACKEND = "http://localhost:8080";

export function resolveBackendBaseUrl(
	env: Record<string, string | undefined>,
): string {
	const raw = env.BACKEND_BASE_URL?.trim();
	if (!raw) return LOCAL_BACKEND;
	const url = URL.canParse(raw) ? new URL(raw) : null;
	const bare =
		url !== null &&
		(url.protocol === "https:" || url.protocol === "http:") &&
		url.href === `${url.origin}/` &&
		!raw.includes("?") &&
		!raw.includes("#");
	if (!bare) {
		throw new Error(
			`BACKEND_BASE_URL must be a credential-free http(s) origin without path, query or fragment (got "${raw}")`,
		);
	}
	return url.origin;
}

export const BACKEND_BASE_URL = resolveBackendBaseUrl(process.env);
