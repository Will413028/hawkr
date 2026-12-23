export const DELEGATED_SESSION_HEADER = "X-Delegation-Session";

const SESSION_ID_PATTERN = /^[A-Za-z0-9_-]{1,64}$/;

const RESERVED_SEGMENTS: ReadonlySet<string> = new Set(["api", "unavailable"]);

export function isDelegatedSessionId(value: string): boolean {
	return SESSION_ID_PATTERN.test(value) && !RESERVED_SEGMENTS.has(value);
}

export function sessionIdFromPath(pathname: string): string | null {
	const [, area, segment] = pathname.split("/");
	return area === "adm" && segment && isDelegatedSessionId(segment)
		? segment
		: null;
}

export function pageSessionId(): string | null {
	return typeof window === "undefined"
		? null
		: sessionIdFromPath(window.location.pathname);
}
