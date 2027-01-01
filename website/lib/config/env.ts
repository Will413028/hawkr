import { currentFlavor, type Flavor } from "./flavor";
import { parseOrigin } from "./origin";

export interface EnvConfig {
	flavor: Flavor;
	displayName: string;

	apiOrigin: string;

	apiBaseUrl: string;

	serverApiBase: string;

	webOrigin: string;

	admOrigin: string;

	apiTimeoutMs: number;

	enableDetailedErrors: boolean;

	hawkrAgentEnabled: boolean;

	seoIndexable: boolean;

	googleClientId: string;

	gaId: string;

	mediaBaseUrl: string;

	lineUrl: string;
}

const DEV_API_ORIGIN = "http://localhost:8080";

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

function readOptionalOrigin(name: string, raw: string | undefined): string {
	const value = raw?.trim();
	return value ? parseOrigin(name, value) : "";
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
	return readOptionalOrigin(
		"NEXT_PUBLIC_MEDIA_BASE_URL",
		process.env.NEXT_PUBLIC_MEDIA_BASE_URL,
	);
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

function assertApiConfigured(flavor: Flavor, publicOrigin: string): void {
	if (flavor !== "prod" || typeof window !== "undefined") return;
	if (!publicOrigin) {
		throw new Error(
			"API base is not configured for the production flavor: set API_BASE_URL (e.g. https://api.<your-domain>) and NEXT_PUBLIC_API_BASE_URL",
		);
	}
}

function assertApiSameOrigin(
	flavor: Flavor,
	apiBaseUrl: string,
	webOrigin: string,
): void {
	if (flavor !== "prod" || typeof window !== "undefined") return;
	if (apiBaseUrl !== webOrigin) {
		throw new Error(
			`NEXT_PUBLIC_API_BASE_URL (${apiBaseUrl}) must be same-origin with NEXT_PUBLIC_WEB_ORIGIN (${webOrigin}) for the production flavor: the browser reaches the API through the web origin`,
		);
	}
}

function buildEnvConfig(flavor: Flavor): EnvConfig {
	const serverOrigin = readOptionalOrigin(
		"API_BASE_URL",
		process.env.API_BASE_URL,
	);
	const publicOrigin = readOptionalOrigin(
		"NEXT_PUBLIC_API_BASE_URL",
		process.env.NEXT_PUBLIC_API_BASE_URL,
	);
	const apiOrigin =
		flavor === "dev" ? DEV_API_ORIGIN : serverOrigin || publicOrigin;
	const apiBaseUrl =
		publicOrigin || (process.env.NODE_ENV === "development" ? "" : apiOrigin);
	const serverApiBase = serverOrigin || apiOrigin;
	assertApiConfigured(flavor, publicOrigin);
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
		apiOrigin,
		apiBaseUrl,
		webOrigin,
		admOrigin: readOriginEnv(
			"NEXT_PUBLIC_ADM_ORIGIN",
			process.env.NEXT_PUBLIC_ADM_ORIGIN,
			flavor,
			DEV_ADM_ORIGIN,
		),
		apiTimeoutMs: TIMEOUT_MS[flavor],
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
