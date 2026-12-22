import {
	ApiClientError,
	type ApiEnvelope,
	type AuthedFetchOptions,
} from "./client";
import {
	DELEGATED_SESSION_HEADER,
	pageSessionId,
} from "./delegated-session-id";
import { parseJsonSafe } from "./json";

export const DELEGATED_BFF_PREFIX = "/adm/api";

const DEFAULT_TIMEOUT_MS = 20_000;

const UNSAFE = new Set(["POST", "PUT", "PATCH", "DELETE"]);

export interface DelegatedFetchOptions extends AuthedFetchOptions {
	idempotencyKey?: string;
}

export type RepoFetcher = <T = unknown>(
	path: string,
	opts?: DelegatedFetchOptions,
) => Promise<ApiEnvelope<T>>;

export interface DelegatedMutationMeta {
	expectedVersion?: string;
}

function normalizePath(path: string): string {
	return path.startsWith("/") ? path : `/${path}`;
}

function appendQuery(
	url: string,
	query?: DelegatedFetchOptions["query"],
): string {
	if (!query) return url;
	const usp = new URLSearchParams();
	for (const [key, value] of Object.entries(query)) {
		if (value == null) continue;
		usp.set(key, String(value));
	}
	const qs = usp.toString();
	if (!qs) return url;
	return url.includes("?") ? `${url}&${qs}` : `${url}?${qs}`;
}

function composeSignals(
	caller: AbortSignal | null | undefined,
	timeout: AbortSignal,
): AbortSignal {
	return caller ? AbortSignal.any([caller, timeout]) : timeout;
}

async function parseEnvelope<T>(res: Response): Promise<ApiEnvelope<T> | null> {
	const text = await res.text();
	if (!text.trim()) return null;
	try {
		return parseJsonSafe<ApiEnvelope<T>>(text);
	} catch {
		return null;
	}
}

function failure(code: number | undefined, status: number): string {
	return code == null
		? `代行請求失敗（HTTP ${status}）`
		: `代行請求失敗（HTTP ${status}／代碼 ${code}）`;
}

export async function delegatedFetch<T = unknown>(
	path: string,
	opts: DelegatedFetchOptions = {},
): Promise<ApiEnvelope<T>> {
	if (typeof window === "undefined") {
		throw new Error(
			"delegatedFetch runs only in the browser: the session id comes from the page URL",
		);
	}
	const method = (opts.method ?? "GET").toUpperCase();
	const headers = new Headers(opts.headers);
	if (!headers.has("Accept")) headers.set("Accept", "application/json");

	let body = opts.body;
	if (opts.json !== undefined) {
		if (!headers.has("Content-Type"))
			headers.set("Content-Type", "application/json");
		body = JSON.stringify(opts.json);
	}
	if (UNSAFE.has(method)) headers.set("X-Requested-With", "XMLHttpRequest");
	const sessionId = pageSessionId();
	if (sessionId) headers.set(DELEGATED_SESSION_HEADER, sessionId);
	if (opts.idempotencyKey) headers.set("Idempotency-Key", opts.idempotencyKey);

	const url = appendQuery(
		`${DELEGATED_BFF_PREFIX}${normalizePath(path)}`,
		opts.query,
	);

	const res = await fetch(url, {
		method,
		headers,
		body,
		credentials: "same-origin",
		cache: "no-store",
		redirect: "manual",
		signal: composeSignals(
			opts.signal,
			AbortSignal.timeout(opts.timeoutMs ?? DEFAULT_TIMEOUT_MS),
		),
	});

	if (
		res.type === "opaqueredirect" ||
		(res.status >= 300 && res.status < 400)
	) {
		throw new ApiClientError(failure(undefined, 401), 401, undefined, null);
	}

	const parsed = await parseEnvelope<T>(res);
	const code = parsed?.code;

	if (opts.throwOnHttpError !== false && !res.ok) {
		throw new ApiClientError(
			failure(code, res.status),
			res.status,
			code,
			parsed,
		);
	}

	if (
		opts.throwOnEnvelopeError !== false &&
		parsed &&
		parsed.code != null &&
		parsed.code !== 0
	) {
		throw new ApiClientError(
			failure(parsed.code, res.status),
			res.status,
			parsed.code,
			parsed,
		);
	}

	return (
		parsed ??
		({ code: 0, data: undefined as unknown as T } satisfies ApiEnvelope<T>)
	);
}
