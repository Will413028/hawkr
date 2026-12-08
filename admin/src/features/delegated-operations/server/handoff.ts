import { hasAsciiControlCharacters } from "../policy";

const HANDOFF_CODE_PATTERN = /^dhof_[A-Za-z0-9_-]{43}$/u;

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

export function isDelegatedHandoffCode(value: unknown): value is string {
	return typeof value === "string" && HANDOFF_CODE_PATTERN.test(value);
}

export function resolveWebOrigin(
	env: Record<string, string | undefined>,
): string | null {
	const raw = env.WEB_ORIGIN?.trim();
	if (!raw) return null;
	let parsed: URL;
	try {
		parsed = new URL(raw);
	} catch {
		return null;
	}
	if (parsed.pathname !== "/" || parsed.search || parsed.hash) return null;
	if (parsed.username || parsed.password) return null;
	if (parsed.protocol === "https:") return parsed.origin;
	return parsed.protocol === "http:" && env.NODE_ENV !== "production"
		? parsed.origin
		: null;
}

export const WEB_ORIGIN = resolveWebOrigin(process.env);

export function buildHandoffLocation(
	webOrigin: string,
	handoffCode: string,
): string {
	return `${webOrigin}/adm/enter?code=${encodeURIComponent(handoffCode)}`;
}

export function isSameOriginSubmission(headers: Headers): boolean {
	const origin = headers.get("origin");
	const host = headers.get("host");
	if (!origin || !host) return false;
	try {
		return new URL(origin).host === host;
	} catch {
		return false;
	}
}
