import { currentFlavor, type Flavor } from "./flavor";

export interface EnvConfig {
	flavor: Flavor;
	displayName: string;

	gatewayHost: string;

	apiBaseUrl: string;

	publicApi: string;

	appApi: string;

	serverApiBase: string;

	webOrigin: string;

	admOrigin: string;

	apiTimeoutMs: number;

	enableApiLogging: boolean;

	enableDetailedErrors: boolean;

	hawkrAgentEnabled: boolean;

	seoIndexable: boolean;

	googleClientId: string;

	gaId: string;

	mediaBaseUrl: string;

	lineUrl: string;
}

const DEV_GATEWAY_HOST = "http://localhost:8080";

function readGatewayHost(flavor: Flavor): string {
	if (flavor === "dev") return DEV_GATEWAY_HOST;
	for (const raw of [
		process.env.API_BASE_URL,
		process.env.NEXT_PUBLIC_API_BASE_URL,
	]) {
		const value = raw?.trim();
		if (!value) continue;
		try {
			return new URL(value).origin;
		} catch {}
	}
	return "";
}

const DEV_WEB_ORIGIN = "http://localhost:3000";

const DEV_ADM_ORIGIN = "http://localhost:3001";

const DISPLAY_NAME: Record<Flavor, string> = {
	dev: "開發環境",
	prod: "生產環境",
};

const TIMEOUT_MS: Record<Flavor, number> = {
	dev: 30_000,
	prod: 15_000,
};

export interface HomeBootstrapBudget {
	totalMs: number;

	fallbackFloorMs: number;
}

const HOME_BOOTSTRAP_BUDGET: Record<Flavor, HomeBootstrapBudget> = {
	dev: { totalMs: 10_000, fallbackFloorMs: 1_500 },
	prod: { totalMs: 3_500, fallbackFloorMs: 500 },
};

const HOME_SNAPSHOT_DEADLINE_MS: Record<Flavor, number> = {
	dev: 12_000,
	prod: 4_500,
};

export function homeBootstrapBudget(): HomeBootstrapBudget {
	return HOME_BOOTSTRAP_BUDGET[getEnv().flavor];
}

export function homeSnapshotDeadlineMs(): number {
	return HOME_SNAPSHOT_DEADLINE_MS[getEnv().flavor];
}

function pick(envValue: string | undefined, fallback: string): string {
	const trimmed = envValue?.trim();
	return trimmed && trimmed.length > 0 ? trimmed : fallback;
}

export function resolveHawkrAgentEnabled(
	flavor: Flavor,
	raw: string | undefined = process.env.NEXT_PUBLIC_HAWKR_AGENT_ENABLED,
): boolean {
	const normalized = raw?.trim();
	if (normalized === "true") return true;
	if (normalized === "false") return false;
	return flavor === "dev";
}

function readApiBase(flavor: Flavor): string {
	const gatewayHost = readGatewayHost(flavor);
	const fallback =
		process.env.NODE_ENV === "development"
			? "/api/v1"
			: gatewayHost
				? `${gatewayHost}/api/v1`
				: "";
	const base = pick(process.env.NEXT_PUBLIC_API_BASE_URL, fallback);
	return base.replace(/\/$/, "");
}

function parseOrigin(name: string, raw: string): string {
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

function readOriginEnv(
	name: string,
	raw: string | undefined,
	flavor: Flavor,
	devDefault: string,
): string {
	const value = raw?.trim();
	if (value) return parseOrigin(name, value);
	if (flavor === "dev") return devDefault;
	throw new Error(
		`${name} is required for the production flavor: set it to the deployed origin`,
	);
}

function readMediaBaseUrl(): string {
	const raw = (process.env.NEXT_PUBLIC_MEDIA_BASE_URL ?? "").trim();
	return raw ? parseOrigin("NEXT_PUBLIC_MEDIA_BASE_URL", raw) : "";
}

function readLineUrl(): string {
	const raw = (process.env.NEXT_PUBLIC_LINE_URL ?? "").trim();
	if (!raw) return "";
	let url: URL;
	try {
		url = new URL(raw);
	} catch {
		throw new Error(
			"NEXT_PUBLIC_LINE_URL must be an absolute https URL (the LINE add-friend link)",
		);
	}
	if (url.protocol !== "https:" || url.username || url.password) {
		throw new Error(
			"NEXT_PUBLIC_LINE_URL must be an absolute https URL without credentials",
		);
	}
	return url.toString();
}

function assertApiConfigured(
	flavor: Flavor,
	apiBaseUrl: string,
	serverApiBase: string,
	publicApiBase: string | undefined = process.env.NEXT_PUBLIC_API_BASE_URL,
): void {
	if (flavor !== "prod" || typeof window !== "undefined") return;
	if (!apiBaseUrl || !serverApiBase || !publicApiBase?.trim()) {
		throw new Error(
			"API base is not configured for the production flavor: set API_BASE_URL (absolute, e.g. https://api.<your-domain>/api/v1) and NEXT_PUBLIC_API_BASE_URL",
		);
	}
}

function assertApiSameOrigin(
	flavor: Flavor,
	apiBaseUrl: string,
	webOrigin: string,
): void {
	if (flavor !== "prod" || typeof window !== "undefined") return;
	let apiOrigin: string;
	try {
		apiOrigin = new URL(apiBaseUrl, webOrigin).origin;
	} catch {
		throw new Error(
			`NEXT_PUBLIC_API_BASE_URL must be a valid URL (got "${apiBaseUrl}")`,
		);
	}
	if (apiOrigin !== new URL(webOrigin).origin) {
		throw new Error(
			`NEXT_PUBLIC_API_BASE_URL (${apiOrigin}) must be same-origin with NEXT_PUBLIC_WEB_ORIGIN (${webOrigin}) for the production flavor: the browser reaches the API through the web origin`,
		);
	}
}

function buildEnvConfig(flavor: Flavor): EnvConfig {
	const apiBaseUrl = readApiBase(flavor);
	const gatewayHost = readGatewayHost(flavor);
	const serverApiBase = pick(
		process.env.API_BASE_URL,
		gatewayHost ? `${gatewayHost}/api/v1` : "",
	).replace(/\/$/, "");
	assertApiConfigured(flavor, apiBaseUrl, serverApiBase);
	const webOrigin = readOriginEnv(
		"NEXT_PUBLIC_WEB_ORIGIN",
		process.env.NEXT_PUBLIC_WEB_ORIGIN,
		flavor,
		DEV_WEB_ORIGIN,
	);
	assertApiSameOrigin(flavor, apiBaseUrl, webOrigin);
	return {
		flavor,
		displayName: DISPLAY_NAME[flavor],
		gatewayHost,
		apiBaseUrl,
		publicApi: `${apiBaseUrl}/public`,
		appApi: `${apiBaseUrl}/app`,
		webOrigin,
		admOrigin: readOriginEnv(
			"NEXT_PUBLIC_ADM_ORIGIN",
			process.env.NEXT_PUBLIC_ADM_ORIGIN,
			flavor,
			DEV_ADM_ORIGIN,
		),
		apiTimeoutMs: TIMEOUT_MS[flavor],
		enableApiLogging: flavor !== "prod",
		enableDetailedErrors: flavor === "dev",
		hawkrAgentEnabled: resolveHawkrAgentEnabled(flavor),
		seoIndexable:
			flavor === "prod" &&
			process.env.NEXT_PUBLIC_SEO_INDEXABLE?.trim() === "true",
		serverApiBase,
		googleClientId: process.env.NEXT_PUBLIC_GOOGLE_CLIENT_ID ?? "",
		gaId: process.env.NEXT_PUBLIC_GA_MEASUREMENT_ID?.trim() ?? "",
		mediaBaseUrl: readMediaBaseUrl(),
		lineUrl: readLineUrl(),
	};
}

let _cached: EnvConfig | null = null;

export function getEnv(): EnvConfig {
	if (_cached) return _cached;
	_cached = buildEnvConfig(currentFlavor());
	return _cached;
}

export const env: EnvConfig = getEnv();

export function __setEnvForTest(next: EnvConfig | null) {
	_cached = next;
}

export function devOverlaysEnabled(
	nodeEnv: string | undefined = process.env.NODE_ENV,
	devOverlaysSwitch: string | undefined = process.env.NEXT_PUBLIC_DEV_OVERLAYS,
): boolean {
	return nodeEnv === "development" && devOverlaysSwitch !== "off";
}

export const DEV_OVERLAYS_ENABLED: boolean = devOverlaysEnabled();
