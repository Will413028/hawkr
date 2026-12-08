import { BACKEND_BASE_URL } from "@/services/backend";

const SESSIONS_PATH = "/api/v1/admin/delegated-operations";

export const DELEGATED_OPERATION_UPSTREAM = {
	preflight: (storeId: string) =>
		`/api/v1/admin/sellers/${encodeURIComponent(storeId)}/delegated-operation/preflight`,
	create: SESSIONS_PATH,

	sessions: SESSIONS_PATH,
	auditLogs: (sessionId: string) =>
		`/api/v1/admin/delegated-operations/${encodeURIComponent(sessionId)}/audit-logs`,

	allAuditLogs: "/api/v1/admin/delegated-operations/audit-logs",
	summary: (sessionId: string) =>
		`/api/v1/admin/delegated-operations/${encodeURIComponent(sessionId)}/summary`,
	revoke: (sessionId: string) =>
		`/api/v1/admin/delegated-operations/${encodeURIComponent(sessionId)}/revoke`,
	capabilities: "/api/v1/admin/delegated-operations/capabilities",
	authorizations: "/api/v1/admin/delegated-operations/authorizations",
	authorization: (storeId: string) =>
		`/api/v1/admin/delegated-operations/authorizations/${encodeURIComponent(storeId)}`,
	authorizationRevoke: (storeId: string) =>
		`/api/v1/admin/delegated-operations/authorizations/${encodeURIComponent(storeId)}/revoke`,
	authorizationHistory: (storeId: string) =>
		`/api/v1/admin/delegated-operations/authorizations/${encodeURIComponent(storeId)}/history`,
} as const;

export const DELEGATED_OPERATION_UPSTREAM_TIMEOUT_MS = 10_000;

export interface AdminUpstreamRequest {
	method?: "GET" | "POST" | "PUT" | "DELETE";

	adminToken: string;
	body?: unknown;
	idempotencyKey?: string;
}

export async function adminUpstreamFetch(
	path: string,
	request: AdminUpstreamRequest,
): Promise<Response> {
	const controller = new AbortController();
	const timeout = setTimeout(
		() => controller.abort(),
		DELEGATED_OPERATION_UPSTREAM_TIMEOUT_MS,
	);
	const headers = new Headers({
		Accept: "application/json",
		Authorization: `Bearer ${request.adminToken}`,
		"X-Requested-With": "XMLHttpRequest",
	});
	if (request.body !== undefined) {
		headers.set("Content-Type", "application/json");
	}
	if (request.idempotencyKey) {
		headers.set("Idempotency-Key", request.idempotencyKey);
	}

	const target = `${BACKEND_BASE_URL}${path}`;

	try {
		return await fetch(target, {
			method: request.method ?? "GET",
			headers,
			body:
				request.body === undefined ? undefined : JSON.stringify(request.body),
			cache: "no-store",
			redirect: "manual",
			signal: controller.signal,
		});
	} finally {
		clearTimeout(timeout);
	}
}

export async function readUpstreamJson(response: Response): Promise<unknown> {
	return response.json().catch(() => null);
}

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function unwrapUpstreamData(payload: unknown): unknown | null {
	if (!isRecord(payload) || payload.code !== 0 || !("data" in payload)) {
		return null;
	}
	return payload.data;
}

export function safeUpstreamError(payload: unknown): {
	code: string | number;
	message: string;
	traceId?: string;
} {
	if (!isRecord(payload)) {
		return { code: "UPSTREAM_FAILURE", message: "代行營運服務暫時無法使用" };
	}
	const code =
		(typeof payload.code === "number" &&
			Number.isSafeInteger(payload.code) &&
			payload.code !== 0) ||
		(typeof payload.code === "string" &&
			/^[A-Z][A-Z0-9_]{1,79}$/u.test(payload.code))
			? payload.code
			: "UPSTREAM_FAILURE";
	const traceId =
		typeof payload.traceId === "string" &&
		/^[A-Za-z0-9._:-]{1,128}$/u.test(payload.traceId)
			? payload.traceId
			: undefined;
	return {
		code,
		message: "代行營運服務暫時無法使用",
		...(traceId ? { traceId } : {}),
	};
}
