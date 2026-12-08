import { Code, ConnectError } from "@connectrpc/connect";
import * as Sentry from "@sentry/nextjs";
import {
	CancelledError,
	MutationCache,
	QueryCache,
	QueryClient,
} from "@tanstack/react-query";

const CONNECT_NOT_REPORTED = new Set([
	Code.Canceled,
	Code.Unauthenticated,
	Code.PermissionDenied,
	Code.Unknown,
	Code.Internal,
	Code.DataLoss,
	Code.Unavailable,
	Code.DeadlineExceeded,
	Code.Unimplemented,
]);

declare module "@tanstack/react-query" {
	interface Register {
		queryMeta: { isExpectedError?: (error: unknown) => boolean };
		mutationMeta: { isExpectedError?: (error: unknown) => boolean };
	}
}

const DATA_LAYER_DEDUP_MS = 60_000;
const recentDataLayerErrors = new Map<string, number>();

function reportDataLayerError(
	error: unknown,
	domain: string,
	kind: string,
	meta: { isExpectedError?: (error: unknown) => boolean } | undefined,
) {
	if (!(error instanceof Error)) return;
	if (error instanceof CancelledError) return;
	if (error.name === "UnauthorizedError" || error.name === "AbortError") return;
	if (meta?.isExpectedError?.(error)) return;
	if (error instanceof ConnectError) {
		if (CONNECT_NOT_REPORTED.has(error.code)) return;
		reportOnce(
			error,
			["data-layer", kind, domain, "connect", Code[error.code]],
			{
				query_domain: domain,
				data_layer_kind: kind,
			},
		);
		return;
	}
	const status = (error as { status?: number }).status;
	if (typeof status === "number") {
		if (status >= 500 || status === 401 || status === 403) return;
	}
	const code = (error as { code?: number }).code;
	const fingerprint = [
		"data-layer",
		kind,
		domain,
		typeof status === "number" ? String(status) : error.name,
		code != null ? String(code) : "no-code",
	];

	reportOnce(error, fingerprint, {
		query_domain: domain,
		data_layer_kind: kind,
	});
}

function reportOnce(
	error: Error,
	fingerprint: string[],
	tags: Record<string, string>,
) {
	const dedupeKey = fingerprint.join(":");
	const now = Date.now();
	const lastSeen = recentDataLayerErrors.get(dedupeKey);
	if (lastSeen !== undefined && now - lastSeen < DATA_LAYER_DEDUP_MS) return;
	recentDataLayerErrors.set(dedupeKey, now);
	if (recentDataLayerErrors.size > 200) {
		for (const [candidate, timestamp] of recentDataLayerErrors) {
			if (now - timestamp >= DATA_LAYER_DEDUP_MS)
				recentDataLayerErrors.delete(candidate);
		}
	}

	Sentry.captureException(error, { fingerprint, tags });
}

export function createAppQueryClient() {
	return new QueryClient({
		queryCache: new QueryCache({
			onError: (error, query) => {
				reportDataLayerError(
					error,
					String(query.queryKey[0] ?? "?"),
					"query",
					query.meta,
				);
			},
		}),
		mutationCache: new MutationCache({
			onError: (error, _variables, _context, mutation) => {
				const key = mutation.options.mutationKey?.[0];
				reportDataLayerError(
					error,
					String(key ?? "unkeyed"),
					"mutation",
					mutation.meta,
				);
			},
		}),
		defaultOptions: {
			queries: {
				refetchOnWindowFocus: false,
				retry: false,
				staleTime: 30_000,
			},
			mutations: {
				retry: false,
			},
		},
	});
}
