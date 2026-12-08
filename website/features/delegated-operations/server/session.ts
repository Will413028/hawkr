import { DELEGATED_OPERATION_MAX_TTL_SECONDS } from "../state/session";

export const PRODUCTION_DELEGATED_COOKIE_NAME =
	"__Secure-hk_delegated_operation" as const;
export const LOCAL_DELEGATED_COOKIE_NAME = "hk_delegated_operation" as const;
export const DELEGATED_COOKIE_NAMES = [
	PRODUCTION_DELEGATED_COOKIE_NAME,
	LOCAL_DELEGATED_COOKIE_NAME,
] as const;

export const DELEGATED_COOKIE_PATH = "/adm" as const;

type CookieGetter = { get(name: string): { value: string } | undefined };

export interface DelegatedCookieOptions {
	httpOnly: true;
	secure: boolean;
	sameSite: "lax";
	path: typeof DELEGATED_COOKIE_PATH;
	maxAge: number;
}

export function getDelegatedCookieName(
	nodeEnv: string | undefined = process.env.NODE_ENV,
): (typeof DELEGATED_COOKIE_NAMES)[number] {
	return nodeEnv === "production"
		? PRODUCTION_DELEGATED_COOKIE_NAME
		: LOCAL_DELEGATED_COOKIE_NAME;
}

export function readDelegatedCookie(
	store: CookieGetter,
	nodeEnv: string | undefined = process.env.NODE_ENV,
): { name: (typeof DELEGATED_COOKIE_NAMES)[number]; value: string } | null {
	const name = getDelegatedCookieName(nodeEnv);
	const value = store.get(name)?.value;
	return isSafeOperationCredential(value) ? { name, value } : null;
}

function hasAsciiControlCharacters(value: string): boolean {
	for (let index = 0; index < value.length; index += 1) {
		const code = value.charCodeAt(index);
		if (code < 0x20 || code === 0x7f) return true;
	}
	return false;
}

export function isSafeOperationCredential(value: unknown): value is string {
	return (
		typeof value === "string" &&
		value.length >= 16 &&
		value.length <= 8192 &&
		!hasAsciiControlCharacters(value) &&
		!value.includes(" ") &&
		!value.includes(";") &&
		!value.includes(",")
	);
}

export function parseDelegatedExpiry(value: unknown): string | null {
	if (
		typeof value !== "string" ||
		!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?Z$/u.test(value)
	) {
		return null;
	}
	const epoch = Date.parse(value);
	if (!Number.isFinite(epoch)) return null;
	const canonicalInput = value.includes(".")
		? value.replace(
				/\.(\d{1,3})Z$/u,
				(_match, fraction: string) => `.${fraction.padEnd(3, "0")}Z`,
			)
		: value.replace(/Z$/u, ".000Z");
	return new Date(epoch).toISOString() === canonicalInput ? value : null;
}

export const DELEGATED_COOKIE_EXPIRY_GRACE_SECONDS = 60;

export function createDelegatedCookieOptions(
	expiresAt: string,
	now: number = Date.now(),
	nodeEnv: string | undefined = process.env.NODE_ENV,
	maxAgeSeconds: number = DELEGATED_OPERATION_MAX_TTL_SECONDS,
): DelegatedCookieOptions | null {
	if (
		!parseDelegatedExpiry(expiresAt) ||
		!Number.isFinite(now) ||
		!Number.isSafeInteger(maxAgeSeconds) ||
		maxAgeSeconds <= 0 ||
		maxAgeSeconds > DELEGATED_OPERATION_MAX_TTL_SECONDS
	) {
		return null;
	}
	const remaining = Math.ceil((Date.parse(expiresAt) - now) / 1000);
	if (remaining <= 0) return null;
	return {
		httpOnly: true,
		secure: nodeEnv === "production",
		sameSite: "lax",
		path: DELEGATED_COOKIE_PATH,
		maxAge:
			Math.min(remaining, maxAgeSeconds, DELEGATED_OPERATION_MAX_TTL_SECONDS) +
			DELEGATED_COOKIE_EXPIRY_GRACE_SECONDS,
	};
}

export function clearDelegatedCookieOptions(
	nodeEnv: string | undefined = process.env.NODE_ENV,
): DelegatedCookieOptions {
	return {
		httpOnly: true,
		secure: nodeEnv === "production",
		sameSite: "lax",
		path: DELEGATED_COOKIE_PATH,
		maxAge: 0,
	};
}

const TERMINAL_BIZ_CODES = new Set([9270, 9271, 9272, 9277]);

export function isDelegatedEndProven(
	status: number,
	payload: unknown,
): boolean {
	if (status === 204) return true;
	if (typeof payload !== "object" || payload === null) return false;
	const envelope = payload as Record<string, unknown>;
	if (status === 200 && envelope.code === 0) {
		const data = envelope.data;
		return (
			typeof data === "object" &&
			data !== null &&
			(data as Record<string, unknown>).ended === true
		);
	}
	return (
		typeof envelope.code === "number" && TERMINAL_BIZ_CODES.has(envelope.code)
	);
}

export function serializeDelegatedCookie(
	name: (typeof DELEGATED_COOKIE_NAMES)[number],
	value: string,
	options: DelegatedCookieOptions,
): string {
	const parts = [
		`${name}=${value}`,
		`Path=${options.path}`,
		`Max-Age=${options.maxAge}`,
		"HttpOnly",
		"SameSite=Lax",
	];
	if (options.secure) parts.push("Secure");
	return parts.join("; ");
}
