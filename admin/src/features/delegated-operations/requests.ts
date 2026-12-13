import { create } from "@bufbuild/protobuf";
import { type Timestamp, timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	type AuthorizationSource,
	type GetAuthorizationRequest,
	GetAuthorizationRequestSchema,
	type GrantAuthorizationRequest,
	GrantAuthorizationRequestSchema,
	type ListAuditLogsRequest,
	ListAuditLogsRequestSchema,
	type ListAuthorizationHistoryRequest,
	ListAuthorizationHistoryRequestSchema,
	type ListSessionsRequest,
	ListSessionsRequestSchema,
	type PreflightDelegationRequest,
	PreflightDelegationRequestSchema,
	type RevokeAuthorizationRequest,
	RevokeAuthorizationRequestSchema,
	type RevokeSessionRequest,
	RevokeSessionRequestSchema,
	type StartDelegationRequest,
	StartDelegationRequestSchema,
	type UpdateAuthorizationRequest,
	UpdateAuthorizationRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";

export const SESSION_PAGE_SIZE = 20;
export const AUDIT_PAGE_SIZE = 20;
export const AUTHORIZATION_HISTORY_PAGE_SIZE = 10;

export function createRequestId(): string | null {
	return globalThis.crypto?.randomUUID?.() ?? null;
}

export function localInputToTimestamp(local: string): Timestamp | undefined {
	if (!local) return undefined;
	const parsed = new Date(local);
	return Number.isNaN(parsed.getTime()) ? undefined : timestampFromDate(parsed);
}

export interface SessionFilters {
	adminId: string;
	storeId: string;
	displayCode: string;
	dateFrom: string;
	dateTo: string;
}

export const EMPTY_SESSION_FILTERS: SessionFilters = {
	adminId: "",
	storeId: "",
	displayCode: "",
	dateFrom: "",
	dateTo: "",
};

export function buildSessionsRequest(
	filters: SessionFilters,
	pageToken: string,
	pageSize: number = SESSION_PAGE_SIZE,
): ListSessionsRequest {
	return create(ListSessionsRequestSchema, {
		pageSize,
		pageToken,
		adminId: filters.adminId,
		storeId: filters.storeId,
		displayCode: filters.displayCode,
		issueTimeStart: localInputToTimestamp(filters.dateFrom),
		issueTimeEnd: localInputToTimestamp(filters.dateTo),
	});
}

export interface AuditLogFilters {
	sessionId: string;
	adminId: string;
	storeId: string;
	action: AuditAction | 0;
	resourceType: AuditResourceType | 0;
	result: AuditResult | 0;
	dateFrom: string;
	dateTo: string;
}

export const EMPTY_AUDIT_FILTERS: AuditLogFilters = {
	sessionId: "",
	adminId: "",
	storeId: "",
	action: 0,
	resourceType: 0,
	result: 0,
	dateFrom: "",
	dateTo: "",
};

export function buildAuditLogsRequest(
	filters: Partial<AuditLogFilters>,
	pageToken: string,
	pageSize: number = AUDIT_PAGE_SIZE,
): ListAuditLogsRequest {
	const merged = { ...EMPTY_AUDIT_FILTERS, ...filters };
	return create(ListAuditLogsRequestSchema, {
		pageSize,
		pageToken,
		sessionId: merged.sessionId,
		adminId: merged.adminId,
		storeId: merged.storeId,
		action: merged.action,
		resourceType: merged.resourceType,
		result: merged.result,
		createTimeStart: localInputToTimestamp(merged.dateFrom),
		createTimeEnd: localInputToTimestamp(merged.dateTo),
	});
}

export function buildPreflightRequest(
	storeId: string,
): PreflightDelegationRequest {
	return create(PreflightDelegationRequestSchema, { storeId });
}

export interface StartDelegationInput {
	requestId: string;
	storeId: string;
	reason: DelegationReason;
	caseReference: string;
	capabilities: readonly Capability[];
	ttlSeconds?: number;
}

export function buildStartDelegationRequest(
	input: StartDelegationInput,
): StartDelegationRequest {
	return create(StartDelegationRequestSchema, {
		requestId: input.requestId,
		storeId: input.storeId,
		reason: input.reason,
		caseReference: input.caseReference,
		capabilities: [...input.capabilities],
		ttlSeconds: input.ttlSeconds,
	});
}

export function buildRevokeSessionRequest(
	sessionId: string,
	reason: string,
): RevokeSessionRequest {
	return create(RevokeSessionRequestSchema, { sessionId, reason });
}

export function buildGetAuthorizationRequest(
	storeId: string,
): GetAuthorizationRequest {
	return create(GetAuthorizationRequestSchema, { storeId });
}

export function buildAuthorizationHistoryRequest(
	storeId: string,
	pageToken: string,
	pageSize: number = AUTHORIZATION_HISTORY_PAGE_SIZE,
): ListAuthorizationHistoryRequest {
	return create(ListAuthorizationHistoryRequestSchema, {
		storeId,
		pageSize,
		pageToken,
	});
}

export interface AuthorizationScopeInput {
	requestId: string;
	storeId: string;
	source: AuthorizationSource;
	sourceReference: string;
	capabilities: readonly Capability[];
	effectiveUntil: Timestamp | undefined;
	operationReason: string;
}

export function buildGrantAuthorizationRequest(
	input: AuthorizationScopeInput,
): GrantAuthorizationRequest {
	return create(GrantAuthorizationRequestSchema, {
		requestId: input.requestId,
		storeId: input.storeId,
		source: input.source,
		sourceReference: input.sourceReference,
		capabilities: [...input.capabilities],
		effectiveUntil: input.effectiveUntil,
		operationReason: input.operationReason,
	});
}

export function buildUpdateAuthorizationRequest(
	input: AuthorizationScopeInput,
): UpdateAuthorizationRequest {
	return create(UpdateAuthorizationRequestSchema, {
		requestId: input.requestId,
		storeId: input.storeId,
		source: input.source,
		sourceReference: input.sourceReference,
		capabilities: [...input.capabilities],
		effectiveUntil: input.effectiveUntil,
		operationReason: input.operationReason,
	});
}

export function buildRevokeAuthorizationRequest(input: {
	requestId: string;
	storeId: string;
	reason: string;
}): RevokeAuthorizationRequest {
	return create(RevokeAuthorizationRequestSchema, input);
}
