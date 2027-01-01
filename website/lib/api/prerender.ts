export function prerenderSafe<T>(fallback: T): (err: unknown) => T {
	return (err: unknown): T => {
		if (process.env.NEXT_PHASE === "phase-production-build") {
			console.warn("[prerenderSafe] soft-fail during build:", err);
			return fallback;
		}
		if (process.env.NODE_ENV !== "production") return fallback;
		throw err;
	};
}
