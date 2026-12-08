"use client";

import {
	type DelegationAuthorizationGrant,
	type DelegationAuthorizationHistoryPage,
	type DelegationAuthorizationLookup,
	type DelegationAuthorizationRevocation,
	type DelegationAuthorizationScope,
	type DelegationAuthorizationUpdate,
	type DelegationCapabilityCatalog,
	delegationAuthorizationErrorMessage,
	parseDelegationAuthorizationGrant,
	parseDelegationAuthorizationHistoryPage,
	parseDelegationAuthorizationLookup,
	parseDelegationAuthorizationRevocation,
	parseDelegationAuthorizationUpdate,
	parseDelegationCapabilityCatalog,
} from "@/features/delegated-operations/authorization";
import {
	buildDelegatedAllAuditLogSearch,
	buildDelegatedAuditLogSearch,
	buildDelegatedSessionSearch,
	type DelegatedAllAuditLogQuery,
	type DelegatedAuditLogPage,
	type DelegatedAuditLogQuery,
	type DelegatedOperationSessionPage,
	type DelegatedSessionListQuery,
	type DelegatedSessionReport,
	type DelegatedSessionRevocation,
	parseDelegatedAuditLogPage,
	parseDelegatedOperationSessionPage,
	parseDelegatedSessionReport,
	parseDelegatedSessionRevocation,
} from "@/features/delegated-operations/governance";
import {
	type DelegatedOperationPreflight,
	parseDelegatedOperationPreflight,
} from "@/features/delegated-operations/model";

interface ApiEnvelope {
	code?: number | string;
	message?: string;
	traceId?: string;
	data?: unknown;

	deniedCode?: number;
}

export class DelegatedOperationClientError extends Error {
	constructor(
		message: string,
		readonly status: number,
		readonly code?: number | string,
		readonly traceId?: string,
		readonly deniedCode?: number,
	) {
		super(message);
		this.name = "DelegatedOperationClientError";
	}
}

async function readEnvelope(response: Response): Promise<ApiEnvelope> {
	if (response.status === 204) return {};
	const raw = await response.json().catch(() => null);
	return raw && typeof raw === "object" ? (raw as ApiEnvelope) : {};
}

async function requestEnvelope(
	url: string,
	init: RequestInit = {},
): Promise<ApiEnvelope> {
	let response: Response;
	try {
		response = await fetch(url, {
			...init,
			cache: "no-store",
			credentials: "same-origin",
			headers: {
				Accept: "application/json",
				"X-Requested-With": "XMLHttpRequest",
				...(init.headers ?? {}),
			},
		});
	} catch {
		throw new DelegatedOperationClientError(
			"無法連線到代行營運服務，請確認網路後再試一次。",
			0,
			"TRANSPORT_ERROR",
		);
	}

	const envelope = await readEnvelope(response);
	if (!response.ok || (envelope.code !== undefined && envelope.code !== 0)) {
		throw new DelegatedOperationClientError(
			envelope.message || "代行營運服務暫時無法使用，請稍後再試。",
			response.status,
			envelope.code,
			envelope.traceId,
			Number.isSafeInteger(envelope.deniedCode) &&
				(envelope.deniedCode as number) > 0
				? envelope.deniedCode
				: undefined,
		);
	}
	return envelope;
}

function parsePreflight(data: unknown): DelegatedOperationPreflight {
	const parsed = parseDelegatedOperationPreflight(data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行資格回應格式不完整，已停止進入工作區。請聯絡技術人員確認服務版本。",
			502,
			"INVALID_PREFLIGHT_CONTRACT",
		);
	}
	return parsed;
}

export async function getDelegatedOperationPreflight(
	storeId: string,
): Promise<DelegatedOperationPreflight> {
	const envelope = await requestEnvelope(
		`/api/admin/merchants/${encodeURIComponent(storeId)}/delegated-operation/preflight`,
	);
	return parsePreflight(envelope.data);
}

export function createDelegatedOperationIdempotencyKey(): string {
	if (!globalThis.crypto?.randomUUID) {
		throw new DelegatedOperationClientError(
			"瀏覽器無法建立安全的操作識別碼，請更新瀏覽器後再試。",
			0,
			"SECURE_RANDOM_UNAVAILABLE",
		);
	}
	return globalThis.crypto.randomUUID();
}

const GOVERNANCE_PREFIX = "/api/admin/delegated-operations";

export async function listDelegatedOperationSessions(
	query: Partial<DelegatedSessionListQuery>,
): Promise<DelegatedOperationSessionPage> {
	const search = buildDelegatedSessionSearch(query);
	const envelope = await requestEnvelope(
		`${GOVERNANCE_PREFIX}?${search.toString()}`,
	);
	const parsed = parseDelegatedOperationSessionPage(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行工作階段列表格式不完整，已停止顯示以免遺漏紀錄。",
			502,
			"INVALID_SESSION_LIST_CONTRACT",
		);
	}
	return parsed;
}

export async function getDelegatedSessionReport(
	sessionId: string,
): Promise<DelegatedSessionReport> {
	const envelope = await requestEnvelope(
		`${GOVERNANCE_PREFIX}/${encodeURIComponent(sessionId)}/summary`,
	);
	const parsed = parseDelegatedSessionReport(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行工作階段摘要格式不完整，無法顯示。",
			502,
			"INVALID_SESSION_REPORT_CONTRACT",
		);
	}
	return parsed;
}

export async function listAllDelegatedAuditLogs(
	query: Partial<DelegatedAllAuditLogQuery>,
): Promise<DelegatedAuditLogPage> {
	const search = buildDelegatedAllAuditLogSearch(query);
	const envelope = await requestEnvelope(
		`${GOVERNANCE_PREFIX}/audit-logs?${search.toString()}`,
	);
	const parsed = parseDelegatedAuditLogPage(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行稽核紀錄格式不完整，已停止顯示以免遺漏紀錄。",
			502,
			"INVALID_AUDIT_LOG_CONTRACT",
		);
	}
	return parsed;
}

export async function listDelegatedAuditLogs(
	sessionId: string,
	query: Partial<DelegatedAuditLogQuery>,
): Promise<DelegatedAuditLogPage> {
	const search = buildDelegatedAuditLogSearch(query);
	const envelope = await requestEnvelope(
		`${GOVERNANCE_PREFIX}/${encodeURIComponent(sessionId)}/audit-logs?${search.toString()}`,
	);
	const parsed = parseDelegatedAuditLogPage(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行稽核紀錄格式不完整，已停止顯示以免遺漏紀錄。",
			502,
			"INVALID_AUDIT_LOG_CONTRACT",
		);
	}
	return parsed;
}

export async function revokeDelegatedSession(input: {
	sessionId: string;
	revokeReason: string;
	idempotencyKey: string;
}): Promise<DelegatedSessionRevocation> {
	const envelope = await requestEnvelope(
		`${GOVERNANCE_PREFIX}/${encodeURIComponent(input.sessionId)}/revoke`,
		{
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				revokeReason: input.revokeReason,
				idempotencyKey: input.idempotencyKey,
			}),
		},
	);
	const parsed = parseDelegatedSessionRevocation(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"撤銷結果無法驗證，請重新整理確認工作階段狀態。",
			502,
			"INVALID_REVOCATION_CONTRACT",
		);
	}
	return parsed;
}

export function delegationAuthorizationErrorText(
	error: unknown,
	fallback: string,
): string {
	if (!(error instanceof DelegatedOperationClientError)) {
		return error instanceof Error ? error.message : fallback;
	}
	const base = delegationAuthorizationErrorMessage(
		error.code,
		error.message || fallback,
	);
	const code = typeof error.code === "number" ? `（代碼 ${error.code}）` : "";
	const trace = error.traceId ? `（追蹤編號 ${error.traceId}）` : "";
	return `${base}${code}${trace}`;
}

const AUTHORIZATION_PREFIX = "/api/admin/delegated-operations/authorizations";

function jsonInit(method: "POST" | "PUT", body: unknown): RequestInit {
	return {
		method,
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify(body),
	};
}

export async function getDelegationCapabilityCatalog(): Promise<DelegationCapabilityCatalog> {
	const envelope = await requestEnvelope(
		"/api/admin/delegated-operations/capabilities",
	);
	const parsed = parseDelegationCapabilityCatalog(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行能力目錄格式不完整，已停止開啟授權設定。",
			502,
			"INVALID_CAPABILITY_CATALOG_CONTRACT",
		);
	}
	return parsed;
}

export async function getDelegationAuthorization(
	storeId: string,
): Promise<DelegationAuthorizationLookup> {
	const envelope = await requestEnvelope(
		`${AUTHORIZATION_PREFIX}/${encodeURIComponent(storeId)}`,
	);
	const parsed = parseDelegationAuthorizationLookup(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行授權設定格式不完整，無法顯示。",
			502,
			"INVALID_AUTHORIZATION_CONTRACT",
		);
	}
	return parsed;
}

export async function grantDelegationAuthorization(input: {
	storeId: string;
	scope: DelegationAuthorizationScope;
	idempotencyKey: string;
}): Promise<DelegationAuthorizationGrant> {
	const envelope = await requestEnvelope(
		AUTHORIZATION_PREFIX,
		jsonInit("POST", {
			storeId: input.storeId,
			idempotencyKey: input.idempotencyKey,
			...input.scope,
		}),
	);
	const parsed = parseDelegationAuthorizationGrant(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"開通結果無法驗證，請重新整理確認授權狀態。",
			502,
			"INVALID_AUTHORIZATION_GRANT_CONTRACT",
		);
	}
	return parsed;
}

export async function updateDelegationAuthorization(input: {
	storeId: string;
	scope: DelegationAuthorizationScope;
	idempotencyKey: string;
}): Promise<DelegationAuthorizationUpdate> {
	const envelope = await requestEnvelope(
		`${AUTHORIZATION_PREFIX}/${encodeURIComponent(input.storeId)}`,
		jsonInit("PUT", {
			idempotencyKey: input.idempotencyKey,
			...input.scope,
		}),
	);
	const parsed = parseDelegationAuthorizationUpdate(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"調整結果無法驗證，請重新整理確認授權範圍。",
			502,
			"INVALID_AUTHORIZATION_UPDATE_CONTRACT",
		);
	}
	return parsed;
}

export async function revokeDelegationAuthorization(input: {
	storeId: string;
	revokeReason: string;
	idempotencyKey: string;
}): Promise<DelegationAuthorizationRevocation> {
	const envelope = await requestEnvelope(
		`${AUTHORIZATION_PREFIX}/${encodeURIComponent(input.storeId)}/revoke`,
		jsonInit("POST", {
			revokeReason: input.revokeReason,
			idempotencyKey: input.idempotencyKey,
		}),
	);
	const parsed = parseDelegationAuthorizationRevocation(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"撤回結果無法驗證，請重新整理確認授權狀態。",
			502,
			"INVALID_AUTHORIZATION_REVOCATION_CONTRACT",
		);
	}
	return parsed;
}

export async function listDelegationAuthorizationHistory(
	storeId: string,
	query: { page: number; pageSize: number },
): Promise<DelegationAuthorizationHistoryPage> {
	const search = new URLSearchParams({
		page: String(query.page),
		page_size: String(query.pageSize),
	});
	const envelope = await requestEnvelope(
		`${AUTHORIZATION_PREFIX}/${encodeURIComponent(storeId)}/history?${search.toString()}`,
	);
	const parsed = parseDelegationAuthorizationHistoryPage(envelope.data);
	if (!parsed) {
		throw new DelegatedOperationClientError(
			"代行授權變更歷程格式不完整，已停止顯示以免遺漏紀錄。",
			502,
			"INVALID_AUTHORIZATION_HISTORY_CONTRACT",
		);
	}
	return parsed;
}
