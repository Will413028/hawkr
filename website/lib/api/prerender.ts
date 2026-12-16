import { ApiClientError } from "./client";

const RETRY_LATER = new Set([408, 425, 429]);

export function prerenderSafe<T>(fallback: T): (err: unknown) => T {
	return (err: unknown): T => {
		if (process.env.NEXT_PHASE === "phase-production-build") {
			console.warn("[prerenderSafe] soft-fail during build:", err);
			return fallback;
		}
		if (
			err instanceof ApiClientError &&
			err.status < 500 &&
			!RETRY_LATER.has(err.status)
		) {
			return fallback;
		}
		if (process.env.NODE_ENV !== "production") return fallback;
		throw err;
	};
}
