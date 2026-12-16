export function originOf(value: string | undefined): string {
	try {
		return value?.trim() ? new URL(value.trim()).origin : "";
	} catch {
		return "";
	}
}

export function uniqueOrigins(origins: readonly string[]): string[] {
	return [...new Set(origins.filter(Boolean))];
}

export function parseUploadOrigins(raw: string | undefined): string[] {
	const entries = (raw ?? "").split(/[\s,]+/).filter(Boolean);
	return [
		...new Set(
			entries.map((entry) => {
				const match =
					/^https:\/\/((?:\*\.)?[a-z0-9-]+(?:\.[a-z0-9-]+)+)(:\d+)?\/?$/i.exec(
						entry,
					);
				if (!match) {
					throw new Error(
						`MEDIA_UPLOAD_ORIGINS entry "${entry}" must be an https origin such as https://uploads.example.com or https://*.uploads.example.com`,
					);
				}
				return `https://${match[1].toLowerCase()}${match[2] ?? ""}`;
			}),
		),
	];
}

export interface ContentSecurityPolicyInput {
	appConnectOrigins: readonly string[];

	uploadOrigins: readonly string[];
}

function sources(...parts: ReadonlyArray<string | readonly string[]>): string {
	return parts.flat().filter(Boolean).join(" ");
}

export function buildContentSecurityPolicy(
	input: ContentSecurityPolicyInput,
): string {
	return [
		"default-src 'self'",
		"base-uri 'self'",
		"object-src 'none'",
		"frame-ancestors 'self'",
		"form-action 'self' https:",
		sources(
			"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' 'report-sample'",
			"https://www.googletagmanager.com https://www.gstatic.com https://www.google.com https://apis.google.com https://accounts.google.com https://connect-js.stripe.com https://js.stripe.com",
		),
		"style-src 'self' 'unsafe-inline' https://accounts.google.com",
		"style-src-elem 'self' 'unsafe-inline' https://accounts.google.com",
		"img-src 'self' data: blob: https:",
		"font-src 'self' data:",
		sources(
			"connect-src 'self'",
			input.appConnectOrigins,
			input.uploadOrigins,
			"https://www.googletagmanager.com https://*.google-analytics.com https://analytics.google.com https://*.analytics.google.com https://stats.g.doubleclick.net https://*.googleapis.com https://www.google.com https://*.gstatic.com https://accounts.google.com https://api.stripe.com",
		),
		"frame-src 'self' https://accounts.google.com https://apis.google.com https://connect-js.stripe.com https://js.stripe.com https://hooks.stripe.com",
		"worker-src 'self' blob:",
		"manifest-src 'self'",
		"report-uri /api/csp-report",
	].join("; ");
}
