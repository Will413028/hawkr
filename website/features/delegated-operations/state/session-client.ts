import {
	type DelegatedSessionSummary,
	readDelegatedSessionSummary,
} from "./session";

export const DELEGATED_QUERY_ROOT = ["delegated"] as const;

export const DELEGATED_SESSION_QUERY_KEY = [
	"delegated",
	"session",
	"current",
] as const;

export interface DelegatedEndSummary {
	sessionId: string;
	displayCode: string;
	issuedAt: string;
	endedAt: string | null;
	durationSeconds: string;
	status: string;
	operationCount: string;
	riskOperationCount: string;
	pendingAuditCount: string;
	notifiedSeller: boolean;
	fulfillmentActionCount: string;
	financeActionCount: string;
	auditRetentionDays: string;
}

export class DelegatedSessionError extends Error {
	readonly status: number;
	readonly code: number | string | null;
	readonly traceId: string | null;

	constructor(status: number, code: number | string | null, traceId: unknown) {
		super(`delegated session request failed (${status}/${String(code)})`);
		this.name = "DelegatedSessionError";
		this.status = status;
		this.code = code;
		this.traceId = typeof traceId === "string" ? traceId : null;
	}
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

async function callSessionBff(
	path: string,
	init: RequestInit = {},
): Promise<unknown> {
	const method = (init.method ?? "GET").toUpperCase();
	const headers = new Headers(init.headers);
	headers.set("Accept", "application/json");
	if (method !== "GET") headers.set("X-Requested-With", "XMLHttpRequest");
	const response = await fetch(path, { ...init, headers, cache: "no-store" });
	let payload: unknown = null;
	try {
		payload = await response.json();
	} catch {
		payload = null;
	}
	const envelope = isRecord(payload) ? payload : null;
	const code = envelope?.code ?? null;
	if (!response.ok || code !== 0) {
		throw new DelegatedSessionError(
			response.status,
			typeof code === "number" || typeof code === "string" ? code : null,
			envelope?.traceId,
		);
	}
	return envelope?.data ?? null;
}

export async function fetchDelegatedSessionCurrent(
	signal?: AbortSignal,
): Promise<DelegatedSessionSummary> {
	const data = await callSessionBff("/adm/api/session/current", { signal });
	const summary = readDelegatedSessionSummary(data);
	if (!summary) throw new DelegatedSessionError(200, "CONTRACT_MISMATCH", null);
	return summary;
}

export async function fetchDelegatedEndSummary(
	signal?: AbortSignal,
): Promise<DelegatedEndSummary> {
	const data = await callSessionBff("/adm/api/session/summary", { signal });
	if (!isRecord(data)) {
		throw new DelegatedSessionError(200, "CONTRACT_MISMATCH", null);
	}
	return data as unknown as DelegatedEndSummary;
}

export async function endDelegatedSession(storeId: string): Promise<void> {
	const data = await callSessionBff("/adm/api/session/end", {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ storeId }),
	});
	if (!isRecord(data) || data.ended !== true) {
		throw new DelegatedSessionError(200, "END_UNPROVEN", null);
	}
}
