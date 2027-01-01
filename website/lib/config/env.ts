import { currentFlavor, type Flavor } from "./flavor";
import { parseOrigin } from "./origin";

export interface EnvConfig {
	flavor: Flavor;
	displayName: string;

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

function readServerApiBase(flavor: Flavor): string {
	const value = readOptionalOrigin("API_BASE_URL", process.env.API_BASE_URL);
	if (value) return value;
	if (flavor === "dev") return DEV_API_ORIGIN;
	if (typeof window !== "undefined") return "";
	throw new Error(
		"API_BASE_URL is required for the production flavor: set it to the API origin (e.g. https://api.<your-domain>)",
	);
}

function buildEnvConfig(flavor: Flavor): EnvConfig {
	const serverApiBase = readServerApiBase(flavor);
	const webOrigin = readOriginEnv(
		"NEXT_PUBLIC_WEB_ORIGIN",
		process.env.NEXT_PUBLIC_WEB_ORIGIN,
		flavor,
		DEV_WEB_ORIGIN,
	);
	return {
		flavor,
		displayName: DISPLAY_NAME[flavor],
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
